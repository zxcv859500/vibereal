#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/../.." && pwd)"
dockerfile="$script_dir/Dockerfile"
host_go_root=""
docker_go_mode="image-pinned"
docker_go_version="go1.26.11"

case "${VIBEREAL_DOCKER_HOST_GO:-0}" in
  0) ;;
  1)
    if ! command -v go >/dev/null 2>&1; then
      printf 'VIBEREAL_DOCKER_HOST_GO=1 requires Go 1.26.11 linux/amd64 on the host.\n' >&2
      exit 2
    fi
    host_go_version="$(env -u GOROOT -u GOENV go version)"
    host_go_target="$(env -u GOROOT -u GOENV go env GOHOSTOS)/$(env -u GOROOT -u GOENV go env GOHOSTARCH)"
    if [[ "$host_go_version" != "go version go1.26.11 linux/amd64" || "$host_go_target" != "linux/amd64" ]]; then
      printf 'VIBEREAL_DOCKER_HOST_GO=1 requires Go 1.26.11 linux/amd64; found %s (%s).\n' "$host_go_version" "$host_go_target" >&2
      exit 2
    fi
    host_go_root="$(cd -- "$(env -u GOROOT -u GOENV go env GOROOT)" && pwd -P)"
    if [[ ! -x "$host_go_root/pkg/tool/linux_amd64/compile" ]]; then
      printf 'host Go toolchain is incomplete: %s\n' "$host_go_root" >&2
      exit 2
    fi
    dockerfile="$script_dir/Dockerfile.host-go"
    docker_go_mode="host-mounted"
    docker_go_version="$host_go_version"
    ;;
  *)
    printf 'VIBEREAL_DOCKER_HOST_GO must be 0 or 1.\n' >&2
    exit 2
    ;;
esac

if [[ $# -gt 1 ]]; then
  printf 'usage: %s [evidence-directory]\n' "$0" >&2
  exit 2
fi

case "${VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES:-0}" in
  0|1) ;;
  *)
    printf 'VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES must be 0 or 1.\n' >&2
    exit 2
    ;;
esac

if [[ $# -eq 1 ]]; then
  evidence_dir="$(mkdir -p -- "$1" && cd -- "$1" && pwd)"
else
  timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
  evidence_dir="$repo_root/docs/verification/docker-linux-ci-$timestamp"
  mkdir -p -- "$evidence_dir"
fi

if [[ -n "$(find "$evidence_dir" -mindepth 1 -maxdepth 1 -print -quit)" ]]; then
  printf 'refusing to overwrite non-empty evidence directory: %s\n' "$evidence_dir" >&2
  exit 2
fi

python3 - "$repo_root" "$evidence_dir" "$docker_go_mode" "$docker_go_version" <<'PY'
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
            "dockerGoToolchain": {
                "mode": sys.argv[3],
                "version": sys.argv[4],
                "mountTarget": "/usr/local/go" if sys.argv[3] == "host-mounted" else None,
            },
        },
        indent=2,
    )
    + "\n",
    encoding="utf-8",
)
PY

# Check the tree identity guard with lightweight temporary Git repositories.
if ! python3 -B "$script_dir/test_artifact_identity.py" -v > "$evidence_dir/artifact-identity-tests.log" 2>&1; then
  cat "$evidence_dir/artifact-identity-tests.log" >&2
  exit 1
fi

artifact_args=()
if [[ -n "${VIBEREAL_DOCKER_NATIVE_ARTIFACTS:-}" ]]; then
  if [[ ! -d "$VIBEREAL_DOCKER_NATIVE_ARTIFACTS" ]]; then
    printf 'VIBEREAL_DOCKER_NATIVE_ARTIFACTS must point to a downloaded native QA package directory.\n' >&2
    exit 2
  fi
  native_artifacts_dir="$(cd -- "$VIBEREAL_DOCKER_NATIVE_ARTIFACTS" && pwd -P)"
  if [[ ! -f "$native_artifacts_dir/bundle-manifest.json" || ! -f "$native_artifacts_dir/native-package.tar.gz" ]]; then
    printf 'native QA artifact directory must contain bundle-manifest.json and native-package.tar.gz.\n' >&2
    exit 2
  fi
  artifact_commit="$(python3 - "$repo_root" "$evidence_dir/source.json" "$native_artifacts_dir/bundle-manifest.json" <<'PY'
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(sys.argv[1]) / "ci/docker"))
from artifact_identity import resolve_artifact_identity  # noqa: E402

source_path = Path(sys.argv[2])
source = json.loads(source_path.read_text(encoding="utf-8"))
if source.get("workingTreeClean") is not True:
    raise SystemExit("native QA package input requires a clean checkout")
identity = resolve_artifact_identity(Path(sys.argv[1]), source["commit"], Path(sys.argv[3]))
source["nativeArtifact"] = identity
source_path.write_text(json.dumps(source, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(identity["artifactCommit"])
PY
  )"
  artifact_args+=(
    --volume "$native_artifacts_dir:/artifacts:ro"
    --env VIBEREAL_DOCKER_NATIVE_ARTIFACTS_MODE=1
    --env "VIBEREAL_DOCKER_NATIVE_ARTIFACT_COMMIT=$artifact_commit"
  )
fi

build_args=()
if [[ -n "${VIBEREAL_DOCKER_CA:-}" ]]; then
  if [[ ! -f "$VIBEREAL_DOCKER_CA" ]]; then
    printf 'VIBEREAL_DOCKER_CA does not point to a readable CA certificate: %s\n' "$VIBEREAL_DOCKER_CA" >&2
    exit 2
  fi
  build_args+=(--secret "id=host-ca,src=$VIBEREAL_DOCKER_CA")
fi

image_tag="vibereal-linux-ci:$(python3 - "$script_dir" "$dockerfile" <<'PY'
import hashlib
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
dockerfile = root / pathlib.Path(sys.argv[2]).name
value = hashlib.sha256()
for name in (dockerfile.name, "run_suite.py", "duration_profile.py", "artifact_identity.py"):
    value.update(name.encode() + b"\0")
    value.update((root / name).read_bytes())
print(value.hexdigest()[:16])
PY
)"

if [[ "${VIBEREAL_DOCKER_REFRESH:-0}" == "1" ]] || ! docker image inspect "$image_tag" >/dev/null 2>&1; then
  docker build \
    --pull \
    --file "$dockerfile" \
    --tag "$image_tag" \
    "${build_args[@]}" \
    "$script_dir"
else
  printf 'using cached Docker CI image %s\n' "$image_tag"
fi

tmpfs_size="${VIBEREAL_DOCKER_TMPFS_SIZE:-8g}"
if [[ ! "$tmpfs_size" =~ ^[1-9][0-9]*[gGmMkK]$ ]]; then
  printf 'VIBEREAL_DOCKER_TMPFS_SIZE must be a positive Docker size such as 4g or 6144m\n' >&2
  exit 2
fi

runtime_args=(
  --tmpfs "/tmp:rw,nosuid,nodev,exec,size=$tmpfs_size,mode=1777"
)
if [[ -n "$host_go_root" ]]; then
  runtime_args+=(--volume "$host_go_root:/usr/local/go:ro")
fi
if [[ -n "${VIBEREAL_DOCKER_CA:-}" ]]; then
  runtime_args+=(
    --volume "$VIBEREAL_DOCKER_CA:/tmp/vibereal-host-ca.pem:ro"
    --env SSL_CERT_FILE=/tmp/vibereal-host-ca.pem
    --env REQUESTS_CA_BUNDLE=/tmp/vibereal-host-ca.pem
    --env NODE_EXTRA_CA_CERTS=/tmp/vibereal-host-ca.pem
  )
fi

docker run --rm --init \
  --user "$(id -u):$(id -g)" \
  --volume "$repo_root:/input:ro" \
  --volume "$evidence_dir:/results:rw" \
  "${runtime_args[@]}" \
  "${artifact_args[@]}" \
  --entrypoint python3 \
  --env SOURCE_COMMIT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["commit"])' "$evidence_dir/source.json")" \
  --env VIBEREAL_REPO_ROOT=/input \
  --env "VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES=${VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES:-0}" \
  "$image_tag" -B /input/ci/docker/run_suite.py

printf 'Docker Linux CI evidence: %s\n' "$evidence_dir"
