"""Exercise a built desktop host and its actual engine subprocesses over stdio.

Run with Python 3: tests/native_pipe.py PATH_TO_VIBEREAL_EXECUTABLE
The test creates its own project directory and targets only this host's children.
"""

import argparse
import json
import math
import os
from pathlib import Path
import queue
import signal
import subprocess
import tempfile
import threading
import time


class Studio:
    features = ["scene.v12", "mesh.v2","mesh.indexed.v1", "mesh.pbr.textureMaps.v1", "mesh.pbr.alphaMode.v1", "behavior.v7", "input.edges.v1", "heartbeat.v1","prefabs.v1", "runtime.registry.v1", "mesh.catalog.v1", "runtime.pbr.v1", "runtime.pbr.baseColorTexture.v1", "runtime.pbr.normalMap.v1", "runtime.pbr.metalRoughnessMap.v1", "game.ui.runtime.v1", "runtime.debugger.v1"]

    def __init__(self, binary, directory, arguments=None, *, auto_runtime_ack=True,
                 ui_viewport=(1280, 720)):
        # This headless peer acknowledges CPU resource delivery only. It does
        # not allocate GPU buffers or constitute native rendering verification.
        # A synthetic physical viewport is explicit and independent of authored
        # reference size. Production native peers report actual drawable pixels.
        if (not isinstance(ui_viewport, (tuple, list)) or len(ui_viewport) != 2 or
                any(type(value) not in (int, float) or not math.isfinite(value) or
                    not 1 <= value <= 16384 for value in ui_viewport)):
            raise ValueError("CPU UI viewport needs two finite dimensions in 1..16384")
        self.ui_viewport = tuple(ui_viewport)
        self.auto_runtime_ack = auto_runtime_ack
        self.process = subprocess.Popen(
            # The diagnostic listener would fail to bind this port. A stdio session
            # must start without opening an HTTP listener.
            [str(binary), *(arguments if arguments is not None else
                           ["--desktop-pipe", "--port", "-1", "--data-dir", str(directory)])],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE,
            encoding="utf-8", bufsize=1)
        self.packets = queue.Queue()
        self.session = None
        self.sequence = 0
        self.received_sequence = 0
        self.nonce = 0
        self.send_lock = threading.Lock()
        self.stopped = threading.Event()
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()
        role = "player" if arguments and "--player-pipe" in arguments else "editor"
        try:
            self.send("hello", protocol="vibereal.desktop", minVersion=1, maxVersion=1,
                      role=role, features=self.features)
            welcome = self.expect("welcome", timeout=7)
            assert welcome["protocol"] == "vibereal.desktop" and welcome["version"] == 1
            assert welcome["role"] == role and set(self.features) <= set(welcome["features"])
            assert welcome["limits"] == {
                "requestBytes": 24 << 20, "messageBytes": 64 << 20,
                "pendingMessages": 64, "pendingBytes": 96 << 20,
                "sendPendingBytes": 32 << 20, "heartbeatMs": 2000,
                "timeoutMs": 10000, "handshakeMs": 5000, "writeTimeoutMs": 5000}
            self.heartbeat = threading.Thread(target=self.ping, daemon=True)
            self.heartbeat.start()
        except BaseException:
            self.process.kill()
            self.process.wait()
            self.process.stdin.close()
            self.reader.join(2)
            self.process.stdout.close()
            raise

    def read(self):
        try:
            for line in self.process.stdout:
                packet = json.loads(line)
                if packet["type"] == "welcome":
                    assert self.session is None and "ipc" not in packet, packet
                    self.session = packet["session"]
                    assert len(self.session) == 26 and self.session.isascii() and self.session.isalnum()
                elif self.session:
                    meta = packet.pop("ipc")
                    assert meta["session"] == self.session
                    assert type(meta["seq"]) is int and self.received_sequence < meta["seq"] <= 2**53-1
                    self.received_sequence = meta["seq"]
                else:
                    assert packet["type"] == "connectionError", packet
                if packet["type"] == "pong":
                    assert 0 < packet["nonce"] <= self.nonce
                    continue
                if packet["type"] == "runtimePrepare" and self.auto_runtime_ack:
                    extra = {}
                    if packet.get("ui") is not None:
                        extra["uiViewport"] = dict(width=self.ui_viewport[0],
                                                   height=self.ui_viewport[1], revision=1)
                    self.send("runtimePrepared", visitEpoch=packet["visitEpoch"],
                              resourceRevision=packet["resourceRevision"], ok=True, **extra)
                self.packets.put(packet)
        except BaseException as error:
            self.packets.put(error)
        finally:
            self.packets.put(None)

    def send(self, command, **data):
        with self.send_lock:
            packet = {"type": command, **data}
            if command != "hello":
                assert self.session
                self.sequence += 1
                packet["ipc"] = {"session": self.session, "seq": self.sequence}
            self.process.stdin.write(json.dumps(packet) + "\n")
            self.process.stdin.flush()

    def send_raw(self, line):
        with self.send_lock:
            self.process.stdin.write(line)
            self.process.stdin.flush()

    def ping(self):
        while not self.stopped.wait(2):
            try:
                self.nonce += 1
                self.send("ping", nonce=self.nonce)
            except (OSError, ValueError):
                return

    def expect(self, kind, condition=lambda packet: True, timeout=12):
        deadline = time.monotonic() + timeout
        last = None
        while time.monotonic() < deadline:
            try:
                msg = self.packets.get(timeout=max(0, deadline - time.monotonic()))
            except queue.Empty:
                break
            if msg is None:
                raise RuntimeError(f"Desktop host exited while waiting for {kind}")
            if isinstance(msg, BaseException):
                raise msg
            if msg["type"] == kind and condition(msg):
                return msg
            last = (msg["type"], msg.get("message", ""))
        raise AssertionError(f"Timed out waiting for {kind} (last event {last})")

    def close(self):
        self.stopped.set()
        self.heartbeat.join(2)
        try:
            if self.process.poll() is None:
                self.send("quit")
                # No more client messages follow quit. Half-close the request
                # pipe while the reader keeps draining the host's final output.
                # This also releases a pending synchronous stdin read when Wine
                # inherits a Unix pipe instead of a native Win32 pipe.
                self.process.stdin.close()
                self.process.wait(timeout=5)
            if self.process.returncode != 0:
                raise AssertionError("Desktop host failed on shutdown")
        finally:
            if self.process.poll() is None:
                self.process.kill()
                self.process.wait()
            self.process.stdin.close()
            self.reader.join(2)
            if self.reader.is_alive():
                raise AssertionError("Desktop host output did not reach EOF after shutdown")
            self.process.stdout.close()
            while True:
                try:
                    packet = self.packets.get_nowait()
                except queue.Empty:
                    break
                if isinstance(packet, BaseException):
                    raise AssertionError("Invalid desktop host output during shutdown") from packet


def engine_pids(parent, binary):
    if os.name == "nt":
        command = (f"Get-CimInstance Win32_Process -Filter 'ParentProcessId={parent}'"
                   " | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress")
        output = subprocess.check_output(["powershell.exe", "-NoProfile", "-Command", command],
                                         encoding="utf-8").strip()
        entries = json.loads(output) if output else []
        if isinstance(entries, dict):
            entries = [entries]
        return {int(p["ProcessId"]) for p in entries if p.get("ExecutablePath") and
                Path(p["ExecutablePath"]).resolve() == binary and
                (p.get("CommandLine") or "").strip().endswith(" --engine-child")}
    rows = subprocess.check_output(["ps", "-axo", "pid=,ppid=,command="], encoding="utf-8")
    found = set()
    for row in rows.splitlines():
        fields = row.split(None, 2)
        if len(fields) == 3 and fields[1] == str(parent) and fields[2] == f"{binary} --engine-child":
            found.add(int(fields[0]))
    return found


def freeze(pid):
    if os.name != "nt":
        os.kill(pid, signal.SIGSTOP)
        return
    import ctypes
    from ctypes import wintypes
    api = ctypes.WinDLL("kernel32", use_last_error=True)
    api.OpenThread.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
    api.OpenThread.restype = wintypes.HANDLE
    api.SuspendThread.argtypes = [wintypes.HANDLE]
    api.SuspendThread.restype = wintypes.DWORD
    api.CloseHandle.argtypes = [wintypes.HANDLE]
    threads = subprocess.check_output(
        ["powershell.exe", "-NoProfile", "-Command", f"(Get-Process -Id {pid}).Threads.Id"],
        encoding="utf-8", timeout=5).split()
    if not threads:
        raise AssertionError("No engine threads to freeze")
    for thread_id in threads:
        handle = api.OpenThread(0x0002, False, int(thread_id))  # THREAD_SUSPEND_RESUME
        if not handle:
            raise ctypes.WinError(ctypes.get_last_error())
        try:
            if api.SuspendThread(handle) == 0xFFFFFFFF:
                raise ctypes.WinError(ctypes.get_last_error())
        finally:
            api.CloseHandle(handle)


def wait_gone(studio, binary, pid):
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        if pid not in engine_pids(studio.process.pid, binary):
            return
        time.sleep(0.05)
    raise AssertionError(f"Engine process {pid} was not reaped")


def play(studio, binary, player_id, rock_id, restarting=False):
    studio.send("play")
    if restarting:
        studio.expect("state", lambda p: not p["playing"])
    studio.expect("state", lambda p: p["playing"])
    first = studio.expect("frame")["frame"]
    actor = next(p for p in first["poses"] if p["id"] == player_id)
    studio.send("input", keys=["KeyW"], jump=0, paused=False)
    def moving(frame):
        poses = {obj["id"]: obj["p"] for obj in frame["frame"]["poses"]}
        return poses[actor["id"]][2] != actor["p"][2] and poses[rock_id][1] < 4.9
    studio.expect("frame", moving)
    children = engine_pids(studio.process.pid, binary)
    assert len(children) == 1, f"Expected one child engine of our desktop host, got {children}"
    return children.pop()


def check(binary, directory):
    studio = Studio(binary, directory)
    saved = directory / "frozen-worker.vibereal.json"
    try:
        studio.send("ready")
        original = studio.expect("state")["scene"]
        mesh = studio.expect("mesh", timeout=45)
        assert set(part["id"] for part in mesh["parts"]) == {"", *(o["id"] for o in original["objects"])}
        assert not (directory / "instance.json").exists(), "Desktop unexpectedly created web instance info"
        studio.send_raw("broken json\n")
        studio.expect("notice", lambda p: "입력" in p["message"])
        studio.send("project", name=original["name"], theme=original["theme"], goal=0.5)
        studio.expect("notice", lambda p: "정수" in p["message"])
        after_invalid = directory / "after-invalid.vibereal.json"
        studio.send("save", path=str(after_invalid))
        studio.expect("notice", lambda p: "저장" in p["message"])
        assert json.loads(after_invalid.read_text(encoding="utf-8")) == original
        # An ordinary edit autosaves and replaces the baked geometry. Undo and redo
        # must restore the project itself; packets may supersede unfinished bakes.
        studio.send("add", kind="rock")
        changed = studio.expect("state", lambda p: p["canUndo"])["scene"]
        assert len(changed["objects"]) == len(original["objects"]) + 1
        studio.send("undo")
        assert studio.expect("state", lambda p: p["canRedo"])["scene"] == original
        studio.send("redo")
        assert studio.expect("state", lambda p: p["canUndo"])["scene"] == changed
        rock_id = changed["objects"][-1]["id"]
        studio.send("plan", prompt="선택한 바위를 높이 5에서 떨어뜨려 줘", selection=rock_id)
        changed = studio.expect("state")["scene"]
        rock = next(o for o in changed["objects"] if o["id"] == rock_id)
        assert rock["y"] == 5 and rock["body"]["kind"] == "dynamic"
        obj = directory / "test-rock.obj"
        obj.write_text("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n", encoding="ascii")
        studio.send("obj", path=str(obj), selection=rock_id)
        changed = studio.expect("state")["scene"]
        model = next(o for o in changed["objects"] if o["id"] == rock_id)["model"]
        assert sorted(model["indices"]) == [0, 1, 2]
        latest_ids = {"", *(o["id"] for o in changed["objects"])}
        # A single triangle has 72 bytes of xyzrgb, or 96 characters of base64.
        mesh = studio.expect("mesh", lambda p: any(v["id"] == rock_id and len(v["vertices"]) == 96
                                                   for v in p["parts"]), timeout=45)
        assert {part["id"] for part in mesh["parts"]} == latest_ids

        player_id = next(o["id"] for o in changed["objects"] if o["type"] == "player")
        pid = play(studio, binary, player_id, rock_id)
        freeze(pid)
        started = time.monotonic()
        studio.send("save", path=str(saved))
        studio.expect("notice", lambda p: "저장" in p.get("message", ""), timeout=2.5)
        assert json.loads(saved.read_text(encoding="utf-8")) == changed
        studio.send("stop")
        studio.expect("state", lambda p: not p["playing"], timeout=1.5)
        assert time.monotonic() - started < 3, "Stop waited for the engine watchdog"
        wait_gone(studio, binary, pid)

        restarted = play(studio, binary, player_id, rock_id)
        assert restarted != pid
        previous = restarted
        restarted = play(studio, binary, player_id, rock_id, restarting=True)
        assert restarted != previous
        wait_gone(studio, binary, previous)
        os.kill(restarted, signal.SIGTERM if os.name == "nt" else signal.SIGKILL)
        studio.expect("state", lambda p: not p["playing"] and "엔진" in p["message"])
        wait_gone(studio, binary, restarted)

        final_run = play(studio, binary, player_id, rock_id)
        assert final_run != restarted
        freeze(final_run)
        studio.expect("state", lambda p: not p["playing"] and "응답" in p["message"], timeout=8)
        wait_gone(studio, binary, final_run)
    finally:
        studio.close()

    restored = Studio(binary, directory)
    try:
        restored.send("ready")
        assert restored.expect("state")["scene"] == changed
    finally:
        restored.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="vibereal-native-ipc-") as tmp:
        check(args.binary.resolve(strict=True), Path(tmp))
    print("PASS native IPC, scene replacement/restore, save and stop during freeze, crash/restart and watchdog")
