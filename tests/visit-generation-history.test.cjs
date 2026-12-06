'use strict';
// Runtime import only. The production portal/capture transport is exercised by
// separate host/child tests; direct reconstruction is not whole-game restore.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','runtime/checkpoint_identity'])require('../web/'+file+'.js');
const clone=structuredClone,MAX=Number.MAX_SAFE_INTEGER;
const empty=()=>({version:7,variables:[],rules:[],functions:[],signals:[]});
const entity=id=>({id,name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}});
const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
const rawNodes=count=>Array.from({length:count},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:0}:{})}));
function fixture(seeds=[],levelId='room'){
  const prototypes=[{id:'plain',object:entity('plain')},{id:'other',object:{...entity('other'),name:'other'}}];
  const programs=[{id:'tree',nodes:[{id:'root',prototypeId:'plain'},{id:'leaf',prototypeId:'plain',parentIndex:2},{id:'branch',prototypeId:'plain',parentIndex:0}],inputs:inputs(),logic:empty()},
    {id:'same',nodes:[{id:'root',prototypeId:'plain'},{id:'leaf',prototypeId:'plain',parentIndex:2},{id:'branch',prototypeId:'plain',parentIndex:0}],inputs:inputs(),logic:empty()}];
  const world={...empty(),variables:[{id:'held',name:'Held',type:'actor',scope:'level',initial:null}]};
  return {source:{version:10,name:'Visit history',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:seeds.map(entity)},
    wrapper:{version:2,logic:world,projectFunctions:[],programs},context:{config:{session:'run',levelId,catalog:prototypes.map(p=>({id:p.id,controller:false})),actors:seeds.map(id=>({id,prototypeId:'plain',active:true}))},prototypes}};
}
function start(data=fixture(),visit,extra={}){
  const checked=VibeRuntimePrograms.validate(data.wrapper,data.source.objects,data.context.prototypes);
  return VibeSimulation.create({...clone(data.source),logic:checked.logic,...(visit?{visit:clone(visit)}:{})},[],checked.projectFunctions,
    {...clone(data.context),programs:checked.programs,...(visit?{visit:clone(visit.lifecycle)}:{}),...extra});
}
function spawn(r,id='tree'){
  r.dispatch(r.validateActions([{type:'spawnProgram',programId:id,bindings:{actors:{},variables:{},signals:{},portals:{}},result:'level:held'}]));
  return r.snapshot().logic.variables['level:held'];
}
function saved(data=fixture(),populate){
  const r=start(data);try{populate?.(r);return {data,visit:clone(r.visitSnapshot()),history:clone(r.generationOrigins())};}finally{r.dispose();}
}
function resume(bundle,...supplied){return start(bundle.data,bundle.visit,{generationHistory:supplied.length?supplied[0]:bundle.history});}
function frozen(value){if(value&&typeof value==='object'){assert.ok(Object.isFrozen(value));for(const child of Object.values(value))frozen(child);}}
function rejected(bundle,...supplied){
  const history=supplied.length?supplied[0]:bundle.history;
  const before=clone(bundle.visit),World=VibePhysics.World,behavior=VibeBehavior.create;let allocations=0;
  VibePhysics.World=class extends World{constructor(...args){allocations++;super(...args);}};
  VibeBehavior.create=(...args)=>{allocations++;return behavior(...args);};
  try{assert.throws(()=>resume(bundle,history));assert.equal(allocations,0,'invalid history reached behavior/physics construction');assert.deepEqual(bundle.visit,before);}
  finally{VibePhysics.World=World;VibeBehavior.create=behavior;}
}
function deadHistory(count,kind='program',nodeCount=1){
  const bundle=saved();bundle.visit.lifecycle.registry.nextGeneration=count+1;bundle.visit.lifecycle.registry.revision=count*2;
  bundle.history.nextGeneration=count+1;
  bundle.history.generations=Array.from({length:count},(_,i)=>kind==='program'?{generation:i+1,kind,programId:'tree'}:{generation:i+1,kind,nodes:rawNodes(nodeCount)});
  return bundle;
}

test('runtime visit import preserves program/raw deletion evidence and appends after a separate level visit',()=>{
  const data=fixture(),first=start(data),away=start(fixture([],'away'));let again;
  try{
    const deleted=spawn(first);first.destroy(deleted);
    const live=spawn(first),raw=first.spawn({nodes:rawNodes(2),parent:live});first.destroy({...live,actorId:'rt_2_1'});
    first.setActive(live,false);const visit=first.visitSnapshot(),history=first.generationOrigins();
    spawn(away);again=start(data,visit,{generationHistory:history});
    assert.deepEqual(again.generationOrigins(),history);assert.equal(again.exists(deleted),false);assert.equal(again.exists(raw.rootRef),true);assert.equal(again.isActive(live),false);
    assert.equal(spawn(again).generation,4);assert.deepEqual(again.generationOrigins().generations.slice(0,3),history.generations);
    const config=data.context.config,basis=VibeCheckpointIdentity.createBasis({contentHash:'a'.repeat(64),levels:[{levelId:'room',catalogHash:'b'.repeat(64),prototypes:config.catalog,seeds:config.actors,programs:data.wrapper.programs.map(p=>({id:p.id,nodes:p.nodes}))}]});
    const prepared=VibeCheckpointIdentity.prepareCaptured(basis,{version:1,contentHash:'a'.repeat(64),levels:[{levelId:'room',catalogHash:'b'.repeat(64),registry:again.snapshot().registry,history:again.generationOrigins()}]},'restored');
    assert.equal(prepared.classifyReference(deleted),'dead');assert.equal(prepared.classifyReference(raw.rootRef),'live');
    assert.equal(away.generationOrigins().levelId,'away');assert.equal(away.generationOrigins().generations.length,1);
  }finally{again?.dispose();first.dispose();away.dispose();}
});

test('history import owns and freezes values without replaying creation or adding frame/visit fields',()=>{
  const bundle=saved(fixture(),r=>{const ref=spawn(r);r.spawn({nodes:rawNodes(2),parent:ref});r.advance(1/60);}),input=clone(bundle.history),before=clone(input),r=resume(bundle,input);
  try{
    const report=r.generationOrigins();frozen(report);assert.deepEqual(report,before);
    input.generations[0].programId='same';input.generations[1].nodes[0].prototypeId='other';input.generations.push({});input.complete=false;
    assert.deepEqual(r.generationOrigins(),before);assert.equal(r.snapshot().registry.nextGeneration,bundle.visit.lifecycle.registry.nextGeneration);
    assert.deepEqual(r.snapshot().logic.instances,bundle.visit.logic.instances);
    assert.deepEqual(Object.keys(r.visitSnapshot().lifecycle).sort(),['camera','collected','placements','registry']);
    assert.equal(JSON.stringify(r.snapshot()).includes('omittedFromGeneration'),false);
    assert.equal(JSON.stringify(r.visitSnapshot()).includes('generationHistory'),false);
    r.destroy(r.reference('rt_2_0'));assert.deepEqual(report,before);
  }finally{r.dispose();}
});

test('legacy revisit without history retains the honest unknown prefix and later imports that partial prefix',()=>{
  const first=saved(fixture(),r=>{const ref=spawn(r);r.destroy(ref);spawn(r);}),legacy=start(first.data,first.visit);let again;
  try{
    assert.deepEqual(legacy.generationOrigins(),{version:1,session:'run',levelId:'room',initialNextGeneration:3,nextGeneration:3,complete:false,omittedFromGeneration:null,generations:[]});
    const ref=spawn(legacy);assert.equal(ref.generation,3);legacy.destroy(ref);
    again=start(first.data,legacy.visitSnapshot(),{generationHistory:legacy.generationOrigins()});
    assert.equal(again.generationOrigins().initialNextGeneration,3);assert.equal(again.generationOrigins().complete,false);assert.equal(spawn(again).generation,4);
    assert.deepEqual(again.generationOrigins().generations.map(g=>g.generation),[3,4]);
  }finally{again?.dispose();legacy.dispose();}
  const pristine=saved(),restored=resume(pristine);try{assert.equal(restored.generationOrigins().complete,true);}finally{restored.dispose();}
});

test('first visit cannot accept history and omitted history remains sticky across imports and future spawns',()=>{
  const bundle=saved();assert.throws(()=>start(bundle.data,undefined,{generationHistory:bundle.history}));
  const missing=clone(bundle.data);assert.throws(()=>VibeSimulationLifecycle.create(missing.source,{...missing.context,generationHistory:bundle.history,visit:bundle.visit.lifecycle}));
  const partial=saved(fixture(),r=>{spawn(r);spawn(r);});partial.history.generations.pop();partial.history.complete=false;partial.history.omittedFromGeneration=2;
  const r=resume(partial);try{assert.equal(r.generationOrigins().complete,false);assert.equal(spawn(r).generation,3);assert.equal(r.generationOrigins().omittedFromGeneration,2);assert.equal(r.generationOrigins().generations.length,1);}finally{r.dispose();}
});

test('history requires exact version/session/level/frontier/derived complete and bounded omission ranges',()=>{
  const bundle=saved(fixture(),r=>spawn(r));
  for(const mutate of [h=>h.version=2,h=>h.session='other',h=>h.levelId='away',h=>h.nextGeneration++,h=>h.initialNextGeneration=0,h=>h.initialNextGeneration=3,
    h=>h.complete=false,h=>h.complete=1,h=>h.omittedFromGeneration=0,h=>h.omittedFromGeneration=h.nextGeneration,h=>h.initialNextGeneration=1.5,
    h=>h.nextGeneration=MAX+1,h=>h.generations[0].generation=0,h=>h.generations[0].generation=MAX,h=>h.session='run\n',h=>h.extra=true]){
    const h=clone(bundle.history);mutate(h);rejected(bundle,h);
  }
  for(const value of [null,undefined,[],{},1,'history'])rejected(bundle,value);
  const h=clone(bundle.history);delete h.omittedFromGeneration;rejected(bundle,h);
});

test('retained witness ordering, node prototypes, ordinals and program-instance provenance are exact',()=>{
  const bundle=saved(fixture(),r=>{spawn(r);spawn(r);});
  for(const mutate of [h=>h.generations.reverse(),h=>h.generations[1].generation=1,h=>h.generations.pop(),h=>h.generations[0].programId='missing',
    h=>h.generations[0].programId='same',h=>h.generations[0].kind='unknown',h=>h.generations[0].nodes=[],h=>h.generations[0]={generation:1,kind:'raw',nodes:rawNodes(3)}]){
    const h=clone(bundle.history);mutate(h);rejected(bundle,h);
  }
  const absent=clone(bundle);absent.visit.logic.instances.shift();rejected(absent);
  const changed=clone(bundle);changed.visit.logic.instances[0].nodes[1].ref.actorId='rt_1_2';rejected(changed);
  const raw=saved(fixture(),r=>r.spawn({nodes:rawNodes(3),parent:null}));
  for(const mutate of [h=>h.generations[0].nodes[0].prototypeId='other',h=>h.generations[0].nodes[2].parentIndex=1,h=>h.generations[0].nodes.pop(),
    h=>h.generations[0]={generation:1,kind:'program',programId:'tree'}]){
    const h=clone(raw.history);mutate(h);rejected(raw,h);
  }
});

test('deleted seed collisions explain gaps using every node and reject MAX-sized missing intervals promptly',()=>{
  const bundle=saved(fixture(['rt_1_0','rt_2_2']),r=>{r.destroy(r.reference('rt_1_0'));r.destroy(r.reference('rt_2_2'));spawn(r);});
  assert.equal(bundle.history.generations[0].generation,3);const r=resume(bundle);try{assert.deepEqual(r.generationOrigins(),bundle.history);}finally{r.dispose();}
  const raw=saved(fixture(['rt_1_1']),r=>{r.destroy(r.reference('rt_1_1'));r.spawn({nodes:rawNodes(2),parent:null});});
  const ok=resume(raw);ok.dispose();const wrong=clone(raw.history);wrong.generations[0].nodes=rawNodes(1);rejected(raw,wrong);
  const dead=saved(fixture(['rt_1_1']),r=>r.destroy(r.reference('rt_1_1')));dead.visit.lifecycle.registry.nextGeneration=2;dead.history.nextGeneration=2;dead.history.generations=[{generation:1,kind:'raw',nodes:rawNodes(2)}];rejected(dead);
  const huge=deadHistory(1);huge.visit.lifecycle.registry.nextGeneration=MAX;huge.history.nextGeneration=MAX;huge.history.generations[0].generation=MAX-1;
  const at=Date.now();rejected(huge);assert.ok(Date.now()-at<1000,'hostile gap was traversed');
  huge.history.initialNextGeneration=MAX-1;huge.history.complete=false;const tail=resume(huge);try{assert.equal(tail.generationOrigins().initialNextGeneration,MAX-1);assert.equal(tail.generationOrigins().nextGeneration,MAX);}finally{tail.dispose();}
});

test('unknown prefix and omitted suffix are not fabricated, while covered live generations need witnesses',()=>{
  const bundle=saved(fixture(),r=>{spawn(r);spawn(r);spawn(r);});
  const h=clone(bundle.history);h.initialNextGeneration=2;h.omittedFromGeneration=3;h.complete=false;h.generations=[h.generations[1]];
  const r=resume(bundle,h);try{assert.deepEqual(r.generationOrigins(),h);}finally{r.dispose();}
  const missing=clone(h);missing.generations=[];rejected(bundle,missing);
  const omitted=clone(h);omitted.generations.push(bundle.history.generations[2]);rejected(bundle,omitted);
  // The first omitted allocation's node shape is unknown. Its preceding gap
  // cannot be reconstructed and is deliberately not claimed by partial input.
  const empty=deadHistory(0);empty.visit.lifecycle.registry.nextGeneration=MAX;empty.history.nextGeneration=MAX;empty.history.complete=false;empty.history.omittedFromGeneration=MAX-1;
  const partial=resume(empty);try{assert.equal(partial.generationOrigins().omittedFromGeneration,MAX-1);}finally{partial.dispose();}
});

test('raw graphs allow forward parents but reject unknown prototypes, cycles, extra fields and depth33',()=>{
  const bundle=deadHistory(1,'raw',3),valid=clone(bundle.history);valid.generations[0].nodes=[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:2},{prototypeId:'plain',parentIndex:0}];
  const r=resume(bundle,valid);r.dispose();
  for(const change of [n=>n[0].parentIndex=0,n=>delete n[1].parentIndex,n=>n[1].parentIndex=1,n=>n[1].parentIndex=3,n=>n[1].parentIndex=.5,
    n=>{n[1].parentIndex=2;n[2].parentIndex=1;},n=>n[1].prototypeId='missing',n=>n[1].prototypeId='plain\n',n=>n[1].active=true,n=>n[1].id='made_up']){
    const h=clone(valid);change(h.generations[0].nodes);rejected(bundle,h);
  }
  for(const count of [32,33]){
    const h=clone(valid);h.generations[0].nodes=rawNodes(count).map((n,i)=>({...n,...(i?{parentIndex:i-1}:{})}));
    if(count===32){const world=resume(bundle,h);world.dispose();}else rejected(bundle,h);
  }
  for(const count of [0,257]){const h=clone(valid);h.generations[0].nodes=rawNodes(count);rejected(bundle,h);}
});

test('descriptor preflight rejects getters, custom arrays, hidden fields, symbols, cycles and hostile byte volume without invoking code',()=>{
  const bundle=saved();let invoked=0;
  for(const mutate of [h=>Object.defineProperty(h,'session',{enumerable:true,get(){invoked++;return 'run';}}),h=>h[Symbol('extra')]=1,
    h=>Object.defineProperty(h,'extra',{value:1}),h=>h.generations.push(h),h=>h.generations.length=1,
    h=>Object.defineProperty(h.generations,'0',{enumerable:true,get(){invoked++;return {};}}),h=>h.generations.extra=true,
    h=>Object.setPrototypeOf(h,{get session(){invoked++;return 'run';}}),
    h=>Object.setPrototypeOf(h.generations,{get map(){invoked++;return [].map;},get [Symbol.iterator](){invoked++;return [][Symbol.iterator];}}),
    h=>h.session='x'.repeat(4*1024*1024),h=>h.generations=Array.from({length:4096},()=>Array(32).fill('x'.repeat(64)))]){
    const h=clone(bundle.history);mutate(h);rejected(bundle,h);
  }
  assert.equal(invoked,0);
  const context={...clone(bundle.data.context),visit:clone(bundle.visit.lifecycle)};
  Object.defineProperty(context,'generationHistory',{enumerable:true,get(){invoked++;return bundle.history;}});
  assert.throws(()=>VibeSimulationLifecycle.create({...bundle.data.source,visit:bundle.visit},context));assert.equal(invoked,0);
});

test('imported witness capacity retains the prefix and overflow never rejects successful gameplay',()=>{
  const bundle=deadHistory(4096),r=resume(bundle);
  try{assert.equal(r.generationOrigins().generations.length,4096);assert.equal(spawn(r).generation,4097);assert.equal(r.generationOrigins().omittedFromGeneration,4097);assert.equal(r.generationOrigins().complete,false);}finally{r.dispose();}
  rejected(deadHistory(4097));
});

test('raw retention count is recomputed and exact16384 nodes survive before future overflow becomes incomplete',()=>{
  const bundle=deadHistory(64,'raw',256),r=resume(bundle);
  try{
    assert.equal(r.generationOrigins().generations.reduce((sum,g)=>sum+g.nodes.length,0),16384);
    assert.equal(spawn(r).generation,65);const raw=r.spawn({nodes:rawNodes(1),parent:null});assert.equal(raw.rootRef.generation,66);
    assert.equal(r.generationOrigins().omittedFromGeneration,66);assert.equal(r.generationOrigins().generations.length,65);
  }finally{r.dispose();}
  const overflow=deadHistory(65,'raw',256);overflow.history.generations[64].nodes=rawNodes(1);rejected(overflow);
  const extra=clone(bundle.history);extra.rawNodeCount=0;rejected(bundle,extra);
});

test('late lifecycle failure after import preserves the imported immutable history and generation counter',()=>{
  const bundle=saved(fixture(),r=>spawn(r)),World=VibePhysics.World;let physics;
  VibePhysics.World=class extends World{constructor(...args){super(...args);physics=this;}};
  let r;try{r=resume(bundle);}finally{VibePhysics.World=World;}
  try{
    const before=r.snapshot(),history=r.generationOrigins(),original=physics.finalizeChange;
    physics.finalizeChange=()=>{throw new Error('injected imported finalize');};
    try{assert.throws(()=>spawn(r),/injected imported finalize/);}finally{physics.finalizeChange=original;}
    assert.deepEqual(r.snapshot(),before);assert.deepEqual(r.generationOrigins(),history);assert.equal(spawn(r).generation,2);
  }finally{r.dispose();}
});
