# SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
# SPDX-License-Identifier: Apache-2.0

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from performance_report import regressions


class PerformanceReportTest(unittest.TestCase):
    def test_regressions(self):
        cases = [
            ("time regression", "sec/op", "+25.00% (p=0.002 n=6)", True),
            ("allocation regression", "allocs/op", "+15.00% (p=0.002 n=6)", True),
            ("bytes regression", "B/op", "+15.00% (p=0.002 n=6)", True),
            ("below limit", "sec/op", "+10.00% (p=0.002 n=6)", False),
            ("exact limit", "sec/op", "+20.00% (p=0.002 n=6)", False),
            ("improvement", "sec/op", "-25.00% (p=0.002 n=6)", False),
            ("inconclusive", "sec/op", "~ (p=0.100 n=6)", False),
            ("too few samples", "sec/op", "+25.00% (p=0.002 n=3)", False),
            ("not significant", "sec/op", "+25.00% (p=0.050 n=6)", False),
            ("new benchmark", "sec/op", "", False),
            ("zero baseline", "B/op", "? (p=0.002 n=6)", True),
        ]
        for name, unit, delta, want in cases:
            with self.subTest(name=name):
                base = "0.00" if delta.startswith("?") else "100n"
                text = f"    │ {unit} │ {unit} vs base │\nX-4 {base} ± 0% 125n ± 0% {delta}\n"
                self.assertEqual(bool(regressions(text, {"sec/op": 20, "B/op": 10, "allocs/op": 10})), want)

    def test_invalid_report(self):
        for name, text in [("empty", ""), ("invalid", "not a benchmark table")]:
            with self.subTest(name=name), tempfile.TemporaryDirectory() as directory:
                source = Path(directory) / "benchstat.txt"
                source.write_text(text)
                result = subprocess.run([
                    sys.executable, str(Path(__file__).with_name("performance_report.py")), str(source),
                    "--report", str(Path(directory) / "report.md"),
                ], capture_output=True, text=True, check=False)
                self.assertNotEqual(result.returncode, 0)

    def test_exit_mode(self):
        for blocking, want in [("false", 0), ("true", 1)]:
            with self.subTest(blocking=blocking), tempfile.TemporaryDirectory() as directory:
                source, report = Path(directory) / "benchstat.txt", Path(directory) / "report.md"
                source.write_text("    │ sec/op │ sec/op vs base │\nX-4 100n 150n +50.00% (p=0.002 n=6)\n")
                result = subprocess.run([
                    sys.executable, str(Path(__file__).with_name("performance_report.py")), str(source),
                    "--report", str(report), "--fail-on-regression", blocking,
                ], capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, want, result.stderr)
                self.assertIn("Regressions detected", report.read_text())


if __name__ == "__main__":
    unittest.main()
