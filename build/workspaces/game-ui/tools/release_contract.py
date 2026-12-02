"""Import-safe CPU bridge to the real Go template consumer; no app is launched."""
import json
import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]


def _invoke(root, operation, raw=b''):
    # A caller may have cross-compilation variables set. This small tool always
    # runs on the build host; gameplayer excludes embedded export template data.
    env = dict(os.environ, GOOS='', GOARCH='', CGO_ENABLED='0')
    result = subprocess.run(
        ['go', 'run', '-trimpath', '-buildvcs=false', '-tags', 'gameplayer',
         './tools/release_contract', operation],
        cwd=Path(root), env=env, input=raw, capture_output=True, timeout=120)
    if result.returncode:
        detail = result.stderr.decode('utf-8', errors='replace').strip()
        raise ValueError(f'Go template contract {operation} failed: {detail}')
    if len(result.stdout) > 4096:
        raise ValueError('Go template contract response exceeds 4096 bytes')
    return result.stdout


def describe(root=ROOT):
    """Read exact v4 reader/runtime and game-release capabilities, not product admission status.

    Project/scene, compiled behavior and runtime UI versions come from the Go
    consumer and enginewire; this bridge does not duplicate authoring constants.
    """
    return json.loads(_invoke(root, 'describe').decode('utf-8'))


def create(hashes, root=ROOT):
    """Return canonical bytes after validation by the actual Go consumer."""
    raw = json.dumps(hashes, separators=(',', ':'), allow_nan=False).encode('utf-8')
    return _invoke(root, 'create', raw)


def validate(raw, root=ROOT):
    """Reject incompatible manifests, returning canonical accepted bytes."""
    return _invoke(root, 'validate', raw)
