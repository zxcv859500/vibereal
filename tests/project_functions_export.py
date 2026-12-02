"""Export format-8 shared-function games and run relocated macOS players.

python3 tests/project_functions_export.py PATH_TO_EDITOR [--output-dir PATH]
Requires current project-10/engine-3 templates embedded in the editor. The three
main exports retain the central library exactly; two additional Mac fixtures
check a central change reaching both levels and shared-call error recovery.
Windows PE/template/data inspection does not execute Windows. All authoring
stores and relocated apps are temporary; only named exports/report are retained.
"""
import argparse
import copy
import gzip
import hashlib
import io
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

from behavior_export import MACHINES, TARGETS, relocate, windows_payload
from behavior_pipe import open_project, save
from expressions_pipe import frame, tap
from native_pipe import Studio
from project_functions_pipe import EXAMPLE, assert_initial, play_example

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'tools'))
from verify_release import TEMPLATES, checksums, macho_sections, validate_capabilities


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def template_contract(binary, assets):
    """Refuse stale templates before exporting, and tie source assets to this host."""
    hashes = checksums(assets, {*TEMPLATES.values(), 'capabilities.json'})
    raw = (assets / 'capabilities.json').read_bytes()
    validate_capabilities(raw, hashes, project_version=10, mesh_version=2,
                          desktop_version=1, engine_version=3)
    host = binary.read_bytes()
    assert raw in host, 'editor does not embed the checked capabilities'
    templates = {}
    for target, filename in TEMPLATES.items():
        content = (assets / filename).read_bytes()
        assert content in host, f'editor does not embed checked {target} template'
        templates[target] = content
    with zipfile.ZipFile(io.BytesIO(templates['macos-universal'])) as archive:
        game = archive.read('Contents/MacOS/Game')
        ui = archive.read('Contents/MacOS/GameUI')
    return json.loads(raw), hashes, templates, macho_sections(game, 'template Game'), ui


def recovery_project(original):
    project = copy.deepcopy(original)
    project['name'] = '공용 함수 오류 복구'
    project['projectFunctions'].append(dict(
        id='overflow', name='깊이 검사', parameters=[], locals=[], returnType='void',
        actions=[dict(type='call', scope='project', function='overflow', arguments=[])]))
    logic = project['levels'][0]['scene']['logic']
    logic['rules'] = [logic['rules'][0], dict(
        id='runtime-error', name='공용 호출 깊이 오류', once=False,
        event=dict(type='interact', source='console'), conditions=[],
        actions=[dict(type='call', scope='project', function='overflow', arguments=[])])]
    return project


def expect_start(game):
    state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == 'west', timeout=30)
    assert state['player'] and 'settings' not in state and 'canUndo' not in state
    assert 'projectFunctions' not in state['scene'], 'library was flattened into a scene'
    return state


def check_recovery(game):
    for command in ('ready', 'playGame'):
        game.send(command); expect_start(game); assert_initial(frame(game))
        tap(game)
        failure = game.expect('state', lambda p: not p['playing'] and
                              'runtime-error' in p.get('message', ''), timeout=30)
        assert 'project:overflow' in failure['message'] and '깊이 8' in failure['message'], failure
        assert failure['player'] and failure['activeLevelId'] == 'west'
    game.send('playGame'); expect_start(game); assert_initial(frame(game))


def file_hashes(bundle):
    files = list(bundle.rglob('*'))
    assert not any(path.is_symlink() for path in files), 'unexpected bundle symlink'
    return {str(path.relative_to(bundle)): sha256(path) for path in files if path.is_file()}


def check(binary, base, output, assets=None):
    assets = assets or ROOT / 'internal/gamebundle/assets'
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'project-functions-export-report.json'
    report_path.unlink(missing_ok=True)
    original = EXAMPLE.read_bytes()
    host_hash = sha256(binary)
    contract, template_hashes, templates, mac_sections, mac_ui = template_contract(binary, assets)
    project = json.loads(original)
    # The chosen start level must win over the level currently open for editing.
    project['activeLevelId'] = 'east'
    revised = copy.deepcopy(project); revised['name'] = '공용 함수 중앙 변경'
    next(f for f in revised['projectFunctions'] if f['id'] == 'bump')['locals'][0]['initial'] = 10
    assert revised['levels'] == project['levels'], 'revision must change only the central library'
    fixtures = [('Shared-Workshop', project, tuple(TARGETS), 3),
                ('Shared-Revised', revised, ('macos-universal',), 10),
                ('Shared-Recovery', recovery_project(project), ('macos-universal',), None)]
    inputs = base / 'inputs'; inputs.mkdir()
    author = base / 'author'; author.mkdir()
    records = []
    editor = Studio(binary, author)
    try:
        editor.send('ready'); editor.expect('state'); editor.expect('mesh')
        for label, data, targets, initial in fixtures:
            source = inputs / (label + '.json')
            source.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
            source_bytes = source.read_bytes()
            open_project(editor, source, data['name'])
            authored = save(editor, inputs / (label + '-before.json'))
            assert authored['activeLevelId'] == 'east' and authored['startLevelId'] == 'west'
            assert authored['version'] == 8 and authored['projectFunctions'] == data['projectFunctions']
            assert authored['levels'] == data['levels'], 'save changed a level or duplicated central definitions'
            assert all(level['scene']['version'] == 8 and level['scene']['logic']['version'] == 4 and
                       'projectFunctions' not in level['scene'] for level in authored['levels'])
            expected = copy.deepcopy(authored); expected['activeLevelId'] = expected['startLevelId']
            outputs = {}
            for target in targets:
                destination = output / (label + '-' + target + TARGETS[target])
                destination.unlink(missing_ok=True)
                editor.send('exportNative', target=target, path=str(destination))
                notice = editor.expect('notice', lambda p: '내보냈습니다' in p.get('message', '') or
                                       '내보내기 실패' in p.get('message', ''), timeout=90)
                assert '내보냈습니다' in notice['message'], notice['message']
                assert destination.is_file(), destination
                if target in MACHINES:
                    assert windows_payload(destination, target) == expected, target
                    image = destination.read_bytes()
                    footer_size = 32 + 8 + len(b'VIBEREAL-GAME-v1!')
                    length = struct.unpack_from('<Q', image, len(image) - len(b'VIBEREAL-GAME-v1!') - 8)[0]
                    assert image[:-footer_size-length] == gzip.decompress(templates[target]), target + ': player template mismatch'
                outputs[target] = destination
            assert save(editor, inputs / (label + '-after.json')) == authored
            assert source.read_bytes() == source_bytes
            records.append((label, expected, outputs, initial))
    finally:
        editor.close()
    shutil.rmtree(inputs); shutil.rmtree(author)
    report = dict(editor=str(binary), editorSHA256=host_hash,
                  sourceProject=str(EXAMPLE), sourceSHA256=hashlib.sha256(original).hexdigest(),
                  capabilities=contract, templateDirectory=str(assets), templateHashes=template_hashes,
                  macExecutionArchitecture=platform.machine(), checks=[],
                  windowsExecution='not exercised; exact PE template, architecture, checksum and project-8 data only',
                  limitations=['--player-pipe does not exercise native GUI or GPU rendering',
                               'Universal structure inspection does not imply Intel Mac execution',
                               'local codesign verification is not notarization or publisher signing'])
    for label, expected, outputs, initial in records:
        bundle, executable, payload = relocate(outputs['macos-universal'], base / ('재배치 ' + label) / '옮긴 게임')
        assert macho_sections(executable.read_bytes(), label) == mac_sections, label + ': Mac player code/data mismatch'
        assert (bundle / 'Contents/MacOS/GameUI').read_bytes() == mac_ui, label + ': Mac GameUI mismatch'
        data = payload.read_bytes()
        assert json.loads(data) == expected
        before = file_hashes(bundle)
        game = Studio(executable, base, arguments=['--player-pipe'])
        try:
            if initial is None:
                check_recovery(game)
            else:
                game.send('ready'); expect_start(game)
                play_example(game, initial=initial, start=False)
            forbidden = base / (label + '-must-not-save.json')
            game.send('save', path=str(forbidden))
            game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
            assert not forbidden.exists()
        finally:
            game.close()
        assert payload.read_bytes() == data and file_hashes(bundle) == before, label + ': packaged data changed'
        assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
        subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)],
                       check=True, capture_output=True, text=True)
        report['checks'].append(dict(
            project=label, player='relocated macOS --player-pipe', initial=initial,
            scenario='shared recursion limit, stop and restart recovery' if initial is None else
                     'same-ID local/shared results, fresh locals, two actor doors, scoped travel, held E and restart',
            centralLibrary='exact and stored once; absent from individual scenes',
            readonly=True, initialDataSHA256=hashlib.sha256(data).hexdigest(),
            packagedFiles='unchanged', signature='strict before and after playback',
            exports={target: dict(path=str(path), sha256=sha256(path)) for target, path in outputs.items()}))
        print(f'PASS {label}: template/data identity, real shared-function player and unchanged signed files', flush=True)
    assert EXAMPLE.read_bytes() == original and sha256(binary) == host_hash
    assert checksums(assets, set(template_hashes)) == template_hashes
    report['completedAt'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--templates-dir', type=Path, default=ROOT / 'internal/gamebundle/assets')
    parser.add_argument('--output-dir', type=Path, help='retain Shared-Workshop three targets, two Mac fixtures and report')
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run on macOS; Windows execution is a separate check.')
    with tempfile.TemporaryDirectory(prefix='vibereal-project-functions-export-') as temporary:
        base = Path(temporary)
        output = args.output_dir.resolve() if args.output_dir else base / 'exports'
        check(args.binary.resolve(strict=True), base, output, args.templates_dir.resolve(strict=True))
    print('PASS format-8 exports, central functions, two-level travel, restart and signed initial-data preservation')
