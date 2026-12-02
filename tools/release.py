"""Build and locally sign the universal macOS app and portable Windows releases on macOS."""
import hashlib
import os
from pathlib import Path
import plistlib
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / "build"
RELEASE = ROOT / "release"
APP = RELEASE / "Vibereal Studio.app"
VERSION = "1.14.0"
BUILD_NUMBER = "15"
os.chdir(ROOT)


def run(*args, env=None):
    subprocess.run(args, check=True, env=env)


def build(os_name, arch, target):
    env = dict(os.environ, GOOS=os_name, GOARCH=arch)
    flags = "-s -w"
    if os_name == "windows":
        env["CGO_ENABLED"] = "0"
        flags += " -H=windowsgui"
    else:
        env.update(CGO_ENABLED="1", MACOSX_DEPLOYMENT_TARGET="12.0")
    run("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", target, ".", env=env)


def main():
    if sys.platform != "darwin":
        raise SystemExit("Release packaging needs the macOS SDK. For Windows see README.")
    run(sys.executable, ROOT / "tools/build_game_templates.py")
    RELEASE.mkdir(exist_ok=True)
    BUILD.mkdir(exist_ok=True)
    contents = APP / "Contents"
    (contents / "MacOS").mkdir(parents=True, exist_ok=True)
    (contents / "Resources").mkdir(exist_ok=True)
    helper = contents / "Helpers" / "Vibereal Studio.app"
    hb = helper / "Contents"
    (hb / "MacOS").mkdir(parents=True, exist_ok=True)
    (hb / "Resources").mkdir(parents=True, exist_ok=True)
    shutil.copy2(ROOT / "native/bin/macos/studio", hb / "MacOS/StudioUI")
    shutil.copyfile(ROOT / "packaging/icon.icns", hb / "Resources/Vibereal.icns")
    helper_info = dict(CFBundleIdentifier="studio.vibereal.window", CFBundleName="Vibereal Studio",
                       CFBundleDisplayName="Vibereal Studio", CFBundleExecutable="StudioUI",
                       CFBundlePackageType="APPL", CFBundleVersion=BUILD_NUMBER, CFBundleShortVersionString=VERSION,
                       CFBundleIconFile="Vibereal", LSMinimumSystemVersion="12.0", NSHighResolutionCapable=True)
    (hb / "Info.plist").write_bytes(plistlib.dumps(helper_info))
    run("codesign", "--force", "--sign", "-", helper)
    for arch in ("arm64", "amd64"):
        build("darwin", arch, BUILD / f"studio-{arch}")
    run("lipo", "-create", BUILD / "studio-arm64", BUILD / "studio-amd64", "-output", contents / "MacOS" / "Vibereal")
    shutil.copyfile(ROOT / "packaging/icon.icns", contents / "Resources" / "Vibereal.icns")
    info = dict(CFBundleIdentifier="studio.vibereal.editor", CFBundleName="Vibereal Studio",
                CFBundleDisplayName="Vibereal Studio", CFBundleExecutable="Vibereal",
                CFBundlePackageType="APPL", CFBundleVersion=BUILD_NUMBER, CFBundleShortVersionString=VERSION,
                CFBundleIconFile="Vibereal", LSMinimumSystemVersion="12.0", LSUIElement=True,
                NSHighResolutionCapable=True, NSHumanReadableCopyright="Vibereal Studio")
    (contents / "Info.plist").write_bytes(plistlib.dumps(info))
    run("codesign", "--force", "--sign", "-", "--identifier", "studio.vibereal.editor", APP)
    run("codesign", "--verify", "--deep", "--strict", "--verbose=2", APP)
    mac_zip = RELEASE / "Vibereal-Studio-macOS-Universal.zip"
    run("ditto", "-c", "-k", "--keepParent", APP, mac_zip)
    products = [mac_zip]
    for arch, label in (("amd64", "x64"), ("arm64", "ARM64")):
        exe = RELEASE / f"Vibereal-Studio-Windows-{label}.exe"
        build("windows", arch, exe)
        products.append(exe)
    hashes = [hashlib.sha256(p.read_bytes()).hexdigest() + "  " + p.name for p in products]
    (RELEASE / "SHA256SUMS.txt").write_text("\n".join(hashes) + "\n")
    print("\n".join(str(p) for p in products))


if __name__ == "__main__":
    main()
