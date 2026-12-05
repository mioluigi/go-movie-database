# Decisions (newest first)

| Date | Decision | Reason | Documents updated |
|---|---|---|---|
| 2026-12-05 | Source CSVs are committed only after `scripts/check-inputs.sh` exists, with a manifest; Luis compares the SHA-256 of his downloads with the manifest. | Constitution Art. 9; the workspace copies came by chat attachment (L-W7-08). | spike 001 |
| 2026-12-05 | DuckDB Go driver `github.com/duckdb/duckdb-go/v2` (DuckDB 2.0.1) is the candidate; final pin after the Mac test of P1. | Same DuckDB release as Python avoids storage-format mismatch. | spike 001 |
