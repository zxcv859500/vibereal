"""Check that native viewport clicks become gameplay interact pulses only when UI declines them."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]


def method(source: str, start: str, end: str) -> str:
    begin = source.index(start)
    finish = source.index(end, begin)
    return source[begin:finish]


def require(source: str, pattern: str, message: str) -> None:
    if not re.search(pattern, source, re.S):
        raise AssertionError(message)


def main() -> None:
    viewport_h = (ROOT / "native/desktop/macos/Viewport.h").read_text()
    viewport_m = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
    runtime_h = (ROOT / "native/desktop/macos/GameUIRuntime.h").read_text()
    runtime_m = (ROOT / "native/desktop/macos/GameUIRuntime.mm").read_text()
    studio_m = (ROOT / "native/desktop/macos/Studio.m").read_text()
    player_m = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
    win_studio = (ROOT / "native/desktop/windows/main.cpp").read_text()
    win_player = (ROOT / "native/desktop/windows/player.cpp").read_text()

    require(viewport_h, r"inputChanged\).*NSInteger jumps, NSInteger interacts, BOOL paused",
            "macOS viewport callback does not carry the cumulative interact counter")
    require(runtime_h, r"-\s*\(BOOL\)pointerDownX:", "macOS UI hit testing does not report click consumption")
    require(runtime_m, r"-\s*\(BOOL\)pointerDownX:.*?return _controller\.pointerDown\(x,y\)",
            "macOS wrapper does not preserve the shared UI controller's hit result")
    mouse_down = method(viewport_m, "- (void)mouseDown:(NSEvent *)e {", "- (void)mouseDragged:")
    require(mouse_down,
            r"pointerDownX:.*?\)return;.*?_ui\.blocksGameplay\|\|!self\.window\.keyWindow\)return;.*?_interactions\+\+;\[self sendInputPaused:NO\]",
            "macOS click is not gated by consumed UI, blocked phase, and key-window state")
    require(viewport_m, r"-\s*\(void\)resetInputCounters\s*\{\s*_jumps=0;_interactions=0;",
            "macOS restart does not clear the native input counters")
    require(studio_m, r"inputChanged = \^\(NSArray \*keys, NSInteger jumps, NSInteger interacts, BOOL paused\).*?@\"interact\"\s*:\s*@\(interacts\)",
            "macOS Studio does not forward click interaction counts to the host")
    require(studio_m, r"replay = \^\{.*?resetInputCounters.*?send:@\"play\"",
            "macOS Studio restart does not reset counters before starting a new host session")
    require(player_m, r"inputChanged = \^\(NSArray \*keys, NSInteger jumps, NSInteger interacts, BOOL paused\).*?input:keys jumps:jumps interacts:interacts paused:paused",
            "macOS player callback drops click interaction counts")
    require(player_m, r"-\s*\(void\)input:.*?@\"interact\"\s*:\s*@\(interacts\)",
            "macOS player does not serialize the click interaction counter")
    require(player_m, r"restartPrepared\s*\{.*?resetInputCounters.*?send:@\{@\"type\":@\"playGame\"\}",
            "macOS player restart does not reset counters before starting a new host session")

    win_input = method(win_studio, "void input(bool paused = false) {", "void releaseKeys(")
    require(win_input, r"\{\"interact\", interactionCount\}",
            "Windows Studio does not serialize click interaction counts")
    studio_click = method(win_studio, "case WM_LBUTTONDOWN:", "case WM_MOUSEMOVE:")
    require(studio_click,
            r"runtimeUIPointerDown.*?if\(consumed\).*?return 0;.*?if\(blocked\|\|!appActive\)return 0;.*?\+\+interactionCount;input\(\)",
            "Windows Studio does not separate consumed/blocked UI clicks from world interaction")
    player_input = method(win_player, "void input() {", "void pauseGame(")
    require(player_input, r"\{\"interact\", interacts\}",
            "Windows player does not serialize click interaction counts")
    player_click = method(win_player, "case WM_LBUTTONDOWN:{", "case WM_LBUTTONUP:")
    require(player_click,
            r"runtimeUIPointerDown.*?if\(consumed\).*?return 0;.*?if\(blocked\|\|paused\)return 0;.*?\+\+interacts;input\(\)",
            "Windows player does not separate consumed/blocked UI clicks from world interaction")
    require(player_click, r"if\(!playing\|\|!active\|\|connectionFailed\|\|closeRequested\)return 0",
            "Windows player accepts gameplay clicks while inactive or disconnected")
    require(player_m, r"VRInteractionKeyLabel\(interactionCode\).*?%@/화면 클릭 상호작용",
            "macOS player instructions do not show the authored interaction key")
    require(player_m, r"!strchr\(\"WASDR\"",
            "macOS player help must fall back from reserved movement and restart keys")
    require(win_player, r"interactionkey::label\(creatorInteractionKey\).*?DrawTextW\(dc, controls\.c_str\(\)",
            "Windows player instructions do not show the authored interaction key")
    require(player_m, r"return @\"E\";", "macOS player help does not fall back to the default E key")
    require(win_player, r"interactionkey::label\(creatorInteractionKey\)",
            "Windows player help does not share the validated interaction-key label")
    print("PASS macOS and Windows pointer-to-interact routing and UI input isolation")


if __name__ == "__main__":
    main()
