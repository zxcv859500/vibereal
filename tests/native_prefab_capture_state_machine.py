"""Check native prefab capture controls carry selected state machines end to end."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(text: str, source: str, label: str):
    if text not in source:
        raise AssertionError(f"{label} is missing from native prefab state-machine capture")


def main():
    mac = (ROOT / "native/desktop/macos/PrefabEditor.m").read_text()
    windows = (ROOT / "native/desktop/windows/prefab_editor.cpp").read_text()
    desktop = (ROOT / "internal/studio/desktop.go").read_text()
    command = (ROOT / "internal/studio/desktop_prefabs.go").read_text()
    capture = (ROOT / "internal/studio/prefab_capture.go").read_text()

    require('"prefabStateMachineIds":stateMachines', mac, "macOS capture packet")
    require('_stateMachineChecks', mac, "macOS machine selection controls")
    require('"prefabStateMachineIds", selectedStateMachines', windows, "Windows capture packet")
    require('stateMachineIDs', windows, "Windows machine selection list")
    require('json:"prefabStateMachineIds"', desktop, "desktop request field")
    require('"prefabStateMachineIds"', command, "strict command field allowlist")
    require('StateMachineIDs: op.PrefabStateMachineIDs', command, "command handoff")
    require('wantedStateMachines', capture, "backend machine extraction")
    require('level.Scene.Logic.StateMachines = slices.DeleteFunc', capture, "source graph removal after capture")
    print("PASS: macOS and Windows prefab capture carry selected state machines")


if __name__ == "__main__":
    main()
