"""Owned production Win32 property/requirement forms, then real Go/engine acceptance.

This captures the standalone Manager's outbound request; final embedded-host,
exported-game and physical Windows/GPU checks are separate scopes.
"""
import argparse,copy,json,os,subprocess,tempfile
from pathlib import Path
from native_pipe import Studio
from native_behavior_windows import fixture
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'build/qa-properties-windows'
class PropertyStudio(Studio):
    features=['scene.v12','mesh.v2','mesh.indexed.v1','mesh.pbr.textureMaps.v1','mesh.pbr.alphaMode.v1','behavior.v7','input.edges.v1','heartbeat.v1','prefabs.v1','runtime.registry.v1','mesh.catalog.v1','runtime.pbr.v1','runtime.pbr.baseColorTexture.v1','runtime.pbr.normalMap.v1','runtime.pbr.metalRoughnessMap.v1','game.ui.runtime.v1','runtime.debugger.v1']
def main():
    p=argparse.ArgumentParser(description=__doc__)
    for key in ('host','wine','wine-prefix','compiler'):p.add_argument('--'+key,type=Path,required=True)
    p.add_argument('--skip-build',action='store_true');a=p.parse_args();OUT.mkdir(parents=True,exist_ok=True)
    env=dict(os.environ,WINEPREFIX=str(a.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0');os.environ.update({k:env[k] for k in ('WINEPREFIX','WINEDEBUG','MVK_CONFIG_LOG_LEVEL')})
    win=lambda path:'Z:'+str(path.resolve()).replace('/','\\')
    if not a.skip_build:
        sources=ROOT/'native/desktop/windows'
        subprocess.run([str(a.compiler.absolute()),'-std=c++17','-O2','-static','-municode','-DUNICODE','-D_UNICODE','-DNOMINMAX',str(ROOT/'tests/native_properties_windows.cpp'),*[str(sources/f'{n}.cpp') for n in ['behavior_values','behavior_validation','behavior_actions','behavior_functions','chrome']],'-lcomctl32','-ldwmapi','-luxtheme','-lgdi32','-luser32','-o',str(OUT/'native_properties_windows.exe')],check=True)
    with tempfile.TemporaryDirectory(prefix='vibereal-properties-win-') as tmp:
        stage=Path(tmp);windows=a.host.suffix=='.exe';hostpath=win if windows else lambda path:str(path.resolve())
        host=PropertyStudio(a.wine.resolve(),stage,[str(a.host.resolve()),'--desktop-pipe','--data-dir',win(stage/'data')]) if windows else PropertyStudio(a.host.resolve(),stage)
        try:
            host.send('ready');host.expect('state');host.expect('mesh')
            scene=fixture();scene['name']='속성 조회 폼 검증';source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False),encoding='utf-8')
            host.send('open',path=hostpath(source));state=host.expect('state',lambda s:s['scene']['name']==scene['name']);host.expect('mesh')
            assert state['componentCatalog']['version']==18 and len(state['componentCatalog']['expressions']['properties'])==59
            statefile=OUT/'state.json';statefile.write_text(json.dumps(state,ensure_ascii=False),encoding='utf-8');(OUT/'catalog.json').write_text(json.dumps(state['componentCatalog'],ensure_ascii=False),encoding='utf-8')
            output=OUT/'edited.json';output.unlink(missing_ok=True)
            log=OUT/'native_properties_windows.log'
            with log.open('w',encoding='utf-8') as stream:run=subprocess.run([str(a.wine.resolve()),str(OUT/'native_properties_windows.exe'),win(statefile),win(output)],env=env,stdout=stream,stderr=subprocess.STDOUT,timeout=150)
            evidence=log.read_text(encoding='utf-8');assert run.returncode==0,evidence;print(evidence.strip(),flush=True)
            edited=json.loads(output.read_text(encoding='utf-8'));edited.update(baseProjectRevision=state['projectRevision'],levelId=state['editLevelId']);edited.pop('type')
            host.send('logicSet',**edited);saved=host.expect('state',lambda s:s['scene'].get('logic')==edited['logic'])
            assert saved['scene']['version']==9 and saved['scene']['logic']['version']==5
            host.send('play');host.expect('state',lambda s:s['playing']);frame=host.expect('frame',lambda s:s['frame'].get('logic',{}).get('variables',{}).get('level:out')==4)
            assert frame['frame']['logic']['variables']['level:mass']==0,frame
            assert next(p for p in frame['frame']['poses'] if p['id']=='door')['matrix'][12:15]==[4,1,0]
            host.send('stop');stopped=host.expect('state',lambda s:not s['playing']);assert stopped['scene']['logic']==edited['logic']
            host.send('undo');host.expect('state',lambda s:s['scene']['logic']==scene['logic']);host.send('redo');host.expect('state',lambda s:s['scene']['logic']==edited['logic'])
            # Shared-only new syntax must upgrade the project, without upgrading its old caller.
            shared=copy.deepcopy(edited['logic']['functions'][0]);old=copy.deepcopy(shared);old['parameters'][0].pop('requires');old['actions'][0]['value']=0
            level=copy.deepcopy(scene);level['version']=8;level['logic']=dict(version=4,variables=[dict(id='mass',name='질량',scope='level',type='number',initial=-1)],signals=[],functions=[],rules=[dict(id='start',name='공용 조회',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='call',scope='project',function='read',arguments=[dict(parameter='subject',value=dict(kind='actor',actor='door'))],result='level:mass')])])
            project=dict(version=8,name='공용 속성 조회',activeLevelId='room',startLevelId='room',projectFunctions=[old],levels=[dict(id='room',scene=level)])
            source.write_text(json.dumps(project,ensure_ascii=False),encoding='utf-8');host.send('open',path=hostpath(source));before=host.expect('state',lambda s:s['projectName']==project['name']);host.expect('mesh')
            host.send('logicSet',logic=before['scene']['logic'],projectFunctions=[shared],baseProjectRevision=before['projectRevision'],levelId=before['editLevelId'])
            changed=host.expect('state',lambda s:s.get('projectFunctions')==[shared]);assert changed['scene']==before['scene'] and changed['scene']['version']==8 and changed['scene']['logic']['version']==4
            dest=stage/'saved.json';host.send('save',path=hostpath(dest));host.expect('notice',lambda p:p.get('message')=='프로젝트를 저장했습니다.')
            document=json.loads(dest.read_text(encoding='utf-8'));assert document['version']==9 and document['levels']==project['levels'] and document['projectFunctions']==[shared]
            host.send('play');host.expect('state',lambda s:s['playing']);host.expect('frame',lambda s:s['frame'].get('logic',{}).get('variables',{}).get('level:mass')==0)
            host.send('stop');host.expect('state',lambda s:not s['playing'])
            print('PASS real Go/engine accepts Win32 property/requirements: scene9/logic5, same-tick transform4/static mass0, stop/undo/redo; shared-only project9 preserves caller scene8/logic4',flush=True)
        finally:host.close()
if __name__=='__main__':main()
