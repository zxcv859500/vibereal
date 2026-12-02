"""AppKit prefab forms plus request/receipt isolation; private binaries only.

python3 tests/native_prefab_macos.py --state build/qa-timeline-macos/state.json
A supplied state fixture verifies forms, not a host integration pass.
"""
from pathlib import Path
import argparse, subprocess, json
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'build/qa-prefab-macos';OUT.mkdir(parents=True,exist_ok=True)
p=argparse.ArgumentParser();p.add_argument('--state',required=True);args=p.parse_args()
state=json.loads(Path(args.state).read_text());assert state['componentCatalog']['version']>=6
fixture=OUT/'state.json';fixture.write_text(json.dumps(state,ensure_ascii=False))
sources=['BehaviorForms.m','LogicEditor.m','ExpressionEditor.m','ActorRequirements.m','BehaviorValidation.m','ActionTree.m', 'SpawnForm.m','FunctionEditor.m','WorkspaceChrome.m','ComponentEditor.m','PrefabEditor.m','PrefabEditing.m','ProjectPrefabs.m','ConnectionFailure.m']
binary=OUT/'prefab-forms'
subprocess.run(['xcrun','clang','-fobjc-arc','-mmacosx-version-min=12.0','-Wno-deprecated-declarations',str(ROOT/'tests/native_prefab_macos.m'),*[str(ROOT/'native/desktop/macos'/s) for s in sources],'-framework','AppKit','-framework','QuartzCore','-o',str(binary)],check=True)
subprocess.run([str(binary),str(fixture),str(OUT/'edited.json')],check=True,timeout=90)
