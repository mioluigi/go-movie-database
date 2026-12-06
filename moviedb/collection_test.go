package moviedb

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// newCollection opens (creating) a collection in a fresh folder next to a synthetic IMDb file.
func newCollection(t *testing.T) (*Collection, string, string) {
	t.Helper()
	imdbPath := newIMDbFile(t, "imdb.duckdb")
	collectionPath := filepath.Join(t.TempDir(), "sub", "collection.duckdb")
	c, err := OpenCollection(collectionPath, imdbPath, CreateIfMissing)
	if err != nil {
		t.Fatalf("OpenCollection: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c, collectionPath, imdbPath
}

func mustAdd(t *testing.T, c *Collection, id int64, location string, rating int) AddResult {
	t.Helper()
	result, err := c.Add(ctx, id, location, rating)
	if err != nil {
		t.Fatalf("Add(%d): %v", id, err)
	}
	return result
}

func TestCollectionCreatesPrivateFolderOnWrite(t *testing.T) {
	_, collectionPath, _ := newCollection(t)
	info, err := os.Stat(filepath.Dir(collectionPath))
	if err != nil {
		t.Fatalf("collection folder not created: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("folder permissions = %o, want 700", perm)
	}
}

func TestCollectionMustExistDoesNotCreate(t *testing.T) {
	imdbPath := newIMDbFile(t, "imdb.duckdb")
	collectionPath := filepath.Join(t.TempDir(), "none", "collection.duckdb")
	_, err := OpenCollection(collectionPath, imdbPath, MustExist)
	if !errors.Is(err, ErrCollectionMissing) {
		t.Fatalf("OpenCollection(missing, MustExist) = %v, want ErrCollectionMissing", err)
	}
	if _, statErr := os.Stat(filepath.Dir(collectionPath)); !os.IsNotExist(statErr) {
		t.Error("a read created the collection folder (AC-7c)")
	}
}

func TestCollectionNeedsIMDbDatabase(t *testing.T) {
	collectionPath := filepath.Join(t.TempDir(), "collection.duckdb")
	_, err := OpenCollection(collectionPath, filepath.Join(t.TempDir(), "absent.duckdb"), CreateIfMissing)
	if !errors.Is(err, ErrDatabaseMissing) {
		t.Fatalf("OpenCollection without IMDb file = %v, want ErrDatabaseMissing", err)
	}
}

// AC-7a: new entries with and without a rating; unknown movie refused.
func TestCollectionAddNew(t *testing.T) {
	c, _, _ := newCollection(t)
	added := mustAdd(t, c, 1, "Shelf A", 0)
	if added.Updated || added.Movie.Title != "Alpha" {
		t.Errorf("Add(1) = %+v, want a new entry for Alpha", added)
	}
	mustAdd(t, c, 3, "Plex", 4)

	list, err := c.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Movie: Movie{ID: 1, Title: "Alpha", Year: 2000, Rank: 8.0}, Location: "Shelf A", Rating: 0},
		{Movie: Movie{ID: 3, Title: "X", Year: 2002, Rank: 5.0}, Location: "Plex", Rating: 4},
	}
	assertEntries(t, list.Entries, want)

	_, err = c.Add(ctx, 99, "Shelf B", 5)
	var notFound *MovieNotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("Add(99) = %v, want MovieNotFoundError", err)
	}
}

// AC-7b: updating replaces the location; the rating is kept unless a new one is given.
func TestCollectionAddUpdatesLocationAndKeepsRating(t *testing.T) {
	c, _, _ := newCollection(t)
	mustAdd(t, c, 1, "Shelf A", 7)

	updated := mustAdd(t, c, 1, "Shelf B", 0)
	if !updated.Updated || updated.Rating != 7 {
		t.Errorf("second Add = %+v, want an update reporting the kept rating 7", updated)
	}
	assertOneEntry(t, c, "Shelf B", 7)

	mustAdd(t, c, 1, "Shelf B", 3)
	assertOneEntry(t, c, "Shelf B", 3)
}

func assertOneEntry(t *testing.T, c *Collection, location string, rating int) {
	t.Helper()
	list, err := c.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Entries) != 1 || list.Entries[0].Location != location || list.Entries[0].Rating != rating {
		t.Errorf("entries = %+v, want one entry at %q rated %d", list.Entries, location, rating)
	}
}

// AC-7c: order by title, genre filter (case-insensitive), unknown genre.
func TestCollectionListGenreFilter(t *testing.T) {
	c, _, _ := newCollection(t)
	mustAdd(t, c, 4, "Shelf", 0) // Xavier: Action, Adventure
	mustAdd(t, c, 2, "Shelf", 0) // Beta, The: Comedy, Drama
	mustAdd(t, c, 1, "Shelf", 0) // Alpha: Drama

	all, err := c.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	assertTitles(t, all.Entries, "Alpha", "Beta, The", "Xavier")

	drama, err := c.List(ctx, "drama")
	if err != nil {
		t.Fatal(err)
	}
	assertTitles(t, drama.Entries, "Alpha", "Beta, The")

	_, err = c.List(ctx, "Opera")
	var unknown *UnknownGenreError
	if !errors.As(err, &unknown) || len(unknown.Known) != 5 {
		t.Errorf("List(Opera) = %v, want UnknownGenreError listing 5 known genres", err)
	}
}

// AC-7d: entries whose movie is not in the current IMDb database are kept, listed last, not compared.
func TestCollectionEntriesMissingFromIMDb(t *testing.T) {
	c, collectionPath, _ := newCollection(t)
	mustAdd(t, c, 6, "Attic", 2) // Omega
	mustAdd(t, c, 1, "Shelf", 9) // Alpha
	c.Close()

	otherIMDb := newIMDbFile(t, "imdb-without-6.duckdb", 6)
	reopened, err := OpenCollection(collectionPath, otherIMDb, MustExist)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	list, err := reopened.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	assertTitles(t, list.Entries, "Alpha")
	if len(list.Missing) != 1 || list.Missing[0].Movie.ID != 6 || list.Missing[0].Location != "Attic" {
		t.Errorf("Missing = %+v, want movie 6 at Attic", list.Missing)
	}

	cmp, err := reopened.Compare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Rows) != 1 || cmp.Missing != 1 {
		t.Errorf("Compare = %+v, want 1 row and 1 missing", cmp)
	}

	// Still there after reading: nothing was deleted.
	again, err := reopened.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Missing) != 1 {
		t.Error("an entry missing from the IMDb database was deleted")
	}
}

// AC-7e: differences and mean over rated entries only; nothing rated → no rows.
func TestCollectionCompare(t *testing.T) {
	c, _, _ := newCollection(t)

	empty, err := c.Compare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Rows) != 0 {
		t.Errorf("Compare on empty collection = %+v", empty)
	}

	mustAdd(t, c, 1, "Shelf", 9) // Alpha 8.0 → +1.0
	mustAdd(t, c, 3, "Shelf", 3) // X 5.0 → -2.0
	mustAdd(t, c, 2, "Shelf", 0) // unrated
	cmp, err := c.Compare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Rows) != 2 || cmp.Rows[0].Movie.Title != "Alpha" || !closeTo(cmp.Rows[0].Difference, 1.0) ||
		cmp.Rows[1].Movie.Title != "X" || !closeTo(cmp.Rows[1].Difference, -2.0) {
		t.Errorf("Rows = %+v, want Alpha +1.0 then X -2.0", cmp.Rows)
	}
	if cmp.Unrated != 1 || cmp.Missing != 0 {
		t.Errorf("Unrated = %d, Missing = %d, want 1, 0", cmp.Unrated, cmp.Missing)
	}
	if !closeTo(cmp.MeanDifference, -0.5) {
		t.Errorf("MeanDifference = %v, want -0.5", cmp.MeanDifference)
	}
}

func TestCollectionRemove(t *testing.T) {
	c, _, _ := newCollection(t)
	mustAdd(t, c, 1, "Shelf", 0)

	removed, err := c.Remove(ctx, 1)
	if err != nil || removed.Title != "Alpha" {
		t.Fatalf("Remove(1) = %+v, %v", removed, err)
	}
	_, err = c.Remove(ctx, 1)
	var notIn *NotInCollectionError
	if !errors.As(err, &notIn) || err.Error() != "movie 1 is not in your collection" {
		t.Errorf("second Remove(1) = %v, want NotInCollectionError", err)
	}
}

func TestCollectionCount(t *testing.T) {
	c, _, _ := newCollection(t)
	mustAdd(t, c, 1, "Shelf", 0)
	mustAdd(t, c, 2, "Shelf", 0)
	n, err := c.Count(ctx)
	if err != nil || n != 2 {
		t.Errorf("Count = %d, %v; want 2", n, err)
	}
}

func TestIsLockError(t *testing.T) {
	msg := `IO Error: Could not set lock on file "/x/collection.duckdb": Conflicting lock is held in /usr/bin/movies (PID 7)`
	if !isLockError(errors.New(msg)) {
		t.Error("DuckDB's lock message not recognised")
	}
	if isLockError(errors.New("IO Error: no such file")) {
		t.Error("an unrelated error was taken for a lock")
	}
}

func assertEntries(t *testing.T, got, want []Entry) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Movie != want[i].Movie || got[i].Location != want[i].Location || got[i].Rating != want[i].Rating {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertTitles(t *testing.T, entries []Entry, titles ...string) {
	t.Helper()
	if len(entries) != len(titles) {
		t.Fatalf("got %d entries %+v, want titles %v", len(entries), entries, titles)
	}
	for i, title := range titles {
		if entries[i].Movie.Title != title {
			t.Errorf("entry %d title = %q, want %q", i, entries[i].Movie.Title, title)
		}
	}
}
