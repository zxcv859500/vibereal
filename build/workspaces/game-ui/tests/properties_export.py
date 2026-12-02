"""Export property-query games and run relocated macOS players and engine children.

python3 tests/properties_export.py PATH_TO_QA_HOST --templates-dir QA_TEMPLATE_DIR
Property-Lab is exported to all three targets; shared-only and error-recovery
fixtures also run on macOS. Templates and host must match exactly. Every authored
store and relocated bundle is temporary; --output-dir retains exports and report.
Windows PE/architecture/data checks do not execute Windows or a native GPU UI.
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
from expressions_pipe import frame, operation, tap, variables
from native_pipe import Studio, engine_pids
from project_functions_export import file_hashes, sha256
from properties_pipe import EXAMPLE, actor, assert_initial, parameter, play_example, prop

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'tools'))
from verify_release import TEMPLATES, checksums, macho_sections, validate_capabilities


def template_contract(binary, assets):
    """Bind this format-9 regression to current format-10 templates; no official writes."""
    hashes = checksums(assets, {*TEMPLATES.values(), 'capabilities.json'})
    raw = (assets / 'capabilities.json').read_bytes()
    validate_capabilities(raw, hashes, project_version=10, mesh_version=2,
                          desktop_version=1, engine_version=3)
    host = binary.read_bytes()
    assert raw in host, 'host does not embed the checked capabilities'
    templates = {}
    for target, filename in TEMPLATES.items():
        content = (assets / filename).read_bytes()
        assert content in host, f'host does not embed checked {target} template'
        templates[target] = content
    with zipfile.ZipFile(io.BytesIO(templates['macos-universal'])) as archive:
        game = archive.read('Contents/MacOS/Game')
        ui = archive.read('Contents/MacOS/GameUI')
    macho_sections(ui, 'template GameUI')
    return json.loads(raw), hashes, templates, macho_sections(game, 'template Game'), ui


def shared_only_project(original):
    project = copy.deepcopy(original)
    project['name'] = '공용 속성만 사용하는 게임'
    project['activeLevelId'] = project['startLevelId'] = 'report'
    project['levels'] = [project['levels'][1]]
    logic = project['levels'][0]['scene']['logic']
    logic['rules'] = logic['rules'][:1]
    for id, property_id, requirement in [('bodyMass', 'physics.mass', 'body'),
                                          ('authoredMass', 'collider.mass', 'collider')]:
        project['projectFunctions'].append(dict(
            id=id, name=id, parameters=[dict(id='who', name='대상', type='actor', requires=[requirement])],
            locals=[], returnType='number', actions=[dict(type='return', value=prop(property_id, parameter('who')))]))
        logic['variables'].append(dict(id=id, name=id, type='number', initial=-1, scope='level'))
        logic['rules'][0]['actions'].append(dict(
            type='call', scope='project', function=id,
            arguments=[dict(parameter='who', value=actor('door'))], result='level:' + id))
    assert project['levels'][0]['scene']['version'] == 8 and logic['version'] == 4
    return project


def recovery_project(original):
    project = copy.deepcopy(original)
    project['name'] = '속성 조회 오류와 재시작'
    project['projectFunctions'].append(dict(
        id='fault', name='정적 본체 속력 나누기',
        parameters=[dict(id='who', name='대상', type='actor', requires=['body'])],
        locals=[], returnType='number', actions=[dict(type='return', value=operation(
            'divide', 1, prop('physics.speed', parameter('who'))))]))
    logic = project['levels'][0]['scene']['logic']
    logic['rules'][-1] = dict(
        id='runtime-error', name='속성 오류', once=False,
        event=dict(type='interact', source='console'), conditions=[], actions=[dict(
            type='call', scope='project', function='fault',
            arguments=[dict(parameter='who', value=actor('door'))], result='level:afterX')])
    return project


def expect_start(game, level):
    state = game.expect('state', lambda p: p['playing'] and p['activeLevelId'] == level, timeout=30)
    assert state['player'] and 'settings' not in state and 'canUndo' not in state
    assert 'projectFunctions' not in state['scene'], 'central library was copied into a scene'
    return state


def shared_frame(game):
    result = frame(game, lambda f: variables(f).get('level:doorX') == 9)
    data = variables(result)
    assert data['level:doorSpeed'] == 0 and data['game:trips'] == 0, data
    assert data['level:bodyMass'] == 0 and data['level:authoredMass'] == 2, data
    assert next(p for p in result['poses'] if p['id'] == 'door')['matrix'][12:15] == [9, 0, 0]
    return result


def check_recovery(game):
    for command in ('ready', 'playGame'):
        game.send(command); expect_start(game, 'lab'); assert_initial(frame(game))
        tap(game)
        failure = game.expect('state', lambda p: not p['playing'] and
                              'runtime-error' in p.get('message', ''), timeout=30)
        assert 'project:fault' in failure['message'] and '0으로' in failure['message'], failure
        assert failure['player'] and failure['activeLevelId'] == 'lab'
    game.send('playGame'); expect_start(game, 'lab'); assert_initial(frame(game))


def readonly(game, expected, base, label):
    destination = base / (label + '-must-not-write.json')
    start = next(level for level in expected['levels'] if level['id'] == expected['startLevelId'])
    requests = [
        ('save', dict(path=str(destination))),
        ('open', dict(path=str(destination))),
        ('logicSet', dict(logic=dict(version=1, variables=[], rules=[]), projectFunctions=[],
                          levelId=start['id'], baseProjectRevision='forbidden')),
        ('undo', {}), ('redo', {}),
        ('exportNative', dict(target='macos-universal', path=str(destination))),
        ('settings', dict(backend='auto'))]
    for command, data in requests:
        game.send(command, **data)
        game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
        assert not destination.exists(), command + ': player persisted authoring data'
    # Rejected edits must not affect the in-memory project either.
    game.send('playGame'); state = expect_start(game, start['id'])
    assert state['scene']['logic'] == start['scene']['logic']
    if start['id'] == 'lab':
        assert_initial(frame(game))
    else:
        shared_frame(game)
    return [command for command, _ in requests]


def check(binary, assets, base, output):
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'properties-export-report.json'
    report_path.unlink(missing_ok=True)
    original = EXAMPLE.read_bytes(); host_hash = sha256(binary)
    contract, template_hashes, templates, mac_sections, mac_ui = template_contract(binary, assets)
    project = json.loads(original)
    project['activeLevelId'] = 'report'  # Export must use the chosen start, not the edit level.
    fixtures = [('Property-Lab', project, tuple(TARGETS), 'travel'),
                ('Property-Shared', shared_only_project(project), ('macos-universal',), 'shared'),
                ('Property-Recovery', recovery_project(project), ('macos-universal',), 'recovery')]
    inputs = base / 'inputs'; inputs.mkdir()
    author = base / 'author'; author.mkdir()
    sources = {}; records = []
    editor = Studio(binary, author)
    try:
        editor.send('ready'); editor.expect('state'); editor.expect('mesh')
        for label, data, targets, scenario in fixtures:
            source = inputs / (label + '.json')
            source.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
            sources[source] = source.read_bytes()
            current = open_project(editor, source, data['name'])
            authored = save(editor, inputs / (label + '-before.json'))
            assert authored['version'] == 9 and authored['projectFunctions'] == data['projectFunctions']
            assert authored['levels'] == data['levels']
            assert authored['activeLevelId'] == data['activeLevelId'] and authored['startLevelId'] == data['startLevelId']
            assert all('projectFunctions' not in level['scene'] for level in authored['levels'])
            assert [(level['scene']['version'], level['scene']['logic']['version']) for level in authored['levels']] == (
                [(8, 4)] if scenario == 'shared' else [(9, 5), (8, 4)])
            expected = copy.deepcopy(authored); expected['activeLevelId'] = expected['startLevelId']
            revision = current['projectRevision']; outputs = {}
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
                    image = destination.read_bytes(); magic = b'VIBEREAL-GAME-v1!'
                    length = struct.unpack_from('<Q', image, len(image) - len(magic) - 8)[0]
                    assert image[:-(32 + 8 + len(magic)) - length] == gzip.decompress(templates[target]), target + ': player mismatch'
                outputs[target] = destination
            assert save(editor, inputs / (label + '-after.json')) == authored
            editor.send('ready'); assert editor.expect('state')['projectRevision'] == revision
            assert source.read_bytes() == sources[source]
            records.append((label, expected, outputs, scenario))
    finally:
        editor.close()
    assert all(path.read_bytes() == data for path, data in sources.items())
    # A relocated player must work without the editor store or source fixture.
    shutil.rmtree(inputs); shutil.rmtree(author)
    report = dict(editor=str(binary), editorSHA256=host_hash, templateDirectory=str(assets),
                  sourceProject=str(EXAMPLE), sourceSHA256=hashlib.sha256(original).hexdigest(),
                  capabilities=contract, templateHashes=template_hashes,
                  macExecutionArchitecture=platform.machine(), checks=[],
                  windowsExecution='not exercised; exact PE template, architecture, checksum and project-9 data only',
                  limitations=['--player-pipe does not exercise native GUI or GPU rendering',
                               'Universal structure inspection does not imply Intel Mac execution',
                               'local codesign verification is not notarization or publisher signing'])
    for label, expected, outputs, scenario in records:
        bundle, executable, payload = relocate(outputs['macos-universal'], base / ('재배치 ' + label) / '옮긴 게임')
        assert macho_sections(executable.read_bytes(), label) == mac_sections, label + ': player sections differ'
        assert (bundle / 'Contents/MacOS/GameUI').read_bytes() == mac_ui, label + ': GameUI mismatch'
        data = payload.read_bytes(); assert json.loads(data) == expected
        before = file_hashes(bundle)
        game = Studio(executable, base, arguments=['--player-pipe'])
        try:
            if scenario == 'recovery':
                check_recovery(game)
            elif scenario == 'shared':
                for command in ('ready', 'playGame'):
                    game.send(command); state = expect_start(game, 'report')
                    assert state['scene']['version'] == 8 and state['scene']['logic']['version'] == 4
                    shared_frame(game)
            else:
                game.send('ready'); expect_start(game, 'lab'); play_example(game, start=False)
            assert len(engine_pids(game.process.pid, executable)) == 1, 'player must own one isolated engine child'
            forbidden = readonly(game, expected, base, label)
        finally:
            game.close()
        assert payload.read_bytes() == data and file_hashes(bundle) == before, label + ': packaged file changed'
        assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
        subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)],
                       check=True, capture_output=True, text=True)
        report['checks'].append(dict(
            project=label, player='relocated macOS --player-pipe and isolated engine child', scenario=scenario,
            centralLibrary='exact and stored once; caller scene8/logic4 preserved',
            authoringCommandsRejected=forbidden, initialDataSHA256=hashlib.sha256(data).hexdigest(),
            packagedFiles='all hashes unchanged',
            signature='strict before and after playback',
            exports={target: dict(path=str(path), sha256=sha256(path)) for target, path in outputs.items()}))
        print(f'PASS {label}: exact templates/data, live properties and unchanged signed bundle', flush=True)
    assert EXAMPLE.read_bytes() == original and sha256(binary) == host_hash
    assert checksums(assets, set(template_hashes)) == template_hashes
    report['completedAt'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('binary', type=Path)
    parser.add_argument('--templates-dir', type=Path, default=ROOT / 'internal/gamebundle/assets')
    parser.add_argument('--output-dir', type=Path, help='retain three Property-Lab targets, two Mac fixtures and report')
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('Run on macOS; Windows execution is a separate check.')
    with tempfile.TemporaryDirectory(prefix='vibereal-properties-export-') as temporary:
        base = Path(temporary)
        output = args.output_dir.resolve() if args.output_dir else base / 'exports'
        check(args.binary.resolve(strict=True), args.templates_dir.resolve(strict=True), base, output)
    print('PASS format-9 property exports, current physics/transforms, shared caller8, travel/restart and readonly signed files')
