# R2 — Repository review triage (2026-12-05)

Reviewer: Gemini (Ultra plan), reviewing `docs/reviews/r2-bundle.txt` (prompt + 48 files, commit 5ab0c19).
Source: Gemini's findings exported as PDF by Luis ([002-repository-review-gemini.pdf](002-repository-review-gemini.pdf), 4 pages).
Scores given: C1–C5 19/20 each (95/100). The export has **no receipt list and no verdict**, although the
prompt asked for both to be kept (the same gap as R1). Evidence the bundle was read: findings quote
`collection.go`, `output.go`, `measure.sh`, `load_movies.py`, `check-inputs.sh`, `cli.go`, `main.go`,
`readme_tables.py`, results files and `INDEX.md` accurately.

Every testable claim was tested before deciding (Principle 5).

| # | Sev. | Finding (short) | Test | Decision | Change |
|---|---|---|---|---|---|
| R2-01 | high | `collection add` on an existing entry without `--rating` does not say the rating was kept | Ran it: output was `Updated "…" at Shelf B` with no rating | **Accept** | Reply always states the rating in effect (`rated N` / `rating kept at N` / `unrated`); `AddResult.Rating`; FR-8; tests in `moviedb`, `cmd`, acceptance |
| R2-02 | high | Compare order not specified; `%+.1f` can print `-0.0` | `fmt.Printf("%+.1f", -0.02)` → `-0.0` (confirmed) | **Accept** | FR-10/AC-7e say largest first, ties by title; `signedOneDecimal` never prints `-0.0`, with a test |
| R2-03 | high | Results name commit 10984d9; later commits are not re-measured; acceptance only checks that a commit line exists | True: R2 fixes change measured code | **Accept** | Re-measure on the Mac after the fixes; acceptance now fails if any measured code (Go, loader, bench, scripts) changed since the commit the results name (AC-12) |
| R2-04 | med | `wc -l` miscounts a CSV without a final newline; loader reads whole file | `wc -l` gave 1 row, `awk 'END{print NR}'` 2 for a 2-row file without final newline (confirmed) | **Adjust** | Accept the count fix (awk) with a new pass case in `test-scripts.sh` (failed before the fix, passes after). Reject the memory point: the files are ≤ 5 MB and `check-inputs.sh` caps them at 50 MB; reading whole files keeps the hash check simple |
| R2-05 | med | With `HOME` unset the default collection becomes relative and may land in the repository | `env HOME= movies … collection add` created `.go-movie-database/` in the current folder (confirmed) | **Accept** | No default without a home folder; collection commands exit 1 asking for `--collection PATH`; `info` says so; spec §6.2; tests in `cli`, `cmd`, acceptance |
| R2-06 | med | `?` in a `--db` path breaks DuckDB's connection string; search-order description; P2 bounds | `?` path → confusing driver error ending "rebuild it with the loader" (confirmed). README order text matches the SQL (exact first, then rank). P2's `0.5 ≤ r ≤ 2.0` is exactly "within ×2" both ways | **Adjust** | Accept the `?` part, fixed rather than documented: paths with `?` are refused (exit 2) in `internal/cli`; spec §8.1; README Limits. Reject the search-order and P2 parts: the code and text already agree |
| R2-07 | low | INDEX links files that did not exist at review time | True | **Accept** | INDEX lists only existing records (R2 PDF and this triage added); acceptance checks that every relative link in README and INDEX resolves (AC-19) |

Inaccurate reviewer statements recorded (as the process asks): the P2 bounds remark (above); and R2-04's
phrase that the loader "splits on b"\n" only" is accurate but irrelevant to row counts, which the loader takes
from DuckDB, not from line splitting.
