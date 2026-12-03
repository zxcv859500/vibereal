"""CPU-only regression tests for CI provenance guards and command orchestration."""
import gzip
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest import mock

import native_qa as qa

COMMIT = "a" * 40


class ProvenanceTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.base = Path(self.temporary.name)
        self.package = self.base / "package"
        self.root = self.package / "source-copy"
        self.root.mkdir(parents=True)
        for name in qa.GENERATED:
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            raw = ("synthetic orchestration fixture: " + name).encode()
            path.write_bytes(gzip.compress(raw, mtime=0) if name.endswith(".exe.gz") else raw)
            path.chmod(0o755 if name.startswith("native/bin/macos/") else 0o644)
        (self.root / "immutable.go").write_text("package immutable\n")
        before = qa.source_files(self.root)
        qa.write_json(self.package / "source-inputs.json", before)
        (self.root / "release").mkdir()
        (self.root / "release/product.exe").write_bytes(b"synthetic product")
        self.provenance = {
            "status": "READY_STATIC_VERIFIED", "sourceUnchanged": True,
            "sourceInputs": before, "version": qa.VERSION, "build": qa.BUILD,
            "steps": [{"name": "static-verification", "status": "PASS"}],
            "generatedCopiedInputs": {n: qa.record(self.root / n) for n in qa.GENERATED},
            "artifacts": {"source-inputs.json": qa.record(self.package / "source-inputs.json"),
                          "source-copy/release/product.exe": qa.record(self.root / "release/product.exe")},
        }
        self.write_provenance()
        qa.write_json(self.package / "source-revision.json", {
            "commit": COMMIT, "qa_version": qa.VERSION, "qa_build": qa.BUILD})

    def write_provenance(self):
        qa.write_json(self.package / "provenance.json", self.provenance)

    def bundle(self):
        qa.prepare_fixtures(self.package, COMMIT)
        return qa.bundle_package(self.package, self.base / "bundle", COMMIT)

    def test_copy_and_decompressed_fixtures_are_bound_to_exact_generated_bytes(self):
        result = qa.prepare_fixtures(self.package, COMMIT)
        self.assertEqual(len(result["files"]), 5)
        for name, entry in result["files"].items():
            original = (self.root / entry["source"]).read_bytes()
            if entry["transform"] == "gzip-decompress":
                original = gzip.decompress(original)
            self.assertEqual((self.root / name).read_bytes(), original)
        qa.validate_package(self.package, COMMIT, with_fixtures=True)

    def test_changed_source_and_extra_file_rejected_before_fixture_preparation(self):
        path = self.root / "immutable.go"
        original = path.read_bytes()
        path.write_text("package changed\n")
        with self.assertRaisesRegex(ValueError, "packaged source"):
            qa.prepare_fixtures(self.package, COMMIT)
        path.write_bytes(original)
        (self.root / "untracked.go").write_text("package untracked\n")
        with self.assertRaisesRegex(ValueError, "packaged source"):
            qa.validate_package(self.package, COMMIT)

    def test_generated_binary_change_rejected(self):
        (self.root / "native/bin/macos/studio").write_bytes(b"different binary")
        with self.assertRaisesRegex(ValueError, "packaged source"):
            qa.validate_package(self.package, COMMIT)

    def test_failed_or_incomplete_packaging_never_prepares_fixtures(self):
        self.provenance["status"] = "FAILED"
        self.write_provenance()
        with self.assertRaisesRegex(ValueError, "static verification"):
            qa.prepare_fixtures(self.package, COMMIT)
        self.provenance["status"] = "READY_STATIC_VERIFIED"
        self.provenance["steps"][0]["status"] = "FAIL"
        self.write_provenance()
        with self.assertRaisesRegex(ValueError, "incomplete packaging"):
            qa.prepare_fixtures(self.package, COMMIT)
        self.assertFalse((self.root / "internal/studio/testdata").exists())

    def test_source_commit_and_qa_identity_must_match(self):
        with self.assertRaisesRegex(ValueError, "commit"):
            qa.validate_package(self.package, "b" * 40)
        self.provenance["version"] = "1.13.0"
        self.write_provenance()
        with self.assertRaisesRegex(ValueError, "identity"):
            qa.validate_package(self.package, COMMIT)

    def test_fixture_edit_and_existing_fixture_are_rejected(self):
        qa.prepare_fixtures(self.package, COMMIT)
        target = self.root / "internal/studio/testdata/native-release/windows-amd64.exe"
        target.write_bytes(b"edited fixture")
        with self.assertRaisesRegex(ValueError, "packaged source"):
            qa.validate_package(self.package, COMMIT, with_fixtures=True)
        with self.assertRaises(ValueError):
            qa.prepare_fixtures(self.package, COMMIT)

    def test_empty_or_missing_fixture_manifest_cannot_hide_skipped_actual_pe_tests(self):
        fixtures = qa.prepare_fixtures(self.package, COMMIT)
        original = dict(fixtures["files"])
        for files in ({}, {name: entry for name, entry in original.items() if "windows-resources/windows-amd64" not in name}):
            with self.subTest(files=list(files)):
                fixtures["files"] = files
                qa.write_json(self.package / "fixtures.json", fixtures)
                with self.assertRaisesRegex(ValueError, "all five"):
                    qa.validate_package(self.package, COMMIT, with_fixtures=True)

    def test_fixture_mapping_and_transformed_size_are_checked(self):
        fixtures = qa.prepare_fixtures(self.package, COMMIT)
        entry = fixtures["files"]["internal/studio/testdata/native-release/windows-amd64.exe"]
        entry["source"] = "internal/gamebundle/assets/windows-arm64.exe.gz"
        qa.write_json(self.package / "fixtures.json", fixtures)
        with self.assertRaisesRegex(ValueError, "mapping mismatch"):
            qa.validate_package(self.package, COMMIT, with_fixtures=True)
        entry["source"] = "internal/gamebundle/assets/windows-amd64.exe.gz"
        entry["output"]["bytes"] += 1
        qa.write_json(self.package / "fixtures.json", fixtures)
        with self.assertRaisesRegex(ValueError, "verified template"):
            qa.validate_package(self.package, COMMIT, with_fixtures=True)

    def test_paths_reject_windows_drives_ads_unc_and_parent_escapes(self):
        for name in ("C:/escape", "C:escape", "file:stream", "//server/share", "\\\\server\\share", "../escape", "/absolute", "null\x00byte"):
            with self.subTest(path=name), self.assertRaises(ValueError):
                qa.safe_relative(name)
        self.assertEqual(str(qa.safe_relative("examples/assets/정원 의자.obj")), "examples/assets/정원 의자.obj")

    def test_symlinks_are_not_treated_as_packaged_inputs(self):
        target = self.root / "immutable.go"
        target.unlink()
        target.symlink_to(self.root / "native/bin/macos/studio")
        with self.assertRaisesRegex(ValueError, "regular file"):
            qa.validate_package(self.package, COMMIT)

    def test_tar_round_trip_preserves_modes_and_excludes_caches_and_objects(self):
        for name in ("cache/go-build/cached", "tmp/temporary", "source-copy/build/native/object.o"):
            path = self.package / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(b"regenerable")
        manifest = self.bundle()
        self.assertFalse(any(n.startswith(("cache/", "tmp/", "source-copy/build/")) for n in manifest["files"]))
        restored = self.base / "restored"
        qa.restore_package(self.base / "bundle", restored, COMMIT)
        self.assertEqual(qa.record(restored / "source-copy/native/bin/macos/studio")["mode"], 0o755)
        self.assertEqual((restored / "source-copy/release/product.exe").read_bytes(), b"synthetic product")

    def test_archive_and_fixture_sha_mismatch_rejected(self):
        self.bundle()
        archive = self.base / "bundle/native-package.tar.gz"
        with archive.open("ab") as stream:
            stream.write(b"corrupted")
        with self.assertRaisesRegex(ValueError, "archive SHA256"):
            qa.restore_package(self.base / "bundle", self.base / "restored", COMMIT)
        self.assertFalse((self.base / "restored").exists())

    def test_archive_traversal_and_duplicate_members_rejected(self):
        manifest = self.bundle()
        archive = self.base / "bundle/native-package.tar.gz"
        for kind in ("traversal", "duplicate"):
            with tarfile.open(archive, "w:gz") as tar:
                name = "../outside" if kind == "traversal" else "source-copy/immutable.go"
                data = b"package immutable\n"
                info = tarfile.TarInfo(name)
                info.size, info.mode = len(data), 0o644
                tar.addfile(info, io.BytesIO(data))
                if kind == "duplicate":
                    tar.addfile(info, io.BytesIO(data))
            manifest["archive_sha256"] = qa.digest(archive)
            qa.write_json(self.base / "bundle/bundle-manifest.json", manifest)
            with self.assertRaises(ValueError):
                qa.restore_package(self.base / "bundle", self.base / kind, COMMIT)
            self.assertFalse((self.base / "outside").exists())

    def test_portable_mode_comparison_still_rejects_modified_contents(self):
        manifest = self.bundle()
        (self.root / "native/bin/macos/studio").chmod(0o644)
        qa.validate_package(self.package, COMMIT, with_fixtures=True, mode_manifest=manifest)
        (self.root / "native/bin/macos/studio").write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "manifest"):
            qa.validate_package(self.package, COMMIT, with_fixtures=True, mode_manifest=manifest)

    def test_original_release_artifact_change_rejected(self):
        (self.root / "release/product.exe").write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "artifact changed"):
            qa.validate_package(self.package, COMMIT)


class NativeCheckPlanTests(unittest.TestCase):
    # Keep this literal independent of the driver's command tuple: a changed
    # regex, package set, tag or execution option must change this contract test.
    visit_command = [
        "go", "test", "-json", "-count=1", "-p", "1", "-timeout=45m",
        "-run", "^Test(Capture|VisitHistory)", "./internal/enginewire",
        "./internal/enginechild", "./internal/enginehost", "./internal/studio",
    ]
    behavior_command = [
        "go", "test", "-json", "-count=1", "-p", "1", "-timeout=45m",
        "-run", "^TestSavegameBehaviorCheckpointActualCompiledGoja$", "./internal/studio",
    ]

    def exercise_plan(self, platform, visit_exit=0, behavior_exit=0):
        with tempfile.TemporaryDirectory() as folder:
            native = {"GOOS": "darwin" if platform == "macos" else "windows",
                      "GOARCH": "arm64" if platform == "macos" else "amd64",
                      "CGO_ENABLED": "1"}
            with mock.patch.dict(qa.os.environ, native):
                runner = qa.Runner(Path(folder) / "state", COMMIT)
            runner.copy.mkdir(parents=True)
            original_env = dict(runner.env)
            calls = []

            def process(argv, **kwargs):
                calls.append({"argv": list(argv), "cwd": kwargs["cwd"], "env": dict(kwargs["env"])})
                # Exercise the real Runner log/hash/result path without invoking
                # Go, native programs, SDKs or any other external process.
                kwargs["stdout"].write(b"synthetic command stdout\n")
                kwargs["stderr"].write(b"synthetic command stderr\n")
                child = mock.Mock()
                child.wait.return_value = (visit_exit if list(argv) == self.visit_command
                                          else behavior_exit if list(argv) == self.behavior_command else 0)
                return child

            expected = [(platform + "-visit-history", self.visit_command, visit_exit),
                        (platform + "-behavior-checkpoint", self.behavior_command, behavior_exit)]
            failed = [label for label, _, exit_code in expected if exit_code]
            with mock.patch.object(qa.subprocess, "Popen", side_effect=process), \
                    mock.patch.object(qa, "validate_package") as validate, \
                    mock.patch.object(qa, "restore_package", return_value={"files": {}}) as restore:
                def run():
                    if platform == "macos":
                        qa.macos_checks(runner)
                    else:
                        qa.windows_checks(runner, Path(folder) / "artifacts")

                if failed:
                    with self.assertRaisesRegex(RuntimeError, "checks failed: " + ", ".join(failed)):
                        run()
                else:
                    run()
                if platform == "macos":
                    self.assertEqual(validate.call_args_list, [
                        mock.call(runner.package, COMMIT, with_fixtures=True),
                        mock.call(runner.package, COMMIT, with_fixtures=True),
                    ])
                    restore.assert_not_called()
                else:
                    restore.assert_called_once_with(Path(folder) / "artifacts", runner.package, COMMIT)

            records = json.loads(runner.results_path.read_text(encoding="utf-8"))
            indexes = []
            for label, command, exit_code in expected:
                entries = [entry for entry in records if entry["name"] == label]
                self.assertEqual(len(entries), 1)
                entry = entries[0]
                index = records.index(entry)
                indexes.append(index)
                self.assertEqual(entry["command"], command)
                self.assertEqual(entry["cwd"], str(runner.copy))
                self.assertEqual(entry["commit"], COMMIT)
                self.assertEqual(entry["exit_code"], exit_code)
                self.assertEqual(entry["status"], "FAIL" if exit_code else "PASS")
                self.assertEqual(calls[index]["env"], original_env)
                for key, value in native.items():
                    self.assertEqual(entry["env"][key], value)
                for stream in ("stdout", "stderr"):
                    path = Path(entry[stream])
                    self.assertEqual(path.name, label + "." + stream + ".log")
                    self.assertEqual(path.read_bytes(), ("synthetic command " + stream + "\n").encode())
                    self.assertEqual(entry["logs"][path.name], qa.record(path))
            self.assertEqual(indexes[1], indexes[0] + 1)
            self.assertEqual(runner.env, original_env)
            # check=False must retain the failure and still run later acceptance
            # commands; the final result must then fail rather than hide it.
            self.assertGreater(len(records), indexes[1] + 1)
            last = "macos-game-ui-admission" if platform == "macos" else "windows-native-export-io"
            self.assertEqual(records[-1]["name"], last)
            self.assertEqual(records[-1]["status"], "PASS")
            result = json.loads((runner.evidence / "result.json").read_text(encoding="utf-8"))
            self.assertEqual(result["status"], "FAIL" if failed else "PASS")
            self.assertEqual(result["failed_commands"], failed)
            if platform == "windows":
                arm_index = next(i for i, item in enumerate(records)
                                 if item["name"] == "windows-savegame-arm64-compile")
                self.assertLess(arm_index, indexes[0])
                for key, value in {"GOOS": "windows", "GOARCH": "arm64", "CGO_ENABLED": "0"}.items():
                    self.assertEqual(calls[arm_index]["env"][key], value)

    def test_macos_visit_history_runs_natively_and_retains_failed_command(self):
        for exit_code in (0, 37):
            with self.subTest(exit_code=exit_code):
                self.exercise_plan("macos", exit_code)

    def test_windows_visit_history_runs_natively_after_arm64_compile_and_retains_failure(self):
        for exit_code in (0, 37):
            with self.subTest(exit_code=exit_code):
                self.exercise_plan("windows", exit_code)

    def test_macos_behavior_checkpoint_runs_natively_and_retains_failed_command(self):
        for exit_code in (0, 41):
            with self.subTest(exit_code=exit_code):
                self.exercise_plan("macos", behavior_exit=exit_code)

    def test_windows_behavior_checkpoint_restores_native_env_and_retains_failure(self):
        for exit_code in (0, 41):
            with self.subTest(exit_code=exit_code):
                self.exercise_plan("windows", behavior_exit=exit_code)

    def test_visit_and_behavior_failures_are_both_retained_without_skipping_acceptance(self):
        for platform in ("macos", "windows"):
            with self.subTest(platform=platform):
                self.exercise_plan(platform, visit_exit=37, behavior_exit=41)


if __name__ == "__main__":
    unittest.main()
