"""Fault-inject the actual desktop host's native JSONL transport.

python3 tests/desktop_transport.py build/vibereal-ipc
Uses only isolated temporary data and children started by this test. UI/GPU
responsiveness belongs to native_transport_macos/windows tests, not this test.
"""
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import queue
import subprocess
import sys
import tempfile
import threading
import time

from native_pipe import Studio


class Peer:
    def __init__(self, binary, folder, welcome_only=False):
        self.process = subprocess.Popen([str(binary), "--desktop-pipe", "--data-dir", str(folder)],
                                        stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                        stderr=subprocess.PIPE)
        self.messages = queue.Queue()
        self.session = None
        self.seq = 0
        self.received = 0
        self.welcome_only = welcome_only
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()

    def read(self):
        try:
            for line in self.process.stdout:
                self.messages.put(json.loads(line))
                if self.welcome_only:
                    return
        except BaseException as error:
            self.messages.put(error)
        finally:
            self.messages.put(None)

    def raw(self, data):
        self.process.stdin.write(data)
        self.process.stdin.flush()

    def send(self, kind, **fields):
        packet = {"type": kind, **fields}
        if self.session:
            self.seq += 1
            packet["ipc"] = {"session": self.session, "seq": self.seq}
        self.raw(json.dumps(packet).encode() + b"\n")

    def receive(self, kind, timeout=12):
        until = time.monotonic() + timeout
        while time.monotonic() < until:
            packet = self.messages.get(timeout=max(0, until-time.monotonic()))
            if isinstance(packet, BaseException):
                raise packet
            assert packet is not None, f"peer closed before {kind}"
            if self.session:
                ipc = packet["ipc"]
                assert ipc["session"] == self.session and self.received < ipc["seq"] <= 2**53-1
                self.received = ipc["seq"]
            if packet["type"] == kind:
                return packet
        raise AssertionError(f"missing {kind}")

    def hello(self, **changes):
        data = dict(protocol="vibereal.desktop", minVersion=1, maxVersion=1,
                    role="editor", features=Studio.features)
        data.update(changes)
        self.send("hello", **data)
        reply = self.receive("welcome")
        self.session = reply["session"]
        return reply

    def rejected(self, expected=None):
        reply = self.receive("connectionError")
        assert len(reply["message"].encode()) <= 4096 and reply["message"]
        if expected:
            assert expected in reply["message"], reply
        assert self.process.wait(timeout=7) != 0
        return reply

    def close(self):
        if self.process.poll() is None:
            self.process.kill()
            self.process.wait(timeout=5)
        self.process.stdin.close()
        self.reader.join(2)
        self.process.stdout.close()
        self.process.stderr.close()


def case(binary, base, name):
    peer = Peer(binary, base/name, welcome_only=name in ("blocked-output", "closed-output"))
    started = time.monotonic()
    try:
        if name == "ready-before-hello":
            peer.send("ready")
            peer.rejected("버전")
        elif name == "handshake-timeout":
            peer.rejected("연결 확인 시간")
            assert 4.5 < time.monotonic()-started < 8
        elif name in ("wrong-version", "wrong-role", "missing-feature"):
            data = dict(protocol="vibereal.desktop", minVersion=1, maxVersion=1,
                        role="editor", features=Studio.features)
            if name == "wrong-version":
                data.update(minVersion=2, maxVersion=2)
            elif name == "wrong-role":
                data["role"] = "player"
            else:
                data["features"] = Studio.features[:-1]
            peer.send("hello", **data)
            peer.rejected()
        else:
            peer.hello()
            if name == "replay":
                peer.send("ping", nonce=1)
                peer.receive("pong")
                peer.seq -= 1
                peer.send("ping", nonce=2)
                peer.rejected("순서")
            elif name == "other-session":
                peer.session = "X"*26
                peer.send("ready")
                peer.session = None  # the host correctly replies on its original session
                peer.rejected("연결")
            elif name == "oversize-no-newline":
                peer.raw(b"x"*((14 << 20)+1))
                peer.rejected("14 MiB")
            elif name == "partial-timeout":
                peer.raw(b'{"type":"ready"')
                peer.rejected("완성")
                assert 4.5 < time.monotonic()-started < 9
            elif name == "partial-eof":
                peer.raw(b'{"type":"ready"}')
                peer.process.stdin.close()
                peer.rejected("완성")
            elif name == "heartbeat-timeout":
                peer.rejected("10초")
                assert 9.5 < time.monotonic()-started < 14
            elif name == "malformed-then-valid":
                peer.raw(b"broken json\n")
                peer.receive("notice")
                peer.send("ping", nonce=1)
                assert peer.receive("pong")["nonce"] == 1
                peer.send("quit")
                assert peer.process.wait(timeout=5) == 0
            elif name == "quit-during-initial-load":
                peer.send("ready")
                peer.send("ping", nonce=1)
                peer.receive("pong")
                peer.send("quit")
                assert peer.process.wait(timeout=5) == 0
            elif name == "duplicate-key":
                meta = json.dumps({"session":peer.session,"seq":1})
                peer.raw((f'{{"type":"quit","type":"ready","ipc":{meta}}}\n').encode())
                peer.rejected("형식")
            elif name == "blocked-output":
                peer.send("ready")
                # After welcome the peer deliberately never drains stdout. The
                # state/mesh fills the OS pipe, but termination must still occur.
                assert peer.process.wait(timeout=13) != 0
                assert time.monotonic()-started < 13
            elif name == "closed-output":
                peer.reader.join(2)
                peer.process.stdout.close()
                peer.send("ready")
                # EPIPE must run cleanup and report an ordinary error, rather
                # than the Unix SIGPIPE action terminating the host mid-cleanup.
                assert peer.process.wait(timeout=7) == 1
            else:
                raise AssertionError(name)
        assert not (base/name/"project.json").exists(), "failed connection changed project"
        return name
    finally:
        peer.close()


def main():
    binary = Path(sys.argv[1]).resolve()
    names = ["ready-before-hello", "handshake-timeout", "wrong-version", "wrong-role",
             "missing-feature", "replay", "other-session", "oversize-no-newline",
             "partial-timeout", "partial-eof", "heartbeat-timeout",
             "malformed-then-valid", "duplicate-key", "blocked-output", "quit-during-initial-load", "closed-output"]
    with tempfile.TemporaryDirectory(prefix="vibereal-transport-") as folder:
        with ThreadPoolExecutor(max_workers=4) as pool:
            results = list(pool.map(lambda name: case(binary, Path(folder), name), names))
    for name in results:
        print(f"PASS desktop transport: {name}")
    print(f"PASS {len(results)} actual-host transport fault scenarios")


if __name__ == "__main__":
    main()
