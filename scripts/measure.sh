#!/bin/bash
# Measurements for spec NFR-5 / S12, on the official machine (the Mac). Writes results/*.tsv and
# results/go_bench.txt; README tables are then generated from them by scripts/readme-tables.sh.
# Usage (from the repository root): bash scripts/measure.sh
# Refuses to run on a copy with uncommitted changes or behind origin/main (L-W6-03), and records the
# commit it measured. Bash 3.2 compatible.
set -euo pipefail

if [ ! -f scripts/check-inputs.sh ] || [ ! -f go.mod ]; then
  echo "measure: run from the root of the go-movie-database repository." >&2; exit 2
fi
PY=.venv/bin/python
if [ ! -x "$PY" ]; then
  echo "measure: .venv missing; run scripts/acceptance.sh once (it creates it), then measure again." >&2; exit 1
fi

# --- Freshness: measure exactly what is on origin/main --------------------------------------------------
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  echo "measure: uncommitted changes; commit or discard them first (results must name a real commit)." >&2; exit 1
fi
git fetch --quiet origin main
if [ "$(git rev-parse HEAD)" != "$(git rev-parse FETCH_HEAD)" ]; then
  echo "measure: this copy differs from origin/main; run: git pull --ff-only" >&2; exit 1
fi
bash scripts/check-inputs.sh >/dev/null

commit=$(git rev-parse --short HEAD)
os_name=$( (sw_vers -productName 2>/dev/null && sw_vers -productVersion 2>/dev/null) | tr '\n' ' ' || true)
os_name=$(echo "$os_name" | sed 's/ *$//')
[ -n "$os_name" ] || os_name=$(uname -sr)
cpu=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || grep -m1 'model name' /proc/cpuinfo 2>/dev/null | cut -d: -f2 || echo unknown)
cores=$(sysctl -n hw.ncpu 2>/dev/null || nproc)
go_version=$(go version | cut -d' ' -f3)
py_versions=$("$PY" -c "import sys, polars, duckdb; print(f'Python {sys.version.split()[0]}, Polars {polars.__version__}, DuckDB {duckdb.__version__}')")
stamp=$(date '+%Y-%m-%d %H:%M %Z')

mkdir -p results
header() { # header FILE : common provenance lines
  {
    printf '# commit\t%s\n# measured\t%s\n# os\t%s\n# cpu\t%s (%s cores)\n# go\t%s\n# python\t%s\n' \
      "$commit" "$stamp" "$os_name" "$(echo "$cpu" | sed 's/^ *//')" "$cores" "$go_version" "$py_versions"
  } > "$1"
}

echo "measure: commit $commit on $os_name, $cores cores"

# --- 1. load_s: the Python loader, 3 runs ------------------------------------------------------------------
header results/load.tsv
printf 'run\tload_s\n' >> results/load.tsv
for run in 1 2 3; do
  start=$("$PY" -c 'import time; print(time.time())')
  "$PY" loader/load_movies.py >/dev/null
  end=$("$PY" -c 'import time; print(time.time())')
  "$PY" -c "import sys; print(f'{sys.argv[1]}\t{float(sys.argv[3]) - float(sys.argv[2]):.2f}')" "$run" "$start" "$end" >> results/load.tsv
done
echo "measure: load done"

# --- 2. query_ms: same SQL from Python and Go, 3 warm-ups + 30 runs ---------------------------------------
bash scripts/build.sh >/dev/null
CGO_ENABLED=1 go build -o bin/goquery ./bench/goquery
header results/query_ms.tsv
printf 'language\tquery\truns\tmedian_ms\tmin_ms\tmax_ms\trows\n' >> results/query_ms.tsv
"$PY" scripts/bench_python.py data/movies.duckdb bench/queries.tsv 3 30 >> results/query_ms.tsv
bin/goquery data/movies.duckdb bench/queries.tsv 3 30 >> results/query_ms.tsv
echo "measure: query timings done"

# --- 3. process_ms and peak_rss_mb: whole runs of bin/movies, 10 each --------------------------------------
collection="$(mktemp -d)/collection.duckdb"
bin/movies --collection "$collection" collection add 336265 --location "Shelf A" --rating 8 >/dev/null
bin/movies --collection "$collection" collection add 31 --location Plex >/dev/null
header results/process.tsv
printf 'command\truns\tmedian_ms\tmin_ms\tmax_ms\tpeak_rss_mb\texit\n' >> results/process.tsv
for args in "info" "top-genres" "search matrix" "cast 336265" "collection list" "collection compare"; do
  # shellcheck disable=SC2086  # word splitting of args is intended
  line=$("$PY" scripts/measure_process.py 10 -- bin/movies --collection "$collection" $args)
  printf '%s\t%s\n' "$args" "$line" >> results/process.tsv
done
rm -rf "$(dirname "$collection")"
echo "measure: process timings done"

# --- 4. The JOIN answer shown in the README (S6), from the measured build -------------------------------------
bin/movies top-genres > results/top_genres.txt

# --- 5. Go benchmarks of moviedb on the real database -------------------------------------------------------
MOVIES_DB="$PWD/data/movies.duckdb" go test -run '^$' -bench . -benchmem -count 1 ./moviedb > results/go_bench.txt
echo "measure: Go benchmarks done"

echo "measure: results written for commit $commit:"
ls -1 results/
