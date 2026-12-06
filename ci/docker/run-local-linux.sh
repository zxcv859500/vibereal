#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/../.." && pwd)"

if [[ $# -gt 1 ]]; then
  printf 'usage: %s [evidence-directory]\n' "$0" >&2
  exit 2
fi

if [[ $# -eq 1 ]]; then
  evidence_dir="$(mkdir -p -- "$1" && cd -- "$1" && pwd)"
else
  timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
  evidence_dir="$repo_root/docs/verification/local-linux-ci-$timestamp"
  mkdir -p -- "$evidence_dir"
fi

if [[ -n "$(find "$evidence_dir" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then
  printf 'refusing to overwrite non-empty evidence directory: %s\n' "$evidence_dir" >&2
  exit 2
fi

run_id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
tmp_root="/dev/shm/vibereal-local-ci-$run_id"
go_cache="${VIBEREAL_LOCAL_CI_GOCACHE:-$tmp_root/go-build}"
mkdir -p -- "$tmp_root"/{tmp,go-modcache,go-tmp} "$go_cache"
cleanup() {
  chmod -R u+w -- "$tmp_root" 2>/dev/null || true
  rm -rf -- "$tmp_root" 2>/dev/null || true
}
trap cleanup EXIT

python3 - "$repo_root" "$evidence_dir" <<'PY'
import hashlib
import json
import pathlib
import subprocess
import sys
from datetime import datetime, timezone

repo = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
commit = subprocess.run(
    ["git", "-C", str(repo), "rev-parse", "--verify", "HEAD"],
    check=True,
    capture_output=True,
    text=True,
).stdout.strip()
status = subprocess.run(
    ["git", "-C", str(repo), "status", "--porcelain", "--untracked-files=all"],
    check=True,
    capture_output=True,
    text=True,
).stdout
(out / "source.json").write_text(
    json.dumps(
        {
            "capturedAt": datetime.now(timezone.utc).isoformat(),
            "commit": commit,
            "workingTreeClean": not status,
            "workingTreeStatusSha256": hashlib.sha256(status.encode()).hexdigest(),
            "workingTreeStatusEntries": sum(bool(line) for line in status.splitlines()),
            "source": "build/workspaces/game-ui",
            "executionEnvironment": "host-local; source copied to tmpfs",
        },
        indent=2,
    )
    + "\n",
    encoding="utf-8",
)
PY

set +e
env \
  GOWORK=off \
  GOENV=off \
  GOTOOLCHAIN=local \
  GOFLAGS= \
  TMPDIR="$tmp_root/tmp" \
  GOCACHE="$go_cache" \
  GOMODCACHE="$tmp_root/go-modcache" \
  GOTMPDIR="$tmp_root/go-tmp" \
  VIBEREAL_DOCKER_SOURCE_ROOT="$repo_root" \
  VIBEREAL_REPO_ROOT="$repo_root" \
  VIBEREAL_DOCKER_RESULTS_ROOT="$evidence_dir" \
  VIBEREAL_DOCKER_WORK_ROOT="$tmp_root/work" \
  VIBEREAL_DOCKER_EDITOR_OUTPUT="$tmp_root/vibereal-editor" \
  VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES="${VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES:-0}" \
  SOURCE_COMMIT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["commit"])' "$evidence_dir/source.json")" \
  python3 -B "$script_dir/run_suite.py"
status=$?
set -e
printf 'Local Linux CI evidence: %s\n' "$evidence_dir"
exit "$status"
