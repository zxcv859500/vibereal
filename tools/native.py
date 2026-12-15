"""Rebuild embedded viewer binaries on macOS, using Apple's SDK and LLVM-MinGW."""
import argparse
import os
from pathlib import Path
import subprocess

import windows_resources

root = Path(__file__).resolve().parent.parent
src = root / "native/viewer.c"
out = root / "native/bin"
tmp = root / "build/native"


def run(*args):
    subprocess.run(args,check=True)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build", required=True)
    args = parser.parse_args(argv)
    try:
        version, build_number = windows_resources.identity(args.version, args.build)
    except ValueError as error:
        parser.error(str(error))
    tmp.mkdir(parents=True, exist_ok=True)
    for name,flag,framework in (("metal","SOKOL_METAL","Metal"),("opengl","SOKOL_GLCORE","OpenGL")):
        folder=out/"macos"
        folder.mkdir(parents=True,exist_ok=True)
        slices=[]
        for arch in ("arm64","x86_64"):
            binary=tmp/(name+"-"+arch)
            run("clang","-x","objective-c","-std=gnu11","-O2","-DNDEBUG","-fobjc-arc","-arch",arch,
                ("-mmacosx-version-min=14.0" if name=="metal" else "-mmacosx-version-min=12.0"),"-Wno-deprecated-declarations","-D"+flag,src,
                "-framework","AppKit","-framework","QuartzCore","-framework","CoreGraphics",
                "-framework",framework,"-o",binary)
            slices.append(binary)
        run("lipo","-create",*slices,"-output",folder/name)
        run("codesign","-f","-s","-",folder/name)

    tool_dir=Path(os.environ.get("LLVM_MINGW_BIN",""))
    for arch,prefix in (("amd64","x86_64"),("arm64","aarch64")):
        folder=out/("windows-"+arch)
        folder.mkdir(parents=True,exist_ok=True)
        compiler=tool_dir/(prefix+"-w64-mingw32-clang")
        for name,flag in (("d3d11","SOKOL_D3D11"),("opengl","SOKOL_GLCORE")):
            resource = windows_resources.compile_resource(root, arch, name, version, build_number, tmp/(name+"-"+arch+".o"))
            run(str(compiler),"-std=gnu11","-O2","-DNDEBUG","-D"+flag,
                "-mwindows","-static",src,resource,"-luser32","-lgdi32","-lshell32","-lole32","-ld3d11","-ldxgi","-lopengl32",
                "-o",folder/(name+".exe"))

    for folder in (out/"macos",out/"windows-amd64",out/"windows-arm64"):
        (folder/"preview-protocol").write_text("2\n",encoding="ascii")


if __name__ == "__main__":
    main()
