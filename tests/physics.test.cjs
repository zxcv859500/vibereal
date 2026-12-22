const test = require('node:test');
const assert = require('node:assert/strict');
global.window = {CANNON:require('../web/vendor/cannon.min.js')};
require('../web/scene/transforms.js');
require('../web/runtime/checkpoint_codec.js');
require('../web/physics.js');
const {World} = window.VibePhysics;
const half = {x:.5,y:.5,z:.5};
const dynamic = {kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
const at = (x,y,z=0) => ({x,y,z});
function simulate(world, frames=120, dt=1/60, before) {
  for(let i=0;i<frames;i++) world.advance(dt,before);
}
function narrowConvexWedge(C) {
  return new C.ConvexPolyhedron(
    [new C.Vec3(-.2,-.1,-.2),new C.Vec3(.2,-.1,-.2),new C.Vec3(.2,-.1,.2),new C.Vec3(-.2,-.1,.2),new C.Vec3(-.2,.3,-.2),new C.Vec3(.2,.19,-.2),new C.Vec3(.2,.19,.2),new C.Vec3(-.2,.3,.2)],
    [[0,1,2],[0,2,3],[4,6,5],[4,7,6],[0,4,5,1],[1,5,6,2],[2,6,7,3],[3,7,4,0]]
  );
}

test('hinge joints hold anchors, enforce angular limits and follow body lifecycle transactions',()=>{
  const world=new World({gravity:0}),fixed={...dynamic,kind:'static',mass:0};
  const frame=world.add(fixed,at(0,2),{x:.5,y:.5,z:.5}),door=world.add(dynamic,at(1,2),{x:.5,y:.5,z:.5});
  world.replaceHinges([{id:'door',bodyA:door,bodyB:frame,pivotA:[-.5,0,0],pivotB:[.5,0,0],axisA:[0,1,0],axisB:[0,1,0],
    lowerLimit:-20,upperLimit:20,maxForce:1000,collideConnected:false,referenceRelative:[0,0,0,1]}]);
  assert.equal(world.raw.constraints.length,1,'the active bodies install one owned hinge constraint');
  assert.equal(world.raw.constraints[0].collideConnected,false,'connected bodies do not collide by default');
  door.angularVelocity.y=3;
  let maximum=0,minimum=0;
  for(let index=0;index<240;index++){
    world.advance(window.VibePhysics.fixedStep);
    const relative=frame.quaternion.conjugate(new window.CANNON.Quaternion()).mult(door.quaternion);
    let angle=2*Math.atan2(relative.y,relative.w);if(angle>Math.PI)angle-=Math.PI*2;if(angle< -Math.PI)angle+=Math.PI*2;
    maximum=Math.max(maximum,angle);minimum=Math.min(minimum,angle);
  }
  assert.ok(maximum<=21*Math.PI/180&&minimum>=-21*Math.PI/180,'motor limit feedback keeps angular travel within one degree of the authored bounds');
  const worldPoint=(body,p)=>{const value=new window.CANNON.Vec3(...p);body.quaternion.vmult(value,value);body.position.vadd(value,value);return value;};
  assert.ok(worldPoint(door,[-.5,0,0]).distanceTo(worldPoint(frame,[.5,0,0]))<.01,'the authored anchor points remain joined');
  assert.doesNotThrow(()=>world.captureCheckpoint({bodies:[{body:door,ref:{session:'source',levelId:'room',actorId:'door',generation:0}},
    {body:frame,ref:{session:'source',levelId:'room',actorId:'frame',generation:0}}]}),'checkpoint capture accepts only the tracked hinge constraint');

  const pending=world.commitChange(world.prepareChange({detach:[door]}));
  assert.equal(world.raw.constraints.length,0,'detaching one endpoint removes the active constraint');
  world.rollbackChange(pending);
  assert.equal(world.raw.constraints.length,1,'rollback restores the hinge and its body membership');
  const detach=world.commitChange(world.prepareChange({detach:[door]}));world.finalizeChange(detach);
  assert.equal(world.raw.constraints.length,0);
  world.attach(door);
  assert.equal(world.raw.constraints.length,1,'reattaching a retained endpoint restores its hinge');
  world.destroy(door);
  assert.equal(world.raw.constraints.length,0,'destroying an endpoint releases the joint');
  world.dispose();
});

test('controller stair probing commits only vertical rise before fixed-step horizontal movement',()=>{
  const world=new World();
  world.add({...dynamic,kind:'static'},at(.75,.15),{x:.25,y:.15,z:2});
  const body=world.add({...dynamic,mass:7,friction:0},at(0,.6),{x:.25,y:.6,z:.25},true);
  body.velocity.set(4,0,0);
  simulate(world,9,window.VibePhysics.fixedStep);
  world.drive(body,4,0,window.VibePhysics.fixedStep);
  const before=body.position.clone(),velocity=body.velocity.x;
  assert.equal(world.tryStepUp(body,[4*window.VibePhysics.fixedStep,0],[1,0]),true);
  assert.ok(Math.abs(body.position.x-before.x)<1e-9,'the probe does not consume horizontal movement');
  assert.ok(body.position.y>before.y,'the probe commits the vertical rise');
  world.advance(window.VibePhysics.fixedStep);
  const actual=body.position.x-before.x,expected=velocity*window.VibePhysics.fixedStep;
  assert.ok(Math.abs(actual-expected)<1e-6,'horizontal displacement is integrated once: '+actual+' vs '+expected);
  world.dispose();
});

test('controller step-down follows safe support and rejects unsupported landings',()=>{
  const make=(drop,kind='static')=>{
    const world=new World({gravity:0});
    const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const top=.9-drop;
    const support=world.add({...dynamic,kind},at(0,top-.1),{x:1,y:.1,z:1});
    return {world,body,support};
  };
  const small=make(.3);
  assert.equal(small.world.tryStepDown(small.body),true,'a 0.30 m drop can be followed');
  assert.ok(Math.abs(small.body.position.y-(.6+.6))<1e-9,'the controller foot lands on the lower support');
  small.world.dispose();

  const offsetWorld=new World({gravity:0});
  const offsetBody=offsetWorld.add({...dynamic,mass:7,parts:[{shape:'box',size:[.2,.2,.2],offset:[0,1.1,0]}]},at(0,1.5),{x:.25,y:.6,z:.25},true);
  offsetWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  assert.equal(offsetWorld.tryStepDown(offsetBody),true,'an upward-offset part does not change the controller foot offset');
  assert.ok(Math.abs(offsetBody.position.y-1.2)<1e-9,'the compound controller lands with its base shape on the support');
  offsetWorld.dispose();

  const large=make(.31),largeOriginal=large.body.position.y;
  assert.equal(large.world.tryStepDown(large.body),false,'a drop above the authored stair height remains a fall');
  assert.equal(large.body.position.y,largeOriginal,'a rejected drop preserves the body transform');
  large.world.dispose();

  const moving=make(.3,'kinematic'),movingOriginal=moving.body.position.y;
  moving.support.velocity.x=3.01;
  assert.equal(moving.world.tryStepDown(moving.body),false,'automatic stair snap rejects a support moving beyond the per-step travel bound');
  assert.equal(moving.body.position.y,movingOriginal,'a moving-support rejection preserves the body transform');
  moving.world.dispose();

  const dynamicSupport=make(.3,'dynamic'),dynamicOriginal=dynamicSupport.body.position.y;
  assert.equal(dynamicSupport.world.tryStepDown(dynamicSupport.body),false,'automatic stair snap does not teleport onto a dynamic support');
  assert.equal(dynamicSupport.body.position.y,dynamicOriginal,'a dynamic-support rejection preserves the body transform');
  dynamicSupport.world.dispose();

  const steepWorld=new World({gravity:0});
  const steepBody=steepWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const ramp=steepWorld.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  ramp.quaternion.setFromAxisAngle(new window.CANNON.Vec3(0,0,1),61*Math.PI/180);ramp.aabbNeedsUpdate=true;
  assert.equal(steepWorld.tryStepDown(steepBody),false,'a surface steeper than 60 degrees is not a landing');
  assert.equal(steepBody.position.y,1.5,'a steep-surface rejection preserves the body transform');
  steepWorld.dispose();

  const slopeWorld=new World({gravity:0});
  const slopeBody=slopeWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const slope=slopeWorld.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  slope.quaternion.setFromAxisAngle(new window.CANNON.Vec3(0,0,1),Math.PI/4);slope.aabbNeedsUpdate=true;
  assert.ok(slopeWorld.raycast(slopeBody,[0,-1,0],.92).normal[1]<.8,'the regression probes a 45-degree surface');
  assert.equal(slopeWorld.tryStepDown(slopeBody),false,'a sloped support cannot bury the far side of the horizontal controller');
  assert.equal(slopeBody.position.y,1.5,'a sloped-support rejection preserves the body transform');
  slopeWorld.dispose();

  const shallowWorld=new World({gravity:0});
  const shallowBody=shallowWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const shallow=shallowWorld.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  shallow.quaternion.setFromAxisAngle(new window.CANNON.Vec3(0,0,1),.1*Math.PI/180);shallow.aabbNeedsUpdate=true;
  const shallowNormal=shallowWorld.raycast(shallowBody,[0,-1,0],.92).normal;
  const shallowRise=(Math.abs(shallowNormal[0])*.5+Math.abs(shallowNormal[2])*.5)/shallowNormal[1];
  assert.ok(shallowRise<=.001,'the accepted ramp varies by at most one millimeter across the controller width');
  assert.equal(shallowWorld.tryStepDown(shallowBody),true,'a surface within the one-millimeter support tolerance remains walkable');
  assert.ok(shallowBody.position.y<1.5,'the controller snaps down onto the shallow static landing');
  shallowWorld.dispose();

  const curvedWorld=new World({gravity:0});
  const curvedBody=curvedWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  curvedWorld.add({...dynamic,kind:'static',shape:'sphere'},at(0,.25),{x:.5,y:.5,z:.5});
  assert.equal(curvedWorld.tryStepDown(curvedBody),false,'a curved support whose footprint changes height by more than one millimeter cannot be ignored');
  assert.equal(curvedBody.position.y,1.5,'a curved-support rejection preserves the controller transform');
  curvedWorld.dispose();

  const offApexWorld=new World({gravity:0});
  const offApexBody=offApexWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const offApexSphere=offApexWorld.add({...dynamic,kind:'static',shape:'sphere'},at(-.06,.7),{x:.1,y:.1,z:.1});
  const offApexHit=offApexWorld.raycast(offApexBody,[0,-1,0],.93);
  assert.ok(offApexHit&&offApexHit.body===offApexSphere&&Math.abs(offApexHit.point[1]-.78)<1e-6,'the center ray hits a small off-apex sphere below its top');
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25]){
    const sample=offApexWorld.raycast(offApexBody,[0,-1,0],.93,new window.CANNON.Vec3(x,1.5,z));
    if(x!==0||z!==0)assert.ok(!sample||sample.body!==offApexSphere,'off-center rays do not cover the small sphere apex');
  }
  offApexBody.computeAABB();
  const offApexOriginal=offApexBody.position.y,footOffset=offApexBody.position.y-offApexBody.aabb.lowerBound.y;
  offApexBody.position.y=offApexHit.point[1]+footOffset;offApexBody.aabbNeedsUpdate=true;
  assert.equal(offApexWorld.overlaps(offApexBody,offApexSphere),true,'the unsafe center-only snap would penetrate the sphere by 2 cm');
  offApexBody.position.y=offApexOriginal;offApexBody.aabbNeedsUpdate=true;
  assert.equal(offApexWorld.tryStepDown(offApexBody),false,'a curved support is rejected when the 3x3 probes do not all hit that same shape');
  assert.equal(offApexBody.position.y,offApexOriginal,'an under-sampled curved-support rejection preserves the controller transform');
  offApexWorld.dispose();

  const meshBumpWorld=new World({gravity:0});
  const meshBumpBody=meshBumpWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  meshBumpWorld.add({kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,.5,2],mesh:{vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1,.1,.1,.1,.2,.1,.1,.15,.1,.2],indices:[0,2,1,0,3,2,4,6,5]}},at(0,.9),{x:1,y:.25,z:1});
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25]){
    const sample=meshBumpWorld.raycast(meshBumpBody,[0,-1,0],.92,new window.CANNON.Vec3(x,1.5,z));
    assert.ok(sample,'the small raised triangle sits between all nine sample rays');
    assert.ok(Math.abs(sample.point[1]-.65)<1e-6,'every sample sees only the flat plane');
  }
  const meshBumpOriginal=meshBumpBody.position.y;
  assert.equal(meshBumpWorld.tryStepDown(meshBumpBody),false,'unsupported arbitrary mesh support is conservatively rejected despite a missed localized triangle');
  assert.equal(meshBumpBody.position.y,meshBumpOriginal,'a localized-mesh rejection restores the controller transform');
  meshBumpWorld.dispose();

  const externalBoxWorld=new World({gravity:0});
  const externalBoxBody=externalBoxWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const externalBox=new window.CANNON.Body({mass:0});
  externalBox.addShape(new window.CANNON.Box(new window.CANNON.Vec3(.5,.1,.5)));
  externalBox.position.set(0,.5,0);
  externalBoxWorld.raw.addBody(externalBox);
  const externalBoxOriginal=externalBoxBody.position.y;
  assert.equal(externalBoxWorld.tryStepDown(externalBoxBody),false,'an unowned external primitive is not treated as a project collider');
  assert.equal(externalBoxBody.position.y,externalBoxOriginal,'an unowned external primitive rejection restores the controller transform');
  externalBoxWorld.dispose();

  const externalPolyWorld=new World({gravity:0});
  const externalPolyBody=externalPolyWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const externalPoly=new window.CANNON.Body({mass:0});
  externalPoly.addShape(new window.CANNON.ConvexPolyhedron(
    [new window.CANNON.Vec3(-.5,-.1,-.5),new window.CANNON.Vec3(.5,-.1,-.5),new window.CANNON.Vec3(.5,-.1,.5),new window.CANNON.Vec3(-.5,-.1,.5),new window.CANNON.Vec3(-.5,.1,-.5),new window.CANNON.Vec3(.5,.1,-.5),new window.CANNON.Vec3(.5,.1,.5),new window.CANNON.Vec3(-.5,.1,.5)],
    [[0,2,1],[0,3,2],[4,5,6],[4,6,7],[0,1,5,4],[1,2,6,5],[2,3,7,6],[3,0,4,7]]
  ));
  externalPoly.position.set(0,.5,0);
  externalPolyWorld.raw.addBody(externalPoly);
  const externalPolyOriginal=externalPolyBody.position.y;
  assert.equal(externalPolyWorld.tryStepDown(externalPolyBody),false,'an unowned arbitrary convex-poly support is not mistaken for the engine ground');
  assert.equal(externalPolyBody.position.y,externalPolyOriginal,'an unsupported external convex-poly rejection restores the controller transform');
  externalPolyWorld.dispose();

  for(const lifecycle of ['destroyed','detached']){
    const staleWorld=new World({gravity:0});
    const staleController=staleWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const staleSupport=staleWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
    if(lifecycle==='destroyed'){
      staleWorld.destroy(staleSupport);
      staleSupport.addShape(new window.CANNON.Box(new window.CANNON.Vec3(1,.1,1)));
    }else staleWorld.detach(staleSupport);
    staleWorld.raw.addBody(staleSupport);
    const staleOriginal=staleController.position.y;
    assert.doesNotThrow(()=>assert.equal(staleWorld.tryStepDown(staleController),false),`a ${lifecycle} collider reattached outside the ownership lifecycle is rejected safely`);
    assert.equal(staleController.position.y,staleOriginal,`a stale ${lifecycle} support does not move the controller`);
    staleWorld.raw.removeBody(staleSupport);
    staleWorld.dispose();
  }

  const staleObstacleWorld=new World({gravity:0});
  const staleObstacleController=staleObstacleWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  staleObstacleWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  const staleObstacle=staleObstacleWorld.add({...dynamic,kind:'static'},at(.35,1.3),{x:.4,y:.4,z:.4});
  staleObstacleWorld.detach(staleObstacle);
  staleObstacleWorld.raw.addBody(staleObstacle);
  const staleObstacleOriginal=staleObstacleController.position.y;
  assert.doesNotThrow(()=>assert.equal(staleObstacleWorld.tryStepDown(staleObstacleController),false),'a detached raw obstacle is rejected before overlap checks');
  assert.equal(staleObstacleController.position.y,staleObstacleOriginal,'a detached raw obstacle does not move the controller');
  staleObstacleWorld.raw.removeBody(staleObstacle);
  staleObstacleWorld.dispose();

  const blocked=make(.3),blockedOriginal=blocked.body.position.y;
  blocked.world.add({...dynamic,kind:'static'},at(0,1.3),{x:.2,y:.5,z:.2});
  assert.equal(blocked.world.tryStepDown(blocked.body),false,'a side obstacle prevents the vertical snap');
  assert.equal(blocked.body.position.y,blockedOriginal,'a blocked snap preserves the body transform');
  blocked.world.dispose();

  const compoundWorld=new World({gravity:0});
  const compoundBody=compoundWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const compoundSupport=compoundWorld.add({...dynamic,kind:'static',parts:[{shape:'box',size:[.2,.2,.2],offset:[.3,.25,0]}]},at(0,.5),{x:.5,y:.1,z:.5});
  const compoundOriginal=compoundBody.position.y;
  assert.equal(compoundWorld.overlaps(compoundBody,compoundSupport),false,'the controller does not overlap the compound support before snapping');
  assert.equal(compoundWorld.tryStepDown(compoundBody),false,'a protruding part on the support body blocks the landing');
  assert.equal(compoundBody.position.y,compoundOriginal,'a compound-support rejection restores the controller transform');
  assert.equal(compoundWorld.overlaps(compoundBody,compoundSupport),false,'the controller remains clear of every part on the support body');
  compoundWorld.dispose();

  const exceptional=make(.3),side=exceptional.world.add({...dynamic,kind:'static'},at(0,1.3),{x:.2,y:.5,z:.2});
  const exceptionalOriginal=exceptional.body.position.y,exceptionalDirty=exceptional.body.aabbNeedsUpdate,sideGroup=side.collisionFilterGroup;
  side.collisionFilterGroup=3;
  assert.throws(()=>exceptional.world.tryStepDown(exceptional.body),/충돌 필터/,'an invalid external filter fails the overlap probe');
  assert.equal(exceptional.body.position.y,exceptionalOriginal,'an exceptional overlap probe restores the controller position');
  assert.equal(exceptional.body.aabbNeedsUpdate,exceptionalDirty,'an exceptional overlap probe restores the AABB dirty state');
  side.collisionFilterGroup=sideGroup;
  exceptional.world.dispose();
});

test('controller step-down follows a shallow authored box ramp without embedding the foot',()=>{
  const C=window.CANNON,world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const degrees=5,angle=degrees*Math.PI/180;
  const ramp=world.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  ramp.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),angle);ramp.aabbNeedsUpdate=true;
  const footOffset=body.position.y-body.aabb.lowerBound.y;
  const center=world.raycast(body,[0,-1,0],.93);
  assert.ok(center&&center.body===ramp&&center.normal[1]>.99,'the center ray sees a walkable shallow box ramp');
  const heights=[];
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25]){
    const sample=world.raycast(body,[0,-1,0],.93,new C.Vec3(x,body.position.y,z));
    assert.ok(sample&&sample.body===ramp&&sample.shapeIndex===center.shapeIndex,'the full controller footprint stays on the same authored ramp face');
    assert.ok(Math.hypot(sample.normal[0]-center.normal[0],sample.normal[1]-center.normal[1],sample.normal[2]-center.normal[2])<1e-6,'the landing samples describe one planar face');
    heights.push(sample.point[1]);
  }
  const highest=Math.max(...heights),spread=highest-Math.min(...heights);
  assert.ok(spread>.04&&spread<.05,'the ramp varies across the footprint but remains inside the shallow-ramp limit: '+spread);
  assert.equal(world.tryStepDown(body),true,'a safe shallow ramp can be followed immediately after horizontal movement');
  assert.ok(Math.abs(body.position.y-(highest+footOffset))<1e-6,'the controller lands at the highest footprint point instead of embedding its far edge');
  assert.equal(world.overlaps(body,ramp),false,'the vertical correction leaves the complete controller clear of the ramp');
  world.dispose();

  const steepWorld=new World({gravity:0});
  const steepBody=steepWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const steep=steepWorld.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  steep.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),16*Math.PI/180);steep.aabbNeedsUpdate=true;
  const original=steepBody.position.y;
  assert.equal(steepWorld.tryStepDown(steepBody),false,'a 16-degree ramp above the 15-degree limit remains a fall');
  assert.equal(steepBody.position.y,original,'a rejected over-limit ramp preserves the controller transform');
  steepWorld.dispose();

  const fifteenWorld=new World({gravity:0}),fifteenBody=fifteenWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const fifteenRamp=fifteenWorld.add({...dynamic,kind:'static'},at(0,.65),{x:3,y:.1,z:3});
  fifteenRamp.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),15*Math.PI/180);fifteenRamp.aabbNeedsUpdate=true;
  const fifteenFoot=fifteenBody.position.y-fifteenBody.aabb.lowerBound.y,fifteenHeights=[];
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])fifteenHeights.push(fifteenWorld.raycast(fifteenBody,[0,-1,0],.93,new C.Vec3(x,1.5,z)).point[1]);
  const fifteenSpread=Math.max(...fifteenHeights)-Math.min(...fifteenHeights);
  assert.ok(fifteenSpread>.13&&fifteenSpread<.14,'the 15-degree box ramp spans about 13.4 cm over the controller footprint: '+fifteenSpread);
  assert.equal(fifteenWorld.tryStepDown(fifteenBody),true,'a walkable 15-degree box ramp is a safe step-down target');
  assert.ok(Math.abs(fifteenBody.position.y-(Math.max(...fifteenHeights)+fifteenFoot))<1e-6,'the controller is placed above the ramp high edge');
  assert.ok(fifteenBody.position.y>Math.max(...fifteenHeights),'the controller clears the ramp by aligning its feet above the highest footprint point');
  fifteenWorld.dispose();
});

test('controller steps down to a static mesh only when one walkable plane covers its full footprint',()=>{
  const flat={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const make=(mesh,size=[2,.2,2],supportY=.65)=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const support=world.add({kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size,mesh},at(0,supportY),{x:size[0]/2,y:size[1]/2,z:size[2]/2});
    return {world,body,support};
  };

  const flatDeck=make(flat),flatFoot=flatDeck.body.position.y-flatDeck.body.aabb.lowerBound.y;
  assert.equal(flatDeck.world.tryStepDown(flatDeck.body),true,'two coplanar triangles form a complete mesh landing across their seam');
  assert.ok(Math.abs(flatDeck.body.position.y-(.65+flatFoot+1e-4))<1e-6,'the mesh landing keeps a small clearance above the plane');
  flatDeck.world.dispose();

  const ramp={vertices:[-1,-1,-1,1,1,-1,1,1,1,-1,-1,1],indices:[0,2,1,0,3,2]},shallow=make(ramp,[2,.175,2]);
  const rampFoot=shallow.body.position.y-shallow.body.aabb.lowerBound.y,initial=shallow.body.position.y;
  assert.equal(shallow.world.tryStepDown(shallow.body),true,'a shallow planar mesh ramp spans the footprint across its triangle seam');
  assert.ok(shallow.body.position.y<initial-.1,'the player descends to the highest point under the complete footprint');
  assert.ok(rampFoot>.5,'the test controller has a positive foot offset');
  shallow.world.dispose();

  const affineWorld=new World({gravity:0}),affineBody=affineWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const affineMatrix=window.VibeTransforms.local({x:0,y:0,z:0,scale:1,rotation:[0,30,0],scale3:[1,1,1]});
  affineWorld.addAffine({kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[4,.2,4],mesh:flat},at(0,.65),{x:2,y:.1,z:2},affineMatrix);
  assert.equal(affineWorld.tryStepDown(affineBody),true,'world-space coverage handles an affine-yaw-rotated mesh deck');
  affineWorld.dispose();

  const axes=[-1,-.25,.05,.15,.25,1],vertices=[],indices=[];
  for(const z of axes)for(const x of axes)vertices.push(x,0,z);
  const vertex=(x,z)=>z*axes.length+x;
  for(let z=0;z<axes.length-1;z++)for(let x=0;x<axes.length-1;x++){
    if(x===2&&z===2)continue;
    const a=vertex(x,z),b=vertex(x+1,z),c=vertex(x+1,z+1),d=vertex(x,z+1);indices.push(a,c,b,a,d,c);
  }
  const gap=make({vertices,indices}),original=gap.body.position.clone(),dirty=gap.body.aabbNeedsUpdate;
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])assert.ok(gap.world.raycast(gap.body,[0,-1,0],.93,new window.CANNON.Vec3(x,1.5,z)),'the small mesh hole is between the nine existing probes');
  assert.equal(gap.world.tryStepDown(gap.body),false,'a mesh hole between all nine rays cannot be accepted as full support');
  assert.deepEqual(gap.body.position.toArray(),original.toArray(),'a coverage rejection restores the controller transform');
  assert.equal(gap.body.aabbNeedsUpdate,dirty,'a coverage rejection restores the AABB dirty state');
  gap.world.dispose();

  const partial=make(flat,[.4,.2,2]),partialOriginal=partial.body.position.clone();
  assert.equal(partial.world.tryStepDown(partial.body),false,'a mesh edge that covers only part of the foot is rejected');
  assert.deepEqual(partial.body.position.toArray(),partialOriginal.toArray(),'partial coverage leaves the controller unchanged');
  partial.world.dispose();

  const splitPlane={vertices:[-1,0,-1,0,0,-1,0,0,1,-1,0,1,0,1,-1,1,1,-1,1,1,1,0,1,1],indices:[0,2,1,0,3,2,4,6,5,4,7,6]},noncoplanar=make(splitPlane,[2,.02,2]),splitOriginal=noncoplanar.body.position.clone();
  assert.equal(noncoplanar.world.tryStepDown(noncoplanar.body),false,'neighboring mesh facets at different heights do not combine into one landing plane');
  assert.deepEqual(noncoplanar.body.position.toArray(),splitOriginal.toArray(),'a noncoplanar mesh rejection restores the controller');
  noncoplanar.world.dispose();

  const steep=make(ramp,[2,.7,2]),steepOriginal=steep.body.position.clone();
  assert.equal(steep.world.tryStepDown(steep.body),false,'a mesh ramp whose footprint variation exceeds fifteen centimeters remains unsupported');
  assert.deepEqual(steep.body.position.toArray(),steepOriginal.toArray(),'a steep mesh ramp rejection is transactional');
  steep.world.dispose();

  const fifteenDegreeRamp=make(ramp,[2,2*Math.tan(15*Math.PI/180),2]),fifteenFoot=fifteenDegreeRamp.body.position.y-fifteenDegreeRamp.body.aabb.lowerBound.y;
  const fifteenHeights=[];
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])fifteenHeights.push(fifteenDegreeRamp.world.raycast(fifteenDegreeRamp.body,[0,-1,0],.93,new window.CANNON.Vec3(x,1.5,z)).point[1]);
  const fifteenSpread=Math.max(...fifteenHeights)-Math.min(...fifteenHeights);
  assert.ok(fifteenSpread>.13&&fifteenSpread<.14,'a 15-degree ramp changes height by about 13.4 cm across this controller footprint: '+fifteenSpread);
  assert.equal(fifteenDegreeRamp.world.tryStepDown(fifteenDegreeRamp.body),true,'a complete 15-degree static mesh ramp remains within the full-footprint safety bound');
  assert.ok(Math.abs(fifteenDegreeRamp.body.position.y-(Math.max(...fifteenHeights)+fifteenFoot+1e-4))<1e-6,'the mesh landing clears the highest point under the full footprint');
  assert.ok(fifteenDegreeRamp.body.position.y>Math.max(...fifteenHeights),'the controller clears the sloped plane at its highest footprint point');
  fifteenDegreeRamp.world.dispose();

  const beyondBound=make(ramp,[2,2*Math.tan(16*Math.PI/180),2]),beyondOriginal=beyondBound.body.position.clone();
  assert.equal(beyondBound.world.tryStepDown(beyondBound.body),false,'a 16-degree static mesh ramp above the 15-degree limit remains unsupported');
  assert.deepEqual(beyondBound.body.position.toArray(),beyondOriginal.toArray(),'an over-limit mesh ramp rejection is transactional');
  beyondBound.world.dispose();

  const obstruction={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1,.2,0,-.5,.2,1,-.5,.2,1,.5,.2,0,.5],indices:[0,2,1,0,3,2,4,5,6,4,6,7]},blocked=make(obstruction,[2,1,2],1.15),blockedOriginal=blocked.body.position.clone();
  assert.equal(blocked.world.tryStepDown(blocked.body),false,'a wall in the same mesh remains part of the landing clearance check');
  assert.deepEqual(blocked.body.position.toArray(),blockedOriginal.toArray(),'an obstructed mesh landing is transactional');
  blocked.world.dispose();

  const duplicated={vertices:[-1,0,-1,1,0,-1,-1,0,1],indices:Array.from({length:513},()=>[0,1,2]).flat()},bounded=make(duplicated),boundedOriginal=bounded.body.position.clone(),started=performance.now();
  assert.equal(bounded.world.tryStepDown(bounded.body),false,'more than 512 footprint-intersecting faces are conservatively rejected');
  assert.ok(performance.now()-started<2000,'mesh coverage work stays bounded for repeated overlapping faces');
  assert.deepEqual(bounded.body.position.toArray(),boundedOriginal.toArray(),'a mesh budget rejection preserves controller state');
  bounded.world.dispose();

  const mutated=make(flat),mutatedOriginal=mutated.body.position.clone();
  mutated.support.shapes[0].vertices[0]+=.01;
  assert.equal(mutated.world.tryStepDown(mutated.body),false,'mutated mesh geometry fails its captured source authority check');
  assert.deepEqual(mutated.body.position.toArray(),mutatedOriginal.toArray(),'mutated mesh rejection preserves controller state');
  mutated.world.dispose();
});

test('controller step-down follows one coplanar ramp spanning compound box parts',()=>{
  const C=window.CANNON,make=(partOffset=[3,0,0],extraParts=[])=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(1.5,1.7),{x:.25,y:.6,z:.25},true);
    const support=world.add({...dynamic,kind:'static',parts:[{shape:'box',size:[3,.2,4],offset:partOffset},...extraParts]},at(0,.65),{x:1.5,y:.1,z:2});
    support.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),5*Math.PI/180);support.aabbNeedsUpdate=true;
    return {world,body,support};
  };
  const safe=make(),{world,body,support}=safe;
  const original=body.position.y,footOffset=body.position.y-body.aabb.lowerBound.y,heights=[],indices=new Set();
  for(const x of [1.25,1.5,1.75])for(const z of [-.25,0,.25]){
    const sample=world.raycast(body,[0,-1,0],.93,new C.Vec3(x,body.position.y,z));
    assert.ok(sample&&sample.body===support,'all nine footprint rays find the same registered compound body');
    indices.add(sample.shapeIndex);heights.push(sample.point[1]);
  }
  assert.equal(indices.size,2,'the full footprint spans the two separate Box shapes');
  const highest=Math.max(...heights),spread=highest-Math.min(...heights);
  assert.ok(spread>.04&&spread<.05,'the combined plane stays inside the 5 cm footprint limit');
  assert.equal(world.tryStepDown(body),true,'coplanar registered Box parts form one safe shallow ramp');
  assert.ok(Math.abs(body.position.y-(highest+footOffset))<1e-6,'landing uses the highest sample across both parts');
  assert.equal(world.overlaps(body,support,[support.shapes[0],support.shapes[1]]),false,'both verified ramp faces are ignored while every other shape remains overlap-tested');
  world.dispose();

  const misaligned=make([3,.02,0]),misalignedOriginal=misaligned.body.position.y;
  assert.equal(misaligned.world.tryStepDown(misaligned.body),false,'parallel Box parts on different planes cannot be combined into one ramp');
  assert.equal(misaligned.body.position.y,misalignedOriginal,'a non-coplanar support restores the controller transform');
  misaligned.world.dispose();

  const blocked=make([3,0,0],[{shape:'box',size:[.1,.1,.1],offset:[1.625,.25,.125]}]),blockedOriginal=blocked.body.position.y;
  assert.equal(blocked.world.tryStepDown(blocked.body),false,'an unprobed compound obstruction still blocks the landing overlap check');
  assert.equal(blocked.body.position.y,blockedOriginal,'an obstructed compound landing restores the controller transform');
  blocked.world.dispose();
});

test('controller step-down crosses a complete coplanar seam between registered static boxes',()=>{
  const make=(leftEdge=.04,rightEdge=.04,rightY=.5,options={})=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const left=world.add({...dynamic,kind:options.leftKind??'static'},at(leftEdge-1,.5),options.leftHalf??{x:1,y:.15,z:1});
    const right=world.add({...dynamic,kind:options.kind??'static',shape:options.shape??'box'},at(rightEdge+1,options.centerY??rightY),options.half??{x:1,y:.15,z:1});
    return {world,body,left,right};
  };
  const safe=make(),{world,body,left,right}=safe;
  const assertCrossBodySamples=(fixture,support)=>{
    const center=fixture.world.raycast(fixture.body,[0,-1,0],1,new window.CANNON.Vec3(0,fixture.body.position.y,0));
    const farSide=fixture.world.raycast(fixture.body,[0,-1,0],1,new window.CANNON.Vec3(.25,fixture.body.position.y,0));
    assert.equal(center?.body,fixture.left,'the center ray uses the registered Box as the primary support');
    assert.equal(farSide?.body,support,'a footprint sample reaches the separate collider under test');
  };
  assertCrossBodySamples(safe,right);
  assert.equal(world.tryStepDown(body),true,'two registered static Box bodies that meet on one plane form a safe landing');
  assert.ok(Math.abs(body.position.y-1.25)<1e-6,'the controller lands on the highest point of the verified combined plane');
  assert.equal(world.overlaps(body,left,left.shapes[0]),false,'the left verified support face is the only ignored contact');
  assert.equal(world.overlaps(body,right,right.shapes[0]),false,'the right verified support face is the only ignored contact');
  world.dispose();

  const gap=make(-.08,0),gapOriginal=gap.body.position.y;
  assert.equal(gap.world.tryStepDown(gap.body),false,'the exact projected footprint check rejects a gap between the nine ray samples');
  assert.equal(gap.body.position.y,gapOriginal,'a gap rejection restores the controller transform');
  gap.world.dispose();

  const overlap=make(.04,-.04),overlapOriginal=overlap.body.position.y;
  assert.equal(overlap.world.tryStepDown(overlap.body),false,'overlapping coplanar support polygons are not double-counted as one landing');
  assert.equal(overlap.body.position.y,overlapOriginal,'an overlapping support rejection restores the controller transform');
  overlap.world.dispose();

  const offset=make(-.04,-.04,.51),offsetOriginal=offset.body.position.y;
  assert.equal(offset.world.tryStepDown(offset.body),false,'supports on offset planes cannot be joined into one landing');
  assert.equal(offset.body.position.y,offsetOriginal,'a non-coplanar rejection restores the controller transform');
  offset.world.dispose();

  const makeRamp=angle=>{
    const C=window.CANNON,radians=angle*Math.PI/180,c=Math.cos(radians),s=Math.sin(radians),world=new World({gravity:0});
    const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const left=world.add({...dynamic,kind:'static'},at(-c,.5-s),{x:1,y:.15,z:1});
    const right=world.add({...dynamic,kind:'static'},at(c,.5+s),{x:1,y:.15,z:1});
    for(const support of [left,right]){support.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),radians);support.aabbNeedsUpdate=true;}
    return {world,body,left,right,c,s};
  };
  const ramp=makeRamp(15),rampPlane=-ramp.s*(-ramp.c)+ramp.c*(.5-ramp.s)+.15,rampHighest=(rampPlane+ramp.s*.25)/ramp.c;
  assert.equal(ramp.world.tryStepDown(ramp.body),true,'separate Box bodies can form one exact 15-degree walkable plane');
  assert.ok(Math.abs(ramp.body.position.y-(rampHighest+.6))<1e-6,'the ramp landing uses the highest point of the entire footprint');
  ramp.world.dispose();

  const tooSteep=makeRamp(16),tooSteepOriginal=tooSteep.body.position.y;
  assert.equal(tooSteep.world.tryStepDown(tooSteep.body),false,'a joined Box plane above the 15-degree limit remains unsupported');
  assert.equal(tooSteep.body.position.y,tooSteepOriginal,'a steep cross-body ramp rejection restores the controller transform');
  tooSteep.world.dispose();

  const dynamicSupport=make(.04,.04,.5,{kind:'dynamic'}),dynamicOriginal=dynamicSupport.body.position.clone();
  assertCrossBodySamples(dynamicSupport,dynamicSupport.right);
  assert.equal(dynamicSupport.world.tryStepDown(dynamicSupport.body),false,'dynamic colliders cannot be combined with a static Box across a seam');
  assert.deepEqual(dynamicSupport.body.position.toArray(),dynamicOriginal.toArray(),'a dynamic cross-body rejection restores the controller transform');
  dynamicSupport.world.dispose();

  const bounded=make(.04,.04,.5,{kind:'kinematic'}),boundedFoot=bounded.body.position.y-bounded.body.aabb.lowerBound.y;
  bounded.right.velocity.x=2.5;assertCrossBodySamples(bounded,bounded.right);
  assert.equal(bounded.world.tryStepDown(bounded.body),true,'a bounded-motion registered kinematic Box can complete a static Box seam');
  assert.ok(Math.abs(bounded.body.position.y-(.65+boundedFoot))<1e-6,'the mixed seam lands on the verified common plane');
  assert.equal(bounded.world.overlaps(bounded.body,bounded.right,bounded.right.shapes[0]),false,'the accepted moving support is ignored only for its verified face');
  bounded.world.dispose();

  const sharedMotion=make(.04,.04,.5,{kind:'kinematic',leftKind:'kinematic'});
  sharedMotion.left.velocity.x=sharedMotion.right.velocity.x=2.5;assertCrossBodySamples(sharedMotion,sharedMotion.right);
  assert.equal(sharedMotion.world.tryStepDown(sharedMotion.body),true,'two kinematic supports moving together keep their shared seam stable');
  sharedMotion.world.dispose();

  const diverging=make(.04,.04,.5,{kind:'kinematic',leftKind:'kinematic'}),divergingOriginal=diverging.body.position.clone();
  diverging.left.velocity.x=-2.88;diverging.right.velocity.x=2.88;assertCrossBodySamples(diverging,diverging.right);
  assert.equal(diverging.world.tryStepDown(diverging.body),false,'two individually bounded supports are rejected when their shared seam opens by more than 2.5 cm');
  assert.deepEqual(diverging.body.position.toArray(),divergingOriginal.toArray(),'relative seam motion rejection restores the controller transform');
  diverging.world.dispose();

  const finiteSeam={leftHalf:{x:1,y:.15,z:.25},half:{x:1,y:.15,z:.25},kind:'kinematic',leftKind:'kinematic'};
  const sharedAlongSeam=make(.04,.04,.5,finiteSeam);
  sharedAlongSeam.left.velocity.z=sharedAlongSeam.right.velocity.z=2.5;assertCrossBodySamples(sharedAlongSeam,sharedAlongSeam.right);
  assert.equal(sharedAlongSeam.world.tryStepDown(sharedAlongSeam.body),true,'finite kinematic supports moving together along their seam retain the footprint');
  sharedAlongSeam.world.dispose();

  const openingAlongSeam=make(.04,.04,.5,finiteSeam),openingAlongSeamOriginal=openingAlongSeam.body.position.clone();
  openingAlongSeam.left.velocity.z=-2.88;openingAlongSeam.right.velocity.z=2.88;assertCrossBodySamples(openingAlongSeam,openingAlongSeam.right);
  assert.equal(openingAlongSeam.world.tryStepDown(openingAlongSeam.body),false,'finite kinematic supports moving apart along their seam cannot leave unsupported footprint ends');
  assert.deepEqual(openingAlongSeam.body.position.toArray(),openingAlongSeamOriginal.toArray(),'finite seam endpoint separation restores the controller transform');
  openingAlongSeam.world.dispose();

  const rotatingPair=make(.04,.04,.5,{kind:'kinematic',leftKind:'kinematic'}),rotatingPairOriginal=rotatingPair.body.position.clone();
  rotatingPair.left.angularVelocity.z=rotatingPair.right.angularVelocity.z=1.8;assertCrossBodySamples(rotatingPair,rotatingPair.right);
  assert.equal(rotatingPair.world.tryStepDown(rotatingPair.body),false,'individually bounded rotations are rejected when the seam separates during the fixed step');
  assert.deepEqual(rotatingPair.body.position.toArray(),rotatingPairOriginal.toArray(),'rotational seam separation restores the controller transform');
  rotatingPair.world.dispose();

  const fastSupport=make(.04,.04,.5,{kind:'kinematic'}),fastOriginal=fastSupport.body.position.clone();
  fastSupport.right.velocity.x=3.01;assertCrossBodySamples(fastSupport,fastSupport.right);
  assert.equal(fastSupport.world.tryStepDown(fastSupport.body),false,'a cross-body kinematic Box over 2.5 cm per fixed step is rejected');
  assert.deepEqual(fastSupport.body.position.toArray(),fastOriginal.toArray(),'an unsafe moving seam preserves the controller transform');
  fastSupport.world.dispose();

  const rotatingSupport=make(.04,.04,.5,{kind:'kinematic'}),rotatingOriginal=rotatingSupport.body.position.clone();
  rotatingSupport.right.angularVelocity.y=9;assertCrossBodySamples(rotatingSupport,rotatingSupport.right);
  assert.equal(rotatingSupport.world.tryStepDown(rotatingSupport.body),false,'a cross-body kinematic Box whose footprint arc exceeds 2.5 cm is rejected');
  assert.deepEqual(rotatingSupport.body.position.toArray(),rotatingOriginal.toArray(),'an over-fast rotating seam preserves the controller transform');
  rotatingSupport.world.dispose();

  const unsafeSupport=make(.04,.04,.5,{kind:'kinematic'}),unsafeOriginal=unsafeSupport.body.position.clone();
  unsafeSupport.world.markKinematicStepDownUnsafe(unsafeSupport.right);assertCrossBodySamples(unsafeSupport,unsafeSupport.right);
  assert.equal(unsafeSupport.world.tryStepDown(unsafeSupport.body),false,'a kinematic support explicitly marked unsafe for the active step cannot join a seam');
  assert.deepEqual(unsafeSupport.body.position.toArray(),unsafeOriginal.toArray(),'an unsafe-step rejection preserves the controller transform');
  unsafeSupport.world.dispose();

  const curved=make(.04,.04,.5,{shape:'sphere',centerY:-4.35,half:{x:5,y:5,z:5}}),curvedOriginal=curved.body.position.clone();
  assertCrossBodySamples(curved,curved.right);
  assert.equal(curved.world.tryStepDown(curved.body),false,'a Box and curved sphere cannot be combined into one planar cross-body landing');
  assert.deepEqual(curved.body.position.toArray(),curvedOriginal.toArray(),'a non-Box cross-body rejection restores the controller transform');
  curved.world.dispose();

  const unregistered=make(),unregisteredOriginal=unregistered.body.position.clone();
  unregistered.right.shapes[0]=new window.CANNON.Box(new window.CANNON.Vec3(1,.15,1));
  unregistered.right.computeAABB();unregistered.right.aabbNeedsUpdate=false;unregistered.world.raw.broadphase.dirty=true;
  assertCrossBodySamples(unregistered,unregistered.right);
  assert.equal(unregistered.world.tryStepDown(unregistered.body),false,'a replaced, unregistered Box shape cannot join a registered support across a seam');
  assert.deepEqual(unregistered.body.position.toArray(),unregisteredOriginal.toArray(),'an unregistered cross-body rejection restores the controller transform');
  unregistered.world.dispose();
});

test('controller step-down crosses a complete capsule-to-box seam only when both registered faces share one safe plane',()=>{
  const C=window.CANNON,controllerHalf=.05,capsuleRotation=-Math.PI/12;
  const make=({kind='static',gap=0,verticalOffset=0,speed=0}={})=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(.46,1.5),
      {x:controllerHalf,y:.6,z:controllerHalf},true),capsule=world.add({kind:'static',shape:'capsule',mass:0,friction:.5,bounce:0},
      at(0,.25),{x:1.2,y:.4,z:1.2});
    capsule.quaternion.setFromAxisAngle(new C.Vec3(0,1,0),capsuleRotation);capsule.aabbNeedsUpdate=true;
    const shape=capsule.shapes[0],face=shape.faces.find(indices=>{
      const points=indices.slice(0,3).map(index=>capsule.quaternion.vmult(shape.vertices[index],new C.Vec3()));
      const first=new C.Vec3(),second=new C.Vec3(),normal=new C.Vec3();points[1].vsub(points[0],first);points[2].vsub(points[0],second);
      first.cross(second,normal);normal.normalize();return normal.y>.99&&normal.x>.05&&Math.abs(normal.z)<1e-8;
    });
    assert.ok(face,'the fixture locates the capsule top facet that meets the box face');
    const points=face.map(index=>{
      const point=capsule.quaternion.vmult(shape.vertices[index],new C.Vec3());capsule.position.vadd(point,point);return point;
    }),outer=points.reduce((best,point)=>point.x>best.x?point:best),normal=(()=>{
      const a=new C.Vec3(),b=new C.Vec3(),value=new C.Vec3();points[1].vsub(points[0],a);points[2].vsub(points[0],b);a.cross(b,value);value.normalize();return value;
    })(),seam=outer.x,slope=-normal.x/normal.y,angle=Math.atan(slope),halfX=1,halfY=.1,
      centerX=seam+Math.cos(angle)*halfX+Math.sin(angle)*halfY+gap,
      centerY=outer.y-Math.tan(angle)*(seam-centerX)-halfY/Math.cos(angle)+verticalOffset,
      box=world.add({kind,shape:'box',mass:0,friction:.5,bounce:0},at(centerX,centerY),{x:halfX,y:halfY,z:1});
    box.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),angle);box.aabbNeedsUpdate=true;
    if(speed)box.velocity.x=speed;
    return {world,body,capsule,box,seam};
  };
  const safe=make(),{world,body,capsule,box,seam}=safe;
  const seamHits=[seam-.08,seam-.03,seam+.02].map(x=>world.raycast(body,[0,-1,0],1.2,new C.Vec3(x,1.5,0)));
  assert.equal(seamHits[0]?.body,capsule,'the rear footprint sample lands on the registered capsule face');
  assert.equal(seamHits[1]?.body,capsule,'the primary center ray lands on the capsule face');
  assert.equal(seamHits[2]?.body,box,'the leading footprint sample lands on the separate Box face');
  const highest=world.raycast(body,[0,-1,0],1.2,new C.Vec3(body.aabb.lowerBound.x,1.5,0)).point[1];
  assert.equal(world.tryStepDown(body),true,'registered capsule and Box faces form one fully covered coplanar landing');
  assert.ok(Math.abs(body.position.y-(highest+.6))<1e-6,'the landing uses the highest point on the complete joined plane');
  assert.equal(world.overlaps(body,capsule,capsule.shapes[0]),false,'the verified capsule face is ignored only after the overlap check');
  assert.equal(world.overlaps(body,box,box.shapes[0]),false,'the verified Box face is ignored only after the overlap check');
  world.dispose();

  const moving=make({kind:'kinematic',speed:2.5});
  assert.equal(moving.world.tryStepDown(moving.body),true,'a kinematic Box within the support travel bound can join a static Capsule');
  moving.world.dispose();

  const gap=make({gap:.01}),gapOriginal=gap.body.position.clone();
  assert.equal(gap.world.tryStepDown(gap.body),false,'a 1 cm opening between the projected Capsule and Box faces is rejected');
  assert.deepEqual(gap.body.position.toArray(),gapOriginal.toArray(),'a missing seam restores the controller transform');
  gap.world.dispose();

  const overlap=make({gap:-.01}),overlapOriginal=overlap.body.position.clone();
  assert.equal(overlap.world.tryStepDown(overlap.body),false,'overlapping Capsule and Box projections cannot be counted twice');
  assert.deepEqual(overlap.body.position.toArray(),overlapOriginal.toArray(),'an overlapping seam restores the controller transform');
  overlap.world.dispose();

  const nonCoplanar=make({verticalOffset:.01}),nonCoplanarOriginal=nonCoplanar.body.position.clone();
  assert.equal(nonCoplanar.world.tryStepDown(nonCoplanar.body),false,'a vertically offset Box cannot complete the Capsule facet plane');
  assert.deepEqual(nonCoplanar.body.position.toArray(),nonCoplanarOriginal.toArray(),'a non-coplanar seam restores the controller transform');
  nonCoplanar.world.dispose();

  const overFast=make({kind:'kinematic',speed:3.1}),overFastOriginal=overFast.body.position.clone();
  assert.equal(overFast.world.tryStepDown(overFast.body),false,'a kinematic seam moving beyond 2.5 cm per fixed step is rejected');
  assert.deepEqual(overFast.body.position.toArray(),overFastOriginal.toArray(),'an over-fast seam restores the controller transform');
  overFast.world.dispose();
});

test('controller step-down crosses complete seams between registered static Box and Trimesh colliders',()=>{
  const flat={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const make=(leftType='mesh',rightType='mesh',leftEdge=.04,rightEdge=.04,rightY=.65,rightMesh=flat,leftKind='static',rightKind='static')=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const addSupport=(type,edge,top,mesh=flat,oppositeSide=false,kind='static')=>{
      const centerX=edge+(oppositeSide?1:-1);
      return type==='mesh'
        ?world.add({kind,shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,.2,2],mesh},at(centerX,top),{x:1,y:.1,z:1})
        :world.add({...dynamic,kind},at(centerX,top-.15),{x:1,y:.15,z:1});
    };
    const left=addSupport(leftType,leftEdge,.65,flat,false,leftKind),right=addSupport(rightType,rightEdge,rightY,rightMesh,true,rightKind);
    return {world,body,left,right};
  };
  const assertSeamRays=fixture=>{
    const center=fixture.world.raycast(fixture.body,[0,-1,0],1,new window.CANNON.Vec3(0,1.5,0));
    const farSide=fixture.world.raycast(fixture.body,[0,-1,0],1,new window.CANNON.Vec3(.25,1.5,0));
    assert.equal(center?.body,fixture.left,'the center ray reaches the first registered collider');
    assert.equal(farSide?.body,fixture.right,'a footprint ray reaches the second registered collider');
  };

  for(const [leftType,rightType] of [['mesh','mesh'],['mesh','box'],['box','mesh']]){
    const safe=make(leftType,rightType);assertSeamRays(safe);
    const footOffset=safe.body.position.y-safe.body.aabb.lowerBound.y;
    assert.equal(safe.world.tryStepDown(safe.body),true,`${leftType}/${rightType} static surfaces combine across the seam`);
    assert.ok(Math.abs(safe.body.position.y-(.65+footOffset+1e-4))<1e-6,'mesh seams retain the small clearance above their landing plane');
    assert.equal(safe.world.overlaps(safe.body,safe.left,safe.left.shapes[0]),false,'the first verified support surface is ignored');
    assert.equal(safe.world.overlaps(safe.body,safe.right,safe.right.shapes[0]),false,'the second verified support surface is ignored');
    safe.world.dispose();
  }

  const movingMesh=make('mesh','mesh',.04,.04,.65,flat,'static','kinematic'),movingMeshFoot=movingMesh.body.position.y-movingMesh.body.aabb.lowerBound.y;
  movingMesh.right.velocity.x=2.5;assertSeamRays(movingMesh);
  assert.equal(movingMesh.world.tryStepDown(movingMesh.body),true,'a bounded-motion registered kinematic Trimesh completes a static Trimesh seam');
  assert.ok(Math.abs(movingMesh.body.position.y-(.65+movingMeshFoot+1e-4))<1e-6,'the moving mesh seam clears the highest common-plane point');
  movingMesh.world.dispose();

  const sharedMovingMeshes=make('mesh','mesh',.04,.04,.65,flat,'kinematic','kinematic');
  sharedMovingMeshes.left.velocity.x=sharedMovingMeshes.right.velocity.x=2.5;assertSeamRays(sharedMovingMeshes);
  assert.equal(sharedMovingMeshes.world.tryStepDown(sharedMovingMeshes.body),true,'kinematic Trimesh supports moving together retain their seam');
  sharedMovingMeshes.world.dispose();

  const divergingMeshes=make('mesh','mesh',.04,.04,.65,flat,'kinematic','kinematic'),divergingMeshesOriginal=divergingMeshes.body.position.clone();
  divergingMeshes.left.velocity.x=-2.88;divergingMeshes.right.velocity.x=2.88;assertSeamRays(divergingMeshes);
  assert.equal(divergingMeshes.world.tryStepDown(divergingMeshes.body),false,'individually bounded kinematic Trimesh supports are rejected when their seam opens over 2.5 cm');
  assert.deepEqual(divergingMeshes.body.position.toArray(),divergingMeshesOriginal.toArray(),'relative Trimesh seam rejection restores the controller transform');
  divergingMeshes.world.dispose();

  const fastMesh=make('mesh','mesh',.04,.04,.65,flat,'static','kinematic'),fastMeshOriginal=fastMesh.body.position.clone();
  fastMesh.right.velocity.x=3.01;assertSeamRays(fastMesh);
  assert.equal(fastMesh.world.tryStepDown(fastMesh.body),false,'the exact footprint rejects a kinematic mesh whose support points exceed the travel limit');
  assert.deepEqual(fastMesh.body.position.toArray(),fastMeshOriginal.toArray(),'an over-fast moving mesh seam restores the controller transform');
  fastMesh.world.dispose();

  const gap=make('mesh','mesh',.12,.13),gapOriginal=gap.body.position.clone();assertSeamRays(gap);
  assert.equal(gap.world.tryStepDown(gap.body),false,'a narrow mesh gap between ray samples is rejected by polygon coverage');
  assert.deepEqual(gap.body.position.toArray(),gapOriginal.toArray(),'a mesh gap rejection preserves the controller transform');gap.world.dispose();

  const overlap=make('mesh','mesh',.12,.1),overlapOriginal=overlap.body.position.clone();assertSeamRays(overlap);
  assert.equal(overlap.world.tryStepDown(overlap.body),false,'overlapping static mesh top faces cannot be counted twice');
  assert.deepEqual(overlap.body.position.toArray(),overlapOriginal.toArray(),'an overlapping mesh rejection preserves the controller transform');overlap.world.dispose();

  const offset=make('mesh','mesh',.04,.04,.66),offsetOriginal=offset.body.position.clone();assertSeamRays(offset);
  assert.equal(offset.world.tryStepDown(offset.body),false,'non-coplanar mesh bodies cannot form one landing plane');
  assert.deepEqual(offset.body.position.toArray(),offsetOriginal.toArray(),'a non-coplanar mesh rejection preserves the controller transform');offset.world.dispose();

  const wallMesh={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1,-.84,0,-.5,-.84,1,-.5,-.84,1,.5,-.84,0,.5],indices:[0,2,1,0,3,2,4,5,6,4,6,7]};
  const blocked=make('mesh','mesh',.04,.04,.75,wallMesh),blockedOriginal=blocked.body.position.clone();assertSeamRays(blocked);
  assert.equal(blocked.world.tryStepDown(blocked.body),false,'an unprobed wall in the same mesh remains a landing obstruction');
  assert.deepEqual(blocked.body.position.toArray(),blockedOriginal.toArray(),'a mesh wall obstruction restores the controller transform');
  const footOffset=blockedOriginal.y-blocked.body.aabb.lowerBound.y;
  blocked.body.position.y=.65+footOffset+1e-4;blocked.body.computeAABB();
  assert.equal(blocked.world.overlaps(blocked.body,blocked.right),true,'the non-supporting wall triangle overlaps the controller at the intended landing height');
  blocked.world.dispose();

  const mutated=make('mesh','mesh'),mutatedOriginal=mutated.body.position.clone();
  mutated.right.shapes[0].vertices[0]+=.01;mutated.right.shapes[0].updateBoundingSphereRadius();mutated.right.updateBoundingRadius();
  mutated.right.aabbNeedsUpdate=true;mutated.world.raw.broadphase.dirty=true;
  assert.equal(mutated.world.tryStepDown(mutated.body),false,'changed mesh source geometry invalidates cross-body support authority');
  assert.deepEqual(mutated.body.position.toArray(),mutatedOriginal.toArray(),'a cross-body source-authority rejection is transactional');mutated.world.dispose();
});

test('mixed ramp seam precision uses local Trimesh faces and rejects a real gap',()=>{
  const C=window.CANNON,angle=15*Math.PI/180,c=Math.cos(angle),s=Math.sin(angle),base=.65,
    mesh={vertices:[0,0,-1,1e-6,0,-1,1e-6,0,1,0,0,1,-1,0,0,1,0,0],indices:[0,2,1,0,3,2]},
    matrix=window.VibeTransforms.local({x:0,y:0,z:0,scale:1,rotation:[0,0,0],scale3:[1e6,1,1]}),
    make=(gap)=>{
      const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(-.1,1.5),{x:.25,y:.6,z:.25},true),
        box=world.add({...dynamic,kind:'static',size:[1,.05,4]},at(-.5*c-.025*s,base+.5*s-.025*c),{x:.5,y:.025,z:2}),
        meshBody=world.addAffine({kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,.1,2],mesh},
          at(gap*c,base-gap*s),{x:1,y:.05,z:1},matrix);
      for(const support of [box,meshBody]){support.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),-angle);support.aabbNeedsUpdate=true;}
      return {world,body,meshBody};
    };
  const complete=make(0);
  assert.ok(Math.max(...Array.from(complete.meshBody.shapes[0].vertices,Math.abs))>1e5,'the mesh contains distant, unused Float32 vertices');
  assert.equal(complete.world.tryStepDown(complete.body),true,'the local Box/Trimesh seam is accepted despite distant unused vertices');
  complete.world.dispose();

  const gap=make(.01),original=gap.body.position.clone();
  assert.equal(gap.world.tryStepDown(gap.body),false,'a 1 cm local seam gap is rejected even when unrelated mesh vertices have coarse Float32 precision');
  assert.deepEqual(gap.body.position.toArray(),original.toArray(),'the coarse-precision gap rejection restores the controller transform');
  gap.world.dispose();
});

test('controller step-down follows only a bounded-motion registered ramp at or below 15 degrees',()=>{
  const C=window.CANNON,make=(angle=15)=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const support=world.add({...dynamic,kind:'kinematic'},at(0,.65),{x:3,y:.1,z:3});
    support.quaternion.setFromAxisAngle(new C.Vec3(0,0,1),angle*Math.PI/180);support.aabbNeedsUpdate=true;
    return {world,body,support};
  };
  const safe=make(),{world,body,support}=safe,footOffset=body.position.y-body.aabb.lowerBound.y;
  support.velocity.set(2.5,.4,0);
  support.angularVelocity.set(0,0,.3);
  const heights=[];
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25]){
    const sample=world.raycast(body,[0,-1,0],.93,new C.Vec3(x,body.position.y,z));
    assert.ok(sample&&sample.body===support,'the full controller footprint sees the kinematic support');
    heights.push(sample.point[1]);
  }
  const original=body.position.y,highest=Math.max(...heights);
  const spread=Math.max(...heights)-Math.min(...heights);
  assert.ok(spread>.13&&spread<.14,'the slow kinematic ramp spans about 13.4 cm across the controller footprint: '+spread);
  assert.ok(Math.hypot(support.velocity.x,support.velocity.y,support.velocity.z)*window.VibePhysics.fixedStep<.025,
    'translation stays inside the per-step travel bound');
  assert.equal(world.tryStepDown(body),true,'a slow translating and rotating kinematic box remains a walkable landing');
  assert.ok(Math.abs(body.position.y-(highest+footOffset))<1e-6,'the landing clears the entire sampled ramp footprint');
  assert.ok(body.aabb.lowerBound.y>=highest-1e-6,'the controller AABB stays above the ramp high edge');
  world.dispose();

  const tooSteep=make(16),tooSteepOriginal=tooSteep.body.position.y;
  assert.equal(tooSteep.world.tryStepDown(tooSteep.body),false,'a kinematic ramp over 15 degrees is rejected');
  assert.equal(tooSteep.body.position.y,tooSteepOriginal,'an over-limit kinematic ramp rejection preserves the controller transform');
  tooSteep.world.dispose();

  const fast=make(),fastOriginal=fast.body.position.y;
  fast.support.velocity.x=3.01;
  assert.equal(fast.world.tryStepDown(fast.body),false,'a kinematic surface exceeding 2.5 cm travel per fixed step is rejected');
  assert.equal(fast.body.position.y,fastOriginal,'a moving-support rejection preserves the controller transform');
  fast.world.dispose();

  const rotating=make(),rotatingOriginal=rotating.body.position.y;
  rotating.support.angularVelocity.y=9;
  assert.equal(rotating.world.tryStepDown(rotating.body),false,'rotation whose footprint contact point exceeds the travel bound is rejected');
  assert.equal(rotating.body.position.y,rotatingOriginal,'an over-fast rotating-support rejection preserves the controller transform');
  rotating.world.dispose();
});

test('controller steps down onto a bounded-motion kinematic mesh ramp only when its full footprint is safe',()=>{
  const make=(angle=15)=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
    const slope=Math.tan(angle*Math.PI/180),mesh={vertices:[-1,-1,-1,1,1,-1,1,1,1,-1,-1,1],indices:[0,2,1,0,3,2]};
    const support=world.add({kind:'kinematic',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,slope*2,2],mesh},at(0,.65),{x:1,y:slope,z:1});
    return {world,body,support};
  };
  const safe=make(),{world,body,support}=safe,footOffset=body.position.y-body.aabb.lowerBound.y;
  support.velocity.set(2.5,.4,0);support.angularVelocity.set(0,0,.3);
  const heights=[];
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25]){
    const sample=world.raycast(body,[0,-1,0],.93,new window.CANNON.Vec3(x,body.position.y,z));
    assert.ok(sample&&sample.body===support,'the full controller footprint sees the registered moving mesh');
    heights.push(sample.point[1]);
  }
  const original=body.position.y,highest=Math.max(...heights),spread=highest-Math.min(...heights);
  assert.ok(spread>.13&&spread<.14,'the kinematic mesh changes height by about 13.4 cm across the footprint: '+spread);
  assert.equal(world.tryStepDown(body),true,'a bounded kinematic mesh with a complete walkable plane accepts step-down');
  assert.ok(Math.abs(body.position.y-(highest+footOffset+1e-4))<1e-6,'the controller clears the complete mesh footprint at its highest point');
  assert.ok(body.position.y<original,'the accepted ramp landing lowers the controller');
  world.dispose();

  const tooSteep=make(16),tooSteepOriginal=tooSteep.body.position.clone();
  assert.equal(tooSteep.world.tryStepDown(tooSteep.body),false,'a kinematic mesh ramp above 15 degrees is rejected');
  assert.deepEqual(tooSteep.body.position.toArray(),tooSteepOriginal.toArray(),'an over-limit mesh ramp preserves the controller transform');
  tooSteep.world.dispose();

  const fast=make(),fastOriginal=fast.body.position.clone();fast.support.velocity.x=3.01;
  assert.equal(fast.world.tryStepDown(fast.body),false,'a kinematic mesh moving over 2.5 cm per fixed step is rejected');
  assert.deepEqual(fast.body.position.toArray(),fastOriginal.toArray(),'an unsafe moving-mesh landing preserves the controller transform');
  fast.world.dispose();
});

test('controller steps down onto a nearly flat bounded-motion kinematic sphere only when its full footprint is safe',()=>{
  const make=()=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.05,y:.6,z:.05},true);
    const support=world.add({kind:'kinematic',shape:'box',mass:1,friction:.5,bounce:0,parts:[{shape:'sphere',size:[20,20,20],offset:[0,-9.8,0]}]},at(0,.45),{x:.1,y:.1,z:.1});
    return {world,body,support};
  };
  const safe=make(),{world,body,support}=safe,fixedStep=window.VibePhysics.fixedStep;
  const targetPosition=[.5*fixedStep,.45,0],targetQuaternion=new window.CANNON.Quaternion(0,Math.sin(.2*fixedStep/2),0,Math.cos(.2*fixedStep/2)).toArray();
  let accepted=false;
  world.advance(fixedStep,()=>world.driveKinematic(support,targetPosition,targetQuaternion),()=>{accepted=world.tryStepDown(body);});
  const footOffset=.6;
  assert.equal(accepted,true,'bounded translation and yaw rotation preserve the complete nearly-flat sphere footprint');
  assert.ok(Math.abs(body.position.y-(.65+footOffset+1e-4))<1e-6,'the controller clears the exact highest point across the footprint');
  assert.equal(world.overlaps(body,support),false,'the controller remains outside the spherical support after landing');
  world.dispose();

  const steepCurveWorld=new World({gravity:0}),steepCurveBody=steepCurveWorld.add({...dynamic,mass:7},at(0,1.5),{x:.05,y:.6,z:.05},true);
  const steepCurve=steepCurveWorld.add({kind:'kinematic',shape:'sphere',mass:1,friction:.5,bounce:0},at(0,-1.85),{x:2.5,y:2.5,z:2.5});
  const steepOriginal=steepCurveBody.position.clone();
  assert.equal(steepCurveWorld.tryStepDown(steepCurveBody),false,'curvature above the one-millimetre footprint bound is rejected');
  assert.deepEqual(steepCurveBody.position.toArray(),steepOriginal.toArray(),'a curved-support rejection preserves the controller transform');
  steepCurveWorld.dispose();

  const fast=make(),fastOriginal=fast.body.position.clone();
  let fastAccepted=true;
  fast.world.advance(fixedStep,()=>fast.world.driveKinematic(fast.support,[3.01*fixedStep,.45,0],[0,0,0,1]),()=>{fastAccepted=fast.world.tryStepDown(fast.body);});
  assert.equal(fastAccepted,false,'translation beyond the 2.5 cm per-step contact travel bound is rejected');
  assert.deepEqual(fast.body.position.toArray(),fastOriginal.toArray(),'a fast-support rejection preserves the controller transform');
  fast.world.dispose();

  const fastRotationWorld=new World({gravity:0}),fastRotationBody=fastRotationWorld.add({...dynamic,mass:7},at(0,1.5),{x:.05,y:.6,z:.05},true);
  const fastRotationSupport=fastRotationWorld.add({kind:'kinematic',shape:'sphere',mass:1,friction:.5,bounce:0},at(0,-19.35),{x:20,y:20,z:20});
  const fastRotationOriginal=fastRotationBody.position.clone(),rotation=.2*fixedStep;
  let rotationAccepted=true;
  fastRotationWorld.advance(fixedStep,()=>fastRotationWorld.driveKinematic(fastRotationSupport,[0,-19.35,0],new window.CANNON.Quaternion(Math.sin(rotation/2),0,0,Math.cos(rotation/2)).toArray()),()=>{rotationAccepted=fastRotationWorld.tryStepDown(fastRotationBody);});
  assert.equal(rotationAccepted,false,'rotation that moves a footprint contact point beyond the travel bound is rejected');
  assert.deepEqual(fastRotationBody.position.toArray(),fastRotationOriginal.toArray(),'a fast-rotation rejection preserves the controller transform');
  fastRotationWorld.dispose();
});

test('controller steps down above the exact highest point of an offset static sphere footprint',()=>{
  const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:.05,y:.6,z:.05},true);
  const support=world.add({kind:'static',shape:'sphere',mass:0,friction:.5,bounce:0},at(.05,-19.35),{x:20,y:20,z:20});
  const centerHit=world.raycast(body,[0,-1,0],.95);
  assert.ok(centerHit&&centerHit.body===support&&centerHit.point[1]<.65,'the center ray is slightly below the sphere maximum at the footprint edge');
  assert.ok(.65-centerHit.point[1]<.001,'the sphere remains within the existing one-millimetre curvature limit');
  const footOffset=body.position.y-body.aabb.lowerBound.y;
  assert.equal(world.tryStepDown(body),true,'a complete near-flat static sphere footprint remains a supported landing');
  assert.ok(Math.abs(body.position.y-(.65+footOffset+1e-4))<1e-6,'the foot clears the exact highest point rather than the lower center ray');
  assert.equal(world.overlaps(body,support),false,'the controller does not penetrate the spherical support');
  world.dispose();
});

test('controller steps down onto a registered Capsule only when its full convex footprint is walkable',()=>{
  const make=(kind='static',controllerHalf=.05,capsuleHalf={x:.8,y:.4,z:.8})=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.5),{x:controllerHalf,y:.6,z:controllerHalf},true);
    const support=world.add({kind,shape:'capsule',mass:0,friction:.5,bounce:0},at(.01,.25),capsuleHalf);
    return {world,body,support};
  };
  const safe=make(),{world,body,support}=safe,centerHit=world.raycast(body,[0,-1,0],1.2);
  assert.ok(centerHit&&centerHit.body===support&&centerHit.point[1]<.65,'the center ray is below the offset capsule apex');
  assert.equal(world.tryStepDown(body),true,'a complete low-slope capsule facet footprint accepts a step-down');
  assert.ok(Math.abs(body.position.y-(.65+.6+1e-4))<1e-6,'landing clears the exact highest point between the 3x3 probes');
  assert.equal(world.overlaps(body,support),false,'the controller remains outside the capsule after landing');
  world.dispose();

  const moving=make('kinematic'),{world:movingWorld,body:movingBody,support:movingSupport}=moving;
  const fixedStep=window.VibePhysics.fixedStep,angle=.02,targetQuaternion=new window.CANNON.Quaternion(0,0,Math.sin(angle/2),Math.cos(angle/2)).toArray();
  let accepted=false;
  movingWorld.advance(fixedStep,()=>movingWorld.driveKinematic(movingSupport,movingSupport.position.toArray(),targetQuaternion),()=>{accepted=movingWorld.tryStepDown(movingBody);});
  assert.equal(accepted,true,'a bounded rotating kinematic capsule remains an eligible support');
  assert.ok(Math.abs(movingBody.position.y-(.25+.4*Math.cos(angle)+.6+1e-4))<1e-6,'the moving landing uses the rotated convex top envelope');
  assert.equal(movingWorld.overlaps(movingBody,movingSupport),false,'the moving landing clears the rotated capsule');
  movingWorld.dispose();

  const steep=make('static',.05,{x:.4,y:.4,z:.4});
  steep.body.position.set(.18,1.44,0);steep.body.computeAABB();
  const steepOriginal=steep.body.position.clone();
  assert.equal(steep.world.tryStepDown(steep.body),false,'a footprint crossing from the walkable capsule cap onto a facet steeper than 15 degrees is rejected');
  assert.deepEqual(steep.body.position.toArray(),steepOriginal.toArray(),'a steep capsule rejection preserves the controller transform');
  steep.world.dispose();

  const fast=make('kinematic'),fastOriginal=fast.body.position.clone(),fastAngle=.08,fastQuaternion=new window.CANNON.Quaternion(0,0,Math.sin(fastAngle/2),Math.cos(fastAngle/2)).toArray();
  let fastAccepted=true;
  fast.world.advance(fixedStep,()=>fast.world.driveKinematic(fast.support,fast.support.position.toArray(),fastQuaternion),()=>{fastAccepted=fast.world.tryStepDown(fast.body);});
  assert.equal(fastAccepted,false,'capsule rotation that moves a footprint contact over 2.5 cm in a fixed step is rejected');
  assert.deepEqual(fast.body.position.toArray(),fastOriginal.toArray(),'an over-fast capsule rotation preserves the controller transform');
  fast.world.dispose();

  const cancelledWorld=new World({gravity:0}),cancelledBody=cancelledWorld.add({...dynamic,mass:7},at(0,1.5),{x:.035,y:.6,z:.035},true);
  const cancellationAngle=.5,cancelTargetQ=new window.CANNON.Quaternion(0,Math.sin(cancellationAngle/2),0,Math.cos(cancellationAngle/2)),cancelOffset=new window.CANNON.Vec3(10,0,0),cancelRotatedOffset=new window.CANNON.Vec3();
  cancelTargetQ.vmult(cancelOffset,cancelRotatedOffset);
  const cancelTargetPosition=[-cancelRotatedOffset.x,0,-cancelRotatedOffset.z],cancelledSupport=cancelledWorld.add({kind:'kinematic',shape:'capsule',mass:0,friction:.5,bounce:0},at(cancelTargetPosition[0],0,cancelTargetPosition[2]),{x:20,y:10,z:20});
  cancelledSupport.quaternion.copy(cancelTargetQ);cancelledSupport.computeAABB();cancelledSupport.aabbNeedsUpdate=false;cancelledWorld.raw.broadphase.dirty=true;
  const raisedHit=cancelledWorld.raycast(cancelledBody,[0,-1,0],20,new window.CANNON.Vec3(0,20,0));
  assert.ok(raisedHit&&raisedHit.body===cancelledSupport,'the cancellation fixture resolves a registered Capsule surface');
  cancelTargetPosition[1]=.65-raisedHit.point[1];cancelledSupport.position.set(...cancelTargetPosition);cancelledSupport.computeAABB();cancelledSupport.aabbNeedsUpdate=false;cancelledWorld.raw.broadphase.dirty=true;
  const cancelBeforeHit=cancelledWorld.raycast(cancelledBody,[0,-1,0],1.2),angularSpeed=cancellationAngle/fixedStep;
  assert.ok(cancelBeforeHit&&cancelBeforeHit.body===cancelledSupport,'the target Capsule surface lies under the controller');
  const cancelArm=[cancelBeforeHit.point[0]-cancelTargetPosition[0],cancelBeforeHit.point[1]-cancelTargetPosition[1],cancelBeforeHit.point[2]-cancelTargetPosition[2]],omegaCrossArm=[angularSpeed*cancelArm[2],0,-angularSpeed*cancelArm[0]],translation=omegaCrossArm.map(value=>-value*fixedStep),startPosition=cancelTargetPosition.map((value,index)=>value-translation[index]);
  cancelledSupport.position.set(...startPosition);cancelledSupport.quaternion.set(0,0,0,1);cancelledSupport.computeAABB();cancelledSupport.aabbNeedsUpdate=false;cancelledWorld.raw.broadphase.dirty=true;
  const cancelledOriginal=cancelledBody.position.clone();let cancellationAccepted=true,actualContactTravel=0,endpointEstimate=Infinity;
  cancelledWorld.advance(fixedStep,()=>cancelledWorld.driveKinematic(cancelledSupport,cancelTargetPosition,cancelTargetQ.toArray()),()=>{
    const hit=cancelledWorld.raycast(cancelledBody,[0,-1,0],1.2);
    assert.ok(hit&&hit.body===cancelledSupport,'the moved Capsule remains under the controller for step-down');
    const current=cancelledSupport.quaternion,inv=new window.CANNON.Quaternion(-current.x,-current.y,-current.z,current.w);
    const relative=new window.CANNON.Vec3(hit.point[0]-cancelledSupport.position.x,hit.point[1]-cancelledSupport.position.y,hit.point[2]-cancelledSupport.position.z),localPoint=new window.CANNON.Vec3();
    inv.vmult(relative,localPoint);
    const previousPoint=new window.CANNON.Vec3(...startPosition);previousPoint.vadd(localPoint,previousPoint);
    actualContactTravel=Math.hypot(hit.point[0]-previousPoint.x,hit.point[1]-previousPoint.y,hit.point[2]-previousPoint.z);
    const rx=hit.point[0]-cancelledSupport.position.x,ry=hit.point[1]-cancelledSupport.position.y,rz=hit.point[2]-cancelledSupport.position.z;
    const vx=cancelledSupport.velocity.x+cancelledSupport.angularVelocity.y*rz-cancelledSupport.angularVelocity.z*ry;
    const vy=cancelledSupport.velocity.y+cancelledSupport.angularVelocity.z*rx-cancelledSupport.angularVelocity.x*rz;
    const vz=cancelledSupport.velocity.z+cancelledSupport.angularVelocity.x*ry-cancelledSupport.angularVelocity.y*rx;
    endpointEstimate=Math.hypot(vx,vy,vz)*fixedStep;
    cancellationAccepted=cancelledWorld.tryStepDown(cancelledBody);
  });
  assert.ok(endpointEstimate<=.025,'translation cancels the endpoint instantaneous velocity estimate');
  assert.ok(actualContactTravel>.025,'the same material contact point actually travels over the per-step limit');
  assert.equal(cancellationAccepted,false,'a large Capsule rotation cannot hide travel by cancelling endpoint velocity');
  assert.deepEqual(cancelledBody.position.toArray(),cancelledOriginal.toArray(),'an unsafe translated rotation preserves the controller transform');
  cancelledWorld.dispose();
});

test('controller steps down onto a registered cylinder only when the complete cap is safe',()=>{
  const make=(kind='static',size=[1.6,.5,1.6],rotation=0)=>{
    const world=new World({gravity:0}),body=world.add({...dynamic,mass:7},at(0,1.15),{x:.2,y:.6,z:.2},true);
    const support=world.add({kind,shape:'cylinder',mass:0,friction:.5,bounce:0,size},at(0,.25),{x:size[0]/2,y:size[1]/2,z:size[2]/2});
    if(rotation){support.quaternion.setFromEuler(0,0,rotation);support.aabbNeedsUpdate=true;world.raw.broadphase.dirty=true;}
    return {world,body,support};
  };
  for(const kind of ['static','kinematic']){
    const safe=make(kind),{world,body,support}=safe;
    const shape=support.shapes[0];
    assert.ok(shape instanceof window.CANNON.ConvexPolyhedron,'the authored cylinder remains a registered convex Cannon shape');
    let accepted=false;
    if(kind==='kinematic'){
      const fixedStep=window.VibePhysics.fixedStep;
      world.advance(fixedStep,()=>world.driveKinematic(support,[0,.26,0],[0,0,0,1]),()=>{accepted=world.tryStepDown(body);});
      assert.ok(Math.abs(body.position.y-(.51+.6+1e-4))<1e-6,'the bounded moving cap uses its new world height');
    }else{
      accepted=world.tryStepDown(body);
      assert.ok(Math.abs(body.position.y-(.5+.6+1e-4))<1e-6,'the static cap keeps the complete controller footprint above the plane');
    }
    assert.equal(accepted,true,kind+' cylinder cap supports a complete flat controller footprint');
    assert.equal(world.overlaps(body,support),false,'the snapped controller clears the cylinder cap');
    world.dispose();
  }

  const edge=make('kinematic',[.5,.5,.5]);
  edge.support.position.x=.18;edge.support.aabbNeedsUpdate=true;edge.world.raw.broadphase.dirty=true;
  const edgeOriginal=edge.body.position.clone();
  assert.equal(edge.world.tryStepDown(edge.body),false,'a controller footprint that crosses the faceted cylinder rim is rejected');
  assert.deepEqual(edge.body.position.toArray(),edgeOriginal.toArray(),'an incomplete cylinder cap preserves the controller transform');
  edge.world.dispose();

  const steep=make('kinematic',[1.6,.5,1.6],20*Math.PI/180),steepOriginal=steep.body.position.clone();
  assert.equal(steep.world.tryStepDown(steep.body),false,'a cylinder cap steeper than the controller walkability limit is rejected');
  assert.deepEqual(steep.body.position.toArray(),steepOriginal.toArray(),'a steep cap preserves the controller transform');
  steep.world.dispose();

  const fast=make('kinematic'),fastOriginal=fast.body.position.clone();let fastAccepted=true;
  fast.world.advance(window.VibePhysics.fixedStep,()=>fast.world.driveKinematic(fast.support,[.03,.25,0],[0,0,0,1]),()=>{fastAccepted=fast.world.tryStepDown(fast.body);});
  assert.equal(fastAccepted,false,'a cylinder moving beyond the contact travel bound is not snapped under the controller');
  assert.deepEqual(fast.body.position.toArray(),fastOriginal.toArray(),'an over-fast support preserves the controller transform');
  fast.world.dispose();

  const fastRotation=make('kinematic'),rotationOriginal=fastRotation.body.position.clone(),angle=.2,
    rotationTarget=new window.CANNON.Quaternion(0,Math.sin(angle/2),0,Math.cos(angle/2)).toArray();let rotationAccepted=true;
  fastRotation.world.advance(window.VibePhysics.fixedStep,()=>fastRotation.world.driveKinematic(fastRotation.support,[0,.25,0],rotationTarget),()=>{rotationAccepted=fastRotation.world.tryStepDown(fastRotation.body);});
  assert.equal(rotationAccepted,false,'a cylinder rotation that keeps the center hit still rejects cap vertices moving over 2.5 cm in one fixed step');
  assert.deepEqual(fastRotation.body.position.toArray(),rotationOriginal.toArray(),'an over-fast cap rotation preserves the controller transform');
  fastRotation.world.dispose();

  const compoundWorld=new World({gravity:0}),compoundBody=compoundWorld.add({...dynamic,mass:7},at(0,1.4),{x:.2,y:.6,z:.2},true),
    compoundSupport=compoundWorld.add({kind:'kinematic',shape:'box',mass:0,friction:.5,bounce:0,
      parts:[{shape:'cylinder',size:[1.6,.5,1.6],offset:[0,.3,0]}]},at(0,.2),{x:.1,y:.1,z:.1});
  const compoundHit=compoundWorld.raycast(compoundBody,[0,-1,0],1);
  assert.ok(compoundHit&&compoundHit.body===compoundSupport&&compoundHit.shapeIndex===1,'a compound cylinder child owns its cap ray hits');
  let compoundAccepted=false;
  compoundWorld.advance(window.VibePhysics.fixedStep,()=>compoundWorld.driveKinematic(compoundSupport,[0,.21,0],[0,0,0,1]),()=>{compoundAccepted=compoundWorld.tryStepDown(compoundBody);});
  assert.equal(compoundAccepted,true,'a bounded kinematic cylinder part is a supported landing');
  assert.ok(Math.abs(compoundBody.position.y-(.76+.6+1e-4))<1e-6,'the compound cap lands with clearance above its current top');
  compoundWorld.dispose();
});

test('controller rejects a kinematic reset even after a no-op drive, then accepts the stationary support',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,.65),{x:3,y:.1,z:3});
  let changedTickResult,stationaryTickResult;
  world.reset(support,{x:.01,y:.65,z:0});
  world.advance(window.VibePhysics.fixedStep,()=>world.driveKinematic(support,support.position.toArray(),support.quaternion.toArray()),()=>{changedTickResult=world.tryStepDown(body);});
  assert.equal(changedTickResult,false,'a no-op rigid sync cannot clear the teleport marker before step-down');
  assert.equal(body.position.y,1.5,'rejecting the affine tick preserves the controller pose');
  world.advance(window.VibePhysics.fixedStep,()=>world.driveKinematic(support,support.position.toArray(),support.quaternion.toArray()),()=>{stationaryTickResult=world.tryStepDown(body);});
  assert.equal(stationaryTickResult,true,'a later unchanged tick may use the now-stationary registered Box');
  world.dispose();
});

test('an affine update after step-down stays unsafe through the next logical step',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,.65),{x:3,y:.1,z:3});
  let changedTickResult,stationaryTickResult;
  world.advance(window.VibePhysics.fixedStep,null,()=>world.markKinematicStepDownUnsafe(support));
  world.advance(window.VibePhysics.fixedStep,()=>world.driveKinematic(support,support.position.toArray(),support.quaternion.toArray()),()=>{changedTickResult=world.tryStepDown(body);});
  assert.equal(changedTickResult,false,'a late affine mark applies to the next completed-step check');
  world.advance(window.VibePhysics.fixedStep,()=>world.driveKinematic(support,support.position.toArray(),support.quaternion.toArray()),()=>{stationaryTickResult=world.tryStepDown(body);});
  assert.equal(stationaryTickResult,true,'the guard expires after one logical physics step');
  world.dispose();
});

test('checkpoint preserves a kinematic step-down guard marked in an after-phase reset',()=>{
  const world=new World({gravity:0}),fixedStep=window.VibePhysics.fixedStep;
  const controllerSpec={...dynamic,mass:7},supportSpec={...dynamic,kind:'kinematic'};
  const body=world.add(controllerSpec,at(0,1.5),{x:.25,y:.6,z:.25},true);
  const support=world.add(supportSpec,at(0,.65),{x:3,y:.1,z:3});
  world.advance(fixedStep,null,()=>world.reset(support,at(.4,.65,0)));
  const sourceRefs={
    controller:{session:'source',levelId:'room',actorId:'controller',generation:0},
    support:{session:'source',levelId:'room',actorId:'support',generation:0}
  };
  const targetRefs=Object.fromEntries(Object.entries(sourceRefs).map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=world.captureCheckpoint({bodies:[{body,ref:sourceRefs.controller},{body:support,ref:sourceRefs.support}]});
  const saved=globalThis.VibeCheckpointCodec.decode(checkpoint);
  assert.equal(saved.bodies.find(value=>value.key.ref?.actorId==='support').pendingStepDownUnsafe,true,
    'the after-phase teleport marker remains pending between logical steps');
  const actors={
    exists:ref=>Object.values(targetRefs).some(value=>value.actorId===ref.actorId&&value.session===ref.session&&value.levelId===ref.levelId&&value.generation===ref.generation),
    reference:id=>targetRefs[id],isActive:()=>true
  };
  const identity={sourceSession:'source',classifyReference:ref=>sourceRefs[ref.actorId]?.session===ref.session?'live':'foreign',remapReference:ref=>targetRefs[ref.actorId]};
  const bindings=[
    {ref:targetRefs.controller,spec:controllerSpec,half:{x:.25,y:.6,z:.25},shapeMatrix:null,fixedRotation:true,attachedExpected:true},
    {ref:targetRefs.support,spec:supportSpec,half:{x:3,y:.1,z:3},shapeMatrix:null,fixedRotation:false,attachedExpected:true}
  ];
  const restored=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:0,extent:null,bindings,actors,identity});
  const restoredWorld=restored.world,restoredBody=restored.bodyByActorID.get('controller');
  let restoredCheck;
  restoredWorld.advance(fixedStep,null,()=>{restoredCheck=restoredWorld.tryStepDown(restoredBody);});
  assert.equal(restoredCheck,false,'checkpoint restore retains the teleport guard through the next step-down check');
  let stationaryCheck;
  restoredWorld.advance(fixedStep,null,()=>{stationaryCheck=restoredWorld.tryStepDown(restoredBody);});
  assert.equal(stationaryCheck,true,'the restored support is accepted after the guarded logical step completes');
  restoredWorld.dispose();world.dispose();
});

test('step-down requires registered provenance for replaced supports and engine-ground additions',()=>{
  const C=window.CANNON,world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  support.shapes[0]=narrowConvexWedge(C);
  support.aabbNeedsUpdate=true;world.raw.broadphase.dirty=true;
  const hit=world.raycast(body,[0,-1,0],.93);
  assert.ok(hit&&hit.body===support&&hit.shapeIndex===0&&Math.abs(hit.point[1]-.745)<1e-6,'the center ray hits the unregistered replacement wedge');
  assert.ok(hit.normal[1]>=.5,'the wedge center face is within the walkable normal limit');
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])if(x!==0||z!==0){
    const sample=world.raycast(body,[0,-1,0],.93,new C.Vec3(x,1.5,z));
    assert.ok(!sample||sample.body!==support,'the other eight probes miss the narrow replacement wedge');
  }
  const original=body.position.y;
  body.position.y=hit.point[1]+.6;body.aabbNeedsUpdate=true;
  assert.equal(world.overlaps(body,support),true,'the unsafe snap would overlap the raised wedge by 5.5 cm');
  body.position.y=original;body.aabbNeedsUpdate=true;
  assert.equal(world.tryStepDown(body),false,'an owned box cannot substitute an unregistered convex shape');
  assert.equal(body.position.y,original,'a replacement-shape rejection preserves the controller transform');
  world.dispose();

  const aliasWorld=new World({gravity:0}),aliasBody=aliasWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const aliasSupport=aliasWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  aliasSupport.shapes[0].convexPolyhedronRepresentation=narrowConvexWedge(C);
  aliasSupport.aabbNeedsUpdate=true;aliasWorld.raw.broadphase.dirty=true;
  const aliasHit=aliasWorld.raycast(aliasBody,[0,-1,0],.93);
  assert.ok(aliasHit&&aliasHit.body===aliasSupport&&aliasHit.shapeIndex===0&&Math.abs(aliasHit.point[1]-.745)<1e-6,'the center ray hits an unregistered replacement of the registered Box convex proxy');
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])if(x!==0||z!==0){
    const sample=aliasWorld.raycast(aliasBody,[0,-1,0],.93,new C.Vec3(x,1.5,z));
    assert.ok(!sample||sample.body!==aliasSupport,'the other eight probes miss the replacement Box proxy');
  }
  const aliasOriginal=aliasBody.position.y;
  aliasBody.position.y=aliasHit.point[1]+.6;aliasBody.aabbNeedsUpdate=true;
  assert.equal(aliasWorld.overlaps(aliasBody,aliasSupport),true,'the unsafe Box-proxy snap overlaps the wedge by 5.5 cm');
  aliasBody.position.y=aliasOriginal;aliasBody.aabbNeedsUpdate=true;
  assert.equal(aliasWorld.tryStepDown(aliasBody),false,'a registered Box cannot swap in an unregistered convex proxy');
  assert.equal(aliasBody.position.y,aliasOriginal,'a Box-proxy rejection preserves the controller transform');
  aliasWorld.dispose();

  const mutateWorld=new World({gravity:0}),mutateBody=mutateWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const mutateSupport=mutateWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  Object.assign(mutateSupport.shapes[0].convexPolyhedronRepresentation,narrowConvexWedge(C));
  mutateSupport.aabbNeedsUpdate=true;mutateWorld.raw.broadphase.dirty=true;
  const mutateHit=mutateWorld.raycast(mutateBody,[0,-1,0],.93);
  assert.ok(mutateHit&&mutateHit.body===mutateSupport&&mutateHit.shapeIndex===0&&Math.abs(mutateHit.point[1]-.745)<1e-6,'the center ray hits the in-place-mutated registered Box convex proxy');
  for(const x of [-.25,0,.25])for(const z of [-.25,0,.25])if(x!==0||z!==0){
    const sample=mutateWorld.raycast(mutateBody,[0,-1,0],.93,new C.Vec3(x,1.5,z));
    assert.ok(!sample||sample.body!==mutateSupport,'the other eight probes miss the in-place-mutated Box proxy');
  }
  const mutateOriginal=mutateBody.position.y;
  mutateBody.position.y=mutateHit.point[1]+.6;mutateBody.aabbNeedsUpdate=true;
  assert.equal(mutateWorld.overlaps(mutateBody,mutateSupport),true,'the unsafe in-place proxy mutation snap overlaps by 5.5 cm');
  mutateBody.position.y=mutateOriginal;mutateBody.aabbNeedsUpdate=true;
  assert.equal(mutateWorld.tryStepDown(mutateBody),false,'in-place proxy geometry changes invalidate registered Box provenance');
  assert.equal(mutateBody.position.y,mutateOriginal,'an in-place proxy mutation rejection preserves the controller transform');
  mutateWorld.dispose();

  const extentWorld=new World({gravity:0}),extentBody=extentWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const extentSupport=extentWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  extentSupport.shapes[0].halfExtents.y=.5;
  extentSupport.aabbNeedsUpdate=true;extentWorld.raw.broadphase.dirty=true;
  const extentHit=extentWorld.raycast(extentBody,[0,-1,0],.93);
  assert.ok(extentHit&&extentHit.body===extentSupport&&Math.abs(extentHit.point[1]-.6)<1e-6,'the unchanged Box proxy still reports the original top after its half extent is enlarged');
  const extentOriginal=extentBody.position.y;
  extentBody.position.y=extentHit.point[1]+.6;extentBody.aabbNeedsUpdate=true;
  assert.equal(extentWorld.overlaps(extentBody,extentSupport),true,'the unsafe ray-derived placement overlaps the enlarged Box by 40 cm');
  extentBody.position.y=extentOriginal;extentBody.aabbNeedsUpdate=true;
  assert.equal(extentWorld.tryStepDown(extentBody),false,'captured Box half extents are checked independently of the proxy geometry');
  assert.equal(extentBody.position.y,extentOriginal,'a half-extent mutation rejection preserves the controller transform');
  extentWorld.dispose();

  const axesWorld=new World({gravity:0}),axesBody=axesWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const axesSupport=axesWorld.add({...dynamic,kind:'static'},at(0,.5),{x:1,y:.1,z:1});
  axesSupport.shapes[0].convexPolyhedronRepresentation.uniqueAxes=new Array(67);
  assert.equal(axesWorld.tryStepDown(axesBody),false,'oversized nested convex axis arrays reject before snapshot traversal');
  assert.equal(axesBody.position.y,1.5,'a convex geometry bounds rejection preserves the controller transform');
  axesWorld.dispose();

  const groundWorld=new World({gravity:0}),groundBody=groundWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const ground=groundWorld.raw.bodies[0],shapeRotation=new C.Quaternion();
  shapeRotation.setFromAxisAngle(new C.Vec3(1,0,0),Math.PI/2);
  ground.addShape(narrowConvexWedge(C),new C.Vec3(0,0,.5),shapeRotation);
  ground.aabbNeedsUpdate=true;groundWorld.raw.broadphase.dirty=true;
  const groundHit=groundWorld.raycast(groundBody,[0,-1,0],.93);
  assert.ok(groundHit&&groundHit.body===ground&&groundHit.shapeIndex===1&&Math.abs(groundHit.point[1]-.745)<1e-6,'the center ray hits the unregistered shape added to the exact engine ground');
  const groundOriginal=groundBody.position.y;
  assert.equal(groundWorld.tryStepDown(groundBody),false,'the engine-ground exception does not accept unregistered appended shapes');
  assert.equal(groundBody.position.y,groundOriginal,'an appended-ground-shape rejection preserves the controller transform');
  groundWorld.dispose();

  const shiftedGroundWorld=new World({gravity:0,extent:{rx:2,rz:2}}),shiftedGroundBody=shiftedGroundWorld.add({...dynamic,mass:7},at(0,1.5),{x:.25,y:.6,z:.25},true);
  const shiftedGround=shiftedGroundWorld.raw.bodies[0],shiftedGroundShape=shiftedGround.shapes[0];
  for(const vertex of shiftedGroundShape.vertices)vertex.y+=.7;
  shiftedGroundShape.updateBoundingSphereRadius();shiftedGround.updateBoundingRadius();
  shiftedGround.aabbNeedsUpdate=true;shiftedGroundWorld.raw.broadphase.dirty=true;
  const shiftedGroundHit=shiftedGroundWorld.raycast(shiftedGroundBody,[0,-1,0],.93);
  assert.ok(shiftedGroundHit&&shiftedGroundHit.body===shiftedGround&&Math.abs(shiftedGroundHit.point[1]-.7)<1e-6,'the exact engine-ground hull now raycasts at its in-place-mutated y=.7 surface');
  const shiftedGroundOriginal=shiftedGroundBody.position.y;
  assert.equal(shiftedGroundWorld.tryStepDown(shiftedGroundBody),false,'captured engine-ground convex geometry is checked before a valid-looking step-down');
  assert.equal(shiftedGroundBody.position.y,shiftedGroundOriginal,'an engine-ground geometry mutation rejection preserves the controller transform');
  shiftedGroundWorld.dispose();
});

test('navigation path planning locks a dynamic NPC body and routes around a wall without mutating it',()=>{
  const world=new World({gravity:0}),controller=world.add({...dynamic,kind:'dynamic'},at(0,.5),{x:.25,y:.5,z:.25});
  world.add({...dynamic,kind:'static'},at(2,.5),{x:.3,y:.5,z:1});
  const original=controller.position.toArray(),path=world.findNavigationPath(controller,[4,.5,0],{halfHeight:.5});
  assert.ok(Array.isArray(path)&&path.length>2,'a route contains intermediate waypoints');
  assert.deepEqual(path[0],original,'the route starts at the controller');
  assert.deepEqual(path.at(-1),[4,.5,0],'the route ends over the requested ground point');
  assert.ok(path.some(point=>Math.abs(point[2])>1),'the route passes around the wall');
  assert.deepEqual(controller.position.toArray(),original,'planning restores the live body position');
  world.lockNavigationBody(controller);
  assert.equal(controller.material.friction,0,'the navigation motor is not cancelled by authored floor friction');
  const blocked=world.findNavigationPath(controller,[2,.5,0],{halfHeight:.5});
  assert.equal(blocked,null,'a destination inside a solid obstacle has no path');
  assert.equal(world.findNavigationPath(controller,[4,64,0],{halfHeight:.5}),null,'the requested body-center Y must match the supported goal height');
  assert.deepEqual(controller.position.toArray(),original,'a failed plan also restores the live body');
  world.stopNavigationDrive(controller);
  assert.equal(controller.material.friction,dynamic.friction,'authored friction returns when navigation stops');
  world.dispose();
});

test('support detection compares velocity at contact points on rotating supports',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),half,true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,0),half);
  body.velocity.y=2;
  const contact={bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(1,0)};
  world.raw.contacts=[contact];
  assert.equal(world.isSupported(body),false,'upward separation from a stationary support is airborne');
  assert.equal(world.supportVelocity(body),null,'an upward-separating contact has no support motion');
  support.angularVelocity.z=2;
  assert.equal(world.isSupported(body),true,'matching upward velocity at a rotating support contact remains supported');
  assert.deepEqual(world.supportVelocity(body),{x:0,y:2,z:0},'support motion includes angular velocity at the contact point');
  world.dispose();
});

test('descending kinematic support fallback refreshes stale controller AABB after contact loss',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.555),half,true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,.5),half);
  support.velocity.y=-3;
  body.position.y=1.53;body.aabbNeedsUpdate=true;
  world.raw.contacts=[];
  const hit=world.raycast(body,[0,-1,0],.55);
  assert.ok(hit&&hit.body===support,'the current controller is 3 cm above the descending registered support');
  assert.ok(body.aabb.lowerBound.y-hit.point[1]>.04,'the cached pre-integration AABB overstates the real gap by the controller displacement');
  assert.equal(world.supportVelocity(body),null,'a lost contact does not activate the proximity fallback for an airborne controller');
  assert.deepEqual(world.supportVelocity(body,true),{x:0,y:-3,z:0},'a previously grounded controller recovers a real in-range support from the refreshed AABB');
  assert.equal(body.aabbNeedsUpdate,true,'a query restores the controller AABB dirty flag');
  world.dispose();
});

test('nearby grounded kinematic support fallback retains rising and tangential velocity',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,1.555),half,true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,.5),half);
  support.velocity.set(1.25,2,-.5);
  body.position.y=1.53;body.aabbNeedsUpdate=true;world.raw.contacts=[];
  const hit=world.raycast(body,[0,-1,0],.55);
  assert.ok(hit&&hit.body===support,'the controller remains inside the verified support tolerance after contact loss');
  assert.equal(world.supportVelocity(body),null,'proximity alone does not attach an airborne controller');
  assert.deepEqual(world.supportVelocity(body,true),{x:1.25,y:2,z:-.5},'the previously grounded controller retains the complete point velocity while contact equations are absent');
  world.dispose();
});

test('descending kinematic support fallback accepts a continuous diagonal ramp from one close corner',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,1),{x:3,y:.1,z:3});
  support.quaternion.setFromEuler(12*Math.PI/180,0,12*Math.PI/180);support.aabbNeedsUpdate=true;
  body.computeAABB();
  const corner=world.raycast(body,[0,-1,0],4,new window.CANNON.Vec3(body.aabb.upperBound.x,body.position.y,body.aabb.lowerBound.z));
  assert.ok(corner&&corner.body===support,'the high corner sees the registered ramp');
  body.position.y+=corner.point[1]-body.aabb.lowerBound.y;body.aabbNeedsUpdate=true;
  support.velocity.y=-1;world.raw.contacts=[];
  assert.deepEqual(world.supportVelocity(body,true),{x:0,y:-1,z:0},'a continuous support across the footprint remains valid even if only its high corner is close');
  world.dispose();
});

test('descending kinematic support fallback ignores an isolated close footprint corner',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'kinematic'},at(.17,1,-.17),{x:.12,y:.1,z:.12});
  support.quaternion.setFromEuler(12*Math.PI/180,0,12*Math.PI/180);support.aabbNeedsUpdate=true;
  body.computeAABB();
  const corner=world.raycast(body,[0,-1,0],4,new window.CANNON.Vec3(body.aabb.upperBound.x,body.position.y,body.aabb.lowerBound.z));
  assert.ok(corner&&corner.body===support,'only the high controller corner sees the small registered support');
  body.position.y+=corner.point[1]-body.aabb.lowerBound.y;body.aabbNeedsUpdate=true;
  support.velocity.y=-1;world.raw.contacts=[];
  assert.equal(world.supportVelocity(body,true),null,'an isolated corner cannot keep a controller grounded after it leaves the support footprint');
  world.dispose();
});

test('descending kinematic support fallback ignores a centered isolated footprint hit',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),{x:.25,y:.6,z:.25},true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,1),{x:.12,y:.1,z:.12});
  body.computeAABB();
  const center=world.raycast(body,[0,-1,0],4,new window.CANNON.Vec3(body.position.x,body.position.y,body.position.z));
  assert.ok(center&&center.body===support,'only the centered footprint sample sees the small registered support');
  body.position.y+=center.point[1]-body.aabb.lowerBound.y;body.aabbNeedsUpdate=true;
  support.velocity.y=-1;world.raw.contacts=[];
  assert.equal(world.supportVelocity(body,true),null,'a centered ray alone cannot bypass footprint coverage after contact loss');
  world.dispose();
});

test('support motion averages contact-point velocity across contacts on one moving body',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),half,true);
  const support=world.add({...dynamic,kind:'kinematic'},at(0,0),half);
  support.angularVelocity.y=2;
  world.raw.contacts=[
    {bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(0,0,.5)},
    {bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(0,0,1.5)}
  ];
  assert.deepEqual(world.supportVelocity(body),{x:2,y:0,z:0},'use the mean contact-patch velocity instead of selecting the fastest point');
  world.raw.contacts=[
    {bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(0,0,-1)},
    {bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(0,0,1)}
  ];
  assert.deepEqual(world.supportVelocity(body),{x:0,y:0,z:0},'a symmetric patch keeps its zero mean instead of falling back to one rotating point');
  world.dispose();
});

test('support motion prefers a moving support when a static floor shares the contact set',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),half,true);
  const platform=world.add({...dynamic,kind:'kinematic'},at(0,0),half);
  platform.velocity.x=1.25;
  const ground=world.raw.bodies[0];
  world.raw.contacts=[
    {bi:body,bj:ground,ni:at(0,-1),ri:at(0,0),rj:at(0,0)},
    {bi:body,bj:platform,ni:at(0,-1),ri:at(0,0),rj:at(0,0)}
  ];
  assert.equal(world.isSupported(body),true);
  assert.deepEqual(world.supportVelocity(body),{x:1.25,y:0,z:0});
  world.dispose();
});

test('support motion averages contact-point velocity across distinct moving supports',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),half,true);
  const first=world.add({...dynamic,kind:'kinematic'},at(-.5,0),half),second=world.add({...dynamic,kind:'kinematic'},at(.5,0),half),ground=world.raw.bodies[0];
  first.velocity.x=2;second.velocity.x=.5;
  const contact=(support)=>({bi:body,bj:support,ni:at(0,-1),ri:at(0,0),rj:at(0,0)});
  world.raw.contacts=[contact(ground),contact(first),contact(first),contact(second)];
  assert.deepEqual(world.supportVelocity(body),{x:1.5,y:0,z:0},'moving support contacts are weighted by contact count and static contacts are excluded');
  first.velocity.x=1;second.velocity.x=-1;
  world.raw.contacts=[contact(first),contact(second)];
  assert.deepEqual(world.supportVelocity(body),{x:0,y:0,z:0},'opposing moving supports keep their zero mean rather than selecting one body');
  assert.equal(world.isSupported(body),true,'a zero mean does not discard valid moving contacts');
  world.dispose();
});

test('support detection accepts the 60-degree limit and rejects steeper contacts',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:7},at(0,2),half,true);
  const ground=world.raw.bodies[0];
  const contactAt=degrees=>({bi:body,bj:ground,ni:at(-Math.sin(degrees*Math.PI/180),-Math.cos(degrees*Math.PI/180),0),ri:at(0,0),rj:at(0,0)});
  world.raw.contacts=[contactAt(60)];
  assert.equal(world.isSupported(body),true,'60-degree contact is at the supported-normal boundary');
  world.raw.contacts=[contactAt(61)];
  assert.equal(world.isSupported(body),false,'a contact steeper than 60 degrees is not support');
  world.dispose();
});

test('world impulse changes dynamic linear velocity at its center and rejects invalid bodies or values',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:2},at(0,2),half);
  world.applyImpulse(body,[4,0,0]);
  assert.ok(Math.abs(body.velocity.x-2)<1e-9);
  assert.ok(Math.abs(body.angularVelocity.length())<1e-9,'center impulse adds no angular velocity');
  const staticBody=world.add({...dynamic,kind:'static'},at(4,2),half);
  assert.throws(()=>world.applyImpulse(staticBody,[1,0,0]),/동적 강체/);
  assert.throws(()=>world.applyImpulse(body,[101,0,0]),/-100~100/);
  assert.throws(()=>world.applyImpulse(body,[0,NaN,0]),/-100~100/);
  assert.ok(Math.abs(body.velocity.x-2)<1e-9,'rejected impulse leaves velocity unchanged');
  world.dispose();
});

test('world impulse wakes a sleeping dynamic rigid body so the impulse takes effect',()=>{
  const world=new World({gravity:0});
  const body=world.add(dynamic,at(0,2),half);
  body.sleep();
  assert.equal(body.sleepState,window.CANNON.Body.SLEEPING);
  world.applyImpulse(body,[4,0,0]);
  simulate(world,30);
  assert.equal(body.sleepState,window.CANNON.Body.AWAKE);
  assert.ok(body.position.x>.1,'sleeping body moved to x='+body.position.x);
  world.dispose();
});

test('minimum-mass maximum impulse stays within the collision substep budget and does not tunnel',()=>{
  const world=new World({gravity:0});
  const wall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0,size:[.02,10,10]},at(0,5),{x:.01,y:5,z:5});
  const ball=world.add({kind:'dynamic',shape:'sphere',mass:.1,friction:0,bounce:0,size:[.05,.05,.05]},at(-.2,5),{x:.025,y:.025,z:.025});
  const unconstrainedSpeed=Math.hypot(100/.1,100/.1,100/.1);
  const unconstrainedSubsteps=Math.ceil(4*unconstrainedSpeed*window.VibePhysics.fixedStep/.05);
  assert.ok(unconstrainedSubsteps>128,'the raw impulse would exceed the microstep budget: '+unconstrainedSubsteps);

  world.applyImpulse(ball,[100,100,100]);
  assert.deepEqual(ball.velocity.toArray(),[100,100,100],
    'the unbounded 1000 m/s per-axis launch is capped at the public movement bound');
  assert.ok([ball.velocity.x,ball.velocity.y,ball.velocity.z].every(value=>Math.abs(value)<=100),
    'the resulting velocity is clamped to the existing per-axis movement bound: '+ball.velocity.toArray());
  let hit=false;
  world.advance(window.VibePhysics.fixedStep,undefined,()=>{
    hit=world.contactsForStep().some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);
  });
  const substeps=Math.round(window.VibePhysics.fixedStep/world.raw.dt);
  assert.ok(substeps>1&&substeps<=128,'the bounded impulse fits the collision microstep budget: '+substeps);
  assert.equal(substeps,116,'the maximum per-axis launch stays below the 128-step cap with the minimum-size sphere');
  assert.ok(hit,'the minimum-size sphere retained contact while crossing the thin wall');
  assert.ok(ball.position.x<wall.position.x+.035,'the sphere did not tunnel through the wall: x='+ball.position.x);
  world.dispose();
});

test('impulse budget is rechecked after later same-tick velocity, spin, and force actions',()=>{
  const world=new World({gravity:2000});
  const wall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0,size:[.02,10,10]},at(0,5),{x:.01,y:5,z:5});
  const ball=world.add({kind:'dynamic',shape:'sphere',mass:.1,friction:0,bounce:0,size:[.05,.05,.05]},at(-.2,5),{x:.025,y:.025,z:.025});
  const fixedStep=window.VibePhysics.fixedStep;
  const unboundedSpeed=Math.hypot(100,100,100)+Math.hypot(720,720,720)*Math.PI/180*ball.boundingRadius+
    (Math.hypot(100,100,100)/ball.mass+2000)*fixedStep;
  const unboundedSubsteps=Math.ceil(4*unboundedSpeed*fixedStep/.05);
  assert.ok(unboundedSubsteps>128,'later same-tick actions would exceed the microstep budget: '+unboundedSubsteps);

  let hit=false;
  world.advance(fixedStep,()=>{
    world.applyImpulse(ball,[100,100,100]);
    world.setLinearVelocity(ball,[100,100,100]);
    world.setAngularVelocity(ball,[720,720,720]);
    world.applyForce(ball,[100,100,100]);
  },()=>{
    hit=world.contactsForStep().some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);
  });
  const substeps=Math.round(fixedStep/world.raw.dt);
  assert.equal(substeps,127,'the final pre-solver state uses the reserved one-step margin: '+substeps);
  assert.ok(hit,'the thin-wall contact survives the ordered update actions');
  assert.ok(ball.position.x<wall.position.x+.035,'later same-tick actions do not make the sphere tunnel: x='+ball.position.x);
  world.dispose();
});

test('checkpoint preserves an impulse budget queued by post-physics actions',()=>{
  const world=new World({gravity:2000});
  const wallSpec={kind:'static',shape:'box',mass:1,friction:0,bounce:0,size:[.02,10,10]};
  const ballSpec={kind:'dynamic',shape:'sphere',mass:.1,friction:0,bounce:0,size:[.05,.05,.05]};
  const wall=world.add(wallSpec,at(0,5),{x:.01,y:5,z:5});
  const ball=world.add(ballSpec,at(-.2,5),{x:.025,y:.025,z:.025});
  const fixedStep=window.VibePhysics.fixedStep;
  world.advance(fixedStep,undefined,()=>{
    world.applyImpulse(ball,[100,100,100]);
    world.setLinearVelocity(ball,[100,100,100]);
    world.setAngularVelocity(ball,[720,720,720]);
    world.applyForce(ball,[100,100,100]);
  });

  const ids=['wall','ball'];
  const bodies=[wall,ball],specs=[wallSpec,ballSpec],halves=[{x:.01,y:5,z:5},{x:.025,y:.025,z:.025}];
  const sourceRefs=new Map(ids.map(actorId=>[actorId,{session:'source',levelId:'room',actorId,generation:0}]));
  const targetRefs=new Map([...sourceRefs].map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=world.captureCheckpoint({bodies:bodies.map((body,index)=>({body,ref:sourceRefs.get(ids[index])}))});
  const saved=globalThis.VibeCheckpointCodec.decode(checkpoint);
  assert.equal(saved.bodies.find(body=>body.key.kind==='actor'&&body.key.ref.actorId==='ball').pendingImpulseLimit,true,
    'a post-physics impulse remains queued when the world is captured between frames');
  const actors={
    exists:ref=>[...targetRefs.values()].some(value=>value.actorId===ref.actorId&&value.session===ref.session&&value.levelId===ref.levelId&&value.generation===ref.generation),
    reference:id=>targetRefs.get(id),isActive:()=>true
  };
  const identity={sourceSession:'source',classifyReference:ref=>sourceRefs.has(ref.actorId)&&ref.session==='source'?'live':'foreign',remapReference:ref=>targetRefs.get(ref.actorId)};
  const bindings=bodies.map((body,index)=>({ref:targetRefs.get(ids[index]),spec:specs[index],half:halves[index],shapeMatrix:null,fixedRotation:false,attachedExpected:true}));
  const restored=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:2000,extent:null,bindings,actors,identity});
  const restoredWall=restored.bodyByActorID.get('wall');
  const restoredBall=restored.bodyByActorID.get('ball');
  assert.ok(restoredWall&&restoredBall);
  const previousSaved=globalThis.VibeCheckpointCodec.decode(checkpoint);
  previousSaved.abi=previousSaved.abi.replace('checkpoint-3/','checkpoint-2/');
  for(const body of previousSaved.bodies)delete body.pendingStepDownUnsafe;
  const previousCheckpoint=globalThis.VibeCheckpointCodec.encode(previousSaved);
  const previousRestored=window.VibePhysics.prepareCheckpoint({checkpoint:previousCheckpoint,gravity:2000,extent:null,bindings,actors,identity});
  const previousWall=previousRestored.bodyByActorID.get('wall');
  const previousBall=previousRestored.bodyByActorID.get('ball');
  assert.ok(previousWall&&previousBall,'a version-2 physics checkpoint remains readable');
  const legacySaved=globalThis.VibeCheckpointCodec.decode(checkpoint);
  legacySaved.abi=legacySaved.abi.replace('checkpoint-3/','checkpoint-1/');
  for(const body of legacySaved.bodies){delete body.pendingImpulseLimit;delete body.pendingStepDownUnsafe;}
  const legacyCheckpoint=globalThis.VibeCheckpointCodec.encode(legacySaved);
  const legacyRestored=window.VibePhysics.prepareCheckpoint({checkpoint:legacyCheckpoint,gravity:2000,extent:null,bindings,actors,identity});
  const legacyWall=legacyRestored.bodyByActorID.get('wall');
  const legacyBall=legacyRestored.bodyByActorID.get('ball');
  assert.ok(legacyWall&&legacyBall,'a version-1 physics checkpoint remains readable');

  const step=(target,targetWall,body)=>{
    let hit=false;
    target.advance(fixedStep,()=>{
      target.setLinearVelocity(body,[100,100,100]);
      target.setAngularVelocity(body,[720,720,720]);
      target.applyForce(body,[100,100,100]);
    },()=>{hit=target.contactsForStep().some(contact=>contact.bi===targetWall&&contact.bj===body||contact.bi===body&&contact.bj===targetWall);});
    return {substeps:Math.round(fixedStep/target.raw.dt),hit};
  };
  const originalResult=step(world,wall,ball),restoredResult=step(restored.world,restoredWall,restoredBall),previousResult=step(previousRestored.world,previousWall,previousBall),legacyResult=step(legacyRestored.world,legacyWall,legacyBall);
  assert.equal(originalResult.substeps,restoredResult.substeps,'restoration keeps the queued final pre-solver limiter');
  assert.equal(originalResult.substeps,previousResult.substeps,'version-2 checkpoints keep their pending impulse limiter');
  assert.equal(originalResult.substeps,legacyResult.substeps,'legacy checkpoints receive a safe first restored solver step');
  assert.equal(originalResult.substeps,127,'the solver hard cap is not hiding an unapplied impulse limiter');
  assert.ok(originalResult.substeps<128&&restoredResult.substeps<128&&previousResult.substeps<128&&legacyResult.substeps<128);
  assert.equal(originalResult.hit,true,'the original thin-wall contact survives');
  assert.equal(restoredResult.hit,true,'the restored thin-wall contact survives');
  assert.equal(previousResult.hit,true,'the version-2 restored thin-wall contact survives');
  assert.equal(legacyResult.hit,true,'the legacy-restored thin-wall contact survives');
  assert.ok(ball.position.x<wall.position.x+.035,'the original sphere does not tunnel');
  assert.ok(restoredBall.position.x<restoredWall.position.x+.035,'the restored sphere does not tunnel');
  assert.ok(previousBall.position.x<previousWall.position.x+.035,'the version-2 restored sphere does not tunnel');
  assert.ok(legacyBall.position.x<legacyWall.position.x+.035,'the legacy-restored sphere does not tunnel');
  legacyRestored.world.dispose();previousRestored.world.dispose();restored.world.dispose();world.dispose();
});

test('pending impulse budget survives a detached solver tick and reactivation',()=>{
  const world=new World({gravity:2000});
  const wall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0,size:[.02,10,10]},at(0,5),{x:.01,y:5,z:5});
  const ball=world.add({kind:'dynamic',shape:'sphere',mass:.1,friction:0,bounce:0,size:[.05,.05,.05]},at(-.2,5),{x:.025,y:.025,z:.025});
  const fixedStep=window.VibePhysics.fixedStep;
  world.applyImpulse(ball,[100,100,100]);
  world.setLinearVelocity(ball,[100,100,100]);
  world.setAngularVelocity(ball,[720,720,720]);
  world.applyForce(ball,[100,100,100]);
  world.detach(ball);
  world.advance(fixedStep);
  const refs={wall:{session:'source',levelId:'room',actorId:'wall',generation:0},ball:{session:'source',levelId:'room',actorId:'ball',generation:0}};
  const betweenFrames=world.captureCheckpoint({bodies:[{body:wall,ref:refs.wall},{body:ball,ref:refs.ball}]});
  const saved=globalThis.VibeCheckpointCodec.decode(betweenFrames);
  assert.equal(saved.bodies.find(body=>body.key.kind==='actor'&&body.key.ref.actorId==='ball').pendingImpulseLimit,true,
    'a detached dynamic body retains its queued recheck');

  let hit=false;
  world.advance(fixedStep,()=>{
    world.attach(ball);
    world.setLinearVelocity(ball,[100,100,100]);
    world.setAngularVelocity(ball,[720,720,720]);
    world.applyForce(ball,[100,100,100]);
  },()=>{hit=world.contactsForStep().some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);});
  const substeps=Math.round(fixedStep/world.raw.dt);
  assert.equal(substeps,127,'the retained limiter runs after reactivation and later actions');
  assert.ok(hit,'reactivation preserves thin-wall contact');
  assert.ok(ball.position.x<wall.position.x+.035,'reactivation does not lose the collision budget and tunnel');
  world.dispose();
});

test('destroy and discard remove pending impulse markers without breaking rollback',()=>{
  const world=new World({gravity:0});
  const first=world.add(dynamic,at(0,2),half),firstRef={session:'source',levelId:'room',actorId:'first',generation:0};
  world.applyImpulse(first,[100,0,0]);
  const receipt=world.commitChange(world.prepareChange({destroy:[first]}));
  world.rollbackChange(receipt);
  const restored=world.captureCheckpoint({bodies:[{body:first,ref:firstRef}]});
  assert.equal(globalThis.VibeCheckpointCodec.decode(restored).bodies.find(body=>body.key.kind==='actor').pendingImpulseLimit,true,
    'rollback restores the pending limiter with the body');
  world.destroy(first);
  assert.doesNotThrow(()=>world.captureCheckpoint({bodies:[]}),'destroy clears the pending limiter marker');

  const second=world.add(dynamic,at(4,2),half);
  world.applyImpulse(second,[100,0,0]);world.detach(second);world.discard(second);
  assert.doesNotThrow(()=>world.captureCheckpoint({bodies:[]}),'discard clears the pending limiter marker');
  world.dispose();
});

test('world force is central, bounded, wakes sleepers, and acts for one fixed step',()=>{
  const world=new World({gravity:0});
  const body=world.add({...dynamic,mass:2},at(0,2),half);
  const fixed=world.add({...dynamic,kind:'static'},at(4,2),half);
  const kinematic=world.add({...dynamic,kind:'kinematic'},at(8,2),half);
  body.sleep();
  world.applyForce(body,[4,0,0]);
  assert.equal(body.sleepState,window.CANNON.Body.AWAKE);
  assert.deepEqual(body.force.toArray(),[4,0,0]);
  assert.deepEqual(body.torque.toArray(),[0,0,0],'center force adds no torque');
  world.advance(window.VibePhysics.fixedStep);
  assert.ok(Math.abs(body.velocity.x-4/2*window.VibePhysics.fixedStep)<1e-9);
  assert.deepEqual(body.force.toArray(),[0,0,0],'the solver clears a force after the step');
  assert.throws(()=>world.applyForce(fixed,[1,0,0]),/동적 강체/);
  assert.throws(()=>world.applyForce(kinematic,[1,0,0]),/동적 강체/);
  for(const value of [[101,0,0],[0,NaN,0],[0,0,Infinity]])assert.throws(()=>world.applyForce(body,value),/-100~100 N/);
  world.dispose();
});

test('world linear velocity sets a bounded dynamic velocity, wakes sleepers, and preserves angular velocity',()=>{
  const world=new World({gravity:0});
  const body=world.add(dynamic,at(0,2),half);
  const fixed=world.add({...dynamic,kind:'static'},at(4,2),half);
  const kinematic=world.add({...dynamic,kind:'kinematic'},at(8,2),half);
  body.sleep();body.angularVelocity.set(0,0,2);
  world.setLinearVelocity(body,[3,0,-2]);
  assert.equal(body.sleepState,window.CANNON.Body.AWAKE);
  assert.deepEqual(body.velocity.toArray(),[3,0,-2]);
  assert.deepEqual(body.angularVelocity.toArray(),[0,0,2]);
  assert.throws(()=>world.setLinearVelocity(fixed,[1,0,0]),/동적 강체/);
  assert.throws(()=>world.setLinearVelocity(kinematic,[1,0,0]),/동적 강체/);
  for(const value of [[101,0,0],[0,NaN,0],[0,0,Infinity]])assert.throws(()=>world.setLinearVelocity(body,value),/-100~100/);
  assert.deepEqual(body.velocity.toArray(),[3,0,-2],'rejected velocity leaves the body unchanged');
  simulate(world,30);
  assert.ok(body.position.x>.1&&body.position.z<-.1,'set linear velocity moved the sleeping body');
  world.dispose();
});

test('world angular velocity converts bounded degrees per second, wakes sleepers, and preserves linear velocity',()=>{
  const world=new World({gravity:0});
  const body=world.add(dynamic,at(0,2),half);
  const fixed=world.add({...dynamic,kind:'static'},at(4,2),half);
  const kinematic=world.add({...dynamic,kind:'kinematic'},at(8,2),half);
  body.sleep();body.velocity.set(3,0,-2);
  world.setAngularVelocity(body,[0,90,-180]);
  assert.equal(body.sleepState,window.CANNON.Body.AWAKE);
  assert.deepEqual(body.angularVelocity.toArray(),[0,Math.PI/2,-Math.PI]);
  assert.deepEqual(body.velocity.toArray(),[3,0,-2]);
  assert.throws(()=>world.setAngularVelocity(fixed,[1,0,0]),/동적 강체/);
  assert.throws(()=>world.setAngularVelocity(kinematic,[1,0,0]),/동적 강체/);
  for(const value of [[721,0,0],[0,NaN,0],[0,0,Infinity]])assert.throws(()=>world.setAngularVelocity(body,value),/-720~720/);
  assert.deepEqual(body.angularVelocity.toArray(),[0,Math.PI/2,-Math.PI],'rejected values leave angular velocity unchanged');
  world.dispose();
});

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

test('fast dynamic and controller collisions retain contacts across render cadences',()=>{
  function run(renderHz){
    const world=new World({gravity:0});
    const wall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0},at(0,2),{x:.05,y:1,z:1});
    const ball=world.add({kind:'dynamic',shape:'sphere',mass:1,friction:0,bounce:0},at(-.5,2),{x:.2,y:.2,z:.2});
    const controllerWall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0},at(10,2),{x:.05,y:1,z:1});
    const player=world.add({kind:'dynamic',shape:'box',mass:7,friction:0,bounce:0},at(9.5,2),{x:.25,y:.6,z:.25},true);
    world.setLinearVelocity(ball,[100,0,0]);world.setLinearVelocity(player,[100,0,0]);
    let hit=false,controllerHit=false,transientHit=false;
    for(let frame=0;frame<renderHz/30;frame++)world.advance(1/renderHz,undefined,()=>{
      const contacts=world.contactsForStep();
      const ballHit=contacts.some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);
      const playerHit=contacts.some(contact=>contact.bi===controllerWall&&contact.bj===player||contact.bi===player&&contact.bj===controllerWall);
      hit||=ballHit;controllerHit||=playerHit;
      if(ballHit&&!world.raw.contacts.some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall))transientHit=true;
    });
    const result={x:ball.position.x,vx:ball.velocity.x,hit,transientHit,rawContacts:world.raw.contacts.length,playerX:player.position.x,playerVx:player.velocity.x,controllerHit};
    world.dispose();return result;
  }
  const at30=run(30),at60=run(60),at120=run(120);
  for(const result of [at30,at60,at120]){
    assert.ok(result.hit,'the impact is retained even when the final solver substep has separated');
    assert.ok(result.transientHit,'the target contact appears in the same logical-tick union while absent from final raw contacts');
    assert.ok(result.controllerHit,'the fixed-rotation controller body also retains transient collision contacts');
    assert.ok(result.x<.25,'the sphere did not tunnel through the wall: x='+result.x);
    assert.ok(result.playerX<10.3,'the controller did not tunnel through the wall: x='+result.playerX);
    assert.equal(result.rawContacts,0,'transient event contacts do not replace final support contacts');
  }
  for(const result of [at60,at120]){
    assert.ok(Math.abs(result.x-at30.x)<1e-9,'position is independent of render cadence');
    assert.ok(Math.abs(result.vx-at30.vx)<1e-9,'velocity is independent of render cadence');
    assert.ok(Math.abs(result.playerX-at30.playerX)<1e-9,'controller position is independent of render cadence');
    assert.ok(Math.abs(result.playerVx-at30.playerVx)<1e-9,'controller velocity is independent of render cadence');
  }
});

test('maximum bounded velocity at minimum collider size stays within the collision substep budget',()=>{
  const world=new World({gravity:0});
  const wall=world.add({kind:'static',shape:'box',mass:1,friction:0,bounce:0,size:[.02,4,4]},at(0,2),{x:.01,y:2,z:2});
  const ball=world.add({kind:'dynamic',shape:'sphere',mass:.1,friction:0,bounce:0,size:[.05,.05,.05]},at(-.2,2),{x:.025,y:.025,z:.025});
  world.setLinearVelocity(ball,[100,100,100]);
  let hit=false;world.advance(window.VibePhysics.fixedStep,undefined,()=>{hit=world.contactsForStep().some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);});
  const substeps=Math.round(window.VibePhysics.fixedStep/world.raw.dt);
  assert.ok(substeps>1&&substeps<=128,'bounded velocity and minimum collider fit the solver budget: '+substeps);
  assert.ok(hit,'the minimum-size sphere retained contact during its solver microsteps');
  assert.ok(ball.position.x<.035,'the sphere did not tunnel through the thin wall: x='+ball.position.x);
  world.dispose();
});

test('collision microsteps preserve one-tick forces and checkpoint restoration',()=>{
  const wallSpec={kind:'static',shape:'box',mass:1,friction:0,bounce:0},wallHalf={x:.05,y:1,z:1};
  const ballSpec={kind:'dynamic',shape:'sphere',mass:1,friction:0,bounce:0},ballHalf={x:.2,y:.2,z:.2};
  const pusherSpec={kind:'dynamic',shape:'box',mass:2,friction:0,bounce:0},pusherHalf={x:.2,y:.2,z:.2};
  const world=new World({gravity:0});
  const wall=world.add(wallSpec,at(0,2),wallHalf),ball=world.add(ballSpec,at(-.5,2),ballHalf),pusher=world.add(pusherSpec,at(10,2),pusherHalf);
  world.setLinearVelocity(ball,[100,0,0]);world.applyForce(pusher,[100,0,0]);
  let hit=false;
  world.advance(window.VibePhysics.fixedStep,undefined,()=>{hit=world.contactsForStep().some(contact=>contact.bi===wall&&contact.bj===ball||contact.bi===ball&&contact.bj===wall);});
  assert.ok(hit);assert.ok(ball.position.x<.25,'the high-speed ball stopped at the wall');
  assert.ok(pusher.velocity.x>.4&&pusher.velocity.x<.43,'force acts for one logical 120Hz tick across all solver substeps: '+pusher.velocity.x);

  const ids=['wall','ball','pusher'],bodies=[wall,ball,pusher],specs=[wallSpec,ballSpec,pusherSpec],halves=[wallHalf,ballHalf,pusherHalf];
  const sourceRefs=new Map(ids.map(actorId=>[actorId,{session:'source',levelId:'room',actorId,generation:0}]));
  const targetRefs=new Map([...sourceRefs].map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=world.captureCheckpoint({bodies:bodies.map((body,index)=>({body,ref:sourceRefs.get(ids[index])}))});
  const clock=globalThis.VibeCheckpointCodec.decode(checkpoint).clocks;
  assert.ok(clock.dt>0&&clock.dt<window.VibePhysics.fixedStep,'checkpoint records the solver interval used for the collision');
  const actors={
    exists:ref=>[...targetRefs.values()].some(value=>value.actorId===ref.actorId&&value.session===ref.session&&value.levelId===ref.levelId&&value.generation===ref.generation),
    reference:id=>targetRefs.get(id),isActive:()=>true
  };
  const identity={sourceSession:'source',classifyReference:ref=>sourceRefs.has(ref.actorId)&&ref.session==='source'?'live':'foreign',remapReference:ref=>targetRefs.get(ref.actorId)};
  const bindings=bodies.map((body,index)=>({ref:targetRefs.get(ids[index]),spec:specs[index],half:halves[index],shapeMatrix:null,fixedRotation:false,attachedExpected:true}));
  const restored=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:0,extent:null,bindings,actors,identity});
  assert.equal(restored.world.raw.dt,world.raw.dt);
  world.advance(window.VibePhysics.fixedStep);restored.world.advance(window.VibePhysics.fixedStep);
  for(const [left,right] of [[wall,restored.bodyByActorID.get('wall')],[ball,restored.bodyByActorID.get('ball')],[pusher,restored.bodyByActorID.get('pusher')]]){
    for(const field of ['position','velocity'])left[field].toArray().forEach((value,index)=>assert.ok(Math.abs(value-right[field].toArray()[index])<1e-9,field+' differs after checkpoint restore'));
  }
  restored.world.dispose();world.dispose();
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

test('kinematic colliders follow authored fixed-step transforms and push dynamic bodies',()=>{
  const w=new World({gravity:0});
  const rail=w.add({...dynamic,kind:'kinematic'},at(-1.2,1),half);
  const crate=w.add(dynamic,at(-.05,1),half);
  assert.equal(rail.type,window.CANNON.Body.KINEMATIC);assert.equal(rail.mass,0);assert.equal(rail.allowSleep,false);
  for(let i=0;i<120;i++)w.advance(1/120,()=>w.driveKinematic(rail,[rail.position.x+2/120,1,0],[0,0,0,1]));
  assert.ok(crate.position.x>.5,'kinematic collider velocity transfers contact impulse to the dynamic body');
  assert.ok(rail.position.x>.7);
  const angle=.12,target=[0,Math.sin(angle/2),0,Math.cos(angle/2)];
  w.advance(1/120,()=>w.driveKinematic(rail,rail.position.toArray(),target));
  assert.ok(Math.abs(rail.quaternion.w-Math.cos(angle/2))<1e-5,'kinematic angular velocity follows the authored shortest-arc rotation');
  assert.throws(()=>w.driveKinematic(crate,[0,1,0],[0,0,0,1]),/키네마틱/);
  w.dispose();
});

test('kinematic collider checkpoint restores into a fresh physics world',()=>{
  const sourceWorld=new World({gravity:0});
  const rail=sourceWorld.add({...dynamic,kind:'kinematic'},at(-1,1),half);
  const crate=sourceWorld.add(dynamic,at(-.05,1),half);
  sourceWorld.advance(1/120,()=>sourceWorld.driveKinematic(rail,[-.8,1,0],[0,0,0,1]));
  const sourceRefs=new Map([
    ['rail',{session:'source',levelId:'room',actorId:'rail',generation:0}],
    ['crate',{session:'source',levelId:'room',actorId:'crate',generation:0}]
  ]);
  const targetRefs=new Map([...sourceRefs].map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=sourceWorld.captureCheckpoint({bodies:[{body:rail,ref:sourceRefs.get('rail')},{body:crate,ref:sourceRefs.get('crate')}]});
  const actors={
    exists:ref=>[...targetRefs.values()].some(value=>value.actorId===ref.actorId&&value.session===ref.session&&value.levelId===ref.levelId&&value.generation===ref.generation),
    reference:id=>targetRefs.get(id),isActive:()=>true
  };
  const identity={sourceSession:'source',classifyReference:ref=>sourceRefs.has(ref.actorId)&&ref.session==='source'?'live':'foreign',remapReference:ref=>targetRefs.get(ref.actorId)};
  const bindings=[
    {ref:targetRefs.get('rail'),spec:{...dynamic,kind:'kinematic'},half,shapeMatrix:null,fixedRotation:false,attachedExpected:true},
    {ref:targetRefs.get('crate'),spec:dynamic,half,shapeMatrix:null,fixedRotation:false,attachedExpected:true}
  ];
  const prepared=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:0,extent:null,bindings,actors,identity});
  const restored=prepared.world,restoredRail=prepared.bodyByActorID.get('rail');
  assert.ok(restoredRail);assert.equal(restoredRail.type,window.CANNON.Body.KINEMATIC);
  const restoredCrate=prepared.bodyByActorID.get('crate');
  sourceWorld.advance(1/120);restored.advance(1/120);
  for(const [left,right] of [[rail,restoredRail],[crate,restoredCrate]]){
    for(const field of ['position','velocity','angularVelocity']){
      left[field].toArray().forEach((value,index)=>assert.ok(Math.abs(value-right[field].toArray()[index])<1e-7,`${field}[${index}] differs after restore`));
    }
  }
  restored.dispose();sourceWorld.dispose();
});

test('compound collider child contacts retain shape ordinals across fresh-world restore and affine cooking',()=>{
  const sourceWorld=new World({gravity:0}),small={x:.2,y:.2,z:.2};
  const composite={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,parts:[{shape:'sphere',size:[.6,.6,.6],offset:[1.5,0,0],rotation:[0,30,0]}]};
  const target={kind:'static',shape:'box',mass:1,friction:.5,bounce:0};
  const compoundBody=sourceWorld.add(composite,at(0,2),small),targetBody=sourceWorld.add(target,at(1.8,2),{x:.4,y:.4,z:.4});
  assert.equal(compoundBody.shapes.length,2);assert.deepEqual(compoundBody.shapeOffsets[1].toArray(),[1.5,0,0]);
  assert.notDeepEqual(compoundBody.shapeOrientations[1].toArray(),[0,0,0,1]);
  sourceWorld.advance(1/120);
  assert.ok(sourceWorld.raw.contacts.some(e=>e.bi===compoundBody&&e.si===compoundBody.shapes[1]||e.bj===compoundBody&&e.sj===compoundBody.shapes[1]),'the added sphere generated a real contact');
  const refs=new Map([
    ['composite',{session:'source',levelId:'room',actorId:'composite',generation:0}],
    ['target',{session:'source',levelId:'room',actorId:'target',generation:0}]
  ]),targetRefs=new Map([...refs].map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=sourceWorld.captureCheckpoint({bodies:[{body:compoundBody,ref:refs.get('composite')},{body:targetBody,ref:refs.get('target')}]});
  const saved=globalThis.VibeCheckpointCodec.decode(checkpoint);
  assert.ok(saved.contacts.some(e=>e.shapeA.body.kind==='actor'&&e.shapeA.body.ref.actorId==='composite'&&e.shapeA.ordinal===1||e.shapeB.body.kind==='actor'&&e.shapeB.body.ref.actorId==='composite'&&e.shapeB.ordinal===1),'checkpoint records the contacting child shape');
  const actors={exists:ref=>targetRefs.has(ref.actorId)&&targetRefs.get(ref.actorId).session===ref.session,reference:id=>targetRefs.get(id),isActive:()=>true};
  const identity={sourceSession:'source',classifyReference:ref=>refs.has(ref.actorId)&&ref.session==='source'?'live':'foreign',remapReference:ref=>targetRefs.get(ref.actorId)};
  const bindings=[
    {ref:targetRefs.get('composite'),spec:composite,half:small,shapeMatrix:null,fixedRotation:false,attachedExpected:true},
    {ref:targetRefs.get('target'),spec:target,half:{x:.4,y:.4,z:.4},shapeMatrix:null,fixedRotation:false,attachedExpected:true}
  ];
  const restored=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:0,extent:null,bindings,actors,identity});
  const restoredCompound=restored.bodyByActorID.get('composite');
  assert.equal(restoredCompound.shapes.length,2);assert.ok(restored.world.raw.contacts.some(e=>e.si===restoredCompound.shapes[1]||e.sj===restoredCompound.shapes[1]));
  sourceWorld.advance(1/120);restored.world.advance(1/120);
  for(const field of ['position','velocity'])compoundBody[field].toArray().forEach((value,index)=>assert.ok(Math.abs(value-restoredCompound[field].toArray()[index])<1e-7,`${field}[${index}] differs after restore`));
  restored.world.dispose();sourceWorld.dispose();

  const matrix=window.VibeTransforms.local({x:0,y:0,z:0,scale:1,rotation:[0,35,0],scale3:[2,1,.5]}),affineWorld=new World({gravity:0});
  const affine=affineWorld.prepareAffine(composite,at(3,2,-4),small,matrix);
  const expected=window.VibeTransforms.vector(matrix,[1.5,0,0]);
  affine.shapeOffsets[1].toArray().forEach((value,index)=>assert.ok(Math.abs(value-expected[index])<1e-9,`affine child offset ${index} differs`));
  affineWorld.discard(affine);affineWorld.dispose();
});

test('static mesh checkpoint cooks the same source model in a fresh physics world',()=>{
  const sourceWorld=new World(),model={vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]};
  const mesh={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[4,.1,4],mesh:model};
  const ball={kind:'dynamic',shape:'sphere',mass:1,friction:.5,bounce:0,size:[.5,.5,.5]};
  const ground=sourceWorld.add(mesh,at(0,.5),{x:2,y:.05,z:2}),crate=sourceWorld.add(ball,at(0,2),{x:.25,y:.25,z:.25}),box=sourceWorld.add(dynamic,at(1,2),{x:.25,y:.25,z:.25});
  simulate(sourceWorld,240,1/120);
  assert.ok(Math.abs(crate.position.y-.75)<.06);assert.ok(Math.abs(box.position.y-.76)<.06);
  const sourceRefs=new Map([
    ['ground',{session:'source',levelId:'room',actorId:'ground',generation:0}],
    ['crate',{session:'source',levelId:'room',actorId:'crate',generation:0}],
    ['box',{session:'source',levelId:'room',actorId:'box',generation:0}]
  ]),targetRefs=new Map([...sourceRefs].map(([id,ref])=>[id,{...ref,session:'target'}]));
  const checkpoint=sourceWorld.captureCheckpoint({bodies:[{body:ground,ref:sourceRefs.get('ground')},{body:crate,ref:sourceRefs.get('crate')},{body:box,ref:sourceRefs.get('box')}]});
  const actors={exists:ref=>[...targetRefs.values()].some(value=>value.actorId===ref.actorId&&value.session===ref.session),reference:id=>targetRefs.get(id),isActive:()=>true};
  const identity={sourceSession:'source',classifyReference:ref=>sourceRefs.has(ref.actorId)&&ref.session==='source'?'live':'foreign',remapReference:ref=>targetRefs.get(ref.actorId)};
  const bindings=[
    {ref:targetRefs.get('ground'),spec:mesh,half:{x:2,y:.05,z:2},shapeMatrix:null,fixedRotation:false,attachedExpected:true},
    {ref:targetRefs.get('crate'),spec:ball,half:{x:.25,y:.25,z:.25},shapeMatrix:null,fixedRotation:false,attachedExpected:true},
    {ref:targetRefs.get('box'),spec:dynamic,half:{x:.25,y:.25,z:.25},shapeMatrix:null,fixedRotation:false,attachedExpected:true}
  ];
  const prepared=window.VibePhysics.prepareCheckpoint({checkpoint,gravity:9.81,extent:null,bindings,actors,identity});
  const restored=prepared.world,restoredGround=prepared.bodyByActorID.get('ground'),restoredCrate=prepared.bodyByActorID.get('crate'),restoredBox=prepared.bodyByActorID.get('box');
  assert.ok(restoredGround.shapes[0] instanceof window.CANNON.Trimesh);
  sourceWorld.advance(1/120);restored.advance(1/120);
  for(const field of ['position','velocity','angularVelocity'])crate[field].toArray().forEach((value,index)=>assert.ok(Math.abs(value-restoredCrate[field].toArray()[index])<1e-7,`${field}[${index}] differs after restore`));
  for(const field of ['position','velocity','angularVelocity'])box[field].toArray().forEach((value,index)=>assert.ok(Math.abs(value-restoredBox[field].toArray()[index])<1e-7,`box ${field}[${index}] differs after restore`));
  restored.dispose();sourceWorld.dispose();
});

test('static mesh overlaps use triangle intersections across coplanar and transformed meshes',()=>{
  const world=new World({gravity:0});
  const horizontal={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,2,2],mesh:{
    vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]
  }};
  const base=world.add(horizontal,at(0,3),half),coplanar=world.add(horizontal,at(0,3),half),crossing=world.add(horizontal,at(0,3),half),separate=world.add(horizontal,at(3,3),half);
  const lower=world.add({...horizontal,mesh:{vertices:[-1,0,-1,1,0,-1,-1,0,1],indices:[0,1,2]}},at(8,3),half);
  const upper=world.add({...horizontal,mesh:{vertices:[-1,0,-1,1,0,1,.6,0,.6,1,0,.6,.6,0,1],indices:[2,3,4]}},at(8,3),half);
  const laterTriangle={vertices:[-.9,0,-.9,-.8,0,-.9,-.9,0,-.8,.5,0,.5,.9,0,.5,.5,0,.9,-1,0,-1,1,0,1],indices:[0,1,2,3,4,5]};
  const laterA=world.add({...horizontal,mesh:laterTriangle},at(12,3),half),laterB=world.add({...horizontal,mesh:{...laterTriangle,indices:[3,4,5]}},at(12,3),half);
  crossing.quaternion.setFromAxisAngle(new window.CANNON.Vec3(1,0,0),Math.PI/2);crossing.aabbNeedsUpdate=true;
  const bodies=[base,coplanar,crossing,separate,lower,upper,laterA,laterB];
  const before={positions:bodies.map(body=>body.position.toArray()),rotations:bodies.map(body=>body.quaternion.toArray()),
    contacts:world.raw.contacts.slice(),friction:world.raw.frictionEquations.slice(),broadphaseDirty:world.raw.broadphase.dirty,bodies:world.raw.bodies.slice()};
  assert.equal(world.overlaps(base,coplanar),true,'coplanar triangle surfaces intersect');
  assert.equal(world.overlaps(base,crossing),true,'rotated triangle surfaces intersect in world space');
  assert.equal(world.overlaps(crossing,base),true,'the mesh surface query is independent of argument order');
  assert.equal(world.overlaps(base,separate),false,'separated surfaces do not overlap');
  assert.equal(world.overlaps(lower,upper),false,'overlapping triangle bounds do not count as a surface intersection');
  assert.equal(world.overlaps(laterA,laterB),true,'a later source triangle remains queryable after earlier nonmatching bounds');
  assert.deepEqual(bodies.map(body=>body.position.toArray()),before.positions);
  assert.deepEqual(bodies.map(body=>body.quaternion.toArray()),before.rotations);
  assert.deepEqual(world.raw.contacts,before.contacts);assert.deepEqual(world.raw.frictionEquations,before.friction);
  assert.deepEqual(world.raw.bodies,before.bodies);assert.equal(world.raw.broadphase.dirty,before.broadphaseDirty);
  world.dispose();
});

test('static mesh overlaps skip accepted degenerate faces before BVH candidate work',()=>{
  const world=new World({gravity:0}),mesh={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,2,2],mesh:{
    vertices:[-1,-1,-1,1,1,1,0,0,0],indices:Array(8192*3).fill(0)
  }};
  const first=world.add(mesh,at(0,3),half),second=world.add(mesh,at(0,3),half),started=performance.now();
  assert.equal(world.overlaps(first,second),false);
  assert.ok(performance.now()-started<2000,'8192 degenerate faces must not stall the synchronous query');
  world.dispose();
});

test('static mesh overlaps deduplicate repeated nondegenerate surfaces before candidate work',()=>{
  const world=new World({gravity:0}),indices=[];
  for(let i=0;i<8192;i++)indices.push(...(i%2?[2,1,0]:[0,1,2]));
  const mesh={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,2,2],mesh:{
    vertices:[-1,-1,1,1,-1,-1,-1,1,-1],indices
  }};
  const first=world.add(mesh,at(0,3),half),second=world.add(mesh,at(.1,3.1,.1),half),started=performance.now();
  assert.equal(world.overlaps(first,second),false,'parallel repeated surfaces remain separated');
  assert.ok(performance.now()-started<2000,'8192 repeated nondegenerate faces must not trigger a quadratic synchronous query');
  world.dispose();
});

test('static mesh overlaps prune separated unique faces whose AABBs all overlap',()=>{
  const world=new World({gravity:0}),vertices=[],indices=[];
  const centers=[[-1,-1,1],[1,-1,-1],[-1,1,-1]];
  for(const [cx,cy,cz] of centers)for(let i=0;i<64;i++){
    const x=(i%8-3.5)*.001,y=(Math.floor(i/8)-3.5)*.001;
    vertices.push(cx+x,cy+y,cz-x-y);
  }
  for(let i=0;i<8192;i++)indices.push(i%64,64+(Math.floor(i/64)%64),128+Math.floor(i/4096));
  const spec={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,2,2],mesh:{vertices,indices}};
  const first=world.add(spec,at(0,3),half),second=world.add(spec,at(.1,3.1,.1),half),started=performance.now();
  assert.equal(world.overlaps(first,second),false,'parallel unique surfaces remain separated despite overlapping triangle bounds');
  assert.ok(performance.now()-started<2000,'8192 unique nondegenerate faces must be pruned by their separating planes');
  world.dispose();
});

test('static mesh overlaps retain near-parallel surfaces that share a contact line',()=>{
  const world=new World({gravity:0}),half={x:10,y:10,z:.025},matrix=[1000,0,0,0,0,1,0,0,0,0,.001,0,0,0,0,1];
  const base={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[20,20,.05]};
  const first=world.addAffine({...base,mesh:{vertices:[-1,-1,-1,1,-1,1,0,1,0],indices:[0,1,2]}},at(0,3),half,matrix);
  const second=world.addAffine({...base,mesh:{vertices:[-1,-1,0,1,-1,0,0,1,0],indices:[0,1,2]}},at(0,3),half,matrix);
  assert.equal(world.overlaps(first,second),true,'planes z=2.5e-9*x and z=0 share a real contact line');
  assert.equal(world.overlaps(second,first),true,'near-parallel contact detection is symmetric');
  world.dispose();
});
