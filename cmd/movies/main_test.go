package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A small IMDb database: Alpha and Beta are dramas, Gamma has no genre.
const testData = `
CREATE TABLE movies (movie_id BIGINT PRIMARY KEY, name VARCHAR NOT NULL, year SMALLINT NOT NULL, rank DOUBLE NOT NULL);
CREATE TABLE genres (movie_id BIGINT NOT NULL, genre VARCHAR NOT NULL);
CREATE TABLE actors (actor_id BIGINT PRIMARY KEY, first_name VARCHAR NOT NULL, last_name VARCHAR NOT NULL, gender VARCHAR NOT NULL);
CREATE TABLE roles (actor_id BIGINT NOT NULL, movie_id BIGINT NOT NULL, role VARCHAR);
INSERT INTO movies VALUES (1, 'Alpha', 2000, 8.0), (2, 'Beta', 2001, 6.0), (3, 'Gamma', 2002, 5.0);
INSERT INTO genres VALUES (1, 'Drama'), (2, 'Drama');
INSERT INTO actors VALUES (10, 'Ann', 'Lee', 'F');
INSERT INTO roles VALUES (10, 1, NULL);
`

type fixture struct {
	db, collection, home string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	f := fixture{
		db:         filepath.Join(dir, "imdb.duckdb"),
		collection: filepath.Join(dir, "mine", "collection.duckdb"),
		home:       dir,
	}
	conn, err := sql.Open("duckdb", f.db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(testData); err != nil {
		t.Fatal(err)
	}
	return f
}

// movies runs the command with the fixture's files and returns exit code, stdout and stderr.
func (f fixture) movies(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	full := append([]string{"--db", f.db, "--collection", f.collection}, args...)
	code := run(full, f.home, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func expect(t *testing.T, label string, code, wantCode int, text, want string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("%s: exit %d, want %d", label, code, wantCode)
	}
	if !strings.Contains(text, want) {
		t.Errorf("%s: output %q does not contain %q", label, text, want)
	}
}

func TestHelpAndUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"help"}, "", &stdout, &stderr)
	expect(t, "help", code, 0, stdout.String(), "Commands:")

	stdout.Reset()
	code = run(nil, "", &stdout, &stderr)
	expect(t, "no arguments", code, 2, stderr.String(), "Usage:")
}

func TestMissingDatabase(t *testing.T) {
	f := newFixture(t)
	f.db = filepath.Join(t.TempDir(), "absent.duckdb")
	code, _, stderr := f.movies("top-genres")
	expect(t, "missing database", code, 1, stderr, "build it with: .venv/bin/python loader/load_movies.py")
}

func TestTopGenresOutput(t *testing.T) {
	f := newFixture(t)
	code, stdout, _ := f.movies("top-genres")
	expect(t, "top-genres", code, 0, stdout, "Drama")
	expect(t, "top-genres mean", code, 0, stdout, "7.00")
	expect(t, "top-genres genreless", code, 0, stdout, "Not counted: 1 movies have no genre.")

	code, stdout, _ = f.movies("top-genres", "--min-movies", "3")
	expect(t, "hidden genres", code, 0, stdout, "Hidden: 1 genres with fewer than 3 movies.")
}

func TestSearchOutput(t *testing.T) {
	f := newFixture(t)
	code, stdout, _ := f.movies("search", "a", "--limit", "1")
	expect(t, "limited search", code, 0, stdout, "Showing 1 of 3 matches; use --limit to see more.")

	code, stdout, _ = f.movies("search", "zzz", "--year", "2003")
	expect(t, "no match", code, 0, stdout, `No titles contain "zzz" in 2003.`)
}

func TestCastOutput(t *testing.T) {
	f := newFixture(t)
	code, stdout, _ := f.movies("cast", "1")
	expect(t, "cast", code, 0, stdout, "Alpha (2000) — IMDb rank 8.0 — Drama")
	expect(t, "empty role", code, 0, stdout, "Lee, Ann  —")
	expect(t, "totals", code, 0, stdout, "1 actors, 1 roles.")

	code, stdout, _ = f.movies("cast", "3")
	expect(t, "no genre", code, 0, stdout, "no genre listed")

	code, _, stderr := f.movies("cast", "99")
	expect(t, "unknown movie", code, 1, stderr, "no movie with id 99")
}

func TestCollectionFlow(t *testing.T) {
	f := newFixture(t)

	code, stdout, _ := f.movies("collection", "list")
	expect(t, "list before any add", code, 0, stdout, "Your collection is empty")
	if _, err := os.Stat(f.collection); !os.IsNotExist(err) {
		t.Fatal("collection list created the collection file")
	}
	code, _, stderr := f.movies("collection", "list", "--genre", "Opera")
	expect(t, "unknown genre on an empty collection", code, 1, stderr, `unknown genre "Opera"`)
	code, _, stderr = f.movies("collection", "remove", "1")
	expect(t, "remove before any add", code, 1, stderr, "movie 1 is not in your collection")

	code, stdout, _ = f.movies("collection", "add", "1", "--location", "Shelf A", "--rating", "9")
	expect(t, "add", code, 0, stdout, `Added "Alpha" (2000) at Shelf A, rated 9`)
	code, stdout, _ = f.movies("collection", "add", "2", "--location", "Plex")
	expect(t, "add unrated", code, 0, stdout, `Added "Beta" (2001) at Plex, unrated`)
	code, stdout, _ = f.movies("collection", "add", "2", "--location", "Disk")
	expect(t, "update unrated", code, 0, stdout, `Updated "Beta" (2001) at Disk, unrated`)
	code, stdout, _ = f.movies("collection", "add", "1", "--location", "Shelf B")
	expect(t, "update keeps rating", code, 0, stdout, `Updated "Alpha" (2000) at Shelf B, rating kept at 9`)

	code, stdout, _ = f.movies("collection", "list")
	expect(t, "list totals", code, 0, stdout, "2 movies (1 unrated, 0 not in the IMDb database).")

	code, stdout, _ = f.movies("collection", "compare")
	expect(t, "compare", code, 0, stdout, "Mean difference +1.0 over 1 rated movies; not compared: 1 unrated, 0 not in the IMDb database.")

	code, _, stderr = f.movies("collection", "list", "--genre", "Opera")
	expect(t, "unknown genre", code, 1, stderr, `unknown genre "Opera"; known genres: Drama`)

	code, stdout, _ = f.movies("collection", "remove", "1")
	expect(t, "remove", code, 0, stdout, `Removed "Alpha"`)
	code, stdout, _ = f.movies("collection", "compare")
	expect(t, "compare without ratings", code, 0, stdout, "No rated movies to compare")

	code, stdout, _ = f.movies("info")
	expect(t, "info collection size", code, 0, stdout, "(1 movies)")
}

func TestSignedOneDecimalNeverNegativeZero(t *testing.T) {
	for value, want := range map[float64]string{-0.02: "+0.0", 0.04: "+0.0", -0.06: "-0.1", 2.1: "+2.1", -2: "-2.0"} {
		if got := signedOneDecimal(value); got != want {
			t.Errorf("signedOneDecimal(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestUnknownHomeNeedsCollectionFlag(t *testing.T) {
	f := newFixture(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--db", f.db, "collection", "add", "1", "--location", "A"}, "", &stdout, &stderr)
	expect(t, "no home, no --collection", code, 1, stderr.String(), "pass --collection PATH")
	stdout.Reset()
	code = run([]string{"--db", f.db, "info"}, "", &stdout, &stderr)
	expect(t, "info without home", code, 0, stdout.String(), "home folder unknown")
}

func TestVerboseLogsTiming(t *testing.T) {
	f := newFixture(t)
	code, _, stderr := f.movies("--verbose", "top-genres")
	expect(t, "verbose", code, 0, stderr, "msg=\"command finished\"")
	expect(t, "verbose ms", code, 0, stderr, "ms=")
}
