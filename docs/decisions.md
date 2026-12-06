# Decisions (newest first)

| Date | Decision | Reason | Documents updated |
|---|---|---|---|
| 2026-12-05 | R2 triage: 5 findings accepted, 2 adjusted (`docs/reviews/002-repository-review.md`). Code: rating always stated on `collection add`; no `-0.0`; no default collection without a home folder; `?` refused in paths; CSV row count independent of a final newline. Acceptance: results must match the measured code; links must resolve. | Each testable claim reproduced first. | spec FR-8, FR-10, §6.2, §8.1, AC-7e, AC-12, AC-19; README; INDEX |
| 2026-12-05 | NFR-5 peak memory read with Python's `os.wait4` (scripts/measure_process.py) instead of `/usr/bin/time -l`. | Same kernel counter; one portable harness for every command (the builder's workspace has no `/usr/bin/time`, so the harness could not be tried there otherwise). | spec NFR-5 |
| 2026-12-05 | AC-11 amended: `moviedb` may import `os` (file checks, collection folder), but not `flag`, `fmt.Print*` or `os.Exit`. | The v1/v2 wording ("neither flag nor os") was stricter than FR-R1's intent (no flag parsing, no printing, no exit). Found writing T11. | spec AC-11 |
| 2026-12-05 | T05–T09 (`moviedb`) committed together rather than one commit per task. | They share test helpers and the schema check; written and tested as one unit in deadline mode. Tests were written first for all five. | tasks.md (unchanged) |
| 2026-12-05 | Workspace runs Go + DuckDB tests by linking the driver to Python's DuckDB 2.0.1 library (`duckdb_use_lib`). | Lets `moviedb` be tested before the Mac; the Mac remains the official result (spike 001 addendum D). | spike 001 |
| 2026-12-05 | Go tests that need the DuckDB driver run on the Mac only. | Tried building in the workspace with `GOPROXY=direct` (go.sum verification on): every module came from GitHub except `go.duckdb.org/libduckdb/linux-amd64`, served only by DuckDB's module proxy, which the workspace cannot reach. | plan §4 (unchanged) |
| 2026-12-05 | **Phase 4 approval** (18:46 ET): spec v2, plan v1, tasks v1; Q1–Q8 as recommended. | Luis's approval after R1 triage. | spec §10 |
| 2026-12-05 | Windows `.exe`: documented build-on-Windows instructions, not built or tested; macOS binary is built and tested. | The DuckDB driver needs cgo, which Go disables when cross-compiling (spike 001 addendum B). | spike 001 |
| 2026-12-05 | `go.mod` declares `go 1.24` (driver minimum), not the Mac's 1.27. | Claude's workspace has Go 1.24.7 and cannot download a newer toolchain. | spike 001 |
| 2026-12-05 | Pin DuckDB Go driver v2.20001.0 and Python duckdb 2.0.1 (with polars 2.2.0, pyarrow 26.0.1). | P1 confirmed on the Mac: identical results from Python and Go (spike 001 addendum A). | requirements.txt, spike 001 |
| 2026-12-05 | Source CSVs are committed only after `scripts/check-inputs.sh` exists, with a manifest. Luis's SHA-256 match the workspace copies. | Constitution Art. 9; the workspace copies came by chat attachment (L-W7-08). | spike 001 |
