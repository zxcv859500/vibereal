'use strict';
// One explicitly selected variable map, with actual Simulation snapshots and
// current scalar-runtime parity. This is not a whole checkpoint or VM restore.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/value_types','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','runtime/checkpoint_identity'])require('../web/'+file+'.js');
const api=VibeCheckpointIdentity,clone=structuredClone,MAX=Number.MAX_SAFE_INTEGER;
const HASH='a'.repeat(64),CAT='b'.repeat(64),SOURCE='source',TARGET='restored';
const ref=(generation,index=0,levelId='A',session=SOURCE)=>({session,levelId,actorId:'rt_'+generation.toString(36)+'_'+index.toString(36),generation});
const seed=(actorId,levelId='A',session=SOURCE)=>({session,levelId,actorId,generation:0});
const owner=(instance=null,levelId='A')=>({levelId,instance});
const declaration=(id,type='number',scope='level',extra={})=>({id,type,scope,...extra});
const empty=()=>({variables:[],signals:[],implicitSignals:[]});
const nodes=()=>[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:0},{id:'leaf',prototypeId:'plain',parentIndex:0}];
function frozen(v){if(v&&typeof v==='object'){assert.ok(Object.isFrozen(v));for(const value of Object.values(v))frozen(value);}}
function source(levelId){
  const def=(id,type,initial,scope='level',extra={})=>({id,name:id,type,initial,scope,...extra});
  const logic=variables=>({version:7,variables,rules:[],functions:[],signals:[]});
  const p={id:'tree',nodes:nodes(),inputs:{actors:[],variables:[],signals:[],portals:[]},logic:logic([
    def('n','number',7),def('link','actor',null),def('owned','number',11,'entity',{owner:'root'}),def('owned','number',12,'entity',{owner:'child'}),def('owned','number',13,'entity',{owner:'leaf'})])};
  p.logic.rules=[{id:'start',name:'Start',event:{type:'start'},conditions:[],once:true,actions:[{type:'add',variable:'level:n',value:1},{type:'set',variable:'level:link',value:{kind:'actor',actor:'child'}}]}];
  const world=logic([def('score','number',5,'game'),def('count','number',2),def('flag','boolean',false),def('text','string','rt_2_0'),def('choice','string','red','level',{options:['red','blue']}),def('held','actor',null),
    ...['alive','inactive','dead'].map((id,i)=>def('owned','number',(i+1)*10,'entity',{owner:id}))]);
  const action={type:'spawnProgram',programId:'tree',bindings:{actors:{},variables:{},signals:{},portals:{}},result:'level:held'};
  world.rules=[{id:'start',name:'Start',event:{type:'start'},conditions:[],once:true,actions:[action]}];
  const entity={id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{}};
  const scene={version:10,name:'Variable values',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:['alive','inactive','dead'].map(id=>({...clone(entity),id}))};
  const prototypes=[{id:'plain',object:entity}],config={session:SOURCE,levelId,catalog:[{id:'plain',controller:false}],actors:scene.objects.map(o=>({id:o.id,prototypeId:'plain',active:true}))};
  const checked=VibeRuntimePrograms.validate({version:2,logic:world,projectFunctions:[],programs:[p]},scene.objects,prototypes);
  return {scene,config,prototypes,checked,action};
}
function fixture(){
  const inputs=[source('A'),source('B')],worlds=inputs.map(d=>VibeSimulation.create({...d.scene,logic:d.checked.logic},[],[],{config:d.config,prototypes:d.prototypes,programs:d.checked.programs})),[a]=worlds;
  a.destroy(ref(1,1));a.setActive(ref(1),false);a.setActive(a.reference('inactive'),false);a.destroy(a.reference('dead'));
  a.spawn({nodes:nodes().map(({id,...n})=>n),parent:a.reference('alive')});a.destroy(ref(2,1));
  a.destroy(a.spawn({nodes:nodes().map(({id,...n})=>n),parent:null}).rootRef);
  a.dispatch(a.validateActions([inputs[0].action]));a.destroy(ref(4));
  const project=variables=>variables.map(({id,type,scope,owner,options})=>({id,type,scope,...(owner?{owner}:{}),...(options?{options:clone(options)}:{})}));
  const b={contentHash:HASH,levels:inputs.map(d=>({levelId:d.config.levelId,catalogHash:CAT,prototypes:clone(d.config.catalog),seeds:clone(d.config.actors),programs:d.checked.programs.map(({id,nodes})=>({id,nodes:clone(nodes)}))}))};
  const d={version:1,contentHash:HASH,levels:inputs.map(i=>({levelId:i.config.levelId,catalogHash:CAT,world:{...empty(),variables:project(i.checked.logic.variables)},programs:i.checked.programs.map(p=>({id:p.id,...empty(),variables:project(p.logic.variables),inputs:{variables:[],signals:[]}}))}))};
  const c={version:1,contentHash:HASH,levels:inputs.map((d,i)=>({levelId:d.config.levelId,catalogHash:CAT,registry:worlds[i].snapshot().registry,history:worlds[i].generationOrigins()}))};
  const worldValues=clone(a.snapshot().logic.variables),programValues=clone(a.snapshot().logic.instances[0].variables);
  return {b,d,c,worlds,worldValues,programValues,dispose(){worlds.forEach(w=>w.dispose());}};
}
function withFixture(fn){const f=fixture();try{return fn(f);}finally{f.dispose();}}
function projection(c,version=2){
  const p={version,sourceSession:SOURCE,contentHash:HASH,levels:c.levels.map(({history,...l})=>({...clone(l),generations:clone(history.generations)}))};
  if(version===1)for(const l of p.levels){const raw=new Set(l.generations.filter(g=>g.kind==='raw').map(g=>g.generation));l.registry.actors=l.registry.actors.filter(a=>!raw.has(a.generation));l.generations=l.generations.filter(g=>g.kind==='program').map(({kind,...g})=>g);}
  return p;
}
function prepared(f,mode='captured'){
  const identity=api.createBasis(f.b),declarations=api.createBindingBasis(identity,f.d),candidate=mode==='captured'?api.prepareCaptured(identity,f.c,TARGET):api.prepare(identity,projection(f.c,mode),TARGET);
  return {identity,declarations,candidate};
}
function run(f,t=prepared(f),values=f.worldValues,context=owner()){return api.prepareVariableValues(t.declarations,t.candidate,context,values);}
function expected(values){return Object.fromEntries(Object.entries(values).map(([key,value])=>[key,value&&typeof value==='object'?{...value,session:value.session===SOURCE?TARGET:value.session}:value]));}

test('actual world and program snapshots prepare through authentic v1 v2 and captured candidates without changing gameplay',()=>withFixture(f=>{
  const before=f.worlds.map(w=>w.snapshot());
  for(const mode of [1,2,'captured']){
    const t=prepared(f,mode),world=run(f,t),program=run(f,t,f.programValues,owner(ref(1)));
    assert.deepEqual(world,expected(f.worldValues));assert.deepEqual(program,expected(f.programValues));frozen(world);frozen(program);
    assert.deepEqual(Object.keys(t.candidate).sort(),['classifyReference','lookupGeneration','projection','remapReference']);
  }
  assert.deepEqual(f.worlds.map(w=>w.snapshot()),before);
}));

test('composite actor leaves follow checkpoint identity remapping through nested arrays records and maps',()=>withFixture(f=>{
  const t=prepared(f),declarations=clone(f.d),descriptor={version:1,root:{kind:'record',fields:[
    {name:'targets',type:{kind:'array',items:{kind:'actor'}}},{name:'byName',type:{kind:'map',values:{kind:'actor'}}}
  ]}};
  declarations.levels[0].world.variables.push({id:'actorGraph',scope:'level',type:'record',typeSchema:descriptor});
  const token=api.createBindingBasis(t.identity,declarations),root=f.worldValues['level:held'];assert.ok(root);
  const values={...clone(f.worldValues),'level:actorGraph':{targets:[root,null],byName:{door:root}}};
  const result=api.prepareVariableValues(token,t.candidate,owner(),values),graph=result['level:actorGraph'];
  assert.equal(graph.targets[0].session,TARGET);assert.equal(graph.byName.door.session,TARGET);assert.equal(graph.targets[1],null);frozen(graph);
  const malformed=clone(values);malformed['level:actorGraph'].targets[0].extra=true;assert.throws(()=>api.prepareVariableValues(token,t.candidate,owner(),malformed));
  assert.equal(values['level:actorGraph'].targets[0].session,SOURCE);
}));

test('variable preparation authenticates exact tokens and candidates before invoking any supplied property or callback',()=>withFixture(f=>{
  const t=prepared(f),other=prepared(f);let called=0;
  const fake={classifyReference(){called++;return 'live';},remapReference(v){called++;return v;},lookupGeneration(){called++;return {programId:'tree'};}};
  Object.defineProperty(fake,'projection',{get(){called++;return t.candidate.projection;}});
  const proxy=new Proxy(t.candidate,{get(){called++;throw new Error('must not read');}});
  const hostileOwner={};Object.defineProperty(hostileOwner,'levelId',{get(){called++;return 'A';}});
  for(const candidate of [{},fake,proxy,{...t.candidate},other.candidate])assert.throws(()=>api.prepareVariableValues(t.declarations,candidate,hostileOwner,f.worldValues));
  for(const token of [{},clone(t.declarations),other.declarations])assert.throws(()=>api.prepareVariableValues(token,t.candidate,hostileOwner,f.worldValues));
  assert.equal(called,0);assert.doesNotThrow(()=>run(f,t));
}));

test('exact world inventory includes game level and inactive seed fields but excludes deleted seed fields',()=>withFixture(f=>{
  const t=prepared(f);assert.equal(f.worldValues['game:score'],5);assert.equal(f.worldValues['level:count'],2);assert.equal(f.worldValues['entity:inactive:owned'],20);assert.equal(Object.hasOwn(f.worldValues,'entity:dead:owned'),false);
  for(const key of ['game:score','level:count','entity:alive:owned','entity:inactive:owned']){const bad=clone(f.worldValues);delete bad[key];assert.throws(()=>run(f,t,bad));}
  for(const key of ['entity:dead:owned','entity:unknown:owned','level:unknown','local:count','binding:count']){const bad=clone(f.worldValues);bad[key]=0;assert.throws(()=>run(f,t,bad));}
  assert.deepEqual(run(f,t),expected(f.worldValues));
}));

test('program inventory follows authored node ordinals and retains inactive live owners while omitting a deleted child hole',()=>withFixture(f=>{
  const t=prepared(f);assert.equal(t.candidate.classifyReference(ref(1)),'live');assert.equal(t.candidate.classifyReference(ref(1,1)),'dead');
  assert.equal(f.c.levels[0].registry.actors.find(a=>a.id===ref(1).actorId).active,false);
  assert.deepEqual(Object.keys(f.programValues).sort(),['entity:leaf:owned','entity:root:owned','level:link','level:n']);
  for(const key of ['level:n','level:link','entity:root:owned','entity:leaf:owned']){const bad=clone(f.programValues);delete bad[key];assert.throws(()=>run(f,t,bad,owner(ref(1))));}
  for(const key of ['entity:child:owned','entity:rt_1_2:owned','game:score']){const bad=clone(f.programValues);bad[key]=0;assert.throws(()=>run(f,t,bad,owner(ref(1))));}
  assert.deepEqual(run(f,t,f.programValues,owner(ref(1))),expected(f.programValues));
}));

test('map owners reject dead raw seed child foreign remapped and cross-level program contexts',()=>withFixture(f=>{
  const t=prepared(f);
  for(const instance of [ref(4),ref(2),seed('alive'),ref(1,2),ref(1,0,'A','older'),ref(1,0,'A',TARGET),ref(1,0,'B')])assert.throws(()=>run(f,t,f.programValues,owner(instance)));
  for(const context of [null,{},[],{levelId:'A'},owner(null,'missing'),{...owner(),extra:true},{levelId:'bad level',instance:null}])assert.throws(()=>run(f,t,f.worldValues,context));
  const bValues=f.worlds[1].snapshot().logic.instances[0].variables;assert.deepEqual(run(f,t,bValues,owner(ref(1,0,'B'),'B')),expected(bValues));
  const partial=projection(f.c);partial.levels.pop();const candidate=api.prepare(t.identity,partial,TARGET);assert.throws(()=>api.prepareVariableValues(t.declarations,candidate,owner(null,'B'),f.worlds[1].snapshot().logic.variables));
}));

test('actor values remap only source sessions across live dead program raw seed and covered other-level references',()=>withFixture(f=>{
  const t=prepared(f),refs=[null,seed('alive'),seed('inactive'),seed('dead'),ref(1),ref(1,1),ref(1,2),ref(4),ref(2),ref(2,1),ref(2,2),ref(3),ref(1,1,'B'),seed('alive','B'),{session:'older',levelId:'notVisited',actorId:'unknown',generation:MAX}];
  for(const value of refs){const values=clone(f.worldValues);values['level:held']=value;const before=clone(values),result=run(f,t,values);assert.deepEqual(result['level:held'],value===null?null:{...value,session:value.session===SOURCE?TARGET:value.session});assert.deepEqual(values,before);frozen(result);}
}));

test('unproven actor values and target-session collisions reject without aliasing while scalar lookalikes stay strings',()=>withFixture(f=>{
  const t=prepared(f);
  for(const value of [seed('missing'),ref(MAX),ref(99),ref(1,3),{...ref(1),actorId:'rt_01_0'},ref(1,0,'missing'),ref(1,0,'A',TARGET),{session:TARGET,levelId:'elsewhere',actorId:'unknown',generation:MAX},'rt_1_0',{}]){
    const values=clone(f.worldValues);values['level:held']=value;assert.throws(()=>run(f,t,values));
  }
  const p=projection(f.c);p.levels[0].generations=p.levels[0].generations.filter(g=>g.generation!==3);const candidate=api.prepare(t.identity,p,TARGET),values=clone(f.worldValues);values['level:held']=ref(3);assert.throws(()=>api.prepareVariableValues(t.declarations,candidate,owner(),values));
  for(const text of ['rt_1_0','entity:alive:owned',JSON.stringify(ref(1))]){values['level:held']=null;values['level:text']=text;assert.equal(run(f,t,values)['level:text'],text);}
  values['level:text']=ref(1);assert.throws(()=>run(f,t,values));
}));

test('scalar booleans and finite inclusive numeric bounds match the current runtime and preserve negative zero',()=>withFixture(f=>{
  const t=prepared(f);
  const cases=[['level:flag','boolean',[true,false],[0,1,'false',null,{},new Boolean(false)]],['level:count','number',[-1e6,1e6,-0,0,.25,Number.MIN_VALUE],[-1000001,1000001,NaN,Infinity,-Infinity,'0',null,new Number(0),1n]]];
  for(const [key,type,valid,invalid] of cases){
    const definition={name:key,type};
    for(const value of valid){assert.ok(Object.is(VibeComponents.value(value,definition),value));const values=clone(f.worldValues);values[key]=value;assert.ok(Object.is(run(f,t,values)[key],value));}
    for(const value of invalid){assert.throws(()=>VibeComponents.value(value,definition));const values=clone(f.worldValues);values[key]=value;assert.throws(()=>run(f,t,values));}
  }
}));

test('scalar strings retain empty whitespace160 code points and unpaired code units exactly as current runtime values',()=>withFixture(f=>{
  const t=prepared(f),definition={name:'Text',type:'string'};
  for(const text of ['',' ','\n\t','a'.repeat(160),'😀'.repeat(160),'\ud800','\udfff','a\ud800b','\ud800'.repeat(160),'é','e\u0301']){
    assert.equal(VibeComponents.value(text,definition),text);const values=clone(f.worldValues);values['level:text']=text;assert.equal(run(f,t,values)['level:text'],text);
  }
  for(const text of ['a'.repeat(161),'😀'.repeat(161),'\udfff'.repeat(161),false,0,null,new String('text')]){assert.throws(()=>VibeComponents.value(text,definition));const values=clone(f.worldValues);values['level:text']=text;assert.throws(()=>run(f,t,values));}
  const d=clone(f.d);d.levels[0].world.variables.find(v=>v.id==='choice').options=['\ud800'];assert.throws(()=>api.createBindingBasis(t.identity,d));
}));

test('string options require exact membership without case whitespace or Unicode normalization',()=>withFixture(f=>{
  const t=prepared(f),definition={name:'Choice',type:'string',options:['red','blue']};
  for(const value of ['red','blue']){const values=clone(f.worldValues);values['level:choice']=value;assert.equal(run(f,t,values)['level:choice'],VibeComponents.value(value,definition));}
  for(const value of ['Red',' red ','green','',' ']){assert.throws(()=>VibeComponents.value(value,definition));const values=clone(f.worldValues);values['level:choice']=value;assert.throws(()=>run(f,t,values));}
  const d=clone(f.d);d.levels[0].world.variables.find(v=>v.id==='choice').options=['é'];const token=api.createBindingBasis(t.identity,d),values=clone(f.worldValues);values['level:choice']='é';assert.equal(api.prepareVariableValues(token,t.candidate,owner(),values)['level:choice'],'é');values['level:choice']='e\u0301';assert.throws(()=>api.prepareVariableValues(token,t.candidate,owner(),values));
}));

test('an empty valid declaration inventory requires an explicit empty values object and never uses initializers',()=>withFixture(f=>{
  const t=prepared(f),d=clone(f.d);d.levels[0].world.variables=[];d.levels[0].programs[0].variables=[];const token=api.createBindingBasis(t.identity,d);
  for(const context of [owner(),owner(ref(1))]){const result=api.prepareVariableValues(token,t.candidate,context,{});assert.deepEqual(result,{});frozen(result);for(const bad of [undefined,null,[],{'level:n':0}])assert.throws(()=>api.prepareVariableValues(token,t.candidate,context,bad));}
  assert.throws(()=>run(f,t,{}));assert.throws(()=>run(f,t,{},owner(ref(1))));
}));

test('owned frozen output and declaration snapshots resist later input edits and final-field failure is atomic',()=>withFixture(f=>{
  const t=prepared(f),values=clone(f.worldValues),result=run(f,t,values),saved=clone(result),worlds=f.worlds.map(w=>w.snapshot());
  values['level:held'].actorId='changed';values['level:text']='changed';f.d.levels[0].world.variables.length=0;assert.deepEqual(result,saved);assert.deepEqual(run(f,t),saved);
  assert.throws(()=>{result['level:held'].session='changed';},TypeError);assert.throws(()=>{result['level:text']='changed';},TypeError);frozen(result);
  const bad=Object.fromEntries([...Object.entries(f.worldValues).filter(([k])=>k!=='entity:inactive:owned'),['entity:inactive:owned','bad']]),before=clone(bad);
  assert.throws(()=>run(f,t,bad));assert.deepEqual(bad,before);assert.deepEqual(result,saved);assert.deepEqual(run(f,t),saved);assert.deepEqual(f.worlds.map(w=>w.snapshot()),worlds);
}));

test('hostile maps and owner or actor descriptors reject without getters prototypes symbols or recursive values running',()=>withFixture(f=>{
  const t=prepared(f);let calls=0;
  for(const mutate of [v=>v[Symbol('extra')]=1,v=>Object.defineProperty(v,'hidden',{value:1}),v=>Object.setPrototypeOf(v,{}),v=>v['level:text']=v,v=>v['level:held']={...ref(1),extra:true},v=>v['level:text']=Object.assign(['x'],{extra:true}),v=>{const a=[];a.length=1;v['level:text']=a;}]){const values=clone(f.worldValues);mutate(values);assert.throws(()=>run(f,t,values));}
  const accessor=clone(f.worldValues);Object.defineProperty(accessor,'level:text',{enumerable:true,get(){calls++;return '';}});assert.throws(()=>run(f,t,accessor));
  const actorAccessor=clone(f.worldValues);Object.defineProperty(actorAccessor['level:held'],'session',{enumerable:true,get(){calls++;return SOURCE;}});assert.throws(()=>run(f,t,actorAccessor));
  const context=owner();Object.defineProperty(context,'instance',{enumerable:true,get(){calls++;return null;}});assert.throws(()=>run(f,t,f.worldValues,context));
  const custom=clone(f.worldValues),array=[],proto=Object.create(Array.prototype);Object.defineProperty(proto,Symbol.iterator,{get(){calls++;return Array.prototype[Symbol.iterator];}});Object.setPrototypeOf(array,proto);custom['level:text']=array;assert.throws(()=>run(f,t,custom));
  assert.equal(calls,0);assert.doesNotThrow(()=>run(f,t));
}));

function largeMap(type='string'){
  const levelId='L'.repeat(64),seedId='s'.repeat(64),sourceSession='s',targetSession='t'.repeat(64);
  const b={contentHash:HASH,levels:[{levelId,catalogHash:CAT,prototypes:[{id:'plain',controller:false}],seeds:[{id:seedId,prototypeId:'plain',active:false}],programs:[]}]};
  const definitions=Array.from({length:128},(_,i)=>declaration('v'+String(i).padStart(63,'0'),type,'entity',{owner:seedId}));
  const d={version:1,contentHash:HASH,levels:[{levelId,catalogHash:CAT,world:{...empty(),variables:definitions},programs:[]}]};
  const identity=api.createBasis(b),declarations=api.createBindingBasis(identity,d),registry=VibeActors.create({session:sourceSession,levelId,catalog:b.levels[0].prototypes,actors:b.levels[0].seeds});
  const candidate=api.prepare(identity,{version:2,sourceSession,contentHash:HASH,levels:[{levelId,catalogHash:CAT,registry:registry.snapshot(),generations:[]}]},targetSession);
  const value=type==='actor'?{session:sourceSession,levelId,actorId:seedId,generation:0}:'\u0000'.repeat(160);
  const values=Object.fromEntries(definitions.map(d=>['entity:'+seedId+':'+d.id,clone(value)]));return {declarations,candidate,owner:owner(null,levelId),values,targetSession};
}
test('128 longest entity keys with legal maximum strings or actor refs pass and129 keys cannot publish a map',()=>{
  assert.deepEqual(api.variableValueLimits,{bytes:256*1024,keys:128,stringLength:320,objectFields:128});assert.ok(Object.isFrozen(api.variableValueLimits));
  for(const type of ['string','actor']){
    const f=largeMap(type),result=api.prepareVariableValues(f.declarations,f.candidate,f.owner,f.values);assert.equal(Object.keys(result).length,128);assert.ok(Object.keys(result).every(k=>k.length===136));frozen(result);
    for(const value of Object.values(result))if(type==='string')assert.equal(value,'\u0000'.repeat(160));else assert.equal(value.session,f.targetSession);
    assert.ok(Buffer.byteLength(JSON.stringify(result))<256*1024);const bad={...f.values,'level:overflow':null};assert.throws(()=>api.prepareVariableValues(f.declarations,f.candidate,f.owner,bad));
  }
});

test('oversized hostile variable envelopes reject while reachable legal maps stay below the256KiB guard',()=>{
  const f=largeMap(),before=api.prepareVariableValues(f.declarations,f.candidate,f.owner,f.values);
  assert.ok(Buffer.byteLength(JSON.stringify({owner:f.owner,values:f.values}))<256*1024);
  const hostile=Object.fromEntries(Object.keys(f.values).map(k=>[k,'\ud800'.repeat(320)]));assert.ok(Buffer.byteLength(JSON.stringify({owner:f.owner,values:hostile}))>256*1024);
  assert.throws(()=>api.prepareVariableValues(f.declarations,f.candidate,f.owner,hostile));assert.deepEqual(api.prepareVariableValues(f.declarations,f.candidate,f.owner,f.values),before);
});

test('unusual but valid variable IDs are ordinary own data keys in the prepared map',()=>withFixture(f=>{
  const t=prepared(f),d=clone(f.d),ids=['__proto__','constructor','toString'];d.levels[0].world.variables=ids.map(id=>declaration(id,'string'));const token=api.createBindingBasis(t.identity,d),values=Object.fromEntries(ids.map(id=>['level:'+id,id]));
  const result=api.prepareVariableValues(token,t.candidate,owner(),values);assert.deepEqual(result,values);assert.ok(ids.every(id=>Object.hasOwn(result,'level:'+id)));assert.equal(Object.hasOwn(Object.prototype,'level:__proto__'),false);frozen(result);
}));
