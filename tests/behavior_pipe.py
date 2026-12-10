"""Exercise v5 no-code behavior through a real host and its engine children.

python3 tests/behavior_pipe.py PATH_TO_EDITOR [--legacy PATH_TO_1_6_EDITOR]
All authoring data is isolated in a temporary directory.
"""
import argparse
import copy
import json
from pathlib import Path
import tempfile

from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]


def save(studio, path):
    studio.send('save', path=str(path))
    studio.expect('notice', lambda p: p.get('message') == '프로젝트를 저장했습니다.')
    return json.loads(path.read_text())


def open_project(studio, path, name):
    studio.send('open', path=str(path))
    state = studio.expect('state', lambda p: p.get('projectName') == name)
    studio.expect('mesh')
    return state


def variable(id, scope='level', type='number', initial=0, **extra):
    return dict(id=id, name=id, scope=scope, type=type, initial=initial, **extra)


def rule(id, event, actions, once=False):
    return dict(id=id, name=id, event=event, conditions=[], actions=actions, once=once)


def travel_project():
    levels = []
    for id, destination in [('first', 'second'), ('second', 'first')]:
        scene = dict(version=5, name=id, theme='grove', goal=0, speed=4,
                     rules=dict(mode='custom', seconds=60), objects=[
            dict(id='hero', type='entity', name='hero', x=0, y=0, z=0, scale=1,
                 components=dict(render=dict(shape='player'), controller=dict(speed=4, jump=7))),
            dict(id='zone', type='entity', name='zone', x=0, y=0, z=0, scale=1,
                 components=dict(trigger=dict(shape='box', size=[20, 20, 20], offset=[0, 0, 0])))])
        scene['logic'] = dict(version=1, variables=[variable('travel', 'game'), variable('visits'),
            variable('state', 'entity', 'string', 'new', owner='zone', options=['new', 'visited'])], rules=[
            rule('visit', dict(type='start'), [dict(type='add', variable='level:visits', value=1)]),
            rule('travel', dict(type='interact', source='zone'), [
                dict(type='add', variable='game:travel', value=1),
                dict(type='set', variable='entity:zone:state', value='visited'),
                dict(type='portal', levelId=destination)])])
        levels.append(dict(id=id, scene=scene))
    return dict(version=5, name='행동 왕복', startLevelId='first', activeLevelId='first', levels=levels)


def run(binary, legacy=None):
    with tempfile.TemporaryDirectory(prefix='vibereal-behavior-') as tmp:
        base = Path(tmp)
        source = ROOT/'examples/Key-and-Door.vibereal.json'
        original = source.read_bytes()
        store = base/'author'
        studio = Studio(binary, store)
        try:
            studio.send('ready')
            initial = studio.expect('state'); studio.expect('mesh')
            assert initial['componentCatalog']['version'] == 16
            assert next(e for e in initial['componentCatalog']['events'] if e['id'] == 'start')['fields'] == []
            state = open_project(studio, source, '열쇠와 문')
            authored = save(studio, base/'authored.json')
            invalid = copy.deepcopy(state['scene']['logic'])
            invalid['rules'][0]['event']['source'] = 'missing'
            studio.send('logicSet', logic=invalid)
            studio.expect('notice', lambda p: '감지' in p.get('message', ''))
            assert save(studio, base/'invalid.json') == authored
            edited = copy.deepcopy(state['scene']['logic'])
            edited['rules'][0]['actions'][-1]['text'] = '검증한 열쇠 획득'
            studio.send('logicSet', logic=edited)
            studio.expect('state'); studio.expect('mesh')
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base/'undo.json') == authored
            studio.send('redo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base/'redo.json')['levels'][0]['scene']['logic'] == edited
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')

            modeled = json.loads(original)
            door = next(o for o in modeled['levels'][0]['scene']['objects'] if o['id'] == 'door')
            door['components']['render']['shape'] = 'model'
            door['model'] = {'name': '삼각형', 'vertices': [0, 0, 0, 1, 0, 0, 0, 1, 0], 'indices': [0, 1, 2]}
            model_path = base/'modeled.json'; model_path.write_text(json.dumps(modeled))
            open_project(studio, model_path, '열쇠와 문')
            modeled_saved = save(studio, base/'modeled-before.json')
            studio.send('resetModel', selection='door'); studio.expect('state'); studio.expect('mesh')
            restored = save(studio, base/'modeled-restored.json')
            box = next(o for o in restored['levels'][0]['scene']['objects'] if o['id'] == 'door')
            assert box['components']['render']['shape'] == 'box' and 'model' not in box and 'assetId' not in box
            assert box['components']['collider'] == door['components']['collider']
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            assert save(studio, base/'modeled-undo.json') == modeled_saved

            obj_path = base/'replacement.obj'
            obj_path.write_text('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n')
            for visible in (True, False):
                before_import = json.loads(original)
                actor = next(o for o in before_import['levels'][0]['scene']['objects'] if o['id'] == 'door')
                if not visible:
                    actor['components'].pop('render')
                model_path.write_text(json.dumps(before_import))
                open_project(studio, model_path, '열쇠와 문')
                original_import = save(studio, base/'import-before.json')
                studio.send('obj', selection='door', path=str(obj_path))
                studio.expect('state'); studio.expect('mesh')
                imported = save(studio, base/'import-after.json')
                actor = next(o for o in imported['levels'][0]['scene']['objects'] if o['id'] == 'door')
                assert actor['components']['render']['shape'] == 'model' and len(actor['model']['indices']) == 3
                studio.send('undo'); studio.expect('state'); studio.expect('mesh')
                assert save(studio, base/'import-undo.json') == original_import

            # Verify the refusal branch independently before acquiring the key.
            locked = json.loads(original)
            locked['name'] = '잠긴 문'
            locked['levels'][0]['scene']['objects'][0]['x'] = 4
            path = base/'locked.json'; path.write_text(json.dumps(locked))
            open_project(studio, path, '잠긴 문')
            studio.send('play'); studio.expect('state', lambda p: p['playing']); studio.expect('frame')
            studio.send('input', keys=['KeyE'], jump=0); studio.send('input', keys=[], jump=0)
            locked_frame = studio.expect('frame', lambda p: '잠겼' in p['frame']['status']['message'])['frame']
            assert locked_frame['logic']['variables']['level:has_key'] is False
            assert locked_frame['logic']['variables']['entity:door:door_state_door'] == 'closed'
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])

            open_project(studio, source, '열쇠와 문')
            studio.send('play'); studio.expect('state', lambda p: p['playing']); studio.expect('frame')
            studio.send('input', keys=['KeyD'], jump=0)
            studio.expect('frame', lambda p: next(o['p'][0] for o in p['frame']['poses'] if o['id'] == 'hero') >= 4)
            # Down/up may be coalesced before an engine tick; cumulative count preserves the tap.
            studio.send('input', keys=['KeyE'], jump=0); studio.send('input', keys=[], jump=0)
            frame = studio.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('entity:door:door_state_door') == 'open')['frame']
            assert frame['logic']['variables']['level:has_key'] is True
            assert frame['logic']['collision']['door'] is False and 'key' in frame['hidden']
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base/'after-play.json') == authored

            travel = travel_project(); path = base/'travel.json'; path.write_text(json.dumps(travel))
            state = open_project(studio, path, '행동 왕복')
            changed = copy.deepcopy(state['scene']['logic']); changed['variables'][0]['initial'] = 3
            studio.send('logicSet', logic=changed); studio.expect('state'); studio.expect('mesh')
            both = save(studio, base/'shared.json')
            assert all(l['scene']['logic']['variables'][0]['initial'] == 3 for l in both['levels'])
            studio.send('undo'); studio.expect('state'); studio.expect('mesh')
            original_travel = save(studio, base/'travel-authored.json')
            assert all(l['scene']['logic']['variables'][0]['initial'] == 0 for l in original_travel['levels'])
            studio.send('playGame'); studio.expect('state', lambda p: p['playing'])
            first = studio.expect('frame')['frame']['logic']['variables']
            assert first['level:visits'] == 1 and first['game:travel'] == 0
            studio.send('input', keys=['KeyE'], jump=0)
            studio.expect('state', lambda p: p['activeLevelId'] == 'second' and p['playing'])
            for _ in range(5):
                second = studio.expect('frame')['frame']['logic']['variables']
                assert second['game:travel'] == 1 and second['level:visits'] == 1
            studio.send('input', keys=[], jump=0)
            studio.send('input', keys=['KeyE'], jump=0)
            studio.expect('state', lambda p: p['activeLevelId'] == 'first' and p['playing'])
            returned = studio.expect('frame')['frame']['logic']['variables']
            assert returned == {'game:travel': 2, 'level:visits': 2, 'entity:zone:state': 'visited'}
            studio.send('playGame'); studio.expect('state', lambda p: p['playing'])
            reset = studio.expect('frame')['frame']['logic']['variables']
            assert reset == {'game:travel': 0, 'level:visits': 1, 'entity:zone:state': 'new'}
            studio.send('stop'); studio.expect('state', lambda p: not p['playing'])
            assert save(studio, base/'travel-after.json') == original_travel
        finally:
            studio.close()
        reopened = Studio(binary, store)
        try:
            reopened.send('ready')
            state = reopened.expect('state')
            assert state['scene']['version'] == 5 and state['projectName'] == '행동 왕복'
            assert save(reopened, base/'reopened.json') == original_travel
            looping = copy.deepcopy(state['scene']['logic'])
            looping['rules'] = [rule('start', dict(type='start'), [dict(type='emit', name='loop')]),
                                rule('loop', dict(type='signal', name='loop'), [dict(type='emit', name='loop')])]
            reopened.send('logicSet', logic=looping); reopened.expect('state'); reopened.expect('mesh')
            before_error = save(reopened, base/'before-error.json')
            reopened.send('play')
            reopened.expect('state', lambda p: not p['playing'] and '2,048' in p.get('message', ''), timeout=15)
            assert save(reopened, base/'after-error.json') == before_error

            # Each new engine resets its tick budget. The host must bound the
            # entire start -> portal -> start chain across child processes.
            cycle = travel_project(); cycle['name'] = '시작 행동 순환'
            for level in cycle['levels']:
                destination = 'second' if level['id'] == 'first' else 'first'
                level['scene']['logic']['rules'] = [rule('cycle', dict(type='start'),
                    [dict(type='portal', levelId=destination)])]
            cycle_path = base/'cycle.json'; cycle_path.write_text(json.dumps(cycle))
            open_project(reopened, cycle_path, cycle['name'])
            cycle_authored = save(reopened, base/'cycle-authored.json')
            for attempt in range(2):
                reopened.send('playGame')
                reopened.expect('state', lambda p: p['playing'])
                failure = reopened.expect('state', lambda p: not p['playing'] and
                    '16회' in p.get('message', ''), timeout=45)
                assert 'first' in failure['message'] and 'second' in failure['message']
                assert save(reopened, base/('cycle-after-%s.json' % attempt)) == cycle_authored
            # A failed project must not poison the next play session.
            open_project(reopened, source, '열쇠와 문')
            reopened.send('playGame'); reopened.expect('state', lambda p: p['playing'])
            reopened.expect('frame')
            reopened.send('stop'); reopened.expect('state', lambda p: not p['playing'])
        finally:
            reopened.close()
        if legacy:
            old = Studio(legacy, base/'legacy')
            try:
                old.send('ready'); old.expect('state'); old.expect('mesh')
                before = save(old, base/'old-before.json')
                old.send('open', path=str(source)); old.expect('notice')
                assert save(old, base/'old-after.json') == before
            finally:
                old.close()
        assert source.read_bytes() == original


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--legacy', type=Path)
    args = parser.parse_args()
    run(args.binary.resolve(strict=True), args.legacy.resolve(strict=True) if args.legacy else None)
    print('PASS behavior protocol, validation, undo/redo, key/door, scoped travel state, shared definitions, restart, autosave, tick and cross-level cycle budgets, recovery and source preservation')
