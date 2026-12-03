'use strict';
// Real spawn history -> pure identity preparation. This does not capture or
// restore a complete VM, private bindings, physics, slots, or an exported game.
const test=require('node:test'),assert=require('node:assert/strict');
const {spawnSync}=require('node:child_process');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','runtime/checkpoint_identity'])require('../web/'+file+'.js');
const api=VibeCheckpointIdentity,clone=structuredClone,MAX=Number.MAX_SAFE_INTEGER;
const HASH='a'.repeat(64),CATALOG='b'.repeat(64),SOURCE='source',TARGET='restored';
const generated=(generation,index=0)=>'rt_'+generation.toString(36)+'_'+index.toString(36);
const ref=(generation,index=0,levelId='A',session=SOURCE)=>({session,levelId,actorId:generated(generation,index),generation});
const rawNodes=n=>Array.from({length:n},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:0}:{})}));
const authoredNodes=()=>[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'marked',parentIndex:0},{id:'leaf',prototypeId:'plain',parentIndex:0}];
const rawTree=()=>authoredNodes().map(({id,...n})=>n);
const level=(levelId='A')=>({levelId,catalogHash:CATALOG,prototypes:[{id:'plain',controller:false},{id:'marked',controller:false}],seeds:[],programs:[{id:'tree',nodes:authoredNodes()}]});
const basis=(levels=[level()])=>({contentHash:HASH,levels});
const config=l=>({session:SOURCE,levelId:l.levelId,catalog:l.prototypes,actors:l.seeds});
const history=(levelId,nextGeneration=1,generations=[])=>({version:1,session:SOURCE,levelId,initialNextGeneration:1,nextGeneration,complete:true,omittedFromGeneration:null,generations});
function projection(b){return {version:2,sourceSession:SOURCE,contentHash:HASH,levels:b.levels.map(l=>({levelId:l.levelId,catalogHash:l.catalogHash,registry:clone(VibeActors.create(config(l)).snapshot()),generations:[]}))};}
function captured(p){return {version:1,contentHash:p.contentHash,levels:p.levels.map(({generations,registry,...l})=>({...clone(l),registry:clone(registry),history:history(l.levelId,registry.nextGeneration,clone(generations))}))};}
function fromCapture(c){return {version:2,sourceSession:c.levels[0].registry.session,contentHash:c.contentHash,levels:c.levels.map(({history,...l})=>({...clone(l),generations:clone(history.generations)}))};}
function remapped(p,target=TARGET){const q=clone(p);q.sourceSession=target;for(const l of q.levels)l.registry.session=target;return q;}
function freezeTree(value){if(value&&typeof value==='object'){assert.ok(Object.isFrozen(value));for(const v of Object.values(value))freezeTree(v);}}
function data(levelId='A',seedIds=['anchor','removed']){
  const entity=id=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components:{}});
  const prototypes=['plain','marked'].map(id=>({id,object:entity(id)}));
  const source={version:10,name:'Captured identity',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:seedIds.map(id=>({...clone(prototypes[0].object),id}))};
  const empty=()=>({version:7,variables:[],rules:[],functions:[],signals:[]});
  const logic=empty();logic.variables=[{id:'held',name:'Held',type:'actor',initial:null,scope:'level'}];
  const programs=[{id:'tree',nodes:authoredNodes(),inputs:{actors:[],variables:[],signals:[],portals:[]},logic:empty()}];
  return {source,wrapper:{version:2,logic,projectFunctions:[],programs},context:{config:{session:SOURCE,levelId,catalog:prototypes.map(({id})=>({id,controller:false})),actors:seedIds.map(id=>({id,prototypeId:'plain',active:true}))},prototypes}};
}
function launch(d,visit){
  const checked=VibeRuntimePrograms.validate(d.wrapper,d.source.objects,d.context.prototypes);
  return VibeSimulation.create({...clone(d.source),logic:checked.logic,...(visit?{visit:clone(visit)}:{})},[],checked.projectFunctions,{...clone(d.context),programs:checked.programs,...(visit?{visit:clone(visit.lifecycle)}:{})});
}
function programSpawn(w){w.dispatch(w.validateActions([{type:'spawnProgram',programId:'tree',bindings:{actors:{},variables:{},signals:{},portals:{}},result:'level:held'}]));return w.snapshot().logic.variables['level:held'];}
function basisFor(ds){return basis(ds.map(d=>({levelId:d.context.config.levelId,catalogHash:CATALOG,prototypes:clone(d.context.config.catalog),seeds:clone(d.context.config.actors),programs:d.wrapper.programs.map(({id,nodes})=>({id,nodes:clone(nodes)}))})));}
function captureWorlds(ds,worlds){return {version:1,contentHash:HASH,levels:ds.map((d,i)=>({levelId:d.context.config.levelId,catalogHash:CATALOG,registry:worlds[i].snapshot().registry,history:worlds[i].generationOrigins()}))};}
function actual(){
  const ds=[data('A'),data('B')],worlds=ds.map(d=>launch(d)),[a,b]=worlds;
  programSpawn(a);a.destroy(ref(1,1));
  a.spawn({nodes:rawTree(),parent:a.reference('anchor')});a.destroy(ref(2,1));
  const gone=a.spawn({nodes:rawTree(),parent:null});a.destroy(gone.rootRef);
  a.destroy(programSpawn(a));a.spawn({nodes:rawTree(),parent:null});a.destroy(a.reference('removed'));programSpawn(b);
  return {ds,worlds,b:basisFor(ds),c:captureWorlds(ds,worlds),dispose(){worlds.forEach(w=>w.dispose());}};
}
function rejectChanges(kind,mutations){
  const f=actual();
  try{
    const token=api.createBasis(f.b),valid=kind==='capture'?clone(f.c):fromCapture(f.c),run=q=>kind==='capture'?api.prepareCaptured(token,q,TARGET):api.prepare(token,q,TARGET);
    const accepted=run(valid),before=clone(accepted.projection);
    for(const mutate of mutations){const bad=clone(valid);mutate(bad);const original=clone(bad);assert.throws(()=>run(bad));assert.deepEqual(bad,original);assert.deepEqual(accepted.projection,before);}
    assert.deepEqual(run(valid).projection,before);
  }finally{f.dispose();}
}

test('actual mixed program and raw history prepares a v2 candidate without changing the running worlds',()=>{
  const f=actual();
  try{
    const before=f.worlds.map(w=>w.snapshot()),input=clone(f.c),prepared=api.prepareCaptured(api.createBasis(f.b),f.c,TARGET);
    assert.deepEqual(prepared.projection,remapped(fromCapture(input)));assert.deepEqual(f.c,input);assert.deepEqual(f.worlds.map(w=>w.snapshot()),before);freezeTree(prepared.projection);assert.ok(Object.isFrozen(prepared));
    assert.deepEqual(prepared.lookupGeneration('A',1),{generation:1,kind:'program',programId:'tree',nodes:authoredNodes()});
    assert.deepEqual(prepared.lookupGeneration('A',2),{generation:2,kind:'raw',nodes:rawTree()});
    for(const node of prepared.lookupGeneration('A',2).nodes)assert.equal(Object.hasOwn(node,'id'),false);
    assert.equal(Object.hasOwn(prepared.projection.levels[0],'history'),false);
  }finally{f.dispose();}
});

test('captured raw child holes, whole deletions, recreation and cross-level identities never alias',()=>{
  const f=actual();
  try{
    const prepared=api.prepareCaptured(api.createBasis(f.b),f.c,TARGET);
    for(const [reference,want] of [[ref(1),'live'],[ref(1,1),'dead'],[ref(2),'live'],[ref(2,1),'dead'],[ref(2,2),'live'],[ref(3),'dead'],[ref(3,2),'dead'],[ref(4),'dead'],[ref(5),'live'],[ref(1,1,'B'),'live']]){
      assert.equal(prepared.classifyReference(reference),want);assert.deepEqual(prepared.remapReference(reference),{...reference,session:TARGET});
    }
    const removed={session:SOURCE,levelId:'A',actorId:'removed',generation:0};assert.equal(prepared.classifyReference(removed),'dead');
    assert.equal(prepared.projection.levels[0].registry.actors.find(a=>a.id===generated(2)).parentId,'anchor');
    assert.equal(Object.hasOwn(prepared.lookupGeneration('A',2).nodes[0],'parentIndex'),false);
    for(const bad of [ref(2,3),{...ref(2),actorId:'rt_2_00'},ref(2,0,'missing'),{...ref(2),generation:3},ref(MAX)])assert.throws(()=>prepared.remapReference(bad));
    const foreign={session:'older',levelId:'elsewhere',actorId:'unknown',generation:MAX};assert.equal(prepared.classifyReference(foreign),'foreign-dead');assert.deepEqual(prepared.remapReference(foreign),foreign);
    assert.throws(()=>prepared.remapReference({...foreign,session:TARGET}));assert.equal(prepared.remapReference(null),null);
  }finally{f.dispose();}
});

test('actual deleted seed collisions explain gaps using the next raw or program graph size',()=>{
  for(const kind of ['raw','program']){
    const d=data('A',['rt_1_0','rt_2_2']),w=launch(d);
    try{
      for(const id of ['rt_1_0','rt_2_2'])w.destroy(w.reference(id));
      const result=kind==='raw'?w.spawn({nodes:rawTree(),parent:null}).rootRef:programSpawn(w);assert.equal(result.generation,3);
      const c=captureWorlds([d],[w]),token=api.createBasis(basisFor([d])),prepared=api.prepareCaptured(token,c,TARGET);
      assert.equal(prepared.lookupGeneration('A',3).kind,kind);assert.equal(prepared.lookupGeneration('A',1),null);
      for(const generation of [1,2]){
        const bad=clone(c);bad.levels[0].history.generations.unshift({generation,kind:'raw',nodes:rawTree()});
        // Direct v2 makes no complete-history claim: even there a deleted
        // authored root or child ID must forbid this fabricated generation.
        assert.throws(()=>api.prepare(token,fromCapture(bad),TARGET));assert.throws(()=>api.prepareCaptured(token,bad,TARGET));
      }
    }finally{w.dispose();}
  }
});

test('direct v2 witnesses may be sparse but captured complete history must explain every allocation',()=>{
  const b=basis(),p=projection(b),l=p.levels[0];l.registry.nextGeneration=5;l.generations=[{generation:4,kind:'raw',nodes:rawNodes(1)}];const token=api.createBasis(b);
  assert.equal(api.prepare(token,p,TARGET).classifyReference(ref(4)),'dead');assert.throws(()=>api.prepareCaptured(token,captured(p),TARGET));
  l.generations.unshift({generation:1,kind:'program',programId:'tree'});assert.throws(()=>api.prepareCaptured(token,captured(p),TARGET));
  const seeded=basis();seeded.levels[0].seeds=[{id:'rt_1_2',prototypeId:'plain',active:false}];const q=projection(seeded);q.levels[0].registry.actors=[];q.levels[0].registry.nextGeneration=3;q.levels[0].generations=[{generation:2,kind:'raw',nodes:rawNodes(2)}];
  assert.throws(()=>api.prepareCaptured(api.createBasis(seeded),captured(q),TARGET));
  q.levels[0].generations[0].nodes=rawNodes(3);assert.doesNotThrow(()=>api.prepareCaptured(api.createBasis(seeded),captured(q),TARGET));
});

test('legacy visit restore and a genuine exhausted runtime ledger cannot claim complete captured history',()=>{
  const d=data('A',[]),first=launch(d);let restored;
  try{
    first.destroy(programSpawn(first));const visit=first.visitSnapshot();restored=launch(d,visit);
    const c=captureWorlds([d],[restored]);assert.equal(c.levels[0].history.initialNextGeneration,2);assert.equal(c.levels[0].history.complete,false);
    assert.throws(()=>api.prepareCaptured(api.createBasis(basisFor([d])),c,TARGET));
    const single=restored.validateActions([{type:'spawnProgram',programId:'tree',bindings:{actors:{},variables:{},signals:{},portals:{}},result:'level:held'}]);
    // Use a fresh world for a genuine overflow; the restored prefix must not be
    // the reason for the overflow assertion below.
    const fresh=launch(d);
    try{
      for(let i=0;i<4097;i++){fresh.dispatch(single);fresh.destroy(fresh.snapshot().logic.variables['level:held']);}
      const overflow=captureWorlds([d],[fresh]);assert.equal(overflow.levels[0].history.initialNextGeneration,1);assert.equal(overflow.levels[0].history.omittedFromGeneration,4097);assert.equal(overflow.levels[0].registry.nextGeneration,4098);
      assert.throws(()=>api.prepareCaptured(api.createBasis(basisFor([d])),overflow,TARGET));
    }finally{fresh.dispose();}
  }finally{restored?.dispose();first.dispose();}
});

test('captured metadata, source sessions, counters and complete-history flags are checked atomically',()=>{
  rejectChanges('capture',[
    c=>c.version=2,c=>c.contentHash='c'.repeat(64),c=>c.levels[0].catalogHash='c'.repeat(64),c=>c.levels[1].registry.session='other',c=>c.levels[0].history.session='other',c=>c.levels[0].history.levelId='B',
    c=>c.levels[0].history.version=2,c=>c.levels[0].history.complete=false,c=>c.levels[0].history.initialNextGeneration=2,c=>c.levels[0].history.omittedFromGeneration=6,
    c=>c.levels[0].history.nextGeneration++,c=>c.levels[0].registry.nextGeneration++,c=>{c.levels[0].history.nextGeneration++;c.levels[0].registry.nextGeneration++;},
    c=>c.levels[0].history.generations.reverse(),c=>c.levels[0].history.generations.splice(1,1),c=>c.levels[0].history.generations.push(clone(c.levels[0].history.generations[0])),
    c=>c.levels[0].history.generations=[],c=>c.levels.push(clone(c.levels[0])),c=>c.levels=[]
  ]);
});

test('empty actual history requires nextGeneration1 and captured levels derive exactly one source session',()=>{
  const b=basis([level('A'),level('B')]),p=projection(b),c=captured(p),token=api.createBasis(b);
  assert.deepEqual(api.prepareCaptured(token,c,TARGET).projection,remapped(p));
  assert.throws(()=>api.prepareCaptured(token,c,SOURCE));
  const unknown=clone(c);unknown.levels[0].history.nextGeneration=2;unknown.levels[0].registry.nextGeneration=2;assert.throws(()=>api.prepareCaptured(token,unknown,TARGET));
  const mismatched=clone(c);mismatched.levels[1].registry.session='other';mismatched.levels[1].history.session='other';assert.throws(()=>api.prepareCaptured(token,mismatched,TARGET));
  const partial={...c,levels:c.levels.slice(0,1)};assert.doesNotThrow(()=>api.prepareCaptured(token,partial,TARGET));
  const empty={...p,levels:[]};assert.deepEqual(api.prepare(token,empty,TARGET).projection,remapped(empty));
});

test('raw graphs accept256 nodes, forward parents and depth32 but reject malformed topology and unknown prototypes',()=>{
  const b=basis(),token=api.createBasis(b);
  for(const nodes of [rawNodes(256),[{prototypeId:'plain'},{prototypeId:'marked',parentIndex:2},{prototypeId:'plain',parentIndex:0}],Array.from({length:32},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:i-1}:{})}))]){
    const registry=VibeActors.create(config(b.levels[0]));registry.commit(registry.planSpawn({nodes,parent:null}));const p=projection(b);p.levels[0].registry=clone(registry.snapshot());p.levels[0].generations=[{generation:1,kind:'raw',nodes}];
    assert.deepEqual(api.prepare(token,p,TARGET).lookupGeneration('A',1),{generation:1,kind:'raw',nodes});assert.doesNotThrow(()=>api.prepareCaptured(token,captured(p),TARGET));
  }
  for(const nodes of [[],rawNodes(257),[{prototypeId:'missing'}],[{prototypeId:'plain',parentIndex:0}],[{prototypeId:'plain'},{prototypeId:'plain'}],[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:1}],
    [{prototypeId:'plain'},{prototypeId:'plain',parentIndex:2},{prototypeId:'plain',parentIndex:1}],Array.from({length:33},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:i-1}:{})}))]){
    const p=projection(b);p.levels[0].registry.nextGeneration=2;p.levels[0].generations=[{generation:1,kind:'raw',nodes}];assert.throws(()=>api.prepare(token,p,TARGET));
  }
});

test('raw witnesses bind canonical ordinals, prototypes and internal parents to the actual live forest',()=>{
  rejectChanges('projection',[
    p=>p.levels[0].generations.splice(1,1),p=>p.levels[0].generations.push(clone(p.levels[0].generations[1])),
    p=>p.levels[0].generations[1].nodes[2].prototypeId='marked',p=>p.levels[0].generations[1].nodes[2].parentIndex=1,
    p=>p.levels[0].registry.actors.find(a=>a.id===generated(2,2)).id='rt_2_02',p=>p.levels[0].registry.actors.find(a=>a.id===generated(2,2)).id=generated(2,3),
    p=>p.levels[0].registry.actors=p.levels[0].registry.actors.filter(a=>a.id!==generated(2)),p=>p.levels[0].registry.nextGeneration=5
  ]);
});

test('versioned witness schemas cannot be mixed and v1 lookup retains its established untagged shape',()=>{
  const b=basis(),p=projection(b);p.version=1;p.levels[0].registry.nextGeneration=2;p.levels[0].generations=[{generation:1,programId:'tree'}];const token=api.createBasis(b);
  assert.deepEqual(api.prepare(token,p,TARGET).lookupGeneration('A',1),{generation:1,programId:'tree',nodes:authoredNodes()});
  for(const witness of [{generation:1,kind:'program',programId:'tree'},{generation:1,kind:'raw',nodes:rawNodes(1)}]){const bad=clone(p);bad.levels[0].generations=[witness];assert.throws(()=>api.prepare(token,bad,TARGET));}
  p.version=2;assert.throws(()=>api.prepare(token,p,TARGET));
  for(const witness of [{generation:1,kind:'raw',programId:'tree',nodes:rawNodes(1)},{generation:1,kind:'program',programId:'tree',nodes:rawNodes(1)},{generation:1,kind:'raw',nodes:[{id:'invented',prototypeId:'plain'}]},{generation:1,kind:'unknown',nodes:rawNodes(1)}]){p.levels[0].generations=[witness];assert.throws(()=>api.prepare(token,p,TARGET));}
});

test('captured arrays and metadata are strict JSON data without invoking accessors or inherited array methods',()=>{
  const b=basis(),token=api.createBasis(b),good=captured(projection(b));
  for(const mutate of [c=>c.extra=true,c=>c.sourceSession=SOURCE,c=>c.levels[0].extra=true,c=>c.levels[0].history.extra=true,c=>delete c.levels[0].history.complete,c=>c.levels.length++,c=>c.levels[0].history.generations.length++,c=>Object.defineProperty(c,'hidden',{value:true}),c=>{c[Symbol('extra')]=1;},c=>Object.setPrototypeOf(c,{})]){
    const bad=clone(good);mutate(bad);assert.throws(()=>api.prepareCaptured(token,bad,TARGET));
  }
  let invoked=0;const accessor=clone(good);Object.defineProperty(accessor.levels[0].history,'complete',{enumerable:true,get(){invoked++;return true;}});assert.throws(()=>api.prepareCaptured(token,accessor,TARGET));
  const inherited=clone(good),prototype=Object.create(Array.prototype);Object.defineProperty(prototype,'map',{get(){invoked++;return Array.prototype.map;}});Object.defineProperty(prototype,Symbol.iterator,{get(){invoked++;return Array.prototype[Symbol.iterator];}});Object.setPrototypeOf(inherited.levels,prototype);assert.throws(()=>api.prepareCaptured(token,inherited,TARGET));assert.equal(invoked,0);
  assert.doesNotThrow(()=>api.prepareCaptured(token,good,TARGET));
});

test('capture owns basis and history data, freezes all returned raw nodes and leaves previous candidates intact after failure',()=>{
  const f=actual();
  try{
    const b=clone(f.b),c=clone(f.c),saved=clone(c),token=api.createBasis(b);b.levels[0].programs[0].nodes[0].prototypeId='changed';
    const prepared=api.prepareCaptured(token,c,TARGET),snapshot=clone(prepared.projection);freezeTree(prepared.lookupGeneration('A',2));
    c.levels[0].history.generations[1].nodes[0].prototypeId='changed';c.levels[0].registry.actors.length=0;
    assert.deepEqual(prepared.projection,snapshot);assert.deepEqual(prepared.lookupGeneration('A',2).nodes,rawTree());
    assert.throws(()=>{prepared.lookupGeneration('A',2).nodes[0].prototypeId='changed';},TypeError);
    assert.throws(()=>api.prepareCaptured(token,c,'next'));assert.deepEqual(prepared.projection,snapshot);assert.deepEqual(api.prepareCaptured(token,saved,'next').projection,remapped(fromCapture(saved),'next'));
    assert.throws(()=>api.prepareCaptured({},saved,TARGET));assert.throws(()=>api.prepareCaptured(clone(token),saved,TARGET));
  }finally{f.dispose();}
});

test('MAX-1 remains a conditional raw witness while impossible complete-history gaps reject without iterating to MAX',()=>{
  const b=basis(),p=projection(b);p.levels[0].registry.nextGeneration=MAX;p.levels[0].generations=[{generation:MAX-1,kind:'raw',nodes:rawNodes(1)}];const token=api.createBasis(b);
  assert.equal(api.prepare(token,p,TARGET).classifyReference(ref(MAX-1)),'dead');
  const code=`require('./web/runtime/actors.js');require('./web/runtime/checkpoint_identity.js');const assert=require('node:assert/strict');assert.throws(()=>VibeCheckpointIdentity.prepareCaptured(VibeCheckpointIdentity.createBasis(${JSON.stringify(b)}),${JSON.stringify(captured(p))},'restored'));`;
  const result=spawnSync(process.execPath,['-e',code],{cwd:require('node:path').resolve(__dirname,'..'),encoding:'utf8',timeout:5000});assert.equal(result.error,undefined);assert.equal(result.status,0,result.stderr);
  for(const change of [q=>q.levels[0].generations[0].generation=MAX,q=>q.levels[0].generations[0].generation=1.5,q=>q.levels[0].registry.nextGeneration=MAX+1]){const bad=clone(p);change(bad);assert.throws(()=>api.prepare(token,bad,TARGET));}
});

test('raw node budgets accept16384 per level and65536 total and reject either overflow independently',()=>{
  const b=basis(Array.from({length:5},(_,i)=>level('L'+i))),p=projection(b);
  for(const l of p.levels.slice(0,4)){l.registry.nextGeneration=257;l.generations=Array.from({length:256},(_,i)=>({generation:i+1,kind:'raw',nodes:rawNodes(64)}));}
  const token=api.createBasis(b);assert.doesNotThrow(()=>api.prepare(token,p,TARGET));assert.doesNotThrow(()=>api.prepareCaptured(token,captured(p),TARGET));
  const per=clone(p);for(const l of per.levels.slice(1)){l.generations=[];l.registry.nextGeneration=1;}per.levels[0].generations[255].nodes.push({prototypeId:'plain',parentIndex:0});assert.throws(()=>api.prepare(token,per,TARGET));assert.throws(()=>api.prepareCaptured(token,captured(per),TARGET));
  const total=clone(p);total.levels[4].registry.nextGeneration=2;total.levels[4].generations=[{generation:1,kind:'raw',nodes:rawNodes(1)}];assert.throws(()=>api.prepare(token,total,TARGET));assert.throws(()=>api.prepareCaptured(token,captured(total),TARGET));
});

test('v2 retains generation witness count and captured level count limits independently of raw-node budgets',()=>{
  const b=basis(Array.from({length:5},(_,i)=>level('L'+i))),p=projection(b);
  for(const l of p.levels.slice(0,4)){l.registry.nextGeneration=4097;l.generations=Array.from({length:4096},(_,i)=>({generation:i+1,kind:'program',programId:'tree'}));}
  const token=api.createBasis(b);assert.doesNotThrow(()=>api.prepareCaptured(token,captured(p),TARGET));
  const per=clone(p);for(const l of per.levels.slice(1)){l.generations=[];l.registry.nextGeneration=1;}per.levels[0].registry.nextGeneration++;per.levels[0].generations.push({generation:4097,kind:'program',programId:'tree'});assert.throws(()=>api.prepare(token,per,TARGET));
  const total=clone(p);total.levels[4].registry.nextGeneration=2;total.levels[4].generations=[{generation:1,kind:'program',programId:'tree'}];assert.throws(()=>api.prepareCaptured(token,captured(total),TARGET));
  const many=basis(Array.from({length:256},(_,i)=>level('level'+i))),c=captured(projection(many)),manyToken=api.createBasis(many);assert.equal(api.prepareCaptured(manyToken,c,TARGET).projection.levels.length,256);c.levels.push(clone(c.levels[0]));assert.throws(()=>api.prepareCaptured(manyToken,c,TARGET));
});

function nearByteLimit(kind){
  const id=i=>'s'+i.toString(36).padStart(63,'0'),prototypeId='p'.repeat(64),seeds=Array.from({length:256},(_,i)=>({id:id(i),prototypeId,active:false,...(i?{parentId:id(0)}:{})}));
  const b=basis(Array.from({length:256},(_,i)=>({levelId:'L'+String(i).padStart(3,'0'),catalogHash:CATALOG,prototypes:[{id:prototypeId,controller:false}],seeds,programs:[]})));
  const full=projection(b);full.sourceSession='s';for(const l of full.levels)l.registry.session='s';
  const all=kind==='capture'?captured(full):full;if(kind==='capture')for(const l of all.levels)l.history.session='s';
  const q={...all,levels:[]},max=16*1024*1024;let size=Buffer.byteLength(JSON.stringify(q)),overflow;
  for(const l of all.levels){const next=Buffer.byteLength(JSON.stringify(l))+(q.levels.length?1:0);if(size+next<=max){q.levels.push(l);size+=next;continue;}overflow=clone(l);while(l.registry.actors.length&&size+Buffer.byteLength(JSON.stringify(l))+1>max)l.registry.actors.pop();if(l.registry.actors.length)q.levels.push(l);break;}
  assert.ok(overflow);assert.ok(Buffer.byteLength(JSON.stringify(q))<=max);const tooLarge={...q,levels:[...q.levels.slice(0,-1),overflow]};assert.ok(Buffer.byteLength(JSON.stringify(tooLarge))>max);return {b,q,tooLarge};
}
test('captured input has its own16MiB byte limit before conversion to the smaller v2 projection',()=>{
  const {b,q,tooLarge}=nearByteLimit('capture'),token=api.createBasis(b);assert.doesNotThrow(()=>api.prepareCaptured(token,q,'t'));assert.throws(()=>api.prepareCaptured(token,tooLarge,'t'));
});
test('direct v2 input and session-expanded output independently enforce16MiB',()=>{
  const {b,q,tooLarge}=nearByteLimit('projection'),token=api.createBasis(b),max=16*1024*1024;
  assert.ok(Buffer.byteLength(JSON.stringify(q))+(q.levels.length+1)*63>max);assert.doesNotThrow(()=>api.prepare(token,q,'t'));assert.throws(()=>api.prepare(token,tooLarge,'t'));assert.throws(()=>api.prepare(token,q,'t'.repeat(64)));
});
