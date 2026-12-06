"""Real AppKit function forms and format-7 host/runtime round trip.

python3 tests/native_functions_macos.py build/vibereal-functions-qa
Requires a macOS GUI session. Only build/qa-functions-macos is written; release
and native/bin are untouched. No AI/network credentials are used.
"""
from pathlib import Path
import json
import subprocess
import sys
import tempfile
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
ARTIFACTS = ROOT / 'build/qa-functions-macos'
ARTIFACTS.mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(prefix='vibereal-functions-') as temporary:
    studio = Studio(Path(sys.argv[1]).resolve(), Path(temporary) / 'data')
    try:
        studio.send('ready')
        state = studio.expect('state')
        doors = []
        for index in range(2):
            previous = {obj['id'] for obj in state['scene']['objects']}
            studio.send('add', kind='entity')
            state = studio.expect('state', lambda p: len(p['scene']['objects']) > len(previous))
            obj = next(o for o in state['scene']['objects'] if o['id'] not in previous)
            obj = dict(obj, name=f'QA Door {index+1}', x=2+index*2, z=0)
            obj['components']['collider'] = dict(kind='static', shape='box', mass=1, friction=.5,
                                                 bounce=0, size=[1, 1, 1], offset=[0, .5, 0])
            studio.send('update', object=obj)
            state = studio.expect('state', lambda p: obj in p['scene']['objects'])
            doors.append(obj['id'])
        legacy = dict(version=1, variables=[dict(id='total', name='결과', scope='level', type='number', initial=0)],
                      rules=[dict(id='old', name='이전 행동', event=dict(type='start'), conditions=[], once=False,
                                  actions=[dict(type='message', text='시작')])])
        studio.send('logicSet', logic=legacy)
        state = studio.expect('state', lambda p: p['scene'].get('logic') == legacy)
        state['qaDoors'] = doors
        fixture, output, binary = [ARTIFACTS / n for n in ('state.json', 'edited.json', 'functions-ui')]
        fixture.write_text(json.dumps(state, ensure_ascii=False))
        sources = ['BehaviorForms.m', 'LogicEditor.m', 'ExpressionEditor.m', 'ActorRequirements.m', 'BehaviorValidation.m',
                   'ActionTree.m', 'SpawnForm.m', 'FunctionEditor.m', 'WorkspaceChrome.m']
        subprocess.run(['xcrun', 'clang', '-fobjc-arc', '-mmacosx-version-min=12.0',
                        str(ROOT / 'tests/native_functions_macos.m'),
                        *[str(ROOT / 'native/desktop/macos' / n) for n in sources],
                        '-framework', 'AppKit', '-framework', 'QuartzCore', '-o', str(binary)], check=True)
        subprocess.run([str(binary), str(fixture), str(output)], check=True, timeout=75)
        authored = json.loads(output.read_text())['logic']
        studio.send('logicSet', logic=authored)
        state = studio.expect('state', lambda p: p['scene'].get('logic') == authored)
        assert state['scene']['version'] == 7
        studio.send('play')
        studio.expect('state', lambda p: p['playing'])
        frame = studio.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:total') == 38)
        for actor in doors:
            assert frame['frame']['logic']['collision'][actor] is False
        assert not any(key.startswith('local:') for key in frame['frame']['logic']['variables'])
        studio.send('stop')
        state = studio.expect('state', lambda p: not p['playing'])
        assert state['scene']['logic'] == authored
        saved = ARTIFACTS / 'authored-project.vibereal.json'
        studio.send('save', path=str(saved))
        studio.expect('notice', lambda p: '저장' in p.get('message', ''))
        print('PASS actual host accepts AppKit logic3; two actor calls, local return38, collision and author preservation')
    finally:
        studio.close()
