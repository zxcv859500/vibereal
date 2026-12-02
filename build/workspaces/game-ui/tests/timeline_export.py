"""Export format-10 timelines with matching templates and run relocated Mac games.

The gate rejects project-9 templates before export. Source authoring stores and
relocated apps are temporary. --output-dir retains five exports and the report.
Windows checks inspect PE/template/payload bytes only; native GPU/UI and physical
Windows/Intel Mac/ARM64 Windows execution require separate acceptance checks.
"""
import argparse
import copy
import gzip
import hashlib
import io
import json
import platform
import shutil
import struct
import subprocess
import sys
import tempfile
import time
import zipfile
from pathlib import Path

from behavior_export import MACHINES, TARGETS, relocate, windows_payload
from behavior_pipe import open_project, save
from expressions_pipe import frame, operation, tap, variables
from native_pipe import Studio, engine_pids
from timeline_pipe import EXAMPLE, angle, digest, play_example, snapshot_shape

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'tools'))
from verify_release import TEMPLATES, checksums, macho_sections, validate_capabilities


def template_contract(binary, assets):
    hashes = checksums(assets, {*TEMPLATES.values(), 'capabilities.json'})
    raw = (assets / 'capabilities.json').read_bytes()
    validate_capabilities(raw, hashes, project_version=10, mesh_version=2,
                          desktop_version=1, engine_version=3)
    host = binary.read_bytes()
    assert raw in host, 'host does not embed the checked capabilities'
    templates = {}
    for target, filename in TEMPLATES.items():
        data = (assets / filename).read_bytes()
        assert data in host, f'host does not embed checked {target} template'
        templates[target] = data
    with zipfile.ZipFile(io.BytesIO(templates['macos-universal'])) as archive:
        game = archive.read('Contents/MacOS/Game'); ui = archive.read('Contents/MacOS/GameUI')
    macho_sections(ui, 'template GameUI')
    return json.loads(raw), hashes, templates, macho_sections(game, 'template Game'), ui


def shared_only_project(original):
    result = copy.deepcopy(original); result['name'] = '공용 시간 함수 게임'
    result['activeLevelId'] = result['startLevelId'] = 'report'
    result['levels'] = [result['levels'][1]]
    result['levels'][0]['scene']['logic']['rules'] = result['levels'][0]['scene']['logic']['rules'][:1]
    result['projectFunctions'] = [result['projectFunctions'][1]]
    return result


def recovery_project(original):
    result = copy.deepcopy(original); result['name'] = '대기 오류와 재시작'
    result['levels'][0]['scene']['logic']['rules'][-1] = dict(
        id='delayed-error', name='대기 후 기간 오류', once=False,
        event=dict(type='interact', source='console'), conditions=[], actions=[
            dict(type='wait', seconds=.05), dict(type='wait', seconds=operation('add', 600, 1))])
    return result


def expect_start(game, level):
    state = game.expect('state', lambda s: s['playing'] and s['activeLevelId'] == level, timeout=30)
    assert state['player'] and 'settings' not in state and 'canUndo' not in state
    assert 'projectFunctions' not in state['scene']
    return state


def initial_frame(game, level):
    if level == 'report':
        f = frame(game, lambda f: variables(f).get('level:doorX') == 9)
        assert variables(f)['game:trips'] == 0 and angle(f) == 0
        assert next(p for p in f['poses'] if p['id'] == 'door')['matrix'][12:15] == [9, 0, 0]
    else:
        f = frame(game, lambda f: variables(f).get('level:typedResult') == 7)
        assert variables(f)['level:completed'] == variables(f)['game:trips'] == 0
        assert variables(f)['level:phase'] == 'ready' and angle(f) == 0
    snapshot_shape(f)
    return f


def check_recovery(game):
    for command in ('ready', 'playGame'):
        game.send(command); expect_start(game, 'lab'); initial_frame(game, 'lab')
        tap(game)
        failed = game.expect('state', lambda s: not s['playing'] and 'delayed-error' in s.get('message', ''), timeout=30)
        assert '기간' in failed['message'] and failed['player'] and failed['activeLevelId'] == 'lab'
    game.send('playGame'); expect_start(game, 'lab'); initial_frame(game, 'lab')


def readonly(game, expected, base, label):
    dest = base / (label + '-must-not-write.json')
    level = next(l for l in expected['levels'] if l['id'] == expected['startLevelId'])
    requests = [('save', dict(path=str(dest))), ('open', dict(path=str(dest))),
                ('logicSet', dict(logic=dict(version=1, variables=[], rules=[]), projectFunctions=[],
                                  levelId=level['id'], baseProjectRevision='forbidden')),
                ('undo', {}), ('redo', {}),
                ('exportNative', dict(target='macos-universal', path=str(dest))), ('settings', dict(backend='auto'))]
    for command, data in requests:
        game.send(command, **data)
        game.expect('notice', lambda p: '사용할 수 없는' in p.get('message', ''))
        assert not dest.exists(), command
    game.send('playGame'); current = expect_start(game, level['id'])
    assert current['scene']['logic'] == level['scene']['logic']
    initial_frame(game, level['id'])
    return [command for command, _ in requests]


def files(bundle):
    paths = list(bundle.rglob('*'))
    assert not any(p.is_symlink() for p in paths)
    return {str(p.relative_to(bundle)): dict(sha256=digest(p), mode=p.stat().st_mode & 0o777)
            for p in paths if p.is_file()}


def check(binary, assets, base, output):
    output.mkdir(parents=True, exist_ok=True)
    report_path = output / 'timeline-export-report.json'; report_path.unlink(missing_ok=True)
    original = EXAMPLE.read_bytes(); host_hash = digest(binary)
    contract, template_hashes, templates, mac_sections, mac_ui = template_contract(binary, assets)
    project = json.loads(original); project['activeLevelId'] = 'report'
    fixtures = [('Timeline-Lab', project, tuple(TARGETS), 'travel'),
                ('Timeline-Shared', shared_only_project(project), ('macos-universal',), 'shared'),
                ('Timeline-Recovery', recovery_project(project), ('macos-universal',), 'recovery')]
    inputs = base / 'inputs'; inputs.mkdir(); author = base / 'author'; author.mkdir()
    sources = {}; records = []; source_hashes = {}
    editor = Studio(binary, author)
    try:
        editor.send('ready'); editor.expect('state'); editor.expect('mesh')
        for label, data, targets, scenario in fixtures:
            source = inputs / (label + '.json'); source.write_text(json.dumps(data, ensure_ascii=False), encoding='utf-8')
            sources[source] = source.read_bytes(); source_hashes[label] = digest(source)
            current = open_project(editor, source, data['name']); authored = save(editor, inputs / (label + '-before.json'))
            assert authored['version'] == 10 and authored['projectFunctions'] == data['projectFunctions']
            assert authored['levels'] == data['levels'] and authored['activeLevelId'] == data['activeLevelId']
            assert authored['startLevelId'] == data['startLevelId']
            assert all('projectFunctions' not in l['scene'] for l in authored['levels'])
            assert [(l['scene']['version'], l['scene']['logic']['version']) for l in authored['levels']] == (
                [(8, 4)] if scenario == 'shared' else [(10, 6), (8, 4)])
            expected = copy.deepcopy(authored); expected['activeLevelId'] = expected['startLevelId']
            revision = current['projectRevision']; outputs = {}
            for target in targets:
                dest = output / (label + '-' + target + TARGETS[target]); dest.unlink(missing_ok=True)
                editor.send('exportNative', target=target, path=str(dest))
                notice = editor.expect('notice', lambda p: '내보냈습니다' in p.get('message', '') or '내보내기 실패' in p.get('message', ''), timeout=90)
                assert '내보냈습니다' in notice['message'] and dest.is_file(), notice
                if target in MACHINES:
                    assert windows_payload(dest, target) == expected
                    image = dest.read_bytes(); magic = b'VIBEREAL-GAME-v1!'
                    length = struct.unpack_from('<Q', image, len(image) - len(magic) - 8)[0]
                    assert image[:-(32 + 8 + len(magic)) - length] == gzip.decompress(templates[target])
                outputs[target] = dest
            assert save(editor, inputs / (label + '-after.json')) == authored
            editor.send('ready'); assert editor.expect('state')['projectRevision'] == revision
            assert source.read_bytes() == sources[source]
            records.append((label, expected, outputs, scenario))
    finally:
        editor.close()
    assert all(path.read_bytes() == data for path, data in sources.items())
    shutil.rmtree(inputs); shutil.rmtree(author)
    report = dict(editor=str(binary), editorSHA256=host_hash, templateDirectory=str(assets),
                  sourceProject=str(EXAMPLE), sourceSHA256=hashlib.sha256(original).hexdigest(),
                  fixtureHashes=source_hashes, capabilities=contract, templateHashes=template_hashes,
                  macExecutionArchitecture=platform.machine(), checks=[],
                  windowsExecution='not exercised; exact PE template, architecture, checksum and project10 payload only',
                  limitations=['--player-pipe does not exercise native GUI/GPU',
                               'Universal inspection does not imply Intel Mac execution',
                               'local codesign verification is not notarization or publisher signing'])
    for label, expected, outputs, scenario in records:
        bundle, executable, payload = relocate(outputs['macos-universal'], base / ('재배치 ' + label) / '옮긴 게임')
        assert macho_sections(executable.read_bytes(), label) == mac_sections
        assert (bundle / 'Contents/MacOS/GameUI').read_bytes() == mac_ui
        data = payload.read_bytes(); assert json.loads(data) == expected
        before = files(bundle); game = Studio(executable, base, arguments=['--player-pipe'])
        try:
            if scenario == 'recovery':
                check_recovery(game)
            elif scenario == 'shared':
                for command in ('ready', 'playGame'):
                    game.send(command); current = expect_start(game, 'report')
                    assert current['scene']['version'] == 8 and current['scene']['logic']['version'] == 4
                    initial_frame(game, 'report')
            else:
                game.send('ready'); expect_start(game, 'lab'); play_example(game, start=False)
            assert len(engine_pids(game.process.pid, executable)) == 1
            forbidden = readonly(game, expected, base, label)
        finally:
            game.close()
        assert payload.read_bytes() == data and files(bundle) == before
        assert not list(bundle.rglob('settings.json')) and not list(bundle.rglob('project.json'))
        subprocess.run(['codesign', '--verify', '--deep', '--strict', str(bundle)], check=True, capture_output=True, text=True)
        report['checks'].append(dict(project=label, scenario=scenario,
            player='relocated Mac --player-pipe and one actual isolated engine child',
            authoringCommandsRejected=forbidden, initialDataSHA256=hashlib.sha256(data).hexdigest(),
            centralLibrary='exact once; shared caller8/4 preserved', packagedFiles='all bytes and modes unchanged',
            signature='strict before and after playback',
            exports={target: dict(path=str(path), sha256=digest(path)) for target, path in outputs.items()}))
        print('PASS ' + label + ': exact templates/data, timeline playback and unchanged signed bundle', flush=True)
    assert EXAMPLE.read_bytes() == original and digest(binary) == host_hash
    assert checksums(assets, set(template_hashes)) == template_hashes
    report['result'] = 'PASS'; report['completedAt'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__); p.add_argument('binary', type=Path)
    p.add_argument('--templates-dir', type=Path, default=ROOT / 'internal/gamebundle/assets')
    p.add_argument('--output-dir', type=Path)
    a = p.parse_args()
    if sys.platform != 'darwin':
        p.error('Run on macOS; Windows execution is a separate check.')
    with tempfile.TemporaryDirectory(prefix='vibereal-timeline-export-') as tmp:
        base = Path(tmp); output = a.output_dir.resolve() if a.output_dir else base / 'exports'
        check(a.binary.resolve(strict=True), a.templates_dir.resolve(strict=True), base, output)
    print('PASS timeline exports: three targets, relocated playback/recovery and readonly signed files')
