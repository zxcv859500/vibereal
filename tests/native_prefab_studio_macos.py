"""Actual AppKit prefab controls, host, GPU and engine integration; private artifacts only.

python3 tests/native_prefab_studio_macos.py build/qa-prefab-host-v2
Use --compile-only in a build sandbox, then --no-build in a GUI-capable session.
"""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import time

from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'build/qa-prefab-macos'
BUILD = OUT / 'studio-integration-build'
BINARY = BUILD / 'prefab-studio-test'
MANIFEST = BUILD / 'build-inputs.json'
REPORT = OUT / 'actual-host-report.json'


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def sources():
    files = [p for p in sorted((ROOT / 'native/desktop/macos').glob('*'))
             if p.is_file() and p.suffix in ('.m', '.mm', '.h')]
    files += [ROOT / 'tests/native_prefab_studio_macos.m', ROOT / 'tests/native_prefab_studio_macos.py']
    return {str(p.relative_to(ROOT)): sha(p) for p in files}


def write_report(report):
    REPORT.write_text(json.dumps(report, ensure_ascii=False, indent=2))


def compile_test():
    BUILD.mkdir(parents=True, exist_ok=True)
    inputs = sources()
    sdk = Path(subprocess.check_output(['xcrun', '--sdk', 'macosx', '--show-sdk-path'], text=True).strip())
    source = ROOT / 'native/desktop/macos'
    files = sorted([*source.glob('*.m'), *source.glob('*.mm')])
    files = [file for file in files if file.name != 'main.m'] + [ROOT / 'tests/native_prefab_studio_macos.m']
    objects = []
    for file in files:
        obj = BUILD / (file.name + '.o')
        command = ['xcrun', 'clang', '-isysroot', str(sdk), '-fobjc-arc', '-O1',
                   '-mmacosx-version-min=12.0', '-Wno-deprecated-declarations']
        if file.suffix == '.mm':
            command += ['-std=c++17', '-isystem', str(sdk / 'usr/include/c++/v1')]
        subprocess.run(command + ['-c', str(file), '-o', str(obj)], check=True)
        objects.append(str(obj))
    subprocess.run(['xcrun', 'clang++', '-isysroot', str(sdk), *objects,
                    '-framework', 'AppKit', '-framework', 'QuartzCore', '-framework', 'MetalKit',
                    '-framework', 'Metal', '-framework', 'OpenGL',
                    '-Xlinker', '-sectcreate', '-Xlinker', '__TEXT', '-Xlinker', '__vractors',
                    '-Xlinker', str(ROOT / 'native/desktop/assets/actor-previews.bmp'),
                    '-o', str(BINARY)], check=True)
    assert sources() == inputs, 'Build input changed during compilation; rebuild the harness'
    MANIFEST.write_text(json.dumps({'sources': inputs, 'helperSha256': sha(BINARY)}, indent=2))


def run(host_path, fixture, backends, report):
    built = json.loads(MANIFEST.read_text())
    assert sources() == built['sources'], 'Sources differ from the private helper; rebuild without --no-build'
    assert sha(BINARY) == built['helperSha256'], 'Private helper differs from build manifest'
    report.update(host=str(host_path), hostSha256=sha(host_path), fixture=str(fixture),
                  fixtureSha256=sha(fixture), helperSha256=sha(BINARY), sources=built['sources'])
    write_report(report)
    checks = []
    for backend in backends:
        report['activeBackend'] = backend
        write_report(report)
        directory = OUT / ('actual-host-' + backend)
        # Only this harness's fixed QA directory is replaced; never user projects.
        if directory.exists():
            shutil.rmtree(directory)
        directory.mkdir()
        source = json.loads(fixture.read_text())
        # Add a same-type alternative only in this private QA input. The shared
        # cross-platform fixture remains unchanged.
        for level in source['levels']:
            level['scene']['logic']['variables'].append(dict(id='spareKey', name='예비 열쇠',
                scope='game', type='boolean', initial=False))
        (directory / 'project.json').write_text(json.dumps({'game': source, 'revision': 'prefab-macos-fixture'}, ensure_ascii=False))
        report.setdefault('effectiveInputs', {})[backend] = sha(directory / 'project.json')
        write_report(report)
        (directory / 'graphics.json').write_text(json.dumps({'backend': backend}))
        log_path = OUT / f'studio-{backend}.log'
        with log_path.open('w') as log:
            host = subprocess.Popen([str(host_path), '--desktop-pipe', '--data-dir', str(directory)],
                                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=log)
            ui = subprocess.Popen([str(BINARY), backend, str(directory), str(OUT)],
                                  stdin=host.stdout, stdout=host.stdin, stderr=log)
            host.stdout.close()
            host.stdin.close()
            try:
                ui_code = ui.wait(timeout=110)
                host_code = host.wait(timeout=8)
            finally:
                for process in (ui, host):
                    if process.poll() is None:
                        process.kill()
                        process.wait()
        log = log_path.read_text()
        print(log, flush=True)
        assert ui_code == host_code == 0, (backend, ui_code, host_code)
        assert 'PASS Studio prefab' in log
        assert f'GPU requested={backend} actual={backend}' in log
        saved_bytes = (directory / 'project.json').read_bytes()
        saved = json.loads(saved_bytes)['game']
        assert saved['version'] == 11 and len(saved['prefabs']) == len(saved['prefabInstances']) == 1
        authored = OUT / f'authored-{backend}.json'
        authored.write_text(json.dumps(saved, ensure_ascii=False, indent=2))
        studio = Studio(host_path, directory)
        try:
            studio.send('ready')
            state = studio.expect('state')
            assert state['prefabs'] == saved['prefabs']
            assert state['prefabInstances'] == saved['prefabInstances']
            studio.send('levelSelect', levelId='a')
            state = studio.expect('state', lambda p: p['editLevelId'] == 'a')
            assert state['prefabOwners']['objects']['door']['instanceId'] == saved['prefabInstances'][0]['id']
            assert next(o for o in state['scene']['objects'] if o['id'] == 'door')['color'] == '#336699'
        finally:
            studio.close()
        checks.append({'backend': backend, 'result': 'PASS', 'authoredSha256': sha(authored),
                       'logSha256': sha(log_path), 'actualGraphicsAPI': backend,
                       'graphicsEvidence': f'GPU requested={backend} actual={backend}; live VRViewport probe confirmed scene pixels',
                       'restart': 'source, instance, ownership, inherited color restored'})
        report['runs'] = checks
        write_report(report)
    assert sources() == built['sources'], 'Source changed during execution; result does not match final sources'
    report.update(status='PASS', scope=['actual Studio AppKit controls', 'all eight prefab commands', 'five natural console prompts',
                        'stale and mismatched level prompts', 'two-level shared source propagation',
                        'capture preserves hierarchy and interleaved rule IDs/order', 'no-op binding receipt',
                        'actual external variable rebinding commit and undo before no-op bind',
                        'host rejected delete retains same draft and retries', 'autosave version11 and restart',
                        'whole-project undo/redo', 'real engine KeyE wait/tween/private signal/shared function/portal',
                        'runtime does not mutate authored autosave'],
                  runs=checks, unverified=['Intel macOS runtime', 'official packaged application'])
    report.pop('activeBackend', None)
    write_report(report)
    print('PASS actual macOS prefab host integration, autosave restart:', ', '.join(backends))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('host', type=Path)
    parser.add_argument('--fixture', type=Path, default=ROOT / 'build/qa-prefab-pipe/source.json')
    parser.add_argument('--compile-only', action='store_true')
    parser.add_argument('--no-build', action='store_true')
    parser.add_argument('--backends', nargs='+', default=['metal', 'opengl'], choices=['metal', 'opengl'])
    args = parser.parse_args()
    OUT.mkdir(parents=True, exist_ok=True)
    report = {'status': 'RUNNING', 'startedUnix': time.time(), 'command': sys.argv,
              'wrapperSha256': sha(Path(__file__)), 'runs': []}
    if not args.compile_only:
        write_report(report)
    try:
        if not args.no_build:
            compile_test()
        if not args.compile_only:
            run(args.host.resolve(), args.fixture.resolve(), args.backends, report)
    except BaseException as error:
        if not args.compile_only:
            report.update(status='FAIL', error=repr(error), finishedUnix=time.time())
            write_report(report)
        raise
