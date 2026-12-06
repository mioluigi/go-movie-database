# Tasks 001 (v1, 2026-12-05) — ordered, test-first

«you» = Claude's workspace · «Mac» = Luis runs a block. One task per commit; message starts with the ID.

| ID | Task | Where | Done when |
|---|---|---|---|
| T01 | Go module skeleton: `go.mod` (go 1.24, duckdb-go v2.20001.0), empty packages; Luis runs `go mod tidy` and pushes `go.sum` | you → Mac | `go build ./...` passes on the Mac; `go.sum` on `origin/main` |
| T02 | `data/MANIFEST.tsv` (source, terms note, size, SHA-256, capture time) + `scripts/check-inputs.sh`; tests first in `scripts/test-scripts.sh` (pass on real data; fail on changed byte, stray file, missing file, bad header); then commit the CSVs | you | test-scripts passes both kinds of case; CSVs committed only after check passes (AC-15) |
| T03 | Loader tests first (synthetic CSVs: good, wrong header, orphan, duplicate id, null, hash mismatch; temp file removed; old DB untouched), then `loader/load_movies.py` | you; Mac re-run | `python -m unittest` passes in both places; real load gives manifest counts (AC-1, AC-2, AC-15) |
| T04 | `internal/cli`: table tests for every §8.1 row and help/usage, then parser/validator and exit-code mapping | you; Mac re-run | `go test ./internal/cli` passes (AC-8 unit level) |
| T05 | `moviedb.Open`/schema check/`Info` + typed errors; tests first (missing file, non-movie file, counts) | you → Mac | `go test ./moviedb` passes on Mac (AC-9 unit) |
| T06 | `moviedb.TopGenres` with min-movies, limit, genreless and hidden counts; tests first | you → Mac | AC-3 |
| T07 | `moviedb.Search` (literal LIKE, exact first, year, limit, total count); tests first | you → Mac | AC-5 unit |
| T08 | `moviedb.Cast`; tests first | you → Mac | AC-6 unit |
| T09 | `moviedb` collection: Add/Update, List(genre), Compare, Remove; attach read-only; orphans; lock error; folder creation on write only; tests first | you → Mac | AC-7a–AC-7e |
| T10 | `cmd/movies`: wiring, output formats of FR-4–FR-12, `--verbose` slog | you → Mac | binary runs every command on the real data |
| T11 | `scripts/build.sh`, `scripts/acceptance.sh` (binary tests AC-4, 8–11, 16–19), with its own pass/fail check | you → Mac | acceptance passes on the Mac |
| T12 | Mutation checks → `docs/mutation-checks.md` | Mac (you prepare the mutations) | every listed mutation caught (AC-14) |
| T13 | `scripts/measure.sh`, `scripts/bench_python.py`, Go bench program/benchmarks, `scripts/readme-tables.sh` | you → Mac | `results/` populated on the Mac; P2, P3 checked (AC-12) |
| T14 | README: all FR-D1 sections, Limits, generated tables, GenAI Tools; `docs/ai-dialogs/INDEX.md` | you | AC-17–AC-19 pass |
| T15 | R2 bundle; triage; fixes | you + Luis | `docs/reviews/002-repository-review.md` |
| T16 | Acceptance on a fresh clone; owner checklist (D1 `.git` URL in Canvas) | Mac | AC-13; Luis submits |

Stretch (only if T14 is done by 23:30): `.app` wrapper (Q8), `suggest` command (Q7).

## Status (2026-12-05 19:50 ET)
All tasks done; acceptance on a fresh clone on the Mac: 66 passed, 0 failed (`results/acceptance.txt`, commit 78d9da6).

| Task | Done | Evidence |
|---|---|---|
| T01 | ✓ | 5c76a80 (skeleton), 512cc49 (`go.sum` on the Mac) |
| T02 | ✓ | 7c75c54 |
| T03 | ✓ | 03c4a6b |
| T04 | ✓ | 36e083d |
| T05–T09 | ✓ | cb82ff0 (one commit; see decisions log) |
| T10 | ✓ | bb37e54 |
| T11 | ✓ | 9673b9a |
| T12 | ✓ | `docs/mutation-checks.md` (M1–M13 caught) |
| T13 | ✓ | 5c7df6d, e729864; measured 7b484ca → re-measured 59dc0c6 |
| T14 | ✓ | 10984d9, 35ddac6 |
| T15 | ✓ | c1a1987 (R2 fixes), `docs/reviews/002-repository-review.md` |
| T16 | ✓ | 2170284, 78d9da6 (fresh-clone acceptance); D1 (Canvas URL) is Luis's hand-in step |
| Stretch: `.app`, `suggest` | not done | Q7, Q8: optional; README documents both as further development |
