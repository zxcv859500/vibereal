"""Owned real Win32 project-function forms, then actual Go/engine acceptance.

The native test links unchanged production forms and captures only its transport.
The resulting library/logic is then submitted to a real host. This is separate
from a final embedded-helper/native-game test and from physical Windows QA.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
from native_pipe import Studio
from native_behavior_windows import fixture

ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'build/qa-project-functions-windows'

def main():
    p=argparse.ArgumentParser(description=__doc__)
    for key in ('host','wine','wine-prefix','compiler'):p.add_argument('--'+key,type=Path,required=True)
    p.add_argument('--skip-build',action='store_true');args=p.parse_args();OUT.mkdir(parents=True,exist_ok=True)
    env=dict(os.environ,WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0')
    def winpath(path):return 'Z:'+str(path.resolve()).replace('/','\\')
    sources=ROOT/'native/desktop/windows'
    if not args.skip_build:
        common=[str(sources/n) for n in ['behavior_values.cpp','behavior_validation.cpp','chrome.cpp']]
        flags=['-std=c++17','-O2','-static','-municode','-DUNICODE','-D_UNICODE','-DNOMINMAX']
        for name,extra in [('native_project_function_values_windows',[]),('native_project_functions_windows',['behavior_actions.cpp','behavior_functions.cpp'])]:
            subprocess.run([str(args.compiler.absolute()),*flags,str(ROOT/'tests'/f'{name}.cpp'),*common,*[str(sources/n) for n in extra],'-lcomctl32','-ldwmapi','-luxtheme','-lgdi32','-luser32','-o',str(OUT/f'{name}.exe')],check=True)
    with tempfile.TemporaryDirectory(prefix='vibereal-shared-win-') as tmp:
        stage=Path(tmp)
        os.environ.update({key:env[key] for key in ('WINEPREFIX','WINEDEBUG','MVK_CONFIG_LOG_LEVEL')})
        if args.host.suffix=='.exe':
            host=Studio(args.wine.resolve(),stage,[str(args.host.resolve()),'--desktop-pipe','--data-dir',winpath(stage/'data')])
            hostpath=winpath
        else:host=Studio(args.host.resolve(),stage);hostpath=lambda path:str(path.resolve())
        try:
            host.send('ready');host.expect('state');host.expect('mesh')
            scene=fixture();scene['name']='공용 함수 폼 검증';source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False))
            host.send('open',path=hostpath(source));state=host.expect('state',lambda s:s['scene']['name']==scene['name']);host.expect('mesh')
            assert state['componentCatalog']['version']==14
            statefile=OUT/'state.json';statefile.write_text(json.dumps(state,ensure_ascii=False));catalog=OUT/'catalog.json';catalog.write_text(json.dumps(state['componentCatalog'],ensure_ascii=False))
            output=OUT/'edited.json';output.unlink(missing_ok=True)
            for name,parameters in [('native_project_function_values_windows',[catalog]),('native_project_functions_windows',[statefile,output])]:
                logfile=OUT/f'{name}.log'
                with logfile.open('w') as log:
                    run=subprocess.run([str(args.wine.resolve()),str(OUT/f'{name}.exe'),*[winpath(x) for x in parameters]],env=env,stdout=log,stderr=subprocess.STDOUT,text=True,timeout=120)
                evidence=logfile.read_text();assert run.returncode==0,evidence
                print(evidence.strip(),flush=True)
            edited=json.loads(output.read_text());edited.update(baseProjectRevision=state['projectRevision'],levelId=state['editLevelId']);edited.pop('type')
            host.send('logicSet',**edited)
            saved=host.expect('state',lambda s:s['scene'].get('logic')==edited['logic'] and s.get('projectFunctions')==edited['projectFunctions'])
            assert saved['scene']['version']==8 and saved['scene']['logic']['version']==4 and 'projectFunctions' not in saved['scene']
            host.send('play');host.expect('state',lambda s:s['playing']);frame=host.expect('frame',lambda s:s['frame'].get('logic',{}).get('variables',{}).get('level:total')==99)
            assert frame['frame']['logic']['variables']['level:localResult']==3,frame
            assert not any(k.startswith('local:') for k in frame['frame']['logic']['variables'])
            host.send('stop');stopped=host.expect('state',lambda s:not s['playing']);assert stopped['projectFunctions']==edited['projectFunctions'] and stopped['scene']['logic']==edited['logic']
            host.send('undo');host.expect('state',lambda s:s.get('projectFunctions')==[])
            host.send('redo');host.expect('state',lambda s:s.get('projectFunctions')==edited['projectFunctions'])
            print('PASS actual host atomic logic+library, scene8/logic4, same-ID local3/project99 execution, stop/undo/redo and no scene library leakage')
        finally:host.close()

if __name__=='__main__':main()
