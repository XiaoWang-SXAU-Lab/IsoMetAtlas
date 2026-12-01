# ADR 0006 — Vendor conversion is external; ProteoWizard is the recommended advisor

- Status: accepted (revised)
- Date: 2026-11-30

## Context

The full C18 dataset is 59 Thermo RAW files, but the product must eventually
accept data from multiple instrument vendors and acquisition modes. The user
does not want vendor conversion bundled into the application: users already have
vendor software, conversion touches vendor licenses, and DIA modes need
vendor-specific deconvolution.

The first draft proposed a bundled ProteoWizard conversion worker. That is
rejected for the product.

## Decision

1. **The product consumes mzML, not vendor RAW.** The user converts RAW to
   mzML with their own licensed tools.
2. **We provide conversion advice**, not a packaged converter:
   - vendor/mode-specific recommended commands;
   - warnings for modes that msconvert cannot faithfully process;
   - a checklist for centroiding, MS2 metadata and RT units.
3. **ProteoWizard msconvert is the default recommendation for DDA**, with
   ThermoRawFileParser as the Thermo-specific alternative.
4. **The local `scripts/convert_vendor_raw.py` is a development/internal
   testing helper**, not a shipped component. Our full-data test uses it, but
   the product never requires it.
5. **DIA is a separate analysis branch.** The product must ask
   DDA vs DIA before applying the FeatureFinderMetabo tuning workflow.

## Vendor / mode advice

| Vendor | DDA | DIA |
|---|---|---|
| Thermo | msconvert or ThermoRawFileParser; vendor peak picking works | msconvert can convert; use OpenSWATH/DIAMetAlyzer or external DIA tools, not FeatureFinderMetabo as a DDA substitute |
| Agilent | msconvert; vendor peak picking generally works | convert with msconvert; DIA analysis needs a DIA-specific tool |
| SCIEX | msconvert; `.wiff.scan` companion required; precursor charge inference limited | SWATH conversion possible; analysis needs OpenSWATH/DIA-NN/MS-DIAL |
| Bruker | timsTOF `.d`; msconvert support is partial; TDF is already centroided; `peakPicking vendor` is rejected; `--combineIonMobilitySpectra` needed | diaPASEF: ion mobility is easily lost in 3D pipelines; use Bruker/timsrust/OpenMS opentims-aware tools |
| Waters | msconvert can convert DDA; vendor peak-picking filter often unavailable; use CWT or vendor-processed data | **MSE / HDMSE / SONAR: msconvert can convert continuum data but cannot perform vendor-equivalent peak picking/deconvolution.** Waters recommends Symphony (or Data Connect/vendor software) for processed data. Treat as not supported by our generic pipeline until validated |
| Shimadzu | msconvert support exists; verify vendor peak picking | verify per mode; not assumed |

Note on “MST”: there is no standard Waters acquisition mode called MST. The
user most likely means **MSE** (alternating low/high collision energy), or
possibly **HDMSE** (MSE + ion mobility) or **SONAR**; Waters SELECT SERIES MRT
is an instrument, not a DIA mode. All of these DIA variants require
vendor-specific deconvolution.

## Why not package conversion

- Vendor DLL redistribution is restricted by vendor EULAs.
- Vendor readers and DIA formats change frequently; bundling creates a
  maintenance and licensing surface we do not control.
- Users already have vendor software and may be required to use it for
  compliance.
- Conversion is a one-time prerequisite; the scientific value is downstream.

## Consequences

- The product must give clear, copy-paste conversion advice and reject
  ambiguous inputs.
- DIA requires a separate workflow; do not promise DDA-style FeatureFinderMetabo
  tuning for DIA.
- Our internal full-data test still uses the ProteoWizard image, but it is not
  part of the shipped product.
- Every mzML input should record: vendor, acquisition mode, centroiding method,
  conversion software/version, RT unit and any vendor processing.
