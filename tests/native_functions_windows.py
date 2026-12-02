"""Real Windows behavior function forms -> Go host -> engine integration.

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
    scene=fixture();scene['name']='함수 폼 검증'
    other=copy.deepcopy(scene['objects'][-1]);other.update(id='other',name='다른 문',x=-5);scene['objects'].append(other)
    scene['logic']['variables']=[dict(id='total',name='합계',scope='level',type='number',initial=0)]
    scene['logic']['rules']=[dict(id='start',name='시작',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='message',text='A'*240)])]
    with tempfile.TemporaryDirectory(prefix='vibereal-functions-win-') as tmp:
        stage=Path(tmp);helper=stage/'owned-function-helper.exe';shutil.copy2(args.helper,helper)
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
                            if packet['logic']['version']==3 and not rejected:
                                rejected=True;window.send(dict(type='notice',message='함수 테스트 거절'));continue
                        host.send(kind,**packet)
                except Exception as e:
                    if not stop.is_set():errors.append(e)
            threads=[threading.Thread(target=from_host,daemon=True),threading.Thread(target=from_window,daemon=True)]
            for thread in threads:thread.start()
            result=subprocess.run(launcher+[str(args.controller.resolve()),winpath(helper)],env=env,capture_output=True,text=True,encoding='utf-8',timeout=180)
            assert result.returncode==0,result.stdout+result.stderr+'\n'+window.log_path.read_text()[-3000:]+'\n'+repr(errors)
            print(result.stdout.strip())
            assert not errors,errors
            assert len(updates)==4 and updates[0]==scene['logic'] and updates[1]==updates[2]==updates[3],updates
            logic=updates[-1];assert logic['version']==3 and logic['signals']==[] and len(logic['functions'])==1,logic
            f=logic['functions'][0]
            assert f['name']=='이동 계산' and f['returnType']=='number'
            assert f['parameters']==[dict(id='n',name='크기',type='number'),dict(id='target',name='대상',type='actor',requiresCollision=True)]
            assert f['locals']==[dict(id='temp',name='임시',type='number',initial=3)]
            param=lambda key:dict(kind='parameter',parameter=key)
            ref=lambda key:dict(kind='variable',variable=key)
            assert f['actions']==[
                dict(type='set',variable='local:temp',value=dict(kind='operation',op='add',args=[ref('local:temp'),param('n')])),
                dict(type='move',target=param('target'),value=[param('n'),1,0]),
                dict(type='collision',target=param('target'),enabled=dict(kind='operation',op='not',args=[False])),
                dict(type='if',condition=True,then=[dict(type='return',value=ref('local:temp'))],**{'else':[dict(type='return',value=0)]})],f
            actions=logic['rules'][0]['actions'];assert actions[0]==scene['logic']['rules'][0]['actions'][0]
            assert actions[1:]==[dict(type='call',function=f['id'],arguments=[dict(parameter='n',value=n),dict(parameter='target',value=dict(kind='actor',actor=actor))],result='level:total') for actor,n in [('door',5),('other',7)]],actions
            authored=next(s['scene'] for s in reversed(states) if s['scene'].get('version')==7)
            assert authored['logic']==logic and authored['logic']['variables']==scene['logic']['variables']
            frame=next(f for f in reversed(frames) if f.get('logic',{}).get('variables',{}).get('level:total')==10)
            assert not any(k.startswith('local:') for k in frame['logic']['variables'])
            assert frame['logic']['transforms']['door']['position']==[5,1,0] and frame['logic']['transforms']['other']['position']==[7,1,0],frame['logic']
            poses={p['id']:p for p in frame['poses']}
            assert poses['door']['p']==[5,1,0] and poses['other']['p']==[7,1,0],poses
            assert frame['logic']['collision']['door'] is True and frame['logic']['collision']['other'] is True,frame['logic']
            print('PASS real host logic1 add/remove preservation, logic3/scene7 acceptance, named calls on two actors, fresh locals and result10, actor transforms, cancel and rejection byte equality; authored values unchanged')
        finally:
            stop.set()
            for thread in threads:thread.join(2)
            try:assert not any(thread.is_alive() for thread in threads),'adapter did not stop'
            finally:
                try:host.close()
                finally:
                    if window:window.close()


if __name__=='__main__':main()
