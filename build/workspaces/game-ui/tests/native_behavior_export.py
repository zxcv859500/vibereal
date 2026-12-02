"""Verify v5 behavior in exported Key-and-Door and travel native games.

This uses the packaged game hosts and their engine children, without the editor.
Pass --wine and an existing --wine-prefix to test Windows x64 from macOS.
GPU/window smoke tests are separate and must not be inferred from this test.
"""
import argparse
import hashlib
import os
from pathlib import Path
import tempfile

from native_pipe import Studio


def run_game(path, wine, directory):
    args = ["--player-pipe"]
    return Studio(wine, directory, [str(path), *args]) if wine else Studio(path, directory, args)


def frame(game, predicate=lambda f: True):
    return game.expect("frame", lambda p: predicate(p["frame"]))["frame"]


def input_keys(game, keys):
    game.send("input", keys=keys, jump=0, paused=False)


def start(game):
    game.send("ready")
    state = game.expect("state", lambda p: p["playing"])
    assert state["scene"]["version"] == 5
    assert state["scene"]["rules"]["mode"] == "custom"
    return state, frame(game)


def key_and_door(game):
    state, initial = start(game)
    assert initial["logic"]["variables"] == {
        "level:has_key": False, "entity:door:door_state_door": "closed"}
    input_keys(game, ["KeyD"])
    frame(game, lambda f: next(p["p"][0] for p in f["poses"] if p["id"] == "hero") >= 4)
    # Back-to-back down/up must survive the host's latest-input coalescing.
    input_keys(game, ["KeyE"])
    input_keys(game, [])
    opened = frame(game, lambda f: f["logic"]["variables"]["entity:door:door_state_door"] == "open")
    assert opened["logic"]["variables"]["level:has_key"] is True
    assert opened["logic"]["collision"]["door"] is False and "key" in opened["hidden"]
    assert opened["logic"]["transforms"]["door"]["rotation"] == [0, 90, 0]
    assert len(next(p["matrix"] for p in opened["poses"] if p["id"] == "door")) == 16
    game.send("playGame")
    restarted = game.expect("state", lambda p: p["playing"])
    assert restarted["activeLevelId"] == state["activeLevelId"]
    reset = frame(game)
    assert reset["logic"]["variables"] == initial["logic"]["variables"]
    assert "key" not in reset["hidden"]
    assert reset["logic"]["collision"].get("door", True) is True
    assert "door" not in reset["logic"]["transforms"]
    print("PASS: exported key/door entity movement, E tap, scoped values, visibility/collision/rotation and restart")


def travel(game):
    state, initial = start(game)
    expected = {"game:travel": 0, "level:visits": 1, "entity:zone:state": "new"}
    assert state["activeLevelId"] == "first" and initial["logic"]["variables"] == expected
    input_keys(game, ["KeyE"])
    game.expect("state", lambda p: p["playing"] and p["activeLevelId"] == "second")
    for _ in range(5):
        second = frame(game)["logic"]["variables"]
        assert second == {"game:travel": 1, "level:visits": 1, "entity:zone:state": "new"}
    input_keys(game, [])
    input_keys(game, ["KeyE"])
    game.expect("state", lambda p: p["playing"] and p["activeLevelId"] == "first")
    returned = frame(game)["logic"]["variables"]
    assert returned == {"game:travel": 2, "level:visits": 2, "entity:zone:state": "visited"}
    game.send("playGame")
    game.expect("state", lambda p: p["playing"] and p["activeLevelId"] == "first")
    assert frame(game)["logic"]["variables"] == expected
    print("PASS: exported two-level travel, held-E suppression, game/level/entity state restoration and restart")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--key-game", required=True, type=Path)
    parser.add_argument("--travel-game", required=True, type=Path)
    parser.add_argument("--wine", type=Path)
    parser.add_argument("--wine-prefix", type=Path)
    args = parser.parse_args()
    wine = args.wine.resolve(strict=True) if args.wine else None
    if wine:
        assert args.wine_prefix, "--wine requires an existing --wine-prefix"
        prefix = args.wine_prefix.resolve(strict=True)
        os.environ.update(WINEPREFIX=str(prefix), WINEDEBUG="-all", MVK_CONFIG_LOG_LEVEL="0")
    with tempfile.TemporaryDirectory(prefix="vibereal-export-behavior-") as temporary:
        for path, test in ((args.key_game, key_and_door), (args.travel_game, travel)):
            path = path.resolve(strict=True)
            digest = hashlib.sha256(path.read_bytes()).digest()
            game = run_game(path, wine, Path(temporary))
            try:
                test(game)
            finally:
                game.close()
            assert hashlib.sha256(path.read_bytes()).digest() == digest


if __name__ == "__main__":
    main()
