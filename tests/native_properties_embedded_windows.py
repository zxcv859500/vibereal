"""Drive the Windows candidate's own embedded UI and actual Go/engine pipes.

No protocol adapter or substitute helper is used. A unique temporary executable
and data directory identify the child UI before any window is operated. The
existing native controller checks runtime values and requests normal UI close.
"""
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time
from native_behavior_windows import fixture

def main():
    p=argparse.ArgumentParser(description=__doc__)
    for key in ('host','helper','controller'):p.add_argument('--'+key,type=Path,required=True)
    p.add_argument('--wine',type=Path);p.add_argument('--wine-prefix',type=Path);args=p.parse_args()
    launch=[];env=dict(os.environ)
    if args.wine:
        assert args.wine_prefix
        env.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0');launch=[str(args.wine.resolve())]
    def native(path):return 'Z:'+str(path.resolve()).replace('/','\\') if args.wine else str(path.resolve())
    def digest(path):return hashlib.sha256(path.read_bytes()).hexdigest()
    hostHash=digest(args.host);helperHash=digest(args.helper)
    scene=fixture();scene['version']=7;scene['name']='내장 UI 속성 검증'
    variable=lambda id,name,initial:dict(id=id,name=name,scope='level',type='number',initial=initial)
    actor=lambda id:dict(kind='actor',actor=id)
    fn=dict(id='read',name='본체 읽기',parameters=[dict(id='subject',name='대상',type='actor')],locals=[],returnType='number',actions=[dict(type='return',value=0)])
    scene['logic']=dict(version=3,variables=[variable('out','결과',0),variable('mass','질량',-1)],signals=[],functions=[fn],rules=[dict(id='start',name='조회 검증',once=False,event=dict(type='start'),conditions=[dict(variable='level:out',op='lte',value=0)],actions=[dict(type='move',target='door',value=[4,1,0]),dict(type='set',variable='level:out',value=0),dict(type='call',function='read',arguments=[dict(parameter='subject',value=actor('door'))],result='level:mass')])])
    project=dict(version=8,name=scene['name'],startLevelId='room',activeLevelId='room',projectFunctions=[],levels=[dict(id='room',scene=scene)])
    with tempfile.TemporaryDirectory(prefix='vibereal-embedded-properties-') as tmp:
        directory=Path(tmp);owned=directory/'owned-candidate.exe';shutil.copy2(args.host,owned)
        data=directory/'data';data.mkdir();(data/'project.json').write_text(json.dumps(dict(game=project,revision='qa-seed'),ensure_ascii=False),encoding='utf-8');(data/'settings.json').write_text(json.dumps(dict(provider='local')),encoding='utf-8');(data/'graphics.json').write_text(json.dumps(dict(backend='opengl')),encoding='utf-8')
        process=subprocess.Popen(launch+[str(owned.resolve()),'--data-dir',native(data)],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
        try:
            deadline=time.monotonic()+20;helpers=[]
            while time.monotonic()<deadline:
                helpers=list((data/'native-ui').glob('*/studio.exe'))
                if helpers or process.poll() is not None:break
                time.sleep(.05)
            assert len(helpers)==1,(helpers,process.poll())
            extracted=helpers[0];assert digest(extracted)==helperHash,'candidate embedded helper differs from reviewed O2'
            controller=subprocess.run(launch+[str(args.controller.resolve()),native(extracted),'--embedded'],env=env,capture_output=True,text=True,timeout=90)
            if controller.returncode:
                closer=args.controller.with_name('transport-controller.exe')
                cleanup=subprocess.run(launch+[str(closer.resolve()),'close-editor-initial',native(owned)],env=env,capture_output=True,text=True,timeout=30)
                try:stdout,stderr=process.communicate(timeout=12)
                except subprocess.TimeoutExpired:process.kill();stdout,stderr=process.communicate(timeout=5)
                raise AssertionError((controller.stdout,controller.stderr,'close',cleanup.returncode,cleanup.stdout,cleanup.stderr,'host',process.returncode,stdout.decode(errors='replace'),stderr.decode(errors='replace')))
            stdout,stderr=process.communicate(timeout=12)
            assert process.returncode==0,(process.returncode,stdout.decode(errors='replace'),stderr.decode(errors='replace'))
            print(controller.stdout.strip(),flush=True)
            if controller.stderr:print('Controller diagnostic:',controller.stderr.strip(),flush=True)
            if stderr:print('Host diagnostic:',stderr.decode(errors='replace').strip(),flush=True)
            saved=json.loads((data/'project.json').read_text(encoding='utf-8'))['game'];expected=copy.deepcopy(project);expected['version']=9
            expectedScene=expected['levels'][0]['scene'];expectedScene['version']=9;logic=expectedScene['logic'];logic['version']=5
            prop=lambda name,target:dict(kind='property',property=name,target=target)
            logic['functions'][0]['parameters'][0]['requires']=['body']
            logic['functions'][0]['actions'][0]['value']=prop('physics.mass',dict(kind='parameter',parameter='subject'))
            logic['rules'][0]['conditions'][0]['value']=prop('transform.world.position.x',actor('door'))
            logic['rules'][0]['actions'][1]['value']=prop('transform.world.position.x',actor('door'))
            assert saved==expected,(saved,expected)
            assert digest(owned)==hostHash and digest(extracted)==helperHash
            print('PASS actual Windows host -> exact embedded helper -> real engine, authored project9/scene9/logic5 autosave exact, runtime property out4/mass0 and normal UI/host exit0',flush=True)
        finally:
            if process.poll() is None:
                closer=args.controller.with_name('transport-controller.exe')
                try:
                    subprocess.run(launch+[str(closer.resolve()),'close-editor-initial',native(owned)],env=env,capture_output=True,timeout=30)
                    process.wait(timeout=12)
                except (subprocess.TimeoutExpired,OSError):process.kill();process.wait()
            process.stdout.close();process.stderr.close()
    assert digest(args.host)==hostHash and digest(args.helper)==helperHash

if __name__=='__main__':main()
