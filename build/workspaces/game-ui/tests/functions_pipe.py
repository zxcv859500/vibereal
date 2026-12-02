"""Exercise format-7 functions through the real editor and engine processes.

python3 tests/functions_pipe.py PATH_TO_EDITOR [--legacy PATH_TO_1_9_EDITOR]
Only isolated temporary projects and authoring stores are modified. The shared
play_example also exercises an exported --player-pipe without an editor.
"""
import argparse
import copy
import json
from pathlib import Path
import tempfile

from behavior_pipe import open_project, save
from expressions_pipe import frame, operation, ref, tap, variables
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / 'examples/Function-Workshop.vibereal.json'


class LegacyStudio(Studio):
    features = ['scene.v6', 'mesh.v2', 'behavior.v2', 'input.edges.v1', 'heartbeat.v1']


def parameter(name):
    return dict(kind='parameter', parameter=name)


def call(name, arguments=None, result=None):
    action = dict(type='call', function=name,
                  arguments=[dict(parameter=key, value=value) for key, value in (arguments or {}).items()])
    if result is not None:
        action['result'] = result
    return action


def assert_initial(value):
    data = variables(value)
    assert data['game:score'] == data['game:trips'] == 0, data
    assert data['level:visits'] == 1 and data['level:stage'] == 'closed', data
    assert data['level:angles'] == data['entity:console:activations'] == 0, data
    assert data['level:travelResult'] == -1, data
    assert data['level:afterPortal'] == data['level:queued'] == 0, data
    assert value['logic']['transforms'] == {}, value['logic']


def play_example(studio, start=True):
    """Exercise actual trigger input, recursive functions, travel and restart."""
    if start:
        studio.send('playGame')
        studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop')
    assert_initial(frame(studio, lambda f: variables(f).get('level:stage') == 'closed'))
    tap(studio)
    computed = frame(studio, lambda f: variables(f).get('level:stage') == 'open')
    data = variables(computed)
    assert data['level:angles'] == 150 and data['game:score'] == 15, data
    assert data['level:source'] == 'console' and data['entity:console:activations'] == 1, data
    assert computed['logic']['transforms']['doorA'] == {'position': [4, 0, 0], 'rotation': [0, 90, 0]}
    assert computed['logic']['transforms']['doorB'] == {'position': [-4, 0, 0], 'rotation': [0, 60, 0]}
    assert computed['logic']['collision'] == {'doorA': False, 'doorB': False}
    assert computed['logic']['visible'] == {'console': True, 'doorA': True, 'doorB': True}
    assert set(computed['logic']) == {'variables', 'once', 'visible', 'collision', 'transforms'}
    assert not any(key.startswith('local:') for key in data)

    # Keep E pressed on arrival: the new sensor must not repeat the old input.
    studio.send('input', keys=['KeyE'], jump=0)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'report')
    for _ in range(3):
        report = frame(studio)
        received = variables(report)
        assert received['game:score'] == received['level:received'] == 15, received
        assert received['game:trips'] == received['level:visits'] == 1, received
        assert '함수 결과 15' in report['status']['message'], report['status']
    studio.send('input', keys=[], jump=0)
    tap(studio)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop')
    returned = frame(studio, lambda f: variables(f).get('level:visits') == 2)
    data = variables(returned)
    assert data['game:trips'] == 2 and data['game:score'] == 15, data
    assert data['level:angles'] == 150 and data['level:stage'] == 'open', data
    assert data['entity:console:activations'] == 1, data
    # The portal discarded the callee's pending result, caller actions and FIFO.
    for _ in range(3):
        assert data['level:travelResult'] == -1, data
        assert data['level:afterPortal'] == data['level:queued'] == 0, data
        data = variables(frame(studio))
    assert returned['logic']['transforms'] == computed['logic']['transforms']
    assert returned['logic']['collision'] == computed['logic']['collision']
    studio.send('playGame')
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop')
    assert_initial(frame(studio, lambda f: variables(f).get('level:stage') == 'closed'))


def check_catalog(catalog):
    assert catalog['version'] == 6
    assert {item['value'] for item in catalog['parameterTypes']} == {'boolean', 'number', 'string', 'actor'}
    assert {item['value'] for item in catalog['returnTypes']} == {'void', 'boolean', 'number', 'string'}
    assert {key: catalog['limits'][key] for key in ('functions', 'parameters', 'locals', 'actionNodes', 'blockDepth', 'callDepth')} == {
        'functions': 32, 'parameters': 8, 'locals': 8, 'actionNodes': 128, 'blockDepth': 8, 'callDepth': 8}
    assert catalog['expressions']['version'] == 4
    assert set(catalog['expressions']['nodes']) == {'literal', 'variable', 'event', 'operation', 'parameter', 'actor', 'property'}
    actions = {item['id']: item for item in catalog['actions']}
    assert actions['return']['functionOnly'] is True
    for kind, field in [('visible', 'enabled'), ('collision', 'enabled'), ('move', 'value'), ('rotate', 'value'), ('message', 'text'), ('win', 'text'), ('lose', 'text')]:
        assert next(f for f in actions[kind]['fields'] if f['key'] == field)['expression'] is True, kind


def malformed_logics(original):
    def change(label, callback):
        logic = copy.deepcopy(original)
        callback(logic)
        return label, logic

    def function(logic, name='applyDoor'):
        return next(f for f in logic['functions'] if f['id'] == name)

    yield change('missing-functions', lambda logic: logic.pop('functions'))
    yield change('old-version', lambda logic: logic.update(version=2))
    yield change('event-in-function', lambda logic: function(logic)['actions'][4].update(text=dict(kind='event', field='type')))
    yield change('actor-string', lambda logic: function(logic, 'openPair')['actions'][0]['arguments'][0].update(value='doorA'))
    yield change('missing-capability', lambda logic: function(logic)['parameters'][0].update(requiresCollision=False))
    yield change('argument-missing', lambda logic: function(logic, 'openPair')['actions'][0]['arguments'].pop())
    yield change('argument-duplicate', lambda logic: function(logic, 'openPair')['actions'][0]['arguments'][1].update(parameter='who'))
    yield change('missing-return', lambda logic: function(logic)['actions'].pop())
    yield change('wrong-return', lambda logic: function(logic)['actions'][-1]['then'][0].update(value=False))
    yield change('bad-local', lambda logic: function(logic, 'sum')['locals'][0].update(type='actor'))
    yield change('unreachable-reference', lambda logic: function(logic, 'sum')['actions'].append(call('missing')))
    yield change('nested-portal', lambda logic: function(logic)['actions'][-1]['else'].append(dict(type='portal', levelId='missing')))
    yield change('void-result', lambda logic: next(r for r in logic['rules'] if r['id'] == 'open')['actions'][0].update(result='level:source'))
    yield change('global-local-reference', lambda logic: logic['rules'][0]['actions'].append(dict(type='set', variable='local:own', value=1)))
    yield change('blank-text', lambda logic: function(logic)['actions'][4].update(text=dict(kind='literal', value=' ')))


def failure_projects(original):
    def project(label, actions, functions=None):
        data = copy.deepcopy(original)
        data['name'] = label
        logic = data['levels'][0]['scene']['logic']
        logic['rules'] = [dict(id='runtime-error', name='실행 오류 검증', event=dict(type='start'),
                               conditions=[], once=False, actions=actions)]
        if functions is not None:
            logic['functions'] = functions
        return data
    yield 'axis-overflow', project('axis-overflow', [dict(type='move', target='doorA', value=[operation('multiply', 40, 2), 0, 0])]), '범위'
    yield 'blank-dynamic-text', project('blank-dynamic-text', [dict(type='message', text=operation('concat', ' ', ' '))]), '문자열'
    yield 'argument-divide', project('argument-divide', [call('sum', dict(n=operation('divide', 1, 0)))]), '0으로'
    yield 'call-depth', project('call-depth', [call('sum', dict(n=8))]), '깊이 8'
    invalid = dict(id='invalid', name='잘못된 반환값', parameters=[], locals=[], returnType='string', actions=[dict(type='return', value='invalid')])
    yield 'return-state', project('return-state', [call('invalid', result='level:stage')], [invalid]), '허용되지 않은 상태'
    recurse = dict(id='recurse', name='예산 검사', parameters=[dict(id='n', name='n', type='number')],
                   locals=[dict(id='v'+str(n), name='v'+str(n), type='number', initial=0) for n in range(8)], returnType='void',
                   actions=[dict(type='if', condition=operation('gt', parameter('n'), 0),
                                 then=[call('recurse', dict(n=operation('subtract', parameter('n'), 1))) for _ in range(2)], **{'else': []})])
    yield 'call-budget', project('call-budget', [call('recurse', dict(n=7))], [recurse]), '2,048'


def run(binary, legacy=None):
    original = EXAMPLE.read_bytes()
    project = json.loads(original)
    with tempfile.TemporaryDirectory(prefix='vibereal-functions-') as tmp:
        base = Path(tmp)
        source = base / '함수 작업장.json'; source.write_bytes(original)
        store = base / 'author'
        studio = Studio(binary, store)
        try:
            studio.send('ready'); initial = studio.expect('state'); studio.expect('mesh')
            check_catalog(initial['componentCatalog'])
            for name, version in [('Key-and-Door', 5), ('Expression-Lab', 6)]:
                old_path = base / (name + '.json'); old_path.write_bytes((ROOT / 'examples' / (name + '.vibereal.json')).read_bytes())
                old_project = json.loads(old_path.read_bytes())
                state = open_project(studio, old_path, old_project['name'])
                before = save(studio, base / (name + '-before.json'))
                assert before['version'] == version
                studio.send('logicSet', logic=state['scene']['logic']); studio.expect('state'); studio.expect('mesh')
                assert save(studio, base / (name + '-after.json')) == before
            state = open_project(studio, source, project['name'])
            authored = save(studio, base / 'authored.json')
            assert authored['version'] == 7 and all(l['scene']['version'] == 7 for l in authored['levels'])
            assert [l['scene']['logic'] for l in authored['levels']] == [l['scene']['logic'] for l in project['levels']]
            for label, logic in malformed_logics(state['scene']['logic']):
                studio.send('logicSet', logic=logic); studio.expect('notice', lambda p: bool(p.get('message')))
                assert save(studio, base / ('rejected-' + label + '.json')) == authored, label
            edited = copy.deepcopy(state['scene']['logic'])
            function = next(f for f in edited['functions'] if f['id'] == 'applyDoor')
            function['name'] = '이름과 인자 순서를 바꾼 문 함수'; function['parameters'].reverse()
            studio.send('logicSet', logic=edited); studio.expect('state'); studio.expect('mesh')
            studio.send('undo'); studio.expect('state'); studio.expect('mesh'); assert save(studio, base / 'undo.json') == authored
            studio.send('redo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base / 'redo.json')['levels'][0]['scene']['logic'] == edited
            play_example(studio)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base / 'after-play.json') == authored
        finally:
            studio.close()
        studio = Studio(binary, store)
        try:
            studio.send('ready'); restored = studio.expect('state'); studio.expect('mesh')
            assert restored['projectName'] == project['name'] and restored['scene']['logic']['version'] == 3
            assert save(studio, base / 'restored.json') == authored
            for label, data, reason in failure_projects(project):
                path = base / (label + '.json'); path.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
                open_project(studio, path, label); before = save(studio, base / (label + '-before.json'))
                studio.send('play')
                error = studio.expect('state', lambda p: not p['playing'] and 'runtime-error' in p.get('message', ''), timeout=15)
                assert reason in error['message'], (label, error['message'])
                assert save(studio, base / (label + '-after.json')) == before
            open_project(studio, source, project['name']); play_example(studio)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base / 'recovered.json') == authored
        finally:
            studio.close()
        if legacy:
            old = LegacyStudio(legacy, base / 'legacy-author')
            try:
                old.send('ready'); old.expect('state'); old.expect('mesh')
                before = save(old, base / 'old-reader-before.json')
                old.send('open', path=str(source)); old.expect('notice', lambda p: '버전' in p.get('message', ''))
                assert save(old, base / 'old-reader-after.json') == before
            finally:
                old.close()
        assert source.read_bytes() == original
    assert EXAMPLE.read_bytes() == original


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--legacy', type=Path, help='verify an actual 1.9 editor rejects format 7 without data loss')
    args = parser.parse_args()
    run(args.binary.resolve(strict=True), args.legacy.resolve(strict=True) if args.legacy else None)
    print('PASS format-7 functions, dynamic actions, legacy preservation/rejection, scoped travel, undo/autosave and VM error recovery')
