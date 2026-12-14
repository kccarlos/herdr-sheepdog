"""Tests for screen_metrics.py against a small synthetic xctrace export.

Run: python3 -I -m unittest discover -s ios/scripts -p 'screen_metrics_test.py'
"""
import os
import re
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import screen_metrics as sm  # noqa: E402

FIXTURE = os.path.join(HERE, "testdata", "screen-export.xml")
SIGNPOSTS_SWIFT = os.path.join(HERE, "..", "Sources", "Sheepdog", "Signposts.swift")


class LoadTest(unittest.TestCase):
    def setUp(self):
        self.tables = sm.load(FIXTURE)

    def test_reads_every_table_in_the_export(self):
        self.assertEqual(len(self.tables["displayed-surfaces-interval"]), 9)
        self.assertEqual(len(self.tables["hitches"]), 2)
        self.assertEqual(len(self.tables["OSSignpostIntervals"]), 7)

    def test_resolves_refs_to_earlier_ids(self):
        rows = self.tables["displayed-surfaces-interval"]
        self.assertEqual([r["display-name"].text for r in rows[:2]], ["Display 1", "Display 1"])
        self.assertEqual(self.tables["OSSignpostIntervals"][4]["name"].text, "FrameDecodeToPresent")

    def test_maps_cells_by_column_not_by_element_name(self):
        row = self.tables["OSSignpostIntervals"][0]
        self.assertEqual(row["process"].fmt, "DemoApp (101)")
        self.assertEqual(row["end-process"].fmt, "DemoApp (101)")
        self.assertIsNone(row["end-thread"])

    def test_sentinel_is_a_missing_value(self):
        self.assertIsNone(self.tables["displayed-surfaces-interval"][0]["cpu-to-display-latency"])


class MetricsTest(unittest.TestCase):
    def setUp(self):
        self.m = sm.metrics(sm.load(FIXTURE), process="DemoApp")

    def test_frames_come_from_the_busiest_display(self):
        self.assertEqual(self.m["frames"], 7)
        self.assertAlmostEqual(self.m["fps"], 7 / 0.150000002, places=3)

    def test_frame_time_percentiles_are_nearest_rank(self):
        self.assertAlmostEqual(self.m["frame_p50_ms"], 16.667, places=3)
        self.assertAlmostEqual(self.m["frame_p95_ms"], 50.0, places=3)

    def test_hitch_ratio_counts_only_the_app_in_ms_per_second(self):
        self.assertAlmostEqual(self.m["hitch_ms_per_s"], 33.333333 / 0.150000002, places=2)

    def test_signpost_latencies_use_only_the_app_subsystem(self):
        self.assertEqual(self.m["touch_p50_ms"], 60.0)
        self.assertEqual(self.m["touch_p95_ms"], 80.0)
        self.assertEqual(self.m["decode_p50_ms"], 10.0)
        self.assertEqual(self.m["decode_p95_ms"], 12.0)

    def test_an_app_without_signposts_reports_none(self):
        m = sm.metrics(sm.load(FIXTURE), process="OtherApp")
        self.assertIsNone(m["touch_p50_ms"])
        self.assertAlmostEqual(m["hitch_ms_per_s"], 20 / 0.150000002, places=2)


class MissingTableTest(unittest.TestCase):
    def test_a_template_without_hitches_reports_none_not_zero(self):
        tables = sm.load(FIXTURE)
        del tables["hitches"]
        self.assertIsNone(sm.metrics(tables, "DemoApp")["hitch_ms_per_s"])


class TableTest(unittest.TestCase):
    def test_markdown_table_has_one_row_per_app_and_na_for_missing(self):
        tables = sm.load(FIXTURE)
        out = sm.table([("Sheepdog", sm.metrics(tables, "DemoApp")), ("Marionette", sm.metrics(tables, "OtherApp"))])
        lines = out.strip().splitlines()
        self.assertEqual(len(lines), 4)
        self.assertTrue(lines[0].startswith("| App | fps |"))
        self.assertIn("| Sheepdog | 46.7 | 16.7 | 50.0 | 222.2 | 60.0 | 80.0 | 10.0 | 12.0 |", out)
        self.assertIn("| Marionette | 46.7 | 16.7 | 50.0 | 133.3 | n/a | n/a | n/a | n/a |", out)

    def test_command_line_takes_label_process_and_export(self):
        out = subprocess.run(
            [sys.executable, "-I", os.path.join(HERE, "screen_metrics.py"), "Sheepdog:DemoApp=" + FIXTURE],
            check=True, capture_output=True, text=True,
        ).stdout
        self.assertIn("| Sheepdog | 46.7 |", out)

    def test_command_line_merges_one_export_per_table(self):
        # xctrace exports only the first table of a multi-table XPath, so
        # measure-screen.sh writes one file per table.
        with open(FIXTURE) as f:
            body = f.read()
        head, _, rest = body.partition("<node ")
        nodes = ["<node " + n.split("</trace-query-result>")[0] for n in rest.split("<node ")]
        with tempfile.TemporaryDirectory() as tmp:
            paths = []
            for i, node in enumerate(nodes):
                paths.append(os.path.join(tmp, "%d.xml" % i))
                with open(paths[-1], "w") as f:
                    f.write(head + node + "</trace-query-result>\n")
            out = subprocess.run(
                [sys.executable, "-I", os.path.join(HERE, "screen_metrics.py"), "Sheepdog:DemoApp=" + ",".join(paths)],
                check=True, capture_output=True, text=True,
            ).stdout
        self.assertIn("| Sheepdog | 46.7 | 16.7 | 50.0 | 222.2 | 60.0 | 80.0 | 10.0 | 12.0 |", out)


class SignpostNamesTest(unittest.TestCase):
    def test_parser_and_app_agree_on_the_signpost_names(self):
        with open(SIGNPOSTS_SWIFT) as f:
            swift = f.read()
        self.assertIn('subsystem = "%s"' % sm.SUBSYSTEM, swift)
        for name in (sm.TOUCH, sm.DECODE):
            self.assertRegex(swift, r'StaticString = "%s"' % re.escape(name))


if __name__ == "__main__":
    unittest.main()
