"""Full Windows Studio project functions -> actual Go host -> engine integration.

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
    parser.add_argument('--empty-only',action='store_true',help='Check a pristine absent-logic no-op in the actual helper')
    parser.add_argument('--shared-only',action='store_true',help='Add only a shared definition while preserving an untouched scene')
    args=parser.parse_args();assert not(args.empty_only and args.shared_only);pristine=args.empty_only or args.shared_only;launcher=[]
    if args.wine:
        assert args.wine_prefix
        os.environ.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0')
        launcher=[str(args.wine.resolve())]
    env=dict(os.environ)
    def winpath(path):return 'Z:'+str(path.resolve()).replace('/','\\') if args.wine else str(path.resolve())
    def hostpath(path):return winpath(path) if args.host.suffix=='.exe' else str(path.resolve())
    scene=fixture();scene['name']='공용 함수 Studio 검증';scene['version']=7
    fn=lambda value:dict(id='same',name='같은 이름',parameters=[],locals=[],returnType='number',actions=[dict(type='return',value=value)])
    call=dict(type='call',function='same',arguments=[],result='level:total')
    scene['logic']=dict(version=3,variables=[dict(id=key,name=name,scope='level',type='number',initial=0) for key,name in [('total','합계'),('localResult','레벨 결과')]],signals=[],functions=[fn(3)],rules=[dict(id='start',name='시작',once=False,event=dict(type='start'),conditions=[],actions=[call,dict(type='set',variable='level:localResult',value=dict(kind='variable',variable='level:total'))])])
    with tempfile.TemporaryDirectory(prefix='vibereal-functions-win-') as tmp:
        stage=Path(tmp);helper=stage/'owned-function-helper.exe';shutil.copy2(args.helper,helper)
        source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False))
        host_args=['--desktop-pipe','--data-dir',hostpath(stage/'host')]
        host=Studio(args.wine.resolve(),stage,[str(args.host.resolve()),*host_args]) if args.host.suffix=='.exe' and args.wine else Studio(args.host.resolve(),stage,host_args)
        window=None;stop=threading.Event();threads=[];errors=[];updates=[];states=[];frames=[]
        try:
            host.send('ready');state=host.expect('state');mesh=host.expect('mesh')
            if pristine:
                assert state['scene']['version']==1 and 'logic' not in state['scene'],state['scene']
            else:
                host.send('open',path=hostpath(source))
                state=host.expect('state',lambda s:s['scene']['name']==scene['name']);mesh=host.expect('mesh')
                host.send('logicSet',logic=scene['logic'],projectFunctions=[fn(42)],baseProjectRevision=state['projectRevision'],levelId=state['editLevelId']);state=host.expect('state',lambda s:s.get('projectFunctions')==[fn(42)]);mesh=host.expect('mesh')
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
                            updates.append(copy.deepcopy(packet))
                            if not rejected and not pristine:
                                rejected=True;window.send(dict(type='notice',message='공용 함수 테스트 거절'));continue
                        host.send(kind,**packet)
                except Exception as e:
                    if not stop.is_set():errors.append(e)
            threads=[threading.Thread(target=from_host,daemon=True),threading.Thread(target=from_window,daemon=True)]
            for thread in threads:thread.start()
            result=subprocess.run(launcher+[str(args.controller.resolve()),winpath(helper)]+(["--empty"] if args.empty_only else ["--shared-only"] if args.shared_only else []),env=env,capture_output=True,text=True,encoding='utf-8',timeout=180)
            assert result.returncode==0,result.stdout+result.stderr+'\n'+window.log_path.read_text()[-3000:]+'\n'+repr(errors)
            print(result.stdout.strip())
            assert not errors,errors
            if pristine:
                library=[dict(id='function-1',name='새 함수',parameters=[],locals=[],returnType='void',actions=[dict(type='return')])] if args.shared_only else []
                assert updates==[dict(logic=dict(version=1,variables=[],rules=[]),projectFunctions=library,baseProjectRevision=state['projectRevision'],levelId=state['editLevelId'])],updates
                authored=next(s for s in reversed(states) if s['projectRevision']!=state['projectRevision'])
                assert authored['scene']==state['scene'] and 'logic' not in authored['scene'] and authored['projectFunctions']==library
                if args.shared_only:
                    before=len(states);host.send('undo');deadline=time.monotonic()+8
                    while time.monotonic()<deadline and not any(s.get('projectFunctions')==[] for s in states[before:]):time.sleep(.02)
                    undone=next(s for s in states[before:] if s.get('projectFunctions')==[]);assert undone['scene']==state['scene']
                    before=len(states);host.send('redo');deadline=time.monotonic()+8
                    while time.monotonic()<deadline and not any(s.get('projectFunctions')==library for s in states[before:]):time.sleep(.02)
                    redone=next(s for s in states[before:] if s.get('projectFunctions')==library);assert redone['scene']==state['scene']
                assert not errors,errors
                print('PASS actual helper pristine no-op/shared-only new-revision ack, exact scene1 and logic absence preserved'+('; shared library undo/redo' if args.shared_only else ''))
                return
            assert len(updates)==2 and updates[0]==updates[1],updates
            payload=updates[-1];expected=copy.deepcopy(scene['logic']);expected['version']=4;expected['rules'][0]['actions'].append(dict(call,scope='project'))
            assert payload==dict(logic=expected,projectFunctions=[fn(99)],baseProjectRevision=state['projectRevision'],levelId=state['editLevelId']),payload
            authored=next(s for s in reversed(states) if s['scene'].get('version')==8)
            assert authored['scene']['logic']==expected and authored['projectFunctions']==[fn(99)]
            assert authored['projectRevision']!=state['projectRevision'] and 'projectFunctions' not in authored['scene']
            frame=next(f for f in reversed(frames) if f.get('logic',{}).get('variables',{}).get('level:total')==99)
            assert frame['logic']['variables']['level:localResult']==3,frame
            assert expected['variables']==scene['logic']['variables']
            print('PASS actual helper UI -> real host atomic logic+library/revision -> engine local3/project99; exact rejected draft retry, scene8/logic4 and authored initial values preserved')
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:assert not any(thread.is_alive() for thread in threads),'adapter did not stop'
            finally:
                try:host.close()
                finally:
                    if window:window.close()


if __name__=='__main__':main()
