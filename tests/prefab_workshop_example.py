"""Validate and, when a current host is present, play the prefab workshop.

This source example requires the unpublished Studio 1.14 format-11 host.
The optional host is read from VIBEREAL_PREFAB_EXAMPLE_HOST or
VIBEREAL_DOCKER_EDITOR_OUTPUT; the Linux suite builds that host first.
"""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import tempfile

from behavior_pipe import open_project, save
from expressions_pipe import frame, tap, variables
from native_pipe import Studio


ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / "examples/Prefabs-Workshop.vibereal.json"


def check_project_contract(project: dict[str, object]) -> None:
    assert project["version"] == 11
    assert project["startLevelId"] == "a"
    assert {level["id"] for level in project["levels"]} == {"a", "b"}
    assert len(project["prefabs"]) == 1
    assert len(project["prefabInstances"]) == 2
    definition = project["prefabs"][0]
    assert definition["name"] == "공방 문"
    assert {item["id"] for item in definition["inputs"]["actors"]} == {"actor_1"}
    assert {item["id"] for item in definition["inputs"]["variables"]} == {"variable_1"}
    assert {item["id"] for item in definition["inputs"]["signals"]} == {"signal_1"}
    assert {item["id"] for item in definition["inputs"]["portals"]} == {"portal_1"}

    instances = {instance["levelId"]: instance for instance in project["prefabInstances"]}
    assert set(instances) == {"a", "b"}
    assert instances["a"]["bindings"] == {
        "actors": {"actor_1": "hero"},
        "variables": {"variable_1": "game:key"},
        "signals": {"signal_1": "public"},
        "portals": {"portal_1": {"levelId": "b", "actorId": "arrival"}},
    }
    assert instances["b"]["bindings"]["portals"] == {
        "portal_1": {"levelId": "a", "actorId": "arrival"}
    }
    assert instances["a"]["overrides"] == []
    assert len(instances["b"]["overrides"]) == 2

    by_level = {level["id"]: level["scene"] for level in project["levels"]}
    assert by_level["a"]["name"] == "청색 공방"
    assert by_level["b"]["name"] == "황금 공방"
    assert all(scene["logic"]["version"] == 6 for scene in by_level.values())


def play_example(host: Path, project: dict[str, object], source_sha256: str) -> dict[str, object]:
    instances = {instance["levelId"]: instance for instance in project["prefabInstances"]}
    with tempfile.TemporaryDirectory(prefix="vibereal-prefab-example-") as temp:
        store = Path(temp) / "store"
        studio = Studio(host, store)
        try:
            studio.send("ready")
            studio.expect("state")
            studio.expect("mesh")
            state = open_project(studio, EXAMPLE, project["name"])
            assert len(state["prefabs"]) == 1 and len(state["prefabInstances"]) == 2
            saved = save(studio, Path(temp) / "round-trip.json")
            assert saved == project

            studio.send("playGame")
            started = studio.expect("state", lambda p: p["playing"] and p["activeLevelId"] == "a")
            for level_id in ("a", "b"):
                instance = instances[level_id]
                open_key = instance["ids"]["variables"]["entity:door:opens"]
                pulse_key = instance["ids"]["variables"]["level:pulseCount"]
                frame(studio, lambda value, key=open_key: variables(value).get(key) == 0)
                tap(studio)
                opened = frame(
                    studio,
                    lambda value, opened=open_key, pulse=pulse_key:
                    variables(value).get(opened) == 1 and variables(value).get(pulse) == 1,
                )
                root_id = instance["ids"]["objects"]["door"]
                assert opened["logic"]["transforms"][root_id]["rotation"] == [0, 90, 0]
                tap(studio)
                next_level = "b" if level_id == "a" else "a"
                studio.expect("state", lambda p, wanted=next_level: p["playing"] and p["activeLevelId"] == wanted)

            studio.send("stop")
            studio.expect("state", lambda p: not p["playing"] and p["editLevelId"] == "a")
            assert save(studio, Path(temp) / "after-play.json") == project
        finally:
            studio.close()

        reopened = Studio(host, store)
        try:
            reopened.send("ready")
            reopened.expect("state")
            reopened.expect("mesh")
            assert save(reopened, Path(temp) / "restart.json") == project
        finally:
            reopened.close()

    current_sha256 = hashlib.sha256(EXAMPLE.read_bytes()).hexdigest()
    assert current_sha256 == source_sha256
    return {
        "host": str(host.resolve()),
        "hostSha256": hashlib.sha256(host.read_bytes()).hexdigest(),
        "example": str(EXAMPLE.relative_to(ROOT)),
        "exampleSha256": current_sha256,
        "checks": [
            "format-11 sample opens and round-trips through the real Go host",
            "first and second level prefab instances execute interaction, wait, rotation and signal",
            "both authored levels remain unchanged after the A-to-B-to-A play trip",
            "the same source reopens in a fresh host without changing",
        ],
        "scope": "Linux source host and engine children; no packaged game, native GUI, GPU, Mac or Windows acceptance.",
    }


def main() -> None:
    raw = EXAMPLE.read_bytes()
    project = json.loads(raw)
    check_project_contract(project)
    host_value = os.environ.get("VIBEREAL_PREFAB_EXAMPLE_HOST") or os.environ.get("VIBEREAL_DOCKER_EDITOR_OUTPUT")
    host = Path(host_value) if host_value else Path("/tmp/vibereal-editor")
    result: dict[str, object] = {
        "result": "PASS",
        "example": str(EXAMPLE.relative_to(ROOT)),
        "exampleSha256": hashlib.sha256(raw).hexdigest(),
        "checks": ["format-11 example contains cross-level bindings and an instance override"],
        "scope": "Project contract only; packaged/native acceptance is not included.",
    }
    if host.is_file():
        result = {"result": "PASS", **play_example(host.resolve(), project, hashlib.sha256(raw).hexdigest())}
    print(json.dumps(result, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
