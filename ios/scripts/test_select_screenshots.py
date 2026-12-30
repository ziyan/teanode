import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest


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
        self.assertEqual(49, len(names))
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
        self.assertEqual(20, sum(name.startswith("store") for name in names))

    def test_all_selects_every_picture(self):
        names, _ = self.names([], "Screens: all\n")
        self.assertEqual(908, len(names))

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
        self.assertEqual(2, len(shards))
        self.assertTrue(all(selector.picture_kind(row["screen"]) == "ipad" for row in shards[-1]))
        coding, _ = selector.select(self.rows, ["ios/TeaNode/Sources/CodingViews.swift"], "", "pr")
        shards, quiet, loaded = selector.assign(coding)
        self.assertEqual(3, len(shards))
        self.assertLessEqual(max(quiet, loaded), 23)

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
        runs = [{"id": 3, "status": "completed", "event": "schedule"},
                {"id": 2, "status": "completed", "event": "schedule"},
                {"id": 1, "status": "completed", "event": "schedule"}]
        jobs = {3: {"jobs": [{"name": "App on macOS", "conclusion": "skipped"}]},
                2: {"jobs": [{"name": "App on macOS", "conclusion": "failure"}]},
                1: {"jobs": [{"name": "App on macOS", "conclusion": "success"},
                              {"name": "Screenshots (0)", "conclusion": "success"}]}}
        full = list(night.full_runs(runs, jobs.__getitem__))
        self.assertEqual([2, 1], [run["id"] for run, _ in full])
        full[0][0].update(conclusion="failure", html_url="https://example.test/run", head_sha="new")
        full[1][0].update(conclusion="success", html_url="https://example.test/older", head_sha="older")
        self.assertEqual({"last_url": "https://example.test/run", "last_red": True, "green_sha": "older"},
                         night.summarize(full))


if __name__ == "__main__":
    unittest.main()
