"""Check behavior-version promotion in the Windows CPU validator and macOS source."""
from pathlib import Path
import os
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    windows = (ROOT / "native/desktop/windows/behavior_validation.cpp").read_text()
    windows_editor = (ROOT / "native/desktop/windows/behavior_editor.cpp").read_text()
    macos = (ROOT / "native/desktop/macos/BehaviorValidation.m").read_text()
    mac_actions = (ROOT / "native/desktop/macos/ActionTree.m").read_text()
    windows_actions = (ROOT / "native/desktop/windows/behavior_actions.cpp").read_text()
    if 'if(logic.contains("stateMachines"))version=std::max(version,9);' not in windows:
        raise AssertionError("Windows logic normalization does not promote explicit stateMachines to format 9")
    if 'kind=="operation"&&op=="overlaps"?10' not in windows:
        raise AssertionError("Windows logic normalization does not promote overlaps to behavior 10")
    if 'kind=="operation"&&op=="hypot"?16' not in windows:
        raise AssertionError("Windows logic normalization does not promote hypot to behavior 16")
    if 'type=="impulse"?11:' not in windows:
        raise AssertionError("Windows logic normalization does not promote impulse to behavior 11")
    if 'for(const auto &machine:logic.value("stateMachines",Json::array()))' not in windows:
        raise AssertionError("Windows logic normalization does not inspect state-machine actions and conditions")
    if windows.index('if(logic.contains("stateMachines"))version=std::max(version,9);') < windows.index("for(const auto &v:c.variables)"):
        raise AssertionError("Windows format-9 floor runs before variable promotion and can be lowered")
    if 'if(version>=9){if(!expected.contains("stateMachines"))expected["stateMachines"]=Json::array();}else expected.erase("stateMachines");' not in windows_editor:
        raise AssertionError("Windows logic normalization does not retain the required format-9 array")
    if 'if(logic[@"stateMachines"])version=MAX(version,9);' not in macos:
        raise AssertionError("macOS logic normalization does not promote explicit stateMachines to format 9")
    if '[value[@"op"] isEqual:@"overlaps"])version=10;' not in macos:
        raise AssertionError("macOS logic normalization does not promote overlaps to behavior 10")
    if '[kind isEqual:@"operation"] && [value[@"op"] isEqual:@"hypot"])version=16;' not in macos:
        raise AssertionError("macOS logic normalization does not promote hypot to behavior 16")
    if 'if([type isEqual:@"impulse"])version=11;' not in macos:
        raise AssertionError("macOS logic normalization does not promote impulse to behavior 11")
    if 'if([type isEqual:@"setVelocity"])version=12;' not in macos:
        raise AssertionError("macOS logic normalization does not promote setVelocity to behavior 12")
    if 'if([type isEqual:@"setAngularVelocity"])version=13;' not in macos:
        raise AssertionError("macOS logic normalization does not promote setAngularVelocity to behavior 13")
    if 'if([type isEqual:@"applyForce"])version=14;' not in macos:
        raise AssertionError("macOS logic normalization does not promote applyForce to behavior 14")
    if 'if([type isEqual:@"respawn"])version=15;' not in macos:
        raise AssertionError("macOS logic normalization does not promote respawn to behavior 15")
    if 'if([type isEqual:@"setRespawnPoint"])version=16;' not in macos:
        raise AssertionError("macOS logic normalization does not promote setRespawnPoint to behavior 16")
    if 'if([@[@"playAudio",@"stopAudio"] containsObject:type])version=17;' not in macos:
        raise AssertionError("macOS logic normalization does not promote WAV actions to behavior 17")
    if 'if([type isEqual:@"navigate"])version=18;' not in macos or 'type=="navigate"?18:' not in windows:
        raise AssertionError("native logic normalization does not promote navigation to behavior 18")
    if 'validateActor(target,c,true)' not in windows or 'components.at("collider").value("kind","")=="dynamic"' not in windows:
        raise AssertionError("Windows validator does not accept only controller or dynamic-collider navigation targets")
    if 'actorValueError(a[@"target"],c,YES,@[],NO)' not in macos or 'controller 또는 동적 collider' not in macos:
        raise AssertionError("macOS validator does not accept controller or dynamic-collider navigation targets")
    if 'if([kind isEqual:@"respawn"])' not in macos or 'if([kind isEqual:@"setRespawnPoint"])' not in macos or 'if(type=="respawn") {' not in windows or 'else if(type=="setRespawnPoint") {' not in windows:
        raise AssertionError("native validators do not validate the target-only respawn action")
    if '@"respawn"' not in mac_actions or '@"setRespawnPoint"' not in mac_actions or 'd.at("id")!="respawn"' not in windows_actions or 'd.at("id")!="setRespawnPoint"' not in windows_actions:
        raise AssertionError("native project function editors do not keep respawn out of shared functions")
    if 'projectFunction"] boolValue] && ([kind isEqual:@"respawn"] || [kind isEqual:@"setRespawnPoint"])' not in macos:
        raise AssertionError("macOS project-function validation does not reject respawn input")
    if 'c.projectFunction||(type!="respawn"&&type!="setRespawnPoint")' not in windows:
        raise AssertionError("Windows project-function validation does not reject respawn input")
    if 'if([event[@"type"] isEqual:@"update"])version=MAX(version,14);' not in macos:
        raise AssertionError("macOS logic normalization does not promote update events to behavior 14")
    if 'type=="setVelocity"?12:type=="impulse"?11:' not in windows:
        raise AssertionError("Windows logic normalization does not promote setVelocity to behavior 12")
    if 'type=="setAngularVelocity"?13:type=="setVelocity"?12:' not in windows:
        raise AssertionError("Windows logic normalization does not promote setAngularVelocity to behavior 13")
    if 'type=="setRespawnPoint"?16:type=="respawn"?15:type=="applyForce"?14:' not in windows:
        raise AssertionError("Windows logic normalization does not promote setRespawnPoint to behavior 16")
    if 'type=="playAudio"||type=="stopAudio")?17:' not in windows:
        raise AssertionError("Windows logic normalization does not promote WAV actions to behavior 17")
    if 'c.projectFunction||(type!="playAudio"&&type!="stopAudio")' not in windows:
        raise AssertionError("Windows project-function validation does not reject WAV actions")
    if 'c[@"projectFunction"] boolValue] && ([kind isEqual:@"playAudio"] || [kind isEqual:@"stopAudio"])' not in macos:
        raise AssertionError("macOS project-function validation does not reject WAV actions")
    if 'c.uiAction||type!="stopAudio"' not in windows or '게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.' not in windows:
        raise AssertionError("Windows UI-action validation does not constrain one-shot effects WAVs")
    if 'c[@"uiAction"] boolValue] && [kind isEqual:@"stopAudio"]' not in macos or '게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.' not in macos:
        raise AssertionError("macOS UI-action validation does not constrain one-shot effects WAVs")
    if 'provided->uiAction)||(d.at("id")!="stopAudio"&&d.at("id")!="navigate")' not in windows_actions:
        raise AssertionError("Windows UI action menu does not expose playable effects WAVs")
    if 'context[@"uiAction"] boolValue] && [@[@"stopAudio",@"navigate"] containsObject:d[@"id"]]' not in mac_actions:
        raise AssertionError("macOS UI action menu does not expose playable effects WAVs")
    if 'c.event.value("type","")=="update")version=std::max(version,14);' not in windows:
        raise AssertionError("Windows logic normalization does not promote update events to behavior 14")
    if 'type=="setAngularVelocity"?-720:physical?-100:' not in windows or 'type=="setAngularVelocity"?720:physical?100:' not in windows:
        raise AssertionError("Windows validator does not use the degree-per-second range for setAngularVelocity")
    catalog_wrappers = (
        "tests/behavior_pipe.py",
        "tests/native_timeline_macos.py",
        "tests/native_project_functions_windows.py",
        "tests/native_properties_windows.py",
        "tests/native_behavior_windows.py",
        "tests/native_prefab_windows.py",
        "tests/native_timeline_windows.py",
    )
    for name in catalog_wrappers:
        source = (ROOT / name).read_text()
        if not re.search(r"componentCatalog['\"]\]\s*\[\s*['\"]version['\"]\]\s*==\s*18", source):
            raise AssertionError(f"{name} does not expect component catalog version 18")
    if 'for(NSDictionary *machine in logic[@"stateMachines"])' not in macos or 'actionVersion(state[@"onEnter"],context)' not in macos or 'valueVersion(condition[@"value"],context)' not in macos:
        raise AssertionError("macOS logic normalization does not inspect state-machine actions and transition conditions")
    if macos.index('if(logic[@"stateMachines"])version=MAX(version,9);') < macos.index("for(NSDictionary *v in logic[@\"variables\"])"):
        raise AssertionError("macOS format-9 floor runs before variable promotion and can be lowered")
    if 'version=MAX(version,[logic[@"version"] integerValue]);' not in macos:
        raise AssertionError("macOS logic normalization does not preserve the input format floor")
    if 'version=std::max(version,logic.value("version",1));' not in windows:
        raise AssertionError("Windows logic normalization does not preserve the input format floor")
    if 'if(version>=9){if(!out[@"stateMachines"])out[@"stateMachines"]=@[];}' not in macos:
        raise AssertionError("macOS logic normalization does not retain the required format-9 array")
    logic_editor = (ROOT / "native/desktop/macos/LogicEditor.m").read_text()
    if '_logic[@"version"]=@(MAX(9,[_logic[@"version"] integerValue]));' not in logic_editor:
        raise AssertionError("macOS state-machine editor can lower a behavior-10 draft")

    env = {key: value for key, value in os.environ.items()
           if not key.endswith("_API_KEY") and not key.startswith("VIBEREAL_TEST_")}
    with tempfile.TemporaryDirectory(prefix="vibereal-fsm-promotion-") as temporary:
        binary = Path(temporary) / "native_state_machine_version"
        subprocess.run([
            "c++", "-std=c++17", "-O0", "-ffunction-sections", "-fdata-sections",
            str(ROOT / "tests/native_state_machine_version.cpp"),
            str(ROOT / "native/desktop/windows/behavior_validation.cpp"),
            "-Wl,--gc-sections", "-o", str(binary),
        ], cwd=ROOT, env=env, check=True)
        subprocess.run([str(binary)], cwd=ROOT, env=env, check=True)
    print("PASS: native source wiring, Windows CPU promotion through behavior 18 including NPC navigation, and macOS format preservation")


if __name__ == "__main__":
    main()
