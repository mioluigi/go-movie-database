"""Load the four IMDb CSV files into a DuckDB database with Polars (spec FR-1-FR-3, FR-1a; steps S3, S4).

Usage (from the repository root):
    .venv/bin/python loader/load_movies.py [--data-dir data] [--output data/movies.duckdb]

Order of work, so that a failure never leaves a broken or half-written database:
  1. remove temporary files left by an interrupted earlier load;
  2. check every CSV's size and SHA-256 against data/MANIFEST.tsv, and its header against the schema;
  3. read each CSV into a Polars DataFrame with an explicit schema;
  4. create the tables, with primary keys, foreign keys and NOT NULL, in a temporary database file and
     insert the frames (DuckDB rejects duplicates, orphans and missing values);
  5. compare row counts with the manifest;
  6. only then rename the temporary file over the output.
Exit codes: 0 success, 1 load failed (message on stderr), 2 usage error.
"""
import argparse
import hashlib
import os
import sys
from pathlib import Path

import duckdb
import polars as pl

# Table name -> (CSV file name, Polars schema). The schema's column order is the expected CSV header.
TABLES = {
    "movies": ("aan520_w5a_movies2000After.csv",
               {"movie_id": pl.Int64, "name": pl.String, "year": pl.Int16, "rank": pl.Float64}),
    "genres": ("aan520_w5a_genres2000After.csv",
               {"movie_id": pl.Int64, "genre": pl.String}),
    "actors": ("aan520_w5a_actors2000After.csv",
               {"actor_id": pl.Int64, "first_name": pl.String, "last_name": pl.String, "gender": pl.String}),
    "roles": ("aan520_w5a_roles2000After.csv",
              {"actor_id": pl.Int64, "movie_id": pl.Int64, "role": pl.String}),
}

# Relational schema (spec §6.1). Tables are created in this order so foreign keys can refer back.
SCHEMA_SQL = """
CREATE TABLE movies (
    movie_id BIGINT PRIMARY KEY,
    name     VARCHAR  NOT NULL,
    year     SMALLINT NOT NULL,
    rank     DOUBLE   NOT NULL
);
CREATE TABLE genres (
    movie_id BIGINT  NOT NULL REFERENCES movies (movie_id),
    genre    VARCHAR NOT NULL,
    PRIMARY KEY (movie_id, genre)
);
CREATE TABLE actors (
    actor_id   BIGINT PRIMARY KEY,
    first_name VARCHAR NOT NULL,
    last_name  VARCHAR NOT NULL,
    gender     VARCHAR NOT NULL
);
-- No primary key: a role may be empty, and one actor can hold several roles in one movie (spike 001).
CREATE TABLE roles (
    actor_id BIGINT NOT NULL REFERENCES actors (actor_id),
    movie_id BIGINT NOT NULL REFERENCES movies (movie_id),
    role     VARCHAR
);
"""

TEMP_PREFIX = ".movies.duckdb.tmp-"


class LoadError(Exception):
    """A problem with the input data or the load; the message names the file or table concerned."""


def read_manifest(data_dir: Path) -> dict:
    """Return {file name: {"bytes", "sha256", "rows", "header"}} from data_dir/MANIFEST.tsv."""
    manifest_path = data_dir / "MANIFEST.tsv"
    if not manifest_path.is_file():
        raise LoadError(f"{manifest_path} not found")
    entries = {}
    for line in manifest_path.read_text(encoding="utf-8").splitlines():
        if not line or line.startswith("#") or line.startswith("file\t"):
            continue
        name, size, sha256, rows, header, _captured = line.split("\t")
        entries[name] = {"bytes": int(size), "sha256": sha256, "rows": int(rows), "header": header}
    return entries


def verify_file(path: Path, expected: dict, schema: dict) -> None:
    """Check size and SHA-256 against the manifest, and the header against the schema (FR-1, FR-1a)."""
    if not path.is_file():
        raise LoadError(f"{path.name} is missing from {path.parent}")
    content = path.read_bytes()
    if len(content) != expected["bytes"]:
        raise LoadError(f"{path.name} has {len(content)} bytes; the manifest says {expected['bytes']}")
    actual_sha = hashlib.sha256(content).hexdigest()
    if actual_sha != expected["sha256"]:
        raise LoadError(f"{path.name} SHA-256 is {actual_sha}; the manifest says {expected['sha256']}")
    header = content.split(b"\n", 1)[0].decode("utf-8").rstrip("\r")
    expected_header = ",".join(schema)
    if header != expected_header:
        raise LoadError(f"{path.name} header is \"{header}\"; expected \"{expected_header}\"")


def remove_stale_temp_files(output: Path) -> None:
    for stale in output.parent.glob(TEMP_PREFIX + "*"):
        stale.unlink()


def build_database(data_dir: Path, temp_path: Path, manifest: dict) -> None:
    """Create the tables in temp_path and insert every CSV; raise LoadError on any rejected row."""
    con = duckdb.connect(str(temp_path))
    try:
        con.execute(SCHEMA_SQL)
        for table, (file_name, schema) in TABLES.items():
            try:
                frame = pl.read_csv(data_dir / file_name, schema=schema)  # header already checked
            except pl.exceptions.PolarsError as err:
                raise LoadError(f"{file_name} could not be read with the {table} schema: {err}") from err
            try:
                con.execute(f"INSERT INTO {table} SELECT * FROM frame")
            except duckdb.Error as err:
                raise LoadError(f"{table} ({file_name}) rejected by the database: {err}") from err
            loaded = con.execute(f"SELECT count(*) FROM {table}").fetchone()[0]
            expected_rows = manifest[file_name]["rows"]
            if loaded != expected_rows:
                raise LoadError(f"{table} has {loaded} rows after loading; the manifest says {expected_rows}")
    finally:
        con.close()


def load(data_dir: Path, output: Path) -> dict:
    """Load the CSVs in data_dir into output; return {table: row count}. Raises LoadError."""
    data_dir, output = Path(data_dir), Path(output)
    if not data_dir.is_dir():
        raise LoadError(f"data folder {data_dir} not found")
    output.parent.mkdir(parents=True, exist_ok=True)
    remove_stale_temp_files(output)

    manifest = read_manifest(data_dir)
    for table, (file_name, schema) in TABLES.items():
        if file_name not in manifest:
            raise LoadError(f"{file_name} ({table}) is not listed in MANIFEST.tsv")
        verify_file(data_dir / file_name, manifest[file_name], schema)

    temp_path = output.parent / f"{TEMP_PREFIX}{os.getpid()}"
    try:
        build_database(data_dir, temp_path, manifest)
        os.replace(temp_path, output)  # atomic on the same file system: old database kept until now
    finally:
        if temp_path.exists():
            temp_path.unlink()
    return {table: manifest[file_name]["rows"] for table, (file_name, _schema) in TABLES.items()}


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Load the IMDb CSV files into a DuckDB database.")
    parser.add_argument("--data-dir", default="data", help="folder with the CSVs and MANIFEST.tsv (default: data)")
    parser.add_argument("--output", default=None, help="database file (default: DATA_DIR/movies.duckdb)")
    args = parser.parse_args(argv)
    data_dir = Path(args.data_dir)
    output = Path(args.output) if args.output else data_dir / "movies.duckdb"
    try:
        counts = load(data_dir, output)
    except LoadError as err:
        print(f"load_movies: {err}", file=sys.stderr)
        print("load_movies: nothing was changed; any previous database is untouched", file=sys.stderr)
        return 1
    summary = ", ".join(f"{table} {count:,}" for table, count in counts.items())
    print(f"load_movies: wrote {output} ({summary}) with DuckDB {duckdb.__version__}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
