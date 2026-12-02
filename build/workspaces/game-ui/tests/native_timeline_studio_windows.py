"""Real Windows wait/tween forms with a seeded named task -> Go host -> engine integration.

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
    scene=fixture();scene['name']='시간 전체 UI 검증';scene['version']=10
    variable=lambda id,name,initial:dict(id=id,name=name,scope='level',type='number',initial=initial)
    actor=lambda id:dict(kind='actor',actor=id)
    worker=dict(id='worker',name='문 작업',parameters=[dict(id='subject',name='대상',type='actor',requires=['tween'])],locals=[],returnType='void',actions=[dict(type='tweenMove',target=dict(kind='parameter',parameter='subject'),value=[4,1,0],seconds=.1,easing='linear'),dict(type='wait',seconds=.05),dict(type='set',variable='level:done',value=1),dict(type='return')])
    typed=dict(id='typed',name='대기 반환',parameters=[],locals=[],returnType='number',actions=[dict(type='wait',seconds=.05),dict(type='return',value=7)])
    scene['logic']=dict(version=6,variables=[variable('out','결과',0),variable('done','작업 완료',0)],signals=[],functions=[worker,typed],rules=[dict(id='start',name='시간 흐름',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='wait',seconds=1),dict(type='startTask',name=' 문 작업 ',target='door',function='worker',arguments=[dict(parameter='subject',value=actor('door'))]),dict(type='call',function='typed',arguments=[],result='level:out')])])
    with tempfile.TemporaryDirectory(prefix='vibereal-timeline-studio-win-') as tmp:
        stage=Path(tmp);helper=stage/'owned-timeline-helper.exe';shutil.copy2(args.helper,helper)
        source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False),encoding='utf-8')
        host_args=['--desktop-pipe','--data-dir',hostpath(stage/'host')]
        host=Studio(args.wine.resolve(),stage,[str(args.host.resolve()),*host_args]) if args.host.suffix=='.exe' and args.wine else Studio(args.host.resolve(),stage,host_args)
        window=None;stop=threading.Event();threads=[];errors=[];updates=[];requests=[];states=[];frames=[]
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
                            requests.append(copy.deepcopy(packet))
                            updates.append(copy.deepcopy(packet['logic']))
                            if packet['logic']['version']==6 and not rejected:
                                rejected=True;window.send(dict(type='notice',message='시간 전체 UI 테스트 거절'));continue
                        host.send(kind,**packet)
                except Exception as e:
                    if not stop.is_set():errors.append(e)
            threads=[threading.Thread(target=from_host,daemon=True),threading.Thread(target=from_window,daemon=True)]
            for thread in threads:thread.start()
            result=subprocess.run(launcher+[str(args.controller.resolve()),winpath(helper)],env=env,capture_output=True,text=True,encoding='utf-8',timeout=180)
            assert result.returncode==0,result.stdout+result.stderr+'\n'+window.log_path.read_text()[-3000:]+'\n'+repr(errors)
            print(result.stdout.strip())
            assert not errors,errors
            assert len(updates)==2 and updates[0]==updates[1],updates
            assert len(requests)==2 and requests[0]==requests[1],requests
            assert requests[0]['projectFunctions']==state['projectFunctions'] and requests[0]['baseProjectRevision']==state['projectRevision'] and requests[0]['levelId']==state['editLevelId']
            expected=copy.deepcopy(scene['logic'])
            expected['rules'][0]['actions'][0]['seconds']=0
            expected['functions'][0]['actions'][0]['easing']='easeInOut'
            assert updates[-1]==expected,updates[-1]
            authored=next(s['scene'] for s in reversed(states) if s['scene'].get('version')==10)
            assert authored['logic']==expected and authored['logic']['variables']==scene['logic']['variables']
            frame=next(f for f in reversed(frames) if f.get('logic',{}).get('variables',{}).get('level:done')==1)
            assert frame['logic']['variables']['level:out']==7
            assert next(p for p in frame['poses'] if p['id']=='door')['matrix'][12:15]==[4,1,0]
            assert not any(k.startswith('local:') for k in frame['logic']['variables'])
            print('PASS O2 helper actual Studio -> adapter -> real QA host/engine: exact logic6/scene10 retry, wait0/tween easing authored forms, delayed return7/task endpoint4/done1; original variables preserved')
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:assert not any(thread.is_alive() for thread in threads),'adapter did not stop'
            finally:
                try:host.close()
                finally:
                    if window:window.close()


if __name__=='__main__':main()
