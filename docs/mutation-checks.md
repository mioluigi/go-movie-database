# Mutation checks (AC-14)

Each row: a deliberate change to the code, the test that must fail, and whether it failed for a
behavioural reason (a compile error does not count, L-W6-14). Restored after each check.

| # | Date | Where | Mutation | Test that failed | Caught |
|---|---|---|---|---|---|
| M1 | 2026-12-05 | `scripts/check-inputs.sh` | SHA-256 comparison disabled | test-scripts "one changed byte fails" (exit 0, want 1) | yes |
| M2 | 2026-12-05 | `scripts/check-inputs.sh` | stray-file complaint disabled | test-scripts "stray file fails" (exit 0, want 1) | yes |
| M3 | 2026-12-05 | `loader/load_movies.py` | SHA-256 comparison disabled | `test_changed_byte_is_refused_before_reading` | yes |
| M4 | 2026-12-05 | `loader/load_movies.py` | NOT NULL removed from `actors.first_name` | `test_null_in_not_null_column_is_refused` | yes |
| M5 | 2026-12-05 | `loader/load_movies.py` | row-count comparison disabled | `test_row_count_mismatch_is_refused` | yes |
| M6 | 2026-12-05 | `internal/cli/cli.go` | `ExitCode` maps a usage error to 1 instead of 2 | `TestParseRejects` (36 sub-tests) and `TestExitCode` | yes |
