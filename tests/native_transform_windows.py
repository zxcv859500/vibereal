"""Test Windows transform controls and the native matrix/GPU packet consumers.

This is an isolated display-protocol fixture, not a Go host/physics test.
Compile native_transform_windows.cpp with LLVM-MinGW, then pass --controller
and the Windows studio helper with --helper. On macOS pass --wine and a dedicated
--wine-prefix initialized by wineboot. No user project or credentials are opened.
"""
import argparse
import base64
import json
import os
from pathlib import Path
import queue
import secrets
import struct
import subprocess
import tempfile
import threading
import time


class Window:
    def __init__(self, command, env, log_path):
        self.log_path = log_path
        self.log = log_path.open("w")
        self.process = subprocess.Popen(command, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                        stderr=self.log, text=True, encoding="utf-8", bufsize=1)
        self.messages = queue.Queue()
        self.session = secrets.token_hex(13)
        self.sequence = 0
        self.received_sequence = 0
        self.send_lock = threading.Lock()
        self.negotiated = False
        threading.Thread(target=self.read, daemon=True).start()

    def read(self):
        try:
            for line in self.process.stdout:
                message = json.loads(line)
                if message.get("type") == "hello":
                    assert not self.negotiated and message["protocol"] == "vibereal.desktop"
                    assert message["minVersion"] <= 1 <= message["maxVersion"]
                    assert set(StudioFeatures) <= set(message["features"])
                    self.negotiated = True
                    self.send(dict(type="welcome",protocol="vibereal.desktop",version=1,role=message["role"],
                                   session=self.session,features=StudioFeatures,limits=StudioLimits),bare=True)
                    continue
                meta = message.pop("ipc")
                assert self.negotiated and meta["session"] == self.session
                assert type(meta["seq"]) is int and self.received_sequence < meta["seq"] <= 2**53-1
                self.received_sequence = meta["seq"]
                if message.get("type") == "ping":
                    self.send(dict(type="pong",nonce=message["nonce"]))
                else:
                    self.messages.put(message)
        except BaseException as error:
            self.messages.put(error)

    def wait(self, kind, timeout=20):
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            try:
                message = self.messages.get(timeout=.1)
            except queue.Empty:
                if self.process.poll() is not None:
                    raise AssertionError(f"Window exited before {kind}: {self.log_path.read_text()[-1500:]}")
                continue
            if isinstance(message,BaseException): raise message
            if message.get("type") == kind:
                return message
        raise AssertionError(f"Window did not send {kind}")

    def send(self, message, bare=False):
        with self.send_lock:
            message = dict(message)
            if not bare:
                assert self.negotiated
                self.sequence += 1
                message["ipc"] = dict(session=self.session,seq=self.sequence)
            self.process.stdin.write(json.dumps(message, ensure_ascii=False) + "\n")
            self.process.stdin.flush()

    def close(self):
        try:
            self.process.stdin.close()
        except BrokenPipeError:
            pass
        try:
            self.process.wait(timeout=.5)
        except subprocess.TimeoutExpired:
            self.process.terminate()
            self.process.wait(timeout=5)
        self.log.close()


StudioFeatures = ["scene.v12","mesh.v2","mesh.indexed.v1","mesh.pbr.textureMaps.v1","mesh.pbr.alphaMode.v1","behavior.v7","input.edges.v1","heartbeat.v1","prefabs.v1","runtime.registry.v1","mesh.catalog.v1","runtime.pbr.v1","runtime.pbr.baseColorTexture.v1","runtime.pbr.normalMap.v1","runtime.pbr.metalRoughnessMap.v1","game.ui.runtime.v1","runtime.debugger.v1"]
StudioLimits = dict(requestBytes=24<<20,messageBytes=64<<20,pendingMessages=64,pendingBytes=96<<20,
                    sendPendingBytes=32<<20,heartbeatMs=2000,timeoutMs=10000,handshakeMs=5000,writeTimeoutMs=5000)


def fixture(playing=False):
    objects = [
        dict(id="player", type="player", name="플레이어", x=0, y=0, z=0, scale=1),
        dict(id="gate", type="gate", name="관문", x=8, y=0, z=0, scale=1),
        dict(id="parent", type="rock", name="부모 바위", x=-8, y=0, z=0, scale=1),
        dict(id="child", type="rock", name="자식 바위", x=2, y=0, z=0, scale=1,
             parentId="parent", rotation=[0, 0, 0], scale3=[1, 1, 1], color="#ff9900"),
    ]
    transforms = []
    for obj in objects:
        x = obj["x"] - (8 if obj["id"] == "child" else 0)
        matrix = [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, 0, 0, 1]
        transforms.append(dict(id=obj["id"], p=[x, 0, 0], q=[0, 0, 0, 1], matrix=matrix))
    # A full affine matrix wins over p/q: following or drawing p would place the
    # orange triangle off the center pixel, so the GPU check observes the choice.
    if playing:
        transforms[0]["p"] = [40, 0, 40]
        transforms[0]["matrix"] = [2, 0, 0, 0, 1, .5, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1]
    scene = dict(version=4, name="변환 검증", theme="grove", goal=0, speed=4, objects=objects)
    state = dict(type="state", scene=scene, transforms=transforms, playing=playing,
                 settings={"provider": "local"}, message="회전·부모 검증", backend="opengl",
                 activeLevelId="level-1", projectName="변환 검증", startLevelId="level-1",
                 levels=[dict(id="level-1", name="변환 검증", gates=[])])
    vertices = [-2, 0, 0, 1, .5, 0, 2, 0, 0, 1, .5, 0, 0, 4, 0, 1, .5, 0]
    encoded = base64.b64encode(struct.pack("<18f", *vertices)).decode()
    mesh = dict(type="mesh", parts=[dict(id=obj["id"], vertices=encoded) for obj in objects])
    return state, mesh, transforms


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--helper", required=True, type=Path)
    parser.add_argument("--controller", required=True, type=Path)
    parser.add_argument("--wine", type=Path)
    parser.add_argument("--wine-prefix", type=Path)
    args = parser.parse_args()
    env = dict(os.environ)
    if args.wine:
        if not args.wine_prefix:
            parser.error("--wine needs an isolated --wine-prefix")
        env.update(WINEPREFIX=str(args.wine_prefix.resolve()), WINEDEBUG="-all", MVK_CONFIG_LOG_LEVEL="0")
    launcher = [str(args.wine.resolve())] if args.wine else []
    helper = launcher + [str(args.helper.resolve())]
    with tempfile.TemporaryDirectory(prefix="vibereal-native-transform-") as temporary:
        stage = Path(temporary)
        window = Window(helper + ["--backend", "opengl"], env, stage / "editor.log")
        try:
            window.wait("ready")
            for legacy in (True, False):
                state, mesh, _ = fixture()
                expected = dict(state["scene"]["objects"][2])
                if legacy:
                    state["scene"]["version"] = 1
                    for key in ("parentId", "rotation", "scale3"):
                        state["scene"]["objects"][3].pop(key, None)
                    state["transforms"][3]["p"][0] = 2
                    state["transforms"][3]["matrix"][12] = 2
                else:
                    state["scene"]["objects"][2].update(rotation=[0, 0, 0], scale3=[1, 1, 1])
                window.send(state)
                window.send(mesh)
                time.sleep(.8)
                result = subprocess.run(launcher + [str(args.controller.resolve()), "--identity"], env=env,
                                        capture_output=True, text=True, encoding="utf-8", timeout=20)
                assert result.returncode == 0, result.stdout + result.stderr
                update = window.wait("update")["object"]
                assert update == expected, ("legacy no-op" if legacy else "explicit identity", update)
                print(("Legacy no-op: " if legacy else "Explicit identity reset: ") + result.stdout.strip())
            state, mesh, _ = fixture()
            window.send(state)
            window.send(mesh)
            time.sleep(.8)
            result = subprocess.run(launcher + [str(args.controller.resolve())], env=env,
                                    capture_output=True, text=True, encoding="utf-8", timeout=20)
            assert result.returncode == 0, result.stdout + result.stderr
            update = window.wait("update")["object"]
            assert update["id"] == "child" and update["parentId"] == "parent", update
            assert update["rotation"] == [10, 45, -20] and update["scale3"] == [2, 1, .5], update
            assert update["color"] == "#ff9900", update
            print(result.stdout.strip())
        finally:
            window.close()

        window = Window(helper + ["--game", "--smoke-game", "--backend", "opengl"], env, stage / "player.log")
        try:
            window.wait("ready")
            state, mesh, transforms = fixture(playing=True)
            window.send(state)
            window.send(mesh)
            for _ in range(3):
                time.sleep(.12)
                window.send(dict(type="frame", frame=dict(poses=transforms, hidden=[],
                            status=dict(collected=0, goal=0, message="변환 프레임 검증"))))
            window.process.wait(timeout=10)
            window.log.flush()
            reports = []
            for line in window.log_path.read_text().splitlines():
                try:
                    report = json.loads(line)
                    if report.get("type") == "native-game": reports.append(report)
                except ValueError:
                    pass
            assert window.process.returncode == 0, reports
            report = next(r for r in reports if r.get("ok") and r.get("backend") == "opengl")
            red, green, blue = report["rgb"]
            assert report["poses"] == 4 and red >= 245 and 120 <= green <= 135 and blue <= 10, report
            print("Native game affine frame and GPU center pixel:", report)
        finally:
            window.close()


if __name__ == "__main__":
    main()
