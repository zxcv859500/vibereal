"""Build an unpublished native package in a NEW directory outside this source tree.

Example (on macOS, with LLVM_MINGW_BIN configured):
  python3 tools/package_release.py --output /path/outside/repo/package-1.15.0 \
      --version 1.15.0 --build 16

Only a physical copy is built. No app, GPU smoke test, Wine or provider is run.
A failed output is retained with logs; choose a new path for another attempt.
READY means static packaging verification, not hardware acceptance or publication.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import stat
import subprocess
import sys
import time

from release import identity

ROOT = Path(__file__).resolve().parents[1]
BUILD_TOOLS = frozenset({
    "native.py", "build_macos_desktop.py", "build_windows_desktop.py",
    "build_game_templates.py", "release.py", "verify_release.py",
    "release_contract.py", "package_release.py", "windows_resources.py", "windows_installer.py",
})
NATIVE_BINARIES = frozenset(
    ["native/bin/macos/" + name for name in ("studio", "metal", "opengl")] +
    [f"native/bin/windows-{arch}/{name}.exe"
     for arch in ("amd64", "arm64") for name in ("studio", "d3d11", "opengl")] +
    [f"native/bin/{folder}/preview-protocol" for folder in ("macos", "windows-amd64", "windows-arm64")])
TEMPLATE_OUTPUTS = frozenset("internal/gamebundle/assets/" + name for name in (
    "macos-universal.zip", "windows-amd64.exe.gz", "windows-arm64.exe.gz",
    "capabilities.json", "SHA256SUMS.txt"))
GO_WINDOWS_RESOURCES = frozenset({"icon_windows_amd64.syso", "icon_windows_arm64.syso"})
GENERATED_INPUTS = NATIVE_BINARIES | TEMPLATE_OUTPUTS | GO_WINDOWS_RESOURCES
REQUIRED = frozenset({
    "go.mod", "go.sum", "main.go", "studio_main.go", "game_main.go",
    "icon_windows_amd64.syso", "icon_windows_arm64.syso", "web/index.html",
    "packaging/icon.ico", "packaging/icon.icns", "packaging/windows.manifest",
    "packaging/windows/INSTALL.ko.txt",
    "packaging/windows/Install-ViberealStudio.ps1", "packaging/windows/Uninstall-ViberealStudio.ps1",
    "tools/release_contract/main.go", "internal/gamebundle/assets/README.txt",
    "internal/studio/testdata/game-ui-v1.json",
}) | GENERATED_INPUTS | {"tools/" + name for name in BUILD_TOOLS}


def allowed(relative):
    """Explicit build/test input classes; never traverse user data or old QA."""
    path = Path(relative)
    parts, suffix = path.parts, path.suffix
    if any(p.startswith(".") or p in {"__pycache__", "node_modules"} for p in parts):
        return False
    if len(parts) == 1:
        return suffix == ".go" or relative in {
            "go.mod", "go.sum", "icon_windows_amd64.syso", "icon_windows_arm64.syso"}
    if parts[0] == "internal":
        return (suffix == ".go" or relative in TEMPLATE_OUTPUTS or
                relative == "internal/gamebundle/assets/README.txt" or
                (parts[:3] in {("internal", "enginechild", "testdata"),
                              ("internal", "studio", "testdata")} and suffix == ".json"))
    if parts[0] == "native":
        if parts[1] == "bin":
            return suffix == ".go" or relative in NATIVE_BINARIES
        return suffix in {".c", ".cpp", ".h", ".hpp", ".m", ".mm", ".inc", ".rc", ".manifest", ".bmp", ".ttf"} or path.name in {
            "LICENSE", "json-LICENSE.MIT", "OFL.txt"}
    if parts[0] == "web":
        return suffix in {".js", ".css", ".html", ".tmpl", ".txt"}
    if parts[0] == "packaging":
        return relative in {"packaging/icon.ico", "packaging/icon.icns", "packaging/windows.manifest",
                            "packaging/windows/INSTALL.ko.txt",
                            "packaging/windows/Install-ViberealStudio.ps1",
                            "packaging/windows/Uninstall-ViberealStudio.ps1"}
    if parts[0] == "tools":
        return (len(parts) == 2 and path.name in BUILD_TOOLS) or (
            parts[:2] == ("tools", "release_contract") and len(parts) == 3 and suffix == ".go")
    if parts[0] == "tests":
        return suffix in {".py", ".cjs", ".cpp", ".hpp", ".m", ".mm", ".json"}
    if parts[0] == "examples":
        return (len(parts) == 2 and path.name.endswith(".vibereal.json")) or (
            parts[:2] == ("examples", "assets") and suffix == ".obj")
    return False


def file_entry(path):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
        raise ValueError(f"expected an independent regular file: {path}")
    digest = hashlib.sha256()
    with path.open("rb") as source:
        opened = os.fstat(source.fileno())
        if (opened.st_dev, opened.st_ino) != (info.st_dev, info.st_ino):
            raise ValueError(f"file replaced before reading: {path}")
        for block in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(block)
        finished = os.fstat(source.fileno())
    after = path.lstat()
    def stamp(value):
        return (value.st_dev, value.st_ino, value.st_mode, value.st_nlink,
                value.st_size, value.st_mtime_ns, value.st_ctime_ns)
    if stamp(info) != stamp(finished) or stamp(info) != stamp(after):
        raise ValueError(f"file changed while reading: {path}")
    return {"sha256": digest.hexdigest(), "mode": stat.S_IMODE(info.st_mode), "bytes": info.st_size}


def inputs(root):
    selected = {}
    # These roots are source/resource/test directories, never build/release/.git.
    for base in (root, *(root / name for name in (
            "internal", "native", "web", "packaging", "tools", "tests", "examples"))):
        if not base.is_dir() or base.is_symlink():
            raise ValueError(f"missing or linked source directory: {base}")
        if base == root:
            candidates = list(base.iterdir())
        else:
            candidates = []
            for directory, dirs, files in os.walk(base, followlinks=False):
                for name in dirs:
                    if (Path(directory) / name).is_symlink():
                        raise ValueError(f"linked source directory: {Path(directory) / name}")
                dirs[:] = [name for name in dirs if not name.startswith(".") and name not in {"__pycache__", "node_modules"}]
                candidates.extend(Path(directory) / name for name in files)
        for path in candidates:
            relative = path.relative_to(root).as_posix()
            if allowed(relative):
                selected[relative] = file_entry(path)
    missing = REQUIRED - selected.keys()
    if missing:
        raise ValueError(f"missing required packaging inputs: {sorted(missing)}")
    return dict(sorted(selected.items()))


def safe_output(source, output):
    output = Path(os.path.abspath(output.expanduser()))
    for ancestor in (output, *output.parents):
        if ancestor.is_symlink():
            raise ValueError(f"output path must not contain symlinks: {ancestor}")
    if output.exists():
        raise ValueError(f"output already exists; choose a new directory: {output}")
    if output.is_relative_to(source) or source.is_relative_to(output):
        raise ValueError("output must be outside the source tree and cannot contain it")
    if not output.parent.is_dir():
        raise ValueError("output parent must already be an existing directory")
    return output


def physical_copy(source, destination, manifest):
    destination.mkdir()
    for relative, expected in manifest.items():
        original, copied = source / relative, destination / relative
        copied.parent.mkdir(parents=True, exist_ok=True)
        with original.open("rb") as reader, copied.open("xb") as writer:
            shutil.copyfileobj(reader, writer)
        copied.chmod(expected["mode"])
        if file_entry(copied) != expected:
            raise ValueError(f"source changed while copying: {relative}")
        if (original.stat().st_dev, original.stat().st_ino) == (copied.stat().st_dev, copied.stat().st_ino):
            raise ValueError(f"copy shares its source inode: {relative}")


def write_new(path, value):
    with path.open("x", encoding="utf-8") as stream:
        json.dump(value, stream, indent=2, ensure_ascii=False)
        stream.write("\n")


def run_command(argv, cwd, env, log):
    """Only toolchain commands; a dedicated process group owns their children."""
    with log.open("xb") as stream:
        stream.write((json.dumps({"argv": argv, "cwd": str(cwd)}, ensure_ascii=False) + "\n").encode())
        stream.flush()
        process = subprocess.Popen(argv, cwd=cwd, env=env, stdout=stream,
                                   stderr=subprocess.STDOUT, shell=False, start_new_session=True)
        try:
            code = process.wait(timeout=3600)
        except BaseException:
            try:
                os.killpg(process.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
            raise
    if code:
        raise subprocess.CalledProcessError(code, argv)


def mingw_tool(prefix, tool):
    name = f"{prefix}-w64-mingw32-{tool}"
    return str(Path(os.environ["LLVM_MINGW_BIN"]) / name) if "LLVM_MINGW_BIN" in os.environ else name


def command_plan(copy, version, build_number):
    python = sys.executable
    return [
        ("toolchain-go", ["go", "version"]),
        ("toolchain-clang-path", ["clang", "--version"]),
        ("toolchain-clang-sdk", ["xcrun", "clang", "--version"]),
        ("toolchain-clangxx-sdk", ["xcrun", "clang++", "--version"]),
        ("toolchain-sdk-path", ["xcrun", "--sdk", "macosx", "--show-sdk-path"]),
        ("toolchain-sdk-version", ["xcrun", "--sdk", "macosx", "--show-sdk-version"]),
        *[(f"toolchain-{prefix}-{tool.replace('+', 'x')}", [mingw_tool(prefix, tool), "--version"])
          for prefix in ("x86_64", "aarch64") for tool in ("clang", "clang++", "windres")],
        ("viewers", [python, "-B", str(copy / "tools/native.py"), "--version", version, "--build", build_number]),
        ("helper-macos", [python, "-B", str(copy / "tools/build_macos_desktop.py")]),
        ("helpers-windows", [python, "-B", str(copy / "tools/build_windows_desktop.py"), "--version", version, "--build", build_number]),
        ("templates-and-editors", [python, "-B", str(copy / "tools/release.py"), "--version", version, "--build", build_number]),
        ("static-verification", [python, "-B", str(copy / "tools/verify_release.py"), "--root", str(copy), "--version", version, "--build", build_number]),
    ]


def check_copy(copy, original):
    # Audit every file, not just allowed(): an unknown addition can be picked up
    # by go:embed web, assets/* or native/bin/<platform>/* without a code change.
    after = {}
    for folder, dirs, files in os.walk(copy, followlinks=False):
        for name in dirs:
            if (Path(folder) / name).is_symlink():
                raise ValueError(f"linked copied directory: {Path(folder) / name}")
        if Path(folder) == copy:
            dirs[:] = [name for name in dirs if name not in {"build", "release"}]
        for name in files:
            path = Path(folder) / name
            after[path.relative_to(copy).as_posix()] = file_entry(path)
    if after.keys() != original.keys():
        raise ValueError("build changed the copied input file list")
    changes = [name for name in original if original[name] != after[name]]
    unexpected = set(changes) - GENERATED_INPUTS
    if unexpected:
        raise ValueError(f"build changed immutable copied inputs: {sorted(unexpected)}")
    return after, changes


def artifacts(output, copy):
    paths = [copy / path for path in GENERATED_INPUTS]
    for directory in (copy / "release", output / "logs"):
        for folder, dirs, files in os.walk(directory, followlinks=False):
            if any((Path(folder) / name).is_symlink() for name in dirs):
                raise ValueError(f"linked artifact directory: {folder}")
            paths.extend(Path(folder) / name for name in files)
    paths.append(output / "source-inputs.json")
    return {path.relative_to(output).as_posix(): file_entry(path) for path in sorted(paths)}


def package(source, output, version, build_number, runner=run_command):
    version, build_number = identity(version, build_number)
    source = source.resolve(strict=True)
    output = safe_output(source, output)
    before = inputs(source)
    output.mkdir()  # Exclusive reservation; existing outputs are never removed.
    report = {
        "status": "FAILED", "scope": "unpublished-local-native-package",
        "version": version, "build": build_number, "sourceRoot": str(source),
        "outputRoot": str(output), "sourceInputs": before, "steps": [],
        "limitations": ["No app, UI, GPU, Wine or AI provider execution.",
                        "Local ad-hoc macOS signatures only; no publisher signing, notarization or publication.",
                        "Windows VERSIONINFO and Mac editor/helper plists identify the engine build; authored game titles/versions are separate.",
                        "Input manifest is the explicit build/test subset, not the complete authoring source freeze."],
    }
    copy = output / "source-copy"
    try:
        write_new(output / "source-inputs.json", before)
        physical_copy(source, copy, before)
        (output / "logs").mkdir()
        (output / "tmp").mkdir()
        env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1", GOWORK="off", GOENV="off",
                   GOTOOLCHAIN="local", GOFLAGS="", GOCACHE=str(output / "cache/go-build"),
                   TMPDIR=str(output / "tmp"))
        report["buildEnvironment"] = {key: env[key] for key in (
            "PYTHONDONTWRITEBYTECODE", "GOWORK", "GOENV", "GOTOOLCHAIN", "GOFLAGS", "GOCACHE", "TMPDIR")}
        report["llvmMingwBin"] = env.get("LLVM_MINGW_BIN")
        tool_names = [sys.executable, "go", "clang", "xcrun", "lipo", "codesign", "ditto"] + [
            mingw_tool(prefix, tool) for prefix in ("x86_64", "aarch64") for tool in ("clang", "clang++", "windres")]
        report["toolPaths"] = {name: (str(Path(found).resolve()) if (found := shutil.which(name)) else None)
                               for name in tool_names}
        for index, (name, argv) in enumerate(command_plan(copy, version, build_number), 1):
            log = output / "logs" / f"{index:02d}-{name}.log"
            step = {"name": name, "argv": argv, "log": log.relative_to(output).as_posix(), "status": "FAILED"}
            report["steps"].append(step)
            start = time.monotonic()
            print(f"Building {name}; log: {log}", flush=True)
            try:
                runner(argv, copy, env, log)
                step["status"] = "PASS"
            finally:
                step["elapsedSeconds"] = round(time.monotonic() - start, 3)
        after, changes = check_copy(copy, before)
        report["sourceUnchanged"] = inputs(source) == before
        if not report["sourceUnchanged"]:
            raise ValueError("original packaging inputs changed during build")
        report["generatedCopiedInputs"] = {name: after[name] for name in sorted(GENERATED_INPUTS)}
        report["changedCopiedInputs"] = changes
        report["artifacts"] = artifacts(output, copy)
        report["status"] = "READY_STATIC_VERIFIED"
    except BaseException as error:
        report["error"] = f"{type(error).__name__}: {error}"
        try:
            report["sourceUnchanged"] = inputs(source) == before
        except Exception as comparison_error:
            report["sourceUnchanged"] = False
            report["sourceCheckError"] = str(comparison_error)
        report["failureLogs"] = {path.relative_to(output).as_posix(): file_entry(path)
                                 for path in sorted((output / "logs").glob("*.log"))}
        raise
    finally:
        write_new(output / "provenance.json", report)
    return report


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build", required=True)
    args = parser.parse_args(argv)
    try:
        # Validate identity/path before any process or output mutation.
        identity(args.version, args.build)
        safe_output(ROOT, args.output)
        if sys.platform != "darwin":
            raise ValueError("native packaging requires macOS with the SDK and LLVM-MinGW")
        report = package(ROOT, args.output, args.version, args.build)
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        print(f"FAILED: {error}", file=sys.stderr)
        return 1
    print(f"{report['status']}: {report['outputRoot']}/provenance.json")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
