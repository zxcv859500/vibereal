"""AppKit project-function forms; optional real format-8 Go/engine integration.

python3 tests/native_project_functions_macos.py build/vibereal-project-functions-qa
python3 tests/native_project_functions_macos.py --state build/qa-functions-macos/state.json
The --state mode only checks forms, adapting catalog.version to 4; it is not a
host/engine pass. Writes QA artifacts only; no release/native/bin changes.
"""
from pathlib import Path
import argparse, json, subprocess, sys, tempfile
from native_pipe import Studio
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'build/qa-project-functions-macos'
OUT.mkdir(parents=True,exist_ok=True)
p=argparse.ArgumentParser();p.add_argument('host',nargs='?');p.add_argument('--state');args=p.parse_args()
assert bool(args.host)^bool(args.state),'provide host or --state'
with tempfile.TemporaryDirectory(prefix='vibereal-project-function-ui-') as tmp:
    host=Studio(Path(args.host).resolve(),Path(tmp)/'data') if args.host else None
    try:
        if host:
            host.send('ready');state=host.expect('state');assert state['componentCatalog']['version']>=4
            # The untouched native manager represents an absent authored logic as
            # empty logic1. Saving an empty/shared-only draft must retain that absence.
            original_scene=state['scene']
            empty_logic=dict(version=1,variables=[],rules=[])
            assert 'logic' not in original_scene
            host.send('logicSet',logic=empty_logic,projectFunctions=[],
                      baseProjectRevision=state['projectRevision'],levelId=state['editLevelId'])
            state=host.expect('state',lambda x:x['projectRevision']!=state['projectRevision'])
            assert state['scene']==original_scene, 'empty function draft promoted an untouched legacy scene'
            shared_only=[dict(id='only',name='공용 정의만',parameters=[],locals=[],returnType='void',actions=[dict(type='return')])]
            host.send('logicSet',logic=empty_logic,projectFunctions=shared_only,
                      baseProjectRevision=state['projectRevision'],levelId=state['editLevelId'])
            state=host.expect('state',lambda x:x.get('projectFunctions')==shared_only)
            assert state['scene']==original_scene, 'shared-only definition changed untouched level format'
            host.send('undo');state=host.expect('state',lambda x:x.get('projectFunctions')==[])
            assert state['scene']==original_scene
            print('PASS absent-logic legacy no-op and shared-only save preserve scene version/data')
        else:
            state=json.loads(Path(args.state).read_text());state['componentCatalog']['version']=4
        fixture=OUT/'state.json';fixture.write_text(json.dumps(state,ensure_ascii=False))
        binary=OUT/'project-functions-ui';output=OUT/'edited.json'
        sources=['BehaviorForms.m','LogicEditor.m','ExpressionEditor.m', 'ActorRequirements.m','BehaviorValidation.m','ActionTree.m', 'SpawnForm.m',
                 'FunctionEditor.m','WorkspaceChrome.m','BehaviorEditing.m','ComponentEditor.m']
        subprocess.run(['xcrun','clang','-fobjc-arc','-mmacosx-version-min=12.0',str(ROOT/'tests/native_project_functions_macos.m'),
                        *[str(ROOT/'native/desktop/macos'/n) for n in sources],'-framework','AppKit','-framework','QuartzCore','-o',str(binary)],check=True)
        subprocess.run([str(binary),str(fixture),str(output)],check=True,timeout=90)
        if host:
            authored=json.loads(output.read_text())
            host.send('logicSet',**authored,baseProjectRevision=state['projectRevision'],levelId=state['editLevelId'])
            accepted=host.expect('state',lambda x:x['scene'].get('logic')==authored['logic'] and x.get('projectFunctions')==authored['projectFunctions'])
            assert accepted['scene']['version']==8 and accepted['scene']['logic']['version']==4
            assert 'projectFunctions' not in accepted['scene']
            host.send('play');host.expect('state',lambda x:x['playing'])
            host.expect('frame',lambda x:x['frame'].get('logic',{}).get('variables',{}).get('level:total')==42)
            host.send('stop');stopped=host.expect('state',lambda x:not x['playing'])
            assert stopped['scene']['logic']==authored['logic'] and stopped['projectFunctions']==authored['projectFunctions']
            host.send('undo');host.expect('state',lambda x:x.get('projectFunctions')==[])
            host.send('redo');host.expect('state',lambda x:x.get('projectFunctions')==authored['projectFunctions'])
            print('PASS actual Go atomic library+logic, same-ID scopes, return42, no scene leakage, stop/undo/redo')
            host.send('open',path=str(ROOT/'examples/Shared-Workshop.vibereal.json'))
            shared=host.expect('state',lambda x:len(x.get('levels',[]))==2 and len(x.get('projectFunctions',[]))>1)
            before=(Path(tmp)/'data/project.json').read_bytes()
            changed=json.loads(json.dumps(shared['projectFunctions']))
            changed[0]['parameters'].append(dict(id='required',name='필수 새 인자',type='number'))
            host.send('logicSet',logic=shared['scene']['logic'],projectFunctions=changed,
                      baseProjectRevision=shared['projectRevision'],levelId=shared['editLevelId'])
            host.expect('notice',lambda x:not x.get('pending',False))
            host.send('ready');rejected=host.expect('state',lambda x:x.get('projectRevision')==shared['projectRevision'])
            assert rejected['scene']==shared['scene'] and rejected['projectFunctions']==shared['projectFunctions']
            assert (Path(tmp)/'data/project.json').read_bytes()==before
            assert (rejected['canUndo'],rejected['canRedo'])==(shared['canUndo'],shared['canRedo'])
            assert any(len(u['levels'])==2 for u in shared['projectFunctionUsage'])
            changed=json.loads(json.dumps(shared['projectFunctions']))
            next(f for f in changed if f['id']=='bump')['locals'][0]['initial']=10
            host.send('logicSet',logic=shared['scene']['logic'],projectFunctions=changed,
                      baseProjectRevision=shared['projectRevision'],levelId=shared['editLevelId'])
            saved=host.expect('state',lambda x:x.get('projectFunctions')==changed)
            for level in saved['levels']:
                host.send('levelSelect',levelId=level['id']);selected=host.expect('state',lambda x:x.get('editLevelId')==level['id'])
                host.send('play');playing=host.expect('state',lambda x:x['playing'])
                assert playing['projectRevision']==selected['projectRevision']
                host.expect('frame',lambda x:x['frame'].get('logic',{}).get('variables',{}).get('level:sharedResult')==12)
                host.send('stop');stopped=host.expect('state',lambda x:not x['playing'])
                assert stopped['projectRevision']==selected['projectRevision'] and stopped['projectFunctions']==changed
            print('PASS real two-level usage, invalid signature atomic rejection/file/history preservation, central edit propagation and stable play revision')
        else:print('PASS forms-only fixture; real host integration not run')
    finally:
        if host:host.close()
