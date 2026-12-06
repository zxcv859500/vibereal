"""Actual AppKit expression authoring + current Go host/engine verification.

python3 tests/native_expressions_macos.py build/vibereal-expressions
Requires a macOS GUI session and Command Line Tools. Builds only a temporary QA
executable; native/bin and release are untouched. No remote AI requests are made.
"""
from pathlib import Path
import json
import shutil
import subprocess
import sys
import tempfile
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory(prefix='vibereal-expression-ui-') as temp:
    temp = Path(temp)
    studio = Studio(Path(sys.argv[1]).resolve(), temp / 'data')
    try:
        studio.send('ready')
        state = studio.expect('state')
        variables = [dict(id=name, name=name, scope='level', type=kind, initial=value)
                     for name, kind, value in [('health', 'number', 10), ('limit', 'number', 20),
                                              ('total', 'number', 0), ('delta', 'number', 0),
                                              ('flag', 'boolean', False), ('state', 'string', 'closed')]]
        variables[-1]['options'] = ['closed', 'open']
        legacy = dict(version=1, variables=variables, rules=[dict(id='start', name='시작 체력 변경',
                      event=dict(type='start'), conditions=[], once=False,
                      actions=[dict(type='set', variable='level:health', value=7)])])
        studio.send('logicSet', logic=legacy)
        state = studio.expect('state', lambda p: p['scene'].get('logic') == legacy)
        fixture, output, binary = [temp / name for name in ('state.json', 'edited.json', 'expressions-ui')]
        fixture.write_text(json.dumps(state, ensure_ascii=False))
        sources = ['BehaviorForms.m', 'ComponentEditor.m', 'LogicEditor.m', 'ExpressionEditor.m', 'ActorRequirements.m', 'BehaviorValidation.m', 'ActionTree.m', 'SpawnForm.m', 'FunctionEditor.m', 'WorkspaceChrome.m']
        subprocess.run(['xcrun', 'clang', '-fobjc-arc', '-mmacosx-version-min=12.0',
                        str(ROOT / 'tests/native_expressions_macos.m'),
                        *[str(ROOT / 'native/desktop/macos' / name) for name in sources],
                        '-framework', 'AppKit', '-framework', 'QuartzCore', '-o', str(binary)], check=True)
        subprocess.run([str(binary), str(fixture), str(output)], check=True, timeout=45)
        artifacts = ROOT / 'build/qa-expressions-macos'
        artifacts.mkdir(parents=True, exist_ok=True)
        for image in temp.glob('edited.json.*.png'):
            shutil.copy2(image, artifacts / image.name.removeprefix('edited.json.'))
        authored = json.loads(output.read_text())['logic']
        studio.send('logicSet', logic=authored)
        state = studio.expect('state', lambda p: p['scene'].get('logic') == authored)
        assert state['scene']['version'] >= 6
        studio.send('play')
        studio.expect('state', lambda p: p['playing'])
        frame = studio.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:delta') == -3)
        assert frame['frame']['logic']['variables']['level:total'] == 27
        studio.send('stop')
        state = studio.expect('state', lambda p: not p['playing'])
        assert state['scene']['logic'] == authored
        saved = temp / 'expressions.vibereal.json'
        studio.send('save', path=str(saved))
        studio.expect('notice', lambda p: '저장' in p.get('message', ''))
        shutil.copy2(saved, artifacts / 'authored-project.vibereal.json')
        print('PASS current Go host accepts AppKit logic2 and actual engine captures change delta / typed signal payload')
    finally:
        studio.close()
