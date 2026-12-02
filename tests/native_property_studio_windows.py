"""Real Windows property/actor requirement forms -> Go host -> engine integration.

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
    scene=fixture();scene['name']='속성 전체 UI 검증';scene['version']=7
    variable=lambda id,name,initial:dict(id=id,name=name,scope='level',type='number',initial=initial)
    actor=lambda id:dict(kind='actor',actor=id)
    fn=dict(id='read',name='본체 읽기',parameters=[dict(id='subject',name='대상',type='actor')],locals=[],returnType='number',actions=[dict(type='return',value=0)])
    scene['logic']=dict(version=3,variables=[variable('out','결과',0),variable('mass','질량',-1)],signals=[],functions=[fn],rules=[dict(id='start',name='조회 검증',once=False,event=dict(type='start'),conditions=[dict(variable='level:out',op='lte',value=0)],actions=[dict(type='move',target='door',value=[4,1,0]),dict(type='set',variable='level:out',value=0),dict(type='call',function='read',arguments=[dict(parameter='subject',value=actor('door'))],result='level:mass')])])
    with tempfile.TemporaryDirectory(prefix='vibereal-properties-studio-win-') as tmp:
        stage=Path(tmp);helper=stage/'owned-property-helper.exe';shutil.copy2(args.helper,helper)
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
                            if packet['logic']['version']==5 and not rejected:
                                rejected=True;window.send(dict(type='notice',message='속성 전체 UI 테스트 거절'));continue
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
            expected=copy.deepcopy(scene['logic']);expected['version']=5
            prop=lambda name,target:dict(kind='property',property=name,target=target)
            expected['functions'][0]['parameters'][0]['requires']=['body']
            expected['functions'][0]['actions'][0]['value']=prop('physics.mass',dict(kind='parameter',parameter='subject'))
            expected['rules'][0]['conditions'][0]['value']=prop('transform.world.position.x',actor('door'))
            expected['rules'][0]['actions'][1]['value']=prop('transform.world.position.x',actor('door'))
            assert updates[-1]==expected,updates[-1]
            authored=next(s['scene'] for s in reversed(states) if s['scene'].get('version')==9)
            assert authored['logic']==expected and authored['logic']['variables']==scene['logic']['variables']
            frame=next(f for f in reversed(frames) if f.get('logic',{}).get('variables',{}).get('level:out')==4)
            assert frame['logic']['variables']['level:mass']==0
            assert next(p for p in frame['poses'] if p['id']=='door')['matrix'][12:15]==[4,1,0]
            assert not any(k.startswith('local:') for k in frame['logic']['variables'])
            print('PASS O2 helper actual Studio -> adapter -> real QA host/engine: exact logic5/scene9, body-only parameter, condition/object context, move then read4 and static mass0; original variables preserved')
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:assert not any(thread.is_alive() for thread in threads),'adapter did not stop'
            finally:
                try:host.close()
                finally:
                    if window:window.close()


if __name__=='__main__':main()
