package moviedb

import (
	"os"
	"testing"
)

// Benchmarks on the real database (spec NFR-5: ns/op, B/op, allocs/op of the Go side only; DuckDB's own
// C memory is not counted here). Set MOVIES_DB to the database path, e.g.
//
//	MOVIES_DB=$PWD/data/movies.duckdb go test -run '^$' -bench . -benchmem ./moviedb
func openBenchDB(b *testing.B) *DB {
	b.Helper()
	path := os.Getenv("MOVIES_DB")
	if path == "" {
		b.Skip("MOVIES_DB not set; benchmarks need the real database")
	}
	db, err := Open(path)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { db.Close() })
	return db
}

func BenchmarkTopGenres(b *testing.B) {
	db := openBenchDB(b)
	for b.Loop() {
		if _, err := db.TopGenres(ctx, 1, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	db := openBenchDB(b)
	query := SearchQuery{Text: "matrix", Limit: 20}
	for b.Loop() {
		if _, err := db.Search(ctx, query); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCast(b *testing.B) {
	db := openBenchDB(b)
	for b.Loop() {
		if _, err := db.Cast(ctx, 336265); err != nil {
			b.Fatal(err)
		}
	}
}
