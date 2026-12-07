"""Native Win32 prefab authoring protocol fixture (not a Go host validation test).

The helper is uniquely copied, every window's process image is checked by the
controller, and only generated in-memory state is used. --state supplies a
catalog11 baseline recorded from the host; no supplied project is edited.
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
import native_transform_windows as transport


def fixture(baseline):
    state=copy.deepcopy(baseline)
    state.update(projectRevision='prefab-fixture-1',prefabs=[],prefabInstances=[],prefabOwners={k:{} for k in ('objects','variables','rules','functions','signals')},prefabUsage=[],projectFunctions=[],selection='door')
    level=state['editLevelId'];state['activeLevelId']=level
    state['scene']['version']=10;state['scene']['logic']=dict(version=6,variables=[dict(id='state',name='외부 상태',scope='game',type='number',initial=0)],rules=[],signals=[],functions=[])
    source=copy.deepcopy(next(o for o in state['scene']['objects'] if o['id']=='door'));source.update(x=0,y=0,z=0,scale=1)
    for key in ('rotation','scale3','parentId'):source.pop(key,None)
    inputs={k:[] for k in ('actors','variables','signals','portals')};inputs['variables']=[dict(id='state',name='외부 상태',type='number')]
    logic=dict(version=6,variables=[],signals=[],functions=[],rules=[dict(id='open',name='외부 상태 설정',once=False,event=dict(type='start'),conditions=[],actions=[dict(type='set',variable='binding:state',value=1)])])
    definition=dict(id='door-prefab',name='공용 문',rootId='door',objects=[source],inputs=inputs,logic=logic)
    bindings={k:{} for k in inputs};bindings['variables']={'state':'game:state'}
    instance=dict(id='door-instance',levelId=level,prefabId='door-prefab',placement=dict(x=5,y=0,z=0,scale=1),ids=dict(objects={'door':'door'},variables={},rules={'open':'door-open'},functions={},signals={}),bindings=bindings,overrides=[dict(kind='object',sourceId='door',path=['color'],value='#ff9900')],ruleOrder=['open'])
    state['prefabs']=[definition];state['prefabInstances']=[instance];state['prefabOwners']['objects']['door']=dict(instanceId='door-instance',kind='object',sourceId='door');state['prefabUsage']=[dict(prefabId='door-prefab',instanceId='door-instance',levelId=level,levelName='검사 레벨',rootId='door',rootName='문',overrideCount=2,legacyLogic=False)]
    state['scene']['logic']['variables'].append(dict(id='state2',name='대체 상태',scope='game',type='number',initial=0))
    state['prefabBindingOptions']={level:dict(actors=[],signals=[],variables=[dict(key='game:state',name='외부 상태',type='number',options=None),dict(key='game:state2',name='대체 상태',type='number',options=[])])}
    return state


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ('helper','controller','state'):parser.add_argument('--'+name,type=Path,required=True)
    parser.add_argument('--wine',type=Path);parser.add_argument('--wine-prefix',type=Path)
    args=parser.parse_args();env=dict(os.environ);launch=[]
    if args.wine:
        assert args.wine_prefix;env.update(WINEPREFIX=str(args.wine_prefix.resolve()),WINEDEBUG='-all',MVK_CONFIG_LOG_LEVEL='0');launch=[str(args.wine.resolve())]
    if 'prefabs.v1' not in transport.StudioFeatures:transport.StudioFeatures.append('prefabs.v1')
    baseline=json.loads(args.state.read_text());assert baseline['componentCatalog']['version']==13
    with tempfile.TemporaryDirectory(prefix='vibereal-prefab-windows-') as tmp:
        stage=Path(tmp);helper=stage/'owned-prefab-helper.exe';shutil.copy2(args.helper,helper)
        image='Z:'+str(helper.resolve()).replace('/','\\') if args.wine else str(helper.resolve())
        window=transport.Window(launch+[str(helper.resolve()),'--backend','opengl'],env,stage/'helper.log');stop=threading.Event();requests=[];errors=[];state=fixture(baseline)
        try:
            window.wait('ready');window.send(state)
            def handle():
                try:
                    rejected=False;binding_rejected=False
                    while not stop.is_set():
                        try:request=window.messages.get(timeout=.1)
                        except queue.Empty:continue
                        if isinstance(request,BaseException):raise request
                        if not request['type'].startswith('prefab'):continue
                        requests.append(copy.deepcopy(request));assert request['baseProjectRevision']==state['projectRevision'] and request['levelId']==state['editLevelId'];assert request['prefabRequestId'].isascii()
                        if request['type']=='prefabUpdate':
                            if not rejected:
                                rejected=True
                                # Neither unrelated notice nor a matching-content state without a receipt may complete this request.
                                window.send(dict(type='notice',message='unrelated notice',prefabRequestId='another-request'))
                                uncorrelated=copy.deepcopy(state);uncorrelated['prefabs'][0]=request['prefabDefinition'];window.send(uncorrelated)
                                uncorrelated['prefabReceipt']=dict(requestId='wrong-request',type=request['type'],projectRevision=state['projectRevision']);window.send(uncorrelated)
                                time.sleep(.6)
                                window.send(dict(type='notice',message='프리팹 테스트 거절',prefabRequestId=request['prefabRequestId']))
                                continue
                            state['prefabs'][0]=request['prefabDefinition']
                        elif request['type']=='prefabRevert':
                            assert request['prefabOverrideIndices']==[1];state['prefabInstances'][0].pop('ruleOrder')
                        elif request['type']=='prefabPlace':
                            assert request['prefabBindings']['variables']=={'state':'game:state'}
                            placed=copy.deepcopy(state['prefabInstances'][0]);placed.update(id='placed-instance',placement=request['prefabPlacement'],bindings=request['prefabBindings'],overrides=[]);state['prefabInstances'].append(placed)
                        elif request['type']=='prefabBind':
                            assert request['prefabBindings']['variables']=={'state':'game:state2'}
                            if not binding_rejected:
                                binding_rejected=True;window.send(dict(type='notice',message='입력 테스트 거절',prefabRequestId=request['prefabRequestId']));continue
                            state['prefabInstances'][0]['bindings']=request['prefabBindings']
                        elif request['type']=='prefabApply':
                            state['prefabInstances'][0]['overrides']=[];state['prefabInstances'][0].pop('ruleOrder',None)
                        elif request['type']=='prefabUnpack':
                            state['prefabInstances']=[i for i in state['prefabInstances'] if i['id']!=request['instanceId']];state['prefabOwners']['objects'].pop('door')
                        elif request['type']=='prefabDelete':
                            assert request['unpackInstances'] is True;state['prefabs']=[];state['prefabInstances']=[];state['prefabUsage']=[]
                        elif request['type']=='prefabCreate':
                            assert request['selection']=='switch' and request['name']=='새 스위치 원본' and request['prefabRuleIds']==[]
                            captured=copy.deepcopy(requests[1]['prefabDefinition']);captured.update(id='captured-prefab',name=request['name'],rootId='switch',objects=[copy.deepcopy(next(o for o in state['scene']['objects'] if o['id']=='switch'))]);state['prefabs']=[captured]
                            created=dict(id='new-instance',levelId=state['editLevelId'],prefabId='captured-prefab',placement=dict(x=0,y=0,z=0,scale=1),ids=dict(objects={'switch':'switch'},variables={},rules={},functions={},signals={}),bindings={k:{} for k in ('actors','variables','signals','portals')},overrides=[]);state['prefabInstances']=[created]
                            state['prefabOwners']['objects']['switch']=dict(instanceId='new-instance',kind='object',sourceId='switch');state['selection']='switch'
                        else:raise AssertionError(request)
                        state['projectRevision']='prefab-fixture-'+str(len(requests)+1)
                        state['prefabReceipt']=dict(requestId=request['prefabRequestId'],type=request['type'],projectRevision=state['projectRevision']);window.send(state)
                except Exception as error:errors.append(error)
            thread=threading.Thread(target=handle,daemon=True);thread.start()
            result=subprocess.run(launch+[str(args.controller.resolve()),image],env=env,capture_output=True,text=True,encoding='utf-8',timeout=100)
            assert result.returncode==0,result.stdout+result.stderr+'\n'+repr(errors)+'\n'+window.log_path.read_text()[-2000:]
            assert not errors,errors
            assert [r['type'] for r in requests]==['prefabUpdate','prefabUpdate','prefabRevert','prefabPlace','prefabBind','prefabBind','prefabApply','prefabUnpack','prefabDelete','prefabCreate'],requests
            first,second=copy.deepcopy(requests[:2]);first.pop('prefabRequestId');second.pop('prefabRequestId');assert first==second,'rejected draft changed'
            bind1,bind2=copy.deepcopy(requests[4:6]);bind1.pop('prefabRequestId');bind2.pop('prefabRequestId');assert bind1==bind2,'rejected binding draft changed'
            definition=requests[1]['prefabDefinition'];assert definition['name']=='공용 문 수정';assert definition['objects'][0]['components']['render']['shape']=='sphere';assert definition['logic']['rules'][0]['actions']==[dict(type='set',variable='binding:state',value=7)];assert definition['logic']['variables']==[] and definition['logic']['signals']==[],'fabricated input declarations persisted'
            print(result.stdout.strip());print('PASS all 8 prefab IPC native entries: source + binding reject/retry, exact source AST/no fabricated declarations, apply/unpack/used-delete/capture; host persistence/runtime not claimed')
        finally:
            stop.set()
            if 'thread' in locals():thread.join(2)
            window.close()
        window=transport.Window(launch+[str(helper.resolve()),'--backend','opengl'],env,stage/'stale.log')
        try:
            window.wait('ready');state=fixture(baseline);window.send(state)
            result=subprocess.Popen(launch+[str(args.controller.resolve()),image,'--stale'],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
            assert result.stdout.readline().strip()=='DRAFT_OPEN';changed=copy.deepcopy(state);changed['projectRevision']='external-change';window.send(changed)
            out,err=result.communicate(timeout=20);assert result.returncode==0,out+err
            pending=[]
            while not window.messages.empty():pending.append(window.messages.get())
            assert not any(isinstance(m,dict) and m.get('type','').startswith('prefab') for m in pending),pending
            print(out.strip())
        finally:window.close()

        for mode in ('--noop','--disconnect','--usage'):
            window=transport.Window(launch+[str(helper.resolve()),'--backend','opengl'],env,stage/(mode[2:]+'.log'))
            try:
                window.wait('ready');state=fixture(baseline)
                if mode=='--usage':
                    state['levels'].append(dict(id='level-2',name='보조 레벨',gates=[]));other=copy.deepcopy(state['prefabInstances'][0]);other.update(id='other-instance',levelId='level-2');state['prefabInstances'].append(other)
                    state['prefabUsage'].append(dict(prefabId='door-prefab',instanceId='other-instance',levelId='level-2',levelName='보조 레벨',rootId='other-door',rootName='다른 문',overrideCount=0,legacyLogic=False))
                    state['prefabBindingOptions']['level-2']=dict(actors=[],signals=[],variables=[dict(key='level:elsewhere',name='두 번째 레벨 값',type='number',options=None)])
                window.send(state)
                child=subprocess.Popen(launch+[str(args.controller.resolve()),image,mode],env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
                if mode!='--usage':
                    expected='NOOP_PENDING' if mode=='--noop' else 'DISCONNECT_PENDING';assert child.stdout.readline().strip()==expected
                request=window.wait('prefabUpdate')
                if mode=='--noop':
                    assert request['prefabDefinition']==state['prefabs'][0];window.send(state);time.sleep(.5)
                    state['prefabReceipt']=dict(requestId=request['prefabRequestId'],type=request['type'],projectRevision=state['projectRevision']);window.send(state)
                elif mode=='--disconnect':window.send(dict(type='connectionError',message='격리된 프리팹 연결 종료 검사'))
                else:
                    assert request['prefabDefinition']['inputs']['variables'][0]['name']=='외부 점수'
                    assert request['prefabInstanceBindings']==[dict(instanceId='other-instance',bindings=dict(actors={},variables={'state':'level:elsewhere'},signals={},portals={}))],request
                    assert request['levelId']==state['editLevelId'],'edit command context changed to target level'
                    state['prefabs'][0]=request['prefabDefinition'];state['prefabInstances'][1]['bindings']=request['prefabInstanceBindings'][0]['bindings'];state['projectRevision']='source-and-other-level-bindings'
                    state['prefabReceipt']=dict(requestId=request['prefabRequestId'],type=request['type'],projectRevision=state['projectRevision']);window.send(state)
                out,err=child.communicate(timeout=20);assert child.returncode==0,out+err;print(out.strip())
            finally:window.close()

if __name__=='__main__':main()
