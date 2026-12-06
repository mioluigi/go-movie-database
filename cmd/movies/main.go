// Command movies is a personal movie companion: it queries the IMDb movie database built by the Python
// loader and keeps a personal collection beside it (spec FR-4–FR-12). Run "movies help" for usage.
//
// Flow: internal/cli validates the command line (exit 2 on any problem, before files are opened);
// moviedb answers the question; this package formats the answer and maps errors to exit codes.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/mioluigi/go-movie-database/internal/cli"
	"github.com/mioluigi/go-movie-database/moviedb"
)

// errNoCollectionPath: no --collection and no home folder to put the default in (R2-05).
var errNoCollectionPath = errors.New("your home folder is unknown, so there is no default collection; pass --collection PATH")

// buildHint tells the user how to create a missing IMDb database.
const buildHint = ".venv/bin/python loader/load_movies.py"

func main() {
	home, _ := os.UserHomeDir() // "" if unknown: the default collection path becomes relative
	os.Exit(run(os.Args[1:], home, os.Stdout, os.Stderr))
}

// run executes one command line and returns the exit code; separated from main for testing.
func run(args []string, home string, stdout, stderr io.Writer) int {
	cmd, err := cli.Parse(args, home)
	if err != nil {
		fmt.Fprintln(stderr, "movies: "+err.Error())
		return cli.ExitCode(err)
	}
	if cmd.Name == cli.CmdHelp {
		printHelp(stdout, cmd.HelpTopic)
		return cli.ExitOK
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if cmd.Verbose {
		logger = slog.New(slog.NewTextHandler(stderr, nil))
	}
	started := time.Now()
	err = execute(context.Background(), cmd, stdout, logger)
	logger.Info("command finished", "command", cmd.Name, "ms", msSince(started), "ok", err == nil)
	if err != nil {
		fmt.Fprintln(stderr, "movies: "+explain(err))
	}
	return cli.ExitCode(err)
}

func printHelp(w io.Writer, topic string) {
	if topic == "" {
		fmt.Fprint(w, cli.Usage())
		return
	}
	fmt.Fprint(w, cli.CommandUsage(topic))
}

// execute dispatches a validated command.
func execute(ctx context.Context, cmd cli.Command, w io.Writer, logger *slog.Logger) error {
	switch cmd.Name {
	case cli.CmdInfo:
		return runInfo(ctx, cmd, w, logger)
	case cli.CmdTopGenres, cli.CmdSearch, cli.CmdCast:
		return runCatalogQuery(ctx, cmd, w, logger)
	default:
		return runCollection(ctx, cmd, w, logger)
	}
}

// runCatalogQuery answers the read-only IMDb questions.
func runCatalogQuery(ctx context.Context, cmd cli.Command, w io.Writer, logger *slog.Logger) error {
	db, err := openDB(cmd.DBPath, logger)
	if err != nil {
		return err
	}
	defer db.Close()

	started := time.Now()
	defer func() { logger.Info("query", "command", cmd.Name, "ms", msSince(started)) }()
	switch cmd.Name {
	case cli.CmdTopGenres:
		report, err := db.TopGenres(ctx, cmd.MinMovies, cmd.Limit)
		if err != nil {
			return err
		}
		printTopGenres(w, report, cmd.MinMovies)
	case cli.CmdSearch:
		result, err := db.Search(ctx, moviedb.SearchQuery{Text: cmd.Text, Year: cmd.Year, Limit: cmd.Limit})
		if err != nil {
			return err
		}
		printSearch(w, result, cmd)
	case cli.CmdCast:
		report, err := db.Cast(ctx, cmd.MovieID)
		if err != nil {
			return err
		}
		printCast(w, report)
	}
	return nil
}

// runCollection handles the collection subcommands.
func runCollection(ctx context.Context, cmd cli.Command, w io.Writer, logger *slog.Logger) error {
	if cmd.CollectionPath == "" {
		return errNoCollectionPath
	}
	mode := moviedb.MustExist
	if cmd.Name == cli.CmdCollectionAdd {
		mode = moviedb.CreateIfMissing
	}
	started := time.Now()
	collection, err := moviedb.OpenCollection(cmd.CollectionPath, cmd.DBPath, mode)
	logger.Info("opened collection", "path", cmd.CollectionPath, "ms", msSince(started))
	if errors.Is(err, moviedb.ErrCollectionMissing) {
		return emptyCollection(w, cmd)
	}
	if err != nil {
		return err
	}
	defer collection.Close()

	switch cmd.Name {
	case cli.CmdCollectionAdd:
		result, err := collection.Add(ctx, cmd.MovieID, cmd.Location, cmd.Rating)
		if err != nil {
			return err
		}
		printAdded(w, result, cmd)
	case cli.CmdCollectionList:
		list, err := collection.List(ctx, cmd.Genre)
		if err != nil {
			return err
		}
		printCollection(w, list, cmd.Genre)
	case cli.CmdCollectionCompare:
		cmp, err := collection.Compare(ctx)
		if err != nil {
			return err
		}
		printComparison(w, cmp)
	case cli.CmdCollectionRemove:
		removed, err := collection.Remove(ctx, cmd.MovieID)
		if err != nil {
			return err
		}
		printRemoved(w, removed)
	}
	return nil
}

// emptyCollection answers a read of a collection file that does not exist yet (spec §6.2): list and
// compare report an empty collection; remove finds nothing to remove. The file is not created.
func emptyCollection(w io.Writer, cmd cli.Command) error {
	if cmd.Name == cli.CmdCollectionRemove {
		return &moviedb.NotInCollectionError{ID: cmd.MovieID}
	}
	// Still check the IMDb database and the genre, so a typo is reported rather than hidden.
	db, err := moviedb.Open(cmd.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if cmd.Genre != "" {
		if _, err := db.Genre(context.Background(), cmd.Genre); err != nil {
			return err
		}
	}
	fmt.Fprintln(w, emptyCollectionMessage)
	return nil
}

func openDB(path string, logger *slog.Logger) (*moviedb.DB, error) {
	started := time.Now()
	db, err := moviedb.Open(path)
	logger.Info("opened database", "path", path, "ms", msSince(started), "ok", err == nil)
	return db, err
}

// explain turns an error into the message the user sees (spec §8.2).
func explain(err error) string {
	switch {
	case errors.Is(err, moviedb.ErrDatabaseMissing):
		return err.Error() + "; build it with: " + buildHint
	default:
		return err.Error()
	}
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000
}
