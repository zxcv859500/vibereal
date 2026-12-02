"""Isolated real Win32 forms -> real Go stdio host -> engine / autosave checks.

The adapter relays both negotiated pipes; one first prefabUpdate base revision
is deliberately corrupted to exercise a real host rejection and exact UI retry.
Wine/OpenGL execution does not claim physical Windows, ARM64 or DirectX QA.
"""
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path
import queue
import shutil
import subprocess
import tempfile
import threading
import time

from native_pipe import Studio
from native_transform_windows import Window
from prefab_pipe import fixture, extended_fixture


def run(args):
    args.output.mkdir(parents=True, exist_ok=True)
    launcher = []
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()), WINEDEBUG='-all', MVK_CONFIG_LOG_LEVEL='0')
        launcher = [str(args.wine.resolve())]
    env = dict(os.environ)
    winpath = lambda path: 'Z:' + str(path.resolve()).replace('/', '\\') if args.wine else str(path.resolve())
    hostpath = lambda path: winpath(path) if args.host.suffix == '.exe' else str(path.resolve())
    source_data = json.loads(args.fixture.read_text())
    if args.full:
        assert source_data == fixture(), 'Full acceptance requires the unchanged shared fixture contract'
        source_data = extended_fixture()
    with tempfile.TemporaryDirectory(prefix='vibereal-prefab-studio-win-') as tmp:
        stage = Path(tmp)
        helper = stage / 'owned-prefab-helper.exe'
        shutil.copy2(args.helper, helper)
        source = stage / 'source.json'
        source.write_text(json.dumps(source_data, ensure_ascii=False, indent=2))
        shutil.copy2(source, args.output / 'executed-source.json')
        host_args = ['--desktop-pipe', '--data-dir', hostpath(stage / 'host')]
        def start_host():
            if args.host.suffix == '.exe' and args.wine:
                return Studio(args.wine.resolve(), stage, [str(args.host.resolve()), *host_args])
            return Studio(args.host.resolve(), stage, host_args)
        host = start_host()
        window = None
        stop = threading.Event()
        threads = []
        errors, states, frames, requests, notices, prompts, checkpoints = [], [], [], [], [], [], {}
        pending_prompts, prompt_audits = queue.Queue(), []
        driver = None
        try:
            host.send('ready')
            host.expect('state')
            host.expect('mesh')
            host.send('open', path=hostpath(source))
            initial = host.expect('state', lambda s: s['scene']['name'] == 'a')
            mesh = host.expect('mesh')
            states.append(initial)
            window = Window(launcher + [str(helper.resolve()), '--backend', 'opengl'], env, stage / 'helper.log')
            window.wait('ready')
            window.send(initial)
            window.send(mesh)

            def from_host():
                try:
                    while not stop.is_set():
                        try:
                            packet = host.packets.get(timeout=.1)
                        except queue.Empty:
                            continue
                        if packet is None:
                            break
                        if isinstance(packet, BaseException):
                            raise packet
                        kind = packet['type']
                        if kind == 'state':
                            states.append(copy.deepcopy(packet))
                        elif kind == 'frame':
                            frames.append(copy.deepcopy(packet['frame']))
                        elif kind == 'notice':
                            notices.append(copy.deepcopy(packet))
                        elif kind == 'prefabPrompt':
                            before = pending_prompts.get_nowait()
                            assert packet['projectRevision'] == before['revision'] == states[-1]['projectRevision']
                            assert hashlib.sha256((stage / 'host/project.json').read_bytes()).hexdigest() == before['autosaveSHA256']
                            prompt_audits.append(dict(action=packet['action'], **before))
                            prompts.append(copy.deepcopy(packet))
                        window.send(packet)
                except BaseException as error:
                    if not stop.is_set():
                        errors.append(repr(error))

            def from_window():
                rejected = False
                try:
                    while not stop.is_set():
                        try:
                            packet = window.messages.get(timeout=.1)
                        except queue.Empty:
                            continue
                        if isinstance(packet, BaseException):
                            raise packet
                        packet = copy.deepcopy(packet)
                        requests.append(copy.deepcopy(packet))
                        kind = packet.pop('type')
                        if kind == 'plan':
                            pending_prompts.put(dict(prompt=packet['prompt'],revision=states[-1]['projectRevision'],
                                autosaveSHA256=hashlib.sha256((stage / 'host/project.json').read_bytes()).hexdigest()))
                        if kind == 'prefabUpdate' and not rejected:
                            rejected = True
                            packet['baseProjectRevision'] = 'qa-deliberately-stale'
                        host.send(kind, **packet)
                except BaseException as error:
                    if not stop.is_set():
                        errors.append(repr(error))

            threads = [threading.Thread(target=from_host, daemon=True), threading.Thread(target=from_window, daemon=True)]
            for thread in threads:
                thread.start()
            driver = subprocess.Popen(launcher + [str(args.controller.resolve()), winpath(helper)] + (['--full'] if args.full else []), env=env,
                                      stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                      text=True, encoding='utf-8', bufsize=1)
            lines = queue.Queue()
            def read_driver():
                for line in driver.stdout:
                    lines.put(line.rstrip())
                lines.put(None)
            threading.Thread(target=read_driver, daemon=True).start()

            def eventually(predicate, label, timeout=15):
                end = time.monotonic() + timeout
                while time.monotonic() < end:
                    assert not errors, errors
                    result = predicate()
                    if result:
                        return result
                    time.sleep(.025)
                raise AssertionError((label, notices[-3:], states[-1].get('activeLevelId'), requests[-3:]))

            def saved():
                return json.loads((stage / 'host/project.json').read_text())['game']

            captured = source_saved = placed = bound = applied = None
            deadline = time.monotonic() + 240
            transcript = []
            while time.monotonic() < deadline:
                try:
                    line = lines.get(timeout=1)
                except queue.Empty:
                    continue
                if line is None:
                    break
                transcript.append(line)
                print(line, flush=True)
                if not line.startswith('MARK '):
                    continue
                mark = line[5:]
                if mark in ('captured', 'source', 'placed'):
                    count = 2 if mark == 'placed' else 1
                    current = eventually(lambda: states[-1] if len(states[-1].get('prefabInstances', [])) == count else None, mark)
                    data = saved()
                    assert data['version'] == 11 and len(data['prefabs']) == 1 and len(data['prefabInstances']) == count
                    assert data['projectFunctions'] == source_data['projectFunctions']
                    level = next(l['scene'] for l in data['levels'] if l['id'] == 'a')
                    assert {o['id'] for o in level['objects']} == ({'hero', 'arrival', 'otherActor', 'otherArrival'} if args.full else {'hero', 'arrival'}), level['objects']
                    assert [r['id'] for r in level['logic']['rules']] == (['publicListener', 'otherListener'] if args.full else ['publicListener'])
                    definition = data['prefabs'][0]
                    assert [r['id'] for r in definition['logic']['rules']] == ['travel', 'interact', 'pulse']
                    assert len(definition['logic']['functions']) == 1
                    assert set(definition['inputs']) == {'actors', 'variables', 'signals', 'portals'}
                    assert all(len(values) == 1 for values in definition['inputs'].values()), definition['inputs']
                    original = data['prefabInstances'][0]
                    assert set(original['ids']['objects'].values()) == {'door', 'sensor'}
                    if mark == 'captured':
                        captured = data
                    else:
                        assert original['ids'] == captured['prefabInstances'][0]['ids']
                        root = next(o for o in definition['objects'] if o['id'] == definition['rootId'])
                        assert root['name'] == '윈도 원본문' and root['color'] == '#336699'
                        updates = [r for r in requests if r['type'] == 'prefabUpdate']
                        assert len(updates) == 2
                        assert {k: v for k, v in updates[0].items() if k != 'prefabRequestId'} == {k: v for k, v in updates[1].items() if k != 'prefabRequestId'}
                        assert any(n.get('prefabRequestId') == updates[0]['prefabRequestId'] for n in notices)
                        if mark == 'source':
                            source_saved = data
                        else:
                            placed = data
                            instance = data['prefabInstances'][1]
                            assert instance['placement']['x'] == 40 and instance['bindings'] == original['bindings']
                            assert set(instance['ids']['objects'].values()).isdisjoint(original['ids']['objects'].values())
                    checkpoints[mark] = data
                elif mark == 'prompts':
                    assert [p['action'] for p in prompts] == ['create', 'place', 'revert', 'apply', 'unpack']
                    assert not any(r['type'] in ('prefabRevert', 'prefabApply', 'prefabUnpack') for r in requests)
                    assert saved() == placed
                elif mark in ('undo', 'redo', 'unplaced'):
                    expected = placed if mark == 'redo' else source_saved
                    eventually(lambda: len(states[-1].get('prefabInstances', [])) == len(expected['prefabInstances']), mark)
                    assert saved() == expected, mark
                    checkpoints[mark] = saved()
                elif mark == 'playing':
                    eventually(lambda: states[-1].get('playing'), mark)
                elif mark == 'opened':
                    frame = eventually(lambda: next((f for f in reversed(frames) if f.get('logic', {}).get('variables', {}).get('entity:door:opens') == 1 and f.get('logic', {}).get('variables', {}).get('level:pulseCount') == 1), None), mark)
                    assert frame['logic']['transforms']['door']['rotation'] == [0, 90, 0]
                    if args.full:
                        other = placed['prefabInstances'][1]['ids']['variables']
                        assert frame['logic']['variables'][other['entity:door:opens']] == 0
                        assert frame['logic']['variables'][other['level:pulseCount']] == 0
                    assert saved() == (placed if args.full else source_saved)
                    checkpoints[mark] = frame
                elif mark == 'portal':
                    eventually(lambda: states[-1] if states[-1].get('activeLevelId') == 'b' else None, mark)
                    assert saved() == (placed if args.full else source_saved)
                    checkpoints[mark] = states[-1]
                elif mark == 'stopped':
                    eventually(lambda: states[-1].get('activeLevelId') == 'a' and not states[-1].get('playing'), mark)
                    assert saved() == (placed if args.full else source_saved)
                    checkpoints[mark] = saved()
                elif mark == 'bound':
                    previous = placed['prefabInstances'][1]
                    eventually(lambda: states[-1].get('prefabReceipt', {}).get('type') == 'prefabBind', mark)
                    bound = saved()
                    current = bound['prefabInstances'][1]
                    changed = copy.deepcopy(previous['bindings'])
                    for kind, value in [('actors', 'otherActor'), ('variables', 'game:otherKey'),
                                        ('signals', 'otherPublic'), ('portals', dict(levelId='b', actorId='otherArrival'))]:
                        changed[kind][next(iter(changed[kind]))] = value
                    expected = copy.deepcopy(placed)
                    expected['prefabInstances'][1]['bindings'] = changed
                    assert current['bindings'] != previous['bindings'] and bound == expected
                    checkpoints[mark] = bound
                elif mark in ('bindingUndo', 'bindingRedo', 'reverted'):
                    expected = placed if mark == 'bindingUndo' else bound
                    eventually(lambda: saved() == expected, mark)
                    assert saved() == expected
                    checkpoints[mark] = saved()
                elif mark in ('overridden', 'overriddenAgain'):
                    eventually(lambda: len(states[-1]['prefabInstances'][1]['overrides']) == 1, mark)
                    data = saved()
                    override = data['prefabInstances'][1]['overrides'][0]
                    assert override['kind'] == 'object' and override['path'] == ['color']
                    assert override['value'] == ('#ee8844' if mark == 'overridden' else '#22aa88')
                    checkpoints[mark] = data
                elif mark == 'applied':
                    eventually(lambda: states[-1].get('prefabReceipt', {}).get('type') == 'prefabApply', mark)
                    applied = saved()
                    assert applied['prefabInstances'] == bound['prefabInstances']
                    expected = copy.deepcopy(bound)
                    next(o for o in expected['prefabs'][0]['objects'] if o['id'] == expected['prefabs'][0]['rootId'])['color'] = '#22aa88'
                    # Applying materializes this appended instance's wildcard slot
                    # into one explicit slot per rule, preserving effective order.
                    slot = dict(instanceId=bound['prefabInstances'][1]['id'])
                    assert expected['prefabRuleOrders']['a'][-1] == slot
                    expected['prefabRuleOrders']['a'] = expected['prefabRuleOrders']['a'][:-1] + [slot] * len(expected['prefabs'][0]['logic']['rules'])
                    before_apply = next(s for s in states if s.get('prefabReceipt', {}).get('type') == 'prefabBind')
                    assert [r['id'] for r in states[-1]['scene']['logic']['rules']] == [r['id'] for r in before_apply['scene']['logic']['rules']]
                    checkpoints[mark] = applied
                    assert applied == expected
                    roots = {i['ids']['objects']['door'] for i in applied['prefabInstances']}
                    assert all(o.get('color') == '#22aa88' for o in states[-1]['scene']['objects'] if o['id'] in roots)
                    checkpoints[mark] = applied
                elif mark == 'unpacked':
                    eventually(lambda: len(states[-1]['prefabInstances']) == 1, mark)
                    data = saved()
                    second = applied['prefabInstances'][1]
                    assert data['prefabs'] == applied['prefabs'] and data['prefabInstances'] == applied['prefabInstances'][:1]
                    objects = next(l['scene']['objects'] for l in data['levels'] if l['id'] == 'a')
                    assert set(second['ids']['objects'].values()) <= {o['id'] for o in objects}
                    assert set(second['ids']['objects'].values()).isdisjoint(states[-1]['prefabOwners']['objects'])
                    checkpoints[mark] = data
                elif mark in ('unpackUndo', 'deleteUndo'):
                    eventually(lambda: saved() == applied, mark)
                    assert saved() == applied
                    checkpoints[mark] = saved()
                elif mark == 'deleted':
                    eventually(lambda: not states[-1]['prefabs'] and not states[-1]['prefabInstances'], mark)
                    data = saved()
                    assert data['prefabs'] == [] and data['prefabInstances'] == []
                    assert states[-1]['prefabOwners']['objects'] == {}
                    roots = {i['ids']['objects']['door'] for i in applied['prefabInstances']}
                    objects = next(l['scene']['objects'] for l in data['levels'] if l['id'] == 'a')
                    assert roots <= {o['id'] for o in objects}
                    checkpoints[mark] = data
                else:
                    raise AssertionError(mark)
                driver.stdin.write('\n')
                driver.stdin.flush()
            assert driver.wait(timeout=10) == 0, driver.stderr.read()
            assert 'MARK stopped' in transcript and not errors, (transcript, errors)
            if args.full:
                assert 'MARK deleteUndo' in transcript
                commands = {r['type'] for r in requests}
                assert {'prefabCreate', 'prefabUpdate', 'prefabPlace', 'prefabBind', 'prefabRevert',
                        'prefabApply', 'prefabUnpack', 'prefabDelete'} <= commands
            assert len(prompt_audits) == len(prompts) and pending_prompts.empty()
            final_saved = applied if args.full else source_saved
            final_scene = copy.deepcopy(states[-1]['scene'])
            stop.set()
            for thread in threads:
                thread.join(2)
            assert not any(thread.is_alive() for thread in threads)
            host.close()
            host = None
            host = start_host()
            host.send('ready')
            restarted = host.expect('state')
            assert restarted['prefabs'] == final_saved['prefabs']
            assert restarted['prefabInstances'] == final_saved['prefabInstances']
            assert restarted['scene'] == final_scene
            assert next(o for o in restarted['scene']['objects'] if o['id'] == 'door')['name'] == '윈도 원본문'
            report = dict(result='PASS', fullEightWrites=args.full, checks=list(checkpoints), naturalPrompts=[p['action'] for p in prompts],promptAudits=prompt_audits,
                          rejection='First UI prefabUpdate base revision deliberately corrupted in adapter; real host notice and exact unchanged UI draft retry verified.',
                          restart=True, scope='Actual Win32 native forms and Windows Go host/engine under Wine/OpenGL. Runtime isolation executes before the binding edit; bound-input runtime is covered separately by prefab_pipe.py. No physical Windows, ARM64 runtime, DirectX, export or shipped binary claim.',
                          paths={key: str(getattr(args, key).resolve()) for key in ('host', 'helper', 'controller', 'fixture')},
                          executedSource=dict(path=str((args.output / 'executed-source.json').resolve()),sha256=hashlib.sha256(source.read_bytes()).hexdigest()),
                          scriptSHA256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
                          sha256={key: hashlib.sha256(getattr(args, key).read_bytes()).hexdigest() for key in ('host', 'helper', 'controller', 'fixture')})
            (args.output / 'actual-host-report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2))
            print('PASS real Windows host/engine autosave project11, source propagation, stable instance IDs, exact rejection retry, undo/redo, private signal + wait/tween state, portal and authoring restore, restart round trip')
        finally:
            stop.set()
            for thread in threads:
                thread.join(2)
            if driver and driver.poll() is None:
                driver.kill()
                driver.wait()
            if driver:
                (args.output / 'actual-host-controller.stderr').write_text(driver.stderr.read())
            (args.output / 'actual-host-packets.json').write_text(json.dumps(dict(requests=requests, notices=notices, prompts=prompts, promptAudits=prompt_audits, states=states, checkpoints=checkpoints, errors=errors), ensure_ascii=False, indent=2))
            if (stage / 'helper.log').exists():
                shutil.copy2(stage / 'helper.log', args.output / 'actual-host-helper.log')
            if (stage / 'host/project.json').exists():
                shutil.copy2(stage / 'host/project.json', args.output / 'last-autosave.json')
            try:
                if host:
                    host.close()
            finally:
                if window:
                    window.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('host', 'helper', 'controller', 'fixture', 'output'):
        parser.add_argument('--' + key, type=Path, required=True)
    parser.add_argument('--wine', type=Path)
    parser.add_argument('--wine-prefix', type=Path)
    parser.add_argument('--full', action='store_true', help='All eight native writes with real non-noop bindings; isolated extended fixture')
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    report = args.output / 'actual-host-report.json'
    metadata = dict(fullEightWrites=args.full,
        paths={key: str(getattr(args, key).resolve()) for key in ('host', 'helper', 'controller', 'fixture')},
        sha256={key: hashlib.sha256(getattr(args, key).read_bytes()).hexdigest() for key in ('host', 'helper', 'controller', 'fixture')},
        scriptSHA256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest())
    report.write_text(json.dumps(dict(result='RUNNING', **metadata), ensure_ascii=False, indent=2))
    try:
        run(args)
    except BaseException as error:
        report.write_text(json.dumps(dict(result='FAIL', error=repr(error), **metadata), ensure_ascii=False, indent=2))
        raise


if __name__ == '__main__':
    main()
