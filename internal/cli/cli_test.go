package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

const testHome = "/home/tester"

// TestParseValid checks that each accepted command line yields the right Command (spec FR-4–FR-12).
func TestParseValid(t *testing.T) {
	defaultDB := "data/movies.duckdb"
	defaultCollection := filepath.Join(testHome, ".go-movie-database", "collection.duckdb")

	tests := []struct {
		name string
		args []string
		want Command
	}{
		{"info", []string{"info"},
			Command{Name: CmdInfo, DBPath: defaultDB, CollectionPath: defaultCollection}},
		{"global flags before the command", []string{"--db", "x.duckdb", "--verbose", "info"},
			Command{Name: CmdInfo, DBPath: "x.duckdb", CollectionPath: defaultCollection, Verbose: true}},
		{"global flags after the command", []string{"info", "--collection", "c.duckdb"},
			Command{Name: CmdInfo, DBPath: defaultDB, CollectionPath: "c.duckdb"}},
		{"top-genres defaults", []string{"top-genres"},
			Command{Name: CmdTopGenres, DBPath: defaultDB, CollectionPath: defaultCollection, MinMovies: 1}},
		{"top-genres options", []string{"top-genres", "--min-movies", "100", "--limit", "5"},
			Command{Name: CmdTopGenres, DBPath: defaultDB, CollectionPath: defaultCollection, MinMovies: 100, Limit: 5}},
		{"search with flags after the text", []string{"search", "matrix", "--year", "2003", "--limit", "3"},
			Command{Name: CmdSearch, DBPath: defaultDB, CollectionPath: defaultCollection, Text: "matrix", Year: 2003, Limit: 3}},
		{"search trims text, default limit", []string{"search", "  X  "},
			Command{Name: CmdSearch, DBPath: defaultDB, CollectionPath: defaultCollection, Text: "X", Limit: 20}},
		{"search with flags before the text", []string{"search", "--year=2000", "lord of"},
			Command{Name: CmdSearch, DBPath: defaultDB, CollectionPath: defaultCollection, Text: "lord of", Year: 2000, Limit: 20}},
		{"cast", []string{"cast", "336265"},
			Command{Name: CmdCast, DBPath: defaultDB, CollectionPath: defaultCollection, MovieID: 336265}},
		{"collection add with rating", []string{"collection", "add", "31", "--location", " Shelf A ", "--rating", "7"},
			Command{Name: CmdCollectionAdd, DBPath: defaultDB, CollectionPath: defaultCollection, MovieID: 31, Location: "Shelf A", Rating: 7}},
		{"collection add without rating", []string{"collection", "add", "--location", "Plex", "31"},
			Command{Name: CmdCollectionAdd, DBPath: defaultDB, CollectionPath: defaultCollection, MovieID: 31, Location: "Plex"}},
		{"collection list", []string{"collection", "list"},
			Command{Name: CmdCollectionList, DBPath: defaultDB, CollectionPath: defaultCollection}},
		{"collection list by genre", []string{"collection", "list", "--genre", "sci-fi"},
			Command{Name: CmdCollectionList, DBPath: defaultDB, CollectionPath: defaultCollection, Genre: "sci-fi"}},
		{"collection compare", []string{"collection", "compare"},
			Command{Name: CmdCollectionCompare, DBPath: defaultDB, CollectionPath: defaultCollection}},
		{"collection remove", []string{"collection", "remove", "31"},
			Command{Name: CmdCollectionRemove, DBPath: defaultDB, CollectionPath: defaultCollection, MovieID: 31}},
		{"help", []string{"help"}, Command{Name: CmdHelp}},
		{"help for a command", []string{"help", "search"}, Command{Name: CmdHelp, HelpTopic: CmdSearch}},
		{"-h on a command", []string{"search", "-h"}, Command{Name: CmdHelp, HelpTopic: CmdSearch}},
		{"--help on a collection command", []string{"collection", "add", "--help"}, Command{Name: CmdHelp, HelpTopic: CmdCollectionAdd}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.args, testHome)
			if err != nil {
				t.Fatalf("Parse(%q) error: %v", tc.args, err)
			}
			if got != tc.want {
				t.Errorf("Parse(%q)\n got %+v\nwant %+v", tc.args, got, tc.want)
			}
		})
	}
}

// TestParseRejects checks every row of spec §8.1: a usage error (exit 2) with the specified message.
func TestParseRejects(t *testing.T) {
	long := strings.Repeat("a", 101)
	tests := []struct {
		name    string
		args    []string
		message string
	}{
		{"no arguments", []string{}, "Usage:"},
		{"unknown command", []string{"delete"}, `unknown command "delete"; run "movies help"`},
		{"unknown collection command", []string{"collection", "sort"}, `unknown command "collection sort"; run "movies help"`},
		{"collection without subcommand", []string{"collection"}, `collection needs one of add, list, compare, remove; run "movies help"`},
		{"unknown flag", []string{"search", "x", "--colour", "red"}, `unknown flag --colour for search; run "movies search -h"`},
		{"movie id not a number", []string{"cast", "abc"}, `movie id must be a whole number ≥ 1, got "abc"`},
		{"movie id zero", []string{"cast", "0"}, `movie id must be a whole number ≥ 1, got "0"`},
		{"movie id negative", []string{"collection", "remove", "--", "-4"}, `movie id must be a whole number ≥ 1, got "-4"`},
		{"movie id decimal", []string{"cast", "3.5"}, `movie id must be a whole number ≥ 1, got "3.5"`},
		{"cast missing id", []string{"cast"}, `cast needs MOVIE_ID; run "movies cast -h"`},
		{"cast extra argument", []string{"cast", "1", "2"}, `cast takes one MOVIE_ID; run "movies cast -h"`},
		{"search missing text", []string{"search"}, `search needs TEXT; run "movies search -h"`},
		{"search blank text", []string{"search", "   "}, "search text must be 1–100 characters"},
		{"search text too long", []string{"search", long}, "search text must be 1–100 characters"},
		{"search two words unquoted", []string{"search", "lord", "rings"}, `search takes one TEXT (put quotes around text with spaces); run "movies search -h"`},
		{"year too early", []string{"search", "x", "--year", "1999"}, "year must be between 2000 and 2004 (the data covers only those years)"},
		{"year too late", []string{"search", "x", "--year", "2010"}, "year must be between 2000 and 2004 (the data covers only those years)"},
		{"year not a number", []string{"search", "x", "--year", "twenty"}, "year must be between 2000 and 2004 (the data covers only those years)"},
		{"limit zero", []string{"search", "x", "--limit", "0"}, "limit must be between 1 and 500"},
		{"limit too big", []string{"top-genres", "--limit", "501"}, "limit must be between 1 and 500"},
		{"min-movies zero", []string{"top-genres", "--min-movies", "0"}, "min-movies must be between 1 and 10000"},
		{"min-movies text", []string{"top-genres", "--min-movies", "many"}, "min-movies must be between 1 and 10000"},
		{"top-genres extra argument", []string{"top-genres", "Drama"}, `top-genres takes no arguments; run "movies top-genres -h"`},
		{"info extra argument", []string{"info", "now"}, `info takes no arguments; run "movies info -h"`},
		{"add without location", []string{"collection", "add", "31"}, `collection add needs --location; run "movies collection add -h"`},
		{"location blank", []string{"collection", "add", "31", "--location", "  "}, "location must be 1–100 printable characters"},
		{"location too long", []string{"collection", "add", "31", "--location", long}, "location must be 1–100 printable characters"},
		{"location with control character", []string{"collection", "add", "31", "--location", "Shelf\tA"}, "location must be 1–100 printable characters"},
		{"rating zero", []string{"collection", "add", "31", "--location", "A", "--rating", "0"}, "rating must be a whole number from 1 to 10"},
		{"rating eleven", []string{"collection", "add", "31", "--location", "A", "--rating", "11"}, "rating must be a whole number from 1 to 10"},
		{"rating decimal", []string{"collection", "add", "31", "--location", "A", "--rating", "7.5"}, "rating must be a whole number from 1 to 10"},
		{"genre blank", []string{"collection", "list", "--genre", ""}, "genre must be 1–30 characters"},
		{"genre too long", []string{"collection", "list", "--genre", strings.Repeat("g", 31)}, "genre must be 1–30 characters"},
		{"empty db path", []string{"--db", "", "info"}, "--db needs a file path"},
		{"empty collection path", []string{"info", "--collection", ""}, "--collection needs a file path"},
		{"help for unknown topic", []string{"help", "fly"}, `unknown command "fly"; run "movies help"`},
		{"question mark in db path", []string{"--db", "a?b.duckdb", "info"}, `--db path must not contain "?"`},
		{"question mark in collection path", []string{"info", "--collection", "c?.duckdb"}, `--collection path must not contain "?"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.args, testHome)
			var usageErr *UsageError
			if !errors.As(err, &usageErr) {
				t.Fatalf("Parse(%q) = %v, want a *UsageError", tc.args, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Errorf("Parse(%q) message\n got %q\nwant it to contain %q", tc.args, err.Error(), tc.message)
			}
			if code := ExitCode(err); code != ExitUsage {
				t.Errorf("ExitCode = %d, want %d", code, ExitUsage)
			}
		})
	}
}

// TestUnknownHomeHasNoDefaultCollection: without a home folder there is no default collection path, rather
// than a relative one that could land inside the repository (R2-05).
func TestUnknownHomeHasNoDefaultCollection(t *testing.T) {
	got, err := Parse([]string{"collection", "list"}, "")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.CollectionPath != "" {
		t.Errorf("CollectionPath = %q, want \"\" when the home folder is unknown", got.CollectionPath)
	}
	got, err = Parse([]string{"collection", "list", "--collection", "/x/c.duckdb"}, "")
	if err != nil || got.CollectionPath != "/x/c.duckdb" {
		t.Errorf("explicit --collection without home = %+v, %v", got, err)
	}
}

// TestExitCode checks the NFR-4 mapping: nil → 0, usage error → 2, anything else → 1.
func TestExitCode(t *testing.T) {
	if got := ExitCode(nil); got != ExitOK {
		t.Errorf("ExitCode(nil) = %d, want %d", got, ExitOK)
	}
	if got := ExitCode(&UsageError{Message: "bad"}); got != ExitUsage {
		t.Errorf("ExitCode(usage) = %d, want %d", got, ExitUsage)
	}
	if got := ExitCode(errors.New("database not found")); got != ExitFailure {
		t.Errorf("ExitCode(runtime) = %d, want %d", got, ExitFailure)
	}
}

// TestUsageMentionsEveryCommand guards the help text against drifting from the command list.
func TestUsageMentionsEveryCommand(t *testing.T) {
	text := Usage()
	for _, name := range []string{CmdInfo, CmdTopGenres, CmdSearch, CmdCast, CmdCollectionAdd,
		CmdCollectionList, CmdCollectionCompare, CmdCollectionRemove, CmdHelp} {
		if !strings.Contains(text, name) {
			t.Errorf("Usage() does not mention %q", name)
		}
		if CommandUsage(name) == "" {
			t.Errorf("CommandUsage(%q) is empty", name)
		}
	}
}
