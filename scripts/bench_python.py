"""Time the benchmark queries from Python (spec NFR-5 query_ms; S12). Mirror of bench/goquery.

Usage: python scripts/bench_python.py DATABASE QUERIES.tsv [WARMUPS RUNS]

For each query: WARMUPS untimed runs, then RUNS timed runs on one open read-only connection. A run is the
time from issuing the query to reading the last row into Python values (fetchall). Output: one TSV line per
query - language, query, runs, median_ms, min_ms, max_ms, rows.
"""
import statistics
import sys
import time

import duckdb


def read_queries(path):
    queries = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.rstrip("\n")
            if not line or line.startswith("#"):
                continue
            name, sql = line.split("\t", 1)
            queries.append((name, sql))
    return queries


def main(argv):
    if len(argv) not in (3, 5):
        print("usage: bench_python.py DATABASE QUERIES.tsv [WARMUPS RUNS]", file=sys.stderr)
        return 2
    warmups, runs = (int(argv[3]), int(argv[4])) if len(argv) == 5 else (3, 30)
    con = duckdb.connect(argv[1], read_only=True)
    try:
        for name, sql in read_queries(argv[2]):
            rows = 0
            for _ in range(warmups):
                rows = len(con.execute(sql).fetchall())
            durations = []
            for _ in range(runs):
                start = time.perf_counter_ns()
                con.execute(sql).fetchall()
                durations.append((time.perf_counter_ns() - start) / 1e6)
            durations.sort()
            print(f"python\t{name}\t{runs}\t{statistics.median(durations):.3f}\t"
                  f"{durations[0]:.3f}\t{durations[-1]:.3f}\t{rows}")
    finally:
        con.close()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
