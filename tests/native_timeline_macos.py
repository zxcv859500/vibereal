"""Real AppKit timeline forms and optional format-10 host/runtime integration.

python3 tests/native_timeline_macos.py build/qa-timeline-host
--state PATH runs only the native form fixture against an explicitly supplied
catalog/state; it does not claim host or runtime integration. Requires macOS GUI.
Writes only the chosen QA output directory and an isolated temporary project.
"""
from pathlib import Path
import argparse
import hashlib
import json
import subprocess
import tempfile
from native_pipe import Studio

ROOT = Path(__file__).resolve().parents[1]
SOURCES = ['BehaviorForms.m', 'LogicEditor.m', 'ExpressionEditor.m', 'ActorRequirements.m',
           'BehaviorValidation.m', 'ActionTree.m', 'SpawnForm.m', 'FunctionEditor.m', 'WorkspaceChrome.m']


class TimelineStudio(Studio):
    features = ['scene.v12', 'mesh.v2','mesh.indexed.v1', 'mesh.pbr.textureMaps.v1', 'mesh.pbr.alphaMode.v1', 'behavior.v7', 'input.edges.v1', 'heartbeat.v1','prefabs.v1',
                'runtime.registry.v1', 'mesh.catalog.v1', 'runtime.pbr.v1', 'runtime.pbr.baseColorTexture.v1', 'runtime.pbr.normalMap.v1',
                'runtime.pbr.metalRoughnessMap.v1', 'game.ui.runtime.v1', 'runtime.debugger.v1']


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def forms(state, out):
    assert state['componentCatalog']['version'] == 17
    assert state['componentCatalog']['expressions']['version'] == 6
    fixture, edited, binary = [out / name for name in ('state.json', 'edited.json', 'timeline-ui')]
    edited.unlink(missing_ok=True)
    fixture.write_text(json.dumps(state, ensure_ascii=False))
    sources = [ROOT / 'tests/native_timeline_macos.m',
               *[ROOT / 'native/desktop/macos' / name for name in SOURCES]]
    subprocess.run(['xcrun', 'clang', '-fobjc-arc', '-mmacosx-version-min=12.0',
                    *map(str, sources), '-framework', 'AppKit', '-framework', 'QuartzCore',
                    '-o', str(binary)], check=True)
    with (out / 'forms.log').open('w') as log:
        subprocess.run([str(binary), str(fixture), str(edited)], check=True,
                       stdout=log, stderr=subprocess.STDOUT, timeout=90)
    return json.loads(edited.read_text()), {
        'forms': 'PASS', 'stateSHA256': digest(fixture), 'fixtureSHA256': digest(sources[0]),
        'binarySHA256': digest(binary),
        'sources': {str(p.relative_to(ROOT)): digest(p) for p in sources[1:]}}


def integrate(binary, out):
    with tempfile.TemporaryDirectory(prefix='vibereal-timeline-') as temporary:
        host = TimelineStudio(binary, Path(temporary) / 'data')
        try:
            host.send('ready')
            state = host.expect('state')
            previous = {o['id'] for o in state['scene']['objects']}
            host.send('add', kind='entity')
            state = host.expect('state', lambda p: len(p['scene']['objects']) > len(previous))
            actor = next(o for o in state['scene']['objects'] if o['id'] not in previous)
            actor = dict(actor, name='시간 동작 대상', x=3, z=0)
            actor['components']['collider'] = dict(kind='static', shape='box', mass=1,
                                                   friction=.5, bounce=0,
                                                   size=[1, 1, 1], offset=[0, .5, 0])
            host.send('update', object=actor)
            state = host.expect('state', lambda p: actor in p['scene']['objects'])
            baseline = dict(version=1, variables=[
                dict(id='total', name='반환 결과', scope='level', type='number', initial=0),
                dict(id='done', name='동작 완료', scope='level', type='boolean', initial=False)], rules=[])
            host.send('logicSet', logic=baseline)
            state = host.expect('state', lambda p: p['scene'].get('logic') == baseline)
            state['qaActor'] = actor['id']
            authored, report = forms(state, out)

            def apply(logic, library):
                nonlocal state
                revision = state['projectRevision']
                host.send('logicSet', logic=logic, projectFunctions=library,
                          baseProjectRevision=revision, levelId=state['editLevelId'])
                state = host.expect('state', lambda p: p['scene'].get('logic') == logic
                                    and p.get('projectFunctions') == library
                                    and p.get('projectRevision') != revision)

            apply(authored['sharedCaller'], [authored['sharedFunction']])
            assert state['scene']['version'] == 8 and state['scene']['logic']['version'] == 4
            shared_file = out / 'shared-only.vibereal.json'
            host.send('save', path=str(shared_file))
            host.expect('notice', lambda p: '저장' in p.get('message', ''))
            assert json.loads(shared_file.read_text())['version'] == 10
            host.send('play')
            host.expect('state', lambda p: p['playing'])
            host.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:total') == 9)
            host.send('stop')
            state = host.expect('state', lambda p: not p['playing'])
            apply(authored['logic'], [])
            assert state['scene']['version'] == 10 and state['scene']['logic']['version'] == 6
            authored_scene = state['scene']
            host.send('play')
            host.expect('state', lambda p: p['playing'])
            packet = host.expect('frame', lambda p: p['frame'].get('logic', {}).get('variables', {}).get('level:done') is True)
            live = packet['frame']['logic']
            assert live['variables']['level:total'] == 9
            assert live['transforms'][actor['id']]['position'] == [7, 0, 0]
            assert live['transforms'][actor['id']].get('rotation', [0, 0, 0]) == [0, 0, 0]
            assert set(live) == {'variables', 'once', 'visible', 'collision', 'transforms'}
            host.send('stop')
            state = host.expect('state', lambda p: not p['playing'])
            assert state['scene'] == authored_scene
            assert next(o for o in state['scene']['objects'] if o['id'] == actor['id']) == actor
            saved = out / 'authored-project.vibereal.json'
            host.send('save', path=str(saved))
            host.expect('notice', lambda p: '저장' in p.get('message', ''))
            assert json.loads(saved.read_text())['version'] == 10
            host.send('undo')
            host.expect('state', lambda p: p['scene'].get('logic') == authored['sharedCaller']
                        and p.get('projectFunctions') == [authored['sharedFunction']])
            host.send('redo')
            host.expect('state', lambda p: p['scene'].get('logic') == authored['logic']
                        and p.get('projectFunctions') == [])
            report.update(hostIntegration='PASS', host=str(binary), hostSHA256=digest(binary),
                          cases=['shared-only project10/caller8/logic4', 'typed wait return=9',
                                 'task start/cancel before execution', 'local tween endpoint=7',
                                 'snapshot excludes suspended frames', 'stop preserves authored data',
                                 'save10 and atomic library undo/redo'])
        finally:
            host.close()
        return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('host', nargs='?', type=Path)
    parser.add_argument('--state', type=Path)
    parser.add_argument('--out', type=Path, default=ROOT / 'build/qa-timeline-macos')
    args = parser.parse_args()
    if bool(args.host) == bool(args.state):
        parser.error('provide one host executable or --state fixture')
    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / 'forms-report.json').unlink(missing_ok=True)
    if args.state:
        _, report = forms(json.loads(args.state.read_text()), args.out)
        report.update(hostIntegration='NOT RUN', suppliedState=str(args.state.resolve()))
    else:
        report = integrate(args.host.resolve(), args.out)
    report['unverified'] = ['physical Intel Mac', 'minimum supported macOS', 'final packaged binaries',
                            'live AI provider', 'Windows execution']
    (args.out / 'forms-report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps({key: report[key] for key in ('forms', 'hostIntegration')}, ensure_ascii=False))


if __name__ == '__main__':
    main()
