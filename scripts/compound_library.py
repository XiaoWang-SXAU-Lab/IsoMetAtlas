#!/usr/bin/env python3
"""Canonical MS1-level compound metadata and source converters.

PlantCyc, KEGG COMPOUND and KNApSAcK are **compound metadata** resources:
they provide names, formulas, exact/monoisotopic masses and identifiers, not
MS/MS spectra. They are kept in a separate canonical table from the MS2
spectral libraries so that MS1 exact-mass candidate search and MS2 library
matching can be joined explicitly.

Canonical output:

``library-compounds.tsv``
    one row per compound record;
``library-compound-manifest.json``
    source, version, licence, input fingerprint, counts and output hashes.

Supported inputs:

- KNApSAcK CSV/TSV (ToyoDB export or the community ``Knapsack__V1_1.csv``);
- KEGG COMPOUND flat-file records (REST ``/get`` output or a bulk flat file);
- PlantCyc ``compounds.dat`` / Pathway Tools compound flat file.

The MS1 table is deliberately not merged into ``library-spectra.tsv``. Join
keys are InChIKey first, then source IDs (KEGG/PubChem/CAS), then
formula + exact mass within tolerance.
"""

from __future__ import annotations

import argparse
import csv
import hashlib
import json
import math
import re
import sys
import zipfile
from collections import Counter
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable, Iterator

sys.path.insert(0, str(Path(__file__).resolve().parent))
from spectral_library import _float, _split_records, _text, input_fingerprint  # noqa: E402

COMPOUND_SCHEMA_VERSION = "1.0"
CONVERTER_VERSION = "0.1.0"
MASS_TYPES = {"monoisotopic", "average", "unknown"}

COMPOUND_COLUMNS = [
    "schema_version",
    "compound_id",
    "source",
    "source_version",
    "source_record_id",
    "compound_name",
    "synonyms",
    "formula",
    "exact_mass",
    "mass_type",
    "mass_source",
    "inchikey",
    "smiles",
    "inchi",
    "cas",
    "pubchem_id",
    "kegg_id",
    "chebi_id",
    "hmdb_id",
    "links",
    "compound_class",
    "pathways",
    "taxonomy",
    "license",
    "source_url",
    "flags",
    "metadata_json",
]


class CompoundFormatError(ValueError):
    """Raised when a compound record cannot be normalized safely."""


@dataclass
class CompoundRecord:
    compound_id: str
    source: str
    source_version: str = ""
    source_record_id: str = ""
    compound_name: str = ""
    synonyms: list[str] = field(default_factory=list)
    formula: str = ""
    exact_mass: float | None = None
    mass_type: str = "unknown"
    mass_source: str = ""
    inchikey: str = ""
    smiles: str = ""
    inchi: str = ""
    cas: str = ""
    pubchem_id: str = ""
    kegg_id: str = ""
    chebi_id: str = ""
    hmdb_id: str = ""
    links: dict[str, str] = field(default_factory=dict)
    compound_class: str = ""
    pathways: list[str] = field(default_factory=list)
    taxonomy: list[str] = field(default_factory=list)
    license: str = ""
    source_url: str = ""
    flags: list[str] = field(default_factory=list)
    metadata: dict[str, Any] = field(default_factory=dict)

    def finalize(self) -> "CompoundRecord":
        self.compound_id = _text(self.compound_id)
        self.source = _text(self.source).lower()
        self.source_version = _text(self.source_version)
        self.source_record_id = _text(self.source_record_id)
        self.compound_name = _text(self.compound_name)
        self.synonyms = _unique([_text(item) for item in self.synonyms])
        self.formula = normalize_formula(self.formula)
        self.mass_type = _text(self.mass_type).lower() or "unknown"
        self.mass_source = _text(self.mass_source)
        self.inchikey = _text(self.inchikey)
        self.smiles = _text(self.smiles)
        self.inchi = _text(self.inchi)
        self.cas = _text(self.cas)
        self.pubchem_id = _text(self.pubchem_id)
        self.kegg_id = _text(self.kegg_id)
        self.chebi_id = _text(self.chebi_id)
        self.hmdb_id = _text(self.hmdb_id)
        self.links = {str(k).strip(): _text(v) for k, v in self.links.items() if _text(v)}
        self.compound_class = _text(self.compound_class)
        self.pathways = _unique([_text(item) for item in self.pathways])
        self.taxonomy = _unique([_text(item) for item in self.taxonomy])
        self.license = _text(self.license)
        self.source_url = _text(self.source_url)
        if not self.formula:
            self.flags.append("missing_formula")
        if self.exact_mass is None:
            self.flags.append("missing_exact_mass")
        if not self.inchikey:
            self.flags.append("missing_inchikey")
        if self.mass_type == "unknown":
            self.flags.append("mass_type_unknown")
        self.flags = _unique(self.flags)
        return self

    def validate(self) -> None:
        if not self.compound_id:
            raise CompoundFormatError("compound_id is required")
        if not self.source:
            raise CompoundFormatError(f"{self.compound_id}: source is required")
        if self.mass_type not in MASS_TYPES:
            raise CompoundFormatError(
                f"{self.compound_id}: invalid mass_type {self.mass_type!r}"
            )
        if self.exact_mass is not None and (
            not math.isfinite(self.exact_mass) or self.exact_mass <= 0
        ):
            raise CompoundFormatError(
                f"{self.compound_id}: invalid exact_mass {self.exact_mass!r}"
            )
        if self.formula and not re.fullmatch(r"[A-Za-z0-9+\-(). ]+", self.formula):
            raise CompoundFormatError(
                f"{self.compound_id}: suspicious formula {self.formula!r}"
            )

    def to_row(self) -> dict[str, str]:
        return {
            "schema_version": COMPOUND_SCHEMA_VERSION,
            "compound_id": self.compound_id,
            "source": self.source,
            "source_version": self.source_version,
            "source_record_id": self.source_record_id,
            "compound_name": self.compound_name,
            "synonyms": json.dumps(self.synonyms, ensure_ascii=False),
            "formula": self.formula,
            "exact_mass": "" if self.exact_mass is None else repr(self.exact_mass),
            "mass_type": self.mass_type,
            "mass_source": self.mass_source,
            "inchikey": self.inchikey,
            "smiles": self.smiles,
            "inchi": self.inchi,
            "cas": self.cas,
            "pubchem_id": self.pubchem_id,
            "kegg_id": self.kegg_id,
            "chebi_id": self.chebi_id,
            "hmdb_id": self.hmdb_id,
            "links": json.dumps(self.links, ensure_ascii=False, sort_keys=True),
            "compound_class": self.compound_class,
            "pathways": json.dumps(self.pathways, ensure_ascii=False),
            "taxonomy": json.dumps(self.taxonomy, ensure_ascii=False),
            "license": self.license,
            "source_url": self.source_url,
            "flags": ";".join(self.flags),
            "metadata_json": json.dumps(
                self.metadata, ensure_ascii=False, sort_keys=True, separators=(",", ":")
            ),
        }


def _unique(items: Iterable[str]) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for item in items:
        if item and item not in seen:
            seen.add(item)
            out.append(item)
    return out


def normalize_formula(value: Any) -> str:
    text = _text(value)
    if not text:
        return ""
    pairs = re.findall(r"\(([A-Z][a-z]?)\s+(\d+)\)", text)
    if pairs:
        return "".join(element + (count if count != "1" else "") for element, count in pairs)
    return re.sub(r"\s+", "", text)


def _pick(row: dict[str, Any], keys: Iterable[str]) -> str:
    lowered = {str(k).strip().lower().replace(" ", "_").replace("-", "_"): v for k, v in row.items()}
    for key in keys:
        key = key.lower().replace(" ", "_").replace("-", "_")
        if key in lowered and _text(lowered[key]):
            return _text(lowered[key])
    return ""


def _split_names(value: str) -> list[str]:
    if not value:
        return []
    return _unique(part.strip() for part in re.split(r"\s*[;,]\s*", value) if part.strip())


def _read_delimited(path: Path) -> Iterator[dict[str, str]]:
    text = path.read_text(encoding="utf-8-sig", errors="replace")
    first = next((line for line in text.splitlines() if line.strip()), "")
    delimiter = "\t" if "\t" in first else ","
    reader = csv.DictReader(text.splitlines(), delimiter=delimiter)
    for row in reader:
        yield {str(k): ("" if v is None else v) for k, v in row.items() if k is not None}


# ---------------------------------------------------------------------------
# KNApSAcK
# ---------------------------------------------------------------------------


def parse_knapsack(
    path: Path, *, license: str = "", source_version: str = ""
) -> Iterator[CompoundRecord]:
    for index, row in enumerate(_read_delimited(path)):
        record_id = _pick(row, ["knapsack_id", "c_id", "entry", "id"])
        if not record_id:
            record_id = f"row{index + 1}"
        name = _pick(row, ["compound_name", "metabolite", "name", "compound"])
        names = _split_names(name)
        formula = _pick(row, ["molecular_formula", "formula", "chemical_formula"])
        exact_text = _pick(row, ["exact_mass", "monoisotopic_mass", "monoisotopic_mw"])
        mw_text = _pick(row, ["molecular_weight", "average_mass", "mw", "mass"])
        exact_mass = _float(exact_text) if exact_text else _float(mw_text)
        if exact_text:
            mass_type, mass_source = "monoisotopic", "reported exact_mass"
        elif mw_text:
            mass_type, mass_source = "unknown", "reported molecular weight; type unknown"
        else:
            mass_type, mass_source = "unknown", ""
        inchikey = _pick(row, ["inchikey", "inchi_key"])
        links = {}
        cas = _pick(row, ["cas", "cas_rn", "cas_number"])
        if cas:
            links["CAS"] = cas
        for key in ("pubchem", "kegg", "chebi", "hmdb"):
            value = _pick(row, [key, f"{key}_id"])
            if value:
                links[key.upper()] = value
        taxonomy = []
        for key in ("organism", "species", "kingdom", "family", "genus"):
            value = _pick(row, [key])
            if value:
                taxonomy.extend(_split_names(value))
        compound = CompoundRecord(
            compound_id=f"knapsack:{record_id}",
            source="knapsack",
            source_version=source_version,
            source_record_id=record_id,
            compound_name=names[0] if names else "",
            synonyms=names[1:],
            formula=formula,
            exact_mass=exact_mass,
            mass_type=mass_type,
            mass_source=mass_source,
            inchikey=inchikey,
            smiles=_pick(row, ["smiles"]),
            inchi=_pick(row, ["inchi"]),
            cas=cas,
            pubchem_id=links.get("PUBCHEM", ""),
            kegg_id=links.get("KEGG", ""),
            chebi_id=links.get("CHEBI", ""),
            hmdb_id=links.get("HMDB", ""),
            links=links,
            compound_class=_pick(row, ["compound_class", "class"]),
            taxonomy=taxonomy,
            license=license,
            source_url="https://www.knapsackfamily.com/knapsack_core/",
            flags=[] if names else ["missing_compound_name"],
            metadata={"row": row},
        )
        yield compound.finalize()


# ---------------------------------------------------------------------------
# KEGG COMPOUND flat files
# ---------------------------------------------------------------------------


def _split_kegg_records(text: str) -> list[str]:
    records: list[str] = []
    current: list[str] = []
    for line in text.splitlines():
        if line.strip() == "///":
            records.append("\n".join(current))
            current = []
        else:
            current.append(line)
    if "\n".join(current).strip():
        records.append("\n".join(current))
    return records


def _parse_kegg_fields(block: str) -> dict[str, list[str]]:
    fields: dict[str, list[str]] = {}
    current = ""
    for line in block.splitlines():
        if not line.strip():
            continue
        if line.startswith((" ", "\t")) and current:
            fields[current].append(line.strip())
            continue
        match = re.match(r"^([A-Z_]+)\s+(.*)$", line)
        if match:
            current = match.group(1)
            fields.setdefault(current, []).append(match.group(2).strip())
    return fields


def parse_kegg(
    path: Path, *, license: str = "", source_version: str = ""
) -> Iterator[CompoundRecord]:
    text = path.read_text(encoding="utf-8-sig", errors="replace")
    for block in _split_kegg_records(text):
        fields = _parse_kegg_fields(block)
        entry_values = fields.get("ENTRY", [])
        if not entry_values:
            continue
        record_id = entry_values[0].split()[0]
        names = []
        for value in fields.get("NAME", []):
            names.extend(_split_names(value))
        formula = normalize_formula(fields.get("FORMULA", [""])[0])
        exact_mass = _float(fields.get("EXACT_MASS", [""])[0])
        mol_weight = _float(fields.get("MOL_WEIGHT", [""])[0])
        if exact_mass is not None:
            mass_type, mass_source = "monoisotopic", "KEGG EXACT_MASS"
        elif mol_weight is not None:
            exact_mass, mass_type, mass_source = (
                mol_weight,
                "average",
                "KEGG MOL_WEIGHT",
            )
        else:
            mass_type, mass_source = "unknown", ""
        links: dict[str, str] = {"KEGG": record_id}
        for value in fields.get("DBLINKS", []):
            for part in re.split(r"\s*;\s*", value):
                match = re.match(r"^([A-Za-z0-9_]+):\s*(.+)$", part)
                if match:
                    links[match.group(1).upper()] = match.group(2).strip()
        pathways = []
        for value in fields.get("PATHWAY", []):
            pathways.append(value.strip())
        compound = CompoundRecord(
            compound_id=f"kegg:{record_id}",
            source="kegg",
            source_version=source_version,
            source_record_id=record_id,
            compound_name=names[0] if names else "",
            synonyms=names[1:],
            formula=formula,
            exact_mass=exact_mass,
            mass_type=mass_type,
            mass_source=mass_source,
            cas=links.get("CAS", ""),
            pubchem_id=links.get("PUBCHEM", ""),
            kegg_id=record_id,
            chebi_id=links.get("CHEBI", ""),
            hmdb_id=links.get("HMDB", ""),
            links=links,
            pathways=pathways,
            license=license,
            source_url=f"https://www.kegg.jp/entry/{record_id}",
            flags=[] if names else ["missing_compound_name"],
            metadata={"fields": fields},
        )
        yield compound.finalize()


# ---------------------------------------------------------------------------
# PlantCyc / Pathway Tools compounds.dat
# ---------------------------------------------------------------------------


def _parse_attribute_records(text: str, terminators: set[str]) -> Iterator[dict[str, list[str]]]:
    fields: dict[str, list[str]] = {}
    current = ""
    for line in text.splitlines():
        stripped = line.strip()
        if stripped in terminators:
            if fields:
                yield fields
            fields, current = {}, ""
            continue
        if not stripped or stripped.startswith("#"):
            continue
        match = re.match(r"^([A-Za-z0-9_-]+)\s+-\s*(.*)$", stripped)
        if match:
            current = match.group(1).upper()
            fields.setdefault(current, []).append(match.group(2).strip())
            continue
        if current:
            fields[current].append(stripped)
    if fields:
        yield fields


def _plantcyc_formula(values: list[str]) -> str:
    return normalize_formula(" ".join(values))


def _plantcyc_links(values: list[str]) -> dict[str, str]:
    links: dict[str, str] = {}
    for value in values:
        for match in re.finditer(r"\(([A-Za-z0-9_-]+)\s+([^)]+)\)", value):
            key = match.group(1).strip().upper()
            links[key] = match.group(2).strip()
    return links


def parse_plantcyc(
    path: Path, *, license: str = "", source_version: str = ""
) -> Iterator[CompoundRecord]:
    paths = []
    if path.is_dir():
        paths = sorted(path.rglob("*.dat"))
    elif path.suffix.lower() == ".zip":
        with zipfile.ZipFile(path) as archive:
            for name in sorted(archive.namelist()):
                if name.lower().endswith(".dat"):
                    text = archive.read(name).decode("utf-8", "replace")
                    for record in _parse_plantcyc_text(text, license, source_version):
                        yield record
            return
    else:
        paths = [path]
    for file in paths:
        text = file.read_text(encoding="utf-8-sig", errors="replace")
        yield from _parse_plantcyc_text(text, license, source_version)


def _parse_plantcyc_text(
    text: str, license: str, source_version: str
) -> Iterator[CompoundRecord]:
    for fields in _parse_attribute_records(text, {"//", "///"}):
        record_id = (fields.get("UNIQUE-ID") or [""])[0]
        if not record_id:
            continue
        names = []
        for value in fields.get("COMMON-NAME", []):
            names.extend(_split_names(value))
        synonyms = []
        for value in fields.get("SYNONYMS", []):
            synonyms.extend(_split_names(value))
        formula = _plantcyc_formula(fields.get("CHEMICAL-FORMULA", []))
        mono = _float((fields.get("MONOISOTOPIC-MW") or [""])[0])
        average = _float((fields.get("MOLECULAR-WEIGHT") or [""])[0])
        if mono is not None:
            exact_mass, mass_type, mass_source = mono, "monoisotopic", "MONOISOTOPIC-MW"
        elif average is not None:
            exact_mass, mass_type, mass_source = average, "average", "MOLECULAR-WEIGHT"
        else:
            exact_mass, mass_type, mass_source = None, "unknown", ""
        links = _plantcyc_links(fields.get("DBLINKS", []))
        inchikey = ""
        for key in ("INCHI-KEY", "INCHIKEY", "INCHI_KEY"):
            if fields.get(key):
                inchikey = _text(fields[key][0])
                break
        pathways = []
        for key in ("PATHWAYS", "IN-PATHWAY"):
            pathways.extend(_text(value) for value in fields.get(key, []))
        compound = CompoundRecord(
            compound_id=f"plantcyc:{record_id}",
            source="plantcyc",
            source_version=source_version,
            source_record_id=record_id,
            compound_name=names[0] if names else "",
            synonyms=synonyms,
            formula=formula,
            exact_mass=exact_mass,
            mass_type=mass_type,
            mass_source=mass_source,
            inchikey=inchikey,
            smiles=_text((fields.get("SMILES") or [""])[0]),
            inchi=_text((fields.get("INCHI") or [""])[0]),
            cas=links.get("CAS", ""),
            pubchem_id=links.get("PUBCHEM", ""),
            kegg_id=links.get("KEGG", ""),
            chebi_id=links.get("CHEBI", ""),
            hmdb_id=links.get("HMDB", ""),
            links=links,
            compound_class="; ".join(fields.get("TYPES", [])),
            pathways=pathways,
            taxonomy=fields.get("SPECIES", []),
            license=license,
            source_url="",
            flags=[] if names else ["missing_compound_name"],
            metadata={"fields": fields},
        )
        yield compound.finalize()


# ---------------------------------------------------------------------------
# Writer / validator
# ---------------------------------------------------------------------------


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def write_compounds(
    records: Iterable[CompoundRecord],
    out_dir: Path,
    *,
    source: str,
    source_version: str = "",
    license: str = "",
    input_info: dict[str, Any] | None = None,
    notes: str = "",
) -> dict[str, Any]:
    out_dir.mkdir(parents=True, exist_ok=True)
    rows = sorted((record.finalize() for record in records), key=lambda r: r.compound_id)
    seen: set[str] = set()
    for record in rows:
        record.validate()
        if record.compound_id in seen:
            raise CompoundFormatError(f"duplicate compound_id: {record.compound_id}")
        seen.add(record.compound_id)
    path = out_dir / "library-compounds.tsv"
    with path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=COMPOUND_COLUMNS, delimiter="\t")
        writer.writeheader()
        for record in rows:
            writer.writerow(record.to_row())
    manifest = {
        "schema_version": COMPOUND_SCHEMA_VERSION,
        "converter_version": CONVERTER_VERSION,
        "created_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "source": source,
        "source_version": source_version,
        "license": license,
        "notes": notes,
        "input": input_info or {},
        "compounds": len(rows),
        "by_source": dict(Counter(record.source for record in rows)),
        "by_mass_type": dict(Counter(record.mass_type for record in rows)),
        "with_formula": sum(bool(record.formula) for record in rows),
        "with_exact_mass": sum(record.exact_mass is not None for record in rows),
        "with_inchikey": sum(bool(record.inchikey) for record in rows),
        "with_kegg_id": sum(bool(record.kegg_id) for record in rows),
        "with_pubchem_id": sum(bool(record.pubchem_id) for record in rows),
        "with_cas": sum(bool(record.cas) for record in rows),
        "outputs": {
            "library_compounds": {
                "path": path.name,
                "bytes": path.stat().st_size,
                "sha256": _sha256(path),
            }
        },
    }
    manifest_path = out_dir / "library-compound-manifest.json"
    manifest_path.write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    return manifest


def validate_compound_tsv(path: Path) -> dict[str, Any]:
    with path.open(encoding="utf-8", newline="") as handle:
        reader = csv.DictReader(handle, delimiter="\t")
        missing = set(COMPOUND_COLUMNS) - set(reader.fieldnames or [])
        if missing:
            raise CompoundFormatError(f"{path}: missing columns: {sorted(missing)}")
        count = 0
        bad: list[str] = []
        for row in reader:
            count += 1
            try:
                CompoundRecord(
                    compound_id=row["compound_id"],
                    source=row["source"],
                    formula=row["formula"],
                    exact_mass=float(row["exact_mass"]) if row["exact_mass"] else None,
                    mass_type=row["mass_type"],
                ).validate()
            except (ValueError, CompoundFormatError) as exc:
                bad.append(f"{row.get('compound_id', '?')}: {exc}")
    return {"compounds": count, "invalid": bad}


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def _iter_source(
    source: str,
    path: Path,
    *,
    license: str,
    source_version: str,
) -> Iterator[CompoundRecord]:
    if source == "knapsack":
        yield from parse_knapsack(path, license=license, source_version=source_version)
    elif source == "kegg":
        files = sorted(p for p in path.rglob("*") if p.is_file()) if path.is_dir() else [path]
        for file in files:
            yield from parse_kegg(file, license=license, source_version=source_version)
    elif source == "plantcyc":
        yield from parse_plantcyc(path, license=license, source_version=source_version)
    else:
        raise CompoundFormatError(f"unknown compound source: {source}")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    convert = sub.add_parser("convert", help="convert an MS1 compound table")
    convert.add_argument("--source", required=True, choices=["knapsack", "kegg", "plantcyc"])
    convert.add_argument("--input", required=True, type=Path)
    convert.add_argument("--out-dir", required=True, type=Path)
    convert.add_argument("--source-version", default="")
    convert.add_argument("--license", default="")
    convert.add_argument("--limit", type=int, default=0)
    convert.add_argument("--hash-inputs", action="store_true")
    convert.add_argument("--notes", default="")

    validate = sub.add_parser("validate", help="validate a canonical compound TSV")
    validate.add_argument("--input", required=True, type=Path)

    args = parser.parse_args(argv)
    if args.command == "validate":
        result = validate_compound_tsv(args.input)
        print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0 if not result["invalid"] else 1

    input_path: Path = args.input
    if not input_path.exists():
        parser.error(f"input does not exist: {input_path}")
    records = _iter_source(
        args.source,
        input_path,
        license=args.license,
        source_version=args.source_version,
    )
    if args.limit:
        records = (record for index, record in enumerate(records) if index < args.limit)
    manifest = write_compounds(
        records,
        args.out_dir,
        source=args.source,
        source_version=args.source_version,
        license=args.license,
        input_info=input_fingerprint(input_path, hash_contents=args.hash_inputs),
        notes=args.notes,
    )
    print(json.dumps(manifest, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
