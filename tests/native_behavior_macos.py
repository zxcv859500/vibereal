"""Run actual AppKit behavior forms against current host metadata.

macOS GUI session + Command Line Tools:
    python3 tests/native_behavior_macos.py build/vibereal-behavior
Builds a temporary form test executable; never updates native/bin or release.
"""
from pathlib import Path
import json
import subprocess
import sys
import tempfile
import shutil
from native_pipe import Studio

root = Path(__file__).resolve().parents[1]
host_path = Path(sys.argv[1]).resolve()
sdk = Path(subprocess.check_output(["xcrun", "--sdk", "macosx", "--show-sdk-path"], text=True).strip())
with tempfile.TemporaryDirectory(prefix="vibereal-behavior-ui-") as folder:
    folder = Path(folder)
    host = Studio(host_path, folder / "project")
    def send(packet):
        packet = dict(packet)
        host.send(packet.pop("type"), **packet)
    def state_matching(predicate):
        return host.expect("state", predicate)
    try:
        send({"type": "ready"})
        state_matching(lambda state: "componentCatalog" in state)
        send({"type": "add", "kind": "entity"})
        state = state_matching(lambda state: any(o["type"] == "entity" for o in state["scene"]["objects"]))
        fixture, output, binary = folder / "state.json", folder / "edited.json", folder / "native-behavior-test"
        fixture.write_text(json.dumps(state, ensure_ascii=False))
        files = ["BehaviorForms.m", "ComponentEditor.m", "LogicEditor.m", "ExpressionEditor.m", "ActorRequirements.m", "BehaviorValidation.m", "ActionTree.m", "SpawnForm.m", "FunctionEditor.m", "WorkspaceChrome.m"]
        subprocess.run(["xcrun", "clang", "-isysroot", str(sdk), "-fobjc-arc", "-mmacosx-version-min=12.0",
                        str(root / "tests/native_behavior_macos.m"),
                        *[str(root / "native/desktop/macos" / name) for name in files],
                        "-framework", "AppKit", "-framework", "QuartzCore", "-o", str(binary)], check=True)
        subprocess.run([str(binary), str(fixture), str(output)], check=True, timeout=35)
        artifacts = root / "build/qa-behavior-macos"
        artifacts.mkdir(parents=True, exist_ok=True)
        for image in folder.glob("edited.json.*.png"):
            shutil.copy2(image, artifacts / image.name.removeprefix("edited.json."))
        edited = json.loads(output.read_text())
        send({"type": "update", "object": edited["emptyObject"]})
        state_matching(lambda state: edited["emptyObject"] in state["scene"]["objects"])
        send({"type": "update", "object": edited["object"]})
        state_matching(lambda state: edited["object"] in state["scene"]["objects"])
        send({"type": "logicSet", "logic": edited["logic"]})
        state_matching(lambda state: state["scene"].get("logic") == edited["logic"])
        print("PASS Go host accepted native component and logic output")
    finally:
        host.close()
