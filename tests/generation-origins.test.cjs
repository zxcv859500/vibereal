'use strict';
// Actual interpreter + registry + Cannon lifecycle transactions. This ledger
// records successful spawns; it is not a full checkpoint or restore API.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+file+'.js');
const clone=structuredClone;
const entity=(id,components={})=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components});
const collider={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]};
const logic=(rules=[])=>({version:7,variables:[{id:'held',name:'Held',type:'actor',initial:null,scope:'level'}],rules,functions:[],signals:[]});
const program=(id='tree',nodes=[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0},{id:'leaf',prototypeId:'plain',parentIndex:0}])=>({id,nodes,inputs:{actors:[],variables:[],signals:[],portals:[]},logic:{version:7,variables:[],rules:[],functions:[],signals:[]}});
const spawnProgram=(programId='tree')=>({type:'spawnProgram',programId,bindings:{actors:{},variables:{},signals:{},portals:{}},result:'level:held'});
const rawNodes=count=>Array.from({length:count},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:0}:{})}));
const held=r=>r.snapshot().logic.variables['level:held'];
function fixture(programs=[program()],seeds=[]){
  const prototypes=[{id:'plain',object:entity('plain')},{id:'box',object:entity('box',{collider:clone(collider)})}];
  const source={version:10,name:'Generation origins',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:seeds.map(id=>({...clone(prototypes[0].object),id}))};
  return {source,wrapper:{version:2,logic:logic(),projectFunctions:[],programs},context:{config:{session:'run',levelId:'room',catalog:prototypes.map(p=>({id:p.id,controller:false})),actors:seeds.map(id=>({id,prototypeId:'plain',active:true}))},prototypes}};
}
function start(data=fixture(),visit,execution){
  const checked=VibeRuntimePrograms.validate(data.wrapper,data.source.objects,data.context.prototypes);
  const source={...clone(data.source),logic:checked.logic,...(visit?{visit:clone(visit)}:{})};
  const context={...clone(data.context),programs:checked.programs,...(visit?{visit:clone(visit.lifecycle)}:{})};
  const OriginalWorld=VibePhysics.World,originalBehavior=VibeBehavior.create;let world,behavior;
  VibePhysics.World=class extends OriginalWorld{constructor(...args){super(...args);world=this;}};
  VibeBehavior.create=(...args)=>(behavior=originalBehavior(...args));
  try{return {runtime:VibeSimulation.create(source,[],checked.projectFunctions,context,execution),world,behavior};}
  finally{VibePhysics.World=OriginalWorld;VibeBehavior.create=originalBehavior;}
}
function dispatchProgram(r,id='tree'){r.dispatch(r.validateActions([spawnProgram(id)]));return held(r);}
function deepFrozen(value){if(value&&typeof value==='object'){assert.ok(Object.isFrozen(value));for(const child of Object.values(value))deepFrozen(child);}}
function initial(r){return {version:1,session:'run',levelId:'room',initialNextGeneration:1,nextGeneration:r.snapshot().registry.nextGeneration,complete:true,omittedFromGeneration:null,generations:[]};}

test('successful program generations survive deleted child holes, whole-tree deletion and recreation',()=>{
  const {runtime:r}=start();
  try{
    assert.deepEqual(r.generationOrigins(),initial(r));
    const first=dispatchProgram(r),child={...first,actorId:'rt_1_1'},leaf={...first,actorId:'rt_1_2'};
    r.destroy(child);assert.equal(r.exists(child),false);assert.equal(r.exists(leaf),true);
    const second=dispatchProgram(r);r.destroy(second);const third=dispatchProgram(r);
    assert.equal(third.generation,3);assert.equal(r.exists(second),false);
    assert.deepEqual(r.generationOrigins(),{...initial(r),generations:[1,2,3].map(generation=>({generation,kind:'program',programId:'tree'}))});
    r.destroy(first);r.destroy(third);assert.deepEqual(r.snapshot().logic.instances,[]);
    assert.equal(r.generationOrigins().generations.length,3);
  }finally{r.dispose();}
});

test('raw spawns remain raw even with an identical program graph and retain only authored node identity',()=>{
  const {runtime:r}=start();
  try{
    const parent=dispatchProgram(r);
    const request={nodes:[{prototypeId:'plain',active:false,transform:{position:[2,0,0]}},{prototypeId:'plain',parentIndex:0,active:true},{prototypeId:'plain',parentIndex:0}],parent};
    const raw=r.spawn(request),saved=r.generationOrigins();
    assert.deepEqual(saved.generations,[{generation:1,kind:'program',programId:'tree'},{generation:2,kind:'raw',nodes:rawNodes(3)}]);
    assert.equal(saved.complete,true);assert.equal(r.isActive(raw.rootRef),false);
    request.nodes[0].prototypeId='box';request.nodes[1].parentIndex=2;request.nodes.push({prototypeId:'box',parentIndex:0});
    assert.deepEqual(r.generationOrigins(),saved);r.setActive(raw.rootRef,true);r.setActive(raw.rootRef,false);r.destroy(raw.rootRef);
    assert.deepEqual(r.generationOrigins(),saved);
  }finally{r.dispose();}
});

test('authored generated-looking IDs leave real generation gaps even when those seeds were deleted',()=>{
  const {runtime:r}=start(fixture([program()],['rt_1_0','rt_2_2']));
  try{
    r.destroy(r.reference('rt_1_0'));r.destroy(r.reference('rt_2_2'));
    assert.equal(dispatchProgram(r).generation,3);
    assert.deepEqual(r.generationOrigins(),{...initial(r),generations:[{generation:3,kind:'program',programId:'tree'}]});
    assert.equal(r.generationOrigins().nextGeneration,4);
  }finally{r.dispose();}
});

test('generation namespaces belong to their actual world and level, including equal actor spellings',()=>{
  const data=fixture(),a=start(data);data.context.config.levelId='away';const b=start(data);
  try{
    const ar=dispatchProgram(a.runtime),br=dispatchProgram(b.runtime);assert.equal(ar.actorId,br.actorId);assert.notEqual(ar.levelId,br.levelId);
    assert.equal(a.runtime.generationOrigins().levelId,'room');assert.equal(b.runtime.generationOrigins().levelId,'away');
    a.runtime.destroy(ar);assert.equal(b.runtime.exists(br),true);assert.equal(b.runtime.generationOrigins().generations.length,1);
  }finally{a.runtime.dispose();b.runtime.dispose();}
});

test('preparation failures do not allocate a generation, publish an origin or leak physical bodies',()=>{
  const {runtime:r,world}=start();
  try{
    const before=r.snapshot(),origins=r.generationOrigins(),bodies=world.raw.bodies.slice(),prepare=world.prepareAffine;let calls=0;
    world.prepareAffine=function(...args){if(++calls===2)throw new Error('injected second shape');return prepare.apply(this,args);};
    try{assert.throws(()=>r.spawn({nodes:[{prototypeId:'box'},{prototypeId:'box',parentIndex:0}],parent:null}),/injected second shape/);}
    finally{world.prepareAffine=prepare;}
    assert.deepEqual(r.snapshot(),before);assert.deepEqual(r.generationOrigins(),origins);assert.deepEqual(world.raw.bodies,bodies);
    assert.throws(()=>r.spawn({nodes:[{prototypeId:'missing'}],parent:null}));assert.deepEqual(r.generationOrigins(),origins);
    assert.equal(dispatchProgram(r).generation,1);
  }finally{r.dispose();}
});

test('late behavior commit and physics finalize failure roll back origins together with actual program state',()=>{
  for(const phase of ['behaviorCommit','physicsFinalize']){
    const p=program('physical',[{id:'root',prototypeId:'box'}]),{runtime:r,world,behavior}=start(fixture([p]));
    try{
      const before=r.snapshot(),origins=r.generationOrigins(),bodies=world.raw.bodies.slice();
      const target=phase==='behaviorCommit'?behavior:world,key=phase==='behaviorCommit'?'commitChange':'finalizeChange',original=target[key];
      target[key]=function(...args){if(phase==='behaviorCommit')original.apply(this,args);throw new Error('injected '+phase);};
      try{assert.throws(()=>dispatchProgram(r,'physical'),/injected/);}finally{target[key]=original;}
      assert.deepEqual(r.snapshot(),before);assert.deepEqual(r.generationOrigins(),origins);assert.deepEqual(world.raw.bodies,bodies);
      const ref=dispatchProgram(r,'physical');assert.equal(ref.generation,1);assert.equal(held(r).generation,1);assert.equal(r.snapshot().logic.instances.length,1);assert.equal(world.raw.bodies.length,bodies.length+1);
      assert.deepEqual(r.generationOrigins().generations,[{generation:1,kind:'program',programId:'physical'}]);
    }finally{r.dispose();}
  }
});

test('failed raw commit records neither a raw origin nor a consumed generation, and successful retry is raw',()=>{
  const {runtime:r,world}=start();
  try{
    const before=r.snapshot(),origins=r.generationOrigins(),original=world.finalizeChange;
    world.finalizeChange=()=>{throw new Error('injected raw finalize');};
    try{assert.throws(()=>r.spawn({nodes:rawNodes(2),parent:null}),/injected raw finalize/);}finally{world.finalizeChange=original;}
    assert.deepEqual(r.snapshot(),before);assert.deepEqual(r.generationOrigins(),origins);
    assert.equal(r.spawn({nodes:rawNodes(2),parent:null}).rootRef.generation,1);
    assert.deepEqual(r.generationOrigins().generations,[{generation:1,kind:'raw',nodes:rawNodes(2)}]);
  }finally{r.dispose();}
});

test('trusted program origins come only from a current private behavior plan; raw and membership changes have none',()=>{
  const {runtime:r,behavior}=start(),original=behavior.prepareChange,plans=[],origins=[];
  try{
    assert.throws(()=>behavior.planSpawnOrigin({}));
    behavior.prepareChange=function(...args){
      const token=original.apply(this,args),unused=original.apply(this,args);
      plans.push({token,unused});const origin=behavior.planSpawnOrigin(token);origins.push(origin);if(origin)deepFrozen(origin);return token;
    };
    const ref=dispatchProgram(r);r.setActive(ref,false);r.setActive(ref,true);r.destroy(ref);r.spawn({nodes:rawNodes(1),parent:null});
    assert.deepEqual(origins,[{kind:'program',programId:'tree'},null,null,null,null]);
    for(const {token,unused} of plans){assert.throws(()=>behavior.planSpawnOrigin(token));assert.throws(()=>behavior.planSpawnOrigin(unused));}
  }finally{behavior.prepareChange=original;r.dispose();}
});

test('visit restore reports the unknown history prefix without inventing origins from live or deleted instances',()=>{
  const data=fixture(),first=start(data);let again;
  try{
    const deleted=dispatchProgram(first.runtime);first.runtime.destroy(deleted);dispatchProgram(first.runtime);
    const saved=first.runtime.visitSnapshot(),owned=clone(saved);again=start(data,saved);
    assert.equal(again.runtime.snapshot().logic.instances.length,1);
    assert.deepEqual(again.runtime.generationOrigins(),{version:1,session:'run',levelId:'room',initialNextGeneration:3,nextGeneration:3,complete:false,omittedFromGeneration:null,generations:[]});
    assert.equal(dispatchProgram(again.runtime).generation,3);
    assert.deepEqual(again.runtime.generationOrigins().generations,[{generation:3,kind:'program',programId:'tree'}]);
    assert.equal(again.runtime.generationOrigins().complete,false);assert.deepEqual(saved,owned);
  }finally{again?.runtime.dispose();first.runtime.dispose();}
  const pristine=start(fixture()),saved=pristine.runtime.visitSnapshot();pristine.runtime.dispose();const restored=start(fixture(),saved);
  try{assert.deepEqual(restored.runtime.generationOrigins(),initial(restored.runtime));}finally{restored.runtime.dispose();}
});

test('generation count exhaustion preserves gameplay, the exact prefix and rollback of the first omitted attempt',()=>{
  assert.deepEqual(VibeSimulation.generationOriginLimits,{generations:4096,rawNodes:16384});deepFrozen(VibeSimulation.generationOriginLimits);
  const p=program('empty',[{id:'root',prototypeId:'plain'}]),{runtime:r,world}=start(fixture([p]));
  try{
    const actions=r.validateActions([spawnProgram('empty')]);
    for(let i=1;i<=4096;i++){r.dispatch(actions);assert.equal(held(r).generation,i);r.destroy(held(r));}
    const full=r.generationOrigins();assert.equal(full.generations.length,4096);assert.equal(full.complete,true);assert.equal(full.omittedFromGeneration,null);
    assert.equal(full.generations[0].generation,1);assert.equal(full.generations.at(-1).generation,4096);
    const before=r.snapshot(),original=world.finalizeChange;world.finalizeChange=()=>{throw new Error('injected overflow finalize');};
    try{assert.throws(()=>r.dispatch(actions),/injected overflow finalize/);}finally{world.finalizeChange=original;}
    assert.deepEqual(r.snapshot(),before);assert.deepEqual(r.generationOrigins(),full);
    r.dispatch(actions);const ref=held(r);assert.equal(ref.generation,4097);assert.equal(r.exists(ref),true);assert.equal(r.snapshot().logic.instances.length,1);
    const truncated=r.generationOrigins();assert.equal(truncated.complete,false);assert.equal(truncated.omittedFromGeneration,4097);assert.equal(truncated.nextGeneration,4098);assert.deepEqual(truncated.generations,full.generations);
    r.destroy(ref);const raw=r.spawn({nodes:rawNodes(1),parent:null});assert.equal(raw.rootRef.generation,4098);
    assert.equal(r.generationOrigins().omittedFromGeneration,4097);assert.equal(r.generationOrigins().generations.length,4096);assert.equal(full.complete,true);
  }finally{r.dispose();}
});

test('raw node count is a separate retention budget and never blocks a spawn or evicts earlier witnesses',()=>{
  const p=program('empty',[{id:'root',prototypeId:'plain'}]),{runtime:r,world}=start(fixture([p]));
  try{
    for(let i=1;i<=255;i++){const result=r.spawn({nodes:rawNodes(64),parent:null});assert.equal(result.rootRef.generation,i);r.destroy(result.rootRef);}
    const prefix=r.generationOrigins(),before=r.snapshot(),original=world.finalizeChange;
    world.finalizeChange=()=>{throw new Error('injected raw node budget finalize');};
    try{assert.throws(()=>r.spawn({nodes:rawNodes(64),parent:null}),/injected raw node budget finalize/);}finally{world.finalizeChange=original;}
    assert.deepEqual(r.generationOrigins(),prefix);assert.deepEqual(r.snapshot(),before);
    const last=r.spawn({nodes:rawNodes(64),parent:null});assert.equal(last.rootRef.generation,256);r.destroy(last.rootRef);
    const full=r.generationOrigins();assert.equal(full.generations.length,256);assert.equal(full.generations.reduce((n,g)=>n+g.nodes.length,0),16384);assert.equal(full.complete,true);
    const programRef=dispatchProgram(r,'empty');assert.equal(programRef.generation,257);r.destroy(programRef);
    assert.equal(r.generationOrigins().generations.length,257);assert.equal(r.generationOrigins().complete,true);
    const result=r.spawn({nodes:rawNodes(1),parent:null});assert.equal(result.rootRef.generation,258);assert.equal(r.exists(result.rootRef),true);
    const truncated=r.generationOrigins();assert.equal(truncated.complete,false);assert.equal(truncated.omittedFromGeneration,258);assert.equal(truncated.generations.length,257);assert.deepEqual(truncated.generations.slice(0,256),full.generations);
    r.destroy(result.rootRef);dispatchProgram(r,'empty');assert.equal(r.generationOrigins().omittedFromGeneration,258);assert.equal(r.generationOrigins().generations.length,257);
  }finally{r.dispose();}
});

test('owned frozen reports stay unchanged after caller edits and later successful mutations',()=>{
  const data=fixture(),{runtime:r}=start(data);
  try{
    const before=r.generationOrigins(),request={nodes:rawNodes(2),parent:null};r.spawn(request);const raw=r.generationOrigins();deepFrozen(raw);
    assert.throws(()=>{raw.generations[0].nodes[0].prototypeId='missing';},TypeError);assert.throws(()=>raw.generations.push({}),TypeError);
    request.nodes[0].prototypeId='box';data.wrapper.programs[0].id='changed';data.wrapper.programs[0].nodes[0].prototypeId='box';
    dispatchProgram(r);assert.deepEqual(raw.generations,[{generation:1,kind:'raw',nodes:rawNodes(2)}]);assert.deepEqual(before.generations,[]);
    assert.deepEqual(r.generationOrigins().generations[1],{generation:2,kind:'program',programId:'tree'});
  }finally{r.dispose();}
});

test('origin capture rejects a transaction or physics step in progress and rejects a disposed world',()=>{
  const {runtime:r,world}=start(),originalPrepare=world.prepareChange,originalStep=world.raw.step;let transactions=0,steps=0;
  try{
    world.prepareChange=function(...args){transactions++;assert.throws(()=>r.generationOrigins());return originalPrepare.apply(this,args);};
    dispatchProgram(r);assert.equal(transactions,1);world.prepareChange=originalPrepare;
    world.raw.step=function(...args){steps++;assert.throws(()=>r.generationOrigins());return originalStep.apply(this,args);};
    r.advance(1/60);assert.ok(steps>0);world.raw.step=originalStep;assert.equal(r.generationOrigins().generations.length,1);
  }finally{world.prepareChange=originalPrepare;world.raw.step=originalStep;r.dispose();}
  assert.throws(()=>r.generationOrigins());
});

test('the ledger stays outside existing frame and visit shapes and is absent from non-lifecycle worlds',()=>{
  const {runtime:r}=start();
  try{
    dispatchProgram(r);r.spawn({nodes:rawNodes(1),parent:null});const frame=r.snapshot(),visit=r.visitSnapshot();
    assert.deepEqual(Object.keys(frame.logic).sort(),['collision','instances','once','transforms','variables','visible']);
    assert.deepEqual(Object.keys(frame.registry).sort(),['actors','levelId','nextGeneration','revision','session']);
    assert.deepEqual(Object.keys(visit).sort(),['hidden','lifecycle','logic','remaining']);
    assert.deepEqual(Object.keys(visit.lifecycle).sort(),['camera','collected','placements','registry']);
    assert.equal(JSON.stringify({frame,visit}).includes('generationOrigins'),false);assert.equal(JSON.stringify({frame,visit}).includes('omittedFromGeneration'),false);
  }finally{r.dispose();}
  const source={version:10,name:'Legacy',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[{id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1}],logic:{version:1,variables:[],rules:[]}};
  const legacy=VibeSimulation.create(VibeEngine.validate(source));
  try{assert.equal(Object.hasOwn(legacy,'generationOrigins'),false);assert.equal(legacy.snapshot().logic.instances,undefined);}finally{legacy.dispose();}
});
