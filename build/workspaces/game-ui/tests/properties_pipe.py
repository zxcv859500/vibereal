"""Check format-9 property reads through the actual editor and engine children.

python3 tests/properties_pipe.py PATH_TO_QA_HOST [--legacy PATH_TO_1_11]
All input copies, stores and saves are isolated. No GUI/GPU/provider or exported
game is exercised; those are separate acceptance paths.
"""
import argparse
import copy
import hashlib
import json
import math
from pathlib import Path
import tempfile

from behavior_pipe import open_project, save
from expressions_pipe import frame, operation, tap, variables
from native_pipe import Studio
from project_functions_pipe import apply, draft, edit_level, history, reject, state

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / 'examples/Property-Lab.vibereal.json'


class LegacyStudio(Studio):
    features = ['scene.v8', 'mesh.v2', 'behavior.v4', 'input.edges.v1', 'heartbeat.v1']


def actor(id):
    return dict(kind='actor', actor=id)


def parameter(id):
    return dict(kind='parameter', parameter=id)


def prop(id, target=None):
    return dict(kind='property', property=id, target=actor('door') if target is None else target)


def assert_initial(value):
    data = variables(value)
    assert data['level:beforeX'] == 5 and data['level:afterX'] == data['level:yaw'] == 0, data
    assert data['level:stage'] == 'ready' and data['level:collision'] is True, data
    assert data['game:trips'] == 0, data
    assert value['logic']['transforms'] == {} and value['logic']['collision'] == {}, value['logic']


def assert_open(value, before=5, trips=0):
    data = variables(value)
    assert data['level:beforeX'] == before and data['level:afterX'] == 6, data
    assert math.isclose(data['level:yaw'], 30, abs_tol=1e-8), data
    assert data['level:stage'] == 'opened' and data['level:collision'] is False, data
    assert data['game:trips'] == trips, data
    assert value['logic']['transforms']['door'] == {'position': [6, 0, 0], 'rotation': [0, 30, 0]}
    assert value['logic']['collision']['door'] is False
    pose = next(item for item in value['poses'] if item['id'] == 'door')
    assert pose['matrix'][12:15] == [6, 0, 0]
    assert set(value['logic']) == {'variables', 'once', 'visible', 'collision', 'transforms'}
    assert not any(key.startswith('local:') for key in data)


def play_example(studio, start=True):
    """Shared getter follows the current level; actual body motion is queried."""
    if start:
        studio.send('playGame')
        studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    initial = frame(studio, lambda f: variables(f).get('level:stage') == 'ready')
    assert_initial(initial)
    moving = frame(studio, lambda f: variables(f).get('level:fallSpeed', 0) > 0)
    assert math.isfinite(variables(moving)['level:fallSpeed'])
    assert next(p for p in moving['poses'] if p['id'] == 'crate')['p'][1] < 6
    tap(studio)
    opened = frame(studio, lambda f: variables(f).get('level:stage') == 'opened')
    assert_open(opened)
    # Keep E down while the scene changes. Arrival must not reuse its edge.
    studio.send('input', keys=['KeyE'], jump=0)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'report')
    for _ in range(3):
        report = frame(studio)
        data = variables(report)
        assert data['level:doorX'] == 9 and data['level:doorSpeed'] == 0, data
        assert data['game:trips'] == 1, data
        assert next(p for p in report['poses'] if p['id'] == 'door')['p'][0] == 9
    studio.send('input', keys=[], jump=0)
    tap(studio)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    returned = frame(studio, lambda f: variables(f).get('game:trips') == 2)
    assert_open(returned, before=6, trips=2)
    studio.send('playGame')
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    assert_initial(frame(studio, lambda f: variables(f).get('level:stage') == 'ready'))


def malformed_requests(current):
    def with_value(label, value):
        request = draft(current)
        request['logic']['rules'][0]['actions'].insert(0, dict(type='set', variable='level:beforeX', value=value))
        return label, request

    yield with_value('unknown-property', prop('unknown'))
    yield with_value('null-property', prop(None))
    yield with_value('unknown-target', prop('transform.world.position.x', actor('missing')))
    yield with_value('string-target', prop('transform.world.position.x', 'door'))
    yield with_value('literal-target', prop('transform.world.position.x', dict(kind='literal', value='door')))
    yield with_value('extra-property-field', {**prop('physics.mass'), 'fallback': 0})
    missing = prop('physics.mass'); missing.pop('target')
    yield with_value('missing-target', missing)
    yield with_value('missing-body', prop('physics.mass', actor('console')))
    yield with_value('missing-component', prop('collider.mass', actor('hero')))
    yield with_value('wrong-result-type', prop('visible'))
    yield with_value('event-outside-context', prop('transform.world.position.x', dict(kind='event', field='actor')))
    deep = prop('physics.mass')
    for _ in range(7):
        deep = operation('negate', deep)
    yield with_value('target-depth', deep)
    for label, requires in [('null-requires', None), ('empty-requires', []),
                            ('duplicate-requires', ['collider', 'collider']), ('unknown-requires', ['unknown'])]:
        request = draft(current); request['logic']['functions'][0]['parameters'][0]['requires'] = requires
        yield label, request
    request = draft(current); request['logic']['version'] = 4
    yield 'old-logic-grammar', request
    request = draft(current); request['logic']['functions'][0]['parameters'][0].pop('requires')
    yield 'missing-transitive-guarantee', request
    request = draft(current); request['projectFunctions'][0]['actions'][0]['value'] = prop('transform.world.position.x')
    yield 'fixed-target-in-shared-body', request
    request = draft(current); request['projectFunctions'][0]['actions'][0]['value'] = prop('transform.world.position.x', dict(kind='event', field='actor'))
    yield 'event-target-in-shared-body', request


def failure_projects(project):
    for label, value, reason in [
        ('divide-by-static-speed', operation('divide', 1, prop('physics.speed')), '0으로'),
        ('property-overflow', operation('multiply', prop('transform.world.position.x'), 1e6), '범위')]:
        result = copy.deepcopy(project); result['name'] = label
        logic = result['levels'][0]['scene']['logic']
        logic['rules'] = [dict(id='runtime-error', name='실행 오류', event=dict(type='start'), conditions=[], once=False,
                               actions=[dict(type='set', variable='level:beforeX', value=value)])]
        yield label, result, reason, 'runtime-error'
    shared = copy.deepcopy(project); shared['name'] = 'shared-property-error'
    shared['projectFunctions'][0]['actions'][0]['value'] = operation('divide', prop('transform.world.position.x', parameter('who')), 0)
    yield shared['name'], shared, '0으로', 'project:worldX'


def run(binary, legacy=None):
    original = EXAMPLE.read_bytes(); project = json.loads(original)
    host_hash = hashlib.sha256(binary.read_bytes()).hexdigest()
    legacy_hash = hashlib.sha256(legacy.read_bytes()).hexdigest() if legacy else None
    rejected = []; failures = []
    with tempfile.TemporaryDirectory(prefix='vibereal-properties-') as tmp:
        base = Path(tmp); store = base / 'author'
        source = base / '현재 상태 실험실.json'; source.write_bytes(original)
        studio = Studio(binary, store)
        try:
            studio.send('ready'); initial = studio.expect('state'); studio.expect('mesh')
            catalog = initial['componentCatalog']; expressions = catalog['expressions']
            assert catalog['version'] == 6 and expressions['version'] == 4
            assert 'property' in expressions['nodes'] and len(expressions['properties']) == 58
            assert {p['id'] for p in expressions['actorRequirements']} == {'body', 'render', 'collider', 'trigger', 'controller', 'tween'}
            # New metadata and a no-op editor apply preserve prior stored grammars.
            for name, version in [('Key-and-Door', 5), ('Expression-Lab', 6), ('Function-Workshop', 7), ('Shared-Workshop', 8)]:
                old_source = base / (name + '.json'); old_source.write_bytes((ROOT / 'examples' / (name + '.vibereal.json')).read_bytes())
                current = open_project(studio, old_source, json.loads(old_source.read_bytes())['name'])
                before = save(studio, base / 'old-before.json'); assert before['version'] == version
                current = apply(studio, current)
                assert save(studio, base / 'old-after.json') == before
            current = open_project(studio, source, project['name'])
            authored = save(studio, base / 'authored.json')
            assert authored['version'] == 9 and authored['projectFunctions'] == project['projectFunctions']
            assert [(l['scene']['version'], l['scene']['logic']['version']) for l in authored['levels']] == [(9, 5), (8, 4)]
            assert authored['levels'] == project['levels']
            assert 'projectFunctions' not in current['scene']
            for label, request in malformed_requests(current):
                reject(studio, base, label, request); rejected.append(label)

            # The visible lab caller is repaired; only the hidden report caller violates the new requirement.
            candidate = draft(current); candidate['projectFunctions'][0]['parameters'][0]['requires'] = ['controller']
            candidate['logic']['rules'][0]['actions'][0]['arguments'][0]['value'] = actor('hero')
            reject(studio, base, 'other-level-capability', candidate, '속성 보고실'); rejected.append('other-level-capability')

            changed = copy.deepcopy(current['projectFunctions']); changed[0]['name'] += ' · 이름 변경'
            stale = draft(current); current = apply(studio, current, changed)
            edited_doc = save(studio, base / 'edited.json')
            assert edited_doc['levels'] == authored['levels'] and edited_doc['projectFunctions'] == changed
            reject(studio, base, 'stale-revision', stale, '프로젝트가 변경'); rejected.append('stale-revision')
            current = history(studio, 'undo'); assert save(studio, base / 'undo.json') == authored
            current = history(studio, 'redo'); assert save(studio, base / 'redo.json') == edited_doc
            old_level = edit_level(studio, 'report'); assert old_level['scene']['version'] == 8 and old_level['scene']['logic']['version'] == 4
            old_level = apply(studio, old_level)
            report_saved = save(studio, base / 'report-no-op.json')
            assert report_saved['version'] == 9 and report_saved['levels'] == edited_doc['levels']
            current = edit_level(studio, 'lab')
            assert save(studio, base / 'lab-again.json') == edited_doc

            token = current['projectRevision']; play_example(studio)
            studio.send('stop'); stopped = studio.expect('state', lambda p: not p['playing'])
            assert stopped['projectRevision'] == token and save(studio, base / 'after-play.json') == edited_doc
            current = apply(studio, stopped); assert save(studio, base / 'no-op.json') == edited_doc
        finally:
            studio.close()

        studio = Studio(binary, store)
        try:
            studio.send('ready'); resumed = studio.expect('state'); studio.expect('mesh')
            assert resumed['projectName'] == project['name'] and resumed['projectFunctions'] == changed
            assert resumed['scene']['version'] == 9 and resumed['scene']['logic']['version'] == 5
            assert save(studio, base / 'resumed.json') == edited_doc
            play_example(studio); studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            for label, broken, reason, context in failure_projects(project):
                path = base / (label + '.json'); path.write_text(json.dumps(broken, ensure_ascii=False), encoding='utf-8')
                open_project(studio, path, label); before = save(studio, base / 'error-before.json')
                autosave = (store / 'project.json').read_bytes()
                studio.send('playGame')
                error = studio.expect('state', lambda p: not p['playing'] and context in p.get('message', ''), timeout=15)
                assert reason in error['message'], error['message']
                assert save(studio, base / 'error-after.json') == before
                assert (store / 'project.json').read_bytes() == autosave
                failures.append(label)
            open_project(studio, source, project['name']); play_example(studio)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base / 'recovered.json') == authored
        finally:
            studio.close()

        if legacy:
            old = LegacyStudio(legacy, base / 'legacy-author')
            try:
                old.send('ready'); old.expect('state'); old.expect('mesh')
                before = save(old, base / 'legacy-before.json')
                old.send('open', path=str(source))
                old.expect('notice', lambda p: '버전' in p.get('message', ''))
                assert save(old, base / 'legacy-after.json') == before
            finally:
                old.close()
        assert source.read_bytes() == original
    assert EXAMPLE.read_bytes() == original
    assert hashlib.sha256(binary.read_bytes()).hexdigest() == host_hash
    if legacy:
        assert hashlib.sha256(legacy.read_bytes()).hexdigest() == legacy_hash
    return dict(result='PASS', host=str(binary), hostSHA256=host_hash,
                exampleSHA256=hashlib.sha256(original).hexdigest(), rejected=rejected, runtimeFailures=failures,
                legacy=str(legacy) if legacy else None, legacySHA256=legacy_hash,
                scope='real stdio editor/engine, save/autosave/history, property semantics and legacy rejection; no native UI/GPU/provider/exported-game execution')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--legacy', type=Path)
    parser.add_argument('--report', type=Path)
    args = parser.parse_args()
    result = run(args.binary.resolve(strict=True), args.legacy.resolve(strict=True) if args.legacy else None)
    if args.report:
        args.report.parent.mkdir(parents=True, exist_ok=True)
        args.report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))
