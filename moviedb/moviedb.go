// Package moviedb holds all access to the movie database: the IMDb tables written by the Python loader
// and the personal collection file. It returns typed results and errors; it never parses flags or prints,
// so other front ends can reuse it (spec FR-R1).
package moviedb

import (
	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" database/sql driver
)
