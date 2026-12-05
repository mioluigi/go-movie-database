package moviedb

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// GenreRank is one genre's number of movies and mean IMDb rank.
type GenreRank struct {
	Genre    string
	Movies   int
	MeanRank float64
}

// GenreReport answers "which genres get the highest ranks?" (FR-5), with what the answer leaves out.
type GenreReport struct {
	Genres             []GenreRank // ordered by mean rank, highest first; ties by name
	MoviesWithoutGenre int         // not counted in any genre (spec Art. 3)
	HiddenGenres       int         // genres with fewer than minMovies movies
}

// genreRankSQL joins movies and genres: one row per genre with its movie count and mean rank.
const genreRankSQL = `
SELECT g.genre, count(*) AS movies, avg(m.rank) AS mean_rank
FROM genres AS g
JOIN movies AS m USING (movie_id)
GROUP BY g.genre
ORDER BY mean_rank DESC, g.genre`

const moviesWithoutGenreSQL = `
SELECT count(*) FROM movies AS m
WHERE NOT EXISTS (SELECT 1 FROM genres AS g WHERE g.movie_id = m.movie_id)`

// TopGenres ranks genres with at least minMovies movies by mean rank; limit 0 means no limit.
func (db *DB) TopGenres(ctx context.Context, minMovies, limit int) (GenreReport, error) {
	var report GenreReport
	rows, err := db.conn.QueryContext(ctx, genreRankSQL)
	if err != nil {
		return GenreReport{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var g GenreRank
		if err := rows.Scan(&g.Genre, &g.Movies, &g.MeanRank); err != nil {
			return GenreReport{}, err
		}
		if g.Movies < minMovies {
			report.HiddenGenres++
			continue
		}
		if limit == 0 || len(report.Genres) < limit {
			report.Genres = append(report.Genres, g)
		}
	}
	if err := rows.Err(); err != nil {
		return GenreReport{}, err
	}
	err = db.conn.QueryRowContext(ctx, moviesWithoutGenreSQL).Scan(&report.MoviesWithoutGenre)
	return report, err
}

// SearchQuery selects titles (FR-6). Year 0 means any year. Limit must be at least 1.
type SearchQuery struct {
	Text  string
	Year  int
	Limit int
}

// SearchResult holds the matches shown and how many matched in total.
type SearchResult struct {
	Movies []Movie
	Total  int
}

// searchSQL: case-insensitive substring match with LIKE wildcards escaped, so the user's text is taken
// literally; exact titles first, then highest rank. count(*) OVER () is the total before LIMIT.
const searchSQL = `
SELECT movie_id, name, year, rank, count(*) OVER () AS total
FROM movies
WHERE name ILIKE ? ESCAPE '\' AND (? = 0 OR year = ?)
ORDER BY lower(name) = lower(?) DESC, rank DESC, name, movie_id
LIMIT ?`

// likeEscaper makes \, % and _ literal in a LIKE pattern that uses ESCAPE '\'.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Search finds titles containing q.Text.
func (db *DB) Search(ctx context.Context, q SearchQuery) (SearchResult, error) {
	pattern := "%" + likeEscaper.Replace(q.Text) + "%"
	rows, err := db.conn.QueryContext(ctx, searchSQL, pattern, q.Year, q.Year, q.Text, q.Limit)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()
	var result SearchResult
	for rows.Next() {
		var m Movie
		if err := rows.Scan(&m.ID, &m.Title, &m.Year, &m.Rank, &result.Total); err != nil {
			return SearchResult{}, err
		}
		result.Movies = append(result.Movies, m)
	}
	return result, rows.Err()
}

// Role is one actor's role in a movie; Role is "" when the data has none.
type Role struct {
	ActorID   int64
	FirstName string
	LastName  string
	Role      string
}

// CastReport is a movie with its genres and roles (FR-7).
type CastReport struct {
	Movie  Movie
	Genres []string
	Roles  []Role // sorted by last name, first name, role
	Actors int    // distinct actors
}

const castRolesSQL = `
SELECT a.actor_id, a.first_name, a.last_name, r.role
FROM roles AS r
JOIN actors AS a USING (actor_id)
WHERE r.movie_id = ?
ORDER BY a.last_name, a.first_name, a.actor_id, r.role NULLS LAST`

// Cast returns the movie's details, genres and roles, or *MovieNotFoundError.
func (db *DB) Cast(ctx context.Context, movieID int64) (CastReport, error) {
	movie, err := findMovie(ctx, db.conn, "movies", movieID)
	if err != nil {
		return CastReport{}, err
	}
	report := CastReport{Movie: movie}
	if report.Genres, err = movieGenres(ctx, db.conn, movieID); err != nil {
		return CastReport{}, err
	}
	rows, err := db.conn.QueryContext(ctx, castRolesSQL, movieID)
	if err != nil {
		return CastReport{}, err
	}
	defer rows.Close()
	actors := map[int64]bool{}
	for rows.Next() {
		var r Role
		var role sql.NullString
		if err := rows.Scan(&r.ActorID, &r.FirstName, &r.LastName, &role); err != nil {
			return CastReport{}, err
		}
		r.Role = role.String // "" when NULL
		report.Roles = append(report.Roles, r)
		actors[r.ActorID] = true
	}
	report.Actors = len(actors)
	return report, rows.Err()
}

// findMovie reads one movie from the given table reference ("movies" or "imdb.movies").
func findMovie(ctx context.Context, conn *sql.DB, table string, movieID int64) (Movie, error) {
	m := Movie{ID: movieID}
	err := conn.QueryRowContext(ctx, "SELECT name, year, rank FROM "+table+" WHERE movie_id = ?", movieID).
		Scan(&m.Title, &m.Year, &m.Rank)
	if errors.Is(err, sql.ErrNoRows) {
		return Movie{}, &MovieNotFoundError{ID: movieID}
	}
	return m, err
}

func movieGenres(ctx context.Context, conn *sql.DB, movieID int64) ([]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT genre FROM genres WHERE movie_id = ? ORDER BY genre", movieID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var genres []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		genres = append(genres, g)
	}
	return genres, rows.Err()
}
