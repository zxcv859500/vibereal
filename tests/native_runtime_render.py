"""Real Go host/worker/engine lifecycle, with an explicit CPU-only native peer.

This test never creates a native window or GPU resource. Native semantic/GPU
checks are separate; the peer deliberately withholds, rejects and replays ACKs.
"""
import argparse
import base64
import json
from pathlib import Path
import struct
import tempfile

from native_pipe import Studio, engine_pids


def check(binary, directory):
    scene = {"version": 5, "name": "Native lifecycle delivery", "theme": "grove",
             "rules": {"mode": "custom", "seconds": 60},
             "goal": 0, "speed": 4.2, "objects": [
                 {"id": "hero", "type": "player", "name": "Hero", "x": 0, "y": 0, "z": 0, "scale": 1},
                 {"id": "rock", "type": "rock", "name": "Rock", "x": 3, "y": 3, "z": 0, "scale": 1,
                  "body": {"kind": "dynamic", "shape": "box", "mass": 1, "friction": .5, "bounce": 0}}]}
    source = directory / "modern.vibereal.json"
    source.write_text(json.dumps(scene), encoding="utf-8")
    saved = directory / "saved.vibereal.json"
    peer = Studio(binary, directory, auto_runtime_ack=False)
    epochs, revisions, counts = [], [], []
    authoring = None

    def barrier():
        nonlocal authoring
        peer.send("save", path=str(saved))
        peer.expect("notice", lambda p: "저장" in p["message"])
        current = json.loads(saved.read_text(encoding="utf-8"))
        if authoring is None:
            authoring = current
        else:
            assert current == authoring

    def prepare():
        peer.send("play")
        packet = peer.expect("runtimePrepare", timeout=45)
        assert packet["visitEpoch"] not in epochs
        assert not revisions or packet["resourceRevision"] > revisions[-1]
        epochs.append(packet["visitEpoch"])
        revisions.append(packet["resourceRevision"])
        assert not engine_pids(peer.process.pid, binary), "Engine started before GPU ACK"
        assert len(packet["registryConfig"]["actors"]) == 2
        assert {p["prototypeId"] for p in packet["prototypeMeshes"]} == {
            p["id"] for p in packet["registryConfig"]["catalog"]}
        parts = {}
        for part in packet["parts"]:
            data = base64.b64decode(part["vertices"], validate=True)
            stride = 9 if "pbr" in part else 6
            assert data and len(data) % (stride * 12 if not part.get("indices") else stride * 4) == 0
            floats = struct.unpack("<" + "f" * (len(data) // 4), data)
            assert all(-1e6 <= f <= 1e6 for f in floats)
            assert all(0 <= f <= 1 for i, f in enumerate(floats) if i % stride in (3, 4, 5))
            if "pbr" in part:
                assert set(part["pbr"]) == {"roughness", "metalness"}
                assert 0 <= part["pbr"]["roughness"] <= 1 and 0 <= part["pbr"]["metalness"] <= 1
                for offset in range(0, len(floats), stride):
                    nx, ny, nz = floats[offset + 6:offset + 9]
                    assert .8 <= nx * nx + ny * ny + nz * nz <= 1.2
            assert part["id"] not in parts
            parts[part["id"]] = len(data) // (stride * 4)
        assert packet["environmentMeshKey"] in parts and sum(parts.values()) <= 600000
        counts.append(sum(parts.values()))
        return packet

    def ack(packet, ok=True, **extra):
        peer.send("runtimePrepared", visitEpoch=packet["visitEpoch"],
                  resourceRevision=packet["resourceRevision"], ok=ok, **extra)

    def stop_and_restore():
        peer.send("stop")
        peer.expect("runtimeCancel")
        restored = peer.expect("mesh")
        assert {part["id"] for part in restored["parts"]} == {"", "hero", "rock"}
        peer.expect("state", lambda p: not p["playing"])
        peer.send("ready")
        peer.expect("state", lambda p: not p["playing"])
        assert peer.expect("mesh") == restored
        assert not engine_pids(peer.process.pid, binary), "Device resync restarted gameplay"

    try:
        peer.send("ready")
        peer.expect("state")
        peer.send("open", path=str(source))
        state = peer.expect("state", lambda p: p["scene"]["name"] == scene["name"])
        scene = state["scene"]
        peer.expect("mesh", lambda p: {v["id"] for v in p["parts"]} == {"", "hero", "rock"}, timeout=45)
        barrier()

        first = prepare()
        stale = dict(first, visitEpoch="obsolete_visit")
        ack(stale)
        barrier()
        assert not engine_pids(peer.process.pid, binary)
        ack(first, False, message="injected GPU allocation failure")
        peer.expect("state", lambda p: not p["playing"] and "injected GPU allocation failure" in p["message"])
        assert not engine_pids(peer.process.pid, binary)

        second = prepare()
        assert second["registryConfig"]["session"] != first["registryConfig"]["session"]
        ack(second)
        frame = peer.expect("frame", timeout=12)["frame"]
        assert frame["visitEpoch"] == second["visitEpoch"] and frame["resourceRevision"] == second["resourceRevision"]
        assert frame["registry"]["session"] == second["registryConfig"]["session"]
        assert {p["id"] for p in frame["poses"]} == {"hero", "rock"}
        assert frame["camera"]["controller"]["actorId"] == "hero"
        pid = engine_pids(peer.process.pid, binary)
        assert len(pid) == 1
        ack(second)
        barrier()
        assert engine_pids(peer.process.pid, binary) == pid, "Duplicate ACK restarted the engine"
        peer.send("settings", backend="opengl")
        peer.expect("notice", lambda p: "플레이를 중지" in p["message"])
        assert engine_pids(peer.process.pid, binary) == pid
        stop_and_restore()

        third = prepare()
        stop_and_restore()
        ack(third)
        barrier()
        assert not engine_pids(peer.process.pid, binary), "Cancelled ACK revived an engine"

        fourth = prepare()
        ack(second)  # An earlier visit, with a lower catalog revision.
        barrier()
        assert not engine_pids(peer.process.pid, binary)
        ack(fourth)
        frame = peer.expect("frame", timeout=12)["frame"]
        assert frame["visitEpoch"] == fourth["visitEpoch"]
        ack(fourth, False, message="injected published frame failure")
        peer.expect("state", lambda p: not p["playing"] and "injected published frame failure" in p["message"])
        assert not engine_pids(peer.process.pid, binary)
        fifth = prepare()
        peer.expect("state", lambda p: not p["playing"] and "확인 시간이 초과" in p["message"], timeout=13)
        ack(fifth)
        barrier()
        assert not engine_pids(peer.process.pid, binary), "Expired ACK revived an engine"
    finally:
        peer.close()
    return {"result": "PASS_CPU_PEER_REAL_HOST_WORKER_ENGINE",
            "visits": len(epochs), "resourceRevisions": revisions, "residentVertices": counts,
            "cases": ["no engine before ACK", "stale ACK ignored", "GPU failure ACK stops preparation",
                      "matching ACK launches real child", "duplicate ACK preserves process", "backend switch guarded",
                      "pending stop cancels ACK", "old visit ACK cannot start new visit", "authoring file unchanged",
                      "stop restores editor geometry", "idle device resync preserves stopped gameplay",
                      "published frame failure stops engine", "prepare timeout and late ACK"],
            "limitations": ["CPU peer ACK only; no native window, GPU allocation or exported game tested."]}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="vibereal-runtime-render-") as temp:
        print(json.dumps(check(args.binary.resolve(strict=True), Path(temp)), ensure_ascii=False))
