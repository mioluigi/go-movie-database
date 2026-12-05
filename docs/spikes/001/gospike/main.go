// Spike 001 (throwaway): open the DuckDB file written by load_spike.py, read-only, and print
// the same lines in the same format, so the two outputs can be compared with diff.
//
// Usage: gospike PATH.duckdb
package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"

	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" driver
)

const genreQuery = `
SELECT g.genre, count(*) AS movies, avg(m.rank) AS mean_rank
FROM movies m JOIN genres g USING (movie_id)
GROUP BY g.genre ORDER BY mean_rank DESC, g.genre`

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: gospike PATH.duckdb")
	}
	db, err := sql.Open("duckdb", os.Args[1]+"?access_mode=read_only")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	var version string
	if err := db.QueryRow("SELECT version()").Scan(&version); err != nil {
		log.Fatal(err)
	}
	fmt.Println("version", version)

	for _, table := range []string{"movies", "genres", "actors", "roles"} {
		var count int64
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil {
			log.Fatal(err)
		}
		fmt.Println("rows", table, count)
	}

	rows, err := db.Query(genreQuery)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var genre string
		var movies int64
		var meanRank float64
		if err := rows.Scan(&genre, &movies, &meanRank); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("genre\t%s\t%d\t%.6f\n", genre, movies, meanRank)
	}
	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
}
