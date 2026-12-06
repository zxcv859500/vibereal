"""Compile and run the shared native save-settings draft model checks."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def verify_migration_editor_wiring():
    mac_draft = (ROOT / "native/desktop/macos/ProjectSaveDraft.mm").read_text(encoding="utf-8")
    mac_editor = (ROOT / "native/desktop/macos/ProjectSaveEditor.m").read_text(encoding="utf-8")
    windows_editor = (ROOT / "native/desktop/windows/project_save_dialog.cpp").read_text(encoding="utf-8")
    host = (ROOT / "internal/studio/desktop_savegame.go").read_text(encoding="utf-8")
    model = (ROOT / "native/desktop/shared/project_save_model.hpp").read_text(encoding="utf-8")
    mac_build = (ROOT / "tools/build_macos_desktop.py").read_text(encoding="utf-8")
    windows_build = (ROOT / "tools/build_windows_desktop.py").read_text(encoding="utf-8")
    required = {
        "macOS draft exposes the bounded starter path": "starterMigrationJSON" in mac_draft,
        "macOS editor includes the JSON text field": "세이브 데이터 버전 변환표 JSON" in mac_editor,
        "Windows editor includes the starter action": "기본 경로 초안으로 교체" in windows_editor,
        "host validates migration JSON before commit": "parseProjectSaveMigrationJSON" in host,
        "shared draft transmits original JSON text": '"migrationsJSON",migrationJSON' in model,
        "macOS build includes save settings editor": '"ProjectSaveEditor.m"' in mac_build,
        "Windows build includes save settings dialog": '"project_save_dialog.cpp"' in windows_build,
    }
    failed = [name for name, passed in required.items() if not passed]
    if failed:
        raise RuntimeError("migration editor source wiring failed: " + ", ".join(failed))
    print(f"PASS {len(required)} migration editor source wiring checks")


def main():
    verify_migration_editor_wiring()
    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-save-model-") as temporary:
        binary = Path(temporary) / "native_project_save_model"
        subprocess.run(["c++", "-std=c++17", "-O1", str(ROOT / "tests/native_project_save_model.cpp"),
                        "-o", str(binary)], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)


if __name__ == "__main__":
    main()
