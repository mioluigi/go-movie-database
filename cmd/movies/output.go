package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/mioluigi/go-movie-database/internal/cli"
	"github.com/mioluigi/go-movie-database/moviedb"
)

const (
	emptyCollectionMessage = `Your collection is empty; add a movie with "movies collection add"`
	noRatingsMessage       = `No rated movies to compare; add a rating with "movies collection add ID --location … --rating N"`
	emptyRole              = "—"
	maxTitleRunes          = 48
)

// newTable returns a writer that aligns tab-separated columns.
func newTable(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
}

// shorten keeps long titles from breaking the table layout.
func shorten(s string) string {
	runes := []rune(s)
	if len(runes) <= maxTitleRunes {
		return s
	}
	return string(runes[:maxTitleRunes-1]) + "…"
}

func ratingText(rating int) string {
	if rating == 0 {
		return emptyRole
	}
	return strconv.Itoa(rating)
}

// --- info (FR-4) ------------------------------------------------------------------------------------

func runInfo(ctx context.Context, cmd cli.Command, w io.Writer, logger *slog.Logger) error {
	db, err := openDB(cmd.DBPath, logger)
	if err != nil {
		return err
	}
	defer db.Close()
	info, err := db.Info(ctx)
	if err != nil {
		return err
	}
	expected := manifestCounts(filepath.Join(filepath.Dir(cmd.DBPath), "MANIFEST.tsv"))

	fmt.Fprintf(w, "Database:    %s\nDuckDB:      %s\nTables:\n", info.Path, info.DuckDBVersion)
	t := newTable(w)
	for _, tc := range info.Tables {
		status := "(no manifest to compare)"
		if want, ok := expected[tc.Table]; ok {
			status = "ok"
			if want != tc.Rows {
				status = fmt.Sprintf("differs from manifest (expected %d)", want)
			}
		}
		fmt.Fprintf(t, "  %s\t%d\t%s\n", tc.Table, tc.Rows, status)
	}
	t.Flush()
	fmt.Fprintf(w, "Collection:  %s (%s)\n", cmd.CollectionPath, collectionSize(ctx, cmd))
	return nil
}

// collectionSize describes the collection without creating it.
func collectionSize(ctx context.Context, cmd cli.Command) string {
	if cmd.CollectionPath == "" {
		return "none: home folder unknown; use --collection PATH"
	}
	collection, err := moviedb.OpenCollection(cmd.CollectionPath, cmd.DBPath, moviedb.MustExist)
	switch {
	case errors.Is(err, moviedb.ErrCollectionMissing):
		return "0 movies; not created yet"
	case err != nil:
		return "unavailable: " + err.Error()
	}
	defer collection.Close()
	n, err := collection.Count(ctx)
	if err != nil {
		return "unavailable: " + err.Error()
	}
	return fmt.Sprintf("%d movies", n)
}

// manifestCounts reads expected row counts per table from the loader's manifest, if present.
// A manifest file named aan520_w5a_movies2000After.csv counts for table "movies", and so on.
func manifestCounts(path string) map[string]int64 {
	counts := map[string]int64{}
	content, err := os.ReadFile(path)
	if err != nil {
		return counts
	}
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 4 || strings.HasPrefix(line, "#") || fields[0] == "file" {
			continue
		}
		rows, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			continue
		}
		for _, table := range []string{"movies", "genres", "actors", "roles"} {
			if strings.Contains(fields[0], "_"+table) {
				counts[table] = rows
			}
		}
	}
	return counts
}

// --- top-genres (FR-5) ------------------------------------------------------------------------------

func printTopGenres(w io.Writer, report moviedb.GenreReport, minMovies int) {
	fmt.Fprintln(w, "Genres by mean IMDb rank (movies 2000–2004)")
	t := newTable(w)
	fmt.Fprintln(t, "  #\tGenre\tMovies\tMean rank")
	for i, g := range report.Genres {
		fmt.Fprintf(t, "  %d\t%s\t%d\t%.2f\n", i+1, g.Genre, g.Movies, g.MeanRank)
	}
	t.Flush()
	fmt.Fprintf(w, "Not counted: %d movies have no genre.\n", report.MoviesWithoutGenre)
	if report.HiddenGenres > 0 {
		fmt.Fprintf(w, "Hidden: %d genres with fewer than %d movies.\n", report.HiddenGenres, minMovies)
	}
}

// --- search (FR-6) ----------------------------------------------------------------------------------

func printSearch(w io.Writer, result moviedb.SearchResult, cmd cli.Command) {
	if result.Total == 0 {
		where := ""
		if cmd.Year != 0 {
			where = fmt.Sprintf(" in %d", cmd.Year)
		}
		fmt.Fprintf(w, "No titles contain %q%s.\n", cmd.Text, where)
		return
	}
	t := newTable(w)
	fmt.Fprintln(t, "  ID\tTitle\tYear\tRank")
	for _, m := range result.Movies {
		fmt.Fprintf(t, "  %d\t%s\t%d\t%.1f\n", m.ID, shorten(m.Title), m.Year, m.Rank)
	}
	t.Flush()
	if result.Total > len(result.Movies) {
		fmt.Fprintf(w, "Showing %d of %d matches; use --limit to see more.\n", len(result.Movies), result.Total)
	}
}

// --- cast (FR-7) ------------------------------------------------------------------------------------

func printCast(w io.Writer, report moviedb.CastReport) {
	genres := "no genre listed"
	if len(report.Genres) > 0 {
		genres = strings.Join(report.Genres, ", ")
	}
	m := report.Movie
	fmt.Fprintf(w, "%s (%d) — IMDb rank %.1f — %s\n", m.Title, m.Year, m.Rank, genres)
	if len(report.Roles) > 0 {
		t := newTable(w)
		fmt.Fprintln(t, "  Actor\tRole")
		for _, r := range report.Roles {
			role := r.Role
			if role == "" {
				role = emptyRole
			}
			fmt.Fprintf(t, "  %s, %s\t%s\n", r.LastName, r.FirstName, role)
		}
		t.Flush()
	}
	fmt.Fprintf(w, "%d actors, %d roles.\n", report.Actors, len(report.Roles))
}

// --- collection (FR-8–FR-11) ------------------------------------------------------------------------

func printAdded(w io.Writer, result moviedb.AddResult, cmd cli.Command) {
	verb := "Added"
	if result.Updated {
		verb = "Updated"
	}
	// Always state the rating in effect, so an update that keeps it is not mistaken for one that clears it.
	rating := "unrated"
	switch {
	case result.Rating == 0:
	case result.Updated && cmd.Rating == 0:
		rating = fmt.Sprintf("rating kept at %d", result.Rating)
	default:
		rating = fmt.Sprintf("rated %d", result.Rating)
	}
	fmt.Fprintf(w, "%s %q (%d) at %s, %s\n", verb, result.Movie.Title, result.Movie.Year, cmd.Location, rating)
}

func printCollection(w io.Writer, list moviedb.CollectionList, genre string) {
	if len(list.Entries) == 0 && len(list.Missing) == 0 {
		if genre != "" {
			fmt.Fprintf(w, "No %s movies in your collection.\n", genre)
			return
		}
		fmt.Fprintln(w, emptyCollectionMessage)
		return
	}
	t := newTable(w)
	fmt.Fprintln(t, "  ID\tTitle\tYear\tIMDb\tLocation\tMine")
	unrated := 0
	for _, e := range list.Entries {
		if e.Rating == 0 {
			unrated++
		}
		fmt.Fprintf(t, "  %d\t%s\t%d\t%.1f\t%s\t%s\n",
			e.Movie.ID, shorten(e.Movie.Title), e.Movie.Year, e.Movie.Rank, e.Location, ratingText(e.Rating))
	}
	for _, e := range list.Missing {
		if e.Rating == 0 {
			unrated++
		}
		fmt.Fprintf(t, "  %d\t(not in the IMDb database)\t\t\t%s\t%s\n", e.Movie.ID, e.Location, ratingText(e.Rating))
	}
	t.Flush()
	total := len(list.Entries) + len(list.Missing)
	fmt.Fprintf(w, "%d movies (%d unrated, %d not in the IMDb database).\n", total, unrated, len(list.Missing))
}

func printComparison(w io.Writer, cmp moviedb.Comparison) {
	if len(cmp.Rows) == 0 {
		fmt.Fprintln(w, noRatingsMessage)
		return
	}
	t := newTable(w)
	fmt.Fprintln(t, "  Title\tMine\tIMDb\tDifference")
	for _, r := range cmp.Rows {
		fmt.Fprintf(t, "  %s\t%d\t%.1f\t%s\n", shorten(r.Movie.Title), r.Rating, r.Movie.Rank, signedOneDecimal(r.Difference))
	}
	t.Flush()
	fmt.Fprintf(w, "Mean difference %s over %d rated movies; not compared: %d unrated, %d not in the IMDb database.\n",
		signedOneDecimal(cmp.MeanDifference), len(cmp.Rows), cmp.Unrated, cmp.Missing)
}

// signedOneDecimal formats with a sign and one decimal, never "-0.0" (Go prints -0.02 as "-0.0"; R2-02).
func signedOneDecimal(v float64) string {
	text := fmt.Sprintf("%+.1f", v)
	if text == "-0.0" {
		return "+0.0"
	}
	return text
}

func printRemoved(w io.Writer, removed moviedb.RemovedEntry) {
	if removed.Title == "" {
		fmt.Fprintf(w, "Removed id %d\n", removed.ID)
		return
	}
	fmt.Fprintf(w, "Removed %q\n", removed.Title)
}
