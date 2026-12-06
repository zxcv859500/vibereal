// Compiled runtime adapter tests. Authoring formats and native forms do not yet expose these actions.
'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
require('../web/scene/components.js');require('../web/runtime/actors.js');require('../web/runtime/behavior.js');
const actor=actor=>({kind:'actor',actor}),variable=variable=>({kind:'variable',variable}),event=field=>({kind:'event',field}),parameter=parameter=>({kind:'parameter',parameter});
const property=(property,target)=>({kind:'property',property,target}),op=(op,...args)=>({kind:'operation',op,args});
const def=(id,type='number',initial=0,scope='level',owner)=>({id,name:id,type,initial,scope,...(owner?{owner}:{})});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const add=(key='level:n')=>({type:'add',variable:key,value:1}),set=(key,value)=>({type:'set',variable:key,value});
const wait=seconds=>({type:'wait',seconds}),entity=id=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,actions,returnType,locals});
const call=(id,args,result)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{})});
function setup(variables=[],rules=[],functions=[]){
  const objects=new Map(['a','b','controller'].map(id=>[id,entity(id)]));
  const registry=VibeActors.create({session:'run',levelId:'room',catalog:[{id:'plain',controller:false}],actors:[...objects.keys()].map(id=>({id,prototypeId:'plain',active:true}))});
  let behavior;const performed=[];
  function finish(plan){
    const preview=registry.inspectPlan(plan);
    for(const ref of preview.added)objects.set(ref.actorId,entity(ref.actorId));
    for(const ref of preview.removed)objects.delete(ref.actorId);
    const result=registry.commit(plan);behavior?.reconcileActors(result);return result;
  }
  const adapter={reference:id=>registry.reference(id),resolve:ref=>registry.resolve(ref),exists:ref=>registry.exists(ref),isActive:ref=>registry.isActive(ref),object:id=>objects.get(id),
    spawn:request=>finish(registry.planSpawn(request)),destroy:ref=>finish(registry.planDestroy(ref)),setActive:(ref,enabled)=>finish(registry.planSetActive(ref,enabled))};
  const source={objects:[...objects.values()],logic:{version:6,variables,rules,functions,signals:[]}};
  behavior=VibeBehavior.create(source,a=>performed.push(a),[],(name,id)=>{
    if(!objects.has(id))throw Error('dead read');
    if(name==='actor.name')return objects.get(id).name;
    if(name==='has.body')return false;
    throw Error('unsupported property');
  },{read:()=>[0,0,0],validate:()=>{}},adapter);
  return {behavior,registry,adapter,objects,performed,values:()=>behavior.snapshot().variables};
}

test('nullable actor locals, parameters, returns and safe guards retain dead weak values',()=>{
  const r=setup([def('held','actor',null),def('exists','boolean',true),def('n')],[rule('start',[
    set('level:held',actor('a')),
    call('identity',{who:variable('level:held')},'level:held'),
    {type:'destroy',target:variable('level:held')},
    call('alive',{who:variable('level:held')},'level:exists'),
    {type:'if',condition:op('and',property('actor.exists',variable('level:held')),op('eq',property('actor.name',variable('level:held')),'a')),then:[add()],else:[]}
  ])],[
    fn('identity',[{id:'who',name:'who',type:'actor'}],[set('local:saved',parameter('who')),{type:'return',value:variable('local:saved')}],'actor',[{id:'saved',name:'saved',type:'actor',initial:null}]),
    fn('alive',[{id:'who',name:'who',type:'actor'}],[{type:'return',value:property('actor.exists',parameter('who'))}],'boolean')
  ]);
  r.behavior.tick(0);assert.equal(r.values()['level:exists'],false);assert.equal(r.values()['level:n'],0);
  assert.equal(r.values()['level:held'].actorId,'a');assert.equal(r.registry.exists(r.values()['level:held']),false);
});

test('spawn stores a typed result, follows live object lookup and destroy keeps external references',()=>{
  const r=setup([def('made','actor',null),def('label','string','')],[rule('start',[
    {type:'spawn',nodes:[{prototypeId:'plain'}],parent:null,result:'level:made'},
    set('level:label',property('actor.name',variable('level:made'))),
    {type:'move',target:variable('level:made'),value:[2,0,0]},
    {type:'destroy',target:variable('level:made')}
  ])]);r.behavior.tick(0);
  assert.equal(r.values()['level:made'].actorId,'rt_1_0');assert.equal(r.values()['level:label'],'rt_1_0');
  assert.equal(r.registry.exists(r.values()['level:made']),false);assert.equal(r.performed[0].target,'rt_1_0');
  assert.deepEqual(r.behavior.snapshot().transforms,{});
  const bad=setup([def('made','actor',null)],[rule('start',[{type:'spawn',nodes:[{prototypeId:'missing'}],parent:null,result:'level:made'}])]);
  const before=bad.registry.snapshot();assert.throws(()=>bad.behavior.tick(0),/prototype/);assert.deepEqual(bad.registry.snapshot(),before);assert.equal(bad.values()['level:made'],null);
});

test('actor reference equality compares identity and does not emit changes for copied equal values',()=>{
  const r=setup([def('held','actor',null),def('n')],[rule('start',[set('level:held',actor('a')),set('level:held',actor('a'))]),rule('changed',[add()],{type:'change',variable:'level:held'})]);
  r.behavior.tick(0);assert.equal(r.values()['level:n'],1);
  const old=setup([def('n')],[rule('start',[{type:'if',condition:op('eq',0,1),then:[add()],else:[]}])]);old.behavior.tick(0);assert.equal(old.values()['level:n'],0);
});

test('deleting an event owner stops its current flow without skipping the next queued event',()=>{
  const r=setup([def('n')],[rule('a',[{type:'destroy',target:event('actor')},add()],{type:'enter',source:'a'}),rule('b',[add()],{type:'enter',source:'b'})]);
  r.behavior.tick(0,{triggers:new Set(['a','b'])});assert.equal(r.values()['level:n'],1);assert.equal(r.registry.reference('a'),null);
});

test('disabled task owners and removed tween targets cancel retained work without resuming on enable',()=>{
  const r=setup([def('n')],[rule('start',[
    {...call('later',{}),type:'startTask',target:actor('a'),name:'later'},
    {type:'tweenMove',target:actor('b'),value:[5,0,0],seconds:1,easing:'linear'},add()
  ])],[fn('later',[],[wait(.5),add()])]);r.behavior.tick(0);
  r.adapter.setActive(r.registry.reference('a'),false);r.adapter.destroy(r.registry.reference('b'));
  r.adapter.setActive(r.registry.reference('a'),true);r.behavior.tick(2);assert.equal(r.values()['level:n'],0);
});

test('contact pairs capture event.other and suppress queued events for deleted subjects',()=>{
  const r=setup([def('other','actor',null),def('n')],[
    rule('hit',[set('level:other',event('other')),{type:'destroy',target:event('other')},add()],{type:'contactBegin',source:'a'}),
    rule('lateHit',[add()],{type:'contactBegin',source:'a'}),
    rule('reverse',[add()],{type:'contactBegin',source:'b'}),rule('end',[add()],{type:'contactEnd',source:'a'})
  ]);
  const a=r.registry.reference('a'),b=r.registry.reference('b');
  r.behavior.tick(0,{contactPairs:[{source:a,other:b},{source:b,other:a}]});assert.equal(r.values()['level:n'],1);
  assert.deepEqual(r.values()['level:other'],b);r.behavior.tick(.1,{contactPairs:[]});assert.equal(r.values()['level:n'],1);
});

test('trigger interaction only targets the current controller pair and emits live exits once',()=>{
  const r=setup([def('n'),def('ends')],[rule('use',[add()],{type:'interact',source:'a'}),rule('exit',[add('level:ends')],{type:'exit',source:'a'})]);
  const a=r.registry.reference('a'),b=r.registry.reference('b'),controller=r.registry.reference('controller');
  const pairs=[{source:a,other:b},{source:a,other:controller}];
  r.behavior.tick(0,{triggerPairs:pairs,controller,interactions:1});assert.equal(r.values()['level:n'],1);
  r.behavior.tick(.1,{triggerPairs:[pairs[0]],controller,interactions:1});assert.equal(r.values()['level:n'],1);assert.equal(r.values()['level:ends'],1);
  r.adapter.setActive(a,false);r.behavior.tick(.1,{triggerPairs:[],controller});assert.equal(r.values()['level:ends'],1);
});

test('dead nullable arguments are safe but capability arguments dereference at call time',()=>{
  const r=setup([def('held','actor',null)],[rule('start',[set('level:held',actor('a')),{type:'destroy',target:actor('a')},call('needs',{who:variable('level:held')})])],
    [fn('needs',[{id:'who',name:'who',type:'actor',requires:['render']}],[])]);
  assert.throws(()=>r.behavior.tick(0),/대상 액터/);assert.equal(r.values()['level:held'].actorId,'a');
});

test('entity-owned state is disposed but level values referencing it remain',()=>{
  const r=setup([def('local','number',7,'entity','a'),def('held','actor',null)],[rule('start',[set('level:held',actor('a')),{type:'destroy',target:actor('a')}])]);
  r.behavior.tick(0);assert.equal(Object.hasOwn(r.values(),'entity:a:local'),false);assert.equal(r.values()['level:held'].actorId,'a');
});

test('absent restored owners do not regain private values or process stale source events',()=>{
  const r=setup([def('private','number',7,'entity','gone'),def('n')],[rule('old',[add()],{type:'enter',source:'gone'})]);
  assert.equal(Object.hasOwn(r.values(),'entity:gone:private'),false);
  r.behavior.tick(0,{triggers:new Set(['gone'])});assert.equal(r.values()['level:n'],0);
});
