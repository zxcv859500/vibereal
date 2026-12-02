const test = require('node:test');
const assert = require('node:assert/strict');
global.window = {CANNON:require('../web/vendor/cannon.min.js')};
require('../web/physics.js');
const {World} = window.VibePhysics;
const half = {x:.5,y:.5,z:.5};
const dynamic = {kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
const at = (x,y,z=0) => ({x,y,z});
function simulate(world, frames=120, dt=1/60, before) {
  for(let i=0;i<frames;i++) world.advance(dt,before);
}

test('fixed-step simulation stacks boxes onto an elevated static body and the island is finite', () => {
  const world = new World({extent:{rx:10,rz:8}});
  const stand = world.add({...dynamic,kind:'static'},at(0,.5),half);
  const lower = world.add(dynamic,at(0,2),half);
  const upper = world.add(dynamic,at(.03,4),half);
  const outside = world.add(dynamic,at(14,1),half);
  simulate(world,240);
  assert.equal(stand.position.y,.5);
  assert.ok(Math.abs(lower.position.y-1.5)<.04);
  assert.ok(Math.abs(upper.position.y-2.5)<.06);
  assert.ok(outside.position.y < -10);
  world.dispose();
});

test('a sphere transfers momentum to another dynamic sphere and finite mass changes the response', () => {
  function impact(mass) {
    const w = new World({gravity:0});
    const opts = {...dynamic,shape:'sphere',bounce:.7,friction:0};
    const a = w.add(opts,at(-1.8,2),half);
    const b = w.add({...opts,mass},at(0,2),half);
    a.velocity.x = 5;
    simulate(w,60);
    return b.position.x;
  }
  assert.ok(impact(1)>1.2);
  assert.ok(impact(20)<impact(1)*.35);
});

test('friction slows a sliding box and restitution changes rebound height', () => {
  function slide(friction) {
    const w = new World();
    const b = w.add({...dynamic,friction},at(0,.50),half);
    b.velocity.x=5;simulate(w,120);
    return b.position.x;
  }
  function rebound(bounce) {
    const w = new World();
    const b=w.add({...dynamic,shape:'sphere',bounce},at(0,3),half);
    let rising=false, peak=0;
    for(let i=0;i<180;i++) {
      w.advance(1/120);
      if(b.velocity.y>.4) rising=true;
      if(rising) peak=Math.max(peak,b.position.y);
    }
    return peak;
  }
  assert.ok(slide(1)<slide(0)*.5);
  assert.ok(rebound(.9)>rebound(.01)+.8);
});

test('different render cadences produce equal checkpoints, and a player motor pushes loose boxes', () => {
  function run(fps) {
    const w = new World();
    const actor = w.add({...dynamic,mass:7,friction:0},at(-2,.55),half,true);
    const obstacle = w.add(dynamic,at(0,.55),half);
    const before=dt=>w.drive(actor,2,0,dt);
    simulate(w,2*fps,1/fps,before);
    assert.ok(obstacle.position.x>.8);
    assert.ok(actor.position.x < obstacle.position.x-.8);
    return obstacle.position.x;
  }
  assert.ok(Math.abs(run(30)-run(120))<1e-5);
});
