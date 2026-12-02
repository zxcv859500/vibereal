"""Export format-6 games and exercise a relocated Mac player with real children.

python3 tests/expressions_export.py PATH_TO_EDITOR [--output-dir build/expression-exports]
Requires current player templates supporting format-6 data. Windows exports are checked
for PE architecture and embedded project data; this script does not run Windows.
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

from behavior_export import MACHINES, TARGETS, relocate, windows_payload
from behavior_pipe import open_project, save
from expressions_pipe import EXAMPLE, play_example
from native_pipe import Studio


def check(binary, base, output):
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'expressions-export-report.json'
    report_path.unlink(missing_ok=True)
    original = EXAMPLE.read_bytes()
    project = json.loads(original)
    # Export must honor the chosen start level rather than the current edit level.
    project['activeLevelId'] = 'report'
    inputs = base / 'inputs'; inputs.mkdir()
    source = inputs / 'expression.json'
    source.write_text(json.dumps(project, ensure_ascii=False), encoding='utf-8')
    source_bytes = source.read_bytes()
    author = base / 'author'; author.mkdir()
    editor = Studio(binary, author)
    outputs = {}
    try:
        editor.send('ready'); editor.expect('state'); editor.expect('mesh')
        open_project(editor, source, project['name'])
        authored = save(editor, inputs / 'before.json')
        expected = copy.deepcopy(authored)
        expected['activeLevelId'] = expected['startLevelId']
        assert expected['version'] == 6 and all(level['scene']['logic']['version'] == 2 for level in expected['levels'])
        for target, extension in TARGETS.items():
            path = output / ('Expression-Lab-' + target + extension)
            editor.send('exportNative', target=target, path=str(path))
            notice = editor.expect('notice', lambda p: '내보냈습니다' in p.get('message', '') or
                                   '내보내기 실패' in p.get('message', ''), timeout=90)
            assert '내보냈습니다' in notice['message'], notice['message']
            assert path.is_file(), path
            if target in MACHINES:
                assert windows_payload(path, target) == expected, target
            outputs[target] = path
        assert save(editor, inputs / 'after.json') == authored
        assert source.read_bytes() == source_bytes
    finally:
        editor.close()
    # The player has no access to the original project, autosave or settings.
    shutil.rmtree(inputs); shutil.rmtree(author)
    bundle, executable, payload = relocate(outputs['macos-universal'], base / 'relocated' / '옮긴 게임')
    initial_data = payload.read_bytes()
    assert json.loads(initial_data) == expected
    game = Studio(executable, base, arguments=['--player-pipe'])
    try:
        game.send('ready')
        state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'lab')
        assert state['player'] and 'settings' not in state and 'canUndo' not in state
        play_example(game, start=False)
        forbidden = base / 'forbidden-save.json'
        game.send('save', path=str(forbidden))
        game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
        assert not forbidden.exists()
    finally:
        game.close()
    assert payload.read_bytes() == initial_data
    assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
    subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)], check=True, capture_output=True, text=True)
    assert EXAMPLE.read_bytes() == original
    report = dict(editor=str(binary), editorSHA256=hashlib.sha256(binary.read_bytes()).hexdigest(),
                  sourceProject=str(EXAMPLE), sourceSHA256=hashlib.sha256(original).hexdigest(),
                  initialDataSHA256=hashlib.sha256(initial_data).hexdigest(),
                  macExecutionArchitecture=platform.machine(), windowsExecution='not exercised; PE and format-6 data only',
                  checks=['AST/signals preserved', 'three native targets', 'relocated Universal player',
                          'captured old/new and payload', 'scoped level travel', 'held-E suppression',
                          'restart', 'readonly player', 'initial data unchanged', 'strict local signature before/after'],
                  exports={target: dict(path=str(path), sha256=hashlib.sha256(path.read_bytes()).hexdigest())
                           for target, path in outputs.items()})
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--output-dir', type=Path)
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run the relocated Mac player check on macOS; Windows execution is separate.')
    with tempfile.TemporaryDirectory(prefix='vibereal-expressions-export-') as temporary:
        base = Path(temporary)
        output = args.output_dir.resolve() if args.output_dir else base / 'exports'
        check(args.binary.resolve(strict=True), base, output)
    print('PASS format-6 native exports, captured expression/event data, travel/restart, relocation and unchanged initial data')
