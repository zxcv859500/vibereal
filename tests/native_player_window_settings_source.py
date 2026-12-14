"""Guard macOS and Windows player wiring for per-game window settings."""
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[1]


def require(source: str, snippet: str, label: str) -> None:
    if snippet not in source:
        raise AssertionError(f"{label} is missing")


def function_body(source: str, signature: str) -> str:
    start = source.find(signature)
    if start < 0:
        raise AssertionError(f"function {signature!r} is missing")
    opening = source.find("{", start)
    if opening < 0:
        raise AssertionError(f"function {signature!r} has no body")
    depth = 0
    for index in range(opening, len(source)):
        if source[index] == "{":
            depth += 1
        elif source[index] == "}":
            depth -= 1
            if depth == 0:
                return source[opening + 1:index]
    raise AssertionError(f"function {signature!r} has an unterminated body")


def main() -> None:
    mac = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
    windows = (ROOT / "native/desktop/windows/player.cpp").read_text()
    shared = (ROOT / "native/desktop/shared/player_window_settings.hpp").read_text()
    graphics_quality = (ROOT / "native/desktop/shared/player_graphics_quality.hpp").read_text()
    mac_viewport = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
    windows_viewport = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
    manual = (ROOT / "web/manual.html").read_text()
    guide = (ROOT / "docs/PLAYER-WINDOW-SETTINGS.ko.md").read_text()
    mac_release_editor = (ROOT / "native/desktop/macos/ProjectReleaseEditor.m").read_text()
    mac_release_draft = (ROOT / "native/desktop/macos/ProjectReleaseDraft.mm").read_text()
    win_release_dialog = (ROOT / "native/desktop/windows/project_release_dialog.cpp").read_text()
    release_model = (ROOT / "native/desktop/shared/project_release_model.hpp").read_text()
    release_host = (ROOT / "internal/studio/desktop_game_release.go").read_text()
    release_runtime = (ROOT / "internal/studio/game_runtime_project.go").read_text()
    release_export = (ROOT / "internal/studio/export_native.go").read_text()
    release_settings = (ROOT / "internal/gamerelease/settings.go").read_text()
    interaction_keys = (ROOT / "native/desktop/shared/interaction_key.hpp").read_text()

    for snippet, label in (
        ('@"vibereal.window.v1."', "macOS per-game preference namespace"),
        ('[self configureWindowPreferencesForState:packet]', "macOS state identity refresh"),
        ('vrPlayerWindowResolve(_windowPreset,(VRPlayerWindowSize){1120,740})', "macOS content-size mapping"),
        ('NSWindowStyleMaskFullScreen', "macOS deferred resize while fullscreen"),
        ('windowDidExitFullScreen:', "macOS applies the selected window size after fullscreen"),
        ('@"창 크기 설정…"', "macOS settings menu"),
        ('@selector(applyWindowSettings:)', "macOS apply control"),
        ('if (item.action == @selector(showWindowSettings:)) return _windowSettingsKey.length > 0;', "macOS does not expose settings before a game identity loads"),
        ('saved[@"preset"]=@(_windowPreset)', "macOS preserves per-game window size"),
        ('saved[@"mode"]=@(_windowMode)', "macOS persists per-game fullscreen mode"),
        ("vrPlayerWindowInitialMode(_creatorWindowMode", "macOS creator mode falls beneath saved user mode"),
        ("windowDidEnterFullScreen:", "macOS persists entry into fullscreen"),
        ("windowDidFailToEnterFullScreen:", "macOS clears the startup mode transition guard after failure"),
        ("windowDidFailToExitFullScreen:", "macOS clears the exit transition guard after failure"),
        ('@selector(fullscreen:)', "macOS keeps the existing user fullscreen toggle"),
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
        ("vrPlayerWindowInitialMode(creatorWindowMode", "Windows creator mode falls beneath saved user mode"),
        ("FindResourceW(app,MAKEINTRESOURCEW(13),RT_RCDATA)", "Windows reads the packaged creator mode"),
        ("if(IsZoomed(window))ShowWindow(window,SW_RESTORE);", "Windows exits maximized state before applying a window size"),
        ("L\"창 크기 설정…\"", "Windows settings menu"),
        ("case WindowSettings: showWindowSettings(); break;", "Windows settings action"),
        ("IsDialogMessageW(windowSettingsWindow,&msg)", "Windows settings keyboard navigation"),
        ("chrome::colorControl(reinterpret_cast<HDC>(wp),reinterpret_cast<HWND>(lp),message)", "Windows settings colors follow native player chrome"),
        ("전체 화면을 종료하면 마지막으로 저장한 창 크기를 복원합니다.", "Windows settings explains fullscreen restoration"),
    ):
        require(windows, snippet, label)
    preset_writer = function_body(windows, "void saveWindowPresetPreference()")
    mode_writer = function_body(windows, "void saveWindowModePreference()")
    require(preset_writer, 'saveWindowPreferenceValue(L"preset"', "Windows size changes persist only the user size override")
    require(mode_writer, 'saveWindowPreferenceValue(L"mode"', "Windows mode changes persist only the user mode override")
    if 'saveWindowPreferenceValue(L"mode"' in preset_writer or 'saveWindowPreferenceValue(L"preset"' in mode_writer:
        raise AssertionError("Windows size and mode writes must remain independent")
    require(windows, "if(persist)saveWindowModePreference();", "Windows fullscreen changes save only the mode override")
    require(windows, "applyWindowPreset(static_cast<uint32_t>(selected));saveWindowPresetPreference();", "Windows size changes save only the size override")

    for snippet, label in (
        ("VRPlayerWindowCompact = 1", "compact preset"),
        ("VRPlayerWindowHD = 2", "HD preset"),
        ("VRPlayerWindowLarge = 3", "large preset"),
        ("vrPlayerWindowNormalizedPreset", "invalid preference fallback"),
        ("vrPlayerWindowInitialPreset", "creator default and player override precedence"),
        ("VRPlayerWindowModeFullscreen = 1", "fullscreen mode value"),
        ("vrPlayerWindowInitialMode", "creator mode and player override precedence"),
        ("VRPlayerWindowPreferences", "independent saved size and mode presence"),
        ("vrPlayerWindowSetPreset", "size override update"),
        ("vrPlayerWindowSetMode", "mode override update"),
    ):
        require(shared, snippet, label)

    for snippet, label in (
        ('@"ViberealDefaultWindowPreset"', "macOS reads the packaged creator default"),
        ('@"ViberealDefaultWindowMode"', "macOS reads the packaged creator mode"),
        ("vrPlayerWindowInitialPreset(_creatorWindowPreset", "macOS applies creator default beneath saved preference"),
        ("CoreFoundation/CoreFoundation.h", "macOS validates persisted preference number types"),
        ("FindResourceW(app,MAKEINTRESOURCEW(12),RT_RCDATA)", "Windows reads the packaged creator default"),
        ("vrPlayerWindowInitialPreset(creatorWindowPreset", "Windows applies creator default beneath saved preference"),
        ("vrPlayerWindowInitialMode(creatorWindowMode", "Windows applies creator mode beneath saved preference"),
    ):
        require(mac if "macOS" in label else windows, snippet, label)

    for source, checks in (
        (mac_release_editor, (("기본 창 크기", "macOS producer size label"), ("기본 창 모드", "macOS producer mode label"), ("updateWindowMode:", "macOS producer mode request"))),
        (mac_release_draft, (("windowPreset", "macOS saved draft size"), ("windowMode", "macOS saved draft mode"), ("vrPlayerWindowValidMode", "macOS rejects unsupported mode"))),
        (win_release_dialog, (("기본 창 크기", "Windows producer size label"), ("기본 창 모드", "Windows producer mode label"), ("VRPlayerWindowModeCount", "Windows validates producer mode"), ("draft.windowMode=static_cast<uint32_t>(mode)", "Windows saves selected producer mode"))),
        (release_model, (("windowMode", "shared release model tracks producer mode"), ("saved.value(\"windowMode\",0)!=request_[\"windowMode\"]", "shared receipt validates producer mode"))),
        (release_host, (("\"windowMode\": effective.WindowMode", "host returns saved producer mode"), ("ReleaseWindowMode", "host validates and persists producer mode"))),
        (release_export, (("ViberealDefaultWindowMode", "Mac export embeds producer mode"), ("plan.release.WindowMode", "Windows export receives producer mode"))),
    ):
        for snippet, label in checks:
            require(source, snippet, label)

    draw = function_body(windows_viewport, "bool Viewport::draw(")
    resolve = draw.find("s->ctx->ResolveSubresource(s->backbuffer.Get(),0,s->sceneColor.Get(),0,DXGI_FORMAT_R8G8B8A8_UNORM);")
    backbuffer = draw.find("s->ctx->OMSetRenderTargets(1,s->backbufferTarget.GetAddressOf(),nullptr);", resolve)
    ui_draw = draw.find("s->ui->draw()", backbuffer)
    if resolve < 0 or backbuffer < 0 or ui_draw < 0:
        raise AssertionError("Windows D3D11 MSAA resolve must rebind the backbuffer before runtime UI drawing")

    for snippet, label in (
        ('@"ViberealDefaultGraphicsQuality"', "macOS reads the packaged creator quality"),
        ('[_viewport setRequestedGraphicsQuality:_creatorGraphicsQuality];', "macOS configures quality before opening the game backend"),
    ):
        require(mac, snippet, label)
    require(mac, '@"ViberealDefaultInteractionKey"', "macOS reads the packaged creator interaction key")
    require(mac, 'VRInteractionKeyLabel(interactionCode)', "macOS player help formats the effective interaction key")
    require(mac, '%@/화면 클릭 상호작용', "macOS player help keeps mouse interaction available")
    require(mac_viewport, "interactionBinding(self.interactionKey)", "macOS validates and defaults exported interaction bindings")
    require(mac_viewport, "interactionkey::valid(code)", "macOS rejects malformed packaged interaction bindings")
    require((ROOT / "native/desktop/macos/ProjectReleaseEditor.m").read_text(), "기본 상호작용 키", "macOS release editor exposes creator interaction key")
    require((ROOT / "native/desktop/macos/ProjectReleaseDraft.mm").read_text(), "updateInteractionKey:", "macOS draft persists and validates creator interaction key")
    require(windows, "FindResourceW(app,MAKEINTRESOURCEW(15),RT_RCDATA)", "Windows reads the packaged creator interaction key")
    require(windows, "interactionkey::label(creatorInteractionKey)", "Windows player help formats the effective interaction key")
    require(windows, "DrawTextW(dc, controls.c_str()", "Windows draws the dynamic player control strip")
    require(windows, "interactionkey::fromVirtualKey(static_cast<unsigned int>(msg.wParam))", "Windows maps letter and numeric-pad keys to the shared interaction codes")
    require(windows, "interaction == creatorInteractionKey", "Windows converts the selected key to an interaction pulse")
    require(windows, "if (interaction == \"KeyE\") continue;", "Windows suppresses the legacy E shortcut when another creator key is selected")
    require(interaction_keys, 'code == "KeyW"', "shared key validation reserves movement controls")
    for snippet, label in (
        ("supportsTextureSampleCount:4", "Metal checks 4x sample support"),
        ("d.rasterSampleCount = _metal.sampleCount", "Metal pipeline matches the chosen sample count"),
        ("NSOpenGLPFASamples", "macOS OpenGL requests a supported multisample format"),
        ("vrPlayerGraphicsQualityRequestedSamples", "macOS applies the requested creator quality"),
    ):
        require(mac_viewport, snippet, label)
    for snippet, label in (
        ("FindResourceW(app,MAKEINTRESOURCEW(14),RT_RCDATA)", "Windows reads packaged creator graphics quality"),
        ("std::make_unique<Viewport>(view,creatorGraphicsQuality)", "Windows passes quality into the game renderer"),
    ):
        require(windows, snippet, label)
    for snippet, label in (
        ("CheckMultisampleQualityLevels", "Direct3D checks device multisample support"),
        ("ResolveSubresource", "Direct3D resolves the scene before presentation"),
        ("sampleCount>1", "Direct3D resolves only an MSAA target"),
        ("legacy Windows pixel-format fallback is single-sampled", "Windows OpenGL compatibility fallback remains 1x"),
    ):
        require(windows_viewport, snippet, label)
    for snippet, label in (
        ("GraphicsQuality int", "release metadata carries the creator quality"),
        ("VRPlayerGraphicsQualityStandard = 0", "standard remains the default quality"),
        ("VRPlayerGraphicsQualitySmooth = 1", "smooth is the only higher preset"),
        ("vrPlayerGraphicsQualityChooseSamples", "unsupported samples have a deterministic fallback"),
    ):
        require(release_settings + graphics_quality, snippet, label)
    if not re.search(r"MetadataVersion\s*=\s*5", release_settings):
        raise AssertionError("default save location must use release metadata version 5")
    if not re.search(r"InteractionKeyMetadataVersion\s*=\s*4", release_settings):
        raise AssertionError("interaction key must be version-gated")
    if not re.search(r"SaveLocationMetadataVersion\s*=\s*5", release_settings):
        raise AssertionError("save location must be version-gated")
    for source, checks in (
        (mac_release_editor, (("기본 그래픽 품질", "macOS quality label"), ("updateGraphicsQuality:", "macOS sends quality changes"), ("updateInteractionKey:", "macOS sends creator interaction key changes"), ("기본 저장 위치", "macOS exposes the save-location setting"))),
        (mac_release_draft, (("graphicsQuality", "macOS stores quality draft"), ("vrPlayerGraphicsQualityValid", "macOS rejects invalid quality"), ("updateSaveLocation:", "macOS sends save-location changes"))),
        (win_release_dialog, (("기본 그래픽 품질", "Windows quality label"), ("GraphicsQuality", "Windows reads the quality selection"), ("기본 상호작용 키", "Windows creator interaction key label"), ("interactionkey::choices()", "Windows uses shared allowed interaction choices"), ("기본 저장 위치", "Windows exposes the save-location setting"))),
        (release_model, (("graphicsQuality", "shared model persists quality"), ("interactionkey::valid", "shared model validates creator key"), ("interactionKey", "shared model saves and receives creator key"), ("saveLocation", "shared model saves and receives save location"))),
        (release_host, (("\"graphicsQuality\": effective.GraphicsQuality", "host returns saved quality"), ("ReleaseGraphicsQuality", "host validates and persists quality"), ("\"interactionKey\": effective.InteractionKey", "host returns saved creator key"), ("ReleaseInteractionKey", "host validates and persists creator key"), ("\"saveLocation\": effective.SaveLocation", "host returns saved save location"), ("ReleaseSaveLocation", "host validates and persists save location"))),
        (release_runtime, (("SaveLocation   gamerelease.SaveLocation", "runtime envelope carries save location"), ("project.PlayerSaveLocation = file.SaveLocation", "player restores packaged save location"))),
        (release_export, (("ViberealDefaultGraphicsQuality", "Mac export embeds quality"), ("plan.release.GraphicsQuality", "Windows export receives quality"), ("ViberealDefaultInteractionKey", "Mac export embeds creator key"), ("InteractionKey: plan.release.InteractionKey", "Windows export receives creator key"))),
    ):
        for snippet, label in checks:
            require(source, snippet, label)
    require(manual, "기본 그래픽 품질은", "manual describes the creator graphics default")
    require(manual, "기본 상호작용 키는", "manual describes the native creator interaction key")

    require(manual, 'href="../docs/PLAYER-WINDOW-SETTINGS.ko.md"', "manual link to the player window-size guide")
    for snippet, label in (
        ("플레이어가 처음 열릴 때 사용하던 크기", "guide describes the platform default"),
        ("전체 화면을 종료하면 마지막으로 저장된 창 크기로 돌아온다", "guide describes fullscreen restoration"),
        ("사용자 설정이 없거나 읽을 수 없는 값이면 제작자 기본값을 사용한다", "guide describes creator default fallback"),
        ("HTML 내보내기에는 적용하지 않는다", "guide excludes HTML export"),
        ("플레이어의 저장된 사용자 모드가 제작자 기본 모드보다 우선한다", "guide describes saved user mode override"),
        ("실제 macOS·Windows 빌드와 GUI 인수는 별도로 확인해야 한다", "guide preserves native acceptance as open"),
    ):
        require(guide, snippet, label)

    print("PASS: macOS and Windows player window, graphics-quality, interaction-key, and save-location wiring")


if __name__ == "__main__":
    main()
