"""Exercise project-scoped functions through a real editor and engine children.

python3 tests/project_functions_pipe.py PATH_TO_QA_EDITOR [--legacy PATH_TO_1_10]
Only isolated temporary input files and authoring stores are modified. This is a
pipe/engine integration check, not a native UI, GPU or exported-game check.
"""
import argparse
import copy
import hashlib
import json
from pathlib import Path
import tempfile

from behavior_pipe import open_project, save
from expressions_pipe import frame, operation, tap, variables
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / 'examples/Shared-Workshop.vibereal.json'


class LegacyStudio(Studio):
    features = ['scene.v7', 'mesh.v2', 'behavior.v3', 'input.edges.v1', 'heartbeat.v1']


def state(studio):
    studio.send('ready')
    return studio.expect('state', lambda p: p.get('message') == '준비')


def draft(current, library=None, logic=None):
    return dict(logic=copy.deepcopy(current['scene']['logic'] if logic is None else logic),
                projectFunctions=copy.deepcopy(current['projectFunctions'] if library is None else library),
                baseProjectRevision=current['projectRevision'], levelId=current['editLevelId'])


def apply(studio, current, library=None, logic=None):
    studio.send('logicSet', **draft(current, library, logic))
    result = studio.expect('state', lambda p: p.get('projectRevision') != current['projectRevision']
                           and p.get('message') == '레벨 행동과 프로젝트 공용 함수를 저장했습니다.')
    studio.expect('mesh')
    return result


def edit_level(studio, level):
    studio.send('levelSelect', levelId=level)
    result = studio.expect('state', lambda p: not p['playing'] and p['editLevelId'] == level)
    studio.expect('mesh')
    return result


def history(studio, direction):
    studio.send(direction)
    result = studio.expect('state', lambda p: p.get('message') == ('실행 취소' if direction == 'undo' else '다시 실행'))
    studio.expect('mesh')
    return result


def assert_initial(value, initial=3):
    values = variables(value)
    assert values['game:total'] == values['game:trips'] == 0, values
    assert values['level:localResult'] == 102 and values['level:sharedResult'] == initial + 2, values
    assert values['level:visits'] == 1 and values['level:stage'] == 'closed', values
    assert values['level:doorScore'] == values['entity:console:activations'] == 0, values
    assert value['logic']['transforms'] == {} and value['logic']['collision'] == {}, value['logic']


def assert_open(value, door, angle, x, initial, total):
    values = variables(value)
    assert values['level:localResult'] == 102 and values['level:sharedResult'] == initial + 2, values
    assert values['level:doorScore'] == initial + angle and values['game:total'] == total, values
    assert values['level:stage'] == 'open' and values['entity:console:activations'] == 1, values
    assert value['logic']['transforms'][door] == {'position': [x, 0, 0], 'rotation': [0, angle, 0]}
    assert value['logic']['collision'][door] is False and value['logic']['visible'][door] is True
    pose = next(p for p in value['poses'] if p['id'] == door)
    assert pose['matrix'][12:15] == [x, 0, 0], pose
    assert set(value['logic']) == {'variables', 'once', 'visible', 'collision', 'transforms'}
    assert not any(key.startswith('local:') for key in values)


def play_example(studio, initial=3, start=True):
    """Shared code runs in both levels; only scoped values survive a visit."""
    if start:
        studio.send('playGame')
        studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'west')
    assert_initial(frame(studio, lambda f: variables(f).get('level:stage') == 'closed'), initial)
    tap(studio)
    first = frame(studio, lambda f: variables(f).get('level:stage') == 'open')
    assert_open(first, 'westDoor', 90, 4, initial, initial + 90)
    # Held E must not run the new level's shared function on arrival.
    studio.send('input', keys=['KeyE'], jump=0)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'east')
    for _ in range(3):
        value = frame(studio)
        data = variables(value)
        assert data['level:stage'] == 'closed' and data['level:doorScore'] == 0, data
        assert data['game:total'] == initial + 90 and data['game:trips'] == 1, data
        assert data['level:localResult'] == 102 and data['level:sharedResult'] == initial + 2, data
    studio.send('input', keys=[], jump=0)
    tap(studio)
    second = frame(studio, lambda f: variables(f).get('level:stage') == 'open')
    assert_open(second, 'eastDoor', 60, -4, initial, 2 * initial + 150)
    tap(studio)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'west')
    returned = frame(studio, lambda f: variables(f).get('level:visits') == 2)
    assert_open(returned, 'westDoor', 90, 4, initial, 2 * initial + 150)
    assert variables(returned)['game:trips'] == 2
    assert returned['logic']['transforms'] == first['logic']['transforms']
    studio.send('playGame')
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'west')
    assert_initial(frame(studio, lambda f: variables(f).get('level:stage') == 'closed'), initial)


def reject(studio, base, label, request, reason=None):
    """A refusal may not change saved/autosaved data, revision or history flags."""
    current = state(studio)
    before = save(studio, base / 'before-refusal.json')
    autosave = (base / 'author' / 'project.json').read_bytes()
    studio.send('logicSet', **request)
    error = studio.expect('notice', lambda p: not p.get('pending') and bool(p.get('message')))
    if reason:
        assert reason in error['message'], (label, error['message'])
    after = state(studio)
    for key in ('scene', 'projectFunctions', 'projectRevision', 'projectFunctionUsage', 'editLevelId', 'canUndo', 'canRedo'):
        assert after[key] == current[key], (label, key)
    assert save(studio, base / 'after-refusal.json') == before, label
    assert (base / 'author' / 'project.json').read_bytes() == autosave, label
    return after


def check_usage(current):
    assert current['componentCatalog']['version'] == 6
    assert current['componentCatalog']['expressions']['version'] == 4
    assert current['projectRevision']
    assert 'projectFunctions' not in current['scene']
    assert {f['id'] for f in current['scene']['logic']['functions']} == {'bump', 'openDoor'}
    usage = {u['functionId']: u for u in current['projectFunctionUsage']}
    assert set(usage) == {'bump', 'applyDoor'}
    for value in usage.values():
        assert {l['id'] for l in value['levels']} == {'west', 'east'}, value
    refs = usage['bump']['references']
    assert len(refs) == 3 and sum(r['scope'] == 'project' for r in refs) == 1, refs
    central = next(r for r in refs if r['scope'] == 'project')
    assert central['ownerId'] == 'applyDoor' and central['ownerKind'] == 'function'
    assert central['levelId'] == central['levelName'] == '' and central['path'].startswith('projectFunctions[')
    assert {r['levelId'] for r in usage['applyDoor']['references']} == {'west', 'east'}


def run(binary, legacy=None):
    original = EXAMPLE.read_bytes()
    host_hash = hashlib.sha256(binary.read_bytes()).hexdigest()
    legacy_hash = hashlib.sha256(legacy.read_bytes()).hexdigest() if legacy else None
    project = json.loads(original)
    with tempfile.TemporaryDirectory(prefix='vibereal-project-functions-') as tmp:
        base = Path(tmp)
        source = base / '공용 함수 작업실.json'
        source.write_bytes(original)
        studio = Studio(binary, base / 'author')
        try:
            studio.send('ready'); studio.expect('state'); studio.expect('mesh')
            # New UI context fields must not promote existing logic 1/2/3 files.
            for name, version in [('Key-and-Door', 5), ('Expression-Lab', 6), ('Function-Workshop', 7)]:
                old_source = base / (name + '.json')
                old_source.write_bytes((ROOT / 'examples' / (name + '.vibereal.json')).read_bytes())
                current = open_project(studio, old_source, json.loads(old_source.read_bytes())['name'])
                before = save(studio, base / 'old-before.json')
                assert before['version'] == version and current['projectFunctions'] == []
                current = apply(studio, current)
                assert save(studio, base / 'old-after.json') == before
                assert 'projectFunctions' not in before
            current = open_project(studio, source, project['name'])
            check_usage(current)
            authored = save(studio, base / 'authored.json')
            assert authored['version'] == 8 and authored['projectFunctions'] == project['projectFunctions']
            assert authored['levels'] == project['levels']
            assert all('projectFunctions' not in level['scene'] for level in authored['levels'])

            # Only metadata/body change centrally; levels are byte-equivalent JSON.
            edited = copy.deepcopy(current['projectFunctions'])
            bump = next(f for f in edited if f['id'] == 'bump')
            bump['name'] = '공용 이름 변경 · 호출마다 10 더하기'
            bump['locals'][0]['initial'] = 10
            next(f for f in edited if f['id'] == 'applyDoor')['parameters'].reverse()
            old_draft = draft(current)
            changed = apply(studio, current, edited)
            assert changed['projectFunctions'] == edited
            edited_doc = save(studio, base / 'edited.json')
            assert edited_doc['levels'] == authored['levels'] and edited_doc['projectFunctions'] == edited
            current = reject(studio, base, 'old-central-revision', old_draft, '프로젝트가 변경')
            current = history(studio, 'undo')
            assert save(studio, base / 'undo.json') == authored
            reject(studio, base, 'undo-revision', draft(changed), '프로젝트가 변경')
            current = history(studio, 'redo')
            assert save(studio, base / 'redo.json') == edited_doc

            # Ordinary UI/status/play changes keep the edit token valid.
            stable_token = current['projectRevision']
            play_example(studio, initial=10)
            studio.send('stop'); stopped = studio.expect('state', lambda p: not p['playing'])
            assert stopped['projectRevision'] == stable_token
            assert save(studio, base / 'after-play.json') == edited_doc
            current = apply(studio, stopped)
            assert save(studio, base / 'no-op.json') == edited_doc

            # Reject missing, null and partially supplied transaction context.
            for label, request in [
                    ('missing-context', dict(logic=current['scene']['logic'])),
                    ('null-library', {**draft(current), 'projectFunctions': None}),
                    ('missing-level', {k: v for k, v in draft(current).items() if k != 'levelId'}),
                    ('missing-revision', {k: v for k, v in draft(current).items() if k != 'baseProjectRevision'}),
                    ('explicit-local-scope', {**draft(current), 'logic': {**current['scene']['logic'], 'rules': [
                        dict(id='bad', name='bad', event=dict(type='start'), conditions=[], once=False,
                             actions=[dict(type='call', scope='level', function='bump', arguments=[dict(parameter='n', value=2)])])]}})]:
                reject(studio, base, label, request)

            # A signature edit fixes west but leaves the hidden east caller bad.
            candidate = draft(current)
            next(f for f in candidate['projectFunctions'] if f['id'] == 'applyDoor')['parameters'].append(dict(id='extra', name='추가 값', type='number'))
            target = next(f for f in candidate['logic']['functions'] if f['id'] == 'openDoor')['actions'][0]
            target['arguments'].append(dict(parameter='extra', value=1))
            reject(studio, base, 'other-level-signature', candidate, '동쪽 공용 함수 작업실')
            candidate = draft(current); candidate['projectFunctions'] = []
            reject(studio, base, 'delete-used-library', candidate)
            candidate = draft(current)
            candidate['projectFunctions'].append(dict(id='dormant', name='미호출 함수', parameters=[], locals=[], returnType='void',
                actions=[dict(type='if', condition=False, then=[dict(type='set', variable='game:total', value=1)], **{'else': []})]))
            reject(studio, base, 'unused-shared-context', candidate)

            # A non-active level rename changes no current scene/library field.
            # Only projectRevision can make this otherwise matching draft stale.
            stale = draft(current)
            studio.send('levelRename', levelId='east', name='동쪽 공용 함수 작업실 이름 수정')
            renamed = studio.expect('state', lambda p: p.get('message') == '레벨 이름을 변경했습니다.')
            assert renamed['editLevelId'] == current['editLevelId'] == 'west'
            assert renamed['scene'] == current['scene'] and renamed['projectFunctions'] == current['projectFunctions']
            reject(studio, base, 'non-active-level-only', stale, '프로젝트가 변경')
            current = history(studio, 'undo')
            assert save(studio, base / 'other-level-only-undo.json') == edited_doc

            # Navigating and editing another level invalidate a saved west draft.
            west_draft = draft(current)
            east = edit_level(studio, 'east')
            reject(studio, base, 'different-level', west_draft, '프로젝트가 변경')
            east_logic = copy.deepcopy(east['scene']['logic']); east_logic['functions'][0]['name'] += ' · 수정'
            east = apply(studio, east, logic=east_logic)
            current = edit_level(studio, 'west')
            reject(studio, base, 'other-level-changed', west_draft, '프로젝트가 변경')
            # Go back to the exact edited document before the other-level change.
            current = history(studio, 'undo')
            current = edit_level(studio, 'west')
            assert save(studio, base / 'after-level-undo.json') == edited_doc

            # Local plan jobs receive the library but cannot silently drop it.
            studio.send('plan', prompt='중력을 4로 바꿔 줘')
            planned = studio.expect('state', lambda p: p['scene'].get('physics', {}).get('gravity') == 4)
            studio.expect('mesh')
            assert planned['projectFunctions'] == edited
            current = history(studio, 'undo')
            assert save(studio, base / 'after-plan-undo.json') == edited_doc

            # Opening even the same project produces a new token and cancels old drafts.
            stale = draft(current)
            current = open_project(studio, source, project['name'])
            reject(studio, base, 'open-revision', stale, '프로젝트가 변경')
            assert save(studio, base / 'opened.json') == authored
            current = apply(studio, current, edited)
            assert save(studio, base / 'before-close.json') == edited_doc
        finally:
            studio.close()

        # Restart the actual host and recover the centrally stored autosave.
        studio = Studio(binary, base / 'author')
        try:
            studio.send('ready'); restored = studio.expect('state'); studio.expect('mesh')
            assert restored['projectFunctions'] == edited and restored['scene']['logic']['version'] == 4
            check_usage(restored)
            assert save(studio, base / 'restored.json') == edited_doc
            play_example(studio, initial=10)
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            # Valid authored shared functions can still fail during evaluation.
            for label, actions, reason in [
                    ('divide', [dict(type='return', value=operation('divide', 1, 0))], '0으로'),
                    ('depth', [dict(type='call', scope='project', function='bump', arguments=[dict(parameter='n', value=1)], result='local:temp'),
                               dict(type='return', value=dict(kind='variable', variable='local:temp'))], '깊이 8')]:
                broken = copy.deepcopy(project); broken['name'] = label
                next(f for f in broken['projectFunctions'] if f['id'] == 'bump')['actions'] = actions
                failure = base / (label + '.json'); failure.write_text(json.dumps(broken, ensure_ascii=False), encoding='utf-8')
                open_project(studio, failure, label)
                before = save(studio, base / 'error-before.json')
                studio.send('playGame')
                error = studio.expect('state', lambda p: not p['playing'] and 'project:bump' in p.get('message', ''), timeout=15)
                assert reason in error['message'], error['message']
                assert save(studio, base / 'error-after.json') == before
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
                old.expect('notice', lambda p: '버전' in p.get('message', '') or 'projectFunctions' in p.get('message', ''))
                assert save(old, base / 'legacy-after.json') == before
            finally:
                old.close()
        assert source.read_bytes() == original
    assert EXAMPLE.read_bytes() == original
    assert hashlib.sha256(binary.read_bytes()).hexdigest() == host_hash, 'host changed during verification'
    if legacy:
        assert hashlib.sha256(legacy.read_bytes()).hexdigest() == legacy_hash, 'legacy host changed during verification'
    return dict(host=str(binary), hostSHA256=host_hash,
                exampleSHA256=hashlib.sha256(original).hexdigest(), legacy=str(legacy) if legacy else None, legacySHA256=legacy_hash,
                result='PASS', scope='stdio editor/engine only; no native UI, GPU, provider network or exported-game execution')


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
