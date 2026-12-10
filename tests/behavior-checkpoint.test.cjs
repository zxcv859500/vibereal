'use strict';
// This compares behavior checkpoint components in independent
// VM contexts, not complete Simulation/physics/slots or native game activation.
const test=require('node:test'),assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const sourceRoot=path.resolve(__dirname,'..');
const HASH='a'.repeat(64),CAT='b'.repeat(64);
const variable=(id,type='number',initial=0,extra={})=>({id,name:id,type,scope:'level',initial,...extra});
const parameter=(id,type='number',extra={})=>({id,name:id,type,...extra});
const local=(id,type='number',initial=0)=>({id,name:id,type,initial});
const fn=(id,actions,returnType='void',parameters=[],locals=[])=>({id,name:id,actions,returnType,parameters,locals});
const rule=(id,actions,event={type:'start'},once=false)=>({id,name:id,actions,event,conditions:[],once});
const logic=(variables=[],rules=[],functions=[],signals=[])=>({version:7,variables,rules,functions,signals});
const actor=actor=>({kind:'actor',actor}),ref=variable=>({kind:'variable',variable}),param=parameter=>({kind:'parameter',parameter});
const event=field=>({kind:'event',field}),op=(op,...args)=>({kind:'operation',op,args});
const set=(variable,value)=>({type:'set',variable,value}),add=(variable,value=1)=>({type:'add',variable,value});
const wait=seconds=>({type:'wait',seconds}),message=text=>({type:'message',text});
const call=(id,args={},result,scope)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{}),...(scope?{scope}:{})});
const ret=value=>({type:'return',...(value===undefined?{}:{value})});
const task=(name,target,id,args={},scope)=>({type:'startTask',name,target,function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(scope?{scope}:{})});
const ui=(screenId,actions)=>({screenId,nodeId:'same',actions});
const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
const program=(id,body)=>({id,nodes:[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0}],inputs:inputs(),logic:body});
const spawn=(id,result)=>({type:'spawnProgram',programId:id,bindings:bindings(),...(result?{result}:{})});
const spec=(body,extra={})=>({logic:body,shared:[],programs:[],ui:[],...extra});

// The adapter uses real actor plans and the real transactional behavior bridge.
// It intentionally has no physics. All objects/tokens are allocated inside each
// realm; the only cross-realm runtime transfer is the durable string envelope.
const harness=String.raw`
const HASH='a'.repeat(64),CAT='b'.repeat(64),LEVEL='room';
const clone=value=>JSON.parse(JSON.stringify(value));
function setup(input,saved){
  const plain={id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}};
  const objects=['a','b','sensor'].map(id=>({...clone(plain),id,name:id}));
  const sensor=objects.find(o=>o.id==='sensor');
  sensor.components={...sensor.components,trigger:{shape:'box',size:[3,3,3],offset:[0,1,0]},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]}};
  const prototypes=[{id:'plain',object:plain},{id:'sensor',object:clone(sensor)}];
  if(input.logic.version>=13){
    const collider={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]};
    objects.find(o=>o.id==='a').components.collider=clone(collider);
    prototypes.find(p=>p.id==='plain').object.components.collider=clone(collider);
  }
  const scene={version:input.logic.version>=13?12:10,name:'F1 component',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects};
  const checked=input.logic.version>=13
    ?{logic:VibeComponents.logic(input.logic,objects,input.shared,{projectVersion:13}),projectFunctions:input.shared,programs:[]}
    :VibeRuntimePrograms.validate({version:2,logic:input.logic,projectFunctions:input.shared,programs:input.programs},objects,prototypes);
  scene.logic=checked.logic;
  function declarations(source){
    const names=new Set();
    function walk(v){if(!v||typeof v!=='object')return;if(v.type==='emit')names.add(v.name);if(v.type==='spawnProgram')for(const n of Object.values(v.bindings.signals))names.add(n);if(v.event?.type==='signal')names.add(v.event.name);for(const x of Object.values(v))if(x&&typeof x==='object')walk(x);}
    walk(source);
    return {variables:source.variables.map(({id,type,scope,owner,options})=>({id,type,scope,...(owner?{owner}:{}),...(options?{options}: {})})),signals:source.signals.map(({name,type})=>({name,type})),implicitSignals:[...names]};
  }
  const seeds=objects.map(o=>({id:o.id,prototypeId:o.id==='sensor'?'sensor':'plain',active:true}));
  const basisInput={contentHash:HASH,levels:[{levelId:LEVEL,catalogHash:CAT,prototypes:prototypes.map(p=>({id:p.id,controller:false})),seeds,programs:checked.programs.map(({id,nodes})=>({id,nodes:nodes.map(({id,prototypeId,parentIndex})=>({id,prototypeId,...(parentIndex===undefined?{}:{parentIndex})}))}))}]};
  const declarationInput={version:1,contentHash:HASH,levels:[{levelId:LEVEL,catalogHash:CAT,world:declarations(checked.logic),programs:checked.programs.map(p=>({id:p.id,...declarations(p.logic),inputs:{variables:p.inputs.variables.map(({id,type,options})=>({id,type,...(options?{options}:{})})),signals:p.inputs.signals.map(({id,type})=>({id,type}))}}))}]};
  const api=VibeCheckpointIdentity,basis=api.createBasis(basisInput),declarationToken=api.createBindingBasis(basis,declarationInput);
  const identity=saved?api.prepare(basis,saved.projection,'target'):null;
  const config={session:saved?'target':'source',levelId:LEVEL,catalog:basisInput.levels[0].prototypes,actors:seeds};
  const registry=saved?VibeActors.restore(config,identity.projection.levels[0].registry):VibeActors.create(config);
  const positions=new Map(objects.map(o=>[o.id,{position:[o.x,o.y,o.z],rotation:[0,0,0]}]));
  if(saved)for(const [id,pose] of saved.positions)positions.set(id,pose);
  let behavior,history=saved?clone(saved.projection.levels[0].generations):[];
  const trace=[],observed={reads:0,performs:0};
  function object(id,r=registry){const record=r.resolve(r.reference(id));return record?{...clone(prototypes.find(p=>p.id===record.prototypeId).object),id,name:id,...(record.parentId?{parentId:record.parentId}:{})}:undefined;}
  function access(r){return {reference:id=>r.reference(id),resolve:ref=>r.resolve(ref),exists:ref=>r.exists(ref),isActive:ref=>r.isActive(ref),snapshot:()=>r.snapshot(),object:id=>object(id,r)};}
  function transact(plan,intent,nodes){
    const change=registry.inspectPlan(plan),candidate=VibeActors.restore(config,change.snapshot);
    const prepared=behavior.prepareChange(change,access(candidate),intent),origin=behavior.planSpawnOrigin(prepared);
    const result=registry.commit(plan),receipt=behavior.commitChange(prepared);
    if(env.pendingHook)env.pendingHook();
    behavior.finalizeChange(receipt);
    if(result.added.length){
      history.push(origin?{generation:result.rootRef.generation,...origin}:{generation:result.rootRef.generation,kind:'raw',nodes:nodes.map(({prototypeId,parentIndex})=>({prototypeId,...(parentIndex===undefined?{}:{parentIndex})}))});
      for(const r of result.added)positions.set(r.actorId,{position:[0,0,0],rotation:[0,0,0]});
    }
    for(const r of result.removed)positions.delete(r.actorId);
    return result;
  }
  const lifecycle={...access(registry),transactional:true,
    spawn:(request,intent)=>transact(registry.planSpawn(request),intent,request.nodes),
    destroy:ref=>transact(registry.planDestroy(ref)),
    setActive:(ref,enabled)=>transact(registry.planSetActive(ref,enabled))};
  const perform=action=>{observed.performs++;if(env.performHook)env.performHook(action);trace.push(action);if(action.type==='move'||action.type==='rotate'){const pose=positions.get(action.target)||{position:[0,0,0],rotation:[0,0,0]};pose[action.type==='move'?'position':'rotation']=action.value.slice();positions.set(action.target,pose);}};
  const readProperty=(name,id)=>{observed.reads++;if(env.readHook)env.readHook(name,id);if(name==='actor.name')return object(id)?.name;if(name.startsWith('transform.local.')){const keys=name.split('.');return positions.get(id)[keys[2]][{x:0,y:1,z:2}[keys[3]]];}throw Error('fixture property '+name);};
  const transforms={read:(type,id)=>positions.get(id)[type==='move'?'position':'rotation'].slice(),validate:()=>{}};
  const uiEntries=input.ui.map(entry=>{
    const source={...checked.logic,version:7,rules:[{id:'UI',name:'UI',event:{type:'start'},conditions:[],once:false,actions:entry.actions}]};
    const body=VibeComponents.runtimeLogic(source,objects,checked.projectFunctions,prototypes,{programs:new Map(checked.programs.map(p=>[p.id,p]))}).logic.rules[0].actions;
    return {...entry,actions:body};
  });
  const options={scene,perform,projectFunctions:checked.projectFunctions,readProperty,transforms,lifecycle,programs:checked.programs,uiActions:{levelId:LEVEL,entries:uiEntries},identity,declarations:declarationToken,contentHash:HASH,catalogHash:CAT};
  const env={registry,lifecycle,trace,observed,positions,options,input,checked,history,behavior:null,
    tick:(dt,sensors)=>{behavior.prePhysicsTick();return behavior.tick(dt,sensors);},
    dispatch:screen=>{const entry=uiEntries.find(e=>e.screenId===screen);behavior.dispatch(entry.actions,{levelId:LEVEL,screenId:entry.screenId,nodeId:entry.nodeId});},
    save:budget=>JSON.stringify({checkpoint:behavior.captureCheckpoint({contentHash:HASH,catalogHash:CAT,...(budget?{budget}:{})}),projection:{version:2,sourceSession:config.session,contentHash:HASH,levels:[{levelId:LEVEL,catalogHash:CAT,registry:registry.snapshot(),generations:history}]},positions:[...positions]}),
    checkpoint:budget=>behavior.captureCheckpoint({contentHash:HASH,catalogHash:CAT,...(budget?{budget}:{})}),
    prepare:(checkpoint,extra={})=>VibeBehavior.prepareCheckpoint({...options,checkpoint,...extra}),
    value:key=>behavior.state.variables[key],
    snapshot:()=>behavior.snapshot(),
    origins:()=>behavior.executionOrigins()
  };
  behavior=saved?VibeBehavior.prepareCheckpoint({...options,checkpoint:saved.checkpoint}):VibeBehavior.create(scene,perform,checked.projectFunctions,readProperty,transforms,lifecycle,checked.programs);
  if(!saved)behavior.bindUIActions(LEVEL,uiEntries);
  env.behavior=behavior;globalThis.env=env;
  return env;
}
function plainView(){
  const state=env.snapshot();
  function ref(value){if(value===null)return null;return {...value,session:['source','target'].includes(value.session)?'same':value.session};}
  function variables(values,defs){for(const d of defs)if(d.type==='actor'){const key=VibeComponents.ref(d);if(Object.hasOwn(values,key))values[key]=ref(values[key]);}}
  variables(state.variables,env.checked.logic.variables);
  for(const item of state.instances||[]){
    const program=env.checked.programs.find(p=>p.id===item.programId);item.root=ref(item.root);for(const n of item.nodes)n.ref=ref(n.ref);variables(item.variables,program.logic.variables);
    for(const k of Object.keys(item.bindings.actors))item.bindings.actors[k]=ref(item.bindings.actors[k]);
    for(const kind of ['variables','signals'])for(const address of Object.values(item.bindings[kind]))address.instance=ref(address.instance);
  }
  return JSON.stringify({state,trace:env.trace});
}
`;

function realm(input,saved){
  const context=vm.createContext({console,TextEncoder});
  vm.runInContext('globalThis.window=globalThis;',context);
  for(const name of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','runtime/actors','runtime/checkpoint_identity','runtime/checkpoint_codec','runtime/behavior']){
    const file=path.join(sourceRoot,'web/'+name+'.js');
    vm.runInContext(fs.readFileSync(file,'utf8'),context,{filename:file});
  }
  vm.runInContext(harness,context);
  vm.runInContext(`setup(JSON.parse(${JSON.stringify(JSON.stringify(input))}),${saved?'JSON.parse('+JSON.stringify(saved)+')':'null'});`,context);
  return {run:code=>vm.runInContext(code,context),json:code=>JSON.parse(vm.runInContext('JSON.stringify('+code+')',context))};
}
function fork(input,prefix){
  const control=realm(input),source=realm(input);control.run(prefix);source.run(prefix);
  const before=source.run('plainView()'),saved=source.run('env.save()');
  assert.equal(source.run('plainView()'),before,'capture mutates source execution');
  assert.equal(source.run('env.save()'),saved,'unchanged capture is nondeterministic');
  const fresh=realm(input,saved);
  assert.deepEqual(fresh.json('env.observed'),{reads:0,performs:0},'hydration executes source or replays effects');
  control.run('env.trace.length=0');source.run('env.trace.length=0');
  return {control,source,fresh,saved};
}
function sameStep(p,code){p.control.run(code);p.fresh.run(code);assert.deepEqual(JSON.parse(p.fresh.run('plainView()')),JSON.parse(p.control.run('plainView()')));}

test('fresh VM preserves nested caller-local aliases, chosen branches and independent returns without replaying starts',()=>{
  const inner=fn('inner',[set('local:saved',param('n')),wait(.1),ret(op('add',ref('local:saved'),2))],'number',[parameter('n')],[local('saved')]);
  const outer=fn('outer',[{type:'if',condition:ref('level:flag'),then:[call('inner',{n:param('n')},'local:answer','project')],else:[set('local:answer',100)]},ret(op('multiply',ref('local:answer'),2))],'number',[parameter('n')],[local('answer')]);
  const s=spec(logic([variable('a'),variable('b'),variable('starts'),variable('flag','boolean',true)],[
    rule('a',[add('level:starts'),call('outer',{n:3},'level:a')],undefined,true),
    rule('b',[call('outer',{n:7},'level:b')]),rule('change',[set('level:flag',false)],{type:'timer',seconds:.05},true)
  ],[outer]),{shared:[inner]});
  const p=fork(s,'env.tick(0);env.tick(.05)');
  sameStep(p,'env.tick(.05)');assert.equal(p.fresh.run('env.value("level:a")'),10);assert.equal(p.fresh.run('env.value("level:b")'),18);
  sameStep(p,'env.tick(.5)');assert.equal(p.fresh.run('env.value("level:starts")'),1);
});

test('a suspended behavior 13 angular action restores in a fresh VM',()=>{
  const world=logic([variable('resumed')],[rule('start',[
    {type:'setAngularVelocity',target:actor('a'),value:[0,90,0]},wait(.1),add('level:resumed')
  ])]);world.version=13;world.stateMachines=[];
  const p=fork(spec(world),'env.tick(0)');
  assert.deepEqual(p.source.json('VibeCheckpointCodec.decode(env.checkpoint()).frames.map(frame=>frame.actionVersion)'),[13]);
  sameStep(p,'env.tick(.1)');
  assert.equal(p.fresh.run('env.value("level:resumed")'),1);
});

test('a suspended behavior 14 update force restores in a fresh VM',()=>{
  const world=logic([variable('resumed')],[rule('continuous',[
    {type:'applyForce',target:actor('a'),value:[4,0,0]},wait(.1),add('level:resumed')
  ],{type:'update'})]);world.version=14;world.stateMachines=[];
  const p=fork(spec(world),'env.tick(0)');
  assert.deepEqual(p.source.json('VibeCheckpointCodec.decode(env.checkpoint()).frames.map(frame=>frame.actionVersion)'),[14]);
  sameStep(p,'env.tick(.1)');
  assert.equal(p.fresh.run('env.value("level:resumed")'),1);
});

test('a suspended behavior 15 respawn action restores in a fresh VM',()=>{
  const world=logic([variable('resumed')],[rule('start',[
    wait(.1),{type:'respawn',target:actor('a')},add('level:resumed')
  ])]);world.version=15;world.stateMachines=[];
  const p=fork(spec(world),'env.tick(0)');
  assert.deepEqual(p.source.json('VibeCheckpointCodec.decode(env.checkpoint()).frames.map(frame=>frame.actionVersion)'),[15]);
  sameStep(p,'env.tick(.1)');
  assert.deepEqual(p.fresh.json('env.trace.filter(action=>action.type==="respawn")'),[{type:'respawn',target:'a'}]);
  assert.equal(p.fresh.run('env.value("level:resumed")'),1);
});

test('zero wait advances only on the next explicit tick while tied timers and resumes retain FIFO',()=>{
  const s=spec(logic([variable('n')],[
    rule('a',[wait(0),add('level:n'),wait(.1),message('A'),{type:'emit',name:'afterA'}]),
    rule('b',[wait(.1),message('B')]),rule('clock',[message('T')],{type:'timer',seconds:.1}),
    rule('after',[message('S')],{type:'signal',name:'afterA'})
  ]));
  const p=fork(s,'env.tick(0)');assert.equal(p.fresh.run('env.value("level:n")'),0);
  sameStep(p,'env.tick(0)');assert.equal(p.fresh.run('env.value("level:n")'),1);
  sameStep(p,'env.tick(.07)');sameStep(p,'env.tick(.03)');
  assert.deepEqual(p.fresh.json('env.trace.map(a=>a.text)'),['T','A','B','S']);
});

test('deferred UI tasks preserve cancelled queue reachability and distinct screen roots without early world start',()=>{
  const work=fn('work',[message(param('label')),wait(0),message('done')],'void',[parameter('label','string')]);
  const s=spec(logic([variable('starts')],[rule('start',[add('level:starts')],undefined,true)],[work]),{ui:[
    ui('left',[task('job',actor('a'),'work',{label:'cancelled'})]),ui('right',[task('job',actor('b'),'work',{label:'live'})])
  ]});
  const p=fork(s,'env.dispatch("left");env.dispatch("right");env.lifecycle.setActive(env.registry.reference("a"),false)');
  assert.equal(p.fresh.run('env.value("level:starts")'),0);
  assert.deepEqual(p.fresh.json('env.origins().flows.map(f=>f.root.containerId)'),['right']);
  sameStep(p,'env.tick(0)');assert.deepEqual(p.fresh.json('env.trace.map(a=>a.text)'),['live']);
  sameStep(p,'env.tick(0)');assert.deepEqual(p.fresh.json('env.trace.map(a=>a.text)'),['live','done']);
  sameStep(p,'env.lifecycle.setActive(env.registry.reference("a"),true);env.tick(0)');
  assert.equal(p.fresh.run('env.value("level:starts")'),1);

  // A program-owned task is queued by a real signal during UI dispatch, whose
  // drain defers resumes. An external lifetime transaction then removes or
  // deactivates that program, leaving its cancelled resume/context reachable.
  // cancel() deliberately clears frame/call stacks; no dead local is invented.
  for(const action of ['destroy','deactivate']){
    const worker=program('worker',logic([variable('private'),variable('owned','number',7,{scope:'entity',owner:'root'})],[
      rule('signal',[task('job',actor('root'),'job')],{type:'signal',name:'binding:go'})
    ],[fn('job',[message('program-live'),wait(0),message('program-done')],'void',[],[local('captured','number',17)])]));
    worker.inputs.signals=[{id:'go',name:'Go',type:'none'}];
    const create=spawn('worker');create.bindings.signals.go='go';
    const s=spec(logic([],[rule('go',[message('world-go')],{type:'signal',name:'go'})]),{programs:[worker],ui:[ui('build',[create,create]),ui('go',[{type:'emit',name:'go'}])]});
    const change=action==='destroy'?'env.lifecycle.destroy(env.registry.reference("rt_1_0"))':'env.lifecycle.setActive(env.registry.reference("rt_1_0"),false)';
    const q=fork(s,'env.dispatch("build");env.dispatch("go");'+change);
    assert.deepEqual(q.source.json('(function(){const d=VibeCheckpointCodec.decode(env.checkpoint());const f=d.flows.filter(f=>f.cancelled&&f.context?.actorId==="rt_1_0");return {count:f.length,stack:f[0]?.stack.length,calls:f[0]?.calls.length,queued:d.events.some(e=>e.resume===f[0]?.id&&d.queue.includes(e.id)),instances:d.instances.map(i=>i.root.actorId)};})()'),{
      count:1,stack:0,calls:0,queued:true,instances:action==='destroy'?['rt_2_0']:['rt_1_0','rt_2_0']
    },action+' fixture must actually retain a cancelled program queue reference');
    sameStep(q,'env.tick(0)');assert.deepEqual(q.fresh.json('env.trace.map(a=>a.text)'),['program-live'],action);
    sameStep(q,'env.tick(0)');assert.deepEqual(q.fresh.json('env.trace.map(a=>a.text)'),['program-live','program-done'],action);
    if(action==='deactivate'){
      sameStep(q,'env.lifecycle.setActive(env.registry.reference("rt_1_0"),true);env.tick(0);env.tick(0)');
      assert.deepEqual(q.fresh.json('env.trace.map(a=>a.text)'),['program-live','program-done']);
      assert.equal(q.fresh.run('env.snapshot().instances[0].variables["entity:root:owned"]'),7);
    }
  }
});

test('program creation order, bornAfter horizon and shared captured dead actor parameter continue in fresh VM',()=>{
  const shared=fn('remember',[wait(.1),ret({kind:'property',property:'actor.exists',target:param('who')})],'boolean',[parameter('who','actor')]);
  const worker=program('worker',logic([variable('answer','boolean',true),variable('heard')],[
    rule('start',[call('remember',{who:actor('child')},'level:answer','project')],undefined,true),
    rule('ping',[add('level:heard')],{type:'signal',name:'ping'})
  ]));
  worker.inputs.signals=[{id:'input',name:'Input',type:'none'}];
  worker.logic.rules[1].event.name='binding:input';
  const create=spawn('worker');create.bindings.signals.input='channel';
  const s=spec(logic([],[rule('channel',[message('world-channel')],{type:'signal',name:'channel'})]),{shared:[shared],programs:[worker],ui:[ui('build',[create,create]),ui('ping',[{type:'emit',name:'channel'}]),ui('horizon',[{type:'emit',name:'channel'},create,{type:'emit',name:'channel'}])]});
  const p=fork(s,'for(let i=0;i<6;i++)env.dispatch("ping");env.dispatch("build");env.tick(0);env.lifecycle.destroy(env.registry.reference("rt_1_1"));env.tick(.04)');
  sameStep(p,'env.dispatch("ping")');assert.deepEqual(p.fresh.json('env.snapshot().instances.map(i=>i.variables["level:heard"])'),[1,1]);
  sameStep(p,'env.tick(.06)');assert.deepEqual(p.fresh.json('env.snapshot().instances.map(i=>i.variables["level:answer"])'),[false,true]);
  sameStep(p,'env.dispatch("horizon");env.tick(0)');
  assert.deepEqual(p.fresh.json('env.snapshot().instances.map(i=>i.variables["level:heard"])'),[3,3,1]);
  assert.deepEqual(p.fresh.json('env.snapshot().instances.map(i=>i.root.generation)'),[1,2,3]);
});

test('mid-tween easing and channel cancellation preserve endpoints and suppress cancelled continuation',()=>{
  const tween={type:'tweenMove',target:actor('a'),value:[8,0,0],seconds:1,easing:'easeIn'};
  const s=spec(logic([variable('done')],[rule('start',[tween,add('level:done')])]),{ui:[ui('replace',[{type:'move',target:actor('a'),value:[3,0,0]}])]});
  const p=fork(s,'env.tick(0);env.tick(.25)');
  sameStep(p,'env.tick(.25)');assert.equal(p.fresh.run('env.positions.get("a").position[0]'),2);
  sameStep(p,'env.dispatch("replace");env.tick(.75)');assert.equal(p.fresh.run('env.value("level:done")'),0);assert.equal(p.fresh.run('env.positions.get("a").position[0]'),3);
  const q=fork(s,'env.tick(0);env.tick(.25)');sameStep(q,'env.tick(.75)');assert.equal(q.fresh.run('env.value("level:done")'),1);assert.equal(q.fresh.run('env.positions.get("a").position[0]'),8);
});

test('typed sensor pair memory remaps without duplicate edges and captured event values survive waiting',()=>{
  const s=spec(logic([variable('n'),variable('seen'),variable('live')],[
    rule('start',[set('level:n',2),set('level:n',9)]),
    rule('changed',[wait(.1),set('level:seen',op('subtract',event('new'),event('old'))),set('level:live',ref('level:n'))],{type:'change',variable:'level:n'}),
    ...['enter','exit','contactBegin','contactEnd'].map(type=>rule(type,[message(type)],{type,source:'sensor'}))
  ]));
  const sensed='({triggerPairs:[{source:env.registry.reference("sensor"),other:env.registry.reference("a")}],contactPairs:[{source:env.registry.reference("sensor"),other:env.registry.reference("a")}],controller:env.registry.reference("a")})';
  const p=fork(s,'env.tick(0,'+sensed+')');sameStep(p,'env.tick(.05,'+sensed+')');assert.deepEqual(p.fresh.json('env.trace'),[]);
  sameStep(p,'env.tick(.05,{triggerPairs:[],contactPairs:[]})');assert.deepEqual(p.fresh.json('env.trace.map(a=>a.text)'),['exit','contactEnd']);
  assert.equal(p.fresh.run('env.value("level:seen")'),7);assert.equal(p.fresh.run('env.value("level:live")'),9);
});

test('durable bytes preserve computed negative zero and lone UTF16 in persistent and suspended local values',()=>{
  const strange='\ud800x\udfff😀',negative=op('multiply',0,-1);
  const copy=fn('copy',[set('local:saved',param('text')),wait(0),ret(ref('local:saved'))],'string',[parameter('text','string')],[local('saved','string','')]);
  const s=spec(logic([variable('n','number',1),variable('text','string',''),variable('result','string','')],[
    rule('start',[set('level:n',negative),set('level:text',strange),call('copy',{text:ref('level:text')},'level:result')])
  ],[copy]));
  const p=fork(s,'env.tick(0)');assert.ok(p.source.run('Object.is(env.value("level:n"),-0)'));assert.ok(p.fresh.run('Object.is(env.value("level:n"),-0)'));
  sameStep(p,'env.tick(0)');assert.equal(p.fresh.run('env.value("level:result")'),strange);
  assert.deepEqual(p.fresh.json('Array.from({length:env.value("level:result").length},(_,i)=>env.value("level:result").charCodeAt(i))'),Array.from({length:strange.length},(_,i)=>strange.charCodeAt(i)));
  assert.match(JSON.parse(p.saved).checkpoint,/^[\x00-\x7f]*$/);
});

test('capture busy and budget failures leave ongoing work intact and no preparation failure consumes shared budget',()=>{
  const s=spec(logic([variable('n')],[rule('start',[message('start'),wait(.1),add('level:n')])]),{ui:[ui('show',[message('show')])]});
  const p=fork(s,'env.tick(0)');
  for(const r of [p.control,p.fresh])r.run('env.trace.length=0;env.performHook=()=>{try{env.checkpoint();throw Error("capture unexpectedly succeeded");}catch(e){if(e.message==="capture unexpectedly succeeded")throw e;}};env.dispatch("show");env.performHook=null;');
  sameStep(p,'env.tick(0,()=>{try{env.checkpoint();throw Error("capture unexpectedly succeeded");}catch(e){if(e.message==="capture unexpectedly succeeded")throw e;}return {};})');
  sameStep(p,'env.pendingHook=()=>{try{env.checkpoint();throw Error("capture unexpectedly succeeded");}catch(e){if(e.message==="capture unexpectedly succeeded")throw e;}};env.lifecycle.setActive(env.registry.reference("b"),false);env.pendingHook=null;');
  sameStep(p,'env.tick(.1)');assert.equal(p.fresh.run('env.value("level:n")'),1);
  const r=p.source;
  const before=r.run('env.checkpoint()');
  r.run('globalThis.small=VibeCheckpointCodec.createBudget({maxBytes:1});');
  assert.throws(()=>r.run('env.checkpoint(small)'));assert.equal(r.run('VibeCheckpointCodec.getBudget(small).usedBytes'),0);assert.equal(r.run('env.checkpoint()'),before);
  const target=realm(s,p.saved),checkpoint=JSON.parse(p.saved).checkpoint;
  target.run('globalThis.sharedBudget=VibeCheckpointCodec.createBudget({maxBytes:16777216});VibeCheckpointCodec.encode("prior component",{budget:sharedBudget});globalThis.priorBytes=VibeCheckpointCodec.getBudget(sharedBudget).usedBytes;globalThis.originalCheckpoint='+JSON.stringify(checkpoint)+';globalThis.invalid=VibeCheckpointCodec.decode(originalCheckpoint);invalid.previous.contactPairs=[{source:null,other:null}];globalThis.broken=VibeCheckpointCodec.encode(invalid);');
  const targetBefore=target.run('env.checkpoint()');
  assert.throws(()=>target.run('env.prepare(broken,{budget:sharedBudget})'));
  assert.ok(target.run('priorBytes')>0);
  assert.equal(target.run('VibeCheckpointCodec.getBudget(sharedBudget).usedBytes'),target.run('priorBytes'));
  assert.equal(target.run('env.checkpoint()'),targetBefore);
  target.run('globalThis.validAfterFailure=env.prepare(originalCheckpoint,{budget:sharedBudget});');
  assert.equal(target.run('VibeCheckpointCodec.getBudget(sharedBudget).usedBytes'),target.run('priorBytes')+Buffer.byteLength(checkpoint));

  // Direct lifetime calls do not reset spent. A raw spawn with no new start
  // event costs zero; activating an unstarted program reserves one event.
  // Preserve both accepted/rejected boundaries without a resetting tick/dispatch.
  for(const spent of [2047,2048]){
    const burn=fn('burn',Array.from({length:32},()=>message('burn')));
    const extra=fn('extra',Array.from({length:32},()=>message('burn')),'void',[],[local('cost')]);
    const blank=program('blank',logic()),create={...spawn('blank'),active:false};
    const calls=Array.from({length:31},(_,i)=>call(spent===2048&&i===30?'extra':'burn'));
    const s=spec(logic([],[],[burn,extra]),{programs:[blank],ui:[ui('build',[create]),ui('spend',[{type:'if',condition:true,then:calls,else:[]},...Array.from({length:15},()=>message('tail'))])]});
    const q=fork(s,'env.dispatch("build");env.tick(0);env.dispatch("spend")');
    for(const branch of [q.control,q.fresh])assert.equal(branch.run('VibeCheckpointCodec.decode(env.checkpoint()).clocks.spent'),spent,'fixture must reach exact spent boundary');
    sameStep(q,'env.lifecycle.spawn({nodes:[{prototypeId:"plain"}],parent:null})');
    const activate='env.lifecycle.setActive(env.registry.reference("rt_1_0"),true)';
    if(spent===2047){
      sameStep(q,activate);
      assert.equal(q.fresh.run('VibeCheckpointCodec.decode(env.checkpoint()).clocks.spent'),2048);
      assert.ok(q.fresh.run('env.registry.isActive(env.registry.reference("rt_1_0"))'));
    }else{
      const before=q.fresh.run('env.checkpoint()');
      assert.throws(()=>q.control.run(activate),/2,048/);assert.throws(()=>q.fresh.run(activate),/2,048/);
      assert.equal(q.fresh.run('env.checkpoint()'),before);
      assert.equal(q.fresh.run('env.registry.isActive(env.registry.reference("rt_1_0"))'),false);
      assert.deepEqual(JSON.parse(q.fresh.run('plainView()')),JSON.parse(q.control.run('plainView()')));
    }
  }
});

test('codec rejects hostile data without accessors or partial reservations and owns successful decoded values',()=>{
  const r=realm(spec(logic()));
  r.run('globalThis.b=VibeCheckpointCodec.createBudget({maxBytes:1024});globalThis.gets=0;globalThis.hostile={};Object.defineProperty(hostile,"x",{enumerable:true,get(){gets++;return 1;}});');
  assert.throws(()=>r.run('VibeCheckpointCodec.encode(hostile,{budget:b})'));assert.equal(r.run('gets'),0);assert.equal(r.run('VibeCheckpointCodec.getBudget(b).usedBytes'),0);
  for(const setup of ['globalThis.bad=[1];bad.length=2','globalThis.bad={};bad.self=bad','globalThis.bad=Object.create({})','globalThis.bad={x:NaN}','globalThis.bad={x:Infinity}','globalThis.bad={};bad[Symbol("x")]=1']){
    r.run(setup);assert.throws(()=>r.run('VibeCheckpointCodec.encode(bad,{budget:b})'));assert.equal(r.run('VibeCheckpointCodec.getBudget(b).usedBytes'),0);
  }
  r.run('globalThis.good={text:"\\ud800",zero:-0,nested:[{n:1}]};globalThis.encoded=VibeCheckpointCodec.encode(good);globalThis.decoded=VibeCheckpointCodec.decode(encoded);good.nested[0].n=2;');
  assert.equal(r.run('decoded.nested[0].n'),1);assert.ok(r.run('Object.is(decoded.zero,-0)'));assert.equal(r.run('decoded.text.charCodeAt(0)'),0xd800);

  for(const wire of ['["unknown",1]','["n",1,2]','["n",-0]','["n",1e309]','["s","00FF"]','["s","é"]',
    '["o",[[["s","0061"],["n",1]],[["s","0061"],["n",2]]]]','["a",[', '["\\u0073","0061"]']){
    r.run('globalThis.badWire='+JSON.stringify(wire));
    assert.throws(()=>r.run('VibeCheckpointCodec.decode(badWire,{budget:b})'));
    assert.equal(r.run('VibeCheckpointCodec.getBudget(b).usedBytes'),0);
  }
  r.run(`globalThis.deep='["0"]';for(let i=0;i<64;i++)deep='["a",['+deep+']]';VibeCheckpointCodec.decode(deep);globalThis.tooDeep='["a",['+deep+']]';`);
  assert.throws(()=>r.run('VibeCheckpointCodec.decode(tooDeep,{budget:b})'));
  assert.equal(r.run('VibeCheckpointCodec.getBudget(b).usedBytes'),0);

  // Whitespace is accepted but charged exactly; this reaches byte limits using
  // a tiny decoded value rather than a huge retained graph or assertion dump.
  r.run(`globalThis.max=4*1024*1024;globalThis.padded='["0"]'+' '.repeat(max-5);globalThis.aggregate=VibeCheckpointCodec.createBudget({maxBytes:16*1024*1024,usedBytes:12*1024*1024});`);
  assert.equal(r.run('VibeCheckpointCodec.decode(padded,{budget:aggregate})'),null);
  assert.equal(r.run('VibeCheckpointCodec.getBudget(aggregate).usedBytes'),16*1024*1024);
  assert.throws(()=>r.run('VibeCheckpointCodec.decode(padded+" ")'));
  assert.throws(()=>r.run(`VibeCheckpointCodec.decode('["0"]',{budget:aggregate})`));
  assert.equal(r.run('VibeCheckpointCodec.getBudget(aggregate).usedBytes'),16*1024*1024);
  assert.throws(()=>r.run('VibeCheckpointCodec.createBudget({maxBytes:16*1024*1024+1})'));

  r.run('globalThis.transactions=VibeCheckpointCodec.createBudget({usedBytes:17});globalThis.thenReads=0;');
  assert.throws(()=>r.run('VibeCheckpointCodec.transaction(transactions,()=>{VibeCheckpointCodec.encode(null,{budget:transactions});return Object.defineProperty({},"then",{get(){thenReads++;return ()=>{};}});})'));
  assert.equal(r.run('thenReads'),0);assert.equal(r.run('VibeCheckpointCodec.getBudget(transactions).usedBytes'),17);
  r.run('VibeCheckpointCodec.transaction(transactions,()=>{VibeCheckpointCodec.encode(null,{budget:transactions});globalThis.outerBytes=VibeCheckpointCodec.getBudget(transactions).usedBytes;try{VibeCheckpointCodec.transaction(transactions,()=>{VibeCheckpointCodec.encode(true,{budget:transactions});throw Error("rollback inner");});}catch(e){}if(VibeCheckpointCodec.getBudget(transactions).usedBytes!==outerBytes)throw Error("inner rollback changed outer reservation");});');
  assert.equal(r.run('VibeCheckpointCodec.getBudget(transactions).usedBytes'),22);
});

test('bad source locations and frame links reject before publication while a valid continuation still returns once',()=>{
  const work=fn('work',[set('local:n',4),wait(.1),ret(ref('local:n'))],'number',[],[local('n')]);
  const s=spec(logic([variable('answer')],[rule('start',[call('work',{},'level:answer')])],[work]));
  const p=fork(s,'env.tick(0)'),checkpoint=JSON.parse(p.saved).checkpoint;
  assert.deepEqual(p.fresh.json('Object.getOwnPropertyDescriptor(env.options.identity,"sourceSession")'),{value:'source',enumerable:false,writable:false,configurable:false});
  assert.ok(p.fresh.run('Object.isFrozen(env.options.identity)'));
  assert.deepEqual(p.fresh.json('Object.keys(env.options.identity).sort()'),['classifyReference','lookupGeneration','projection','remapReference']);
  p.fresh.run('globalThis.originalCheckpoint='+JSON.stringify(checkpoint)+';globalThis.b=VibeCheckpointCodec.createBudget();');
  const before=p.fresh.run('env.checkpoint()');
  for(const mutation of [
    'data.frames.push({...data.frames[0]})',
    'data.frames.find(f=>f.kind==="function").parameters.extra=1',
    'data.flows[0].stack.find(s=>s.kind==="call").caller=999',
    'data.flows[0].stack.find(s=>s.kind==="call").callsite.actionIndex=999',
    'data.flows[0].stack.find(s=>s.kind==="block").index=999',
    'data.flows[0].stack.find(s=>s.kind==="block").branches=[{actionIndex:0,branch:"then"}]',
    'data.frames.find(f=>f.kind==="function").body.id="missing"',
    'data.source.session="different"',
    'data.state.variables["level:unknown"]=1'
  ]){
    p.fresh.run('globalThis.data=VibeCheckpointCodec.decode(originalCheckpoint);'+mutation+';globalThis.invalid=VibeCheckpointCodec.encode(data);');
    assert.throws(()=>p.fresh.run('env.prepare(invalid,{budget:b})'),mutation);
    assert.equal(p.fresh.run('VibeCheckpointCodec.getBudget(b).usedBytes'),0,mutation);
    assert.equal(p.fresh.run('env.checkpoint()'),before,mutation);
    assert.deepEqual(p.fresh.json('env.observed'),{reads:0,performs:0},mutation);
  }
  sameStep(p,'env.tick(.1)');assert.equal(p.fresh.run('env.value("level:answer")'),4);
  sameStep(p,'env.tick(.1)');assert.equal(p.fresh.run('env.value("level:answer")'),4);

  // Exact coverage is independent of flow references: even an empty, already
  // started live program (including an inactive root) must have its instance.
  for(const inactive of [false,true]){
    const blank=program('blank',logic([variable('n','number',3)]));
    const s=spec(logic(),{programs:[blank],ui:[ui('build',[spawn('blank')])]});
    const q=fork(s,'env.dispatch("build");env.tick(0);'+(inactive?'env.lifecycle.setActive(env.registry.reference("rt_1_0"),false);':''));
    const checkpoint=JSON.parse(q.saved).checkpoint;
    q.fresh.run('globalThis.validInput='+JSON.stringify(checkpoint)+';globalThis.coverage=VibeCheckpointCodec.decode(validInput);globalThis.coverageOriginal={flows:coverage.flows.length,queue:coverage.queue.length,instances:coverage.instances.length};coverage.instances=[];globalThis.missingInstance=VibeCheckpointCodec.encode(coverage);globalThis.coverageBudget=VibeCheckpointCodec.createBudget();');
    assert.deepEqual(q.fresh.json('coverageOriginal'),{flows:0,queue:0,instances:1});
    const before=q.fresh.run('env.checkpoint()');
    assert.throws(()=>q.fresh.run('env.prepare(missingInstance,{budget:coverageBudget})'),inactive?'inactive live program omitted':'active live program omitted');
    assert.equal(q.fresh.run('VibeCheckpointCodec.getBudget(coverageBudget).usedBytes'),0);
    assert.equal(q.fresh.run('env.checkpoint()'),before);
    sameStep(q,'env.tick(.1)');
  }

  // No actor reference/value is available to accidentally prove the original
  // session here. The privately branded candidate's hidden source is required.
  const empty=fork(spec(logic()),'env.tick(0);for(const id of ["a","b","sensor"])env.lifecycle.destroy(env.registry.reference(id));');
  assert.deepEqual(empty.fresh.json('env.registry.snapshot().actors'),[]);
  empty.fresh.run('globalThis.emptyInput='+JSON.stringify(JSON.parse(empty.saved).checkpoint)+';globalThis.badHeader=VibeCheckpointCodec.decode(emptyInput);badHeader.source.session="unrelated";globalThis.badEmpty=VibeCheckpointCodec.encode(badHeader);globalThis.emptyBudget=VibeCheckpointCodec.createBudget();');
  const beforeEmpty=empty.fresh.run('env.checkpoint()');
  assert.throws(()=>empty.fresh.run('env.prepare(badEmpty,{budget:emptyBudget})'));
  assert.equal(empty.fresh.run('VibeCheckpointCodec.getBudget(emptyBudget).usedBytes'),0);
  empty.fresh.run('globalThis.copiedIdentity={...env.options.identity};Object.defineProperty(copiedIdentity,"sourceSession",Object.getOwnPropertyDescriptor(env.options.identity,"sourceSession"));Object.freeze(copiedIdentity);');
  assert.throws(()=>empty.fresh.run('env.prepare(emptyInput,{identity:copiedIdentity,budget:emptyBudget})'));
  assert.equal(empty.fresh.run('VibeCheckpointCodec.getBudget(emptyBudget).usedBytes'),0);
  assert.equal(empty.fresh.run('env.checkpoint()'),beforeEmpty);
  sameStep(empty,'env.tick(.1)');
});

test('legal 128-flow scheduler captures intact and preserves the existing 129th-flow gameplay failure',()=>{
  const s=spec(logic([], [rule('clock',[wait(600)],{type:'timer',seconds:.05})]));
  const p=fork(s,'env.tick(0);for(let i=0;i<128;i++)env.tick(.05)');
  assert.equal(p.fresh.run('env.origins().flows.length'),128);
  assert.equal(p.control.run('env.origins().flows.length'),128);
  assert.throws(()=>p.control.run('env.tick(.05)'),/128/);
  assert.throws(()=>p.fresh.run('env.tick(.05)'),/128/);
  assert.deepEqual(JSON.parse(p.fresh.run('plainView()')),JSON.parse(p.control.run('plainView()')));
  assert.equal(p.fresh.run('env.origins().flows.length'),0);
});
