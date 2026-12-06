// Command goquery times the benchmark queries from Go (spec NFR-5 query_ms; S12).
//
// Usage: goquery DATABASE QUERIES.tsv [WARMUPS RUNS]
//
// For each query: WARMUPS untimed runs, then RUNS timed runs on one open read-only connection. A run
// is the time from issuing the query to reading the last row into Go values. Output: one TSV line per
// query — language, query, runs, median_ms, min_ms, max_ms, rows — matching scripts/bench_python.py.
package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
)

type benchQuery struct{ name, sql string }

func main() {
	if len(os.Args) != 3 && len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: goquery DATABASE QUERIES.tsv [WARMUPS RUNS]")
		os.Exit(2)
	}
	warmups, runs := 3, 30
	if len(os.Args) == 5 {
		warmups, runs = mustAtoi(os.Args[3]), mustAtoi(os.Args[4])
	}
	queries, err := readQueries(os.Args[2])
	if err != nil {
		fail(err)
	}
	db, err := sql.Open("duckdb", os.Args[1]+"?access_mode=read_only")
	if err != nil {
		fail(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // one connection, like the Python side

	for _, q := range queries {
		var rows int
		for i := 0; i < warmups; i++ {
			if rows, err = runQuery(db, q.sql); err != nil {
				fail(fmt.Errorf("%s: %w", q.name, err))
			}
		}
		durations := make([]float64, runs)
		for i := range durations {
			start := time.Now()
			if _, err := runQuery(db, q.sql); err != nil {
				fail(fmt.Errorf("%s: %w", q.name, err))
			}
			durations[i] = float64(time.Since(start).Nanoseconds()) / 1e6
		}
		sort.Float64s(durations)
		fmt.Printf("go\t%s\t%d\t%.3f\t%.3f\t%.3f\t%d\n",
			q.name, runs, median(durations), durations[0], durations[len(durations)-1], rows)
	}
}

// runQuery executes sql and reads every row into Go values; it returns the row count.
func runQuery(db *sql.DB, query string) (int, error) {
	rows, err := db.Query(query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	n := 0
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func readQueries(path string) ([]benchQuery, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var queries []benchQuery
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, query, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("bad line in %s: %q", path, line)
		}
		queries = append(queries, benchQuery{name: name, sql: query})
	}
	return queries, scanner.Err()
}

// median of sorted values.
func median(sorted []float64) float64 {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func mustAtoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		fail(fmt.Errorf("not a positive whole number: %q", s))
	}
	return n
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "goquery:", err)
	os.Exit(1)
}
