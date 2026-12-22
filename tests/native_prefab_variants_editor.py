"""Source guards for the native prefab-variant authoring path."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(text: str, source: str, label: str):
    if text not in source:
        raise AssertionError(f"{label} is missing from prefab-variant authoring")


def main():
    mac_editor = (ROOT / "native/desktop/macos/PrefabEditor.m").read_text()
    mac_editing = (ROOT / "native/desktop/macos/PrefabEditing.m").read_text()
    mac_library = (ROOT / "native/desktop/macos/ProjectPrefabs.m").read_text()
    windows = (ROOT / "native/desktop/windows/prefab_editor.cpp").read_text()
    host = (ROOT / "internal/studio/prefab_authoring.go").read_text()
    wire = (ROOT / "internal/studio/desktop_prefabs.go").read_text()

    require("VRPrefabVariantNameEditor", mac_editor, "macOS variant name form")
    require('"prefabVariantCreate"', mac_editing, "macOS variant command")
    require("saveSelectedPrefabAsVariant:", mac_editing, "macOS instance inspector action")
    require("current[@\"prefabId\"]", mac_editing, "macOS variant receipt check")
    require("variant && [action[1] isEqual:@\"editSelectedPrefab:\"]", mac_editing, "macOS direct variant edit guard")
    require("직접 편집할 수 없으며", mac_library, "macOS library variant guidance")
    require("VRPrefabDescendsFrom", mac_editor, "macOS inherited-instance binding coverage")
    require("authoringPrefabSpawnUsage", mac_editor, "macOS descendant prefab-generation usage")
    require("VRProjectPrefabDescendsFrom", mac_library, "macOS library descendant usage display")
    require("현재 값을 새 변형으로 저장…", windows, "Windows variant action")
    require('"type", "prefabVariantCreate"', windows, "Windows variant command")
    require('current->at("prefabId") == originalPrefabID', windows, "Windows variant transition receipt")
    require("variantOf", windows, "Windows inherited variant display/guard")
    require("prefabDerivesFrom", windows, "Windows inherited-instance binding coverage")
    require('prefabDerivesFrom(s, u.at("prefabId").get<std::string>(), id)', windows, "Windows descendant prefab-generation usage")
    require('"prefabVariantCreate": {"instanceId", "name"}', wire, "closed host command schema")
    require("createPrefabVariant", host, "host variant transaction")
    require("expandedPrefabDefinition", host, "host inherited source resolution")
    print("PASS: macOS and Windows expose named inherited variants with guarded direct editing")


if __name__ == "__main__":
    main()
