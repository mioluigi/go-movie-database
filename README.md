# go-movie-database

A personal movie companion built on IMDb data for movies released 2000–2004. **Python and Polars** load
the data into a **DuckDB** database; a **Go** command-line program, `movies`, answers questions about the
catalogue and keeps your own movie collection beside it.

MSDS 431 (Northwestern University), Week 10 — *Building a Personal Movie Database*. Developed under
Spec-First, Evidence-Driven Development: [spec](specs/001-movie-database/spec.md) ·
[plan](specs/001-movie-database/plan.md) · [tasks](specs/001-movie-database/tasks.md) ·
[decisions](docs/decisions.md).

```text
$ movies top-genres --min-movies 100          # which genres get the highest IMDb ranks?
$ movies search "matrix"                       # find a title (exact matches first, then by rank)
$ movies cast 207989                           # genres and cast of one movie
$ movies collection add 207989 --location "Shelf A" --rating 8
$ movies collection compare                    # my ratings against IMDb's
```

## Contents
1. [Quick start](#quick-start) · 2. [Using `movies`](#using-movies) · 3. [What is in the repository](#what-is-in-the-repository)
· 4. [Setting up the database](#setting-up-the-database) · 5. [Personal collection](#the-personal-collection)
· 6. [Purpose and a useful Go movie application](#purpose-and-a-useful-go-movie-application)
· 7. [Enhancements and further development](#enhancements-and-further-development)
· 8. [Toward a recommendation system](#toward-a-recommendation-system) · 9. [Python vs Go performance](#python-vs-go-performance)
· 10. [Testing](#testing) · 11. [Building an executable](#building-an-executable) · 12. [Limits](#limits)
· 13. [GenAI Tools](#genai-tools) · 14. [Data source and terms](#data-source-and-terms)

## Quick start

Requirements (macOS): Go 1.24 or newer, the Xcode Command Line Tools (`xcode-select --install`; the DuckDB
driver is built with cgo), Python 3.10 or newer, Git.

```bash
git clone https://github.com/mioluigi/go-movie-database.git
cd go-movie-database
python3 -m venv .venv && .venv/bin/python -m pip install -r requirements.txt   # Polars, DuckDB, pyarrow (pinned)
.venv/bin/python loader/load_movies.py                                         # CSV → Polars → data/movies.duckdb
bash scripts/build.sh                                                          # → bin/movies
bin/movies info
```

`bash scripts/acceptance.sh` does all of the above on a fresh clone and then runs every check (see
[Testing](#testing)).

## Using `movies`

| Command | What it answers |
|---|---|
| `movies info` | Which database is in use, its DuckDB version, the size of each table (checked against the data manifest), and the size of your collection |
| `movies top-genres [--min-movies N] [--limit N]` | Genres ordered by mean IMDb rank (a JOIN of `movies` and `genres`), with how many movies each has; always states how many movies have no genre and were not counted |
| `movies search TEXT [--year YYYY] [--limit N]` | Titles containing TEXT, case-insensitive; exact title matches first, then highest rank; says when the list is cut short |
| `movies cast MOVIE_ID` | A movie's year, rank and genres, and its actors with their roles (`—` where the data has no role) |
| `movies collection add MOVIE_ID --location TEXT [--rating 1-10]` | Adds a movie you own and where it is, or updates it; the rating is kept unless you give a new one, and the reply always states the rating in effect |
| `movies collection list [--genre G]` | Your collection with IMDb rank, location and your rating |
| `movies collection compare` | Your ratings against IMDb's ranks, movie by movie, with the mean difference |
| `movies collection remove MOVIE_ID` | Removes a movie from your collection |
| `movies help [COMMAND]`, `movies COMMAND -h` | Usage |

Global flags: `--db PATH` (default `data/movies.duckdb`), `--collection PATH` (default
`~/.go-movie-database/collection.duckdb`; there is no default if the home folder is unknown), `--verbose` (timing logs on stderr, `log/slog`).

**Input is checked before anything is opened.** A wrong command, flag or value is refused with a plain
message and exit code **2** (for example `year must be between 2000 and 2004 (the data covers only those
years)`). Problems found while running — a missing database, an unknown movie id, a collection in use by
another program — give exit code **1** and say how to fix them. Success, including "no results", is **0**.

## What is in the repository

| Path | Role |
|---|---|
| `data/` | The four source CSVs and `MANIFEST.tsv` (size, SHA-256, rows, header, provenance). `movies.duckdb` is generated here and not committed |
| `loader/load_movies.py` | Python: checks the CSVs against the manifest, reads them into Polars DataFrames with explicit schemas, writes the DuckDB database with keys (tests: `loader/test_load_movies.py`) |
| `moviedb/` | Go package: all database access (open read-only, schema check, queries, collection). Returns typed results; no flags, printing or exits, so another front end can reuse it |
| `internal/cli/` | Go package: command-line parsing, validation and exit codes; no database dependency |
| `cmd/movies/` | The `movies` program: wires `internal/cli` to `moviedb` and formats output |
| `bench/` | Benchmark SQL shared by Python and Go, and the Go timing program |
| `scripts/` | `check-inputs.sh` (data gate), `build.sh`, `acceptance.sh`, `measure.sh`, `readme-tables.sh`, `test-scripts.sh` (tests of the scripts themselves) |
| `results/` | Measurements from the Mac; the README's tables are generated from them |
| `docs/` | Constitution, decisions log, spike, reviews, mutation checks, AI conversation index |
| `specs/001-movie-database/` | Spec, plan and tasks |

## Setting up the database

*The assignment's text asks about "setting up the SQLite relational database"; every other step names
DuckDB, so this section describes the DuckDB database we built (spec Q1). A SQLite repeat was optional and
was left out to protect the required work (decision of 2026-12-05).*

**1. The data.** Four edited IMDb files (movies 2000 and later) were downloaded from Canvas, recorded with
their size and SHA-256 in `data/MANIFEST.tsv`, profiled row by row before any code was written
([spike 001](docs/spikes/001-data-and-versions.md)), and committed only after the data gate
(`scripts/check-inputs.sh`) passed.

<!-- BEGIN GENERATED: data -->
| Table | Rows | Source file | Bytes | SHA-256 (first 12) |
|---|---:|---|---:|---|
| movies | 11,502 | `aan520_w5a_movies2000After.csv` | 375,763 | `565a45116141` |
| genres | 18,548 | `aan520_w5a_genres2000After.csv` | 258,874 | `c93e17bf2d26` |
| actors | 130,002 | `aan520_w5a_actors2000After.csv` | 3,133,379 | `32da98d1062a` |
| roles | 203,027 | `aan520_w5a_roles2000After.csv` | 4,984,738 | `cb29236683c2` |
<!-- END GENERATED -->

**2. The relational schema.** Profiling decided the keys. Ids are unique and every genre and role points to
an existing movie and actor, so the database enforces this with primary and foreign keys. No column is ever
empty except `role`, so the others are `NOT NULL`. `roles` has no primary key: some roles are empty and a
few actors play two or three parts in the same movie.

| Table | Columns | Keys |
|---|---|---|
| `movies` | `movie_id BIGINT`, `name VARCHAR NOT NULL`, `year SMALLINT NOT NULL`, `rank DOUBLE NOT NULL` | PK `movie_id` |
| `genres` | `movie_id BIGINT NOT NULL`, `genre VARCHAR NOT NULL` | PK (`movie_id`, `genre`); FK → `movies` |
| `actors` | `actor_id BIGINT`, `first_name`, `last_name`, `gender` (`VARCHAR NOT NULL`) | PK `actor_id` |
| `roles` | `actor_id BIGINT NOT NULL`, `movie_id BIGINT NOT NULL`, `role VARCHAR` (may be empty) | FK → `actors`, FK → `movies` |

**3. Polars DataFrames with the same schema.** `loader/load_movies.py` reads each CSV with an explicit Polars
schema (`Int64`, `String`, `Int16` for the year, `Float64` for the rank) that mirrors the table above; a file
whose header differs is refused.

**4. Into DuckDB.** The loader creates the tables (with their keys) in a temporary database file and inserts
each DataFrame (`INSERT INTO … SELECT * FROM frame`; DuckDB reads Polars frames directly). DuckDB itself
rejects duplicate ids, orphans and missing values. Row counts are then compared with the manifest, and only
when everything passes is the temporary file renamed over `data/movies.duckdb` — a failed or interrupted
load never leaves a half-written database.

**5. Go reads what Python wrote.** The riskiest assumption was that Go could open a file written by Python.
DuckDB's file format follows its version, so both sides are pinned to the same release: Python `duckdb
2.0.1` and the Go driver `github.com/duckdb/duckdb-go/v2 v2.20001.0` (which bundles DuckDB 2.0.1). A spike
on the Mac had Python write the database and Go read it; both printed identical results. `movies info`
reports the version in use.

**6. Queries from Go.** `moviedb` uses `database/sql` with parameters for every value. The JOIN the
assignment asks for — *what types of movies (by genre) receive the highest ranks?* — is `movies top-genres`:

<!-- BEGIN GENERATED: answers -->
```text
$ movies top-genres
Genres by mean IMDb rank (movies 2000–2004)
  #   Genre        Movies  Mean rank
  1   Documentary  1047    6.98
  2   Short        2055    6.84
  3   War          154     6.64
  4   Animation    416     6.55
  5   Music        112     6.42
  6   Drama        4498    6.27
  7   Romance      1230    6.12
  8   Mystery      300     6.05
  9   Comedy       3262    6.03
  10  Musical      200     5.97
  11  Fantasy      404     5.91
  12  Family       461     5.89
  13  Crime        670     5.88
  14  Western      50      5.78
  15  Sci-Fi       363     5.74
  16  Adventure    444     5.64
  17  Thriller     1274    5.63
  18  Action       987     5.62
  19  Horror       621     5.25
Not counted: 1279 movies have no genre.
```
<!-- END GENERATED -->

Read with care: a mean over a small genre moves a lot with a few films, and niche forms (Short films,
Documentaries) may be rated mostly by viewers who sought them out — a hypothesis, not tested here.
`--min-movies` hides small genres, and the last line says how many movies have no genre at all and so are
in no average.

## The personal collection

**Table.** The collection is a separate DuckDB file, `~/.go-movie-database/collection.duckdb`:

| Column | Type | Meaning |
|---|---|---|
| `movie_id` | `BIGINT` PK | the IMDb movie (checked to exist when added) |
| `location` | `VARCHAR NOT NULL` | where the movie is: a shelf, a drive, a streaming service |
| `personal_rating` | `SMALLINT`, 1–10, may be empty | your rating, on IMDb's scale |
| `added_at` | `TIMESTAMP NOT NULL` | when it was added |

**Why a separate file.** Your collection is personal data: kept outside the repository, it can never be
pushed to GitHub by accident, and rebuilding the IMDb database cannot erase it. Each collection command opens
the collection and attaches the IMDb file **read-only** (`ATTACH … AS imdb (READ_ONLY)`), so one query can
join your entries with titles, years, ranks and genres. Because SQL cannot enforce a key across two files,
the program checks that a movie exists before adding it; if you later point `--db` at a database that lacks
one of your movies, the entry is kept and reported as *not in the IMDb database*, never deleted.

**Built, not only described.** The assignment asks how one *might* add such a table; `movies collection
add | list | compare | remove` implements it, with tests.

## Purpose and a useful Go movie application

**Purpose.** IMDb answers questions about all movies. A collector's questions are about *their* movies:
*Which of mine does IMDb rate highest? Where is that DVD? Which horror films do I own? Do I like the same
things critics like?* The personal database joins the public catalogue with the private collection, so
those questions become one command and stay private.

**Interactions beyond SQL.** A user should never need to write SQL. The program:
- validates every input and explains mistakes in plain language (exit codes for scripts);
- finds movies forgivingly: case-insensitive, exact titles first, with IMDb's "Title, The" order handled by
  substring search, and tells you when a list was cut short or when nothing matched;
- states what an answer leaves out (movies without genre, genres hidden by `--min-movies`, unrated movies)
  instead of silently dropping them;
- keeps the collection consistent (no unknown movies, ratings kept when only the location changes, nothing
  deleted behind your back) and private;
- answers in milliseconds from a single file, offline.

**What a useful Go movie application looks like.** A single self-contained binary (Go compiles to one file
with no runtime to install) that a collector runs at the terminal today, and which could grow into:
- an interactive terminal interface (for example with Bubble Tea) for browsing and rating;
- a small local web server (`net/http`, standard library) with a page per movie and a shelf view, serving
  the same `moviedb` package — the package was built with no knowledge of the command line for this reason;
- barcode or title import to add a stack of DVDs quickly; export of the collection to CSV.

**Advantages over IMDb alone.** It knows what you own and where it is; it keeps your ratings and lets you
compare them with IMDb's; it works offline and privately; it is scriptable; and you control the data —
nothing is sent to a website.

## Enhancements and further development

Database:
- Newer and fuller data (the archive stops at 2004, has no 2005+ titles, and lost accented letters in titles);
  directors, writers and runtimes from the full IMDb relational dataset; IMDb identifiers (`tt…`) for linking.
- A `full-text` index (DuckDB's `fts` extension) for typo-tolerant, accent-insensitive title search.
- A `watch_history` table (date watched, with whom, where) and `tags` (my own labels: "comfort film").
- Track rank history by loading dated snapshots, to show how a film's reputation changed.

Application:
- Interactive terminal or local web front end on the same `moviedb` package; `collection import/export`.
- `movies suggest` (below); statistics of my collection (by decade, genre, location).
- Packaging: a signed macOS `.app`, a Homebrew formula, and builds for Windows and Linux in CI (the driver's
  cgo dependency means each platform builds on its own system or with a cross-compiler).

## Toward a recommendation system

*Optional part of the assignment: design only (spec Q7).*

**Data needed.** What I liked (ratings, reviews, watch history), what the movies are (genres, cast, directors,
year, keywords), and — for collaborative filtering — what other people liked (many users' ratings; IMDb's
aggregate rank is a weak substitute).

**Tables** (in the collection file, beside `collection`):

| Table | Columns | Purpose |
|---|---|---|
| `review` | `movie_id`, `rating` 1–10, `review_text`, `watched_on` DATE, `mood` | my opinion in words and numbers |
| `watch_history` | `movie_id`, `watched_on`, `with_whom`, `where` | what I watch and how often |
| `taste_genre` (view) | `genre`, `my_mean_rating`, `count` | my genre profile, computed from `review` × `imdb.genres` |
| `taste_actor` (view) | `actor_id`, `my_mean_rating`, `count` | actors I rate highly, from `review` × `imdb.roles` |
| `suggestion_log` | `movie_id`, `suggested_on`, `score`, `accepted` | what was suggested and whether I took it, to tune the scoring |

**A first version** (content-based, no machine learning): score each movie I do not own by my mean rating
of its genres and actors, weighted by how many of them I have rated, plus a small share of IMDb's rank;
skip what I own or have watched; explain each suggestion ("because you rated three Westerns 8+"). Reviews
would later feed text features (embeddings of `review_text`) for a richer model.

## Python vs Go performance

*Optional part of the assignment (spec S12).* The same three SQL statements (`bench/queries.tsv`) run from
Python and from Go against the same database file, read-only, after warm-up; a run is timed from issuing the
query to having every row in the language's own values. Separately, the whole `movies` program is timed
from start to exit, with its peak memory. Method: spec NFR-5; script: `scripts/measure.sh` (refuses a copy
with uncommitted changes or behind GitHub, and records the commit it measured).

<!-- BEGIN GENERATED: measurements -->
Measured on commit `10984d9`, 2026-12-05 19:09 EST: macOS 27.2.1 , Apple M1 Max (10 cores); go1.27.2; Python 3.12.7, Polars 2.2.0, DuckDB 2.0.1.

**Query time** (one open read-only connection; 3 warm-ups, then 30 runs; time to read every row):

| Query | Rows | Python median ms | Go median ms | Go ÷ Python |
|---|---:|---:|---:|---:|
| top_genres | 19 | 1.67 | 1.61 | 0.96 |
| search_matrix | 4 | 1.19 | 1.38 | 1.15 |
| cast_336265 | 86 | 5.21 | 5.03 | 0.96 |

**Whole program** (`bin/movies`, 10 runs each: start-up, open, query, print, exit):

| Command | Median ms | Max ms | Peak memory MB | Within 1 s (NFR-8) |
|---|---:|---:|---:|---|
| `movies info` | 51.3 | 118.8 | 41.2 | yes |
| `movies top-genres` | 41.0 | 48.1 | 47.9 | yes |
| `movies search matrix` | 39.0 | 44.8 | 38.7 | yes |
| `movies cast 336265` | 45.3 | 50.6 | 54.2 | yes |
| `movies collection list` | 38.0 | 43.4 | 42.7 | yes |
| `movies collection compare` | 37.5 | 38.8 | 42.5 | yes |

**Python loader** (CSV → Polars → DuckDB, 3 runs): median 0.87 s.

**Go benchmarks** of `moviedb` on the real database (Go heap only):

| Function | µs/op | B/op | allocs/op |
|---|---:|---:|---:|
| TopGenres | 2470.9 | 6,989 | 201 |
| Search | 1404.1 | 3,789 | 106 |
| Cast | 5828.6 | 41,779 | 946 |

**Headline.** Go ÷ Python query time ranges from 0.96 to 1.15 across the three queries (prediction P2, within ×2: held). Every `movies` command finishes in 51 ms or less at the median (prediction P3, under 200 ms: held); the slowest single run took 119 ms (NFR-8 limit 1000 ms).
<!-- END GENERATED -->

**Reading the numbers.** Both languages hand the SQL to the same DuckDB engine (C++), so the query itself
costs the same; what differs is the client: converting result rows into Python objects or Go values, and
call overhead. With small results that difference is small, which is what prediction P2 tested (see the
headline line). The whole-program times are dominated by starting the process and opening the database
file, not by the queries. The `moviedb` benchmarks are slower than the single-query timings because
`TopGenres` and `Cast` each run more than one query (the genreless count; the movie, its genres and its
roles). For this application Go's advantages are a single fast-starting binary and
type-checked code; Python's are interactive analysis and Polars. Using both — Python to prepare data, Go to
serve it — is the arrangement this assignment set out to evaluate, and it works because both use one pinned
DuckDB release.

## Testing

```bash
bash scripts/acceptance.sh          # everything below, plus checks on the built program (fresh clone OK)
.venv/bin/python -m unittest discover -s loader -v    # loader: good load, wrong header, orphan, duplicate, null, changed byte, counts
go test -race ./...                 # Go: cli validation table, moviedb on synthetic DuckDB files, cmd output
bash scripts/test-scripts.sh        # the guard scripts are tested too: each on a passing and a failing case
```

- **Unit tests** use small synthetic data shaped like the real data (quoted titles, empty roles, movies
  without genre, an actor with two roles in one movie); `moviedb` tests build their own DuckDB files with
  known answers. No test uses the network.
- **Acceptance** (`scripts/acceptance.sh`) runs the built `bin/movies` — never `go run`, which hides exit
  codes — on every invalid input (exit 2), run-time failure (exit 1), the real answers, the collection
  workflow, a collection locked by another process, and confirms the IMDb file is byte-identical after every
  read command.
- **Mutation checks** ([docs/mutation-checks.md](docs/mutation-checks.md)): each critical behaviour was broken
  on purpose to confirm a test fails for a behavioural reason.
- **Metrics**: `--verbose` timing logs; Go benchmarks with allocations; whole-program time and peak memory
  (see [Python vs Go performance](#python-vs-go-performance)).

## Building an executable

- **macOS (tested):** `bash scripts/build.sh` → `bin/movies`, a single native binary. Copy it anywhere on your
  `PATH` (e.g. `cp bin/movies /usr/local/bin/`) and run it with `--db` pointing at the database file.
- **Windows (documented, not tested):** the DuckDB driver needs cgo, and Go switches cgo off when
  cross-compiling, so a Windows `.exe` cannot be built on a Mac without a Windows C toolchain. On Windows with
  Go and MinGW-w64 (gcc) installed: `set CGO_ENABLED=1` then `go build -o movies.exe ./cmd/movies`
  (see the driver's README for its Windows notes).
- **Linux:** `CGO_ENABLED=1 go build -o movies ./cmd/movies` with gcc installed.

## Limits

| Limit | Consequence |
|---|---|
| Movies from 2000–2004 only; 2004 is a partial year | `--year` outside 2000–2004 is refused; a later film is simply not there |
| IMDb ranks as of the archive copy (last modified 2022-08-20) | Ranks may differ from IMDb today |
| Accented letters were removed from titles in the source ("Misin" for Misión) | Search for the unaccented spelling; actor names keep their accents |
| Role text is cut at 29 characters in the source; some roles are empty | Long roles appear truncated; empty roles show as `—` |
| Titles keep IMDb's quotes and "Title, The" order | Search by a word in the title rather than the full title |
| Some movies have no genre | They are in no genre average; `top-genres` states how many |
| One program at a time can write the collection | A second one gets "the collection is in use by another program" (exit 1) |
| Paths containing `?` are refused (exit 2) | DuckDB reads anything after `?` in a path as connection options |
| With no home folder (`HOME` unset) there is no default collection | Collection commands ask for `--collection PATH` (exit 1) rather than writing into the current folder |
| Windows build documented, not tested | See [Building an executable](#building-an-executable) |

## GenAI Tools

| Tool (plan) | Role |
|---|---|
| **Claude** — Claude Opus 5.5 in Claude Code on claude.ai (**Claude Pro** plan) | Builder: environment probe, data profiling, spike, drafted the constitution, spec, plan and tasks, wrote the tests first and then the Python, Go and shell code, ran tests and mutation checks, triaged reviews, drafted this README. The only one who changed the repository. |
| **Gemini** (**Gemini Ultra** plan) | Independent reviewer, twice: R1 reviewed the spec (8 findings; triage in [docs/reviews/001-spec-review.md](docs/reviews/001-spec-review.md)), R2 the finished repository. Never edited files; its findings were inputs to decisions, each accepted, adjusted or rejected with a reason. |
| Luis Varela (owner) | Stated the intent and accepted the objective, approved the spec and every gate, ran everything on the official machine (Mac), and submitted the work. |

How they were used: Spec-First, Evidence-Driven Development — intake, spike (tested the riskiest assumption
before planning), spec with limits and unintended consequences, independent review, approval, test-first
build, measurement on the official machine, independent review of the repository, acceptance on a fresh
clone. Conversation logs and review records are indexed in [docs/ai-dialogs/INDEX.md](docs/ai-dialogs/INDEX.md).

## Data source and terms

Northwestern University IMDb data files (archive last modified 2022-08-20,
<https://arch.library.northwestern.edu/concern/datasets/3484zh40n>), originally from the relational dataset
repository at <https://relational.fit.cvut.cz/dataset/IMDb>; the edited "2000 and after" files were
distributed through the course. IMDb-derived data, used here for coursework only. Provenance and hashes:
[data/MANIFEST.tsv](data/MANIFEST.tsv).
