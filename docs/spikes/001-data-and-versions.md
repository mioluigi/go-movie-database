# Spike 001 — The real data, and Python ↔ Go DuckDB compatibility

Started 2026-12-05. Throwaway evidence; findings feed the spec.

## Environment probe (Claude's workspace, 2026-12-05)
- Go 1.24.7 linux/amd64, gcc present; Python 3.13; Polars 2.2.0; DuckDB (Python) 2.0.1; pyarrow installed.
- GitHub over git: reachable (clone, push). **Go module proxy (`proxy.golang.org`): blocked.**
  Consequence: code importing the DuckDB Go driver is first compiled and tested on the Mac.
- Northwestern archive and Canvas: blocked. The CSVs reached the workspace as chat attachments (used here
  for profiling only); the committed copies must match the hashes of Luis's downloads.

## Riskiest assumption: Go can open the file Python writes
- Latest DuckDB Go driver: `github.com/duckdb/duckdb-go/v2 v2.20001.0` (go.mod requires
  `duckdb-go-bindings v0.20001.0`, i.e. DuckDB 2.0.1; tag scheme v2.MMmmpp). Found from the GitHub repo.
- Python DuckDB in the workspace: 2.0.1 (`select version()` → `v2.0.1`).
- **Prediction P1:** a file written by Python DuckDB 2.0.x opens in the Go driver v2.20001.0 and returns
  identical query results. *Assumes* the Mac's Python DuckDB is also 2.0.x (not yet known). If the Mac has a
  newer Python DuckDB than the driver, the file may not open. **Status: to test on the Mac.**

## The data (all rows profiled with Polars; SHA-256 of the workspace copies)

| File | Rows | Columns | SHA-256 (first 12) |
|---|---:|---|---|
| movies | 11,502 | movie_id, name, year, rank | 565a45116141 |
| genres | 18,548 | movie_id, genre | c93e17bf2d26 |
| actors | 130,002 | actor_id, first_name, last_name, gender | 32da98d1062a |
| roles | 203,027 | actor_id, movie_id, role | cb29236683c2 |

Findings that become requirements or documented limits:
1. `movie_id` and `actor_id` are unique; no foreign-key orphans in genres or roles; every actor has a role.
2. Years run 2000–2004 only (2004 has 1,138 movies, under half the other years: a partial year).
3. `rank` is present for every movie, range 1.0–9.9.
4. **1,279 movies (11 %) have no genre.** An inner join on genres silently leaves them out (constitution Art. 3).
5. 19 genres; Short (2,055) and Documentary (1,047) are large and rank highest, which a "best genre"
   answer should mention. Spike query (inner join, mean rank): Documentary 6.98 … Horror 5.25.
6. **`role` is empty in 17,386 roles (8.6 %)** → nullable column. 6 actor–movie pairs carry 2–3 roles each,
   so (actor_id, movie_id) is not a key. Role text is cut at 29 characters in the source
   ("The Tonight Show with Jay Len").
7. 539 titles and 10 last names carry literal single quotes from IMDb (`'15'`, `'El Cigala'`); titles hold
   commas and IMDb's "Title, The" ordering. Kept as is; matters for search.
8. Actors file is UTF-8 with accents (José); movies and genres are ASCII.

Load in the workspace (Polars → DuckDB, 4 tables): 3.2 s, database file 5.0 MB.

## Addendum A — P1 tested on the Mac (2026-12-05 18:21 ET) — CONFIRMED
Evidence: output of `docs/spikes/001/run_on_mac.sh` pasted by Luis.
- Mac: macOS 27.2.1, arm64, 10 cores, Go 1.27.2, Apple clang 21, Python 3.12.7 (conda base; the spike used
  a `.venv` with the pinned `requirements.txt`: polars 2.2.0, duckdb 2.0.1, pyarrow 26.0.1).
- The SHA-256 of Luis's four downloads equal the workspace copies (table above, all 64 hex digits).
- Python wrote the file; the Go driver v2.20001.0 opened it read-only; both report `v2.0.1`, the same row
  counts, and the same 19 genre lines to 6 decimals. Mac output = workspace output (`diff` empty).
- Python load + query: about 1 s on the Mac; first `go build` with the driver: 26 s (downloads + cgo link).

## Addendum B — Driver defaults (decisions someone else made)
From the duckdb-go README (v2.20001.0):
- Opening a path with no options is **read-write**: a reader can change or lock the file. Our program opens
  the IMDb database `access_mode=read_only` unless it is writing the personal-collection table.
- `threads` defaults to DuckDB's own setting (all cores); recorded with every measurement.
- **cgo is required.** Go turns cgo off when cross-compiling, so a Windows `.exe` cannot be built on the Mac
  without a Windows C toolchain. The driver ships prebuilt libraries for darwin-arm64/amd64, linux-amd64/arm64,
  windows-amd64. Consequence for C5: we build and test a macOS binary (and `.app` bundle if time allows) and
  document the Windows build as "build on Windows with gcc (MinGW)" — documented, not tested.
- The driver pulls in Apache Arrow and about 20 modules (`go.sum` from the Mac).

## Pre-mortem — "It is Monday and this failed. Why?"
| # | Cause | Guard |
|---|---|---|
| 1 | Ran out of time on optional work and narrative README sections | Scope cut (drop S13); README narrative sections (S7–S11) drafted early from the spec, not at the end |
| 2 | Grader cannot build or run it (cgo, Python env, missing database file) | One `scripts/build.sh` and `make`-free instructions; acceptance on a fresh clone of the Mac; clear message if the database file is missing |
| 3 | Silently wrong answers: genreless movies dropped, empty-role rows, tiny genres topping a ranking | Row-count checks against the manifest; queries state how many rows they cover; minimum-count option for rankings; tests on synthetic data with known answers |
| 4 | Go code that only works on the real 5 MB file, or tests that need the network | Query package tested on small synthetic DuckDB files created by the tests themselves |
| 5 | Version drift: Python or Go DuckDB upgraded on one side | Pinned in `requirements.txt` and `go.mod`; program prints the DuckDB version; check in acceptance |

Gate: the riskiest assumption is confirmed; the plan does not need to change.

## Addendum C — Design checks for spec v1 (workspace, DuckDB 2.0.1, 2026-12-05 18:50 ET)
Script: `/tmp/spike2.py` (throwaway), on the real CSVs.
- Loading through tables declared with PRIMARY and FOREIGN KEYs (INSERT … SELECT from Polars): 1.56 s.
  DuckDB refused an orphan genre row and a duplicate movie_id (`ConstraintException`) → FR-2 holds.
- A collection file can `ATTACH` the IMDb file `(READ_ONLY)` and join `imdb.movies`; a write to the attached
  file is refused (`InvalidInputException`); the IMDb file's SHA-256 is unchanged afterwards → §6.2, AC-10.
- A second process opening the collection while another holds it fails with
  `IO Error: Could not set lock on file …` → the "in use" message of §8.2 must translate this error.

## Addendum D — Go + DuckDB tests in the builder's workspace (2026-12-05 19:00 ET)
The workspace cannot fetch `go.duckdb.org/libduckdb/linux-amd64` (decision log). Python's DuckDB 2.0.1
extension exports the DuckDB C API (1,783 `duckdb_*` symbols), so the driver's `duckdb_use_lib` build tag can
link to it (plus `libpython3.13` for the symbols it needs). With that, the Go spike printed output identical
to Python's. This is a **workspace-only** build used to run `moviedb` tests before the Mac; the Mac builds
with the driver's own prebuilt library and is the official result (L-W5-03). `go.sum` is not modified
(`-mod=readonly`).

## Addendum E — Accents missing from titles (found running T10 on the real data, 2026-12-05)
The movies file is pure ASCII (finding 8) because non-ASCII letters were **removed**, not transliterated:
"Torrente 2: Misin en Marbella" (Misión), "Cinquantenaire du deuxime sexe" (deuxième). Actors keep their
accents (José). Consequence: searching "misión" finds nothing, "misin" does. Documented in README *Limits*;
not repaired (we load the source unchanged, constitution Art. 3).

## Addendum F — Predictions P2 and P3 checked on the Mac (results of commit 10984d9, 2026-12-05 19:09 ET)
Source: `results/query_ms.tsv`, `results/process.tsv` (generated into the README; figures not retyped here).
- **P2** (Python and Go query times within ×2; assumed result sets under 1,000 rows): **held** — see the
  README headline for the measured range. Both clients call the same DuckDB engine; client conversion is minor
  for small results, as assumed.
- **P3** (`movies` commands under 200 ms at the median; assumed opening the file is cheap): **held**.
- Cross-check (L-W5-02): `moviedb` benchmark times exceed the single-query times for TopGenres and Cast, which
  run 2 and 3 queries respectively — consistent, not a contradiction.
- Note: the `os` field of these results ends with a stray space (from `sw_vers`); `measure.sh` now trims it for
  future runs. These results were not re-measured for that.
- **Re-measured after the R2 fixes** on commit c1a1987 (2026-12-05 19:44 ET, results in `results/`, README
  regenerated): P2 and P3 still held; the prose of the README was re-checked against the new tables.
