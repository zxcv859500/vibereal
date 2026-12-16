const test = require('node:test');
const assert = require('node:assert/strict');

global.window = globalThis;
global.CANNON = require('../web/vendor/cannon.min.js');
require('../web/scene/transforms.js');
require('../web/scene/components.js');
require('../web/runtime/behavior.js');
require('../web/physics.js');
require('../web/scene/format.js');
require('../web/runtime/simulation.js');

function item(type, x, y, z, extra = {}) {
  return {id:type, type, x, y, z, scale:1, ...extra};
}

function scene(extra = {}) {
  return {objects:[item('player',0,0,0), item('gate',5,0,0)], speed:4.2, goal:0, ...extra};
}

function pose(sim, id = 'player') {
  return sim.snapshot().poses.find(o => o.id === id);
}

function frames(sim, count) {
  for (let i = 0; i < count; i++) sim.advance(1 / 60);
}

function walk(sim, x, z) {
  for (let i = 0; i < 300; i++) {
    const [px, , pz] = pose(sim).p;
    if (Math.hypot(x - px, z - pz) < 0.15 || sim.snapshot().status.mode !== 'play' || sim.snapshot().portal) return;
    const dx = x - px, dz = z - pz;
    const right = dx * Math.cos(0.34) - dz * Math.sin(0.34);
    const forward = -dx * Math.sin(0.34) - dz * Math.cos(0.34);
    const keys = [right > 0.07 && 'KeyD', right < -0.07 && 'KeyA', forward > 0.07 && 'KeyW', forward < -0.07 && 'KeyS'].filter(Boolean);
    sim.input({keys, jump:0, paused:false});
    sim.advance(1 / 60);
  }
  assert.fail('unreachable waypoint ' + [x,z]);
}

function rootMotionAsset(distance) {
  const bytes=Buffer.alloc(32);
  bytes.writeFloatLE(0,0);bytes.writeFloatLE(1,4);
  [0,0,0,0,0,distance].forEach((value,index)=>bytes.writeFloatLE(value,8+index*4));
  const gltf={nodes:[{name:'hips'}],animations:[{name:'Walk',samplers:[{input:0,output:1}],channels:[{sampler:0,target:{node:0,path:'translation'}}]}],
    buffers:[{uri:'data:application/octet-stream;base64,'+bytes.toString('base64'),byteLength:bytes.length}],
    bufferViews:[{buffer:0,byteOffset:0,byteLength:8},{buffer:0,byteOffset:8,byteLength:24}],
    accessors:[{bufferView:0,componentType:5126,count:2,type:'SCALAR'},{bufferView:1,componentType:5126,count:2,type:'VEC3'}]};
  return {id:'root-motion-asset',skeletalGltf:JSON.stringify(gltf),animationClips:[{name:'Walk',duration:1}]};
}

function rootMotionScene(distance, actorTransform = {}) {
  const level=scene({assets:[rootMotionAsset(distance)]});
  level.objects[0]={...level.objects[0],...actorTransform,assetId:'root-motion-asset',components:{animation:{idleClip:'Idle',moveClip:'Walk',attackClip:'Attack',fadeSeconds:.2,rootMotionNode:'hips'}}};
  return level;
}

test('format-33 root motion drives fixed-step physics from the planar glTF curve and caps controller speed',()=>{
  const idle=VibeSimulation.create(rootMotionScene(1));
  frames(idle,60);
  assert.deepEqual(pose(idle).p,[0,0,0],'root-motion clips do not move the actor without movement input');
  assert.equal(idle.snapshot().animations[0].rootMotionTime,0,'idle does not advance the extracted root-motion clock');
  idle.dispose();

  const sim=VibeSimulation.create(rootMotionScene(1));
  sim.input({keys:['KeyW'],jump:0,paused:false});
  for(let i=0;i<120;i++)sim.advance(1/120);
  const moved=pose(sim).p,animation=sim.snapshot().animations[0];
  assert.ok(Math.hypot(moved[0],moved[2])>.85&&Math.hypot(moved[0],moved[2])<1.1,
    'one meter of authored planar root translation drives about one meter of collision-resolved travel: '+moved);
  assert.ok(Math.abs(animation.rootMotionTime-1)<1e-9,'the fixed-step root-motion clock advances with the move clip');
  sim.dispose();

  const nonuniform=VibeSimulation.create(rootMotionScene(1,{scale3:[2,1,.5]}));
  nonuniform.input({keys:['KeyW'],jump:0,paused:false});
  for(let i=0;i<120;i++)nonuniform.advance(1/120);
  const nonuniformDistance=Math.hypot(pose(nonuniform).p[0],pose(nonuniform).p[2]);
  assert.ok(nonuniformDistance>.45&&nonuniformDistance<.55,
    'local-Z root motion uses the actor world basis and the 0.5 Z scale, not the maximum 2.0 scale: '+nonuniformDistance);
  nonuniform.dispose();

  const blockedScene=rootMotionScene(1);blockedScene.objects.push(item('tree',-.1,0,-.8));
  const blocked=VibeSimulation.create(blockedScene);
  blocked.input({keys:['KeyW'],jump:0,paused:false});
  for(let i=0;i<120;i++)blocked.advance(1/120);
  const blockedPosition=pose(blocked).p,blockedAnimation=blocked.snapshot().animations[0];
  assert.ok(Math.hypot(blockedPosition[0],blockedPosition[2])<.75,
    'a static collider blocks extracted root travel instead of the visual skeleton walking through it: '+blockedPosition);
  assert.ok(blockedAnimation.rootMotionTime>.9,'the authored gait clock can continue while collision resolution constrains actor motion');
  blocked.dispose();

  const capped=VibeSimulation.create(rootMotionScene(10));
  capped.input({keys:['KeyW'],jump:0,paused:false});
  for(let i=0;i<120;i++)capped.advance(1/120);
  const distance=Math.hypot(pose(capped).p[0],pose(capped).p[2]);
  assert.ok(distance>3.5&&distance<=4.2+1e-6,
    'an unusually fast root-motion clip is capped by the authored controller speed: '+distance);
  capped.dispose();
});

test('headless collect snapshots contain complete state and leave the editable scene intact', () => {
  const level = scene({goal:1});
  level.objects.push(item('crystal',-2,0,0));
  const original = structuredClone(level);
  const sim = VibeSimulation.create(level);
  assert.deepEqual(pose(sim).q, [0, Math.sin(0.65/2), 0, Math.cos(0.65/2)]);
  walk(sim, 5, 0);
  assert.match(sim.snapshot().status.message, /1개를 더/);
  walk(sim, -2, 0);
  const collected = sim.snapshot();
  assert.equal(collected.status.collected, 1);
  assert.deepEqual(collected.hidden, ['crystal']);
  walk(sim, 5, 0);
  const won = sim.snapshot();
  assert.deepEqual(won.status, {mode:'won',collected:1,goal:1,remaining:null,message:'관문에 도착했습니다!'});
  assert.deepEqual(won.hidden, ['crystal']);
  assert.notDeepEqual(collected.poses, won.poses);
  frames(sim, 120);
  assert.deepEqual(sim.snapshot(), won);
  assert.deepEqual(level, original);
  assert.deepEqual(VibeSimulation.create(level).snapshot().hidden, []);
});

test('race clock consumes elapsed time, ignores paused time and survives resend of jump count', () => {
  const sim = VibeSimulation.create(scene({rules:{mode:'race',seconds:7}}));
  sim.input({keys:['KeyD'],jump:1,paused:false});
  frames(sim, 3);
  const first = sim.snapshot();
  assert.ok(first.poses[0].p[1] > 0.3);
  sim.input({keys:['KeyD'],jump:1,paused:true});
  sim.advance(20);
  assert.deepEqual(sim.snapshot(), first);
  sim.input({keys:[],jump:1,paused:false});
  frames(sim, 75);
  assert.equal(pose(sim).p[1], 0);
  sim.input({keys:[],jump:1,paused:false});
  sim.advance(1/60);
  assert.equal(pose(sim).p[1], 0);
  sim.advance(6);
  assert.equal(sim.snapshot().status.mode, 'lost');
  assert.equal(sim.snapshot().status.remaining, 0);
});

test('survival sends the chasing hazard pose and terminates on contact or timeout', () => {
  const level = scene({rules:{mode:'survive', seconds:5}});
  level.objects.push(item('hazard',2,0,0));
  const sim = VibeSimulation.create(level);
  frames(sim, 10);
  const thorn = pose(sim,'hazard');
  assert.ok(thorn.p[0] < 2 && thorn.q[1] > 0);
  frames(sim, 90);
  assert.equal(sim.snapshot().status.mode, 'lost');
  assert.ok(sim.snapshot().status.remaining > 0);
  const safe = VibeSimulation.create(level);
  safe.advance(5);
  assert.equal(safe.snapshot().status.mode, 'won');
});

test('format 12 custom scenes can start without a controller or gate',()=>{
  const custom={version:12,name:'Controllerless custom',theme:'grove',goal:0,speed:4.2,
    rules:{mode:'custom',seconds:60},objects:[item('entity',0,0,0,{id:'marker'})]};
  const sim=VibeSimulation.create(custom);
  assert.equal(Object.hasOwn(sim.snapshot(),'camera'),false);
  assert.equal(sim.snapshot().status.mode,'play');
  assert.deepEqual(sim.snapshot().poses.map(p=>p.id),['marker']);
  assert.throws(()=>VibeSimulation.create({...custom,version:11}),/플레이어가 필요합니다/);
  assert.throws(()=>VibeSimulation.create({...custom,rules:{mode:'collect',seconds:60}}),/플레이어가 필요합니다/);
});

test('format 34 navigate action follows a collision-checked route and reports a blocked destination',()=>{
  const wall={id:'wall',type:'entity',name:'벽',x:2,y:0,z:0,scale:1,components:{render:{shape:'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[.6,1,2],offset:[0,.5,0]}}};
  const logic=destination=>({version:18,variables:[],signals:[],functions:[],stateMachines:[],rules:[{id:'navigate',name:'목적지 이동',event:{type:'start'},conditions:[],actions:[{type:'navigate',target:{kind:'actor',actor:'guard'},value:destination}],once:true}]});
  const guard=item('entity',0,0,0,{id:'guard',components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]}}});
  const level=scene({version:12,rules:{mode:'custom',seconds:60},objects:[item('player',-5,0,0,{components:{controller:{speed:4,jump:7.35}}}),guard,wall],logic:logic([4,0,0])});
  assert.doesNotThrow(()=>VibeComponents.logic(level.logic,level.objects,[],{projectVersion:34,componentTypes:[]}));
  assert.throws(()=>VibeComponents.logic(level.logic,level.objects,[],{projectVersion:33,componentTypes:[]}),/프로젝트 형식 34/);
  const sim=VibeSimulation.create(level,[],[],undefined);
  for(let i=0;i<300;i++)sim.advance(1/60);
  const final=pose(sim,'guard').p;
  assert.ok(Math.hypot(final[0]-4,final[2])<.2,'NPC controller reaches the destination after routing around the wall: '+final);
  assert.equal(sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation,'arrived');
  sim.dispose();

  assert.throws(()=>VibeSimulation.create({...level,logic:logic([2,0,0])},[],[],undefined),/경로를 찾을 수 없습니다/);
  assert.throws(()=>VibeSimulation.create({...level,logic:logic([4,8,0])},[],[],undefined),/경로를 찾을 수 없습니다/,'a destination with unsupported world height cannot arrive at the floor instead');
});

test('format 34 reports blocked after a chase replan fails and stops the stale route',()=>{
  const wall={id:'wall',type:'entity',name:'벽',x:2,y:0,z:0,scale:1,components:{render:{shape:'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[.6,1,2],offset:[0,.5,0]}}};
  const guard=item('entity',0,0,0,{id:'guard',components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]}}});
  const player=item('player',-5,0,0,{components:{controller:{speed:4,jump:7.35}}});
  const goal='entity:guard:goalX',goalX={kind:'variable',variable:goal},zero={kind:'literal',value:0};
  const navigate=value=>({type:'navigate',target:{kind:'actor',actor:'guard'},value});
  const logic={version:18,variables:[{id:'goalX',name:'목표 X',scope:'entity',owner:'guard',type:'number',initial:4}],signals:[],functions:[],stateMachines:[],rules:[
    {id:'initialRoute',name:'초기 경로',event:{type:'start'},conditions:[],actions:[navigate([{kind:'literal',value:4},zero,zero])],once:true},
    {id:'blockRoute',name:'막힌 목표 지정',event:{type:'timer',seconds:.5},conditions:[],actions:[{type:'set',variable:goal,value:{kind:'literal',value:2}}],once:true},
    {id:'follow',name:'현재 목표 추적',event:{type:'update'},conditions:[],actions:[navigate([goalX,zero,zero])],once:false}
  ]};
  const level=scene({version:12,rules:{mode:'custom',seconds:60},objects:[player,guard,wall],logic});
  const sim=VibeSimulation.create(level);let status='';
  for(let i=0;i<120;i++){
    try{sim.advance(1/60);}catch(error){assert.match(error.message,/경로를 찾을 수 없습니다/);}
    status=sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation;
    if(status==='blocked')break;
  }
  assert.equal(status,'blocked','a failed destination search updates the observable navigation status');
  const stopped=pose(sim,'guard').p;frames(sim,30);const after=pose(sim,'guard').p;
  assert.ok(Math.hypot(after[0]-stopped[0],after[2]-stopped[2])<.05,'failed replanning cancels the previous route instead of following its stale target');
  sim.dispose();
});

test('format 34 update-follow navigation reuses a nearby route goal instead of searching each fixed tick',()=>{
  const guard=item('entity',0,0,0,{id:'guard',components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]}}});
  const target=item('player',7,0,0,{components:{controller:{speed:4,jump:7.35}}});
  const destination={kind:'operation',op:'subtract',args:[{kind:'property',property:'transform.world.position.x',target:{kind:'actor',actor:'player'}},{kind:'literal',value:1}]};
  const logic={version:18,variables:[],signals:[],functions:[],stateMachines:[],rules:[{id:'follow',name:'follow',event:{type:'update'},conditions:[],actions:[{type:'navigate',target:{kind:'actor',actor:'guard'},value:[destination,0,{kind:'literal',value:0}]}],once:false}]};
  const level=scene({version:12,rules:{mode:'custom',seconds:60},objects:[guard,target],logic});
  const original=VibePhysics.World.prototype.findNavigationPath;let searches=0;
  VibePhysics.World.prototype.findNavigationPath=function(...args){searches++;return original.apply(this,args);};
  try{
    const sim=VibeSimulation.create(level);frames(sim,90);
    assert.equal(searches,1,'a stable live target is not re-planned on each update tick');
    assert.ok(pose(sim,'guard').p[0]>1,'guard follows the target using the active route');
    assert.ok(['moving','arrived'].includes(sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation));
    const settledSearches=searches;sim.input({keys:['KeyD'],jump:0,paused:false});frames(sim,30);sim.input({keys:[],jump:0,paused:false});
    assert.ok(searches>settledSearches&&searches<=settledSearches+4,'a materially moving target causes bounded replans: '+searches);
    sim.dispose();
  }finally{VibePhysics.World.prototype.findNavigationPath=original;}
});

test('format 34 retries the same route after an arrived actor is displaced',()=>{
  const guard=item('entity',0,0,0,{id:'guard',components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]}}});
  const logic={version:18,variables:[],signals:[],functions:[],stateMachines:[],rules:[{id:'home',name:'home',event:{type:'update'},conditions:[],actions:[{type:'navigate',target:{kind:'actor',actor:'guard'},value:[{kind:'literal',value:1},0,{kind:'literal',value:0}]}],once:false}]};
  const level=scene({version:12,rules:{mode:'custom',seconds:60},objects:[guard],logic});
  const OriginalWorld=VibePhysics.World;let world,searches=0;
  VibePhysics.World=class extends OriginalWorld{
    constructor(...args){super(...args);world=this;}
    findNavigationPath(...args){searches++;return super.findNavigationPath(...args);}
  };
  try{
    const sim=VibeSimulation.create(level);frames(sim,240);
    assert.equal(sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation,'arrived');
    assert.equal(searches,1);
    const body=world.raw.bodies.find(value=>value.mass>0);
    body.position.x-=1;body.velocity.set(0,0,0);body.aabbNeedsUpdate=true;
    sim.advance(1/60);
    assert.equal(searches,2,'an arrived actor that left its waypoint can request the same route again');
    assert.equal(sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation,'moving');
    sim.dispose();
  }finally{VibePhysics.World=OriginalWorld;}
});

test('project WAV actions carry mixer buses without consuming events in previews or allowing UI buttons',()=>{
  const level=scene({version:23,rules:{mode:'custom',seconds:60},assets:[{id:'audio_tone',kind:'audio'}],logic:{version:17,variables:[],signals:[],functions:[],stateMachines:[],rules:[{id:'audio',name:'오디오',event:{type:'start'},conditions:[],actions:[{type:'playAudio',audioAssetId:'audio_tone',loop:true,bus:'music'},{type:'stopAudio'}],once:false}]}});
  const sim=VibeSimulation.create(level);
  assert.equal(Object.hasOwn(sim.preview(),'audioEvents'),false);
  assert.equal(Object.hasOwn(sim.captureProgressVisit(),'audioEvents'),false);
  assert.deepEqual(sim.snapshot().audioEvents,[{seq:1,type:'play',assetId:'audio_tone',loop:true,bus:'music'},{seq:2,type:'stop'}]);
  assert.equal(Object.hasOwn(sim.snapshot(),'audioEvents'),false);
  assert.throws(()=>sim.validateActions([{type:'playAudio',audioAssetId:'audio_tone'}]),/게임 UI 버튼에서는/);
});

test('effect audio inherits the triggering actor as its spatial source',()=>{
  const level=scene({version:23,rules:{mode:'custom',seconds:60},objects:[
    item('player',0,0,0),
    item('entity',0,0,0,{id:'speaker',components:{gameplay:{role:'collectible'},trigger:{shape:'sphere',size:[2,2,2],offset:[0,0,0]}}})
  ],assets:[{id:'audio_tone',kind:'audio'}],logic:{version:17,variables:[],signals:[],functions:[],stateMachines:[],rules:[
    {id:'audio',name:'공간 효과음',event:{type:'enter',source:'speaker'},conditions:[],actions:[{type:'playAudio',audioAssetId:'audio_tone'}],once:false}
  ]}});
  const sim=VibeSimulation.create(level);
  sim.advance(1/60);
  assert.deepEqual(sim.snapshot().audioEvents,[{seq:1,type:'play',assetId:'audio_tone',loop:false,bus:'effects',sourceActorId:'speaker'}]);
});

test('audio event overflow rejects new playback while a full queue still preserves stop-all',()=>{
  const wav={id:'audio_tone',kind:'audio'};
  const play=()=>({type:'playAudio',audioAssetId:'audio_tone'});
  const rules=Array.from({length:8},(_,index)=>({id:'audio'+index,name:'audio'+index,event:{type:'start'},conditions:[],actions:Array.from({length:16},play),once:false}));
  const base=scene({version:23,rules:{mode:'custom',seconds:60},assets:[wav]});
  const full={...base,logic:{version:17,variables:[],signals:[],functions:[],stateMachines:[],rules}};
  const stopped=VibeSimulation.create({...full,logic:{...full.logic,rules:[...rules,{id:'stop',name:'stop',event:{type:'start'},conditions:[],actions:[{type:'stopAudio'}],once:false}]} });
  assert.deepEqual(stopped.snapshot().audioEvents,[{seq:129,type:'stop'}]);
  assert.throws(()=>VibeSimulation.create({...full,logic:{...full.logic,rules:[...rules,{id:'overflow',name:'overflow',event:{type:'start'},conditions:[],actions:[play()],once:false}]} }).snapshot(),/오디오 이벤트는 128개까지/);
});

for (const physics of [false, true]) {
  test('portal arrival blocks overlapping gates until exit and resumes the visit, physics=' + physics, () => {
    const destination = {levelId:'cave', actorId:'door'};
    const level = scene({
      arrivalGateId:'gate',
      visit:{hidden:['first','unrelated'], remaining:7.8},
      rules:{mode:'race',seconds:30},
      ...(physics ? {physics:{gravity:9.81}} : {})
    });
    level.objects.push(item('gate',5,0,0,{id:'finish'}), item('crystal',-2,0,2,{id:'first'}));
    level.objects[1].portal = destination;
    const original = structuredClone(level);
    const sim = VibeSimulation.create(level);
    assert.deepEqual(pose(sim).p,[5,0,0]);
    frames(sim,6);
    assert.equal(sim.snapshot().portal,undefined);
    assert.equal(sim.snapshot().status.mode,'play');
    assert.deepEqual(sim.snapshot().hidden,['first']);
    walk(sim,2.5,0);
    walk(sim,5,0);
    const departure = sim.snapshot();
    assert.deepEqual(departure.portal,destination);
    assert.deepEqual(departure.visit.hidden,['first']);
    assert.ok(departure.visit.remaining < 7.8 && departure.visit.remaining > 0);
    frames(sim,100);
    assert.deepEqual(sim.snapshot(),departure);
    assert.deepEqual(level,original);
  });
}

test('a linked gate travels before reaching the collection goal and can use the destination player start', () => {
  const level = scene({goal:1});
  level.objects.push(item('crystal',-3,0,0));
  level.objects[1].portal = {levelId:'village'};
  const sim = VibeSimulation.create(level);
  walk(sim,5,0);
  assert.deepEqual(sim.snapshot().portal,{levelId:'village'});
  assert.deepEqual(sim.snapshot().visit,{hidden:[],remaining:null});
  level.objects[0].x = 5;
  const revisit = VibeSimulation.create({...level,arrivalGateId:''});
  frames(revisit,3);
  assert.equal(revisit.snapshot().portal,undefined);
});

test('Cannon snapshots use imported scaled collider bounds and recover the original mesh origin', () => {
  const level = scene({physics:{gravity:9.81}});
  const body = {kind:'dynamic',shape:'box',mass:2,friction:0.5,bounce:0};
  const object = item('rock', 2, 3, 1, {body,model:{name:'offset model'}});
  level.objects.push(object);
  const collider = {id:object.id, half:[0.5,0.4,0.3], offset:[0.18,0.8,-0.2]};
  assert.throws(() => VibeSimulation.create(level, []), /충돌 형상/);
  const sim = VibeSimulation.create(level, [collider]);
  assert.deepEqual(pose(sim,'rock').p, [2,3,1]);
  frames(sim, 180);
  const box = pose(sim,'rock');
  assert.ok(Math.abs(box.p[1] + 0.4) < 0.02, String(box.p));
  assert.ok(box.q.every(Number.isFinite));
  sim.input({keys:[],jump:1,paused:false});
  frames(sim, 8);
  assert.ok(pose(sim).p[1] > 0.45);
  // The child can omit model triangles after the editor supplies its measured collider.
  delete object.model;
  const replay = VibeSimulation.create(level,[collider]);
  frames(replay,180);
  replay.input({keys:[],jump:1,paused:false});
  frames(replay,8);
  assert.deepEqual(replay.snapshot(), sim.snapshot());
});
