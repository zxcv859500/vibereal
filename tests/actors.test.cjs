'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
require('../web/runtime/actors.js');
const {create,restore}=VibeActors,MAX=Number.MAX_SAFE_INTEGER;
const clone=structuredClone;
const proto=(id='plain',controller=false)=>({id,controller});
const seed=(id,prototypeId='plain',active=true,parentId)=>({id,prototypeId,active,...(parentId===undefined?{}:{parentId})});
const config=(actors=[],catalog=[proto(),proto('controller',true)])=>({session:'run_1',levelId:'level_a',catalog,actors});
const spawn=(r,nodes=[{prototypeId:'plain'}],parent=null)=>r.planSpawn({nodes,parent});
const commitSpawn=(r,nodes,parent)=>r.commit(spawn(r,nodes,parent));
const ref=(actorId,generation=0,extra={})=>({session:'run_1',levelId:'level_a',actorId,generation,...extra});
function unchanged(r,fn,match){const before=r.snapshot();assert.throws(fn,match);assert.deepEqual(r.snapshot(),before);}
function initialSnapshot(c){return create(c).snapshot();}

test('empty registry and copied immutable seeds/catalog/returns',()=>{
  const empty=create(config());assert.deepEqual(empty.snapshot(),{session:'run_1',levelId:'level_a',revision:0,nextGeneration:1,actors:[]});
  assert.equal(empty.reference('missing'),null);assert.equal(empty.resolve(null),null);
  const c=config([seed('root'),seed('child','plain',true,'root')]);const r=create(c),root=r.reference('root');
  c.actors[0].active=false;c.actors[1].parentId='missing';c.catalog[0].controller=true;c.catalog.length=0;
  assert.equal(r.isActive(root),true);assert.equal(r.resolve(root).effectiveActive,true);
  assert.throws(()=>{root.generation=10;},TypeError);
  const view=r.snapshot();assert.throws(()=>{view.actors[0].active=false;},TypeError);
  assert.throws(()=>{r.resolve(root).prototypeId='different';},TypeError);
  assert.equal(r.resolve(root).prototypeId,'plain');
});

test('optional project version is bounded and survives lifecycle configuration validation',()=>{
  assert.doesNotThrow(()=>create({...config(),projectVersion:37}));
  for(const projectVersion of [0,38,1.5,'37',null])
    assert.throws(()=>create({...config(),projectVersion}),/정수 범위/);
});

test('spawn validates forward parent indices and commits all members in one revision',()=>{
  const r=create(config([seed('anchor')])),before=r.snapshot();
  const nodes=[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:2},{prototypeId:'plain',parentIndex:0,active:false}];
  const p=spawn(r,nodes,r.reference('anchor'));assert.deepEqual(r.snapshot(),before);
  const preview=r.inspectPlan(p);assert.equal(preview.rootRef.actorId,'rt_1_0');assert.equal(preview.snapshot.revision,1);
  assert.deepEqual(preview.added.map(x=>x.actorId),['rt_1_0','rt_1_1','rt_1_2']);
  nodes[1].parentIndex=1;nodes[0].prototypeId='missing';
  const result=r.commit(p);assert.deepEqual(result,preview);assert.equal(result.changed,true);
  assert.equal(r.resolve(result.added[1]).parentId,'rt_1_2');
  assert.equal(r.resolve(result.added[2]).active,false);assert.equal(r.isActive(result.added[1]),false);
  assert.equal(r.isActive(result.rootRef),true);assert.deepEqual(result.activated,[]);assert.deepEqual(result.deactivated,[]);
  assert.equal(r.snapshot().nextGeneration,2);
});

test('destroy cascades across generation ownership while preserving weak refs and external parent',()=>{
  const r=create(config([seed('anchor')]));
  const a=commitSpawn(r,[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}],r.reference('anchor'));
  const b=commitSpawn(r,[{prototypeId:'plain'}],a.added[1]);const weak=clone(b.rootRef);
  const result=r.commit(r.planDestroy(a.rootRef));
  assert.deepEqual(result.removed.map(x=>x.actorId),['rt_1_0','rt_1_1','rt_2_0']);
  assert.deepEqual(result.deactivated,[]);assert.equal(r.exists(weak),false);assert.equal(r.isActive(weak),false);
  assert.deepEqual(weak,b.rootRef);assert.equal(r.exists(r.reference('anchor')),true);
  assert.equal(r.resolve(a.rootRef),null);assert.equal(r.reference('rt_1_0'),null);
  const c=commitSpawn(r);assert.equal(c.rootRef.actorId,'rt_3_0');assert.equal(r.exists(weak),false);
});

test('parent activation changes effective descendants, not their own flag; controller0/1 are valid',()=>{
  const r=create(config([seed('root','plain',false),seed('hero','controller',true,'root'),seed('leaf','plain',true,'hero')]));
  assert.equal(r.exists(r.reference('hero')),true);assert.equal(r.isActive(r.reference('hero')),false);
  let result=r.commit(r.planSetActive(r.reference('root'),true));
  assert.deepEqual(result.activated.map(x=>x.actorId),['root','hero','leaf']);assert.deepEqual(result.added,[]);
  assert.equal(r.resolve(r.reference('hero')).active,true);
  result=r.commit(r.planSetActive(r.reference('root'),false));
  assert.deepEqual(result.deactivated.map(x=>x.actorId),['root','hero','leaf']);
  const hiddenChange=r.commit(r.planSetActive(r.reference('hero'),false));
  assert.equal(hiddenChange.changed,true);assert.deepEqual(hiddenChange.deactivated,[]);
  r.commit(r.planSetActive(r.reference('root'),true));assert.equal(r.isActive(r.reference('hero')),false);
  r.commit(r.planDestroy(r.reference('root')));assert.equal(r.snapshot().actors.length,0);
});

test('activation and spawn reject a second effective controller atomically, inactive controllers may coexist',()=>{
  const r=create(config([seed('hero','controller'),seed('off','plain',false),seed('reserve','controller',true,'off')]));
  unchanged(r,()=>r.planSetActive(r.reference('off'),true),/controller/);
  unchanged(r,()=>spawn(r,[{prototypeId:'controller'}]),/controller/);
  const extra=commitSpawn(r,[{prototypeId:'controller',active:false}]);assert.equal(r.exists(extra.rootRef),true);
  r.commit(r.planDestroy(r.reference('hero')));
  r.commit(r.planSetActive(r.reference('off'),true));assert.equal(r.isActive(r.reference('reserve')),true);
  unchanged(r,()=>r.planSetActive(extra.rootRef,true),/controller/);
  r.commit(r.planDestroy(r.reference('off')));r.commit(r.planSetActive(extra.rootRef,true));assert.equal(r.isActive(extra.rootRef),true);
});

test('opaque plans reject foreign registry, forged tokens, stale revision and replay',()=>{
  const r=create(config()),other=create(config());const a=spawn(r),b=spawn(r);
  assert.equal(Object.keys(a).length,0);assert.equal(Object.isFrozen(a),true);
  unchanged(other,()=>other.commit(a),/등록부/);unchanged(r,()=>r.commit({}),/등록부/);
  const preview=r.inspectPlan(a);assert.throws(()=>{preview.snapshot.actors[0].id='forged';},TypeError);
  r.commit(a);unchanged(r,()=>r.commit(a),/이미 사용/);unchanged(r,()=>r.commit(b),/오래된/);
  assert.throws(()=>r.inspectPlan(b),/오래된/);assert.throws(()=>r.inspectPlan(a),/이미 사용/);
});

test('no-op revision is preserved, token consumed, other current plans remain valid',()=>{
  const r=create(config([seed('a')]));const pending=spawn(r),same=r.planSetActive(r.reference('a'),true);
  const result=r.commit(same);assert.equal(result.changed,false);assert.equal(result.snapshot.revision,0);
  for(const k of ['added','removed','activated','deactivated'])assert.deepEqual(result[k],[]);
  unchanged(r,()=>r.commit(same),/이미 사용/);r.commit(pending);assert.equal(r.snapshot().revision,1);
  for(const stale of [null,ref('gone'),ref('a',0,{session:'older'}),ref('a',0,{levelId:'other'}),ref('a',1),ref('a',MAX)]){
    assert.equal(r.exists(stale),false);assert.equal(r.isActive(stale),false);
    const before=r.snapshot();const no=r.commit(r.planDestroy(stale));assert.equal(no.changed,false);assert.deepEqual(r.snapshot(),before);
    unchanged(r,()=>r.planSetActive(stale,true),/대상/);
  }
});

test('generation allocation skips all authored IDs even if deleted and never reuses a generation',()=>{
  const c=config([seed('rt_1_0'),seed('rt_2_1')]),r=create(c);
  r.commit(r.planDestroy(r.reference('rt_1_0')));r.commit(r.planDestroy(r.reference('rt_2_1')));
  const result=commitSpawn(r,[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}]);
  assert.equal(result.rootRef.generation,3);assert.equal(result.snapshot.nextGeneration,4);
  r.commit(r.planDestroy(result.rootRef));assert.equal(commitSpawn(r).rootRef.generation,4);
});

test('all invalid spawn graphs leave generation, revision and membership untouched',()=>{
  const r=create(config([seed('anchor')]));
  const bad=[
    {nodes:[],parent:null}, {nodes:[{prototypeId:'missing'}],parent:null},
    {nodes:[{prototypeId:'plain',parentIndex:0}],parent:null},
    {nodes:[{prototypeId:'plain'},{prototypeId:'plain'}],parent:null},
    {nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:1}],parent:null},
    {nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:2},{prototypeId:'plain',parentIndex:1}],parent:null},
    {nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:2}],parent:null},
    {nodes:[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0.5}],parent:null},
    {nodes:[{prototypeId:'plain',active:null}],parent:null},
    {nodes:[{prototypeId:'plain',active:1}],parent:null},
    {nodes:[{prototypeId:'plain',extra:true}],parent:null},
    {nodes:[{prototypeId:'plain'}]}, {nodes:[{prototypeId:'plain'}],parent:''},
    {nodes:[{prototypeId:'plain'}],parent:ref('missing')},
    {nodes:[{prototypeId:'plain'}],parent:ref('anchor',0,{levelId:'other'})},
    {nodes:[{prototypeId:'plain'}],parent:null,extra:true},
    {nodes:[,],parent:null}
  ];
  for(const request of bad)unchanged(r,()=>r.planSpawn(request));
  assert.equal(commitSpawn(r).rootRef.generation,1);
});

test('depth32 accepts forward-index trees and depth33 rejects both spawn and restore',()=>{
  const nodes=Array.from({length:32},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:i-1}:{})}));
  const r=create(config()),made=commitSpawn(r,nodes);assert.equal(made.added.length,32);
  unchanged(r,()=>spawn(r,[{prototypeId:'plain'}],made.added[31]),/깊이/);
  const c=config(Array.from({length:33},(_,i)=>seed('n'+i,'plain',true,i?'n'+(i-1):undefined)));
  assert.throws(()=>create(c),/깊이/);
  const bad=clone(r.snapshot());bad.actors.push({id:'rt_1_w',generation:1,prototypeId:'plain',active:true,parentId:'rt_1_v'});
  assert.throws(()=>restore(config(),bad),/깊이/);
});

test('live256 includes inactive actors; destroy releases capacity without recycling identity',()=>{
  const r=create(config(Array.from({length:255},(_,i)=>seed('a'+i,'plain',false))));
  const extra=commitSpawn(r);assert.equal(r.snapshot().actors.length,256);
  unchanged(r,()=>spawn(r),/256/);
  r.commit(r.planDestroy(extra.rootRef));const next=commitSpawn(r);assert.equal(next.rootRef.generation,2);
  assert.equal(r.snapshot().actors.length,256);
  assert.throws(()=>create(config(Array.from({length:257},(_,i)=>seed('a'+i)))),/개수/);
});

test('catalog4352 accepts nonrendering prototypes; duplicate/unknown/null controller rejected',()=>{
  const catalog=Array.from({length:4352},(_,i)=>proto('p'+i));const c=config([seed('root','p4351')],catalog);
  assert.equal(create(c).exists(ref('root')),true);
  assert.throws(()=>create({...c,catalog:[...catalog,proto('overflow')]}),/개수/);
  assert.throws(()=>create(config([],[proto(),proto()])),/중복/);
  assert.throws(()=>create(config([seed('a','absent')])),/prototype/);
  for(const value of [null,0,undefined,'false'])assert.throws(()=>create(config([],[{id:'plain',controller:value}])));
});

test('create and typed ref reject malformed shapes without treating them as dead refs',()=>{
  const r=create(config([seed('a')]));
  for(const bad of [undefined,false,0,'a',[],{}, {...ref('a'),extra:true},{...ref('a'),generation:null},{...ref('a'),generation:1.2},{...ref('a'),generation:MAX+1},{...ref('a'),actorId:''}]){
    for(const method of ['exists','isActive','resolve','planDestroy'])unchanged(r,()=>r[method](bad));
  }
  for(const mutate of [c=>delete c.actors,c=>c.extra=1,c=>c.session='',c=>c.levelId='한글',c=>c.actors=null,c=>c.catalog=null,
    c=>c.actors.push(seed('a')),c=>c.actors[0].parentId=null,c=>c.actors[0].parentId='',c=>c.actors[0].generation=0,c=>c.actors[0].active=null,
    c=>c.actors[0].parentId='missing',c=>c.actors[0].parentId='a',c=>c.actors[0].active=1]){
    const c=config([seed('a')]);mutate(c);assert.throws(()=>create(c));
  }
  assert.throws(()=>create(new Date()));
  const accessor=config();Object.defineProperty(accessor,'actors',{get(){throw new Error('should not run');},enumerable:true});
  assert.throws(()=>create(accessor),/JSON 데이터/);
});

test('restore retains weak identities and deleted seeds, preserves holes, and clones input',()=>{
  const c=config([seed('a'),seed('deleted')]),r=create(c);
  const batch=commitSpawn(r,[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0},{prototypeId:'plain',parentIndex:0}],r.reference('a'));
  r.commit(r.planDestroy(batch.added[1]));r.commit(r.planDestroy(r.reference('deleted')));
  r.commit(r.planSetActive(batch.rootRef,false));const data=clone(r.snapshot());
  const resumed=restore(c,data);assert.deepEqual(resumed.snapshot(),r.snapshot());
  assert.equal(resumed.exists(batch.added[2]),true);assert.equal(resumed.isActive(batch.added[2]),false);
  assert.equal(resumed.exists(batch.added[1]),false);assert.equal(resumed.reference('deleted'),null);
  data.actors[0].active=false;data.nextGeneration=500;assert.equal(resumed.isActive(ref('a')),true);
  assert.equal(commitSpawn(resumed).rootRef.generation,2);
});

test('restore requires a snapshot and never silently recreates deleted authored actors',()=>{
  const c=config([seed('deleted')]),r=create(c);r.commit(r.planDestroy(r.reference('deleted')));
  assert.throws(()=>restore(c),/snapshot/);
  for(const missing of [undefined,null,false,0,'',[],{}])assert.throws(()=>restore(c,missing));
  assert.deepEqual(restore(c,r.snapshot()).snapshot().actors,[]);
  assert.equal(r.reference('deleted'),null);
});

test('restore rejects wrong run/level, seed identity mutations and invalid generation IDs',()=>{
  const c=config([seed('a'),seed('b','plain',true,'a')]),r=create(c);commitSpawn(r);
  const valid=r.snapshot();
  const changes=[s=>s.session='other',s=>s.levelId='other',s=>s.revision=-1,s=>s.revision=MAX+1,s=>s.nextGeneration=0,s=>s.nextGeneration=1,
    s=>s.actors.push(clone(s.actors[0])),s=>s.actors[0].prototypeId='controller',s=>delete s.actors[1].parentId,
    s=>s.actors[0].id='forgedSeed',s=>s.actors[2].id='rt_01_0',s=>s.actors[2].id='rt_1_00',s=>s.actors[2].id='rt_1_74',
    s=>s.actors[2].id='rt_2_0',s=>s.actors[2].id='freeform',s=>s.actors[2].generation=0,
    s=>s.actors[2].parentId='missing',s=>s.actors[2].parentId=s.actors[2].id,s=>s.actors[2].active=null,s=>s.actors[2].extra=true,s=>s.unknown=1];
  for(const change of changes){const s=clone(valid);change(s);assert.throws(()=>restore(c,s));assert.deepEqual(r.snapshot(),valid);}
});

test('restored generations require root0 and same-generation descendant paths; root parent is older',()=>{
  const c=config(),r=create(c),a=commitSpawn(r,[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}]);
  const b=commitSpawn(r,[{prototypeId:'plain'}],a.rootRef),good=r.snapshot();assert.deepEqual(restore(c,good).snapshot(),good);
  for(const change of [s=>{s.actors=s.actors.filter(x=>x.id!=='rt_1_0');s.actors[0].parentId='rt_2_0';delete s.actors[1].parentId;},
    s=>delete s.actors[1].parentId,s=>s.actors[1].parentId='rt_2_0',
    s=>{s.actors[0].parentId='rt_2_0';delete s.actors[2].parentId;}]){
    const s=clone(good);change(s);assert.throws(()=>restore(c,s));
  }
  assert.equal(r.exists(b.rootRef),true);
});

test('safe integer generation/revision boundaries reject changes before mutation but permit no-op',()=>{
  const c=config([seed('a')]),snapshot=clone(initialSnapshot(c));snapshot.nextGeneration=MAX-1;
  const r=restore(c,snapshot),last=commitSpawn(r);assert.equal(last.rootRef.generation,MAX-1);assert.equal(r.snapshot().nextGeneration,MAX);
  unchanged(r,()=>spawn(r),/세대/);r.commit(r.planDestroy(last.rootRef));unchanged(r,()=>spawn(r),/세대/);
  const end=clone(r.snapshot());end.revision=MAX;const exhausted=restore(c,end);
  assert.equal(exhausted.commit(exhausted.planSetActive(exhausted.reference('a'),true)).changed,false);
  assert.equal(exhausted.commit(exhausted.planDestroy(null)).changed,false);
  unchanged(exhausted,()=>exhausted.planSetActive(exhausted.reference('a'),false),/revision/);
  unchanged(exhausted,()=>exhausted.planDestroy(exhausted.reference('a')),/revision/);
  const room=clone(end);room.nextGeneration=1;const atRevision=restore(c,room);unchanged(atRevision,()=>spawn(atRevision),/revision/);
});

test('deterministic spawn/delete/activate schedule and snapshot restore across repeated visits',()=>{
  function play(){const c=config([seed('anchor')]);let r=create(c),weak=null;const snapshots=[];
    for(let i=0;i<80;i++){
      const a=commitSpawn(r,[{prototypeId:'plain'},{prototypeId:'plain',parentIndex:0}],r.reference('anchor'));
      if(weak)assert.equal(r.exists(weak),false);
      r.commit(r.planSetActive(a.rootRef,false));r=restore(c,JSON.parse(JSON.stringify(r.snapshot())));
      assert.equal(r.exists(a.added[1]),true);assert.equal(r.isActive(a.added[1]),false);
      r.commit(r.planDestroy(a.rootRef));weak=a.rootRef;snapshots.push(r.snapshot());
    }return snapshots;}
  const first=play(),second=play();assert.deepEqual(first,second);assert.equal(first.at(-1).actors.length,1);assert.equal(first.at(-1).nextGeneration,81);
});

test('canonical fixtures replay transactions and reference queries shared with Go wire validation',()=>{
  const fixtures=JSON.parse(fs.readFileSync(path.join(__dirname,'fixtures/actor-registry.json'),'utf8'));
  assert.equal(fixtures.format,1);
  for(const fixture of fixtures.cases){
    let r=fixture.initialSnapshot?restore(fixture.config,fixture.initialSnapshot):create(fixture.config);
    for(const [index,step] of fixture.steps.entries()){
      const op=step.operation;let result;
      switch(op.type){
        case 'initial':assert.equal(index,0);break;
        case 'spawn':result=r.commit(spawn(r,op.nodes,op.parent));break;
        case 'destroy':result=r.commit(r.planDestroy(op.target));break;
        case 'active':result=r.commit(r.planSetActive(op.target,op.value));break;
        case 'restoreReordered':r=restore(fixture.config,{...r.snapshot(),actors:[...r.snapshot().actors].reverse()});break;
        case 'rejectSpawn':unchanged(r,()=>spawn(r,op.nodes,op.parent));break;
        case 'rejectActive':unchanged(r,()=>r.planSetActive(op.target,op.value));break;
        default:assert.fail('Unknown fixture operation '+op.type);
      }
      assert.deepEqual(result,step.result,fixture.name+' result '+index);
      assert.deepEqual(r.snapshot(),step.snapshot,fixture.name+' snapshot '+index);
      const restored=restore(fixture.config,step.snapshot);
      for(const check of step.references){
        assert.equal(r.exists(check.ref),check.exists,fixture.name+' exists '+index);
        assert.equal(r.isActive(check.ref),check.active,fixture.name+' active '+index);
        assert.equal(restored.exists(check.ref),check.exists);assert.equal(restored.isActive(check.ref),check.active);
      }
    }
  }
});
