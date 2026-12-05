# Intake (Phase 0) — Week 10: Building a Personal Movie Database

Assignment: MSDS 431, Week 10. Due Sunday 2026-12-06 (assumed 11:59 PM ET; to confirm).
Roles: Owner Luis Varela · Builder Claude (Claude Code) · Reviewer Gemini (R1 spec, R2 repository).

## Assignment steps

| ID | Step |
|---|---|
| S1 | Download the four edited IMDb files (movies, genres, actors, roles; 2000 and later) |
| S2 | Define a relational database schema for them |
| S3 | Read the CSVs into Polars DataFrames in Python, with a schema matching S2 |
| S4 | Store the DataFrames as tables in a DuckDB database |
| S5 | Write a Go program that accesses the DuckDB database |
| S6 | Show SQL queries from Go, including a JOIN (e.g. which genres get the highest ranks) |
| S7 | README: describe setting up the database (the brief says "SQLite": see Q1) |
| S8 | README: a personal-collection table (movies owned, location, personal ratings) |
| S9 | README: purpose, user interactions beyond SQL, what a useful Go movie app looks like, advantages over IMDb |
| S10 | README: database enhancements and further application development |
| S11 | (optional) README: data and tables for a personal recommendation system |
| S12 | (optional) Compare Python- and Go-based query performance on DuckDB |
| S13 | (optional) Repeat with SQLite and compare query performance |

## Success criteria

| ID | Criterion (points) |
|---|---|
| C1 | Coding rules, organization, aesthetics — modules, idiomatic Go, naming, comments (20) |
| C2 | Testing and software metrics — unit tests, synthetic data, logs, profiles, memory/CPU (20) |
| C3 | Design and development — clean design meeting all requirements; reusable modules (20) |
| C4 | Documentation — Git/GitHub, README with roles of programs and data, how to test and use (20) |
| C5 | Application — executable build instructions, runs to completion, validates input, clean UX (20) |
| D1 | Cloneable repository URL ending in `.git` in the Canvas comment |
| D2 | README with complete documentation, including how to run and test |
| D3 | README section **GenAI Tools** plus conversation logs |

## Proposed scope cut (deadline mode)
Do S11 (design in the README only) and S12; drop S13. Risk: none graded (S13 is optional).
Status: proposed 2026-12-05, awaiting Luis; if unanswered it is taken and logged in `decisions.md`.

## Task location
«you» = Claude's workspace · «Mac» = official machine (Luis).
Workspace cannot reach the Go module proxy, so anything importing the DuckDB Go driver is built «Mac» first.
