package moviedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OpenMode says whether opening a collection may create it (spec §6.2).
type OpenMode int

const (
	// MustExist is for reading and removing: a missing file is reported, never created.
	MustExist OpenMode = iota
	// CreateIfMissing is for adding: the folder (0700) and the file are created on first use.
	CreateIfMissing
)

// ErrCollectionMissing means the collection file does not exist yet (an empty collection).
var ErrCollectionMissing = errors.New("collection file not found")

// ErrCollectionLocked means another program has the collection file open.
var ErrCollectionLocked = errors.New("the collection is in use by another program; close it and try again")

// NotInCollectionError means the movie id is not in the collection.
type NotInCollectionError struct{ ID int64 }

func (e *NotInCollectionError) Error() string {
	return fmt.Sprintf("movie %d is not in your collection", e.ID)
}

const collectionSchemaSQL = `
CREATE TABLE IF NOT EXISTS collection (
    movie_id        BIGINT PRIMARY KEY,
    location        VARCHAR NOT NULL,
    personal_rating SMALLINT CHECK (personal_rating BETWEEN 1 AND 10),
    added_at        TIMESTAMP NOT NULL DEFAULT current_timestamp
)`

// Collection is the personal collection file with the IMDb database attached read-only as "imdb".
type Collection struct {
	conn *sql.DB
	path string
}

// OpenCollection opens the collection at path and attaches the IMDb database at imdbPath read-only.
func OpenCollection(path, imdbPath string, mode OpenMode) (*Collection, error) {
	if err := requireFile(imdbPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if mode == MustExist {
			return nil, ErrCollectionMissing
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("cannot write %s: %w", path, err)
		}
	}

	conn, err := sql.Open(driverName, path)
	if err == nil {
		err = conn.Ping()
	}
	if err != nil {
		if conn != nil {
			conn.Close()
		}
		if isLockError(err) {
			return nil, ErrCollectionLocked
		}
		return nil, fmt.Errorf("cannot open the collection %s: %w", path, err)
	}
	// One connection: the ATTACH below and every query then share one session.
	conn.SetMaxOpenConns(1)

	c := &Collection{conn: conn, path: path}
	if err := c.prepare(imdbPath); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

// prepare attaches the IMDb file read-only, checks its schema, and creates the collection table.
func (c *Collection) prepare(imdbPath string) error {
	ctx := context.Background()
	// ATTACH takes a literal path; single quotes are doubled so any file name is safe.
	attach := fmt.Sprintf("ATTACH '%s' AS imdb (READ_ONLY)", strings.ReplaceAll(imdbPath, "'", "''"))
	if _, err := c.conn.ExecContext(ctx, attach); err != nil {
		return openError(imdbPath, err)
	}
	if err := checkSchema(ctx, c.conn, imdbPath, "imdb"); err != nil {
		return err
	}
	if _, err := c.conn.ExecContext(ctx, collectionSchemaSQL); err != nil {
		return fmt.Errorf("cannot write %s: %w", c.path, err)
	}
	return nil
}

// isLockError recognises DuckDB's message for a file held by another process (spike addendum C).
func isLockError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Could not set lock")
}

// Close releases the collection.
func (c *Collection) Close() error { return c.conn.Close() }

// AddResult reports what Add did.
type AddResult struct {
	Movie   Movie
	Updated bool // true when the movie was already in the collection
	Rating  int  // the entry's rating after the change; 0 = unrated
}

// Add puts a movie in the collection, or updates its location; rating 0 means "not given": a new entry
// stays unrated and an existing entry keeps its rating (FR-8).
func (c *Collection) Add(ctx context.Context, movieID int64, location string, rating int) (AddResult, error) {
	movie, err := findMovie(ctx, c.conn, "imdb.movies", movieID)
	if err != nil {
		return AddResult{}, err
	}
	newRating := sql.NullInt64{Int64: int64(rating), Valid: rating != 0}

	var exists bool
	err = c.conn.QueryRowContext(ctx,
		"SELECT count(*) > 0 FROM collection WHERE movie_id = ?", movieID).Scan(&exists)
	if err != nil {
		return AddResult{}, err
	}
	if exists {
		_, err = c.conn.ExecContext(ctx, `UPDATE collection
			SET location = ?, personal_rating = coalesce(?, personal_rating) WHERE movie_id = ?`,
			location, newRating, movieID)
	} else {
		_, err = c.conn.ExecContext(ctx,
			"INSERT INTO collection (movie_id, location, personal_rating) VALUES (?, ?, ?)",
			movieID, location, newRating)
	}
	if err != nil {
		return AddResult{}, fmt.Errorf("cannot write %s: %w", c.path, err)
	}
	var stored sql.NullInt64
	err = c.conn.QueryRowContext(ctx,
		"SELECT personal_rating FROM collection WHERE movie_id = ?", movieID).Scan(&stored)
	return AddResult{Movie: movie, Updated: exists, Rating: int(stored.Int64)}, err
}

// Entry is one collection entry; Rating 0 means unrated. For entries missing from the IMDb database,
// Movie holds only the ID.
type Entry struct {
	Movie    Movie
	Location string
	Rating   int
}

// CollectionList is the collection, split into entries found in the IMDb database and entries that
// are not (kept, never deleted; spec §6.2).
type CollectionList struct {
	Entries []Entry // sorted by title
	Missing []Entry // not in the attached IMDb database, sorted by id
}

const listSQL = `
SELECT c.movie_id, m.name, m.year, m.rank, c.location, c.personal_rating
FROM collection AS c
LEFT JOIN imdb.movies AS m USING (movie_id)
WHERE ? = '' OR c.movie_id IN (SELECT movie_id FROM imdb.genres WHERE genre = ?)
ORDER BY m.name IS NULL, m.name, c.movie_id`

// List returns the collection; genre "" means all, otherwise only movies of that genre
// (case-insensitive; *UnknownGenreError if the database has no such genre).
func (c *Collection) List(ctx context.Context, genre string) (CollectionList, error) {
	if genre != "" {
		known, err := queryGenres(ctx, c.conn, "imdb.genres")
		if err != nil {
			return CollectionList{}, err
		}
		if genre, err = findGenre(known, genre); err != nil {
			return CollectionList{}, err
		}
	}
	rows, err := c.conn.QueryContext(ctx, listSQL, genre, genre)
	if err != nil {
		return CollectionList{}, err
	}
	defer rows.Close()
	var list CollectionList
	for rows.Next() {
		var e Entry
		var title sql.NullString
		var year sql.NullInt64
		var rank sql.NullFloat64
		var rating sql.NullInt64
		if err := rows.Scan(&e.Movie.ID, &title, &year, &rank, &e.Location, &rating); err != nil {
			return CollectionList{}, err
		}
		e.Rating = int(rating.Int64)
		if !title.Valid {
			list.Missing = append(list.Missing, e)
			continue
		}
		e.Movie.Title, e.Movie.Year, e.Movie.Rank = title.String, int(year.Int64), rank.Float64
		list.Entries = append(list.Entries, e)
	}
	return list, rows.Err()
}

// ComparisonRow is one rated movie: personal rating minus IMDb rank.
type ComparisonRow struct {
	Movie      Movie
	Rating     int
	Difference float64
}

// Comparison sets personal ratings against IMDb ranks (FR-10).
type Comparison struct {
	Rows           []ComparisonRow // largest difference first
	MeanDifference float64         // meaningful only when len(Rows) > 0
	Unrated        int             // in the IMDb database but not rated
	Missing        int             // not in the IMDb database (rated or not)
}

// Compare lists rated entries found in the IMDb database with the difference to IMDb's rank.
func (c *Collection) Compare(ctx context.Context) (Comparison, error) {
	list, err := c.List(ctx, "")
	if err != nil {
		return Comparison{}, err
	}
	cmp := Comparison{Missing: len(list.Missing)}
	var total float64
	for _, e := range list.Entries {
		if e.Rating == 0 {
			cmp.Unrated++
			continue
		}
		diff := float64(e.Rating) - e.Movie.Rank
		cmp.Rows = append(cmp.Rows, ComparisonRow{Movie: e.Movie, Rating: e.Rating, Difference: diff})
		total += diff
	}
	sortByDifference(cmp.Rows)
	if len(cmp.Rows) > 0 {
		cmp.MeanDifference = total / float64(len(cmp.Rows))
	}
	return cmp, nil
}

// sortByDifference orders rows by difference, largest first, then title (insertion sort: a personal
// collection is small).
func sortByDifference(rows []ComparisonRow) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && less(rows[j], rows[j-1]); j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func less(a, b ComparisonRow) bool {
	if a.Difference != b.Difference {
		return a.Difference > b.Difference
	}
	return a.Movie.Title < b.Movie.Title
}

// RemovedEntry names what Remove deleted; Title is "" if the movie is not in the IMDb database.
type RemovedEntry struct {
	ID    int64
	Title string
}

// Remove deletes a movie from the collection, or returns *NotInCollectionError.
func (c *Collection) Remove(ctx context.Context, movieID int64) (RemovedEntry, error) {
	removed := RemovedEntry{ID: movieID}
	var title sql.NullString
	err := c.conn.QueryRowContext(ctx, `SELECT m.name FROM collection AS c
		LEFT JOIN imdb.movies AS m USING (movie_id) WHERE c.movie_id = ?`, movieID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return RemovedEntry{}, &NotInCollectionError{ID: movieID}
	}
	if err != nil {
		return RemovedEntry{}, err
	}
	if _, err := c.conn.ExecContext(ctx, "DELETE FROM collection WHERE movie_id = ?", movieID); err != nil {
		return RemovedEntry{}, fmt.Errorf("cannot write %s: %w", c.path, err)
	}
	removed.Title = title.String
	return removed, nil
}

// Count returns the number of entries in the collection.
func (c *Collection) Count(ctx context.Context) (int, error) {
	var n int
	err := c.conn.QueryRowContext(ctx, "SELECT count(*) FROM collection").Scan(&n)
	return n, err
}
