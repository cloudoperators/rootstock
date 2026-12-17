#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0
"""Evaluate the text output of the pinned benchstat and preserve its full table."""

import argparse
import re
from pathlib import Path


def regressions(text, limits):
    metric = None
    found = []
    for line in text.splitlines():
        for unit in limits:
            if re.search(r"│\s*" + re.escape(unit) + r"\s*│", line):
                metric = unit
        # Significant deltas have a percentage, or '?' for a zero baseline.
        match = re.search(r"\s([+-]\d+(?:\.\d+)?%|\?)\s+\(p=([\d.]+)\s+n=(\d+)", line)
        if match and metric:
            p, count = float(match[2]), int(match[3])
            if match[1] == "?":
                # benchstat cannot express a percentage increase from a zero baseline.
                medians = re.findall(r"(\S+)\s+±", line)
                if len(medians) != 2 or not re.match(r"[1-9]|0\.[0-9]*[1-9]", medians[1]):
                    continue
                delta = float("inf")
            else:
                delta = float(match[1].rstrip("%"))
            if count >= 6 and p < 0.05 and delta > limits[metric]:
                found.append((line.split()[0], metric, delta))
    return found


def render(text, found, limits, blocking):
    status = "Regressions detected" if found else "No significant regressions above thresholds"
    lines = ["## Performance comparison", "", status + ".", "",
             "Mode: **blocking**." if blocking else "Mode: **report-only** (regressions do not fail the stage).",
             "", "Thresholds: " + ", ".join(f"{unit} > +{limit:g}%" for unit, limit in limits.items()) + ".",
             "", "New, removed, and inconclusive benchmarks remain visible below but do not fail the stage.", ""]
    if found:
        lines += ["| Benchmark | Metric | Regression |", "| --- | --- | --- |"]
        lines += [f"| {name} | {unit} | {'increase from zero' if delta == float('inf') else f'+{delta:g}%'} |"
                  for name, unit, delta in found]
        lines.append("")
    lines += ["```text", text.rstrip(), "```", ""]
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("benchstat", type=Path)
    parser.add_argument("--report", required=True, type=Path)
    parser.add_argument("--max-time-pct", type=float, default=20)
    parser.add_argument("--max-bytes-pct", type=float, default=10)
    parser.add_argument("--max-allocs-pct", type=float, default=10)
    parser.add_argument("--fail-on-regression", choices=["true", "false"], default="false")
    args = parser.parse_args()
    text = args.benchstat.read_text()
    if not text.strip() or not any(unit in text for unit in ("sec/op", "B/op", "allocs/op")):
        parser.error("benchstat produced no metric tables")
    limits = {"sec/op": args.max_time_pct, "B/op": args.max_bytes_pct, "allocs/op": args.max_allocs_pct}
    if any(value < 0 for value in limits.values()):
        parser.error("thresholds must be nonnegative")
    found = regressions(text, limits)
    blocking = args.fail_on_regression == "true"
    args.report.write_text(render(text, found, limits, blocking))
    print(f"{len(found)} regression(s); report: {args.report}; fail-on-regression: {blocking}")
    return 1 if blocking and found else 0


if __name__ == "__main__":
    raise SystemExit(main())
