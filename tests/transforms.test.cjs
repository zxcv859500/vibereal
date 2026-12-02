const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
global.THREE=require('../web/vendor/three.min.js');
global.CANNON=require('../web/vendor/cannon.min.js');
require('../web/scene/transforms.js');
require('../web/scene/components.js');
require('../web/runtime/behavior.js');
require('../web/scene/format.js');
require('../web/render/art.js');
require('../web/physics.js');
require('../web/runtime/mesh.js');
require('../web/runtime/simulation.js');
require('../web/commands.js');
global.encodeVertices=values=>Array.from(values);
const H=VibeTransforms;
const near=(a,b,epsilon=1e-9)=>{assert.equal(a.length,b.length);a.forEach((v,i)=>assert.ok(Math.abs(v-b[i])<epsilon,`${i}: ${v} != ${b[i]}`));};
const object=(id,type='rock',extra={})=>({id,type,name:id,x:0,y:0,z:0,scale:1,...extra});
const scene=objects=>({version:4,name:'변환 실험',theme:'grove',goal:0,speed:4.2,objects:[object('player','player',{x:-5}),object('gate','gate',{x:6}),...objects]});
const cube={name:'cube',vertices:[-.5,0,-.5,.5,0,-.5,.5,1,-.5,-.5,1,-.5,-.5,0,.5,.5,0,.5,.5,1,.5,-.5,1,.5],indices:[0,2,1,0,3,2,4,5,6,4,6,7,3,7,6,3,6,2,0,1,5,0,5,4,0,4,7,0,7,3,1,2,6,1,6,5]};

test('affine hierarchy matches THREE XYZ composition, preserving shear and inverse mapping',()=>{
  const parent=object('parent','rock',{x:3,y:2,z:-4,scale:1.3,rotation:[20,70,-15],scale3:[2,.5,1.7]});
  const child=object('child','rock',{parentId:'parent',x:2,y:-1,z:3,rotation:[-30,15,55],scale:.8,scale3:[.7,3,1.2]});
  function oracle(o){return new THREE.Matrix4().compose(new THREE.Vector3(o.x,o.y,o.z),new THREE.Quaternion().setFromEuler(new THREE.Euler(...o.rotation.map(x=>x*Math.PI/180),'XYZ')),new THREE.Vector3(...o.scale3.map(x=>x*o.scale)));}
  const expected=oracle(parent).multiply(oracle(child));
  const actual=H.world([child,parent]).get('child');
  near(actual,expected.elements);
  const p=[.4,-1.5,2.3];near(H.point(H.inverse(actual),H.point(actual,p)),p);
  const normal=new THREE.Vector3(0,1,0).applyMatrix3(new THREE.Matrix3().getNormalMatrix(expected)).normalize();
  near(H.normal(actual,[0,1,0]),normal.toArray());
});

test('v4 transform validation rejects dangling parents, cycles, bad arrays and unstable hierarchy',()=>{
  const original=scene([object('a'),object('b','rock',{parentId:'a',y:-2})]);
  assert.equal(VibeEngine.validate(original).version,4);
  for(const change of [o=>o.parentId='missing',o=>o.parentId='b',o=>o.rotation=[0,0],o=>o.rotation=[0,NaN,0],o=>o.scale3=[1,0,1],o=>o.scale3=[1,21,1]]){
    const s=structuredClone(original);change(s.objects[3]);assert.throws(()=>VibeEngine.validate(s));
  }
  const cyclic=structuredClone(original);cyclic.objects[2].parentId='b';assert.throws(()=>VibeEngine.validate(cyclic),/순환/);
  const chain=Array.from({length:33},(_,i)=>object('chain'+i,'rock',i?{parentId:'chain'+(i-1)}:{}));
  assert.throws(()=>VibeEngine.validate(scene(chain)),/32/);
  assert.throws(()=>VibeEngine.validate(scene(chain.slice().reverse())),/32/);
  const small=Array.from({length:4},(_,i)=>object('small'+i,'rock',{scale:.2,scale3:[.05,.05,.05],...(i?{parentId:'small'+(i-1)}:{})}));
  assert.throws(()=>VibeEngine.validate(scene(small)),/너무 작/);
  const large=Array.from({length:5},(_,i)=>object('large'+i,'rock',{scale:4,scale3:[20,20,20],...(i?{parentId:'large'+(i-1)}:{})}));
  assert.throws(()=>VibeEngine.validate(scene(large)),/허용 범위/);
});

test('legacy scenes stay legacy; authored identity transforms explicitly promote and round-trip',()=>{
  const old=VibeEngine.starter('grove');assert.deepEqual(VibeEngine.validate(old),old);
  old.objects[2].rotation=[0,0,0];
  const next=VibeEngine.validate(old);assert.equal(next.version,4);
  assert.deepEqual(VibeEngine.validate(JSON.parse(JSON.stringify(next))),next);
  assert.equal(old.version,1);
});

test('native meshes remain unit-local while collider bounds retain legacy scalar encoding',()=>{
  const s=scene([object('one','rock',{model:cube}),object('two','rock',{model:cube,x:3,scale:2,scale3:[3,.5,1],body:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0}})]);
  const baked=VibeMesh.bake(s);
  const positions=id=>baked.parts.find(p=>p.id===id).vertices.filter((_,i)=>i%6<3);
  near(positions('one'),positions('two'));
  near(baked.colliders[0].half,[1,1,1]);near(baked.colliders[0].offset,[0,1,0]);
  const m=H.world(s.objects).get('two');near(H.point(m,[.5,1,.5]),[6,1,1]);
});

test('affine box physics uses transformed corners rather than an axis-aligned approximation',()=>{
  const parent=object('p','rock',{rotation:[10,30,20],scale3:[2,1,.5]});
  const child=object('c','rock',{parentId:'p',rotation:[0,0,35],scale3:[1,.7,1]});
  const m=H.world([parent,child]).get('c'), world=new VibePhysics.World({gravity:0});
  const body=world.addAffine({kind:'dynamic',shape:'box',mass:1,friction:0,bounce:0},{x:0,y:4,z:0},{x:.5,y:.5,z:.5},m);
  const original=new CANNON.Box(new CANNON.Vec3(.5,.5,.5)).convexPolyhedronRepresentation;
  body.shapes[0].vertices.forEach((p,i)=>near(p.toArray(),H.vector(m,original.vertices[i].toArray())));
  for(let i=0;i<30;i++)world.advance(1/60);
  near(body.position.toArray(),[0,4,0]);world.dispose();
});

test('dynamic parents move and rotate visual children while preserving authored data',()=>{
  const parent=object('carrier','platform',{model:cube,y:4,rotation:[0,0,20],scale3:[1.5,.8,1],body:{kind:'dynamic',shape:'box',mass:3,friction:.5,bounce:.1}});
  const child=object('badge','gate',{parentId:'carrier',x:1,y:2,rotation:[10,30,0],scale:.3});
  const s=scene([parent,child]), original=structuredClone(s), baked=VibeMesh.bake(s), sim=VibeSimulation.create(s,baked.colliders);
  let frame=sim.snapshot();
  near(frame.poses.find(p=>p.id==='badge').matrix,H.multiply(frame.poses.find(p=>p.id==='carrier').matrix,H.local(child)));
  for(let i=0;i<90;i++)sim.advance(1/60);
  frame=sim.snapshot();
  const carrier=frame.poses.find(p=>p.id==='carrier'), badge=frame.poses.find(p=>p.id==='badge');
  assert.ok(carrier.p[1]<3);
  near(badge.matrix,H.multiply(carrier.matrix,H.local(child)),1e-8);
  assert.deepEqual(s,original);
});

test('rotated nonuniform static bodies support falling bodies and snapshots contain every transform',()=>{
  const floor=object('floor','platform',{model:cube,rotation:[0,45,0],scale3:[3,.5,2],body:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0}});
  const falling=object('falling','rock',{model:cube,y:3,scale:.5,rotation:[0,25,0],body:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0}});
  const s=scene([floor,falling]), sim=VibeSimulation.create(s,VibeMesh.bake(s).colliders);
  for(let i=0;i<180;i++)sim.advance(1/60);
  const frame=sim.snapshot(), pose=frame.poses.find(p=>p.id==='falling');
  assert.equal(frame.poses.length,s.objects.length);
  assert.ok(Math.abs(pose.p[1]-.5)<.04,JSON.stringify(pose.p));
  assert.ok(frame.poses.every(p=>p.matrix.length===16 && p.matrix.every(Number.isFinite)));
});

test('offline transform commands preserve other fields and reject cycles as a whole',()=>{
  const s=scene([object('parent','rock'),object('child','rock')]);
  const a=VibeCommands.plan('선택한 바위의 Y축 회전을 90도로 설정해 줘',s,'child').scene;
  near(a.objects.find(o=>o.id==='child').rotation,[0,90,0]);
  const b=VibeCommands.plan('선택한 바위의 X축 크기를 2로 설정해 줘',a,'child').scene;
  near(b.objects.find(o=>o.id==='child').scale3,[2,1,1]);
  const c=VibeCommands.plan('선택한 바위의 부모를 parent로 설정해 줘',b,'child').scene;
  assert.equal(c.objects.find(o=>o.id==='child').parentId,'parent');
  assert.throws(()=>VibeCommands.plan('선택한 바위의 부모를 child로 설정해 줘',c,'parent'),/순환/);
  const d=VibeCommands.plan('선택한 바위의 부모 연결을 해제해 줘',c,'child').scene;
  assert.equal(d.objects.find(o=>o.id==='child').parentId,undefined);
  assert.throws(()=>VibeCommands.plan('선택한 바위의 Y축 회전을 90도로 설정하지 마',s,'child'));
  assert.deepEqual(s,scene([object('parent','rock'),object('child','rock')]));
});

test('unknown authored data and null transform values are rejected instead of silently erased',()=>{
  for(const mutate of [s=>s.futureFeature={enabled:true},s=>s.objects[2].futureComponent={},s=>s.objects[2].rotation=null,s=>s.objects[2].scale3=[1,null,1],s=>s.objects[2].parentId=null]){
    const value=scene([object('item')]);mutate(value);assert.throws(()=>VibeEngine.validate(value));
  }
});

test('renaming or deleting an object whose name mentions rotation does not execute a transform',()=>{
  const s=scene([object('item','rock',{name:'회전 바위'})]);
  const renamed=VibeCommands.plan('회전 바위의 이름을 큰 바위로 변경해 줘',s,'item').scene;
  assert.equal(renamed.objects.find(o=>o.id==='item').name,'큰 바위');
  const deleted=VibeCommands.plan('회전 바위를 삭제해 줘',s,'item').scene;
  assert.equal(deleted.objects.find(o=>o.id==='item'),undefined);
});

test('a sideways portal detects entry in its authored local space',()=>{
  const s=scene([]);s.objects[0].x=-2;
  Object.assign(s.objects[1],{x:0,rotation:[0,0,90],portal:{levelId:'next'}});
  const sim=VibeSimulation.create(s);
  sim.advance(1/60);
  assert.deepEqual(sim.snapshot().portal,{levelId:'next'});
});

test('axis edits do not take a number from an object ID containing x or y',()=>{
  const s=scene([object('proxy_3')]);
  const value=VibeCommands.plan('proxy_3의 X축 크기를 2로 설정해 줘',s,'proxy_3').scene;
  near(value.objects.find(o=>o.id==='proxy_3').scale3,[2,1,1]);
});

test('animated shear updates a static child collider to the same full affine as its rendered corners',()=>{
  const Original=VibePhysics.World, bodies=[];
  VibePhysics.World=class extends Original {
    addAffine(...args){const body=super.addAffine(...args);bodies.push(body);return body;}
  };
  let sim;
  const parent=object('ancestor','rock',{x:5,scale3:[3,1,1]});
  const spinner=object('spinner','crystal',{parentId:'ancestor',x:1,y:2});
  const child=object('collider','platform',{parentId:'spinner',x:1,y:1,model:cube,body:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0}});
  const s=scene([parent,spinner,child]);
  try {sim=VibeSimulation.create(s,VibeMesh.bake(s).colliders);}
  finally {VibePhysics.World=Original;}
  const body=bodies.at(-1);
  for(let checkpoint=0;checkpoint<3;checkpoint++) {
    for(let i=0;i<30;i++) sim.advance(1/60);
    const matrix=sim.snapshot().poses.find(p=>p.id===child.id).matrix;
    const physical=body.shapes[0].vertices.map(v=>body.quaternion.vmult(v).vadd(body.position).toArray());
    for(let i=0;i<cube.vertices.length;i+=3) {
      const visible=H.point(matrix,cube.vertices.slice(i,i+3));
      assert.ok(physical.some(p=>Math.hypot(...p.map((v,k)=>v-visible[k]))<1e-7),JSON.stringify({visible,physical}));
    }
  }
});
