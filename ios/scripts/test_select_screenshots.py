import csv
from contextlib import redirect_stdout
import importlib.util
from io import StringIO
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch


ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location("select_screenshots", Path(__file__).with_name("select-screenshots.py"))
selector = importlib.util.module_from_spec(spec)
spec.loader.exec_module(selector)
night_spec = importlib.util.spec_from_file_location("night_screenshots", Path(__file__).with_name("night-screenshots.py"))
night = importlib.util.module_from_spec(night_spec)
night_spec.loader.exec_module(night)


class SelectScreenshotsTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.rows, cls.known = selector.read_catalog(ROOT / "ios/scripts/screenshot-durations.csv")

    def names(self, paths=(), body="", mode="pr"):
        rows, warning = selector.select(self.rows, paths, body, mode)
        return {row["screen"] for row in rows}, warning

    def test_smoke_uses_small_phone_and_ipad_sets_without_store(self):
        names, warning = self.names(["ios/TeaNode/Sources/AppShell.swift"])
        self.assertIn("conversation-light", names)
        self.assertIn("conversation-largest-text", names)
        self.assertIn("ipad-coding-team-light", names)
        self.assertIn("ipad-sideways-coding-team-light", names)
        self.assertNotIn("ipad-conversation-dark", names)
        self.assertFalse(any(name.startswith("store") for name in names))
        self.assertTrue(warning)

    def test_filename_family_adds_all_existing_variants(self):
        names, warning = self.names(["ios/TeaNode/Sources/CodingViews.swift"])
        self.assertIn("coding-project-light", names)
        self.assertIn("coding-project-dark", names)
        self.assertIn("coding-project-largest-text", names)
        self.assertIn("ipad-sideways-coding-project-light", names)
        self.assertFalse(warning)

    def test_description_is_additive_and_store_is_explicit(self):
        names, warning = self.names([], "Screens: finance-accounts, store-*\n")
        self.assertIn("finance-accounts-dark", names)
        self.assertIn("store/01-conversation", names)
        self.assertIn("store-ipad/10-conversation-dark", names)
        self.assertIn("conversation-light", names)
        self.assertFalse(warning)

    def test_store_screenshot_file_selects_store(self):
        names, _ = self.names(["ios/scripts/store-screens.txt"])
        catalog_store = {row["screen"] for row in self.rows if selector.picture_kind(row["screen"]) == "store"}
        self.assertEqual(catalog_store, {name for name in names if name.startswith("store")})

    def test_all_selects_every_picture(self):
        names, _ = self.names([], "Screens: all\n")
        self.assertEqual({row["screen"] for row in self.rows}, names)

    def test_workflow_change_does_not_select_store_or_suppress_warning(self):
        names, warning = self.names(["ios/TeaNode/Sources/AppShell.swift", ".github/workflows/ios.yml"])
        self.assertFalse(any(name.startswith("store") for name in names))
        self.assertTrue(warning)

    def selection_without_base_rows(self, create_empty_file):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            base_catalog = root / "base.csv"
            if create_empty_file:
                base_catalog.write_text("screen,quiet_seconds,loaded_seconds\n")
            paths = root / "paths"
            paths.write_bytes(b".github/workflows/ios.yml\0")
            description = root / "description.json"
            description.write_text(json.dumps({"body": "Screens: store-*\n"}))
            subprocess.run([sys.executable, str(Path(__file__).with_name("select-screenshots.py")),
                            "--catalog", str(ROOT / "ios/scripts/screenshot-durations.csv"),
                            "--base-catalog", str(base_catalog), "--paths", str(paths),
                            "--description", str(description), "--mode", "pr", "--output", str(root / "selection")],
                           check=True, capture_output=True)
            selected = {name for shard in (root / "selection").glob("shard-*.txt")
                        for name in shard.read_text().splitlines()}
            expected, _ = self.names([".github/workflows/ios.yml"], "Screens: store-*\n")
            self.assertEqual(expected, selected)
            self.assertLess(len(selected), len(self.rows))

    def test_missing_base_catalog_does_not_make_every_screen_new(self):
        self.selection_without_base_rows(create_empty_file=False)

    def test_empty_base_catalog_does_not_make_every_screen_new(self):
        self.selection_without_base_rows(create_empty_file=True)

    def test_new_catalog_row_selects_every_variant_of_its_screen(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            base_catalog = root / "base.csv"
            with base_catalog.open("w", newline="") as file:
                writer = csv.DictWriter(file, fieldnames=("screen", "quiet_seconds", "loaded_seconds"))
                writer.writeheader()
                writer.writerows(row for row in self.rows if row["screen"] != "coding-project-dark")
            paths = root / "paths"
            paths.write_bytes(b"ios/TeaNode/Sources/AppShell.swift\0.github/workflows/ios.yml\0")
            description = root / "description.json"
            description.write_text(json.dumps({"body": ""}))
            subprocess.run([sys.executable, str(Path(__file__).with_name("select-screenshots.py")),
                            "--catalog", str(ROOT / "ios/scripts/screenshot-durations.csv"),
                            "--base-catalog", str(base_catalog), "--paths", str(paths),
                            "--description", str(description), "--mode", "pr", "--output", str(root / "selection")],
                           check=True, capture_output=True)
            selected = {name for shard in (root / "selection").glob("shard-*.txt")
                        for name in shard.read_text().splitlines()}
            expected = {row["screen"] for row in self.rows if selector.screen_id(row["screen"]) == "coding-project"}
            self.assertLessEqual(expected, selected)
            self.assertFalse(any(name.startswith("store") for name in selected))

    def test_new_screen_without_times_uses_ten_seconds(self):
        row = {"screen": "garden-light", "quiet_seconds": "", "loaded_seconds": ""}
        self.assertEqual(10, selector.seconds(row, "quiet_seconds"))
        self.assertEqual(10, selector.seconds(row, "loaded_seconds"))

    def test_bad_description_lines_are_rejected(self):
        invalid = (
            'Screens: "coding-*"\n',
            'Screens: $(touch bad)\n',
            'Screens: coding-*,\n',
            'Screens: coding-*\nfinance-accounts\n',
            'Screens: coding-*\nScreens: all\n',
            'Screens: unknown-*\n',
            'Screens: all, coding-*\n',
        )
        for body in invalid:
            with self.subTest(body=body), self.assertRaises(ValueError):
                selector.requested_screens(body, self.known)

    def test_description_cannot_run_shell_text(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            marker = root / "opened-by-screen-line"
            description = root / "description.json"
            description.write_text(json.dumps({"body": f"Screens: $(touch {marker})\n"}))
            paths = root / "paths"
            paths.write_bytes(b"")
            command = [sys.executable, str(Path(__file__).with_name("select-screenshots.py")),
                       "--catalog", str(ROOT / "ios/scripts/screenshot-durations.csv"),
                       "--paths", str(paths), "--description", str(description),
                       "--mode", "pr", "--output", str(root / "selection")]
            result = subprocess.run(command, capture_output=True, text=True)
            self.assertNotEqual(0, result.returncode)
            self.assertFalse(marker.exists())

    def test_balancing_keeps_ipad_on_one_job_and_spares_jobs(self):
        smoke, _ = selector.select(self.rows, [], "", "pr")
        shards, _, _ = selector.assign(smoke)
        full_shards, _, _ = selector.assign(self.rows)
        self.assertLess(len(shards), len(full_shards))
        self.assertTrue(all(selector.picture_kind(row["screen"]) == "ipad" for row in shards[-1]))
        coding, _ = selector.select(self.rows, ["ios/TeaNode/Sources/CodingViews.swift"], "", "pr")
        shards, quiet, loaded = selector.assign(coding)
        self.assertEqual({row["screen"] for row in coding},
                         {row["screen"] for shard in shards for row in shard})
        self.assertTrue(all(selector.picture_kind(row["screen"]) == "ipad" for row in shards[-1]))

    def test_slow_ipad_does_not_add_phone_jobs(self):
        rows = [
            {"screen": "conversation-light", "quiet_seconds": "20", "loaded_seconds": "20"},
            {"screen": "ipad-conversation-light", "quiet_seconds": "1500", "loaded_seconds": "1500"},
        ]
        shards, _, _ = selector.assign(rows)
        self.assertEqual(2, len(shards))
        self.assertEqual("conversation-light", shards[0][0]["screen"])
        self.assertEqual("ipad-conversation-light", shards[1][0]["screen"])

    def test_required_app_build_does_not_need_selector(self):
        workflow = (ROOT / ".github/workflows/ios.yml").read_text()
        app = workflow.split("\n  app:\n", 1)[1].split("\n  screenshots:\n", 1)[0]
        self.assertIn("    needs: changes\n", app)
        self.assertNotIn("select_screenshots", app)

    def test_every_family_has_a_file_and_screen(self):
        sources = list((ROOT / "ios/TeaNode/Sources").glob("*.swift"))
        for family_name in selector.FAMILY_STEMS:
            self.assertTrue(any(selector.family(str(path)) == family_name for path in sources), family_name)
            self.assertTrue(any(selector.matches_family(name, family_name) for name in self.known), family_name)

    def test_literal_workflow_screens_have_catalog_times(self):
        workflow = (ROOT / ".github/workflows/ios.yml").read_text()
        literals = set(re.findall(r"^\s+shoot(?:_sideways)?\s+([a-z0-9][a-z0-9/-]+)\s", workflow, re.MULTILINE))
        known = {row["screen"] for row in self.rows}
        self.assertLessEqual(literals, known)

    def test_phone_list_matches_catalog(self):
        workflow = (ROOT / ".github/workflows/ios.yml").read_text()
        start = workflow.index("          shoot connect-light light large")
        end = workflow.index("          capture_phone_screens", start)
        lines = workflow[start:end]
        command = 'shoot() { printf "%s\\n" "$1"; };\n' + lines
        names = set(subprocess.check_output(["bash", "-c", command], text=True).splitlines())
        catalog = {row["screen"] for row in self.rows if selector.picture_kind(row["screen"]) == "phone"}
        self.assertEqual(catalog, names)

    def test_nightly_history_ignores_runs_without_app_changes(self):
        runs = [{"id": 3, "status": "completed", "event": "schedule", "conclusion": "success", "html_url": "https://example.test/no-change"},
                {"id": 2, "status": "completed", "event": "schedule", "conclusion": "failure", "html_url": "https://example.test/run"},
                {"id": 1, "status": "completed", "event": "schedule", "conclusion": "success", "html_url": "https://example.test/older", "head_sha": "older"}]
        self.assertEqual({"last_url": "https://example.test/run", "last_red": True, "green_sha": "older"},
                         night.summarize(runs, {1}))

    def test_nightly_read_stops_after_newest_full_and_newest_green(self):
        runs = [{"id": number, "status": "completed", "event": "schedule", "conclusion": "success",
                 "html_url": f"https://example.test/{number}", "head_sha": str(number)}
                for number in range(100, 0, -1)]
        runs[0]["conclusion"] = "failure"
        requests = []

        def github_json(path):
            requests.append(path)
            if "/runs?" in path:
                return {"workflow_runs": runs}
            return {"artifacts": [{"workflow_run": {"id": number, "head_branch": "main"}} for number in (100, 99)]}

        with patch.dict(os.environ, {"GITHUB_REPOSITORY": "example/garden"}), patch.object(night, "github_json", github_json), redirect_stdout(StringIO()) as output:
            night.main()
        self.assertEqual({"last_url": "https://example.test/100", "last_red": True, "green_sha": "99"},
                         json.loads(output.getvalue()))
        self.assertEqual(2, len(requests))
        self.assertFalse(any("/jobs" in path for path in requests))


if __name__ == "__main__":
    unittest.main()
