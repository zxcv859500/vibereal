"""Check project13 admission against a newly built editor and real Mac template.

Only --desktop-pipe/--player-pipe execute. Private fixture packages deliberately
have no native helper and cannot initialize scratch storage. They are NOT
exported or released UI games, and this test does not validate UI/GPU playback.
Run: python3 tests/game_ui_package.py --editor PATH --template ZIP --output NEW_DIR
"""
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import zipfile

from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
UNAVAILABLE = '프로젝트 형식 13의 게임 UI 지원은 개발 중입니다.'


def digest(data):
    return hashlib.sha256(data).hexdigest()


def cases():
    project = json.loads((ROOT / 'internal/studio/testdata/game-ui-v1.json').read_text())
    with_actions = copy.deepcopy(project)
    with_actions['ui']['version'] = 2
    start = next(n for n in with_actions['ui']['screens'][0]['nodes'] if n['type'] == 'button')
    start['onClick'] = dict(kind='intent', intent='newGame')
    without_ui = copy.deepcopy(project)
    del without_ui['ui']
    return [('ui1', project), ('ui2-actions', with_actions), ('no-ui', without_ui)]


def run(editor, template, output):
    output.mkdir(parents=True, exist_ok=False)
    report = dict(result='RUNNING', scope='Real packaged editor/template admission over CPU pipes only',
                  editorPath=str(editor), templatePath=str(template), cases=[],
                  limitations=['No native helper, GPU, actual game UI playback or supported-device acceptance.',
                               'Private fixture packages test rejection; public project13 export remains blocked.'])
    peer = None
    try:
        report.update(editorSHA256=digest(editor.read_bytes()),
                      templateSHA256=digest(template.read_bytes()),
                      scriptSHA256=digest(Path(__file__).read_bytes()))
        blocked = output / 'not-a-scratch-directory'
        blocked.write_text('preserve')
        with zipfile.ZipFile(template) as archive:
            game = archive.read('Contents/MacOS/Game')
            if not game or 'Contents/MacOS/GameUI' not in archive.namelist():
                raise ValueError('Mac template must contain nonempty Game and a GameUI entry')
        report['playerTemplateSHA256'] = digest(game)
        author_dir = output / 'author'
        author_dir.mkdir()
        peer = Studio(editor, author_dir)
        peer.send('ready')
        peer.expect('state')
        for name, project in cases():
            project['name'] = 'UI package guard ' + name
            raw = json.dumps(project, ensure_ascii=False).encode('utf-8')
            author = output / (name + '.json')
            author.write_bytes(raw)
            peer.send('open', path=str(author))
            state = peer.expect('state', lambda p: p['projectName'] == project['name'])
            assert not state['playSupported'] and not state['nativeExportSupported']
            assert state['gameUI'] == project.get('ui')
            for target in ['macos-universal', 'windows-amd64', 'windows-arm64']:
                destination = output / (name + '-' + target + '.sentinel')
                destination.write_bytes(b'preserved existing game')
                peer.send('exportNative', target=target, path=str(destination))
                peer.expect('notice', lambda p: UNAVAILABLE in p['message'])
                assert destination.read_bytes() == b'preserved existing game'
                assert not list(output.glob('.vibereal-export-*'))
            peer.send('playGame')
            peer.expect('notice', lambda p: UNAVAILABLE in p['message'])
            package = output / name
            executable = package / 'Contents/MacOS/Game'
            executable.parent.mkdir(parents=True)
            executable.write_bytes(game)
            executable.chmod(0o755)
            resource = package / 'Contents/Resources/game.json'
            resource.parent.mkdir(parents=True)
            resource.write_bytes(raw)
            before = {str(p.relative_to(package)): digest(p.read_bytes())
                      for p in package.rglob('*') if p.is_file()}
            env = {k: v for k, v in os.environ.items()
                   if not k.endswith('_API_KEY') and not k.startswith('VIBEREAL_TEST_')
                   and k not in ['VIBEREAL_VAULT_CHECK', 'VIBEREAL_JOB_FIXTURE', 'VIBEREAL_AUTHORING_STATE_OUTPUT']}
            env.update(TMPDIR=str(blocked), TMP=str(blocked), TEMP=str(blocked))
            completed = subprocess.run([str(executable), '--player-pipe'], input=b'',
                                       capture_output=True, env=env, timeout=15)
            (output / (name + '.stdout')).write_bytes(completed.stdout)
            (output / (name + '.stderr')).write_bytes(completed.stderr)
            assert completed.returncode == 1 and not completed.stdout, completed.returncode
            assert UNAVAILABLE in completed.stderr.decode('utf-8'), completed.stderr.decode('utf-8')
            assert before == {str(p.relative_to(package)): digest(p.read_bytes())
                              for p in package.rglob('*') if p.is_file()}
            assert author.read_bytes() == raw and blocked.read_text() == 'preserve'
            report['cases'].append(dict(name=name, publicExportTargets=3, publicPlay='rejected',
                                       realPlayer='rejected before scratch/helper', packageInputs=before,
                                       stderrSHA256=digest(completed.stderr)))
        report['result'] = 'PASS_PROJECT13_ADMISSION_REAL_EDITOR_AND_TEMPLATE'
    except BaseException as error:
        report.update(result='FAIL', error=str(error))
        raise
    finally:
        try:
            if peer is not None:
                peer.close()
        except BaseException as error:
            report.update(result='FAIL', shutdownError=str(error))
            raise
        finally:
            (output / 'report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--editor', required=True, type=Path)
    parser.add_argument('--template', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    if sys.platform != 'darwin':
        parser.error('This real Mac template execution check requires macOS; it does not use Wine.')
    print(json.dumps(run(args.editor.resolve(strict=True), args.template.resolve(strict=True),
                         args.output.resolve()), ensure_ascii=False))
