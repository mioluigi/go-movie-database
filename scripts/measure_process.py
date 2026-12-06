"""Time whole runs of the movies program and record their peak memory (spec NFR-5 process_ms, peak_rss_mb).

Usage: python scripts/measure_process.py RUNS -- PROGRAM [ARGS...]   (one command per call)

Each run starts a fresh process; wall time covers start-up, opening the database, the query, printing and
exit. Peak memory is the child's maximum resident set size from os.wait4 - the same kernel counter that
`/usr/bin/time -l` reports (bytes on macOS, kilobytes on Linux). Output: one TSV line -
runs, median_ms, min_ms, max_ms, peak_rss_mb (largest over the runs), exit code of the last run.
"""
import os
import statistics
import subprocess
import sys
import time

RSS_BYTES_PER_UNIT = 1 if sys.platform == "darwin" else 1024


def run_once(command):
    start = time.perf_counter_ns()
    child = subprocess.Popen(command, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    _pid, status, usage = os.wait4(child.pid, 0)
    elapsed_ms = (time.perf_counter_ns() - start) / 1e6
    child.returncode = os.waitstatus_to_exitcode(status)
    return elapsed_ms, usage.ru_maxrss * RSS_BYTES_PER_UNIT, child.returncode


def main(argv):
    if len(argv) < 4 or argv[2] != "--":
        print("usage: measure_process.py RUNS -- PROGRAM [ARGS...]", file=sys.stderr)
        return 2
    runs, command = int(argv[1]), argv[3:]
    times, peaks, code = [], [], 0
    for _ in range(runs):
        elapsed_ms, peak_bytes, code = run_once(command)
        times.append(elapsed_ms)
        peaks.append(peak_bytes)
    times.sort()
    print(f"{runs}\t{statistics.median(times):.1f}\t{times[0]:.1f}\t{times[-1]:.1f}\t"
          f"{max(peaks) / 1048576:.1f}\t{code}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
