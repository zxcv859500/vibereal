import subprocess
import unittest

import qa_change_guard as guard


class ChangeGuardTests(unittest.TestCase):
    before, head = "a" * 40, "b" * 40

    def event(self, action="synchronize"):
        return {"action": action, "before": self.before, "after": self.head,
                "pull_request": {"head": {"sha": self.head}}}

    def execute(self, diff, *, missing_before=False):
        calls = []
        def run(*args):
            calls.append(args)
            if args[0] == "rev-parse":
                return (self.head + "\n").encode()
            if args[0] == "cat-file" and missing_before and not any(c[0] == "fetch" for c in calls):
                raise subprocess.CalledProcessError(1, ["git", *args])
            return diff if args[0] == "diff" else b""
        return run, calls

    def test_verified_docs_only_push_skips(self):
        run, calls = self.execute(b"docs/CLOUD-HANDOFF.ko.md\0build/workspaces/game-ui/docs/ROADMAP.ko.md\0")
        self.assertFalse(guard.decide("pull_request", self.event(), self.head, run)["run_native"])
        self.assertEqual(calls[-1], ("diff", "--name-only", "-z", "--no-renames", self.before, self.head, "--"))

    def test_product_ci_and_resource_changes_always_run(self):
        for path in ("build/workspaces/game-ui/internal/studio/jobs.go", ".github/workflows/cloud-native-qa.yml",
                     "build/workspaces/game-ui/web/native-help.ko.txt", "build/workspaces/game-ui/native/bin/macos/studio"):
            with self.subTest(path=path):
                run, _ = self.execute(b"docs/report.json\0" + path.encode() + b"\0")
                self.assertTrue(guard.decide("pull_request", self.event(), self.head, run)["run_native"])

    def test_initial_reopened_and_dispatch_run_without_git(self):
        for name, action in (("pull_request", "opened"), ("pull_request", "reopened"), ("workflow_dispatch", None)):
            run, calls = self.execute(b"docs/only.md\0")
            self.assertTrue(guard.decide(name, self.event(action), self.head, run)["run_native"])
            self.assertEqual(calls, [])

    def test_invalid_missing_and_mismatched_shas_run_without_fetch(self):
        for invalid in (None, "", "--upload-pack=bad", "refs/heads/main", "0" * 40, "a" * 39):
            event = self.event(); event["before"] = invalid
            run, calls = self.execute(b"docs/only.md\0")
            self.assertTrue(guard.decide("pull_request", event, self.head, run)["run_native"])
            self.assertEqual(calls, [])
        event = self.event(); event["after"] = self.before
        run, calls = self.execute(b"docs/only.md\0")
        self.assertTrue(guard.decide("pull_request", event, self.head, run)["run_native"])
        self.assertEqual(calls, [])

    def test_missing_before_is_fetched_as_validated_commit(self):
        run, calls = self.execute(b"docs/only.md\0", missing_before=True)
        self.assertFalse(guard.decide("pull_request", self.event(), self.head, run)["run_native"])
        self.assertIn(("fetch", "--no-tags", "--depth=1", "--no-recurse-submodules", "origin", self.before), calls)

    def test_unknown_diff_or_git_failure_runs(self):
        for diff in (b"", b"docs/unterminated", b"docs/a\0\0", b"docs/../code.go\0", b"/docs/a\0", b"docs/\xff\0"):
            run, _ = self.execute(diff)
            self.assertTrue(guard.decide("pull_request", self.event(), self.head, run)["run_native"])
        def failing(*args):
            raise subprocess.TimeoutExpired(["git", *args], 60)
        self.assertTrue(guard.decide("pull_request", self.event(), self.head, failing)["run_native"])

    def test_checkout_head_mismatch_runs(self):
        self.assertTrue(guard.decide("pull_request", self.event(), self.head, lambda *args: (self.before + "\n").encode())["run_native"])


if __name__ == "__main__":
    unittest.main()
