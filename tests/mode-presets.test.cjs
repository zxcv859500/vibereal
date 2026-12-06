'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;
global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');

const item=(type,x,z,id=type)=>({id,type,name:id,x,y:0,z,scale:1});
function scene(mode,seconds=60){
  const objects=[item('player',0,0),item('gate',5,0)];
  if(mode==='collect')objects.push(item('crystal',-2,0));
  if(mode==='survive')objects.push(item('hazard',2,0));
  return {version:12,name:'mode golden',theme:'grove',goal:mode==='collect'?1:0,speed:4.2,rules:{mode,seconds},objects};
}
function paired(source){
  const legacy=VibeSimulation.create(source);
  const versioned=VibeSimulation.create({...source,rules:{...source.rules,presetVersion:1}});
  const compare=()=>assert.deepEqual(versioned.snapshot(),legacy.snapshot());
  compare();
  return {legacy,versioned,compare,close(){legacy.dispose();versioned.dispose();}};
}
function frames(pair,count){for(let i=0;i<count;i++){pair.legacy.advance(1/60);pair.versioned.advance(1/60);pair.compare();}}
function advance(pair,elapsed){pair.legacy.advance(elapsed);pair.versioned.advance(elapsed);pair.compare();}
function walk(pair,x,z){
  for(let i=0;i<300;i++){
    const pose=pair.legacy.snapshot().poses.find(o=>o.id==='player').p;
    if(Math.hypot(x-pose[0],z-pose[2])<.15||pair.legacy.snapshot().status.mode!=='play')return;
    const dx=x-pose[0],dz=z-pose[2];
    const right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
    const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
    for(const runtime of [pair.legacy,pair.versioned])runtime.input({keys,jump:0,paused:false});
    pair.legacy.advance(1/60);pair.versioned.advance(1/60);pair.compare();
  }
  assert.fail('unreachable waypoint '+[x,z]);
}

test('scene format 13 preserves explicit version 1 and legacy scenes keep their old wire shape',()=>{
  const source=scene('race',30),legacy=VibeEngine.validate(source);
  assert.equal(legacy.version,12);assert.deepEqual(legacy.rules,{mode:'race',seconds:30});
  const explicit=VibeEngine.validate({...source,rules:{...source.rules,presetVersion:1}});
  assert.equal(explicit.version,13);assert.deepEqual(explicit.rules,{mode:'race',seconds:30,presetVersion:1});
  assert.throws(()=>VibeEngine.validate({...source,rules:{...source.rules,presetVersion:2}}),/프리셋 버전/);
  assert.throws(()=>VibeEngine.validate({...source,rules:{mode:'custom',seconds:30,presetVersion:1}}),/사용자 모드/);
});

test('collect v1 golden keeps score, closed gate, opened gate and win identical to legacy rules',()=>{
  const pair=paired(scene('collect'));
  try{
    walk(pair,5,0);
    assert.equal(pair.legacy.snapshot().status.mode,'play');
    assert.equal(pair.legacy.snapshot().status.remaining,null);
    assert.match(pair.legacy.snapshot().status.message,/수정 1개를 더/);
    walk(pair,-2,0);assert.equal(pair.legacy.snapshot().status.collected,1);
    assert.deepEqual(pair.legacy.snapshot().hidden,['crystal']);
    walk(pair,5,0);assert.equal(pair.legacy.snapshot().status.mode,'won');
  }finally{pair.close();}
});

test('race v1 golden keeps exit wins and countdown timeout losses identical to legacy rules',()=>{
  const finish=paired(scene('race',30));
  try{walk(finish,5,0);assert.equal(finish.legacy.snapshot().status.mode,'won');}
  finally{finish.close();}
  const timeout=paired(scene('race',5));
  try{advance(timeout,6);assert.equal(timeout.legacy.snapshot().status.mode,'lost');assert.equal(timeout.legacy.snapshot().status.remaining,0);}
  finally{timeout.close();}
});

test('survive v1 golden keeps hazard pursuit, contact loss and timeout win identical to legacy rules',()=>{
  const chase=paired(scene('survive',20));
  try{
    frames(chase,10);
    assert.ok(chase.legacy.snapshot().poses.find(o=>o.id==='hazard').p[0]<2);
    frames(chase,90);assert.equal(chase.legacy.snapshot().status.mode,'lost');
  }finally{chase.close();}
  const safeScene=scene('survive',5);safeScene.objects.pop();
  const timeout=paired(safeScene);
  try{advance(timeout,6);assert.equal(timeout.legacy.snapshot().status.mode,'won');}
  finally{timeout.close();}
});
