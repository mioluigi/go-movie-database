package moviedb

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- Open and Info (FR-4, AC-9) ---------------------------------------------------------------------

func TestOpenMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.duckdb")
	_, err := Open(path)
	if !errors.Is(err, ErrDatabaseMissing) {
		t.Fatalf("Open(missing) = %v, want ErrDatabaseMissing", err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("Open created %s; a read must never create the database", path)
	}
}

func TestOpenRejectsNonMovieDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other.duckdb")
	db, err := sql.Open(driverName, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE movies (movie_id BIGINT); CREATE TABLE notes (x INT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()

	_, err = Open(path)
	var notMovieDB *NotMovieDBError
	if !errors.As(err, &notMovieDB) {
		t.Fatalf("Open(non-movie database) = %v, want *NotMovieDBError", err)
	}
	if !strings.Contains(err.Error(), "is not a movie database") || !strings.Contains(err.Error(), "movies.name") {
		t.Errorf("message %q should say it is not a movie database and name the first missing column", err)
	}
}

func TestInfo(t *testing.T) {
	db := openTestDB(t)
	info, err := db.Info(ctx)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if !strings.HasPrefix(info.DuckDBVersion, "v2.0") {
		t.Errorf("DuckDBVersion = %q, want v2.0.x", info.DuckDBVersion)
	}
	want := []TableCount{{"movies", 7}, {"genres", 7}, {"actors", 3}, {"roles", 4}}
	if len(info.Tables) != len(want) {
		t.Fatalf("Tables = %+v, want %+v", info.Tables, want)
	}
	for i := range want {
		if info.Tables[i] != want[i] {
			t.Errorf("Tables[%d] = %+v, want %+v", i, info.Tables[i], want[i])
		}
	}
}

func TestOpenIsReadOnly(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.conn.Exec("INSERT INTO genres VALUES (1, 'War')"); err == nil {
		t.Fatal("insert through Open's connection succeeded; the IMDb database must be read-only (NFR-3)")
	}
}

// --- TopGenres (FR-5, AC-3) -------------------------------------------------------------------------

func TestTopGenresOrderCountsAndGenreless(t *testing.T) {
	db := openTestDB(t)
	report, err := db.TopGenres(ctx, 1, 0)
	if err != nil {
		t.Fatalf("TopGenres: %v", err)
	}
	want := []GenreRank{
		{"Action", 1, 9.0}, {"Adventure", 1, 9.0}, // tie on mean rank → by name
		{"Drama", 2, 7.0}, {"Comedy", 2, 5.5}, {"Horror", 1, 4.0},
	}
	assertGenres(t, report.Genres, want)
	if report.MoviesWithoutGenre != testMoviesWithoutGenre {
		t.Errorf("MoviesWithoutGenre = %d, want %d", report.MoviesWithoutGenre, testMoviesWithoutGenre)
	}
	if report.HiddenGenres != 0 {
		t.Errorf("HiddenGenres = %d, want 0", report.HiddenGenres)
	}
}

func TestTopGenresMinMoviesAndLimit(t *testing.T) {
	db := openTestDB(t)
	report, err := db.TopGenres(ctx, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertGenres(t, report.Genres, []GenreRank{{"Drama", 2, 7.0}, {"Comedy", 2, 5.5}})
	if report.HiddenGenres != 3 {
		t.Errorf("HiddenGenres = %d, want 3 (Action, Adventure, Horror have 1 movie)", report.HiddenGenres)
	}

	limited, err := db.TopGenres(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	assertGenres(t, limited.Genres, []GenreRank{{"Action", 1, 9.0}, {"Adventure", 1, 9.0}})
}

func assertGenres(t *testing.T, got, want []GenreRank) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("genres = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Genre != want[i].Genre || got[i].Movies != want[i].Movies || !closeTo(got[i].MeanRank, want[i].MeanRank) {
			t.Errorf("genre %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func closeTo(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

// --- Search (FR-6, AC-5) ----------------------------------------------------------------------------

func TestSearch(t *testing.T) {
	db := openTestDB(t)
	tests := []struct {
		name      string
		query     SearchQuery
		wantIDs   []int64
		wantTotal int
	}{
		{"exact match first, then by rank", SearchQuery{Text: "x", Limit: 20}, []int64{3, 4}, 2},
		{"case-insensitive", SearchQuery{Text: "ALPHA", Limit: 20}, []int64{1}, 1},
		{"percent is literal", SearchQuery{Text: "%", Limit: 20}, []int64{5}, 1},
		{"underscore is literal", SearchQuery{Text: "_", Limit: 20}, []int64{5}, 1},
		{"backslash is literal", SearchQuery{Text: `\`, Limit: 20}, nil, 0},
		{"quote is literal", SearchQuery{Text: "'15", Limit: 20}, []int64{7}, 1},
		{"Title, The order", SearchQuery{Text: "beta", Limit: 20}, []int64{2}, 1},
		{"year filter", SearchQuery{Text: "a", Year: 2001, Limit: 20}, []int64{2}, 1},
		{"limit keeps the total", SearchQuery{Text: "a", Limit: 2}, []int64{4, 1}, 4},
		{"no match", SearchQuery{Text: "zzz", Limit: 20}, nil, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := db.Search(ctx, tc.query)
			if err != nil {
				t.Fatalf("Search(%+v): %v", tc.query, err)
			}
			var gotIDs []int64
			for _, m := range result.Movies {
				gotIDs = append(gotIDs, m.ID)
			}
			if !equalIDs(gotIDs, tc.wantIDs) {
				t.Errorf("ids = %v, want %v", gotIDs, tc.wantIDs)
			}
			if result.Total != tc.wantTotal {
				t.Errorf("Total = %d, want %d", result.Total, tc.wantTotal)
			}
		})
	}
}

func TestSearchReturnsMovieFields(t *testing.T) {
	db := openTestDB(t)
	result, err := db.Search(ctx, SearchQuery{Text: "Beta", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := Movie{ID: 2, Title: "Beta, The", Year: 2001, Rank: 6.0}
	if len(result.Movies) != 1 || result.Movies[0] != want {
		t.Errorf("Movies = %+v, want [%+v]", result.Movies, want)
	}
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// --- Cast (FR-7, AC-6) ------------------------------------------------------------------------------

func TestCast(t *testing.T) {
	db := openTestDB(t)
	report, err := db.Cast(ctx, 2)
	if err != nil {
		t.Fatalf("Cast: %v", err)
	}
	if report.Movie.Title != "Beta, The" {
		t.Errorf("Movie = %+v", report.Movie)
	}
	if strings.Join(report.Genres, ",") != "Comedy,Drama" {
		t.Errorf("Genres = %v, want [Comedy Drama]", report.Genres)
	}
	want := []Role{
		{ActorID: 10, FirstName: "José", LastName: "'El Morito'", Role: "Bobby"},
		{ActorID: 10, FirstName: "José", LastName: "'El Morito'", Role: "Tony"},
		{ActorID: 11, FirstName: "Ann", LastName: "Lee", Role: ""}, // empty role in the data
	}
	if len(report.Roles) != len(want) {
		t.Fatalf("Roles = %+v, want %+v", report.Roles, want)
	}
	for i := range want {
		if report.Roles[i] != want[i] {
			t.Errorf("Roles[%d] = %+v, want %+v", i, report.Roles[i], want[i])
		}
	}
	if report.Actors != 2 {
		t.Errorf("Actors = %d, want 2", report.Actors)
	}
}

func TestCastMovieWithoutGenreOrRoles(t *testing.T) {
	db := openTestDB(t)
	report, err := db.Cast(ctx, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Genres) != 0 || len(report.Roles) != 0 || report.Actors != 0 {
		t.Errorf("Cast(5) = %+v, want no genres, roles or actors", report)
	}
}

func TestCastUnknownMovie(t *testing.T) {
	db := openTestDB(t)
	_, err := db.Cast(ctx, 99)
	var notFound *MovieNotFoundError
	if !errors.As(err, &notFound) || err.Error() != "no movie with id 99" {
		t.Fatalf("Cast(99) = %v, want MovieNotFoundError \"no movie with id 99\"", err)
	}
}

// --- Genres -----------------------------------------------------------------------------------------

func TestGenres(t *testing.T) {
	db := openTestDB(t)
	genres, err := db.Genres(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(genres, ",") != "Action,Adventure,Comedy,Drama,Horror" {
		t.Errorf("Genres = %v", genres)
	}
}

func TestGenreLookup(t *testing.T) {
	db := openTestDB(t)
	if g, err := db.Genre(ctx, "sci-fi"); err == nil {
		t.Errorf("Genre(sci-fi) = %q, want an error (not in the test data)", g)
	}
	if g, err := db.Genre(ctx, "drama"); err != nil || g != "Drama" {
		t.Errorf("Genre(drama) = %q, %v; want Drama", g, err)
	}
}
