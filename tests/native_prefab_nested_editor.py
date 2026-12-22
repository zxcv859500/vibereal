"""Check native prefab editors capture and remove retained nested links."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(text: str, source: str, label: str):
    if text not in source:
        raise AssertionError(f"{label} is missing from native nested-prefab editing")


def main():
    mac = (ROOT / "native/desktop/macos/PrefabEditor.m").read_text()
    mac_editing = (ROOT / "native/desktop/macos/PrefabEditing.m").read_text()
    windows = (ROOT / "native/desktop/windows/prefab_editor.cpp").read_text()
    go = (ROOT / "internal/studio/prefab_authoring.go").read_text()

    require('@[@"계층",@"입력",@"동작",@"사용처·연결",@"하위 프리팹"]', mac, "macOS nested-prefab tab")
    require('_tabs.selectedSegment==4', mac, "macOS nested-link selection")
    require('removeObjectAtIndex:i', mac, "macOS nested-link removal")
    require('initWithScene:_scene root:_selection owners:_prefabOwners', mac_editing, "macOS nested-aware capture request")
    if '중첩 프리팹은 지원하지 않습니다.' in mac_editing or 'if(_prefabOwners[@"objects"][identifier])' in mac_editing:
        raise AssertionError("macOS capture must pass nested instances to the host validator")
    require('button(L"하위 연결 해제…", 38', windows, "Windows nested-link control")
    require('if (id == 38)', windows, "Windows nested-link handler")
    require('draft.erase("nested")', windows, "Windows nested-link removal")
    require('in.RuleOrder = reconcilePrefabRuleOrder(in.RuleOrder, expanded)', go, "backend rule-order refresh")
    print("PASS: macOS capture and macOS/Windows nested-link removal contracts")


if __name__ == "__main__":
    main()
