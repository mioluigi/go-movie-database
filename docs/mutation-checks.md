# Mutation checks (AC-14)

Each row: a deliberate change to the code, the test that must fail, and whether it failed for a
behavioural reason (a compile error does not count, L-W6-14). Restored after each check.

| # | Date | Where | Mutation | Test that failed | Caught |
|---|---|---|---|---|---|
| M1 | 2026-12-05 | `scripts/check-inputs.sh` | SHA-256 comparison disabled | test-scripts "one changed byte fails" (exit 0, want 1) | yes |
| M2 | 2026-12-05 | `scripts/check-inputs.sh` | stray-file complaint disabled | test-scripts "stray file fails" (exit 0, want 1) | yes |
