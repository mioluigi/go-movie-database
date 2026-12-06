#!/bin/bash
# Shared check helpers for acceptance.sh (sourced, not run). Tested by scripts/test-scripts.sh.
# Bash 3.2 compatible.

CHECKS_PASSED=0
CHECKS_FAILED=0

pass() { echo "ok   $1"; CHECKS_PASSED=$((CHECKS_PASSED + 1)); }
fail() { echo "FAIL $1${2:+ — $2}"; CHECKS_FAILED=$((CHECKS_FAILED + 1)); }

# check_cmd NAME WANT_EXIT WANT_TEXT COMMAND [ARGS...]
# Runs the command; passes when its exit code is WANT_EXIT and its stdout+stderr contain WANT_TEXT
# (fixed string; "" means no text check).
check_cmd() {
  local name="$1" want_exit="$2" want_text="$3" out got
  shift 3
  out="$("$@" 2>&1)"; got=$?
  if [ "$got" -ne "$want_exit" ]; then
    fail "$name" "exit $got, want $want_exit; output: $(printf '%s' "$out" | head -3 | tr '\n' ' ')"
    return 1
  fi
  if [ -n "$want_text" ] && ! printf '%s' "$out" | grep -qF -- "$want_text"; then
    fail "$name" "output lacks \"$want_text\"; output: $(printf '%s' "$out" | head -3 | tr '\n' ' ')"
    return 1
  fi
  pass "$name"
}

# check_true NAME COMMAND [ARGS...] : passes when the command exits 0.
check_true() {
  local name="$1"
  shift
  if "$@" >/dev/null 2>&1; then pass "$name"; else fail "$name"; fi
}

sha256_of() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1; else sha256sum "$1" | cut -d' ' -f1; fi
}

# summary LABEL : print totals; return 0 only if nothing failed.
summary() {
  echo
  echo "$1: $CHECKS_PASSED passed, $CHECKS_FAILED failed"
  [ "$CHECKS_FAILED" -eq 0 ]
}
