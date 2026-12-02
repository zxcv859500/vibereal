"""Real stdio host, autosave and engine-child coverage for prefab authoring.

Uses isolated projects and does not publish or rebuild the release/templates.
python3 tests/prefab_pipe.py PATH_TO_HOST [--output DIRECTORY]
"""
import argparse
import copy
import hashlib
import json
from pathlib import Path
import tempfile
import time

from native_pipe import Studio
from behavior_pipe import open_project, save, variable, rule
from expressions_pipe import frame, tap, variables


def fixture():
    shared = dict(id='announce', name='공용 문 안내', parameters=[dict(id='who', name='문', type='actor')],
                  locals=[], returnType='void', actions=[dict(type='message', text=dict(
                      kind='property', property='actor.name', target=dict(kind='parameter', parameter='who')))])
    levels = []
    for name, other in [('a', 'b'), ('b', 'a')]:
        objects = [dict(id='hero', name='플레이어', type='entity', x=0,y=0,z=0,scale=1,
                        components=dict(render=dict(shape='player'), controller=dict(speed=4,jump=7))),
                   dict(id='door', name='재사용 문', type='gate', x=4,y=0,z=-1.4,scale=1,color='#ff0000',
                        portal=dict(levelId=other, actorId='arrival')),
                   dict(id='sensor', name='문 감지', type='entity', x=-4,y=0,z=1.4,scale=1,parentId='door',
                        components=dict(trigger=dict(shape='box',size=[20,20,20],offset=[0,0,0]))),
                   dict(id='arrival', name='도착 지점', type='gate', x=12,y=0,z=0,scale=1)]
        logic = dict(version=6, variables=[variable('key','game','boolean',True),
            variable('opens','entity',owner='door'), variable('pulseCount')],
            signals=[dict(name='public',type='number')], functions=[dict(
                id='openDoor', name='문 열기', parameters=[],locals=[],returnType='void',actions=[
                    dict(type='add',variable='entity:door:opens',value=1),
                    dict(type='tweenRotate',target='door',value=[0,90,0],seconds=.05,easing='linear'),
                    dict(type='wait',seconds=.05),dict(type='emit',name='privatePulse'),
                    dict(type='emit',name='public',payload=1),
                    dict(type='visible',target='hero',enabled=True),
                    dict(type='call',scope='project',function='announce',arguments=[dict(parameter='who',value=dict(kind='actor',actor='door'))])])],
            rules=[rule('interact',dict(type='interact',source='sensor'),[
                dict(type='startTask',target='door',name='open',function='openDoor',arguments=[])]),
                rule('publicListener',dict(type='signal',name='public'),[dict(type='message',text='문 신호')]),
                rule('pulse',dict(type='signal',name='privatePulse'),[dict(type='add',variable='level:pulseCount',value=1)])])
        logic['rules'][0]['conditions']=[dict(variable='game:key',op='eq',value=True)]
        # Custom mode intentionally has no legacy gate auto-trigger. Its portal
        # is a declared interaction rule, checked before starting another task.
        travel=rule('travel',dict(type='interact',source='sensor'),[dict(type='portal',levelId=other,actorId='arrival')])
        travel['conditions']=[dict(variable='entity:door:opens',op='gte',value=1)]
        logic['rules'].insert(0,travel)
        levels.append(dict(id=name,scene=dict(version=10,name=name,theme='grove',goal=0,speed=4,
            rules=dict(mode='custom',seconds=60),objects=objects,logic=logic)))
    return dict(version=10,name='프리팹 통합 실험',startLevelId='a',activeLevelId='a',levels=levels,projectFunctions=[shared])


def author(studio, state, command, **fields):
    request = 'request-'+str(time.monotonic_ns())
    studio.send(command, levelId=state['editLevelId'],baseProjectRevision=state['projectRevision'],
                prefabRequestId=request, **fields)
    result=studio.expect('state',lambda p:p.get('prefabReceipt',{}).get('requestId')==request)
    receipt=result['prefabReceipt']
    assert receipt['type']==command and receipt['projectRevision']==result['projectRevision']
    return result


def reject(studio, state, command, *, evidence=None, **fields):
    request='reject-'+str(time.monotonic_ns())
    studio.send(command,levelId=state['editLevelId'],baseProjectRevision=state['projectRevision'],
                prefabRequestId=request,**fields)
    notice=studio.expect('notice',lambda p:p.get('prefabRequestId')==request)
    assert notice['message']
    if evidence is not None:
        evidence.append(dict(command=command,requestId=request,fields=copy.deepcopy(fields),notice=copy.deepcopy(notice)))
    studio.send('ready')
    result=studio.expect('state',lambda p:p.get('message')=='준비')
    assert result['projectRevision']==state['projectRevision']
    return result


def extended_fixture():
    """Extra candidates live only in this test; fixture() remains the Mac contract."""
    project=fixture()
    project['name']='프리팹 입력·전파 회귀'
    for level in project['levels']:
        scene=level['scene']
        scene['objects'].extend([
            dict(id='otherActor',name='대체 표시 대상',type='entity',x=30,y=0,z=0,scale=1,
                 components=dict(render=dict(shape='box'))),
            dict(id='otherArrival',name='대체 도착 지점',type='gate',x=-24,y=0,z=18,scale=1)])
        scene['logic']['variables'].extend([variable('otherKey','game','boolean',True),variable('otherSignalCount')])
        scene['logic']['signals'].append(dict(name='otherPublic',type='number'))
        scene['logic']['rules'].append(rule('otherListener',dict(type='signal',name='otherPublic'),
            [dict(type='add',variable='level:otherSignalCount',value=1)]))
    return project


def select_level(studio, level):
    studio.send('levelSelect',levelId=level)
    return studio.expect('state',lambda p:p['editLevelId']==level and not p['playing'])


def resolved_bindings(state, instance_id, expected):
    instance=next(i for i in state['prefabInstances'] if i['id']==instance_id)
    assert instance['bindings']==expected
    function=next(f for f in state['scene']['logic']['functions'] if f['id']==instance['ids']['functions']['openDoor'])
    assert next(a for a in function['actions'] if a['type']=='visible')['target']=='otherActor'
    assert any(a['type']=='emit' and a['name']=='otherPublic' for a in function['actions'])
    interaction=next(r for r in state['scene']['logic']['rules'] if r['id']==instance['ids']['rules']['interact'])
    assert interaction['conditions']==[dict(variable='game:otherKey',op='eq',value=True)]
    travel=next(r for r in state['scene']['logic']['rules'] if r['id']==instance['ids']['rules']['travel'])
    portal=next(iter(expected['portals'].values()))
    assert travel['actions']==[dict(type='portal',**portal)]
    root=next(o for o in state['scene']['objects'] if o['id']==instance['ids']['objects']['door'])
    assert root['portal']==portal


def run_extended(binary, output):
    source=output/'extended-source.json';source.write_text(json.dumps(extended_fixture(),ensure_ascii=False,indent=2))
    checks=[];evidence={}
    with tempfile.TemporaryDirectory(prefix='vibereal-prefab-bind-') as tmp:
        directory=Path(tmp);store=directory/'store';studio=Studio(binary,store)
        try:
            studio.send('ready');studio.expect('state');studio.expect('mesh')
            state=open_project(studio,source,'프리팹 입력·전파 회귀')
            state=author(studio,state,'prefabCreate',selection='door',name='입력 연결 문',prefabRuleIds=['travel','interact','pulse'])
            original=copy.deepcopy(state['prefabInstances'][0]);instance_id=original['id'];prefab_id=original['prefabId']
            before=save(studio,directory/'before-bind.json')
            # A prompt is an intention to open a native draft, never an authoring transaction.
            for text,selection,action in [('새 이름 프리팹으로 저장','otherActor','create'),
                    ('입력 연결 문 프리팹 배치','door','place'),('프리팹 원본 적용','door','apply'),
                    ('프리팹 재정의 복원','door','revert'),('프리팹 연결 해제','door','unpack')]:
                raw=(store/'project.json').read_bytes();revision=state['projectRevision']
                studio.send('plan',prompt=text,selection=selection)
                intent=studio.expect('prefabPrompt')
                assert intent['action']==action and intent['projectRevision']==revision and intent['levelId']=='a'
                studio.send('ready');state=studio.expect('state',lambda p:p.get('message')=='준비')
                assert state['projectRevision']==revision and (store/'project.json').read_bytes()==raw
                assert save(studio,directory/'after-prompt.json')==before
            checks.append('five natural prefab prompts preserve revision, autosave bytes and portable authored project')

            changed=copy.deepcopy(original['bindings'])
            for kind,value in [('actors','otherActor'),('variables','game:otherKey'),('signals','otherPublic'),
                    ('portals',dict(levelId='b',actorId='otherArrival'))]:
                key=next(iter(changed[kind]));changed[kind][key]=value
            revision=state['projectRevision']
            state=author(studio,state,'prefabBind',instanceId=instance_id,prefabBindings=changed)
            assert state['projectRevision']!=revision
            resolved_bindings(state,instance_id,changed)
            bound=save(studio,directory/'bound.json')
            expected=copy.deepcopy(before);expected['prefabInstances'][0]['bindings']=changed
            assert bound==expected and json.loads((store/'project.json').read_text())['game']==bound
            studio.send('undo');state=studio.expect('state',lambda p:p.get('message')=='실행 취소')
            assert state['prefabInstances'][0]==original and save(studio,directory/'undo-bind.json')==before
            studio.send('redo');state=studio.expect('state',lambda p:p.get('message')=='다시 실행')
            assert save(studio,directory/'redo-bind.json')==bound
            checks.append('non-noop prefabBind actor/variable/signal/portal commit changes only bindings, exact save/autosave/undo/redo')
        finally:
            studio.close()
        studio=Studio(binary,store)
        try:
            studio.send('ready');state=studio.expect('state');studio.expect('mesh')
            assert save(studio,directory/'reopened-bind.json')==bound
            resolved_bindings(state,instance_id,changed)
            assert state['prefabInstances'][0]['ids']==original['ids']
            studio.send('play');studio.expect('state',lambda p:p['playing'])
            frame(studio,lambda f:variables(f).get('entity:door:opens')==0)
            tap(studio)
            opened=frame(studio,lambda f:variables(f).get('level:otherSignalCount')==1 and variables(f).get('level:pulseCount')==1)
            assert opened['logic']['visible'].get('otherActor') is True and 'hero' not in opened['logic']['visible']
            assert opened['logic']['transforms']['door']['rotation']==[0,90,0]
            tap(studio);studio.expect('state',lambda p:p.get('playing') and p['activeLevelId']=='b')
            arrived=frame(studio,lambda f:any(p['id']=='hero' and abs(p['p'][0]+24)<.01 and abs(p['p'][2]-18)<.01 for p in f['poses']))
            studio.send('stop');state=studio.expect('state',lambda p:not p['playing'] and p['editLevelId']=='a')
            assert save(studio,directory/'after-bound-play.json')==bound
            evidence['bindingRuntime']=dict(visible=opened['logic']['visible'],variables=variables(opened),
                arrival=next(p['p'] for p in arrived['poses'] if p['id']=='hero'))
            checks.append('bound inputs survive restart and execute other actor/public signal/other arrival portal; play leaves authoring unchanged')

            state=select_level(studio,'b')
            other_bindings=copy.deepcopy(changed)
            other_bindings['portals'][next(iter(other_bindings['portals']))]=dict(levelId='a',actorId='otherArrival')
            state=author(studio,state,'prefabPlace',prefabId=prefab_id,prefabPlacement=dict(x=40,y=0,z=0,scale=1),prefabBindings=other_bindings)
            remote=copy.deepcopy(next(i for i in state['prefabInstances'] if i['levelId']=='b'))
            definition=copy.deepcopy(state['prefabs'][0]);definition['objects'][0]['color']='#7c3aed'
            next(a for a in definition['logic']['functions'][0]['actions'] if a['type']=='wait')['seconds']=.125
            state=author(studio,state,'prefabUpdate',prefabDefinition=definition)
            for level,instance in [('b',remote),('a',original)]:
                if state['editLevelId']!=level:state=select_level(studio,level)
                current=next(i for i in state['prefabInstances'] if i['id']==instance['id'])
                assert current['ids']==instance['ids'] and current['placement']==instance['placement']
                root=next(o for o in state['scene']['objects'] if o['id']==current['ids']['objects']['door'])
                assert root['color']=='#7c3aed'
                function=next(f for f in state['scene']['logic']['functions'] if f['id']==current['ids']['functions']['openDoor'])
                assert next(a for a in function['actions'] if a['type']=='wait')['seconds']==.125
                if level=='b':assert next(o for o in state['scene']['objects'] if o['id']=='door')['color']=='#ff0000'
                resolved_bindings(state,instance['id'],other_bindings if level=='b' else changed)
            final=save(studio,output/'extended-authored.json')
            assert len(final['prefabInstances'])==2 and {i['levelId'] for i in final['prefabInstances']}=={'a','b'}
            checks.append('source object and function changes propagate across two levels, preserving actual IDs, placements, distinct bindings and unowned actors')
        finally:
            studio.close()
        studio=Studio(binary,store)
        try:
            studio.send('ready');state=studio.expect('state');studio.expect('mesh')
            assert save(studio,directory/'reopened-two-levels.json')==final
            state=select_level(studio,'b');resolved_bindings(state,remote['id'],other_bindings)
            assert next(o for o in state['scene']['objects'] if o['id']==remote['ids']['objects']['door'])['color']=='#7c3aed'
            checks.append('two-level shared source and instance bindings survive a second host restart')
        finally:
            studio.close()
    (output/'extended-evidence.json').write_text(json.dumps(evidence,ensure_ascii=False,indent=2))
    return checks,dict(path=str(source.resolve()),sha256=hashlib.sha256(source.read_bytes()).hexdigest())


def run(binary, output):
    output.mkdir(parents=True,exist_ok=True)
    source=output/'source.json';source.write_text(json.dumps(fixture(),ensure_ascii=False,indent=2))
    checks=[]
    with tempfile.TemporaryDirectory(prefix='vibereal-prefab-') as tmp:
        directory=Path(tmp);store=directory/'store';studio=Studio(binary,store)
        try:
            studio.send('ready');studio.expect('state');studio.expect('mesh')
            state=open_project(studio,source,'프리팹 통합 실험')
            for key in ('prefabs','prefabInstances','prefabUsage','prefabOwners','prefabBindingOptions'):
                assert key in state,key
            state=author(studio,state,'prefabCreate',selection='door',name='문과 행동',prefabRuleIds=['travel','interact','pulse'])
            assert state['selection']=='door' and len(state['prefabs'])==len(state['prefabInstances'])==1
            instance=state['prefabInstances'][0];prefab=state['prefabs'][0];instance_id=instance['id'];prefab_id=prefab['id']
            assert [r['id'] for r in state['scene']['logic']['rules']]==['travel','interact','publicListener','pulse']
            assert state['prefabOwners']['objects']['sensor']['instanceId']==instance_id
            assert all(isinstance(v['options'],list) for v in state['prefabBindingOptions']['a']['variables'])
            captured=save(studio,directory/'captured.json')
            assert captured['version']==11 and not any(o['id']=='door' for o in captured['levels'][0]['scene']['objects'])
            checks.append('capture: hierarchy, selected rules, stable IDs, ownership, canonical save')

            state=author(studio,state,'prefabPlace',prefabId=prefab_id,prefabPlacement=dict(x=20,y=0,z=0,scale=1),prefabBindings=instance['bindings'])
            placed_id=state['prefabInstances'][-1]['id'];placed_root=state['selection']
            placed_variables=copy.deepcopy(state['prefabInstances'][-1]['ids']['variables'])
            assert placed_root!='door'
            before=state['projectRevision'];state=author(studio,state,'prefabBind',instanceId=placed_id,prefabBindings=instance['bindings'])
            assert before==state['projectRevision']
            definition=copy.deepcopy(state['prefabs'][0]);definition['objects'][0]['color']='#0000ff'
            state=author(studio,state,'prefabUpdate',prefabDefinition=definition)
            assert all(o.get('color')=='#0000ff' for o in state['scene']['objects'] if o['id'] in ('door',placed_root))
            checks.append('place, exact no-op receipt, source propagation')

            door=copy.deepcopy(next(o for o in state['scene']['objects'] if o['id']=='door'));door['color']='#00ff00'
            studio.send('update',object=door);state=studio.expect('state',lambda p:p['projectRevision']!=state['projectRevision'])
            local=next(i for i in state['prefabInstances'] if i['id']==instance_id)
            assert len(local['overrides'])==1
            state=author(studio,state,'prefabApply',instanceId=instance_id)
            assert not next(i for i in state['prefabInstances'] if i['id']==instance_id)['overrides']
            assert next(o for o in state['scene']['objects'] if o['id']==placed_root)['color']=='#00ff00'
            before_override=save(studio,directory/'before-override.json')
            door['color']='#ff00ff';studio.send('update',object=door)
            state=studio.expect('state',lambda p:p['projectRevision']!=state['projectRevision'])
            overridden=save(studio,directory/'overridden.json');null_rejections=[]
            for indices in ([None],[0,None]):
                raw=(store/'project.json').read_bytes();previous=copy.deepcopy(state)
                state=reject(studio,state,'prefabRevert',instanceId=instance_id,prefabOverrideIndices=indices,evidence=null_rejections)
                assert (store/'project.json').read_bytes()==raw
                for key in ('projectRevision','canUndo','canRedo','scene','prefabs','prefabInstances'):
                    assert state[key]==previous[key],key
            studio.send('undo');state=studio.expect('state',lambda p:p.get('message')=='실행 취소')
            assert save(studio,directory/'null-rejection-undo.json')==before_override
            studio.send('redo');state=studio.expect('state',lambda p:p.get('message')=='다시 실행')
            assert save(studio,directory/'null-rejection-redo.json')==overridden
            (output/'null-rejections.json').write_text(json.dumps(null_rejections,ensure_ascii=False,indent=2))
            checks.append('null and mixed-null override indices produce correlated rejection; revision/autosave/data/history preserved and exact undo/redo retained')
            state=author(studio,state,'prefabRevert',instanceId=instance_id,prefabOverrideIndices=[0])
            assert next(o for o in state['scene']['objects'] if o['id']=='door')['color']=='#00ff00'
            state=reject(studio,state,'prefabBind',instanceId=instance_id,prefabBindings=dict(actors={},variables={},signals={},portals={}))
            state=reject(studio,state,'prefabDelete',prefabId=prefab_id)
            checks.append('effective edit override, source apply, revert, atomic invalid bindings/delete rejection')

            stable=save(studio,directory/'stable.json')
            studio.send('playGame');studio.expect('state',lambda p:p['playing'])
            frame(studio,lambda p:variables(p).get('entity:door:opens')==0)
            tap(studio)
            played=frame(studio,lambda p:variables(p).get('entity:door:opens')==1 and variables(p).get('level:pulseCount')==1)
            assert played['logic']['transforms']['door']['rotation']==[0,90,0]
            assert variables(played)[placed_variables['entity:door:opens']]==0
            assert variables(played)[placed_variables['level:pulseCount']]==0
            (output/'instance-isolation.json').write_text(json.dumps(dict(first=instance['ids']['variables'],second=placed_variables,
                variables=variables(played)),ensure_ascii=False,indent=2))
            checks.append('same-level instances: first E input changes only first opens/private signal state; second remains zero')
            tap(studio)
            deadline=time.monotonic()+10;latest=None;arrived=False
            while time.monotonic()<deadline:
                packet=studio.packets.get(timeout=max(.01,deadline-time.monotonic()))
                if packet is None or isinstance(packet,BaseException):raise RuntimeError(str(packet))
                if packet['type']=='frame':latest=packet['frame']
                if packet['type']=='state' and packet.get('playing') and packet.get('activeLevelId')=='b':
                    arrived=True;break
            if not arrived:
                (output/'portal-diagnostic.json').write_text(json.dumps(dict(scene=state['scene'],frame=latest),ensure_ascii=False,indent=2))
                raise AssertionError('Portal did not activate; see portal-diagnostic.json')
            studio.send('input',keys=[],jump=0)
            studio.send('stop');state=studio.expect('state',lambda p:not p['playing'] and p['editLevelId']=='a')
            assert save(studio,directory/'after-play.json')==stable
            checks.append('real engine: local function + shared function, input, wait/tween, private signal, portal, authoring restored')

            state=author(studio,state,'prefabUnpack',instanceId=placed_id)
            assert placed_root not in state['prefabOwners']['objects']
            state=author(studio,state,'prefabDelete',prefabId=prefab_id,unpackInstances=True)
            assert state['prefabs']==state['prefabInstances']==[]
            studio.send('undo');state=studio.expect('state',lambda p:p.get('message')=='실행 취소')
            assert len(state['prefabs'])==len(state['prefabInstances'])==1
            final=save(studio,output/'authored.json')
            checks.append('unpack, delete with unpack, whole-project undo')
        finally:
            studio.close()
        reopened=Studio(binary,store)
        try:
            reopened.send('ready');state=reopened.expect('state');reopened.expect('mesh')
            assert save(reopened,directory/'reopened.json')==final
            assert state['prefabOwners']['objects']['door']['instanceId']==instance_id
            checks.append('autosave restart and immutable authoring round trip')
        finally:
            reopened.close()
    extended_checks,extended_source=run_extended(binary,output);checks.extend(extended_checks)
    return dict(result='PASS',checks=checks,hostPath=str(binary.resolve()),hostSHA256=hashlib.sha256(binary.read_bytes()).hexdigest(),
        executedSources=[dict(path=str(source.resolve()),sha256=hashlib.sha256(source.read_bytes()).hexdigest()),extended_source],
        scriptPath=str(Path(__file__).resolve()),
        fixtureSHA256=hashlib.sha256(source.read_bytes()).hexdigest(),scriptSHA256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
        scope='Real Go stdio host and engine children; no native UI/GPU or release/exported game claim.')


if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('binary',type=Path);parser.add_argument('--output',type=Path,default=Path('build/qa-prefab-final-pipe'))
    args=parser.parse_args();args.output.mkdir(parents=True,exist_ok=True)
    metadata=dict(hostPath=str(args.binary.resolve()),hostSHA256=hashlib.sha256(args.binary.read_bytes()).hexdigest(),
        scriptPath=str(Path(__file__).resolve()),scriptSHA256=hashlib.sha256(Path(__file__).read_bytes()).hexdigest())
    report=args.output/'report.json';report.write_text(json.dumps(dict(result='RUNNING',**metadata),indent=2))
    try:
        result=run(args.binary.resolve(),args.output.resolve())
    except Exception as error:
        report.write_text(json.dumps(dict(result='FAIL',error=str(error),**metadata),ensure_ascii=False,indent=2));raise
    report.write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n');print(json.dumps(result,ensure_ascii=False,indent=2))
