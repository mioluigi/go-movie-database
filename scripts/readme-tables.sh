#!/bin/bash
# Regenerate (or with --check, verify) the README measurement section from results/. See scripts/readme_tables.py.
set -euo pipefail
exec python3 "$(dirname "$0")/readme_tables.py" "$@"
