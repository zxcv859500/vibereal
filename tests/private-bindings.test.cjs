'use strict';
// Pure private-address preparation plus a real nested runtime binding fixture.
// No variable-value inventory, VM restore, slot or transport integration.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','runtime/checkpoint_identity'])require('../web/'+file+'.js');
const api=VibeCheckpointIdentity,clone=structuredClone,json=v=>JSON.parse(JSON.stringify(v));
const HASH='a'.repeat(64),CAT='b'.repeat(64),SOURCE='source',TARGET='restored';
const ref=(generation,index=0,levelId='A',session=SOURCE)=>({session,levelId,actorId:'rt_'+generation.toString(36)+'_'+index.toString(36),generation});
const nodes=()=>[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0}];
const variable=(id,type='number',scope='level',extra={})=>({id,type,scope,...extra});
const input=(id,type='number',extra={})=>({id,type,...extra});
const context=()=>({variables:[],signals:[],implicitSignals:[]});
const pdecl=id=>({id,...context(),inputs:{variables:[],signals:[]}});
function makeBasis(levelIDs=['A','B'],programIDs=['owner','other','consumer']){
  return {contentHash:HASH,levels:levelIDs.map(levelId=>({levelId,catalogHash:CAT,prototypes:[{id:'plain',controller:false}],seeds:[{id:'seed',prototypeId:'plain',active:false},{id:'deadSeed',prototypeId:'plain',active:false}],programs:programIDs.map(id=>({id,nodes:nodes()}))}))};
}
function declarations(b){return {version:1,contentHash:HASH,levels:b.levels.map(l=>({levelId:l.levelId,catalogHash:CAT,world:context(),programs:l.programs.map(p=>pdecl(p.id))}))};}
function cfg(l){return {session:SOURCE,levelId:l.levelId,catalog:l.prototypes,actors:l.seeds};}
function spawn(registry,p){return registry.commit(registry.planSpawn({nodes:p.nodes.map(({id,...n})=>n),parent:null}));}
function fixture(version=2){
  const b=makeBasis(),d=declarations(b),registries=b.levels.map(l=>VibeActors.create(cfg(l))),a=registries[0];
  const owner=spawn(a,b.levels[0].programs[0]),consumer=spawn(a,b.levels[0].programs[2]);
  spawn(a,b.levels[0].programs[0]);const other=spawn(a,b.levels[0].programs[1]);a.commit(a.planDestroy(owner.rootRef));a.commit(a.planDestroy(other.rootRef));a.commit(a.planDestroy(a.reference('deadSeed')));a.commit(a.planSetActive(consumer.rootRef,false));spawn(registries[1],b.levels[1].programs[0]);
  for(const l of d.levels){
    l.world.variables=[variable('n','number','game'),variable('n'),variable('n','number','entity',{owner:'seed'}),variable('n','number','entity',{owner:'deadSeed'}),variable('choice','string','level',{options:['red','blue']})];
    l.world.signals=[{name:'typed',type:'number'},{name:'overlap',type:'boolean'}];l.world.implicitSignals=['ping','binding:literal','overlap'];
    const o=l.programs.find(p=>p.id==='owner');o.variables=[variable('n'),variable('n','number','entity',{owner:'child'}),variable('choice','string','level',{options:['red','blue']})];o.signals=[{name:'typed',type:'number'}];o.implicitSignals=['ping'];
    const c=l.programs.find(p=>p.id==='consumer');c.inputs={variables:[input('n'),input('choice','string',{options:['red','blue']})],signals:[input('ping','none'),input('typed','number')]};
  }
  const generations=[[{generation:1,kind:'program',programId:'owner'},{generation:2,kind:'program',programId:'consumer'},{generation:3,kind:'raw',nodes:nodes().map(({id,...n})=>n)},{generation:4,kind:'program',programId:'other'}],[{generation:1,kind:'program',programId:'owner'}]];
  const p={version,sourceSession:SOURCE,contentHash:HASH,levels:b.levels.map((l,i)=>({levelId:l.levelId,catalogHash:CAT,registry:clone(registries[i].snapshot()),generations:generations[i]}))};
  if(version===1)for(const l of p.levels){l.registry.actors=l.registry.actors.filter(a=>a.generation!==3);l.generations=l.generations.filter(g=>g.kind==='program').map(({kind,...g})=>g);}
  return {b,d,p,root:consumer.rootRef,bindings:{variables:{n:{instance:owner.rootRef,key:'level:n'},choice:{instance:owner.rootRef,key:'level:choice'}},signals:{ping:{instance:owner.rootRef,name:'ping'},typed:{instance:owner.rootRef,name:'typed'}}}};
}
function prepared(f){const identity=api.createBasis(f.b);return {identity,bindings:api.createBindingBasis(identity,f.d),candidate:api.prepare(identity,f.p,TARGET)};}
function run(f,t=prepared(f),bindings=f.bindings,root=f.root){return api.preparePrivateBindings(t.bindings,t.candidate,root,bindings);}
function frozen(v){if(v&&typeof v==='object'){assert.ok(Object.isFrozen(v));for(const x of Object.values(v))frozen(x);}}
function remapBindings(bindings){const out=clone(bindings);for(const values of Object.values(out))for(const address of Object.values(values))if(address.instance)address.instance.session=TARGET;return out;}

test('authentic v1 and v2 candidates preserve existing visible shapes and validate inactive live consumers',()=>{
  for(const version of [1,2]){
    const f=fixture(version),t=prepared(f),before=clone(f);
    assert.deepEqual(Object.keys(t.candidate).sort(),['classifyReference','lookupGeneration','projection','remapReference']);assert.equal(t.candidate.projection.version,version);
    assert.deepEqual(Object.keys(t.candidate.lookupGeneration('A',1)).sort(),version===1?['generation','nodes','programId']:['generation','kind','nodes','programId']);
    assert.equal(t.candidate.classifyReference(f.root),'live');assert.equal(f.p.levels[0].registry.actors.find(a=>a.id===f.root.actorId).active,false);
    assert.deepEqual(json(run(f,t)),remapBindings(f.bindings));assert.deepEqual(f,before);frozen(run(f,t));assert.deepEqual(Object.keys(t.bindings),[]);assert.ok(Object.isFrozen(t.bindings));
  }
});

test('forged tokens and candidates or an equivalent distinct identity basis reject without invoking caller code',()=>{
  const f=fixture(),t=prepared(f),other=prepared(f);let invoked=0;
  const fake={classifyReference(){invoked++;return 'live';},remapReference(v){invoked++;return v;},lookupGeneration(){invoked++;return {programId:'consumer'};}};
  Object.defineProperty(fake,'projection',{get(){invoked++;return t.candidate.projection;}});
  const proxy=new Proxy(t.candidate,{get(){invoked++;throw new Error('must not inspect proxy');}});
  for(const candidate of [{},fake,proxy,{...t.candidate},other.candidate])assert.throws(()=>api.preparePrivateBindings(t.bindings,candidate,f.root,f.bindings));
  for(const token of [{},clone(t.bindings),other.bindings])assert.throws(()=>api.preparePrivateBindings(token,t.candidate,f.root,f.bindings));
  assert.throws(()=>api.createBindingBasis({},f.d));assert.throws(()=>api.createBindingBasis(clone(t.identity),f.d));assert.equal(invoked,0);assert.doesNotThrow(()=>run(f,t));
});

function actualNested(){
  const empty=()=>({version:7,variables:[],rules:[],functions:[],signals:[]});
  const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
  const binds=()=>({actors:{},variables:{},signals:{},portals:{}});
  const program=id=>({id,nodes:[{id:'root',prototypeId:'plain'}],inputs:{actors:[],variables:[],signals:[],portals:[]},logic:empty()});
  const child=program('child'),middle=program('middle'),parent=program('parent');
  for(const p of [middle,child]){p.inputs.variables=[{id:'counter',name:'Counter',type:'number'}];p.inputs.signals=[{id:'done',name:'Done',type:'none'}];}
  const create=(id,variables={},signals={})=>({type:'spawnProgram',programId:id,bindings:{...binds(),variables,signals}});
  child.logic.rules=[rule('start',[{type:'add',variable:'binding:counter',value:1},{type:'emit',name:'binding:done'}])];
  middle.logic.rules=[rule('start',[create('child',{counter:'binding:counter'},{done:'binding:done'})])];
  parent.logic.variables=[{id:'hp',name:'HP',scope:'level',type:'number',initial:0}];
  parent.logic.rules=[rule('start',[create('middle',{counter:'level:hp'},{done:'pong'})]),rule('pong',[{type:'add',variable:'level:hp',value:3}],{type:'signal',name:'pong'})];
  parent.logic.functions=[{id:'unused',name:'Unused',parameters:[],locals:[],returnType:'void',actions:[{type:'emit',name:'unusedSignal'}]}];
  const source={version:10,name:'Private nested bindings',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[]},prototypes=[{id:'plain',object:{id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}}}];
  const logic=empty();logic.rules=[rule('start',[create('parent')])];const checked=VibeRuntimePrograms.validate({version:2,logic,projectFunctions:[],programs:[parent,middle,child]},[],prototypes);
  const r=VibeSimulation.create({...source,logic:checked.logic},[],[],{config:{session:SOURCE,levelId:'A',catalog:[{id:'plain',controller:false}],actors:[]},prototypes,programs:checked.programs});
  function declarationsFor(logic){
    const implicit=new Set();function walk(v){if(!v||typeof v!=='object')return;if(v.type==='emit')implicit.add(v.name);if(v.type==='spawnProgram')for(const name of Object.values(v.bindings?.signals||{}))implicit.add(name);if(v.event?.type==='signal')implicit.add(v.event.name);for(const child of Object.values(v))if(child&&typeof child==='object')walk(child);}walk(logic);
    return {variables:logic.variables.map(({id,type,scope,owner,options})=>({id,type,scope,...(owner?{owner}:{}),...(options?{options}:{})})),signals:logic.signals.map(({name,type})=>({name,type})),implicitSignals:[...implicit]};
  }
  const b={contentHash:HASH,levels:[{levelId:'A',catalogHash:CAT,prototypes:[{id:'plain',controller:false}],seeds:[],programs:checked.programs.map(({id,nodes})=>({id,nodes}))}]};
  const d={version:1,contentHash:HASH,levels:[{levelId:'A',catalogHash:CAT,world:declarationsFor(checked.logic),programs:checked.programs.map(p=>({id:p.id,...declarationsFor(p.logic),inputs:{variables:p.inputs.variables.map(({id,type,options})=>({id,type,...(options?{options}:{})})),signals:p.inputs.signals.map(({id,type})=>({id,type}))}}))}]};
  return {r,b,d};
}
test('actual parent to middle to child forwarding keeps canonical private bindings after the parent is deleted',()=>{
  const {r,b,d}=actualNested();
  try{
    const parent=r.snapshot().logic.instances.find(i=>i.programId==='parent');assert.equal(parent.variables['level:hp'],4);r.destroy(parent.root);
    const list=r.snapshot().logic.instances;assert.deepEqual(list.map(i=>i.programId),['middle','child']);
    const identity=api.createBasis(b),token=api.createBindingBasis(identity,d),candidate=api.prepareCaptured(identity,{version:1,contentHash:HASH,levels:[{levelId:'A',catalogHash:CAT,registry:r.snapshot().registry,history:r.generationOrigins()}]},TARGET),before=r.snapshot();
    for(const item of list){
      const input={variables:item.bindings.variables,signals:item.bindings.signals};assert.deepEqual(input.variables.counter,{instance:parent.root,key:'level:hp'});assert.deepEqual(input.signals.done,{instance:parent.root,name:'pong'});
      assert.deepEqual(json(api.preparePrivateBindings(token,candidate,item.root,input)),remapBindings(input));
      const unused=clone(input);unused.signals.done.name='unusedSignal';assert.doesNotThrow(()=>api.preparePrivateBindings(token,candidate,item.root,unused));
    }
    assert.deepEqual(r.snapshot(),before);assert.equal(candidate.classifyReference(parent.root),'dead');
  }finally{r.dispose();}
});

test('dead owner program, variable key, type and ordered string options still constrain bindings',()=>{
  const f=fixture(),t=prepared(f);
  const changed=clone(f.p);changed.levels[0].generations[0].programId='other';const wrongProgram=api.prepare(t.identity,changed,TARGET);assert.throws(()=>api.preparePrivateBindings(t.bindings,wrongProgram,f.root,f.bindings));
  for(const key of ['level:missing','game:n','entity:root:n','local:n','binding:n']){const bad=clone(f.bindings);bad.variables.n.key=key;assert.throws(()=>run(f,t,bad));}
  for(const change of [d=>d.levels[0].programs[0].variables[0].type='boolean',d=>d.levels[0].programs[0].variables[2].options.reverse(),d=>d.levels[0].programs[2].inputs.variables[1].options.reverse(),d=>d.levels[0].programs[0].variables[2].options=['red','green']]){
    const d=clone(f.d);change(d);const token=api.createBindingBasis(t.identity,d);assert.throws(()=>api.preparePrivateBindings(token,t.candidate,f.root,f.bindings));
  }
  assert.doesNotThrow(()=>run(f,t));
  const actorTyped=fixture();actorTyped.d.levels[0].programs[0].variables[0].type='actor';actorTyped.d.levels[0].programs[2].inputs.variables[0].type='actor';assert.deepEqual(json(run(actorTyped)),remapBindings(actorTyped.bindings));
});

test('world game level and deleted entity addresses and dead program entity-node addresses select exact declarations',()=>{
  const f=fixture(),t=prepared(f);
  for(const key of ['game:n','level:n','entity:seed:n','entity:deadSeed:n']){const b=clone(f.bindings);b.variables.n={instance:null,key};assert.deepEqual(json(run(f,t,b)),remapBindings(b));}
  const b=clone(f.bindings);b.variables.n.key='entity:child:n';assert.deepEqual(json(run(f,t,b)),remapBindings(b));
  assert.equal(t.candidate.classifyReference(ref(1,1)),'dead');assert.equal(t.candidate.classifyReference({session:SOURCE,levelId:'A',actorId:'deadSeed',generation:0}),'dead');
  for(const key of ['entity:missing:n','entity:rt_1_1:n']){b.variables.n.key=key;assert.throws(()=>run(f,t,b));}
});

test('implicit none and explicit typed signals preserve world literals and exclude program input aliases',()=>{
  const f=fixture();const owner=f.d.levels[0].programs[0];owner.inputs.signals=[input('alias','none')];owner.implicitSignals.push('binding:alias');const t=prepared(f);
  for(const name of ['ping','binding:literal']){const b=clone(f.bindings);b.signals.ping={instance:null,name};assert.deepEqual(json(run(f,t,b)),remapBindings(b));}
  for(const address of [{instance:ref(1),name:'binding:alias'},{instance:ref(1),name:'missing'},{instance:null,name:'typed'},{instance:null,name:'overlap'}]){const b=clone(f.bindings);b.signals.ping=address;assert.throws(()=>run(f,t,b));}
  const b=clone(f.bindings);b.signals.typed={instance:null,name:'typed'};assert.doesNotThrow(()=>run(f,t,b));
  const d=clone(f.d);d.levels[0].programs[2].inputs.signals[0].type='boolean';const token=api.createBindingBasis(t.identity,d);b.signals.ping={instance:null,name:'overlap'};assert.doesNotThrow(()=>api.preparePrivateBindings(token,t.candidate,f.root,b));
});

test('private owners reject foreign target-session cross-level seed raw and child addresses while ordinary foreign actor refs remain weak',()=>{
  const f=fixture(),t=prepared(f),seed={session:SOURCE,levelId:'A',actorId:'seed',generation:0};
  const foreign=ref(1,0,'A','older');assert.equal(t.candidate.classifyReference(foreign),'foreign-dead');
  for(const owner of [foreign,ref(1,0,'A',TARGET),ref(1,0,'B'),seed,ref(3),ref(1,1),ref(77)]){
    for(const group of ['variables','signals']){const b=clone(f.bindings);b[group][group==='variables'?'n':'ping'].instance=owner;assert.throws(()=>run(f,t,b));}
  }
  for(const consumer of [ref(1),ref(2,1),ref(3),seed,ref(2,0,'B'),ref(2,0,'A','older'),{...f.root,session:TARGET},null])assert.throws(()=>run(f,t,f.bindings,consumer));
});

test('declaration levels and programs must exactly match their branded identity basis including unused entries',()=>{
  const f=fixture(),identity=api.createBasis(f.b);
  for(const change of [d=>d.contentHash='c'.repeat(64),d=>d.levels[0].catalogHash='c'.repeat(64),d=>d.levels.pop(),d=>d.levels.push(clone(d.levels[0])),d=>d.levels[0].programs.splice(1,1),d=>d.levels[0].programs.push(pdecl('unknown')),d=>d.levels[0].programs[1].id='owner']){
    const bad=clone(f.d);change(bad);assert.throws(()=>api.createBindingBasis(identity,bad));
  }
  const partial=clone(f.p);partial.levels.pop();const candidate=api.prepare(identity,partial,TARGET),bindings=api.createBindingBasis(identity,f.d);assert.doesNotThrow(()=>api.preparePrivateBindings(bindings,candidate,f.root,f.bindings));
});

test('declaration schemas enforce scoped owners types options duplicate keys and combined input namespaces',()=>{
  const f=fixture(),identity=api.createBasis(f.b);
  for(const change of [
    d=>d.levels[0].world.variables.push(variable('n')),d=>d.levels[0].world.variables[2].owner='unknown',d=>delete d.levels[0].world.variables[2].owner,d=>d.levels[0].world.variables[0].owner='seed',
    d=>d.levels[0].programs[0].variables[0].scope='game',d=>d.levels[0].programs[0].variables[1].owner='seed',d=>d.levels[0].programs[0].variables[0].options=['x'],
    d=>d.levels[0].programs[0].variables[2].options=[],d=>d.levels[0].programs[0].variables[2].options=['x','x'],d=>d.levels[0].world.signals.push({name:'typed',type:'number'}),d=>d.levels[0].world.signals[0].type='none',
    d=>d.levels[0].programs[0].signals.push({name:'binding:illegal',type:'number'}),d=>d.levels[0].programs[0].implicitSignals.push('binding:unknown'),d=>d.levels[0].world.implicitSignals.push('ping'),
    d=>d.levels[0].programs[2].inputs.signals[0].id='n',d=>d.levels[0].programs[2].inputs.variables[0].type='none',d=>d.levels[0].programs[2].inputs.signals[0].options=['x']
  ]){const bad=clone(f.d);change(bad);assert.throws(()=>api.createBindingBasis(identity,bad));}
  assert.doesNotThrow(()=>api.createBindingBasis(identity,f.d));
});

test('absent string options normalize to empty while declared options retain order and exact spelling',()=>{
  const f=fixture();for(const l of f.d.levels){delete l.programs[0].variables[2].options;delete l.programs[2].inputs.variables[1].options;}assert.doesNotThrow(()=>run(f));
  for(const options of [['é','e\u0301'],['one','ONE']]){const g=fixture();g.d.levels[0].programs[0].variables[2].options=options;g.d.levels[0].programs[2].inputs.variables[1].options=clone(options);assert.doesNotThrow(()=>run(g));}
});

test('Unicode code-point limits and136-character entity keys preserve exact data without widening identity IDs',()=>{
  const f=fixture(),signal='😀'.repeat(80),option='😀'.repeat(160),owner='s'.repeat(64),id='v'.repeat(64),key='entity:'+owner+':'+id;
  assert.equal(key.length,136);f.b.levels[0].seeds.push({id:owner,prototypeId:'plain',active:false});f.d.levels[0].world.variables.push(variable(id,'number','entity',{owner}));
  f.d.levels[0].world.implicitSignals.push(signal);f.d.levels[0].programs[0].variables[2].options=[option];f.d.levels[0].programs[2].inputs.variables[1].options=[option];
  f.bindings.variables.n={instance:null,key};f.bindings.signals.ping={instance:null,name:signal};const t=prepared(f);assert.deepEqual(json(run(f,t)),remapBindings(f.bindings));
  const tooLong=clone(f.bindings);tooLong.variables.n.key+='x';assert.throws(()=>run(f,t,tooLong));
  for(const name of ['a'.repeat(81),'😀'.repeat(81),' ','\ud800']){const d=clone(f.d);d.levels[0].world.implicitSignals=[name];assert.throws(()=>api.createBindingBasis(t.identity,d));}
  for(const value of ['a'.repeat(161),'😀'.repeat(161),' ','\udfff']){const d=clone(f.d);d.levels[0].programs[0].variables[2].options=[value];assert.throws(()=>api.createBindingBasis(t.identity,d));}
  const forged=clone(f.root);forged.session='x'.repeat(65);assert.throws(()=>run(f,t,f.bindings,forged));
});

test('reserved-looking input IDs remain own data properties and cannot alter returned prototypes',()=>{
  const f=fixture(),consumer=f.d.levels[0].programs[2],ids=['__proto__','constructor','toString'];consumer.inputs={variables:ids.map(id=>input(id)),signals:ids.map((_,i)=>input('s'+i,'none'))};f.d.levels[0].world.implicitSignals.push(...ids);
  f.bindings={variables:Object.fromEntries(ids.map(id=>[id,{instance:ref(1),key:'level:n'}])),signals:Object.fromEntries(ids.map((name,i)=>['s'+i,{instance:null,name}]))};
  const output=run(f);assert.deepEqual(Object.keys(output.variables).sort(),ids);assert.ok(Object.hasOwn(output.variables,'__proto__'));assert.equal(output.variables.__proto__.instance.session,TARGET);assert.deepEqual(json(output),remapBindings(f.bindings));assert.equal(Object.hasOwn(Object.prototype,'instance'),false);
});

test('binding maps require exact input sets and final-field failure preserves input prior output and reusable tokens',()=>{
  const f=fixture(),t=prepared(f),before=clone(f.bindings),good=run(f,t),saved=json(good);
  for(const change of [b=>delete b.variables.n,b=>b.variables.extra={instance:null,key:'level:n'},b=>delete b.signals.ping,b=>b.signals.extra={instance:null,name:'ping'},b=>b.actors={},b=>b.variables.n.extra=true,b=>b.signals.typed.name='ping']){
    const bad=clone(before);change(bad);const copy=clone(bad);assert.throws(()=>run(f,t,bad));assert.deepEqual(bad,copy);assert.deepEqual(json(good),saved);assert.deepEqual(json(run(f,t)),saved);
  }
  assert.deepEqual(f.bindings,before);frozen(good);
  const empty=fixture();empty.d.levels[0].programs[2].inputs={variables:[],signals:[]};empty.bindings={variables:{},signals:{}};
  assert.deepEqual(json(run(empty)),empty.bindings);const et=prepared(empty);assert.throws(()=>run(empty,et,{variables:{}}));assert.throws(()=>run(empty,et,{}));
});

test('owned declaration and address snapshots resist caller mutation and expose only frozen prepared output',()=>{
  const f=fixture(),t=prepared(f),input=clone(f.bindings),output=run(f,t,input),saved=json(output);
  f.d.levels[0].programs[0].variables[0].type='boolean';f.d.levels[0].programs[2].inputs.variables.length=0;input.variables.n.instance.actorId='changed';input.signals.ping.name='changed';
  assert.deepEqual(json(output),saved);assert.deepEqual(json(run(f,t)),saved);assert.throws(()=>{output.variables.n.instance.session='changed';},TypeError);assert.throws(()=>{output.signals.ping.name='changed';},TypeError);frozen(output);
});

test('hostile declaration and binding JSON rejects holes symbols accessors cycles and custom prototypes without executing code',()=>{
  const f=fixture(),t=prepared(f);let calls=0;
  for(const mutate of [d=>d.levels.length++,d=>d.levels[0].world.variables.length++,d=>d.levels[0].programs[0].variables[2].options.length++,d=>d[Symbol('x')]=1,d=>Object.defineProperty(d,'extra',{value:true}),d=>Object.setPrototypeOf(d,{}),d=>d.levels[0].world.extra=d]){
    const d=clone(f.d);mutate(d);assert.throws(()=>api.createBindingBasis(t.identity,d));
  }
  const d=clone(f.d);Object.defineProperty(d.levels[0].world,'variables',{enumerable:true,get(){calls++;return [];}});assert.throws(()=>api.createBindingBasis(t.identity,d));
  const custom=clone(f.d),proto=Object.create(Array.prototype);Object.defineProperty(proto,Symbol.iterator,{get(){calls++;return Array.prototype[Symbol.iterator];}});Object.defineProperty(proto,'map',{get(){calls++;return Array.prototype.map;}});Object.setPrototypeOf(custom.levels,proto);assert.throws(()=>api.createBindingBasis(t.identity,custom));
  for(const mutate of [b=>b.variables[Symbol('x')]=1,b=>Object.setPrototypeOf(b.signals,{}),b=>b.variables.n.instance=b,b=>Object.defineProperty(b.variables.n,'key',{enumerable:true,get(){calls++;return 'level:n';}})]){const b=clone(f.bindings);mutate(b);assert.throws(()=>run(f,t,b));}
  assert.equal(calls,0);assert.doesNotThrow(()=>run(f,t));
});

test('variables128 declared signals32 options32 and combined private inputs32 accept their boundaries and reject the next entry',()=>{
  const f=fixture(),identity=api.createBasis(f.b),d=clone(f.d);d.levels[0].world.variables=Array.from({length:128},(_,i)=>variable('v'+i));d.levels[0].world.signals=Array.from({length:32},(_,i)=>({name:'s'+i,type:'number'}));d.levels[0].programs[0].variables[2].options=Array.from({length:32},(_,i)=>'option'+i);
  const c=d.levels[0].programs[2];c.inputs={variables:Array.from({length:16},(_,i)=>input('v'+i)),signals:Array.from({length:16},(_,i)=>input('s'+i,'none'))};assert.doesNotThrow(()=>api.createBindingBasis(identity,d));
  for(const change of [x=>x.levels[0].world.variables.push(variable('overflow')),x=>x.levels[0].world.signals.push({name:'overflow',type:'number'}),x=>x.levels[0].programs[0].variables[2].options.push('overflow'),x=>x.levels[0].programs[2].inputs.signals.push(input('overflow','none'))]){const bad=clone(d);change(bad);assert.throws(()=>api.createBindingBasis(identity,bad));}
});

test('effective signal budgets count unique local names and exclude valid program aliases',()=>{
  const b=makeBasis(['A'],Array.from({length:16},(_,i)=>'p'+i)),d=declarations(b),identity=api.createBasis(b),names=Array.from({length:4096},(_,i)=>'signal'+i);
  d.levels[0].world.implicitSignals=names;d.levels[0].world.signals=[{name:'signal0',type:'number'}];
  for(const p of d.levels[0].programs.slice(0,15)){p.inputs.signals=[input('alias','none')];p.implicitSignals=[...names,'binding:alias'];}
  const first=d.levels[0].programs[0];first.inputs.signals=Array.from({length:32},(_,i)=>input('alias'+i,'none'));first.implicitSignals=[...names,...first.inputs.signals.map(({id})=>'binding:'+id)];assert.equal(first.implicitSignals.length,4128);
  assert.doesNotThrow(()=>api.createBindingBasis(identity,d));
  const per=declarations(b);per.levels[0].world.implicitSignals=[...names,'overflow'];assert.throws(()=>api.createBindingBasis(identity,per));
  const total=clone(d);total.levels[0].programs[15].implicitSignals=['overflow'];assert.throws(()=>api.createBindingBasis(identity,total));
});

test('maximum legal binding signatures remain below64KiB while hostile oversized input is rejected',()=>{
  const f=fixture(),consumer=f.d.levels[0].programs[2],name='😀'.repeat(80);consumer.inputs={variables:[],signals:Array.from({length:32},(_,i)=>input('s'+i,'none'))};f.d.levels[0].world.implicitSignals.push(name);f.bindings={variables:{},signals:Object.fromEntries(consumer.inputs.signals.map(({id})=>[id,{instance:null,name}]))};
  const output=run(f);assert.equal(Object.keys(output.signals).length,32);assert.ok(Buffer.byteLength(JSON.stringify(output))<64*1024);
  const t=prepared(f),owner={session:'s'.repeat(64),levelId:'l'.repeat(64),actorId:'a'.repeat(64),generation:Number.MAX_SAFE_INTEGER},key='entity:'+'o'.repeat(64)+':'+'v'.repeat(64);
  const hostile={variables:Object.fromEntries(Array.from({length:64},(_,i)=>['v'+String(i).padStart(63,'0'),{instance:owner,key}])),signals:Object.fromEntries(Array.from({length:64},(_,i)=>['s'+String(i).padStart(63,'0'),{instance:owner,name}]))};
  assert.ok(Buffer.byteLength(JSON.stringify(hostile))>64*1024);assert.throws(()=>run(f,t,hostile));assert.doesNotThrow(()=>run(f,t));
});

test('declaration JSON accepts exactly32MiB and rejects one extra byte without crossing a field or count limit',()=>{
  const b=makeBasis(['A'],Array.from({length:13},(_,i)=>'p'+i)),d=declarations(b),max=32*1024*1024,contexts=[d.levels[0].world,...d.levels[0].programs];
  const option=(bytes,i)=>{const prefix=String(i).padStart(2,'0'),n=bytes-2,q=Math.floor(n/4),r=n%4;return prefix+'😀'.repeat(q)+['','a','é','€'][r];};
  const row=i=>variable('v'+i,'string','level',{options:Array.from({length:32},(_,j)=>option(634,j))});
  let size=Buffer.byteLength(JSON.stringify(d)),last;
  outer:for(const c of contexts)for(let i=0;i<128;i++){
    const v=row(i),comma=c.variables.length?1:0,bytes=Buffer.byteLength(JSON.stringify(v));
    if(size+comma+bytes<=max){c.variables.push(v);size+=comma+bytes;continue;}
    const target=max-size-comma;
    for(let n=1;n<=32;n++){
      const candidate=variable('v'+i,'string','level',{options:Array.from({length:n},(_,j)=>option(2,j))}),base=Buffer.byteLength(JSON.stringify(candidate)),extra=target-base;
      if(extra<0||extra>632*n)continue;
      let left=extra;candidate.options=candidate.options.map((_,j)=>{const take=Math.min(632,left);left-=take;return option(2+take,j);});assert.equal(left,0);assert.equal(Buffer.byteLength(JSON.stringify(candidate)),target);c.variables.push(candidate);last=candidate;break outer;
    }
    assert.fail('could not construct exact byte boundary');
  }
  assert.ok(last);assert.equal(Buffer.byteLength(JSON.stringify(d)),max);const identity=api.createBasis(b);assert.doesNotThrow(()=>api.createBindingBasis(identity,d));
  last.options[0]='é'+last.options[0].slice(1);assert.equal(Buffer.byteLength(JSON.stringify(d)),max+1);assert.throws(()=>api.createBindingBasis(identity,d));
});
