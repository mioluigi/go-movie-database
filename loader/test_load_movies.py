"""Tests for load_movies.py (spec FR-1-FR-3, FR-1a; AC-1, AC-2, AC-15).

Run from the repository root:  .venv/bin/python -m unittest discover -s loader -v
Synthetic CSVs copy the real data's shape (spike 001): quoted titles, a movie without genre, an empty
role, an actor with two roles in one movie, UTF-8 names.
"""
import hashlib
import os
import shutil
import tempfile
import unittest
from pathlib import Path

import duckdb

import load_movies

REPO_DATA = Path(__file__).resolve().parent.parent / "data"

GOOD_CSVS = {
    "aan520_w5a_movies2000After.csv": (
        "movie_id,name,year,rank\n"
        "1,'15',2002,6.8\n"
        "2,\"Matrix Reloaded, The\",2003,7.1\n"
        "3,X,2002,5.0\n"
    ),
    "aan520_w5a_genres2000After.csv": "movie_id,genre\n1,Drama\n2,Action\n2,Sci-Fi\n",
    "aan520_w5a_actors2000After.csv": (
        "actor_id,first_name,last_name,gender\n10,José,'El Morito',M\n11,Ann,Lee,F\n"
    ),
    "aan520_w5a_roles2000After.csv": (
        "actor_id,movie_id,role\n10,1,Gitano 1\n11,2,\n10,2,Bobby\n10,2,Tony\n"
    ),
}
GOOD_COUNTS = {"movies": 3, "genres": 3, "actors": 2, "roles": 4}


def write_dataset(folder: Path, csvs: dict, manifest_rows: dict | None = None) -> None:
    """Write CSVs and a manifest that matches them (unless manifest_rows overrides a row count)."""
    folder.mkdir(parents=True, exist_ok=True)
    lines = ["# synthetic test data", "file\tbytes\tsha256\trows\theader\tcaptured_at"]
    for name, text in csvs.items():
        data = text.encode("utf-8")
        (folder / name).write_bytes(data)
        rows = text.count("\n") - 1
        if manifest_rows and name in manifest_rows:
            rows = manifest_rows[name]
        header = text.split("\n", 1)[0]
        lines.append(f"{name}\t{len(data)}\t{hashlib.sha256(data).hexdigest()}\t{rows}\t{header}\t2026-12-05")
    (folder / "MANIFEST.tsv").write_text("\n".join(lines) + "\n", encoding="utf-8")


class LoaderTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.data = self.tmp / "data"
        self.output = self.data / "movies.duckdb"

    def tearDown(self):
        shutil.rmtree(self.tmp)

    def load(self):
        load_movies.load(self.data, self.output)

    def assert_failed_cleanly(self, expected_text: str, previous: bytes | None = None):
        """The load raises LoadError naming the problem, leaves no temp file, and keeps any old database."""
        with self.assertRaises(load_movies.LoadError) as caught:
            self.load()
        self.assertIn(expected_text, str(caught.exception))
        leftovers = [p.name for p in self.data.iterdir() if ".tmp-" in p.name]
        self.assertEqual(leftovers, [], "temporary file left behind")
        if previous is None:
            self.assertFalse(self.output.exists(), "a database was created by a failed load")
        else:
            self.assertEqual(self.output.read_bytes(), previous, "previous database was changed")

    def with_previous_database(self) -> bytes:
        """Load the good dataset once and return the database bytes, to check a later failure keeps them."""
        write_dataset(self.data, GOOD_CSVS)
        self.load()
        return self.output.read_bytes()

    # --- AC-1: a good load ---------------------------------------------------------------------------
    def test_good_load_has_manifest_counts_and_keeps_values(self):
        write_dataset(self.data, GOOD_CSVS)
        self.load()
        con = duckdb.connect(str(self.output), read_only=True)
        try:
            for table, count in GOOD_COUNTS.items():
                self.assertEqual(con.execute(f"SELECT count(*) FROM {table}").fetchone()[0], count, table)
            self.assertEqual(con.execute("SELECT name FROM movies WHERE movie_id = 1").fetchone()[0], "'15'")
            self.assertEqual(con.execute("SELECT name FROM movies WHERE movie_id = 2").fetchone()[0],
                             "Matrix Reloaded, The")
            self.assertEqual(con.execute("SELECT first_name FROM actors WHERE actor_id = 10").fetchone()[0], "José")
            self.assertEqual(con.execute("SELECT count(*) FROM roles WHERE role IS NULL").fetchone()[0], 1)
            year_type = con.execute(
                "SELECT data_type FROM information_schema.columns WHERE table_name='movies' AND column_name='year'"
            ).fetchone()[0]
            self.assertEqual(year_type, "SMALLINT")
        finally:
            con.close()

    def test_stale_temporary_file_is_removed(self):
        write_dataset(self.data, GOOD_CSVS)
        stale = self.data / ".movies.duckdb.tmp-999"
        stale.write_bytes(b"left over from an interrupted load")
        self.load()
        self.assertFalse(stale.exists())

    # --- AC-2: refused inputs; previous database untouched --------------------------------------------
    def test_wrong_header_is_refused(self):
        previous = self.with_previous_database()
        bad = dict(GOOD_CSVS)
        bad["aan520_w5a_genres2000After.csv"] = "movie_id,category\n1,Drama\n"
        write_dataset(self.data, bad)
        self.assert_failed_cleanly("header", previous)

    def test_orphan_genre_is_refused(self):
        previous = self.with_previous_database()
        bad = dict(GOOD_CSVS)
        bad["aan520_w5a_genres2000After.csv"] = "movie_id,genre\n1,Drama\n99,Horror\n"
        write_dataset(self.data, bad)
        self.assert_failed_cleanly("genres", previous)

    def test_duplicate_movie_id_is_refused(self):
        bad = dict(GOOD_CSVS)
        bad["aan520_w5a_movies2000After.csv"] = GOOD_CSVS["aan520_w5a_movies2000After.csv"] + "3,Y,2000,4.0\n"
        write_dataset(self.data, bad)
        self.assert_failed_cleanly("movies")

    def test_null_in_not_null_column_is_refused(self):
        bad = dict(GOOD_CSVS)
        bad["aan520_w5a_actors2000After.csv"] = "actor_id,first_name,last_name,gender\n10,,Morito,M\n11,Ann,Lee,F\n"
        write_dataset(self.data, bad)
        self.assert_failed_cleanly("actors")

    # --- AC-15 / FR-1a, FR-3: manifest enforcement ----------------------------------------------------
    def test_changed_byte_is_refused_before_reading(self):
        previous = self.with_previous_database()
        movies = self.data / "aan520_w5a_movies2000After.csv"
        data = bytearray(movies.read_bytes())
        data[-2] = ord("9")  # same size, different hash
        movies.write_bytes(bytes(data))
        self.assert_failed_cleanly("SHA-256", previous)

    def test_missing_csv_is_refused(self):
        write_dataset(self.data, GOOD_CSVS)
        (self.data / "aan520_w5a_roles2000After.csv").unlink()
        self.assert_failed_cleanly("aan520_w5a_roles2000After.csv")

    def test_row_count_mismatch_is_refused(self):
        write_dataset(self.data, GOOD_CSVS, manifest_rows={"aan520_w5a_roles2000After.csv": 5})
        self.assert_failed_cleanly("roles")

    # --- AC-1 on the real data ------------------------------------------------------------------------
    @unittest.skipUnless((REPO_DATA / "MANIFEST.tsv").exists(), "repository data not present")
    def test_real_data_loads_with_manifest_counts(self):
        output = self.tmp / "real.duckdb"
        load_movies.load(REPO_DATA, output)
        con = duckdb.connect(str(output), read_only=True)
        try:
            counts = {t: con.execute(f"SELECT count(*) FROM {t}").fetchone()[0] for t in GOOD_COUNTS}
        finally:
            con.close()
        self.assertEqual(counts, {"movies": 11502, "genres": 18548, "actors": 130002, "roles": 203027})


class CommandLineTest(unittest.TestCase):
    def test_main_returns_1_with_message_on_failure(self):
        missing = Path(tempfile.mkdtemp()) / "nowhere"
        try:
            self.assertEqual(load_movies.main(["--data-dir", str(missing)]), 1)
        finally:
            shutil.rmtree(missing.parent)


if __name__ == "__main__":
    unittest.main()
