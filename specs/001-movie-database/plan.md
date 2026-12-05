# Plan 001 — How we build spec 001 (v1, 2026-12-05)

## 1. Layout and why
```
data/                 four CSVs + MANIFEST.tsv (committed; Q4)
loader/               load_movies.py (CSV → Polars → DuckDB) and test_load_movies.py (unittest)
moviedb/              Go package: all database access (FR-R1); tests build tiny DuckDB files themselves
internal/cli/         Go package: argument parsing and validation, exit-code mapping; imports no driver
cmd/movies/           main: wires internal/cli → moviedb → formatted output
scripts/              check-inputs.sh, build.sh, measure.sh, bench_python.py, readme-tables.sh,
                      acceptance.sh, test-scripts.sh (pass/fail cases for the scripts themselves)
results/              measurement outputs (TSV) read by readme-tables.sh
```
- **`internal/cli` separate from `cmd/movies`.** Validation is the larger part of C5 and must be tested
  thoroughly. Kept free of the DuckDB driver, it compiles and tests in Claude's workspace (which cannot fetch
  the driver) as well as on the Mac, so most input tests run on both machines.
- **`moviedb` returns typed results, never text.** Formatting lives in `cmd/movies`, so a future web or TUI
  front end can reuse `moviedb` unchanged (FR-R1, C3).
- **Standard library `flag` with one `FlagSet` per subcommand**, no CLI framework: fewer dependencies, and
  `flag.ContinueOnError` lets us own every message and exit code (NFR-4).
- **`database/sql` with the duckdb-go driver**, parameters (`?`) for every value (NFR-2). LIKE patterns are
  built by escaping `\`, `%`, `_` and using `ESCAPE '\'` so user text matches literally (AC-5).
- **Read-only IMDb connection** by DSN `?access_mode=read_only` (NFR-3). The collection connection opens
  the collection file and runs `ATTACH 'imdb.duckdb' AS imdb (READ_ONLY)` (spike addendum C).
- **Errors.** `moviedb` returns sentinel/typed errors (`ErrNotFound`, `ErrNotMovieDB`, `ErrLocked`,
  `ErrDatabaseMissing`); `internal/cli` maps them to exit 1 and message text; usage errors → exit 2 (NFR-4).
  The lock error is recognised from the driver message "Could not set lock" (spike addendum C).
- **Logging.** `log/slog` text handler on stderr at Info when `--verbose`, otherwise discarded (NFR-5).
- **Loader atomicity.** Write `data/.movies.duckdb.tmp-<pid>`, run all checks, `os.replace` onto
  `data/movies.duckdb`; remove stale `*.tmp-*` at start (FR-3).
- **Go version.** `go 1.24` in `go.mod` (decision log); `go.sum` generated on the Mac (L-W7-06).

## 2. Test strategy
| Layer | Where it runs | What it proves |
|---|---|---|
| Python unit tests (`python -m unittest`) on synthetic CSVs written in a temp folder, plus one test on the real data | workspace + Mac | AC-1, AC-2, AC-15 (loader) |
| Script tests (`scripts/test-scripts.sh`): each guard on a passing and a failing case | workspace + Mac | AC-15 (check-inputs), Principle 6 |
| `internal/cli` table-driven tests | workspace + Mac | every §8.1 row → exit 2 and message (AC-8 at unit level) |
| `moviedb` tests on tiny DuckDB files built in `t.TempDir()` with known answers | Mac (driver) | AC-3, AC-5–AC-7e, AC-9 |
| Binary tests in `scripts/acceptance.sh` on the built `bin/movies` (never `go run`, L-W6-14) | Mac | AC-4, AC-8–AC-11, AC-16–AC-19 |
| Mutation checks, recorded in `docs/mutation-checks.md` | Mac | AC-14 |
| `go test -race` on `moviedb` | Mac | concurrency safety of `database/sql` use |

No test touches the network. Synthetic fixtures copy the real data's shape (quoted titles, empty roles,
genreless movies, an actor with two roles in one movie; spike findings 4–7, L-W7-12).

## 3. Measurement strategy (S12, NFR-5)
`scripts/measure.sh` (Mac only) refuses a dirty working tree or a clone behind `origin/main`, runs
`check-inputs.sh`, records the commit and environment, then:
1. `load_s`: loader ×3.
2. `query_ms`: `scripts/bench_python.py` and the Go benchmark program run the **same three SQL statements**
   (top-genres JOIN, title search, cast of one movie) on the same file, read-only, default threads:
   3 warm-ups + 30 timed runs each; medians, min, max to `results/query_ms.tsv`.
3. `process_ms` and `peak_rss_mb`: each `movies` command ×10 under `/usr/bin/time -l` →
   `results/process.tsv`.
4. Go micro-benchmarks `go test -bench . -benchmem ./moviedb` → `results/go_bench.txt`.

`scripts/readme-tables.sh` turns `results/` into the README tables and headline between markers;
`--check` regenerates and diffs (AC-17). Predictions (to be checked, Principle 3): P2 — Python and Go
query_ms within ×2 of each other, since both call the same DuckDB C++ engine and results are small;
*assumes* result sets under 1,000 rows, so conversion cost is minor. P3 — `movies` process_ms < 200 ms;
*assumes* opening a 5 MB file is cheap.

## 4. Hand-offs
Claude cannot fetch the Go driver (spike §probe). Go code that imports `moviedb` is written here and tested
on the Mac in batches: each batch is one paste-safe block (`git pull`, `go test ./...`, report). Luis pushes
only `go.mod`/`go.sum` (T01) and nothing else; results of measurement are pushed by `measure.sh`'s final
step after he confirms.
