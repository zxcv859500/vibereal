"""Check both native editors are wired to state graph authoring and project gating."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def require(text: str, source: str, label: str):
    if text not in source:
        raise AssertionError(f"{label} is missing from native state-machine editor")


def main():
    windows = (ROOT / "native/desktop/windows/behavior_editor.cpp").read_text()
    macos = (ROOT / "native/desktop/macos/LogicEditor.m").read_text()
    desktop = (ROOT / "internal/studio/desktop.go").read_text()
    mac_state = (ROOT / "native/desktop/macos/Studio.m").read_text()
    mac_entry = (ROOT / "native/desktop/macos/BehaviorEditing.m").read_text()
    prefab = (ROOT / "native/desktop/macos/PrefabEditor.m").read_text()

    require('"projectFormat": d.project.Version', desktop, "project format state")
    require('projectFormat",0)>=13', windows, "Windows format gate")
    require('if(env.state.value("projectFormat",0)>=13)button(L"상태 머신"', windows, "Windows graph tab")
    require("StateMachineEditor", windows, "Windows graph editor")
    require("ActionTree", windows, "Windows entry/exit and transition action tree")
    require("statemachine::synchronizeVariable(logicDraft,machine)", windows, "Windows leaf-option synchronization")
    require("values::validateLogic(logicDraft,context)", windows, "Windows graph validation")

    require("_projectFormat = [packet[@\"projectFormat\"] integerValue]", mac_state, "macOS project format state")
    require('catalog[@"projectFormat"]=@(_projectFormat)', mac_entry, "macOS editor format handoff")
    require('if([catalog[@"projectFormat"] integerValue]>=13)[tabs addObject:@"상태 머신"]', macos, "macOS format-gated graph tab")
    require("VRStateMachineEditor", macos, "macOS graph editor")
    require("VRStateDefinitionEditor", macos, "macOS hierarchical state form")
    require("VRTransitionDefinitionEditor", macos, "macOS transition form")
    require("syncGraphVariable(_logic,_machine,error)", macos, "macOS leaf-option synchronization")
    require("VRBehaviorProjectError(_logic,_catalog,_scene,_projectFunctions)", macos, "macOS graph validation")
    require('@"stateMachines"', prefab, "macOS prefab logic promotion")
    print("PASS: Windows and macOS state graph editor wiring")


if __name__ == "__main__":
    main()
