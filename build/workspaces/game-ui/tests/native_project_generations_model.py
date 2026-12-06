"""Compile the portable project recovery model and inspect both native UI bindings."""
from pathlib import Path
import os
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def verify_recovery_ui_wiring():
    mac = (ROOT / "native/desktop/macos/ProjectGenerationsEditor.mm").read_text(encoding="utf-8")
    mac_bridge = (ROOT / "native/desktop/macos/ProjectGenerations.m").read_text(encoding="utf-8")
    mac_studio = (ROOT / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
    windows = (ROOT / "native/desktop/windows/project_generations_dialog.cpp").read_text(encoding="utf-8")
    windows_main = (ROOT / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
    model = (ROOT / "native/desktop/shared/project_generations_model.hpp").read_text(encoding="utf-8")
    mac_build = (ROOT / "tools/build_macos_desktop.py").read_text(encoding="utf-8")
    windows_build = (ROOT / "tools/build_windows_desktop.py").read_text(encoding="utf-8")
    host = (ROOT / "internal/studio/desktop.go").read_text(encoding="utf-8")
    checks = [
        '"projectGenerationRestore"' in model and "generationRequestId" in model and "선택 지점 복구" in mac,
        "프로젝트를 복구하고 있습니다" in mac and "showProjectGenerations" in mac_bridge,
        '"프로젝트 복구 지점…"' in mac_studio and "receiveProjectGenerationsPacket" in mac_studio,
        '"projectGenerationRestore"' in model and "model.restoreRequest" in windows and "프로젝트 복구 지점" in windows,
        "generationui::needsOpen()" in windows_main and "generationui::Open" in windows_main,
        '"ProjectGenerationsEditor.mm"' in mac_build and '"ProjectGenerations.m"' in mac_build,
        '"project_generations_dialog.cpp"' in windows_build,
        '"currentProjectUnavailable": true' in host and 'case "projectGenerationRestore"' in host and
        "projectGenerationRestoreRequestId" in host,
        "createRequest" in model and "deleteRequest" in model and "generationKind" in model,
        "saveCheckpoint:" in mac and "deleteCheckpoint:" in mac and "현재 상태 이름 저장" in mac,
        "CreateCheckpoint" in windows and "DeleteCheckpoint" in windows and "model.createRequest" in windows,
        'L"프로젝트 복구 지점…"' in windows_main,
        "projectGenerationCreate" in host and "projectGenerationDelete" in host and "projectGenerationRequestId" in host,
        "project-checkpoints" in (ROOT / "internal/studio/project_generations.go").read_text(encoding="utf-8") and
        "maxProjectCheckpoints" in (ROOT / "internal/studio/project_generations.go").read_text(encoding="utf-8"),
        "projectRevision" in windows and "projectRevision" in mac_studio,
    ]
    if not all(checks):
        raise AssertionError(f"native project recovery source wiring failed: {checks}")
    print(f"PASS {len(checks)} macOS/Windows project recovery source wiring checks")


def main():
    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-project-generations-") as temporary:
        binary = Path(temporary) / "native_project_generations_model"
        subprocess.run(["c++", "-std=c++17", "-O0", str(ROOT / "tests/native_project_generations_model.cpp"),
                        "-o", str(binary)], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    verify_recovery_ui_wiring()


if __name__ == "__main__":
    main()
