"""Guard the Windows Studio key preference and native playtest routing."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1]


def require(source: str, pattern: str, message: str) -> None:
    if not re.search(pattern, source, re.S):
        raise AssertionError(message)


def main() -> None:
    source = (ROOT / "native/desktop/windows/main.cpp").read_text()
    require(source, r"#include \"\.\./shared/interaction_key\.hpp\"", "Windows Studio does not include the shared key model")
    require(source, r"interactionkey::choices\(\).*?addField\(\"interactionKey\".*?interactionCodes, interactionLabels",
            "Windows preferences do not show supported key choices")
    require(source, r"\{\"interactionKey\", value\(\"interactionKey\"\)\}", "Windows preferences do not save the key")
    require(source, r"!interactionKey\.empty\(\).*?interactionkey::fromVirtualKey.*?interactionKey.*?down && !repeat.*?\+\+interactionCount; input\(\)",
            "Windows playtest does not emit an interaction pulse for the selected key")
    require(source, r"if \(k == \"KeyE\"\) return 0", "legacy E can still trigger after selecting another key")
    print("PASS Windows preference source: native playtest key binding is persisted and routed")


if __name__ == "__main__":
    main()
