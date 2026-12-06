// Package cli parses and validates the movies command line and maps errors to exit codes (spec §8.1,
// NFR-4). It does not import the DuckDB driver, so it builds and tests anywhere.
//
// Every problem with the command line itself is a *UsageError (exit 2), found before any file is
// opened. Problems found at run time (missing database, unknown movie id) are other errors (exit 1).
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Command names, as typed by the user.
const (
	CmdInfo              = "info"
	CmdTopGenres         = "top-genres"
	CmdSearch            = "search"
	CmdCast              = "cast"
	CmdCollectionAdd     = "collection add"
	CmdCollectionList    = "collection list"
	CmdCollectionCompare = "collection compare"
	CmdCollectionRemove  = "collection remove"
	CmdHelp              = "help"
)

// Exit codes (NFR-4).
const (
	ExitOK      = 0 // success, including "no results"
	ExitFailure = 1 // something found at run time
	ExitUsage   = 2 // the command line itself is wrong
)

// Input boundaries (spec §8.1).
const (
	minYear, maxYear           = 2000, 2004
	minLimit, maxLimit         = 1, 500
	minMinMovies, maxMinMovies = 1, 10000
	minRating, maxRating       = 1, 10
	maxTextRunes               = 100
	maxLocationRunes           = 100
	maxGenreRunes              = 30
	defaultSearchLimit         = 20
	defaultDBPath              = "data/movies.duckdb"
)

// Command is one validated command line. Zero values mean "not given" (Year, Limit, Rating).
type Command struct {
	Name           string
	HelpTopic      string // for CmdHelp: the command to explain, or "" for the overview
	DBPath         string
	CollectionPath string // "" when no --collection was given and the home folder is unknown
	Verbose        bool
	MovieID        int64
	Text           string // search text, trimmed
	Year           int
	Limit          int
	MinMovies      int
	Rating         int
	Location       string // trimmed
	Genre          string
}

// UsageError is a problem with the command line; it maps to exit code 2.
type UsageError struct{ Message string }

func (e *UsageError) Error() string { return e.Message }

func usageErrorf(format string, args ...any) error {
	return &UsageError{Message: fmt.Sprintf(format, args...)}
}

// ExitCode maps an error to the process exit code (NFR-4).
func ExitCode(err error) int {
	var usageErr *UsageError
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &usageErr):
		return ExitUsage
	default:
		return ExitFailure
	}
}

// commandSpec describes the arguments and flags one command accepts.
type commandSpec struct {
	positional string // "" (none), "MOVIE_ID" or "TEXT"
	flags      []string
	summary    string
}

var commands = map[string]commandSpec{
	CmdInfo:              {summary: "show the database, its DuckDB version and table sizes, and the collection size"},
	CmdTopGenres:         {flags: []string{"min-movies", "limit"}, summary: "genres ordered by mean IMDb rank (a JOIN of movies and genres)"},
	CmdSearch:            {positional: "TEXT", flags: []string{"year", "limit"}, summary: "find titles containing TEXT (exact matches first, then by rank)"},
	CmdCast:              {positional: "MOVIE_ID", summary: "show a movie's genres and its actors with their roles"},
	CmdCollectionAdd:     {positional: "MOVIE_ID", flags: []string{"location", "rating"}, summary: "add a movie to your collection, or update its location or rating"},
	CmdCollectionList:    {flags: []string{"genre"}, summary: "list your collection, optionally one genre"},
	CmdCollectionCompare: {summary: "compare your ratings with IMDb's ranks"},
	CmdCollectionRemove:  {positional: "MOVIE_ID", summary: "remove a movie from your collection"},
}

// commandOrder fixes the order of the help text.
var commandOrder = []string{CmdInfo, CmdTopGenres, CmdSearch, CmdCast,
	CmdCollectionAdd, CmdCollectionList, CmdCollectionCompare, CmdCollectionRemove}

var flagHelp = map[string]string{
	"min-movies": "--min-movies N   only genres with at least N movies (1–10000, default 1)",
	"limit":      "--limit N        show at most N rows (1–500)",
	"year":       "--year YYYY      only movies from that year (2000–2004)",
	"location":   "--location TEXT  where the movie is: shelf, drive, service… (required, 1–100 characters)",
	"rating":     "--rating N       your rating, a whole number from 1 to 10 (optional)",
	"genre":      "--genre G        only movies of genre G",
}

// Usage returns the overview help text.
func Usage() string {
	var b strings.Builder
	b.WriteString("movies — a personal movie companion for the IMDb 2000–2004 data\n\n")
	b.WriteString("Usage:\n  movies [--db PATH] [--collection PATH] [--verbose] COMMAND [ARGUMENTS]\n\nCommands:\n")
	for _, name := range commandOrder {
		fmt.Fprintf(&b, "  %-30s %s\n", commandLine(name), commands[name].summary)
	}
	fmt.Fprintf(&b, "  %-30s %s\n", "help [COMMAND]", "show this help, or help for one command")
	b.WriteString("\nGlobal flags:\n")
	b.WriteString("  --db PATH          IMDb database built by the loader (default data/movies.duckdb)\n")
	b.WriteString("  --collection PATH  your collection (default ~/.go-movie-database/collection.duckdb)\n")
	b.WriteString("  --verbose          timing logs on stderr\n")
	b.WriteString("\nExit codes: 0 success, 1 problem found while running, 2 command line not valid.\n")
	return b.String()
}

// CommandUsage returns the help text for one command, or "" for an unknown name.
func CommandUsage(name string) string {
	if name == CmdHelp {
		return "Usage: movies help [COMMAND]\n  show the overview, or help for one command\n"
	}
	spec, ok := commands[name]
	if !ok {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: movies %s\n  %s\n", commandLine(name), spec.summary)
	if len(spec.flags) > 0 {
		b.WriteString("\nFlags:\n")
		for _, f := range spec.flags {
			fmt.Fprintf(&b, "  %s\n", flagHelp[f])
		}
	}
	b.WriteString("\nGlobal flags --db, --collection and --verbose also apply; see \"movies help\".\n")
	return b.String()
}

func commandLine(name string) string {
	spec := commands[name]
	parts := []string{name}
	if spec.positional != "" {
		parts = append(parts, spec.positional)
	}
	for _, f := range spec.flags {
		parts = append(parts, "[--"+f+" …]")
	}
	return strings.Join(parts, " ")
}

// Parse validates args (without the program name). home is the user's home folder, used for the
// default collection path.
func Parse(args []string, home string) (Command, error) {
	if len(args) == 0 {
		return Command{}, &UsageError{Message: Usage()}
	}
	name, rest, err := splitCommand(args)
	if err != nil {
		return Command{}, err
	}
	if name == CmdHelp {
		return parseHelp(rest)
	}
	return parseCommand(name, rest, home)
}

// splitCommand finds the command name, allowing global flags before it.
func splitCommand(args []string) (name string, rest []string, err error) {
	// Global flags may come first; skip them to find the command word, keeping them for later parsing.
	var leading []string
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		leading = append(leading, args[0])
		takesValue := args[0] == "--db" || args[0] == "-db" || args[0] == "--collection" || args[0] == "-collection"
		args = args[1:]
		if takesValue && len(args) > 0 {
			leading = append(leading, args[0])
			args = args[1:]
		}
	}
	if len(args) == 0 {
		return "", nil, &UsageError{Message: Usage()}
	}
	word := args[0]
	args = args[1:]
	if word == "collection" {
		if len(args) == 0 || strings.HasPrefix(args[0], "-") {
			return "", nil, usageErrorf(`collection needs one of add, list, compare, remove; run "movies help"`)
		}
		word = "collection " + args[0]
		args = args[1:]
	}
	if _, known := commands[word]; !known && word != CmdHelp {
		return "", nil, usageErrorf(`unknown command %q; run "movies help"`, word)
	}
	return word, append(leading, args...), nil
}

func parseHelp(rest []string) (Command, error) {
	topic := strings.Join(rest, " ")
	if topic == "" {
		return Command{Name: CmdHelp}, nil
	}
	if _, known := commands[topic]; !known {
		return Command{}, usageErrorf(`unknown command %q; run "movies help"`, topic)
	}
	return Command{Name: CmdHelp, HelpTopic: topic}, nil
}

// rawFlags holds flag values as typed, validated afterwards so every message is ours (spec §8.1).
type rawFlags struct {
	db, collection                       string
	verbose                              bool
	year, limit, minMovies, rating       string
	location, genre                      string
	locationSet, genreSet, collectionSet bool
}

func parseCommand(name string, args []string, home string) (Command, error) {
	spec := commands[name]
	raw := rawFlags{db: defaultDBPath}
	if home != "" { // without a home folder there is no default: a relative path could land in the repository
		raw.collection = filepath.Join(home, ".go-movie-database", "collection.duckdb")
	}

	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&raw.db, "db", raw.db, "")
	fs.StringVar(&raw.collection, "collection", raw.collection, "")
	fs.BoolVar(&raw.verbose, "verbose", false, "")
	for _, f := range spec.flags {
		switch f {
		case "year":
			fs.StringVar(&raw.year, f, "", "")
		case "limit":
			fs.StringVar(&raw.limit, f, "", "")
		case "min-movies":
			fs.StringVar(&raw.minMovies, f, "", "")
		case "rating":
			fs.StringVar(&raw.rating, f, "", "")
		case "location":
			fs.StringVar(&raw.location, f, "", "")
		case "genre":
			fs.StringVar(&raw.genre, f, "", "")
		}
	}

	positional, err := parseInterleaved(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return Command{Name: CmdHelp, HelpTopic: name}, nil
	}
	if err != nil {
		return Command{}, flagError(name, err)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "location":
			raw.locationSet = true
		case "genre":
			raw.genreSet = true
		case "collection":
			raw.collectionSet = true
		}
	})

	cmd := Command{Name: name, DBPath: raw.db, CollectionPath: raw.collection, Verbose: raw.verbose}
	if strings.TrimSpace(cmd.DBPath) == "" {
		return Command{}, usageErrorf("--db needs a file path")
	}
	if raw.collectionSet && strings.TrimSpace(cmd.CollectionPath) == "" {
		return Command{}, usageErrorf("--collection needs a file path")
	}
	// DuckDB reads anything after "?" in a path as connection options (R2-06).
	if strings.Contains(cmd.DBPath, "?") {
		return Command{}, usageErrorf(`--db path must not contain "?" (DuckDB reads what follows as options)`)
	}
	if strings.Contains(cmd.CollectionPath, "?") {
		return Command{}, usageErrorf(`--collection path must not contain "?" (DuckDB reads what follows as options)`)
	}
	if err := checkPositional(name, spec.positional, positional); err != nil {
		return Command{}, err
	}
	if err := fillPositional(&cmd, spec.positional, positional); err != nil {
		return Command{}, err
	}
	if err := fillFlags(&cmd, raw); err != nil {
		return Command{}, err
	}
	return cmd, nil
}

// parseInterleaved lets flags appear before and after positional arguments ("search matrix --year
// 2003"); the standard flag package stops at the first positional argument. "--" ends flag parsing.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		consumed := len(args) - len(rest)
		if consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// flagError turns the flag package's messages into ours.
func flagError(name string, err error) error {
	help := fmt.Sprintf(`run "movies %s -h"`, name)
	msg := err.Error()
	if undefined, ok := strings.CutPrefix(msg, "flag provided but not defined: "); ok {
		return usageErrorf("unknown flag -%s for %s; %s", undefined, name, help)
	}
	if missing, ok := strings.CutPrefix(msg, "flag needs an argument: "); ok {
		return usageErrorf("-%s needs a value; %s", missing, help)
	}
	return usageErrorf("%s; %s", msg, help)
}

func checkPositional(name, kind string, got []string) error {
	help := fmt.Sprintf(`run "movies %s -h"`, name)
	switch {
	case kind == "" && len(got) > 0:
		return usageErrorf("%s takes no arguments; %s", name, help)
	case kind != "" && len(got) == 0:
		return usageErrorf("%s needs %s; %s", name, kind, help)
	case kind == "TEXT" && len(got) > 1:
		return usageErrorf("%s takes one TEXT (put quotes around text with spaces); %s", name, help)
	case kind == "MOVIE_ID" && len(got) > 1:
		return usageErrorf("%s takes one MOVIE_ID; %s", name, help)
	}
	return nil
}

func fillPositional(cmd *Command, kind string, got []string) error {
	switch kind {
	case "MOVIE_ID":
		id, err := strconv.ParseInt(got[0], 10, 64)
		if err != nil || id < 1 {
			return usageErrorf("movie id must be a whole number ≥ 1, got %q", got[0])
		}
		cmd.MovieID = id
	case "TEXT":
		text := strings.TrimSpace(got[0])
		if n := utf8.RuneCountInString(text); n < 1 || n > maxTextRunes {
			return usageErrorf("search text must be 1–%d characters", maxTextRunes)
		}
		cmd.Text = text
	}
	return nil
}

func fillFlags(cmd *Command, raw rawFlags) error {
	var err error
	if cmd.Year, err = intInRange(raw.year, minYear, maxYear,
		"year must be between 2000 and 2004 (the data covers only those years)"); err != nil {
		return err
	}
	if cmd.Limit, err = intInRange(raw.limit, minLimit, maxLimit, "limit must be between 1 and 500"); err != nil {
		return err
	}
	if cmd.MinMovies, err = intInRange(raw.minMovies, minMinMovies, maxMinMovies,
		"min-movies must be between 1 and 10000"); err != nil {
		return err
	}
	if cmd.Rating, err = intInRange(raw.rating, minRating, maxRating,
		"rating must be a whole number from 1 to 10"); err != nil {
		return err
	}
	applyDefaults(cmd)

	if cmd.Name == CmdCollectionAdd {
		if !raw.locationSet {
			return usageErrorf(`collection add needs --location; run "movies collection add -h"`)
		}
		location := strings.TrimSpace(raw.location)
		if !isPrintableText(location, maxLocationRunes) {
			return usageErrorf("location must be 1–%d printable characters", maxLocationRunes)
		}
		cmd.Location = location
	}
	if raw.genreSet {
		genre := strings.TrimSpace(raw.genre)
		if n := utf8.RuneCountInString(genre); n < 1 || n > maxGenreRunes {
			return usageErrorf("genre must be 1–%d characters", maxGenreRunes)
		}
		cmd.Genre = genre
	}
	return nil
}

func applyDefaults(cmd *Command) {
	switch cmd.Name {
	case CmdSearch:
		if cmd.Limit == 0 {
			cmd.Limit = defaultSearchLimit
		}
	case CmdTopGenres:
		if cmd.MinMovies == 0 {
			cmd.MinMovies = minMinMovies
		}
	}
}

// intInRange parses an optional whole number; "" means not given and returns 0.
func intInRange(text string, low, high int, message string) (int, error) {
	if text == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < low || n > high {
		return 0, &UsageError{Message: message}
	}
	return n, nil
}

// isPrintableText reports whether s has 1..maxRunes characters and no control characters.
func isPrintableText(s string, maxRunes int) bool {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > maxRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
