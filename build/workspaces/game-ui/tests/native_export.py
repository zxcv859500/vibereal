"""Export all native targets and exercise a relocated macOS game through its real engine.

Run on macOS with Python 3: tests/native_export.py PATH_TO_EDITOR
The test uses isolated authoring data and never opens the user's project.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import struct
import tempfile
import zipfile

from native_pipe import Studio, engine_pids

ROOT = Path(__file__).resolve().parents[1]


def pose(packet):
    return next(p["p"] for p in packet["frame"]["poses"] if p["id"] == "player-1")


def check(binary, base):
    author = base / "author"
    author.mkdir()
    project = json.loads((ROOT / "examples/Portal-Trail.vibereal.json").read_text())
    project["activeLevelId"] = "frost-ruins"
    village = project["levels"][0]["scene"]
    village["physics"] = {"gravity":9.81}
    village["objects"].append({"id":"falling", "type":"rock", "name":"낙하 바위", "x":-3,
        "y":3, "z":2, "scale":1, "body":{"kind":"dynamic", "shape":"box", "mass":2, "friction":.5, "bounce":0}})
    unused = dict(project["assets"][0], id="unused", name="배치하지 않은 모델")
    project["assets"].append(unused)
    source = base / "author-project.json"
    source.write_text(json.dumps(project))
    # Exporting should read only the game, including when the author has saved settings.
    secret_marker = "export-must-not-copy-editor-credential-reference"
    (author / "settings.json").write_text(json.dumps({"provider":"local", "secretRef":secret_marker}))
    editor = Studio(binary, author)
    outputs = {}
    try:
        editor.send("ready")
        editor.expect("state")
        editor.send("open", path=str(source))
        editor.expect("state", lambda s:s["editLevelId"] == "frost-ruins")
        for target, extension in [("macos-universal", ".zip"), ("windows-amd64", ".exe"), ("windows-arm64", ".exe")]:
            destination = base / (target + extension)
            editor.send("exportNative", target=target, path=str(destination))
            editor.expect("notice", lambda n: "내보냈습니다" in n["message"], timeout=60)
            assert destination.is_file()
            outputs[target] = destination
        sentinel = base / "keep-existing.exe"
        sentinel.write_bytes(b"existing file")
        editor.send("exportNative", target="missing", path=str(sentinel))
        editor.expect("notice", lambda n:"실패" in n["message"])
        assert sentinel.read_bytes() == b"existing file"
        assert not list(base.glob(".vibereal-export-*"))
    finally:
        editor.close()

    for target, machine in [("windows-amd64", 0x8664), ("windows-arm64", 0xaa64)]:
        image = outputs[target].read_bytes()
        magic = b"VIBEREAL-GAME-v1!"
        footer_size = 32 + 8 + len(magic)
        assert image.endswith(magic)
        length = struct.unpack_from("<Q", image, len(image)-len(magic)-8)[0]
        data = image[-footer_size-length:-footer_size]
        assert hashlib.sha256(data).digest() == image[-footer_size:-footer_size+32]
        assert struct.unpack_from("<H", image, struct.unpack_from("<I",image,60)[0]+4)[0] == machine
        exported = json.loads(data)
        assert len(exported["assets"]) == 1 and len(exported["levels"]) == 2
        assert exported["startLevelId"] == "pine-village"
        assert secret_marker.encode() not in image

    relocated = base / "다른 컴퓨터의 게임"
    relocated.mkdir()
    with zipfile.ZipFile(outputs["macos-universal"]) as archive:
        for entry in archive.infolist():
            archive.extract(entry, relocated)
            mode = entry.external_attr >> 16
            if mode:
                (relocated / entry.filename).chmod(mode & 0o777)
    bundle = next(relocated.glob("*.app"))
    payload = bundle / "Contents/Resources/game.json"
    original = payload.read_bytes()
    assert len(json.loads(original)["assets"]) == 1
    assert secret_marker.encode() not in original
    shutil.rmtree(author)
    source.unlink()

    executable = (bundle / "Contents/MacOS/Game").resolve()
    game = Studio(executable, base, arguments=["--player-pipe"])
    try:
        game.send("ready")
        start = game.expect("state", lambda s:s["playing"])
        assert start["player"] and start["activeLevelId"] == "pine-village"
        assert "settings" not in start and "canUndo" not in start
        game.expect("frame")
        rejected = base / "should-not-save.json"
        game.send("save", path=str(rejected))
        game.expect("notice", lambda n:"사용할 수 없는" in n["message"])
        assert not rejected.exists()
        game.send("input", keys=[], jump=0, paused=True)
        first = game.expect("frame")["frame"]
        for _ in range(5):
            paused = game.expect("frame")["frame"]
        assert first["poses"] == paused["poses"]
        game.send("input", keys=[], jump=0, paused=False)
        game.expect("frame", lambda f:next(p["p"][1] for p in f["frame"]["poses"] if p["id"]=="falling") < 1)
        game.send("input", keys=["KeyW"], jump=0, paused=False)
        game.expect("state", lambda s:s["activeLevelId"] == "frost-ruins" and s["playing"])
        game.expect("frame", lambda f:pose(f)[2] < .85)
        game.send("input", keys=["KeyS"], jump=0, paused=False)
        game.expect("state", lambda s:s["activeLevelId"] == "pine-village" and s["playing"])
        game.expect("frame", lambda f:pose(f)[2] > 1.3)
        game.send("input", keys=["KeyW"], jump=0, paused=False)
        game.expect("state", lambda s:s["activeLevelId"] == "frost-ruins" and s["playing"])
        game.send("playGame")
        game.expect("state", lambda s:s["activeLevelId"] == "pine-village" and s["playing"])
        frame = game.expect("frame")
        assert frame["frame"]["hidden"] == []
        assert all(abs(a-b)<.01 for a,b in zip(pose(frame), [0,0,2.6]))
        game.send("input", keys=["KeyW"], jump=0, paused=False)
        game.expect("state", lambda s:s["activeLevelId"] == "frost-ruins" and s["playing"])
        won = game.expect("frame", lambda f:f["frame"]["status"]["mode"] == "won", timeout=20)
        assert won["frame"]["hidden"] == ["crystal-1"]
        # The packaged runtime launches its own executable for isolated physics.
        children = engine_pids(game.process.pid, executable)
        assert len(children) == 1
        os.kill(next(iter(children)), signal.SIGKILL)
        failed = game.expect("state", lambda s:not s["playing"])
        assert failed["player"] and "settings" not in failed
        game.send("playGame")
        game.expect("state", lambda s:s["activeLevelId"] == "pine-village" and s["playing"])
        assert game.expect("frame")["frame"]["hidden"] == []
        assert payload.read_bytes() == original
    finally:
        game.close()
    assert not list(bundle.rglob("settings.json"))
    assert not list(bundle.rglob("project.json"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    if os.name != "posix" or not Path("/System/Library").exists():
        parser.error("Run the relocated macOS player test on macOS.")
    with tempfile.TemporaryDirectory(prefix="vibereal-native-export-test-") as folder:
        check(args.binary.resolve(strict=True), Path(folder))
    print("PASS native exports, isolated relocation, shared assets, start level, pause, physics, two-way travel, restart, win and crash recovery")
