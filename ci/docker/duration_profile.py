"""Summarize Go test JSON logs without changing their pass/fail result."""
from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any


GO_RUNS = ("go-normal", "go-gameplayer", "go-race")


def _sha256(path: Path) -> str:
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(block)
    return value.hexdigest()


def build_profile(results: Path, source_commit: str) -> dict[str, Any]:
    """Build per-command and per-test timings from any completed/partial Go logs."""
    command_path = results / "commands.json"
    command_records: dict[str, dict[str, Any]] = {}
    if command_path.is_file():
        try:
            records = json.loads(command_path.read_text(encoding="utf-8"))
            command_records = {entry["name"]: entry for entry in records if isinstance(entry, dict) and isinstance(entry.get("name"), str)}
        except (OSError, json.JSONDecodeError):
            command_records = {}

    runs: list[dict[str, Any]] = []
    for name in GO_RUNS:
        log_path = results / f"{name}.log"
        if not log_path.is_file():
            continue
        packages: dict[str, dict[str, Any]] = {}
        top_tests: list[dict[str, Any]] = []
        malformed_lines = 0
        with log_path.open(encoding="utf-8", errors="replace") as stream:
            for line in stream:
                try:
                    event = json.loads(line)
                except json.JSONDecodeError:
                    malformed_lines += 1
                    continue
                package = event.get("Package")
                if not isinstance(package, str):
                    continue
                stats = packages.setdefault(
                    package,
                    {
                        "package": package,
                        "status": "PARTIAL",
                        "elapsedSeconds": None,
                        "topLevelTestCount": 0,
                        "topLevelTestResultCounts": {"PASS": 0, "FAIL": 0, "SKIP": 0},
                    },
                )
                action = event.get("Action")
                test = event.get("Test")
                elapsed = event.get("Elapsed")
                if isinstance(test, str) and "/" not in test and action in ("pass", "fail", "skip"):
                    duration = elapsed if isinstance(elapsed, (int, float)) else 0.0
                    stats["topLevelTestCount"] += 1
                    stats["topLevelTestResultCounts"][action.upper()] += 1
                    top_tests.append({"package": package, "name": test, "action": action, "elapsedSeconds": round(duration, 3)})
                elif test is None and action in ("pass", "fail", "skip"):
                    stats["status"] = action.upper()
                    stats["elapsedSeconds"] = round(elapsed, 3) if isinstance(elapsed, (int, float)) else None

        record = command_records.get(name, {})
        runs.append(
            {
                "name": name,
                "status": record.get("status", "PARTIAL"),
                "elapsedSeconds": record.get("elapsedSeconds"),
                "log": log_path.name,
                "logSha256": _sha256(log_path),
                "malformedLineCount": malformed_lines,
                "packages": sorted(packages.values(), key=lambda item: (item["elapsedSeconds"] or 0, item["package"]), reverse=True),
                "slowestTests": sorted(top_tests, key=lambda item: item["elapsedSeconds"], reverse=True)[:20],
            }
        )
    return {
        "version": 1,
        "kind": "go-test-duration-profile",
        "commit": source_commit,
        "runs": runs,
    }
