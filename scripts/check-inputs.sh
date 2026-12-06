#!/bin/bash
# Data gate (constitution Art. 9, spec FR-13): verify the input data folder against its manifest.
# Usage: bash scripts/check-inputs.sh [DATA_DIR]      (default: data)
# Checks: MANIFEST.tsv present; exactly the manifest's files plus generated database files (no strays);
#         each file's size, SHA-256, header line and row count equal the manifest; UTF-8 text; < 50 MB.
# Exit 0 when everything passes, 1 with the reasons otherwise, 2 for a usage error.
# Bash 3.2 compatible (macOS).
set -uo pipefail

data_dir="${1:-data}"
max_bytes=$((50 * 1024 * 1024))
manifest="$data_dir/MANIFEST.tsv"
problems=0

complain() { echo "check-inputs: $*" >&2; problems=$((problems + 1)); }
sha256_of() { if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }

if [ ! -d "$data_dir" ]; then
  echo "check-inputs: data folder \"$data_dir\" not found" >&2; exit 2
fi
if [ ! -f "$manifest" ]; then
  echo "check-inputs: $manifest is missing" >&2; exit 1
fi

# Manifest data rows: skip comments and the column header.
expected_files=""
while IFS=$'\t' read -r file bytes sha rows header captured; do
  case "$file" in ''|'#'*|file) continue ;; esac
  expected_files="$expected_files $file "
  path="$data_dir/$file"
  if [ ! -f "$path" ]; then complain "$file is missing"; continue; fi

  actual_bytes=$(wc -c < "$path" | tr -d ' ')
  if [ "$actual_bytes" -ge "$max_bytes" ]; then complain "$file is $actual_bytes bytes (limit 50 MB)"; fi
  if [ "$actual_bytes" != "$bytes" ]; then complain "$file has $actual_bytes bytes, manifest says $bytes"; fi

  actual_sha=$(sha256_of "$path")
  if [ "$actual_sha" != "$sha" ]; then complain "$file SHA-256 is $actual_sha, manifest says $sha"; fi

  actual_header=$(head -n 1 "$path" | tr -d '\r')
  if [ "$actual_header" != "$header" ]; then complain "$file header is \"$actual_header\", expected \"$header\""; fi

  actual_rows=$(( $(awk 'END { print NR }' "$path") - 1 ))  # counts a last line without newline (R2-04)
  if [ "$actual_rows" != "$rows" ]; then complain "$file has $actual_rows rows, manifest says $rows"; fi

  if ! iconv -f UTF-8 -t UTF-8 "$path" >/dev/null 2>&1; then complain "$file is not valid UTF-8 text"; fi
done < "$manifest"

if [ -z "$expected_files" ]; then complain "$manifest lists no files"; fi

# No stray files: anything other than the manifest, its files and the loader's generated database files.
for path in "$data_dir"/* "$data_dir"/.[!.]*; do
  [ -e "$path" ] || continue
  name=$(basename "$path")
  case "$name" in
    MANIFEST.tsv|movies.duckdb|movies.duckdb.wal|.movies.duckdb.tmp-*) continue ;;
  esac
  case "$expected_files" in *" $name "*) continue ;; esac
  complain "unexpected file $name in $data_dir (not in the manifest)"
done

if [ "$problems" -gt 0 ]; then
  echo "check-inputs: FAILED ($problems problem(s))" >&2; exit 1
fi
echo "check-inputs: inputs ok ($data_dir matches MANIFEST.tsv)"
