# Spec 001 — Personal movie database (v2, 2026-12-05)

Status: v2 after R1 review (`docs/reviews/001-spec-review.md`); awaiting Luis's approval (Phase 4).
Evidence: `docs/spikes/001-data-and-versions.md` (cited as *spike §…*). Steps S1–S13 and criteria C1–C5,
D1–D3: `docs/intake.md`. Rules: `docs/constitution.md` (Art. 1–11).
Changes from v1 are listed in §11.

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
  file (§6.1); a file whose header differs from the schema is refused.
- **FR-1a** Before reading, the loader checks each CSV's size and SHA-256 against `data/MANIFEST.tsv`; any
  difference stops the load with exit 1 naming the file, the expected and the actual hash.
- **FR-2** It writes `data/movies.duckdb` with the tables of §6.1, declared with primary keys, foreign keys
  and NOT NULL, so DuckDB itself rejects duplicate IDs, orphans and missing values.
- **FR-3** After loading, the row count of each table must equal the manifest's; otherwise the load fails.
  The loader writes to a temporary file in `data/` and renames it over `data/movies.duckdb` only after every
  check passes, so a failed or interrupted load leaves the previous database untouched and no temporary file.
- **FR-13** `scripts/check-inputs.sh` verifies the data folder (Art. 9): exactly the four CSVs and the
  manifest (no stray files), each file's size and SHA-256 equal the manifest, header line equal to §6.1,
  UTF-8 text, each file under 50 MB. It runs before committing data, and inside `measure.sh` and
  `acceptance.sh`. Exit 0 pass, 1 fail with the reason.

### Go application `movies` — S5, S6, S9
Common: global flags `--db PATH` (default `data/movies.duckdb`), `--collection PATH` (default
`~/.go-movie-database/collection.duckdb`), `--verbose`. Results go to stdout; messages and logs to stderr.
- **FR-4** `movies info` — database path, DuckDB version, row count per table with "ok" or "differs from
  manifest (expected N)", and the collection path with its number of entries (0 if the file does not exist).
- **FR-5** `movies top-genres [--min-movies N] [--limit N]` — genres with at least N movies (default 1),
  ordered by mean IMDb rank (highest first, ties by name), each with its movie count and mean rank to two
  decimals; at most `--limit` rows (default all). Always ends with the line
  `Not counted: K movies have no genre.` (Art. 3; K = 1,279 on the real data), and, if `--min-movies`
  removed genres, `Hidden: G genres with fewer than N movies.`
- **FR-6** `movies search TEXT [--year YYYY] [--limit N]` — titles containing TEXT, case-insensitive, with
  TEXT matched literally (`%`, `_`, `'` have no special meaning). Order: exact title matches (case-insensitive)
  first, then by rank (highest first), then title. Shows id, title, year, rank. At most `--limit` rows
  (default 20); when more match, ends with `Showing L of M matches; use --limit to see more.` When none match:
  `No titles contain "TEXT"` (plus ` in YYYY` if `--year`), exit 0.
- **FR-7** `movies cast MOVIE_ID` — header line with title, year, rank and genres (`no genre listed` when
  none); then one line per actor (last name, first name, role), sorted by last then first name, with `—` for
  an empty role; an actor with several roles in the movie gets one line per role. Ends with
  `N actors, R roles.` Unknown MOVIE_ID: exit 1, `no movie with id N`.
- **FR-8** `movies collection add MOVIE_ID --location TEXT [--rating N]`.
  New entry: stored with the location, the rating if given (otherwise unrated) and the time added; prints
  `Added "TITLE" (YEAR) at LOCATION, rated N` (or `, unrated`). Existing entry: location replaced; rating
  replaced only if `--rating` is given (otherwise kept); prints `Updated "TITLE" (YEAR) at LOCATION, …` ending
  `rated N`, `rating kept at N` or `unrated`, so the rating in effect is always stated (R2-01). MOVIE_ID not in the IMDb database: exit 1,
  `no movie with id N; find ids with "movies search"`.
- **FR-9** `movies collection list [--genre G]` — one line per entry: id, title, year, IMDb rank, location,
  personal rating (`—` if unrated), sorted by title. `--genre` keeps entries having that genre. Entries whose
  movie is missing from the current IMDb database are listed last as `(id N: not in the IMDb database)` with
  their location. Ends with `N movies (U unrated, X not in the IMDb database).` Empty collection or missing
  collection file: `Your collection is empty; add a movie with "movies collection add"`, exit 0.
- **FR-10** `movies collection compare` — for rated entries found in the IMDb database: title, personal
  rating, IMDb rank, difference (personal − IMDb, one decimal, signed, never `-0.0`), sorted by difference
  **largest first**, ties by title (R2-02). Ends with
  `Mean difference D over R rated movies; not compared: U unrated, X not in the IMDb database.`
  No rated entries: `No rated movies to compare; add a rating with "movies collection add ID --location … --rating N"`,
  exit 0, and no mean is printed.
- **FR-11** `movies collection remove MOVIE_ID` — removes the entry, prints `Removed "TITLE"` (or
  `Removed id N` if not in the IMDb database). Not in the collection: exit 1, `movie N is not in your collection`.
- **FR-12** `movies help`, `movies` with no arguments, and `movies COMMAND -h` print usage for every command
  (exit 0 for help; exit 2 for no arguments, with the usage).

### Reuse — C3
- **FR-R1** All database access is in Go package `moviedb` (no flag parsing, no printing, no `os.Exit`); the
  command in `cmd/movies` only parses and validates input, calls `moviedb`, and formats output.
- **FR-R2** `moviedb` works on any DuckDB file with the §6.1 tables; its tests create their own small files.

### Documentation — S7–S11, D2, D3
- **FR-D1** README sections: setup of the database (S7, DuckDB; notes the brief's "SQLite" wording, Q1),
  personal-collection design (S8), purpose, interactions and the case for a Go app over IMDb (S9),
  enhancements (S10), recommender data and tables (S11), Python vs Go performance (S12, generated tables),
  Limits (§8), how to build, test and use, **GenAI Tools** (D3) linking `docs/ai-dialogs/INDEX.md`.

## 5. Non-functional requirements
- **NFR-1** Correctness first: every query has a test on synthetic data with a known answer.
- **NFR-2** Inputs validated before any file is opened (§8.1); SQL always uses parameters, never values
  built into the SQL text.
- **NFR-3** Every command opens the IMDb database read-only; only the collection file (§6.2) is ever written.
- **NFR-4** Exit codes. **2 = the command line itself is wrong** (unknown command, unknown flag, missing or
  extra argument, value out of range) — decided before touching any file. **1 = something found at run time**
  (database or collection missing, unreadable, wrong schema, locked; movie id not found; query failure).
  0 = success, including "no results". Messages go to stderr, in plain language, with the fix when there is one.
- **NFR-5** Metrics (C2, S12), defined in the table below; produced by `scripts/measure.sh` on the Mac
  into `results/`, each file recording commit, date, machine, CPU count, OS, Go, Python, Polars and DuckDB
  versions. `--verbose` writes `log/slog` text lines to stderr with each step's duration in ms.

  | Metric | Unit | Definition and boundary |
  |---|---|---|
  | query_ms | ms | Wall time of one query inside an already-open connection, from issuing it to reading the last row. 3 warm-ups, then 30 runs; report median, min, max. Same SQL, same file, same thread setting in Python and Go. |
  | process_ms | ms | Wall time of one whole run of the program for a command (start-up, open, query, print, exit); median of 10 runs. |
  | peak_rss_mb | MB | Maximum resident set size of that whole process, from the kernel's rusage via `os.wait4` (the counter `/usr/bin/time -l` prints; amended 2026-12-05), largest over the runs, ÷ 1,048,576. |
  | ns/op, B/op, allocs/op | as named | Go benchmarks of `moviedb` functions (`go test -bench -benchmem`) on the real database; Go heap only (DuckDB's C memory is not included; peak_rss_mb covers it). |
  | load_s | s | Wall time of `loader/load_movies.py`, median of 3 runs. |
- **NFR-6** Same DuckDB release in Python and Go (Art. 7): duckdb 2.0.1 / duckdb-go v2.20001.0.
- **NFR-7** Builds with `go build` on macOS arm64 (official machine); `go.mod` declares go 1.24.
- **NFR-8** Every command on the full data finishes within 1 s (process_ms) on the Mac.

## 6. Data model

### 6.1 IMDb database `data/movies.duckdb` (generated, git-ignored)
| Table | Columns | Keys |
|---|---|---|
| movies | movie_id BIGINT, name VARCHAR NOT NULL, year SMALLINT NOT NULL, rank DOUBLE NOT NULL | PK movie_id |
| genres | movie_id BIGINT NOT NULL, genre VARCHAR NOT NULL | PK (movie_id, genre); FK movie_id → movies |
| actors | actor_id BIGINT, first_name VARCHAR NOT NULL, last_name VARCHAR NOT NULL, gender VARCHAR NOT NULL (M/F) | PK actor_id |
| roles | actor_id BIGINT NOT NULL, movie_id BIGINT NOT NULL, role VARCHAR (nullable: 8.6 % empty) | no PK (spike finding 6); FK actor_id → actors, movie_id → movies |

NOT NULL matches the profile (no nulls in any column but `role`); a future file with nulls is refused, not
loaded silently. The valid genres for `--genre` are read from the database (`SELECT DISTINCT genre`), not
written into the program.

### 6.2 Personal collection `~/.go-movie-database/collection.duckdb` (outside the repository)
| Table | Columns | Keys |
|---|---|---|
| collection | movie_id BIGINT, location VARCHAR NOT NULL, personal_rating SMALLINT NULL CHECK (1–10), added_at TIMESTAMP NOT NULL | PK movie_id |

Rules:
- Collection commands open this file read-write and `ATTACH` the IMDb file `(READ_ONLY)` as `imdb`.
- With no `--collection` and no known home folder there is **no default** (a relative path could fall inside the
  repository): collection commands fail with exit 1, `… pass --collection PATH`; `info` says so (R2-05).
- **Write commands** (`add`) create the folder (permissions 0700) and the file on first use. **Read and
  remove commands** never create them: a missing file means an empty collection.
- The movie id of a new entry must exist in the attached IMDb database (checked by the program: there is
  no foreign key across files). Entries whose movie later disappears (another `--db`) are kept and reported
  (FR-9, FR-10), never deleted silently.
- If the IMDb file cannot be attached (missing, wrong schema), the command fails as in §8.2.

## 7. Acceptance criteria
| ID | Criterion | Test |
|---|---|---|
| AC-1 | Loader builds `data/movies.duckdb`; counts equal the manifest (11,502 / 18,548 / 130,002 / 203,027) | loader test + `movies info` in acceptance |
| AC-2 | Loader refuses a wrong header, an orphan genre row, a duplicate id and a null in a NOT NULL column; previous database untouched, no temporary file left | loader tests on synthetic CSVs |
| AC-3 | `top-genres` on synthetic data: known order, counts, ties by name, `--min-movies` hiding line, genreless line | Go unit test |
| AC-4 | `top-genres` on real data: Documentary 6.98 first, Horror 5.25 last, `Not counted: 1279 movies have no genre.` | acceptance |
| AC-5 | `search`: case-insensitive; exact matches first (`X` → the movie "X" first); `--year`, `--limit` and the "Showing L of M" line; `%`, `_`, `'` matched literally; no-match message, exit 0 | Go unit tests + acceptance |
| AC-6 | `cast`: header with genres or "no genre listed"; `—` for empty roles; one line per role; totals line; unknown id → exit 1 | unit + binary tests |
| AC-7a | `collection add` new entry with and without rating; unknown movie refused (exit 1) | unit tests on temp files |
| AC-7b | `collection add` on an existing entry: location replaced; rating kept when `--rating` absent, replaced when given | unit tests |
| AC-7c | `collection list`: order, `—` for unrated, `--genre` filter, totals line, empty message; missing file not created | unit + binary tests |
| AC-7d | Entries missing from the IMDb database are listed last, counted, excluded from compare, never deleted | unit test with two IMDb files |
| AC-7e | `collection compare`: differences (largest first, ties by title; no `-0.0`) and mean over rated entries only; "no rated movies" message prints no mean; `remove` of an absent entry → exit 1 | unit + binary tests |
| AC-8 | Every invalid input in §8.1 → exit 2 and its message, with no file opened; tested on the built binary | `scripts/acceptance.sh` |
| AC-9 | Missing IMDb database → exit 1 with the build command; non-movie DuckDB file → exit 1 naming the missing table | binary tests |
| AC-10 | Every read command leaves the IMDb file byte-identical (SHA-256 before = after) | acceptance |
| AC-11 | `moviedb` does not import `flag` and calls neither `fmt.Print*` nor `os.Exit` (amended 2026-12-05: it needs `os` to check and create files) | acceptance (`go list`/grep) |
| AC-12 | `scripts/measure.sh` writes `results/*.tsv` with the NFR-5 metrics and environment header, refusing a dirty or stale clone; NFR-8 holds for every command; no measured code changed since the commit the results name (R2-03) | measure run on the Mac; acceptance (`git diff` from the measured commit) |
| AC-13 | `scripts/acceptance.sh` passes on a fresh clone on the Mac | Phase 10 |
| AC-14 | Mutation checks recorded in `docs/mutation-checks.md`: for each critical behaviour — genreless count line, exact-first search order, literal `%`/`_` matching, rating kept on update, orphan entries kept, exit-code mapping, loader hash/count refusal, read-only open — a deliberate code change makes at least one test fail for a behavioural reason (not a compile error). Pass = all listed mutations caught. | Phase 5 |
| AC-15 | Loader and `check-inputs.sh` refuse a CSV whose bytes differ from the manifest (one changed byte), a stray file, and a missing file; both pass on the real data | script tests (pass and fail cases, Art. 6/Principle 6) |
| AC-16 | Python and Go dependency versions equal NFR-6 (`requirements.txt`, `go.mod`; `movies info` prints v2.0.1) | acceptance |
| AC-17 | Art. 2: regenerating the README tables from `results/` produces no diff | acceptance (`readme-tables.sh --check`) |
| AC-18 | Art. 8: no `*.duckdb` file and nothing under a collection folder is tracked by Git | acceptance (`git ls-files`) |
| AC-19 | Art. 11/D3: README has a `## GenAI Tools` section naming Claude (Pro) and Gemini (Ultra) and linking `docs/ai-dialogs/INDEX.md`, which exists; every relative link in README and the index resolves (R2-07) | acceptance |

D1 (the `.git` URL in Canvas) is an owner step on the Phase 10 checklist, not an automated check.

## 8. Limits and consequences

### 8.1 Boundaries (supported inputs; what is rejected — exit 2, message on stderr, no file opened)
| Input | Accepted | Rejected → message |
|---|---|---|
| command | info, top-genres, search, cast, collection add/list/compare/remove, help | `unknown command "X"; run "movies help"` |
| MOVIE_ID | integer ≥ 1 | `movie id must be a whole number ≥ 1, got "X"` |
| TEXT (search) | 1–100 characters after trimming | `search text must be 1–100 characters` |
| --year | 2000–2004 | `year must be between 2000 and 2004 (the data covers only those years)` |
| --limit | 1–500 | `limit must be between 1 and 500` |
| --min-movies | 1–10000 | `min-movies must be between 1 and 10000` |
| --rating | integer 1–10 | `rating must be a whole number from 1 to 10` |
| --location | 1–100 characters after trimming, no control characters | `location must be 1–100 printable characters` |
| --genre | non-empty, ≤ 30 characters | `genre must be 1–30 characters` (exit 2); a well-formed but unknown genre is a run-time finding: exit 1, `unknown genre "X"; known genres: …` (list read from the database) |
| missing/extra arguments | — | `COMMAND needs …; run "movies COMMAND -h"` |
| --db, --collection paths | non-empty, without `?` (DuckDB reads what follows `?` as options; R2-06) | `--db path must not contain "?" …` |

Data limits (README *Limits*): years 2000–2004 only, 2004 partial; IMDb ranks as in the archive copy
(last modified 2022-08-20); role text truncated at 29 characters in the source; titles keep IMDb's quotes
and "Title, The" order (search for "matrix" finds "Matrix, The").

### 8.2 Failure behaviour (exit 1 unless stated)
| Situation | Message / behaviour |
|---|---|
| IMDb database missing | `database not found at PATH; build it with: .venv/bin/python loader/load_movies.py` |
| File is not a movie database | `PATH is not a movie database: table T is missing` |
| File written by an incompatible DuckDB | `cannot open PATH with DuckDB v2.0.1: <driver message>; rebuild it with the loader` |
| Collection file locked by another program | `the collection is in use by another program; close it and try again` |
| Collection folder cannot be created / written | `cannot write PATH: <reason>` |
| Loader: hash, header, key, null or count failure | names the file and the check; temporary file removed; previous database untouched |
| Loader interrupted / disk full | only the temporary file is affected; it is removed on the next run; previous database untouched |
| Network loss | not applicable: no network at run time |

### 8.3 Unintended consequences
| Area | Risk | Guard |
|---|---|---|
| Data — privacy | Personal collection (what you own, where) published on GitHub | Collection file outside the repository by default (Art. 8); `.gitignore` covers `*.duckdb`; AC-18 |
| Data — loss | Rebuilding the IMDb database erases the collection; switching `--db` deletes entries | Separate files (§6.2); entries never deleted except by `remove` (AC-7d) |
| Data — overwriting | A read command changes or locks the IMDb file | Read-only open (NFR-3), AC-10 |
| Users — misleading output | "Best genre" driven by tiny genres or by Shorts/Documentaries; genreless movies silently missing | Counts shown, `--min-movies`, genreless line (FR-5); README note |
| Users — silent wrong answers | Empty result read as "no such movie"; a mean over nothing; truncated lists read as complete | Explicit no-match, "no rated movies" and "Showing L of M" lines; tests (AC-5, AC-7e) |
| Users — wrong year scope | Searching for a 2010 film returns nothing without explanation | `--year` bounds message; no-match message; README *Limits* |
| External | IMDb data reused beyond coursework | Provenance and terms note in `data/MANIFEST.tsv` and README |

## 9. Traceability
| Req | S | C/D |
|---|---|---|
| FR-1–3, FR-1a, FR-13, §6.1 | S1–S4 | C3, C2 |
| FR-4–7, FR-12 | S5, S6 | C3, C5 |
| FR-8–11, §6.2 | S8 (built, beyond README) | C3, C5 |
| FR-R1–R2 | S5 | C3 |
| FR-D1, AC-17–19 | S7–S12 | C4, D2, D3 |
| NFR-1, AC-3–8, AC-14–15 | S6 | C2 |
| NFR-4, §8 | — | C5 |
| NFR-5, AC-12 | S12 | C2 |
| NFR-6–7, AC-16 | S4, S5 | C3, C5 |

## 10. Open decisions (recommendation and reason; R1 reviewer agreed with all eight)
- **Q1** The brief's README step says "SQLite". → Describe the **DuckDB** setup and note the wording.
  *Reason:* every other step names DuckDB; S13 (SQLite) is cut.
- **Q2** Where the collection lives. → **Separate file in `~/.go-movie-database/`**. *Reason:* privacy and no
  loss on rebuild (§8.3).
- **Q3** Interface. → **CLI subcommands**. *Reason:* every input validated and tested on the built binary.
- **Q4** Commit the four CSVs (8.7 MB) to the public repository. → **Yes, with manifest and terms note.**
  *Reason:* a fresh clone must rebuild the database (AC-13); data is public, coursework use.
- **Q5** Personal rating scale. → **Whole numbers 1–10.** *Reason:* comparable with IMDb's 1–10 rank.
- **Q6** S12 timing method. → As NFR-5 (query_ms: 3 warm-ups, 30 runs, median; process_ms separate).
- **Q7** A `suggest` command. → **README design only (S11)**, code only if the build ends early.
- **Q8** Executable (C5). → macOS binary via `scripts/build.sh`, a minimal `.app` wrapper only if time
  allows; Windows documented, not built (spike addendum B).

## 11. Changes from v1 (R1 triage, `docs/reviews/001-spec-review.md`)
FR-1a, FR-13, AC-15 (R1-01) · output and update contracts FR-5–FR-12, AC-5–AC-7e (R1-02) · NFR-5 metric
table, AC-12 (R1-03) · NOT NULL, genres from the database, search minimum 1 character with exact matches
first (R1-04) · §6.2 rules, missing-from-IMDb entries (R1-05) · AC-17–AC-19, D1 on owner checklist (R1-06) ·
AC-14 defined (R1-07) · NFR-4 rule and §8.2 messages (R1-08).
