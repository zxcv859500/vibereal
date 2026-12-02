"""Skip expensive native QA only for a verified docs-only PR synchronize push."""
import base64
import json
import os
import re
import subprocess


def sha(value):
    return isinstance(value, str) and re.fullmatch(r"[0-9a-f]{40}", value) and value != "0" * 40


def documentation_only(raw):
    if not isinstance(raw, bytes) or not raw or not raw.endswith(b"\0"):
        return False
    try:
        paths = [part.decode("utf-8") for part in raw[:-1].split(b"\0")]
    except UnicodeDecodeError:
        return False
    return bool(paths) and all(
        path and not path.startswith("/") and "\\" not in path
        and all(part not in ("", ".", "..") for part in path.split("/"))
        and path.startswith(("docs/", "build/workspaces/game-ui/docs/"))
        for path in paths)


def git(*args):
    environment = dict(os.environ)
    # Checkout does not persist credentials. Supply the read-only job token to
    # this subprocess only; never write it to Git config, commands or evidence.
    token = environment.pop("GH_TOKEN", "")
    if token:
        encoded = base64.b64encode(("x-access-token:" + token).encode()).decode()
        environment.update(GIT_CONFIG_COUNT="1", GIT_CONFIG_KEY_0="http.https://github.com/.extraheader",
                           GIT_CONFIG_VALUE_0="AUTHORIZATION: basic " + encoded)
    return subprocess.run(["git", *args], env=environment, check=True, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, timeout=60).stdout


def decide(event_name, event, expected_head, execute=git):
    result = {"run_native": True, "reason": "not a synchronize event"}
    if event_name != "pull_request" or event.get("action") != "synchronize":
        return result
    before = event.get("before")
    head = event.get("pull_request", {}).get("head", {}).get("sha")
    after = event.get("after")
    if not all(sha(value) for value in (before, head, after, expected_head)) or after != head or head != expected_head:
        return {"run_native": True, "reason": "missing or invalid exact commit selection"}
    result.update(before=before, head=head)
    try:
        if execute("rev-parse", "HEAD").decode("ascii").strip() != head:
            return {**result, "reason": "checkout head mismatch"}
        try:
            execute("cat-file", "-e", before + "^{commit}")
        except (OSError, subprocess.SubprocessError):
            execute("fetch", "--no-tags", "--depth=1", "--no-recurse-submodules", "origin", before)
            execute("cat-file", "-e", before + "^{commit}")
        # Compare the pushed endpoints, not the PR's cumulative three-dot diff.
        # Disabling rename detection keeps both sides of a code-to-doc move.
        changed = execute("diff", "--name-only", "-z", "--no-renames", before, head, "--")
        if documentation_only(changed):
            return {**result, "run_native": False, "reason": "verified documentation-only synchronize"}
        return {**result, "reason": "product/CI changes, empty diff or unrecognized diff"}
    except (OSError, ValueError, UnicodeError, subprocess.SubprocessError):
        return {**result, "reason": "comparison unavailable; run tests"}


def main():
    try:
        with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as stream:
            event = json.load(stream)
        result = decide(os.environ.get("GITHUB_EVENT_NAME"), event, os.environ.get("SOURCE_SHA"))
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        result = {"run_native": True, "reason": "event unavailable or malformed; run tests"}
    print(json.dumps(result))
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as stream:
        stream.write("run_native=" + str(result["run_native"]).lower() + "\n")


if __name__ == "__main__":
    main()
