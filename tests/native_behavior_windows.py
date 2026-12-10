"""Exercise Windows behavior forms against a real host and engine over native IPC.

Pass --host, --helper and --controller; macOS additionally needs --wine and an
isolated --wine-prefix. Only temporary projects are opened. Two injected notices
exercise draft preservation; successful applies are validated by the real host.
"""
import argparse
import json
import os
from pathlib import Path
import queue
import shutil
import subprocess
import tempfile
import threading
import time

from native_pipe import Studio
from native_transform_windows import Window


def fixture():
    def entity(id, name, x, components):
        return dict(id=id, name=name, type="entity", x=x, y=0, z=0, scale=1, components=components)
    return dict(version=5,name="행동 검증",theme="grove",goal=0,speed=4,
                rules=dict(mode="custom",seconds=60),physics=dict(gravity=9.81),
                objects=[entity("player","조작 엔티티",0,dict(render=dict(shape="player"),controller=dict(speed=4,jump=7.35))),
                         entity("switch","스위치",0,dict(render=dict(shape="box"))),
                         entity("door","문",5,dict(render=dict(shape="box"),collider=dict(kind="static",shape="box",mass=1,friction=.5,bounce=0,size=[1,2,1],offset=[0,1,0])))],
                logic=dict(version=1,variables=[],rules=[]))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ("host","helper","controller"): parser.add_argument("--"+name,required=True,type=Path)
    parser.add_argument("--wine",type=Path);parser.add_argument("--wine-prefix",type=Path)
    parser.add_argument("--notice-only",action="store_true",help="Check the behavior explanation layout without applying edits")
    args=parser.parse_args()
    launcher=[]
    if args.wine:
        assert args.wine_prefix,"--wine requires --wine-prefix"
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG="-all",MVK_CONFIG_LOG_LEVEL="0")
        launcher=[str(args.wine.resolve())]
    env=dict(os.environ)
    windows_host=args.host.suffix.lower()==".exe"
    def hostpath(path):
        value=str(path.resolve())
        return "Z:"+value.replace("/","\\") if windows_host and args.wine else value
    with tempfile.TemporaryDirectory(prefix="vibereal-behavior-ui-") as temporary:
        stage=Path(temporary);helper=stage/"owned-behavior-helper.exe";shutil.copy2(args.helper,helper)
        helper_arg="Z:"+str(helper.resolve()).replace("/","\\") if args.wine else str(helper.resolve())
        controller_args=launcher+[str(args.controller.resolve()),helper_arg]
        source=stage/"source.json";source.write_text(json.dumps(fixture(),ensure_ascii=False))
        host_args=["--desktop-pipe","--data-dir",hostpath(stage/"host")]
        host=Studio(args.wine.resolve(),stage,[str(args.host.resolve()),*host_args]) if windows_host and args.wine else Studio(args.host.resolve(),stage,host_args)
        window=None;stop=threading.Event();errors=[];updates=[];states=[];frames=[];inputs=[];threads=[]
        try:
            host.send("ready");host.expect("state");host.expect("mesh")
            host.send("open",path=hostpath(source));state=host.expect("state",lambda s:s["scene"]["name"]=="행동 검증");mesh=host.expect("mesh")
            assert state["componentCatalog"]["version"]==16
            window=Window(launcher+[str(helper.resolve()),"--backend","opengl"],env,stage/"window.log")
            window.wait("ready");window.send(state);window.send(mesh)
            if args.notice_only:
                result=subprocess.run(controller_args+["--notice"],env=env,capture_output=True,text=True,encoding="utf-8",timeout=20)
                assert result.returncode==0,result.stdout+result.stderr
                print(result.stdout.strip())
                return
            def from_host():
                try:
                    while not stop.is_set():
                        try: packet=host.packets.get(timeout=.1)
                        except queue.Empty: continue
                        if packet is None: break
                        if packet["type"]=="state": states.append(packet)
                        if packet["type"]=="frame": frames.append(packet["frame"])
                        window.send(packet)
                except Exception as error:
                    if not stop.is_set(): errors.append(error)
            def from_window():
                rejected=set()
                try:
                    while not stop.is_set():
                        try: packet=window.messages.get(timeout=.1)
                        except queue.Empty: continue
                        kind=packet.pop("type")
                        if kind in ("update","logicSet"):
                            updates.append((kind,packet))
                            if kind not in rejected:
                                rejected.add(kind)
                                window.send(dict(type="notice",message="예상 검증 오류" if kind=="update" else "대상 검증 실패"))
                                continue
                        if kind=="input":inputs.append(packet)
                        host.send(kind,**packet)
                except Exception as error:
                    if not stop.is_set(): errors.append(error)
            threads=[threading.Thread(target=from_host,daemon=True),threading.Thread(target=from_window,daemon=True)]
            for thread in threads:thread.start()
            result=subprocess.run(controller_args,env=env,capture_output=True,text=True,encoding="utf-8",timeout=90)
            assert result.returncode==0,result.stdout+result.stderr+"\n"+window.log_path.read_text()[-2000:]
            print(result.stdout.strip())
            deadline=time.monotonic()+6
            while time.monotonic()<deadline and not any(f.get("logic",{}).get("variables",{}).get("game:unlocked") is True for f in frames): time.sleep(.05)
            assert not errors,errors
            assert len(updates)==4 and updates[0]==updates[1] and updates[2]==updates[3],updates
            authored=next(s["scene"] for s in reversed(states) if len(s["scene"].get("logic",{}).get("rules",[]))==1)
            logic=authored["logic"];assert len(logic["variables"])==3
            assert [v["type"] for v in logic["variables"]]==["boolean","number","string"]
            assert logic["variables"][2]["owner"]=="switch" and logic["variables"][2]["options"]==["닫힘","열림"]
            assert logic["rules"][0]["event"]==dict(type="interact",source="switch")
            assert [a["type"] for a in logic["rules"][0]["actions"]]==["toggle","add","set","visible","message"]
            assert any("KeyE" in packet["keys"] for packet in inputs),inputs
            changed=[f for f in frames if f.get("logic",{}).get("variables",{}).get("game:unlocked") is True]
            assert changed,dict(frames=len(frames),last=frames[-1] if frames else None,inputs=inputs[-8:])
            live=changed[0]["logic"]
            assert live["variables"]["level:count"]==2 and live["variables"]["entity:switch:state"]=="열림",live
            assert live["visible"]["door"] is False,live
            assert logic["variables"][0]["initial"] is False and logic["variables"][1]["initial"]==0
            print("PASS: real host accepted component and logic forms; entity controller + E executed typed state/visibility actions without changing authored initial values")
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:
                assert not any(thread.is_alive() for thread in threads),"UI adapter did not stop"
            finally:
                try:host.close()
                finally:
                    if window:window.close()

        # A delayed AI/edit result must not be overwritten by an already open form.
        window=Window(launcher+[str(helper.resolve()),"--backend","opengl"],env,stage/"stale.log")
        try:
            window.wait("ready");window.send(state);window.send(mesh)
            controller=subprocess.Popen(controller_args+["--stale"],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
            assert controller.stdout.readline().strip()=="DRAFT_OPEN"
            changed=json.loads(json.dumps(state));changed["scene"]["name"]="외부 작업의 새 결과";changed["projectRevision"]="test-external-authored-revision"
            window.send(changed)
            out,err=controller.communicate(timeout=15)
            assert controller.returncode==0,out+err
            packets=[]
            while not window.messages.empty():packets.append(window.messages.get())
            assert not any(p.get("type") in ("logicSet","update") for p in packets),packets
            print(out.strip())
        finally:window.close()

        window=Window(launcher+[str(helper.resolve()),"--game","--backend","opengl"],env,stage/"player.log")
        try:
            window.wait("ready")
            playing=json.loads(json.dumps(state));playing["playing"]=True
            window.send(playing);window.send(mesh);window.send(dict(type="frame",frame=frames[-1]))
            result=subprocess.run(controller_args+["--player"],env=env,capture_output=True,text=True,timeout=15)
            assert result.returncode==0,result.stdout+result.stderr
            packets=[]
            while not window.messages.empty():packets.append(window.messages.get())
            assert any(p.get("type")=="input" and "KeyE" in p.get("keys",[]) for p in packets),packets
            assert any(p.get("type")=="input" and not p.get("keys") for p in packets),packets
            print(result.stdout.strip())
        finally:window.close()


if __name__=="__main__":main()
