'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');

function open(){
  const source=fs.readFileSync(path.join(__dirname,'../examples/Generic-Health-Inventory.vibereal.json'),'utf8');
  const project=JSON.parse(source),original=structuredClone(project);
  assert.equal(project.version,9);assert.equal(project.levels.length,1);
  const scene=VibeEngine.validate(project.levels[0].scene,project.projectFunctions,{projectVersion:project.version});
  assert.equal(scene.rules.mode,'custom');
  assert.ok(scene.objects.some(object=>object.id==='hero'&&object.components?.controller));
  return {project,original,scene,sim:VibeSimulation.create(scene)};
}
function pose(sim,id='hero'){return sim.snapshot().poses.find(object=>object.id===id);}
function walk(sim,x,z=0){
  for(let i=0;i<600;i++){
    const [px,,pz]=pose(sim).p,snapshot=sim.snapshot();
    if(Math.hypot(x-px,z-pz)<.15||snapshot.status.mode!=='play'||snapshot.portal)return;
    const dx=x-px,dz=z-pz,right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
    const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
    sim.input({keys,jump:0,paused:false});sim.advance(1/60);
  }
  assert.fail('unreachable waypoint '+[x,z]);
}

test('generic health and inventory recipe damages, heals, collects a key and opens the exit',()=>{
  const game=open();
  try{
    walk(game.sim,2);assert.equal(game.sim.snapshot().logic.variables['game:health'],2);
    walk(game.sim,4);assert.equal(game.sim.snapshot().logic.variables['game:health'],3);
    walk(game.sim,9);let result=game.sim.snapshot();
    assert.equal(result.status.mode,'play');assert.equal(result.status.message,'출구가 잠겼습니다. 열쇠를 찾아야 합니다.');
    assert.equal(result.logic.variables['game:health'],3);assert.equal(result.logic.variables['game:keys'],0);
    assert.ok(result.hidden.includes('medkit'));
    walk(game.sim,6,3);result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:keys'],1);assert.ok(result.hidden.includes('key'));
    walk(game.sim,9);result=game.sim.snapshot();
    assert.equal(result.status.mode,'won');assert.equal(result.status.message,'체력과 열쇠를 관리해 탈출했습니다.');
    assert.deepEqual(game.project,game.original,'playing the recipe must not change authored project data');
  }finally{game.sim.dispose();}
});

test('generic health reaches zero and ends the run after repeated hazard contact',()=>{
  const game=open();
  try{
    for(let hit=0;hit<3;hit++){
      walk(game.sim,2);
      if(hit<2)walk(game.sim,-2);
    }
    const result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:health'],0);
    assert.equal(result.status.mode,'lost');assert.equal(result.status.message,'체력이 모두 소진되었습니다.');
    assert.deepEqual(game.project,game.original);
  }finally{game.sim.dispose();}
});

test('generic healing pickup does not exceed maximum health when reached at full health',()=>{
  const game=open();
  try{
    walk(game.sim,0,3);walk(game.sim,4,3);walk(game.sim,4,0);
    const result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:health'],3);
    assert.ok(result.hidden.includes('medkit'));
    assert.deepEqual(game.project,game.original);
  }finally{game.sim.dispose();}
});
