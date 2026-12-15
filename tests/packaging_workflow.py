"""Filesystem/CLI guard tests only: no compiler, native product, GPU or provider.

The injected runner checks orchestration and failure policy; it is NOT evidence
that a package builds or passes the real static verifier.
"""
import contextlib
import importlib
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.dont_write_bytecode = True
TOOLS = Path(__file__).resolve().parents[1] / "tools"
sys.path.insert(0, str(TOOLS))
workflow = importlib.import_module("package_release")
release = importlib.import_module("release")


class PackagingWorkflow(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="vibereal-packaging-guards-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name).resolve()
        self.source = self.root / "source"
        self.source.mkdir()
        for folder in ("internal", "native", "web", "packaging", "tools", "tests", "examples"):
            (self.source / folder).mkdir()
        for name in workflow.REQUIRED | {
                "internal/demo.go", "internal/demo_test.go", "tests/check.cjs",
                "tests/fixtures/input.json", "examples/Game.vibereal.json",
                "examples/assets/model.obj", "internal/enginechild/testdata/input.json"}:
            self.put(self.source / name, "source:" + name)
        self.output = self.root / "new-package"

    def put(self, path, contents):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(contents, encoding="utf-8")

    def invoke(self, runner):
        with contextlib.redirect_stdout(io.StringIO()):
            return workflow.package(self.source, self.output, "1.15.0", "16", runner)

    def recording_runner(self, calls):
        def run(argv, cwd, env, log):
            calls.append(list(argv))
            log.write_text("injected orchestration test; no toolchain execution\n")
            self.assertEqual(cwd, self.output / "source-copy")
            self.assertEqual(env["GOWORK"], "off")
            self.assertEqual(env["GOFLAGS"], "")
            self.assertEqual(env["PYTHONDONTWRITEBYTECODE"], "1")
            self.assertTrue(Path(env["GOCACHE"]).is_relative_to(self.output))
            if any(Path(arg).name == "release.py" for arg in argv):
                for name in workflow.GENERATED_INPUTS:
                    self.put(cwd / name, "new build:" + name)
                self.put(cwd / "release/product.exe", "fake artifact for orchestration test")
        return run

    def test_import_is_side_effect_free(self):
        with patch.object(subprocess, "run", side_effect=AssertionError("process on import")), \
                patch.object(subprocess, "Popen", side_effect=AssertionError("process on import")), \
                patch.object(os, "chdir", side_effect=AssertionError("cwd changed on import")), \
                patch.object(Path, "mkdir", side_effect=AssertionError("directory made on import")):
            for name in ("release.py", "package_release.py", "native.py", "build_windows_desktop.py",
                         "build_game_templates.py", "windows_resources.py", "windows_installer.py"):
                runpy.run_path(str(TOOLS / name))

    def test_identity_and_cli_require_explicit_valid_metadata(self):
        self.assertEqual(release.identity("1.15.0", "16"), ("1.15.0", "16"))
        for version, build in [("1.15", "16"), ("01.15.0", "16"), ("1.15.0;echo", "16"), ("1.15.0", "0"), ("1.15.0", "16/../x")]:
            with self.subTest(version=version, build=build), self.assertRaises(ValueError):
                workflow.package(self.source, self.output, version, build, self.fail)
        for main in (workflow.main, release.main):
            with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit) as error:
                main([])
            self.assertEqual(error.exception.code, 2)
        self.assertFalse(self.output.exists())

    def test_allowlist_physical_copy_and_test_fixtures(self):
        for name in ("build/old-secret.json", "release/old.exe", ".git/config", "personal.json", "web/key.env", "tools/unrelated.py"):
            self.put(self.source / name, "excluded")
        selected = workflow.inputs(self.source)
        self.assertIn("internal/demo_test.go", selected)
        self.assertIn("tests/fixtures/input.json", selected)
        self.assertIn("internal/enginechild/testdata/input.json", selected)
        self.assertIn("internal/studio/testdata/game-ui-v1.json", selected)
        self.assertIn("examples/assets/model.obj", selected)
        self.assertNotIn("build/old-secret.json", selected)
        self.assertNotIn("tools/unrelated.py", selected)
        copied = self.root / "physical"
        workflow.physical_copy(self.source, copied, selected)
        self.assertEqual(workflow.inputs(copied), selected)
        # This fixture is read directly by the Go UI tests in a private build
        # copy; retaining only .go files makes the later package regression fail.
        self.assertEqual((copied / "internal/studio/testdata/game-ui-v1.json").read_bytes(),
                         (self.source / "internal/studio/testdata/game-ui-v1.json").read_bytes())
        for name in selected:
            old, new = (self.source / name).stat(), (copied / name).stat()
            self.assertNotEqual((old.st_dev, old.st_ino), (new.st_dev, new.st_ino))
        (copied / "main.go").write_text("copy only")
        self.assertEqual((self.source / "main.go").read_text(), "source:main.go")

    def test_linked_source_file_directory_and_hardlink_are_rejected(self):
        linked = self.source / "internal/linked.go"
        linked.symlink_to(self.source / "main.go")
        with self.assertRaises(ValueError):
            self.invoke(self.fail)
        linked.unlink()
        linked.symlink_to(self.source / "web", target_is_directory=True)
        with self.assertRaises(ValueError):
            self.invoke(self.fail)
        linked.unlink()
        os.link(self.source / "main.go", linked)
        with self.assertRaises(ValueError):
            self.invoke(self.fail)
        self.assertFalse(self.output.exists())

    def test_existing_contained_ancestor_and_linked_outputs_are_rejected(self):
        existing = self.root / "existing"
        existing.mkdir()
        sentinel = existing / "keep"
        sentinel.write_text("unchanged")
        link = self.root / "linked"
        link.symlink_to(existing, target_is_directory=True)
        for output in (existing, self.source, self.source / "build/private", self.root,
                       link / "child", self.root / "missing/child"):
            with self.subTest(output=output), self.assertRaises(ValueError):
                workflow.package(self.source, output, "1.15.0", "16", self.fail)
        self.assertEqual(sentinel.read_text(), "unchanged")

    def test_missing_required_input_does_not_reserve_output(self):
        (self.source / "icon_windows_arm64.syso").unlink()
        with self.assertRaises(ValueError):
            self.invoke(self.fail)
        self.assertFalse(self.output.exists())

    def test_source_change_during_copy_is_detected(self):
        selected = workflow.inputs(self.source)
        (self.source / "main.go").write_text("changed after inventory")
        with self.assertRaisesRegex(ValueError, "source changed while copying"):
            workflow.physical_copy(self.source, self.root / "copy", selected)

    def test_order_metadata_and_nineteen_generated_inputs(self):
        before = workflow.inputs(self.source)
        calls = []
        report = self.invoke(self.recording_runner(calls))
        self.assertEqual([step["name"] for step in report["steps"] if not step["name"].startswith("toolchain-")], [
            "viewers", "helper-macos", "helpers-windows", "templates-and-editors", "static-verification"])
        self.assertEqual(sum(step["name"].startswith("toolchain-") for step in report["steps"]), 12)
        self.assertEqual(sum("release.py" in Path(arg).name for args in calls for arg in args), 2)  # release + verify_release
        self.assertFalse(any("build_game_templates.py" in arg for args in calls for arg in args))
        self.assertEqual(len(report["generatedCopiedInputs"]), 19)
        self.assertEqual(workflow.GO_WINDOWS_RESOURCES, {"icon_windows_amd64.syso", "icon_windows_arm64.syso"})
        self.assertEqual(set(report["changedCopiedInputs"]), workflow.GENERATED_INPUTS)
        self.assertEqual(report["status"], "READY_STATIC_VERIFIED")
        self.assertTrue(report["sourceUnchanged"])
        self.assertEqual(workflow.inputs(self.source), before)
        self.assertIn("source-copy/release/product.exe", report["artifacts"])
        self.assertEqual(json.loads((self.output / "provenance.json").read_text()), report)
        self.assertIn("--version", calls[-1])
        self.assertIn("1.15.0", calls[-1])
        self.assertNotIn("--engine-version", calls[-1])  # current Go contract, never relabel old binaries
        for args in calls:
            if any(Path(arg).name in ("native.py", "build_windows_desktop.py", "release.py", "verify_release.py") for arg in args):
                self.assertEqual(args[-4:], ["--version", "1.15.0", "--build", "16"])

    def test_step_failure_keeps_log_and_blocks_reuse(self):
        calls = []
        def fail(argv, cwd, env, log):
            calls.append(argv)
            log.write_text("original diagnostic")
            if len(calls) == 3:
                raise subprocess.CalledProcessError(9, argv)
        with self.assertRaises(subprocess.CalledProcessError):
            self.invoke(fail)
        report = json.loads((self.output / "provenance.json").read_text())
        self.assertEqual(report["status"], "FAILED")
        self.assertEqual(len(calls), 3)
        self.assertEqual(len(report["failureLogs"]), 3)
        self.assertTrue(report["sourceUnchanged"])
        preserved = (self.output / "provenance.json").read_bytes()
        with self.assertRaises(ValueError):
            self.invoke(self.fail)
        self.assertEqual((self.output / "provenance.json").read_bytes(), preserved)

    def test_verifier_failure_cannot_publish_ready(self):
        calls = []
        delegate = self.recording_runner(calls)
        def fail(argv, cwd, env, log):
            delegate(argv, cwd, env, log)
            if "verify_release.py" in " ".join(argv):
                raise subprocess.CalledProcessError(1, argv)
        with self.assertRaises(subprocess.CalledProcessError):
            self.invoke(fail)
        report = json.loads((self.output / "provenance.json").read_text())
        self.assertEqual(report["status"], "FAILED")
        self.assertEqual(report["steps"][-1]["status"], "FAILED")

    def test_mutation_of_copied_code_cannot_publish_ready(self):
        calls = []
        delegate = self.recording_runner(calls)
        def mutate(argv, cwd, env, log):
            delegate(argv, cwd, env, log)
            if len(calls) == 2:
                (cwd / "main.go").write_text("unexpected compiler edit")
        with self.assertRaisesRegex(ValueError, "immutable copied inputs"):
            self.invoke(mutate)
        self.assertEqual(json.loads((self.output / "provenance.json").read_text())["status"], "FAILED")

    def test_new_copied_code_and_original_change_are_detected(self):
        selected = workflow.inputs(self.source)
        copied = self.root / "copy"
        workflow.physical_copy(self.source, copied, selected)
        self.put(copied / "internal/injected.go", "unexpected")
        with self.assertRaisesRegex(ValueError, "file list"):
            workflow.check_copy(copied, selected)
        calls = []
        delegate = self.recording_runner(calls)
        def mutate(argv, cwd, env, log):
            delegate(argv, cwd, env, log)
            (self.source / "main.go").write_text("original changed")
        with self.assertRaisesRegex(ValueError, "original packaging inputs changed"):
            self.invoke(mutate)
        report = json.loads((self.output / "provenance.json").read_text())
        self.assertFalse(report["sourceUnchanged"])

    def test_unknown_go_embed_additions_cannot_hide_behind_allowlist(self):
        for index, added in enumerate(("internal/gamebundle/assets/unexpected.bin",
                                       "native/bin/macos/unexpected", "web/unexpected.env")):
            with self.subTest(added=added):
                self.output = self.root / f"output-{index}"
                calls = []
                delegate = self.recording_runner(calls)
                def mutate(argv, cwd, env, log):
                    delegate(argv, cwd, env, log)
                    self.put(cwd / added, "untracked embedded data")
                with self.assertRaisesRegex(ValueError, "file list"):
                    self.invoke(mutate)
                self.assertEqual(json.loads((self.output / "provenance.json").read_text())["status"], "FAILED")

    def test_file_entry_rejects_change_during_hash(self):
        path = self.root / "changing"
        path.write_bytes(b"old")
        real = workflow.hashlib.sha256()
        class MutatingHash:
            def update(self, data):
                real.update(data)
                path.write_bytes(b"changed during hash")
            def hexdigest(self):
                return real.hexdigest()
        with patch.object(workflow.hashlib, "sha256", return_value=MutatingHash()), self.assertRaisesRegex(ValueError, "changed while reading"):
            workflow.file_entry(path)

    def test_release_existing_directory_precedes_template_build(self):
        occupied = self.root / "release"
        occupied.mkdir()
        self.put(occupied / "keep", "existing package")
        with patch.object(release, "RELEASE", occupied), patch.object(release.sys, "platform", "darwin"), \
                patch.object(release, "run", side_effect=AssertionError("must not build")):
            with self.assertRaises(FileExistsError):
                release.main(["--version", "1.15.0", "--build", "16"])
        self.assertEqual((occupied / "keep").read_text(), "existing package")

    def test_runner_uses_literal_argv_without_shell(self):
        log = self.root / "argv.log"
        argument = f"; touch {self.root / 'must-not-exist'} $(echo danger)"
        workflow.run_command([sys.executable, "-B", "-c", "import sys;print(sys.argv[1])", argument],
                             self.root, dict(os.environ), log)
        self.assertIn(argument, log.read_text())
        self.assertFalse((self.root / "must-not-exist").exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
