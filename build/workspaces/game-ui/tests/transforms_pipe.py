"""Verify authored affine transforms through a real native host and engine child.

python3 tests/transforms_pipe.py build/vibereal
Optional --legacy PATH checks that an older editor rejects format 4 intact.
"""
import argparse
import copy
import json
from pathlib import Path
import tempfile

from native_pipe import Studio


def near(actual, expected, epsilon=1e-7):
    assert len(actual) == len(expected)
    assert all(abs(a-b) <= epsilon for a, b in zip(actual, expected)), (actual, expected)


def multiply(a, b):
    return [sum(a[k*4+r]*b[c*4+k] for k in range(4)) for c in range(4) for r in range(4)]


def actor(id, kind, **values):
    return dict(id=id, type=kind, name=id, x=0, y=0, z=0, scale=1, **values)


def fixture():
    player = actor('player', 'player')
    player.update(x=-8, z=5)
    gate = actor('gate', 'gate')
    gate.update(x=8, z=-5)
    parent = actor('parent', 'rock', rotation=[0, 0, 90], scale3=[2, 1, 1])
    parent.update(x=3, y=1, scale=2)
    child = actor('child', 'lamp', parentId='parent', rotation=[0, 0, 45])
    child.update(x=1, y=2)
    return dict(version=4, name='트랜스폼 검증', theme='grove', goal=0, speed=4,
                physics={'gravity': 0}, objects=[player, gate, parent, child])


def pose_map(state):
    return {p['id']: p for p in state['transforms']}


def save(studio, path):
    studio.send('save', path=str(path))
    studio.expect('notice', lambda p: p.get('message') == '프로젝트를 저장했습니다.')
    return json.loads(path.read_text())


def scene(document):
    return document['levels'][0]['scene'] if 'levels' in document else document


def run(binary, legacy=None):
    with tempfile.TemporaryDirectory(prefix='vibereal-transforms-') as directory:
        folder = Path(directory)
        source = folder/'source.json'
        source.write_text(json.dumps(fixture(), ensure_ascii=False))
        original = source.read_bytes()
        store = folder/'studio'
        studio = Studio(binary, store)
        try:
            studio.send('ready')
            studio.expect('state')
            studio.expect('mesh')
            studio.send('open', path=str(source))
            state = studio.expect('state', lambda p: p['scene']['name'] == '트랜스폼 검증')
            studio.expect('mesh')
            near(pose_map(state)['child']['p'], [-1, 5, 0])
            # Parent edits retain local child data and recompute world coordinates.
            parent = copy.deepcopy(next(o for o in state['scene']['objects'] if o['id'] == 'parent'))
            parent['rotation'] = [0, 0, 0]
            studio.send('update', object=parent)
            state = studio.expect('state')
            studio.expect('mesh')
            near(pose_map(state)['child']['p'], [7, 5, 0])
            before = save(studio, folder/'before.json')
            assert before['version'] == 4
            assert 'transforms' not in scene(before)
            parent['parentId'] = 'child'
            studio.send('update', object=parent)
            studio.expect('notice', lambda p: '순환' in p.get('message', ''))
            assert save(studio, folder/'after-cycle.json') == before
            studio.send('delete', selection='parent')
            studio.expect('notice', lambda p: '부모' in p.get('message', ''))
            assert save(studio, folder/'after-delete.json') == before
            studio.send('undo')
            state = studio.expect('state')
            studio.expect('mesh')
            near(pose_map(state)['child']['p'], [-1, 5, 0])
            studio.send('redo')
            state = studio.expect('state')
            studio.expect('mesh')
            near(pose_map(state)['child']['p'], [7, 5, 0])
            studio.send('plan', selection='child', prompt='선택한 등불의 Y축 회전을 90도로 설정해 줘')
            state = studio.expect('state', lambda p: next(o for o in p['scene']['objects'] if o['id'] == 'child').get('rotation') == [0, 90, 45])
            studio.expect('mesh')
            document = save(studio, folder/'saved.json')
            # Unknown future fields must reject the whole document, preserving current state.
            unsupported = copy.deepcopy(document)
            scene(unsupported)['objects'][0]['futureBehavior'] = {'enabled': True}
            bad = folder/'unsupported.json'
            bad.write_text(json.dumps(unsupported))
            bad_bytes = bad.read_bytes()
            studio.send('open', path=str(bad))
            studio.expect('notice', lambda p: 'unknown field' in p.get('message', ''))
            assert bad.read_bytes() == bad_bytes
            assert save(studio, folder/'after-invalid.json') == document
            # Actual Goja/Cannon child reports the same static full affine matrices.
            expected = pose_map(state)
            studio.send('play')
            studio.expect('state', lambda p: p['playing'])
            frame = studio.expect('frame')['frame']
            poses = {p['id']: p for p in frame['poses']}
            assert len(poses) == len(state['scene']['objects'])
            for id in ('parent', 'child', 'gate'):
                near(poses[id]['matrix'], expected[id]['matrix'])
            studio.send('stop')
            studio.expect('state', lambda p: not p['playing'])
            assert save(studio, folder/'after-play.json') == document
        finally:
            studio.close()
        restored = Studio(binary, store)
        try:
            restored.send('ready')
            state = restored.expect('state')
            restored.expect('mesh')
            assert next(o for o in state['scene']['objects'] if o['id'] == 'child')['parentId'] == 'parent'
            assert save(restored, folder/'restored.json') == document
        finally:
            restored.close()
        if legacy:
            old = Studio(legacy, folder/'legacy')
            try:
                old.send('ready')
                old.expect('state')
                old.expect('mesh')
                old.send('open', path=str(folder/'saved.json'))
                old.expect('notice', lambda p: '버전' in p.get('message', ''))
                assert json.loads((folder/'saved.json').read_text()) == document
            finally:
                old.close()
        assert source.read_bytes() == original
        print('PASS: hierarchy, affine matrices, local editing, cycle/deletion rejection, undo/redo, natural language, format 4, unknown-field preservation, engine playback, restart' + (', old-editor rejection' if legacy else ''))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('binary', type=lambda p: Path(p).resolve())
    parser.add_argument('--legacy', type=lambda p: Path(p).resolve())
    args = parser.parse_args()
    run(args.binary, args.legacy)
