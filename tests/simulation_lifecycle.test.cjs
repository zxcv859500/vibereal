'use strict';
// Internal compiled-context integration, not authoring-schema or native GPU tests.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=global;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','runtime/checkpoint_codec','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','runtime/checkpoint_identity','runtime/checkpoint_bundle'])require('../web/'+name+'.js');
const gameUIRuntime=require('../web/game-ui/runtime.js');global.VibeGameUIRuntime=gameUIRuntime;
const clone=structuredClone,H=VibeTransforms;
const collider=(kind='static',size=[1,1,1])=>({kind,shape:'box',mass:1,friction:.5,bounce:0,size,offset:[0,size[1]/2,0]});
const entity=(id,components={},x=0,y=0,z=0)=>({id,name:id,type:'entity',x,y,z,scale:1,components});
const hero=()=>entity('hero',{controller:{speed:4,jump:6}},-5,0,0);
const def=(id,type='number',initial=0)=>({id,name:id,type,initial,scope:'level'});
const variable=variable=>({kind:'variable',variable}),event=field=>({kind:'event',field});
const actor=actor=>({kind:'actor',actor});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const logic=(variables=[],rules=[],functions=[])=>({version:6,variables,rules,functions,signals:[]});
const scene=(objects=[],behavior)=>({version:10,name:'실행 수명 검사',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects,...(behavior?{logic:behavior}:{})});
function context(source,extras=[],session='run'){
  const prototypes=[...source.objects.map(o=>({id:o.id,object:clone(o)})),...extras.map(o=>({id:o.id,object:clone(o)}))];
  return {config:{session,levelId:'room',catalog:prototypes.map(p=>({id:p.id,controller:p.object.type==='player'||!!p.object.components?.controller})),actors:source.objects.map(o=>({id:o.id,prototypeId:o.id,active:true,...(o.parentId?{parentId:o.parentId}:{})}))},prototypes};
}
function start(source,ctx=context(source)){
  const Original=VibePhysics.World;let world;
  VibePhysics.World=class extends Original{constructor(...args){super(...args);world=this;}};
  try{return {runtime:VibeSimulation.create(source,[],[],ctx),world,source,context:ctx};}
  finally{VibePhysics.World=Original;}
}
const spawn=(r,id,position=[0,0,0],extra={})=>r.spawn({nodes:[{prototypeId:id,transform:{position},...extra}],parent:null});
function advance(r,seconds){for(let remaining=seconds;remaining>1e-10;remaining-=1/60)r.advance(Math.min(remaining,1/60));}
const pose=(r,id)=>r.snapshot().poses.find(p=>p.id===id);
const near=(a,b,epsilon=1e-7)=>assert.ok(Math.abs(a-b)<=epsilon,`${a} != ${b}`);

test('spawn changes real physics membership, pause by activation preserves velocity, destruction removes body and pose',()=>{
  const s=scene([hero()]),box=entity('box',{collider:collider('dynamic')});const {runtime:r,world}=start(s,context(s,[box]));
  const original=clone(s),a=spawn(r,'box',[2,5,0]);assert.equal(world.raw.bodies.length,3);
  advance(r,.1);assert.ok(pose(r,a.rootRef.actorId).p[1]<5);assert.ok(r.readProperty('physics.velocity.y',a.rootRef)<0);
  const before=clone(pose(r,a.rootRef.actorId)),velocity=r.readProperty('physics.velocity.y',a.rootRef);
  r.setActive(a.rootRef,false);assert.equal(world.raw.bodies.length,2);assert.equal(r.exists(a.rootRef),true);assert.equal(r.isActive(a.rootRef),false);
  advance(r,.2);assert.deepEqual(pose(r,a.rootRef.actorId),before);near(r.readProperty('physics.velocity.y',a.rootRef),velocity);
  assert.equal(r.readProperty('collision.enabled',a.rootRef),false);assert.ok(r.snapshot().hidden.includes(a.rootRef.actorId));
  r.setActive(a.rootRef,true);assert.equal(world.raw.bodies.length,3);advance(r,.1);assert.ok(pose(r,a.rootRef.actorId).p[1]<before.p[1]);
  r.destroy(a.rootRef);assert.equal(r.exists(a.rootRef),false);assert.equal(pose(r,a.rootRef.actorId),undefined);assert.equal(world.raw.bodies.length,2);
  assert.throws(()=>r.readProperty('physics.velocity.y',a.rootRef));assert.deepEqual(s,original);world.dispose();
});

test('component diagnostics follow lifecycle activation and omit destroyed actors',()=>{
  const s=scene([hero()]),box=entity('box',{collider:collider('dynamic')});const {runtime:r,world}=start(s,context(s,[box]));
  const spawned=spawn(r,'box',[2,3,0]),id=spawned.rootRef.actorId;
  let entry=r.snapshot().componentTrace.entries.find(value=>value.id===id);
  assert.ok(entry);assert.equal(entry.active,true);assert.equal(entry.body.attached,true);assert.equal(entry.body.kind,'dynamic');
  r.setActive(spawned.rootRef,false);
  entry=r.snapshot().componentTrace.entries.find(value=>value.id===id);
  assert.ok(entry);assert.equal(entry.active,false);assert.equal(entry.visible,false);assert.equal(entry.body.attached,false);assert.equal(entry.body.collisionEnabled,false);
  r.setActive(spawned.rootRef,true);
  entry=r.snapshot().componentTrace.entries.find(value=>value.id===id);
  assert.ok(entry);assert.equal(entry.active,true);assert.equal(entry.body.attached,true);
  r.destroy(spawned.rootRef);
  assert.equal(r.snapshot().componentTrace.entries.some(value=>value.id===id),false);
  world.dispose();
});

test('hinge constraints follow endpoint activation, rollback and destruction in a live simulation',()=>{
  const door=entity('door',{collider:collider('dynamic'),hinge:{connectedTo:'frame',anchor:[-.5,0,0],connectedAnchor:[.5,0,0],
    axis:[0,1,0],connectedAxis:[0,1,0],lowerLimit:-20,upperLimit:20,maxForce:1000,collideConnected:false}},1,2,0);
  const frame=entity('frame',{collider:collider('static')},0,2,0),source=scene([hero(),door,frame]);
  const ctx=context(source);ctx.config.projectVersion=37;
  const {runtime,world}=start(source,ctx);
  assert.equal(world.raw.constraints.length,1,'source compilation creates the authored hinge constraint');
  assert.throws(()=>runtime.destroy(runtime.reference('frame')),/경첩|hinge/,'a referenced endpoint remains until its joint owner is removed');
  assert.equal(world.raw.constraints.length,1,'a rejected lifecycle plan leaves the constraint intact');
  runtime.setActive(runtime.reference('frame'),false);
  assert.equal(runtime.isActive(runtime.reference('frame')),false);
  assert.equal(world.raw.constraints.length,0,'deactivation suspends the hinge while retaining both bodies');
  runtime.setActive(runtime.reference('frame'),true);
  assert.equal(world.raw.constraints.length,1,'activation recreates the hinge for both attached endpoints');
  runtime.destroy(runtime.reference('door'));
  assert.equal(world.raw.constraints.length,0,'destroying the hinge owner releases its constraint');
  world.dispose();
});

test('checkpoint restore rebuilds authored hinge joints from project version 37',()=>{
  const door=entity('door',{collider:collider('dynamic'),hinge:{connectedTo:'frame',anchor:[-.5,0,0],connectedAnchor:[.5,0,0],
    axis:[0,1,0],connectedAxis:[0,1,0],lowerLimit:-20,upperLimit:20,maxForce:1000,collideConnected:false}},1,2,0);
  const frame=entity('frame',{collider:collider('static')},0,2,0),s=scene([hero(),door,frame],logic([],[])),sourceContext=context(s);s.version=34;
  sourceContext.config.projectVersion=37;
  const {runtime:source,world:sourceWorld}=start(s,sourceContext),contentHash='3'.repeat(64),catalogHash='4'.repeat(64);
  const basis=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:sourceContext.config.catalog,seeds:sourceContext.config.actors,programs:[]}]});
  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[]}]});
  let candidate=null,restoredWorld=null;
  try{
    advance(source,.05);
    const checkpoint=VibeWorldCheckpoint.capture({world:source,contentHash,catalogHash});
    const restoredContext=context(s,[],'restored');restoredContext.config.projectVersion=37;
    const originalPrepare=VibePhysics.prepareCheckpoint;let restoredPhysics;
    VibePhysics.prepareCheckpoint=(...args)=>{const prepared=originalPrepare(...args);restoredPhysics=prepared.world;return prepared;};
    try{candidate=VibeWorldCheckpoint.prepare({checkpoint,source:s,context:restoredContext,basis,declarations,targetSession:'restored',portalCatalog:[]});
      restoredWorld=VibeWorldCheckpoint.consumeCandidate(candidate).world;candidate=null;
    }finally{VibePhysics.prepareCheckpoint=originalPrepare;}
    assert.equal(restoredPhysics.raw.constraints.length,1,'restore recreates the hinge after restoring both endpoint bodies');
    assert.equal(restoredWorld.snapshot().componentTrace.entries.find(entry=>entry.id==='door').body.attached,true);
  }finally{
    if(candidate)VibeWorldCheckpoint.disposeCandidate(candidate);
    restoredWorld?.dispose();sourceWorld.dispose();
  }
});

test('controller none keeps last camera after skipped frames, neutralizes old E/jump, then hands off to a new controller',()=>{
  const sensor=entity('sensor',{trigger:{shape:'box',size:[20,5,20],offset:[0,1,0]}});
  const s=scene([hero(),sensor],logic([def('uses')],[rule('use',[{type:'add',variable:'level:uses',value:1}],{type:'interact',source:'sensor'})]));
  const replacement=entity('replacement',{controller:{speed:4,jump:6}},3,0,0),{runtime:r,world}=start(s,context(s,[replacement]));
  r.input({keys:['KeyW','KeyE'],jump:1,interact:1,paused:false});advance(r,.05);
  const current=pose(r,'hero').p.slice();r.destroy(r.reference('hero'));
  r.input({keys:['KeyE'],jump:10,interact:10,paused:false});advance(r,.1);
  let frame=r.snapshot();assert.equal(frame.camera.controller,null);frame.camera.focus.forEach((v,i)=>near(v,current[i]));
  const count=frame.logic.variables['level:uses'];assert.equal(count,1);
  const next=spawn(r,'replacement',[3,0,0]);r.input({keys:['KeyE'],jump:10,interact:10,paused:false});advance(r,.05);
  frame=r.snapshot();assert.deepEqual(frame.camera.controller,next.rootRef);assert.equal(frame.logic.variables['level:uses'],count);
  assert.ok(pose(r,next.rootRef.actorId).p[1]<.05);
  r.input({keys:[],jump:10,interact:10,paused:false});advance(r,.02);
  r.input({keys:['KeyE'],jump:11,interact:11,paused:false});advance(r,.03);
  assert.equal(r.snapshot().logic.variables['level:uses'],count+1);assert.ok(pose(r,next.rootRef.actorId).p[1]>.05);
  world.dispose();
});

test('empty world and renderless actors have valid membership, no controller and default camera',()=>{
  const s=scene(),ghost=entity('ghost'),{runtime:r,world}=start(s,context(s,[ghost]));
  assert.deepEqual(r.snapshot().camera,{controller:null,focus:[0,0,0]});assert.equal(world.raw.bodies.length,1);
  const added=spawn(r,'ghost',[2,0,3]);advance(r,.1);
  assert.equal(r.exists(added.rootRef),true);assert.equal(r.readProperty('has.body',added.rootRef),false);
  assert.deepEqual(pose(r,added.rootRef.actorId).p,[2,0,3]);assert.equal(r.readProperty('visible',added.rootRef),false);
  r.destroy(added.rootRef);advance(r,.1);assert.deepEqual(r.snapshot().poses,[]);world.dispose();
});

test('generic respawn restores any actor spawn transform and clears physics without a player or gate',()=>{
  const drifter=entity('drifter',{collider:collider('dynamic')},2,3,1);drifter.rotation=[0,35,0];
  const behavior=logic([def('completed')],[rule('reset',[
    {type:'setVelocity',target:actor('drifter'),value:[4,5,6]},
    {type:'setAngularVelocity',target:actor('drifter'),value:[0,180,0]},
    {type:'move',target:actor('drifter'),value:[8,4,-3]},
    {type:'rotate',target:actor('drifter'),value:[0,90,0]},
    {type:'respawn',target:actor('drifter')},
    {type:'add',variable:'level:completed',value:1}
  ])]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([drifter],behavior);s.version=12;const {runtime:r,world}=start(s);
  assert.doesNotThrow(()=>VibeComponents.logic(behavior,s.objects,[],{projectVersion:13}));
  assert.throws(()=>VibeComponents.logic({...behavior,version:14},s.objects,[],{projectVersion:13}));
  assert.throws(()=>VibeComponents.logic({...behavior,rules:[rule('null',[{type:'respawn',target:{kind:'literal',value:null}}])]},s.objects,[],{projectVersion:13}),/null/);
  const frame=r.snapshot(),body=world.raw.bodies.find(value=>value.mass>0);
  assert.deepEqual(frame.camera,{controller:null,focus:[0,0,0]});
  assert.deepEqual(frame.poses.find(value=>value.id==='drifter').p,[2,3,1]);
  assert.deepEqual(frame.logic.variables['level:completed'],1,'actions after respawn still run');
  assert.ok(body);assert.deepEqual(body.velocity.toArray(),[0,0,0]);assert.deepEqual(body.angularVelocity.toArray(),[0,0,0]);
  assert.deepEqual(body.force.toArray(),[0,0,0]);assert.deepEqual(body.torque.toArray(),[0,0,0]);
  assert.equal(r.readProperty('transform.local.rotation.y',r.reference('drifter')),35);
  world.dispose();
});

test('respawning an NPC navigation body cancels its in-flight route and keeps its pose synchronized',()=>{
  const guard=entity('guard',{collider:collider('dynamic',[.5,1.2,.5])});
  const behavior=logic([], [
    rule('navigate',[{type:'navigate',target:actor('guard'),value:[8,0,0]}]),
    rule('respawn',[{type:'respawn',target:actor('guard')}],{type:'timer',seconds:.1})
  ]);behavior.version=18;behavior.stateMachines=[];
  const s=scene([hero(),guard],behavior);s.version=34;const {runtime:r,world}=start(s);
  assert.equal(r.snapshot().componentTrace.entries.find(value=>value.id==='guard').navigation,'moving');
  advance(r,.12);
  const entry=r.snapshot().componentTrace.entries.find(value=>value.id==='guard');
  assert.equal(entry.navigation,'cancelled');
  assert.ok(Math.hypot(...pose(r,'guard').p)<.03,'the respawned NPC pose follows the reset physics body: '+JSON.stringify(pose(r,'guard').p));
  world.dispose();
});

test('generic respawn immediately returns a controller and camera focus to its spawn transform',()=>{
  const player=hero(),timer=rule('respawn',[{type:'respawn',target:actor('hero')}],{type:'timer',seconds:1/60});timer.once=true;
  const behavior=logic([], [rule('move',[{type:'move',target:actor('hero'),value:[-2,0,0]}]),timer]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([player],behavior);s.version=12;const {runtime:r,world}=start(s);
  advance(r,1/60);
  const frame=r.snapshot();
  near(frame.poses.find(value=>value.id==='hero').p[0],-5);
  near(frame.camera.focus[0],-5);
  world.dispose();
});

test('controller respawn baseline uses the level entry gate position',()=>{
  const player=hero(),gate={id:'arrival',name:'arrival',type:'gate',x:8,y:0,z:0,scale:1};
  const behavior=logic([], [rule('respawn',[
    {type:'move',target:actor('hero'),value:[12,0,0]},
    {type:'respawn',target:actor('hero')}
  ])]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([player,gate],behavior);s.version=17;s.arrivalGateId='arrival';
  const {runtime:r,world}=start(s);
  assert.deepEqual(pose(r,'hero').p,[8,0,0]);
  assert.deepEqual(r.snapshot().camera.focus,[8,0,0]);
  assert.equal(r.readProperty('transform.local.position.x',r.reference('hero')),8);
  world.dispose();
});

test('generic respawn teleports kinematic colliders and clears their drive velocity',()=>{
  const platform=entity('platform',{collider:collider('kinematic')},2,1,0);
  const behavior=logic([], [rule('respawn',[
    {type:'move',target:actor('platform'),value:[8,1,0]},
    {type:'respawn',target:actor('platform')}
  ])]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([platform],behavior);s.version=12;const {runtime:r,world}=start(s);
  const body=world.raw.bodies.find(value=>value.type===CANNON.Body.KINEMATIC);
  assert.ok(body);near(body.position.x,2);near(body.position.y,1.5);
  assert.deepEqual(body.velocity.toArray(),[0,0,0]);assert.deepEqual(body.angularVelocity.toArray(),[0,0,0]);
  world.dispose();
});

test('generic respawn cancels an in-flight transform tween and discards saved transform state',()=>{
  const marker=entity('marker');
  const timer=rule('respawn',[{type:'respawn',target:actor('marker')},{type:'add',variable:'level:completed',value:1}],{type:'timer',seconds:.1});timer.once=true;
  const behavior=logic([def('completed')],[
    rule('animate',[{type:'tweenMove',target:actor('marker'),value:[8,0,0],seconds:1,easing:'linear'}]),timer
  ]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([marker],behavior);s.version=12;const {runtime:r,world}=start(s);
  advance(r,.05);assert.ok(r.snapshot().poses.find(value=>value.id==='marker').p[0]>0);
  advance(r,.1);near(r.snapshot().poses.find(value=>value.id==='marker').p[0],0);
  assert.equal(r.snapshot().logic.variables['level:completed'],1);
  assert.equal(Object.hasOwn(r.snapshot().logic.transforms,'marker'),false);
  advance(r,.5);near(r.snapshot().poses.find(value=>value.id==='marker').p[0],0);
  world.dispose();
});

test('simulation checkpoint retains each actor spawn transform separately from moved state',()=>{
  const marker=entity('marker'),behavior=logic([], [rule('checkpoint-and-move',[
    {type:'move',target:actor('marker'),value:[4,0,2]},
    {type:'rotate',target:actor('marker'),value:[0,45,0]},
    {type:'setRespawnPoint',target:actor('marker')},
    {type:'move',target:actor('marker'),value:[9,0,3]},
    {type:'rotate',target:actor('marker'),value:[0,90,0]}
  ])]);
  behavior.version=16;behavior.stateMachines=[];
  const s=scene([marker],behavior);s.version=12;const {runtime:r,world}=start(s);
  advance(r,.02);
  const saved=VibeCheckpointCodec.decode(r.captureCheckpoint({contentHash:'e'.repeat(64),catalogHash:'f'.repeat(64)}).simulation);
  const respawns=JSON.parse(JSON.stringify(saved.respawns));assert.equal(respawns.length,1);assert.equal(respawns[0].id,'marker');assert.deepEqual(respawns[0].position,[4,0,2]);near(respawns[0].rotation[0],0);near(respawns[0].rotation[1],45);near(respawns[0].rotation[2],0);
  assert.equal(saved.sceneCache.find(value=>value.id==='marker').position[0],9);
  world.dispose();
});

test('checkpoint preserves and resumes an in-flight NPC navigation goal and its rotation lock',()=>{
  const player=hero(),guard=entity('guard',{collider:collider('dynamic',[.5,1.2,.5])}),behavior=logic([], [rule('navigate',[{type:'navigate',target:actor('guard'),value:[4,0,0]}])]);
  behavior.version=18;behavior.stateMachines=[];
  const s=scene([player,guard],behavior);s.version=34;
  const sourceContext=context(s),{runtime:source,world:sourceWorld}=start(s,sourceContext);
  const contentHash='1'.repeat(64),catalogHash='2'.repeat(64),basis=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:sourceContext.config.catalog,seeds:sourceContext.config.actors,programs:[]}]});
  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[]}]});
  let candidate=null,restored=null,restoredWorld=null;
  try{
    advance(source,.02);
    const captured=source.captureCheckpoint({contentHash,catalogHash}),saved=VibeCheckpointCodec.decode(captured.simulation),savedPhysics=VibeCheckpointCodec.decode(captured.physics);
    assert.deepEqual(JSON.parse(JSON.stringify(saved.navigation)),[{actorId:'guard',destination:[4,0,0],speed:4}]);
    assert.deepEqual(JSON.parse(JSON.stringify(saved.navigationBodies)),['guard']);
    assert.equal(savedPhysics.bodies.find(body=>body.key.ref?.actorId==='guard').state.friction,0,'an in-flight NPC route saves its frictionless motor state');
    const checkpoint=VibeWorldCheckpoint.capture({world:source,contentHash,catalogHash});
    candidate=VibeWorldCheckpoint.prepare({checkpoint,source:s,context:context(s,[],'restored'),basis,declarations,targetSession:'restored',portalCatalog:[]});
    restoredWorld=VibeWorldCheckpoint.consumeCandidate(candidate).world;candidate=null;
    assert.equal(restoredWorld.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation,'moving');
    advance(restoredWorld,3);
    assert.ok(Math.abs(pose(restoredWorld,'guard').p[0]-4)<.2,'restored NPC route reaches its saved goal');
    const completed=restoredWorld.captureCheckpoint({contentHash,catalogHash}),completedPhysics=VibeCheckpointCodec.decode(completed.physics);
    assert.equal(completedPhysics.bodies.find(body=>body.key.ref?.actorId==='guard').state.friction,.5,'the authored NPC friction returns after arrival');
  }finally{
    if(candidate)VibeWorldCheckpoint.disposeCandidate(candidate);
    restoredWorld?.dispose();sourceWorld.dispose();
  }
});

test('checkpoint restore preserves an authored respawn point for a later respawn action',()=>{
  const marker=entity('marker'),behavior=logic([], [rule('checkpoint-and-respawn',[
    {type:'move',target:actor('marker'),value:[4,0,2]},
    {type:'rotate',target:actor('marker'),value:[0,45,0]},
    {type:'setRespawnPoint',target:actor('marker')},
    {type:'move',target:actor('marker'),value:[9,0,3]},
    {type:'rotate',target:actor('marker'),value:[0,90,0]},
    {type:'wait',seconds:.1},
    {type:'respawn',target:actor('marker')}
  ])]);
  behavior.version=16;behavior.stateMachines=[];
  const s=scene([marker],behavior);s.version=12;
  const sourceContext=context(s),{runtime:source,world:sourceWorld}=start(s,sourceContext);
  const contentHash='e'.repeat(64),catalogHash='f'.repeat(64),basis=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:sourceContext.config.catalog,seeds:sourceContext.config.actors,programs:[]}]});
  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[]}]});
  let candidate=null,restored=null;
  try{
    advance(source,.02);
    assert.deepEqual(pose(source,'marker').p,[9,0,3]);
    const checkpoint=VibeWorldCheckpoint.capture({world:source,contentHash,catalogHash});
    const targetContext=context(s,[],'restored');
    candidate=VibeWorldCheckpoint.prepare({checkpoint,source:s,context:targetContext,basis,declarations,targetSession:'restored',portalCatalog:[]});
    restored=VibeWorldCheckpoint.consumeCandidate(candidate).world;candidate=null;
    assert.deepEqual(pose(restored,'marker').p,[9,0,3]);
    advance(restored,.2);
    near(pose(restored,'marker').p[0],4);near(pose(restored,'marker').p[1],0);near(pose(restored,'marker').p[2],2);
    near(restored.readProperty('transform.local.rotation.y',restored.reference('marker')),45);
  }finally{
    if(candidate)VibeWorldCheckpoint.disposeCandidate(candidate);
    restored?.dispose();sourceWorld.dispose();
  }
});

test('checkpoint migration preserves the selected UI4 dialogue page',()=>{
  const s=scene([hero()]),sourceContext=context(s),contentHash='e'.repeat(64),catalogHash='f'.repeat(64);
  const rect=(position,size)=>({anchor:[0,0],pivot:[0,0],position,size});
  const container={id:'root',name:'root',type:'container',parent:'',rect:rect([0,0],[100,100]),visible:true,enabled:true,hitTest:'none',layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'};
  const button=(onClick)=>({id:'button',name:'button',type:'button',parent:'root',rect:rect([10,10],[40,20]),visible:true,enabled:true,hitTest:'auto',text:'Open',fontSize:16,color:'#ffffffff',align:'center',wrap:false,background:'#123456ff',onClick});
  const screen=(id,role,modal,onClick)=>({id,name:id,role,modal,levels:[],root:'root',nodes:[clone(container),button(onClick)]});
  const ui={version:4,referenceSize:[100,100],images:[],screens:[screen('hud','hud',false,{kind:'screen',screenId:'dialogue'}),screen('dialogue','pause',true,{kind:'intent',intent:'resume'}),screen('dialogue-other','pause',true,{kind:'intent',intent:'resume'})]};
  const config={ui,imageSizes:{},levelId:'room',visitEpoch:'ui-visit-1',resourceRevision:1,phase:'playing'};
  const sourceWorld=VibeSimulation.create(s,[],[],sourceContext,{deferStart:true});let sourceUI=null,candidate=null,restored=null;
  try{
    sourceUI=gameUIRuntime.create(config,sourceWorld);
    const frame=sourceUI.snapshot(100,100,1);
    assert.equal(sourceUI.apply({seq:1,visitEpoch:frame.ui.visitEpoch,resourceRevision:frame.ui.resourceRevision,frame:frame.ui.frame,viewportRevision:frame.ui.viewportRevision,kind:'activate',screenId:'hud',nodeId:'button',x:20,y:20}).status,'applied');
    const checkpoint=VibeWorldCheckpoint.capture({world:sourceWorld,contentHash,catalogHash,runtime:sourceUI});
    const basis=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:sourceContext.config.catalog,seeds:sourceContext.config.actors,programs:[]}]});
    const declarations=VibeCheckpointIdentity.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[]}]});
    const migrationPlan={steps:[{fromVersion:1,toVersion:2,variableRenames:[],variableDefaults:[],enumMappings:[],levelFallbacks:[],continuationPolicy:'preserve-compatible'}]};
    candidate=VibeWorldCheckpoint.prepare({checkpoint,source:s,context:context(s,[],'restored'),basis,declarations,targetSession:'restored',portalCatalog:[],migrationPlan,fromDataVersion:1,toDataVersion:2,ui:{config,owner:{visitEpoch:'ui-visit-2',resourceRevision:2,viewport:{width:100,height:100,revision:1}}}});
    restored=VibeWorldCheckpoint.consumeCandidate(candidate);candidate=null;
    assert.equal(restored.preview.ui.phase,'paused');
    assert.deepEqual(restored.preview.ui.projections.map(value=>value.screenId),['hud','dialogue']);
  }finally{
    if(candidate)VibeWorldCheckpoint.disposeCandidate(candidate);
    restored?.runtime?.dispose();sourceUI?.dispose();
  }
});

test('function-call diagnostics stay out of checkpoints and are rebuilt from restored live calls',()=>{
  const marker=entity('marker'),behavior=logic([], [rule('start',[{type:'call',function:'suspend',arguments:[]}])], [
    {id:'suspend',name:'Suspend',parameters:[],locals:[],returnType:'void',actions:[{type:'wait',seconds:.5}]}
  ]);
  behavior.version=16;behavior.stateMachines=[];
  const s=scene([marker],behavior);s.version=12;const sourceContext=context(s),{runtime:source,world:sourceWorld}=start(s,sourceContext);
  const contentHash='e'.repeat(64),catalogHash='f'.repeat(64),basis=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId:'room',catalogHash,prototypes:sourceContext.config.catalog,seeds:sourceContext.config.actors,programs:[]}]});
  const declarations=VibeCheckpointIdentity.createBindingBasis(basis,{version:1,contentHash,levels:[{levelId:'room',catalogHash,world:{variables:[],signals:[],implicitSignals:[]},programs:[]}]});
  let candidate=null,restored=null,restoredWorld=null;
  try{
    advance(source,.02);
    assert.equal(source.snapshot().functionTrace.entries[0].status,'running');
    const checkpoint=VibeWorldCheckpoint.capture({world:source,contentHash,catalogHash});
    assert.equal(checkpoint.includes('functionTrace'),false,'trace data is not serialized into the checkpoint');
    assert.equal(checkpoint.includes('debuggerTrace'),false,'debugger trace data is not serialized into the checkpoint');
    candidate=VibeWorldCheckpoint.prepare({checkpoint,source:s,context:context(s,[],'restored'),basis,declarations,targetSession:'restored',portalCatalog:[],debugger:{paused:true,breakpoints:[]}});
    restored=VibeWorldCheckpoint.consumeCandidate(candidate);candidate=null;restoredWorld=restored.world;
    assert.equal(restoredWorld.snapshot().debuggerTrace.paused,true,'a new run may apply transient debugger settings while restoring');
    let trace=restoredWorld.snapshot().functionTrace;
    assert.equal(trace.entries.length,1);assert.equal(trace.entries[0].status,'running');
    restoredWorld.input({keys:[],jump:0,debugger:{sequence:1,command:'resume',breakpoints:[]}});
    advance(restoredWorld,.6);
    trace=restoredWorld.snapshot().functionTrace;assert.equal(trace.entries.length,1);assert.equal(trace.entries[0].status,'returned');
  }finally{
    if(candidate)VibeWorldCheckpoint.disposeCandidate(candidate);
    restoredWorld?.dispose();sourceWorld.dispose();
  }
});

test('setRespawnPoint updates an actor baseline and respawn returns to the latest point',()=>{
  const parent=entity('parent',{},3,0,-2);parent.rotation=[0,90,0];
  const marker=entity('marker');marker.parentId='parent';
  const behavior=logic([], [rule('checkpoint-and-reset',[
    {type:'move',target:actor('marker'),value:[4,0,2]},
    {type:'rotate',target:actor('marker'),value:[0,45,0]},
    {type:'setRespawnPoint',target:actor('marker')},
    {type:'move',target:actor('marker'),value:[9,0,3]},
    {type:'rotate',target:actor('marker'),value:[0,90,0]},
    {type:'respawn',target:actor('marker')}
  ])]);
  behavior.version=16;behavior.stateMachines=[];
  const s=scene([parent,marker],behavior);s.version=12;const {runtime:r,world}=start(s);
  assert.doesNotThrow(()=>VibeComponents.logic(behavior,s.objects,[],{projectVersion:13}));
  assert.throws(()=>VibeComponents.logic({...behavior,version:15},s.objects,[],{projectVersion:13}),/지원하지 않는 행동/);
  assert.throws(()=>VibeComponents.logic({...behavior,rules:[rule('null',[{type:'setRespawnPoint',target:{kind:'literal',value:null}}])]},s.objects,[],{projectVersion:13}),/null/);
  near(r.readProperty('transform.local.position.x',r.reference('marker')),4);
  near(r.readProperty('transform.local.position.z',r.reference('marker')),2);
  near(r.readProperty('transform.local.rotation.y',r.reference('marker')),45);
  world.dispose();
});

test('generic respawn captures the runtime spawn transform of a newly created actor',()=>{
  const marker=entity('marker'),behavior=logic([def('created','actor',null)],[rule('create-and-reset',[
    {type:'spawn',nodes:[{prototypeId:'marker',transform:{position:[3,2,1]}}],parent:null,result:'level:created'},
    {type:'move',target:variable('level:created'),value:[9,4,-3]},
    {type:'respawn',target:variable('level:created')}
  ])]);behavior.version=15;behavior.stateMachines=[];
  const s=scene([],behavior);s.version=12;const {runtime:r,world}=start(s,context(s,[marker]));
  const actorRef=r.snapshot().logic.variables['level:created'];
  assert.equal(r.exists(actorRef),true);
  assert.deepEqual(r.snapshot().poses.find(value=>value.id===actorRef.actorId).p,[3,2,1]);
  world.dispose();
});

test('compiled spawn result, non-player real contact pair and event.other remove projectile/enemy and drop an item',()=>{
  const projectile=entity('projectile',{collider:{...collider('dynamic',[.4,.4,.4]),shape:'sphere'}}),enemy=entity('enemy',{collider:collider('static',[2,1,2])}),item=entity('item',{trigger:{shape:'box',size:[1,1,1],offset:[0,.5,0]}});
  const behavior=logic([def('projectile','actor',null),def('enemy','actor',null),def('item','actor',null),def('hits')],[
    rule('setup',[
      {type:'spawn',nodes:[{prototypeId:'projectile',transform:{position:[0,3,0]}}],parent:null,result:'level:projectile'},
      {type:'spawn',nodes:[{prototypeId:'enemy'}],parent:null,result:'level:enemy'}
    ]),
    rule('hit',[
      {type:'add',variable:'level:hits',value:1},
      {type:'spawn',nodes:[{prototypeId:'item',transform:{position:[3,0,0]}}],parent:null,result:'level:item'},
      {type:'destroy',target:event('other')},{type:'destroy',target:event('actor')},
      {type:'add',variable:'level:hits',value:100}
    ],{type:'contactBegin',source:'rt_1_0'})
  ]);
  const s=scene([],behavior),{runtime:r,world}=start(s,context(s,[projectile,enemy,item]));
  assert.equal(world.raw.bodies.length,3);advance(r,1);
  const values=r.snapshot().logic.variables;
  assert.equal(values['level:hits'],1);assert.equal(r.exists(values['level:projectile']),false);assert.equal(r.exists(values['level:enemy']),false);
  assert.equal(r.exists(values['level:item']),true);assert.equal(world.raw.bodies.length,1);
  for(const contact of world.raw.contacts)assert.ok(contact.bi.world===world.raw&&contact.bj.world===world.raw);
  advance(r,.2);assert.equal(r.snapshot().logic.variables['level:hits'],1);world.dispose();
});

test('renderless point-in-trigger pairs work without a player and preserve event.other identity',()=>{
  const sensor=entity('sensor',{trigger:{shape:'box',size:[2,2,2],offset:[0,1,0]}}),marker=entity('marker');
  const behavior=logic([def('enters'),def('other','actor',null)],[rule('enter',[{type:'add',variable:'level:enters',value:1},{type:'set',variable:'level:other',value:event('other')}],{type:'enter',source:'rt_1_0'})]);
  const s=scene([],behavior),{runtime:r,world}=start(s,context(s,[sensor,marker]));spawn(r,'sensor');const m=spawn(r,'marker',[.3,0,0]);advance(r,.02);
  assert.equal(r.snapshot().logic.variables['level:enters'],1);assert.deepEqual(r.snapshot().logic.variables['level:other'],m.rootRef);
  r.setActive(m.rootRef,false);advance(r,.02);r.setActive(m.rootRef,true);advance(r,.02);
  assert.equal(r.snapshot().logic.variables['level:enters'],2);world.dispose();
});

test('generic triggers use physical volume overlap while controller sensing stays center-point based',()=>{
  const sensor=entity('sensor',{trigger:{shape:'box',size:[2,1,1],offset:[0,.5,0]}}),box=entity('box',{collider:collider('static',[1,1,1])});
  const behavior=logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'rt_1_0'})]);
  const s=scene([],behavior),{runtime:r,world}=start(s,context(s,[sensor,box]));spawn(r,'sensor');spawn(r,'box',[1.3,0,0]);advance(r,.02);
  assert.equal(r.snapshot().logic.variables['level:enters'],1);world.dispose();

  const sphereSensor=entity('sphereSensor',{trigger:{shape:'sphere',size:[2,2,2],offset:[0,.5,0]}}),ball=entity('ball',{collider:{...collider('static',[1,1,1]),shape:'sphere'}});
  const sphereScene=scene([],logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'rt_1_0'})]));
  const sphereRun=start(sphereScene,context(sphereScene,[sphereSensor,ball]));spawn(sphereRun.runtime,'sphereSensor');spawn(sphereRun.runtime,'ball',[1.3,0,0]);advance(sphereRun.runtime,.02);
  assert.equal(sphereRun.runtime.snapshot().logic.variables['level:enters'],1);sphereRun.world.dispose();

  const capsuleSensor=entity('capsuleSensor',{trigger:{shape:'capsule',size:[2,4,2],offset:[0,2,0]}}),capsuleTarget=entity('capsuleTarget',{collider:collider('static',[1,1,1])});
  const capsuleScene=scene([],logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'rt_1_0'})]));
  const capsuleRun=start(capsuleScene,context(capsuleScene,[capsuleSensor,capsuleTarget]));
  spawn(capsuleRun.runtime,'capsuleSensor');spawn(capsuleRun.runtime,'capsuleTarget',[1.2,1,0]);advance(capsuleRun.runtime,.02);
  assert.equal(capsuleRun.runtime.snapshot().logic.variables['level:enters'],1);capsuleRun.world.dispose();

  const capsuleController=hero(),capsuleAtController=entity('capsuleAtController',{trigger:{shape:'capsule',size:[2,4,2],offset:[0,2,0]}},-5,0,0);
  const controllerCapsuleScene=scene([capsuleController,capsuleAtController],logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'capsuleAtController'})]));
  const controllerCapsuleRun=start(controllerCapsuleScene);advance(controllerCapsuleRun.runtime,.02);
  assert.equal(controllerCapsuleRun.runtime.snapshot().logic.variables['level:enters'],1);controllerCapsuleRun.world.dispose();

  const heroObject=hero(),nearby=entity('nearby',{trigger:{shape:'box',size:[.5,1,1],offset:[0,.6,0]}},-4.55,0,0);
  const controllerScene=scene([heroObject,nearby],logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'nearby'})]));
  const controllerRun=start(controllerScene);advance(controllerRun.runtime,.02);
  assert.equal(controllerRun.runtime.snapshot().logic.variables['level:enters'],0);controllerRun.world.dispose();
});

test('static mesh colliders use inline and project asset models in the live simulation',()=>{
  const model={name:'plane',vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const collider={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[8,.1,8],offset:[0,0,0]};
  const inline=entity('inline',{collider},0,0,0);inline.model=model;
  const asset=entity('asset',{collider},10,0,0);asset.assetId='plane';
  const sensor=entity('sensor',{trigger:{shape:'box',size:[10,1,10],offset:[0,0,0]}});
  const ball=entity('ball',{collider:{kind:'dynamic',shape:'sphere',mass:1,friction:.5,bounce:0,size:[.5,.5,.5],offset:[0,.25,0]}});
  const source=scene([inline,asset,sensor],logic([def('meshEnters')],[rule('enter',[{type:'add',variable:'level:meshEnters',value:1}],{type:'enter',source:'sensor'})]));
  source.assets=[{id:'plane',name:'plane',model:clone(model)}];
  const {runtime:r,world}=start(source,context(source,[ball]));
  const inlineBody=world.raw.bodies.find(body=>body.shapes[0] instanceof CANNON.Trimesh&&body.position.x===0);
  const assetBody=world.raw.bodies.find(body=>body.shapes[0] instanceof CANNON.Trimesh&&body.position.x===10);
  assert.ok(inlineBody);assert.ok(assetBody);
  advance(r,.02);assert.equal(r.snapshot().logic.variables['level:meshEnters'],1,'trigger volume detects the nearby mesh without seeing the distant mesh');
  const first=spawn(r,'ball',[0,2,0]),second=spawn(r,'ball',[10,2,0]);
  advance(r,1);
  const bodies=[...world.raw.bodies].filter(body=>body.shapes[0] instanceof CANNON.Sphere);
  assert.equal(bodies.length,2);
  assert.ok(world.raw.contacts.some(c=>c.bi===inlineBody&&bodies.includes(c.bj)||c.bj===inlineBody&&bodies.includes(c.bi)));
  assert.ok(world.raw.contacts.some(c=>c.bi===assetBody&&bodies.includes(c.bj)||c.bj===assetBody&&bodies.includes(c.bi)));
  assert.ok(pose(r,first.rootRef.actorId).p[1]<2);assert.ok(pose(r,second.rootRef.actorId).p[1]<2);
  world.dispose();
});

test('generic trigger volume pairs obey reciprocal authored collision masks',()=>{
  const sensor=entity('sensor',{trigger:{shape:'box',size:[2,1,1],offset:[0,.5,0]},collider:{...collider(),collisionGroup:2,collisionMask:4}});
  const blocked=entity('blocked',{collider:{...collider(),collisionGroup:4,collisionMask:8}});
  const behavior=logic([def('enters')],[rule('enter',[{type:'add',variable:'level:enters',value:1}],{type:'enter',source:'rt_1_0'})]);
  const blockedScene=scene([],behavior),blockedRun=start(blockedScene,context(blockedScene,[sensor,blocked]));
  spawn(blockedRun.runtime,'sensor');spawn(blockedRun.runtime,'blocked',[1.3,0,0]);advance(blockedRun.runtime,.02);
  assert.equal(blockedRun.runtime.snapshot().logic.variables['level:enters'],0);blockedRun.world.dispose();

  const allowed=entity('allowed',{collider:{...collider(),collisionGroup:4,collisionMask:2}});
  const allowedScene=scene([],behavior),allowedRun=start(allowedScene,context(allowedScene,[sensor,allowed]));
  spawn(allowedRun.runtime,'sensor');spawn(allowedRun.runtime,'allowed',[1.3,0,0]);advance(allowedRun.runtime,.02);
  assert.equal(allowedRun.runtime.snapshot().logic.variables['level:enters'],1);allowedRun.world.dispose();
});

test('collision behavior toggles preserve authored masks and checkpoint state',()=>{
  const off=entity('off',{collider:{...collider(),collisionGroup:2,collisionMask:4}},0,0,0);
  const restored=entity('restored',{collider:{...collider(),collisionGroup:4,collisionMask:2}},3,0,0);
  const behavior=logic([], [rule('filters',[
    {type:'collision',target:'off',enabled:false},
    {type:'collision',target:'restored',enabled:false},
    {type:'collision',target:'restored',enabled:true}
  ])]);
  const s=scene([off,restored],behavior),{runtime:r,world}=start(s);
  const masks=new Map(world.raw.bodies.slice(1).map(body=>[body.position.x,body.collisionFilterMask]));
  assert.equal(masks.get(0),0);assert.equal(masks.get(3),2);
  assert.equal(r.readProperty('collision.enabled',r.reference('off')),false);
  assert.equal(r.readProperty('collision.enabled',r.reference('restored')),true);
  assert.deepEqual(r.snapshot().logic.collision,{off:false,restored:true});
  const saved=r.captureCheckpoint({contentHash:'a'.repeat(64),catalogHash:'b'.repeat(64)});
  const physics=VibeCheckpointCodec.decode(saved.physics);
  assert.equal(physics.bodies.find(body=>body.key.ref?.actorId==='off').state.collisionFilterMask,0);
  assert.equal(physics.bodies.find(body=>body.key.ref?.actorId==='restored').state.collisionFilterMask,2);
  world.dispose();
});

test('kinematic collider follows timeline motion, pushes a dynamic body and captures its physical kind',()=>{
  const platform=entity('platform',{collider:collider('kinematic')},-1.2,.5,0);
  const crate=entity('crate',{collider:collider('dynamic')},-.05,.5,0);
  const behavior=logic([], [rule('start',[{type:'tweenMove',target:actor('platform'),value:[1,.5,0],seconds:1,easing:'linear'}])]);
  const s=scene([platform,crate],behavior);s.physics={gravity:0};
  const {runtime:r,world}=start(s);
  const body=world.raw.bodies.find(value=>value!==world.raw.bodies[0]&&value.type===CANNON.Body.KINEMATIC);
  assert.ok(body);assert.equal(body.mass,0);
  advance(r,.5);
  assert.ok(pose(r,'crate').p[0]>.25,'moving kinematic contact pushes the dynamic crate');
  assert.ok(r.snapshot().logic.transforms.platform.position[0]>-.2);
  const saved=VibeCheckpointCodec.decode(r.captureCheckpoint({contentHash:'c'.repeat(64),catalogHash:'d'.repeat(64)}).physics);
  assert.equal(saved.bodies.find(value=>value.key.ref?.actorId==='platform').state.type,CANNON.Body.KINEMATIC);
  world.dispose();
});

test('version nine raycast expressions return the closest reciprocal-filter actor reference',()=>{
  const body=(group,mask)=>({...collider(),offset:[0,0,0],collisionGroup:group,collisionMask:mask});
  const source=entity('source',{collider:body(2,4)},-5,3,0);
  const excluded=entity('excluded',{collider:body(8,2)},-1,3,0);
  const allowed=entity('allowed',{collider:body(4,2)},2,3,0);
  const farther=entity('farther',{collider:body(4,2)},5,3,0);
  const behavior=logic([def('hit','actor',null)],[rule('scan',[
    {type:'set',variable:'level:hit',value:{kind:'operation',op:'raycast',args:[actor('source'),1,0,0,12]}}
  ])]);
  behavior.version=9;behavior.stateMachines=[];
  const s=scene([source,excluded,allowed,farther],behavior),{runtime:r,world}=start(s);
  assert.deepEqual(r.snapshot().logic.variables['level:hit'],r.reference('allowed'));
  world.dispose();
});

test('affine parent activation replaces static collider safely after movement while inactive',()=>{
  const parent=entity('parent'),child=entity('child',{collider:collider()});
  const behavior=logic([def('root','actor',null)],[rule('build',[
    {type:'spawn',nodes:[{prototypeId:'parent',transform:{rotation:[0,35,0],scale3:[2,1,.5]}},{prototypeId:'child',parentIndex:0,transform:{position:[1,0,0]}}],parent:null,result:'level:root'},
    {type:'active',target:variable('level:root'),enabled:false},
    {type:'move',target:variable('level:root'),value:[4,0,0]},
    {type:'active',target:variable('level:root'),enabled:true}
  ])]);
  const s=scene([],behavior),{runtime:r,world}=start(s,context(s,[parent,child]));
  assert.equal(world.raw.bodies.length,2);const childPose=pose(r,'rt_1_1'),body=world.raw.bodies.find(b=>b.mass===0&&b!==world.raw.bodies[0]);
  const center=H.point(childPose.matrix,[0,.5,0]);body.position.toArray().forEach((value,i)=>near(value,center[i]));
  assert.equal(r.isActive(r.reference('rt_1_1')),true);assert.equal(r.snapshot().logic.variables['level:root'].actorId,'rt_1_0');
  r.destroy(r.reference('rt_1_0'));assert.equal(world.raw.bodies.length,1);assert.deepEqual(r.snapshot().poses,[]);world.dispose();
});

test('destroy/disable cancels actual retained tasks and tweens, deleted weak variables remain values',()=>{
  const door=entity('door',{collider:collider()}),behavior=logic([def('held','actor',null),def('finished')],[rule('setup',[
    {type:'spawn',nodes:[{prototypeId:'door'}],parent:null,result:'level:held'},
    {type:'startTask',target:variable('level:held'),name:'later',function:'later',arguments:[{parameter:'who',value:variable('level:held')}]},
    {type:'wait',seconds:.02},{type:'active',target:variable('level:held'),enabled:false},
    {type:'active',target:variable('level:held'),enabled:true},{type:'destroy',target:variable('level:held')}
  ])],[{id:'later',name:'later',parameters:[{id:'who',name:'who',type:'actor',requires:['tween']}],locals:[],returnType:'void',actions:[
    {type:'tweenMove',target:{kind:'parameter',parameter:'who'},value:[3,0,0],seconds:.1,easing:'linear'},
    {type:'wait',seconds:.1},{type:'add',variable:'level:finished',value:1}
  ]}]);
  const s=scene([],behavior),{runtime:r,world}=start(s,context(s,[door]));advance(r,.3);
  const values=r.snapshot().logic.variables;assert.equal(values['level:finished'],0);assert.equal(values['level:held'].actorId,'rt_1_0');assert.equal(r.exists(values['level:held']),false);assert.equal(world.raw.bodies.length,1);assert.deepEqual(r.snapshot().logic.transforms,{});world.dispose();
});

test('visit restores dynamic membership/placements/activity and references while physics motion resets',()=>{
  const s=scene([hero()]),box=entity('box',{collider:collider('dynamic')}),ctx=context(s,[box]),first=start(s,ctx),r=first.runtime;
  const a=spawn(r,'box',[2,5,0]),b=spawn(r,'box',[4,6,0]);advance(r,.1);r.setActive(a.rootRef,false);r.destroy(r.reference('hero'));r.destroy(b.rootRef);
  const saved=r.visitSnapshot(),before=clone(saved),restored=start({...s,visit:saved},{...ctx,visit:saved.lifecycle});
  assert.equal(restored.runtime.exists(a.rootRef),true);assert.equal(restored.runtime.isActive(a.rootRef),false);assert.equal(restored.runtime.exists(b.rootRef),false);
  assert.equal(restored.runtime.reference('hero'),null);assert.deepEqual(pose(restored.runtime,a.rootRef.actorId).p,[2,5,0]);
  near(restored.runtime.readProperty('physics.velocity.y',a.rootRef),0);assert.deepEqual(restored.runtime.snapshot().camera,r.snapshot().camera);
  assert.equal(spawn(restored.runtime,'box',[6,2,0]).rootRef.generation,3);assert.deepEqual(saved,before);
  first.world.dispose();restored.world.dispose();
});

test('collect progress survives deletion and revisit without increasing authored goal, capped at256',()=>{
  const player={id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1},gate={id:'gate',name:'gate',type:'gate',x:9,y:0,z:0,scale:1},crystal={id:'crystal',name:'crystal',type:'crystal',x:0,y:0,z:0,scale:1};
  const s=scene([player,gate]);s.rules.mode='collect';s.goal=1;
  const ctx=context(s,[crystal]),first=start(s,ctx),r=first.runtime;
  const collected=spawn(r,'crystal');advance(r,.03);assert.equal(r.snapshot().status.collected,1);r.destroy(collected.rootRef);
  assert.equal(r.snapshot().status.collected,1);assert.deepEqual(r.snapshot().hidden,[]);assert.equal(r.snapshot().status.goal,1);
  const saved=r.visitSnapshot();saved.lifecycle.collected=256;
  const again=start({...s,visit:saved},{...ctx,visit:saved.lifecycle});const extra=spawn(again.runtime,'crystal');advance(again.runtime,.03);
  assert.equal(again.runtime.snapshot().status.collected,256);assert.ok(again.runtime.snapshot().hidden.includes(extra.rootRef.actorId));assert.equal(again.runtime.snapshot().status.goal,1);
  first.world.dispose();again.world.dispose();
});

test('invalid graph, transform, parent/controller and restored placements reject before changing real world',()=>{
  const s=scene([hero()]),box=entity('box',{collider:collider()}),ctx=context(s,[box]),{runtime:r,world}=start(s,ctx);
  for(const request of [
    {nodes:[{prototypeId:'box',transform:{position:[0,-1,0]}}],parent:null},
    {nodes:[{prototypeId:'box',transform:{scale3:[0,1,1]}}],parent:null},
    {nodes:[{prototypeId:'box',transform:{parentId:'hero'}}],parent:null},
    {nodes:[{prototypeId:'box'},{prototypeId:'box',parentIndex:1}],parent:null},
    {nodes:[{prototypeId:'hero'}],parent:null},
    {nodes:[{prototypeId:'missing'}],parent:null}
  ]){const before=r.snapshot(),bodies=world.raw.bodies.slice();assert.throws(()=>r.spawn(request));assert.deepEqual(r.snapshot(),before);assert.deepEqual(world.raw.bodies,bodies);}
  const saved=r.visitSnapshot();
  for(const mutate of [v=>v.placements[0].scale=0,v=>v.placements[0].id='wrong',v=>v.placements[0].parentId='wrong',v=>v.placements.push(clone(v.placements[0])),v=>v.placements[0].rotation=Array(3),v=>v.camera.focus[0]=Infinity,v=>v.camera.focus=Array(3),v=>v.camera.controller=null,v=>v.collected=-1]){
    const visit=clone(saved.lifecycle);mutate(visit);assert.throws(()=>start({...s,visit:saved},{...ctx,visit}));
  }
  world.dispose();
});

test('sparse camera focus is rejected even with an empty world and no transform traversal',()=>{
  const s=scene(),ctx=context(s),first=start(s,ctx),saved=first.runtime.visitSnapshot();
  const bad=clone(saved.lifecycle);bad.camera.focus=Array(3);
  assert.throws(()=>start({...s,visit:saved},{...ctx,visit:bad}),/벡터/);
  const again=start({...s,visit:saved},{...ctx,visit:saved.lifecycle});assert.deepEqual(again.runtime.snapshot().camera,{controller:null,focus:[0,0,0]});again.runtime.dispose();
  first.runtime.dispose();
});

test('physics prepare and commit exceptions preserve registry/poses/real bodies and reclaim prepared resources',()=>{
  const s=scene(),box=entity('box',{collider:collider('dynamic')}),{runtime:r,world}=start(s,context(s,[box]));
  const before=r.snapshot(),originalPrepare=world.prepareAffine;
  for(let repeat=0;repeat<20;repeat++){
    let calls=0;world.prepareAffine=function(...args){if(++calls===2)throw new Error('injected second shape');return originalPrepare.apply(this,args);};
    assert.throws(()=>r.spawn({nodes:[{prototypeId:'box'},{prototypeId:'box',parentIndex:0}],parent:null}),/second shape/);
    assert.deepEqual(r.snapshot(),before);assert.equal(world.raw.bodies.length,1);
  }
  world.prepareAffine=originalPrepare;
  const oldAdd=world.raw.addBody;world.raw.addBody=function(body){oldAdd.call(this,body);throw new Error('injected add');};
  assert.throws(()=>spawn(r,'box'),/injected add/);assert.deepEqual(r.snapshot(),before);assert.equal(world.raw.bodies.length,1);world.raw.addBody=oldAdd;
  const prepared=[];for(let i=0;i<512;i++)prepared.push(world.prepare(collider('dynamic'),{x:0,y:1,z:0},{x:.5,y:.5,z:.5}));
  assert.throws(()=>world.prepare(collider('dynamic'),{x:0,y:1,z:0},{x:.5,y:.5,z:.5}),/512/);
  for(const body of prepared)world.discard(body);
  assert.equal(spawn(r,'box',[1,3,0]).rootRef.generation,1);world.dispose();
});

test('repeated collision-body spawn/remove and controller removal leave no ghost body or stale frame membership',()=>{
  const s=scene([hero()]),box=entity('box',{collider:collider('dynamic')}),{runtime:r,world}=start(s,context(s,[box]));
  for(let i=0;i<100;i++){
    const next=spawn(r,'box',[0,.2,0]);advance(r,.025);const body=world.raw.bodies.find(b=>b!==world.raw.bodies[0]&&b.mass===1);
    r.destroy(next.rootRef);assert.equal(world.raw.bodies.length,2);assert.equal(world.raw.broadphase.axisList.includes(body),false);
    assert.equal(world.raw.contacts.some(c=>c.bi===body||c.bj===body),false);assert.equal(r.snapshot().poses.some(p=>p.id===next.rootRef.actorId),false);
  }
  r.destroy(r.reference('hero'));advance(r,.2);assert.equal(world.raw.bodies.length,1);assert.deepEqual(r.snapshot().registry.actors,[]);assert.equal(r.snapshot().camera.controller,null);world.dispose();
});

test('aggregate imported-model budget rejects a whole spawn graph before bodies or IDs are allocated',()=>{
  const object=entity('model',{render:{shape:'box'},collider:collider()});
  object.model={name:'large',vertices:Array.from({length:4096*3},(_,i)=>i%3===0?1:0),indices:[0,1,2]};
  const s=scene(),{runtime:r,world}=start(s,context(s,[object])),before=r.snapshot();
  assert.throws(()=>r.spawn({nodes:Array.from({length:5},(_,i)=>({prototypeId:'model',...(i?{parentIndex:0}:{})})),parent:null}),/20,000/);
  assert.deepEqual(r.snapshot(),before);assert.equal(world.raw.bodies.length,1);
  assert.equal(spawn(r,'model').rootRef.generation,1);r.dispose();
});

test('initial behavior failures and explicit disposal release the whole physical world',()=>{
  const s=scene([hero()],logic([], [rule('bad',[{type:'spawn',nodes:[{prototypeId:'missing'}],parent:null}])])),ctx=context(s);
  const Original=VibePhysics.World;let failedWorld;
  VibePhysics.World=class extends Original{constructor(...args){super(...args);failedWorld=this;}};
  try{assert.throws(()=>VibeSimulation.create(s,[],[],ctx),/prototype/);}finally{VibePhysics.World=Original;}
  assert.equal(failedWorld.raw.bodies.length,0);
  const clean=scene([hero()]),{runtime:r,world}=start(clean),old=r.reference('hero');
  r.dispose();r.dispose();assert.equal(world.raw.bodies.length,0);assert.equal(r.exists(old),false);assert.equal(r.reference('hero'),null);
  r.advance(.1);r.input({keys:[],jump:1,interact:1,paused:false});
  assert.throws(()=>r.snapshot(),/종료/);assert.throws(()=>r.spawn({nodes:[],parent:null}),/아직/);assert.throws(()=>r.readProperty('actor.name',old),/대상/);
});
