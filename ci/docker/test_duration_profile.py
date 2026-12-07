"""Focused tests for Docker runner Go-test timing diagnostics."""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

REPOSITORY = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPOSITORY / ".github/scripts"))
import duration_profile
import run_suite


class DurationProfileTests(unittest.TestCase):
    def test_summarizes_completed_packages_and_top_level_tests(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            events = [
                {"Action": "run", "Package": "editor/studio", "Test": "TestSlow"},
                {"Action": "run", "Package": "editor/studio", "Test": "TestSlow/subcase"},
                {"Action": "pass", "Package": "editor/studio", "Test": "TestSlow/subcase", "Elapsed": 1.2},
                {"Action": "pass", "Package": "editor/studio", "Test": "TestSlow", "Elapsed": 1.25},
                {"Action": "pass", "Package": "editor/studio", "Elapsed": 1.5},
            ]
            log = root / "go-normal.log"
            log.write_text("".join(json.dumps(event) + "\n" for event in events), encoding="utf-8")
            (root / "commands.json").write_text(
                json.dumps([{"name": "go-normal", "status": "FAIL", "elapsedSeconds": 2.0}]),
                encoding="utf-8",
            )

            profile = duration_profile.build_profile(root, "a" * 40)

            self.assertEqual(profile["commit"], "a" * 40)
            self.assertEqual(len(profile["runs"]), 1)
            run = profile["runs"][0]
            self.assertEqual(run["status"], "FAIL")
            self.assertEqual(run["packages"][0]["status"], "PASS")
            self.assertEqual(run["packages"][0]["topLevelTestCount"], 1)
            self.assertEqual(run["packages"][0]["topLevelTestResultCounts"], {"PASS": 1, "FAIL": 0, "SKIP": 0})
            self.assertEqual(run["slowestTests"], [{"package": "editor/studio", "name": "TestSlow", "action": "pass", "elapsedSeconds": 1.25}])
            self.assertEqual(run["logSha256"], hashlib.sha256(log.read_bytes()).hexdigest())

    def test_keeps_partial_run_when_log_ends_early(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "go-race.log").write_text(
                json.dumps({"Action": "pass", "Package": "editor/core", "Test": "TestFast", "Elapsed": 0.4}) + "\n{partial",
                encoding="utf-8",
            )

            run = duration_profile.build_profile(root, "b" * 40)["runs"][0]

            self.assertEqual(run["status"], "PARTIAL")
            self.assertEqual(run["malformedLineCount"], 1)
            self.assertEqual(run["packages"][0]["status"], "PARTIAL")
            self.assertEqual(run["packages"][0]["topLevelTestResultCounts"]["PASS"], 1)
            self.assertEqual(run["slowestTests"][0]["name"], "TestFast")


class GoTestPackageParallelismTests(unittest.TestCase):
    def test_default_parallelism_is_two_and_is_used_by_all_go_suites(self) -> None:
        with patch.dict(os.environ, {}, clear=False):
            os.environ.pop("VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM", None)
            self.assertEqual(run_suite.go_test_package_parallelism(), 2)
            run_suite.WORK = REPOSITORY
            commands = dict(run_suite.command_plan())
            for name in ("go-normal", "go-gameplayer", "go-race"):
                self.assertEqual(commands[name][commands[name].index("-p") + 1], "2")

    def test_parallelism_override_and_range(self) -> None:
        with patch.dict(os.environ, {"VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM": "1"}):
            self.assertEqual(run_suite.go_test_package_parallelism(), 1)
        for invalid in ("0", "9", "two"):
            with self.subTest(invalid=invalid), patch.dict(os.environ, {"VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM": invalid}):
                with self.assertRaises(ValueError):
                    run_suite.go_test_package_parallelism()


class RunnerMetadataTests(unittest.TestCase):
    def test_limits_do_not_claim_all_runs_use_docker_or_publish_status(self) -> None:
        for environment in ("host-local", "docker-linux"):
            with self.subTest(environment=environment):
                result = run_suite.initial_result(environment)
                self.assertEqual(result["executionEnvironment"], environment)
                limitations = " ".join(result["limitations"])
                self.assertNotIn("Docker is the Linux execution environment", limitations)
                self.assertIn("does not schedule PR jobs or publish GitHub status checks", limitations)


class ProductSourceCopyTests(unittest.TestCase):
    def test_copies_root_product_inputs_without_archives_or_caches(self) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary) / "repository"
            root.mkdir()
            for relative in run_suite.SOURCE_FILES:
                path = root / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("fixture\n", encoding="utf-8")
            for relative in run_suite.SOURCE_DIRS:
                path = root / relative
                path.mkdir(parents=True, exist_ok=True)
                (path / "product-input.txt").write_text("fixture\n", encoding="utf-8")
            for relative in (
                ".github/scripts/__pycache__/native_qa.cpython-312.pyc",
                "tests/node_modules/dependency/index.js",
                "tests/compiled.pyc",
                "docs/verification/old-run.json",
                "build/workspaces/game-ui/internal/stale.go",
            ):
                path = root / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("must stay out\n", encoding="utf-8")

            destination = Path(temporary) / "source-copy"
            with patch.object(run_suite, "SOURCE", root):
                run_suite.copy_product_source(destination)

            self.assertTrue((destination / "internal/product-input.txt").is_file())
            self.assertTrue((destination / "build/qa-prefab-workshop/product-input.txt").is_file())
            self.assertFalse((destination / "docs").exists())
            self.assertFalse((destination / "build/workspaces/game-ui").exists())
            self.assertFalse(any("__pycache__" in path.parts or path.suffix == ".pyc" or "node_modules" in path.parts
                                 for path in destination.rglob("*")))


if __name__ == "__main__":
    unittest.main()
