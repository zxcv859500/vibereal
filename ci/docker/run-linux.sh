#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/../.." && pwd)"
dockerfile="$script_dir/Dockerfile"
dockerfile_build="$dockerfile"
docker_context="$script_dir"
docker_context_tmp=""
host_go_root=""
host_python_path=""
host_python_prefix=""
host_node_path=""
host_node_prefix=""
host_gcc_path=""
host_gxx_path=""
host_cxx_path=""
host_git_path=""
host_tool_path=""
host_git_exec_path=""
host_opt_prefixes=()
host_python_version=""
host_node_version=""
host_gcc_version=""
host_gxx_version=""
host_cxx_version=""
host_git_version=""
host_gocache=""
docker_go_mode="image-pinned"
docker_go_version="go1.26.11"
docker_runtime_mode="image-pinned"

case "${VIBEREAL_DOCKER_HOST_TOOLS:-0}" in
  0)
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
    ;;
  1)
    if [[ "${VIBEREAL_DOCKER_HOST_GO:-0}" != "0" ]]; then
      printf 'VIBEREAL_DOCKER_HOST_TOOLS=1 already uses the host Go toolchain; do not set VIBEREAL_DOCKER_HOST_GO.\n' >&2
      exit 2
    fi
    if ! command -v go >/dev/null 2>&1; then
      printf 'VIBEREAL_DOCKER_HOST_TOOLS=1 requires Go 1.26.11 linux/amd64 on the host.\n' >&2
      exit 2
    fi
    host_go_version="$(env -u GOROOT -u GOENV go version)"
    host_go_target="$(env -u GOROOT -u GOENV go env GOHOSTOS)/$(env -u GOROOT -u GOENV go env GOHOSTARCH)"
    if [[ "$host_go_version" != "go version go1.26.11 linux/amd64" || "$host_go_target" != "linux/amd64" ]]; then
      printf 'VIBEREAL_DOCKER_HOST_TOOLS=1 requires Go 1.26.11 linux/amd64; found %s (%s).\n' "$host_go_version" "$host_go_target" >&2
      exit 2
    fi
    host_go_root="$(cd -- "$(env -u GOROOT -u GOENV go env GOROOT)" && pwd -P)"
    if [[ ! -x "$host_go_root/pkg/tool/linux_amd64/compile" ]]; then
      printf 'host Go toolchain is incomplete: %s\n' "$host_go_root" >&2
      exit 2
    fi
    if ! command -v python3 >/dev/null 2>&1 || ! command -v node >/dev/null 2>&1 || ! command -v gcc >/dev/null 2>&1 || ! command -v g++ >/dev/null 2>&1 || ! command -v c++ >/dev/null 2>&1 || ! command -v git >/dev/null 2>&1; then
      printf 'VIBEREAL_DOCKER_HOST_TOOLS=1 requires host Python 3.12, Node 24.22.3, gcc, g++, c++, and Git.\n' >&2
      exit 2
    fi
    host_python_version="$(python3 --version 2>&1)"
    host_node_version="$(node --version)"
    host_gcc_version="$(gcc --version | sed -n '1p')"
    host_gxx_version="$(g++ --version | sed -n '1p')"
    host_cxx_version="$(c++ --version | sed -n '1p')"
    host_git_version="$(git --version)"
    if [[ "$host_python_version" != "Python 3.12."* || "$host_node_version" != "v24.22.3" ]]; then
      printf 'VIBEREAL_DOCKER_HOST_TOOLS=1 requires Python 3.12 and Node 24.22.3; found %s and %s.\n' "$host_python_version" "$host_node_version" >&2
      exit 2
    fi
    host_python_path="$(python3 -c 'import os,sys; print(os.path.realpath(sys.executable))')"
    host_python_prefix="$(python3 -c 'import os,sys; print(os.path.realpath(sys.prefix))')"
    host_node_path="$(readlink -f -- "$(command -v node)")"
    host_node_prefix="$(dirname -- "$(dirname -- "$host_node_path")")"
    host_gcc_path="$(readlink -f -- "$(command -v gcc)")"
    host_gxx_path="$(readlink -f -- "$(command -v g++)")"
    host_cxx_path="$(readlink -f -- "$(command -v c++)")"
    host_git_path="$(readlink -f -- "$(command -v git)")"
    host_git_exec_path="$(cd -- "$(git --exec-path)" && pwd -P)"
    for host_tool_path_check in "$host_python_path" "$host_python_prefix" "$host_node_path" "$host_node_prefix"; do
      case "$host_tool_path_check" in
        /usr/*|/opt/*) ;;
        *)
          printf 'host Python/Node runtimes must be under /usr or /opt for scoped read-only mounts: %s\n' "$host_tool_path_check" >&2
          exit 2
          ;;
      esac
    done
    for host_tool_path_check in "$host_gcc_path" "$host_gxx_path" "$host_cxx_path" "$host_git_path" "$host_git_exec_path"; do
      case "$host_tool_path_check" in
        /usr/*|/bin/*) ;;
        *)
          printf 'host gcc/g++/c++/Git and Git exec files must be under mounted /usr or /bin: %s\n' "$host_tool_path_check" >&2
          exit 2
          ;;
      esac
    done
    host_tool_path="/host-tools/go/bin:$(dirname -- "$host_python_path"):$(dirname -- "$host_node_path"):$(dirname -- "$host_git_path"):$(dirname -- "$host_gcc_path"):$(dirname -- "$host_gxx_path"):$(dirname -- "$host_cxx_path"):/usr/local/bin:/usr/bin:/bin"
    dockerfile="$script_dir/Dockerfile.host-tools"
    docker_go_mode="host-mounted"
    docker_go_version="$host_go_version"
    docker_runtime_mode="scratch-host-tools"
    ;;
  *)
    printf 'VIBEREAL_DOCKER_HOST_TOOLS must be 0 or 1.\n' >&2
    exit 2
    ;;
esac

if [[ -n "${VIBEREAL_DOCKER_GOCACHE:-}" && "${VIBEREAL_DOCKER_HOST_TOOLS:-0}" != "1" ]]; then
  printf 'VIBEREAL_DOCKER_GOCACHE is available only with VIBEREAL_DOCKER_HOST_TOOLS=1.\n' >&2
  exit 2
fi

if [[ "${VIBEREAL_DOCKER_HOST_TOOLS:-0}" == "1" ]]; then
  if [[ -n "${VIBEREAL_DOCKER_GOCACHE:-}" ]]; then
    host_gocache="${VIBEREAL_DOCKER_GOCACHE}"
    mkdir -p -- "$host_gocache"
    host_gocache="$(cd -- "$host_gocache" && pwd -P)"
    if [[ ! -w "$host_gocache" ]]; then
      printf 'VIBEREAL_DOCKER_GOCACHE must be a writable directory: %s\n' "$host_gocache" >&2
      exit 2
    fi
  fi
  docker_context_tmp="$(mktemp -d /dev/shm/vibereal-docker-host-tools.XXXXXX)"
  trap 'if [[ -n "$docker_context_tmp" ]]; then rm -rf -- "$docker_context_tmp"; fi' EXIT
  rootfs="$docker_context_tmp/rootfs"
  for directory in bin etc/alternatives etc/ssl/certs host-cache/go-build host-tools/go input lib lib64 opt proc results run tmp usr; do
    mkdir -p -- "$rootfs/$directory"
    : > "$rootfs/$directory/.mountpoint"
  done
  for runtime_prefix in "$host_python_prefix" "$host_node_prefix"; do
    case "$runtime_prefix" in
      /opt/*)
        prefix_seen=0
        for existing_prefix in "${host_opt_prefixes[@]}"; do
          if [[ "$existing_prefix" == "$runtime_prefix" ]]; then
            prefix_seen=1
            break
          fi
        done
        if [[ "$prefix_seen" == "0" ]]; then
          host_opt_prefixes+=("$runtime_prefix")
          runtime_mountpoint="$rootfs/${runtime_prefix#/}"
          mkdir -p -- "$(dirname -- "$runtime_mountpoint")" "$runtime_mountpoint"
          : > "$runtime_mountpoint/.mountpoint"
        fi
        ;;
      /usr/*) ;;
      *)
        printf 'host runtime prefix is outside the supported read-only mount roots: %s\n' "$runtime_prefix" >&2
        exit 2
        ;;
    esac
  done
  mkdir -p -- "$rootfs/etc"
  : > "$rootfs/etc/passwd"
  : > "$rootfs/etc/group"
  cp -- "$dockerfile" "$docker_context_tmp/$(basename -- "$dockerfile")"
  docker_context="$docker_context_tmp"
  dockerfile_build="$docker_context_tmp/$(basename -- "$dockerfile")"
else
  dockerfile_build="$dockerfile"
fi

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

python3 - "$repo_root" "$evidence_dir" "$docker_go_mode" "$docker_go_version" "$docker_runtime_mode" "$host_python_version" "$host_node_version" "$host_gcc_version" "$host_gxx_version" "$host_cxx_version" "$host_git_version" "$host_python_path" "$host_python_prefix" "$host_node_path" "$host_node_prefix" "$host_gcc_path" "$host_gxx_path" "$host_cxx_path" "$host_git_path" "$host_git_exec_path" <<'PY'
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
            "source": ".",
            "dockerGoToolchain": {
                "mode": sys.argv[3],
                "version": sys.argv[4],
                "mountTarget": "/host-tools/go" if sys.argv[5] == "scratch-host-tools" else ("/usr/local/go" if sys.argv[3] == "host-mounted" else None),
            },
            "dockerRuntime": {
                "mode": sys.argv[5],
                "hostPythonVersion": sys.argv[6] or None,
                "hostNodeVersion": sys.argv[7] or None,
                "hostToolVersions": {
                    "gcc": sys.argv[8] or None,
                    "g++": sys.argv[9] or None,
                    "c++": sys.argv[10] or None,
                    "git": sys.argv[11] or None,
                },
                "hostToolPaths": {
                    "go": "/host-tools/go/bin/go" if sys.argv[5] == "scratch-host-tools" else None,
                    "python3": sys.argv[12] or None,
                    "pythonPrefix": sys.argv[13] or None,
                    "node": sys.argv[14] or None,
                    "nodePrefix": sys.argv[15] or None,
                    "gcc": sys.argv[16] or None,
                    "g++": sys.argv[17] or None,
                    "c++": sys.argv[18] or None,
                    "git": sys.argv[19] or None,
                    "gitExec": sys.argv[20] or None,
                },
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

if ! python3 -B "$script_dir/test_apk_lock.py" -v > "$evidence_dir/apk-lock-tests.log" 2>&1; then
  cat "$evidence_dir/apk-lock-tests.log" >&2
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
for name in (dockerfile.name, "run-linux.sh", "run_suite.py", "duration_profile.py", "artifact_identity.py", "host_tools_smoke.py", "alpine-apk-index.lock.json", "install_apk_dependencies.py", "test_apk_lock.py"):
    value.update(name.encode() + b"\0")
    value.update((root / name).read_bytes())
print(value.hexdigest()[:16])
PY
)"

if [[ "${VIBEREAL_DOCKER_REFRESH:-0}" == "1" ]] || ! docker image inspect "$image_tag" >/dev/null 2>&1; then
  docker build \
    --pull \
    --file "$dockerfile_build" \
    --tag "$image_tag" \
    "${build_args[@]}" \
    "$docker_context"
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
runtime_env_args=()
runtime_security_args=()
container_user="$(id -u):$(id -g)"
if [[ "${VIBEREAL_DOCKER_HOST_TOOLS:-0}" == "1" ]]; then
  # Rootless Docker maps container UID 0 to the invoking host user. Passing
  # the host's numeric UID instead maps to a subordinate UID that cannot
  # traverse private host toolchain directories such as ~/.tools.
  container_user="0:0"
  runtime_security_args+=(--read-only)
  runtime_args+=(
    --volume "/usr:/usr:ro"
    --volume "/bin:/bin:ro"
    --volume "/lib:/lib:ro"
    --volume "/lib64:/lib64:ro"
    --volume "/etc/passwd:/etc/passwd:ro"
    --volume "/etc/group:/etc/group:ro"
    --volume "/etc/ssl/certs:/etc/ssl/certs:ro"
    --volume "$host_go_root:/host-tools/go:ro"
  )
  if [[ -d /etc/alternatives ]]; then
    runtime_args+=(--volume "/etc/alternatives:/etc/alternatives:ro")
  fi
  for runtime_prefix in "${host_opt_prefixes[@]}"; do
    runtime_args+=(--volume "$runtime_prefix:$runtime_prefix:ro")
  done
  if [[ -n "$host_gocache" ]]; then
    runtime_args+=(--volume "$host_gocache:/host-cache/go-build:rw")
    docker_gocache_path="/host-cache/go-build"
  else
    docker_gocache_path="/tmp/go-build"
  fi
  runtime_env_args+=(
    --env "PATH=$host_tool_path"
    --env GOROOT=/host-tools/go
    --env GOENV=off
    --env GOWORK=off
    --env GOTOOLCHAIN=local
    --env GOFLAGS=
    --env "GOCACHE=$docker_gocache_path"
    --env GOMODCACHE=/tmp/go-modcache
    --env PYTHONDONTWRITEBYTECODE=1
    --env PYTHONUTF8=1
    --env HOME=/tmp
    --env "GIT_EXEC_PATH=$host_git_exec_path"
    --env GIT_CONFIG_COUNT=1
    --env GIT_CONFIG_KEY_0=safe.directory
    --env GIT_CONFIG_VALUE_0=/input
  )
elif [[ -n "$host_go_root" ]]; then
  # The mounted toolchain is owned by the invoking host user, which rootless
  # Docker exposes as container UID 0.
  container_user="0:0"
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

if [[ "${VIBEREAL_DOCKER_HOST_TOOLS:-0}" == "1" ]]; then
  docker run --rm --init \
    "${runtime_security_args[@]}" \
    --user "$container_user" \
    --volume "$repo_root:/input:ro" \
    --volume "$evidence_dir:/results:rw" \
    "${runtime_args[@]}" \
    "${runtime_env_args[@]}" \
    --entrypoint python3 \
    "$image_tag" -B /input/ci/docker/host_tools_smoke.py \
    > "$evidence_dir/host-tools-runtime-smoke.log" 2>&1
  cat "$evidence_dir/host-tools-runtime-smoke.log"
fi

docker run --rm --init \
  "${runtime_security_args[@]}" \
  --user "$container_user" \
  --volume "$repo_root:/input:ro" \
  --volume "$evidence_dir:/results:rw" \
  "${runtime_args[@]}" \
  "${runtime_env_args[@]}" \
  "${artifact_args[@]}" \
  --entrypoint python3 \
  --env SOURCE_COMMIT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["commit"])' "$evidence_dir/source.json")" \
  --env VIBEREAL_REPO_ROOT=/input \
  --env "VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES=${VIBEREAL_DOCKER_SKIP_STALE_PLATFORM_FIXTURES:-0}" \
  "$image_tag" -B /input/ci/docker/run_suite.py

printf 'Docker Linux CI evidence: %s\n' "$evidence_dir"
