"""Guard macOS and Windows player wiring for per-game window sizes."""
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


def require(source: str, snippet: str, label: str) -> None:
    if snippet not in source:
        raise AssertionError(f"{label} is missing")


def main() -> None:
    mac = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
    windows = (ROOT / "native/desktop/windows/player.cpp").read_text()
    shared = (ROOT / "native/desktop/shared/player_window_settings.hpp").read_text()
    manual = (ROOT / "web/manual.html").read_text()
    guide = (ROOT / "docs/PLAYER-WINDOW-SETTINGS.ko.md").read_text()
    mac_release_editor = (ROOT / "native/desktop/macos/ProjectReleaseEditor.m").read_text()
    mac_release_draft = (ROOT / "native/desktop/macos/ProjectReleaseDraft.mm").read_text()
    win_release_dialog = (ROOT / "native/desktop/windows/project_release_dialog.cpp").read_text()
    release_model = (ROOT / "native/desktop/shared/project_release_model.hpp").read_text()
    release_host = (ROOT / "internal/studio/desktop_game_release.go").read_text()
    release_export = (ROOT / "internal/studio/export_native.go").read_text()

    for snippet, label in (
        ('@"vibereal.window.v1."', "macOS per-game preference namespace"),
        ('[self configureWindowPreferencesForState:packet]', "macOS state identity refresh"),
        ('vrPlayerWindowResolve(_windowPreset,(VRPlayerWindowSize){1120,740})', "macOS content-size mapping"),
        ('NSWindowStyleMaskFullScreen', "macOS deferred resize while fullscreen"),
        ('windowDidExitFullScreen:', "macOS applies the selected window size after fullscreen"),
        ('@"창 크기 설정…"', "macOS settings menu"),
        ('@selector(applyWindowSettings:)', "macOS apply control"),
        ('if (item.action == @selector(showWindowSettings:)) return _windowSettingsKey.length > 0;', "macOS does not expose settings before a game identity loads"),
        ('@{@"preset":@(_windowPreset)}', "macOS per-game persistence"),
        ('_windowSettingsDialogKey=[key copy];', "macOS updates the open dialog identity when the active game changes"),
        ('[_windowSizePopup selectItemAtIndex:(NSInteger)_windowPreset];', "macOS refreshes the open selection for the new game"),
        ('if(![_windowSettingsDialogKey isEqualToString:_windowSettingsKey])return;', "macOS prevents stale settings from being saved to a different game"),
        ("if(note.object==_windowSettingsWindow){_windowSettingsWindow=nil;_windowSizePopup=nil;_windowSettingsDialogKey=nil;return;}", "macOS settings window can reopen after closing"),
    ):
        require(mac, snippet, label)

    for snippet, label in (
        ("Software\\\\Vibereal\\\\PlayerWindow\\\\", "Windows per-game preference namespace"),
        ("loadWindowPreferences();", "Windows state identity refresh"),
        ("stateReceived&&!connectionFailed&&!closeRequested?MF_ENABLED:MF_GRAYED", "Windows enables settings after a game state loads"),
        ("vrPlayerWindowResolve(windowPreset,platformDefaultWindowSize)", "Windows client-size mapping"),
        ("platformDefaultWindowSize={MulDiv(defaultClient.right-defaultClient.left,96,dpi)", "Windows retains its initial client size as the platform default"),
        ("AdjustWindowRectEx", "Windows client-area sizing"),
        ("LONG width=bounds.right-bounds.left,height=bounds.bottom-bounds.top;", "Windows work-area dimensions keep the Win32 LONG type"),
        ("LONG x=old.left+((old.right-old.left)-width)/2,y=old.top+((old.bottom-old.top)-height)/2;", "Windows window coordinates keep the Win32 LONG type"),
        ("SetWindowPos(window,nullptr,static_cast<int>(x),static_cast<int>(y),static_cast<int>(width),static_cast<int>(height),SWP_NOZORDER|SWP_NOACTIVATE);", "Windows explicitly converts coordinates at the SetWindowPos boundary"),
        ("monitor.rcWork.right-monitor.rcWork.left", "Windows work-area width clamp"),
        ("if(fullscreen)return;", "Windows defers resizing while fullscreen"),
        ("applyWindowPreset(windowPreset);", "Windows applies the saved preset after exiting fullscreen"),
        ("if(IsZoomed(window))ShowWindow(window,SW_RESTORE);", "Windows exits maximized state before applying a window size"),
        ("L\"창 크기 설정…\"", "Windows settings menu"),
        ("case WindowSettings: showWindowSettings(); break;", "Windows settings action"),
        ("IsDialogMessageW(windowSettingsWindow,&msg)", "Windows settings keyboard navigation"),
        ("chrome::colorControl(reinterpret_cast<HDC>(wp),reinterpret_cast<HWND>(lp),message)", "Windows settings colors follow native player chrome"),
        ("전체 화면을 종료하면 마지막으로 저장한 창 크기를 복원합니다.", "Windows settings explains fullscreen restoration"),
    ):
        require(windows, snippet, label)

    for snippet, label in (
        ("VRPlayerWindowCompact = 1", "compact preset"),
        ("VRPlayerWindowHD = 2", "HD preset"),
        ("VRPlayerWindowLarge = 3", "large preset"),
        ("vrPlayerWindowNormalizedPreset", "invalid preference fallback"),
        ("vrPlayerWindowInitialPreset", "creator default and player override precedence"),
    ):
        require(shared, snippet, label)

    for snippet, label in (
        ('@"ViberealDefaultWindowPreset"', "macOS reads the packaged creator default"),
        ("vrPlayerWindowInitialPreset(_creatorWindowPreset", "macOS applies creator default beneath saved preference"),
        ("CoreFoundation/CoreFoundation.h", "macOS validates persisted preference number types"),
        ("FindResourceW(app,MAKEINTRESOURCEW(12),RT_RCDATA)", "Windows reads the packaged creator default"),
        ("vrPlayerWindowInitialPreset(creatorWindowPreset", "Windows applies creator default beneath saved preference"),
    ):
        require(mac if "macOS" in label else windows, snippet, label)

    for source, checks in (
        (mac_release_editor, (("기본 창 크기", "macOS producer setting label"), ("updateWindowPreset:", "macOS producer setting request"))),
        (mac_release_draft, (("windowPreset", "macOS saved draft value"), ("VRPlayerWindowPresetCount", "macOS rejects unsupported preset"))),
        (win_release_dialog, (("기본 창 크기", "Windows producer setting label"), ("VRPlayerWindowPresetCount", "Windows validates producer setting"), ("draft.windowPreset=static_cast<uint32_t>(selected)", "Windows saves selected producer setting to the shared draft"))),
        (release_model, (("windowPreset", "shared release model tracks producer setting"), ("saved.value(\"windowPreset\",0)!=request_[\"windowPreset\"]", "shared receipt validates the saved producer setting"))),
        (release_host, (("\"windowPreset\": effective.WindowPreset", "host returns saved producer setting"), ("ReleaseWindowPreset", "host validates and persists producer setting"))),
        (release_export, (("ViberealDefaultWindowPreset", "Mac export embeds producer setting"), ("plan.release.WindowPreset", "Windows export receives producer setting"))),
    ):
        for snippet, label in checks:
            require(source, snippet, label)

    require(manual, 'href="../docs/PLAYER-WINDOW-SETTINGS.ko.md"', "manual link to the player window-size guide")
    for snippet, label in (
        ("플레이어가 처음 열릴 때 사용하던 크기", "guide describes the platform default"),
        ("전체 화면을 종료하면 마지막으로 저장된 창 크기로 돌아온다", "guide describes fullscreen restoration"),
        ("사용자 설정이 없거나 읽을 수 없는 값이면 제작자 기본값을 사용한다", "guide describes creator default fallback"),
        ("HTML 내보내기에는 적용하지 않는다", "guide excludes HTML export"),
        ("모니터의 디스플레이 모드나 해상도를 바꾸지 않는다", "guide distinguishes display mode from window size"),
        ("실제 macOS·Windows 빌드와 GUI 인수는 별도로 확인해야 한다", "guide preserves native acceptance as open"),
    ):
        require(guide, snippet, label)

    print("PASS: macOS and Windows player window-size preference wiring")


if __name__ == "__main__":
    main()
