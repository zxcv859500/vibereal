"""Check format-6 expressions through a real editor host and engine children.

python3 tests/expressions_pipe.py PATH_TO_EDITOR [--legacy PATH_TO_1_8_EDITOR]
Only temporary authoring data is used; release files and credentials are untouched.
The shared play_example helper also works with an exported --player-pipe game.
"""
import argparse
import copy
import json
from pathlib import Path
import tempfile

from native_pipe import Studio
from behavior_pipe import open_project, save

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / 'examples/Expression-Lab.vibereal.json'


class LegacyStudio(Studio):
    features = ['scene.v5', 'mesh.v2', 'behavior.v1', 'input.edges.v1', 'heartbeat.v1']


def ref(variable):
    return dict(kind='variable', variable=variable)


def operation(name, *args):
    return dict(kind='operation', op=name, args=list(args))


def tap(studio):
    studio.send('input', keys=['KeyE'], jump=0)
    studio.send('input', keys=[], jump=0)


def frame(studio, condition=lambda value: True):
    return studio.expect('frame', lambda p: condition(p['frame']), timeout=15)['frame']


def variables(frame):
    return frame['logic']['variables']


def assert_initial(value):
    data = variables(value)
    assert data['level:health'] == 10 and data['level:damage'] == 2, data
    assert data['level:visits'] == 1 and data['game:trips'] == 0, data
    assert data['level:signalCount'] == 0 and data['game:lastDamage'] == 0, data
    assert data['entity:console:phase'] == 'closed', data
    assert 'open' not in value['logic']['once']


def play_example(studio, start=True):
    """Exercise physical trigger input, captured data, scoped travel and restart."""
    if start:
        studio.send('playGame')
        studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    initial = frame(studio, lambda f: variables(f).get('level:health') == 10)
    assert_initial(initial)
    tap(studio)
    computed = frame(studio, lambda f: variables(f).get('level:signalCount') == 2)
    data = variables(computed)
    assert data['level:health'] == data['level:healthCopy'] == 8, data
    assert data['level:lastOld'] == 10 and data['level:lastNew'] == 8, data
    assert data['level:sample'] == 2 and data['level:sourceAfterEmit'] == data['level:damage'] == 99, data
    assert data['game:lastDamage'] == 2 and data['entity:console:phase'] == 'open', data
    assert data['level:eventName'] == 'signal:sample', data
    assert computed['logic']['collision']['door'] is False
    assert computed['logic']['transforms']['door']['rotation'] == [0, 90, 0]
    assert 'open' in computed['logic']['once']
    assert set(computed['logic']) == {'variables', 'once', 'visible', 'collision', 'transforms'}

    # Retain E through the transition: arriving at another sensor must not repeat it.
    studio.send('input', keys=['KeyE'], jump=0)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'report')
    for _ in range(3):
        received = variables(frame(studio))
        assert received == {'game:trips': 1, 'game:lastDamage': 2, 'level:visits': 1, 'level:received': 2}, received
    studio.send('input', keys=[], jump=0)
    tap(studio)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    returned = frame(studio, lambda f: variables(f).get('level:visits') == 2)
    data = variables(returned)
    assert data['game:trips'] == 2 and data['level:health'] == 8, data
    assert data['level:signalCount'] == 2 and data['level:sample'] == 2, data
    assert data['entity:console:phase'] == 'open' and returned['logic']['collision']['door'] is False
    assert returned['logic']['transforms']['door']['rotation'] == [0, 90, 0]
    # Neither an old change event nor an old signal payload is replayed on return.
    for _ in range(2):
        assert variables(frame(studio))['level:signalCount'] == 2
    studio.send('playGame')
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    assert_initial(frame(studio, lambda f: variables(f).get('level:health') == 10))


def check_catalog(catalog):
    assert catalog['version'] == 6
    info = catalog['expressions']
    assert (info['version'], info['maxDepth'], info['maxNodes']) == (4, 8, 64)
    assert {item['id'] for item in info['operators']} == {
        'add', 'subtract', 'multiply', 'divide', 'modulo', 'min', 'max', 'negate', 'abs', 'clamp',
        'not', 'and', 'or', 'eq', 'ne', 'lt', 'lte', 'gt', 'gte', 'concat'}
    assert {item['id'] for item in info['eventFields']} == {'type', 'source', 'actor', 'variable', 'old', 'new', 'name', 'payload'}
    assert catalog['limits']['signals'] == 32


def malformed_logics(original):
    """Cases reach the public logicSet validation boundary, not a test-only parser."""
    def change(label, callback):
        logic = copy.deepcopy(original)
        callback(logic)
        return label, logic

    # calculate is deliberately located by stable ID, independent of rule order.
    def compute(logic):
        return next(r for r in logic['rules'] if r['id'] == 'calculate')['actions'][0]

    def new_value(label, value):
        return change(label, lambda logic: compute(logic).update(value=value))

    yield new_value('bad-type', operation('add', True, 1))
    yield new_value('missing-variable', ref('level:missing'))
    yield new_value('event-context', dict(kind='event', field='old'))
    yield new_value('unknown-field', dict(kind='variable', variable='level:health', extra=1))
    yield new_value('case-sensitive', dict(kind='Variable', variable='level:health'))
    yield new_value('invalid-arity', operation('clamp', 1, 2))
    yield new_value('null-leaf', operation('add', None, 1))
    deep = 1
    for _ in range(8):
        deep = operation('negate', deep)
    yield new_value('depth', deep)
    def tree(depth):
        return operation('add', tree(depth - 1), tree(depth - 1)) if depth else 1
    yield new_value('node-count', operation('negate', operation('abs', tree(5))))
    yield change('signal-type', lambda logic: logic['signals'][0].update(type='string'))
    yield change('signal-delete', lambda logic: logic['signals'].clear())
    yield change('signal-duplicate', lambda logic: logic['signals'].append(copy.deepcopy(logic['signals'][0])))
    yield change('signals-missing', lambda logic: logic.pop('signals'))


def failure_project(source, name, value, target='level:health'):
    result = copy.deepcopy(source)
    result['name'] = name
    logic = result['levels'][0]['scene']['logic']
    logic['rules'] = [dict(id='runtime-error', name='실행 오류 검증', event=dict(type='start'),
                          conditions=[], once=False,
                          actions=[dict(type='set', variable=target, value=value)])]
    return result


def run(binary, legacy=None):
    original = EXAMPLE.read_bytes()
    project = json.loads(original)
    with tempfile.TemporaryDirectory(prefix='vibereal-expressions-') as tmp:
        base = Path(tmp)
        # Never save into the checked-in example, even through an autosave path.
        source = base / '수식 예제.json'
        source.write_bytes(original)
        store = base / 'author'
        studio = Studio(binary, store)
        try:
            studio.send('ready')
            initial = studio.expect('state'); studio.expect('mesh')
            check_catalog(initial['componentCatalog'])
            legacy_project = base / 'legacy.json'
            legacy_project.write_bytes((ROOT / 'examples/Key-and-Door.vibereal.json').read_bytes())
            old_state = open_project(studio, legacy_project, '열쇠와 문')
            old_authored = save(studio, base / 'legacy-before.json')
            assert old_authored['version'] == 5 and old_state['scene']['logic']['version'] == 1
            studio.send('logicSet', logic=old_state['scene']['logic'])
            studio.expect('state'); studio.expect('mesh')
            assert save(studio, base / 'legacy-after.json') == old_authored
            state = open_project(studio, source, project['name'])
            authored = save(studio, base / 'authored.json')
            assert authored['version'] == 6 and all(level['scene']['version'] == 6 for level in authored['levels'])
            assert [level['scene']['logic'] for level in authored['levels']] == [level['scene']['logic'] for level in project['levels']]
            for label, logic in malformed_logics(state['scene']['logic']):
                studio.send('logicSet', logic=logic)
                notice = studio.expect('notice')
                assert notice.get('message'), label
                assert save(studio, base / ('rejected-' + label + '.json')) == authored, label

            edited = copy.deepcopy(state['scene']['logic'])
            next(v for v in edited['variables'] if v['id'] == 'damage')['initial'] = 3
            studio.send('logicSet', logic=edited); studio.expect('state'); studio.expect('mesh')
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base / 'undo.json') == authored
            studio.send('redo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base / 'redo.json')['levels'][0]['scene']['logic'] == edited
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            play_example(studio)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base / 'after-play.json') == authored
        finally:
            studio.close()

        # Load autosaved format 6 in a new host, then exercise recoverable VM failures.
        studio = Studio(binary, store)
        try:
            studio.send('ready')
            restored = studio.expect('state'); studio.expect('mesh')
            assert restored['projectName'] == project['name'] and restored['scene']['logic']['version'] == 2
            assert save(studio, base / 'reopened.json') == authored
            failures = [('zero-divide', operation('divide', 1, 0), 'level:health', '0으로'),
                        ('intermediate-overflow', operation('divide', operation('multiply', 1e6, 2), 2), 'level:health', '범위'),
                        ('bad-clamp', operation('clamp', 1, 3, 2), 'level:health', 'clamp'),
                        ('invalid-state', ref('level:eventName'), 'entity:console:phase', '허용되지 않은 상태'),
                        ('expression-budget', 10, 'level:health', '2,048')]
            for label, value, target, reason in failures:
                invalid = failure_project(project, label, value, target)
                if label == 'expression-budget':
                    logic = invalid['levels'][0]['scene']['logic']
                    template = logic['rules'][0]
                    template['actions'] *= 32
                    logic['rules'] = [dict(copy.deepcopy(template), id='runtime-error-' + str(i)) for i in range(32)]
                path = base / (label + '.json'); path.write_text(json.dumps(invalid, ensure_ascii=False))
                open_project(studio, path, label)
                before = save(studio, base / (label + '-before.json'))
                studio.send('play')
                failure = studio.expect('state', lambda p: not p['playing'] and 'runtime-error' in p.get('message', ''), timeout=15)
                assert reason in failure['message'], (label, failure['message'])
                assert save(studio, base / (label + '-after.json')) == before
            open_project(studio, source, project['name'])
            play_example(studio)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base / 'recovered.json') == authored
        finally:
            studio.close()
        if legacy:
            old = LegacyStudio(legacy, base / 'legacy-author')
            try:
                old.send('ready'); old.expect('state'); old.expect('mesh')
                before = save(old, base / 'old-reader-before.json')
                old.send('open', path=str(source))
                old.expect('notice', lambda p: '버전' in p.get('message', ''))
                assert save(old, base / 'old-reader-after.json') == before
                assert source.read_bytes() == original
            finally:
                old.close()
        assert source.read_bytes() == original
    assert EXAMPLE.read_bytes() == original


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--legacy', type=Path, help='verify an actual 1.8 editor rejects format 6 without data loss')
    args = parser.parse_args()
    run(args.binary.resolve(strict=True), args.legacy.resolve(strict=True) if args.legacy else None)
    print('PASS format-6 catalog, strict expressions/signals, undo/redo, captured event data, scoped travel, restart/autosave, runtime failure recovery and source preservation')
