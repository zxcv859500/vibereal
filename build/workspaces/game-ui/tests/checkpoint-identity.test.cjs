'use strict';
// Pure candidate identity validation. No private bindings, VM capture, runtime
// integration or persistent checkpoint/restore is claimed by these cases.
const test=require('node:test'),assert=require('node:assert/strict');
require('../web/runtime/actors.js');
require('../web/runtime/checkpoint_identity.js');
const api=VibeCheckpointIdentity,clone=structuredClone,MAX=Number.MAX_SAFE_INTEGER;
const HASH='a'.repeat(64),CATALOG='b'.repeat(64),SOURCE='source',TARGET='restored';
const proto=(id='plain',controller=false)=>({id,controller});
const seed=(id,prototypeId='plain',active=false,parentId)=>({id,prototypeId,active,...(parentId===undefined?{}:{parentId})});
const node=(id,prototypeId='plain',parentIndex)=>({id,prototypeId,...(parentIndex===undefined?{}:{parentIndex})});
const tree=()=>({id:'tree',nodes:[node('root'),node('child','marked',0),node('leaf','plain',0)]});
const level=(levelId='A')=>({levelId,catalogHash:CATALOG,prototypes:[proto(),proto('marked')],seeds:[seed('anchor'),seed('removed')],programs:[tree()]});
const basis=(levels=[level('A'),level('B')])=>({contentHash:HASH,levels});
const config=(l,session=SOURCE)=>({session,levelId:l.levelId,catalog:l.prototypes,actors:l.seeds});
const ref=(actorId,generation=0,levelId='A',session=SOURCE)=>({session,levelId,actorId,generation});
const dynamic=(generation,ordinal=0)=>'rt_'+generation.toString(36)+'_'+ordinal.toString(36);
function spawn(registry,program,parent=null){return registry.commit(registry.planSpawn({nodes:program.nodes.map(({prototypeId,parentIndex})=>({prototypeId,...(parentIndex===undefined?{}:{parentIndex})})),parent}));}
function projection(b,registries=b.levels.map(l=>VibeActors.create(config(l))),witnesses=b.levels.map(()=>[])){
  return {version:1,sourceSession:SOURCE,contentHash:b.contentHash,levels:b.levels.map((l,i)=>({levelId:l.levelId,catalogHash:l.catalogHash,registry:clone(registries[i].snapshot()),generations:clone(witnesses[i])}))};
}
function fixture(){
  const b=basis(),a=VibeActors.create(config(b.levels[0])),other=VibeActors.create(config(b.levels[1]));
  const first=spawn(a,b.levels[0].programs[0],a.reference('anchor'));
  a.commit(a.planDestroy(first.added[1]));
  const gone=spawn(a,b.levels[0].programs[0]);a.commit(a.planDestroy(gone.rootRef));
  const current=spawn(a,b.levels[0].programs[0]);a.commit(a.planDestroy(a.reference('removed')));
  spawn(other,b.levels[1].programs[0]);
  return {b,p:projection(b,[a,other],[[1,2,3].map(generation=>({generation,programId:'tree'})),[{generation:1,programId:'tree'}]]),first,gone,current};
}
function remapped(p,target=TARGET){const result=clone(p);result.sourceSession=target;for(const l of result.levels)l.registry.session=target;return result;}
function rejectsProjection(change){const {b,p}=fixture();change(p,b);const before=clone(p);assert.throws(()=>api.prepare(api.createBasis(b),p,TARGET));assert.deepEqual(p,before);}
function freezeTree(value){if(value&&typeof value==='object'){assert.equal(Object.isFrozen(value),true);for(const child of Object.values(value))freezeTree(child);}}

test('basis is opaque and owned; preparation remaps only session fields and freezes the candidate',()=>{
  const {b,p}=fixture(),original=clone({b,p}),token=api.createBasis(b);
  assert.equal(Object.keys(token).length,0);assert.equal(Object.isFrozen(token),true);
  b.levels[0].programs[0].nodes[1].prototypeId='changed';b.levels[0].seeds.length=0;
  const prepared=api.prepare(token,p,TARGET);assert.deepEqual(prepared.projection,remapped(original.p));
  assert.deepEqual(p,original.p);assert.notStrictEqual(prepared.projection,p);assert.equal(Object.isFrozen(prepared),true);freezeTree(prepared.projection);
  p.levels[0].registry.actors.length=0;p.levels[0].generations[0].programId='changed';
  assert.deepEqual(prepared.projection,remapped(original.p));
  assert.throws(()=>api.prepare({},original.p,TARGET));assert.throws(()=>api.prepare(clone(token),original.p,TARGET));
});

test('live instances, deleted child holes and fully deleted generations remain distinct weak identities',()=>{
  const {b,p}=fixture(),prepared=api.prepare(api.createBasis(b),p,TARGET);
  const cases=[[ref('anchor'),'live'],[ref('removed'),'dead'],[ref(dynamic(1),1),'live'],[ref(dynamic(1,1),1),'dead'],
    [ref(dynamic(1,2),1),'live'],[ref(dynamic(2),2),'dead'],[ref(dynamic(2,2),2),'dead'],[ref(dynamic(3),3),'live']];
  for(const [value,want] of cases){assert.equal(prepared.classifyReference(value),want);assert.deepEqual(prepared.remapReference(value),{...value,session:TARGET});}
  assert.equal(prepared.classifyReference(null),'null');assert.equal(prepared.remapReference(null),null);
  assert.equal(prepared.classifyReference(ref(dynamic(1,1),1,'B')),'live');
  assert.notDeepEqual(prepared.remapReference(ref(dynamic(1),1)),prepared.remapReference(ref(dynamic(1),1,'B')));
});

test('generation lookup retains authored program nodes including holes and tombstones without aliasing',()=>{
  const {b,p}=fixture(),prepared=api.prepare(api.createBasis(b),p,TARGET);
  for(const generation of [1,2,3]){
    const found=prepared.lookupGeneration('A',generation);assert.deepEqual(found,{generation,programId:'tree',nodes:b.levels[0].programs[0].nodes});freezeTree(found);
    assert.throws(()=>{found.nodes[0].id='changed';},TypeError);
  }
  for(const [id,generation] of [['A',0],['A',4],['B',2],['missing',1],['A',MAX]])assert.equal(prepared.lookupGeneration(id,generation),null);
  assert.throws(()=>prepared.lookupGeneration('bad level',1));assert.throws(()=>prepared.lookupGeneration('A',MAX+1));
});

test('source references cannot alias another level, generation, seed or ordinal',()=>{
  const {b,p}=fixture(),prepared=api.prepare(api.createBasis(b),p,TARGET);
  for(const value of [ref('unknown'),ref(dynamic(1),1,'missing'),ref(dynamic(1),3),ref(dynamic(1),0),ref('anchor',1),
    ref(dynamic(4),4),ref(dynamic(1,3),1),ref('rt_01_0',1),ref('rt_1_00',1),ref(dynamic(MAX),MAX)]){
    assert.throws(()=>prepared.classifyReference(value));assert.throws(()=>prepared.remapReference(value));
  }
});

test('foreign dead references including MAX stay unchanged and can never collide with the target session',()=>{
  const {b,p}=fixture(),prepared=api.prepare(api.createBasis(b),p,TARGET);
  for(const value of [ref(dynamic(1),1,'A','older'),ref('unknown',MAX,'notVisited','older')]){
    const before=clone(value);assert.equal(prepared.classifyReference(value),'foreign-dead');
    const result=prepared.remapReference(value);assert.deepEqual(result,before);value.actorId='mutated';assert.deepEqual(result,before);
  }
  for(const value of [ref(dynamic(1),1,'A',TARGET),ref('unknown',MAX,'elsewhere',TARGET)]){
    assert.throws(()=>prepared.classifyReference(value));assert.throws(()=>prepared.remapReference(value));
  }
  assert.throws(()=>api.prepare(api.createBasis(b),p,SOURCE));
});

test('visited subsets and empty projections are valid but do not prove unvisited source references',()=>{
  const {b,p}=fixture(),token=api.createBasis(b);p.levels=p.levels.slice(0,1);
  const prepared=api.prepare(token,p,TARGET);assert.equal(prepared.classifyReference(ref(dynamic(1),1)),'live');
  assert.throws(()=>prepared.classifyReference(ref('anchor',0,'B')));assert.equal(prepared.lookupGeneration('B',1),null);
  const empty={...p,levels:[]};assert.deepEqual(api.prepare(token,empty,TARGET).projection,remapped(empty));
});

test('authored generated-looking IDs force allocation gaps even after deletion and cannot become witnesses',()=>{
  const l=level();l.seeds=[seed('rt_1_0'),seed('rt_2_2')];const b=basis([l]),r=VibeActors.create(config(l));
  for(const id of ['rt_1_0','rt_2_2'])r.commit(r.planDestroy(r.reference(id)));
  const spawned=spawn(r,l.programs[0]);assert.equal(spawned.rootRef.generation,3);
  const p=projection(b,[r],[[{generation:3,programId:'tree'}]]),token=api.createBasis(b),prepared=api.prepare(token,p,TARGET);
  assert.equal(prepared.classifyReference(ref('rt_1_0')),'dead');assert.equal(prepared.classifyReference(ref('rt_2_2')),'dead');
  assert.equal(prepared.classifyReference(ref(dynamic(3),3)),'live');assert.throws(()=>prepared.classifyReference(ref(dynamic(1),1)));
  for(const generation of [1,2]){const bad=clone(p);bad.levels[0].generations.unshift({generation,programId:'tree'});assert.throws(()=>api.prepare(token,bad,TARGET));}
});

test('missing or duplicate witnesses, invalid ordinal, prototype and authored parent are rejected atomically',()=>{
  for(const change of [
    p=>p.levels[0].generations.splice(0,1),
    p=>p.levels[0].generations.push(clone(p.levels[0].generations[0])),
    p=>p.levels[0].generations[0].programId='missing',
    p=>p.levels[0].registry.actors.find(a=>a.id===dynamic(3,2)).id=dynamic(3,3),
    p=>p.levels[0].registry.actors.find(a=>a.id===dynamic(3,1)).prototypeId='plain',
    p=>p.levels[0].registry.actors.find(a=>a.id===dynamic(3,2)).parentId=dynamic(3,1),
    p=>p.levels[0].registry.actors=p.levels[0].registry.actors.filter(a=>a.id!==dynamic(3)),
    p=>p.levels[0].registry.nextGeneration=3,
    p=>p.levels[0].registry.actors.find(a=>a.id==='anchor').prototypeId='marked'
  ])rejectsProjection(change);
});

test('source and catalog hashes, sessions and level identity must match before any candidate is published',()=>{
  for(const change of [p=>p.contentHash='c'.repeat(64),p=>p.levels[0].catalogHash='c'.repeat(64),p=>p.levels[0].registry.session='other',
    p=>p.levels[0].registry.levelId='B',p=>p.levels.push(clone(p.levels[0])),p=>p.levels[0].levelId='unknown',p=>p.version=2])rejectsProjection(change);
  const {b,p}=fixture(),token=api.createBasis(b),before=clone(p),good=api.prepare(token,p,TARGET);
  const bad=clone(p);bad.levels[1].generations=[];assert.throws(()=>api.prepare(token,bad,'next'));
  assert.deepEqual(good.projection,remapped(before));assert.deepEqual(api.prepare(token,p,'next').projection,remapped(before,'next'));assert.deepEqual(p,before);
});

test('MAX-1 is a valid allocated generation but MAX is only an exhausted next counter or foreign weak value',()=>{
  const l=level();l.seeds=[];const b=basis([l]),r=VibeActors.create(config(l)),initial=clone(r.snapshot());initial.nextGeneration=MAX-1;initial.revision=MAX-1;
  const restored=VibeActors.restore(config(l),initial),made=spawn(restored,l.programs[0]);assert.equal(made.rootRef.generation,MAX-1);
  const p=projection(b,[restored],[[{generation:MAX-1,programId:'tree'}]]),token=api.createBasis(b),prepared=api.prepare(token,p,TARGET);
  assert.equal(prepared.classifyReference(made.rootRef),'live');assert.equal(prepared.projection.levels[0].registry.nextGeneration,MAX);
  assert.throws(()=>prepared.classifyReference(ref(dynamic(MAX),MAX)));
  for(const mutate of [q=>q.levels[0].generations[0].generation=MAX,q=>q.levels[0].registry.nextGeneration=MAX+1,q=>q.levels[0].registry.revision=MAX+1]){const bad=clone(p);mutate(bad);assert.throws(()=>api.prepare(token,bad,TARGET));}
});

test('strict object fields and reference grammar reject unknown fields and unsafe numeric values',()=>{
  for(const change of [b=>b.extra=true,b=>b.levels[0].extra=true,b=>b.levels[0].prototypes[0].extra=true,b=>b.levels[0].seeds[0].extra=true,
    b=>b.levels[0].programs[0].extra=true,b=>b.levels[0].programs[0].nodes[0].extra=true,b=>b.contentHash='A'.repeat(64)]){const b=basis();change(b);assert.throws(()=>api.createBasis(b));}
  for(const change of [p=>p.extra=true,p=>p.levels[0].extra=true,p=>p.levels[0].registry.extra=true,p=>p.levels[0].registry.actors[0].extra=true,
    p=>p.levels[0].generations[0].extra=true,p=>p.levels[0].generations[0].generation=0,p=>p.levels[0].generations[0].generation=NaN])rejectsProjection(change);
  const {b,p}=fixture(),prepared=api.prepare(api.createBasis(b),p,TARGET);
  for(const bad of [{...ref('anchor'),extra:true},{...ref('anchor'),generation:-1},{...ref('anchor'),generation:1.5},{...ref('anchor'),generation:Infinity},
    {...ref('anchor'),generation:MAX+1},{...ref('anchor'),session:'space name'},{...ref('anchor'),actorId:'x'.repeat(65)}])assert.throws(()=>prepared.remapReference(bad));
});

test('dense arrays reject holes and attached fields at basis and projection boundaries',()=>{
  for(const change of [b=>b.levels.length++,b=>delete b.levels[0].prototypes[0],b=>b.levels[0].programs[0].nodes.length++,
    b=>b.levels.extra=true,b=>b.levels[0].seeds[Symbol('hidden')]=true]){const b=basis();change(b);assert.throws(()=>api.createBasis(b));}
  for(const change of [p=>p.levels.length++,p=>p.levels[0].registry.actors.length++,p=>delete p.levels[0].generations[0],
    p=>p.levels[0].generations.extra=true])rejectsProjection(change);
});

test('accessors and custom object or array prototypes are rejected without invoking inherited code',()=>{
  const {b,p}=fixture(),token=api.createBasis(b);let invoked=0;
  const getter=()=>{invoked++;throw Error('must not execute');};
  const badBasis=basis();Object.defineProperty(badBasis.levels[0],'catalogHash',{enumerable:true,get:getter});assert.throws(()=>api.createBasis(badBasis));assert.equal(invoked,0);
  const badProjection=clone(p);Object.defineProperty(badProjection.levels,'0',{enumerable:true,get:getter});assert.throws(()=>api.prepare(token,badProjection,TARGET));assert.equal(invoked,0);
  const prepared=api.prepare(token,p,TARGET),badRef=ref('anchor');Object.defineProperty(badRef,'actorId',{enumerable:true,get:getter});assert.throws(()=>prepared.classifyReference(badRef));assert.equal(invoked,0);
  for(const key of ['map',Symbol.iterator]){
    const inherited=Object.create(Array.prototype);Object.defineProperty(inherited,key,{get:getter});
    const x=basis();Object.setPrototypeOf(x.levels,inherited);assert.throws(()=>api.createBasis(x));assert.equal(invoked,0);
    const y=clone(p);Object.setPrototypeOf(y.levels[0].generations,inherited);assert.throws(()=>api.prepare(token,y,TARGET));assert.equal(invoked,0);
  }
  const custom=basis();Object.setPrototypeOf(custom.levels[0],{inherited:true});assert.throws(()=>api.createBasis(custom));
  const symbol=clone(p);symbol[Symbol('hidden')]=true;assert.throws(()=>api.prepare(token,symbol,TARGET));
  const symbolArray=clone(p);symbolArray.levels[Symbol('hidden')]=true;assert.throws(()=>api.prepare(token,symbolArray,TARGET));
  const nonenumerable=basis();Object.defineProperty(nonenumerable,'hidden',{value:true});assert.throws(()=>api.createBasis(nonenumerable));
  const cyclic=basis();cyclic.levels=cyclic;assert.throws(()=>api.createBasis(cyclic));
});

test('basis member namespaces reject duplicate levels, prototypes, seeds, programs and authored node IDs',()=>{
  for(const select of [b=>b.levels,b=>b.levels[0].prototypes,b=>b.levels[0].seeds,b=>b.levels[0].programs,b=>b.levels[0].programs[0].nodes]){
    const b=basis(),items=select(b),isNodes=items===b.levels[0].programs[0].nodes;
    const duplicate=clone(items[isNodes?1:0]);if(isNodes)duplicate.id=items[0].id;
    items.push(duplicate);assert.throws(()=>api.createBasis(b));
  }
});

test('program graphs accept forward parents and depth32 while rejecting cycles, malformed roots and depth33',()=>{
  const l=level();l.seeds=[];l.programs=[{id:'tree',nodes:[node('root'),node('first','plain',2),node('second','plain',0)]}];
  const r=VibeActors.create(config(l));spawn(r,l.programs[0]);const b=basis([l]);assert.doesNotThrow(()=>api.prepare(api.createBasis(b),projection(b,[r],[[{generation:1,programId:'tree'}]]),TARGET));
  const chain=n=>Array.from({length:n},(_,i)=>node('n'+i,'plain',i?i-1:undefined));
  l.programs[0].nodes=chain(32);assert.doesNotThrow(()=>api.createBasis(b));l.programs[0].nodes=chain(33);assert.throws(()=>api.createBasis(b));
  for(const nodes of [[node('root','plain',0)],[node('root'),node('child')],[node('root'),node('child','plain',1)],
    [node('root'),node('a','plain',2),node('b','plain',1)],[node('root'),node('child','plain',3)]]){l.programs[0].nodes=nodes;assert.throws(()=>api.createBasis(b));}
});

test('level256, catalog4352, actor256, program64 and node64 boundaries are enforced',()=>{
  const small=id=>({...level(id),seeds:[],programs:[]});
  const b=basis(Array.from({length:256},(_,i)=>small('l'+i)));assert.doesNotThrow(()=>api.createBasis(b));b.levels.push(small('overflow'));assert.throws(()=>api.createBasis(b));
  const l=small('A');l.prototypes=Array.from({length:4352},(_,i)=>proto('p'+i));assert.doesNotThrow(()=>api.createBasis(basis([l])));l.prototypes.push(proto('overflow'));assert.throws(()=>api.createBasis(basis([l])));
  l.prototypes=[proto()];l.seeds=Array.from({length:256},(_,i)=>seed('s'+i));const actorBasis=basis([l]);assert.doesNotThrow(()=>api.prepare(api.createBasis(actorBasis),projection(actorBasis),TARGET));l.seeds.push(seed('overflow'));assert.throws(()=>api.createBasis(actorBasis));
  l.seeds=[];l.programs=Array.from({length:64},(_,i)=>({id:'p'+i,nodes:[node('root')]}));assert.doesNotThrow(()=>api.createBasis(basis([l])));l.programs.push({id:'overflow',nodes:[node('root')]});assert.throws(()=>api.createBasis(basis([l])));
  l.programs=[{id:'many',nodes:Array.from({length:64},(_,i)=>node('n'+i,'plain',i?0:undefined))}];const nodesBasis=basis([l]),r=VibeActors.create(config(l));spawn(r,l.programs[0]);assert.doesNotThrow(()=>api.prepare(api.createBasis(nodesBasis),projection(nodesBasis,[r],[[{generation:1,programId:'many'}]]),TARGET));
  l.programs[0].nodes.push(node('overflow','plain',0));assert.throws(()=>api.createBasis(nodesBasis));
});

test('witness4096 per level and16384 total allow tombstones but reject either next entry',()=>{
  const b=basis(Array.from({length:5},(_,i)=>({...level('l'+i),seeds:[]}))),p=projection(b);
  for(let i=0;i<4;i++){p.levels[i].registry.nextGeneration=4097;p.levels[i].generations=Array.from({length:4096},(_,j)=>({generation:j+1,programId:'tree'}));}
  const token=api.createBasis(b),prepared=api.prepare(token,p,TARGET);assert.equal(prepared.classifyReference(ref(dynamic(4096),4096,'l3')),'dead');
  const perLevel=clone(p);for(const l of perLevel.levels.slice(1)){l.generations=[];l.registry.nextGeneration=1;}
  perLevel.levels[0].registry.nextGeneration=4098;perLevel.levels[0].generations.push({generation:4097,programId:'tree'});assert.throws(()=>api.prepare(token,perLevel,TARGET));
  const total=clone(p);total.levels[4].registry.nextGeneration=2;total.levels[4].generations.push({generation:1,programId:'tree'});assert.throws(()=>api.prepare(token,total,TARGET));
});

test('basis32MiB budget rejects otherwise bounded catalogs before publishing a token',()=>{
  const prototypes=Array.from({length:4352},(_,i)=>proto('p'+i.toString(36).padStart(63,'0')));
  const b=basis(Array.from({length:100},(_,i)=>({levelId:'l'+i,catalogHash:CATALOG,prototypes,seeds:[],programs:[]})));
  assert.ok(Buffer.byteLength(JSON.stringify(b))>32*1024*1024);assert.throws(()=>api.createBasis(b));
});

test('projection16MiB applies both before and after session remapping',()=>{
  const id=i=>'s'+i.toString(36).padStart(63,'0'),prototypeId='p'.repeat(64);
  const seeds=Array.from({length:256},(_,i)=>seed(id(i),prototypeId,false,i?id(0):undefined));
  const b=basis(Array.from({length:256},(_,i)=>({levelId:'l'+String(i).padStart(3,'0'),catalogHash:CATALOG,prototypes:[proto(prototypeId)],seeds,programs:[]})));
  const p={version:1,sourceSession:'s',contentHash:HASH,levels:[]},max=16*1024*1024;
  // Fill complete visited levels, then a partial live seed set. Missing seeds
  // are valid deleted actors, so this stays inside every structural bound.
  let size=Buffer.byteLength(JSON.stringify(p)),overflow;
  for(const l of b.levels){
    const item={levelId:l.levelId,catalogHash:l.catalogHash,registry:clone(VibeActors.create(config(l,'s')).snapshot()),generations:[]};
    const full=Buffer.byteLength(JSON.stringify(item))+(p.levels.length?1:0);
    if(size+full<=max){p.levels.push(item);size+=full;continue;}
    overflow=clone(item);
    while(item.registry.actors.length&&size+Buffer.byteLength(JSON.stringify(item))+1>max)item.registry.actors.pop();
    if(item.registry.actors.length)p.levels.push(item);
    break;
  }
  const inputBytes=Buffer.byteLength(JSON.stringify(p));assert.ok(inputBytes<=max);assert.ok(inputBytes+(p.levels.length+1)*63>max);
  assert.ok(Buffer.byteLength(JSON.stringify(b))<32*1024*1024);const token=api.createBasis(b);
  assert.doesNotThrow(()=>api.prepare(token,p,'t'));assert.throws(()=>api.prepare(token,p,'t'.repeat(64)));
  const tooLarge={...p,levels:[...p.levels.slice(0,-1),overflow]};assert.ok(Buffer.byteLength(JSON.stringify(tooLarge))>max);assert.throws(()=>api.prepare(token,tooLarge,'t'));
});
