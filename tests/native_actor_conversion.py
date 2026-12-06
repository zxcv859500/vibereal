"""Source-level parity checks for explicit legacy actor conversion commands."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(text: str, source: str, label: str):
    if text not in source:
        raise AssertionError(f"{label} is missing from actor conversion wiring")


def main():
    backend = (ROOT / "internal/studio/desktop_edits.go").read_text()
    transaction = (ROOT / "internal/studio/desktop_project.go").read_text()
    catalog = (ROOT / "internal/studio/behavior_catalog.go").read_text()
    macos = (ROOT / "native/desktop/macos/BehaviorEditing.m").read_text()
    windows = (ROOT / "native/desktop/windows/main.cpp").read_text()

    require('case "convertPlayer", "convertActor":', backend, "Go conversion operation")
    require("convertLegacyActorObject(object, s.Speed)", backend, "profile-backed component mapping")
    require('kind == "convertActor" || kind == "convertPlayer"', transaction, "format-17 transaction")
    require('"actorProfiles": actorProfiles', catalog, "shared actor catalog")
    require('@{@"type":@"convertActor",@"selection":_selection}', macos, "macOS selected actor request")
    require('sendSelection("convertActor")', windows, "Windows selected actor request")
    print("PASS: selected legacy actor conversion is wired in both native editors")


if __name__ == "__main__":
    main()
