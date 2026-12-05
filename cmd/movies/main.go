// Command movies is a personal movie companion: it queries the IMDb movie database and keeps a personal
// collection beside it. See README.md.
package main

import (
	"fmt"
	"os"

	_ "github.com/mioluigi/go-movie-database/moviedb"
)

func main() {
	fmt.Fprintln(os.Stderr, "movies: not implemented yet")
	os.Exit(1)
}
