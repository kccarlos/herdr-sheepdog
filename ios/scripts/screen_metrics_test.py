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
# OSSignpostIntervals with the real export's columns, including the end
# message Signposts.swift writes (the presented time and when the handler ran).
SIGNPOSTS = os.path.join(HERE, "testdata", "screen-signposts.xml")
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
        self.assertIn("| Sheepdog | 46.7 | 16.7 | 50.0 | 222.2 | 60.0 | 80.0 | 10.0 | 12.0 | 46.7 | 0.0 | 20.0 | n/a |", out)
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


class PresentedTimeTest(unittest.TestCase):
    def setUp(self):
        self.tables = sm.load(SIGNPOSTS)
        self.m = sm.metrics(self.tables, process="DemoApp")

    def test_a_message_reads_as_its_parts_with_refs_resolved(self):
        rows = self.tables["OSSignpostIntervals"]
        self.assertEqual(rows[0]["end-message"].text, "presented 100.000000 now 100.004000")
        self.assertEqual(rows[1]["end-message"].text, "presented 100.004000 now 100.006000")
        self.assertEqual(rows[3]["end-message"].text, "dropped")

    def test_an_interval_ends_at_the_presented_time_not_when_the_handler_ran(self):
        # 30 ms - 4 ms and 50 ms - 2 ms of handler delay.
        self.assertAlmostEqual(self.m["touch_p50_ms"], 26.0, places=6)
        self.assertAlmostEqual(self.m["touch_p95_ms"], 48.0, places=6)

    def test_an_interval_without_an_end_message_keeps_its_recorded_duration(self):
        self.assertEqual(self.m["decode_p50_ms"], 10.0)

    def test_intervals_dropped_by_a_reset_are_skipped(self):
        self.assertEqual(self.m["touch_dropped"], 1)
        self.assertEqual(self.m["decode_dropped"], 0)

    def test_intervals_over_the_cap_are_left_out_and_counted(self):
        self.assertEqual(sm.CAP_MS, 1000)
        self.assertEqual(self.m["touch_capped"], 1)
        self.assertEqual(self.m["decode_capped"], 1)
        self.assertEqual(self.m["decode_p95_ms"], 10.0)

    def test_the_command_line_says_how_many_it_left_out(self):
        run = subprocess.run(
            [sys.executable, "-I", os.path.join(HERE, "screen_metrics.py"), "Sheepdog:DemoApp=" + SIGNPOSTS],
            check=True, capture_output=True, text=True,
        )
        self.assertIn("| Sheepdog | n/a | n/a | n/a | n/a | 26.0 | 48.0 | 10.0 | 10.0 |", run.stdout)
        self.assertIn("Sheepdog: left out TouchToFrame: 1 over 1000 ms, 1 dropped; "
                      "FrameDecodeToPresent: 1 over 1000 ms, 0 dropped", run.stderr)

    def test_the_old_fixture_reports_nothing_left_out(self):
        m = sm.metrics(sm.load(FIXTURE), process="DemoApp")
        self.assertEqual((m["touch_capped"], m["touch_dropped"], m["decode_capped"], m["decode_dropped"]), (0, 0, 0, 0))


def _row(**cells):
    """A table row as load() returns it: column -> Cell (text, fmt)."""
    return {k: (v if isinstance(v, sm.Cell) or v is None else sm.Cell(str(v), None)) for k, v in cells.items()}


def _scene(phase, start_ms, end_ms):
    """An XCTest activity interval as the runner records it (no process cell)."""
    return _row(start=int(start_ms * 1e6), duration=int((end_ms - start_ms) * 1e6), subsystem="com.apple.dt.XCTest",
                name="XCTestCaseActivity", process=None,
                **{"start-message": "SCENE phase " + phase, "end-message": None})


def _frame(start_ms, ms):
    return _row(start=int(start_ms * 1e6), duration=int(ms * 1e6), **{"display-name": sm.Cell("1", "Display 1")})


class PhasesTest(unittest.TestCase):
    """The scene's phases are ScreenSceneUITests' XCTest activities, which
    XCTest records as signposts, so one recording gives a row per phase."""

    def setUp(self):
        self.tables = {
            "OSSignpostIntervals": [
                _scene("scroll", 1000, 2000), _scene("drag", 2000, 2500), _scene("video", 3000, 4000),
                _row(start=int(500e6), duration=int(1e6), subsystem="com.apple.dt.XCTest", name="XCTestCaseActivity",
                     process=None, **{"start-message": "SCENE ready", "end-message": None}),
                _row(start=int(1100e6), duration=int(30e6), subsystem=sm.SUBSYSTEM, name=sm.TOUCH,
                     process=sm.Cell("1", "Sheepdog (5)"), **{"end-message": None}),
                _row(start=int(3100e6), duration=int(90e6), subsystem=sm.SUBSYSTEM, name=sm.TOUCH,
                     process=sm.Cell("1", "Sheepdog (5)"), **{"end-message": None}),
            ],
            # 60 fps in the scroll second, 30 fps in the video second, one stray frame between.
            "displayed-surfaces-interval": [_frame(1000 + i * 1000 / 60, 1000 / 60) for i in range(60)]
            + [_frame(2700, 100)] + [_frame(3000 + i * 1000 / 30, 1000 / 30) for i in range(30)],
            "hitches": [_row(start=int(1500e6), duration=int(50e6), process=sm.Cell("1", "Sheepdog (5)"))],
        }

    def test_phases_come_from_the_scene_activities_in_order(self):
        self.assertEqual(sm.phases(self.tables), [
            ("scroll", (int(1000e6), int(2000e6))), ("drag", (int(2000e6), int(2500e6))),
            ("video", (int(3000e6), int(4000e6))),
        ])

    def test_an_activity_recorded_twice_is_one_phase(self):
        # Device recordings hold each XCTest activity twice, at the same times.
        self.tables["OSSignpostIntervals"].append(_scene("drag", 2000, 2500))
        self.assertEqual([p for p, _ in sm.phases(self.tables)], ["scroll", "drag", "video"])

    def test_a_window_counts_only_what_starts_inside_it_over_its_length(self):
        m = sm.metrics(self.tables, "Sheepdog", window=(int(1000e6), int(2000e6)))
        self.assertEqual(m["frames"], 60)
        self.assertAlmostEqual(m["fps"], 60.0, places=6)
        self.assertAlmostEqual(m["frame_p50_ms"], 1000 / 60, places=3)
        self.assertAlmostEqual(m["hitch_ms_per_s"], 50.0, places=6)
        self.assertEqual(m["touch_p50_ms"], 30.0)

    def test_a_phase_without_frames_reports_zero_fps(self):
        m = sm.metrics(self.tables, "Sheepdog", window=(int(2000e6), int(2500e6)))
        self.assertEqual(m["frames"], 0)
        self.assertEqual(m["fps"], 0.0)
        self.assertIsNone(m["frame_p50_ms"])

    def test_the_video_window_reads_its_own_rate(self):
        m = sm.metrics(self.tables, "Sheepdog", window=(int(3000e6), int(4000e6)))
        self.assertAlmostEqual(m["fps"], 30.0, places=6)
        self.assertEqual(m["hitch_ms_per_s"], 0.0)
        self.assertEqual(m["touch_p50_ms"], 90.0)

    def test_the_command_line_prints_a_row_per_phase(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "x.xml")
            with open(SIGNPOSTS) as f:
                body = f.read()
            with open(path, "w") as f:
                f.write(body)
            out = subprocess.run(
                [sys.executable, "-I", os.path.join(HERE, "screen_metrics.py"), "--phases", "Sheepdog:DemoApp=" + path],
                check=True, capture_output=True, text=True,
            ).stdout
        # The signposts fixture has no scene phases: one whole-trace row.
        self.assertIn("| Sheepdog | n/a |", out)

    def test_a_phase_reads_the_mac_encoder_rate_inside_it(self):
        # The trace started at epoch 100; scroll ran 101-102 s, drag 102-102.5 s.
        rows = [(101.5, 60.0, 30.0), (102.2, 60.0, 50.0)]
        found = dict(sm.phase_rows("S", self.tables, "Sheepdog", encoder=(100.0, rows)))
        self.assertEqual(found["S scroll"]["enc_fps"], 30.0)
        self.assertEqual(found["S drag"]["enc_fps"], 50.0)
        self.assertIsNone(found["S video"]["enc_fps"])

    def test_rows_are_labelled_with_the_phase(self):
        rows = sm.phase_rows("Sheepdog", self.tables, "Sheepdog")
        self.assertEqual([label for label, _ in rows], ["Sheepdog scroll", "Sheepdog drag", "Sheepdog video"])


class ChangingTest(unittest.TestCase):
    """fps while the picture changes: frames shown for IDLE_MS or longer are
    idle time (the picture sat still), the rest is the changing time."""

    def setUp(self):
        # 30 frames at 30 fps (1 s), then one frame left up for 2 s, then 30 at 60 fps (0.5 s).
        frames = [_frame(i * 1000 / 30, 1000 / 30) for i in range(30)] + [_frame(1000, 2000)] \
            + [_frame(3000 + i * 1000 / 60, 1000 / 60) for i in range(30)]
        decodes = [_row(start=int((i * 100) * 1e6), duration=int(20e6), subsystem=sm.SUBSYSTEM, name=sm.DECODE,
                        process=sm.Cell("1", "Sheepdog (5)"), **{"end-message": None}) for i in range(10)]
        self.tables = {"displayed-surfaces-interval": frames, "OSSignpostIntervals": decodes}
        self.m = sm.metrics(self.tables, "Sheepdog", window=(0, int(3500e6)))

    def test_idle_time_is_the_frames_left_up_for_the_idle_threshold_or_longer(self):
        self.assertEqual(sm.IDLE_MS, 100)
        self.assertAlmostEqual(self.m["idle_s"], 2.0, places=3)

    def test_fps_while_changing_leaves_the_idle_time_out(self):
        self.assertAlmostEqual(self.m["fps"], 61 / 3.5, places=3)
        self.assertAlmostEqual(self.m["fps_changing"], 60 / 1.5, places=3)

    def test_mac_frames_are_the_decoded_frames_per_second_of_changing_time(self):
        self.assertAlmostEqual(self.m["decode_fps"], 10 / 1.5, places=3)

    def test_an_app_without_decode_signposts_has_no_mac_frame_count(self):
        self.assertIsNone(sm.metrics(self.tables, "Other", window=(0, int(3500e6)))["decode_fps"])


ENC = ("2026-12-14 05:46:56.587 Df avconferenced[616:1] (VideoProcessing) [VCPEncStatsMonitor] VCPEnc 0x9 "
       "(2336x1568, HEVC, SDR): Input_fps=%s, Enc_fps=%s, drop_fps=0.00, repeat_fps=0.00, idr_fps=0.99, "
       "refresh_fps=0.00, Tx_fps=%s, Avg_QP=3")


class MacEncoderTest(unittest.TestCase):
    """The Mac's own frame rate, from its encoder's once-a-second stats line
    (avconferenced), for either app; times are the Mac's local wall clock."""

    def test_reads_time_and_rates_from_each_stats_line(self):
        rows = sm.encoder_stats([ENC % ("57.56", "57.02", "57.02"), "unrelated line"], utc_offset=0)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0][1:], (57.56, 57.02))

    def test_the_mean_encoded_rate_of_the_lines_inside_a_window(self):
        lines = [ENC.replace("05:46:56.587", "05:46:%02d.500" % s) % (str(r), str(r), str(r))
                 for s, r in ((55, 10.0), (56, 20.0), (57, 40.0), (59, 5.0))]
        rows = sm.encoder_stats(lines, utc_offset=0)
        start = rows[0][0] + 0.6  # 05:46:56.1
        self.assertAlmostEqual(sm.encoder_fps(rows, (start, start + 2.0)), 30.0)
        self.assertIsNone(sm.encoder_fps(rows, (start + 10, start + 11)))

    def test_a_phase_maps_to_wall_clock_from_the_trace_start(self):
        toc = '<trace-toc><run number="1"><info><summary><start-date>2026-12-14T05:46:50.000-08:00</start-date>' \
              '</summary></info></run></trace-toc>'
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "toc.xml")
            with open(path, "w") as f:
                f.write(toc)
            start, offset = sm.trace_start(path)
        self.assertEqual(offset, -8 * 3600)
        line = ENC.replace("05:46:56.587", "05:46:56.500") % ("50", "50", "50")
        # The Mac's log has no zone; it is read in the recording's zone.
        rows = sm.encoder_stats([line], utc_offset=offset)
        self.assertAlmostEqual(rows[0][0] - start, 6.5, places=3)


class SignpostNamesTest(unittest.TestCase):
    def test_parser_and_app_agree_on_the_signpost_names(self):
        with open(SIGNPOSTS_SWIFT) as f:
            swift = f.read()
        self.assertIn('subsystem = "%s"' % sm.SUBSYSTEM, swift)
        for name in (sm.TOUCH, sm.DECODE):
            self.assertRegex(swift, r'StaticString = "%s"' % re.escape(name))

    def test_parser_and_app_agree_on_the_end_messages(self):
        with open(SIGNPOSTS_SWIFT) as f:
            swift = f.read()
        self.assertIn('"presented \\(', swift)
        self.assertIn(' now \\(', swift)
        self.assertIn('"%s"' % sm.DROPPED, swift)


if __name__ == "__main__":
    unittest.main()
