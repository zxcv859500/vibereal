"""Exercise Studio forms, pipe host, real engine and KeyE on both Mac GPUs.

Run: python3 tests/native_behavior_studio_macos.py build/vibereal-behavior
Compiles current sources to a temporary QA executable, without replacing a release.
"""
from pathlib import Path
import json
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
host_path = Path(sys.argv[1]).resolve()
sdk = Path(subprocess.check_output(["xcrun", "--sdk", "macosx", "--show-sdk-path"], text=True).strip())
source = root / "native/desktop/macos"
artifacts = root / "build/qa-behavior-macos"
artifacts.mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(prefix="vibereal-behavior-studio-") as folder:
    folder = Path(folder)
    objects = []
    for file in sorted(list(source.glob("*.m")) + list(source.glob("*.mm"))):
        if file.name == "main.m":
            continue
        out = folder / (file.name + ".o")
        command = ["xcrun", "clang", "-isysroot", str(sdk), "-fobjc-arc", "-O1",
                   "-mmacosx-version-min=12.0", "-Wno-deprecated-declarations"]
        if file.suffix == ".mm":
            command += ["-std=c++17", "-isystem", str(sdk / "usr/include/c++/v1")]
        subprocess.run(command + ["-c", str(file), "-o", str(out)], check=True)
        objects.append(str(out))
    test_object = folder / "test.o"
    subprocess.run(["xcrun", "clang", "-isysroot", str(sdk), "-fobjc-arc",
                    "-mmacosx-version-min=12.0", "-c", str(root / "tests/native_behavior_studio_macos.m"),
                    "-o", str(test_object)], check=True)
    binary = folder / "behavior-studio-test"
    subprocess.run(["xcrun", "clang++", "-isysroot", str(sdk), *objects, str(test_object),
                    "-framework", "AppKit", "-framework", "QuartzCore", "-framework", "MetalKit",
                    "-framework", "Metal", "-framework", "OpenGL",
                    "-Xlinker", "-sectcreate", "-Xlinker", "__TEXT", "-Xlinker", "__vractors",
                    "-Xlinker", str(root / "native/desktop/assets/actor-previews.bmp"),
                    "-o", str(binary)], check=True)
    for backend in ("metal", "opengl"):
        project = folder / backend
        project.mkdir()
        (project / "graphics.json").write_text(json.dumps({"backend": backend}))
        with (artifacts / f"studio-{backend}.log").open("w") as log:
            host = subprocess.Popen([str(host_path), "--desktop-pipe", "--data-dir", str(project)],
                                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=log)
            ui = subprocess.Popen([str(binary), backend], stdin=host.stdout, stdout=host.stdin, stderr=log)
            host.stdout.close()
            host.stdin.close()
            try:
                ui_code = ui.wait(timeout=48)
                host_code = host.wait(timeout=6)
            finally:
                for process in (ui, host):
                    if process.poll() is None:
                        process.kill()
                        process.wait()
        report = (artifacts / f"studio-{backend}.log").read_text()
        print(report)
        assert ui_code == host_code == 0, (backend, ui_code, host_code)
        assert "PASS Studio" in report
