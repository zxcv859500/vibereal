"""Export format-7 games and exercise relocated Mac players with real engines.

python3 tests/functions_export.py PATH_TO_EDITOR [--output-dir build/function-exports]
Requires current player templates supporting format-7 data. Windows exports are inspected
for PE architecture, embedded project data and checksums; Windows is not executed.
Only temporary authoring stores and relocated apps are used. --output-dir retains
the named ZIP/EXE exports and a report for separate native UI/Windows checks.
"""
import argparse
import copy
import hashlib
import json
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile
import time

from behavior_export import MACHINES, TARGETS, relocate, windows_payload
from behavior_pipe import open_project, save
from expressions_pipe import frame, tap, variables
from functions_pipe import EXAMPLE, assert_initial, call, play_example
from native_pipe import Studio


def recovery_project(original):
    """A valid game that fails only when the player invokes its recursive function."""
    project = copy.deepcopy(original)
    project['name'] = 'Function Recovery'
    project['activeLevelId'] = project['startLevelId']
    logic = project['levels'][0]['scene']['logic']
    logic['rules'] = [
        dict(id='ready', name='정상 시작', event=dict(type='start'), conditions=[], once=False,
             actions=[dict(type='add', variable='level:visits', value=1),
                      dict(type='message', text='E를 누르면 호출 깊이 제한을 검사합니다.')]),
        dict(id='runtime-error', name='호출 깊이 오류', event=dict(type='interact', source='console'),
             conditions=[], once=False, actions=[call('sum', dict(n=8), result='game:score')]),
    ]
    return project


def check_recovery(game):
    """A stopped player can restart its intact initial game without authoring access."""
    for command in ('ready', 'playGame'):
        game.send(command)
        state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop', timeout=30)
        assert state['player'] and 'settings' not in state and 'canUndo' not in state
        assert_initial(frame(game))
        tap(game)
        stopped = game.expect('state', lambda p: not p['playing'] and 'runtime-error' in p.get('message', ''), timeout=30)
        assert '깊이 8' in stopped['message'] and 'sum' in stopped['message'], stopped['message']
        assert stopped['player'] and stopped['activeLevelId'] == 'workshop'
    # Leave the same process in a usable, freshly initialized session.
    game.send('playGame')
    game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop', timeout=30)
    assert_initial(frame(game))


def check(binary, base, output):
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'functions-export-report.json'
    report_path.unlink(missing_ok=True)
    original = EXAMPLE.read_bytes()
    project = json.loads(original)
    # The chosen game start must win over the level currently open in the editor.
    project['activeLevelId'] = 'report'
    fixtures = [('Function-Workshop', project, tuple(TARGETS), None),
                ('Function-Recovery', recovery_project(project), ('macos-universal',), check_recovery)]
    inputs = base / 'inputs'; inputs.mkdir()
    author = base / 'author'; author.mkdir()
    editor = Studio(binary, author)
    records = []
    try:
        editor.send('ready'); editor.expect('state'); editor.expect('mesh')
        for label, data, targets, exercise in fixtures:
            source = inputs / (label + '.json')
            source.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
            source_bytes = source.read_bytes()
            open_project(editor, source, data['name'])
            authored = save(editor, inputs / (label + '-before.json'))
            expected = copy.deepcopy(authored)
            expected['activeLevelId'] = expected['startLevelId']
            assert expected['version'] == 7
            assert all(level['scene']['version'] == 7 and level['scene']['logic']['version'] == 3 for level in expected['levels'])
            assert [level['scene']['logic'] for level in authored['levels']] == [level['scene']['logic'] for level in data['levels']]
            outputs = {}
            for target in targets:
                destination = output / (label + '-' + target + TARGETS[target])
                editor.send('exportNative', target=target, path=str(destination))
                notice = editor.expect('notice', lambda p: '내보냈습니다' in p.get('message', '') or
                                       '내보내기 실패' in p.get('message', ''), timeout=90)
                assert '내보냈습니다' in notice['message'], notice['message']
                assert destination.is_file(), destination
                if target in MACHINES:
                    assert windows_payload(destination, target) == expected, target
                outputs[target] = destination
            assert save(editor, inputs / (label + '-after.json')) == authored
            assert source.read_bytes() == source_bytes
            records.append((label, expected, outputs, exercise))
    finally:
        editor.close()
    # Running games have neither their source project nor the author's settings.
    shutil.rmtree(inputs); shutil.rmtree(author)
    report = dict(editor=str(binary), editorSHA256=hashlib.sha256(binary.read_bytes()).hexdigest(),
                  sourceProject=str(EXAMPLE), sourceSHA256=hashlib.sha256(original).hexdigest(),
                  macExecutionArchitecture=platform.machine(), checks=[],
                  windowsExecution='not exercised; PE architecture, project checksum and format-7 data only',
                  limitations=['native GUI/GPU not exercised by --player-pipe',
                               'Intel Mac execution not implied by Universal binary inspection',
                               'local codesign verification is not Apple notarization or a Windows publisher signature'])
    for label, expected, outputs, exercise in records:
        bundle, executable, payload = relocate(outputs['macos-universal'], base / ('relocated ' + label) / '옮긴 게임')
        initial = payload.read_bytes()
        assert json.loads(initial) == expected
        # Hash every packaged file so runtime writes cannot hide outside game.json.
        before = {str(path.relative_to(bundle)): hashlib.sha256(path.read_bytes()).hexdigest()
                  for path in bundle.rglob('*') if path.is_file()}
        game = Studio(executable, base, arguments=['--player-pipe'])
        try:
            if exercise:
                exercise(game)
            else:
                game.send('ready')
                state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'workshop', timeout=30)
                assert state['player'] and 'settings' not in state and 'canUndo' not in state
                play_example(game, start=False)
            forbidden = base / (label + '-forbidden-save.json')
            game.send('save', path=str(forbidden))
            game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
            assert not forbidden.exists()
        finally:
            game.close()
        assert payload.read_bytes() == initial
        after = {str(path.relative_to(bundle)): hashlib.sha256(path.read_bytes()).hexdigest()
                 for path in bundle.rglob('*') if path.is_file()}
        assert after == before, label + ': packaged files changed during playback'
        assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
        subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)], check=True, capture_output=True, text=True)
        report['checks'].append(dict(project=label, player='relocated macOS --player-pipe',
                                    scenario='recursive limit failure, restart and reproducible recovery' if exercise else
                                             'actor function reuse, locals/returns, dynamic transforms, scoped travel, held E and restart',
                                    readonly=True, initialData='preserved',
                                    initialDataSHA256=hashlib.sha256(initial).hexdigest(), packagedFiles='unchanged',
                                    signature='strict local verification before/after playback',
                                    exports={target: dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())
                                             for target, path in outputs.items()}))
        print(f'PASS {label}: export data, relocated player, function behavior and unchanged initial data', flush=True)
    assert EXAMPLE.read_bytes() == original
    report['completedAt'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--output-dir', type=Path, help='retain Function-Workshop ZIP/EXE, Function-Recovery ZIP and the report')
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run the relocated Mac player check on macOS; Windows execution is separate.')
    with tempfile.TemporaryDirectory(prefix='vibereal-functions-export-') as temporary:
        base = Path(temporary)
        output = args.output_dir.resolve() if args.output_dir else base / 'exports'
        check(args.binary.resolve(strict=True), base, output)
    print('PASS format-7 native exports, functions/dynamic actions, travel/restart, VM error recovery and signed initial-data preservation')
