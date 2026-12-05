# Spike 001 — The real data, and Python ↔ Go DuckDB compatibility

Started 2026-12-05. Throwaway evidence; findings feed the spec.

## Environment probe (Claude's workspace, 2026-12-05)
- Go 1.24.7 linux/amd64, gcc present; Python 3.13; Polars 2.2.0; DuckDB (Python) 2.0.1; pyarrow installed.
- GitHub over git: reachable (clone, push). **Go module proxy (`proxy.golang.org`): blocked.**
  Consequence: code importing the DuckDB Go driver is first compiled and tested on the Mac.
- Northwestern archive and Canvas: blocked. The CSVs reached the workspace as chat attachments (used here
  for profiling only); the committed copies must match the hashes of Luis's downloads.

## Riskiest assumption: Go can open the file Python writes
- Latest DuckDB Go driver: `github.com/duckdb/duckdb-go/v2 v2.20001.0` (go.mod requires
  `duckdb-go-bindings v0.20001.0`, i.e. DuckDB 2.0.1; tag scheme v2.MMmmpp). Found from the GitHub repo.
- Python DuckDB in the workspace: 2.0.1 (`select version()` → `v2.0.1`).
- **Prediction P1:** a file written by Python DuckDB 2.0.x opens in the Go driver v2.20001.0 and returns
  identical query results. *Assumes* the Mac's Python DuckDB is also 2.0.x (not yet known). If the Mac has a
  newer Python DuckDB than the driver, the file may not open. **Status: to test on the Mac.**

## The data (all rows profiled with Polars; SHA-256 of the workspace copies)

| File | Rows | Columns | SHA-256 (first 12) |
|---|---:|---|---|
| movies | 11,502 | movie_id, name, year, rank | 565a45116141 |
| genres | 18,548 | movie_id, genre | c93e17bf2d26 |
| actors | 130,002 | actor_id, first_name, last_name, gender | 32da98d1062a |
| roles | 203,027 | actor_id, movie_id, role | cb29236683c2 |

Findings that become requirements or documented limits:
1. `movie_id` and `actor_id` are unique; no foreign-key orphans in genres or roles; every actor has a role.
2. Years run 2000–2004 only (2004 has 1,138 movies, under half the other years: a partial year).
3. `rank` is present for every movie, range 1.0–9.9.
4. **1,279 movies (11 %) have no genre.** An inner join on genres silently leaves them out (constitution Art. 3).
5. 19 genres; Short (2,055) and Documentary (1,047) are large and rank highest, which a "best genre"
   answer should mention. Spike query (inner join, mean rank): Documentary 6.98 … Horror 5.25.
6. **`role` is empty in 17,386 roles (8.6 %)** → nullable column. 6 actor–movie pairs carry 2–3 roles each,
   so (actor_id, movie_id) is not a key. Role text is cut at 29 characters in the source
   ("The Tonight Show with Jay Len").
7. 539 titles and 10 last names carry literal single quotes from IMDb (`'15'`, `'El Cigala'`); titles hold
   commas and IMDb's "Title, The" ordering. Kept as is; matters for search.
8. Actors file is UTF-8 with accents (José); movies and genres are ASCII.

Load in the workspace (Polars → DuckDB, 4 tables): 3.2 s, database file 5.0 MB.
