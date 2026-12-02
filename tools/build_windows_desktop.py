"""Build the native Windows editor for x64 and ARM64 with LLVM-MinGW."""
import os
import shutil
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "native" / "desktop" / "windows"


def build(target):
    arch, prefix = target
    name = f"{prefix}-w64-mingw32-clang++"
    compiler = str(Path(os.environ["LLVM_MINGW_BIN"]) / name) if "LLVM_MINGW_BIN" in os.environ else shutil.which(name)
    if not compiler:
        raise SystemExit(f"Set LLVM_MINGW_BIN to the LLVM-MinGW bin directory containing {name}")
    out = ROOT / "native" / "bin" / f"windows-{arch}" / "studio.exe"
    out.parent.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory() as tmp:
        resources = Path(tmp) / "studio.o"
        windres = Path(compiler).with_name(f"{prefix}-w64-mingw32-windres")
        subprocess.run([str(windres), "studio.rc", "-O", "coff", str(resources)], cwd=SOURCE, check=True)
        subprocess.run([compiler, "-std=c++17", "-O2", "-static", "-s", "-municode", "-mwindows", "-DUNICODE", "-D_UNICODE", "-DNOMINMAX",
                    str(SOURCE/"main.cpp"), str(SOURCE/"player.cpp"), str(SOURCE/"chrome.cpp"), str(SOURCE/"asset_library.cpp"), str(SOURCE/"levels.cpp"), str(SOURCE/"behavior_editor.cpp"), str(SOURCE/"prefab_editor.cpp"), str(SOURCE/"behavior_values.cpp"), str(SOURCE/"behavior_validation.cpp"), str(SOURCE/"behavior_actions.cpp"), str(SOURCE/"behavior_functions.cpp"), str(SOURCE/"viewport.cpp"), str(SOURCE/"transport.cpp"), str(resources),
                    "-limm32", "-lcomctl32", "-lcomdlg32", "-lole32", "-luuid", "-lcrypt32", "-luser32", "-lgdi32",
                    "-lshell32", "-ld3d11", "-ld3dcompiler", "-ldxgi", "-lopengl32", "-o", str(out)], check=True)
    return out


if __name__ == "__main__":
    with ThreadPoolExecutor(max_workers=2) as workers:
        for binary in workers.map(build, [("amd64","x86_64"),("arm64","aarch64")]):
            print(binary)
