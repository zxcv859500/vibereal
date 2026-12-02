"""Export v5 games and test relocated macOS players using their real engine children.

Run on macOS:
  python3 tests/behavior_export.py PATH_TO_EDITOR
  python3 tests/behavior_export.py PATH_TO_EDITOR --output-dir build/behavior-exports

The editor must contain current format-5 player templates. Authoring data and
relocated apps are temporary. --output-dir retains the ZIP/EXE exports and a
verification report for subsequent Windows UI checks; it does not claim that
Windows or Intel Mac hardware was exercised here.
"""

import argparse
import copy
import hashlib
import json
from pathlib import Path
import platform
import shutil
import struct
import subprocess
import sys
import tempfile
import time
import zipfile

from behavior_pipe import open_project, rule, save, travel_project
from native_pipe import Studio, engine_pids

ROOT = Path(__file__).resolve().parents[1]
TARGETS = {'macos-universal': '.zip', 'windows-amd64': '.exe', 'windows-arm64': '.exe'}
MACHINES = {'windows-amd64': 0x8664, 'windows-arm64': 0xaa64}


def windows_payload(path, target):
    image = path.read_bytes()
    magic = b'VIBEREAL-GAME-v1!'
    footer_size = 32 + 8 + len(magic)
    assert image[:2] == b'MZ' and image.endswith(magic), f'{path.name}: missing PE/project signature'
    pe = struct.unpack_from('<I', image, 60)[0]
    assert image[pe:pe + 4] == b'PE\0\0', f'{path.name}: invalid PE header'
    assert struct.unpack_from('<H', image, pe + 4)[0] == MACHINES[target], f'{path.name}: wrong architecture'
    length = struct.unpack_from('<Q', image, len(image) - len(magic) - 8)[0]
    assert 0 < length <= min(32 << 20, len(image) - footer_size), f'{path.name}: invalid project size'
    data = image[-footer_size - length:-footer_size]
    assert hashlib.sha256(data).digest() == image[-footer_size:-footer_size + 32], f'{path.name}: project checksum'
    return json.loads(data)


def relocate(archive_path, directory):
    directory.mkdir(parents=True)
    with zipfile.ZipFile(archive_path) as archive:
        for entry in archive.infolist():
            destination = (directory / entry.filename).resolve()
            assert destination.is_relative_to(directory.resolve()), 'ZIP entry escapes relocation directory'
            archive.extract(entry, directory)
            mode = entry.external_attr >> 16
            if mode:
                destination.chmod(mode & 0o777)
    bundles = list(directory.glob('*.app'))
    assert len(bundles) == 1, f'{archive_path.name}: expected one app'
    bundle = bundles[0]
    subprocess.run(['codesign', '--verify', '--deep', '--strict', '--verbose=2', str(bundle)],
                   check=True, capture_output=True, text=True)
    executable = (bundle / 'Contents/MacOS/Game').resolve(strict=True)
    architectures = subprocess.check_output(['lipo', '-archs', str(executable)], text=True).split()
    assert set(architectures) == {'arm64', 'x86_64'}, f'{archive_path.name}: not a Universal player'
    return bundle, executable, bundle / 'Contents/Resources/game.json'


def variables(frame):
    return frame['logic']['variables']


def expect_start(game, level_id):
    state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == level_id
                        and p.get('message') == '플레이', timeout=30)
    assert state['player'] and 'settings' not in state and 'canUndo' not in state
    return game.expect('frame')['frame']


def tap(game, key='KeyE'):
    game.send('input', keys=[key], jump=0, paused=False)
    game.send('input', keys=[], jump=0, paused=False)


def check_key_door(game, executable, base):
    game.send('ready')
    first = expect_start(game, 'room')
    assert variables(first) == {'level:has_key': False, 'entity:door:door_state_door': 'closed'}
    assert 'key' not in first['hidden']
    # Exported games expose playback only; a save command must not create a file.
    forbidden = base / 'player-must-not-save.json'
    game.send('save', path=str(forbidden))
    game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
    assert not forbidden.exists()
    game.send('input', keys=['KeyD'], jump=0, paused=False)
    game.expect('frame', lambda p: next(o['p'][0] for o in p['frame']['poses'] if o['id'] == 'hero') >= 4)
    tap(game)
    opened = game.expect('frame', lambda p: variables(p['frame'])['entity:door:door_state_door'] == 'open')['frame']
    assert variables(opened)['level:has_key'] is True
    assert opened['logic']['collision']['door'] is False and 'key' in opened['hidden']
    assert set(opened['logic']['once']) == {'take_key', 'open_door'}
    assert len(engine_pids(game.process.pid, executable)) == 1, 'player must run its own isolated engine child'
    game.send('playGame')
    reset = expect_start(game, 'room')
    assert variables(reset) == variables(first)
    assert 'key' not in reset['hidden'] and reset['logic']['collision'].get('door', True)
    assert reset['logic']['once'] == [] and reset['logic']['transforms'] == {}
    assert abs(next(o['p'][0] for o in reset['poses'] if o['id'] == 'hero')) < .01


def check_travel(game, executable, base):
    del executable, base
    initial = {'game:travel': 0, 'level:visits': 1, 'entity:zone:state': 'new'}
    game.send('ready')
    assert variables(expect_start(game, 'first')) == initial
    game.send('input', keys=['KeyE'], jump=0, paused=False)
    second = expect_start(game, 'second')
    assert variables(second) == {'game:travel': 1, 'level:visits': 1, 'entity:zone:state': 'new'}
    # Holding E across the worker replacement must not replay the interaction.
    for _ in range(5):
        assert variables(game.expect('frame')['frame']) == variables(second)
    game.send('input', keys=[], jump=0, paused=False)
    tap(game)
    returned = expect_start(game, 'first')
    assert variables(returned) == {'game:travel': 2, 'level:visits': 2, 'entity:zone:state': 'visited'}
    game.send('playGame')
    assert variables(expect_start(game, 'first')) == initial


def check_cycle(game, executable, base):
    del executable, base
    for command in ('ready', 'playGame'):
        launched = []

        def stopped(packet):
            if packet['playing'] and packet.get('message') == '플레이':
                launched.append(packet['activeLevelId'])
            return not packet['playing'] and '16회' in packet.get('message', '')

        game.send(command)
        failure = game.expect('state', stopped, timeout=60)
        assert launched == ['first', 'second'] * 8 + ['first'], f'wrong cycle boundary: {launched}'
        assert 'first' in failure['message'] and 'second' in failure['message']
        assert failure['player'] and failure['activeLevelId'] == 'first'


def check(binary, base, output):
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'behavior-export-report.json'
    report_path.unlink(missing_ok=True)
    author = base / 'author'
    author.mkdir()
    inputs = base / 'inputs'
    inputs.mkdir()
    example = ROOT / 'examples/Key-and-Door.vibereal.json'
    example_bytes = example.read_bytes()
    key = json.loads(example_bytes)
    travel = travel_project()
    # A different edit level must not replace the chosen game start level in exports.
    travel['activeLevelId'] = 'second'
    cycle = copy.deepcopy(travel)
    cycle['name'] = '시작 행동 순환'
    for level in cycle['levels']:
        destination = 'second' if level['id'] == 'first' else 'first'
        level['scene']['logic']['rules'] = [rule('cycle', {'type': 'start'}, [{'type': 'portal', 'levelId': destination}])]
    fixtures = [('Key-and-Door', key, tuple(TARGETS), check_key_door),
                ('travel', travel, ('macos-universal', 'windows-amd64'), check_travel),
                ('cycle', cycle, ('macos-universal', 'windows-amd64'), check_cycle)]
    records = []
    editor = Studio(binary, author)
    try:
        editor.send('ready')
        editor.expect('state'); editor.expect('mesh')
        for label, project, targets, exercise in fixtures:
            source = inputs / (label + '.vibereal.json')
            source.write_text(json.dumps(project, ensure_ascii=False), encoding='utf-8')
            source_bytes = source.read_bytes()
            open_project(editor, source, project['name'])
            authored = save(editor, inputs / (label + '-before.json'))
            expected = copy.deepcopy(authored)
            expected['activeLevelId'] = expected['startLevelId']
            outputs = {}
            for target in targets:
                destination = output / (label + '-' + target + TARGETS[target])
                editor.send('exportNative', target=target, path=str(destination))
                notice = editor.expect('notice', lambda p: '내보냈습니다' in p.get('message', '')
                                       or '내보내기 실패' in p.get('message', ''), timeout=90)
                assert '내보냈습니다' in notice['message'], notice['message']
                assert destination.is_file(), f'missing export: {destination}'
                outputs[target] = destination
                if target in MACHINES:
                    assert windows_payload(destination, target) == expected, f'{destination.name}: project changed during export'
            assert save(editor, inputs / (label + '-after.json')) == authored
            assert source.read_bytes() == source_bytes
            records.append((label, expected, outputs, exercise))
    finally:
        editor.close()
    # Games must work without the author's project or settings directory.
    shutil.rmtree(author)
    shutil.rmtree(inputs)
    report = {'editor': str(binary), 'macExecutionArchitecture': platform.machine(), 'checks': [],
              'windowsExecution': 'not exercised; PE architecture and embedded format-5 data only'}
    for label, expected, outputs, exercise in records:
        bundle, executable, payload = relocate(outputs['macos-universal'], base / ('relocated ' + label) / '다른 위치')
        original = payload.read_bytes()
        assert json.loads(original) == expected and expected['version'] == 5
        assert all(level['scene']['version'] == 5 for level in expected['levels'])
        game = Studio(executable, base, arguments=['--player-pipe'])
        try:
            exercise(game, executable, base)
            assert payload.read_bytes() == original, f'{label}: gameplay changed packaged initial values'
        finally:
            game.close()
        assert payload.read_bytes() == original
        assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
        subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)], check=True, capture_output=True, text=True)
        report['checks'].append({'project': label, 'player': 'relocated macOS --player-pipe',
                                'codesign': 'verified before and after play', 'initialData': 'preserved',
                                'exports': {target: {'path': str(path), 'sha256': hashlib.sha256(path.read_bytes()).hexdigest()}
                                            for target, path in outputs.items()}})
        print(f'PASS {label}: export data, relocated player, behavior/restart and source preservation', flush=True)
    assert example.read_bytes() == example_bytes
    report['completedAt'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('binary', type=Path, help='final editor executable containing format-5 templates')
    parser.add_argument('--output-dir', type=Path, help='retain exported ZIP/EXE files and verification report here')
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run the relocated macOS player test on macOS; Windows payloads are inspected without executing them.')
    with tempfile.TemporaryDirectory(prefix='vibereal-behavior-export-') as temporary:
        base = Path(temporary)
        output = args.output_dir.resolve() if args.output_dir else base / 'exports'
        check(args.binary.resolve(strict=True), base, output)
    print('PASS v5 native exports: key/door, scoped level travel, 16-transition cycle guard, restart, relocation and signed initial-data preservation')
