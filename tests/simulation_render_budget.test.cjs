'use strict';
// Internal baked vertex metadata guards; no native resource allocation is mocked as a GPU pass.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=global;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+name+'.js');
const clone=structuredClone;
const object=(id,components={},extra={})=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components,...extra});
const hero=()=>object('hero',{controller:{speed:4,jump:6}},{x:-5});
const box=(id='box',extra={})=>object(id,{render:{shape:'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]}},extra);
const logic=(rules=[])=>({version:7,variables:[],signals:[],functions:[],rules});
const action=(id,enabled)=>({type:'visible',target:{kind:'actor',actor:id},enabled});
const rule=actions=>({id:'show',name:'show',event:{type:'timer',seconds:.01},conditions:[],actions,once:true});
const savedLogic=visible=>({variables:{},once:[],visible,collision:{},transforms:{}});
function fixture(objects=[hero()],extras=[box()],counts={hero:0,box:3},environmentVertices=0,behavior){
  const source={version:10,name:'draw budget',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects,...(behavior?{logic:behavior}:{})};
  const prototypes=[...objects,...extras].map(o=>({id:o.id,object:clone(o)}));
  const context={config:{session:'run',levelId:'room',catalog:prototypes.map(p=>({id:p.id,controller:!!p.object.components?.controller})),actors:objects.map(o=>({id:o.id,prototypeId:o.id,active:true,...(o.parentId?{parentId:o.parentId}:{})}))},prototypes,
    renderBudget:{environmentVertices,prototypeVertices:prototypes.map(p=>({prototypeId:p.id,vertices:counts[p.id]}))}};
  return {source,context};
}
function start(f){
  const Original=VibePhysics.World;let world,created=0;
  VibePhysics.World=class extends Original{constructor(...args){super(...args);world=this;created++;}};
  try{return {runtime:VibeSimulation.create(f.source,[],[],f.context),world};}
  catch(error){error.constructedWorlds=created;throw error;}
  finally{VibePhysics.World=Original;}
}
const spawn=(r,nodes,parent=null)=>r.spawn({nodes,parent});
const activeBodyIDs=w=>w.raw.bodies.map(b=>b.id);
function rejectedBeforeWorld(f,pattern){assert.throws(()=>start(f),e=>e.constructedWorlds===0&&(!pattern||pattern.test(e.message)));}

test('draw metadata is strict, complete, immutable and measured in triangle-list vertices',()=>{
  const base=fixture();
  const changes=[f=>f.context.renderBudget=null,f=>f.context.renderBudget.extra=0,f=>delete f.context.renderBudget.environmentVertices,
    f=>f.context.renderBudget.prototypeVertices=null,f=>f.context.renderBudget.prototypeVertices.pop(),
    f=>f.context.renderBudget.prototypeVertices[1]={prototypeId:'hero',vertices:0},f=>f.context.renderBudget.prototypeVertices[1].prototypeId='unknown',
    f=>f.context.renderBudget.prototypeVertices[1].extra=0,f=>f.context.renderBudget.prototypeVertices[1].vertices=0,
    f=>f.context.renderBudget.prototypeVertices[0].vertices=3,f=>f.context.renderBudget.prototypeVertices=new Array(2)];
  for(const value of [null,false,'3',-3,1,1.5,600003,NaN,Infinity]){
    changes.push(f=>f.context.renderBudget.environmentVertices=value,f=>f.context.renderBudget.prototypeVertices[1].vertices=value);
  }
  for(const change of changes){const f=clone(base);change(f);rejectedBeforeWorld(f);}
  const f=fixture([hero()], [box()],{hero:0,box:600000}),before=clone(f),{runtime:r}=start(f);
  f.context.renderBudget.environmentVertices=600000;f.context.renderBudget.prototypeVertices[1].vertices=0;
  const first=spawn(r,[{prototypeId:'box'}]);assert.equal(first.rootRef.generation,1);
  assert.throws(()=>spawn(r,[{prototypeId:'box'}]),/600,000/);assert.equal(r.snapshot().registry.actors.length,2);
  assert.deepEqual(before.source,f.source);r.dispose();
  const legacy=fixture();delete legacy.context.renderBudget;start(legacy).runtime.dispose();
});

test('initial draw accepts exactly 600000 and rejects 600003 before physics exists',()=>{
  const f=fixture([hero(),box()],[],{hero:0,box:300000},300000),before=clone(f),{runtime:r}=start(f);
  assert.deepEqual(f,before);r.dispose();
  const over=clone(f);over.context.renderBudget.environmentVertices=300003;rejectedBeforeWorld(over,/600,000/);
  const empty=fixture([],[],{},600000);start(empty).runtime.dispose();
});

test('restored visibility is checked as a complete state before bodies or replayed visibility actions',()=>{
  const f=fixture([hero(),box('a'),box('b')],[],{hero:0,a:300000,b:300000},3,logic());
  f.source.visit={hidden:[],remaining:null,logic:savedLogic({a:false,b:true})};
  const registry=VibeActors.create(f.context.config);
  f.context.visit={registry:registry.snapshot(),placements:f.source.objects.map(o=>({id:o.id,position:[o.x,o.y,o.z],rotation:[0,0,0],scale:1,scale3:[1,1,1]})),camera:{controller:registry.reference('hero'),focus:[-5,0,0]},collected:0};
  const before=clone(f),{runtime:r}=start(f);assert.deepEqual(r.snapshot().hidden,['a']);assert.deepEqual(f,before);r.dispose();
  const over=clone(f);over.source.visit.logic.visible.a=true;rejectedBeforeWorld(over,/600,000/);
});

test('one shared prototype costs every visible spawned instance and rejection preserves generation and real bodies',()=>{
  const f=fixture([hero()],[box()],{hero:0,box:199998},6),{runtime:r,world}=start(f);
  const made=spawn(r,[{prototypeId:'box'},{prototypeId:'box',parentIndex:0},{prototypeId:'box',parentIndex:0}]);
  assert.equal(made.added.length,3);const before=r.snapshot(),bodies=activeBodyIDs(world),old=world.prepareAffine;let prepared=0;
  world.prepareAffine=function(...args){prepared++;return old.apply(this,args);};
  assert.throws(()=>spawn(r,[{prototypeId:'box'}]),/600,000/);assert.equal(prepared,0);assert.deepEqual(r.snapshot(),before);assert.deepEqual(activeBodyIDs(world),bodies);
  r.destroy(made.rootRef);const next=spawn(r,[{prototypeId:'box'}]);assert.equal(next.rootRef.generation,2);r.dispose();
});

test('effective ancestor activation is one atomic draw decision, including newly attached children',()=>{
  const f=fixture([hero()],[box()],{hero:0,box:300000}),{runtime:r,world}=start(f);
  const graph=spawn(r,[{prototypeId:'box',active:false},{prototypeId:'box',parentIndex:0},{prototypeId:'box',parentIndex:0}]);
  const fourth=spawn(r,[{prototypeId:'box'}],graph.rootRef);const before=r.snapshot(),bodies=activeBodyIDs(world),old=world.prepareAffine;let prepared=0;
  world.prepareAffine=function(...args){prepared++;return old.apply(this,args);};
  assert.throws(()=>r.setActive(graph.rootRef,true),/600,000/);assert.equal(prepared,0);assert.deepEqual(r.snapshot(),before);assert.deepEqual(activeBodyIDs(world),bodies);
  r.destroy(fourth.rootRef);r.destroy(graph.added[2]);r.setActive(graph.rootRef,true);assert.equal(r.isActive(graph.added[1]),true);
  assert.equal(r.snapshot().registry.actors.length,3);r.dispose();
});

test('visible show rejects before state write while hide then show in the same action flow frees capacity',()=>{
  for(const freesFirst of [false,true]){
    const actions=[...(freesFirst?[action('b',false)]:[]),action('a',true)];
    const f=fixture([hero(),box('a'),box('b')],[],{hero:0,a:300000,b:300000},3,logic([rule(actions)]));
    f.source.visit={hidden:[],remaining:null,logic:savedLogic({a:false})};
    const {runtime:r,world}=start(f),before=r.snapshot(),bodies=activeBodyIDs(world);
    if(freesFirst){r.advance(.02);assert.equal(r.snapshot().logic.visible.a,true);assert.equal(r.snapshot().logic.visible.b,false);assert.deepEqual(r.snapshot().hidden,['b']);}
    else {assert.throws(()=>r.advance(.02),/600,000/);assert.deepEqual(r.snapshot().logic.visible,{a:false});assert.deepEqual(r.snapshot().registry,before.registry);assert.deepEqual(activeBodyIDs(world),bodies);}
    r.dispose();
  }
});

test('hidden parent does not hide children but a non-rendered actor costs zero',()=>{
  const parent=box('parent'),child=box('child',{parentId:'parent'});
  const f=fixture([hero(),parent,child],[],{hero:0,parent:600000,child:600000},3,logic());
  f.source.visit={hidden:[],remaining:null,logic:savedLogic({parent:false})};
  rejectedBeforeWorld(f,/600,000/);
  f.context.renderBudget.environmentVertices=0;const {runtime:r}=start(f);assert.deepEqual(r.snapshot().hidden,['parent']);r.dispose();
});

test('collected hidden actors stay outside the draw total even when visibility is set true',()=>{
  const crystal={id:'crystal',name:'crystal',type:'crystal',x:3,y:0,z:0,scale:1};
  const f=fixture([hero(),crystal],[box()],{hero:0,crystal:600000,box:600000},0,logic([rule([action('crystal',true)])]));
  f.source.visit={hidden:['crystal'],remaining:null,logic:savedLogic({})};
  const {runtime:r}=start(f);spawn(r,[{prototypeId:'box'}]);r.advance(.02);
  assert.equal(r.snapshot().logic.visible.crystal,true);assert.ok(r.snapshot().hidden.includes('crystal'));assert.equal(r.snapshot().status.collected,1);r.dispose();
});

test('decoded baked metadata counts instances independently from byte-identical resident mesh sharing',()=>{
  global.THREE=require('../web/vendor/three.min.js');require('../web/render/art.js');require('../web/runtime/mesh.js');
  global.encodeVertices=values=>Buffer.from(values.buffer,values.byteOffset,values.byteLength).toString('base64');
  const f=fixture([hero(),box('a')],[box('b')],{hero:0,a:3,b:3});
  const baked=VibeMesh.bakeRuntimeCatalog({theme:f.source.theme,prototypes:f.context.prototypes});
  assert.equal(baked.parts.length,1);const vertexCounts=new Map(baked.parts.map(p=>[p.id,p.indices?Buffer.from(p.indices,'base64').length/4:Buffer.from(p.vertices,'base64').length/24]));
  const count=vertexCounts.values().next().value;assert.ok(count>=3&&count%3===0);
  f.context.renderBudget={environmentVertices:600000-2*count,prototypeVertices:baked.prototypeMeshes.map(p=>({prototypeId:p.prototypeId,vertices:p.meshKey===null?0:vertexCounts.get(p.meshKey)}))};
  const {runtime:r}=start(f);spawn(r,[{prototypeId:'b',transform:{position:[3,0,0]}}]);
  assert.throws(()=>spawn(r,[{prototypeId:'a'}]),/600,000/);r.dispose();
});
