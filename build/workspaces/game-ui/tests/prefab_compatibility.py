"""Check real 1.13 rejection of prefab authoring and 1.14 legacy preservation.

python3 tests/prefab_compatibility.py OLD_HOST NEW_HOST PREFAB_PROJECT --output DIR
Only temporary authoring stores and the requested QA report directory are written.
"""
import argparse
import hashlib
import json
from pathlib import Path
import tempfile

from behavior_pipe import open_project, save
from native_pipe import Studio
from prefab_pipe import fixture


class Studio113(Studio):
    features = [name for name in Studio.features if name != 'prefabs.v1']


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run(old_host, new_host, prefab_project):
    source = prefab_project.read_bytes()
    authored = json.loads(source)
    assert authored['version'] == 11 and authored['prefabs'] and authored['prefabInstances']
    with tempfile.TemporaryDirectory(prefix='vibereal-prefab-compatibility-') as tmp:
        base = Path(tmp)
        legacy = base / 'legacy.json'
        legacy.write_text(json.dumps(fixture(), ensure_ascii=False))
        previous = Studio113(old_host, base / 'old-store')
        try:
            previous.send('ready'); previous.expect('state'); previous.expect('mesh')
            state = open_project(previous, legacy, fixture()['name'])
            before = save(previous, base / 'old-before.json')
            autosave = (base / 'old-store/project.json').read_bytes()
            previous.send('open', path=str(prefab_project))
            notice = previous.expect('notice')
            assert notice.get('message') and notice.get('message') != '프로젝트를 열었습니다.'
            previous.send('ready')
            rejected = previous.expect('state', lambda p: p.get('message') == '준비')
            assert rejected['projectRevision'] == state['projectRevision']
            assert rejected['projectName'] == fixture()['name']
            assert save(previous, base / 'old-after.json') == before
            assert (base / 'old-store/project.json').read_bytes() == autosave
        finally:
            previous.close()
        current = Studio(new_host, base / 'new-store')
        try:
            current.send('ready'); current.expect('state'); current.expect('mesh')
            open_project(current, legacy, fixture()['name'])
            saved = save(current, base / 'legacy-roundtrip.json')
            assert saved['version'] == 10
            assert all(key not in saved for key in ('prefabs', 'prefabInstances', 'prefabRuleOrders'))
            state = open_project(current, prefab_project, authored['name'])
            assert state['prefabs'] == authored['prefabs']
            assert state['prefabInstances'] == authored['prefabInstances']
            assert save(current, base / 'prefab-roundtrip.json') == authored
        finally:
            current.close()
    assert prefab_project.read_bytes() == source
    return dict(result='PASS', oldHost=dict(path=str(old_host), sha256=sha(old_host)),
                newHost=dict(path=str(new_host), sha256=sha(new_host)),
                source=dict(path=str(prefab_project), sha256=sha(prefab_project)),
                rejectionNotice=notice['message'], checks=[
                    'Actual 1.13 host rejects format11 and preserves existing document, revision and autosave',
                    'Current host round-trips format10 without adding prefab metadata',
                    'Current host round-trips canonical format11 authoring without flattening',
                    'Input project file remains byte-identical'],
                scope='Real stdio hosts; no native UI, GPU, exported game or release publication claim.')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('old_host', type=Path)
    parser.add_argument('new_host', type=Path)
    parser.add_argument('prefab_project', type=Path)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    report = args.output / 'report.json'
    report.write_text(json.dumps(dict(result='RUNNING')))
    try:
        result = run(args.old_host.resolve(), args.new_host.resolve(), args.prefab_project.resolve())
    except BaseException as error:
        report.write_text(json.dumps(dict(result='FAIL', error=str(error)), ensure_ascii=False, indent=2))
        raise
    result['scriptSHA256'] = sha(Path(__file__))
    report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(result, ensure_ascii=False, indent=2))
