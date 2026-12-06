#!/bin/bash
# Build the movies program into bin/movies (spec NFR-7, C5).
# Usage (from the repository root): bash scripts/build.sh
# The DuckDB driver uses cgo, so a C compiler is needed (Xcode Command Line Tools on macOS).
set -euo pipefail

if [ ! -f go.mod ] || [ ! -d cmd/movies ]; then
  echo "build: run from the root of the go-movie-database repository." >&2; exit 2
fi
if ! command -v go >/dev/null 2>&1; then
  echo "build: Go is not installed; get it from https://go.dev/dl/ (1.24 or newer)." >&2; exit 1
fi
if ! command -v cc >/dev/null 2>&1; then
  echo "build: no C compiler found; on macOS run: xcode-select --install" >&2; exit 1
fi

mkdir -p bin
CGO_ENABLED=1 go build -trimpath -o bin/movies ./cmd/movies
echo "build: wrote bin/movies ($(go version | cut -d' ' -f3), $(go env GOOS)/$(go env GOARCH))"
