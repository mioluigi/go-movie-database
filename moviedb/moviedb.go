// Package moviedb holds all access to the movie database: the IMDb tables written by the Python loader
// (spec §6.1) and the personal collection file (§6.2). It returns typed results and errors; it never
// parses flags or prints, so other front ends can reuse it (spec FR-R1).
//
// The IMDb database is always opened read-only (NFR-3). Every value reaches SQL as a parameter (NFR-2).
package moviedb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" database/sql driver
)

const driverName = "duckdb"

// requiredColumns is the schema every IMDb database must have (spec §6.1), in a fixed order so that
// error messages name the first missing piece.
var requiredColumns = []struct{ table, column string }{
	{"movies", "movie_id"}, {"movies", "name"}, {"movies", "year"}, {"movies", "rank"},
	{"genres", "movie_id"}, {"genres", "genre"},
	{"actors", "actor_id"}, {"actors", "first_name"}, {"actors", "last_name"}, {"actors", "gender"},
	{"roles", "actor_id"}, {"roles", "movie_id"}, {"roles", "role"},
}

// tableOrder is the order in which Info reports tables.
var tableOrder = []string{"movies", "genres", "actors", "roles"}

// ErrDatabaseMissing means the IMDb database file does not exist.
var ErrDatabaseMissing = errors.New("database not found")

// NotMovieDBError means the file opened but lacks a table or column of spec §6.1.
type NotMovieDBError struct {
	Path    string
	Missing string // "table movies" or "column movies.name"
}

func (e *NotMovieDBError) Error() string {
	return fmt.Sprintf("%s is not a movie database: %s is missing", e.Path, e.Missing)
}

// MovieNotFoundError means no movie has the given id.
type MovieNotFoundError struct{ ID int64 }

func (e *MovieNotFoundError) Error() string { return fmt.Sprintf("no movie with id %d", e.ID) }

// Movie is one row of the movies table.
type Movie struct {
	ID    int64
	Title string
	Year  int
	Rank  float64
}

// DB is a read-only connection to an IMDb database.
type DB struct {
	conn *sql.DB
	path string
}

// Open opens the IMDb database at path read-only and checks its schema. It never creates a file.
func Open(path string) (*DB, error) {
	if err := requireFile(path); err != nil {
		return nil, err
	}
	conn, err := sql.Open(driverName, path+"?access_mode=read_only")
	if err != nil {
		return nil, openError(path, err)
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, openError(path, err)
	}
	db := &DB{conn: conn, path: path}
	var catalog string // DuckDB names the main catalog after the file, so ask for it
	if err := conn.QueryRow("SELECT current_database()").Scan(&catalog); err != nil {
		conn.Close()
		return nil, openError(path, err)
	}
	if err := checkSchema(context.Background(), conn, path, catalog); err != nil {
		conn.Close()
		return nil, err
	}
	return db, nil
}

// Close releases the connection.
func (db *DB) Close() error { return db.conn.Close() }

// Path returns the file the database was opened from.
func (db *DB) Path() string { return db.path }

// requireFile returns ErrDatabaseMissing (wrapped with the path) if path is not an existing file.
func requireFile(path string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.IsDir()) {
		return fmt.Errorf("%w at %s", ErrDatabaseMissing, path)
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	return nil
}

// openError explains a failure to open a database file.
func openError(path string, err error) error {
	return fmt.Errorf("cannot open %s with DuckDB: %v; rebuild it with the loader", path, err)
}

// checkSchema confirms that the catalog (database) holds every required table and column.
func checkSchema(ctx context.Context, conn *sql.DB, path, catalog string) error {
	rows, err := conn.QueryContext(ctx,
		`SELECT table_name, column_name FROM information_schema.columns WHERE table_catalog = ?`, catalog)
	if err != nil {
		return fmt.Errorf("cannot read the schema of %s: %w", path, err)
	}
	defer rows.Close()
	tables := map[string]bool{}
	columns := map[string]bool{}
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return err
		}
		tables[table] = true
		columns[table+"."+column] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, rc := range requiredColumns {
		if !tables[rc.table] {
			return &NotMovieDBError{Path: path, Missing: "table " + rc.table}
		}
		if !columns[rc.table+"."+rc.column] {
			return &NotMovieDBError{Path: path, Missing: "column " + rc.table + "." + rc.column}
		}
	}
	return nil
}

// TableCount is the number of rows in one table.
type TableCount struct {
	Table string
	Rows  int64
}

// Info describes an IMDb database (FR-4).
type Info struct {
	Path          string
	DuckDBVersion string
	Tables        []TableCount
}

// Info returns the DuckDB version and the row count of each table.
func (db *DB) Info(ctx context.Context) (Info, error) {
	info := Info{Path: db.path}
	if err := db.conn.QueryRowContext(ctx, "SELECT version()").Scan(&info.DuckDBVersion); err != nil {
		return Info{}, err
	}
	for _, table := range tableOrder {
		var n int64
		// The table name comes from tableOrder, never from user input.
		if err := db.conn.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			return Info{}, err
		}
		info.Tables = append(info.Tables, TableCount{Table: table, Rows: n})
	}
	return info, nil
}

// Genres returns the distinct genres, sorted by name.
func (db *DB) Genres(ctx context.Context) ([]string, error) {
	return queryGenres(ctx, db.conn, "genres")
}

// Genre returns the database's spelling of genre (matched case-insensitively), or *UnknownGenreError.
func (db *DB) Genre(ctx context.Context, genre string) (string, error) {
	known, err := db.Genres(ctx)
	if err != nil {
		return "", err
	}
	return findGenre(known, genre)
}

// queryGenres lists distinct genres from the given table reference ("genres" or "imdb.genres").
func queryGenres(ctx context.Context, conn *sql.DB, table string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT DISTINCT genre FROM "+table+" ORDER BY genre")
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

// findGenre returns the canonical spelling of genre (case-insensitive) or an *UnknownGenreError.
func findGenre(known []string, genre string) (string, error) {
	for _, k := range known {
		if strings.EqualFold(k, genre) {
			return k, nil
		}
	}
	return "", &UnknownGenreError{Genre: genre, Known: known}
}

// UnknownGenreError means a genre is not in the database (a run-time finding, spec §8.1).
type UnknownGenreError struct {
	Genre string
	Known []string
}

func (e *UnknownGenreError) Error() string {
	return fmt.Sprintf("unknown genre %q; known genres: %s", e.Genre, strings.Join(e.Known, ", "))
}
