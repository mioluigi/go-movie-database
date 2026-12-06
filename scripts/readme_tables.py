"""Generate the README's measurement section from results/ (constitution Art. 2; spec AC-17).

Usage: python scripts/readme_tables.py [--check]
Replaces the text between each <!-- BEGIN GENERATED: NAME --> and <!-- END GENERATED --> pair in README.md
(NAME = data, answers, measurements).
With --check, changes nothing: exit 0 and print "up to date" if the README already matches, else exit 1
and show the difference. Standard library only.
"""
import difflib
import os
import re
import statistics
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
# Overridable for the script's own tests (scripts/test-scripts.sh).
README = Path(os.environ.get("MOVIES_README", ROOT / "README.md"))
RESULTS = Path(os.environ.get("MOVIES_RESULTS", ROOT / "results"))
DATA = Path(os.environ.get("MOVIES_DATA", ROOT / "data"))
END = "<!-- END GENERATED -->"
NFR8_LIMIT_MS = 1000  # spec NFR-8
P3_LIMIT_MS = 200     # plan §3, prediction P3


def read_tsv(name):
    """Return (provenance dict, list of row dicts) from a results TSV with '# key<TAB>value' lines."""
    provenance, rows, columns = {}, [], None
    for line in (RESULTS / name).read_text(encoding="utf-8").splitlines():
        if line.startswith("# "):
            key, _, value = line[2:].partition("\t")
            provenance[key] = value
        elif columns is None:
            columns = line.split("\t")
        elif line:
            rows.append(dict(zip(columns, line.split("\t"))))
    return provenance, rows


def go_bench_rows():
    """Parse `go test -bench -benchmem` output into (name, ns/op, B/op, allocs/op)."""
    pattern = re.compile(r"^Benchmark(\w+)-\d+\s+\d+\s+([\d.]+) ns/op\s+([\d.]+) B/op\s+([\d.]+) allocs/op")
    rows = []
    for line in (RESULTS / "go_bench.txt").read_text(encoding="utf-8").splitlines():
        match = pattern.match(line)
        if match:
            rows.append(match.groups())
    return rows


def generate_data():
    """The data table, from data/MANIFEST.tsv (rows per file)."""
    out = ["| Table | Rows | Source file | Bytes | SHA-256 (first 12) |", "|---|---:|---|---:|---|"]
    for line in (DATA / "MANIFEST.tsv").read_text(encoding="utf-8").splitlines():
        fields = line.split("\t")
        if line.startswith("#") or fields[0] == "file" or len(fields) < 5:
            continue
        table = fields[0].removeprefix("aan520_w5a_").removesuffix("2000After.csv")
        out.append(f"| {table} | {int(fields[3]):,} | `{fields[0]}` | {int(fields[1]):,} | `{fields[2][:12]}` |")
    return "\n".join(out)


def generate_answers():
    """The output of `movies top-genres` saved by measure.sh."""
    text = (RESULTS / "top_genres.txt").read_text(encoding="utf-8").rstrip("\n")
    return "```text\n$ movies top-genres\n" + text + "\n```"


def generate_measurements():
    provenance, query_rows = read_tsv("query_ms.tsv")
    _, process_rows = read_tsv("process.tsv")
    _, load_rows = read_tsv("load.tsv")

    by_query = {}
    for row in query_rows:
        by_query.setdefault(row["query"], {})[row["language"]] = row
    ratios = []
    out = [
        f"Measured on commit `{provenance['commit']}`, {provenance['measured']}: {provenance['os']}, "
        f"{provenance['cpu']}; {provenance['go']}; {provenance['python']}.",
        "",
        "**Query time** (one open read-only connection; 3 warm-ups, then 30 runs; time to read every row):",
        "",
        "| Query | Rows | Python median ms | Go median ms | Go ÷ Python |",
        "|---|---:|---:|---:|---:|",
    ]
    for query, langs in by_query.items():
        py, go = float(langs["python"]["median_ms"]), float(langs["go"]["median_ms"])
        ratios.append(go / py)
        out.append(f"| {query} | {langs['go']['rows']} | {py:.2f} | {go:.2f} | {go / py:.2f} |")

    out += [
        "",
        "**Whole program** (`bin/movies`, 10 runs each: start-up, open, query, print, exit):",
        "",
        "| Command | Median ms | Max ms | Peak memory MB | Within 1 s (NFR-8) |",
        "|---|---:|---:|---:|---|",
    ]
    slowest = 0.0
    for row in process_rows:
        median_ms = float(row["median_ms"])
        slowest = max(slowest, float(row["max_ms"]))
        ok = "yes" if float(row["max_ms"]) < NFR8_LIMIT_MS and row["exit"] == "0" else "**no**"
        out.append(f"| `movies {row['command']}` | {median_ms:.1f} | {float(row['max_ms']):.1f} | "
                   f"{float(row['peak_rss_mb']):.1f} | {ok} |")

    load_median = statistics.median(float(r["load_s"]) for r in load_rows)
    out += ["", f"**Python loader** (CSV → Polars → DuckDB, 3 runs): median {load_median:.2f} s.", ""]

    bench = go_bench_rows()
    if bench:
        out += ["**Go benchmarks** of `moviedb` on the real database (Go heap only):", "",
                "| Function | µs/op | B/op | allocs/op |", "|---|---:|---:|---:|"]
        for name, ns, bytes_op, allocs in bench:
            out.append(f"| {name} | {float(ns) / 1000:.1f} | {int(float(bytes_op)):,} | {int(float(allocs)):,} |")
        out.append("")

    medians = [float(r["median_ms"]) for r in process_rows]
    p2 = all(0.5 <= r <= 2.0 for r in ratios)
    p3 = max(medians) < P3_LIMIT_MS
    out += [
        "**Headline.** "
        f"Go ÷ Python query time ranges from {min(ratios):.2f} to {max(ratios):.2f} across the three queries "
        f"(prediction P2, within ×2: {'held' if p2 else 'failed'}). "
        f"Every `movies` command finishes in {max(medians):.0f} ms or less at the median "
        f"(prediction P3, under {P3_LIMIT_MS} ms: {'held' if p3 else 'failed'}); the slowest single run took "
        f"{slowest:.0f} ms (NFR-8 limit {NFR8_LIMIT_MS} ms).",
    ]
    return "\n".join(out)


SECTIONS = {"data": generate_data, "answers": generate_answers, "measurements": generate_measurements}


def regenerate(text):
    """Return text with every generated section replaced; raises ValueError for missing markers."""
    for name, generator in SECTIONS.items():
        begin = f"<!-- BEGIN GENERATED: {name} -->"
        if begin not in text:
            raise ValueError(f"README.md lacks the {begin} marker")
        head, rest = text.split(begin, 1)
        if END not in rest:
            raise ValueError(f"README.md lacks {END} after {begin}")
        _, tail = rest.split(END, 1)
        text = f"{head}{begin}\n{generator()}\n{END}{tail}"
    return text


def main(argv):
    check = "--check" in argv[1:]
    text = README.read_text(encoding="utf-8")
    try:
        updated = regenerate(text)
    except ValueError as err:
        print(f"readme-tables: {err}", file=sys.stderr)
        return 1
    except FileNotFoundError as err:
        print(f"readme-tables: missing file: {err.filename}; run scripts/measure.sh on the Mac", file=sys.stderr)
        return 1
    if check:
        if updated == text:
            print("readme-tables: up to date")
            return 0
        sys.stdout.writelines(difflib.unified_diff(text.splitlines(True), updated.splitlines(True),
                                                   "README.md", "README.md (regenerated)"))
        print("readme-tables: README.md is out of date; run scripts/readme-tables.sh", file=sys.stderr)
        return 1
    README.write_text(updated, encoding="utf-8")
    print("readme-tables: README.md updated")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
