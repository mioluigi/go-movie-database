# Constitution — go-movie-database

Non-negotiable rules for this repository. Each rule names the success criterion it protects
(S = assignment step, C = rubric criterion, D = deliverable; see `docs/intake.md`).
A rule changes only through a dated entry in `docs/decisions.md`.

| Art. | Rule | Protects |
|---|---|---|
| 1 | **Spec before code.** `specs/001-movie-database/spec.md` says what and why; `plan.md` says how. When code shows the spec is wrong, the spec is fixed first. | all |
| 2 | **Every number is generated.** Tables and headline figures in the README come from scripts reading files in `results/`; nothing numeric is typed by hand. | C2, C4, S12 |
| 3 | **No silent data loss.** The four source CSVs are loaded unchanged. Row counts in DuckDB must equal the counts in `data/MANIFEST.tsv`. A query that drops rows (such as an inner join that leaves out movies without a genre) says so in its output or in the README. | S3, S4, S6, C3 |
| 4 | **Reuse is a requirement.** The Go query code lives in a package with no knowledge of the command-line interface, and is tested on its own. | C3 |
| 5 | **Users get explanations, not stack traces.** Every user input is validated. Invalid input gets a plain-language message on stderr and a documented exit code (0 = success, 1 = runtime failure, 2 = usage error), tested on the built binary. | C5 |
| 6 | **Tests first, offline, honest.** A failing test comes before the code. Tests use small synthetic DuckDB files derived from the real data's shape, never the network. Critical tests are mutation-checked. | C2 |
| 7 | **One DuckDB version on both sides.** Python and Go use the same pinned DuckDB release, so a file written by Python can be opened by Go. The Go program reports the DuckDB version it runs. | S4, S5 |
| 8 | **No personal data or secrets in the repository.** Any example of a personal movie collection uses invented data. Luis's real collection, if used, stays outside the public repository. | S8, D |
| 9 | **Provenance for third-party data.** Each source CSV is recorded with its origin, size, SHA-256 and download time, and checked by `scripts/check-inputs.sh` before commit and before every measurement and acceptance run. The IMDb-derived data is used for coursework only. | S1, C4 |
| 10 | **The Mac is the official machine.** `go.mod`/`go.sum` are generated there; measurements and acceptance run there on a clean, up-to-date clone. | C2, C5 |
| 11 | **Honest disclosure.** The README's *GenAI Tools* section names each tool, its role and its plan (Claude Pro; Gemini Ultra), and links the exported conversations in `docs/ai-dialogs/`. | D3 |
