"""Build self-contained native players that the editor can export without a compiler."""
import gzip
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from zipfile import ZipFile, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / "internal/gamebundle/assets"


def run(*args, env=None):
    subprocess.run(args, cwd=ROOT, env=env, check=True)


def build(target_os, arch, output):
    env = dict(os.environ, GOOS=target_os, GOARCH=arch)
    flags = "-s -w"
    if target_os == "windows":
        env["CGO_ENABLED"] = "0"
        flags += " -H=windowsgui"
    else:
        env.update(CGO_ENABLED="1", MACOSX_DEPLOYMENT_TARGET="12.0")
    run("go", "build", "-tags", "gameplayer", "-trimpath", "-buildvcs=false",
        "-ldflags", flags, "-o", output, ".", env=env)


def capabilities(hashes):
    return {"version": 2, "projectVersion": 11, "meshVersion": 2,
            "desktopVersion": 1, "engineVersion": 3, "hashes": hashes}


def main():
    OUTPUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="vibereal-game-templates-") as folder:
        stage = Path(folder)
        slices = []
        for arch in ("arm64", "amd64"):
            binary = stage / f"game-{arch}"
            build("darwin", arch, binary)
            slices.append(binary)
        host, ui = stage / "Game", stage / "GameUI"
        run("lipo", "-create", *slices, "-output", host)
        shutil.copy2(ROOT / "native/bin/macos/studio", ui)
        for path, identifier in ((host, "studio.vibereal.player"), (ui, "studio.vibereal.player.window")):
            # Supply signed template metadata. The exporter reseals the main executable
            # for each game name and resource set; the helper retains its signature.
            run("codesign", "--force", "--sign", "-", "--identifier", identifier, path)
            run("codesign", "--verify", "--strict", path)
        mac = stage / "macos-universal.zip"
        with ZipFile(mac, "w", ZIP_DEFLATED, compresslevel=6) as archive:
            archive.write(host, "Contents/MacOS/Game")
            archive.write(ui, "Contents/MacOS/GameUI")
            archive.write(ROOT / "packaging/icon.icns", "Contents/Resources/Game.icns")
            archive.write(ROOT / "web/licenses.txt", "Contents/Resources/licenses.txt")
        results = [mac]
        for arch in ("amd64", "arm64"):
            exe = stage / f"windows-{arch}.exe"
            build("windows", arch, exe)
            compressed = stage / f"windows-{arch}.exe.gz"
            compressed.write_bytes(gzip.compress(exe.read_bytes(), compresslevel=6, mtime=0))
            results.append(compressed)
        # Publish only after every target builds successfully.
        for path in results:
            os.replace(path, OUTPUT / path.name)

        targets = ("macos-universal", "windows-amd64", "windows-arm64")
        contract = capabilities({target: hashlib.sha256((OUTPUT / path.name).read_bytes()).hexdigest()
                                 for target, path in zip(targets, results)})
        manifest = OUTPUT / "capabilities.json"
        pending = OUTPUT / ".capabilities.json.tmp"
        pending.write_text(json.dumps(contract, indent=2) + "\n")
        os.replace(pending, manifest)
        hashes = [hashlib.sha256((OUTPUT / path.name).read_bytes()).hexdigest() + "  " + path.name for path in results]
        hashes.append(hashlib.sha256(manifest.read_bytes()).hexdigest() + "  " + manifest.name)
        (OUTPUT / "SHA256SUMS.txt").write_text("\n".join(hashes) + "\n")
        print("\n".join(hashes))


if __name__ == "__main__":
    main()
