#!/usr/bin/env python3
"""Build and test an unpublished native package on hosted Cloud runners.

The checked-out legacy helpers/templates are immutable. Only package_release's
physical source copy receives new binaries and byte-for-byte QA fixtures. All
subprocess output, commands, exit codes, input hashes, and failures are retained.
No test assertions or in-test deadlines are changed by this driver.
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import json
import os
from pathlib import Path, PurePosixPath, PureWindowsPath
import re
import shutil
import signal
import stat
import subprocess
import sys
import tarfile
import time
import traceback
import urllib.request

VERSION = "1.18.1"
BUILD = "20"
GO_VERSION = "go1.26.11"
MINGW_NAME = "llvm-mingw-20261117-ucrt-macos-universal.tar.xz"
MINGW_URL = "https://github.com/mstorsjo/llvm-mingw/releases/download/20261117/" + MINGW_NAME
MINGW_SHA256 = "98d340bbb8d46b09ad6886ffba88bd9d5415e131c316de48e6bd7647377446aa"
DEVELOPMENT = Path(".")
GENERATED = frozenset(
    ["native/bin/macos/" + name for name in ("studio", "metal", "opengl")]
    + [f"native/bin/windows-{arch}/{name}.exe"
       for arch in ("amd64", "arm64") for name in ("studio", "d3d11", "opengl")]
    + [f"native/bin/{folder}/preview-protocol" for folder in ("macos", "windows-amd64", "windows-arm64")]
    + ["internal/gamebundle/assets/" + name for name in (
        "macos-universal.zip", "windows-amd64.exe.gz", "windows-arm64.exe.gz",
        "capabilities.json", "SHA256SUMS.txt")]
    + [f"icon_windows_{arch}.syso" for arch in ("amd64", "arm64")]
)
PYTHON_SUITES = (
    "packaging_workflow", "windows_version_resources", "game_ui_package_fixture",
    "native_export_cli_fixture", "native_release_export_fixture",
    "native_pipe_fixture", "native_pipe_runtime_fixture", "release_capabilities",
    "native_project_save_model", "native_savegame_slots_model", "native_collection_action_model",
    "native_state_machine_version", "native_state_machine_validation", "native_state_machine_model",
    "native_state_machine_editor", "native_scene_hierarchy", "native_prefab_capture_state_machine",
    "native_png_asset_library_wiring", "native_game_ui_dialogue_branch_graph_source",
    "native_wav_asset_library_wiring",
    "native_game_ui_dialogue_flow_overview_source",
    "native_game_ui_quest_data_source",
    "native_gameplay_pointer_interaction",
    "native_audio_runtime",
    "native_audio_streaming",
    "native_audio_mixer",
    "native_viewer_pbr_contract",
    "native_viewport_alpha",
    "native_viewport_alpha_source",
    "native_directional_shadow_source", "native_directional_shadow_cpu",
    "native_mesh_thumbnail",
    "native_player_window_settings",
    "native_player_window_settings_source",
    "native_project_release_model",
    "prefab_workshop_example",
)
# These CPU paths use the native test executable for engine child/jobs; they
# need neither a desktop window nor a GPU. Run on the current host architecture
# after package validation, independently of the ARM64 compile-only check.
VISIT_HISTORY_GO_ARGS = (
    "go", "test", "-json", "-count=1", "-p", "1", "-timeout=45m",
    "-run", "^Test(Capture|VisitHistory)", "./internal/enginewire",
    "./internal/enginechild", "./internal/enginehost", "./internal/studio",
)
# Run the compiled-source continuation consumer in the host's actual Goja VM,
# separately from visit-history transport and from Linux's full Go suite.
BEHAVIOR_CHECKPOINT_GO_ARGS = (
    "go", "test", "-json", "-count=1", "-p", "1", "-timeout=45m",
    "-run", "^TestSavegameBehaviorCheckpointActualCompiledGoja$", "./internal/studio",
)
FIXTURE_PLANS = (
    ("internal/gamebundle/assets/macos-universal.zip",
     "internal/studio/testdata/native-release/macos-universal.zip", "copy"),
    *((f"internal/gamebundle/assets/windows-{arch}.exe.gz", target, "gzip-decompress")
      for arch in ("amd64", "arm64") for target in (
          f"internal/studio/testdata/native-release/windows-{arch}.exe",
          f"internal/gamebundle/testdata/windows-resources/windows-{arch}.exe")),
)


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(path):
    h = hashlib.sha256()
    with Path(path).open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def record(path):
    path = Path(path)
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode), f"not a regular file: {path}")
    return {"sha256": digest(path), "mode": stat.S_IMODE(info.st_mode), "bytes": info.st_size}


def write_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def safe_relative(value):
    require(isinstance(value, str), f"non-string relative path: {value!r}")
    path = PurePosixPath(value)
    windows = PureWindowsPath(value)
    require(value and not path.is_absolute() and not windows.drive and not windows.root
            and ":" not in value and "\\" not in value and not any(ord(c) < 32 for c in value)
            and all(p not in ("", ".", "..") for p in value.split("/")),
            f"unsafe relative path: {value!r}")
    return path


def source_files(root, reader=record):
    """The packager's immutable input namespace, excluding its build outputs."""
    result = {}
    for folder, directories, files in os.walk(root, followlinks=False):
        base = Path(folder)
        for name in directories:
            require(not (base / name).is_symlink(), f"linked directory: {base / name}")
        if base == root:
            directories[:] = [n for n in directories if n not in ("build", "release")]
        for name in files:
            path = base / name
            result[path.relative_to(root).as_posix()] = reader(path)
    return result


def validate_package(package, commit, *, with_fixtures=False, mode_manifest=None):
    """Verify the original-input -> allowed-generation -> fixture provenance chain."""
    package = Path(package)
    def read_record(path):
        actual = record(path)
        if mode_manifest is not None:
            # Windows retains contents, but not POSIX permission bits. Those
            # were checked against each tar header during extraction.
            archived = mode_manifest["files"].get(Path(path).relative_to(package).as_posix())
            require(archived is not None and actual["sha256"] == archived["sha256"]
                    and actual["bytes"] == archived["bytes"], "restored file differs from archive manifest")
            actual["mode"] = archived["mode"]
        return actual
    revision = json.loads((package / "source-revision.json").read_text(encoding="utf-8"))
    require(revision["commit"] == commit, "package source commit differs from requested commit")
    require(revision["qa_version"] == VERSION and revision["qa_build"] == BUILD,
            "unexpected unpublished QA identity")
    before = json.loads((package / "source-inputs.json").read_text(encoding="utf-8"))
    provenance = json.loads((package / "provenance.json").read_text(encoding="utf-8"))
    require(provenance.get("status") == "READY_STATIC_VERIFIED", "native package did not pass static verification")
    require(provenance.get("sourceUnchanged") is True, "packager modified original inputs")
    require(provenance.get("sourceInputs") == before, "packager input manifests disagree")
    require(provenance.get("version") == VERSION and str(provenance.get("build")) == BUILD,
            "packager identity differs from QA identity")
    require(provenance.get("steps") and all(s.get("status") == "PASS" for s in provenance["steps"])
            and provenance["steps"][-1]["name"] == "static-verification", "incomplete packaging steps")
    generated = provenance.get("generatedCopiedInputs", {})
    require(set(generated) == GENERATED, "unexpected generated package input set")
    require(GENERATED <= before.keys(), "generated inputs missing from original manifest")
    expected = dict(before)
    expected.update(generated)
    if with_fixtures:
        fixtures = json.loads((package / "fixtures.json").read_text(encoding="utf-8"))
        require(fixtures["commit"] == commit, "fixture source commit mismatch")
        plans = {target: (source, transform) for source, target, transform in FIXTURE_PLANS}
        require(set(fixtures["files"]) == plans.keys(), "expected all five native/PE fixtures, with no extras")
        for name, entry in fixtures["files"].items():
            safe_relative(name)
            require((entry["source"], entry["transform"]) == plans[name], "fixture source/transform mapping mismatch")
            require(name not in expected, "fixture overwrites a packaging input")
            expected[name] = entry["output"]
            source = package / "source-copy" / safe_relative(entry["source"])
            require(read_record(source) == entry["source_record"], "fixture source bytes changed")
            raw = source.read_bytes()
            if entry["transform"] == "gzip-decompress":
                raw = gzip.decompress(raw)
            else:
                require(entry["transform"] == "copy", "unknown fixture transform")
            require(entry["output"] == {"sha256": hashlib.sha256(raw).hexdigest(), "bytes": len(raw), "mode": 0o644},
                    "fixture bytes do not come from the verified template")
    for name in expected:
        safe_relative(name)
    require(source_files(package / "source-copy", read_record) == expected,
            "packaged source, generated binaries, or fixtures changed")
    for name, entry in provenance.get("artifacts", {}).items():
        safe_relative(name)
        require(read_record(package / name) == entry, f"packaged artifact changed: {name}")
    return provenance


def prepare_fixtures(package, commit):
    package = Path(package)
    validate_package(package, commit)
    root = package / "source-copy"
    result = {"commit": commit, "scope": "Exact bytes from statically verified current-source templates", "files": {}}
    for source, target, transform in FIXTURE_PLANS:
        destination = root / target
        require(not destination.exists(), f"refusing to replace fixture: {destination}")
        raw = (root / source).read_bytes()
        if transform == "gzip-decompress":
            raw = gzip.decompress(raw)
        destination.parent.mkdir(parents=True, exist_ok=True)
        with destination.open("xb") as stream:
            stream.write(raw)
        destination.chmod(0o644)
        result["files"][target] = {"source": source, "source_record": record(root / source),
                                    "transform": transform, "output": record(destination)}
    write_json(package / "fixtures.json", result)
    validate_package(package, commit, with_fixtures=True)
    return result


def bundle_package(package, directory, commit):
    package, directory = Path(package), Path(directory)
    validate_package(package, commit, with_fixtures=True)
    directory.mkdir(parents=True, exist_ok=True)
    files = {}
    for folder, directories, names in os.walk(package, followlinks=False):
        base = Path(folder)
        for name in directories:
            require(not (base / name).is_symlink(), f"linked artifact directory: {base / name}")
        if base == package:
            directories[:] = [n for n in directories if n not in ("cache", "tmp")]
        if base == package / "source-copy":
            directories[:] = [n for n in directories if n != "build"]
        for name in names:
            path = base / name
            files[path.relative_to(package).as_posix()] = record(path)
    archive = directory / "native-package.tar.gz"
    require(not archive.exists(), "refusing to replace a prior native package archive")
    with tarfile.open(archive, "w:gz", format=tarfile.PAX_FORMAT) as tar:
        for name in sorted(files):
            tar.add(package / name, arcname=name, recursive=False)
    manifest = {"format": 1, "commit": commit, "qa_version": VERSION, "qa_build": BUILD,
                "scope": "Unpublished Cloud QA; no official release or GUI/GPU acceptance",
                "archive_sha256": digest(archive), "files": files}
    write_json(directory / "bundle-manifest.json", manifest)
    return manifest


def restore_package(directory, package, commit):
    directory, package = Path(directory), Path(package)
    manifest = json.loads((directory / "bundle-manifest.json").read_text(encoding="utf-8"))
    require(manifest.get("format") == 1 and manifest["commit"] == commit, "artifact source commit mismatch")
    require(manifest["qa_version"] == VERSION and manifest["qa_build"] == BUILD, "artifact QA identity mismatch")
    archive = directory / "native-package.tar.gz"
    require(digest(archive) == manifest["archive_sha256"], "artifact archive SHA256 mismatch")
    expected = manifest["files"]
    for name in expected:
        safe_relative(name)
    require(not package.exists(), "restore destination must be new")
    package.mkdir(parents=True)
    seen = set()
    with tarfile.open(archive, "r:gz") as tar:
        for member in tar:
            name = member.name
            safe_relative(name)
            require(member.isfile() and name in expected and name not in seen,
                    f"unexpected, duplicate, or nonregular archive member: {name}")
            entry = expected[name]
            require(member.size == entry["bytes"] and stat.S_IMODE(member.mode) == entry["mode"],
                    f"archive metadata mismatch: {name}")
            destination = package / name
            destination.parent.mkdir(parents=True, exist_ok=True)
            with tar.extractfile(member) as source, destination.open("xb") as output:
                shutil.copyfileobj(source, output)
            destination.chmod(entry["mode"])
            require(digest(destination) == entry["sha256"], f"archive member SHA256 mismatch: {name}")
            seen.add(name)
    require(seen == expected.keys(), "archive file set differs from manifest")
    # Windows does not retain POSIX mode bits. Verify bytes everywhere, then use
    # the recorded POSIX modes only for the packager provenance comparison.
    validate_package(package, commit, with_fixtures=True, mode_manifest=manifest if os.name == "nt" else None)
    return manifest


class Runner:
    def __init__(self, state, commit):
        require(re.fullmatch(r"[0-9a-f]{40}", commit), "expected exact 40-character source commit")
        self.state = Path(state).resolve()
        self.commit = commit
        self.evidence = self.state / "evidence"
        self.evidence.mkdir(parents=True, exist_ok=True)
        self.results_path = self.evidence / "commands.json"
        self.results = json.loads(self.results_path.read_text(encoding="utf-8")) if self.results_path.exists() else []
        self.package = self.state / "package"
        self.copy = self.package / "source-copy"
        self.env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1", PYTHONUTF8="1", GOWORK="off", GOENV="off",
                        GOTOOLCHAIN="local", GOFLAGS="", GOCACHE=str(self.package / "cache/go-build"))

    def run(self, name, argv, *, cwd=None, env=None, timeout=3000, check=True):
        require(re.fullmatch(r"[a-z0-9-]+", name), "unsafe command label")
        require(not any(x["name"] == name for x in self.results), "command label already used")
        argv = [str(v) for v in argv]
        cwd = Path(cwd or self.copy)
        settings = dict(self.env, **(env or {}))
        stdout, stderr = self.evidence / (name + ".stdout.log"), self.evidence / (name + ".stderr.log")
        item = {"name": name, "command": argv, "cwd": str(cwd), "commit": self.commit,
                "started_unix": time.time(), "status": "RUNNING", "stdout": str(stdout), "stderr": str(stderr),
                "env": {k: settings[k] for k in ("GOCACHE", "GOMODCACHE", "GOWORK", "GOENV", "GOTOOLCHAIN",
                        "GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "DEVELOPER_DIR", "LLVM_MINGW_BIN") if k in settings}}
        self.results.append(item)
        write_json(self.results_path, self.results)
        print(f"Running {name}; raw logs: {stdout}, {stderr}", flush=True)
        started = time.monotonic()
        try:
            with stdout.open("xb") as out, stderr.open("xb") as err:
                process = subprocess.Popen(argv, cwd=cwd, env=settings, stdout=out, stderr=err,
                                           start_new_session=os.name != "nt")
                try:
                    item["exit_code"] = process.wait(timeout=timeout)
                except subprocess.TimeoutExpired:
                    item["timed_out"] = True
                    if os.name == "nt":
                        subprocess.run(["taskkill", "/PID", str(process.pid), "/T", "/F"], stdout=out, stderr=err, check=False)
                    else:
                        os.killpg(process.pid, signal.SIGKILL)
                    process.wait()
                    item["exit_code"] = 124
            item["status"] = "PASS" if item["exit_code"] == 0 else "FAIL"
        except BaseException as error:
            item.update(status="FAIL", error=repr(error))
            raise
        finally:
            item["elapsed_seconds"] = round(time.monotonic() - started, 3)
            item["logs"] = {p.name: record(p) for p in (stdout, stderr) if p.exists()}
            write_json(self.results_path, self.results)
        if check and item["status"] != "PASS":
            raise RuntimeError(f"{name} failed: exit {item['exit_code']}; see retained raw logs")
        return item["exit_code"]

    def finish_checks(self, scope):
        failed = [x["name"] for x in self.results if x["status"] != "PASS"]
        write_json(self.evidence / "result.json", {
            "commit": self.commit, "qa_version": VERSION, "qa_build": BUILD,
            "status": "FAIL" if failed else "PASS", "scope": scope, "failed_commands": failed,
            "limitations": ["No GUI/GPU, supported-device, publisher-signing, notarization or official release claim.",
                            "Windows ARM64 is compile/static verification only."]})
        if failed:
            raise RuntimeError("checks failed: " + ", ".join(failed))


def download_mingw(runner):
    tools = runner.state / "toolchains"
    tools.mkdir()
    archive = tools / MINGW_NAME
    with urllib.request.urlopen(MINGW_URL, timeout=120) as source, archive.open("xb") as out:
        shutil.copyfileobj(source, out)
    downloaded = record(archive)
    write_json(runner.evidence / "llvm-mingw-download.json", {"url": MINGW_URL, "expected_sha256": MINGW_SHA256, **downloaded})
    require(downloaded["sha256"] == MINGW_SHA256, "LLVM-MinGW download SHA256 mismatch")
    # Python's data filter rejects escaping symlinks and special files while
    # allowing the toolchain's ordinary in-tree compiler aliases.
    with tarfile.open(archive, "r:xz") as tar:
        tar.extractall(tools, filter="data")
    binary = tools / MINGW_NAME.removesuffix(".tar.xz") / "bin"
    for prefix in ("x86_64", "aarch64"):
        for tool in ("clang", "clang++", "windres"):
            require((binary / f"{prefix}-w64-mingw32-{tool}").is_file(), "LLVM-MinGW tool missing")
    runner.env["LLVM_MINGW_BIN"] = str(binary)


def build(runner, repository):
    require(sys.platform == "darwin", "native packaging requires the hosted macOS runner")
    repository = Path(repository).resolve()
    source = repository / DEVELOPMENT
    runner.run("checkout-head", ["git", "rev-parse", "HEAD"], cwd=repository)
    require((runner.evidence / "checkout-head.stdout.log").read_text(encoding="utf-8").strip() == runner.commit,
            "checkout HEAD is not the requested PR head SHA")
    runner.run("go-version", ["go", "version"], cwd=repository)
    require(f"go version {GO_VERSION} " in (runner.evidence / "go-version.stdout.log").read_text(encoding="utf-8"), "unexpected Go toolchain")
    runner.run("python-version", [sys.executable, "--version"], cwd=repository)
    runner.run("disk-before", ["df", "-h", str(runner.state)], cwd=repository)
    download_mingw(runner)
    runner.run("package-release", [sys.executable, "-B", "tools/package_release.py", "--output", runner.package,
                                  "--version", VERSION, "--build", BUILD], cwd=source, timeout=5400)
    write_json(runner.package / "source-revision.json", {"commit": runner.commit, "qa_version": VERSION, "qa_build": BUILD,
                                                        "scope": "Unpublished Cloud QA, not an official product release"})
    prepare_fixtures(runner.package, runner.commit)
    bundle_package(runner.package, runner.state / "bundle", runner.commit)
    runner.run("checkout-after", ["git", "status", "--porcelain", "--untracked-files=all"], cwd=repository)
    require(not (runner.evidence / "checkout-after.stdout.log").read_text(encoding="utf-8").strip(), "native build modified original checkout")
    if os.environ.get("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as stream:
            stream.write("package_ready=true\n")


def macos_checks(runner):
    validate_package(runner.package, runner.commit, with_fixtures=True)
    tests = ("TestNativeExportCLIRealExporterAllTargets", "TestNativeReleaseAllTargetsSettingsAndPayload",
             "TestPrefabExportsCompileAuthoringWithoutChangingSource", "TestNativeMacBundleSignature",
             "TestNativeReleaseMacCustomIconResourceSeal", "TestNativeMacArchiveNamesAndContents",
             "TestNativeExportTargets", "TestBrandWindowsPlayerActualTemplates")
    runner.run("macos-native-go", ["go", "test", "-json", "-count=1", "-p", "1", "-timeout=45m",
                                  "-run", "^(" + "|".join(tests) + ")$", "./internal/studio", "./internal/gamebundle"], check=False)
    runner.run("macos-visit-history", VISIT_HISTORY_GO_ARGS, check=False)
    runner.run("macos-behavior-checkpoint", BEHAVIOR_CHECKPOINT_GO_ARGS, check=False)
    editor = runner.copy / "release/Vibereal Studio.app/Contents/Helpers/ViberealHost"
    acceptance = runner.state / "acceptance"
    acceptance.mkdir(exist_ok=True)
    plans = [
        ("macos-native-export-cli", "native_export_cli.py", ["--editor", editor, "--output", acceptance / "cli"]),
        ("macos-native-release-export", "native_release_export.py", ["--editor", editor, "--templates", runner.copy / "internal/gamebundle/assets",
            "--output", acceptance / "release", "--engine-version", VERSION, "--engine-build", BUILD]),
        ("macos-native-export-io", "native_export_cli_io.py", ["--editor", editor, "--project", runner.copy / "examples/Portal-Trail.vibereal.json",
            "--output", acceptance / "cli-io"]),
        ("macos-game-ui-admission", "game_ui_package.py", ["--editor", editor, "--template", runner.copy / "internal/gamebundle/assets/macos-universal.zip",
            "--output", acceptance / "ui-admission"]),
    ]
    for name, script, args in plans:
        runner.run(name, [sys.executable, "-B", "tests/" + script, *args], check=False)
    validate_package(runner.package, runner.commit, with_fixtures=True)
    runner.finish_checks("macOS package, signatures, all-target artifact checks, capture/visit-history CPU execution and actual native CPU/CLI acceptance")


def linux_checks(runner, artifacts):
    manifest = restore_package(artifacts, runner.package, runner.commit)
    write_json(runner.evidence / "package-manifest.json", manifest)
    runner.run("go-version", ["go", "version"])
    runner.run("python-version", [sys.executable, "--version"])
    runner.run("node-version", ["node", "--version"])
    runner.run("go-mod-download", ["go", "mod", "download"])
    runner.run("go-mod-verify", ["go", "mod", "verify"])
    for name, flags in (("go-normal", []), ("go-gameplayer", ["-tags=gameplayer"]), ("go-race", ["-race"])):
        runner.run(name, ["go", "test", *flags, "-json", "-count=1", "-p", "1", "-timeout=45m", "./..."], check=False)
    runner.run("go-vet", ["go", "vet", "./..."], check=False)
    runner.run("node", ["node", "--test", *sorted(str(p.relative_to(runner.copy)) for p in (runner.copy / "tests").glob("*.test.cjs"))], check=False)
    for suite in PYTHON_SUITES:
        runner.run("python-" + suite.replace("_", "-"), [sys.executable, "-B", f"tests/{suite}.py"], check=False)
    validate_package(runner.package, runner.commit, with_fixtures=True)
    runner.finish_checks("Linux full Go normal/gameplayer/race/vet, full Node suite and Python fixture/contract suites using current native artifacts")


def windows_checks(runner, artifacts):
    manifest = restore_package(artifacts, runner.package, runner.commit)
    write_json(runner.evidence / "package-manifest.json", manifest)
    runner.run("go-version", ["go", "version"])
    runner.run("python-version", [sys.executable, "--version"])
    runner.run("go-mod-download", ["go", "mod", "download"])
    runner.run("go-mod-verify", ["go", "mod", "verify"])
    runner.run("windows-savegame", ["go", "test", "-json", "-count=1", "-timeout=45m", "./internal/savegame"], check=False)
    runner.run("windows-savegame-arm64-compile", ["go", "test", "-c", "-o", runner.evidence / "savegame-windows-arm64.test.exe",
               "./internal/savegame"], env={"GOOS": "windows", "GOARCH": "arm64", "CGO_ENABLED": "0"}, check=False)
    runner.run("windows-visit-history", VISIT_HISTORY_GO_ARGS, check=False)
    runner.run("windows-behavior-checkpoint", BEHAVIOR_CHECKPOINT_GO_ARGS, check=False)
    editor = runner.copy / "release/Vibereal-Studio-Windows-x64.exe"
    for script in ("native_pipe", "levels_pipe", "desktop_transport"):
        runner.run("windows-" + script.replace("_", "-"), [sys.executable, "-B", f"tests/{script}.py", editor], check=False)
    acceptance = runner.state / "acceptance"
    acceptance.mkdir(exist_ok=True)
    runner.run("windows-native-export-cli", [sys.executable, "-B", "tests/native_export_cli.py", "--editor", editor,
               "--output", acceptance / "cli"], check=False)
    runner.run("windows-native-export-io", [sys.executable, "-B", "tests/native_export_cli_io.py", "--editor", editor,
               "--project", runner.copy / "examples/Portal-Trail.vibereal.json", "--output", acceptance / "cli-io"], check=False)
    for name, entry in manifest["files"].items():
        require(digest(runner.package / name) == entry["sha256"], f"Windows checks changed package input: {name}")
    runner.finish_checks("Actual Windows x64 savegame/host/capture/visit-history/CLI execution; Windows ARM64 compilation and macOS-produced PE static verification only")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("build", "macos", "linux", "windows"))
    parser.add_argument("--state", type=Path, required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--repository", type=Path)
    parser.add_argument("--artifacts", type=Path)
    args = parser.parse_args(argv)
    runner = Runner(args.state, args.commit)
    try:
        if args.mode == "build":
            require(args.repository is not None, "build needs --repository")
            build(runner, args.repository)
        elif args.mode == "macos":
            macos_checks(runner)
        else:
            require(args.artifacts is not None, "dependent checks need --artifacts")
            (linux_checks if args.mode == "linux" else windows_checks)(runner, args.artifacts)
    except BaseException as error:
        write_json(runner.evidence / (args.mode + "-failure.json"), {
            "commit": args.commit, "status": "FAIL", "error": repr(error), "traceback": traceback.format_exc()})
        print(traceback.format_exc(), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
