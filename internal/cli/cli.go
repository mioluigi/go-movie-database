// Package cli parses and validates the movies command line and maps errors to exit codes (spec §8.1,
// NFR-4). It does not import the DuckDB driver, so it builds and tests anywhere.
package cli
