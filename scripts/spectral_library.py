#!/usr/bin/env python3
"""Canonical spectral-library schema and source converters.

This module defines one language-neutral record model for public MS/MS
libraries. It is intentionally a preparation layer: it does not score spectra
or make metabolite annotations. The Rust annotation engine will read the
canonical table produced here.

Canonical files written by ``convert``:

``library-spectra.tsv``
    One row per spectrum. Peaks are a space-separated ``mz:intensity`` list.
``library-peaks.tsv`` (optional)
    Long peak table for inspection.
``library-manifest.json``
    Schema version, source, license, counts and hashes.

Supported inputs:

- HMDB MS/MS XML (one spectrum per file, usually a ZIP of XML files);
- GNPS MGF (public library MGF; metadata keys are embedded);
- MassBank text records (``Tag: value`` records separated by ``//``);
- MoNA JSON (array or JSON Lines) and MSP;
- generic MSP.

The canonical model is source-neutral. Source-specific fields that do not map
to a column are kept in ``metadata_json``; they are never silently dropped.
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
import xml.etree.ElementTree as ET

SCHEMA_VERSION = "1.0"
CONVERTER_VERSION = "0.1.0"

POLARITIES = {"positive", "negative", "unknown"}
SPECTRUM_TYPES = {"experimental", "predicted", "in_silico", "unknown"}
INTENSITY_SCALES = {"raw", "relative_100", "relative_999", "unknown"}

COLUMNS = [
    "schema_version",
    "spectrum_id",
    "source",
    "source_version",
    "source_record_id",
    "compound_id",
    "compound_name",
    "formula",
    "exact_mass",
    "inchikey",
    "smiles",
    "inchi",
    "adduct",
    "polarity",
    "charge",
    "precursor_mz",
    "precursor_mz_type",
    "collision_energy",
    "collision_energy_unit",
    "instrument",
    "instrument_type",
    "ms_level",
    "spectrum_type",
    "intensity_scale",
    "num_peaks",
    "peaks",
    "splash",
    "license",
    "source_url",
    "quality",
    "flags",
    "metadata_json",
]


class LibraryFormatError(ValueError):
    """Raised when an input record cannot be normalized safely."""


@dataclass
class Peak:
    mz: float
    intensity: float

    def validate(self) -> None:
        if not math.isfinite(self.mz) or self.mz <= 0:
            raise LibraryFormatError(f"invalid peak m/z: {self.mz!r}")
        if not math.isfinite(self.intensity) or self.intensity < 0:
            raise LibraryFormatError(f"invalid peak intensity: {self.intensity!r}")


@dataclass
class LibrarySpectrum:
    """One library spectrum in the canonical model.

    ``precursor_mz`` may be absent (notably HMDB spectrum XML does not carry
    it). Consumers must check ``precursor_mz_type`` and the ``flags`` list
    instead of treating missing as zero.
    """

    spectrum_id: str
    source: str
    source_version: str = ""
    source_record_id: str = ""
    compound_id: str = ""
    compound_name: str = ""
    formula: str = ""
    exact_mass: float | None = None
    inchikey: str = ""
    smiles: str = ""
    inchi: str = ""
    adduct: str = ""
    polarity: str = "unknown"
    charge: int | None = None
    precursor_mz: float | None = None
    precursor_mz_type: str = "missing"
    collision_energy: float | None = None
    collision_energy_unit: str = ""
    instrument: str = ""
    instrument_type: str = ""
    ms_level: int | None = 2
    spectrum_type: str = "unknown"
    intensity_scale: str = "unknown"
    peaks: list[Peak] = field(default_factory=list)
    splash: str = ""
    license: str = ""
    source_url: str = ""
    quality: str = ""
    flags: list[str] = field(default_factory=list)
    metadata: dict[str, Any] = field(default_factory=dict)

    def finalize(self) -> "LibrarySpectrum":
        self.spectrum_id = _text(self.spectrum_id)
        self.source = _text(self.source).lower()
        self.source_version = _text(self.source_version)
        self.source_record_id = _text(self.source_record_id)
        self.compound_id = _text(self.compound_id)
        self.compound_name = _text(self.compound_name)
        self.formula = _text(self.formula)
        self.inchikey = _text(self.inchikey)
        self.smiles = _text(self.smiles)
        self.inchi = _text(self.inchi)
        self.adduct = normalize_adduct(self.adduct)
        self.polarity = normalize_polarity(self.polarity)
        if self.polarity == "unknown" and self.adduct:
            self.polarity = polarity_from_adduct(self.adduct)
        if self.charge is None and self.adduct:
            self.charge = charge_from_adduct(self.adduct)
        self.precursor_mz_type = _text(self.precursor_mz_type).lower() or "missing"
        self.collision_energy_unit = _text(self.collision_energy_unit)
        self.instrument = _text(self.instrument)
        self.instrument_type = _text(self.instrument_type)
        self.spectrum_type = _text(self.spectrum_type).lower() or "unknown"
        self.intensity_scale = _text(self.intensity_scale).lower() or "unknown"
        self.splash = _text(self.splash)
        self.license = _text(self.license)
        self.source_url = _text(self.source_url)
        self.quality = _text(self.quality)
        self.peaks = sorted(self.peaks, key=lambda p: p.mz)
        self.flags = sorted(set(_text(f) for f in self.flags if _text(f)))
        if self.precursor_mz is None:
            self.flags.append("missing_precursor_mz")
        if not self.adduct:
            self.flags.append("missing_adduct")
        if self.polarity == "unknown":
            self.flags.append("unknown_polarity")
        if self.spectrum_type == "predicted":
            self.flags.append("predicted_spectrum")
        if self.spectrum_type == "in_silico":
            self.flags.append("in_silico_spectrum")
        self.flags = sorted(set(self.flags))
        return self

    def validate(self) -> None:
        if not self.spectrum_id:
            raise LibraryFormatError("spectrum_id is required")
        if not self.source:
            raise LibraryFormatError(f"{self.spectrum_id}: source is required")
        if self.polarity not in POLARITIES:
            raise LibraryFormatError(f"{self.spectrum_id}: invalid polarity {self.polarity!r}")
        if self.spectrum_type not in SPECTRUM_TYPES:
            raise LibraryFormatError(
                f"{self.spectrum_id}: invalid spectrum_type {self.spectrum_type!r}"
            )
        if self.intensity_scale not in INTENSITY_SCALES:
            raise LibraryFormatError(
                f"{self.spectrum_id}: invalid intensity_scale {self.intensity_scale!r}"
            )
        if self.precursor_mz is not None:
            if not math.isfinite(self.precursor_mz) or self.precursor_mz <= 0:
                raise LibraryFormatError(
                    f"{self.spectrum_id}: invalid precursor_mz {self.precursor_mz!r}"
                )
        if self.exact_mass is not None and (
            not math.isfinite(self.exact_mass) or self.exact_mass <= 0
        ):
            raise LibraryFormatError(f"{self.spectrum_id}: invalid exact_mass {self.exact_mass!r}")
        if not self.peaks:
            raise LibraryFormatError(f"{self.spectrum_id}: no peaks")
        for peak in self.peaks:
            peak.validate()
        if self.charge is not None and not isinstance(self.charge, int):
            raise LibraryFormatError(f"{self.spectrum_id}: charge must be int or null")

    def to_row(self) -> dict[str, str]:
        peaks = " ".join(
            f"{peak.mz:.6f}:{peak.intensity:.10g}" for peak in self.peaks
        )
        return {
            "schema_version": SCHEMA_VERSION,
            "spectrum_id": self.spectrum_id,
            "source": self.source,
            "source_version": self.source_version,
            "source_record_id": self.source_record_id,
            "compound_id": self.compound_id,
            "compound_name": self.compound_name,
            "formula": self.formula,
            "exact_mass": "" if self.exact_mass is None else repr(self.exact_mass),
            "inchikey": self.inchikey,
            "smiles": self.smiles,
            "inchi": self.inchi,
            "adduct": self.adduct,
            "polarity": self.polarity,
            "charge": "" if self.charge is None else str(self.charge),
            "precursor_mz": "" if self.precursor_mz is None else repr(self.precursor_mz),
            "precursor_mz_type": self.precursor_mz_type,
            "collision_energy": (
                "" if self.collision_energy is None else repr(self.collision_energy)
            ),
            "collision_energy_unit": self.collision_energy_unit,
            "instrument": self.instrument,
            "instrument_type": self.instrument_type,
            "ms_level": "" if self.ms_level is None else str(self.ms_level),
            "spectrum_type": self.spectrum_type,
            "intensity_scale": self.intensity_scale,
            "num_peaks": str(len(self.peaks)),
            "peaks": peaks,
            "splash": self.splash,
            "license": self.license,
            "source_url": self.source_url,
            "quality": self.quality,
            "flags": ";".join(self.flags),
            "metadata_json": json.dumps(
                self.metadata, ensure_ascii=False, sort_keys=True, separators=(",", ":")
            ),
        }


# ---------------------------------------------------------------------------
# Normalization helpers
# ---------------------------------------------------------------------------


def _text(value: Any) -> str:
    if value is None:
        return ""
    text = str(value).strip()
    return "" if text.lower() in {"nil", "n/a", "na", "none", "null"} else text


def _float(value: Any) -> float | None:
    text = _text(value).replace("–", "-").replace("−", "-")
    if not text:
        return None
    try:
        return float(text)
    except ValueError:
        return None


def _int(value: Any) -> int | None:
    number = _float(value)
    if number is None or not math.isfinite(number) or number != int(number):
        return None
    return int(number)


def normalize_polarity(value: Any) -> str:
    text = _text(value).lower()
    if text.startswith("pos") or text in {"+", "p"}:
        return "positive"
    if text.startswith("neg") or text in {"-", "n"}:
        return "negative"
    return "unknown"


def polarity_from_adduct(adduct: str) -> str:
    text = _text(adduct)
    if text.endswith("-"):
        return "negative"
    if text.endswith("+"):
        return "positive"
    return "unknown"


def charge_from_adduct(adduct: str) -> int | None:
    text = _text(adduct)
    match = re.search(r"(\d*)([+-])$", text)
    if not match:
        return None
    magnitude = int(match.group(1)) if match.group(1) else 1
    return magnitude if match.group(2) == "+" else -magnitude


def normalize_adduct(value: Any) -> str:
    text = _text(value).replace(" ", "")
    if not text:
        return ""
    # GNPS names often use "M+H" / "M-H"; MassBank uses "[M+H]+".
    if text in {"M+H", "M-H"}:
        text = f"[{text}]" + ("+" if "+" in text else "-")
    elif re.fullmatch(r"M(?:\+\d*H|-\d*H|[+-][A-Za-z0-9]+)+[+-]?", text):
        sign = "-" if text.endswith("-") else "+"
        core = text[:-1] if text.endswith(("+", "-")) else text
        text = f"[{core}]{sign}"
    return text


def infer_adduct_from_name(name: str) -> str:
    text = _text(name)
    match = re.search(r"(\[?M(?:[+-][^\s\]]+)*\]?[+-]?)\s*$", text)
    if not match:
        return ""
    return normalize_adduct(match.group(1))


def parse_charge(value: Any) -> int | None:
    text = _text(value)
    if not text or text == "0":
        return None
    match = re.fullmatch(r"(\d+)?([+-])", text)
    if not match:
        return None
    magnitude = int(match.group(1)) if match.group(1) else 1
    return magnitude if match.group(2) == "+" else -magnitude


def parse_collision_energy(value: Any) -> tuple[float | None, str]:
    text = _text(value)
    if not text:
        return None, ""
    match = re.search(r"[-+]?\d+(?:\.\d+)?", text)
    if not match:
        return None, ""
    number = float(match.group(0))
    unit = ""
    if re.search(r"\(\s*NCE\s*\)", text, re.IGNORECASE):
        unit = "NCE"
    elif re.search(r"\beV\b", text, re.IGNORECASE):
        unit = "eV"
    elif "%" in text:
        unit = "%"
    elif re.search(r"\bV\b", text):
        unit = "V"
    return number, unit


def _first_float(value: Any) -> float | None:
    text = _text(value)
    if not text:
        return None
    match = re.search(r"[-+]?\d+(?:\.\d+)?", text)
    return float(match.group(0)) if match else None


# ---------------------------------------------------------------------------
# HMDB XML
# ---------------------------------------------------------------------------


def _split_records(text: str) -> list[str]:
    """Split MassBank/MSP records on a line containing only ``//``.

    URLs such as ``http://...`` must not split a record.
    """
    records: list[str] = []
    current: list[str] = []
    for line in text.splitlines():
        if line.strip() == "//":
            records.append("\n".join(current))
            current = []
        else:
            current.append(line)
    if "\n".join(current).strip():
        records.append("\n".join(current))
    return records


def _hmdb_text(root: ET.Element, tag: str) -> str:
    node = root.find(tag)
    return _text(node.text) if node is not None else ""


def parse_hmdb_xml(path: Path, *, license: str = "", source_version: str = "") -> LibrarySpectrum:
    try:
        root = ET.parse(path).getroot()
    except ET.ParseError as exc:
        raise LibraryFormatError(f"{path}: invalid XML: {exc}") from exc
    compound_id = _hmdb_text(root, "database-id")
    record_id = _hmdb_text(root, "id")
    if not compound_id or not record_id:
        raise LibraryFormatError(f"{path}: missing HMDB database-id or spectrum id")
    peaks: list[Peak] = []
    for peak in root.findall("ms-ms-peaks/ms-ms-peak"):
        mz = _float(_hmdb_text(peak, "mass-charge"))
        intensity = _float(_hmdb_text(peak, "intensity"))
        if mz is not None and intensity is not None:
            peaks.append(Peak(mz, intensity))
    predicted = _hmdb_text(root, "predicted").lower() in {"true", "1", "yes"}
    notes = _hmdb_text(root, "notes")
    instrument = ""
    for token in re.split(r"[,\n]", notes):
        if "=" in token:
            key, value = token.split("=", 1)
            if key.strip().lower() in {"instrument", "analyzer"}:
                instrument = value.strip()
                break
    if not instrument:
        instrument = notes
    ce, ce_unit = parse_collision_energy(_hmdb_text(root, "collision-energy-voltage"))
    spectrum = LibrarySpectrum(
        spectrum_id=f"hmdb:{compound_id}:{record_id}",
        source="hmdb",
        source_version=source_version,
        source_record_id=record_id,
        compound_id=f"hmdb:{compound_id}",
        polarity=normalize_polarity(_hmdb_text(root, "ionization-mode")),
        collision_energy=ce,
        collision_energy_unit=ce_unit or "V",
        instrument=instrument,
        instrument_type=_hmdb_text(root, "instrument-type"),
        spectrum_type="predicted" if predicted else "experimental",
        intensity_scale="raw",
        peaks=peaks,
        splash=_hmdb_text(root, "splash-key"),
        license=license,
        source_url=f"https://hmdb.ca/metabolites/{compound_id}",
        flags=["missing_compound_metadata"],
        metadata={
            "collision_energy_level": _hmdb_text(root, "collision-energy-level"),
            "sample_assessment": _hmdb_text(root, "sample-assessment"),
            "spectra_assessment": _hmdb_text(root, "spectra-assessment"),
            "notes": notes,
            "predicted": predicted,
            "source_file": path.name,
        },
    )
    return spectrum.finalize()


def iter_hmdb(
    path: Path, *, license: str = "", source_version: str = "", drop_predicted: bool = False
) -> Iterator[LibrarySpectrum]:
    if path.is_dir():
        files = sorted(path.rglob("*.xml"))
        for file in files:
            spectrum = parse_hmdb_xml(file, license=license, source_version=source_version)
            if drop_predicted and spectrum.spectrum_type == "predicted":
                continue
            yield spectrum
        return
    if path.suffix.lower() == ".zip":
        with zipfile.ZipFile(path) as archive:
            names = sorted(
                name
                for name in archive.namelist()
                if name.lower().endswith(".xml") and not name.endswith("/")
            )
            for name in names:
                with archive.open(name) as handle:
                    root = ET.parse(handle).getroot()
                    compound_id = _hmdb_text(root, "database-id")
                    record_id = _hmdb_text(root, "id")
                    if not compound_id or not record_id:
                        continue
                    # Reuse the file parser by serializing the member to bytes.
                    raw = ET.tostring(root, encoding="utf-8")
                    spectrum = _parse_hmdb_root(raw, name, license, source_version)
                    if drop_predicted and spectrum.spectrum_type == "predicted":
                        continue
                    yield spectrum
        return
    spectrum = parse_hmdb_xml(path, license=license, source_version=source_version)
    if drop_predicted and spectrum.spectrum_type == "predicted":
        return
    yield spectrum


def _parse_hmdb_root(
    raw: bytes, name: str, license: str, source_version: str
) -> LibrarySpectrum:
    root = ET.fromstring(raw)
    compound_id = _hmdb_text(root, "database-id")
    record_id = _hmdb_text(root, "id")
    if not compound_id or not record_id:
        raise LibraryFormatError(f"{name}: missing HMDB database-id or spectrum id")
    peaks = []
    for peak in root.findall("ms-ms-peaks/ms-ms-peak"):
        mz = _float(_hmdb_text(peak, "mass-charge"))
        intensity = _float(_hmdb_text(peak, "intensity"))
        if mz is not None and intensity is not None:
            peaks.append(Peak(mz, intensity))
    predicted = _hmdb_text(root, "predicted").lower() in {"true", "1", "yes"}
    notes = _hmdb_text(root, "notes")
    instrument = ""
    for token in re.split(r"[,\n]", notes):
        if "=" in token:
            key, value = token.split("=", 1)
            if key.strip().lower() in {"instrument", "analyzer"}:
                instrument = value.strip()
                break
    if not instrument:
        instrument = notes
    ce, ce_unit = parse_collision_energy(_hmdb_text(root, "collision-energy-voltage"))
    return LibrarySpectrum(
        spectrum_id=f"hmdb:{compound_id}:{record_id}",
        source="hmdb",
        source_version=source_version,
        source_record_id=record_id,
        compound_id=f"hmdb:{compound_id}",
        polarity=normalize_polarity(_hmdb_text(root, "ionization-mode")),
        collision_energy=ce,
        collision_energy_unit=ce_unit or "V",
        instrument=instrument,
        instrument_type=_hmdb_text(root, "instrument-type"),
        spectrum_type="predicted" if predicted else "experimental",
        intensity_scale="raw",
        peaks=peaks,
        splash=_hmdb_text(root, "splash-key"),
        license=license,
        source_url=f"https://hmdb.ca/metabolites/{compound_id}",
        flags=["missing_compound_metadata"],
        metadata={
            "collision_energy_level": _hmdb_text(root, "collision-energy-level"),
            "sample_assessment": _hmdb_text(root, "sample-assessment"),
            "spectra_assessment": _hmdb_text(root, "spectra-assessment"),
            "notes": notes,
            "predicted": predicted,
            "source_file": name,
        },
    ).finalize()


# ---------------------------------------------------------------------------
# MGF (GNPS and generic)
# ---------------------------------------------------------------------------


def iter_mgf_blocks(path: Path) -> Iterator[tuple[dict[str, str], list[Peak]]]:
    meta: dict[str, str] = {}
    peaks: list[Peak] = []
    in_block = False
    with path.open(encoding="utf-8", errors="replace") as handle:
        for line in handle:
            stripped = line.strip()
            if not stripped or stripped.startswith(("#", ";")):
                continue
            upper = stripped.upper()
            if upper == "BEGIN IONS":
                meta, peaks, in_block = {}, [], True
                continue
            if upper == "END IONS":
                if in_block:
                    yield meta, peaks
                meta, peaks, in_block = {}, [], False
                continue
            if not in_block:
                continue
            if "=" in stripped:
                key, value = stripped.split("=", 1)
                meta[key.strip().upper()] = value.strip()
                continue
            columns = stripped.split()
            if len(columns) >= 2:
                mz = _float(columns[0])
                intensity = _float(columns[1])
                if mz is not None and intensity is not None:
                    peaks.append(Peak(mz, intensity))
    if in_block and peaks:
        yield meta, peaks


def _strip_adduct_suffix(name: str, adduct: str) -> str:
    if not name or not adduct:
        return name
    match = re.search(r"(\[?M(?:[+-][^\s\]]+)*\]?[+-]?)\s*$", name)
    if match and normalize_adduct(match.group(1)) == adduct:
        return name[: match.start()].strip()
    return name


def parse_gnps_mgf(path: Path, *, license: str = "", source_version: str = "") -> Iterator[LibrarySpectrum]:
    for index, (meta, peaks) in enumerate(iter_mgf_blocks(path)):
        record_id = _text(meta.get("SPECTRUMID")) or _text(meta.get("SCANS")) or f"row{index + 1}"
        name = _text(meta.get("NAME"))
        adduct = normalize_adduct(meta.get("ADDUCT")) or infer_adduct_from_name(name)
        compound_name = _strip_adduct_suffix(name, adduct) or name
        precursor = _first_float(meta.get("PEPMASS"))
        charge = parse_charge(meta.get("CHARGE"))
        polarity = normalize_polarity(meta.get("IONMODE"))
        ce, ce_unit = parse_collision_energy(
            meta.get("COLLISION_ENERGY") or meta.get("COLLISIONENERGY")
        )
        quality = _text(meta.get("LIBRARYQUALITY"))
        spectrum_type = "experimental"
        if "silico" in f"{quality} {name}".lower():
            spectrum_type = "in_silico"
        yield LibrarySpectrum(
            spectrum_id=f"gnps:{record_id}",
            source="gnps",
            source_version=source_version,
            source_record_id=record_id,
            compound_id=f"gnps:{record_id}",
            compound_name=compound_name,
            formula=_text(meta.get("FORMULA")),
            exact_mass=_float(meta.get("EXACT_MASS")),
            inchikey=_text(meta.get("INCHIKEY") or meta.get("INCHIAUX")),
            smiles=_text(meta.get("SMILES")),
            inchi=_text(meta.get("INCHI")),
            adduct=adduct,
            polarity=polarity,
            charge=charge,
            precursor_mz=precursor,
            precursor_mz_type="observed" if precursor is not None else "missing",
            collision_energy=ce,
            collision_energy_unit=ce_unit,
            instrument=_text(meta.get("SOURCE_INSTRUMENT") or meta.get("INSTRUMENT")),
            ms_level=_int(meta.get("MSLEVEL")) or 2,
            spectrum_type=spectrum_type,
            intensity_scale="raw",
            peaks=peaks,
            license=license,
            source_url=_text(meta.get("USI")),
            quality=quality,
            metadata={"mgf": {key: value for key, value in meta.items()}, "original_name": name},
        ).finalize()


# ---------------------------------------------------------------------------
# MassBank text records
# ---------------------------------------------------------------------------


def _massbank_value(tags: dict[str, list[str]], tag: str) -> str:
    values = tags.get(tag, [])
    return values[0] if values else ""


def _massbank_subvalue(tags: dict[str, list[str]], tag: str, key: str) -> str:
    for value in tags.get(tag, []):
        match = re.match(rf"^{re.escape(key)}\s+(.+)$", value, re.IGNORECASE)
        if match:
            return match.group(1).strip()
    return ""


def parse_massbank_text(
    path: Path,
    *,
    source: str = "massbank",
    license: str = "",
    source_version: str = "",
) -> Iterator[LibrarySpectrum]:
    text = path.read_text(encoding="utf-8-sig", errors="replace")
    for block in _split_records(text):
        if not block.strip():
            continue
        tags: dict[str, list[str]] = {}
        peaks: list[Peak] = []
        in_peak_block = False
        for line in block.splitlines():
            if not line.strip():
                continue
            stripped = line.strip()
            if stripped.startswith("PK$PEAK"):
                in_peak_block = True
                continue
            if in_peak_block:
                if line.startswith((" ", "\t")):
                    columns = stripped.split()
                    if len(columns) >= 2:
                        mz = _float(columns[0])
                        intensity = _float(columns[1])
                        if mz is not None and intensity is not None:
                            peaks.append(Peak(mz, intensity))
                    continue
                in_peak_block = False
            if ":" not in stripped:
                continue
            tag, value = stripped.split(":", 1)
            tags.setdefault(tag.strip(), []).append(value.strip())
        accession = _massbank_value(tags, "ACCESSION")
        if not accession:
            continue
        compound_name = _massbank_value(tags, "CH$NAME")
        adduct = normalize_adduct(_massbank_subvalue(tags, "MS$FOCUSED_ION", "PRECURSOR_TYPE"))
        precursor = _float(_massbank_subvalue(tags, "MS$FOCUSED_ION", "PRECURSOR_M/Z"))
        ce, ce_unit = parse_collision_energy(
            _massbank_subvalue(tags, "AC$MASS_SPECTROMETRY", "COLLISION_ENERGY")
        )
        polarity = normalize_polarity(
            _massbank_subvalue(tags, "AC$MASS_SPECTROMETRY", "ION_MODE")
        )
        inchikey = ""
        for link in tags.get("CH$LINK", []):
            match = re.match(r"INCHIKEY\s+(.+)", link, re.IGNORECASE)
            if match:
                inchikey = match.group(1).strip()
                break
        yield LibrarySpectrum(
            spectrum_id=f"{source}:{accession}",
            source=source,
            source_version=source_version,
            source_record_id=accession,
            compound_id=f"{source}:{inchikey}" if inchikey else f"{source}:{accession}",
            compound_name=compound_name,
            formula=_massbank_value(tags, "CH$FORMULA"),
            exact_mass=_float(_massbank_value(tags, "CH$EXACT_MASS")),
            inchikey=inchikey,
            smiles=_massbank_value(tags, "CH$SMILES"),
            inchi=_massbank_value(tags, "CH$IUPAC"),
            adduct=adduct,
            polarity=polarity,
            charge=charge_from_adduct(adduct),
            precursor_mz=precursor,
            precursor_mz_type="observed" if precursor is not None else "missing",
            collision_energy=ce,
            collision_energy_unit=ce_unit,
            instrument=_massbank_value(tags, "AC$INSTRUMENT"),
            instrument_type=_massbank_value(tags, "AC$INSTRUMENT_TYPE"),
            ms_level=2,
            spectrum_type="experimental",
            intensity_scale="raw",
            peaks=peaks,
            splash=_massbank_value(tags, "PK$SPLASH"),
            license=_massbank_value(tags, "LICENSE") or license,
            source_url=f"https://massbank.eu/MassBank/RecordDisplay?id={accession}",
            quality=_massbank_value(tags, "COMMENT"),
            metadata={"tags": tags},
        ).finalize()


# ---------------------------------------------------------------------------
# MoNA JSON
# ---------------------------------------------------------------------------


def _iter_json_array(path: Path, chunk_size: int = 1 << 20) -> Iterator[Any]:
    """Stream a top-level JSON array without loading the whole file.

    MoNA's full export can be tens of GB. A JSON Lines file is also accepted by
    the caller; this function handles a real JSON array.
    """

    decoder = json.JSONDecoder()
    with path.open(encoding="utf-8-sig") as handle:
        buffer = ""
        pos = 0
        started = False
        while True:
            chunk = handle.read(chunk_size)
            if chunk:
                buffer = buffer[pos:] + chunk
                pos = 0
            elif pos >= len(buffer):
                break
            while True:
                while pos < len(buffer) and buffer[pos] in " \t\r\n,":
                    pos += 1
                if pos >= len(buffer):
                    break
                if not started:
                    if buffer[pos] != "[":
                        raise LibraryFormatError(f"{path}: expected a JSON array")
                    started = True
                    pos += 1
                    continue
                if buffer[pos] == "]":
                    return
                try:
                    value, end = decoder.raw_decode(buffer, pos)
                except json.JSONDecodeError:
                    if chunk:
                        break
                    raise
                pos = end
                yield value
            if not chunk and pos >= len(buffer):
                return


def iter_mona_json(path: Path) -> Iterator[dict[str, Any]]:
    if path.suffix.lower() in {".jsonl", ".ndjson"}:
        with path.open(encoding="utf-8-sig") as handle:
            for line in handle:
                line = line.strip()
                if line:
                    value = json.loads(line)
                    if isinstance(value, dict):
                        yield value
        return
    for value in _iter_json_array(path):
        if isinstance(value, dict):
            yield value


def _mona_meta(record: dict[str, Any]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for item in record.get("metaData") or []:
        if isinstance(item, dict) and item.get("name"):
            result[str(item["name"]).strip().lower()] = item.get("value")
    return result


def _mona_compound(record: dict[str, Any]) -> tuple[dict[str, Any], dict[str, Any]]:
    compounds = record.get("compound") or []
    compound = compounds[0] if compounds and isinstance(compounds[0], dict) else {}
    meta: dict[str, Any] = {}
    for item in compound.get("metaData") or []:
        if isinstance(item, dict) and item.get("name"):
            meta[str(item["name"]).strip().lower()] = item.get("value")
    return compound, meta


def _mona_value(meta: dict[str, Any], *names: str) -> Any:
    for name in names:
        if name.lower() in meta:
            return meta[name.lower()]
    return None


def parse_mona_record(record: dict[str, Any], *, license: str = "", source_version: str = "") -> LibrarySpectrum:
    record_id = _text(record.get("id"))
    if not record_id:
        raise LibraryFormatError("MoNA record has no id")
    meta = _mona_meta(record)
    compound, compound_meta = _mona_compound(record)
    names = compound.get("names") or []
    compound_name = ""
    if names and isinstance(names[0], dict):
        compound_name = _text(names[0].get("name"))
    if not compound_name:
        compound_name = _text(record.get("name"))
    adduct = normalize_adduct(
        _mona_value(meta, "precursor type", "precursor_type", "adduct")
    )
    precursor = _float(_mona_value(meta, "precursor m/z", "precursor_mz"))
    polarity = normalize_polarity(
        _mona_value(meta, "ionization mode", "ion mode", "ionization")
    )
    if polarity == "unknown":
        polarity = polarity_from_adduct(adduct)
    ce, ce_unit = parse_collision_energy(_mona_value(meta, "collision energy", "collision_energy"))
    kind = _text(record.get("kind")).lower()
    tags = " ".join(
        _text(tag.get("text") if isinstance(tag, dict) else tag)
        for tag in (record.get("tags") or [])
    ).lower()
    if "silico" in kind or "silico" in tags:
        spectrum_type = "in_silico"
    elif "experimental" in kind or "experimental" in tags:
        spectrum_type = "experimental"
    else:
        spectrum_type = "unknown"
    splash = record.get("splash")
    if isinstance(splash, dict):
        splash = _text(splash.get("splash"))
    else:
        splash = _text(splash)
    peaks: list[Peak] = []
    for token in _text(record.get("spectrum")).split():
        if ":" not in token:
            continue
        mz_text, intensity_text = token.split(":", 1)
        mz = _float(mz_text)
        intensity = _float(intensity_text)
        if mz is not None and intensity is not None:
            peaks.append(Peak(mz, intensity))
    inchikey = _text(compound.get("inchiKey") or compound_meta.get("inchikey"))
    exact_mass = _float(_mona_value(compound_meta, "total exact mass", "exact mass"))
    library = record.get("library")
    library_name = _text(library.get("library")) if isinstance(library, dict) else _text(library)
    smiles = _text(_mona_value(compound_meta, "smiles"))
    if not smiles:
        smiles = _text(compound.get("smiles"))
    spectrum = LibrarySpectrum(
        spectrum_id=f"mona:{record_id}",
        source="mona",
        source_version=source_version,
        source_record_id=record_id,
        compound_id=f"mona:{inchikey}" if inchikey else f"mona:{record_id}",
        compound_name=compound_name,
        formula=_text(_mona_value(compound_meta, "molecular formula", "formula")),
        exact_mass=exact_mass,
        inchikey=inchikey,
        smiles=smiles,
        inchi=_text(compound.get("inchi") or _mona_value(compound_meta, "inchi")),
        adduct=adduct,
        polarity=polarity,
        charge=charge_from_adduct(adduct),
        precursor_mz=precursor,
        precursor_mz_type="observed" if precursor is not None else "missing",
        collision_energy=ce,
        collision_energy_unit=ce_unit,
        instrument=_text(_mona_value(meta, "instrument", "instrument name")),
        instrument_type=_text(_mona_value(meta, "instrument type", "instrument_type")),
        ms_level=2,
        spectrum_type=spectrum_type,
        intensity_scale="relative_100",
        peaks=peaks,
        splash=splash,
        license=_text(record.get("license")) or _text(_mona_value(meta, "license")) or license,
        source_url=f"https://mona.fiehnlab.ucdavis.edu/spectra/{record_id}",
        quality=library_name,
        metadata={
            "library": library_name,
            "kind": kind,
            "tags": record.get("tags") or [],
            "compound_extra": {
                key: value
                for key, value in compound.items()
                if key not in {"metaData", "molFile"}
            },
            "meta_data": meta,
        },
    )
    return spectrum.finalize()


def iter_mona(
    path: Path, *, license: str = "", source_version: str = ""
) -> Iterator[LibrarySpectrum]:
    for record in iter_mona_json(path):
        yield parse_mona_record(record, license=license, source_version=source_version)


# ---------------------------------------------------------------------------
# MSP (generic; also used by MoNA/MassBank exports)
# ---------------------------------------------------------------------------


def _parse_msp_peaks(lines: list[str]) -> list[Peak]:
    peaks: list[Peak] = []
    for line in lines:
        columns = line.split()
        if len(columns) < 2:
            continue
        mz = _float(columns[0])
        intensity = _float(columns[1])
        if mz is not None and intensity is not None:
            peaks.append(Peak(mz, intensity))
    return peaks


def iter_msp(
    path: Path,
    *,
    source: str = "msp",
    license: str = "",
    source_version: str = "",
) -> Iterator[LibrarySpectrum]:
    text = path.read_text(encoding="utf-8-sig", errors="replace")
    for index, block in enumerate(_split_records(text)):
        if not block.strip():
            continue
        meta: dict[str, str] = {}
        peak_lines: list[str] = []
        in_peaks = False
        for line in block.splitlines():
            stripped = line.strip()
            if not stripped or stripped.startswith(("#", ";")):
                continue
            if in_peaks:
                if re.match(r"^[+-]?\d", stripped):
                    peak_lines.append(stripped)
                    continue
                in_peaks = False
            if ":" in stripped:
                key, value = stripped.split(":", 1)
                meta[key.strip().lower()] = value.strip()
                if key.strip().lower() in {"num peaks", "num_peaks"}:
                    in_peaks = True
        record_id = (
            _text(meta.get("db#"))
            or _text(meta.get("id"))
            or _text(meta.get("name"))
            or f"record{index + 1}"
        )
        name = _text(meta.get("name"))
        adduct = normalize_adduct(
            meta.get("precursor_type") or meta.get("precursortype") or ""
        )
        precursor = _float(meta.get("precursormz") or meta.get("precursor_mz"))
        polarity = normalize_polarity(meta.get("ion_mode") or meta.get("ionmode"))
        if polarity == "unknown":
            polarity = polarity_from_adduct(adduct)
        ce, ce_unit = parse_collision_energy(
            meta.get("collision_energy") or meta.get("collisionenergy")
        )
        inchikey = _text(meta.get("inchikey") or meta.get("inchi_key"))
        yield LibrarySpectrum(
            spectrum_id=f"{source}:{record_id}",
            source=source,
            source_version=source_version,
            source_record_id=record_id,
            compound_id=f"{source}:{inchikey}" if inchikey else f"{source}:{record_id}",
            compound_name=name,
            formula=_text(meta.get("formula")),
            exact_mass=_float(meta.get("exactmass") or meta.get("exact_mass")),
            inchikey=inchikey,
            smiles=_text(meta.get("smiles")),
            inchi=_text(meta.get("inchi")),
            adduct=adduct,
            polarity=polarity,
            charge=charge_from_adduct(adduct),
            precursor_mz=precursor,
            precursor_mz_type="observed" if precursor is not None else "missing",
            collision_energy=ce,
            collision_energy_unit=ce_unit,
            instrument=_text(meta.get("instrument")),
            instrument_type=_text(meta.get("instrument_type")),
            ms_level=2,
            spectrum_type="unknown",
            intensity_scale="unknown",
            peaks=_parse_msp_peaks(peak_lines),
            splash=_text(meta.get("splash")),
            license=license or _text(meta.get("license")),
            source_url=_text(meta.get("source_url")),
            quality=_text(meta.get("comments")),
            metadata={"msp_meta": meta},
        ).finalize()


# ---------------------------------------------------------------------------
# Writer
# ---------------------------------------------------------------------------


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def input_fingerprint(path: Path, *, hash_contents: bool = False) -> dict[str, Any]:
    if path.is_file():
        return {
            "path": str(path),
            "kind": "file",
            "bytes": path.stat().st_size,
            "sha256": _sha256(path),
        }
    files = sorted(p for p in path.rglob("*") if p.is_file())
    entries = []
    for file in files:
        entry = {"path": str(file.relative_to(path)), "bytes": file.stat().st_size}
        if hash_contents:
            entry["sha256"] = _sha256(file)
        entries.append(entry)
    fingerprint = hashlib.sha256(
        json.dumps(entries, sort_keys=True, separators=(",", ":")).encode("utf-8")
    ).hexdigest()
    return {
        "path": str(path),
        "kind": "directory",
        "files": len(files),
        "bytes": sum(entry["bytes"] for entry in entries),
        "fingerprint": fingerprint,
        "hashed_contents": hash_contents,
    }


def write_library(
    spectra: Iterable[LibrarySpectrum],
    out_dir: Path,
    *,
    source: str,
    source_version: str = "",
    license: str = "",
    input_info: dict[str, Any] | None = None,
    write_peaks: bool = False,
    notes: str = "",
) -> dict[str, Any]:
    out_dir.mkdir(parents=True, exist_ok=True)
    records = sorted((spectrum.finalize() for spectrum in spectra), key=lambda s: s.spectrum_id)
    seen: set[str] = set()
    for record in records:
        record.validate()
        if record.spectrum_id in seen:
            raise LibraryFormatError(f"duplicate spectrum_id: {record.spectrum_id}")
        seen.add(record.spectrum_id)
    spectra_path = out_dir / "library-spectra.tsv"
    with spectra_path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=COLUMNS, delimiter="\t")
        writer.writeheader()
        for record in records:
            writer.writerow(record.to_row())
    peaks_path = None
    if write_peaks:
        peaks_path = out_dir / "library-peaks.tsv"
        with peaks_path.open("w", encoding="utf-8", newline="") as handle:
            writer = csv.writer(handle, delimiter="\t")
            writer.writerow(["spectrum_id", "mz", "intensity"])
            for record in records:
                for peak in record.peaks:
                    writer.writerow([record.spectrum_id, repr(peak.mz), repr(peak.intensity)])
    manifest = {
        "schema_version": SCHEMA_VERSION,
        "converter_version": CONVERTER_VERSION,
        "created_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "source": source,
        "source_version": source_version,
        "license": license,
        "notes": notes,
        "input": input_info or {},
        "spectra": len(records),
        "compounds": len({record.compound_id for record in records if record.compound_id}),
        "peaks": sum(len(record.peaks) for record in records),
        "by_polarity": dict(Counter(record.polarity for record in records)),
        "by_spectrum_type": dict(Counter(record.spectrum_type for record in records)),
        "by_source": dict(Counter(record.source for record in records)),
        "missing_precursor_mz": sum(
            "missing_precursor_mz" in record.flags for record in records
        ),
        "outputs": {
            "library_spectra": {
                "path": spectra_path.name,
                "bytes": spectra_path.stat().st_size,
                "sha256": _sha256(spectra_path),
            },
            "library_peaks": (
                {
                    "path": peaks_path.name,
                    "bytes": peaks_path.stat().st_size,
                    "sha256": _sha256(peaks_path),
                }
                if peaks_path is not None
                else None
            ),
        },
    }
    manifest_path = out_dir / "library-manifest.json"
    manifest_path.write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
        encoding="utf-8",
    )
    return manifest


# ---------------------------------------------------------------------------
# Validation of a canonical table
# ---------------------------------------------------------------------------


def validate_library_tsv(path: Path) -> dict[str, Any]:
    with path.open(encoding="utf-8", newline="") as handle:
        reader = csv.DictReader(handle, delimiter="\t")
        missing = set(COLUMNS) - set(reader.fieldnames or [])
        if missing:
            raise LibraryFormatError(f"{path}: missing columns: {sorted(missing)}")
        count = 0
        bad: list[str] = []
        for row in reader:
            count += 1
            try:
                peaks = []
                for token in row["peaks"].split():
                    mz_text, intensity_text = token.split(":", 1)
                    peaks.append(Peak(float(mz_text), float(intensity_text)))
                LibrarySpectrum(
                    spectrum_id=row["spectrum_id"],
                    source=row["source"],
                    polarity=row["polarity"],
                    spectrum_type=row["spectrum_type"],
                    intensity_scale=row["intensity_scale"],
                    precursor_mz=float(row["precursor_mz"]) if row["precursor_mz"] else None,
                    exact_mass=float(row["exact_mass"]) if row["exact_mass"] else None,
                    charge=int(row["charge"]) if row["charge"] else None,
                    peaks=peaks,
                ).validate()
            except (ValueError, LibraryFormatError) as exc:
                bad.append(f"{row.get('spectrum_id', '?')}: {exc}")
    return {"spectra": count, "invalid": bad}


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def _iter_source(
    source: str,
    path: Path,
    *,
    license: str,
    source_version: str,
    drop_predicted: bool,
) -> Iterator[LibrarySpectrum]:
    if source == "hmdb":
        yield from iter_hmdb(
            path,
            license=license,
            source_version=source_version,
            drop_predicted=drop_predicted,
        )
    elif source == "gnps":
        yield from parse_gnps_mgf(path, license=license, source_version=source_version)
    elif source in {"massbank", "riken"}:
        if path.suffix.lower() == ".msp":
            yield from iter_msp(
                path, source=source, license=license, source_version=source_version
            )
            return
        files = sorted(path.rglob("*.txt")) if path.is_dir() else [path]
        for file in files:
            yield from parse_massbank_text(
                file, source=source, license=license, source_version=source_version
            )
    elif source == "mona":
        if path.suffix.lower() == ".msp":
            yield from iter_msp(
                path, source="mona", license=license, source_version=source_version
            )
        else:
            yield from iter_mona(path, license=license, source_version=source_version)
    elif source == "msp":
        yield from iter_msp(path, license=license, source_version=source_version)
    else:
        raise LibraryFormatError(f"unknown source: {source}")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    convert = sub.add_parser("convert", help="convert a source export to the canonical TSV")
    convert.add_argument("--source", required=True, choices=["hmdb", "gnps", "massbank", "mona", "msp", "riken"])
    convert.add_argument("--input", required=True, type=Path)
    convert.add_argument("--out-dir", required=True, type=Path)
    convert.add_argument("--source-version", default="")
    convert.add_argument("--license", default="")
    convert.add_argument(
        "--drop-predicted",
        action="store_true",
        help="drop HMDB predicted spectra (they remain flagged otherwise)",
    )
    convert.add_argument("--limit", type=int, default=0, help="convert at most N spectra")
    convert.add_argument("--write-peaks", action="store_true", help="also write long peak table")
    convert.add_argument(
        "--hash-inputs",
        action="store_true",
        help="SHA-256 every input file for the manifest (slow for large directories)",
    )
    convert.add_argument("--notes", default="")

    validate = sub.add_parser("validate", help="validate a canonical library TSV")
    validate.add_argument("--input", required=True, type=Path)

    args = parser.parse_args(argv)
    if args.command == "validate":
        result = validate_library_tsv(args.input)
        print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0 if not result["invalid"] else 1

    input_path: Path = args.input
    if not input_path.exists():
        parser.error(f"input does not exist: {input_path}")
    spectra = _iter_source(
        args.source,
        input_path,
        license=args.license,
        source_version=args.source_version,
        drop_predicted=args.drop_predicted,
    )
    if args.limit:
        spectra = (spectrum for index, spectrum in enumerate(spectra) if index < args.limit)
    manifest = write_library(
        spectra,
        args.out_dir,
        source=args.source,
        source_version=args.source_version,
        license=args.license,
        input_info=input_fingerprint(input_path, hash_contents=args.hash_inputs),
        write_peaks=args.write_peaks,
        notes=args.notes,
    )
    print(json.dumps(manifest, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
