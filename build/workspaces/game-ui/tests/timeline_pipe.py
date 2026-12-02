"""Exercise timeline data through an actual editor and engine subprocess.

Only temporary project copies/stores are modified. No native GUI, GPU, provider,
or exported game is exercised. play_example can also test an exported player.
"""
import argparse
import copy
import hashlib
import json
import tempfile
import time
from pathlib import Path

from behavior_pipe import open_project, save
from expressions_pipe import frame, operation, tap, variables
from native_pipe import Studio
from project_functions_pipe import apply, draft, edit_level, history, reject

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / 'examples/Timeline-Lab.vibereal.json'


class LegacyStudio(Studio):
    features = ['scene.v9', 'mesh.v2', 'behavior.v5', 'input.edges.v1', 'heartbeat.v1']


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def actor(id):
    return dict(kind='actor', actor=id)


def angle(value):
    return value['logic']['transforms'].get('door', {}).get('rotation', [0, 0, 0])[1]


def snapshot_shape(value):
    assert set(value['logic']) == {'variables', 'once', 'visible', 'collision', 'transforms'}
    assert not any(k.startswith('local:') for k in variables(value))


def observe(studio, seconds, check):
    """Consume actual frames for a bounded wall interval, without sleeping the host."""
    deadline = time.monotonic() + seconds
    count = 0
    while time.monotonic() < deadline:
        check(frame(studio))
        count += 1
    assert count >= 2


def paused_mid_tween(studio, timeout=3):
    """Wait for an observed pause, not a guessed number of in-flight frames.

    Input and frame transport are asynchronous, especially across Wine pipes.
    Require the simulation clock AND mid-tween angle to remain identical for
    three frames over at least 100ms. An unpaused tween reaching its endpoint
    cannot satisfy this barrier. The caller still checks the full pause hold
    and increasing angle after resume.
    """
    deadline = time.monotonic() + timeout
    previous = None
    stable_since = None
    count = 0
    while time.monotonic() < deadline:
        current = studio.expect('frame', timeout=max(.001, deadline-time.monotonic()))['frame']
        key = (current['playTime'], angle(current), variables(current)['level:completed'])
        assert 0 < key[1] < 90 and key[2] == 0, ('pause must stop the active tween', key)
        now = time.monotonic()
        if key == previous:
            count += 1
        else:
            previous, stable_since, count = key, now, 1
        if count >= 3 and now-stable_since >= .1:
            return current
    raise AssertionError('Pause did not hold the simulation clock and mid-tween angle within 3s')


def restart(studio):
    studio.send('playGame')
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    first = frame(studio, lambda f: variables(f).get('level:phase') == 'ready')
    assert variables(first)['game:trips'] == variables(first)['level:completed'] == 0
    assert angle(first) == 0 and first['logic']['transforms'] == {}
    snapshot_shape(first)
    result = frame(studio, lambda f: variables(f).get('level:typedResult') == 7)
    assert variables(result)['level:command'] == 0
    return result


def play_example(studio, start=True):
    """Actual 1+3+1 cycle, captured typed return, pause, replace/cancel and travel."""
    if start:
        restart(studio)
    else:
        first = frame(studio, lambda f: variables(f).get('level:typedResult') == 7)
        assert variables(first)['game:trips'] == variables(first)['level:completed'] == 0 and angle(first) == 0
    tap(studio)
    moving = frame(studio, lambda f: 5 < angle(f) < 85)
    assert variables(moving)['level:phase'] == 'opening'
    opened = frame(studio, lambda f: angle(f) == 90)
    assert variables(opened)['level:completed'] == 0
    def held(f):
        assert angle(f) == 90 and variables(f)['level:completed'] == 0
    observe(studio, 1.2, held)
    completed = frame(studio, lambda f: variables(f).get('level:completed') == 1)
    assert angle(completed) == 0 and variables(completed)['level:phase'] == 'completed'
    snapshot_shape(completed)

    restart(studio)
    tap(studio)
    frame(studio, lambda f: 10 < angle(f) < 60)
    studio.send('input', keys=[], jump=0, paused=True)
    frozen = paused_mid_tween(studio)
    frozen_angle = angle(frozen)
    assert 0 < frozen_angle < 90
    def paused(f):
        assert f['playTime'] == frozen['playTime'] and angle(f) == frozen_angle and variables(f)['level:completed'] == 0
    observe(studio, .35, paused)
    studio.send('input', keys=[], jump=0, paused=False)
    resumed = frame(studio, lambda f: angle(f) > frozen_angle)
    old_angle = angle(resumed)
    tap(studio)
    replacement = frame(studio, lambda f: variables(f).get('level:phase') == 'restarted')
    # The observed replacement may already have advanced: transport can coalesce
    # frames. Bound its change using simulation time and the authored1s easing,
    # rather than assuming at most3degrees between observations. Its positive
    # angle is essential: resetting to authored0 then moving toward-90 can never
    # produce a positive value, regardless of delivery delay.
    delta = replacement['playTime'] - resumed['playTime']
    assert 0 <= delta < 1, ('replacement was not observed during its first second', delta)
    factor = 2*delta*delta if delta < .5 else 1-(-2*delta+2)**2/2
    lower_bound = old_angle + (-90-old_angle)*factor
    assert angle(replacement) >= lower_bound-1e-5 and angle(replacement) > 0, (
        'replacement must start from applied positive angle',
        dict(before=old_angle, after=angle(replacement), elapsed=delta, lower=lower_bound))
    frame(studio, lambda f: -65 < angle(f) < -10)
    tap(studio)
    cancelled = frame(studio, lambda f: variables(f).get('level:phase') == 'cancelled')
    stopped_angle = angle(cancelled)
    assert -90 < stopped_angle < 0 and variables(cancelled)['level:completed'] == 0
    def unchanged(f):
        assert angle(f) == stopped_angle and variables(f)['level:completed'] == 0
    observe(studio, .35, unchanged)

    # Keep E held through the delayed portal: arrival cannot reuse its edge.
    studio.send('input', keys=['KeyE'], jump=0)
    departing = frame(studio, lambda f: variables(f).get('level:phase') == 'departing')
    assert variables(departing)['game:trips'] == 0
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'report')
    report = frame(studio, lambda f: variables(f).get('level:doorX') == 9)
    assert variables(report)['game:trips'] == 1 and angle(report) == 0
    assert next(p for p in report['poses'] if p['id'] == 'door')['matrix'][12:15] == [9, 0, 0]
    snapshot_shape(report)
    for _ in range(3):
        assert variables(frame(studio))['game:trips'] == 1
    studio.send('input', keys=[], jump=0)
    tap(studio)
    studio.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
    returned = frame(studio, lambda f: variables(f).get('game:trips') == 2)
    restored_angle = angle(returned)
    assert stopped_angle < restored_angle < 90
    assert variables(returned)['level:command'] == 0 and variables(returned)['level:completed'] == 0
    snapshot_shape(returned)
    def no_resumed_task(f):
        assert angle(f) == restored_angle and variables(f)['level:completed'] == 0
    # Past the cancelled task's full 1+3+1 deadline: no stale frame/result returns.
    observe(studio, 5.2, no_resumed_task)
    restart(studio)
    return dict(typedResult=7, fullCycleCompleted=1, pauseAngle=frozen_angle,
                replacedFrom=old_angle, cancelledAngle=stopped_angle, revisitedAngle=restored_angle,
                noPendingStateAfterRevisit=True)


def malformed_requests(current):
    task = current['scene']['logic']['rules'][2]['actions'][0]['then'][0]
    tween = dict(type='tweenMove', target=actor('door'), value=[1, 0, 0], seconds=1, easing='linear')
    actions = [('missing-seconds', dict(type='wait')), ('null-seconds', dict(type='wait', seconds=None)),
               ('negative-seconds', dict(type='wait', seconds=-1)), ('too-long', dict(type='wait', seconds=601)),
               ('string-seconds', dict(type='wait', seconds='1')), ('boolean-seconds', dict(type='wait', seconds=True)),
               ('extra-field', dict(type='wait', seconds=1, extra=True)),
               ('unknown-easing', {**tween, 'easing': 'spring'}),
               ('controller-target', {**tween, 'target': actor('hero')}),
               ('unknown-target', {**tween, 'target': actor('missing')}),
               ('invalid-axis', {**tween, 'value': [1, 0]}),
               ('empty-name', {**task, 'name': ''}), ('unicode-white-space-name', {**task, 'name': '\u0085'}),
               ('long-name', {**task, 'name': '😀' * 81}), ('task-result', {**task, 'result': 'level:typedResult'}),
               ('typed-task', {**task, 'function': 'delayedNumber', 'arguments': [dict(parameter='n', value=5)]}),
               ('invalid-scope', {**task, 'scope': 'level'})]
    for label, action in actions:
        request = draft(current)
        request['logic']['rules'][0]['actions'].insert(0, action)
        yield label, request
    request = draft(current); request['logic']['version'] = 5
    yield 'old-logic-grammar', request
    request = draft(current); request['logic']['functions'][0]['parameters'][0]['requires'] = ['render']
    yield 'missing-transitive-tween', request
    request = draft(current); request['projectFunctions'][0]['actions'][0]['target'] = actor('door')
    yield 'fixed-target-in-shared', request
    request = draft(current); request['projectFunctions'][1]['parameters'][0]['requires'] = ['controller']
    yield 'other-level-capability', request


def failure_projects(project):
    for label, seconds, reason in [('delayed-divide-zero', operation('divide', 1, 0), '0으로'),
                                   ('computed-too-long', operation('add', 600, 1), '기간')]:
        broken = copy.deepcopy(project); broken['name'] = label
        logic = broken['levels'][0]['scene']['logic']
        logic['rules'] = [dict(id='delayed-error', name='시간 오류', event=dict(type='start'), conditions=[], once=False,
                               actions=[dict(type='wait', seconds=.05), dict(type='wait', seconds=seconds)])]
        yield label, broken, reason, 'delayed-error'


def shared_only(studio, base, project):
    level = copy.deepcopy(project['levels'][1]); level['id'] = 'report'
    level['scene']['logic']['rules'] = [level['scene']['logic']['rules'][0]]
    level['scene']['logic']['variables'] = [v for v in level['scene']['logic']['variables'] if v['scope'] != 'game']
    function = copy.deepcopy(project['projectFunctions'][1]); old = copy.deepcopy(function)
    old['actions'] = [dict(type='return', value=9)]
    before = dict(version=8, name='공용 시간 형식 승격', activeLevelId='report', startLevelId='report',
                  levels=[level], projectFunctions=[old])
    source = base / 'shared-only.json'; source.write_text(json.dumps(before, ensure_ascii=False), encoding='utf-8')
    current = open_project(studio, source, before['name'])
    original = save(studio, base / 'shared-before.json')
    changed = apply(studio, current, [function])
    result = save(studio, base / 'shared-after.json')
    assert result['version'] == 10 and result['levels'] == original['levels']
    assert changed['scene'] == current['scene'] and changed['scene']['version'] == 8 and changed['scene']['logic']['version'] == 4
    studio.send('playGame'); studio.expect('state', lambda s: s['playing'])
    assert variables(frame(studio, lambda f: variables(f).get('level:doorX') == 9))['level:doorX'] == 9
    studio.send('stop'); studio.expect('state', lambda s: not s['playing'])
    history(studio, 'undo'); assert save(studio, base / 'shared-undo.json') == original
    history(studio, 'redo'); assert save(studio, base / 'shared-redo.json') == result


def run(binary, legacy=None):
    original = EXAMPLE.read_bytes(); project = json.loads(original)
    host_hash = digest(binary); legacy_hash = digest(legacy) if legacy else None
    rejected = []; failures = []; played = None
    with tempfile.TemporaryDirectory(prefix='vibereal-timeline-') as tmp:
        base = Path(tmp); store = base / 'author'; source = base / '시간 동작.json'; source.write_bytes(original)
        studio = Studio(binary, store)
        try:
            studio.send('ready'); initial = studio.expect('state'); studio.expect('mesh')
            catalog = initial['componentCatalog']
            assert catalog['version'] == 6 and catalog['expressions']['version'] == 4
            assert len(catalog['expressions']['properties']) == 58
            assert catalog['limits']['retainedTasks'] == catalog['limits']['tweens'] == 128
            assert catalog['limits']['waitMaxSeconds'] == 600 and catalog['limits']['operationsPerTick'] == 2048
            current = open_project(studio, source, project['name']); authored = save(studio, base / 'authored.json')
            assert authored['version'] == 10 and authored['levels'] == project['levels']
            assert authored['projectFunctions'] == project['projectFunctions']
            current = apply(studio, current); assert save(studio, base / 'noop.json') == authored
            for label, request in malformed_requests(current):
                reject(studio, base, label, request); rejected.append(label)
            changed = copy.deepcopy(current['projectFunctions']); changed[0]['name'] += ' · 확인'
            stale = draft(current); current = apply(studio, current, changed)
            edited = save(studio, base / 'edited.json')
            reject(studio, base, 'stale-revision', stale); rejected.append('stale-revision')
            history(studio, 'undo'); assert save(studio, base / 'undo.json') == authored
            current = history(studio, 'redo'); assert save(studio, base / 'redo.json') == edited
            old_level = edit_level(studio, 'report'); apply(studio, old_level)
            assert save(studio, base / 'report.json')['levels'] == edited['levels']
            current = edit_level(studio, 'lab'); token = current['projectRevision']
            played = play_example(studio)
            studio.send('stop'); stopped = studio.expect('state', lambda s: not s['playing'])
            assert stopped['projectRevision'] == token and save(studio, base / 'after-play.json') == edited
        finally:
            studio.close()
        studio = Studio(binary, store)
        try:
            studio.send('ready'); restored = studio.expect('state'); studio.expect('mesh')
            assert restored['projectFunctions'] == changed and save(studio, base / 'restored.json') == edited
            shared_only(studio, base, project)
            for label, broken, reason, context in failure_projects(project):
                path = base / (label + '.json'); path.write_text(json.dumps(broken, ensure_ascii=False), encoding='utf-8')
                open_project(studio, path, label); before = save(studio, base / 'error-before.json')
                autosave = (store / 'project.json').read_bytes()
                studio.send('playGame')
                error = studio.expect('state', lambda s: not s['playing'] and context in s.get('message', ''), timeout=15)
                assert reason in error['message'], error['message']
                assert save(studio, base / 'error-after.json') == before and (store / 'project.json').read_bytes() == autosave
                failures.append(label)
            open_project(studio, source, project['name']); restart(studio)
            studio.send('stop'); studio.expect('state', lambda s: not s['playing'])
            assert save(studio, base / 'recovered.json') == authored
        finally:
            studio.close()
        if legacy:
            old = LegacyStudio(legacy, base / 'legacy-author')
            try:
                old.send('ready'); old.expect('state'); old.expect('mesh')
                before = save(old, base / 'legacy-before.json')
                old.send('open', path=str(source)); old.expect('notice', lambda p: '버전' in p.get('message', ''))
                assert save(old, base / 'legacy-after.json') == before
            finally:
                old.close()
        assert source.read_bytes() == original
    assert EXAMPLE.read_bytes() == original and digest(binary) == host_hash
    if legacy:
        assert digest(legacy) == legacy_hash
    return dict(result='PASS', host=str(binary), hostSHA256=host_hash, exampleSHA256=hashlib.sha256(original).hexdigest(),
                rejected=rejected, runtimeFailures=failures, examplePlayback=played, sharedOnlyProject10Caller8Logic4=True,
                legacy=str(legacy) if legacy else None, legacySHA256=legacy_hash,
                scope='actual editor/engine stdio, timeline playback, save/autosave/history and legacy rejection; no native UI/GPU/provider/exported-game execution')


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__); p.add_argument('binary', type=Path)
    p.add_argument('--legacy', type=Path); p.add_argument('--report', type=Path)
    a = p.parse_args()
    if a.report:
        a.report.unlink(missing_ok=True)
    result = run(a.binary.resolve(strict=True), a.legacy.resolve(strict=True) if a.legacy else None)
    if a.report:
        a.report.parent.mkdir(parents=True, exist_ok=True)
        a.report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))
