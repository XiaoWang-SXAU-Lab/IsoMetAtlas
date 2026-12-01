# Contributing

Read HANDOFF.md and the data contracts before changing analysis behavior. Use a focused branch (for example `codex/fix-reference-assignments`) and open a pull request to `main`.

Include the concrete trigger, expected behavior, change and validation evidence. Add small synthetic regression cases for correctness fixes; do not commit experimental data or reuse large local datasets as mandatory tests. Do not run Docker or full experimental datasets without explicit task authorization.

Run the checks in BUILDING.md. Record unavailable tools as NOT VERIFIED. Never equate a build or unit-test pass with validated metabolite identity or calibrated FDR.

Use SemVer: update VERSION and component metadata together for a release; record changes under NEWS.md / Unreleased during development. Tags follow `vMAJOR.MINOR.PATCH`. The initial v0.1.0 baseline is a development prerelease with open review issues. Published tags should not be moved.

Keep raw data, credentials, local absolute input configurations, vendor binaries, build outputs and review probes out of commits. Inspect `git diff --cached` before pushing. Existing checked-in historical configurations are examples and require local path adaptation.
