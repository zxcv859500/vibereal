const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
global.CANNON=require('../web/vendor/cannon.min.js');
require('../web/scene/transforms.js');
require('../web/runtime/checkpoint_codec.js');
require('../web/physics.js');
const {World,fixedStep,limits}=VibePhysics,C=CANNON;
const half={x:.5,y:.5,z:.5},spec={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
const at=(x=0,y=3,z=0)=>({x,y,z});
const tick=(w,n=120)=>{for(let i=0;i<n;i++)w.advance(fixedStep);};
const ray=w=>{const r=new C.RaycastResult();w.raw.raycastClosest(new C.Vec3(-4,3,0),new C.Vec3(4,3,0),{},r);return r.body;};
const arrays=w=>[w.raw.bodies,w.raw.contacts,w.raw.frictionEquations,w.raw.constraints,w.raw.solver.equations,w.raw.broadphase.axisList,w.raw.collisionMatrix.matrix,w.raw.collisionMatrixPrevious.matrix,w.raw.narrowphase.contactPointPool,w.raw.narrowphase.frictionEquationPool,w.raw.narrowphase.result,w.raw.narrowphase.frictionResult];
function capture(w,bodies=[]){return {arrays:arrays(w).map(a=>[a,a.slice()]),bodies:bodies.map(b=>[b,w.snapshotBody(b),b.world,b.index,b.shapes,b.shapes.slice(),b.material,b._listeners]),dirty:w.raw.broadphase.dirty,add:w.raw.addBodyEvent.body,remove:w.raw.removeBodyEvent.body};}
function unchanged(w,before){
  const current=arrays(w);before.arrays.forEach(([identity,items],i)=>{assert.equal(current[i],identity);assert.deepEqual(current[i],items);});
  for(const [b,state,world,index,shapes,items,material,listeners] of before.bodies){assert.deepEqual(w.snapshotBody(b),state);assert.equal(b.world,world);assert.equal(b.index,index);assert.equal(b.shapes,shapes);assert.deepEqual(b.shapes,items);assert.equal(b.material,material);assert.equal(b._listeners,listeners);}
  assert.equal(w.raw.broadphase.dirty,before.dirty);assert.equal(w.raw.addBodyEvent.body,before.add);assert.equal(w.raw.removeBodyEvent.body,before.remove);
}
function noReferences(w,body){
  assert.equal(w.raw.bodies.includes(body),false);assert.equal(w.raw.broadphase.axisList.includes(body),false);
  for(const array of arrays(w).slice(1))for(const e of array)if(e&&typeof e==='object')assert.ok(e.bi!==body&&e.bj!==body&&e.bodyA!==body&&e.bodyB!==body);
  assert.notEqual(w.raw.addBodyEvent.body,body);assert.notEqual(w.raw.removeBodyEvent.body,body);
}

test('prepared affine bodies do not enter the world, ray queries or broadphase until commit',()=>{
  const w=new World({gravity:0});w.advance(fixedStep);
  const before=capture(w),body=w.prepareAffine(spec,at(),half,VibeTransforms.identity());
  unchanged(w,before);assert.equal(body.world,null);assert.equal(ray(w),null);
  const committedBefore=capture(w);
  const plan=w.prepareChange({attach:[body]}),receipt=w.commitChange(plan);
  assert.equal(w.raw.bodies.length,2);assert.equal(ray(w),body);assert.equal(w.isAttached(body),true);
  assert.throws(()=>w.advance(fixedStep));
  w.rollbackChange(receipt);unchanged(w,committedBefore);assert.equal(body.world,null);assert.equal(ray(w),null);
  assert.throws(()=>w.commitChange(plan));assert.throws(()=>w.rollbackChange(receipt));
  w.discard(body);assert.equal(body.shapes.length,0);assert.throws(()=>w.attach(body));w.dispose();
});

test('authored collision groups require reciprocal masks and survive behavior toggles in checkpoints',()=>{
  const w=new World({gravity:0});
  const stand=w.add({...spec,kind:'static',collisionGroup:4,collisionMask:2},at(0,3),half);
  const allowed=w.add({...spec,collisionGroup:2,collisionMask:4},at(0,3),half);
  const excluded=w.add({...spec,kind:'static',collisionGroup:8,collisionMask:2},at(5,3),half);
  const oneWay=w.add({...spec,collisionGroup:2,collisionMask:4},at(5,3),half);
  tick(w,2);
  const pair=(a,b)=>w.raw.contacts.some(c=>c.bi===a&&c.bj===b||c.bi===b&&c.bj===a);
  assert.equal(pair(stand,allowed),true);assert.equal(pair(excluded,oneWay),false);
  w.setCollisionEnabled(allowed,false);assert.equal(allowed.collisionFilterMask,0);
  const bodies=[stand,allowed,excluded,oneWay],refs=['stand','allowed','excluded','oneWay'];
  const checkpointInput=()=>bodies.map((body,i)=>({body,ref:{session:'session',levelId:'room',actorId:refs[i],generation:0}}));
  const checkpoint=VibeCheckpointCodec.decode(w.captureCheckpoint({bodies:checkpointInput()}));
  assert.equal(checkpoint.bodies.find(b=>b.key.ref?.actorId==='allowed').state.collisionFilterMask,0);
  w.setCollisionEnabled(allowed,true);assert.equal(allowed.collisionFilterMask,4);
  w.restoreBody(allowed,{...w.snapshotBody(allowed),collisionFilterMask:0});
  assert.equal(allowed.collisionFilterMask,0);
  const invalid={...w.snapshotBody(allowed),collisionFilterGroup:8};
  assert.throws(()=>w.restoreBody(allowed,invalid),/충돌 플래그/);
  assert.doesNotThrow(()=>w.captureCheckpoint({bodies:checkpointInput()}));
  w.dispose();
});

test('ray queries return the closest reciprocal-filter hit without mutating world state',()=>{
  const w=new World({gravity:0});
  const source=w.add({...spec,kind:'static',collisionGroup:2,collisionMask:4},at(-4,3),half);
  const excluded=w.add({...spec,kind:'static',collisionGroup:8,collisionMask:2},at(-1,3),half);
  const allowed=w.add({...spec,kind:'static',collisionGroup:4,collisionMask:2},at(2,3),half);
  const farther=w.add({...spec,kind:'static',collisionGroup:4,collisionMask:2},at(5,3),half);
  const before=capture(w,[source,excluded,allowed,farther]);
  const prepared=w.prepare({...spec,kind:'static',collisionGroup:4,collisionMask:2},at(-2,3),half);
  const hit=w.raycast(source,[5,0,0],10);
  assert.equal(hit.body,allowed);assert.ok(hit.distance>0&&hit.distance<10);assert.equal(hit.point.length,3);assert.equal(hit.normal.length,3);
  unchanged(w,before);w.discard(prepared);
  w.setCollisionEnabled(source,false);assert.equal(w.raycast(source,[1,0,0],10),null);
  w.setCollisionEnabled(source,true);w.detach(allowed);assert.equal(w.raycast(source,[1,0,0],10).body,farther);
  w.attach(allowed);assert.throws(()=>w.raycast(source,[0,0,0],10),/방향 벡터/);
  assert.throws(()=>w.raycast(source,[1,0,0],.01),/0.05~64/);
  assert.throws(()=>w.raycast(source,[1,0,0],65),/0.05~64/);
  w.dispose();
});

test('shape overlap queries check live Cannon shapes and reciprocal filters without mutating the world',()=>{
  const w=new World({gravity:0});
  const first=w.add({...spec,kind:'static',collisionGroup:2,collisionMask:4},at(0,3),half);
  const touching=w.add({...spec,kind:'static',shape:'sphere',collisionGroup:4,collisionMask:2},at(.75,3),half);
  const separate=w.add({...spec,kind:'static',collisionGroup:4,collisionMask:2},at(4,3),half);
  const filtered=w.add({...spec,kind:'static',collisionGroup:8,collisionMask:2},at(0,3),half);
  const before=capture(w,[first,touching,separate,filtered]);
  assert.equal(w.overlaps(first,touching),true);
  assert.equal(w.overlaps(first,separate),false);
  assert.equal(w.overlaps(first,filtered),false);
  assert.equal(w.overlaps(first,first),true);
  unchanged(w,before);
  w.setCollisionEnabled(first,false);assert.equal(w.overlaps(first,touching),false);
  w.setCollisionEnabled(first,true);w.detach(touching);assert.throws(()=>w.overlaps(first,touching),/활성 본체/);
  w.dispose();
});

test('capsule collider uses the same bounded convex shape for contact and checkpoints',()=>{
  const w=new World(),ground=w.add({...spec,kind:'static'},at(0,.5),{x:5,y:.5,z:5});
  const capsule=w.add({...spec,shape:'capsule',size:[1,2,1]},at(0,3),{x:.5,y:1,z:.5});
  let contactSteps=0;
  for(let i=0;i<360;i++){
    w.advance(fixedStep);
    if(w.raw.contacts.some(c=>c.bi===capsule&&c.bj===ground||c.bi===ground&&c.bj===capsule))contactSteps++;
  }
  assert.ok(capsule.shapes[0] instanceof C.ConvexPolyhedron);
  assert.equal(capsule.shapes[0].vertices.length,50);
  assert.equal(capsule.shapes[0].faces.length,60);
  const roundCapsule=w.capsuleShape([1,1,1]);
  assert.equal(roundCapsule.vertices.length,38);
  assert.equal(roundCapsule.faces.length,48);
  assert.ok(contactSteps>0,'capsule generated real Cannon contacts with the floor');
  assert.ok(Math.abs(capsule.position.y-2)<.05,'capsule settles on top of the floor without passing through it');
  const sphere=w.add({...spec,kind:'static',shape:'sphere',size:[.5,.5,.5]},at(.6,2),{x:.25,y:.25,z:.25});
  assert.equal(w.overlaps(capsule,sphere),true,'capsule and sphere overlap query uses their live convex/sphere shapes');
  const saved=w.captureCheckpoint({bodies:[
    {body:ground,ref:{session:'session',levelId:'room',actorId:'ground',generation:0}},
    {body:capsule,ref:{session:'session',levelId:'room',actorId:'capsule',generation:0}},
    {body:sphere,ref:{session:'session',levelId:'room',actorId:'sphere',generation:0}}
  ]});
  assert.equal(VibeCheckpointCodec.decode(saved).bodies.length,4);
  w.dispose();
});

test('static model mesh colliders generate Cannon contacts and remain source-guarded',()=>{
  const model={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const meshSpec={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[10,.1,10],mesh:model};
  const w=new World(),ground=w.add(meshSpec,at(0,.5),{x:5,y:.05,z:5});
  const ball=w.add({...spec,shape:'sphere',size:[.5,.5,.5]},at(0,2),{x:.25,y:.25,z:.25});
  const box=w.add(spec,at(3,2),{x:.25,y:.25,z:.25});
  let contactSteps=0,boxContactSteps=0;
  for(let i=0;i<360;i++){
    w.advance(fixedStep);
    if(w.raw.contacts.some(c=>c.bi===ground&&c.bj===ball||c.bi===ball&&c.bj===ground))contactSteps++;
    if(w.raw.contacts.some(c=>c.bi===ground&&c.bj===box||c.bi===box&&c.bj===ground))boxContactSteps++;
  }
  assert.ok(ground.shapes[0] instanceof C.Trimesh);
  const cookedY=Array.from(ground.shapes[0].vertices).filter((_,index)=>index%3===1);
  assert.equal(Math.max(...cookedY)-Math.min(...cookedY),0,'a planar source axis stays flat; authored size does not invent thickness');
  assert.ok(contactSteps>0,'sphere generated real Cannon contacts with the imported mesh');
  assert.ok(Math.abs(ball.position.y-.75)<.06,'sphere settles on the top side of the mesh');
  assert.ok(boxContactSteps>0,'box generated real Cannon contacts with the imported mesh');
  assert.ok(Math.abs(box.position.y-.76)<.06,'box settles on the top side of the mesh');
  const saved=w.captureCheckpoint({bodies:[
    {body:ground,ref:{session:'session',levelId:'room',actorId:'ground',generation:0}},
    {body:ball,ref:{session:'session',levelId:'room',actorId:'ball',generation:0}},
    {body:box,ref:{session:'session',levelId:'room',actorId:'box',generation:0}}
  ]});
  assert.equal(VibeCheckpointCodec.decode(saved).bodies.length,4);
  const tree=ground.shapes[0].tree,original=tree.data.slice();tree.data.push(999);
  assert.throws(()=>w.captureCheckpoint({bodies:[
    {body:ground,ref:{session:'session',levelId:'room',actorId:'ground',generation:0}},
    {body:ball,ref:{session:'session',levelId:'room',actorId:'ball',generation:0}},
    {body:box,ref:{session:'session',levelId:'room',actorId:'box',generation:0}}
  ]}),/Trimesh octree|changed externally/);
  tree.data.splice(0,tree.data.length,...original);w.dispose();
});

test('static mesh cooking applies the full authored affine parent transform',()=>{
  const model={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const mesh={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[4,2,6],mesh:model};
  const matrix=VibeTransforms.local({x:0,y:0,z:0,scale:1,rotation:[0,35,0],scale3:[2,1,.5]}),w=new World({gravity:0});
  const body=w.addAffine(mesh,at(3,2,-4),{x:2,y:1,z:3},matrix),actual=new C.Vec3();
  body.shapes[0].getVertex(0,actual);
  const expected=VibeTransforms.vector(matrix,[-2,0,-3]);
  actual.toArray().forEach((value,index)=>assert.ok(Math.abs(value-expected[index])<1e-6,`affine mesh vertex ${index} differs`));
  assert.deepEqual(body.position.toArray(),[3,2,-4]);w.dispose();
});

test('detach freezes real dynamics and ray presence; attach resumes saved velocity without a collision-mask substitute',()=>{
  const w=new World({gravity:0}),body=w.add(spec,at(),half);
  body.velocity.set(2,0,0);body.angularVelocity.set(0,.1,0);body.force.set(.5,0,0);
  const before=w.snapshotBody(body);
  w.detach(body);assert.equal(body.world,null);assert.equal(w.raw.bodies.length,1);assert.equal(body.collisionFilterMask,before.collisionFilterMask);assert.notEqual(body.collisionFilterMask,0);assert.equal(ray(w),null);
  tick(w,30);assert.deepEqual(w.snapshotBody(body),before);assert.equal(w.isSupported(body),false);
  w.attach(body);assert.deepEqual(w.snapshotBody(body),before);assert.equal(ray(w),body);
  w.advance(fixedStep);assert.ok(body.position.x>0);assert.ok(body.velocity.x>0);
  w.destroy(body);noReferences(w,body);assert.equal(body.material,null);assert.equal(body.shapes.length,0);assert.throws(()=>w.snapshotBody(body));w.dispose();
});

test('detaching a support removes current contacts, friction, constraints, solver and pools immediately',()=>{
  const w=new World(),stand=w.add({...spec,kind:'static'},at(0,1),half),body=w.add(spec,at(0,3),half);
  body.allowSleep=false;
  tick(w,240);assert.equal(w.isSupported(body),true);
  const contact=w.raw.contacts.find(e=>e.bi===stand||e.bj===stand);assert.ok(contact);
  const friction=new C.FrictionEquation(stand,body,1),constraint=new C.DistanceConstraint(stand,body,1);
  w.raw.addConstraint(constraint);w.raw.solver.equations.push(contact,friction);
  w.raw.narrowphase.contactPointPool.push(contact);w.raw.narrowphase.frictionEquationPool.push(friction);
  w.detach(stand);noReferences(w,stand);assert.equal(w.isSupported(body),false);assert.equal(w.raw.constraints.includes(constraint),false);
  tick(w,240);assert.ok(Math.abs(body.position.y-.5)<.03);assert.equal(w.isSupported(body),true);
  w.discard(stand);w.dispose();
});

test('removing a support wakes nearby sleepers and rollback restores their original sleep state',()=>{
  const w=new World(),stand=w.add({...spec,kind:'static'},at(0,1),half),body=w.add(spec,at(0,3),half);
  tick(w,300);assert.equal(body.sleepState,C.Body.SLEEPING);assert.ok(Math.abs(body.position.y-2)<.03);
  const before=capture(w,[stand,body]);
  let receipt=w.commitChange(w.prepareChange({detach:[stand]}));assert.equal(body.sleepState,C.Body.AWAKE);
  w.rollbackChange(receipt);unchanged(w,before);
  w.detach(stand);tick(w,120);assert.ok(body.position.y<1);
  w.detach(body);body.sleep();w.attach(body);assert.equal(body.sleepState,C.Body.AWAKE);
  w.discard(stand);w.dispose();
});

test('collision matrix reindexing preserves unrelated current and previous contact flags',()=>{
  const w=new World({gravity:0}),bodies=[0,1,2,3].map(i=>w.add(spec,at(i*2),half)),[a,b,c,d]=bodies;
  w.raw.collisionMatrix.reset();w.raw.collisionMatrixPrevious.reset();
  w.raw.collisionMatrix.set(a,c,true);w.raw.collisionMatrixPrevious.set(b,d,true);w.raw.collisionMatrixPrevious.set(c,d,true);
  w.detach(b);
  assert.deepEqual(w.raw.bodies.map(x=>x.index),[0,1,2,3]);
  assert.equal(!!w.raw.collisionMatrix.get(a,c),true);assert.equal(!!w.raw.collisionMatrixPrevious.get(c,d),true);
  assert.equal(!!w.raw.collisionMatrix.get(a,d),false);assert.equal(!!w.raw.collisionMatrixPrevious.get(a,c),false);
  w.advance(fixedStep);assert.equal(!!w.raw.collisionMatrix.get(a,c),false);w.discard(b);w.dispose();
});

test('a committed destroy can roll back exact membership, contacts, motion, shape identity and listeners',()=>{
  const w=new World(),a=w.add(spec,at(0,.5),half);tick(w,30);
  a.addEventListener('collide',()=>{});
  const b=w.prepare(spec,at(2,3),half),before=capture(w,[a,b]);
  const receipt=w.commitChange(w.prepareChange({destroy:[a],attach:[b]}));
  assert.equal(a.shapes.length,0);assert.equal(a.material,null);assert.equal(b.world,w.raw);
  w.rollbackChange(receipt);unchanged(w,before);assert.equal(w.isAttached(a),true);assert.equal(w.isAttached(b),false);
  const final=w.commitChange(w.prepareChange({destroy:[a],attach:[b]}));w.finalizeChange(final);
  assert.throws(()=>w.rollbackChange(final));assert.throws(()=>w.finalizeChange(final));assert.throws(()=>w.attach(a));w.dispose();
});

test('Cannon add/remove failures restore world lists, caches, matrices and all body state before surfacing the error',()=>{
  for(const operation of ['addBody','removeBody']){
    const w=new World(),a=w.add(spec,at(0,.5),half);tick(w,30);
    const b=w.prepare(spec,at(2,3),half),before=capture(w,[a,b]);
    const original=w.raw[operation];
    w.raw[operation]=function(body){original.call(this,body);throw Error('injected '+operation);};
    const plan=w.prepareChange({detach:[a],attach:[b]});
    assert.throws(()=>w.commitChange(plan),new RegExp('injected '+operation));
    w.raw[operation]=original;
    unchanged(w,before);assert.throws(()=>w.commitChange(plan));
    w.discard(b);w.dispose();
  }
});

test('a throwing Cannon listener and reentrant lifecycle call both roll back without exposing half a change',()=>{
  const w=new World({gravity:0}),a=w.add(spec,at(),half),b=w.prepare(spec,at(2),half);
  for(const callback of [()=>{throw Error('listener failure');},()=>w.detach(a)]){
    const before=capture(w,[a,b]);w.raw.addEventListener('addBody',callback);
    assert.throws(()=>w.commitChange(w.prepareChange({attach:[b]})));
    w.raw.removeEventListener('addBody',callback);unchanged(w,before);
  }
  w.discard(b);w.dispose();
});

test('shape cooking failure leaves the old body/world unchanged and releases failed prepared-body budget',()=>{
  const w=new World({gravity:0}),body=w.add(spec,at(),half);w.advance(fixedStep);
  const before=capture(w,[body]),original=C.ConvexPolyhedron;
  C.ConvexPolyhedron=function(){throw Error('cooking failed');};
  try{
    assert.throws(()=>w.reshapeAffine(body,spec,half,VibeTransforms.identity()),/cooking failed/);unchanged(w,before);
    for(let i=0;i<20;i++)assert.throws(()=>w.prepareAffine(spec,at(),half,VibeTransforms.identity()),/cooking failed/);
    unchanged(w,before);
  }finally{C.ConvexPolyhedron=original;}
  const pending=Array.from({length:limits.ownedBodies-1},()=>w.prepare(spec,at(),half));
  assert.throws(()=>w.prepare(spec,at(),half));pending.forEach(b=>w.discard(b));w.dispose();
});

test('plans and receipts reject foreign, forged, stale and reused values and block mutation during pending receipts',()=>{
  const w=new World({gravity:0}),other=new World({gravity:0}),body=w.prepare(spec,at(),half),foreign=other.prepare(spec,at(),half);
  assert.throws(()=>w.prepareChange({attach:[foreign]}));assert.throws(()=>w.prepareChange({attach:[body],destroy:[body]}));
  assert.throws(()=>w.prepareChange({attach:null}));assert.throws(()=>w.prepareChange({typo:[]}));assert.throws(()=>w.commitChange({}));
  const stale=w.prepareChange({attach:[body]});w.advance(fixedStep);assert.throws(()=>w.commitChange(stale));
  const plan=w.prepareChange({attach:[body]});assert.throws(()=>other.commitChange(plan));
  const receipt=w.commitChange(plan);
  for(const mutate of [()=>w.advance(0),()=>w.prepare(spec,at(),half),()=>w.prepareChange({}),()=>w.commitChange(plan),()=>w.detach(body),()=>w.reset(body,at()),()=>w.drive(body,1,0,.01),()=>w.restoreBody(body,w.snapshotBody(body)),()=>w.reshapeAffine(body,spec,half,VibeTransforms.identity()),()=>w.setCollisionEnabled(body,false),()=>w.dispose()])assert.throws(mutate);
  assert.throws(()=>other.rollbackChange(receipt));assert.throws(()=>w.finalizeChange({}));
  w.finalizeChange(receipt);assert.throws(()=>w.commitChange(plan));assert.throws(()=>w.finalizeChange(receipt));
  const ground=w.raw.bodies[0];for(const mutate of [()=>w.destroy(ground),()=>w.detach(ground),()=>w.reset(ground,at()),()=>w.reshapeAffine(ground,spec,half,VibeTransforms.identity())])assert.throws(mutate);
  other.discard(foreign);other.dispose();w.dispose();assert.throws(()=>w.prepare(spec,at(),half));w.dispose();
});

test('live256 and staged512 budgets permit an atomic full replacement and release deleted resources',()=>{
  const w=new World({gravity:0}),first=Array.from({length:256},(_,i)=>w.prepare(spec,at(i*2),half));
  let receipt=w.commitChange(w.prepareChange({attach:first}));w.finalizeChange(receipt);
  assert.equal(w.raw.bodies.length,257);
  const second=Array.from({length:256},(_,i)=>w.prepare(spec,at(i*2),half));
  assert.throws(()=>w.prepare(spec,at(),half));assert.throws(()=>w.prepareChange({attach:[second[0]]}));
  receipt=w.commitChange(w.prepareChange({destroy:first,attach:second}));w.finalizeChange(receipt);
  assert.equal(w.raw.bodies.length,257);assert.ok(first.every(b=>b.world===null&&b.shapes.length===0));
  assert.deepEqual(w.raw.broadphase.axisList.map(b=>b.id).sort((a,b)=>a-b),w.raw.bodies.map(b=>b.id).sort((a,b)=>a-b));
  w.dispose();assert.equal(w.raw.bodies.length,0);assert.equal(w.raw.broadphase.axisList.length,0);
});

test('before-step callbacks cannot step across an unfinished receipt or recursively advance the world',()=>{
  const w=new World({gravity:0}),body=w.prepare(spec,at(),half),step=w.raw.stepnumber;
  let receipt;
  assert.throws(()=>w.advance(fixedStep,()=>{receipt=w.commitChange(w.prepareChange({attach:[body]}));}));
  assert.equal(w.raw.stepnumber,step);w.rollbackChange(receipt);assert.equal(body.world,null);
  w.advance(fixedStep,()=>{assert.throws(()=>w.advance(fixedStep));return false;});
  assert.equal(w.raw.stepnumber,step);
  w.advance(fixedStep,undefined,()=>assert.throws(()=>w.advance(fixedStep)));
  assert.equal(w.raw.stepnumber,step+1);
  assert.throws(()=>w.advance(fixedStep,()=>{throw Error('before failed');}),/before failed/);
  w.advance(fixedStep);assert.equal(w.raw.stepnumber,step+2);
  assert.throws(()=>w.advance(fixedStep,undefined,()=>{throw Error('after failed');}),/after failed/);
  w.advance(fixedStep);assert.equal(w.raw.stepnumber,step+4);
  w.discard(body);w.dispose();
});

test('the authored world determinant boundary remains valid for staged affine physics',()=>{
  const w=new World({gravity:0});
  const objects=[{id:'tiny',x:0,y:0,z:0,scale:1e-4}];
  const matrix=VibeTransforms.world(objects).get('tiny');
  assert.equal(matrix[0]*matrix[5]*matrix[10],1e-12);
  const body=w.prepareAffine(spec,at(),half,matrix);assert.equal(body.world,null);
  const tooSmall=matrix.slice();tooSmall[0]/=2;assert.throws(()=>w.prepareAffine(spec,at(),half,tooSmall));
  const overflow=VibeTransforms.identity();overflow[0]=1e308;assert.throws(()=>w.prepareAffine(spec,at(),half,overflow));
  const sparse=VibeTransforms.identity();delete sparse[12];assert.throws(()=>w.prepareAffine(spec,at(),half,sparse));
  assert.throws(()=>w.prepare(spec,at(),{x:1e308,y:1,z:1}));
  w.discard(body);w.dispose();
});

test('disposing in a safe callback prevents any subsequent physics step',()=>{
  const before=new World({gravity:0});
  assert.throws(()=>before.advance(fixedStep,()=>before.dispose()));assert.equal(before.raw.stepnumber,0);
  const after=new World({gravity:0});let callbacks=0;
  assert.doesNotThrow(()=>after.advance(fixedStep*2,()=>{callbacks++;},()=>after.dispose()));
  assert.equal(after.raw.stepnumber,1);assert.equal(callbacks,1);
});

test('repeated contact spawn/delete cycles leave no ghost collision bodies, equations, query hits or owned-budget growth',()=>{
  const w=new World({gravity:0});
  for(let i=0;i<300;i++){
    const a=w.prepare(spec,at(-.3),half),b=w.prepare(spec,at(.3),half);
    let receipt=w.commitChange(w.prepareChange({attach:[a,b]}));w.finalizeChange(receipt);
    w.advance(fixedStep);assert.ok(w.raw.contacts.length>0);assert.ok(ray(w));
    receipt=w.commitChange(w.prepareChange({destroy:[a,b]}));w.finalizeChange(receipt);
    noReferences(w,a);noReferences(w,b);assert.equal(ray(w),null);
    assert.equal(w.raw.bodies.length,1);assert.equal(w.raw.contacts.length,0);assert.equal(w.raw.frictionEquations.length,0);assert.equal(w.raw.solver.equations.length,0);
    assert.equal(w.raw.narrowphase.contactPointPool.length,0);assert.equal(w.raw.narrowphase.frictionEquationPool.length,0);
    assert.equal(w.raw.collisionMatrix.matrix.length,0);assert.equal(w.raw.collisionMatrixPrevious.matrix.length,0);
  }
  const prepared=Array.from({length:512},()=>w.prepare(spec,at(),half));assert.throws(()=>w.prepare(spec,at(),half));
  prepared.forEach(b=>w.discard(b));w.dispose();
});

test('kinematic snapshots own their arrays and restore atomically with strict finite state validation',()=>{
  const w=new World({gravity:0}),a=w.add(spec,at(),half),b=w.prepare(spec,at(2),half);
  a.velocity.set(1,2,3);a.angularVelocity.set(.1,.2,.3);a.quaternion.setFromAxisAngle(new C.Vec3(0,1,0),.3);
  const saved=w.snapshotBody(a),copy=w.snapshotBody(a);copy.position[0]=999;assert.equal(a.position.x,0);
  w.restoreBody(b,saved);assert.deepEqual(w.snapshotBody(b),saved);
  const before=capture(w,[a,b]);
  for(const change of [x=>delete x.force,x=>x.extra=1,x=>x.position=null,x=>x.velocity=[1,2,NaN],x=>delete x.velocity[1],x=>delete x.quaternion[3],x=>x.quaternion=[0,0,0,0],x=>x.collisionFilterMask=.5,x=>x.collisionResponse=null,x=>x.sleepState=3]){
    const bad=structuredClone(saved);change(bad);assert.throws(()=>w.restoreBody(b,bad));unchanged(w,before);
  }
  w.attach(b);assert.deepEqual(w.snapshotBody(b),saved);w.dispose();
});
