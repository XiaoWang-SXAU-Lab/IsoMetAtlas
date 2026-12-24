#!/usr/bin/env python3
"""Convert tidymass/metid ``databaseClass`` libraries to the canonical schema.

This adapter lets the project reuse libraries that were already converted by
tidymass/metid (for example ``massdbbuildin`` HMDB/MassBank/MoNA objects or a
MetMiner KEGG organism database). It is a preparation layer only: it does not
score spectra or annotate metabolites.

Two stages keep the R and Python sides independent:

1. ``scripts/export_tidymass_library.R`` reads a ``.rda``/``.rds`` object and
   writes flat ``tidymass-*.tsv`` files. It reads S4 slots as attributes, so it
   does **not** need to load the ``metid`` namespace.
2. This module maps the flat files to ``library-spectra.tsv`` and
   ``library-compounds.tsv`` using the same writers as the public-library
   converters.

The intermediate files are kept under ``<out-dir>/tidymass-export`` by default
for provenance; use ``--intermediate-dir`` or ``--no-keep-intermediate`` to
change that.

Usage::

    python3 -X utf8 scripts/tidymass_adapter.py convert \
      --input path/to/mona_ms2.rda --out-dir libraries/mona-tidymass \
      --license "verify upstream record licences"

    python3 -X utf8 scripts/tidymass_adapter.py convert \
      --input path/to/MetMiner-KEGG-gmx-001/ \
      --out-dir libraries/kegg-gmx-tidymass
"""

from __future__ import annotations

import argparse
import csv
import json
import re
import shutil
import subprocess
import sys
import tempfile
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable, Iterator

sys.path.insert(0, str(Path(__file__).resolve().parent))

import compound_library as cl  # noqa: E402
import spectral_library as sl  # noqa: E402

ADAPTER_VERSION = "0.1.0"
EXPORTER_VERSION = "0.1.0"

# MoNA/ HMDB metadata can contain a single quoted field larger than Python's
# default 128 KiB CSV limit (for example a long synonym or comment).
_max_csv_field = sys.maxsize
while True:
    try:
        csv.field_size_limit(_max_csv_field)
        break
    except OverflowError:
        _max_csv_field //= 10

RAW_COMPOUNDS = "tidymass-compounds-raw.tsv"
RAW_SPECTRA = "tidymass-spectra-raw.tsv"
EXPORT_INFO = "tidymass-export-info.tsv"
EXPORT_WARNINGS = "tidymass-export-warnings.txt"

# Mass shifts for common 1:1 adducts. Only used when a tidymass record has a
# neutral mass and a recognizable adduct but no observed precursor m/z. The
# result is marked ``calculated`` and flagged; it is never presented as
# observed.
_SIMPLE_ADDUCT_SHIFTS: dict[str, float] = {
    "[M]+": 0.0,
    "[M]-": 0.0,
    "[M+H]+": 1.007276466621,
    "[M+Na]+": 22.989218,
    "[M+K]+": 38.963158,
    "[M+NH4]+": 18.033823,
    "[M+H-H2O]+": -17.003289,
    "[M-H]-": -1.007276466621,
    "[M+Cl]-": 34.969402,
    "[M+HCOO]-": 44.998201,
    "[M+CH3COO]-": 59.013851,
    "[M+FA-H]-": 44.998201,
    "[M+Ac-H]-": 59.013851,
}
_DOUBLE_ADDUCT_SHIFTS: dict[str, tuple[float, int]] = {
    "[M+2H]2+": (2 * 1.007276466621, 2),
    "[M+2Na]2+": (2 * 22.989218, 2),
    "[M+H+Na]2+": (1.007276466621 + 22.989218, 2),
}


class TidymassAdapterError(RuntimeError):
    """Raised when an export or mapping step cannot complete safely."""


# ---------------------------------------------------------------------------
# TSV and small helpers
# ---------------------------------------------------------------------------


def _read_tsv(path: Path) -> Iterator[dict[str, str]]:
    with path.open(encoding="utf-8-sig", newline="") as handle:
        reader = csv.DictReader(handle, delimiter="\t")
        for row in reader:
            yield {key: (value if value is not None else "") for key, value in row.items()}


def _read_info(path: Path) -> dict[str, str]:
    if not path.exists():
        return {}
    return {row.get("key", ""): row.get("value", "") for row in _read_tsv(path)}


def _object_stem(name: str) -> str:
    stem = re.sub(r"[^A-Za-z0-9]+", "_", name).strip("_")
    return stem or "library"


def _first(row: dict[str, str], *keys: str) -> str:
    for key in keys:
        value = sl._text(row.get(key, ""))
        if value:
            return value
    return ""


def _split_values(value: str) -> list[str]:
    text = sl._text(value)
    if not text:
        return []
    parts = re.split(r"\s*\{\}\s*|\s+//\s+", text)
    seen: set[str] = set()
    out: list[str] = []
    for part in parts:
        part = sl._text(part)
        if part and part not in seen:
            seen.add(part)
            out.append(part)
    return out


def _as_float(value: str) -> float | None:
    return sl._float(value)


def _precursor_from_neutral_mass(neutral_mz: float | None, adduct: str) -> float | None:
    if neutral_mz is None or neutral_mz <= 0:
        return None
    norm = sl.normalize_adduct(adduct)
    if norm in _SIMPLE_ADDUCT_SHIFTS:
        value = neutral_mz + _SIMPLE_ADDUCT_SHIFTS[norm]
    elif norm in _DOUBLE_ADDUCT_SHIFTS:
        shift, charge = _DOUBLE_ADDUCT_SHIFTS[norm]
        value = (neutral_mz + shift) / charge
    else:
        return None
    return value if value > 0 else None


# ---------------------------------------------------------------------------
# Mapping
# ---------------------------------------------------------------------------


class ExportContext:
    def __init__(self, info: dict[str, str], intermediate_dir: Path) -> None:
        self.info = info
        self.intermediate_dir = intermediate_dir
        self.object_name = sl._text(info.get("object_name", "")) or intermediate_dir.name
        self.object_file = sl._text(info.get("object_file", ""))
        self.object_class = sl._text(info.get("object_class", ""))
        self.database_version = sl._text(info.get("database_version", ""))
        self.database_source = sl._text(info.get("database_source", ""))
        self.database_link = sl._text(info.get("database_link", ""))
        self.stem = _object_stem(self.object_name or Path(self.object_file).stem)

    def compound_id(
        self,
        lab_id: str,
        *,
        inchikey: str = "",
        hmdb_id: str = "",
        kegg_id: str = "",
    ) -> str:
        """Use the most stable available compound key, not the spectrum ID.

        HMDB and MoNA ``Lab.ID`` values identify spectra, not compounds. Using
        them would create one compound row per spectrum. Prefer InChIKey, then
        HMDB ID, then KEGG ID, and fall back to ``Lab.ID`` only when no stable
        compound identifier exists.
        """
        if inchikey:
            token = f"inchikey:{inchikey}"
        elif hmdb_id:
            token = f"hmdb:{hmdb_id}"
        elif kegg_id:
            token = f"kegg:{kegg_id}"
        else:
            token = lab_id
        return f"tidymass:{self.stem}:{token}" if token else ""

    def base_metadata(self) -> dict[str, Any]:
        return {
            "tidymass_object": self.object_name,
            "tidymass_object_file": self.object_file,
            "tidymass_object_class": self.object_class,
            "tidymass_database_version": self.database_version,
            "tidymass_database_source": self.database_source,
            "tidymass_database_link": self.database_link,
            "tidymass_intermediate_dir": str(self.intermediate_dir),
        }


def _base_flags(row: dict[str, str]) -> list[str]:
    flags: list[str] = []
    if sl._text(row.get("status", "")).lower() in {"predicted", "in-silico", "in_silico"}:
        flags.append("tidymass_status_" + re.sub(r"[^a-z0-9]+", "_", row["status"].lower()))
    return flags


def build_spectrum(
    row: dict[str, str],
    context: ExportContext,
    *,
    license: str,
    drop_predicted: bool = False,
    warnings: list[str] | None = None,
) -> sl.LibrarySpectrum | None:
    warnings = warnings if warnings is not None else []
    spectrum_id = sl._text(row.get("spectrum_id", ""))
    if not spectrum_id:
        warnings.append(f"{context.object_name}: spectrum row without spectrum_id; skipped")
        return None
    peaks: list[sl.Peak] = []
    for token in sl._text(row.get("peaks", "")).split():
        try:
            mz_text, intensity_text = token.split(":", 1)
            peaks.append(sl.Peak(float(mz_text), float(intensity_text)))
        except (ValueError, sl.LibraryFormatError):
            warnings.append(f"{spectrum_id}: invalid peak token {token!r}; spectrum skipped")
            return None
    if not peaks:
        warnings.append(f"{spectrum_id}: no peaks; spectrum skipped")
        return None
    spectrum_type = sl._text(row.get("spectrum_type", "")).lower() or "unknown"
    if drop_predicted and spectrum_type in {"predicted", "in_silico"}:
        return None

    neutral_mz = _as_float(row.get("neutral_mz", ""))
    if neutral_mz is not None and neutral_mz <= 0:
        neutral_mz = None
    exact_mass = _as_float(row.get("exact_mass", ""))
    if exact_mass is not None and exact_mass <= 0:
        exact_mass = None
    flags: list[str] = []
    if exact_mass is None and neutral_mz is not None:
        exact_mass = neutral_mz
        flags.append("tidymass_mz_neutral_mass_contract")

    precursor_mz = _as_float(row.get("precursor_mz", ""))
    precursor_mz_type = sl._text(row.get("precursor_mz_type", "")).lower() or "missing"
    if precursor_mz is not None and precursor_mz <= 0:
        precursor_mz = None
        precursor_mz_type = "missing"
    adduct = sl.normalize_adduct(row.get("adduct", ""))
    if precursor_mz is None and neutral_mz is not None:
        calculated = _precursor_from_neutral_mass(neutral_mz, adduct)
        if calculated is not None:
            precursor_mz = calculated
            precursor_mz_type = "calculated"
            flags.append("precursor_calculated_from_neutral_mass")

    collision_energy, collision_energy_unit = sl.parse_collision_energy(row.get("ce_raw", ""))
    compound_lab_id = sl._text(row.get("compound_lab_id", ""))
    compound_id = context.compound_id(
        compound_lab_id,
        inchikey=_first(row, "inchikey", "INCHIKEY.ID", "InChIKey"),
        hmdb_id=_first(row, "hmdb_id", "HMDB.ID"),
        kegg_id=_first(row, "kegg_id", "KEGG.ID"),
    )
    metadata = context.base_metadata()
    metadata.update(
        {
            "tidymass_spectrum_key": sl._text(
                row.get("spectrum_key", "") or row.get("source_record_id", "")
            ),
            "tidymass_source_record_id": sl._text(row.get("source_record_id", "")),
            "tidymass_mode": sl._text(row.get("polarity", "")),
            "tidymass_compound_lab_id": compound_lab_id,
            "tidymass_source_database": sl._text(row.get("source_database", "")),
            "tidymass_source_lab_id": sl._text(row.get("source_lab_id", "")),
            "tidymass_ce_raw": sl._text(row.get("ce_raw", "")),
            "tidymass_neutral_mz": "" if neutral_mz is None else repr(neutral_mz),
        }
    )
    for key in (
        "submitter",
        "status",
        "massbank_id",
        "author",
        "comment_confidence",
        "submitter_team",
    ):
        value = sl._text(row.get(key, ""))
        if value:
            metadata[f"tidymass_{key}"] = value

    record = sl.LibrarySpectrum(
        spectrum_id=spectrum_id,
        source="tidymass",
        source_version=context.database_version,
        source_record_id=sl._text(row.get("source_record_id", "")),
        compound_id=compound_id,
        compound_name=sl._text(row.get("compound_name", "")),
        formula=sl._text(row.get("formula", "")),
        exact_mass=exact_mass,
        inchikey=sl._text(row.get("inchikey", "")),
        smiles=sl._text(row.get("smiles", "")),
        inchi=sl._text(row.get("inchi", "")),
        adduct=adduct,
        polarity=sl._text(row.get("polarity", "")),
        precursor_mz=precursor_mz,
        precursor_mz_type=precursor_mz_type,
        collision_energy=collision_energy,
        collision_energy_unit=collision_energy_unit,
        instrument=sl._text(row.get("instrument", "")),
        instrument_type=sl._text(row.get("instrument_type", "")),
        ms_level=2,
        spectrum_type=spectrum_type,
        intensity_scale=sl._text(row.get("intensity_scale", "")).lower() or "unknown",
        peaks=peaks,
        splash=sl._text(row.get("splash", "")),
        license=license,
        source_url=context.database_link,
        quality=sl._text(row.get("status", "")),
        flags=flags + _base_flags(row),
        metadata=metadata,
    )
    return record.finalize()


def build_compound(
    row: dict[str, str],
    context: ExportContext,
    *,
    license: str,
    warnings: list[str] | None = None,
) -> cl.CompoundRecord | None:
    warnings = warnings if warnings is not None else []
    lab_id = sl._text(row.get("Lab.ID", ""))
    if not lab_id:
        warnings.append(f"{context.object_name}: compound row without Lab.ID; skipped")
        return None
    mono = _as_float(row.get("monoisotopic_molecular_weight", ""))
    exact = _as_float(row.get("exact_mass", ""))
    neutral = _as_float(row.get("mz", ""))
    if mono is not None and mono <= 0:
        mono = None
    if exact is not None and exact <= 0:
        exact = None
    if neutral is not None and neutral <= 0:
        neutral = None
    flags: list[str] = []
    if mono is not None:
        exact_mass, mass_source = mono, "monoisotopic_molecular_weight"
    elif exact is not None:
        exact_mass, mass_source = exact, "exact_mass"
    elif neutral is not None:
        exact_mass = neutral
        mass_source = "tidymass_mz_neutral_contract"
        flags.append("tidymass_mz_neutral_mass_contract")
    else:
        exact_mass, mass_source = None, ""

    formula = cl.normalize_formula(row.get("Formula", ""))
    if formula and not re.fullmatch(r"[A-Za-z0-9+\-(). ]+", formula):
        flags.append("invalid_formula_dropped")
        formula = ""

    pubchem = _first(row, "PUBCHEM.ID", "PubChem.ID", "PubChem.CID", "PubChem.SID")
    chebi = _first(row, "CHEBI.ID", "ChEBI.ID")
    links = {
        "cas": _first(row, "CAS.ID"),
        "pubchem": pubchem,
        "kegg": _first(row, "KEGG.ID"),
        "chebi": chebi,
        "hmdb": _first(row, "HMDB.ID"),
        "knapsack": _first(row, "KNApSAcK.ID"),
        "pubchem_sid": _first(row, "PubChem.SID"),
        "massbank": _first(row, "MASSBANK.ID"),
    }
    links = {key: value for key, value in links.items() if value}

    compound_class_parts = [
        _first(row, "Kingdom"),
        _first(row, "Super_class"),
        _first(row, "Class"),
        _first(row, "Sub_class"),
    ]
    compound_class = " > ".join(part for part in compound_class_parts if part)
    taxonomy = [part for part in compound_class_parts if part]

    metadata = context.base_metadata()
    metadata["tidymass_compound_lab_id"] = lab_id
    for key in (
        "Submitter",
        "Submitter_team",
        "Author",
        "status",
        "Splash",
        "MASSBANK.ID",
        "source",
        "source_database",
        "source_lab_id",
        "source_compound_name",
    ):
        value = sl._text(row.get(key, ""))
        if value:
            metadata[f"tidymass_{key}"] = value

    record = cl.CompoundRecord(
        compound_id=context.compound_id(
            lab_id,
            inchikey=_first(row, "INCHIKEY.ID", "InChIKey", "inchikey"),
            hmdb_id=_first(row, "HMDB.ID", "hmdb_id"),
            kegg_id=_first(row, "KEGG.ID", "kegg_id"),
        ),
        source="tidymass",
        source_version=context.database_version,
        source_record_id=f"{context.object_name}:{lab_id}",
        compound_name=_first(row, "Compound.name"),
        synonyms=_split_values(row.get("Synonyms", "")),
        formula=formula,
        exact_mass=exact_mass,
        mass_type="monoisotopic" if exact_mass is not None else "unknown",
        mass_source=mass_source,
        inchikey=_first(row, "INCHIKEY.ID", "InChIKey"),
        smiles=_first(row, "SMILES.ID"),
        inchi=_first(row, "INCHI.ID"),
        cas=_first(row, "CAS.ID"),
        pubchem_id=pubchem,
        kegg_id=_first(row, "KEGG.ID"),
        chebi_id=chebi,
        hmdb_id=_first(row, "HMDB.ID"),
        links=links,
        compound_class=compound_class,
        taxonomy=taxonomy,
        license=license,
        source_url=context.database_link,
        flags=flags + _base_flags(row),
        metadata=metadata,
    )
    return record.finalize()


# ---------------------------------------------------------------------------
# R export
# ---------------------------------------------------------------------------


def _find_rscript(explicit: str | None) -> str:
    if explicit:
        found = shutil.which(explicit)
        if found:
            return found
        raise TidymassAdapterError(f"Rscript not found: {explicit}")
    found = shutil.which("Rscript") or shutil.which("Rscript.exe")
    if not found:
        raise TidymassAdapterError(
            "Rscript was not found on PATH. Install R or pass --rscript, "
            "or point --input at an existing tidymass-export directory."
        )
    return found


def _export_object(
    input_path: Path,
    dest: Path,
    *,
    rscript: str,
    export_script: Path,
    object_name: str | None,
    source_version: str | None,
    license: str,
    timeout: int,
    force: bool,
    log: list[dict[str, Any]],
) -> None:
    if (dest / EXPORT_INFO).exists() and not force:
        log.append(
            {
                "input": str(input_path),
                "intermediate_dir": str(dest),
                "reused": True,
            }
        )
        return
    if dest.exists() and not dest.is_dir():
        raise TidymassAdapterError(f"intermediate path is not a directory: {dest}")
    dest.mkdir(parents=True, exist_ok=True)
    command = [
        rscript,
        str(export_script),
        "--input",
        str(input_path),
        "--out-dir",
        str(dest),
        "--license",
        license,
        "--exporter-version",
        EXPORTER_VERSION,
    ]
    if object_name:
        command.extend(["--object", object_name])
    if source_version:
        command.extend(["--source-version", source_version])
    try:
        process = subprocess.run(
            command,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout,
            check=False,
        )
    except subprocess.TimeoutExpired as exc:
        raise TidymassAdapterError(f"R export timed out after {timeout}s: {input_path}") from exc
    entry = {
        "input": str(input_path),
        "intermediate_dir": str(dest),
        "command": command,
        "returncode": process.returncode,
        "stdout": process.stdout[-4000:],
        "stderr": process.stderr[-4000:],
        "reused": False,
    }
    log.append(entry)
    if process.returncode != 0:
        raise TidymassAdapterError(
            f"R export failed for {input_path} (exit {process.returncode}):\n"
            f"{process.stdout[-2000:]}\n{process.stderr[-2000:]}"
        )
    if not (dest / EXPORT_INFO).exists():
        raise TidymassAdapterError(f"R export did not write {EXPORT_INFO}: {dest}")


def _collect_export_dirs(input_path: Path, args: argparse.Namespace, log: list[dict[str, Any]]) -> list[Path]:
    if input_path.is_dir() and (input_path / EXPORT_INFO).exists():
        return [input_path]
    if input_path.is_file():
        if input_path.suffix.lower() not in {".rda", ".rds"}:
            raise TidymassAdapterError(
                f"unsupported input {input_path}; expected .rda, .rds, or a "
                f"tidymass-export directory containing {EXPORT_INFO}"
            )
        if args.intermediate_dir:
            dest = Path(args.intermediate_dir).expanduser().resolve()
        else:
            dest = Path(args.out_dir).expanduser().resolve() / "tidymass-export"
        _export_object(
            input_path,
            dest,
            rscript=_find_rscript(args.rscript),
            export_script=Path(args.export_script).expanduser().resolve(),
            object_name=args.object,
            source_version=args.source_version,
            license=args.license,
            timeout=args.rscript_timeout,
            force=args.force_export,
            log=log,
        )
        return [dest]
    if input_path.is_dir():
        files = sorted(
            path
            for path in input_path.iterdir()
            if path.is_file() and path.suffix.lower() in {".rda", ".rds"}
        )
        if not files:
            raise TidymassAdapterError(f"no .rda/.rds files in {input_path}")
        if args.object and len(files) > 1:
            raise TidymassAdapterError("--object is only valid when --input is one file")
        root = (
            Path(args.intermediate_dir).expanduser().resolve()
            if args.intermediate_dir
            else Path(args.out_dir).expanduser().resolve() / "tidymass-export"
        )
        rscript = _find_rscript(args.rscript)
        export_script = Path(args.export_script).expanduser().resolve()
        dirs: list[Path] = []
        used_destinations: set[Path] = set()
        for index, path in enumerate(files, start=1):
            dest = root / _object_stem(path.stem)
            if dest in used_destinations:
                dest = root / f"{_object_stem(path.stem)}_{index}"
            used_destinations.add(dest)
            if dest.exists() and (dest / EXPORT_INFO).exists() and not args.force_export:
                pass
            elif dest.exists() and any(dest.iterdir()):
                raise TidymassAdapterError(
                    f"intermediate directory exists and is not a complete export: {dest}; "
                    "use --force-export or remove it"
                )
            _export_object(
                path,
                dest,
                rscript=rscript,
                export_script=export_script,
                object_name=None,
                source_version=args.source_version,
                license=args.license,
                timeout=args.rscript_timeout,
                force=args.force_export,
                log=log,
            )
            dirs.append(dest)
        return dirs
    raise TidymassAdapterError(f"input does not exist: {input_path}")


# ---------------------------------------------------------------------------
# Canonical conversion
# ---------------------------------------------------------------------------


def _dedupe(values: Iterable[str]) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for value in values:
        if value and value not in seen:
            seen.add(value)
            out.append(value)
    return out


def _merge_compound(target: cl.CompoundRecord, incoming: cl.CompoundRecord) -> None:
    """Fold multiple spectra of one compound into one compound record.

    HMDB and MoNA ``Lab.ID`` identify spectra; InChIKey/HMDB/KEGG keys may
    therefore repeat across spectra. Keep the first record's identity, fill
    missing fields from later records, and retain the source record IDs in
    metadata for audit.
    """
    for field in (
        "compound_name",
        "formula",
        "mass_source",
        "inchikey",
        "smiles",
        "inchi",
        "cas",
        "pubchem_id",
        "kegg_id",
        "chebi_id",
        "hmdb_id",
        "compound_class",
    ):
        if not getattr(target, field) and getattr(incoming, field):
            setattr(target, field, getattr(incoming, field))
    if target.exact_mass is None and incoming.exact_mass is not None:
        target.exact_mass = incoming.exact_mass
        target.mass_type = incoming.mass_type
    target.synonyms = _dedupe(target.synonyms + incoming.synonyms)
    target.taxonomy = _dedupe(target.taxonomy + incoming.taxonomy)
    target.flags = _dedupe(target.flags + incoming.flags)
    merged_links = dict(target.links)
    for key, value in incoming.links.items():
        merged_links.setdefault(key, value)
    target.links = merged_links
    for key, value in incoming.metadata.items():
        target.metadata.setdefault(key, value)
    if incoming.source_record_id and incoming.source_record_id != target.source_record_id:
        merged_ids = target.metadata.setdefault("tidymass_merged_source_record_ids", [])
        if incoming.source_record_id not in merged_ids:
            merged_ids.append(incoming.source_record_id)


def convert_exports(
    export_dirs: Iterable[Path],
    out_dir: Path,
    *,
    license: str,
    source_version: str,
    limit_spectra: int | None = None,
    limit_compounds: int | None = None,
    drop_predicted: bool = False,
    skip_spectra: bool = False,
    skip_compounds: bool = False,
    write_peaks: bool = False,
    warnings: list[str] | None = None,
) -> dict[str, Any]:
    warnings = warnings if warnings is not None else []
    spectra: list[sl.LibrarySpectrum] = []
    compounds: list[cl.CompoundRecord] = []
    export_infos: list[dict[str, str]] = []
    seen_spectra: set[str] = set()
    compound_map: dict[str, cl.CompoundRecord] = {}
    source_database_counts: Counter[str] = Counter()

    for export_dir in export_dirs:
        info = _read_info(export_dir / EXPORT_INFO)
        if not info:
            raise TidymassAdapterError(f"missing or empty {EXPORT_INFO}: {export_dir}")
        export_infos.append({**info, "intermediate_dir": str(export_dir)})
        context = ExportContext(info, export_dir)

        if not skip_compounds:
            path = export_dir / RAW_COMPOUNDS
            if not path.exists():
                warnings.append(f"{export_dir}: {RAW_COMPOUNDS} missing; no compounds from this object")
            else:
                for row in _read_tsv(path):
                    if limit_compounds is not None and len(compound_map) >= limit_compounds:
                        break
                    record = build_compound(row, context, license=license, warnings=warnings)
                    if record is None:
                        continue
                    existing = compound_map.get(record.compound_id)
                    if existing is None:
                        compound_map[record.compound_id] = record
                    else:
                        _merge_compound(existing, record)
                compounds = list(compound_map.values())

        if not skip_spectra:
            path = export_dir / RAW_SPECTRA
            if not path.exists():
                warnings.append(f"{export_dir}: {RAW_SPECTRA} missing; no spectra from this object")
            else:
                for row in _read_tsv(path):
                    if limit_spectra is not None and len(spectra) >= limit_spectra:
                        break
                    record = build_spectrum(
                        row,
                        context,
                        license=license,
                        drop_predicted=drop_predicted,
                        warnings=warnings,
                    )
                    if record is None:
                        continue
                    if record.spectrum_id in seen_spectra:
                        base = record.spectrum_id
                        suffix = 2
                        while f"{base}#{suffix}" in seen_spectra:
                            suffix += 1
                        record.spectrum_id = f"{base}#{suffix}"
                    seen_spectra.add(record.spectrum_id)
                    spectra.append(record)
                    source_database_counts[
                        sl._text(row.get("source_database", "")) or "unknown"
                    ] += 1

    out_dir.mkdir(parents=True, exist_ok=True)
    source_versions = {
        sl._text(info.get("database_version", "")) for info in export_infos if sl._text(info.get("database_version", ""))
    }
    manifest_version = source_version or (
        next(iter(source_versions)) if len(source_versions) == 1 else "mixed"
    )
    input_info = {
        "kind": "tidymass-export",
        "exports": export_infos,
        "objects": [info.get("object_name", "") for info in export_infos],
    }
    result: dict[str, Any] = {
        "objects": len(export_infos),
        "spectra": len(spectra),
        "compounds": len(compounds),
    }
    if not skip_spectra:
        result["spectra_manifest"] = sl.write_library(
            spectra,
            out_dir,
            source="tidymass",
            source_version=manifest_version,
            license=license,
            input_info=input_info,
            write_peaks=write_peaks,
            notes=(
                "Converted from tidymass/metid databaseClass via "
                "scripts/export_tidymass_library.R; metid namespace was not loaded."
            ),
        )
        result["spectra_validation"] = sl.validate_library_tsv(out_dir / "library-spectra.tsv")
        if result["spectra_validation"]["invalid"]:
            raise TidymassAdapterError(
                "canonical spectra validation failed: "
                + "; ".join(result["spectra_validation"]["invalid"][:10])
            )
    if not skip_compounds:
        result["compound_manifest"] = cl.write_compounds(
            compounds,
            out_dir,
            source="tidymass",
            source_version=manifest_version,
            license=license,
            input_info=input_info,
            notes=(
                "Converted from tidymass/metid databaseClass via "
                "scripts/export_tidymass_library.R; metid namespace was not loaded."
            ),
        )
        result["compound_validation"] = cl.validate_compound_tsv(out_dir / "library-compounds.tsv")
        if result["compound_validation"]["invalid"]:
            raise TidymassAdapterError(
                "canonical compound validation failed: "
                + "; ".join(result["compound_validation"]["invalid"][:10])
            )

    adapter_manifest = {
        "adapter": "scripts/tidymass_adapter.py",
        "adapter_version": ADAPTER_VERSION,
        "exporter": "scripts/export_tidymass_library.R",
        "exporter_version": EXPORTER_VERSION,
        "created_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "input": input_info,
        "counts": {
            "objects": len(export_infos),
            "spectra": len(spectra),
            "compounds": len(compounds),
            "by_source_database": dict(source_database_counts) if not skip_spectra else {},
        },
        "warnings": warnings[:2000],
        "warnings_total": len(warnings),
        "canonical": {
            "spectra": "library-spectra.tsv" if not skip_spectra else None,
            "spectra_manifest": "library-manifest.json" if not skip_spectra else None,
            "compounds": "library-compounds.tsv" if not skip_compounds else None,
            "compound_manifest": "library-compound-manifest.json" if not skip_compounds else None,
        },
    }
    manifest_path = out_dir / "tidymass-adapter-manifest.json"
    manifest_path.write_text(
        json.dumps(adapter_manifest, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    result["adapter_manifest"] = str(manifest_path)
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    convert = sub.add_parser("convert", help="convert .rda/.rds or an existing tidymass export")
    convert.add_argument("--input", required=True, help=".rda/.rds, a directory of them, or an export directory")
    convert.add_argument("--out-dir", required=True)
    convert.add_argument("--source-version", default="")
    convert.add_argument("--license", default="tidymass converted library; verify upstream licences")
    convert.add_argument("--object", default=None, help="object name inside a multi-object .rda")
    convert.add_argument("--rscript", default=None, help="Rscript executable (default: PATH)")
    convert.add_argument(
        "--export-script",
        default=str(Path(__file__).with_name("export_tidymass_library.R")),
    )
    convert.add_argument(
        "--intermediate-dir",
        default=None,
        help="where to keep flat R exports (default: <out-dir>/tidymass-export)",
    )
    convert.add_argument("--force-export", action="store_true", help="re-run R even if an export exists")
    convert.add_argument("--rscript-timeout", type=int, default=3600)
    convert.add_argument("--limit-spectra", type=int, default=None)
    convert.add_argument("--limit-compounds", type=int, default=None)
    convert.add_argument("--drop-predicted", action="store_true")
    convert.add_argument("--skip-spectra", action="store_true")
    convert.add_argument("--skip-compounds", action="store_true")
    convert.add_argument("--write-peaks", action="store_true")
    convert.add_argument("--no-keep-intermediate", action="store_true")

    validate = sub.add_parser("validate", help="validate the canonical outputs")
    validate.add_argument("--input", required=True, help="output directory")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = _build_parser()
    args = parser.parse_args(argv)
    if args.command == "validate":
        out_dir = Path(args.input).expanduser().resolve()
        result: dict[str, Any] = {}
        spectra_path = out_dir / "library-spectra.tsv"
        compounds_path = out_dir / "library-compounds.tsv"
        if spectra_path.exists():
            result["spectra"] = sl.validate_library_tsv(spectra_path)
        if compounds_path.exists():
            result["compounds"] = cl.validate_compound_tsv(compounds_path)
        if not result:
            parser.error(f"no canonical library tables in {out_dir}")
        print(json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True))
        return 0 if all(not item.get("invalid") for item in result.values()) else 1

    out_dir = Path(args.out_dir).expanduser().resolve()
    input_path = Path(args.input).expanduser().resolve()
    log: list[dict[str, Any]] = []
    warnings: list[str] = []
    temp_dir: Path | None = None
    input_is_export = input_path.is_dir() and (input_path / EXPORT_INFO).exists()
    if args.no_keep_intermediate and not input_is_export and not args.intermediate_dir:
        temp_dir = Path(tempfile.mkdtemp(prefix="tidymass-export-"))
        args.intermediate_dir = str(temp_dir)
    try:
        export_dirs = _collect_export_dirs(input_path, args, log)
        if args.skip_spectra and args.skip_compounds:
            parser.error("--skip-spectra and --skip-compounds cannot both be set")
        result = convert_exports(
            export_dirs,
            out_dir,
            license=args.license,
            source_version=args.source_version,
            limit_spectra=args.limit_spectra,
            limit_compounds=args.limit_compounds,
            drop_predicted=args.drop_predicted,
            skip_spectra=args.skip_spectra,
            skip_compounds=args.skip_compounds,
            write_peaks=args.write_peaks,
            warnings=warnings,
        )
        result["export_log"] = log
        print(json.dumps(result, ensure_ascii=False, indent=2, sort_keys=True, default=str))
        return 0
    except (TidymassAdapterError, OSError, ValueError, csv.Error) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1
    finally:
        if temp_dir is not None:
            shutil.rmtree(temp_dir, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())
