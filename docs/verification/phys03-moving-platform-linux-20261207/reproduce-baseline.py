#!/usr/bin/env python3
"""Re-run new moving-platform regressions in an isolated minimal JS fixture."""

from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[3]
PRE_FEATURE = "ede99a75bd88570e63e31a25b9f033125d125499"
FIRST_IMPLEMENTATION = "4415ec2d2e72932097fdfe7300847f1566026a94"
EVIDENCE = Path(__file__).resolve().parent


def run_case(name, commit, pattern, test_file, expected_failures, log_name):
    baseline_path = {
        "pre-feature": "runtime/simulation.js",
        "first-implementation": "physics.js",
    }[name]
    with tempfile.TemporaryDirectory(
        prefix=f"vibereal-phys03-{name}-", dir="/dev/shm"
    ) as temporary:
        fixture = Path(temporary)
        shutil.copytree(ROOT / "web", fixture / "web")
        (fixture / "tests").mkdir()
        for test_name in ("behavior.test.cjs", "physics.test.cjs"):
            shutil.copyfile(
                ROOT / "tests" / test_name, fixture / "tests" / test_name
            )
        baseline = subprocess.check_output(
            ["git", "show", f"{commit}:web/{baseline_path}"],
            cwd=ROOT,
        )
        target = fixture / "web" / baseline_path
        target.write_bytes(baseline)
        command = [
            "node",
            "--test",
            f"--test-name-pattern={pattern}",
            test_file,
        ]
        result = subprocess.run(
            command,
            cwd=fixture,
            capture_output=True,
            text=True,
        )
        output = result.stdout + result.stderr
        output = "\n".join(line.rstrip() for line in output.splitlines()) + "\n"
        (EVIDENCE / log_name).write_text(output)
        marker = f"fail {expected_failures}"
        if result.returncode == 0 or marker not in output:
            raise RuntimeError(
                f"{name}: expected {expected_failures} failures; "
                f"exit={result.returncode}\n{output}"
            )
        print(f"PASS {name}: reproduced {expected_failures} expected failures")


def main():
    run_case(
        "pre-feature",
        PRE_FEATURE,
        "controller (inherits|follows)",
        "tests/behavior.test.cjs",
        2,
        "baseline-failures.log",
    )
    run_case(
        "first-implementation",
        FIRST_IMPLEMENTATION,
        "support motion prefers a moving support",
        "tests/physics.test.cjs",
        1,
        "mixed-support-baseline.log",
    )


if __name__ == "__main__":
    main()
