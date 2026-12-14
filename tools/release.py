"""Build a prepared private source copy; prefer package_release.py for isolation.

The version/build identify an unpublished local package, including Windows
VERSIONINFO. Publisher signing is separate. Importing performs no work.
"""
import argparse
import hashlib
import os
from pathlib import Path
import plistlib
import shutil
import subprocess
import sys
import windows_installer

import windows_resources
from windows_resources import identity

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / "build"
RELEASE = ROOT / "release"
APP = RELEASE / "Vibereal Studio.app"


def run(*args, env=None):
    subprocess.run(args, check=True, env=env, cwd=ROOT, shell=False)


def build(os_name, arch, target, version, build_number):
    env = dict(os.environ, GOOS=os_name, GOARCH=arch)
    flags = "-s -w"
    if os_name == "windows":
        windows_resources.go_resource(ROOT, arch, "editor", version, build_number)
        env["CGO_ENABLED"] = "0"
        flags += " -H=windowsgui"
    else:
        env.update(CGO_ENABLED="1", MACOSX_DEPLOYMENT_TARGET="12.0")
    run("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", target, ".", env=env)


def editor_bundle_info(version, build_number):
    return dict(
        CFBundleIdentifier="studio.vibereal.editor",
        CFBundleName="Vibereal Studio",
        CFBundleDisplayName="Vibereal Studio",
        CFBundleExecutable="Vibereal",
        CFBundlePackageType="APPL",
        CFBundleVersion=build_number,
        CFBundleShortVersionString=version,
        CFBundleIconFile="Vibereal",
        LSMultipleInstancesProhibited=True,
        LSMinimumSystemVersion="12.0",
        NSHighResolutionCapable=True,
        NSHumanReadableCopyright="Vibereal Studio",
        UTExportedTypeDeclarations=[{
            "UTTypeIdentifier": "studio.vibereal.project",
            "UTTypeDescription": "Vibereal Project",
            "UTTypeConformsTo": ["public.data"],
            "UTTypeTagSpecification": {"public.filename-extension": ["vibereal"]},
        }],
        CFBundleDocumentTypes=[{
            "CFBundleTypeName": "Vibereal Project",
            "CFBundleTypeRole": "Editor",
            "LSHandlerRank": "Owner",
            "LSItemContentTypes": ["studio.vibereal.project"],
        }],
    )


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build", required=True)
    args = parser.parse_args(argv)
    try:
        version, build_number = identity(args.version, args.build)
    except ValueError as error:
        parser.error(str(error))
    if sys.platform != "darwin":
        raise SystemExit("Release packaging needs the macOS SDK. For Windows see README.")
    # Reserve before templates or any other build runs. A failed attempt is kept
    # for inspection and cannot be silently overwritten on a later invocation.
    RELEASE.mkdir(exist_ok=False)
    run(sys.executable, ROOT / "tools/build_game_templates.py", "--version", version, "--build", build_number)
    BUILD.mkdir(exist_ok=True)
    contents = APP / "Contents"
    (contents / "MacOS").mkdir(parents=True, exist_ok=True)
    (contents / "Helpers").mkdir(exist_ok=True)
    (contents / "Resources").mkdir(exist_ok=True)
    shutil.copy2(ROOT / "native/bin/macos/studio", contents / "MacOS/Vibereal")
    shutil.copyfile(ROOT / "packaging/icon.icns", contents / "Resources" / "Vibereal.icns")
    for arch in ("arm64", "amd64"):
        build("darwin", arch, BUILD / f"host-{arch}", version, build_number)
    run("lipo", "-create", BUILD / "host-arm64", BUILD / "host-amd64", "-output",
        contents / "Helpers" / "ViberealHost")
    (contents / "Info.plist").write_bytes(plistlib.dumps(editor_bundle_info(version, build_number)))
    run("codesign", "--force", "--sign", "-", contents / "Helpers" / "ViberealHost")
    run("codesign", "--force", "--sign", "-", "--identifier", "studio.vibereal.editor", APP)
    run("codesign", "--verify", "--deep", "--strict", "--verbose=2", APP)
    mac_zip = RELEASE / "Vibereal-Studio-macOS-Universal.zip"
    run("ditto", "-c", "-k", "--keepParent", APP, mac_zip)
    products = [mac_zip]
    for arch, label in (("amd64", "x64"), ("arm64", "ARM64")):
        exe = RELEASE / f"Vibereal-Studio-Windows-{label}.exe"
        build("windows", arch, exe, version, build_number)
        products.append(exe)
        installer = RELEASE / f"Vibereal-Studio-Windows-{label}-Installer.zip"
        windows_installer.package(exe, installer)
        products.append(installer)
    hashes = [hashlib.sha256(p.read_bytes()).hexdigest() + "  " + p.name for p in products]
    (RELEASE / "SHA256SUMS.txt").write_text("\n".join(hashes) + "\n")
    print("\n".join(str(p) for p in products))


if __name__ == "__main__":
    main()
