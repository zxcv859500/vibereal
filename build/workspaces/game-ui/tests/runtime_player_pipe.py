"""Exercise current gameplayer source over pipes using private fixture packages.

The binary must be built with -tags gameplayer. These fixture packages exercise
ReadProject and the actual player/worker/engine, not export templates or native
windows. All fixture inputs and the report remain under the new output folder.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import queue
import shutil
import struct
import time

from native_pipe import Studio, engine_pids


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def fixture(binary, output, modern):
    scene = {"version": 5 if modern else 2, "name": "Player recovery fixture",
             "theme": "grove", "rules": {"mode": "custom" if modern else "collect", "seconds": 60},
             "goal": 0 if modern else 1, "speed": 4.2,
             "objects": [{"id": "hero", "type": "player", "name": "Hero",
                          "x": 0, "y": 0, "z": 0, "scale": 1}]}
    if not modern:
        scene["objects"] += [
            {"id": "gem", "type": "crystal", "name": "Gem", "x": 10, "y": 0, "z": 0, "scale": 1},
            {"id": "exit", "type": "gate", "name": "Exit", "x": 20, "y": 0, "z": 0, "scale": 1}]
    project = {"version": 5 if modern else 3, "name": "Read-only player fixture",
               "startLevelId": "room", "activeLevelId": "room", "levels": [{"id": "room", "scene": scene}]}
    payload = json.dumps(project, ensure_ascii=False).encode("utf-8")
    package = output / ("modern" if modern else "legacy")
    executable = package / "Contents/MacOS/Game"
    executable.parent.mkdir(parents=True)
    shutil.copy2(binary, executable)
    if os.name == "nt":
        with executable.open("ab") as stream:
            stream.write(payload + hashlib.sha256(payload).digest() + struct.pack("<Q", len(payload)) + b"VIBEREAL-GAME-v1!")
    else:
        resource = package / "Contents/Resources/game.json"
        resource.parent.mkdir(parents=True)
        resource.write_bytes(payload)
    return executable.resolve(), package


def readonly_barrier(peer, output, forbidden=()):
    target = output / "must-not-save.json"
    peer.send("save", path=str(target))
    deadline = time.monotonic() + 10
    while True:
        try:
            packet = peer.packets.get(timeout=max(0, deadline - time.monotonic()))
        except queue.Empty:
            raise AssertionError("Player read-only barrier timed out")
        assert isinstance(packet, dict), packet
        assert packet["type"] not in forbidden, packet["type"]
        if packet["type"] == "notice" and "사용할 수 없는" in packet["message"]:
            break
    assert not target.exists(), "Player accepted an authoring command"


def check(binary, output, modern):
    executable, package = fixture(binary, output, modern)
    before = {str(p.relative_to(package)): digest(p) for p in package.rglob("*") if p.is_file()}
    peer = Studio(executable, output, arguments=["--player-pipe"], auto_runtime_ack=False)
    visits, cases = [], []

    def ack(packet, ok=True):
        peer.send("runtimePrepared", visitEpoch=packet["visitEpoch"],
                  resourceRevision=packet["resourceRevision"], ok=ok,
                  message="injected player GPU failure" if not ok else "")

    def prepared():
        packet = peer.expect("runtimePrepare", timeout=45)
        assert not engine_pids(peer.process.pid, executable), "Player started before preparation ACK"
        if visits:
            assert packet["visitEpoch"] != visits[-1]["visitEpoch"]
            assert packet["resourceRevision"] > visits[-1]["resourceRevision"]
            assert packet["registryConfig"]["session"] != visits[-1]["registryConfig"]["session"]
        visits.append(packet)
        return packet

    def idle_resync():
        peer.send("ready")
        state = peer.expect("state")
        assert state["player"] and not state["playing"]
        assert "settings" not in state and "canUndo" not in state
        peer.expect("mesh")
        readonly_barrier(peer, output, forbidden=("frame", "runtimePrepare"))
        assert not engine_pids(peer.process.pid, executable), "Idle ready restarted gameplay"

    try:
        peer.send("ready")
        if modern:
            first = prepared()
            ack(first, False)
            peer.expect("state", lambda p: not p["playing"] and "injected player GPU failure" in p["message"])
            idle_resync()
            cases.append("prepare failure stops; idle ready restores without restart")
            peer.send("playGame")
            current = prepared()
            ack(first)
            readonly_barrier(peer, output, forbidden=("frame",))
            assert not engine_pids(peer.process.pid, executable)
            ack(current)
            cases.append("explicit restart uses new tokens and rejects stale ACK")
        peer.expect("frame", timeout=15)
        pid = engine_pids(peer.process.pid, executable)
        assert len(pid) == 1
        peer.send("ready")
        assert peer.expect("state")["playing"]
        readonly_barrier(peer, output, forbidden=("mesh", "runtimePrepare"))
        assert engine_pids(peer.process.pid, executable) == pid
        cases.append("playing ready preserves engine and runtime catalog")
        peer.send("stop")
        peer.expect("state", lambda p: not p["playing"])
        assert not engine_pids(peer.process.pid, executable)
        idle_resync()
        cases.append("explicit stop works with or without a runtime token")
        peer.send("playGame")
        if modern:
            current = prepared()
            ack(current)
        peer.expect("frame", timeout=15)
        assert len(engine_pids(peer.process.pid, executable)) == 1
        cases.append("manual restart after stop runs real engine")
        if modern:
            ack(current, False)
            peer.expect("state", lambda p: not p["playing"] and "injected player GPU failure" in p["message"])
            idle_resync()
            cases.append("published failure stops engine without automatic restart")
        readonly_barrier(peer, output)
        cases.append("authoring commands remain forbidden")
    finally:
        peer.close()
    after = {str(p.relative_to(package)): digest(p) for p in package.rglob("*") if p.is_file()}
    assert before == after, "Player mutated its fixture package"
    cases.append("package bytes and file set unchanged")
    return {"mode": "modern" if modern else "legacy", "cases": cases,
            "visits": len(visits), "resourceRevisions": [p["resourceRevision"] for p in visits],
            "packageInputs": before}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    binary = args.binary.resolve(strict=True)
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=False)
    report = {"result": "RUNNING", "binarySHA256": digest(binary),
              "scriptSHA256": digest(Path(__file__)),
              "limitations": ["Private source-built gameplayer and CPU peer; no export template, native window, GPU or release validation."]}
    destination = output / "report.json"
    destination.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    try:
        report["checks"] = []
        for modern in (True, False):
            report["checks"].append(check(binary, output, modern))
            destination.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
        report["result"] = "PASS_CPU_PEER_SOURCE_PLAYER"
    except BaseException as error:
        report.update(result="FAIL", error=str(error))
        raise
    finally:
        destination.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps(report, ensure_ascii=False))
