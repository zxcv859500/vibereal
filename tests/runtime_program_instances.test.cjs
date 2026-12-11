'use strict';
// Real behavior + registry + Cannon transactions, with the compiled v2 validator.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=global;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+file+'.js');
const clone=structuredClone;
const value=variable=>({kind:'variable',variable}),actor=actor=>({kind:'actor',actor}),event=field=>({kind:'event',field});
const def=(id,type='number',initial=0,extra={})=>({id,name:id,type,initial,scope:'level',...extra});
const rule=(id,actions,event={type:'start'},once=false)=>({id,name:id,event,conditions:[],actions,once});
const logic=(variables=[],rules=[],functions=[],signals=[])=>({version:7,variables,rules,functions,signals});
const fn=(id,actions)=>({id,name:id,parameters:[],locals:[],returnType:'void',actions});
const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
const entity=(id,components={render:{shape:'box'}},extra={})=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components,...extra});
const collider=kind=>({kind,shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]});
const program=(id,body=logic())=>({id,nodes:[{id:'root',prototypeId:'plain'}],inputs:inputs(),logic:body});
const spawn=(programId,result,extra={})=>({type:'spawnProgram',programId,bindings:bindings(),...(result?{result}:{}),...extra});
const add=(variable,value=1)=>({type:'add',variable,value});
function fixture(programs,actions,variables=[],extras=[]){
  const source={version:10,name:'프로그램 검사',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[]};
  const prototypes=[{id:'plain',object:entity('plain')},...extras.map(object=>({id:object.id,object}))];
  return {source,wrapper:{version:2,logic:logic(variables,[rule('setup',actions,{type:'start'},true)]),projectFunctions:[],programs},context:{config:{session:'run',levelId:'room',catalog:prototypes.map(p=>({id:p.id,controller:!!p.object.components?.controller})),actors:[]},prototypes}};
}
function start(data,visit){
  const validated=VibeRuntimePrograms.validate(data.wrapper,data.source.objects,data.context.prototypes);
  const source={...clone(data.source),logic:validated.logic,...(visit?{visit:clone(visit)}:{})},context={...clone(data.context),programs:validated.programs,...(visit?{visit:clone(visit.lifecycle)}:{})};
  const OriginalWorld=VibePhysics.World,originalBehavior=VibeBehavior.create;let world,behavior;
  VibePhysics.World=class extends OriginalWorld{constructor(...args){super(...args);world=this;}};
  VibeBehavior.create=(...args)=>(behavior=originalBehavior(...args));
  try{return {runtime:VibeSimulation.create(source,[],validated.projectFunctions,context),world,behavior};}
  finally{VibePhysics.World=OriginalWorld;VibeBehavior.create=originalBehavior;}
}
function advance(runtime,time){for(let left=time;left>1e-9;left-=1/60)runtime.advance(Math.min(left,1/60));}

test('two programs share AST but isolate variables, private signals, functions, tasks and timers',()=>{
  const p=program('enemy',logic([def('hp'),def('hits')],[
    rule('start',[{type:'call',function:'inc',arguments:[]},{type:'emit',name:'ping'},{type:'startTask',name:'later',target:actor('root'),function:'later',arguments:[]}]),
    rule('ping',[add('level:hits')],{type:'signal',name:'ping'}),rule('clock',[add('level:hp')],{type:'timer',seconds:.05})
  ],[fn('inc',[add('level:hp')]),fn('later',[{type:'wait',seconds:.05},add('level:hp',10)])]));
  const data=fixture([p],[spawn('enemy','level:a'),{type:'spawn',nodes:[{prototypeId:'plain'}],parent:null},spawn('enemy','level:b')],[def('a','actor',null),def('b','actor',null)]);
  const original=clone(data),{runtime:r}=start(data);let items=r.snapshot().logic.instances;
  assert.equal(items.length,2);assert.deepEqual(items.map(i=>i.variables['level:hits']),[1,1]);assert.deepEqual(items.map(i=>i.variables['level:hp']),[1,1]);
  assert.equal(items[0].root.generation,1);assert.equal(items[1].root.generation,3);assert.ok(items.every(i=>i.started));
  advance(r,.08);items=r.snapshot().logic.instances;assert.equal(items[0].variables['level:hp'],items[1].variables['level:hp']);assert.ok(items[0].variables['level:hp']>=12);
  const saved=r.visitSnapshot(),again=start(data,saved);assert.equal(again.runtime.snapshot().logic.instances[0].variables['level:hits'],1);assert.deepEqual(data,original);
  again.runtime.dispose();r.dispose();
});

test('function diagnostics keep same-ID world, project and program scopes and qualify program instances',()=>{
  const shared=fn('same',[{type:'return'}]),worldSame=fn('same',[{type:'return'}]);
  const localSame=fn('same',[{type:'call',scope:'project',function:'same',arguments:[]}]);
  const p=program('enemy',logic([], [rule('start',[{type:'call',function:'same',arguments:[]}])], [localSame]));
  const data=fixture([p],[
    {type:'call',function:'same',arguments:[]},
    {type:'call',scope:'project',function:'same',arguments:[]},
    spawn('enemy')
  ]);
  data.wrapper.logic.functions=[worldSame];data.wrapper.projectFunctions=[shared];
  const {runtime:r}=start(data),trace=r.snapshot().functionTrace;
  const scopes=trace.entries.map(entry=>entry.path.map(value=>value.container+':'+value.functionId));
  assert.deepEqual(scopes,[['program:same','project:same'],['program:same'],['project:same'],['world:same']]);
  const nested=trace.entries[0];assert.equal(nested.path[0].containerId,'enemy');
  const owner=r.snapshot().logic.instances[0].root.actorId;assert.ok(nested.path.every(value=>value.instanceOwner===owner));
  assert.deepEqual(nested.origin.root,{container:'program',containerId:'enemy',kind:'rule',id:'start'});
  assert.equal(new Set(trace.entries.map(entry=>entry.sequence)).size,4);
  r.dispose();
});

test('nested external slots/signals canonicalize to parent context and survive dead-owner restore',()=>{
  const child=program('child',logic([],[rule('start',[add('binding:counter'),{type:'emit',name:'binding:done'}]) ]));
  child.inputs.variables=[{id:'counter',name:'Counter',type:'number'}];child.inputs.signals=[{id:'done',name:'Done',type:'none'}];
  const parent=program('parent',logic([def('hp')],[rule('start',[spawn('child',undefined,{bindings:{...bindings(),variables:{counter:'level:hp'},signals:{done:'pong'}}})]),rule('pong',[add('level:hp',3)],{type:'signal',name:'pong'})]));
  const data=fixture([parent,child],[spawn('parent','level:parent')],[def('parent','actor',null)]),{runtime:r}=start(data);
  let list=r.snapshot().logic.instances;assert.equal(list[0].variables['level:hp'],4);assert.deepEqual(list[1].bindings.variables.counter,{instance:list[0].root,key:'level:hp'});
  const parentRef=list[0].root;r.destroy(parentRef);list=r.snapshot().logic.instances;assert.equal(list.length,1);assert.deepEqual(list[0].bindings.variables.counter.instance,parentRef);
  const again=start(data,r.visitSnapshot());assert.equal(again.runtime.snapshot().logic.instances.length,1);assert.equal(again.runtime.exists(parentRef),false);
  again.runtime.dispose();r.dispose();
});

test('inactive start is deferred, consumed once, and canceled tasks do not resume after reactivation',()=>{
  const p=program('enemy',logic([def('n')],[rule('start',[add('level:n'),{type:'wait',seconds:.05},add('level:n',100)])]));
  const data=fixture([p],[spawn('enemy','level:held',{active:false})],[def('held','actor',null)]),{runtime:r}=start(data),ref=r.snapshot().logic.variables['level:held'];
  assert.equal(r.snapshot().logic.instances[0].started,false);advance(r,.1);assert.equal(r.snapshot().logic.instances[0].variables['level:n'],0);
  r.setActive(ref,true);advance(r,.01);assert.equal(r.snapshot().logic.instances[0].variables['level:n'],1);
  r.setActive(ref,false);r.setActive(ref,true);advance(r,.1);assert.equal(r.snapshot().logic.instances[0].variables['level:n'],1);
  const again=start(data,r.visitSnapshot());assert.equal(again.runtime.snapshot().logic.instances[0].variables['level:n'],1);again.runtime.dispose();r.dispose();
});

test('deleted child keeps its weak identity while entity state disappears and malformed restore is rejected',()=>{
  const p=program('tree',logic([def('hp'),def('owned','number',7,{scope:'entity',owner:'child'})],[rule('start',[add('level:hp')]) ]));
  p.nodes.push({id:'child',prototypeId:'plain',parentIndex:0});
  const data=fixture([p],[spawn('tree')]),{runtime:r}=start(data),item=r.snapshot().logic.instances[0],child=item.nodes[1].ref;
  r.destroy(child);const saved=r.visitSnapshot();assert.deepEqual(saved.logic.instances[0].nodes[1].ref,child);assert.deepEqual(saved.logic.instances[0].variables,{'level:hp':1});
  const again=start(data,saved);assert.equal(again.runtime.exists(child),false);assert.deepEqual(again.runtime.snapshot().logic.instances[0].nodes[1].ref,child);again.runtime.dispose();
  for(const mutate of [i=>i.programId='missing',i=>i.root.generation++,i=>i.nodes[1].ref.actorId=i.root.actorId,i=>i.variables['entity:child:owned']=7,i=>i.once.push('missing'),i=>delete i.started]){
    const bad=clone(saved);mutate(bad.logic.instances[0]);assert.throws(()=>start(data,bad));
  }
  r.dispose();
});

test('private real non-player projectile contact destroys enemy and itself then creates independently initialized drop',()=>{
  const drop=program('drop',logic([def('value')],[rule('start',[add('level:value',5)])]));
  const enemy=program('enemy',logic([def('hp','number',3)],[]));enemy.nodes[0].prototypeId='enemyBody';
  const bullet=program('bullet',logic([],[rule('hit',[spawn('drop'),{type:'destroy',target:event('other')},{type:'destroy',target:event('actor')},{type:'message',text:'must not run'}],{type:'contactBegin',source:'root'})]));bullet.nodes[0].prototypeId='projectile';
  const data=fixture([drop,enemy,bullet],[spawn('enemy'),spawn('bullet',undefined,{transform:{position:[0,3,0]}})],[],[entity('enemyBody',{render:{shape:'box'},collider:collider('static')}),entity('projectile',{render:{shape:'box'},collider:collider('dynamic')})]);
  const {runtime:r,world}=start(data);advance(r,1);const list=r.snapshot().logic.instances;
  assert.equal(list.length,1);assert.equal(list[0].programId,'drop');assert.equal(list[0].variables['level:value'],5);assert.equal(world.raw.bodies.length,1);assert.notEqual(r.snapshot().status.message,'must not run');r.dispose();
});

test('behavior commit and physics finalize failure roll back the same result, registry, state and queue',()=>{
  const p=program('enemy',logic([def('hp')],[rule('start',[add('level:hp')]) ]));
  const data=fixture([p],[{type:'message',text:'ready'}],[def('held','actor',null)]);
  data.wrapper.logic.rules.push(rule('later',[spawn('enemy','level:held')],{type:'timer',seconds:.05},true));
  for(const phase of ['commit','finalize']){
    const {runtime:r,world,behavior}=start(data),before=r.snapshot();
    const target=phase==='commit'?behavior:world,key=phase==='commit'?'commitChange':'finalizeChange',original=target[key];
    target[key]=function(...args){if(phase==='commit')original.apply(this,args);throw new Error('injected '+phase);};
    assert.throws(()=>advance(r,.06),/injected/);target[key]=original;
    const after=r.snapshot();assert.deepEqual(after.registry,before.registry);assert.equal(after.logic.variables['level:held'],null);assert.deepEqual(after.logic.instances,[]);assert.equal(world.raw.bodies.length,1);r.dispose();
  }
});

test('aggregate private declarations are counted per instance before world allocation',()=>{
  const p=program('heavy',logic(Array.from({length:64},(_,i)=>def('n'+i)),[]));
  const data=fixture([p],[spawn('heavy')],[def('base')]);data.wrapper.logic.rules.push(rule('more',[spawn('heavy')],{type:'timer',seconds:.05},true));
  const {runtime:r}=start(data),before=r.snapshot();assert.throws(()=>advance(r,.06),/합산 예산/);
  assert.deepEqual(r.snapshot().registry,before.registry);assert.equal(r.snapshot().logic.instances.length,1);r.dispose();
});

test('new subscriptions ignore earlier queued events and deliberate implicit external channels are shared',()=>{
  const p=program('listener',logic([def('heard')],[rule('listen',[add('level:heard')],{type:'signal',name:'binding:ping'})]));
  p.inputs.signals=[{id:'ping',name:'Ping',type:'none'}];
  const bind={...bindings(),signals:{ping:'channel'}};
  const data=fixture([p],[{type:'emit',name:'channel'},spawn('listener',undefined,{bindings:bind}),spawn('listener',undefined,{bindings:bind}),{type:'emit',name:'channel'}]);
  const {runtime:r}=start(data);assert.deepEqual(r.snapshot().logic.instances.map(i=>i.variables['level:heard']),[1,1]);r.dispose();
  const sender=program('sender',logic([],[rule('send',[{type:'emit',name:'binding:ping'}])]));sender.inputs.signals=clone(p.inputs.signals);
  const implicit=fixture([p,sender],[spawn('listener',undefined,{bindings:bind}),spawn('sender',undefined,{bindings:bind})]);
  const shared=start(implicit);assert.equal(shared.runtime.snapshot().logic.instances[0].variables['level:heard'],1);shared.runtime.dispose();
});

test('portal cancels a queued first start without consuming it and private self-destruction stops its flow',()=>{
  const p=program('enemy',logic([def('n')],[rule('start',[add('level:n')])]));
  const data=fixture([p],[spawn('enemy'),{type:'portal',levelId:'other'}]),{runtime:r}=start(data);
  const frame=r.snapshot();assert.equal(frame.logic.instances[0].started,false);assert.deepEqual(frame.logic,frame.visit.logic);
  const again=start(data,r.visitSnapshot());assert.equal(again.runtime.snapshot().logic.instances[0].variables['level:n'],1);again.runtime.dispose();r.dispose();
  const doomed=program('doomed',logic([],[rule('self',[{type:'destroy',target:actor('root')},{type:'message',text:'must not run'}])]));
  const dead=start(fixture([doomed],[spawn('doomed')]));assert.deepEqual(dead.runtime.snapshot().logic.instances,[]);assert.notEqual(dead.runtime.snapshot().status.message,'must not run');dead.runtime.dispose();
});

test('result change and private-start event budget is reserved before world or result changes',()=>{
  const p=program('empty'),data=fixture([p],[{type:'message',text:'ready'}],[def('held','actor',null)]);
  const message=()=>({type:'message',text:'x'}),call=functionName=>({type:'call',function:functionName,arguments:[]});
  data.wrapper.logic.functions=[fn('bulk',Array.from({length:32},message)),fn('small',Array.from({length:13},message)),fn('tail',[...Array.from({length:31},message),call('small')])];
  data.wrapper.logic.rules.push(rule('budget',[...Array.from({length:30},()=>call('bulk')),call('tail'),spawn('empty','level:held')],{type:'timer',seconds:.05},true));
  const {runtime:r,world}=start(data),before=r.snapshot();assert.throws(()=>advance(r,.06),/예약/);
  assert.deepEqual(r.snapshot().registry,before.registry);assert.equal(r.snapshot().logic.variables['level:held'],null);assert.deepEqual(r.snapshot().logic.instances,[]);assert.equal(world.raw.bodies.length,1);r.dispose();
});

test('bound gate portal is reconstructed on revisit before actual controller passage',()=>{
  const gate=program('door');gate.nodes[0]={id:'root',prototypeId:'gate',portal:{levelId:'binding:exit'}};gate.inputs.portals=[{id:'exit',name:'Exit'}];
  const hero=entity('hero',{controller:{speed:4,jump:6}}),object={id:'gate',name:'Gate',type:'gate',x:0,y:0,z:0,scale:1};
  const data=fixture([gate],[{type:'spawn',nodes:[{prototypeId:'hero'}],parent:null,result:'level:hero'},spawn('door',undefined,{transform:{position:[4,0,0]},bindings:{...bindings(),portals:{exit:{levelId:'other',actorId:'arrival'}}}})],[def('hero','actor',null)],[hero,object]);
  data.source.rules.mode='race';
  data.wrapper.logic.rules.push(rule('walk',[{type:'move',target:value('level:hero'),value:[4,0,0]}],{type:'timer',seconds:.05},true));
  const {runtime:r}=start(data),again=start(data,r.visitSnapshot());advance(again.runtime,.1);
  assert.deepEqual(again.runtime.snapshot().portal,{levelId:'other',actorId:'arrival'});assert.deepEqual(again.runtime.snapshot().logic,again.runtime.snapshot().visit.logic);again.runtime.dispose();r.dispose();
});

test('unconstrained weak actor input retains a dead cross-level reference through restoration',()=>{
  const p=program('weak',logic([def('saved','actor',null)],[rule('remember',[{type:'set',variable:'level:saved',value:actor('binding:target')}])]));p.inputs.actors=[{id:'target',name:'Target'}];
  const data=fixture([p],[spawn('weak',undefined,{bindings:{...bindings(),actors:{target:value('level:target')}}})],[def('target','actor',null)]);
  const seed=start(fixture([], [{type:'message',text:'ready'}],[def('target','actor',null)])),visit=seed.runtime.visitSnapshot();seed.runtime.dispose();
  visit.logic.once=[];visit.logic.variables['level:target']={session:'old',levelId:'away',actorId:'missing',generation:9};
  const first=start(data,visit),saved=first.runtime.visitSnapshot();assert.deepEqual(saved.logic.instances[0].variables['level:saved'],visit.logic.variables['level:target']);
  const again=start(data,saved);assert.deepEqual(again.runtime.snapshot().logic.instances[0].bindings.actors.target,visit.logic.variables['level:target']);again.runtime.dispose();first.runtime.dispose();
});

test('legacy signal prefixes remain ordinary names and can be bound as external v2 channels',()=>{
  for(const name of ['local:ping','binding:ping']){
    const base=logic([def('n')],[rule('start',[{type:'emit',name}]),rule('listen',[add('level:n')],{type:'signal',name})]);base.version=6;
    const vm=VibeBehavior.create({objects:[],logic:base},()=>{});vm.tick(0);assert.equal(vm.snapshot().variables['level:n'],1);
    const p=program('listener',logic([def('n')],[rule('listen',[add('level:n')],{type:'signal',name:'binding:input'})]));p.inputs.signals=[{id:'input',name:'Input',type:'none'}];
    const data=fixture([p],[spawn('listener',undefined,{bindings:{...bindings(),signals:{input:name}}}),{type:'emit',name}]);
    const {runtime:r}=start(data);assert.equal(r.snapshot().logic.instances[0].variables['level:n'],1);const again=start(data,r.visitSnapshot());assert.equal(again.runtime.snapshot().logic.instances[0].variables['level:n'],1);again.runtime.dispose();r.dispose();
  }
});

test('v2 requires registry and behavior visit snapshots together instead of dropping ownership',()=>{
  const data=fixture([program('empty')],[spawn('empty')]),first=start(data),saved=first.runtime.visitSnapshot();
  const valid=VibeRuntimePrograms.validate(data.wrapper,[],data.context.prototypes),context={...data.context,programs:valid.programs};
  assert.throws(()=>VibeSimulation.create({...data.source,logic:valid.logic},[],[],{...context,visit:saved.lifecycle}),/함께 복원/);
  assert.throws(()=>VibeSimulation.create({...data.source,logic:valid.logic,visit:saved},[],[],context),/함께 복원/);
  const bad=clone(saved);delete bad.logic;
  assert.throws(()=>VibeSimulation.create({...data.source,logic:valid.logic,visit:bad},[],[],{...context,visit:saved.lifecycle}),/instances/);first.runtime.dispose();
});

test('v2 base state rejects missing or unknown slots and non-once rule restoration',()=>{
  const data=fixture([program('empty')],[spawn('empty')],[def('n')]);data.wrapper.logic.rules.push(rule('timer',[add('level:n')],{type:'timer',seconds:1}));
  const first=start(data),saved=first.runtime.visitSnapshot();
  for(const mutate of [v=>delete v.variables['level:n'],v=>v.variables.extra=1,v=>v.once.push('timer'),v=>v.once.push('unknown'),v=>delete v.visible,v=>v.extra=true]){
    const bad=clone(saved);mutate(bad.logic);assert.throws(()=>start(data,bad));
  }
  first.runtime.dispose();
});

test('caller program mutations do not modify the owned shared AST or later instances',()=>{
  const p=program('enemy',logic([def('n')],[rule('start',[add('level:n')])])),data=fixture([p],[spawn('enemy')]);
  data.wrapper.logic.rules.push(rule('later',[spawn('enemy')],{type:'timer',seconds:.05},true));
  const checked=VibeRuntimePrograms.validate(data.wrapper,[],data.context.prototypes),context={...clone(data.context),programs:checked.programs};
  const r=VibeSimulation.create({...data.source,logic:checked.logic},[],[],context);
  context.programs[0].logic.rules[0].actions[0].value=500;context.programs[0].nodes[0].prototypeId='missing';context.programs[0].logic.variables[0].initial=999;
  advance(r,.06);assert.deepEqual(r.snapshot().logic.instances.map(i=>i.variables['level:n']),[1,1]);r.dispose();
});

test('complete portal frame projection rejects oversized growth without allocating its generation',()=>{
  const p=program('channels');p.inputs.signals=Array.from({length:32},(_,i)=>({id:'s'+i,name:'Signal '+i,type:'none'}));
  const aliases=Object.fromEntries(p.inputs.signals.map((i,n)=>[i.id,'<'.repeat(65)+n]));
  const data=fixture([p],[{type:'message',text:'ready'}]);data.wrapper.logic.rules.push(rule('more',[spawn('channels',undefined,{bindings:{...bindings(),signals:aliases}})],{type:'timer',seconds:.05}));
  const {runtime:r,world}=start(data);let rejected=false;
  for(let i=0;i<100;i++){
    const before=r.snapshot();
    try{r.advance(.05);}catch(error){assert.match(error.message,/512 KiB/);assert.deepEqual(r.snapshot().registry,before.registry);assert.deepEqual(r.snapshot().logic.instances,before.logic.instances);rejected=true;break;}
  }
  assert.equal(rejected,true);assert.ok(r.snapshot().logic.instances.length>1);assert.equal(world.raw.bodies.length,1);r.dispose();
});

test('queued private-channel events die with their owner while independent subscribers remain alive',()=>{
  const child=program('child',logic([def('heard')],[rule('listen',[add('level:heard')],{type:'signal',name:'binding:channel'})]));child.inputs.signals=[{id:'channel',name:'Channel',type:'none'}];
  const parent=program('parent',logic([],[rule('start',[spawn('child',undefined,{bindings:{...bindings(),signals:{channel:'private'}}}),{type:'emit',name:'private'},{type:'destroy',target:actor('root')}])]));
  const {runtime:r}=start(fixture([parent,child],[spawn('parent')]));const list=r.snapshot().logic.instances;
  assert.equal(list.length,1);assert.equal(list[0].programId,'child');assert.equal(list[0].variables['level:heard'],0);r.dispose();
});

test('required-capability actor input may become dead and restore without losing its weak identity',()=>{
  const p=program('remember',logic([def('held','actor',null)],[rule('start',[{type:'set',variable:'level:held',value:actor('binding:target')}])]));p.inputs.actors=[{id:'target',name:'Target',requires:['render']}];
  const target=entity('target'),data=fixture([p],[spawn('remember',undefined,{bindings:{...bindings(),actors:{target:actor('target')}}}),{type:'destroy',target:actor('target')}],[],[target]);
  data.source.objects=[target];data.context.config.actors=[{id:'target',prototypeId:'target',active:true}];
  const first=start(data),saved=first.runtime.visitSnapshot(),ref=saved.logic.instances[0].bindings.actors.target;
  assert.equal(first.runtime.exists(ref),false);assert.deepEqual(saved.logic.instances[0].variables['level:held'],ref);
  const again=start(data,saved);assert.deepEqual(again.runtime.snapshot().logic.instances[0].bindings.actors.target,ref);again.runtime.dispose();first.runtime.dispose();
});

test('compiled impulse rechecks a body input against the concrete bound body',()=>{
  const make=(kind)=>{
    const target=entity('target',{render:{shape:'box'},collider:collider(kind)});
    const p=program('push',logic([],[rule('start',[{type:'impulse',target:actor('binding:target'),value:[2,0,0]}])]));
    p.inputs.actors=[{id:'target',name:'Target',requires:['body']}];
    const data=fixture([p],[spawn('push',undefined,{bindings:{...bindings(),actors:{target:actor('target')}}})],[],[target]);
    data.source.objects=[target];data.source.physics={gravity:0};data.context.config.actors=[{id:'target',prototypeId:'target',active:true}];
    return data;
  };
  const dynamic=start(make('dynamic'));advance(dynamic.runtime,.1);
  assert.ok(dynamic.runtime.snapshot().poses.find(p=>p.id==='target').p[0]>.1);dynamic.runtime.dispose();
  assert.throws(()=>{
    const {runtime}=start(make('static'));
    try{advance(runtime,.1);}finally{runtime.dispose();}
  },/동적 강체/);
});

test('compiled setVelocity rechecks a body input against the concrete bound body',()=>{
  const make=(kind)=>{
    const target=entity('target',{render:{shape:'box'},collider:collider(kind)});
    const p=program('drive',logic([],[rule('start',[{type:'setVelocity',target:actor('binding:target'),value:[3,0,0]}])]));
    p.inputs.actors=[{id:'target',name:'Target',requires:['body']}];
    const data=fixture([p],[spawn('drive',undefined,{bindings:{...bindings(),actors:{target:actor('target')}}})],[],[target]);
    data.source.objects=[target];data.source.physics={gravity:0};data.context.config.actors=[{id:'target',prototypeId:'target',active:true}];
    return data;
  };
  const dynamic=start(make('dynamic'));advance(dynamic.runtime,.1);
  assert.ok(dynamic.runtime.snapshot().poses.find(p=>p.id==='target').p[0]>.2);dynamic.runtime.dispose();
  assert.throws(()=>{
    const {runtime}=start(make('static'));
    try{advance(runtime,.1);}finally{runtime.dispose();}
  },/동적 강체/);
});

test('compiled setAngularVelocity rechecks a body input against the concrete bound body',()=>{
  const make=(kind)=>{
    const target=entity('target',{render:{shape:'box'},collider:collider(kind)});
    const p=program('spin',logic([],[rule('start',[{type:'setAngularVelocity',target:actor('binding:target'),value:[0,90,0]}])]));
    p.inputs.actors=[{id:'target',name:'Target',requires:['body']}];
    const data=fixture([p],[spawn('spin',undefined,{bindings:{...bindings(),actors:{target:actor('target')}}})],[],[target]);
    data.source.objects=[target];data.source.physics={gravity:0};data.context.config.actors=[{id:'target',prototypeId:'target',active:true}];
    return data;
  };
  const dynamic=start(make('dynamic'));advance(dynamic.runtime,.1);
  const q=dynamic.runtime.snapshot().poses.find(p=>p.id==='target').q;
  assert.ok(Math.abs(q[1])>.05,'compiled angular action rotated the bound body');dynamic.runtime.dispose();
  assert.throws(()=>{
    const {runtime}=start(make('static'));
    try{advance(runtime,.1);}finally{runtime.dispose();}
  },/동적 강체/);
});

test('compiled prefab update events apply force before every physics step',()=>{
  const target=entity('target',{render:{shape:'box'},collider:collider('dynamic')});
  const p=program('push',logic([], [
    rule('start',[{type:'message',text:'ready'}],{type:'start'},true),
    rule('continuous',[{type:'applyForce',target:actor('binding:target'),value:[4,0,0]}],{type:'update'})
  ]));
  p.inputs.actors=[{id:'target',name:'Target',requires:['body']}];
  const data=fixture([p],[spawn('push',undefined,{bindings:{...bindings(),actors:{target:actor('target')}}})],[],[target]);
  data.source.objects=[target];data.source.physics={gravity:0};data.context.config.actors=[{id:'target',prototypeId:'target',active:true}];
  const {runtime}=start(data);
  advance(runtime,.5);
  assert.ok(runtime.snapshot().poses.find(pose=>pose.id==='target').p[0]>.3,'runtime behavior 7 preserved the compiled behavior 14 update rule');
  runtime.dispose();
});

test('nullable input permits depth32 and an actual depth1 parent rejects depth33 before generation commit',()=>{
  const chain=program('chain');chain.nodes=Array.from({length:32},(_,i)=>({id:'n'+i,prototypeId:'plain',...(i?{parentIndex:i-1}:{})}));
  const spawner=program('spawner',logic([],[rule('later',[spawn('chain',undefined,{parent:actor('binding:parent')})],{type:'timer',seconds:.05},true)]));spawner.inputs.actors=[{id:'parent',name:'Parent'}];
  for(const parented of [false,true]){
    const anchor=entity('anchor'),data=fixture([chain,spawner],[spawn('spawner',undefined,{bindings:{...bindings(),actors:{parent:parented?actor('anchor'):null}}})],[],[anchor]);
    data.source.objects=[anchor];data.context.config.actors=[{id:'anchor',prototypeId:'anchor',active:true}];
    const {runtime:r,world}=start(data),before=r.snapshot();
    if(parented){assert.throws(()=>advance(r,.06),/깊이/);assert.deepEqual(r.snapshot().registry,before.registry);assert.equal(r.snapshot().logic.instances.length,1);assert.equal(world.raw.bodies.length,1);}
    else{advance(r,.06);assert.equal(r.snapshot().logic.instances.find(i=>i.programId==='chain').nodes.length,32);}
    r.dispose();
  }
});

test('restored instance order cannot change the creation-order rule schedule',()=>{
  const p=program('empty'),data=fixture([p],[spawn('empty'),spawn('empty')]),first=start(data),saved=first.runtime.visitSnapshot();
  assert.ok(saved.logic.instances[0].root.generation<saved.logic.instances[1].root.generation);
  saved.logic.instances.reverse();assert.throws(()=>start(data,saved),/세대 순서/);first.runtime.dispose();
});
