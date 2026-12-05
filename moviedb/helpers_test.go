package moviedb

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// Synthetic IMDb data with known answers, shaped like the real data (spike 001): a quoted title, a
// title with % and _, a "Title, The" name, movies without genre, an empty role, one actor with two roles
// in the same movie, a non-ASCII name.
const testSchemaAndData = `
CREATE TABLE movies (movie_id BIGINT PRIMARY KEY, name VARCHAR NOT NULL, year SMALLINT NOT NULL, rank DOUBLE NOT NULL);
CREATE TABLE genres (movie_id BIGINT NOT NULL REFERENCES movies (movie_id), genre VARCHAR NOT NULL, PRIMARY KEY (movie_id, genre));
CREATE TABLE actors (actor_id BIGINT PRIMARY KEY, first_name VARCHAR NOT NULL, last_name VARCHAR NOT NULL, gender VARCHAR NOT NULL);
CREATE TABLE roles (actor_id BIGINT NOT NULL REFERENCES actors (actor_id), movie_id BIGINT NOT NULL REFERENCES movies (movie_id), role VARCHAR);

INSERT INTO movies VALUES
  (1, 'Alpha', 2000, 8.0),
  (2, 'Beta, The', 2001, 6.0),
  (3, 'X', 2002, 5.0),
  (4, 'Xavier', 2002, 9.0),
  (5, '100% Pure_Fun', 2003, 7.0),
  (6, 'Omega', 2004, 4.0),
  (7, '''15''', 2002, 6.5);
INSERT INTO genres VALUES
  (1, 'Drama'), (2, 'Drama'), (2, 'Comedy'), (3, 'Comedy'),
  (4, 'Action'), (4, 'Adventure'), (6, 'Horror');
INSERT INTO actors VALUES
  (10, 'José', '''El Morito''', 'M'), (11, 'Ann', 'Lee', 'F'), (12, 'Bob', 'Lee', 'M');
INSERT INTO roles VALUES
  (10, 2, 'Tony'), (10, 2, 'Bobby'), (11, 2, NULL), (12, 1, 'Lead');
`

// Expected answers for the synthetic data.
//
//	Genres by mean rank: Action 9.0 (1), Adventure 9.0 (1), Drama 7.0 (2), Comedy 5.5 (2), Horror 4.0 (1).
//	Movies without genre: 5 and 7.
const testMoviesWithoutGenre = 2

// newIMDbFile writes the synthetic IMDb database (optionally without some movies) and returns its path.
func newIMDbFile(t *testing.T, name string, dropMovieIDs ...int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	db, err := sql.Open(driverName, path)
	if err != nil {
		t.Fatalf("create test database: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(testSchemaAndData); err != nil {
		t.Fatalf("fill test database: %v", err)
	}
	for _, id := range dropMovieIDs {
		for _, table := range []string{"roles", "genres", "movies"} {
			if _, err := db.Exec("DELETE FROM "+table+" WHERE movie_id = ?", id); err != nil {
				t.Fatalf("drop movie %d: %v", id, err)
			}
		}
	}
	return path
}

// openTestDB opens the synthetic IMDb database read-only through the package API.
func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(newIMDbFile(t, "imdb.duckdb"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

var ctx = context.Background()
