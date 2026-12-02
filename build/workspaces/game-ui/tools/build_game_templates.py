"""Build self-contained native players that the editor can export without a compiler."""
import gzip
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

import release_contract
import windows_resources

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / "internal/gamebundle/assets"


def run(*args, env=None):
    subprocess.run(args, cwd=ROOT, env=env, check=True)


def build(target_os, arch, output, version, build_number):
    env = dict(os.environ, GOOS=target_os, GOARCH=arch)
    flags = "-s -w"
    if target_os == "windows":
        windows_resources.go_resource(ROOT, arch, "player", version, build_number)
        env["CGO_ENABLED"] = "0"
        flags += " -H=windowsgui"
    else:
        env.update(CGO_ENABLED="1", MACOSX_DEPLOYMENT_TARGET="12.0")
    run("go", "build", "-tags", "gameplayer", "-trimpath", "-buildvcs=false",
        "-ldflags", flags, "-o", output, ".", env=env)


def capabilities(hashes):
    return json.loads(release_contract.create(hashes, ROOT))


def write_engine_identity(archive, version, build_number):
    """Keep engine diagnostics distinct from later authored game branding."""
    version, build_number = windows_resources.identity(version, build_number)
    entry = ZipInfo("Contents/Resources/engine.json")
    entry.create_system = 3
    entry.external_attr = 0o100644 << 16
    entry.compress_type = ZIP_DEFLATED
    archive.writestr(entry, json.dumps({
        "format": 1, "engineVersion": version, "engineBuild": int(build_number)
    }, sort_keys=True, separators=(",", ":")) + "\n")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build", required=True)
    args = parser.parse_args(argv)
    try:
        version, build_number = windows_resources.identity(args.version, args.build)
    except ValueError as error:
        parser.error(str(error))
    print("Template consumer contract: " + json.dumps(release_contract.describe(ROOT)), flush=True)
    OUTPUT.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="vibereal-game-templates-") as folder:
        stage = Path(folder)
        slices = []
        for arch in ("arm64", "amd64"):
            binary = stage / f"game-{arch}"
            build("darwin", arch, binary, version, build_number)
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
            write_engine_identity(archive, version, build_number)
        results = [mac]
        for arch in ("amd64", "arm64"):
            exe = stage / f"windows-{arch}.exe"
            build("windows", arch, exe, version, build_number)
            compressed = stage / f"windows-{arch}.exe.gz"
            compressed.write_bytes(gzip.compress(exe.read_bytes(), compresslevel=6, mtime=0))
            results.append(compressed)
        targets = ("macos-universal", "windows-amd64", "windows-arm64")
        contract = release_contract.create({target: hashlib.sha256(path.read_bytes()).hexdigest()
                                           for target, path in zip(targets, results)}, ROOT)
        # The actual consumer must accept the complete manifest before any
        # existing artifact is replaced. Building a single target is not enough.
        if release_contract.validate(contract, ROOT) != contract:
            raise ValueError("Go template manifest is not canonical")
        for path in results:
            os.replace(path, OUTPUT / path.name)

        manifest = OUTPUT / "capabilities.json"
        pending = OUTPUT / ".capabilities.json.tmp"
        pending.write_bytes(contract)
        os.replace(pending, manifest)
        hashes = [hashlib.sha256((OUTPUT / path.name).read_bytes()).hexdigest() + "  " + path.name for path in results]
        hashes.append(hashlib.sha256(manifest.read_bytes()).hexdigest() + "  " + manifest.name)
        (OUTPUT / "SHA256SUMS.txt").write_text("\n".join(hashes) + "\n")
        print("\n".join(hashes))


if __name__ == "__main__":
    main()
