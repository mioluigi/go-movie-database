#!/bin/bash
# Tests for the repository's guard scripts: each guard must pass a good case and fail each bad case
# (constitution Art. 6, Principle 6). Usage: bash scripts/test-scripts.sh   (from the repository root)
# Works on macOS bash 3.2 and Linux. Uses only temporary copies; never touches data/.
set -uo pipefail

if [ ! -f scripts/check-inputs.sh ] || [ ! -f data/MANIFEST.tsv ]; then
  echo "STOP: run from the repository root (scripts/check-inputs.sh and data/MANIFEST.tsv needed)." >&2
  exit 2
fi

failures=0
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

sha256_of() { if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi; }

# fresh_copy NAME -> path of a fresh copy of data/ (CSVs + manifest only)
fresh_copy() {
  local dir="$work/$1"
  mkdir -p "$dir"
  cp data/*.csv data/MANIFEST.tsv "$dir/"
  echo "$dir"
}

# expect NAME WANT_EXIT WANT_TEXT DIR : run check-inputs on DIR, compare exit code and message
expect() {
  local name="$1" want_exit="$2" want_text="$3" dir="$4" out got
  out="$(bash scripts/check-inputs.sh "$dir" 2>&1)"; got=$?
  if [ "$got" -ne "$want_exit" ]; then
    echo "FAIL $name: exit $got, want $want_exit. Output: $out"; failures=$((failures + 1)); return
  fi
  if ! printf '%s' "$out" | grep -q -- "$want_text"; then
    echo "FAIL $name: output lacks \"$want_text\". Output: $out"; failures=$((failures + 1)); return
  fi
  echo "ok   $name"
}

echo "== check-inputs.sh"
expect "real data passes" 0 "inputs ok" "$(fresh_copy good)"

d="$(fresh_copy generated-files-ignored)"; touch "$d/movies.duckdb" "$d/.movies.duckdb.tmp-123"
expect "generated database files are not strays" 0 "inputs ok" "$d"

d="$(fresh_copy changed-byte)"
# Change one byte in the last line of the movies file (same size, different hash).
python3 - "$d/aan520_w5a_movies2000After.csv" <<'PY'
import sys
p = sys.argv[1]; b = bytearray(open(p, "rb").read())
i = len(b) - 2; b[i] = ord("8") if b[i] != ord("8") else ord("7")
open(p, "wb").write(bytes(b))
PY
expect "one changed byte fails" 1 "SHA-256" "$d"

d="$(fresh_copy no-final-newline)"
# A CSV whose last line has no newline: the row count must still be right (R2-04).
f="$d/aan520_w5a_genres2000After.csv"
python3 -c "import sys; p=sys.argv[1]; b=open(p,'rb').read(); open(p,'wb').write(b.rstrip(b'\n'))" "$f"
size=$(wc -c < "$f" | tr -d ' '); hash=$(sha256_of "$f")
awk -F'\t' -v OFS='\t' -v s="$size" -v h="$hash" \
  '$1=="aan520_w5a_genres2000After.csv"{$2=s;$3=h}1' "$d/MANIFEST.tsv" > "$d/m" && mv "$d/m" "$d/MANIFEST.tsv"
expect "file without final newline passes" 0 "inputs ok" "$d"

d="$(fresh_copy stray)"; echo "x" > "$d/notes.txt"
expect "stray file fails" 1 "unexpected file" "$d"

d="$(fresh_copy missing)"; rm "$d/aan520_w5a_roles2000After.csv"
expect "missing file fails" 1 "missing" "$d"

d="$(fresh_copy no-manifest)"; rm "$d/MANIFEST.tsv"
expect "missing manifest fails" 1 "MANIFEST.tsv" "$d"

d="$(fresh_copy bad-header)"
# Rename a column and update the manifest's size and hash so only the header check can catch it.
f="$d/aan520_w5a_genres2000After.csv"
sed 's/^movie_id,genre$/movie_id,category/' "$f" > "$f.new" && mv "$f.new" "$f"
size=$(wc -c < "$f" | tr -d ' '); hash=$(sha256_of "$f")
awk -F'\t' -v OFS='\t' -v s="$size" -v h="$hash" \
  '$1=="aan520_w5a_genres2000After.csv"{$2=s;$3=h}1' "$d/MANIFEST.tsv" > "$d/m" && mv "$d/m" "$d/MANIFEST.tsv"
expect "bad header fails" 1 "header" "$d"

echo "== readme-tables (generated README section)"
fake="$work/readme-fake"; mkdir -p "$fake/results"
prov='# commit\tabc1234\n# measured\t2026-12-05\n# os\tmacOS\n# cpu\tM (10 cores)\n# go\tgo1.27\n# python\tPython 3.12\n'
printf "$prov"'language\tquery\truns\tmedian_ms\tmin_ms\tmax_ms\trows\npython\tq1\t30\t2.0\t1.0\t3.0\t19\ngo\tq1\t30\t3.0\t2.0\t4.0\t19\n' > "$fake/results/query_ms.tsv"
printf "$prov"'command\truns\tmedian_ms\tmin_ms\tmax_ms\tpeak_rss_mb\texit\ninfo\t10\t50.0\t40.0\t60.0\t30.0\t0\n' > "$fake/results/process.tsv"
printf "$prov"'run\tload_s\n1\t1.50\n2\t1.40\n3\t1.60\n' > "$fake/results/load.tsv"
: > "$fake/results/go_bench.txt"
printf 'Genres by mean IMDb rank\n' > "$fake/results/top_genres.txt"
printf '# T\n<!-- BEGIN GENERATED: data -->\n<!-- END GENERATED -->\n<!-- BEGIN GENERATED: answers -->\n<!-- END GENERATED -->\n<!-- BEGIN GENERATED: measurements -->\nold\n<!-- END GENERATED -->\nend\n' > "$fake/README.md"
rt() { MOVIES_README="$fake/README.md" MOVIES_RESULTS="$fake/results" MOVIES_DATA=data python3 scripts/readme_tables.py "$@" 2>&1; }
check_rt() { # NAME WANT_EXIT WANT_TEXT ARGS...
  local name="$1" want_exit="$2" want_text="$3" out got; shift 3
  out="$(rt "$@")"; got=$?
  if [ "$got" -eq "$want_exit" ] && printf '%s' "$out" | grep -qF -- "$want_text"; then echo "ok   $name"
  else echo "FAIL $name: exit $got (want $want_exit), output: $out"; failures=$((failures + 1)); fi
}
check_rt "stale README fails --check" 1 "out of date" --check
check_rt "regeneration writes the README" 0 "README.md updated"
check_rt "regenerated README passes --check" 0 "up to date" --check
if grep -qF "| q1 | 19 | 2.00 | 3.00 | 1.50 |" "$fake/README.md"; then echo "ok   table row computed from results"
else echo "FAIL table row computed from results"; failures=$((failures + 1)); fi
sed -i.bak 's/1\.50 |/1.49 |/' "$fake/README.md"
check_rt "hand-edited number fails --check" 1 "out of date" --check
if grep -qF "| movies | 11,502 |" "$fake/README.md"; then echo "ok   data table generated from the manifest"
else echo "FAIL data table generated from the manifest"; failures=$((failures + 1)); fi

echo "== lib-checks.sh (the acceptance harness must report a failure as a failure)"
# Run each helper in a subshell with fresh counters; read back "passed failed".
harness() { ( source scripts/lib-checks.sh; "$@" >/dev/null; echo "$CHECKS_PASSED $CHECKS_FAILED" ); }
expect_counts() {
  local name="$1" want="$2" got
  shift 2
  got="$(harness "$@")"
  if [ "$got" = "$want" ]; then echo "ok   $name"; else echo "FAIL $name: counts \"$got\", want \"$want\""; failures=$((failures + 1)); fi
}
expect_counts "check_cmd passes on right exit and text"  "1 0" check_cmd t 2 "bad" sh -c 'echo bad >&2; exit 2'
expect_counts "check_cmd fails on wrong exit code"       "0 1" check_cmd t 0 ""    sh -c 'exit 2'
expect_counts "check_cmd fails on missing text"          "0 1" check_cmd t 0 "xyz" sh -c 'echo abc'
expect_counts "check_true passes on exit 0"              "1 0" check_true t true
expect_counts "check_true fails on exit 1"               "0 1" check_true t false

echo
if [ "$failures" -eq 0 ]; then echo "test-scripts: all passed"; exit 0; fi
echo "test-scripts: $failures failed"; exit 1
