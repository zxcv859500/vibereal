/* Fixed-step, Y-up rigid body simulation. All public coordinates are world units. */
(() => {
  'use strict';

  const STEP = 1 / 120;
  const MAX_FRAME_TIME = 0.15;
  const MAX_BODIES = 256, MAX_OWNED = 512;
  const worlds = new WeakMap();
  const vectors = ['position','previousPosition','initPosition','interpolatedPosition','velocity','initVelocity','angularVelocity','initAngularVelocity','force','torque','vlambda','wlambda','inertia','invInertia','invInertiaSolve'];
  const quaternions = ['quaternion','initQuaternion','interpolatedQuaternion'];
  const scalars = ['index','mass','invMass','invMassSolve','type','fixedRotation','allowSleep','sleepState','timeLastSleepy','_wakeUpAfterNarrowphase','aabbNeedsUpdate','boundingRadius','collisionFilterGroup','collisionFilterMask','collisionResponse'];

  function fail(text) { throw new Error('물리 수명: '+text); }
  function state(world, mutable=true) {
    const s=worlds.get(world);
    if(!s||s.disposed)fail('폐기한 월드입니다.');
    if(mutable&&(s.busy||s.stepping||s.pending))fail('진행 중인 물리 변경을 먼저 완료하세요.');
    return s;
  }
  function owned(world, body, mutable=true) {
    const s=state(world,mutable),entry=s.records.get(body);
    if(!entry||!s.owned.has(body))fail('이 월드가 소유한 살아 있는 본체가 아닙니다.');
    return entry;
  }
  function xyz(value, nonnegative=false) {
    if(!value||!['x','y','z'].every(k=>Number.isFinite(value[k])&&(!nonnegative||value[k]>=0)))fail('유한한 좌표/크기를 확인하세요.');
  }
  function validateSpec(spec, center, half, fixedRotation) {
    xyz(center);xyz(half,true);
    if(!spec||!['static','dynamic'].includes(spec.kind)||!['box','sphere'].includes(spec.shape)||typeof fixedRotation!=='boolean'||
       !Number.isFinite(spec.mass)||(spec.kind==='dynamic'?spec.mass<=0:spec.mass<0)||
       !Number.isFinite(spec.friction)||spec.friction<0||!Number.isFinite(spec.bounce)||spec.bounce<0)fail('강체 재질·모양·질량을 확인하세요.');
  }
  function shape(world,spec,half,matrix) {
    xyz(half,true);
    const C=world.C,sized=[half.x,half.y,half.z].map(n=>spec.size?n:Math.max(.035,n));
    if(sized.some(n=>n<=0||!Number.isFinite(n*n)))fail('충돌체 크기는 유한한 양수여야 합니다.');
    if(!matrix)return spec.shape==='sphere'?new C.Sphere(Math.max(...sized)):new C.Box(new C.Vec3(...sized));
    if(!Array.isArray(matrix)||matrix.length!==16||!Array.from(matrix).every(n=>Number.isFinite(n)&&Math.abs(n)<=1e6)||!globalThis.VibeTransforms)fail('유효한 affine 변환이 필요합니다.');
    const m=matrix,det=m[0]*(m[5]*m[10]-m[9]*m[6])-m[4]*(m[1]*m[10]-m[9]*m[2])+m[8]*(m[1]*m[6]-m[5]*m[2]);
    if(!Number.isFinite(det)||det<1e-12||m[3]!==0||m[7]!==0||m[11]!==0||m[15]!==1)fail('퇴화하지 않은 affine 변환이 필요합니다.');
    if(spec.shape==='sphere'){
      const columns=[0,4,8].map(k=>m.slice(k,k+3));
      const bound=Math.sqrt(Math.max(...columns.map(a=>columns.reduce((sum,b)=>sum+Math.abs(a.reduce((n,v,k)=>n+v*b[k],0)),0))));
      const radius=Math.max(...sized)*bound;
      if(!Number.isFinite(radius*radius))fail('변환한 충돌체가 너무 큽니다.');
      return new C.Sphere(radius);
    }
    if(spec.shape!=='box')fail('지원하지 않는 충돌체 모양입니다.');
    const source=new C.Box(new C.Vec3(...sized)).convexPolyhedronRepresentation;
    const vertices=source.vertices.map(p=>new C.Vec3(...globalThis.VibeTransforms.vector(m,p.toArray())));
    if(vertices.some(p=>!Number.isFinite(p.norm2())))fail('변환한 충돌체가 너무 큽니다.');
    return new C.ConvexPolyhedron(vertices,source.faces.map(face=>face.slice()));
  }
  function bodyCheckpoint(body) {
    const fields={};
    for(const k of [...scalars,'world','material','preStep','postStep','_listeners'])fields[k]=body[k];
    const values={};
    for(const k of [...vectors,...quaternions])if(body[k])values[k]=body[k].toArray();
    for(const k of ['invInertiaWorld','invInertiaWorldSolve'])values[k]=body[k].elements.slice();
    values.aabb=[body.aabb.lowerBound.toArray(),body.aabb.upperBound.toArray()];
    return {fields,values,arrays:['shapes','shapeOffsets','shapeOrientations'].map(k=>[k,body[k],body[k].slice()])};
  }
  function restoreCheckpoint(body, saved) {
    Object.assign(body,saved.fields);
    for(const k of [...vectors,...quaternions])if(saved.values[k])body[k].set(...saved.values[k]);
    for(const k of ['invInertiaWorld','invInertiaWorldSolve'])body[k].elements.splice(0,body[k].elements.length,...saved.values[k]);
    body.aabb.lowerBound.set(...saved.values.aabb[0]);body.aabb.upperBound.set(...saved.values.aabb[1]);
    for(const [key,array,items] of saved.arrays){array.length=0;array.push(...items);body[key]=array;}
  }
  function checkpoint(world) {
    const s=worlds.get(world),raw=world.raw,n=raw.narrowphase;
    const slots=[[raw,'bodies'],[raw,'contacts'],[raw,'frictionEquations'],[raw,'constraints'],[raw.solver,'equations'],[raw.broadphase,'axisList'],
      [raw.collisionMatrix,'matrix'],[raw.collisionMatrixPrevious,'matrix'],[n,'contactPointPool'],[n,'frictionEquationPool'],[n,'result'],[n,'frictionResult']];
    const arrays=new Map();
    for(const [o,k] of slots)if(Array.isArray(o[k])&&!arrays.has(o[k]))arrays.set(o[k],o[k].slice());
    return {slots:slots.map(([o,k])=>[o,k,o[k]]),arrays,bodies:new Map([...new Set([...s.owned,...raw.bodies])].map(b=>[b,bodyCheckpoint(b)])),
      owned:new Set(s.owned),records:new Map([...s.owned].map(b=>[b,{...s.records.get(b)}])),dirty:raw.broadphase.dirty,addEvent:raw.addBodyEvent.body,removeEvent:raw.removeBodyEvent.body};
  }
  function restoreWorld(world,saved) {
    const s=worlds.get(world),raw=world.raw;
    for(const body of raw.bodies)if(!saved.bodies.has(body)){body.world=null;body.index=-1;}
    for(const [o,k,value] of saved.slots)o[k]=value;
    for(const [array,value] of saved.arrays){array.length=value.length;for(let i=0;i<value.length;i++)array[i]=value[i];}
    for(const [body,value] of saved.bodies)restoreCheckpoint(body,value);
    s.owned=new Set(saved.owned);
    for(const [body,record] of saved.records)s.records.set(body,{...record});
    raw.broadphase.dirty=saved.dirty;raw.addBodyEvent.body=saved.addEvent;raw.removeBodyEvent.body=saved.removeEvent;
  }
  function related(value,removed) { return removed.has(value?.bi)||removed.has(value?.bj)||removed.has(value?.bodyA)||removed.has(value?.bodyB); }
  function prune(array,removed) { if(Array.isArray(array))for(let i=array.length-1;i>=0;i--)if(related(array[i],removed))array.splice(i,1); }
  function collisionPairs(raw) {
    const pairs=[];
    for(let i=0;i<raw.bodies.length;i++)for(let j=0;j<i;j++){
      const a=raw.bodies[i],b=raw.bodies[j],current=!!raw.collisionMatrix.get(a,b),previous=!!raw.collisionMatrixPrevious.get(a,b);
      if(current||previous)pairs.push({a,b,current,previous});
    }
    return pairs;
  }
  function cleanMembership(world,removed,pairs) {
    const raw=world.raw,n=raw.narrowphase;
    for(const array of new Set([raw.contacts,raw.frictionEquations,raw.solver.equations,raw.constraints,n.contactPointPool,n.frictionEquationPool,n.result,n.frictionResult]))prune(array,removed);
    for(const matrix of [raw.collisionMatrix,raw.collisionMatrixPrevious]){matrix.setNumObjects(raw.bodies.length);matrix.reset();}
    for(const pair of pairs)if(pair.a.world===raw&&pair.b.world===raw){raw.collisionMatrix.set(pair.a,pair.b,pair.current);raw.collisionMatrixPrevious.set(pair.a,pair.b,pair.previous);}
    if(removed.has(raw.addBodyEvent.body))raw.addBodyEvent.body=null;
    if(removed.has(raw.removeBodyEvent.body))raw.removeBodyEvent.body=null;
    raw.broadphase.dirty=true;
  }
  function wakeNeighbors(world,changed,added) {
    for(const body of world.raw.bodies)if(body.type===world.C.Body.DYNAMIC){
      if(added.has(body)||changed.some(other=>other!==body&&body.position.distanceTo(other.position)<=body.boundingRadius+other.boundingRadius+.02))body.wakeUp();
    }
  }
  function release(body) {
    body.shapes=[];body.shapeOffsets=[];body.shapeOrientations=[];body.material=null;
    body.preStep=null;body.postStep=null;body._listeners={};body.world=null;body.index=-1;
  }

  function islandShape(C, {rx,rz}) {
    const n = 32, points = [], faces = [];
    for (const y of [-0.6,0.6]) {
      for (let i=0; i<n; i++) {
        const angle = i * Math.PI * 2 / n;
        points.push(new C.Vec3(rx * 0.97 * Math.cos(angle), y, rz * 0.97 * Math.sin(angle)));
      }
    }
    const bottom = Array.from({length:n}, (_,i) => i);
    faces.push(bottom, bottom.map(i => 2*n-1-i));
    for (let i=0; i<n; i++) {
      const j = (i+1) % n;
      faces.push([i+n,j+n,j,i]);
    }
    return new C.ConvexPolyhedron(points,faces);
  }

  class World {
    constructor({gravity=9.81, extent=null}={}) {
      const C = window.CANNON;
      if (!C) throw new Error('물리 라이브러리를 불러올 수 없습니다.');
      this.C = C;
      this.raw = new C.World();
      this.raw.gravity.set(0,-gravity,0);
      this.raw.allowSleep = true;
      this.raw.broadphase = new C.SAPBroadphase(this.raw);
      this.raw.solver.iterations = 14;
      this.raw.solver.tolerance = 1e-5;
      this.raw.defaultContactMaterial.contactEquationStiffness = 1e7;
      this.accumulator = 0;
      worlds.set(this,{owned:new Set(),records:new WeakMap(),plans:new WeakMap(),receipts:new WeakMap(),revision:0,busy:false,stepping:false,advancing:false,pending:null,disposed:false});
      const ground = new C.Body({mass:0, material:new C.Material({friction:1,restitution:1})});
      if (extent) {
        ground.addShape(islandShape(C,extent));
        ground.position.y = -0.6;
      } else {
        ground.addShape(new C.Plane());
        ground.quaternion.setFromAxisAngle(new C.Vec3(1,0,0),-Math.PI/2);
      }
      this.raw.addBody(ground);
    }

    prepare(spec, center, half, fixedRotation=false) {
      const s=state(this);
      validateSpec(spec,center,half,fixedRotation);
      if(s.owned.size>=MAX_OWNED)fail('준비·비활성 본체를 포함해 512개까지입니다.');
      const {kind,mass,friction,bounce}=spec;
      const C = this.C;
      const body = new C.Body({
        mass:kind === 'static' ? 0 : mass,
        position:new C.Vec3(center.x,center.y,center.z),
        material:new C.Material({friction,restitution:bounce}),
        fixedRotation, allowSleep:!fixedRotation,
        linearDamping:0.025, angularDamping:0.08
      });
      body.addShape(shape(this,spec,half));
      s.owned.add(body);s.records.set(body,{status:'prepared'});s.revision++;
      return body;
    }

    prepareAffine(spec, center, half, matrix, fixedRotation=false) {
      const body=this.prepare(spec,center,half,fixedRotation);
      try{this.reshapeAffine(body,spec,half,matrix);return body;}
      catch(error){this.discard(body);throw error;}
    }

    add(spec, center, half, fixedRotation=false) {
      const body=this.prepare(spec,center,half,fixedRotation);
      try{this.attach(body);return body;}catch(error){this.discard(body);throw error;}
    }

    addAffine(spec, center, half, matrix, fixedRotation=false) {
      const body=this.prepareAffine(spec,center,half,matrix,fixedRotation);
      try{this.attach(body);return body;}catch(error){this.discard(body);throw error;}
    }

    prepareChange(request={}) {
      if(!request||typeof request!=='object'||Array.isArray(request)||Object.keys(request).some(k=>!['attach','detach','destroy'].includes(k)))fail('물리 변경 형식을 확인하세요.');
      const {attach=[],detach=[],destroy=[]}=request;
      const s=state(this),seen=new Set();
      for(const [kind,list] of Object.entries({attach,detach,destroy})){
        if(!Array.isArray(list)||list.length>MAX_BODIES)fail('변경 본체 목록은 256개까지입니다.');
        for(const body of list){
          const record=owned(this,body);
          if(seen.has(body))fail('본체를 같은 변경에서 두 번 지정했습니다.');seen.add(body);
          if((kind==='attach'&&record.status==='attached')||(kind==='detach'&&record.status!=='attached'))fail('현재 본체 등록 상태와 변경이 다릅니다.');
          if((record.status==='attached')!==(body.world===this.raw)||body.world&&body.world!==this.raw)fail('외부에서 변경된 본체 등록입니다.');
        }
      }
      const removed=[...detach,...destroy].filter(b=>b.world===this.raw);
      const live=this.raw.bodies.filter(b=>s.owned.has(b)).length-removed.length+attach.length;
      if(live>MAX_BODIES)fail('활성 물리 본체는 256개까지입니다.');
      const token=Object.freeze(Object.create(null));
      s.plans.set(token,{attach:attach.slice(),detach:detach.slice(),destroy:destroy.slice(),revision:s.revision,step:this.raw.stepnumber,bodies:this.raw.bodies.slice()});
      return token;
    }

    commitChange(token) {
      const s=state(this),plan=token&&s.plans.get(token);
      if(!plan||plan.revision!==s.revision||plan.step!==this.raw.stepnumber||plan.bodies.length!==this.raw.bodies.length||plan.bodies.some((b,i)=>this.raw.bodies[i]!==b))fail('다른 월드·오래된·이미 사용한 계획입니다.');
      s.plans.delete(token);
      const saved=checkpoint(this),pairs=collisionPairs(this.raw),removed=new Set([...plan.detach,...plan.destroy]);
      s.busy=true;
      try{
        for(const body of removed)if(body.world===this.raw){this.raw.removeBody(body);body.index=-1;}
        for(const body of plan.detach)s.records.set(body,{status:'detached'});
        for(const body of plan.attach){
          const before=bodyCheckpoint(body);
          this.raw.addBody(body);
          // Cannon rewrites initialization/sleep clocks on add. Resuming a
          // detached body preserves motion; its sleep clock resumes now.
          const index=body.index;
          restoreCheckpoint(body,before);body.world=this.raw;body.index=index;body.timeLastSleepy=this.raw.time;
          s.records.set(body,{status:'attached'});
        }
        cleanMembership(this,removed,pairs);
        // Sleeping bodies may have no current contact equations. Removing a
        // support must still wake nearby dynamics; an attached sleeper must
        // recheck supports that could have disappeared during suspension.
        wakeNeighbors(this,[...removed,...plan.attach],new Set(plan.attach));
        for(const body of plan.destroy){release(body);s.owned.delete(body);s.records.set(body,{status:'destroyed'});}
        s.revision++;
        const receipt=Object.freeze(Object.create(null));
        s.receipts.set(receipt,{saved,revision:s.revision,step:this.raw.stepnumber});s.pending=receipt;
        return receipt;
      }catch(error){restoreWorld(this,saved);s.revision++;throw error;}
      finally{s.busy=false;}
    }

    rollbackChange(receipt) {
      const s=state(this,false),entry=receipt&&s.receipts.get(receipt);
      if(s.busy||s.stepping||s.pending!==receipt||!entry||entry.revision!==s.revision||entry.step!==this.raw.stepnumber)fail('되돌릴 현재 물리 변경이 아닙니다.');
      restoreWorld(this,entry.saved);s.receipts.delete(receipt);s.pending=null;s.revision++;
    }

    finalizeChange(receipt) {
      const s=state(this,false),entry=receipt&&s.receipts.get(receipt);
      if(s.busy||s.stepping||s.pending!==receipt||!entry||entry.revision!==s.revision||entry.step!==this.raw.stepnumber)fail('완료할 현재 물리 변경이 아닙니다.');
      s.receipts.delete(receipt);s.pending=null;
    }

    attach(body) { const receipt=this.commitChange(this.prepareChange({attach:[body]}));this.finalizeChange(receipt);return body; }
    detach(body) { const receipt=this.commitChange(this.prepareChange({detach:[body]}));this.finalizeChange(receipt);return body; }
    destroy(body) { const receipt=this.commitChange(this.prepareChange({destroy:[body]}));this.finalizeChange(receipt); }
    discard(body) {
      const s=state(this),record=owned(this,body);
      if(record.status==='attached'||body.world)fail('등록된 본체는 삭제 변경으로 제거하세요.');
      release(body);s.owned.delete(body);s.records.set(body,{status:'destroyed'});s.revision++;
    }

    isAttached(body) { return owned(this,body,false).status==='attached'&&body.world===this.raw; }

    snapshotBody(body) {
      owned(this,body,false);
      return {position:body.position.toArray(),quaternion:body.quaternion.toArray(),velocity:body.velocity.toArray(),angularVelocity:body.angularVelocity.toArray(),force:body.force.toArray(),torque:body.torque.toArray(),sleepState:body.sleepState,collisionFilterGroup:body.collisionFilterGroup,collisionFilterMask:body.collisionFilterMask,collisionResponse:body.collisionResponse};
    }

    restoreBody(body,value) {
      const s=state(this);owned(this,body);
      const keys=['position','quaternion','velocity','angularVelocity','force','torque','sleepState','collisionFilterGroup','collisionFilterMask','collisionResponse'];
      if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).length!==keys.length||keys.some(k=>!Object.hasOwn(value,k)))fail('물리 상태 형식을 확인하세요.');
      for(const k of keys.slice(0,6))if(!Array.isArray(value[k])||value[k].length!==(k==='quaternion'?4:3)||!Array.from(value[k]).every(Number.isFinite))fail('물리 상태 좌표를 확인하세요.');
      if(Math.abs(Math.hypot(...value.quaternion)-1)>1e-6||![0,1,2].includes(value.sleepState)||!['collisionFilterGroup','collisionFilterMask'].every(k=>Number.isInteger(value[k])&&value[k]>=-2147483648&&value[k]<=2147483647)||typeof value.collisionResponse!=='boolean')fail('물리 상태 회전·수면·충돌 플래그를 확인하세요.');
      for(const k of keys.slice(0,6))body[k].set(...value[k]);
      for(const k of keys.slice(6))body[k]=value[k];
      body.previousPosition.copy(body.position);body.interpolatedPosition.copy(body.position);body.interpolatedQuaternion.copy(body.quaternion);
      body.timeLastSleepy=this.raw.time;body.aabbNeedsUpdate=true;body.updateInertiaWorld(true);this.raw.broadphase.dirty=true;s.revision++;
    }

    reshapeAffine(body,spec,half,matrix) {
      const s=state(this);owned(this,body);
      const next=shape(this,spec,half,matrix),before=bodyCheckpoint(body);
      try{body.shapes=[];body.shapeOffsets=[];body.shapeOrientations=[];body.addShape(next);body.updateMassProperties();body.updateBoundingRadius();body.aabbNeedsUpdate=true;}
      catch(error){restoreCheckpoint(body,before);throw error;}
      if(body.world===this.raw)this.raw.broadphase.dirty=true;
      s.revision++;
    }

    reset(body, center) {
      const s=state(this);owned(this,body);xyz(center);
      body.position.set(center.x,center.y,center.z);
      body.quaternion.set(0,0,0,1);
      body.velocity.setZero();
      body.angularVelocity.setZero();
      body.force.setZero();
      body.torque.setZero();
      body.aabbNeedsUpdate = true;
      body.updateInertiaWorld(true);
      body.wakeUp();
      this.raw.broadphase.dirty=true;s.revision++;
    }

    isSupported(body) {
      if(!body||body.world!==this.raw)return false;
      return this.raw.contacts.some(contact =>
        (contact.bi===body && contact.ni.y < -0.5) ||
        (contact.bj===body && contact.ni.y > 0.5));
    }

    drive(body, vx, vz, dt) {
      const s=state(this);owned(this,body);
      if(!Number.isFinite(vx)||!Number.isFinite(vz)||!Number.isFinite(dt)||dt<0)fail('유효한 이동 입력이 필요합니다.');
      // A bounded motor allows heavier obstacles to resist a player pushing them.
      const dx = vx-body.velocity.x, dz = vz-body.velocity.z;
      const delta = Math.min(1, 40*dt/(Math.hypot(dx,dz) || 1));
      body.velocity.x += dx*delta;
      body.velocity.z += dz*delta;
      s.revision++;
    }

    advance(elapsed, before, after) {
      const s=state(this);
      if(s.advancing)fail('물리 프레임을 중첩 실행할 수 없습니다.');
      if (!Number.isFinite(elapsed) || elapsed<=0) return;
      s.advancing=true;
      try{
        this.accumulator += Math.min(elapsed, MAX_FRAME_TIME);
        while (this.accumulator >= STEP-1e-12) {
          state(this);
          this.accumulator = Math.max(0,this.accumulator-STEP);
          const proceed=before?.(STEP);
          state(this); // A before-step callback must finish its transaction.
          if (proceed===false) { this.accumulator=0; break; }
          s.stepping=true;
          try{this.raw.step(STEP);}finally{s.stepping=false;s.revision++;}
          after?.(STEP);
        }
      }finally{s.advancing=false;}
    }

    dispose() {
      const s=worlds.get(this);
      if(s.disposed)return;
      state(this);
      const bodies=new Set([...s.owned,...this.raw.bodies]),saved=checkpoint(this);
      s.busy=true;
      try{
        for(const body of this.raw.bodies.slice())this.raw.removeBody(body);
        cleanMembership(this,bodies,[]);
        for(const body of bodies)release(body);
        s.owned.clear();s.disposed=true;this.accumulator=0;s.revision++;
      }catch(error){restoreWorld(this,saved);throw error;}
      finally{s.busy=false;}
    }
  }

  window.VibePhysics = {World, fixedStep:STEP, limits:Object.freeze({activeBodies:MAX_BODIES,ownedBodies:MAX_OWNED})};
})();
