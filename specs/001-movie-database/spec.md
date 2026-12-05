# Spec 001 — Personal movie database (v1, 2026-12-05)

Status: draft for R1 review. Evidence: `docs/spikes/001-data-and-versions.md` (cited as *spike §…*).
Steps S1–S13 and criteria C1–C5, D1–D3: `docs/intake.md`. Rules: `docs/constitution.md` (Art. 1–11).

## 1. Problem
A movie collector wants to learn Go by building a database-backed application on a public archive of IMDb
data (movies released 2000–2004, with genres, actors and roles). Data science work is often done in Python;
the assignment asks whether Go can take over the application side while sharing one DuckDB database.

## 2. Objective and users
**Objective.** A personal movie companion: a Go command-line application that answers questions about the
IMDb catalogue and keeps the collector's own collection beside it, so questions IMDb alone cannot answer
("which of my movies does IMDb rank highest?", "where are my horror films?", "how do my ratings compare with
IMDb's?") take one command.

**Users.** (U1) The collector, on a Mac, at the terminal. (U2) The grader, who clones the repository,
builds the database and the program, and runs the tests. (U3) A future developer reusing the Go query package.

## 3. Scope
In: S1–S12. Out: S13 (SQLite repeat; scope cut accepted 2026-12-05), a graphical or web interface, IMDb
data after 2004, live IMDb access, multi-user use.

## 4. Functional requirements

### Data load (Python) — S1–S4
- **FR-1** `loader/load_movies.py` reads the four CSVs from `data/` with Polars, using an explicit schema per
  file (§6); a file whose header differs from the schema is refused.
- **FR-2** It writes the DuckDB database `data/movies.duckdb` with the tables of §6, including primary and
  foreign keys, so DuckDB itself rejects duplicate IDs and orphans.
- **FR-3** After loading, row counts in DuckDB must equal those in `data/MANIFEST.tsv`; otherwise the load
  fails and no database file is left in place (it writes to a temporary file and renames it at the end).

### Go application `movies` — S5, S6, S9
- **FR-4** `movies info` — prints the database path, the DuckDB version and the row count of each table,
  and whether each matches the manifest.
- **FR-5** `movies top-genres [--min-movies N] [--limit N]` — genres ordered by mean IMDb rank (a JOIN of
  movies and genres), with the number of movies per genre, and a line stating how many movies have no genre
  and are therefore not counted (spike finding 4).
- **FR-6** `movies search TEXT [--year YYYY] [--limit N]` — titles containing TEXT, case-insensitive, with year and rank,
  ordered by rank (highest first), at most `--limit` rows (default 20).
- **FR-7** `movies cast MOVIE_ID` — the movie's title, year, rank, genres, and its actors with their roles
  (empty roles shown as "—").
- **FR-8** `movies collection add MOVIE_ID --location TEXT [--rating N]` — adds a movie to the collection,
  or updates it if already there.
- **FR-9** `movies collection list [--genre G]` — the collection with title, year, IMDb rank, location and
  personal rating; optional genre filter.
- **FR-10** `movies collection compare` — for rated movies, personal rating next to IMDb rank and the
  difference; summary of mean difference.
- **FR-11** `movies collection remove MOVIE_ID`.
- **FR-12** `movies help` and `movies COMMAND -h` — usage for every command.

### Reuse — C3
- **FR-R1** All database access is in Go package `moviedb` (no flag parsing, no printing); the command in
  `cmd/movies` only parses input, calls `moviedb`, and formats output.
- **FR-R2** `moviedb` works on any DuckDB file with the §6 tables; its tests create their own small files.

### Documentation — S7–S11, D2, D3
- **FR-D1** README sections: setup of the database (S7), personal-collection design (S8), purpose,
  interactions and the case for a Go app over IMDb (S9), enhancements (S10), recommender data and tables
  (S11), Python vs Go performance (S12, generated tables), Limits (§8), how to build, test and use,
  GenAI Tools (D3).

## 5. Non-functional requirements
- **NFR-1** Correctness first: every query has a test on synthetic data with a known answer.
- **NFR-2** Inputs validated before any query (§8.1); SQL always uses parameters, never string-built values.
- **NFR-3** Every command opens the IMDb database read-only; only the collection file (§6.2) is ever written.
- **NFR-4** Exit codes: 0 success, 1 runtime failure (missing or unreadable database, query error),
  2 usage error (unknown command, bad flag or value). Messages on stderr in plain language with the fix.
- **NFR-5** Logs and metrics (C2): `--verbose` writes structured timing logs (`log/slog`) to stderr;
  benchmarks report time and allocations; measurement records peak memory of the whole program.
- **NFR-6** Same DuckDB release in Python and Go (Art. 7): duckdb 2.0.1 / duckdb-go v2.20001.0.
- **NFR-7** Builds with `go build` on macOS arm64 (official machine); `go.mod` declares go 1.24.
- **NFR-8** Every command on the full data answers within 1 s on the Mac (generous; spike load took ~1 s).

## 6. Data model

### 6.1 IMDb database `data/movies.duckdb` (generated, git-ignored)
| Table | Columns | Keys |
|---|---|---|
| movies | movie_id BIGINT, name VARCHAR NOT NULL, year SMALLINT NOT NULL, rank DOUBLE NOT NULL | PK movie_id |
| genres | movie_id BIGINT, genre VARCHAR | PK (movie_id, genre); FK movie_id → movies |
| actors | actor_id BIGINT, first_name VARCHAR, last_name VARCHAR, gender VARCHAR(1) | PK actor_id |
| roles | actor_id BIGINT, movie_id BIGINT, role VARCHAR (nullable) | no PK (spike finding 6); FK actor_id → actors, movie_id → movies |

### 6.2 Personal collection `~/.go-movie-database/collection.duckdb` (outside the repository)
| Table | Columns | Keys |
|---|---|---|
| collection | movie_id BIGINT, location VARCHAR NOT NULL, personal_rating SMALLINT NULL (1–10), added_at TIMESTAMP | PK movie_id |

Collection commands open this file read-write and `ATTACH` the IMDb file read-only to join titles. The
movie_id must exist in the IMDb database (checked by the program, since DuckDB has no cross-file FK).
Path overridable with `--collection PATH`; IMDb path with `--db PATH`.

## 7. Acceptance criteria
| ID | Criterion | Test |
|---|---|---|
| AC-1 | Loader builds `data/movies.duckdb`; counts equal the manifest (11,502 / 18,548 / 130,002 / 203,027) | loader test + `movies info` in acceptance |
| AC-2 | Loader refuses a CSV with a wrong header, and an orphan genre row; no database file left behind | loader tests on synthetic CSVs |
| AC-3 | `top-genres` on synthetic data returns the known order and counts, and the genreless line | Go unit test |
| AC-4 | `top-genres` on real data matches spike 001 (Documentary 6.980898 first, Horror 5.248953 last) | acceptance |
| AC-5 | `search` is case-insensitive, respects `--year` and `--limit`, treats `%`, `_` and `'` in TEXT literally | Go unit tests |
| AC-6 | `cast` lists actors with "—" for empty roles; unknown MOVIE_ID → exit 1 with "no movie with id N" | unit + binary tests |
| AC-7 | Collection add/update/list/compare/remove work; adding an unknown movie is refused | unit tests on temp files |
| AC-8 | Every invalid input in §8.1 → exit 2 and its message; tested on the built binary | `scripts/acceptance.sh` |
| AC-9 | Missing IMDb database → exit 1 with the command that builds it | binary test |
| AC-10 | Running any read command leaves the IMDb file byte-identical (read-only) | acceptance (hash before/after) |
| AC-11 | `moviedb` has no imports of `flag`, `fmt.Print*` or `os.Exit` | test or acceptance grep |
| AC-12 | Python vs Go timings and Go memory are generated into `results/` and README tables | `scripts/measure.sh`, `scripts/readme-tables.sh` |
| AC-13 | `scripts/acceptance.sh` passes on a fresh clone on the Mac | Phase 10 |
| AC-14 | Critical tests are mutation-checked (record in `docs/mutation-checks.md`) | Phase 5 |

## 8. Limits and consequences

### 8.1 Boundaries (supported inputs; what is rejected, with message and exit code)
| Input | Accepted | Rejected → message (exit 2) |
|---|---|---|
| command | info, top-genres, search, cast, collection add/list/compare/remove, help | `unknown command "X"; run "movies help"` |
| MOVIE_ID | integer ≥ 1 | `movie id must be a whole number ≥ 1, got "X"` |
| TEXT (search) | 2–100 characters after trimming | `search text must be 2–100 characters` |
| --year | 2000–2004 | `year must be between 2000 and 2004 (the data covers only those years)` |
| --limit | 1–500 | `limit must be between 1 and 500` |
| --min-movies | 1–10000 | `min-movies must be between 1 and 10000` |
| --rating | integer 1–10 | `rating must be a whole number from 1 to 10` |
| --location | 1–100 characters, no control characters | `location must be 1–100 printable characters` |
| --genre | one of the 19 genres, case-insensitive | `unknown genre "X"; known genres: …` |

Data limits (README *Limits*): years 2000–2004 only, 2004 partial; IMDb ranks as of the archive (2022 copy);
role text truncated at 29 characters in the source; titles keep IMDb's quotes and "Title, The" order.

### 8.2 Failure behaviour
| Situation | Behaviour |
|---|---|
| IMDb database missing | exit 1: `database not found at PATH; build it with: .venv/bin/python loader/load_movies.py` |
| Database of another schema or version | exit 1 naming the missing table or the version found |
| Loader: bad CSV, key violation, count mismatch | exit 1, message names file and row count; temp file removed; old database untouched |
| Loader interrupted / disk full | temp file only; existing database untouched (rename is the last step) |
| Collection file locked by another `movies` process | exit 1: `collection is in use by another program; try again` |
| Network loss | not applicable: no network at run time |

### 8.3 Unintended consequences
| Area | Risk | Guard |
|---|---|---|
| Data — privacy | Personal collection (what you own, where) published on GitHub | Collection file outside the repository by default (Art. 8); `.gitignore` covers `*.duckdb` |
| Data — loss | Rebuilding the IMDb database erases the collection | Separate files (§6.2); loader never touches the collection |
| Data — overwriting | A read command changes or locks the IMDb file | Read-only open (NFR-3), AC-10 |
| Users — misleading output | "Best genre" driven by tiny genres or by Shorts/Documentaries; genreless movies silently missing | Counts shown, `--min-movies`, genreless line (FR-5); README note |
| Users — silent wrong answers | Empty result read as "no such movie"; NaN means | Empty results say so explicitly; means only over non-empty sets; tests |
| Users — wrong year scope | Searching for a 2010 film returns nothing without explanation | `--year` bounds message; README *Limits* |
| External | IMDb data reused beyond coursework | Provenance and terms note in `data/MANIFEST.tsv` and README |

## 9. Traceability
| Req | S | C/D |
|---|---|---|
| FR-1–3, §6.1 | S1–S4 | C3, C2 |
| FR-4–7, FR-12 | S5, S6 | C3, C5 |
| FR-8–11, §6.2 | S8 (built, beyond README) | C3, C5 |
| FR-R1–R2 | S5 | C3 |
| FR-D1 | S7–S12 | C4, D2, D3 |
| NFR-1, AC-3–8, AC-14 | S6 | C2 |
| NFR-4, §8 | — | C5 |
| NFR-5, AC-12 | S12 | C2 |
| NFR-6–7 | S4, S5 | C3, C5 |

## 10. Open decisions (recommendation and reason)
- **Q1** The brief's README step says "SQLite". → Describe the **DuckDB** setup (what we built) and note the
  wording. *Reason:* every other step names DuckDB; S13 (SQLite) is cut.
- **Q2** Where the collection lives. → **Separate file in `~/.go-movie-database/`**. *Reason:* privacy and no
  loss on rebuild (§8.3).
- **Q3** Interface. → **CLI subcommands** (assumed 2026-12-05; Luis did not object). *Reason:* every input
  validated and tested on the built binary; fastest to build well.
- **Q4** Commit the four CSVs (8.7 MB) to the public repository. → **Yes, with manifest and terms note.**
  *Reason:* a fresh clone must rebuild the database (AC-13); data is public, coursework use.
- **Q5** Personal rating scale. → **Whole numbers 1–10.** *Reason:* comparable with IMDb's 1–10 rank;
  simple validation.
- **Q6** S12 timing method. → Same queries on the same file; 30 repetitions after 3 warm-ups; median
  in-process query time for each language; process start reported separately. *Reason:* compares the query
  engines' client paths fairly (both call the same DuckDB 2.0.1).
- **Q7** A `suggest` command. → **README design only (S11)**, code only if the build ends early.
  *Reason:* time; it is optional.
- **Q8** Executable (C5). → macOS binary via `scripts/build.sh`, plus a minimal `.app` wrapper only if
  time allows; Windows documented, not built (spike addendum B). *Reason:* cgo blocks cross-compiling.
