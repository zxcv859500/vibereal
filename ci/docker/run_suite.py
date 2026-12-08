#!/usr/bin/env python3
"""Run the repository's Linux CPU regression in an isolated source copy."""
from __future__ import annotations

import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import time
import traceback

SOURCE = Path(os.environ.get("VIBEREAL_DOCKER_SOURCE_ROOT", "/input"))
sys.path.insert(0, str(SOURCE / ".github/scripts"))
sys.path.insert(0, str(SOURCE / "ci/docker"))
import native_qa  # noqa: E402
import duration_profile  # noqa: E402
import artifact_identity  # noqa: E402


RESULTS = Path(os.environ.get("VIBEREAL_DOCKER_RESULTS_ROOT", "/results"))
NATIVE_ARTIFACTS = Path("/artifacts")
PACKAGE_ROOT = Path("/tmp/vibereal-native-qa/package")
WORK = Path(os.environ.get("VIBEREAL_DOCKER_WORK_ROOT", "/tmp/vibereal-game-ui"))

# Keep evidence, old QA packages, and unrelated repository documents out of
# the isolated source copy. These are the product tree and its test inputs.
SOURCE_FILES = (
    "go.mod", "go.sum", "main.go", "studio_main.go", "game_main.go", "signals_unix.go",
    "icon_windows_amd64.syso", "icon_windows_arm64.syso", "package.json", "package-lock.json",
)
SOURCE_DIRS = (
    ".github/scripts", "examples", "internal", "native", "packaging", "testdata", "tests", "tools", "web",
    "build/qa-prefab-workshop",
)


def digest(path: Path) -> str:
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(block)
    return value.hexdigest()


def write_json(path: Path, value: object) -> None:
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def copy_product_source(destination: Path) -> None:
    destination.mkdir(parents=True, exist_ok=False)
    for relative in SOURCE_FILES:
        source = SOURCE / relative
        if source.is_symlink() or not source.is_file():
            raise ValueError(f"product source file is missing or linked: {relative}")
        target = destination / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
    for relative in SOURCE_DIRS:
        source = SOURCE / relative
        if source.is_symlink() or not source.is_dir():
            raise ValueError(f"product source directory is missing or linked: {relative}")
        for path in source.rglob("*"):
            parts = path.relative_to(source).parts
            if "__pycache__" in parts or "node_modules" in parts or path.suffix == ".pyc":
                continue
            if path.is_symlink():
                raise ValueError(f"refusing linked source path: {path.relative_to(SOURCE)}")
        target = destination / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copytree(source, target, ignore=shutil.ignore_patterns("__pycache__", "*.pyc", "node_modules"))


def prepare_workspace() -> dict[str, object]:
    source = SOURCE / native_qa.DEVELOPMENT
    if not source.is_dir():
        raise FileNotFoundError(f"latest development source is missing: {source}")
    artifact_mode = os.environ.get("VIBEREAL_DOCKER_NATIVE_ARTIFACTS_MODE") == "1"
    native_package: dict[str, object] | None = None
    global WORK
    if artifact_mode:
        source_record = json.loads((RESULTS / "source.json").read_text(encoding="utf-8"))
        if source_record.get("workingTreeClean") is not True:
            raise ValueError("native QA artifacts require a clean checkout so the artifact commit identifies the tested source")
        commit = os.environ.get("SOURCE_COMMIT", "")
        if len(commit) != 40 or any(character not in "0123456789abcdef" for character in commit):
            raise ValueError("native QA artifacts require the full 40-character checkout commit")
        artifact_commit = os.environ.get("VIBEREAL_DOCKER_NATIVE_ARTIFACT_COMMIT", "")
        identity = artifact_identity.validate_artifact_identity(
            source_record.get("nativeArtifact"), commit, artifact_commit
        )
        if PACKAGE_ROOT.exists():
            raise FileExistsError(f"native QA restore destination already exists: {PACKAGE_ROOT}")
        manifest = native_qa.restore_package(NATIVE_ARTIFACTS, PACKAGE_ROOT, artifact_commit)
        WORK = PACKAGE_ROOT / "source-copy"
        if not WORK.is_dir():
            raise FileNotFoundError("verified native QA package does not contain source-copy")
        native_package = {
            "commit": artifact_commit,
            "testedCheckoutCommit": commit,
            "sourceTree": identity["checkoutTree"],
            "qaVersion": manifest["qa_version"],
            "qaBuild": manifest["qa_build"],
            "manifestSha256": digest(NATIVE_ARTIFACTS / "bundle-manifest.json"),
            "archiveSha256": manifest["archive_sha256"],
            "fileCount": len(manifest["files"]),
            "source": "verified macOS native QA package with identical Git tree",
        }
    else:
        copy_product_source(WORK)

    source_files: list[dict[str, object]] = []
    tree_hash = hashlib.sha256()
    for path in sorted((path for path in WORK.rglob("*") if path.is_file()), key=lambda item: item.as_posix()):
        relative = path.relative_to(WORK).as_posix()
        source_digest = digest(path)
        size = path.stat().st_size
        tree_hash.update(relative.encode("utf-8") + b"\0")
        tree_hash.update(str(size).encode("ascii") + b"\0")
        tree_hash.update(source_digest.encode("ascii") + b"\n")
        source_files.append({"path": relative, "bytes": size, "sha256": source_digest})
    write_json(RESULTS / "source-files.json", source_files)

    if artifact_mode:
        fixture_manifest = json.loads((PACKAGE_ROOT / "fixtures.json").read_text(encoding="utf-8"))
        fixtures = [
            {
                "source": entry["source"],
                "sourceSha256": entry["source_record"]["sha256"],
                "target": target,
                "targetSha256": entry["output"]["sha256"],
                "transform": entry["transform"],
            }
            for target, entry in sorted(fixture_manifest["files"].items())
        ]
    else:
        fixtures = []
        for relative_source, relative_target, transform in native_qa.FIXTURE_PLANS:
            source_file = WORK / relative_source
            target_file = WORK / relative_target
            if not source_file.is_file() or source_file.is_symlink():
                raise ValueError(f"fixture source is missing or not a regular file: {relative_source}")
            target_file.parent.mkdir(parents=True, exist_ok=True)
            if transform == "gzip-decompress":
                with gzip.open(source_file, "rb") as compressed, target_file.open("xb") as output:
                    shutil.copyfileobj(compressed, output)
            elif transform == "copy":
                with source_file.open("rb") as source_stream, target_file.open("xb") as output:
                    shutil.copyfileobj(source_stream, output)
            else:
                raise ValueError(f"unsupported fixture transform: {transform}")
            fixtures.append(
                {
                    "source": relative_source,
                    "sourceSha256": digest(source_file),
                    "target": relative_target,
                    "targetSha256": digest(target_file),
                    "transform": transform,
                }
            )
    result = {
        "fixtures": fixtures,
        "sourceFileCount": len(source_files),
        "sourceTreeSha256": tree_hash.hexdigest(),
    }
    if native_package is not None:
        result["nativePackage"] = native_package
    return result


class Runner:
    def __init__(self) -> None:
        self.commands: list[dict[str, object]] = []

    def run(self, name: str, argv: list[str], *, timeout: int = 2700) -> None:
        log = RESULTS / f"{name}.log"
        item: dict[str, object] = {
            "name": name,
            "command": argv,
            "startedAtUnix": time.time(),
            "status": "RUNNING",
            "log": log.name,
        }
        self.commands.append(item)
        write_json(RESULTS / "commands.json", self.commands)
        print(f"START {name}", flush=True)
        started = time.monotonic()
        timed_out = False
        try:
            with log.open("xb") as output:
                process = subprocess.Popen(
                    argv,
                    cwd=WORK,
                    stdout=output,
                    stderr=subprocess.STDOUT,
                    start_new_session=True,
                )
                try:
                    exit_code = process.wait(timeout=timeout)
                except subprocess.TimeoutExpired:
                    timed_out = True
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait()
                    exit_code = 124
            item["exitCode"] = exit_code
            item["timedOut"] = timed_out
            item["status"] = "PASS" if exit_code == 0 else "FAIL"
        except BaseException as error:
            item.update(status="FAIL", error=repr(error))
            raise
        finally:
            item["elapsedSeconds"] = round(time.monotonic() - started, 3)
            if log.exists():
                item["logBytes"] = log.stat().st_size
                item["logSha256"] = digest(log)
            write_json(RESULTS / "commands.json", self.commands)
        print(f"{item['status']} {name} ({item['elapsedSeconds']}s)", flush=True)


def go_test_package_parallelism() -> int:
    """Return the bounded number of Go test packages to run concurrently."""
    raw = os.environ.get("VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM", "2")
    try:
        value = int(raw)
    except ValueError as error:
        raise ValueError("VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM must be an integer from 1 to 8") from error
    if value < 1 or value > 8:
        raise ValueError("VIBEREAL_DOCKER_GO_TEST_PACKAGE_PARALLELISM must be an integer from 1 to 8")
    return value


def command_plan(package_parallelism: int | None = None) -> list[tuple[str, list[str]]]:
    python_suites = native_qa.PYTHON_SUITES
    tests = sorted(path.relative_to(WORK).as_posix() for path in (WORK / "tests").glob("*.test.cjs"))
    if not tests:
        raise RuntimeError("no Node test files found in the latest development source")
    if package_parallelism is None:
        package_parallelism = go_test_package_parallelism()
    if package_parallelism < 1 or package_parallelism > 8:
        raise ValueError("Go test package parallelism must be from 1 to 8")
    go_test_flags = ["-json", "-count=1", "-p", str(package_parallelism), "-timeout=45m"]
    template_fixture_skip = os.environ.get("VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES") == "1"
    if template_fixture_skip:
        # The checked-in package blobs are historical and cannot prove current
        # Mac/Windows packaging. Keep the rest of each Go suite runnable while
        # naming the exact artifact-bound integration tests omitted from this
        # Linux-only fallback. A same-tree native QA package runs them instead.
        go_test_flags += [
            "-skip",
            "^(TestBrandWindowsPlayerActualTemplates|TestNativeExportCLIRealExporterAllTargets|TestNativeReleaseAllTargetsSettingsAndPayload|TestPrefabExportsCompileAuthoringWithoutChangingSource)$",
        ]
    return [
        ("go-version", ["go", "version"]),
        ("python-version", [sys.executable, "--version"]),
        ("docker-duration-profile", [sys.executable, "-B", str(SOURCE / "ci/docker/test_duration_profile.py")]),
        ("node-version", ["node", "--version"]),
        ("go-mod-download", ["go", "mod", "download"]),
        ("go-mod-verify", ["go", "mod", "verify"]),
        ("go-editor-build", ["go", "build", "-o", os.environ.get("VIBEREAL_DOCKER_EDITOR_OUTPUT", "/tmp/vibereal-editor"), "."]),
        ("behavior-pipe", [sys.executable, "-B", "tests/behavior_pipe.py", os.environ.get("VIBEREAL_DOCKER_EDITOR_OUTPUT", "/tmp/vibereal-editor")]),
        ("go-normal", ["go", "test", *go_test_flags, "./..."]),
        ("go-gameplayer", ["go", "test", "-tags=gameplayer", *go_test_flags, "./..."]),
        ("go-race", ["go", "test", "-race", *go_test_flags, "./..."]),
        ("go-vet", ["go", "vet", "./..."]),
        ("node", ["node", "--test", *tests]),
        # Exercise the portable recovery state machine, not a platform GPU API.
        (
            "native-graphics-recovery-build",
            ["c++", "-std=c++17", "-O0", "tests/native_graphics_recovery.cpp", "-o", str(WORK / "native-graphics-recovery")],
        ),
        ("native-graphics-recovery", [str(WORK / "native-graphics-recovery")]),
        *(
            (f"python-{name.replace('_', '-')}", [sys.executable, "-B", f"tests/{name}.py"])
            for name in python_suites
        ),
    ]


def initial_result(execution_environment: str) -> dict[str, object]:
    return {
        "commit": os.environ.get("SOURCE_COMMIT", "unknown"),
        "source": ".",
        "executionEnvironment": execution_environment,
        "scope": "Linux Go normal/gameplayer/race/vet, Node tests, and Python fixture/contract tests",
        "goTestPackageParallelism": go_test_package_parallelism(),
        "status": "RUNNING",
        "limitations": [
            "Does not build or run the macOS app, Windows app, GUI, GPU, signing, or notarization.",
            "Does not perform native macOS packaging; artifact mode consumes the same-commit package built by the native QA workflow.",
            "This runner executes the provided source copy but does not schedule PR jobs or publish GitHub status checks; a separate service or host must do so.",
        ],
    }


def main() -> int:
    RESULTS.mkdir(parents=True, exist_ok=True)
    execution_environment = "host-local" if os.environ.get("VIBEREAL_DOCKER_SOURCE_ROOT") else "docker-linux"
    result = initial_result(execution_environment)
    if os.environ.get("VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES") == "1":
        result["platformTemplateFixtureMode"] = {
            "status": "EXPLICITLY_SKIPPED",
            "reason": "The checked-in Mac/Windows package blobs do not match the current source tree; no same-tree native QA package is available.",
            "goTestsSkipped": [
                "TestBrandWindowsPlayerActualTemplates",
                "TestNativeExportCLIRealExporterAllTargets",
                "TestNativeReleaseAllTargetsSettingsAndPayload",
                "TestPrefabExportsCompileAuthoringWithoutChangingSource",
            ],
            "limitation": "Mac/Windows export artifact tests require a same-tree native QA package and are not verified by this Linux-only run.",
        }
    write_json(RESULTS / "result.json", result)
    started = time.monotonic()
    try:
        result.update(prepare_workspace())
        result["toolchain"] = {
            "goExpected": native_qa.GO_VERSION,
            "python": sys.version,
            "executionEnvironment": result["executionEnvironment"],
        }
        write_json(RESULTS / "result.json", result)
        runner = Runner()
        for name, argv in command_plan(int(result["goTestPackageParallelism"])):
            runner.run(name, argv)
            if name == "go-version":
                version = (RESULTS / "go-version.log").read_text(encoding="utf-8").strip()
                if f"go version {native_qa.GO_VERSION} " not in version:
                    raise RuntimeError(f"unexpected Go toolchain: {version}")
            if name == "python-version":
                version = (RESULTS / "python-version.log").read_text(encoding="utf-8").strip()
                if not version.startswith("Python 3.12."):
                    raise RuntimeError(f"unexpected Python toolchain: {version}")
        if os.environ.get("VIBEREAL_DOCKER_NATIVE_ARTIFACTS_MODE") == "1":
            package_commit = result["nativePackage"]["commit"]
            native_qa.validate_package(PACKAGE_ROOT, package_commit, with_fixtures=True)
            result["nativePackageValidatedAfterTests"] = True
        failed = [str(command["name"]) for command in runner.commands if command["status"] != "PASS"]
        explicit_template_skips = os.environ.get("VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES") == "1"
        result.update(
            status="FAIL" if failed else ("PASS_WITH_EXPLICIT_PLATFORM_FIXTURE_SKIPS" if explicit_template_skips else "PASS"),
            elapsedSeconds=round(time.monotonic() - started, 3),
            failedCommands=failed,
            commandCount=len(runner.commands),
            commands="commands.json",
        )
    except BaseException as error:
        result.update(
            status="FAIL",
            elapsedSeconds=round(time.monotonic() - started, 3),
            error=repr(error),
            traceback=traceback.format_exc(),
        )
    try:
        profile = duration_profile.build_profile(RESULTS, str(result.get("commit", "unknown")))
        if profile["runs"]:
            write_json(RESULTS / "go-test-duration-profile.json", profile)
            result["goTestDurationProfile"] = "go-test-duration-profile.json"
    except Exception as error:
        result["durationProfileError"] = repr(error)
    write_json(RESULTS / "result.json", result)
    print(f"RESULT {result['status']} ({result.get('elapsedSeconds', 0)}s)", flush=True)
    if result.get("status") not in ("PASS", "PASS_WITH_EXPLICIT_PLATFORM_FIXTURE_SKIPS"):
        print(json.dumps(result, ensure_ascii=False, indent=2), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
