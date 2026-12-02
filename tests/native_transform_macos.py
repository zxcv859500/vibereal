"""Exercise actual AppKit transform controls and Metal/OpenGL output.

Run from a macOS GUI session with Command Line Tools installed:
    python3 tests/native_transform_macos.py
Use --skip-build only immediately after tools/build_macos_desktop.py.
"""
from pathlib import Path
import argparse
import platform
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--skip-build", action="store_true")
args = parser.parse_args()
if sys.platform != "darwin":
    raise SystemExit("This test requires a macOS GUI session.")
if not args.skip_build:
    subprocess.run([sys.executable, str(root / "tools/build_macos_desktop.py")], check=True)
arch = platform.machine()
stage = root / "build/native/desktop-macos"
objects = sorted(p for p in stage.glob(f"*-{arch}.o") if p.name != f"main.m-{arch}.o")
if not objects:
    raise SystemExit("Build native desktop sources before using --skip-build.")
sdk = subprocess.check_output(["xcrun", "--sdk", "macosx", "--show-sdk-path"], text=True).strip()
with tempfile.TemporaryDirectory(prefix="vibereal-transform-ui-") as temp:
    binary = Path(temp) / "native-transform-test"
    subprocess.run([
        "xcrun", "clang++", "-isysroot", sdk, "-std=c++17", "-fobjc-arc",
        "-mmacosx-version-min=12.0", "-isystem", str(Path(sdk) / "usr/include/c++/v1"),
        str(root / "tests/native_transform_macos.mm"), *map(str, objects),
        "-framework", "AppKit", "-framework", "QuartzCore", "-framework", "MetalKit",
        "-framework", "Metal", "-framework", "OpenGL", "-o", str(binary)
    ], check=True)
    for backend in ("metal", "opengl"):
        subprocess.run([str(binary), backend], check=True, timeout=25)
