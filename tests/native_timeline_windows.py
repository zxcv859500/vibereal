"""Owned Win32 timeline forms, then actual Go/engine atomic-save integration.

--state is forms-only; it makes no host/runtime claim. --host may be a native Mac
QA adapter host or a Windows executable under Wine; the report distinguishes it.
Physical Windows/ARM64, final embedded UI/export/GPU are separate scopes.
"""
import argparse,copy,hashlib,json,os,subprocess,tempfile
from pathlib import Path
from native_pipe import Studio
from native_behavior_windows import fixture
ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'build/qa-timeline-windows'
class TimelineStudio(Studio):
features=['scene.v12','mesh.v2','mesh.indexed.v1','mesh.pbr.textureMaps.v1','mesh.pbr.alphaMode.v1','behavior.v7','input.edges.v1','heartbeat.v1','prefabs.v1','runtime.registry.v1','mesh.catalog.v1','runtime.pbr.v1','runtime.pbr.baseColorTexture.v1','runtime.pbr.normalMap.v1','runtime.pbr.metalRoughnessMap.v1','game.ui.runtime.v1','runtime.debugger.v1']
def digest(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def main():
    p=argparse.ArgumentParser(description=__doc__);source=p.add_mutually_exclusive_group(required=True)
    source.add_argument('--host',type=Path);source.add_argument('--state',type=Path)
    for key in ('wine','wine-prefix','compiler'):p.add_argument('--'+key,type=Path,required=True)
    p.add_argument('--skip-build',action='store_true');a=p.parse_args();OUT.mkdir(parents=True,exist_ok=True)
    (OUT/'forms-report.json').unlink(missing_ok=True)
    env=dict(os.environ,WINEPREFIX=str(a.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0');os.environ.update({k:env[k] for k in ('WINEPREFIX','WINEDEBUG','MVK_CONFIG_LOG_LEVEL')})
    win=lambda path:'Z:'+str(path.resolve()).replace('/','\\')
    sources=[ROOT/'tests/native_timeline_windows.cpp',*[ROOT/'native/desktop/windows'/f'{n}.cpp' for n in ['behavior_values','behavior_validation','behavior_actions','behavior_functions','chrome']]]
    binary=OUT/'native_timeline_windows.exe'
    if not a.skip_build:subprocess.run([str(a.compiler.absolute()),'-std=c++17','-O2','-static','-municode','-DUNICODE','-D_UNICODE','-DNOMINMAX',*map(str,sources),'-lcomctl32','-ldwmapi','-luxtheme','-lgdi32','-luser32','-o',str(binary)],check=True)
    snapshot=sorted(set(sources+[ROOT/'tests/native_project_functions_windows.cpp',ROOT/'tests/native_timeline_windows.py']+[x for x in (ROOT/'native/desktop/windows').iterdir() if x.suffix in ('.cpp','.hpp')]))
    report=dict(environment='Windows x64 Win32 under Wine on macOS; no physical Windows/ARM64/D3D11',binarySHA256=digest(binary),sourceHashScope='Windows source/header snapshot and direct/included fixture sources; does not claim all compiler or SDK inputs',sourceSHA256={str(x.relative_to(ROOT)):digest(x) for x in snapshot})
    def forms(state):
        assert state['componentCatalog']['version']==17 and state['componentCatalog']['expressions']['version']==6
        statefile=OUT/'state.json';statefile.write_text(json.dumps(state,ensure_ascii=False),encoding='utf-8')
        output=OUT/'edited.json';output.unlink(missing_ok=True);log=OUT/'native_timeline_windows.log'
        with log.open('w',encoding='utf-8') as stream:run=subprocess.run([str(a.wine.resolve()),str(binary),win(statefile),win(output)],env=env,stdout=stream,stderr=subprocess.STDOUT,timeout=160)
        evidence=log.read_text(encoding='utf-8');assert run.returncode==0,evidence;print(evidence.strip(),flush=True)
        report.update(forms='PASS',stateSHA256=digest(statefile),formsLogSHA256=digest(log));return json.loads(output.read_text(encoding='utf-8'))
    if a.state:
        forms(json.loads(a.state.read_text(encoding='utf-8')));report['integration']='not run; explicit state forms-only'
    else:
        initial_host_hash=digest(a.host)
        with tempfile.TemporaryDirectory(prefix='vibereal-timeline-win-') as tmp:
            stage=Path(tmp);windows=a.host.suffix.lower()=='.exe';hostpath=win if windows else lambda path:str(path.resolve())
            host=TimelineStudio(a.wine.resolve(),stage,[str(a.host.resolve()),'--desktop-pipe','--data-dir',win(stage/'data')]) if windows else TimelineStudio(a.host.resolve(),stage)
            try:
                host.send('ready');host.expect('state');host.expect('mesh')
                scene=fixture();scene['name']='시간 동작 폼 검증';source=stage/'scene.json';source.write_text(json.dumps(scene,ensure_ascii=False),encoding='utf-8')
                host.send('open',path=hostpath(source));state=host.expect('state',lambda s:s['scene']['name']==scene['name']);host.expect('mesh')
                request=forms(state);request.update(baseProjectRevision=state['projectRevision'],levelId=state['editLevelId']);request.pop('type')
                host.send('logicSet',**request);saved=host.expect('state',lambda s:s['scene'].get('logic')==request['logic'] and s['projectRevision']!=state['projectRevision'])
                assert saved['scene']['version']==10 and saved['scene']['logic']['version']==6
                host.send('play');host.expect('state',lambda s:s['playing']);frame=host.expect('frame',lambda p:p['frame'].get('logic',{}).get('variables',{}).get('level:done')==1)
                assert frame['frame']['logic']['variables']['level:out']==7
                assert next(p for p in frame['frame']['poses'] if p['id']=='door')['matrix'][12:15]==[4,1,0]
                host.send('stop');host.expect('state',lambda s:not s['playing']);host.send('undo');host.expect('state',lambda s:s['scene']['logic']==scene['logic']);host.send('redo');host.expect('state',lambda s:s['scene']['logic']==request['logic'])
                # New syntax only in the shared definition must not upgrade caller scene8/logic4.
                function=copy.deepcopy(request['logic']['functions'][1]);old=copy.deepcopy(function);old['actions']=old['actions'][1:]
                level=copy.deepcopy(scene);level['version']=8;level['logic']=dict(version=4,variables=[dict(id='out',name='결과',scope='level',type='number',initial=0)],signals=[],functions=[],rules=[dict(id='start',name='공용 대기 반환',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='call',scope='project',function=function['id'],arguments=[],result='level:out')])])
                project=dict(version=8,name='공용 시간 흐름',activeLevelId='room',startLevelId='room',projectFunctions=[old],levels=[dict(id='room',scene=level)])
                source.write_text(json.dumps(project,ensure_ascii=False),encoding='utf-8');host.send('open',path=hostpath(source));before=host.expect('state',lambda s:s['projectName']==project['name']);host.expect('mesh')
                host.send('logicSet',logic=before['scene']['logic'],projectFunctions=[function],baseProjectRevision=before['projectRevision'],levelId=before['editLevelId']);changed=host.expect('state',lambda s:s.get('projectFunctions')==[function])
                assert changed['scene']==before['scene'] and changed['scene']['version']==8 and changed['scene']['logic']['version']==4
                dest=stage/'saved.json';host.send('save',path=hostpath(dest));host.expect('notice',lambda p:p.get('message')=='프로젝트를 저장했습니다.')
                document=json.loads(dest.read_text(encoding='utf-8'));assert document['version']==10 and document['levels']==project['levels'] and document['projectFunctions']==[function]
                host.send('play');host.expect('state',lambda s:s['playing']);host.expect('frame',lambda p:p['frame'].get('logic',{}).get('variables',{}).get('level:out')==7)
                host.send('stop');host.expect('state',lambda s:not s['playing'])
                print('PASS actual Go/engine Win32 authored scene10/logic6: task tween exact4, delayed return7, stop/undo/redo; shared-only project10 preserves caller8/4',flush=True)
                report.update(integration='PASS',hostKind='Windows Go host under Wine' if windows else 'Mac Go QA adapter host',hostSHA256=initial_host_hash)
            finally:host.close()
        assert digest(a.host)==initial_host_hash,'QA host bytes changed during integration'
    report['result']='PASS';(OUT/'forms-report.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
if __name__=='__main__':main()
