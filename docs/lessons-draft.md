# Close-out — draft lessons and process changes (Week 10), for Luis to confirm

Status: **draft, 2026-12-05**. Combined with the Week 8 and Week 9 backfill in the Project document `SFEDD/lessons-draft-W8-W10.md`. After confirmation these go into the Project's `SFEDD/lessons-learned.md`
(newest week first), together with the Week 8 and Week 9 backfill.

Week 10 — *Building a Personal Movie Database* · Repository `github.com/mioluigi/go-movie-database` ·
Results: fresh-clone acceptance 66/66 on the Mac (`results/acceptance.txt`); Gemini R2 95/100; built and
reviewed between 17:18 and 19:50 ET on 2026-12-05.

| ID | Category | What happened (evidence) | Lesson | Action |
|---|---|---|---|---|
| L-W10-01 | Technical | The workspace could not fetch DuckDB's prebuilt library (served only from `go.duckdb.org`). Python's DuckDB wheel of the **same release** exports the C API, so the driver's `duckdb_use_lib` tag linked to it and every `moviedb` test ran before the Mac. (Spike 001 addendum D; decisions log.) | Before accepting "this can only be tested on the official machine", look for an identical-version artefact already installed. The official machine still gives the official result. | proposed §5.7 |
| L-W10-02 | Hand-off | Riskiest assumption (Go opens the file Python writes) settled in one Mac run: same engine release pinned on both sides, outputs compared with `diff`. (Spike 001 addendum A.) | When two languages share a file format, pin the engine version on both sides and prove it with identical outputs, not a successful open. | proposed §3 phase 1 |
| L-W10-03 | Data | Profiling every row before the spec found genreless movies, empty roles, duplicate actor–movie pairs and a partial 2004; each became a key decision, a NOT NULL, or a disclosure line (FR-5). (Spike 001.) | Let the profile choose the keys and the "what this answer leaves out" lines. | none (L-W7-12 again) |
| L-W10-04 | Data | The movies file was "pure ASCII" in the profile; only running the program showed accents had been **removed** ("Misin" for Misión). (Spike 001 addendum E.) | An encoding oddity in multilingual data is a finding to explain, not a fact to note. | proposed §3 phase 1 (profile asks "why?" for encoding anomalies) |
| L-W10-05 | Testing | An acceptance check for tracked collection files matched `moviedb/collection.go`; an unknown `--genre` on an empty collection was reported as "empty". Both found by the first acceptance run on the built binary. (T11 commit.) | Path checks must be anchored; and error paths need testing in every state (missing file, empty, populated). | none (Principle 6; L-W6-10, L-W7-13 again) |
| L-W10-06 | Process | AC-11 said `moviedb` must not import `os`; the intent was "no flags, no printing, no exit". Found writing T11; the spec was amended first. (Decisions log.) | Write the property, not a proxy for it. | none (L-W6-13 again) |
| L-W10-07 | AI review | Both Gemini exports (R1, R2 PDFs) lost the receipt list and the verdict, although the R2 prompt asked to keep them. (Reviews 001 and 002.) | Ask for the receipt list as its own first answer and check it before sending the review request; prefer plain-text export. | proposed §5.4 |
| L-W10-08 | AI review | R2 found four real defects, each reproduced before fixing (`-0.0`, unset `HOME`, `?` in a path, CSV without a final newline), and made two inaccurate statements (P2 bounds, search order). (Review 002.) | The second review pays for itself; test every claim — both kinds were there. | none (L-W5-01 again) |
| L-W10-09 | Process | Results were tied to a commit, but nothing proved they described the current code; acceptance now fails if measured paths changed since the measured commit. (R2-03; `scripts/acceptance.sh`.) | A results file must prove it describes the code being submitted: `git diff --quiet MEASURED HEAD -- <measured paths>`. Week 8 already had this check; it was not carried forward because Week 8's lessons and assets were never confirmed. | proposed §5.3; close-out confirmation |
| L-W10-10 | Process | README numbers beyond the measurement tables — data counts and the JOIN answer — were also generated (manifest; saved program output). (`scripts/readme_tables.py`.) | Generate every figure the README quotes, including counts and example output. | none (Principle 4; L-W6-08 extended) |
| L-W10-11 | Hand-off | The owner once pasted the command instead of its output; checking GitHub showed nothing had been pushed. | The repository is the source of truth for hand-off status; check it before guessing. | none |

## Proposed process changes (SFEDD v2.2), from the lessons above

| # | Change | Where | From |
|---|---|---|---|
| P1 | When a dependency cannot be fetched in the builder's workspace, look for an identical-version artefact (a wheel, a system library) before routing all its tests to the official machine | §5.7 | L-W10-01 |
| P2 | Shared file formats: pin the engine release on both sides; the spike proves compatibility by identical outputs | §3 phase 1 | L-W10-02 |
| P3 | Data profile explains encoding anomalies (stripped, transliterated, mixed) | §3 phase 1 | L-W10-04 |
| P4 | Reviewer receipt check as a separate first exchange; the review request goes only after the receipt matches | §5.4, §7 | L-W10-07 |
| P5 | Acceptance proves results describe the submitted code (measured commit + no change in measured paths) | §5.3 | L-W10-09 |
