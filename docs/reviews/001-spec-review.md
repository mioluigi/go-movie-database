# R1 — Spec review triage (2026-12-05)

Reviewer: Gemini (Ultra plan), reviewing `docs/reviews/r1-bundle.txt` (spec v1, commit 178cfe6).
Source: Gemini's findings exported as PDF by Luis ("R1 Findings  go-movie-database", 4 pages).

**Receipt check (L-W7-14).** The exported findings do not include the Step 0 receipt list or an overall
verdict. Evidence that the reviewer read the bundle: its findings quote lines from the spec, the
constitution, the intake and spike 001 (all four quoted accurately). Not quoted: `decisions.md`,
`requirements.txt`. Recorded as a gap in the review record, not a reason to repeat it.

| # | Sev. | Finding (short) | Decision | Reason / test | Spec v2 change |
|---|---|---|---|---|---|
| R1-01 | high | No requirement or AC binds loading/measuring to the manifest hashes | **Accept** | Art. 9 said it; the spec did not carry it into FR/AC. | FR-1a, FR-13, AC-15 |
| R1-02 | high | Output and update rules of search, cast and collection commands underspecified; Art. 3 disclosures not tested | **Accept** | E.g. `add` without `--rating` on an existing entry was undefined. | FR-6–FR-11 contracts; AC-6a–AC-7e |
| R1-03 | high | Metrics (time, allocations, memory) lack definitions, units and boundaries | **Adjust** | Accept definitions and boundaries. No pass/fail threshold for the Python–Go comparison: it is a measurement, not a target; the only target stays NFR-8 (< 1 s). | NFR-5 metric table; AC-12 |
| R1-04 | med | Nullability unstated; genre list source; 2-character search minimum may block real titles | **Accept** (tested) | Profile: no nulls except `role` → NOT NULL declared. Test: the data has 1-character titles (A, G, H, K, O, S, W, X, Y; 32 titles of ≤ 2 characters), so the minimum would block real searches; "a" alone matches 7,898 titles → minimum 1, exact matches listed first. Genres read from the database, not hard-coded. | §6.1; FR-6; §8.1 genre and TEXT rows |
| R1-05 | med | Collection directory creation, ATTACH failure, collection rows missing from the IMDb file | **Accept** | All three were undefined. | §6.2 rules; FR-9/FR-10; §8.2 rows; AC-7d |
| R1-06 | med | No AC for Art. 2, 8, 11 and D1–D3 | **Adjust** | Accept AC for Art. 2 (tables regenerate with no diff), Art. 8 (no database or collection file tracked) and Art. 11/D3 (README heading and dialog index). Reject an automated AC for D1: the `.git` URL is entered in Canvas by Luis; it goes on the Phase 10 owner checklist. | AC-17, AC-18, AC-19; plan Phase 10 |
| R1-07 | med | "Critical tests" and the mutation standard undefined | **Accept** | | AC-14 defines the list and the pass rule |
| R1-08 | low | Boundary between exit 1 and exit 2; messages for schema/version mismatch | **Accept** | | NFR-4 rule; §8.2 messages |

Views on Q1–Q8: the reviewer agreed with all eight recommendations; they stand as recommendations
until Luis answers them at Phase 4.
