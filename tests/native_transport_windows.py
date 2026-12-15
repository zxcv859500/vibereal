"""Exercise the production Windows transport in a real Win32 message loop.

Build native_transport_windows.cpp with transport.cpp and pass --controller.
--wine/--wine-prefix use an existing isolated Wine environment; no configuration
or user project is modified. The mock peer uses actual inherited OS pipes.
"""
import argparse
import base64
import struct
import copy
import hashlib
import json
import os
from pathlib import Path
import queue
import subprocess
import threading
import time

from native_transform_windows import StudioFeatures, StudioLimits, Window
import tempfile
import shutil

SESSION = "NativeTransportTest1234567"
assert len(SESSION) == 26


def pipe_lines(stream):
    # Use raw reads so closing a finished Wine process cannot wait on a Python
    # BufferedReader lock held by a background thread awaiting inherited EOF.
    pending = b""
    descriptor = stream.fileno()
    try:
        while True:
            block = os.read(descriptor, 65536)
            if not block: return
            pending += block
            lines = pending.split(b"\n")
            pending = lines.pop()
            yield from lines
    except OSError:
        return


class Peer:
    def __init__(self, launcher, mode="normal", auto_pong=True, stop_read=False, auto_eof=True):
        self.process = subprocess.Popen([*launcher, mode], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                        stderr=subprocess.PIPE)
        self.packets = queue.Queue()
        self.diagnostics = []
        self.lock = threading.Lock()
        self.seq = self.received = 0
        self.auto_pong = auto_pong
        self.stop_read = stop_read
        self.auto_eof = auto_eof
        self.gate = threading.Event()
        self.reader = threading.Thread(target=self.read, daemon=True)
        self.reader.start()
        self.errors = threading.Thread(target=self.stderr, daemon=True)
        self.errors.start()
        # The read cancellation barrier may close the transport before the
        # independent writer emits hello. This test never needs a handshake.
        if mode == "cancel-read":
            self.hello = dict(role="editor")
            return
        self.hello = self.expect("hello")
        assert self.hello == dict(type="hello",protocol="vibereal.desktop",minVersion=1,maxVersion=1,
                                  role="player" if mode=="player" else "editor",features=StudioFeatures)

    def read(self):
        try:
            for line in pipe_lines(self.process.stdout):
                data = json.loads(line)
                if data["type"] != "hello":
                    meta = data.pop("ipc")
                    assert meta["session"] == SESSION
                    assert type(meta["seq"]) is int and self.received < meta["seq"] <= 2**53-1
                    self.received = meta["seq"]
                if data["type"] == "ping" and self.auto_pong:
                    self.send(dict(type="pong",nonce=data["nonce"]))
                else:
                    self.packets.put(data)
                if data["type"] == "quit" and self.auto_eof:
                    with self.lock:self.process.stdin.close()
                if data["type"] == "ready" and self.stop_read:
                    self.gate.wait()
        except (BrokenPipeError, OSError):
            pass
        except BaseException as error:
            self.packets.put(error)

    def stderr(self):
        for line in pipe_lines(self.process.stderr):
            try:
                self.diagnostics.append(json.loads(line))
            except ValueError:
                self.diagnostics.append(dict(type="stderr",text=line.decode(errors="replace")))

    def expect(self, kind, timeout=7):
        deadline = time.monotonic()+timeout
        while time.monotonic()<deadline:
            try:data=self.packets.get(timeout=max(.01,deadline-time.monotonic()))
            except queue.Empty:raise AssertionError((kind,self.diagnostics))
            if isinstance(data,BaseException): raise data
            if data.get("type")==kind:return data
        raise AssertionError(kind)

    def raw(self, value):
        with self.lock:
            self.process.stdin.write(value)
            self.process.stdin.flush()

    def send(self, value, bare=False, seq=None, session=SESSION):
        with self.lock:
            value=dict(value)
            if not bare:
                self.seq = self.seq+1 if seq is None else seq
                value["ipc"]=dict(session=session,seq=self.seq)
            self.process.stdin.write(json.dumps(value,separators=(",",":"),ensure_ascii=False).encode()+b"\n")
            self.process.stdin.flush()

    def welcome(self, change=None):
        value=dict(type="welcome",protocol="vibereal.desktop",version=1,role=self.hello["role"],session=SESSION,
                   features=StudioFeatures.copy(),limits=copy.deepcopy(StudioLimits))
        if change:change(value)
        self.send(value,bare=True)

    def ready(self):
        self.welcome();self.expect("ready")

    def wait(self, failed=True, ticks=0):
        code=self.process.wait(timeout=20)
        self.errors.join(2)
        reports=[p for p in self.diagnostics if p.get("type")=="report"]
        assert code==0 and len(reports)==1,(code,self.diagnostics)
        result=reports[0]
        assert result["errors"]==int(failed) and result["closed"]==int(failed),self.diagnostics
        assert result["finishMs"]<1000 and result["ticks"]>=ticks,result
        assert not any(p.get("type")=="harnessTimeout" for p in self.diagnostics),self.diagnostics
        workers=[p for p in self.diagnostics if p.get("type")=="workers"]
        assert workers==[dict(type="workers",remaining=0)],self.diagnostics
        return result

    def cleanup(self):
        self.gate.set()
        if self.process.poll() is None:self.process.kill()
        self.process.wait(timeout=5)
        for stream in (self.process.stdin,self.process.stdout,self.process.stderr):
            try:stream.close()
            except (BrokenPipeError,OSError):pass
        self.reader.join(1);self.errors.join(1)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--controller",required=True,type=Path)
    parser.add_argument("--helper",type=Path,help="Also inspect real editor/player failure panes")
    parser.add_argument("--wine",type=Path);parser.add_argument("--wine-prefix",type=Path)
    parser.add_argument("--only",help="Run cases containing this text")
    args=parser.parse_args()
    launcher=[str(args.controller.resolve(strict=True))]
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve(strict=True)),WINEDEBUG="-all",MVK_CONFIG_LOG_LEVEL="0")
        launcher.insert(0,str(args.wine.resolve(strict=True)))
    count=0
    def case(name, action, mode="normal", **extra):
        nonlocal count
        if args.only and args.only not in name:return
        peer=Peer(launcher,mode,**extra)
        try:action(peer)
        finally:peer.cleanup()
        count+=1;print("PASS",name,flush=True)

    def normal(peer):
        time.sleep(.15)
        assert peer.packets.empty(),"ready escaped before welcome"
        peer.ready();peer.send(dict(type="notice",message="input"))
        for i in range(8):
            down=peer.expect("input");up=peer.expect("input")
            assert down["keys"]==["KeyE"] and up["keys"]==[]
            assert down["jump"]==i and up["jump"]==i+1
        assert peer.expect("save")["path"]=="marker"
        time.sleep(2.2)
        peer.send(dict(type="notice",message="close"))
        peer.expect("quit");peer.wait(False,ticks=20)
    case("normal editor handshake, FIFO E taps, jump, heartbeat, quit",normal)
    case("normal player role",normal,mode="player")

    def game_ui_responses(peer):
        peer.ready()
        # These are reliable replies, not replaceable world-frame snapshots.
        # Hold delivery so consecutive replies of each new type share a queue.
        preview=dict(type="gameUIPreview",uiRequestId="preview-1",projectRevision="revision-1",
                     screenId="hud",draftRevision="draft-1",
                     projection=dict(screenId="hud",modal=False,width=1280,height=720,scale=1.0,
                                     nodes=[dict(id="score",type="text",text="점수\u0000표시",
                                                 rect=dict(x=12.5,y=4.25,width=240,height=64),
                                                 clip=dict(x=0,y=0,width=1280,height=720))]))
        preview_error=dict(type="gameUIPreview",uiRequestId="preview-2",projectRevision="revision-1",
                           screenId="hud",draftRevision="draft-2",error="변수 연결을 확인하세요.")
        png="iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAAEUlEQVR4nGP4nyLyX6TifwMAFGYEgqm7UaIAAAAASUVORK5CYII="
        image=dict(type="gameUIImage",uiRequestId="image-1",projectRevision="revision-1",
                   imageId="logo",name="공용 로고",png=png,width=2,height=1,
                   sha256=hashlib.sha256(base64.b64decode(png)).hexdigest())
        second_image=dict(image,uiRequestId="image-2",name="다음 응답")
        expected=[preview,preview_error,image,second_image,dict(type="notice",message="close")]
        for packet in expected:peer.send(packet)
        peer.expect("quit");peer.wait(False,ticks=100)
        received=[d["packet"] for d in peer.diagnostics if d.get("type")=="received"]
        canonical=lambda packets:json.dumps(packets,ensure_ascii=False,sort_keys=True,separators=(",",":"))
        assert canonical(received)==canonical(expected),(received,expected)
    case("game UI preview/image reliable FIFO preserves full bodies",game_ui_responses,mode="hold")

    def unknown_host_message(peer):
        peer.ready();peer.send(dict(type="gameUIFuture",uiRequestId="unknown"));peer.wait()
    case("game UI extension still rejects unknown host message",unknown_host_message)

    mutations={
        "protocol":lambda x:x.update(protocol="old"),"version":lambda x:x.update(version=2),
        "role":lambda x:x.update(role="player"),"missing feature":lambda x:x["features"].pop(),
        "duplicate feature":lambda x:x["features"].append(x["features"][0]),
        "unicode feature":lambda x:x["features"].append("기능"),
        "space feature":lambda x:x["features"].append("future optional"),
        "null session":lambda x:x.update(session=None),"invalid session":lambda x:x.update(session="!"*26),
        "null limits":lambda x:x.update(limits=None),"smaller limit":lambda x:x["limits"].update(messageBytes=1),
        "float limit":lambda x:x["limits"].update(heartbeatMs=2000.0),
        "case mismatch":lambda x:x.update(Protocol=x.pop("protocol")),
    }
    for name,change in mutations.items():
        def reject(peer,change=change):peer.welcome(change);peer.wait()
        case("reject welcome "+name,reject)
    def optional(peer):
        peer.welcome(lambda x:x["features"].append("future.optional"));peer.expect("ready")
        peer.send(dict(type="notice",message="close"));peer.wait(False)
    case("unknown optional feature",optional)

    def invalid(peer,line):peer.ready();peer.raw(line);peer.wait()
    case("duplicate JSON key",lambda p:invalid(p,b'{"type":"notice","type":"notice"}\n'))
    case("trailing JSON document",lambda p:invalid(p,b'{} {}\n'))
    case("missing metadata",lambda p:invalid(p,b'{"type":"notice","message":"old host"}\n'))
    def alias(peer):
        peer.ready();peer.send(dict(type="notice",message="case",IPC={"session":SESSION,"seq":1}));peer.wait()
    case("metadata case alias alongside valid field",alias)
    def bad_seq(peer,value):peer.ready();peer.send(dict(type="notice",message="bad"),seq=value);peer.wait()
    case("zero sequence",lambda p:bad_seq(p,0))
    case("float sequence",lambda p:bad_seq(p,1.0))
    case("overflow sequence",lambda p:bad_seq(p,2**53))
    def replay(peer):
        peer.ready();peer.send(dict(type="notice",message="first"),seq=8)
        peer.send(dict(type="notice",message="replay"),seq=8);peer.wait()
    case("sequence gap accepted then replay rejected",replay)
    def old_session(peer):peer.ready();peer.send(dict(type="notice",message="old"),session="Z"*26);peer.wait()
    case("stale session",old_session)
    def unsolicited(peer):peer.ready();peer.send(dict(type="pong",nonce=1));peer.wait()
    case("unsent pong",unsolicited)
    def bare_error(peer):peer.send(dict(type="connectionError",message="계약 불일치"),bare=True);peer.wait()
    case("pre-handshake error",bare_error)
    def eof(peer,partial):
        peer.ready()
        if partial:peer.raw(b'{"type":"notice"')
        peer.process.stdin.close();peer.wait()
    case("EOF",lambda p:eof(p,False));case("partial EOF",lambda p:eof(p,True))
    case("handshake timeout keeps GUI ticking",lambda p:p.wait(ticks=50))
    def heartbeat(peer):peer.ready();peer.wait(ticks=100)
    case("heartbeat timeout keeps GUI ticking",heartbeat,auto_pong=False)
    def partial(peer):peer.ready();peer.raw(b'{"type":"notice"');peer.wait(ticks=50)
    case("partial read timeout",partial)
    def stalled(peer):peer.ready();peer.send(dict(type="notice",message="send"));peer.wait(ticks=50)
    case("blocked write timeout keeps GUI ticking",stalled,mode="stall-send",stop_read=True)
    case("cancel between check and ReadFile",lambda p:p.wait(False),mode="cancel-read")
    def cancel_write(peer):peer.ready();peer.send(dict(type="notice",message="send"));peer.wait(False)
    case("cancel between check and WriteFile",cancel_write,mode="cancel-write",stop_read=True)
    def slow_quit(peer):
        peer.ready();peer.send(dict(type="notice",message="send-close"))
        time.sleep(1.2);assert peer.process.poll() is None
        peer.gate.set();peer.expect("plan");peer.expect("quit");peer.wait(False,ticks=20)
    case("normal close drains quit after slow reader",slow_quit,stop_read=True)
    def duplex_quit(peer):
        peer.ready();peer.send(dict(type="notice",message="send-close"))
        peer.send(dict(type="frame",payload="x"*(2<<20)))
        time.sleep(.3);assert peer.process.poll() is None
        peer.gate.set();peer.expect("plan");peer.expect("quit")
        time.sleep(.3);assert peer.process.poll() is None,"closed before host EOF"
        peer.send(dict(type="notice",message="host finishing queued output"))
        with peer.lock:peer.process.stdin.close()
        peer.wait(False,ticks=10)
        received=[p.get("packet",{}).get("message") for p in peer.diagnostics if p.get("type")=="received"]
        assert "host finishing queued output" in received,peer.diagnostics
    case("normal close drains both directions until host EOF",duplex_quit,stop_read=True,auto_eof=False)
    def stalled_quit(peer):
        peer.ready();peer.send(dict(type="notice",message="send-close"));peer.wait(False,ticks=50)
    case("normal close deadline keeps GUI ticking",stalled_quit,stop_read=True)
    def shortcut_quit(peer):
        peer.ready();peer.send(dict(type="notice",message="shortcut-close"));peer.expect("quit");peer.wait(False)
    case("system close shortcut drains quit",shortcut_quit)
    for launch_mode in ("launch-reader","launch-writer","launch-watch"):
        if not args.only or "launch" in args.only:
            process=subprocess.Popen([*launcher,launch_mode],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
            try:
                process.wait(timeout=8)
                data=[json.loads(line) for line in process.stderr]
                assert process.returncode==0 and dict(type="workers",remaining=0) in data,data
                result=next(p for p in data if p["type"]=="report")
                assert result["errors"]==1 and result["closed"]==1,data
                print("PASS",launch_mode,"failure reaps all workers",flush=True);count+=1
            finally:
                if process.poll() is None:process.kill();process.wait()
                for stream in (process.stdin,process.stdout,process.stderr):stream.close()
    def send_flood(peer):peer.ready();peer.send(dict(type="notice",message="send"));peer.wait()
    case("outgoing in-flight byte budget",send_flood,mode="flood-send",stop_read=True)
    def receive_flood(peer):
        peer.ready()
        for i in range(65):peer.send(dict(type="notice",message=str(i)))
        peer.wait(ticks=100)
    case("incoming packet count budget",receive_flood,mode="hold")
    def decoded_budget(peer):
        peer.ready()
        # Each packet costs 24 MiB wire + 18 MiB decoded. The third must be
        # rejected before allocating its decoded buffer, even below 64 packets.
        mesh=dict(type="mesh",parts=[dict(id="mesh",vertices="AAAA"*(6<<20))])
        for _ in range(3):peer.send(mesh)
        peer.wait(ticks=100)
        messages=[p.get("message","") for p in peer.diagnostics if p.get("type")=="connectionError"]
        assert messages and "메모리 한도" in messages[0],messages
    case("wire plus decoded mesh budget",decoded_budget,mode="hold")
    def held(peer):
        peer.ready();peer.send(dict(type="notice",message="hold"))
        deadline=time.monotonic()+3
        while not peer.diagnostics and time.monotonic()<deadline:time.sleep(.01)
        time.sleep(.05)
        for i in range(64):peer.send(dict(type="notice",message=str(i)))
        peer.wait(ticks=100)
    case("delivered batch remains in queue budget",held,mode="hold-batch")
    def coalesced(peer):
        peer.ready()
        for i in range(200):peer.send(dict(type="frame",frame=dict(index=i)))
        peer.send(dict(type="notice",message="close"));peer.wait(False,ticks=100)
        frames=[p["packet"]["frame"]["index"] for p in peer.diagnostics if p.get("type")=="received" and p.get("packet",{}).get("type")=="frame"]
        assert frames==[199],frames
    case("adjacent frames coalesce in order",coalesced,mode="hold")
    # Transport-only fixtures: the shared C++ catalog test owns semantic GPU
    # plans. These exercise real decoding/queue boundaries when Windows exists.
    triangle=base64.b64encode(struct.pack('<18f',*[0.0]*18)).decode()
    quad=base64.b64encode(struct.pack('<24f',*[0.0]*24)).decode()
    pbr_values=[0,0,0,.7,.4,.2,0,1,0,1,0,0,.7,.4,.2,0,1,0,0,0,1,.7,.4,.2,0,1,0]
    pbr_triangle=base64.b64encode(struct.pack('<27f',*pbr_values)).decode()
    quad_indices=base64.b64encode(struct.pack('<6I',0,1,2,0,2,3)).decode()
    def runtime_packet():
        return dict(type="runtimePrepare",visitEpoch="visit_1",resourceRevision=1,
                    parts=[dict(id="env",vertices=triangle),dict(id="indexed",vertices=quad,indices=quad_indices),
                           dict(id="pbr",vertices=pbr_triangle,pbr=dict(roughness=.18,metalness=.72))])
    def runtime_prepare(peer):
        peer.ready();packet=runtime_packet();packet["parts"] += [dict(id=f"m{i}",vertices=triangle) for i in range(300)]
        peer.send(packet);peer.send(dict(type="runtimeCancel",visitEpoch="visit_1",resourceRevision=1))
        peer.send(dict(type="notice",message="close"));peer.wait(False)
        received=[d for d in peer.diagnostics if d.get("type")=="received"]
        decoded=next(d for d in received if d["packet"]["type"]=="runtimePrepare")
        resources={r["id"]:r for r in decoded["resources"]}
        assert len(decoded["resources"])==303 and all(r["vertices"]==3 for r in decoded["resources"].values() if r["id"]!="indexed"),decoded
        assert resources["indexed"]==dict(id="indexed",vertices=4,indices=6,pbr=False,roughness=.96,metalness=0),decoded
        assert resources["pbr"]==dict(id="pbr",vertices=3,indices=0,pbr=True,roughness=.18,metalness=.72),decoded
        assert "parts" not in decoded["packet"] and any(d["packet"]["type"]=="runtimeCancel" for d in received)
    case("runtime catalog decoding exceeds legacy part count",runtime_prepare)
    def runtime_boundary(peer):
        peer.ready()
        for i in (1,2):peer.send(dict(type="frame",frame=dict(index=i)))
        peer.send(runtime_packet())
        for i in (3,4):peer.send(dict(type="frame",frame=dict(index=i)))
        peer.send(dict(type="runtimeCancel",visitEpoch="visit_1",resourceRevision=1))
        for i in (5,6):peer.send(dict(type="frame",frame=dict(index=i)))
        peer.send(dict(type="notice",message="close"));peer.wait(False,ticks=100)
        sequence=[d["packet"]["frame"]["index"] if d["packet"]["type"]=="frame" else d["packet"]["type"] for d in peer.diagnostics if d.get("type")=="received"]
        assert sequence==[2,"runtimePrepare",4,"runtimeCancel",6,"notice"],sequence
    case("reliable runtime prepare cancel separate coalesced frames",runtime_boundary,mode="hold")
    def ui_ack_boundary(peer):
        peer.ready()
        for i in (1,2):peer.send(dict(type="frame",frame=dict(index=i)))
        ack=dict(type="runtimeUIAck",visitEpoch="visit_1",resourceRevision=1,
                 ack=dict(seq=1,visitEpoch="visit_1",status="applied",phase="paused"))
        peer.send(ack)
        for i in (3,4):peer.send(dict(type="frame",frame=dict(index=i)))
        peer.send(dict(type="notice",message="close"));peer.wait(False,ticks=100)
        packets=[d["packet"] for d in peer.diagnostics if d.get("type")=="received"]
        assert [p["type"] for p in packets]==["frame","runtimeUIAck","frame","notice"],packets
        assert packets[0]["frame"]["index"]==2 and packets[2]["frame"]["index"]==4,packets
        assert packets[1]==ack,packets
    case("UI reliable ACK body and frame barrier",ui_ack_boundary,mode="hold")
    for title,mutate in [
        ("empty geometry",lambda p:p["parts"][0].update(vertices="")),
        ("unknown part field",lambda p:p["parts"][0].update(extra=True)),
        ("noncanonical base64",lambda p:p["parts"][0].update(vertices=triangle+"\n")),
        ("nonfinite geometry",lambda p:p["parts"][0].update(vertices=base64.b64encode(struct.pack('<18f',float('nan'),*[0.0]*17)).decode())),
        ("out of range index",lambda p:p["parts"].append(dict(id="bad",vertices=quad,indices=base64.b64encode(struct.pack('<6I',0,1,2,0,2,4)).decode()))),
        ("partial index triangle",lambda p:p["parts"].append(dict(id="bad",vertices=quad,indices=base64.b64encode(struct.pack('<4I',0,1,2,3)).decode()))),
        ("PBR extra material field",lambda p:p["parts"][2]["pbr"].update(extra=True)),
        ("PBR missing material field",lambda p:p["parts"][2]["pbr"].pop("metalness")),
        ("PBR factor out of range",lambda p:p["parts"][2]["pbr"].update(roughness=1.01)),
        ("PBR stride mismatch",lambda p:p["parts"][2].update(vertices=triangle)),
        ("catalog part count",lambda p:p.update(parts=[dict(id=f"m{i}",vertices=triangle) for i in range(4354)])),
    ]:
        def reject_runtime(peer,mutate=mutate):
            peer.ready();packet=runtime_packet();mutate(packet);peer.send(packet);peer.wait()
        case("reject runtime "+title,reject_runtime)
    for feature in ("runtime.registry.v1","mesh.catalog.v1","runtime.pbr.v1","game.ui.runtime.v1","runtime.debugger.v1"):
        def reject_feature(peer,feature=feature):peer.welcome(lambda welcome:welcome["features"].remove(feature));peer.wait()
        case("require "+feature,reject_feature)
    def oversized(peer):
        peer.ready()
        try:peer.raw(b"x"*((64<<20)+1))
        except BrokenPipeError:pass
        peer.wait()
    case("oversized line rejected before LF",oversized)
    if args.helper and (not args.only or "failure UI" in args.only):
        with tempfile.TemporaryDirectory(prefix="vibereal-connection-ui-") as tmp:
            helper=Path(tmp)/"owned-error-helper.exe";shutil.copy2(args.helper,helper)
            owner_image="Z:"+str(helper.resolve()).replace("/","\\") if args.wine else str(helper.resolve())
            for player in (False,True):
                command=launcher[:-1]+[str(helper.resolve()),"--backend","opengl"]+(["--game"] if player else [])
                window=Window(command,dict(os.environ),Path(tmp)/("player.log" if player else "editor.log"))
                try:
                    window.wait("ready")
                    window.send(dict(type="connectionError",message="연결 회귀 오류 "*100+"연결 회귀 마지막 문장"))
                    result=subprocess.run([*launcher,"check-player" if player else "check-editor",owner_image],capture_output=True,text=True,timeout=15)
                    assert result.returncode==0,(result.returncode,result.stdout,result.stderr,window.log_path.read_text())
                    assert window.process.wait(timeout=5)==0,window.log_path.read_text()
                    print("PASS failure UI", "player" if player else "editor",flush=True);count+=1
                finally:window.close()
    print(f"PASS {count} real Win32 transport cases",flush=True)


if __name__=="__main__":main()
