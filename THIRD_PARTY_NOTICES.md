# Third-party notices

IsoMetAtlas application code is Apache-2.0. Runtime components keep their own
licenses.

## ProteoWizard / msconvert (recommended external converter, not bundled)

- Project: https://proteowizard.sourceforge.io/
- Core license: Apache-2.0, with an addendum for vendor libraries
- The product does **not** bundle ProteoWizard or vendor DLLs. Users convert
  RAW with their own licensed tools.
- For internal development/testing we may use the Docker image
  `proteowizard/pwiz-skyline-i-agree-to-the-vendor-licenses:latest`; the image
  name explicitly requires accepting the vendor licenses. Thermo RawFileReader,
  Waters, Agilent, SCIEX, Shimadzu and Bruker libraries remain under their own
  EULAs.
- Do not redistribute the conversion image or vendor DLLs from this project.
  Recommend that users run their own licensed conversion.
- DIA modes (notably Waters MSE/HDMSE/SONAR) need vendor processing; msconvert
  is not a vendor-equivalent deconvolution engine.

## OpenMS

- Project: https://github.com/OpenMS/OpenMS
- License: BSD 3-Clause
- Container used by this repository:
  `quay.io/biocontainers/openms:3.6.0--hc52dbad_0`
- Native macOS desktop builds bundle an osx-arm64 OpenMS 3.6.0 environment
  built from conda-forge/bioconda into `IsoMetAtlas.app/Contents/Resources/openms`.
  The bundle's authoritative license/notice files are copied into
  `Contents/Resources/licenses/openms/`:
  `share/OpenMS/LICENSES/` (OpenMS BSD 3-Clause + vendored third-party
  licenses), `share/OpenMS/THIRDPARTY/`, `share/OpenMS/THIRD-PARTY-NOTICES.txt`
  and `share/licenses/` (conda package license files).
- The container includes third-party libraries with their own licenses. The
  authoritative notices are inside the image, typically under
  `share/OpenMS/THIRD-PARTY-NOTICES.txt`, `share/OpenMS/LICENSES` and
  `share/OpenMS/THIRDPARTY`.
- OpenMS is invoked as a separate process/container; it is not linked into the
  Apache-2.0 application code.

BSD 3-Clause summary (full text is in the OpenMS distribution):

> Redistributions of source code must retain the copyright notice, this list of
> conditions and the disclaimer. Redistributions in binary form must reproduce
> them in the documentation and/or other materials. Neither the names of the
> authors/institutions nor those of contributors may be used to endorse or
> promote derived products without prior written permission. The software is
> provided "AS IS", without warranty.

## Rust engine crates

Used now (see `engine/Cargo.lock` for exact versions and transitive crates):

- `mzdata` / `mzpeaks` — permissive; audit the exact version before
  distribution
- `serde` / `serde_json` — MIT/Apache-2.0
- `clap` — MIT/Apache-2.0
- `csv` — MIT/Unlicense
- `roxmltree` — MIT/Apache-2.0
- `rayon` — MIT/Apache-2.0
- `chrono` — MIT/Apache-2.0
- `arrow` / `parquet` — Apache-2.0
- `anyhow` — MIT/Apache-2.0

The Rust engine is a separate binary, not linked into the Go process.

## Frontend and backend dependencies

- Vue 3 — MIT
- Vite — MIT (development/build tool)
- ECharts — Apache-2.0
- @phosphor-icons/vue — MIT
- @fontsource/fira-sans / @fontsource-variable/fira-code — SIL Open Font License 1.1
- Go standard library and modules — BSD/Apache/MIT; audit before distribution
- The macOS `.app` also copies the OpenMS bundle license/notice tree into
  `Contents/Resources/licenses/openms/` (see OpenMS section above).

## Vendor raw readers

The mzML-only default path does **not** bundle Thermo RawFileReader,
ProteoWizard vendor DLLs, or Waters/Agilent/Sciex/Shimadzu vendor libraries.
Do not add them without a separate licensing review.
