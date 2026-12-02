"""Actual AppKit property authoring and format-9 host/runtime round trip.

python3 tests/native_properties_macos.py build/qa-properties-host
Requires a macOS GUI session; writes only build/qa-properties-macos and temp data.
No AI requests or official helpers/templates/releases are changed.
"""
from pathlib import Path
import json
import subprocess
import sys
import tempfile
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'build/qa-properties-macos'
OUT.mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(prefix='vibereal-properties-') as temporary:
    host = Studio(Path(sys.argv[1]).resolve(), Path(temporary) / 'data')
    try:
        host.send('ready')
        state = host.expect('state')
        assert state['componentCatalog']['version'] >= 5
        previous = {o['id'] for o in state['scene']['objects']}
        host.send('add', kind='entity')
        state = host.expect('state', lambda p: len(p['scene']['objects']) > len(previous))
        actor = next(o for o in state['scene']['objects'] if o['id'] not in previous)
        actor = dict(actor, name='속성 대상', x=3, z=0)
        actor['components']['collider'] = dict(kind='static', shape='box', mass=1, friction=.5,
                                               bounce=0, size=[1, 1, 1], offset=[0, .5, 0])
        host.send('update', object=actor)
        state = host.expect('state', lambda p: actor in p['scene']['objects'])
        logic = dict(version=1, variables=[dict(id='total', name='현재 위치', scope='level', type='number', initial=0),
                                          dict(id='mass', name='현재 질량', scope='level', type='number', initial=-1)], rules=[])
        host.send('logicSet', logic=logic)
        state = host.expect('state', lambda p: p['scene'].get('logic') == logic)
        state['qaActor'] = actor['id']
        fixture, output, binary = [OUT / n for n in ('state.json', 'edited.json', 'properties-ui')]
        fixture.write_text(json.dumps(state, ensure_ascii=False))
        sources = ['BehaviorForms.m', 'LogicEditor.m', 'ExpressionEditor.m', 'ActorRequirements.m',
                   'BehaviorValidation.m', 'ActionTree.m', 'SpawnForm.m', 'FunctionEditor.m', 'WorkspaceChrome.m']
        subprocess.run(['xcrun', 'clang', '-fobjc-arc', '-mmacosx-version-min=12.0',
                        str(ROOT / 'tests/native_properties_macos.m'),
                        *[str(ROOT / 'native/desktop/macos' / n) for n in sources],
                        '-framework', 'AppKit', '-framework', 'QuartzCore', '-o', str(binary)], check=True)
        subprocess.run([str(binary), str(fixture), str(output)], check=True, timeout=75)
        authored = json.loads(output.read_text())
        # A new query only in a project function must leave its caller at scene8/logic4.
        host.send('logicSet', logic=authored['sharedCaller'], projectFunctions=[authored['function']],
                  baseProjectRevision=state['projectRevision'], levelId=state['editLevelId'])
        state = host.expect('state', lambda p: p.get('projectFunctions') == [authored['function']])
        assert state['scene']['version'] == 8 and state['scene']['logic']['version'] == 4
        host.send('play')
        host.expect('state', lambda p: p['playing'])
        host.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:mass') == 0)
        host.send('stop')
        state = host.expect('state', lambda p: not p['playing'])
        host.send('logicSet', logic=authored['logic'], projectFunctions=[],
                  baseProjectRevision=state['projectRevision'], levelId=state['editLevelId'])
        state = host.expect('state', lambda p: p['scene'].get('logic') == authored['logic'])
        assert state['scene']['version'] == 9 and state['scene']['logic']['version'] == 5
        host.send('play')
        host.expect('state', lambda p: p['playing'])
        frame = host.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:total') == 7)
        assert frame['frame']['logic']['variables']['level:mass'] == 0
        assert frame['frame']['logic']['visible'][actor['id']] is False
        host.send('stop')
        state = host.expect('state', lambda p: not p['playing'])
        assert state['scene']['logic'] == authored['logic']
        assert next(o for o in state['scene']['objects'] if o['id'] == actor['id']) == actor
        saved = OUT / 'authored-project.vibereal.json'
        host.send('save', path=str(saved))
        host.expect('notice', lambda p: '저장' in p.get('message', ''))
        assert json.loads(saved.read_text())['version'] == 9
        print('PASS AppKit property form -> host project9, shared-only caller8/4, local9/5, live same-tick reads and author preservation')
    finally:
        host.close()
