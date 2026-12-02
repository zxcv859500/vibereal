"""Real Windows expression/signal forms -> Go host -> engine integration.

Only an isolated temporary project and unique copied helper are operated. The
Win32 controller verifies each HWND's owning process image before messaging it.
Wine/OpenGL execution is distinct from physical Windows/GPU verification.
"""
import argparse
import copy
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
from native_behavior_windows import fixture


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ('host','helper','controller'):parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--wine',type=Path);parser.add_argument('--wine-prefix',type=Path)
    args=parser.parse_args();launcher=[]
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0')
        launcher=[str(args.wine.resolve())]
    env=dict(os.environ)
    def winpath(path):return 'Z:'+str(path.resolve()).replace('/','\\') if args.wine else str(path.resolve())
    def hostpath(path):return winpath(path) if args.host.suffix=='.exe' else str(path.resolve())
    scene=fixture();scene['name']='수식 폼 검증'
    scene['logic']['variables']=[dict(id=id,name=name,scope='level',type='number',initial=initial) for id,name,initial in [('a','체력',3),('b','한도',10),('total','합계',0)]]
    scene['logic']['rules']=[dict(id='start',name='시작',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='set',variable='level:a',value=3)])]
    with tempfile.TemporaryDirectory(prefix='vibereal-expressions-win-') as tmp:
        stage=Path(tmp);helper=stage/'owned-expression-helper.exe';shutil.copy2(args.helper,helper)
        source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False))
        host_args=['--desktop-pipe','--data-dir',hostpath(stage/'host')]
        host=Studio(args.wine.resolve(),stage,[str(args.host.resolve()),*host_args]) if args.host.suffix=='.exe' and args.wine else Studio(args.host.resolve(),stage,host_args)
        window=None;stop=threading.Event();threads=[];errors=[];updates=[];states=[];frames=[]
        try:
            host.send('ready');host.expect('state');host.expect('mesh');host.send('open',path=hostpath(source))
            state=host.expect('state',lambda s:s['scene']['name']==scene['name']);mesh=host.expect('mesh')
            window=Window(launcher+[str(helper.resolve()),'--backend','opengl'],env,stage/'helper.log');window.wait('ready');window.send(state);window.send(mesh)
            def from_host():
                try:
                    while not stop.is_set():
                        try:packet=host.packets.get(timeout=.1)
                        except queue.Empty:continue
                        if packet is None:break
                        if isinstance(packet,BaseException):raise packet
                        if packet['type']=='state':states.append(copy.deepcopy(packet))
                        if packet['type']=='frame':frames.append(copy.deepcopy(packet['frame']))
                        window.send(packet)
                except Exception as e:
                    if not stop.is_set():errors.append(e)
            def from_window():
                rejected=False
                try:
                    while not stop.is_set():
                        try:packet=window.messages.get(timeout=.1)
                        except queue.Empty:continue
                        if isinstance(packet,BaseException):raise packet
                        kind=packet.pop('type')
                        if kind=='logicSet':
                            updates.append(copy.deepcopy(packet['logic']))
                            if packet['logic']['version']==2 and not rejected:
                                rejected=True;window.send(dict(type='notice',message='수식 테스트 거절'));continue
                        host.send(kind,**packet)
                except Exception as e:
                    if not stop.is_set():errors.append(e)
            threads=[threading.Thread(target=from_host,daemon=True),threading.Thread(target=from_window,daemon=True)]
            for thread in threads:thread.start()
            result=subprocess.run(launcher+[str(args.controller.resolve()),winpath(helper)],env=env,capture_output=True,text=True,encoding='utf-8',timeout=120)
            assert result.returncode==0,result.stdout+result.stderr+'\n'+window.log_path.read_text()[-3000:]+'\n'+repr(errors)
            print(result.stdout.strip())
            assert not errors,errors
            assert len(updates)==3 and updates[0]==scene['logic'] and updates[1]==updates[2],updates
            logic=updates[-1];assert logic['version']==2 and logic['signals']==[dict(name='damage',type='number'),dict(name='blank',type='string')],logic
            op=lambda name,*args:dict(kind='operation',op=name,args=list(args))
            ref=lambda v:dict(kind='variable',variable=v)
            event=lambda field:dict(kind='event',field=field)
            rules=logic['rules'];assert len(rules)==3
            assert rules[0]['conditions']==[dict(variable='level:a',op='lt',value=ref('level:b'))]
            assert rules[0]['actions']==[dict(type='set',variable='level:a',value=op('add',ref('level:b'),op('multiply',2,3))),dict(type='emit',name='blank',payload='')]
            assert rules[1]['event']==dict(type='change',variable='level:a')
            assert rules[1]['actions']==[dict(type='emit',name='damage',payload=op('subtract',event('new'),event('old')))]
            assert rules[2]['event']==dict(type='signal',name='damage') and rules[2]['actions']==[dict(type='add',variable='level:total',value=event('payload'))]
            authored=next(s['scene'] for s in reversed(states) if s['scene'].get('version')==6)
            assert authored['logic']==logic and authored['logic']['variables']==scene['logic']['variables']
            assert any(f.get('logic',{}).get('variables',{}).get('level:total')==13 and f['logic']['variables']['level:a']==16 for f in frames),frames[-1:]
            print('PASS real host logic1 preservation, lossless logic2/scene6 save, rejection retry equality, change-event payload runtime (a=16, total=13), authored initial values unchanged')
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:assert not any(thread.is_alive() for thread in threads),'adapter did not stop'
            finally:
                try:host.close()
                finally:
                    if window:window.close()


if __name__=='__main__':main()
