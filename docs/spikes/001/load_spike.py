"""Spike 001 (throwaway): load the four CSVs with Polars into a DuckDB file, then print
row counts and the genre-by-mean-rank join in a fixed text format that the Go spike repeats.

Usage: python load_spike.py CSV_DIR OUTPUT.duckdb
"""
import os
import sys

import duckdb
import polars as pl

SCHEMAS = {
    "movies": {"movie_id": pl.Int64, "name": pl.String, "year": pl.Int16, "rank": pl.Float64},
    "genres": {"movie_id": pl.Int64, "genre": pl.String},
    "actors": {"actor_id": pl.Int64, "first_name": pl.String, "last_name": pl.String, "gender": pl.String},
    "roles": {"actor_id": pl.Int64, "movie_id": pl.Int64, "role": pl.String},
}

GENRE_QUERY = """
SELECT g.genre, count(*) AS movies, avg(m.rank) AS mean_rank
FROM movies m JOIN genres g USING (movie_id)
GROUP BY g.genre ORDER BY mean_rank DESC, g.genre
"""

csv_dir, db_path = sys.argv[1], sys.argv[2]
if os.path.exists(db_path):
    os.remove(db_path)
con = duckdb.connect(db_path)
for table, schema in SCHEMAS.items():
    frame = pl.read_csv(os.path.join(csv_dir, f"aan520_w5a_{table}2000After.csv"), schema=schema)
    con.execute(f"CREATE TABLE {table} AS SELECT * FROM frame")

print("version", con.execute("SELECT version()").fetchone()[0])
for table in SCHEMAS:
    print("rows", table, con.execute(f"SELECT count(*) FROM {table}").fetchone()[0])
for genre, movies, mean_rank in con.execute(GENRE_QUERY).fetchall():
    print(f"genre\t{genre}\t{movies}\t{mean_rank:.6f}")
con.close()
