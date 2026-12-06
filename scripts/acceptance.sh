#!/bin/bash
# Acceptance checks for spec 001 (AC-1–AC-19), run on the built program, never through `go run`.
# Usage (from the repository root of a clone): bash scripts/acceptance.sh
# Sets up .venv from requirements.txt if it is missing, builds the database and the program, then checks.
# Writes only to .venv/, bin/, data/movies.duckdb and a temporary folder (the collection used here is
# temporary; your own collection is never touched).
# Exit 0 if every check passes, 1 otherwise. Bash 3.2 compatible (macOS).
set -uo pipefail

if [ ! -f scripts/lib-checks.sh ] || [ ! -f go.mod ]; then
  echo "acceptance: run from the root of the go-movie-database repository." >&2; exit 2
fi
source scripts/lib-checks.sh

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
PY=.venv/bin/python
M=bin/movies
DB=data/movies.duckdb
COLL="$work/collection/collection.duckdb"

echo "== Setup"
if [ ! -x "$PY" ]; then
  python3 -m venv .venv && "$PY" -m pip install --quiet --upgrade pip && "$PY" -m pip install --quiet -r requirements.txt
fi
check_true "python environment has the pinned packages" "$PY" -c "import polars, duckdb, pyarrow"

echo "== Guards and unit tests"
check_cmd "guard scripts pass their own tests (Principle 6)" 0 "test-scripts: all passed" bash scripts/test-scripts.sh
check_cmd "data gate: data/ matches MANIFEST.tsv (AC-15, Art. 9)" 0 "inputs ok" bash scripts/check-inputs.sh
check_cmd "Python loader tests (AC-1, AC-2, AC-15)" 0 "OK" "$PY" -m unittest discover -s loader
check_cmd "go vet" 0 "" go vet ./...
check_cmd "Go tests with the race detector" 0 "" go test -race -count=1 ./...

echo "== Build"
check_cmd "loader builds data/movies.duckdb with manifest counts (AC-1)" 0 \
  "movies 11,502, genres 18,548, actors 130,002, roles 203,027" "$PY" loader/load_movies.py
check_cmd "program builds (scripts/build.sh)" 0 "wrote bin/movies" bash scripts/build.sh
if [ ! -x "$M" ]; then summary "acceptance"; exit 1; fi

# movies with the real database and a temporary collection
mv_() { "$M" --db "$DB" --collection "$COLL" "$@"; }

echo "== Versions (AC-16, Art. 7)"
check_cmd "requirements.txt pins duckdb 2.0.1" 0 "duckdb==2.0.1" cat requirements.txt
check_cmd "go.mod pins duckdb-go v2.20001.0" 0 "github.com/duckdb/duckdb-go/v2 v2.20001.0" cat go.mod
check_cmd "info: DuckDB v2.0.1 and every table ok" 0 "DuckDB:      v2.0.1" mv_ info
check_cmd "info: no table differs from the manifest" 0 "roles   203027  ok" mv_ info

echo "== Answers on the real data"
check_cmd "top-genres: Documentary first (AC-4)" 0 "  1   Documentary  1047    6.98" mv_ top-genres
check_cmd "top-genres: Horror last (AC-4)" 0 "  19  Horror       621     5.25" mv_ top-genres
check_cmd "top-genres: genreless movies stated (AC-4, Art. 3)" 0 "Not counted: 1279 movies have no genre." mv_ top-genres
check_cmd "top-genres: hidden genres stated" 0 "Hidden: 1 genres with fewer than 100 movies." mv_ top-genres --min-movies 100
check_cmd "search: exact title first (AC-5)" 0 "  369417  X " mv_ search x --limit 1
check_cmd "search: total shown when limited (AC-5)" 0 "Showing 1 of 373 matches" mv_ search x --limit 1
check_cmd "search: no match is not an error (AC-5)" 0 'No titles contain "zzzz" in 2004.' mv_ search zzzz --year 2004
check_cmd "cast: empty role shown as — (AC-6)" 0 "—" mv_ cast 336265
check_cmd "cast: unknown id → exit 1 (AC-6)" 1 "no movie with id 999999999" mv_ cast 999999999

echo "== Invalid input → exit 2, before any file is opened (AC-8; --db points nowhere)"
nowhere="$work/does-not-exist.duckdb"
bad() { "$M" --db "$nowhere" --collection "$work/none.duckdb" "$@"; }
check_cmd "no arguments" 2 "Usage:" "$M"
check_cmd "unknown command" 2 'unknown command "delete"' bad delete
check_cmd "unknown flag" 2 "unknown flag --colour" bad search x --colour red
check_cmd "movie id not a number" 2 'movie id must be a whole number ≥ 1, got "abc"' bad cast abc
check_cmd "movie id zero" 2 'got "0"' bad cast 0
check_cmd "missing argument" 2 "cast needs MOVIE_ID" bad cast
check_cmd "search text too long" 2 "search text must be 1–100 characters" bad search "$(printf 'a%.0s' $(seq 1 101))"
check_cmd "year out of range" 2 "year must be between 2000 and 2004" bad search x --year 2010
check_cmd "limit out of range" 2 "limit must be between 1 and 500" bad search x --limit 0
check_cmd "min-movies out of range" 2 "min-movies must be between 1 and 10000" bad top-genres --min-movies 0
check_cmd "rating out of range" 2 "rating must be a whole number from 1 to 10" bad collection add 31 --location A --rating 11
check_cmd "location with control character" 2 "location must be 1–100 printable characters" bad collection add 31 --location "$(printf 'a\tb')"
check_cmd "location required" 2 "collection add needs --location" bad collection add 31
check_cmd "question mark in --db path (R2-06)" 2 '--db path must not contain "?"' "$M" --db "a?b.duckdb" info
check_cmd "genre too long" 2 "genre must be 1–30 characters" bad collection list --genre "$(printf 'g%.0s' $(seq 1 31))"
check_cmd "help exits 0" 0 "Commands:" "$M" help

echo "== Run-time failures → exit 1 (AC-9, §8.2)"
check_cmd "missing database names the build command" 1 "build it with: .venv/bin/python loader/load_movies.py" \
  "$M" --db "$nowhere" top-genres
"$PY" -c "import duckdb,sys; duckdb.connect(sys.argv[1]).execute('CREATE TABLE notes (x INT)')" "$work/other.duckdb"
check_cmd "non-movie database named as such" 1 "is not a movie database: table movies is missing" \
  "$M" --db "$work/other.duckdb" top-genres
check_cmd "unknown genre: exit 1, lists known genres" 1 'unknown genre "Opera"; known genres: Action' mv_ collection list --genre Opera

echo "== Collection (AC-7a–AC-7e) on a temporary collection"
rm -rf "$work/collection"
check_cmd "list before any add: empty message" 0 "Your collection is empty" mv_ collection list
if [ -e "$work/collection" ]; then fail "reading did not create the collection folder (AC-7c)"; else pass "reading did not create the collection folder (AC-7c)"; fi
check_cmd "add rated" 0 'Added "Torrente 2: Misin en Marbella" (2001) at Shelf A, rated 8' mv_ collection add 336265 --location "Shelf A" --rating 8
check_cmd "add unrated" 0 'Added "$pent" (2000) at Plex' mv_ collection add 31 --location Plex
check_cmd "update keeps the rating and says so (R2-01)" 0 'Updated "Torrente 2: Misin en Marbella" (2001) at Shelf B, rating kept at 8' mv_ collection add 336265 --location "Shelf B"
check_cmd "list totals" 0 "2 movies (1 unrated, 0 not in the IMDb database)." mv_ collection list
check_cmd "list shows kept rating" 0 "Shelf B   8" mv_ collection list
check_cmd "compare over rated only" 0 "Mean difference +2.1 over 1 rated movies; not compared: 1 unrated" mv_ collection compare
check_cmd "add unknown movie refused" 1 "no movie with id 999999999" mv_ collection add 999999999 --location A
check_cmd "remove" 0 'Removed "$pent"' mv_ collection remove 31
check_cmd "remove absent → exit 1" 1 "movie 31 is not in your collection" mv_ collection remove 31
folder_mode=$(ls -ld "$work/collection" | cut -c1-10)
if [ "$folder_mode" = "drwx------" ]; then pass "collection folder is private (0700)"; else fail "collection folder is private (0700)" "$folder_mode"; fi

echo "== No home folder and no --collection (R2-05)"
check_cmd "collection command without a default path → exit 1" 1 "pass --collection PATH" \
  env HOME= "$M" --db "$DB" collection add 31 --location A
if [ -e .go-movie-database ]; then fail "nothing created in the working folder (R2-05)"; else pass "nothing created in the working folder (R2-05)"; fi

echo "== Collection in use by another program (§8.2)"
"$PY" -c "import duckdb,sys,time; c=duckdb.connect(sys.argv[1]); print('held', flush=True); time.sleep(4)" "$COLL" > "$work/holder.txt" &
holder=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q held "$work/holder.txt" 2>/dev/null && break; sleep 0.3; done
check_cmd "locked collection → exit 1 with plain message" 1 "the collection is in use by another program" mv_ collection list
wait "$holder" 2>/dev/null

echo "== Read-only IMDb database (AC-10, NFR-3)"
before=$(sha256_of "$DB")
for args in "info" "top-genres" "search matrix" "cast 336265" "collection list" "collection compare"; do
  # shellcheck disable=SC2086  # word splitting of args is intended
  mv_ $args >/dev/null 2>&1
done
after=$(sha256_of "$DB")
if [ "$before" = "$after" ]; then pass "IMDb file byte-identical after every read command"; else fail "IMDb file byte-identical after every read command"; fi

echo "== Design and repository rules"
if go list -f '{{join .Imports " "}}' ./moviedb | tr ' ' '\n' | grep -qx flag; then
  fail "moviedb does not import flag (AC-11)"; else pass "moviedb does not import flag (AC-11)"; fi
if grep -nE 'fmt\.Print|os\.Exit' moviedb/*.go | grep -v '_test.go' >/dev/null; then
  fail "moviedb neither prints nor exits (AC-11)"; else pass "moviedb neither prints nor exits (AC-11)"; fi
if git ls-files | grep -E '\.duckdb(\.wal)?$|(^|/)\.go-movie-database/' >/dev/null; then
  fail "no database or collection file tracked by Git (AC-18, Art. 8)"; else pass "no database or collection file tracked by Git (AC-18, Art. 8)"; fi
check_cmd "measurement results present (AC-12)" 0 "commit" cat results/query_ms.tsv
measured=$(awk -F'\t' '$1=="# commit"{print $2; exit}' results/query_ms.tsv)
measured_code="moviedb cmd internal loader bench go.mod go.sum requirements.txt scripts/measure.sh scripts/measure_process.py scripts/bench_python.py"
# shellcheck disable=SC2086  # word splitting of the path list is intended
if [ -n "$measured" ] && git cat-file -e "$measured^{commit}" 2>/dev/null && git diff --quiet "$measured" HEAD -- $measured_code; then
  pass "results describe the current code: nothing measured changed since $measured (R2-03)"
else
  fail "results describe the current code (R2-03)" "re-run scripts/measure.sh on the Mac (measured: ${measured:-none})"
fi
check_cmd "README tables regenerate with no diff (AC-17, Art. 2)" 0 "up to date" bash scripts/readme-tables.sh --check
check_cmd "README has the GenAI Tools section (AC-19, D3)" 0 "## GenAI Tools" cat README.md
check_cmd "README names the tools and plans (AC-19)" 0 "Claude Pro" cat README.md
check_true "conversation index exists (AC-19)" test -f docs/ai-dialogs/INDEX.md
broken=""
for doc in README.md docs/ai-dialogs/INDEX.md; do
  base=$(dirname "$doc")
  for link in $(grep -oE '\]\([^)#]+' "$doc" | sed 's/^](//' | grep -vE '^(https?|mailto):'); do
    [ -e "$base/$link" ] || broken="$broken $doc→$link"
  done
done
if [ -z "$broken" ]; then pass "every relative link in README and the index resolves (R2-07)"; else fail "every relative link resolves (R2-07)" "$broken"; fi

summary "acceptance"
