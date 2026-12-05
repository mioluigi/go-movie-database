#!/bin/bash
# Spike 001 on the official machine: does the Go driver read the DuckDB file Python writes?
# Usage (from the repository root): bash docs/spikes/001/run_on_mac.sh [CSV_DIR]
# Writes only to .venv/ (git-ignored) and a temporary folder. Bash 3.2 compatible.
set -euo pipefail

csv_dir="${1:-$HOME/Downloads}"
spike_dir="docs/spikes/001"
driver="github.com/duckdb/duckdb-go/v2@v2.20001.0"

if [ ! -f "$spike_dir/load_spike.py" ]; then
  echo "STOP: run this from the root of the go-movie-database clone." >&2; exit 2
fi
for table in movies genres actors roles; do
  if [ ! -f "$csv_dir/aan520_w5a_${table}2000After.csv" ]; then
    echo "STOP: $csv_dir/aan520_w5a_${table}2000After.csv not found." >&2; exit 2
  fi
done

echo "== SHA-256 of the four CSVs"
shasum -a 256 "$csv_dir"/aan520_w5a_*2000After.csv

echo "== Python environment (.venv, pinned versions)"
[ -d .venv ] || python3 -m venv .venv
.venv/bin/python -m pip install --quiet --upgrade pip
.venv/bin/python -m pip install --quiet -r requirements.txt
.venv/bin/python -c "import polars, duckdb, pyarrow; print('polars', polars.__version__, '| duckdb', duckdb.__version__, '| pyarrow', pyarrow.__version__)"

work="$(mktemp -d)"
echo "== Python writes the database ($work/spike.duckdb)"
start=$(date +%s)
.venv/bin/python -I "$spike_dir/load_spike.py" "$csv_dir" "$work/spike.duckdb" > "$work/python.txt"
echo "python load + query: $(( $(date +%s) - start )) s"

echo "== Go reads it (build includes the DuckDB driver via cgo)"
mkdir "$work/gospike" && cp "$spike_dir/gospike/main.go" "$work/gospike/"
start=$(date +%s)
( cd "$work/gospike" && go mod init gospike >/dev/null 2>&1 && go get "$driver" >/dev/null && go mod tidy >/dev/null && go build -o gospike . )
echo "go build: $(( $(date +%s) - start )) s"
"$work/gospike/gospike" "$work/spike.duckdb" > "$work/go.txt"

echo "== Compare: Python on Mac vs Go on Mac"
if diff "$work/python.txt" "$work/go.txt"; then echo "IDENTICAL (Python vs Go)"; else echo "DIFFERENT (Python vs Go)"; fi
echo "== Compare: Mac vs Claude's workspace"
if diff "$spike_dir/output-workspace-python.txt" "$work/go.txt"; then echo "IDENTICAL (Mac vs workspace)"; else echo "DIFFERENT (Mac vs workspace)"; fi
echo "== Go output"
cat "$work/go.txt"
echo "== spike 001 done"
