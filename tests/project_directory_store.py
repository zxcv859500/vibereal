"""Verify the folder project command reaches both native menus and Go storage."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main():
    mac = (ROOT / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
    windows = (ROOT / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
    desktop = (ROOT / "internal/studio/desktop.go").read_text(encoding="utf-8")
    storage = (ROOT / "internal/studio/project_directory.go").read_text(encoding="utf-8")
    checks = [
        '@"프로젝트 폴더 열기…", @"openProjectDirectory:"' in mac,
        '@"프로젝트 폴더로 저장…", @"saveProjectDirectory:"' in mac,
        '[self picker:@"openDirectory" save:NO]' in mac and '[self picker:@"saveDirectory" save:YES]' in mac,
        'directoryPanel.canChooseFiles = NO' in mac and 'directoryPanel.canChooseDirectories = YES' in mac,
        '기존 Vibereal 프로젝트가 있으면 그 프로젝트 폴더 전체를 교체합니다.' in mac,
        'menuItem(file, OpenProjectFolder, L"프로젝트 폴더 열기…")' in windows,
        'menuItem(file, SaveProjectFolder, L"프로젝트 폴더로 저장…")' in windows,
        'FOS_PICKFOLDERS' in windows and 'chooseProjectFolder(false)' in windows and 'chooseProjectFolder(true)' in windows,
        '"type", save ? "saveDirectory" : "openDirectory"' in windows,
        'case "saveDirectory":' in desktop and 'writeProjectDirectory(op.Path, d.document)' in desktop,
        'case "openDirectory":' in desktop and 'decodeProjectDirectory(op.Path)' in desktop,
        'os.OpenRoot(absolute)' in storage and 'os.ModeSymlink' in storage,
        'os.MkdirTemp(parent, "."+base+".pending-*")' in storage and 'os.Rename(backup, absolute)' in storage,
    ]
    if not all(checks):
        raise AssertionError(f"project directory native/Go wiring failed: {checks}")
    print(f"PASS {len(checks)} macOS/Windows menu and project-directory storage wiring checks")


if __name__ == "__main__":
    main()
