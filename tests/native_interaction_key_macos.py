"""Guard the macOS Studio key preference and native playtest routing."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]


def require(source: str, pattern: str, message: str) -> None:
    if not re.search(pattern, source, re.S):
        raise AssertionError(message)


def main() -> None:
    header = (ROOT / "native/desktop/macos/Viewport.h").read_text()
    viewport = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
    studio = (ROOT / "native/desktop/macos/Studio.m").read_text()
    require(header, r"@property\(nonatomic, copy\) NSString \*interactionKey", "viewport has no interaction-key setting")
    require(viewport, r"charactersIgnoringModifiers\.uppercaseString.*?interactionkey::fromAscii.*?self\.interactionKey.*?_interactions\+\+;\s*\[self sendInputPaused:NO\]",
            "macOS keydown does not route the configured interaction key through the cumulative action")
    require(viewport, r"if \(\[\[self key:e\] isEqualToString:@\"KeyE\"\]\) return",
            "the legacy E key can still trigger interaction after rebinding")
    require(viewport, r"- \(void\)keyUp:\(NSEvent \*\)e \{.*?interactionkey::fromAscii.*?\[binding isEqualToString:.*?KeyE.*?return",
            "interaction and legacy E key releases are not consumed by the playtest view")
    require(studio, r"c == 'W'.*?c == 'A'.*?c == 'S'.*?c == 'D'.*?c == 'R'.*?interactionCodes.*?interactionKey",
            "macOS preference choices do not exclude movement, restart, or expose the setting")
    require(studio, r"_viewport\.interactionKey = VRString\(_settings\[@\"interactionKey\"\]\)",
            "macOS does not apply the persisted interaction key to its playtest viewport")
    require(studio, r"@\"interactionKey\"\s*:\s*interactionKey\.selectedItem\.representedObject",
            "macOS preferences do not persist the selected interaction key")
    print("PASS macOS preference source: native playtest key binding is persisted and routed")


if __name__ == "__main__":
    main()
