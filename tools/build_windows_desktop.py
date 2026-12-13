"""Build the native Windows editor for x64 and ARM64 with LLVM-MinGW."""
import argparse
import os
import shutil
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import windows_resources

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "native" / "desktop" / "windows"


def build(target, version, build_number):
    arch, prefix = target
    windows_resources.identity(version, build_number)
    name = f"{prefix}-w64-mingw32-clang++"
    compiler = str(Path(os.environ["LLVM_MINGW_BIN"]) / name) if "LLVM_MINGW_BIN" in os.environ else shutil.which(name)
    if not compiler:
        raise SystemExit(f"Set LLVM_MINGW_BIN to the LLVM-MinGW bin directory containing {name}")
    out = ROOT / "native" / "bin" / f"windows-{arch}" / "studio.exe"
    out.parent.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory() as tmp:
        resources = Path(tmp) / "studio.o"
        windows_resources.compile_resource(ROOT, arch, "helper", version, build_number, resources, SOURCE / "studio.rc")
        subprocess.run([compiler, "-std=c++17", "-O2", "-static", "-s", "-municode", "-mwindows", "-DUNICODE", "-D_UNICODE", "-DNOMINMAX",
                    str(SOURCE/"main.cpp"), str(SOURCE/"runtime_audio_guids.cpp"), str(SOURCE/"player.cpp"), str(SOURCE/"chrome.cpp"), str(SOURCE/"asset_library.cpp"), str(SOURCE/"levels.cpp"), str(SOURCE/"behavior_editor.cpp"), str(SOURCE/"prefab_editor.cpp"), str(SOURCE/"game_ui_designer.cpp"), str(SOURCE/"project_release_dialog.cpp"), str(SOURCE/"project_save_dialog.cpp"), str(SOURCE/"savegame_slots_dialog.cpp"), str(SOURCE/"project_generations_dialog.cpp"), str(SOURCE/"behavior_values.cpp"), str(SOURCE/"behavior_validation.cpp"), str(SOURCE/"behavior_actions.cpp"), str(SOURCE/"behavior_functions.cpp"), str(SOURCE/"viewport.cpp"), str(SOURCE/"transport.cpp"), str(resources),
                    "-limm32", "-lcomctl32", "-lcomdlg32", "-lole32", "-luuid", "-ladvapi32", "-lcrypt32", "-luser32", "-lgdi32", "-lwindowscodecs", "-lwinmm",
                    str(SOURCE/"game_ui_actions.cpp"),str(SOURCE/"game_ui_action_model.cpp"),str(SOURCE/"game_ui_canvas.cpp"),str(SOURCE/"game_ui_worker.cpp"),str(SOURCE/"game_ui_runtime_view.cpp"),str(SOURCE.parent/"shared"/"game_ui_runtime.cpp"),str(SOURCE.parent/"shared"/"game_ui_scheduler.cpp"),str(SOURCE/"game_ui_resources.cpp"),str(SOURCE/"game_ui_gpu.cpp"),str(SOURCE/"game_ui_render_pass.cpp"),str(SOURCE.parent/"shared"/"mesh_thumbnail.cpp"),str(SOURCE.parent/"shared"/"game_ui_paint.cpp"),str(SOURCE.parent/"shared"/"game_ui_png.cpp"),str(SOURCE.parent/"shared"/"game_ui_interaction.cpp"),str(SOURCE.parent/"shared"/"game_ui_budget.cpp"),
                    "-lshell32", "-ld3d11", "-ld3dcompiler", "-ldxgi", "-lopengl32", "-ldwrite", "-o", str(out)], check=True)
    return out


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build", required=True)
    args = parser.parse_args(argv)
    try:
        version, build_number = windows_resources.identity(args.version, args.build)
    except ValueError as error:
        parser.error(str(error))
    with ThreadPoolExecutor(max_workers=2) as workers:
        for binary in workers.map(lambda target: build(target, version, build_number), [("amd64","x86_64"),("arm64","aarch64")]):
            print(binary)


if __name__ == "__main__":
    main()
