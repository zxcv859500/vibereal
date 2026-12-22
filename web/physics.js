/* Fixed-step, Y-up rigid body simulation. All public coordinates are world units. */
(() => {
  'use strict';

  const STEP = 1 / 120;
  const MAX_FRAME_TIME = 0.15;
  const CONTROLLER_STEP_HEIGHT = 0.3;
  const CONTROLLER_STEP_DOWN_MAX_SURFACE_VARIATION = 0.001;
  const CONTROLLER_STEP_DOWN_MAX_RAMP_VARIATION = 0.15;
  const CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y = Math.cos(15 * Math.PI / 180);
  const CONTROLLER_STEP_DOWN_MAX_KINEMATIC_TRAVEL = 0.025;
  const CONTROLLER_STEP_DOWN_MESH_MAX_CANDIDATES = 512;
  const CONTROLLER_STEP_DOWN_MESH_CLEARANCE = 1e-4;
  const CONTROLLER_STEP_DOWN_MAX_MESH_PRECISION = 1e-4;
  const CONTROLLER_STEP_RESOLUTION = 0.02;
  const CONTROLLER_STEP_SUPPORT_TOLERANCE = 0.04;
  const CONTROLLER_STEP_SUPPORT_PENETRATION_TOLERANCE = 0.005;
  const CONTROLLER_STEP_HEIGHT_EPSILON = 1e-5;
  const MAX_COLLISION_SUBSTEPS = 128;
  const MAX_LINEAR_VELOCITY = 100;
  const MAX_BODIES = 256, MAX_OWNED = 512, MAX_COLLIDER_SHAPES = 8;
  const worlds = new WeakMap();
  const patchedNarrowphases = new WeakSet();
  const trimeshPrisms = new WeakMap();
  const vectors = ['position','previousPosition','initPosition','interpolatedPosition','velocity','initVelocity','angularVelocity','initAngularVelocity','force','torque','vlambda','wlambda','inertia','invInertia','invInertiaSolve'];
  const quaternions = ['quaternion','initQuaternion','interpolatedQuaternion'];
  const scalars = ['index','mass','invMass','invMassSolve','type','fixedRotation','allowSleep','sleepState','timeLastSleepy','_wakeUpAfterNarrowphase','aabbNeedsUpdate','boundingRadius','collisionFilterGroup','collisionFilterMask','collisionResponse'];
  const checkpointABI='vibe-physics-checkpoint-3/cannon-54e8b646e97daef2cff3c7af99fcd0fe768dc74e7d46498f68a869c7dc9dc906';
  const previousCheckpointABI='vibe-physics-checkpoint-2/cannon-54e8b646e97daef2cff3c7af99fcd0fe768dc74e7d46498f68a869c7dc9dc906';
  const legacyCheckpointABI='vibe-physics-checkpoint-1/cannon-54e8b646e97daef2cff3c7af99fcd0fe768dc74e7d46498f68a869c7dc9dc906';
  const checkpointState=['index','mass','invMass','invMassSolve','type','fixedRotation','allowSleep','linearDamping','angularDamping','sleepSpeedLimit','sleepTimeLimit','sleepState','timeLastSleepy','wakeAfterNarrowphase','aabbNeedsUpdate','boundingRadius','collisionFilterGroup','collisionFilterMask','collisionResponse','friction','restitution'];
  const checkpointConstants=['mass','invMass','type','fixedRotation','allowSleep','linearDamping','angularDamping','sleepSpeedLimit','sleepTimeLimit','boundingRadius','friction','restitution'];
  const checkpointMatrices=['invInertiaWorld','invInertiaWorldSolve'];
  const checkpointID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/;
  const checkpointGround='@ground';

  function cpFail(text){throw new Error('Physics checkpoint: '+text);}
  function cpObject(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))cpFail('plain data object required');
    const keys=Reflect.ownKeys(value);
    if(required.some(k=>!Object.hasOwn(value,k))||keys.some(k=>typeof k!=='string'||!required.includes(k)&&!optional.includes(k)))cpFail('exact data fields required');
    for(const key of keys){const d=Object.getOwnPropertyDescriptor(value,key);if(!d.enumerable||!Object.hasOwn(d,'value'))cpFail('data properties required');}
    return value;
  }
  function cpList(value,max,min=0,optional=[]){
    if(!Array.isArray(value)||Object.getPrototypeOf(value)!==Array.prototype||value.length<min||value.length>max)cpFail('bounded dense array required');
    const keys=Reflect.ownKeys(value),optionalCount=optional.filter(key=>Object.hasOwn(value,key)).length;
    if(keys.length!==value.length+1+optionalCount)cpFail('bounded dense array required');
    for(const key of keys){
      if(key==='length')continue;
      const descriptor=Object.getOwnPropertyDescriptor(value,key),index=typeof key==='string'?Number(key):NaN;
      const denseIndex=Number.isSafeInteger(index)&&index>=0&&index<value.length&&String(index)===key;
      if(!descriptor||!descriptor.enumerable||!Object.hasOwn(descriptor,'value')||!denseIndex&&!optional.includes(key))cpFail('bounded array properties required');
    }
    for(let i=0;i<value.length;i++){const d=Object.getOwnPropertyDescriptor(value,String(i));if(!d||!d.enumerable||!Object.hasOwn(d,'value'))cpFail('dense data array required');}
    return value;
  }
  function cpNumber(value,min=-Number.MAX_VALUE,max=Number.MAX_VALUE){if(!Number.isFinite(value)||value<min||value>max)cpFail('finite number range');return value;}
  function cpInteger(value,min=0,max=Number.MAX_SAFE_INTEGER){if(!Number.isSafeInteger(value)||Object.is(value,-0)||value<min||value>max)cpFail('safe integer range');return value;}
  function cpBoolean(value){if(typeof value!=='boolean')cpFail('boolean required');return value;}
  function cpVector(value,n){cpList(value,n,n);for(const x of value)cpNumber(x);return value;}
  function cpRef(value){cpObject(value,['session','levelId','actorId','generation']);for(const k of ['session','levelId','actorId'])if(typeof value[k]!=='string'||!checkpointID.test(value[k]))cpFail('actor identifier');cpInteger(value.generation);return {...value};}
  function cpEqual(a,b){
    if(Object.is(a,b))return true;
    if(!a||!b||typeof a!=='object'||typeof b!=='object'||Array.isArray(a)!==Array.isArray(b))return false;
    const keys=Object.keys(a);return keys.length===Object.keys(b).length&&keys.every(k=>Object.hasOwn(b,k)&&cpEqual(a[k],b[k]));
  }
  function cpFreeze(value){if(value&&typeof value==='object'){for(const item of Object.values(value))cpFreeze(item);Object.freeze(value);}return value;}
  function cpSpec(spec){return {kind:spec.kind,shape:spec.shape,mass:spec.mass,friction:spec.friction,bounce:spec.bounce,collisionGroup:spec.collisionGroup??1,collisionMask:spec.collisionMask??-1,explicitSize:!!spec.size,parts:(spec.parts||[]).map(part=>({shape:part.shape,size:part.size.slice(),offset:part.offset.slice(),rotation:(part.rotation||[0,0,0]).slice()}))};}
  function cpOctreeNode(node,root,depth,budget){
    if(!node||depth>8||++budget.nodes>65536||!Array.isArray(node.data)||node.data.length>8192||!Array.isArray(node.children)||node.children.length>8)cpFail('Trimesh octree bounds');
    if(node!==root&&node.root!==root||node===root&&node.root!==null)cpFail('Trimesh octree links');
    return {aabb:[node.aabb.lowerBound.toArray(),node.aabb.upperBound.toArray()],data:node.data.slice(),children:node.children.map(child=>cpOctreeNode(child,root,depth+1,budget))};
  }
  function cpGeometry(shape,C){
    const types=C.Shape.types;
    let convex=null;
    if(shape.type===types.CONVEXPOLYHEDRON){
      const vertices=cpList(shape.vertices,64,4),faces=cpList(shape.faces,66,4),normals=cpList(shape.faceNormals,66,4),edges=cpList(shape.uniqueEdges,192);
      const axes=shape.uniqueAxes===undefined||shape.uniqueAxes===null?null:cpList(shape.uniqueAxes,66);
      const faceLists=faces.map(face=>cpList(face,64,3,['connectedFaces']));
      for(const face of faceLists)for(const index of face)cpInteger(index,0,vertices.length-1);
      for(let faceIndex=0;faceIndex<faceLists.length;faceIndex++){
        const face=faceLists[faceIndex];
        if(Object.hasOwn(face,'connectedFaces')){
          const connected=cpList(face.connectedFaces,66),expected=[];
          for(let other=0;other<faceLists.length;other++)if(other!==faceIndex&&faceLists[other].some(index=>face.includes(index)))expected.push(other);
          if(!cpEqual(connected,expected))cpFail('convex face adjacency cache');
        }
      }
      convex={vertices,faces,normals,edges,axes};
    }
    const value={type:shape.type,boundingSphereRadius:shape.boundingSphereRadius};
    if(shape.type===types.SPHERE)value.radius=shape.radius;
    else if(shape.type===types.BOX){value.half=shape.halfExtents.toArray();value.convex=cpGeometry(shape.convexPolyhedronRepresentation,C);}
    else if(shape.type===types.CONVEXPOLYHEDRON){value.vertices=convex.vertices.map(v=>v.toArray());value.faces=convex.faces.map(f=>f.slice());value.normals=convex.normals.map(v=>v.toArray());value.edges=convex.edges.map(v=>v.toArray());value.axes=convex.axes?.map(v=>v.toArray())??null;}
    else if(shape.type===types.TRIMESH){
      if(shape.vertices.length>4096*3||shape.indices.length>8192*3||shape.normals.length!==shape.indices.length||shape.edges.length>8192*6)cpFail('Trimesh geometry bounds');
      value.vertices=Array.from(shape.vertices);value.indices=Array.from(shape.indices);value.normals=Array.from(shape.normals);value.edges=Array.from(shape.edges);value.scale=shape.scale.toArray();
      value.tree={maxDepth:shape.tree.maxDepth,node:cpOctreeNode(shape.tree,shape.tree,0,{nodes:0})};
    }
    else if(shape.type!==types.PLANE)cpFail('unsupported shape authority');
    return value;
  }
  function cpConstantValues(body){const value={};for(const k of checkpointConstants)value[k]=k==='friction'?body.material.friction:k==='restitution'?body.material.restitution:body[k];return value;}
  function cpAuthority(body,C){return cpFreeze({constants:cpConstantValues(body),inertia:body.inertia.toArray(),invInertia:body.invInertia.toArray(),geometry:body.shapes.map((shape,index)=>({shape:cpGeometry(shape,C),offset:body.shapeOffsets[index].toArray(),orientation:body.shapeOrientations[index].toArray()}))});}
  function cpInertiaBasis(body){return {position:body.position.toArray(),quaternion:body.quaternion.toArray()};}
  function cpMetadata(body,C,spec,half,fixedRotation,matrix){return cpFreeze({spec:cpSpec(spec),half:[half.x,half.y,half.z],fixedRotation,shapeMatrix:matrix?matrix.slice():null,inertiaBasis:cpInertiaBasis(body),authority:cpAuthority(body,C)});}
  function cpRegisterShape(s,body,shape,C,ordinal){const convexRepresentation=shape instanceof C.Box?shape.convexPolyhedronRepresentation:null,owner={body,ordinal,convexRepresentation};s.shapeOwners.set(shape,owner);if(convexRepresentation)s.shapeOwners.set(convexRepresentation,owner);}
  function cpRegisterBodyShapes(s,body,C){for(let i=0;i<body.shapes.length;i++)cpRegisterShape(s,body,body.shapes[i],C,i);}
  function cpRegisteredShape(s,body,shape,ordinal){
    const owner=s.shapeOwners.get(shape);
    if(owner?.body!==body||owner.ordinal!==ordinal)return false;
    if(!owner.convexRepresentation)return true;
    return shape.convexPolyhedronRepresentation===owner.convexRepresentation&&s.shapeOwners.get(owner.convexRepresentation)===owner;
  }
  function cpShapeOwnership(s,body){
    if(body.shapes.length<1||body.shapes.length>MAX_COLLIDER_SHAPES||body.shapeOffsets.length!==body.shapes.length||body.shapeOrientations.length!==body.shapes.length)return false;
    return body.shapes.every((shape,ordinal)=>cpRegisteredShape(s,body,shape,ordinal));
  }
  function cpMaterial(value){return {friction:value.friction,restitution:value.restitution};}
  function cpDefaultContact(value){const result={};for(const k of ['friction','restitution','contactEquationStiffness','contactEquationRelaxation','frictionEquationStiffness','frictionEquationRelaxation'])result[k]=value[k];return result;}
  function cpNoListeners(body){if(body.preStep!==null||body.postStep!==null||Object.values(body).some(v=>typeof v==='function')||body._listeners&&Object.keys(body._listeners).some(k=>body._listeners[k].length))cpFail('custom body hooks are unsupported');}
  function cpBodyAuthority(body,authority,C){
    cpNoListeners(body);
    if(!(body instanceof C.Body)||body.shapes.length!==authority.geometry.length||body.shapes.length<1||body.shapes.length>MAX_COLLIDER_SHAPES||body.shapeOffsets.length!==body.shapes.length||body.shapeOrientations.length!==body.shapes.length)cpFail('source shape inventory');
    const geometry=body.shapes.map((shape,index)=>({shape:cpGeometry(shape,C),offset:body.shapeOffsets[index].toArray(),orientation:body.shapeOrientations[index].toArray()}));
    if(body.shapes.some(shape=>shape.material!==null||shape.collisionResponse!==true)||!cpEqual(geometry,authority.geometry)||!cpEqual(cpConstantValues(body),authority.constants)||!cpEqual(body.inertia.toArray(),authority.inertia)||!cpEqual(body.invInertia.toArray(),authority.invInertia))cpFail('source-derived body or shape was changed externally');
  }
  function cpConfiguration(world){const s=worlds.get(world),raw=world.raw;return {gravity:s.configuration.gravity,extent:s.configuration.extent,fixedStep:STEP,allowSleep:raw.allowSleep,quatNormalizeSkip:raw.quatNormalizeSkip,quatNormalizeFast:raw.quatNormalizeFast,defaultDT:raw.default_dt,solverIterations:raw.solver.iterations,solverTolerance:raw.solver.tolerance};}
  function cpGuard(world){
    const s=state(world),raw=world.raw,C=world.C,n=raw.narrowphase,b=raw.broadphase;
    if(s.advancing)cpFail('capture during advance');
    if(!(raw instanceof C.World)||!(b instanceof C.SAPBroadphase)||!(raw.solver instanceof C.GSSolver)||!(n instanceof C.Narrowphase)||b.world!==raw||n.world!==raw)cpFail('pinned physics implementation required');
    if(Object.values(raw.solver).some(v=>typeof v==='function')||Object.values(n).some(v=>typeof v==='function')||Object.entries(b).some(([k,v])=>typeof v==='function'&&!['_addBodyHandler','_removeBodyHandler'].includes(k)))cpFail('custom solver/broadphase hooks');
    const attachedJoints=[...s.joints.values()].filter(joint=>joint.active);
    if(raw.constraints.length!==attachedJoints.length||raw.constraints.some(constraint=>!attachedJoints.some(joint=>joint.constraint===constraint))||
      [...s.joints].some(([id,joint])=>joint.id!==id||joint.active!==(joint.bodyA.world===raw&&joint.bodyB.world===raw)||
        !s.owned.has(joint.bodyA)||!s.owned.has(joint.bodyB)||joint.constraint.bodyA!==joint.bodyA||joint.constraint.bodyB!==joint.bodyB||
        joint.constraint.collideConnected!==joint.collideConnected||joint.axisA.length!==3||joint.referenceRelative.length!==4)||
      raw.constraints.some(constraint=>!(constraint instanceof C.HingeConstraint)||!s.owned.has(constraint.bodyA)||!s.owned.has(constraint.bodyB))||
      raw.subsystems.length||raw.materials.length||raw.contactmaterials.length||raw.contactMaterialTable.data.keys.length||Object.keys(raw.contactMaterialTable.data).some(k=>k!=='keys')||raw.solver.equations.length||raw.doProfiling||raw.nextId!==0||n.enableFrictionReduction||Object.values(raw).some(v=>typeof v==='function'))cpFail('unsupported world extensions');
    if(raw.contacts.length>4096||raw.frictionEquations.length>8192)cpFail('bounded contact inventory');
    if(!cpEqual(raw.gravity.toArray(),[0,-s.configuration.gravity,0])||!cpEqual(cpMaterial(raw.defaultMaterial),s.defaultMaterial)||!cpEqual(cpDefaultContact(raw.defaultContactMaterial),s.defaultContact))cpFail('world configuration changed');
    const listeners=raw._listeners;
    if(!listeners||Object.keys(listeners).some(k=>!['addBody','removeBody'].includes(k))||listeners.addBody?.length!==1||listeners.addBody[0]!==b._addBodyHandler||listeners.removeBody?.length!==1||listeners.removeBody[0]!==b._removeBodyHandler)cpFail('custom world hooks are unsupported');
    if(raw.allowSleep!==true||!Object.is(raw.quatNormalizeSkip,0)||raw.quatNormalizeFast!==false||raw.default_dt!==1/60||raw.solver.iterations!==14||raw.solver.tolerance!==1e-5)cpFail('wrapper configuration changed');
    if(raw.bodies.length>MAX_BODIES+1||s.owned.size>MAX_OWNED||new Set(raw.bodies).size!==raw.bodies.length||raw.bodies.filter(body=>body===s.ground).length!==1)cpFail('body inventory');
    for(let i=0;i<raw.bodies.length;i++){const body=raw.bodies[i];if(body.world!==raw||body.index!==i||body!==s.ground&&!s.owned.has(body))cpFail('foreign attached body');}
    for(const body of s.owned){const record=s.records.get(body);if(!record||!['prepared','detached','attached'].includes(record.status)||(record.status==='attached')!==raw.bodies.includes(body)||body.world&&body.world!==raw||!cpShapeOwnership(s,body))cpFail('owned body membership');if(body.collisionFilterGroup!==record.metadata.spec.collisionGroup||body.collisionFilterMask!==record.expectedCollisionMask)cpFail('authored collision filter changed');cpBodyAuthority(body,record.metadata.authority,C);}
    for(const body of s.impulseLimits){const record=s.records.get(body);if(!s.owned.has(body)||!record||record.metadata.spec.kind!=='dynamic'||body.type!==C.Body.DYNAMIC)cpFail('pending impulse limiter body');}
    if(!cpShapeOwnership(s,s.ground)||!cpEqual({position:s.ground.position.toArray(),quaternion:s.ground.quaternion.toArray()},s.groundPlacement))cpFail('reserved ground source shape/placement');cpBodyAuthority(s.ground,s.groundAuthority,C);
    if(b.axisList.length!==raw.bodies.length||new Set(b.axisList).size!==raw.bodies.length||b.axisList.some(body=>!raw.bodies.includes(body)))cpFail('SAP membership');
    if(n.result!==raw.contacts&&n.result.length||n.frictionResult!==raw.frictionEquations&&n.frictionResult.length||n.currentContactMaterial!==null&&n.currentContactMaterial!==raw.defaultContactMaterial)cpFail('narrowphase state');
    for(const equation of n.contactPointPool)if(!(equation instanceof C.ContactEquation)||equation.minForce!==0||equation.maxForce!==1e6)cpFail('unsupported contact pool');
    for(const equation of n.frictionEquationPool)if(!(equation instanceof C.FrictionEquation))cpFail('unsupported friction pool');
    return s;
  }
  function cpKey(key){if(key?.kind==='ground'){cpObject(key,['kind']);return checkpointGround;}cpObject(key,['kind','ref']);if(key.kind!=='actor')cpFail('body key');cpRef(key.ref);return '@actor:'+key.ref.actorId;}
  function cpPairs(matrix,bodies){let digits='',nibble=0,bit=0;for(let i=1;i<bodies.length;i++)for(let j=0;j<i;j++){if(matrix.get(bodies[i],bodies[j]))nibble|=1<<bit;if(++bit===4){digits+=nibble.toString(16);nibble=0;bit=0;}}return digits+(bit?nibble.toString(16):'');}
  function cpPairBits(value,count){const bits=count*(count-1)/2,length=Math.ceil(bits/4);if(typeof value!=='string'||value.length!==length||!/^[0-9a-f]*(?![\s\S])/.test(value)||bits%4&&parseInt(value[value.length-1],16)>=(1<<(bits%4)))cpFail('collision bitset length/padding');return value;}
  function cpInstallPairs(matrix,bodies,value){matrix.setNumObjects(bodies.length);matrix.reset();let bit=0;for(let i=1;i<bodies.length;i++)for(let j=0;j<i;j++,bit++)matrix.set(bodies[i],bodies[j],!!(parseInt(value[Math.floor(bit/4)],16)&(1<<(bit%4))));}
  function cpBody(body,key,membership,matrix,inertiaBasis=null,pendingImpulseLimit=false,pendingStepDownUnsafe=false){
    const v={},q={},m={},state={};
    for(const k of vectors)if(k!=='inertia'||key.kind!=='ground')v[k]=body[k].toArray();
    for(const k of quaternions)q[k]=body[k].toArray();
    for(const k of checkpointMatrices)m[k]=body[k].elements.slice();
    for(const k of checkpointState)state[k]=k==='index'?body.index??null:k==='wakeAfterNarrowphase'?body._wakeUpAfterNarrowphase:k==='friction'?body.material.friction:k==='restitution'?body.material.restitution:body[k];
    return {key,membership,shapeMatrix:matrix,inertiaBasis,pendingImpulseLimit,pendingStepDownUnsafe,vectors:v,quaternions:q,matrices:m,aabb:[body.aabb.lowerBound.toArray(),body.aabb.upperBound.toArray()],state};
  }
  function cpEquation(e,key,contact,C,shapeOwners){
    if(Object.getPrototypeOf(e)!==(contact?C.ContactEquation:C.FrictionEquation).prototype||Object.values(e).some(v=>typeof v==='function'))cpFail('actual unmodified equation instance required');
    const result={a:key(e.bi),b:key(e.bj),enabled:e.enabled,minForce:e.minForce,maxForce:e.maxForce,spook:[e.a,e.b,e.eps],jacobianA:[e.jacobianElementA.spatial.toArray(),e.jacobianElementA.rotational.toArray()],jacobianB:[e.jacobianElementB.spatial.toArray(),e.jacobianElementB.rotational.toArray()],ri:e.ri.toArray(),rj:e.rj.toArray()};
    if(contact){
      // Equal-type convex contacts can retain opposite-owner si/sj, and a later
      // syncAttached reshape can retire those shapes. Before the next step only
      // bi/bj/ni are consumed; narrowphase overwrites si/sj before reading them.
      // Preserve source ownership, while treating retired geometry as scratch.
      const shapeRef=shape=>{const source=shapeOwners.get(shape);if(!source||(source.body!==e.bi&&source.body!==e.bj))cpFail('contact source shape');return {body:key(source.body),ordinal:source.ordinal};};
      Object.assign(result,{shapeA:shapeRef(e.si),shapeB:shapeRef(e.sj),normal:e.ni.toArray(),restitution:e.restitution});
    }
    else result.tangent=e.t.toArray();
    return result;
  }
  function supportedSolverInterval(value){
    if(value===-1)return true;
    for(let steps=1;steps<=MAX_COLLISION_SUBSTEPS;steps++)if(Object.is(value,STEP/steps))return true;
    return false;
  }
  function cpValidate(data){
    cpObject(data,['version','abi','configuration','clocks','bodies','attached','sap','collisions','contacts','friction','narrowphase','events']);if(data.version!==1||![checkpointABI,previousCheckpointABI,legacyCheckpointABI].includes(data.abi))cpFail('version/ABI mismatch');const hasPendingImpulseState=data.abi!==legacyCheckpointABI,hasPendingStepDownState=data.abi===checkpointABI;
    const c=data.configuration;cpObject(c,['gravity','extent','fixedStep','allowSleep','quatNormalizeSkip','quatNormalizeFast','defaultDT','solverIterations','solverTolerance']);cpNumber(c.gravity,0);if(c.extent!==null){cpObject(c.extent,['rx','rz']);cpNumber(c.extent.rx,Number.MIN_VALUE);cpNumber(c.extent.rz,Number.MIN_VALUE);}
    if(c.fixedStep!==STEP||c.allowSleep!==true||!Object.is(c.quatNormalizeSkip,0)||c.quatNormalizeFast!==false||c.defaultDT!==1/60||c.solverIterations!==14||c.solverTolerance!==1e-5)cpFail('configuration mismatch');
    const clock=data.clocks;cpObject(clock,['accumulator','time','stepnumber','dt']);cpNumber(clock.accumulator,0,STEP);if(clock.accumulator>=STEP)cpFail('uncommitted accumulator');cpNumber(clock.time,0);cpInteger(clock.stepnumber);cpNumber(clock.dt,-1,STEP);if(!supportedSolverInterval(clock.dt))cpFail('step interval');
    const bodies=new Map();
    for(const body of cpList(data.bodies,MAX_OWNED+1,1)){
      cpObject(body,['key','membership','shapeMatrix','inertiaBasis',...(hasPendingImpulseState?['pendingImpulseLimit']:[]),...(hasPendingStepDownState?['pendingStepDownUnsafe']:[]),'vectors','quaternions','matrices','aabb','state']);const id=cpKey(body.key),ground=body.key.kind==='ground';const pendingImpulseLimit=hasPendingImpulseState?cpBoolean(body.pendingImpulseLimit):false,pendingStepDownUnsafe=hasPendingStepDownState?cpBoolean(body.pendingStepDownUnsafe):false;if(bodies.has(id))cpFail('duplicate body');bodies.set(id,body);
      if(ground?body.membership!=='ground':!['attached','detached','prepared'].includes(body.membership))cpFail('membership enum');
      if(body.shapeMatrix!==null){cpVector(body.shapeMatrix,16);if(ground)cpFail('ground shape basis');const m=body.shapeMatrix,det=m[0]*(m[5]*m[10]-m[9]*m[6])-m[4]*(m[1]*m[10]-m[9]*m[2])+m[8]*(m[1]*m[6]-m[5]*m[2]);if(m.some(n=>Math.abs(n)>1e6)||m[3]!==0||m[7]!==0||m[11]!==0||m[15]!==1||det<1e-12)cpFail('shape affine basis');}
      if(ground){if(body.inertiaBasis!==null)cpFail('ground inertia is source-derived');}
      else{cpObject(body.inertiaBasis,['position','quaternion']);cpVector(body.inertiaBasis.position,3);cpVector(body.inertiaBasis.quaternion,4);if(Math.abs(Math.hypot(...body.inertiaBasis.quaternion)-1)>1e-6)cpFail('inertia basis quaternion');}
      cpObject(body.vectors,vectors.filter(k=>k!=='inertia'||!ground));for(const v of Object.values(body.vectors))cpVector(v,3);
      cpObject(body.quaternions,quaternions);for(const q of Object.values(body.quaternions)){cpVector(q,4);if(Math.abs(Math.hypot(...q)-1)>1e-6)cpFail('quaternion norm');}
      cpObject(body.matrices,checkpointMatrices);for(const m of Object.values(body.matrices))cpVector(m,9);
      cpList(body.aabb,2,2);for(const a of body.aabb)cpVector(a,3);if(body.aabb[0].some((n,i)=>n>body.aabb[1][i]))cpFail('AABB bounds');
      const s=body.state;cpObject(s,checkpointState);if(s.index!==null)cpInteger(s.index,-1,MAX_BODIES);
      if(ground&&(pendingImpulseLimit||pendingStepDownUnsafe)||!ground&&pendingImpulseLimit&&s.type!==1||pendingStepDownUnsafe&&s.type!==4)cpFail('pending physics limiter association');
      for(const k of ['fixedRotation','allowSleep','wakeAfterNarrowphase','aabbNeedsUpdate','collisionResponse'])cpBoolean(s[k]);
      for(const k of ['mass','invMass','invMassSolve','linearDamping','angularDamping','sleepSpeedLimit','sleepTimeLimit','timeLastSleepy','boundingRadius','friction','restitution'])cpNumber(s[k],0);
      if(!ground){for(const n of body.vectors.inertia)cpNumber(n,0);if(!body.vectors.invInertia.every((n,i)=>Object.is(n,body.vectors.inertia[i]>0&&!s.fixedRotation?1/body.vectors.inertia[i]:0)))cpFail('inverse inertia association');}
      cpInteger(s.sleepState,0,2);if(![1,2,4].includes(s.type))cpFail('body type');for(const k of ['collisionFilterGroup','collisionFilterMask'])cpInteger(s[k],-2147483648,2147483647);
    }
    if(cpKey(data.bodies[0].key)!==checkpointGround||[...bodies.values()].filter(b=>b.key.kind==='ground').length!==1)cpFail('reserved ground');
    const key=value=>{const id=cpKey(value),body=bodies.get(id);if(!body||!cpEqual(body.key,value))cpFail('unknown body key');return id;};
    const attached=cpList(data.attached,MAX_BODIES+1,1).map(key);if(new Set(attached).size!==attached.length||!attached.includes(checkpointGround))cpFail('attached order');
    for(const [id,body] of bodies){const index=attached.indexOf(id);if((index>=0)!==['ground','attached'].includes(body.membership)||index>=0&&body.state.index!==index||index<0&&(body.membership==='prepared'?body.state.index!==null:body.state.index!==-1))cpFail('membership index');}
    cpObject(data.sap,['order','axisIndex','dirty','useBoundingBoxes']);const sap=cpList(data.sap.order,MAX_BODIES+1,1).map(key);if(sap.length!==attached.length||new Set(sap).size!==sap.length||sap.some(id=>!attached.includes(id)))cpFail('SAP order');cpInteger(data.sap.axisIndex,0,2);cpBoolean(data.sap.dirty);cpBoolean(data.sap.useBoundingBoxes);
    cpObject(data.collisions,['current','previous']);cpPairBits(data.collisions.current,attached.length);cpPairBits(data.collisions.previous,attached.length);
    for(const [isContact,list] of [[true,cpList(data.contacts,4096)],[false,cpList(data.friction,8192)]])for(const e of list){
      cpObject(e,['a','b','enabled','minForce','maxForce','spook','jacobianA','jacobianB','ri','rj',...(isContact?['shapeA','shapeB','normal','restitution']:['tangent'])]);const a=key(e.a),b=key(e.b);if(a===b||!attached.includes(a)||!attached.includes(b))cpFail('equation attached participants');cpBoolean(e.enabled);cpNumber(e.minForce);cpNumber(e.maxForce);if(e.minForce>e.maxForce)cpFail('equation force range');cpVector(e.spook,3);if(e.spook.some(n=>n<0))cpFail('Spook range');for(const k of ['jacobianA','jacobianB']){cpList(e[k],2,2);for(const v of e[k])cpVector(v,3);}cpVector(e.ri,3);cpVector(e.rj,3);
      if(isContact){
        for(const shape of [e.shapeA,e.shapeB]){cpObject(shape,['body','ordinal']);cpInteger(shape.ordinal,0,MAX_COLLIDER_SHAPES-1);if(![a,b].includes(key(shape.body)))cpFail('contact shape owner');}
        if(key(e.shapeA.body)===key(e.shapeB.body)||e.minForce!==0||e.maxForce!==1e6)cpFail('contact shape/force');cpVector(e.normal,3);cpNumber(e.restitution,0);
      }else cpVector(e.tangent,3);
    }
    cpObject(data.narrowphase,['resultIsContacts','frictionResultIsFriction','currentMaterial']);cpBoolean(data.narrowphase.resultIsContacts);cpBoolean(data.narrowphase.frictionResultIsFriction);if(![null,'default'].includes(data.narrowphase.currentMaterial))cpFail('contact material');
    cpObject(data.events,['addBody','removeBody']);for(const value of Object.values(data.events))if(value!==null)key(value);
    return {bodies,attached,key};
  }
  function captureCheckpoint(world,input){
    cpObject(input,['bodies'],['budget']);const codec=globalThis.VibeCheckpointCodec;if(!codec)cpFail('codec required');
    return codec.transaction(input.budget,()=>{
      const s=cpGuard(world),raw=world.raw,keys=new Map([[s.ground,{kind:'ground'}]]),refs=new Set();let session,level;
      for(const entry of cpList(input.bodies,MAX_OWNED)){cpObject(entry,['body','ref']);if(!s.owned.has(entry.body)||keys.has(entry.body))cpFail('exact owned-body binding');const ref=cpRef(entry.ref);if(refs.has(ref.actorId))cpFail('duplicate body actor');refs.add(ref.actorId);session??=ref.session;level??=ref.levelId;if(session!==ref.session||level!==ref.levelId)cpFail('body source session/level');keys.set(entry.body,{kind:'actor',ref});}
      if(keys.size!==s.owned.size+1)cpFail('missing owned body binding');
      const key=body=>{const result=keys.get(body);if(!result)cpFail('foreign body reference');return result;};
      const data={version:1,abi:checkpointABI,configuration:cpConfiguration(world),clocks:{accumulator:world.accumulator,time:raw.time,stepnumber:raw.stepnumber,dt:raw.dt},
        bodies:[cpBody(s.ground,key(s.ground),'ground',null),...[...s.owned].map(body=>{const record=s.records.get(body);return cpBody(body,key(body),record.status,record.metadata.shapeMatrix,record.metadata.inertiaBasis,s.impulseLimits.has(body),s.kinematicStepDownUnsafeStep.get(body)===s.logicalStep+1);})],
        attached:raw.bodies.map(key),sap:{order:raw.broadphase.axisList.map(key),axisIndex:raw.broadphase.axisIndex,dirty:raw.broadphase.dirty,useBoundingBoxes:raw.broadphase.useBoundingBoxes},
        collisions:{current:cpPairs(raw.collisionMatrix,raw.bodies),previous:cpPairs(raw.collisionMatrixPrevious,raw.bodies)},
        contacts:raw.contacts.map(e=>cpEquation(e,key,true,world.C,s.shapeOwners)),friction:raw.frictionEquations.map(e=>cpEquation(e,key,false,world.C,s.shapeOwners)),
        narrowphase:{resultIsContacts:raw.narrowphase.result===raw.contacts,frictionResultIsFriction:raw.narrowphase.frictionResult===raw.frictionEquations,currentMaterial:raw.narrowphase.currentContactMaterial===null?null:'default'},
        events:{addBody:raw.addBodyEvent.body===null?null:key(raw.addBodyEvent.body),removeBody:raw.removeBodyEvent.body===null?null:key(raw.removeBodyEvent.body)}};
      cpValidate(data);return codec.encode(data,{budget:input.budget});
    });
  }
  function prepareCheckpoint(input){
    cpObject(input,['checkpoint','gravity','extent','bindings','actors','identity'],['budget']);const codec=globalThis.VibeCheckpointCodec;if(!codec)cpFail('codec required');
    return codec.transaction(input.budget,()=>{
      const data=codec.decode(input.checkpoint,{budget:input.budget}),inventory=cpValidate(data),bindings=new Map(),identity=input.identity,actors=input.actors,legacyCheckpoint=data.abi===legacyCheckpointABI;
      // These capabilities are made and branded by the private bundle coordinator,
      // not deserialized or accepted from the durable payload.
      if(!Object.is(data.configuration.gravity,input.gravity)||!cpEqual(data.configuration.extent,input.extent))cpFail('independent world source');
      for(const binding of cpList(input.bindings,MAX_OWNED)){
        cpObject(binding,['ref','spec','half','shapeMatrix','fixedRotation','attachedExpected'],['navigationDrive']);const ref=cpRef(binding.ref);cpBoolean(binding.attachedExpected);if(Object.hasOwn(binding,'navigationDrive'))cpBoolean(binding.navigationDrive);if(binding.navigationDrive&&(!binding.fixedRotation||binding.spec.kind!=='dynamic'))cpFail('navigation drive source');if(bindings.has(ref.actorId)||!actors.exists(ref)||!cpEqual(actors.reference(ref.actorId),ref)||actors.isActive(ref)!==binding.attachedExpected)cpFail('expected actor body binding');
        validateSpec(binding.spec,{x:0,y:0,z:0},binding.half,binding.fixedRotation);bindings.set(ref.actorId,binding);
      }
      if(bindings.size!==data.bodies.length-1)cpFail('missing expected body');
      for(const saved of data.bodies.slice(1)){
        const ref=saved.key.ref,binding=bindings.get(ref.actorId);if(!binding||identity.classifyReference(ref)!=='live'||!cpEqual(identity.remapReference(ref),binding.ref)||identity.sourceSession!==ref.session||!cpEqual(saved.shapeMatrix,binding.shapeMatrix)||(saved.membership==='attached')!==binding.attachedExpected)cpFail('body identity/source/membership association');
      }
      const shapeCount=key=>key==='@ground'?1:1+(bindings.get(key.slice('@actor:'.length))?.spec.parts?.length||0);
      for(const equation of data.contacts)for(const source of [equation.shapeA,equation.shapeB])if(source.ordinal>=shapeCount(cpKey(source.body)))cpFail('contact shape source ordinal');
      let world;
      try{
        world=new World({gravity:input.gravity,extent:input.extent});const s=worlds.get(world),raw=world.raw,C=world.C,bodies=new Map([[checkpointGround,s.ground]]);
        for(const saved of data.bodies.slice(1)){
          const id=cpKey(saved.key),b=bindings.get(saved.key.ref.actorId),basis=saved.inertiaBasis,center={x:basis.position[0],y:basis.position[1],z:basis.position[2]};
          const body=b.shapeMatrix===null?world.prepare(b.spec,center,b.half,b.fixedRotation):world.prepareAffine(b.spec,center,b.half,b.shapeMatrix,b.fixedRotation);bodies.set(id,body);
          // Cannon derives inertia from the AABB at the last reshape pose.
          // syncAttached/reset can subsequently change that pose without a
          // mass update, so derive from this separate bounded history value.
          body.position.set(...basis.position);body.quaternion.set(...basis.quaternion);body.updateMassProperties();
          const constants=cpConstantValues(body),navigationDrive=!!b.navigationDrive;
          for(const k of checkpointConstants){const expected=k==='friction'&&navigationDrive?0:constants[k];if(!Object.is(expected,saved.state[k]))cpFail('trusted body configuration mismatch');}
          if(navigationDrive)body.material.friction=0;
          const authority=cpAuthority(body,C);
          if(!cpEqual(authority.inertia,saved.vectors.inertia)||!cpEqual(authority.invInertia,saved.vectors.invInertia))cpFail('source-derived inertia mismatch');
          const record=s.records.get(body);s.records.set(body,{...record,metadata:cpFreeze({...record.metadata,inertiaBasis:cpInertiaBasis(body),authority})});
        }
        // No public attach: it would rewrite sleep clocks and wake neighbors.
        raw.bodies.length=0;raw.bodies.push(...inventory.attached.map(id=>bodies.get(id)));
        for(const saved of data.bodies){
          const id=cpKey(saved.key),body=bodies.get(id),attached=inventory.attached.includes(id);body.world=attached?raw:null;
          if(saved.state.index===null)delete body.index;else body.index=saved.state.index;
          if(id!==checkpointGround){const record=s.records.get(body),spec=record.metadata.spec;
            if(saved.state.collisionFilterGroup!==spec.collisionGroup||![0,spec.collisionMask].includes(saved.state.collisionFilterMask))cpFail('saved collision filters differ from their authored source');
            s.records.set(body,{...record,status:saved.membership,expectedCollisionMask:saved.state.collisionFilterMask});}
          for(const [key,value] of Object.entries(saved.vectors))body[key].set(...value);
          for(const [key,value] of Object.entries(saved.quaternions))body[key].set(...value);
          for(const [key,value] of Object.entries(saved.matrices))body[key].elements.splice(0,9,...value);
          body.aabb.lowerBound.set(...saved.aabb[0]);body.aabb.upperBound.set(...saved.aabb[1]);
          for(const k of checkpointState)if(k!=='index'&&k!=='friction'&&k!=='restitution')body[k==='wakeAfterNarrowphase'?'_wakeUpAfterNarrowphase':k]=saved.state[k];
          if(saved.pendingImpulseLimit||legacyCheckpoint&&body.type===C.Body.DYNAMIC)s.impulseLimits.add(body);
          if(saved.pendingStepDownUnsafe)s.kinematicStepDownUnsafeStep.set(body,s.logicalStep+1);
          if(id===checkpointGround){for(const k of checkpointConstants)if(!Object.is(s.groundAuthority.constants[k],saved.state[k]))cpFail('ground source configuration');}
        }
        const key=value=>bodies.get(inventory.key(value)),sap=raw.broadphase;
        sap.axisList.length=0;sap.axisList.push(...data.sap.order.map(key));sap.axisIndex=data.sap.axisIndex;sap.dirty=data.sap.dirty;sap.useBoundingBoxes=data.sap.useBoundingBoxes;
        cpInstallPairs(raw.collisionMatrix,raw.bodies,data.collisions.current);cpInstallPairs(raw.collisionMatrixPrevious,raw.bodies,data.collisions.previous);
        const equation=(saved,contact)=>{
          const a=key(saved.a),b=key(saved.b),e=contact?new C.ContactEquation(a,b,saved.maxForce):new C.FrictionEquation(a,b,saved.maxForce);
          e.enabled=saved.enabled;e.minForce=saved.minForce;e.maxForce=saved.maxForce;[e.a,e.b,e.eps]=saved.spook;
          for(const [target,value] of [[e.jacobianElementA,saved.jacobianA],[e.jacobianElementB,saved.jacobianB]]){target.spatial.set(...value[0]);target.rotational.set(...value[1]);}
          e.ri.set(...saved.ri);e.rj.set(...saved.rj);if(contact){e.si=key(saved.shapeA.body).shapes[saved.shapeA.ordinal];e.sj=key(saved.shapeB.body).shapes[saved.shapeB.ordinal];e.ni.set(...saved.normal);e.restitution=saved.restitution;}else e.t.set(...saved.tangent);return e;
        };
        raw.contacts=data.contacts.map(e=>equation(e,true));raw.frictionEquations=data.friction.map(e=>equation(e,false));
        raw.narrowphase.result=data.narrowphase.resultIsContacts?raw.contacts:[];raw.narrowphase.frictionResult=data.narrowphase.frictionResultIsFriction?raw.frictionEquations:[];raw.narrowphase.currentContactMaterial=data.narrowphase.currentMaterial===null?null:raw.defaultContactMaterial;
        raw.narrowphase.contactPointPool=[];raw.narrowphase.frictionEquationPool=[];
        raw.addBodyEvent.body=data.events.addBody===null?null:key(data.events.addBody);raw.removeBodyEvent.body=data.events.removeBody===null?null:key(data.events.removeBody);
        world.accumulator=data.clocks.accumulator;raw.time=data.clocks.time;raw.stepnumber=data.clocks.stepnumber;raw.dt=data.clocks.dt;
        cpGuard(world);return {world,bodyByActorID:new Map(data.bodies.slice(1).map(saved=>[saved.key.ref.actorId,bodies.get(cpKey(saved.key))]))};
      }catch(error){try{world?.dispose();}catch{}throw error;}
    });
  }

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
  function markKinematicStepDownUnsafe(s,body) {
    const step=s.activeLogicalStep===null?s.logicalStep+1:s.advancePhase==='after'?s.activeLogicalStep+1:s.activeLogicalStep;
    s.kinematicStepDownUnsafeStep.set(body,step);
  }
  function xyz(value, nonnegative=false) {
    if(!value||!['x','y','z'].every(k=>Number.isFinite(value[k])&&(!nonnegative||value[k]>=0)))fail('유한한 좌표/크기를 확인하세요.');
  }
  function validateSpec(spec, center, half, fixedRotation) {
    xyz(center);xyz(half,true);
    if(!spec||!['static','dynamic','kinematic'].includes(spec.kind)||!['box','sphere','capsule','cylinder','mesh'].includes(spec.shape)||typeof fixedRotation!=='boolean'||
       !Number.isFinite(spec.mass)||(spec.kind==='dynamic'?spec.mass<=0:spec.mass<0)||
       !Number.isFinite(spec.friction)||spec.friction<0||!Number.isFinite(spec.bounce)||spec.bounce<0)fail('강체 재질·모양·질량을 확인하세요.');
    if(spec.shape==='mesh'&&(!['static','kinematic'].includes(spec.kind)||!spec.mesh||!Array.isArray(spec.mesh.vertices)||!Array.isArray(spec.mesh.indices)||spec.mesh.vertices.length<9||spec.mesh.vertices.length>4096*3||spec.mesh.vertices.length%3||spec.mesh.indices.length<3||spec.mesh.indices.length>8192*3||spec.mesh.indices.length%3))fail('메시 충돌체의 원본 형상을 확인하세요.');
    const parts=spec.parts??[];
    if(!Array.isArray(parts)||parts.length>MAX_COLLIDER_SHAPES-1||parts.length&&spec.shape==='mesh')fail('추가 충돌 형상 수 또는 정적 메시 조합을 확인하세요.');
    const validCylinderSize=(shape,size)=>shape!=='cylinder'||Math.abs(size[0]-size[2])<=1e-6;
    if(!validCylinderSize(spec.shape,[half.x*2,half.y*2,half.z*2]))fail('원통 collider는 X/Z 지름이 같아야 합니다.');
    for(const part of parts)if(!part||!['box','sphere','capsule','cylinder'].includes(part.shape)||!Array.isArray(part.size)||part.size.length!==3||!part.size.every(n=>Number.isFinite(n)&&n>=.05&&n<=20)||!Array.isArray(part.offset)||part.offset.length!==3||!part.offset.every(n=>Number.isFinite(n)&&Math.abs(n)<=20)||!Array.isArray(part.rotation??[0,0,0])||(part.rotation??[0,0,0]).length!==3||!(part.rotation??[0,0,0]).every(n=>Number.isFinite(n)&&Math.abs(n)<=360)||part.shape==='capsule'&&(Math.abs(part.size[0]-part.size[2])>1e-6||part.size[1]+1e-6<part.size[0])||!validCylinderSize(part.shape,part.size))fail('추가 충돌 형상의 모양·크기·중심·회전을 확인하세요.');
    for(const value of [spec.collisionGroup??1,spec.collisionMask??-1])if(!Number.isInteger(value)||value< -2147483648||value>2147483647)fail('충돌 그룹·마스크는 32비트 정수여야 합니다.');
  }
  function minimumColliderFeature(metadata) {
    const half=metadata.half,dimensions=half.map(value=>metadata.spec.explicitSize?value:Math.max(.035,value));
    let feature=metadata.spec.shape==='sphere'?Math.max(...dimensions)*2:Math.min(...dimensions)*2;
    for(const part of metadata.spec.parts)feature=Math.min(feature,...part.size);
    const matrix=metadata.shapeMatrix;
    if(matrix){
      const columns=[[matrix[0],matrix[1],matrix[2]],[matrix[4],matrix[5],matrix[6]],[matrix[8],matrix[9],matrix[10]]];
      const lengths=columns.map(column=>Math.hypot(...column));
      const dots=[columns[0][0]*columns[1][0]+columns[0][1]*columns[1][1]+columns[0][2]*columns[1][2],
        columns[0][0]*columns[2][0]+columns[0][1]*columns[2][1]+columns[0][2]*columns[2][2],
        columns[1][0]*columns[2][0]+columns[1][1]*columns[2][1]+columns[1][2]*columns[2][2]];
      const pairs=[[0,1],[0,2],[1,2]];
      const orthogonal=dots.every((dot,index)=>Math.abs(dot)<=1e-9*lengths[pairs[index][0]]*lengths[pairs[index][1]]);
      let minimumScale;
      if(orthogonal)minimumScale=Math.min(...lengths);
      else{
        const [a,b,c,d,e,f,g,h,i]=[matrix[0],matrix[4],matrix[8],matrix[1],matrix[5],matrix[9],matrix[2],matrix[6],matrix[10]];
        const determinant=a*(e*i-f*h)-b*(d*i-f*g)+c*(d*h-e*g);
        const inverse=[e*i-f*h,c*h-b*i,b*f-c*e,f*g-d*i,a*i-c*g,c*d-a*f,d*h-e*g,b*g-a*h,a*e-b*d].map(value=>value/determinant);
        const norm=Math.hypot(...inverse);
        minimumScale=norm>0?1/norm:0;
      }
      feature*=minimumScale;
    }
    return Math.max(Number.MIN_VALUE,feature);
  }

  function collisionSubsteps(world, step, s) {
    let count=1;
    for(const body of world.raw.bodies){
      if(body.type===world.C.Body.STATIC||body.sleepState===world.C.Body.SLEEPING)continue;
      const record=s.records.get(body);if(!record)continue;
      let surfaceSpeed=body.velocity.length()+body.angularVelocity.length()*body.boundingRadius;
      if(body.type===world.C.Body.DYNAMIC&&body.mass>0){
        surfaceSpeed+=(body.force.length()/body.mass+world.raw.gravity.length())*step;
        const angularAcceleration=new world.C.Vec3();body.invInertiaWorld.vmult(body.torque,angularAcceleration);
        surfaceSpeed+=angularAcceleration.length()*step*body.boundingRadius;
      }
      const feature=minimumColliderFeature(record.metadata);
      count=Math.max(count,Math.min(MAX_COLLISION_SUBSTEPS,Math.ceil(4*surfaceSpeed*step/feature)));
      if(count===MAX_COLLISION_SUBSTEPS)break;
    }
    return count;
  }

  function limitImpulseVelocity(world, body, metadata) {
    body.velocity.x=Math.max(-MAX_LINEAR_VELOCITY,Math.min(MAX_LINEAR_VELOCITY,body.velocity.x));
    body.velocity.y=Math.max(-MAX_LINEAR_VELOCITY,Math.min(MAX_LINEAR_VELOCITY,body.velocity.y));
    body.velocity.z=Math.max(-MAX_LINEAR_VELOCITY,Math.min(MAX_LINEAR_VELOCITY,body.velocity.z));
    const angularAcceleration=new world.C.Vec3();
    body.invInertiaWorld.vmult(body.torque,angularAcceleration);
    const otherSurfaceSpeed=body.angularVelocity.length()*body.boundingRadius+
      (body.force.length()/body.mass+world.raw.gravity.length())*STEP+
      angularAcceleration.length()*STEP*body.boundingRadius;
    const feature=minimumColliderFeature(metadata);
    const maximumLinearSpeed=Math.max(0,(MAX_COLLISION_SUBSTEPS-1)*feature/(4*STEP)-otherSurfaceSpeed);
    const speed=body.velocity.length();
    if(speed>maximumLinearSpeed&&speed>0){
      const ratio=maximumLinearSpeed/speed;
      body.velocity.x*=ratio;body.velocity.y*=ratio;body.velocity.z*=ratio;
    }
  }
  function finalizePendingImpulseLimits(world, s) {
    for(const body of [...s.impulseLimits]){
      const record=s.records.get(body);
      if(!s.owned.has(body)||!record||record.status==='destroyed'){s.impulseLimits.delete(body);continue;}
      if(record.status==='attached'&&body.world===world.raw&&world.raw.bodies.includes(body)){
        limitImpulseVelocity(world,body,record.metadata);
        s.impulseLimits.delete(body);
      }
    }
  }

  function capsuleShape(C,half){
    const [rx,hy,rz]=half,cap=Math.min(rx,hy,rz),center=Math.max(0,hy-cap),segments=12;
    // Keep the top cap's first convex facet below the controller's 15-degree
    // walkable limit. The former 45-degree ring produced a 22.5-degree facet,
    // so even the center of a smooth capsule was rejected as a step-down target.
    const angles=center>0?[135,90,90,25].map(value=>value*Math.PI/180):[135,90,25].map(value=>value*Math.PI/180);
    const centers=center>0?[-center,-center,center,center]:[0,0,0];
    const vertices=[new C.Vec3(0,-hy,0)];
    for(let ring=0;ring<angles.length;ring++){
      const angle=angles[ring],y=centers[ring]+cap*Math.cos(angle),radial=Math.sin(angle);
      for(let i=0;i<segments;i++){
        const theta=2*Math.PI*i/segments;
        vertices.push(new C.Vec3(rx*radial*Math.cos(theta),y,rz*radial*Math.sin(theta)));
      }
    }
    const top=vertices.length;vertices.push(new C.Vec3(0,hy,0));
    const faces=[];
    for(let i=0;i<segments;i++)faces.push([0,1+i,1+(i+1)%segments]);
    for(let ring=0;ring<angles.length-1;ring++){
      const lower=1+ring*segments,upper=lower+segments;
      for(let i=0;i<segments;i++){
        const next=(i+1)%segments;
        faces.push([lower+i,upper+i,upper+next,lower+next]);
      }
    }
    const last=1+(angles.length-1)*segments;
    for(let i=0;i<segments;i++)faces.push([top,last+(i+1)%segments,last+i]);
    return new C.ConvexPolyhedron(vertices,faces);
  }
  function meshShape(C,spec,size,matrix){
    const {vertices:source,indices}=spec.mesh,lower=[Infinity,Infinity,Infinity],upper=[-Infinity,-Infinity,-Infinity];
    for(let i=0;i<source.length;i+=3)for(let axis=0;axis<3;axis++){
      const n=source[i+axis];if(!Number.isFinite(n)||Math.abs(n)>4)fail('메시 충돌 정점은 -4~4 범위의 유한한 좌표여야 합니다.');
      lower[axis]=Math.min(lower[axis],n);upper[axis]=Math.max(upper[axis],n);
    }
    const center=lower.map((n,i)=>(n+upper[i])/2),extent=lower.map((n,i)=>upper[i]-n),cooked=[];
    for(let i=0;i<source.length;i+=3){
      const point=[0,1,2].map(axis=>extent[axis]>1e-12?(source[i+axis]-center[axis])*size[axis]/extent[axis]:0);
      const transformed=matrix?globalThis.VibeTransforms.vector(matrix,point):point;
      if(transformed.some(n=>!Number.isFinite(n)||Math.abs(n)>2e7))fail('변환한 메시 충돌체가 너무 큽니다.');
      cooked.push(...transformed);
    }
    const triangles=Array.from(indices);
    if(triangles.some(index=>!Number.isInteger(index)||index<0||index>=source.length/3))fail('메시 충돌 면 인덱스를 확인하세요.');
    return new C.Trimesh(cooked,triangles);
  }
  function cylinderShape(C,sized){
    // Cannon's cylinder primitive is Z-up. Store a Y-up convex proxy so authored
    // dimensions and controller support tests use the same axis convention.
    const source=new C.Cylinder(sized[0],sized[2],sized[1]*2,16),rotation=new C.Quaternion(-Math.SQRT1_2,0,0,Math.SQRT1_2),
      vertices=source.vertices.map(point=>rotation.vmult(point,new C.Vec3()));
    return new C.ConvexPolyhedron(vertices,source.faces.map(face=>face.slice()));
  }
  function shape(world,spec,half,matrix) {
    xyz(half,true);
    const C=world.C,sized=[half.x,half.y,half.z].map(n=>spec.size?n:Math.max(.035,n));
    if(sized.some(n=>n<=0||!Number.isFinite(n*n)))fail('충돌체 크기는 유한한 양수여야 합니다.');
    if(!matrix){
      if(spec.shape==='mesh')return meshShape(C,spec,sized.map(n=>n*2),null);
      if(spec.shape==='sphere')return new C.Sphere(Math.max(...sized));
      if(spec.shape==='capsule')return capsuleShape(C,sized);
      if(spec.shape==='cylinder')return cylinderShape(C,sized);
      return new C.Box(new C.Vec3(...sized));
    }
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
    if(spec.shape==='mesh')return meshShape(C,spec,sized.map(n=>n*2),matrix);
    if(!['box','capsule','cylinder'].includes(spec.shape))fail('지원하지 않는 충돌체 모양입니다.');
    const source=spec.shape==='capsule'?capsuleShape(C,sized):spec.shape==='cylinder'?cylinderShape(C,sized):new C.Box(new C.Vec3(...sized)).convexPolyhedronRepresentation;
    const vertices=source.vertices.map(p=>new C.Vec3(...globalThis.VibeTransforms.vector(m,p.toArray())));
    if(vertices.some(p=>!Number.isFinite(p.norm2())))fail('변환한 충돌체가 너무 큽니다.');
    return new C.ConvexPolyhedron(vertices,source.faces.map(face=>face.slice()));
  }
  function partQuaternion(C,rotation=[0,0,0]){
    const [x,y,z]=rotation.map(n=>n*Math.PI/360),[sx,sy,sz]=[x,y,z].map(Math.sin),[cx,cy,cz]=[x,y,z].map(Math.cos);
    return new C.Quaternion(sx*cy*cz+cx*sy*sz,cx*sy*cz-sx*cy*sz,cx*cy*sz+sx*sy*cz,cx*cy*cz-sx*sy*sz);
  }
  function colliderShapes(world,spec,half,matrix){
    const C=world.C,shapes=[{shape:shape(world,spec,half,matrix),offset:[0,0,0],orientation:[0,0,0,1]}];
    for(const part of spec.parts||[]){
      const dimensions=part.size.map(n=>n/2),partHalf={x:dimensions[0],y:dimensions[1],z:dimensions[2]};let cooked,offset,orientation;
      if(matrix){
        const q=globalThis.VibeTransforms.quaternion(...(part.rotation||[0,0,0]).map(n=>n*Math.PI/180));
        const partMatrix=globalThis.VibeTransforms.multiply(matrix,globalThis.VibeTransforms.rotation(q));
        cooked=shape(world,part,partHalf,partMatrix);offset=globalThis.VibeTransforms.vector(matrix,part.offset);orientation=[0,0,0,1];
      }else{cooked=shape(world,part,partHalf,null);offset=part.offset.slice();orientation=partQuaternion(C,part.rotation).toArray();}
      shapes.push({shape:cooked,offset,orientation});
    }
    return shapes;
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
    for(const joint of s.joints.values())slots.push([joint.constraint,'equations']);
    const arrays=new Map();
    for(const [o,k] of slots)if(Array.isArray(o[k])&&!arrays.has(o[k]))arrays.set(o[k],o[k].slice());
    return {slots:slots.map(([o,k])=>[o,k,o[k]]),arrays,bodies:new Map([...new Set([...s.owned,...raw.bodies])].map(b=>[b,bodyCheckpoint(b)])),
      owned:new Set(s.owned),records:new Map([...s.owned].map(b=>[b,{...s.records.get(b)}])),impulseLimits:new Set(s.impulseLimits),
      joints:new Map([...s.joints].map(([id,joint])=>[id,{...joint,motorEnabled:joint.constraint.motorEquation.enabled,motorSpeed:joint.constraint.motorEquation.targetVelocity,
        motorMinForce:joint.constraint.motorEquation.minForce,motorMaxForce:joint.constraint.motorEquation.maxForce}])),
      dirty:raw.broadphase.dirty,addEvent:raw.addBodyEvent.body,removeEvent:raw.removeBodyEvent.body};
  }
  function restoreWorld(world,saved) {
    const s=worlds.get(world),raw=world.raw;
    for(const body of raw.bodies)if(!saved.bodies.has(body)){body.world=null;body.index=-1;}
    for(const [o,k,value] of saved.slots)o[k]=value;
    for(const [array,value] of saved.arrays){array.length=value.length;for(let i=0;i<value.length;i++)array[i]=value[i];}
    for(const [body,value] of saved.bodies)restoreCheckpoint(body,value);
    s.owned=new Set(saved.owned);
    s.impulseLimits=new Set(saved.impulseLimits);
    if(saved.joints){
      s.joints=new Map([...saved.joints].map(([id,savedJoint])=>{
        const joint={...savedJoint},motor=joint.constraint.motorEquation;
        if(joint.motorEnabled){if(!motor.enabled)joint.constraint.enableMotor();joint.constraint.setMotorSpeed(joint.motorSpeed);motor.minForce=joint.motorMinForce;motor.maxForce=joint.motorMaxForce;}
        else if(motor.enabled)joint.constraint.disableMotor();
        return [id,joint];
      }));
    }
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

  function installTrimeshContacts(C) {
    if(patchedNarrowphases.has(C.Narrowphase))return;
    const prototype=C.Narrowphase.prototype;
    function convexTrimesh(convex,mesh,convexPosition,meshPosition,convexQuaternion,meshQuaternion,convexBody,meshBody,sourceConvex,sourceMesh) {
      const localCenter=new C.Vec3(),localAABB=new C.AABB();
      const inverseMeshQuaternion=new C.Quaternion();
      convexPosition.vsub(meshPosition,localCenter);meshQuaternion.conjugate(inverseMeshQuaternion);inverseMeshQuaternion.vmult(localCenter,localCenter);
      const radius=convex.boundingSphereRadius+.01;
      localAABB.lowerBound.set(localCenter.x-radius,localCenter.y-radius,localCenter.z-radius);
      localAABB.upperBound.set(localCenter.x+radius,localCenter.y+radius,localCenter.z+radius);
      const candidates=mesh.getTrianglesInAABB(localAABB,[]);
      let cache=trimeshPrisms.get(mesh);
      if(!cache){cache=new Map();trimeshPrisms.set(mesh,cache);}
      for(const triangle of candidates){
        // Step-down overlap checks omit only triangles already proven to be the support plane.
        if(this.stepDownIgnoredTrimeshTriangles?.get(mesh)?.has(triangle))continue;
        let prism=cache.get(triangle);
        if(!prism){
          const a=new C.Vec3(),b=new C.Vec3(),c=new C.Vec3(),normal=new C.Vec3();
          mesh.getTriangleVertices(triangle,a,b,c);
          C.Trimesh.computeNormal(a,b,c,normal);
          if(normal.isZero())continue;
          const thickness=.01,vertices=[a,b,c].map(point=>new C.Vec3(point.x+normal.x*thickness,point.y+normal.y*thickness,point.z+normal.z*thickness));
          vertices.push(...[a,b,c].map(point=>new C.Vec3(point.x-normal.x*thickness,point.y-normal.y*thickness,point.z-normal.z*thickness)));
          const center=new C.Vec3();for(const point of vertices)center.vadd(point,center);center.scale(1/vertices.length,center);
          const faces=[[0,1,2],[3,5,4],[0,3,4,1],[1,4,5,2],[2,5,3,0]].map(face=>{
            const first=vertices[face[0]],second=vertices[face[1]],third=vertices[face[2]],faceNormal=new C.Vec3(),edgeA=new C.Vec3(),edgeB=new C.Vec3();
            second.vsub(first,edgeA);third.vsub(second,edgeB);edgeA.cross(edgeB,faceNormal);
            const faceCenter=new C.Vec3();for(const index of face)faceCenter.vadd(vertices[index],faceCenter);faceCenter.scale(1/face.length,faceCenter);
            faceCenter.vsub(center,edgeA);
            return faceNormal.dot(edgeA)<0?face.slice().reverse():face;
          });
          prism=new C.ConvexPolyhedron(vertices,faces);
          cache.set(triangle,prism);
        }
        this.convexConvex(convex,prism,convexPosition,meshPosition,convexQuaternion,meshQuaternion,convexBody,meshBody,sourceConvex,sourceMesh);
      }
    }
    prototype[16|256]=convexTrimesh;
    prototype[4|256]=function(box,mesh,boxPosition,meshPosition,boxQuaternion,meshQuaternion,boxBody,meshBody,sourceBox,sourceMesh){
      const convex=box.convexPolyhedronRepresentation;
      convex.material=box.material;convex.collisionResponse=box.collisionResponse;
      convexTrimesh.call(this,convex,mesh,boxPosition,meshPosition,boxQuaternion,meshQuaternion,boxBody,meshBody,sourceBox,sourceMesh);
    };
    patchedNarrowphases.add(C.Narrowphase);
  }

  const trimeshOverlapIndices=new WeakMap();
  function triangleSurfaceKey(points) {
    // Surface intersection is independent of winding and vertex order.
    return points.map(point=>point.map(value=>Object.is(value,-0)?0:value).join(',')).sort().join(';');
  }
  function trimeshOverlapIndex(C,mesh) {
    if(trimeshOverlapIndices.has(mesh))return trimeshOverlapIndices.get(mesh);
    let root;
    // Index every triangle so a flat or sparse mesh cannot disappear from a
    // query when Cannon's contact octree omits one of its small bounds.
    const vertices=[new C.Vec3(),new C.Vec3(),new C.Vec3()],triangles=[],seen=new Set();
    for(let index=0;index<mesh.indices.length/3;index++){
      mesh.getTriangleVertices(index,...vertices);const points=vertices.map(vertex=>vertex.toArray());
      if(!nondegenerateTriangle(points))continue;
      const key=triangleSurfaceKey(points);if(seen.has(key))continue;seen.add(key);
      const lower=[0,1,2].map(axis=>Math.min(...points.map(point=>point[axis]))),upper=[0,1,2].map(axis=>Math.max(...points.map(point=>point[axis])));
      const edgeA=points[1].map((value,axis)=>value-points[0][axis]),edgeB=points[2].map((value,axis)=>value-points[0][axis]);
      const normal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],normalLength=Math.hypot(...normal);
      triangles.push({index,lower,upper,center:lower.map((value,axis)=>(value+upper[axis])/2),points,normal:normal.map(value=>value/normalLength)});
    }
    const build=items=>{
      const lower=[0,1,2].map(axis=>Math.min(...items.map(item=>item.lower[axis]))),upper=[0,1,2].map(axis=>Math.max(...items.map(item=>item.upper[axis])));
      const surfaceAxis=items[0].normal,surfaceOrigin=items[0].points[0];let surfaceLower=Infinity,surfaceUpper=-Infinity,surfaceRadius=0;
      for(const item of items)for(const point of item.points){
        const delta=point.map((value,axis)=>value-surfaceOrigin[axis]),projection=delta[0]*surfaceAxis[0]+delta[1]*surfaceAxis[1]+delta[2]*surfaceAxis[2];
        surfaceLower=Math.min(surfaceLower,projection);surfaceUpper=Math.max(surfaceUpper,projection);surfaceRadius=Math.max(surfaceRadius,Math.hypot(...delta));
      }
      const surface={axis:surfaceAxis,origin:surfaceOrigin,lower:surfaceLower,upper:surfaceUpper,radius:surfaceRadius};
      if(items.length<=8)return {lower,upper,items,surface};
      const axis=[0,1,2].reduce((best,value)=>upper[value]-lower[value]>upper[best]-lower[best]?value:best,0);
      items.sort((a,b)=>a.center[axis]-b.center[axis]);const middle=items.length>>1;
      return {lower,upper,left:build(items.slice(0,middle)),right:build(items.slice(middle)),surface};
    };
    root=triangles.length?build(triangles):null;trimeshOverlapIndices.set(mesh,root);return root;
  }
  function queryTrimeshOverlapIndex(node,lower,upper,result,planeAxis,planeLower,planeUpper) {
    if(!node||[0,1,2].some(axis=>node.upper[axis]<lower[axis]||upper[axis]<node.lower[axis]))return;
    // A triangle intersection must touch the source triangle's plane. Project
    // the node's actual vertex slab onto that plane, with a radius correction
    // for differing plane normals, so broad triangle AABBs cannot defeat pruning.
    const surface=node.surface,cosine=Math.max(-1,Math.min(1,planeAxis[0]*surface.axis[0]+planeAxis[1]*surface.axis[1]+planeAxis[2]*surface.axis[2]));
    const normalCross=[planeAxis[1]*surface.axis[2]-planeAxis[2]*surface.axis[1],planeAxis[2]*surface.axis[0]-planeAxis[0]*surface.axis[2],planeAxis[0]*surface.axis[1]-planeAxis[1]*surface.axis[0]];
    const sine=Math.min(1,Math.hypot(...normalCross)),originProjection=planeAxis[0]*surface.origin[0]+planeAxis[1]*surface.origin[1]+planeAxis[2]*surface.origin[2];
    const projectedLower=originProjection+(cosine<0?cosine*surface.upper:cosine*surface.lower)-sine*surface.radius;
    const projectedUpper=originProjection+(cosine<0?cosine*surface.lower:cosine*surface.upper)+sine*surface.radius;
    const magnitude=Math.max(1,...surface.origin.map(Math.abs),surface.radius,Math.abs(projectedLower),Math.abs(projectedUpper),Math.abs(planeLower),Math.abs(planeUpper));
    const tolerance=1e-8+64*Number.EPSILON*magnitude;
    if(projectedUpper<planeLower-tolerance||projectedLower>planeUpper+tolerance)return;
    if(node.items){for(const item of node.items)if([0,1,2].every(axis=>item.upper[axis]>=lower[axis]&&upper[axis]>=item.lower[axis]))result.push(item.index);return;}
    queryTrimeshOverlapIndex(node.left,lower,upper,result,planeAxis,planeLower,planeUpper);queryTrimeshOverlapIndex(node.right,lower,upper,result,planeAxis,planeLower,planeUpper);
  }

  function nondegenerateTriangle(points) {
    const edgeA=[points[1][0]-points[0][0],points[1][1]-points[0][1],points[1][2]-points[0][2]],edgeB=[points[2][0]-points[0][0],points[2][1]-points[0][1],points[2][2]-points[0][2]];
    const normal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]];
    return Math.hypot(...normal)>=1e-18;
  }

  function polygonArea2D(points) {
    let area=0;
    for(let index=0;index<points.length;index++){
      const current=points[index],next=points[(index+1)%points.length];area+=current[0]*next[1]-next[0]*current[1];
    }
    return Math.abs(area)*.5;
  }
  function clipPolygonCoordinate(points,axis,bound,keepGreater) {
    if(!points.length)return [];
    const result=[],inside=point=>keepGreater?point[axis]>=bound-1e-12:point[axis]<=bound+1e-12;
    let previous=points[points.length-1],previousInside=inside(previous);
    for(const current of points){
      const currentInside=inside(current);
      if(currentInside!==previousInside){
        const denominator=current[axis]-previous[axis];
        if(Math.abs(denominator)>1e-18){const fraction=(bound-previous[axis])/denominator;result.push([previous[0]+(current[0]-previous[0])*fraction,previous[1]+(current[1]-previous[1])*fraction]);}
      }
      if(currentInside)result.push(current);
      previous=current;previousInside=currentInside;
    }
    return result;
  }
  function clipPolygonToRectangle(points,minX,maxX,minZ,maxZ) {
    let clipped=clipPolygonCoordinate(points,0,minX,true);clipped=clipPolygonCoordinate(clipped,0,maxX,false);
    clipped=clipPolygonCoordinate(clipped,1,minZ,true);return clipPolygonCoordinate(clipped,1,maxZ,false);
  }
  function sharedPolygonBoundarySegment(first,second) {
    const tolerance=1e-8;
    for(let firstIndex=0;firstIndex<first.length;firstIndex++){
      const a=first[firstIndex],b=first[(firstIndex+1)%first.length],dx=b[0]-a[0],dz=b[1]-a[1],length=Math.hypot(dx,dz);
      if(length<=tolerance)continue;
      const ux=dx/length,uz=dz/length;
      for(let secondIndex=0;secondIndex<second.length;secondIndex++){
        const c=second[secondIndex],d=second[(secondIndex+1)%second.length],ex=d[0]-c[0],ez=d[1]-c[1],otherLength=Math.hypot(ex,ez);
        if(otherLength<=tolerance||Math.abs(dx*ez-dz*ex)>tolerance*length*otherLength)continue;
        const offsetCross=(x,z)=>(x-a[0])*uz-(z-a[1])*ux;
        if(Math.abs(offsetCross(c[0],c[1]))>tolerance||Math.abs(offsetCross(d[0],d[1]))>tolerance)continue;
        const projection=(x,z)=>(x-a[0])*ux+(z-a[1])*uz;
        const low=Math.max(0,Math.min(projection(c[0],c[1]),projection(d[0],d[1])));
        const high=Math.min(length,Math.max(projection(c[0],c[1]),projection(d[0],d[1])));
        if(high-low<=tolerance)continue;
        return [[a[0]+ux*low,a[1]+uz*low],[a[0]+ux*high,a[1]+uz*high]];
      }
    }
    return null;
  }
  function kinematicSupportPointDisplacement(C,body,point,time) {
    if(body.type!==C.Body.KINEMATIC)return [0,0,0];
    const arm=[point[0]-body.position.x,point[1]-body.position.y,point[2]-body.position.z],
      omega=[body.angularVelocity.x,body.angularVelocity.y,body.angularVelocity.z],omegaLength=Math.hypot(...omega),
      translation=[body.velocity.x*time,body.velocity.y*time,body.velocity.z*time];
    if(!Number.isFinite(omegaLength)||!translation.every(Number.isFinite))return [NaN,NaN,NaN];
    if(omegaLength<=1e-12)return translation;
    const axis=omega.map(value=>value/omegaLength),angle=omegaLength*time,cos=Math.cos(angle),sin=Math.sin(angle),
      axisDotArm=axis.reduce((sum,value,index)=>sum+value*arm[index],0),
      cross=[axis[1]*arm[2]-axis[2]*arm[1],axis[2]*arm[0]-axis[0]*arm[2],axis[0]*arm[1]-axis[1]*arm[0]];
    return translation.map((value,index)=>value+arm[index]*cos+cross[index]*sin+axis[index]*axisDotArm*(1-cos)-arm[index]);
  }
  function supportsStayJoinedWithinStep(C,firstBody,secondBody,segment,planePoint,planeNormal) {
    const [first,second]=segment,edge=[];
    for(const [x,z] of [first,second]){
      const y=planePoint[1]-(planeNormal[0]*(x-planePoint[0])+planeNormal[2]*(z-planePoint[2]))/planeNormal[1];
      if(!Number.isFinite(y))return false;
      edge.push([x,y,z]);
    }
    const tangentVector=edge[1].map((value,axis)=>value-edge[0][axis]),edgeLength=Math.hypot(...tangentVector);
    if(!Number.isFinite(edgeLength)||edgeLength<=1e-8)return false;
    const samples=32,
      pointSpeed=(body,point)=>body.type!==C.Body.KINEMATIC?0:Math.hypot(body.velocity.x,body.velocity.y,body.velocity.z)+
        Math.hypot(body.angularVelocity.x,body.angularVelocity.y,body.angularVelocity.z)*
          Math.hypot(point[0]-body.position.x,point[1]-body.position.y,point[2]-body.position.z);
    for(const point of edge){
      const firstSpeed=pointSpeed(firstBody,point),secondSpeed=pointSpeed(secondBody,point),intervalError=(firstSpeed+secondSpeed)*STEP/(2*samples);
      if(!Number.isFinite(intervalError))return false;
      let maximumTravel=0;
      for(let sample=0;sample<=samples;sample++){
        const time=STEP*sample/samples,firstDisplacement=kinematicSupportPointDisplacement(C,firstBody,point,time),
          secondDisplacement=kinematicSupportPointDisplacement(C,secondBody,point,time),
          relative=firstDisplacement.map((value,axis)=>value-secondDisplacement[axis]),
          relativeTravel=Math.hypot(...relative);
        if(!Number.isFinite(relativeTravel))return false;
        maximumTravel=Math.max(maximumTravel,relativeTravel);
      }
      if(maximumTravel+intervalError>CONTROLLER_STEP_DOWN_MAX_KINEMATIC_TRAVEL+1e-12)return false;
    }
    return true;
  }
  function registeredSupportsCoverStepDownFootprint(C,supports,hit,minX,maxX,minZ,maxZ,supportPointTravelWithinLimit) {
    const width=maxX-minX,depth=maxZ-minZ,footprintArea=width*depth;
    if(!Number.isFinite(footprintArea)||footprintArea<=1e-12||supports.length<2)return null;
    const normal=hit.normal,normalLength=Math.hypot(...normal);
    if(!Number.isFinite(normalLength)||normalLength<1e-9)return null;
    const planeNormal=normal.map(value=>value/normalLength),planePoint=hit.point;
    const minimumCandidateArea=Math.max(1e-10,footprintArea*1e-8)*1e-4,
      coverage=[],meshFacesByShape=new Map();let totalArea=0,lowest=Infinity,highest=-Infinity,candidateCount=0,meshPrecision=0;
    try{
      const orderedSupports=supports.slice().sort((first,second)=>{
        const firstMesh=first.body.shapes[first.shapeIndex]?.type===C.Shape.types.TRIMESH,
          secondMesh=second.body.shapes[second.shapeIndex]?.type===C.Shape.types.TRIMESH;
        return Number(secondMesh)-Number(firstMesh);
      });
      for(const {body,shapeIndex} of orderedSupports){
        const shape=body.shapes[shapeIndex];
        if(shape?.type===C.Shape.types.TRIMESH){
          const faces=new Set();meshFacesByShape.set(shape,faces);
          const vertices=[new C.Vec3(),new C.Vec3(),new C.Vec3()],position=body.position.clone(),offset=new C.Vec3();
          body.quaternion.vmult(body.shapeOffsets[shapeIndex],offset);position.vadd(offset,position);
          const orientation=body.quaternion.mult(body.shapeOrientations[shapeIndex]);
          for(let triangle=0;triangle<shape.indices.length/3;triangle++){
            shape.getTriangleVertices(triangle,...vertices);
            const points=vertices.map(vertex=>{const world=new C.Vec3();orientation.vmult(vertex,world);position.vadd(world,world);return world.toArray();});
            if(!nondegenerateTriangle(points))continue;
            const lowerX=Math.min(...points.map(point=>point[0])),upperX=Math.max(...points.map(point=>point[0]));
            const lowerZ=Math.min(...points.map(point=>point[2])),upperZ=Math.max(...points.map(point=>point[2]));
            if(upperX<=minX+1e-12||lowerX>=maxX-1e-12||upperZ<=minZ+1e-12||lowerZ>=maxZ-1e-12)continue;
            const polygon=clipPolygonToRectangle(points.map(point=>[point[0],point[2]]),minX,maxX,minZ,maxZ),area=polygonArea2D(polygon);
            if(area<=minimumCandidateArea)continue;
            if(++candidateCount>512)return null;
            let faceVertexScale=0;
            for(const vertex of vertices)faceVertexScale=Math.max(faceVertexScale,Math.abs(vertex.x),Math.abs(vertex.y),Math.abs(vertex.z));
            const faceUlp=faceVertexScale>0?2**(Math.floor(Math.log2(faceVertexScale))-23):0,
              facePrecision=Math.max(1e-9,faceUlp*Math.sqrt(3)),facePlaneTolerance=Math.max(1e-6,facePrecision*2);
            // A distant vertex elsewhere in the mesh must not widen this seam's
            // tolerance. If this candidate face itself has coarse Float32
            // precision, fail closed instead of allowing an authored gap.
            if(facePrecision>CONTROLLER_STEP_DOWN_MAX_MESH_PRECISION)return null;
            meshPrecision=Math.max(meshPrecision,facePrecision);
            const distances=points.map(point=>(point[0]-planePoint[0])*planeNormal[0]+(point[1]-planePoint[1])*planeNormal[1]+(point[2]-planePoint[2])*planeNormal[2]);
            if(Math.max(...distances)>facePlaneTolerance)return null;
            const edgeA=points[1].map((value,axis)=>value-points[0][axis]),edgeB=points[2].map((value,axis)=>value-points[0][axis]);
            const faceNormal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],faceLength=Math.hypot(...faceNormal);
            if(faceLength<1e-18)continue;
            const planeDot=(faceNormal[0]*planeNormal[0]+faceNormal[1]*planeNormal[1]+faceNormal[2]*planeNormal[2])/faceLength;
            if(Math.max(...distances.map(Math.abs))<=facePlaneTolerance&&Math.abs(planeDot)>=1-1e-6)faces.add(triangle);
            if(faceNormal[1]/faceLength<CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y-1e-6||
               Math.max(...distances.map(Math.abs))>facePlaneTolerance||planeDot<1-1e-6)continue;
            for(const [x,z] of polygon){
              const y=planePoint[1]-(planeNormal[0]*(x-planePoint[0])+planeNormal[2]*(z-planePoint[2]))/planeNormal[1];
              if(!Number.isFinite(y)||!supportPointTravelWithinLimit(body,[x,y,z]))return null;
              lowest=Math.min(lowest,y);highest=Math.max(highest,y);
            }
            const bounds={minX:Math.min(...polygon.map(point=>point[0])),maxX:Math.max(...polygon.map(point=>point[0])),minZ:Math.min(...polygon.map(point=>point[1])),maxZ:Math.max(...polygon.map(point=>point[1]))};
            coverage.push({body,polygon,area,...bounds});totalArea+=area;
          }
          continue;
        }
        const convex=shape?.type===C.Shape.types.BOX?shape.convexPolyhedronRepresentation:shape;
        if(!(convex instanceof C.ConvexPolyhedron)||!Array.isArray(convex.vertices)||!Array.isArray(convex.faces)||
           convex.vertices.length<4||convex.vertices.length>64||convex.faces.length<4||convex.faces.length>66)return null;
        const position=body.position.clone(),offset=new C.Vec3();body.quaternion.vmult(body.shapeOffsets[shapeIndex],offset);position.vadd(offset,position);
        const orientation=body.quaternion.mult(body.shapeOrientations[shapeIndex]);
        const vertices=convex.vertices.map(vertex=>{
          if(!vertex||![vertex.x,vertex.y,vertex.z].every(Number.isFinite))throw new Error('invalid box support vertex');
          const world=new C.Vec3();orientation.vmult(vertex,world);position.vadd(world,world);return world.toArray();
        });
        for(const face of convex.faces){
          if(!Array.isArray(face)||face.length<3||face.length>64||face.some(index=>!Number.isInteger(index)||index<0||index>=vertices.length))return null;
          const first=vertices[face[0]],second=vertices[face[1]],third=vertices[face[2]],edgeA=second.map((value,axis)=>value-first[axis]),edgeB=third.map((value,axis)=>value-first[axis]);
          const faceNormal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],faceLength=Math.hypot(...faceNormal);
          if(!Number.isFinite(faceLength)||faceLength<1e-12)continue;
          const unit=faceNormal.map(value=>value/faceLength);
          if(unit[1]<CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y-1e-6)continue;
          const points=face.map(index=>vertices[index]);
          const planeTolerance=Math.max(1e-6,meshPrecision*2);
          if(points.some(point=>Math.abs((point[0]-planePoint[0])*planeNormal[0]+(point[1]-planePoint[1])*planeNormal[1]+(point[2]-planePoint[2])*planeNormal[2])>planeTolerance))continue;
          const polygon=clipPolygonToRectangle(points.map(point=>[point[0],point[2]]),minX,maxX,minZ,maxZ),area=polygonArea2D(polygon);
          if(area<=minimumCandidateArea)continue;
          if(++candidateCount>512)return null;
          for(const [x,z] of polygon){
            const y=planePoint[1]-(planeNormal[0]*(x-planePoint[0])+planeNormal[2]*(z-planePoint[2]))/planeNormal[1];
            if(!Number.isFinite(y)||!supportPointTravelWithinLimit(body,[x,y,z]))return null;
            lowest=Math.min(lowest,y);highest=Math.max(highest,y);
          }
          const bounds={minX:Math.min(...polygon.map(point=>point[0])),maxX:Math.max(...polygon.map(point=>point[0])),minZ:Math.min(...polygon.map(point=>point[1])),maxZ:Math.max(...polygon.map(point=>point[1]))};
          coverage.push({body,polygon,area,...bounds});totalArea+=area;
        }
      }
    }catch{return null;}
    const areaTolerance=Math.max(1e-10,footprintArea*1e-8,meshPrecision*(width+depth)),
      overlapTolerance=Math.max(1e-12,meshPrecision*(width+depth));
    if(!coverage.length||Math.abs(totalArea-footprintArea)>areaTolerance||!Number.isFinite(lowest)||!Number.isFinite(highest)||highest-lowest>CONTROLLER_STEP_DOWN_MAX_RAMP_VARIATION)return null;
    coverage.sort((a,b)=>a.minX-b.minX||a.minZ-b.minZ);
    const active=[];
    for(const current of coverage){
      for(let index=active.length-1;index>=0;index--)if(active[index].maxX<current.minX-1e-12)active.splice(index,1);
      for(const previous of active){
        if(previous.maxZ<current.minZ-1e-12||current.maxZ<previous.minZ-1e-12)continue;
        if(polygonArea2D(intersectConvexPolygons(previous.polygon,current.polygon))>overlapTolerance)return null;
        if(previous.body!==current.body){
          const seam=sharedPolygonBoundarySegment(previous.polygon,current.polygon);
          if(seam&&!supportsStayJoinedWithinStep(C,previous.body,current.body,seam,planePoint,planeNormal))return null;
        }
      }
      active.push(current);
    }
    return {highest,lowest,meshFacesByShape};
  }
  function intersectConvexPolygons(subject,clip) {
    let result=subject;
    let winding=0;for(let index=0;index<clip.length;index++){const a=clip[index],b=clip[(index+1)%clip.length];winding+=a[0]*b[1]-b[0]*a[1];}
    const sign=winding>=0?1:-1;
    for(let edge=0;edge<clip.length&&result.length;edge++){
      const a=clip[edge],b=clip[(edge+1)%clip.length],side=point=>sign*((b[0]-a[0])*(point[1]-a[1])-(b[1]-a[1])*(point[0]-a[0]));
      const next=[],inside=value=>value>=-1e-12;let previous=result[result.length-1],previousSide=side(previous),previousInside=inside(previousSide);
      for(const current of result){
        const currentSide=side(current),currentInside=inside(currentSide);
        if(currentInside!==previousInside){const denominator=previousSide-currentSide;if(Math.abs(denominator)>1e-18){const fraction=previousSide/denominator;next.push([previous[0]+(current[0]-previous[0])*fraction,previous[1]+(current[1]-previous[1])*fraction]);}}
        if(currentInside)next.push(current);
        previous=current;previousSide=currentSide;previousInside=currentInside;
      }
      result=next;
    }
    return result;
  }
  function meshCoversStepDownFootprint(C,body,shapeIndex,hit,minX,maxX,minZ,maxZ) {
    const shape=body.shapes[shapeIndex],width=maxX-minX,depth=maxZ-minZ,footprintArea=width*depth;
    if(!(shape instanceof C.Trimesh)||!Number.isFinite(footprintArea)||footprintArea<=1e-12||shape.indices.length%3!==0)return null;
    const planeNormal=hit.normal,normalLength=Math.hypot(...planeNormal);
    if(!Number.isFinite(normalLength)||normalLength<1e-9)return null;
    const normal=planeNormal.map(value=>value/normalLength),planePoint=hit.point,position=body.position.clone(),offset=new C.Vec3();
    body.quaternion.vmult(body.shapeOffsets[shapeIndex],offset);position.vadd(offset,position);
    const orientation=body.quaternion.mult(body.shapeOrientations[shapeIndex]),vertices=[new C.Vec3(),new C.Vec3(),new C.Vec3()],coverage=[],supportPlaneFaces=new Set();
    const planeTolerance=1e-6,areaTolerance=Math.max(1e-10,footprintArea*1e-8),overlapTolerance=Math.max(1e-12,footprintArea*1e-12);
    let totalArea=0,candidateCount=0;
    try{
      for(let index=0;index<shape.indices.length/3;index++){
        shape.getTriangleVertices(index,...vertices);
        const points=vertices.map(vertex=>{const world=new C.Vec3();orientation.vmult(vertex,world);position.vadd(world,world);return world.toArray();});
        if(!nondegenerateTriangle(points))continue;
        const lowerX=Math.min(...points.map(point=>point[0])),upperX=Math.max(...points.map(point=>point[0]));
        const lowerZ=Math.min(...points.map(point=>point[2])),upperZ=Math.max(...points.map(point=>point[2]));
        if(upperX<=minX+1e-12||lowerX>=maxX-1e-12||upperZ<=minZ+1e-12||lowerZ>=maxZ-1e-12)continue;
        const polygon=clipPolygonToRectangle(points.map(point=>[point[0],point[2]]),minX,maxX,minZ,maxZ),area=polygonArea2D(polygon);
        if(area<=areaTolerance*1e-4)continue;
        if(++candidateCount>CONTROLLER_STEP_DOWN_MESH_MAX_CANDIDATES)return null;
        const distances=points.map(point=>(point[0]-planePoint[0])*normal[0]+(point[1]-planePoint[1])*normal[1]+(point[2]-planePoint[2])*normal[2]);
        // A triangle that rises above the ray's plane inside the footprint may
        // be a localized bump between the nine controller probes.
        if(Math.max(...distances)>planeTolerance)return null;
        const edgeA=points[1].map((value,axis)=>value-points[0][axis]),edgeB=points[2].map((value,axis)=>value-points[0][axis]);
        const faceNormal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],faceLength=Math.hypot(...faceNormal);
        if(faceLength<1e-18)continue;
        const planeDot=(faceNormal[0]*normal[0]+faceNormal[1]*normal[1]+faceNormal[2]*normal[2])/faceLength;
        if(Math.max(...distances.map(Math.abs))<=planeTolerance&&Math.abs(planeDot)>=1-1e-6)supportPlaneFaces.add(index);
        const upward=faceNormal[1]/faceLength>=.5;
        if(!upward||Math.max(...distances.map(Math.abs))>planeTolerance)continue;
        if(planeDot<1-1e-6)continue;
        const bounds={minX:Math.min(...polygon.map(point=>point[0])),maxX:Math.max(...polygon.map(point=>point[0])),minZ:Math.min(...polygon.map(point=>point[1])),maxZ:Math.max(...polygon.map(point=>point[1]))};
        coverage.push({polygon,area,triangle:index,...bounds});totalArea+=area;
      }
    }catch{return null;}
    if(!coverage.length||Math.abs(totalArea-footprintArea)>areaTolerance)return null;
    coverage.sort((a,b)=>a.minX-b.minX||a.minZ-b.minZ);
    const active=[];
    for(const current of coverage){
      for(let index=active.length-1;index>=0;index--)if(active[index].maxX<current.minX-1e-12)active.splice(index,1);
      for(const previous of active){
        if(previous.maxZ<current.minZ-1e-12||current.maxZ<previous.minZ-1e-12)continue;
        if(polygonArea2D(intersectConvexPolygons(previous.polygon,current.polygon))>overlapTolerance)return null;
      }
      active.push(current);
    }
    return supportPlaneFaces;
  }

  function sphereStepDownFootprint(C,body,shapeIndex,minX,maxX,minZ,maxZ) {
    const shape=body.shapes[shapeIndex],radius=shape?.radius;
    if(!(shape instanceof C.Sphere)||!Number.isFinite(radius)||radius<=0||
       ![minX,maxX,minZ,maxZ].every(Number.isFinite)||maxX<=minX||maxZ<=minZ)return null;
    const offset=body.shapeOffsets[shapeIndex];
    if(!offset)return null;
    const center=body.position.clone(),worldOffset=new C.Vec3();
    body.quaternion.vmult(offset,worldOffset);center.vadd(worldOffset,center);
    const closestX=Math.max(minX,Math.min(maxX,center.x)),closestZ=Math.max(minZ,Math.min(maxZ,center.z));
    const nearestSquared=(closestX-center.x)**2+(closestZ-center.z)**2;
    const farthestX=Math.max(Math.abs(minX-center.x),Math.abs(maxX-center.x));
    const farthestZ=Math.max(Math.abs(minZ-center.z),Math.abs(maxZ-center.z));
    const farthestSquared=farthestX*farthestX+farthestZ*farthestZ,radiusSquared=radius*radius;
    if(!Number.isFinite(nearestSquared)||!Number.isFinite(farthestSquared)||farthestSquared>=radiusSquared)return null;
    const highest=center.y+Math.sqrt(radiusSquared-nearestSquared),lowest=center.y+Math.sqrt(radiusSquared-farthestSquared);
    if(!Number.isFinite(highest)||!Number.isFinite(lowest)||highest-lowest>CONTROLLER_STEP_DOWN_MAX_SURFACE_VARIATION)return null;
    return {highest};
  }

  function convexStepDownFootprint(C,body,shapeIndex,minX,maxX,minZ,maxZ) {
    const shape=body.shapes[shapeIndex],width=maxX-minX,depth=maxZ-minZ,footprintArea=width*depth;
    if(!(shape instanceof C.ConvexPolyhedron)||!Array.isArray(shape.vertices)||!Array.isArray(shape.faces)||
       shape.vertices.length<4||shape.vertices.length>256||shape.faces.length<4||shape.faces.length>128||
       ![minX,maxX,minZ,maxZ].every(Number.isFinite)||!Number.isFinite(footprintArea)||footprintArea<=1e-12)return null;
    const position=body.position.clone(),offset=new C.Vec3();body.quaternion.vmult(body.shapeOffsets[shapeIndex],offset);position.vadd(offset,position);
    const orientation=body.quaternion.mult(body.shapeOrientations[shapeIndex]),worldVertices=[];
    try{
      for(const vertex of shape.vertices){
        if(!vertex||![vertex.x,vertex.y,vertex.z].every(Number.isFinite))return null;
        const world=new C.Vec3();orientation.vmult(vertex,world);position.vadd(world,world);worldVertices.push(world.toArray());
      }
    }catch{return null;}
    const planeTolerance=1e-7,areaTolerance=Math.max(1e-10,footprintArea*1e-8),overlapTolerance=Math.max(1e-12,footprintArea*1e-12);
    const coverage=[],surfacePoints=[];let totalArea=0,lowest=Infinity,highest=-Infinity,candidateCount=0;
    try{
      for(const face of shape.faces){
        if(!Array.isArray(face)||face.length<3||face.some(index=>!Number.isInteger(index)||index<0||index>=worldVertices.length))return null;
        const first=worldVertices[face[0]],second=worldVertices[face[1]],third=worldVertices[face[2]],edgeA=second.map((value,axis)=>value-first[axis]),edgeB=third.map((value,axis)=>value-first[axis]);
        const normal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],normalLength=Math.hypot(...normal);
        if(!Number.isFinite(normalLength)||normalLength<1e-12)return null;
        for(const index of face)if(Math.abs(worldVertices[index].reduce((sum,value,axis)=>sum+(value-first[axis])*normal[axis],0)/normalLength)>planeTolerance)return null;
        const unit=normal.map(value=>value/normalLength);
        if(unit[1]<=1e-8)continue;
        const polygon=clipPolygonToRectangle(face.map(index=>[worldVertices[index][0],worldVertices[index][2]]),minX,maxX,minZ,maxZ),area=polygonArea2D(polygon);
        if(area<=areaTolerance*1e-4)continue;
        if(unit[1]<CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y-1e-6)return null;
        if(++candidateCount>shape.faces.length)return null;
        const bounds={minX:Math.min(...polygon.map(point=>point[0])),maxX:Math.max(...polygon.map(point=>point[0])),minZ:Math.min(...polygon.map(point=>point[1])),maxZ:Math.max(...polygon.map(point=>point[1]))};
        const points=polygon.map(([x,z])=>{
          const y=first[1]-(unit[0]*(x-first[0])+unit[2]*(z-first[2]))/unit[1];
          if(!Number.isFinite(y))throw new Error('non-finite convex support height');
          lowest=Math.min(lowest,y);highest=Math.max(highest,y);return [x,y,z];
        });
        coverage.push({polygon,area,...bounds});surfacePoints.push(...points);totalArea+=area;
      }
    }catch{return null;}
    if(!coverage.length||Math.abs(totalArea-footprintArea)>areaTolerance||highest-lowest>CONTROLLER_STEP_DOWN_MAX_RAMP_VARIATION)return null;
    coverage.sort((a,b)=>a.minX-b.minX||a.minZ-b.minZ);
    const active=[];
    for(const current of coverage){
      for(let index=active.length-1;index>=0;index--)if(active[index].maxX<current.minX-1e-12)active.splice(index,1);
      for(const previous of active){
        if(previous.maxZ<current.minZ-1e-12||current.maxZ<previous.minZ-1e-12)continue;
        if(polygonArea2D(intersectConvexPolygons(previous.polygon,current.polygon))>overlapTolerance)return null;
      }
      active.push(current);
    }
    return {highest,lowest,points:surfacePoints};
  }

  function trianglesOverlap(a,b) {
    const subtract=(left,right)=>[left[0]-right[0],left[1]-right[1],left[2]-right[2]];
    const cross=(left,right)=>[left[1]*right[2]-left[2]*right[1],left[2]*right[0]-left[0]*right[2],left[0]*right[1]-left[1]*right[0]];
    const edgesA=[subtract(a[1],a[0]),subtract(a[2],a[1]),subtract(a[0],a[2])];
    const edgesB=[subtract(b[1],b[0]),subtract(b[2],b[1]),subtract(b[0],b[2])];
    const normalA=cross(edgesA[0],edgesA[1]),normalB=cross(edgesB[0],edgesB[1]);
    if(Math.hypot(...normalA)<1e-18||Math.hypot(...normalB)<1e-18)return false;
    const axes=[normalA,normalB];
    for(const edgeA of edgesA){
      axes.push(cross(edgeA,normalA),cross(edgeA,normalB));
      for(const edgeB of edgesB)axes.push(cross(edgeA,edgeB));
    }
    for(const edgeB of edgesB)axes.push(cross(edgeB,normalA),cross(edgeB,normalB));
    for(const source of axes){
      const length=Math.hypot(...source);if(length<1e-18)continue;
      const axis=source.map(value=>value/length),project=triangle=>triangle.map(point=>point[0]*axis[0]+point[1]*axis[1]+point[2]*axis[2]);
      const pa=project(a),pb=project(b),minA=Math.min(...pa),maxA=Math.max(...pa),minB=Math.min(...pb),maxB=Math.max(...pb);
      const magnitude=Math.max(1,...pa.map(Math.abs),...pb.map(Math.abs)),tolerance=1e-8+8*Number.EPSILON*magnitude;
      if(maxA<minB-tolerance||maxB<minA-tolerance)return false;
    }
    return true;
  }

  function trimeshesOverlap(C,bodyA,indexA,bodyB,indexB,ignoredTriangles=null) {
    const meshA=bodyA.shapes[indexA],meshB=bodyB.shapes[indexB];
    const pose=(body,index)=>{
      const position=body.position.clone(),offset=new C.Vec3();body.quaternion.vmult(body.shapeOffsets[index],offset);position.vadd(offset,position);
      const orientation=body.quaternion.mult(body.shapeOrientations[index]),inverse=new C.Quaternion();orientation.conjugate(inverse);
      return {position,orientation,inverse};
    };
    const poseA=pose(bodyA,indexA),poseB=pose(bodyB,indexB),verticesA=[new C.Vec3(),new C.Vec3(),new C.Vec3()],verticesB=[new C.Vec3(),new C.Vec3(),new C.Vec3()];
    const worldPoint=(point,source,target)=>{source.vmult(point,target);poseA.position.vadd(target,target);};
    const toMeshB=(point,target)=>{point.vsub(poseB.position,target);poseB.inverse.vmult(target,target);};
    const candidates=[],seenA=new Set(),triangleIndexB=trimeshOverlapIndex(C,meshB);if(!triangleIndexB)return false;
    for(let triangleA=0;triangleA<meshA.indices.length/3;triangleA++){
      if(ignoredTriangles?.get(meshA)?.has(triangleA))continue;
      meshA.getTriangleVertices(triangleA,...verticesA);
      const sourcePoints=verticesA.map(vertex=>vertex.toArray());if(!nondegenerateTriangle(sourcePoints))continue;
      const key=triangleSurfaceKey(sourcePoints);if(seenA.has(key))continue;seenA.add(key);
      const localA=verticesA.map(vertex=>{const world=new C.Vec3();worldPoint(vertex,poseA.orientation,world);const local=new C.Vec3();toMeshB(world,local);return local.toArray();});
      const edgeA=localA[1].map((value,axis)=>value-localA[0][axis]),edgeB=localA[2].map((value,axis)=>value-localA[0][axis]);
      const normal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]],normalLength=Math.hypot(...normal);
      if(normalLength<1e-18)continue;
      const planeAxis=normal.map(value=>value/normalLength),planeProjections=localA.map(point=>point[0]*planeAxis[0]+point[1]*planeAxis[1]+point[2]*planeAxis[2]);
      const points=localA.flat(),magnitude=Math.max(1,...points.map(Math.abs)),padding=1e-8+8*Number.EPSILON*magnitude;
      const lower=[0,1,2].map(axis=>Math.min(localA[0][axis],localA[1][axis],localA[2][axis])-padding),upper=[0,1,2].map(axis=>Math.max(localA[0][axis],localA[1][axis],localA[2][axis])+padding);
      candidates.length=0;queryTrimeshOverlapIndex(triangleIndexB,lower,upper,candidates,planeAxis,Math.min(...planeProjections),Math.max(...planeProjections));
      for(const triangleB of candidates){
        if(ignoredTriangles?.get(meshB)?.has(triangleB))continue;
        meshB.getTriangleVertices(triangleB,...verticesB);
        if(trianglesOverlap(localA,verticesB.map(vertex=>vertex.toArray())))return true;
      }
    }
    return false;
  }

  class World {
    constructor({gravity=9.81, extent=null}={}) {
      const C = window.CANNON;
      if (!C) throw new Error('물리 라이브러리를 불러올 수 없습니다.');
      installTrimeshContacts(C);
      this.C = C;
      this.raw = new C.World();
      this.raw.gravity.set(0,-gravity,0);
      this.raw.allowSleep = true;
      this.raw.broadphase = new C.SAPBroadphase(this.raw);
      this.raw.solver.iterations = 14;
      this.raw.solver.tolerance = 1e-5;
      this.raw.defaultContactMaterial.contactEquationStiffness = 1e7;
      this.accumulator = 0;
      worlds.set(this,{owned:new Set(),records:new WeakMap(),shapeOwners:new WeakMap(),plans:new WeakMap(),receipts:new WeakMap(),impulseLimits:new Set(),joints:new Map(),kinematicStepDownUnsafeStep:new WeakMap(),logicalStep:0,activeLogicalStep:null,advancePhase:null,revision:0,busy:false,stepping:false,advancing:false,pending:null,disposed:false,stepContacts:null,
        overlapNarrowphase:null,overlapContacts:[],overlapFriction:[],
        configuration:cpFreeze({gravity,extent:extent?{rx:extent.rx,rz:extent.rz}:null}),ground:null,groundAuthority:null,groundPlacement:null,
        defaultMaterial:cpFreeze(cpMaterial(this.raw.defaultMaterial)),defaultContact:cpFreeze(cpDefaultContact(this.raw.defaultContactMaterial))});
      const ground = new C.Body({mass:0, material:new C.Material({friction:1,restitution:1})});
      if (extent) {
        ground.addShape(islandShape(C,extent));
        ground.position.y = -0.6;
      } else {
        ground.addShape(new C.Plane());
        ground.quaternion.setFromAxisAngle(new C.Vec3(1,0,0),-Math.PI/2);
      }
      this.raw.addBody(ground);
      const checkpointState=worlds.get(this);checkpointState.ground=ground;checkpointState.groundAuthority=cpAuthority(ground,C);checkpointState.groundPlacement=cpFreeze({position:ground.position.toArray(),quaternion:ground.quaternion.toArray()});cpRegisterBodyShapes(checkpointState,ground,C);
    }

    prepare(spec, center, half, fixedRotation=false) {
      const s=state(this);
      validateSpec(spec,center,half,fixedRotation);
      if(s.owned.size>=MAX_OWNED)fail('준비·비활성 본체를 포함해 512개까지입니다.');
      const {kind,mass,friction,bounce}=spec;
      const C = this.C;
      const body = new C.Body({
        mass:kind === 'dynamic' ? mass : 0,
        position:new C.Vec3(center.x,center.y,center.z),
        material:new C.Material({friction,restitution:bounce}),
        fixedRotation, allowSleep:kind==='dynamic'&&!fixedRotation,
        linearDamping:kind==='kinematic'?0:0.025, angularDamping:kind==='kinematic'?0:0.08
      });
      if(kind==='kinematic')body.type=C.Body.KINEMATIC;
      body.collisionFilterGroup=spec.collisionGroup??1;body.collisionFilterMask=spec.collisionMask??-1;
      for(const source of colliderShapes(this,spec,half,null))body.addShape(source.shape,new C.Vec3(...source.offset),new C.Quaternion(...source.orientation));
      const metadata=cpMetadata(body,C,spec,half,fixedRotation,null);
      s.owned.add(body);s.records.set(body,{status:'prepared',metadata,expectedCollisionMask:body.collisionFilterMask});cpRegisterBodyShapes(s,body,C);s.revision++;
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

    replaceHinges(entries, transaction) {
      const s=state(this,false);
      if(s.busy||s.stepping||s.pending&&s.pending!==transaction||!s.pending&&transaction!==undefined||s.advancing&&!transaction)fail('경첩은 해당 물리 변경 안에서만 교체할 수 있습니다.');
      const transactional=!!s.pending;
      if(!Array.isArray(entries)||entries.length>MAX_OWNED)fail('경첩 목록은 강체 512개까지입니다.');
      const next=new Map(),C=this.C;
      for(const entry of entries){
        if(!entry||typeof entry!=='object'||!['axisA,axisB,bodyA,bodyB,collideConnected,id,lowerLimit,maxForce,pivotA,pivotB,upperLimit','axisA,axisB,bodyA,bodyB,collideConnected,id,lowerLimit,maxForce,pivotA,pivotB,referenceRelative,upperLimit'].includes(Object.keys(entry).sort().join(',')))fail('경첩 연결 설정 형식을 확인하세요.');
        if(typeof entry.id!=='string'||!checkpointID.test(entry.id)||next.has(entry.id)||entry.bodyA===entry.bodyB)fail('경첩 액터 ID와 강체를 확인하세요.');
        owned(this,entry.bodyA,false);owned(this,entry.bodyB,false);
        const a=entry.bodyA,b=entry.bodyB;
        if(!Array.isArray(entry.pivotA)||!Array.isArray(entry.pivotB)||!Array.isArray(entry.axisA)||!Array.isArray(entry.axisB))fail('경첩 고정점과 축을 확인하세요.');
        for(const vector of [entry.pivotA,entry.pivotB,entry.axisA,entry.axisB])if(vector.length!==3||vector.some(n=>!Number.isFinite(n)||Math.abs(n)>20))fail('경첩 좌표 범위를 확인하세요.');
        const axisLength=axis=>Math.hypot(...axis);
        if(Math.abs(axisLength(entry.axisA)-1)>.001||Math.abs(axisLength(entry.axisB)-1)>.001||
          !Number.isFinite(entry.lowerLimit)||!Number.isFinite(entry.upperLimit)||entry.lowerLimit< -180||entry.upperLimit>180||entry.lowerLimit>entry.upperLimit||
          !Number.isFinite(entry.maxForce)||entry.maxForce<1||entry.maxForce>1e6||typeof entry.collideConnected!=='boolean')fail('경첩 축·각도 한계·최대 힘을 확인하세요.');
        const constraint=new C.HingeConstraint(a,b,{pivotA:new C.Vec3(...entry.pivotA),pivotB:new C.Vec3(...entry.pivotB),
          axisA:new C.Vec3(...entry.axisA),axisB:new C.Vec3(...entry.axisB),maxForce:entry.maxForce,collideConnected:entry.collideConnected});
        constraint.collideConnected=entry.collideConnected;
        let referenceRelative;
        if(entry.referenceRelative!==undefined){
          if(!Array.isArray(entry.referenceRelative)||entry.referenceRelative.length!==4||entry.referenceRelative.some(n=>!Number.isFinite(n))||Math.abs(Math.hypot(...entry.referenceRelative)-1)>.001)fail('경첩 기준 회전을 확인하세요.');
          referenceRelative=new C.Quaternion(...entry.referenceRelative);
        }else{
          const previous=s.joints.get(entry.id),inverse=a.quaternion.conjugate(new C.Quaternion());
          referenceRelative=previous?.bodyA===a&&previous?.bodyB===b?new C.Quaternion(...previous.referenceRelative):inverse.mult(b.quaternion);
        }
        next.set(entry.id,{id:entry.id,bodyA:a,bodyB:b,constraint,axisA:entry.axisA.slice(),referenceRelative:referenceRelative.toArray(),lowerLimit:entry.lowerLimit*Math.PI/180,
          upperLimit:entry.upperLimit*Math.PI/180,maxForce:entry.maxForce,collideConnected:entry.collideConnected,active:false});
      }
      const old=checkpoint(this);s.busy=true;
      try{
        for(const joint of s.joints.values())if(joint.active)this.raw.removeConstraint(joint.constraint);
        s.joints=next;
        for(const joint of next.values())if(joint.bodyA.world===this.raw&&joint.bodyB.world===this.raw){this.raw.addConstraint(joint.constraint);joint.active=true;}
        if(!transactional)s.revision++;
      }catch(error){restoreWorld(this,old);throw error;}
      finally{s.busy=false;}
    }

    updateHingeLimits(dt) {
      const s=state(this,false),C=this.C;
      for(const joint of s.joints.values()){
        if(!joint.active)continue;
        const {bodyA,bodyB,constraint}=joint;
        const inverse=bodyA.quaternion.conjugate(new C.Quaternion()),relative=inverse.mult(bodyB.quaternion),reference=new C.Quaternion(...joint.referenceRelative),delta=relative.mult(reference.conjugate(new C.Quaternion())),axis=joint.axisA;
        let angle=2*Math.atan2(delta.x*axis[0]+delta.y*axis[1]+delta.z*axis[2],delta.w);
        if(angle>Math.PI)angle-=2*Math.PI;else if(angle< -Math.PI)angle+=2*Math.PI;
        const worldAxis=bodyA.quaternion.vmult(new C.Vec3(...axis));
        const relativeSpeed=(bodyB.angularVelocity.x-bodyA.angularVelocity.x)*worldAxis.x+
          (bodyB.angularVelocity.y-bodyA.angularVelocity.y)*worldAxis.y+(bodyB.angularVelocity.z-bodyA.angularVelocity.z)*worldAxis.z;
        const predicted=angle+relativeSpeed*dt;
        let speed=0;
        if(joint.lowerLimit===joint.upperLimit){
          const error=joint.lowerLimit-predicted;
          speed=Math.max(-20,Math.min(20,error*Math.min(60,1/Math.max(dt,1e-6))));
        }else if(predicted<joint.lowerLimit){
          speed=Math.min(20,Math.max(.25,(joint.lowerLimit-predicted)*Math.min(60,1/Math.max(dt,1e-6))));
        }else if(predicted>joint.upperLimit){
          speed=-Math.min(20,Math.max(.25,(predicted-joint.upperLimit)*Math.min(60,1/Math.max(dt,1e-6))));
        }
        if(speed===0){if(constraint.motorEquation.enabled)constraint.disableMotor();}
        else{if(!constraint.motorEquation.enabled)constraint.enableMotor();constraint.setMotorSpeed(-speed);constraint.setMotorMaxForce(joint.maxForce);}
      }
    }

    capsuleShape(size) {
      state(this,false);
      if(!Array.isArray(size)||size.length!==3||!size.every(n=>Number.isFinite(n)&&n>=.05&&n<=20))fail('캡슐 크기는 0.05~20입니다.');
      return capsuleShape(this.C,size.map(n=>n/2));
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
        for(const joint of s.joints.values())if(joint.active){this.raw.removeConstraint(joint.constraint);joint.active=false;}
        for(const body of removed)if(body.world===this.raw){this.raw.removeBody(body);body.index=-1;}
        for(const body of plan.detach)s.records.set(body,{...s.records.get(body),status:'detached'});
        for(const body of plan.attach){
          const before=bodyCheckpoint(body);
          this.raw.addBody(body);
          // Cannon rewrites initialization/sleep clocks on add. Resuming a
          // detached body preserves motion; its sleep clock resumes now.
          const index=body.index;
          restoreCheckpoint(body,before);body.world=this.raw;body.index=index;body.timeLastSleepy=this.raw.time;
          s.records.set(body,{...s.records.get(body),status:'attached'});
        }
        for(const [id,joint] of [...s.joints]){
          if(plan.destroy.includes(joint.bodyA)||plan.destroy.includes(joint.bodyB)){s.joints.delete(id);continue;}
          if(joint.bodyA.world===this.raw&&joint.bodyB.world===this.raw){this.raw.addConstraint(joint.constraint);joint.active=true;}
        }
        cleanMembership(this,removed,pairs);
        // Sleeping bodies may have no current contact equations. Removing a
        // support must still wake nearby dynamics; an attached sleeper must
        // recheck supports that could have disappeared during suspension.
        wakeNeighbors(this,[...removed,...plan.attach],new Set(plan.attach));
        for(const body of plan.destroy){s.impulseLimits.delete(body);release(body);s.owned.delete(body);s.records.set(body,{status:'destroyed'});}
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
      s.impulseLimits.delete(body);release(body);s.owned.delete(body);s.records.set(body,{status:'destroyed'});s.revision++;
    }

    isAttached(body) { return owned(this,body,false).status==='attached'&&body.world===this.raw; }

    captureCheckpoint(options) { return captureCheckpoint(this,options); }

    snapshotBody(body) {
      owned(this,body,false);
      return {position:body.position.toArray(),quaternion:body.quaternion.toArray(),velocity:body.velocity.toArray(),angularVelocity:body.angularVelocity.toArray(),force:body.force.toArray(),torque:body.torque.toArray(),sleepState:body.sleepState,collisionFilterGroup:body.collisionFilterGroup,collisionFilterMask:body.collisionFilterMask,collisionResponse:body.collisionResponse};
    }

    restoreBody(body,value) {
      const s=state(this),record=owned(this,body);
      const keys=['position','quaternion','velocity','angularVelocity','force','torque','sleepState','collisionFilterGroup','collisionFilterMask','collisionResponse'];
      if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).length!==keys.length||keys.some(k=>!Object.hasOwn(value,k)))fail('물리 상태 형식을 확인하세요.');
      for(const k of keys.slice(0,6))if(!Array.isArray(value[k])||value[k].length!==(k==='quaternion'?4:3)||!Array.from(value[k]).every(Number.isFinite))fail('물리 상태 좌표를 확인하세요.');
      if(Math.abs(Math.hypot(...value.quaternion)-1)>1e-6||![0,1,2].includes(value.sleepState)||!['collisionFilterGroup','collisionFilterMask'].every(k=>Number.isInteger(value[k])&&value[k]>=-2147483648&&value[k]<=2147483647)||value.collisionFilterGroup!==record.metadata.spec.collisionGroup||![0,record.metadata.spec.collisionMask].includes(value.collisionFilterMask)||typeof value.collisionResponse!=='boolean')fail('물리 상태 회전·수면·충돌 플래그를 확인하세요.');
      for(const k of keys.slice(0,6))body[k].set(...value[k]);
      for(const k of keys.slice(6))body[k]=value[k];
      s.records.set(body,{...record,expectedCollisionMask:value.collisionFilterMask});
      body.previousPosition.copy(body.position);body.interpolatedPosition.copy(body.position);body.interpolatedQuaternion.copy(body.quaternion);
      body.timeLastSleepy=this.raw.time;body.aabbNeedsUpdate=true;body.updateInertiaWorld(true);this.raw.broadphase.dirty=true;s.revision++;
    }

    reshapeAffine(body,spec,half,matrix) {
      const s=state(this);owned(this,body);
      const next=colliderShapes(this,spec,half,matrix),retired=body.shapes.slice(),before=bodyCheckpoint(body);
      try{body.shapes=[];body.shapeOffsets=[];body.shapeOrientations=[];for(const source of next)body.addShape(source.shape,new this.C.Vec3(...source.offset),new this.C.Quaternion(...source.orientation));body.updateMassProperties();body.updateBoundingRadius();body.aabbNeedsUpdate=true;
        s.records.set(body,{...s.records.get(body),metadata:cpMetadata(body,this.C,spec,half,body.fixedRotation,matrix)});
        for(const shape of retired)cpRegisterShape(s,body,shape,this.C,0);cpRegisterBodyShapes(s,body,this.C);}
      catch(error){restoreCheckpoint(body,before);throw error;}
      if(body.world===this.raw)this.raw.broadphase.dirty=true;
      s.revision++;
    }

    setCollisionEnabled(body,enabled) {
      const s=state(this),record=owned(this,body);
      if(typeof enabled!=='boolean')fail('충돌 사용 여부는 참/거짓이어야 합니다.');
      if(body.collisionFilterGroup!==record.metadata.spec.collisionGroup||body.collisionFilterMask!==record.expectedCollisionMask)fail('외부에서 변경된 충돌 필터입니다.');
      const mask=enabled?record.metadata.spec.collisionMask:0;
      body.collisionFilterMask=mask;s.records.set(body,{...record,expectedCollisionMask:mask});body.wakeUp();
      if(body.world===this.raw)this.raw.broadphase.dirty=true;
      s.revision++;return enabled;
    }

    raycast(source,direction,distance,origin=null) {
      const s=state(this),record=owned(this,source,false);
      if(record.status!=='attached'||source.world!==this.raw||!this.raw.bodies.includes(source))fail('광선 원점은 월드에 등록된 활성 본체여야 합니다.');
      if(!Array.isArray(direction)||direction.length!==3||direction.some(value=>!Number.isFinite(value))||!Number.isFinite(distance)||distance<.05||distance>64)fail('광선 방향·거리는 유한한 XYZ와 0.05~64 범위여야 합니다.');
      if(source.collisionFilterGroup!==record.metadata.spec.collisionGroup||source.collisionFilterMask!==record.expectedCollisionMask)fail('광선 원점의 충돌 필터가 제작값과 다릅니다.');
      if(origin!==null&&(!origin||![origin.x,origin.y,origin.z].every(Number.isFinite)))fail('광선 시작 좌표는 유한한 XYZ여야 합니다.');
      const length=Math.hypot(...direction);
      if(!Number.isFinite(length)||length<1e-9)fail('광선 방향 벡터가 0입니다.');
      if(source.collisionFilterMask===0)return null;
      const from=(origin??source.position).clone(),to=from.clone(),scale=distance/length;
      to.x+=direction[0]*scale;to.y+=direction[1]*scale;to.z+=direction[2]*scale;
      const ray=new this.C.Ray(from,to),options={mode:this.C.Ray.ALL,skipBackfaces:true,collisionFilterGroup:source.collisionFilterGroup,collisionFilterMask:source.collisionFilterMask};
      let closest=null;
      // Cannon's normal raycast path asks the world's broadphase to sort and
      // refresh live AABBs. Query a private candidate list so expressions do
      // not change any simulation state merely by observing it.
      const queryWorld={broadphase:{aabbQuery:(_world,_bounds,bodies)=>{for(const body of this.raw.bodies)bodies.push(body);return bodies;}}};
      ray.intersectWorld(queryWorld,{...options,callback:result=>{
        if(!result?.body||result.body===source||!Number.isFinite(result.distance)||result.distance<0||result.distance>distance)return;
        if(!closest||result.distance<closest.distance){
          const shapeIndex=result.body.shapes.findIndex(shape=>shape===result.shape||shape.convexPolyhedronRepresentation===result.shape);
          closest={body:result.body,shapeIndex,distance:result.distance,point:result.hitPointWorld.toArray(),normal:result.hitNormalWorld.toArray()};
        }
      }});
      return closest;
    }

    overlaps(first,second,ignoredSecondShape=null,ignoredSecondMeshTriangles=null) {
      const s=state(this,false),a=owned(this,first,false),b=owned(this,second,false);
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 완료한 뒤 겹침을 조회하세요.');
      if(a.status!=='attached'||b.status!=='attached'||first.world!==this.raw||second.world!==this.raw||
         !this.raw.bodies.includes(first)||!this.raw.bodies.includes(second))fail('겹침 대상은 월드에 등록된 활성 본체여야 합니다.');
      const ignoredSecondShapes=ignoredSecondShape===null?null:new Set(Array.isArray(ignoredSecondShape)?ignoredSecondShape:[ignoredSecondShape]);
      if(ignoredSecondShapes&&Array.from(ignoredSecondShapes).some(shape=>!second.shapes.includes(shape)))fail('제외할 겹침 형상이 대상 본체에 없습니다.');
      if(ignoredSecondMeshTriangles!==null&&(!(ignoredSecondMeshTriangles instanceof Map)||Array.from(ignoredSecondMeshTriangles).some(([mesh,indices])=>
        !second.shapes.includes(mesh)||mesh.type!==this.C.Shape.types.TRIMESH||!(indices instanceof Set)||Array.from(indices).some(index=>!Number.isInteger(index)||index<0||index>=mesh.indices.length/3))))fail('제외할 메시 지원면을 확인하세요.');
      if(first.collisionFilterGroup!==a.metadata.spec.collisionGroup||first.collisionFilterMask!==a.expectedCollisionMask||
         second.collisionFilterGroup!==b.metadata.spec.collisionGroup||second.collisionFilterMask!==b.expectedCollisionMask)fail('외부에서 변경된 충돌 필터입니다.');
      if(first===second)return first.collisionFilterMask!==0;
      if(!first.collisionFilterMask||!second.collisionFilterMask||
         (first.collisionFilterGroup&second.collisionFilterMask)===0||
         (second.collisionFilterGroup&first.collisionFilterMask)===0)return false;
      if(first.position.distanceTo(second.position)>first.boundingRadius+second.boundingRadius)return false;
      for(let i=0;i<first.shapes.length;i++)if(first.shapes[i].type===this.C.Shape.types.TRIMESH)
        for(let j=0;j<second.shapes.length;j++)if(second.shapes[j].type===this.C.Shape.types.TRIMESH&&!ignoredSecondShapes?.has(second.shapes[j])&&trimeshesOverlap(this.C,first,i,second,j,ignoredSecondMeshTriangles))return true;
      if(!s.overlapNarrowphase)s.overlapNarrowphase=new this.C.Narrowphase(this.raw);
      const previousIgnoredTriangles=s.overlapNarrowphase.stepDownIgnoredTrimeshTriangles;
      if(ignoredSecondMeshTriangles)s.overlapNarrowphase.stepDownIgnoredTrimeshTriangles=ignoredSecondMeshTriangles;
      try{
        s.overlapNarrowphase.getContacts([first],[second],this.raw,s.overlapContacts,[],s.overlapFriction,[]);
        return s.overlapContacts.some(contact=>{
          if(!ignoredSecondShapes)return true;
          if(contact.bi===second&&ignoredSecondShapes.has(contact.si))return false;
          if(contact.bj===second&&ignoredSecondShapes.has(contact.sj))return false;
          return true;
        });
      }finally{
        if(previousIgnoredTriangles===undefined)delete s.overlapNarrowphase.stepDownIgnoredTrimeshTriangles;
        else s.overlapNarrowphase.stepDownIgnoredTrimeshTriangles=previousIgnoredTriangles;
        s.overlapContacts.length=0;s.overlapFriction.length=0;
        s.overlapNarrowphase.result=s.overlapContacts;s.overlapNarrowphase.frictionResult=s.overlapFriction;
        s.overlapNarrowphase.contactPointPool=[];s.overlapNarrowphase.frictionEquationPool=[];s.overlapNarrowphase.currentContactMaterial=null;
      }
    }

    findNavigationPath(body,destination,options={}) {
      const s=state(this),record=owned(this,body,false);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body)||record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC)fail('경로 탐색에는 연결된 동적 본체가 필요합니다.');
      if(!Array.isArray(destination)||destination.length!==3||destination.some(value=>!Number.isFinite(value)||Math.abs(value)>64))fail('경로 목적지는 -64~64 범위의 유한한 XYZ여야 합니다.');
      const cell=options.cellSize??.5,halfHeight=options.halfHeight;
      if(!Number.isFinite(cell)||cell<.25||cell>1||!Number.isFinite(halfHeight)||halfHeight<.05||halfHeight>20)fail('경로 탐색 간격·controller 높이를 확인하세요.');
      const start=body.position.clone(),startAABB=body.aabbNeedsUpdate,startFloor=this.raycast(body,[0,-1,0],Math.min(64,halfHeight+8));
      if(!startFloor||startFloor.normal[1]<.5)return null;
      if(Math.abs(start.y-(startFloor.point[1]+halfHeight))>.35)return null;
      const startY=startFloor.point[1],goalX=Math.round((destination[0]-start.x)/cell),goalZ=Math.round((destination[2]-start.z)/cell);
      if(Math.abs(destination[0]-start.x)>24||Math.abs(destination[2]-start.z)>24)return null;
      const margin=Math.ceil(4/cell),minX=Math.min(0,goalX)-margin,maxX=Math.max(0,goalX)+margin,minZ=Math.min(0,goalZ)-margin,maxZ=Math.max(0,goalZ)+margin;
      if((maxX-minX+1)*(maxZ-minZ+1)>4096)return null;
      const neighbors=[[-1,0,1],[0,-1,1],[0,1,1],[1,0,1],[-1,-1,Math.SQRT2],[-1,1,Math.SQRT2],[1,-1,Math.SQRT2],[1,1,Math.SQRT2]],cache=new Map(),key=(x,z)=>x+','+z;
      const probe=(x,z)=>{
        const id=key(x,z);if(cache.has(id))return cache.get(id);
        const px=start.x+x*cell,pz=start.z+z*cell;
        body.position.set(px,start.y+4,pz);body.aabbNeedsUpdate=true;
        const floor=this.raycast(body,[0,-1,0],8);
        if(!floor||floor.normal[1]<.5||Math.abs(floor.point[1]-startY)>.5){cache.set(id,null);return null;}
        body.position.set(px,floor.point[1]+halfHeight,pz);body.aabbNeedsUpdate=true;
        for(const other of s.owned){
          if(other===body||other===floor.body||other.world!==this.raw||!this.raw.bodies.includes(other))continue;
          if(!other.collisionFilterMask||!body.collisionFilterMask||(body.collisionFilterGroup&other.collisionFilterMask)===0||(other.collisionFilterGroup&body.collisionFilterMask)===0)continue;
          if(body.position.distanceTo(other.position)>body.boundingRadius+other.boundingRadius)continue;
          if(this.overlaps(body,other)){cache.set(id,null);return null;}
        }
        const result={x:px,y:body.position.y,z:pz,floorY:floor.point[1]};cache.set(id,result);return result;
      };
      const heuristic=(x,z)=>{const dx=Math.abs(goalX-x),dz=Math.abs(goalZ-z),small=Math.min(dx,dz);return Math.max(dx,dz)-small+small*Math.SQRT2;};
      const open=[],nodes=new Map(),startNode={x:0,z:0,g:0,h:heuristic(0,0),parent:null};
      const less=(a,b)=>a.g+a.h<b.g+b.h||a.g+a.h===b.g+b.h&&(a.h<b.h||a.h===b.h&&(a.x<b.x||a.x===b.x&&a.z<b.z));
      const push=node=>{let i=open.length;open.push(node);while(i){const p=(i-1)>>1;if(!less(node,open[p]))break;open[i]=open[p];i=p;open[i]=node;}};
      const pop=()=>{const first=open[0],last=open.pop();if(open.length){let i=0;open[0]=last;for(;;){const left=i*2+1,right=left+1;let best=i;if(left<open.length&&less(open[left],open[best]))best=left;if(right<open.length&&less(open[right],open[best]))best=right;if(best===i)break;const swap=open[i];open[i]=open[best];open[best]=swap;i=best;}}return first;};
      push(startNode);nodes.set(key(0,0),startNode);let found=null,expanded=0;
      try{
        while(open.length&&expanded<4096){
          const current=pop();if(current.closed)continue;current.closed=true;expanded++;
          if(current.x===goalX&&current.z===goalZ){found=current;break;}
          const here=current.x===0&&current.z===0?{floorY:startY}:probe(current.x,current.z);if(!here)continue;
          for(const [dx,dz,cost] of neighbors){
            const x=current.x+dx,z=current.z+dz;if(x<minX||x>maxX||z<minZ||z>maxZ)continue;
            const candidate=probe(x,z);if(!candidate||Math.abs(candidate.floorY-here.floorY)>.35)continue;
            if(dx&&dz&&(!probe(current.x+dx,current.z)||!probe(current.x,current.z+dz)))continue;
            const nodeKey=key(x,z),g=current.g+cost;let next=nodes.get(nodeKey);if(next?.closed||next&&g>=next.g)continue;
            if(!next){next={x,z,g,h:heuristic(x,z),parent:current};nodes.set(nodeKey,next);}else{next.g=g;next.parent=current;}
            push(next);
          }
        }
        if(!found)return null;
        const cells=[];for(let node=found;node;node=node.parent)cells.push(node);cells.reverse();
        const route=[];for(let i=1;i<cells.length;i++){const point=probe(cells[i].x,cells[i].z);if(!point)return null;route.push([point.x,point.y,point.z]);}
        const goal=probe(goalX,goalZ);if(!goal)return null;
        body.position.set(destination[0],goal.y,destination[2]);body.aabbNeedsUpdate=true;
        const exact=this.raycast(body,[0,-1,0],8);
        if(!exact||exact.normal[1]<.5||Math.abs(exact.point[1]-goal.floorY)>.35)return null;
        const exactCenter=[destination[0],exact.point[1]+halfHeight,destination[2]];
        if(Math.abs(exactCenter[1]-destination[1])>.35)return null;
        body.position.set(...exactCenter);body.aabbNeedsUpdate=true;
        for(const other of s.owned){
          if(other===body||other===exact.body||other.world!==this.raw||!this.raw.bodies.includes(other))continue;
          if(!other.collisionFilterMask||!body.collisionFilterMask||(body.collisionFilterGroup&other.collisionFilterMask)===0||(other.collisionFilterGroup&body.collisionFilterMask)===0)continue;
          if(body.position.distanceTo(other.position)<=body.boundingRadius+other.boundingRadius&&this.overlaps(body,other))return null;
        }
        if(!route.length||Math.hypot(route.at(-1)[0]-exactCenter[0],route.at(-1)[2]-exactCenter[2])>1e-6)route.push(exactCenter);
        return [[start.x,start.y,start.z],...route];
      }finally{body.position.copy(start);body.aabbNeedsUpdate=startAABB;}
    }

    applyImpulse(body, impulse) {
      const record=owned(this,body,false),s=worlds.get(this);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body))fail('충격량 대상은 이 월드에 연결된 본체여야 합니다.');
      if(record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!(body.mass>0))fail('충격량은 동적 강체에만 적용할 수 있습니다.');
      if(!Array.isArray(impulse)||impulse.length!==3||!impulse.every(value=>Number.isFinite(value)&&value>=-100&&value<=100))fail('월드 충격량 XYZ는 각각 -100~100 범위의 유한한 숫자여야 합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      if(body.sleepState!==this.C.Body.AWAKE)body.wakeUp();
      body.applyImpulse(new this.C.Vec3(impulse[0],impulse[1],impulse[2]),body.position.clone());
      limitImpulseVelocity(this,body,record.metadata);
      s.impulseLimits.add(body);
    }

    applyForce(body, force) {
      const record=owned(this,body,false),s=worlds.get(this);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body))fail('힘 대상은 이 월드에 연결된 본체여야 합니다.');
      if(record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!(body.mass>0))fail('힘은 동적 강체에만 적용할 수 있습니다.');
      if(!Array.isArray(force)||force.length!==3||!force.every(value=>Number.isFinite(value)&&value>=-100&&value<=100))fail('월드 힘 XYZ는 각각 -100~100 N 범위의 유한한 숫자여야 합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      if(body.sleepState!==this.C.Body.AWAKE)body.wakeUp();
      body.applyForce(new this.C.Vec3(force[0],force[1],force[2]),body.position.clone());
    }

    setLinearVelocity(body, velocity) {
      const record=owned(this,body,false),s=worlds.get(this);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body))fail('선속도 대상은 이 월드에 연결된 본체여야 합니다.');
      if(record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!(body.mass>0))fail('선속도는 동적 강체에만 설정할 수 있습니다.');
      if(!Array.isArray(velocity)||velocity.length!==3||!velocity.every(value=>Number.isFinite(value)&&value>=-MAX_LINEAR_VELOCITY&&value<=MAX_LINEAR_VELOCITY))fail('월드 선속도 XYZ는 각각 -100~100 m/s 범위의 유한한 숫자여야 합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      if(body.sleepState!==this.C.Body.AWAKE)body.wakeUp();
      body.velocity.set(velocity[0],velocity[1],velocity[2]);
    }

    setAngularVelocity(body, velocityDegrees) {
      const record=owned(this,body,false),s=worlds.get(this);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body))fail('각속도 대상은 이 월드에 연결된 본체여야 합니다.');
      if(record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!(body.mass>0))fail('각속도는 동적 강체에만 설정할 수 있습니다.');
      if(!Array.isArray(velocityDegrees)||velocityDegrees.length!==3||!velocityDegrees.every(value=>Number.isFinite(value)&&value>=-720&&value<=720))fail('월드 각속도 XYZ는 각각 -720~720 도/초 범위의 유한한 숫자여야 합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      if(body.sleepState!==this.C.Body.AWAKE)body.wakeUp();
      const radians=Math.PI/180;
      body.angularVelocity.set(velocityDegrees[0]*radians,velocityDegrees[1]*radians,velocityDegrees[2]*radians);
    }

    reset(body, center) {
      const s=state(this),record=owned(this,body);xyz(center);
      body.position.set(center.x,center.y,center.z);
      body.quaternion.set(0,0,0,1);
      body.velocity.setZero();
      body.angularVelocity.setZero();
      body.force.setZero();
      body.torque.setZero();
      body.aabbNeedsUpdate = true;
      body.updateInertiaWorld(true);
      body.wakeUp();
      this.raw.broadphase.dirty=true;
      if(record.metadata.spec.kind==='kinematic')markKinematicStepDownUnsafe(s,body);
      s.revision++;
    }

    supportVelocity(body,wasGrounded=false) {
      if(!body||body.world!==this.raw)return null;
      const s=state(this,false);
      let fallback=null;
      const movingSupports=new Map();
      for(const contact of this.raw.contacts){
        const isFirst=contact.bi===body;
        if(!isFirst&&contact.bj!==body)continue;
        const other=isFirst?contact.bj:contact.bi,sign=isFirst?-1:1;
        const nx=contact.ni.x*sign,ny=contact.ni.y*sign,nz=contact.ni.z*sign;
        if(ny<0.5)continue;
        const bodyArm=isFirst?contact.ri:contact.rj,otherArm=isFirst?contact.rj:contact.ri;
        const bodyX=body.velocity.x+body.angularVelocity.y*bodyArm.z-body.angularVelocity.z*bodyArm.y;
        const bodyY=body.velocity.y+body.angularVelocity.z*bodyArm.x-body.angularVelocity.x*bodyArm.z;
        const bodyZ=body.velocity.z+body.angularVelocity.x*bodyArm.y-body.angularVelocity.y*bodyArm.x;
        const otherX=other.velocity.x+other.angularVelocity.y*otherArm.z-other.angularVelocity.z*otherArm.y;
        const otherY=other.velocity.y+other.angularVelocity.z*otherArm.x-other.angularVelocity.x*otherArm.z;
        const otherZ=other.velocity.z+other.angularVelocity.x*otherArm.y-other.angularVelocity.y*otherArm.x;
        const bodyNormalSpeed=bodyX*nx+bodyY*ny+bodyZ*nz,otherNormalSpeed=otherX*nx+otherY*ny+otherZ*nz,
          separatingSpeed=bodyNormalSpeed-otherNormalSpeed,
          descendingKinematicSupport=wasGrounded&&other.type===this.C.Body.KINEMATIC&&otherNormalSpeed<-.15&&bodyNormalSpeed<.15;
        if(separatingSpeed>=0.15&&!descendingKinematicSupport)continue;
        const candidate={x:otherX,y:otherY,z:otherZ};
        if(!fallback)fallback=candidate;
        if(other.type!==this.C.Body.STATIC){
          let aggregate=movingSupports.get(other);
          if(!aggregate){aggregate={x:0,y:0,z:0,count:0};movingSupports.set(other,aggregate);}
          aggregate.x+=otherX;aggregate.y+=otherY;aggregate.z+=otherZ;aggregate.count++;
        }
      }
      let movingCount=0,movingX=0,movingY=0,movingZ=0;
      for(const aggregate of movingSupports.values()){
        movingX+=aggregate.x;movingY+=aggregate.y;movingZ+=aggregate.z;movingCount+=aggregate.count;
      }
      if(movingCount)return {x:movingX/movingCount,y:movingY/movingCount,z:movingZ/movingCount};
      if(fallback)return fallback;
      if(wasGrounded){
        const aabbNeedsUpdate=body.aabbNeedsUpdate;
        body.computeAABB();body.aabbNeedsUpdate=aabbNeedsUpdate;
        const footOffset=body.position.y-body.aabb.lowerBound.y;
        if(Number.isFinite(footOffset)&&footOffset>=.05&&footOffset<=64){
          const minX=body.aabb.lowerBound.x,maxX=body.aabb.upperBound.x,minZ=body.aabb.lowerBound.z,maxZ=body.aabb.upperBound.z,
            maxDistance=Math.min(64,footOffset+CONTROLLER_STEP_SUPPORT_TOLERANCE+CONTROLLER_STEP_SUPPORT_PENETRATION_TOLERANCE+(maxX-minX+maxZ-minZ)*Math.sqrt(3)),
            centerX=(minX+maxX)/2,centerZ=(minZ+maxZ)/2,
            samples=[[centerX,centerZ],...[[minX,minZ],[minX,centerZ],[minX,maxZ],[centerX,minZ],[centerX,maxZ],[maxX,minZ],[maxX,centerZ],[maxX,maxZ]]],nearbySupports=new Map();
          for(const [x,z] of samples){
            const hit=this.raycast(body,[0,-1,0],maxDistance,new this.C.Vec3(x,body.position.y,z));
            if(!hit||hit.body.type!==this.C.Body.KINEMATIC||hit.normal[1]<.5)continue;
            const support=hit.body,gap=body.aabb.lowerBound.y-hit.point[1],owner=s.records.get(support);
            if(!Number.isFinite(gap)||!s.owned.has(support)||owner?.status!=='attached'||owner.metadata?.spec?.kind!=='kinematic'||support.world!==this.raw||
               !cpRegisteredShape(s,support,support.shapes[hit.shapeIndex],hit.shapeIndex))continue;
            let aggregate=nearbySupports.get(support);
            if(!aggregate){aggregate={x:0,y:0,z:0,count:0,coverage:0};nearbySupports.set(support,aggregate);}
            aggregate.coverage++;
            if(gap< -CONTROLLER_STEP_SUPPORT_PENETRATION_TOLERANCE||gap>CONTROLLER_STEP_SUPPORT_TOLERANCE)continue;
            const armX=hit.point[0]-support.position.x,armY=hit.point[1]-support.position.y,armZ=hit.point[2]-support.position.z,
              vx=support.velocity.x+support.angularVelocity.y*armZ-support.angularVelocity.z*armY,
              vy=support.velocity.y+support.angularVelocity.z*armX-support.angularVelocity.x*armZ,
              vz=support.velocity.z+support.angularVelocity.x*armY-support.angularVelocity.y*armX,
              normalSpeed=vx*hit.normal[0]+vy*hit.normal[1]+vz*hit.normal[2];
            // A previous grounded state plus a continuous, registered footprint
            // also covers upward and tangential support motion when the tiny
            // step-down clearance temporarily removes contact equations.
            if(![vx,vy,vz,normalSpeed].every(Number.isFinite))continue;
            aggregate.x+=vx;aggregate.y+=vy;aggregate.z+=vz;aggregate.count++;
          }
          let selected=null;
          for(const aggregate of nearbySupports.values()){
            // A sloped plane can be close at only one corner while still
            // spanning the controller footprint. Require several registered
            // samples on that same body so one isolated corner cannot retain
            // support past a ledge.
            if(aggregate.count<1||aggregate.coverage<3)continue;
            if(!selected||aggregate.count>selected.count)selected=aggregate;
          }
          if(selected)return {x:selected.x/selected.count,y:selected.y/selected.count,z:selected.z/selected.count};
        }
      }
      return fallback;
    }

    isSupported(body,wasGrounded=false) {
      return this.supportVelocity(body,wasGrounded)!==null;
    }

    contactsForStep() {
      const s=state(this,false),contacts=s.stepContacts??this.raw.contacts;
      return contacts.map(pair=>({bi:pair.bi,bj:pair.bj}));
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

    driveNavigation(body, vx, vz, dt) {
      const s=state(this),record=owned(this,body);
      if(record.status!=='attached'||body.world!==this.raw||record.metadata.spec.kind!=='dynamic'||!body.fixedRotation)fail('경로 이동에는 고정 회전 동적 본체가 필요합니다.');
      if(!Number.isFinite(vx)||!Number.isFinite(vz)||!Number.isFinite(dt)||dt<0)fail('유효한 이동 입력이 필요합니다.');
      // NPC pathing must retain its commanded speed against authored ground friction.
      const dx=vx-body.velocity.x,dz=vz-body.velocity.z;
      const delta=Math.min(1,40*dt/(Math.hypot(dx,dz)||1));
      body.velocity.x+=dx*delta;body.velocity.z+=dz*delta;s.revision++;
    }

    lockNavigationBody(body) {
      const s=state(this),record=owned(this,body);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body)||record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC)fail('경로 이동에는 연결된 동적 본체가 필요합니다.');
      const rotationChanged=!body.fixedRotation||body.allowSleep;
      body.fixedRotation=true;body.allowSleep=false;body.angularVelocity.setZero();body.wakeUp();
      if(rotationChanged){body.updateMassProperties();body.updateInertiaWorld(true);body.aabbNeedsUpdate=true;}
      body.material.friction=0;
      const metadata=record.metadata;record.metadata=cpFreeze({...metadata,fixedRotation:true,inertiaBasis:cpInertiaBasis(body),authority:cpAuthority(body,this.C)});s.revision++;
    }

    stopNavigationDrive(body) {
      const s=state(this),record=owned(this,body);
      if(record.metadata.spec.kind!=='dynamic'||!body.fixedRotation)fail('경로 이동 대상은 고정 회전 동적 본체여야 합니다.');
      body.material.friction=record.metadata.spec.friction;
      const metadata=record.metadata;record.metadata=cpFreeze({...metadata,authority:cpAuthority(body,this.C)});s.revision++;
    }

    tryStepDown(body) {
      const s=state(this),record=owned(this,body,false);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body)||record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!body.fixedRotation)
        fail('계단 내려가기에는 연결된 고정 회전 동적 controller가 필요합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      const original=body.position.clone(),dirty=body.aabbNeedsUpdate;
      body.computeAABB();body.aabbNeedsUpdate=dirty;
      const footOffset=original.y-body.aabb.lowerBound.y;
      if(!Number.isFinite(footOffset)||footOffset<.05||footOffset>64)return false;
      const hit=this.raycast(body,[0,-1,0],Math.min(64,footOffset+CONTROLLER_STEP_HEIGHT+CONTROLLER_STEP_SUPPORT_TOLERANCE));
      if(!hit||![this.C.Body.STATIC,this.C.Body.KINEMATIC].includes(hit.body.type)||hit.normal[1]<.5)return false;
      const supportShape=hit.body.shapes[hit.shapeIndex];
      const supportRecord=s.records.get(hit.body),engineGround=hit.body===s.ground;
      const kinematicSupport=hit.body.type===this.C.Body.KINEMATIC;
      const activeStep=s.activeLogicalStep??s.logicalStep+1;
      if(kinematicSupport&&s.kinematicStepDownUnsafeStep.get(hit.body)===activeStep)return false;
      const projectSupport=s.owned.has(hit.body)&&supportRecord?.status==='attached'&&
        (supportRecord.metadata?.spec?.kind==='static'&&hit.body.type===this.C.Body.STATIC||
         supportRecord.metadata?.spec?.kind==='kinematic'&&kinematicSupport);
      if(!engineGround&&!projectSupport)return false;
      if(!cpShapeOwnership(s,hit.body)||!cpRegisteredShape(s,hit.body,supportShape,hit.shapeIndex))return false;
      const supportSpec=supportRecord?.metadata?.spec;
      const kinematicTravelWithinLimit=(point,supportBody=hit.body)=>{
        if(supportBody.type!==this.C.Body.KINEMATIC)return true;
        if(s.kinematicStepDownUnsafeStep.get(supportBody)===activeStep)return false;
        const armX=point[0]-supportBody.position.x,armY=point[1]-supportBody.position.y,armZ=point[2]-supportBody.position.z;
        // Bound a whole fixed-step material-point path, not its final
        // instantaneous velocity: translation can cancel omega x arm at the
        // endpoint while the point still travels a long arc during the step.
        const translationTravel=Math.hypot(supportBody.velocity.x,supportBody.velocity.y,supportBody.velocity.z)*STEP;
        const rotationArcTravel=Math.hypot(supportBody.angularVelocity.x,supportBody.angularVelocity.y,supportBody.angularVelocity.z)*Math.hypot(armX,armY,armZ)*STEP;
        const travelBound=translationTravel+rotationArcTravel;
        return Number.isFinite(travelBound)&&travelBound<=CONTROLLER_STEP_DOWN_MAX_KINEMATIC_TRAVEL;
      };
      if(!kinematicTravelWithinLimit(hit.point))return false;
      const sourceShape=hit.shapeIndex===0?supportSpec?.shape:supportSpec?.parts?.[hit.shapeIndex-1]?.shape;
      const primitive=[this.C.Shape.types.BOX,this.C.Shape.types.PLANE,this.C.Shape.types.SPHERE,this.C.Shape.types.CYLINDER].includes(supportShape?.type);
      const capsuleSupportShape=sourceShape==='capsule'&&supportShape instanceof this.C.ConvexPolyhedron,
        cylinderSupportShape=sourceShape==='cylinder'&&supportShape instanceof this.C.ConvexPolyhedron;
      const curvedSupport=[this.C.Shape.types.SPHERE,this.C.Shape.types.CYLINDER].includes(supportShape?.type)||capsuleSupportShape||cylinderSupportShape;
      const minX=body.aabb.lowerBound.x,maxX=body.aabb.upperBound.x,minZ=body.aabb.lowerBound.z,maxZ=body.aabb.upperBound.z;
      const sphereSupportShape=sourceShape==='sphere'&&supportShape.type===this.C.Shape.types.SPHERE;
      const sphereFootprint=sphereSupportShape?sphereStepDownFootprint(this.C,hit.body,hit.shapeIndex,minX,maxX,minZ,maxZ):null;
      if(sphereSupportShape&&!sphereFootprint)return false;
      const capsuleFootprint=capsuleSupportShape?convexStepDownFootprint(this.C,hit.body,hit.shapeIndex,minX,maxX,minZ,maxZ):null;
      const cylinderFootprint=cylinderSupportShape?convexStepDownFootprint(this.C,hit.body,hit.shapeIndex,minX,maxX,minZ,maxZ):null;
      if(cylinderSupportShape&&!cylinderFootprint)return false;
      const affineBox=supportShape?.type===this.C.Shape.types.CONVEXPOLYHEDRON&&sourceShape==='box';
      const engineGroundPoly=engineGround&&supportShape?.type===this.C.Shape.types.CONVEXPOLYHEDRON;
      // Static and bounded-motion kinematic Trimesh landings share the exact
      // full-footprint plane test; the moving path also checks every sample's
      // contact-point travel before committing the vertical snap.
      const meshSupport=supportShape?.type===this.C.Shape.types.TRIMESH&&sourceShape==='mesh';
      if(!supportShape||(!primitive&&!affineBox&&!engineGroundPoly&&!meshSupport&&!capsuleSupportShape&&!cylinderSupportShape))return false;
      try{cpBodyAuthority(hit.body,engineGround?s.groundAuthority:supportRecord.metadata.authority,this.C);}catch{return false;}
      if(kinematicSupport&&capsuleFootprint&&capsuleFootprint.points.some(point=>!kinematicTravelWithinLimit(point)))return false;
      if(kinematicSupport&&cylinderFootprint&&cylinderFootprint.points.some(point=>!kinematicTravelWithinLimit(point)))return false;
      const registeredRampShape=index=>{
        const shape=hit.body.shapes[index];
        if(!shape||!cpRegisteredShape(s,hit.body,shape,index))return null;
        if(engineGround)return shape.type===this.C.Shape.types.CONVEXPOLYHEDRON?shape:null;
        const registeredSource=index===0?supportSpec.shape:supportSpec.parts?.[index-1]?.shape;
        if(meshSupport)return index===hit.shapeIndex&&registeredSource==='mesh'&&shape.type===this.C.Shape.types.TRIMESH?shape:null;
        if(registeredSource==='box'&&[this.C.Shape.types.BOX,this.C.Shape.types.CONVEXPOLYHEDRON].includes(shape.type))return shape;
        if(registeredSource==='capsule'&&shape instanceof this.C.ConvexPolyhedron)return shape;
        if(registeredSource==='cylinder'&&shape instanceof this.C.ConvexPolyhedron)return shape;
        return null;
      };
      const meshSupportPlaneFaces=meshSupport?meshCoversStepDownFootprint(this.C,hit.body,hit.shapeIndex,hit,body.aabb.lowerBound.x,body.aabb.upperBound.x,body.aabb.lowerBound.z,body.aabb.upperBound.z):null;
      const firstRampShape=registeredRampShape(hit.shapeIndex);
      let rampCoverage=Boolean(firstRampShape),rampSampleCount=1,rampLowest=hit.point[1],rampHighest=hit.point[1],rampSamePlane=true,alternateShapeSeen=false,crossBodyRamp=false;
      const rampSupportBodies=new Map(firstRampShape?[[hit.body,new Set([firstRampShape])]]:[]);
      const rememberRampShape=(supportBody,shape)=>{
        let shapes=rampSupportBodies.get(supportBody);
        if(!shapes){shapes=new Set();rampSupportBodies.set(supportBody,shapes);}
        shapes.add(shape);
      };
      const crossBodyRampShape=(supportBody,index)=>{
        const shape=supportBody.shapes[index],owner=s.records.get(supportBody),spec=owner?.metadata?.spec;
        if(!s.owned.has(supportBody)||owner?.status!=='attached'||supportBody.world!==this.raw||
           ![this.C.Body.STATIC,this.C.Body.KINEMATIC].includes(supportBody.type)||
           spec?.kind!==(supportBody.type===this.C.Body.STATIC?'static':'kinematic')||!shape||
           supportBody.collisionFilterGroup!==spec.collisionGroup||supportBody.collisionFilterMask!==owner.expectedCollisionMask||
           !cpShapeOwnership(s,supportBody)||!cpRegisteredShape(s,supportBody,shape,index))return null;
        if(supportBody.type===this.C.Body.KINEMATIC&&s.kinematicStepDownUnsafeStep.get(supportBody)===activeStep)return null;
        const source=index===0?spec.shape:spec.parts?.[index-1]?.shape;
        const box=source==='box'&&[this.C.Shape.types.BOX,this.C.Shape.types.CONVEXPOLYHEDRON].includes(shape.type),
          capsule=source==='capsule'&&shape instanceof this.C.ConvexPolyhedron,
          cylinder=source==='cylinder'&&shape instanceof this.C.ConvexPolyhedron;
        const mesh=source==='mesh'&&shape.type===this.C.Shape.types.TRIMESH;
        if(!box&&!capsule&&!cylinder&&!mesh)return null;
        try{cpBodyAuthority(supportBody,owner.metadata.authority,this.C);}catch{return null;}
        return shape;
      };
      const recordRampSample=sample=>{
        rampSampleCount++;rampLowest=Math.min(rampLowest,sample.point[1]);rampHighest=Math.max(rampHighest,sample.point[1]);
        if(Math.hypot(sample.normal[0]-hit.normal[0],sample.normal[1]-hit.normal[1],sample.normal[2]-hit.normal[2])>1e-6)rampSamePlane=false;
        const distance=(sample.point[0]-hit.point[0])*hit.normal[0]+(sample.point[1]-hit.point[1])*hit.normal[1]+(sample.point[2]-hit.point[2])*hit.normal[2];
        if(Math.abs(distance)>1e-6)rampSamePlane=false;
      };
      for(const other of this.raw.bodies){
        if(other===body||other===hit.body||other===s.ground)continue;
        const otherRecord=s.records.get(other);
        if(!s.owned.has(other)||otherRecord?.status!=='attached')return false;
      }
      let lowestSupport=hit.point[1],highestSupport=hit.point[1];
      for(let xIndex=0;xIndex<3;xIndex++)for(let zIndex=0;zIndex<3;zIndex++){
        if(xIndex===1&&zIndex===1)continue;
        const x=minX+(maxX-minX)*xIndex*.5,z=minZ+(maxZ-minZ)*zIndex*.5;
        const sample=this.raycast(body,[0,-1,0],Math.min(64,footOffset+CONTROLLER_STEP_HEIGHT+CONTROLLER_STEP_SUPPORT_TOLERANCE),new this.C.Vec3(x,original.y,z));
        if(!sample){rampCoverage=false;if(curvedSupport)return false;continue;}
        if(sample.body!==hit.body){
          const baseIsRegisteredSupport=(sourceShape==='box'&&[this.C.Shape.types.BOX,this.C.Shape.types.CONVEXPOLYHEDRON].includes(supportShape.type))||
            (sourceShape==='capsule'&&supportShape instanceof this.C.ConvexPolyhedron)||
            (sourceShape==='cylinder'&&supportShape instanceof this.C.ConvexPolyhedron)||
            (sourceShape==='mesh'&&supportShape.type===this.C.Shape.types.TRIMESH);
          const crossShape=baseIsRegisteredSupport&&
            sample.normal[1]>=CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y-1e-6?crossBodyRampShape(sample.body,sample.shapeIndex):null;
          if(!crossShape||!kinematicTravelWithinLimit(sample.point,sample.body))return false;
          alternateShapeSeen=true;crossBodyRamp=true;rememberRampShape(sample.body,crossShape);recordRampSample(sample);
          lowestSupport=Math.min(lowestSupport,sample.point[1]);highestSupport=Math.max(highestSupport,sample.point[1]);
          continue;
        }
        if(sample.body.type===this.C.Body.KINEMATIC&&!kinematicTravelWithinLimit(sample.point,sample.body))return false;
        if(sample.shapeIndex!==hit.shapeIndex){
          alternateShapeSeen=true;
          const shape=registeredRampShape(sample.shapeIndex);
          if(!shape){rampCoverage=false;if(curvedSupport)return false;continue;}
          if(sample.body.type!==hit.body.type||sample.normal[1]<.5){rampCoverage=false;continue;}
          rememberRampShape(hit.body,shape);recordRampSample(sample);continue;
        }
        if(sample.body.type!==hit.body.type||sample.normal[1]<.5)return false;
        lowestSupport=Math.min(lowestSupport,sample.point[1]);highestSupport=Math.max(highestSupport,sample.point[1]);
        const rampShape=registeredRampShape(sample.shapeIndex);
        if(!rampShape)rampCoverage=false;
        else rememberRampShape(hit.body,rampShape);
        if(rampShape||sphereFootprint||capsuleFootprint||cylinderFootprint)recordRampSample(sample);
      }
      const crossBodyRampFootprint=crossBodyRamp?registeredSupportsCoverStepDownFootprint(this.C,
        Array.from(rampSupportBodies,([supportBody,shapes])=>Array.from(shapes,shape=>({body:supportBody,shapeIndex:supportBody.shapes.indexOf(shape)}))).flat(),
        hit,minX,maxX,minZ,maxZ,kinematicTravelWithinLimit):null;
      if(crossBodyRamp&&!crossBodyRampFootprint)return false;
      // A capsule can cover only part of the controller footprint near a seam.
      // Allow that partial shape envelope only when the registered cross-body
      // planar union proves complete, non-overlapping coverage of the remainder.
      if(capsuleSupportShape&&!capsuleFootprint&&!crossBodyRampFootprint)return false;
      if(meshSupport&&!crossBodyRamp&&!meshSupportPlaneFaces)return false;
      if(kinematicSupport&&((!rampCoverage&&!sphereFootprint&&!capsuleFootprint&&!cylinderFootprint)||rampSampleCount!==9))return false;
      const variation=crossBodyRampFootprint?crossBodyRampFootprint.highest-crossBodyRampFootprint.lowest:highestSupport-lowestSupport;
      const rampVariation=crossBodyRampFootprint?crossBodyRampFootprint.highest-crossBodyRampFootprint.lowest:rampHighest-rampLowest;
      // A complete footprint on one registered coplanar box surface can span compound parts; landing on its high edge prevents clipping.
      const completeRampPlane=rampCoverage&&rampSampleCount===9&&rampSamePlane&&hit.normal[1]>=CONTROLLER_STEP_DOWN_MIN_RAMP_NORMAL_Y-1e-6&&rampVariation<=CONTROLLER_STEP_DOWN_MAX_RAMP_VARIATION;
      const shallowPlanarRamp=completeRampPlane&&rampVariation>CONTROLLER_STEP_DOWN_MAX_SURFACE_VARIATION;
      const compoundFlatPlane=alternateShapeSeen&&completeRampPlane&&rampVariation<=CONTROLLER_STEP_DOWN_MAX_SURFACE_VARIATION;
      const compoundRamp=shallowPlanarRamp||compoundFlatPlane;
      if(alternateShapeSeen&&!compoundRamp)return false;
      if(variation>CONTROLLER_STEP_DOWN_MAX_SURFACE_VARIATION&&!shallowPlanarRamp&&!sphereFootprint&&!capsuleFootprint&&!cylinderFootprint)return false;
      let landingHeight=hit.point[1];
      if(sphereFootprint)landingHeight=sphereFootprint.highest;
      else if(capsuleFootprint)landingHeight=capsuleFootprint.highest;
      else if(cylinderFootprint)landingHeight=cylinderFootprint.highest;
      else if(crossBodyRampFootprint)landingHeight=crossBodyRampFootprint.highest;
      else if(compoundRamp||meshSupport)landingHeight=rampHighest;
      const foot=original.y-footOffset,drop=foot-landingHeight;
      if(drop<=1e-4||drop>CONTROLLER_STEP_HEIGHT+.001)return false;
      let committed=false;
      try{
        const crossBodyMeshFaces=crossBodyRampFootprint?.meshFacesByShape;
        const crossBodyMeshSupport=Boolean(crossBodyMeshFaces?.size);
        const meshLanding=meshSupport||crossBodyMeshSupport;
        body.position.y=landingHeight+footOffset+((meshLanding||sphereFootprint||capsuleFootprint||cylinderFootprint)?CONTROLLER_STEP_DOWN_MESH_CLEARANCE:0);body.aabbNeedsUpdate=true;
        const ignoredMeshTriangles=crossBodyRamp?crossBodyMeshFaces:
          meshSupport?new Map([[supportShape,meshSupportPlaneFaces]]):null;
        for(const other of s.owned){
          if(other===body||s.records.get(other)?.status!=='attached'||other.world!==this.raw||!this.raw.bodies.includes(other))continue;
          if((body.collisionFilterGroup&other.collisionFilterMask)===0||(other.collisionFilterGroup&body.collisionFilterMask)===0)continue;
          if(body.position.distanceTo(other.position)>body.boundingRadius+other.boundingRadius)continue;
          const supportShapes=Array.from(rampSupportBodies.get(other)||[]);
          const ignoredShapes=meshSupport&&other===hit.body&&!crossBodyRamp?null:
            crossBodyRamp||compoundRamp?supportShapes.filter(shape=>shape.type!==this.C.Shape.types.TRIMESH):other===hit.body?supportShape:null;
          const bodyMeshTriangles=ignoredMeshTriangles?new Map(Array.from(ignoredMeshTriangles).filter(([mesh])=>other.shapes.includes(mesh))):null;
          if(this.overlaps(body,other,ignoredShapes,bodyMeshTriangles?.size?bodyMeshTriangles:null))return false;
        }
        this.raw.broadphase.dirty=true;s.revision++;committed=true;
        return true;
      }finally{
        if(!committed){body.position.copy(original);body.aabbNeedsUpdate=dirty;}
      }
    }

    tryStepUp(body, displacement, heading) {
      const s=state(this),record=owned(this,body,false);
      if(record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body)||record.metadata.spec.kind!=='dynamic'||body.type!==this.C.Body.DYNAMIC||!body.fixedRotation)fail('계단 이동 대상은 연결된 고정 회전 동적 강체여야 합니다.');
      if(!Array.isArray(displacement)||displacement.length!==2||!displacement.every(Number.isFinite))fail('계단 이동에는 유한한 수평 이동량이 필요합니다.');
      if(!Array.isArray(heading)||heading.length!==2||!heading.every(Number.isFinite))fail('계단 이동에는 유한한 입력 방향이 필요합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      const length=Math.hypot(...displacement),headingLength=Math.hypot(...heading);if(length<1e-9||headingLength<1e-9)return false;
      const direction=[heading[0]/headingLength,heading[1]/headingLength];
      const blocking=this.raw.contacts.some(contact=>{
        if(contact.bi!==body&&contact.bj!==body)return false;
        const other=contact.bi===body?contact.bj:contact.bi;
        if(other.type===this.C.Body.DYNAMIC)return false;
        const normal=contact.bi===body?contact.ni:contact.ni.negate(new this.C.Vec3());
        return Math.abs(normal.y)<0.5&&normal.x*direction[0]+normal.z*direction[1]>0.2;
      });
      if(!blocking)return false;

      const original=body.position.clone(),dirty=body.aabbNeedsUpdate;
      const halfHeight=original.y-body.aabb.lowerBound.y;
      const halfWidth=body.aabb.upperBound.x-original.x,halfDepth=body.aabb.upperBound.z-original.z;
      const forwardRadius=Math.abs(direction[0])*halfWidth+Math.abs(direction[1])*halfDepth;
      const attempts=Math.ceil((CONTROLLER_STEP_HEIGHT+CONTROLLER_STEP_SUPPORT_TOLERANCE)/CONTROLLER_STEP_RESOLUTION);
      let accepted=false;
      try{
        for(let index=1;index<=attempts;index++){
          const lift=index*CONTROLLER_STEP_RESOLUTION;
          body.position.set(original.x+displacement[0],original.y+lift,original.z+displacement[1]);
          let blocked=false;
          for(const other of s.owned){
            if(other===body||other.world!==this.raw||!this.raw.bodies.includes(other))continue;
            if((body.collisionFilterGroup&other.collisionFilterMask)===0||(other.collisionFilterGroup&body.collisionFilterMask)===0)continue;
            if(body.position.distanceTo(other.position)>body.boundingRadius+other.boundingRadius)continue;
            if(this.overlaps(body,other)){blocked=true;break;}
          }
          if(blocked)continue;
          const candidate=body.position.clone();
          body.position.x+=direction[0]*forwardRadius;body.position.z+=direction[1]*forwardRadius;
          let hit;
          try{hit=this.raycast(body,[0,-1,0],Math.min(64,halfHeight+CONTROLLER_STEP_HEIGHT+CONTROLLER_STEP_SUPPORT_TOLERANCE));}
          finally{body.position.copy(candidate);}
          if(!hit||hit.body.type===this.C.Body.DYNAMIC||hit.normal[1]<0.5)continue;
          const originalFoot=original.y-halfHeight,stepRise=hit.point[1]-originalFoot;
          if(stepRise>CONTROLLER_STEP_HEIGHT+CONTROLLER_STEP_HEIGHT_EPSILON)continue;
          const supportGap=body.position.y-halfHeight-hit.point[1];
          if(supportGap< -CONTROLLER_STEP_SUPPORT_PENETRATION_TOLERANCE||supportGap>CONTROLLER_STEP_SUPPORT_TOLERANCE)continue;
          body.position.set(original.x,original.y+lift,original.z);
          body.aabbNeedsUpdate=true;s.revision++;accepted=true;
          return true;
        }
      }finally{
        if(!accepted){body.position.copy(original);body.aabbNeedsUpdate=dirty;}
      }
      return false;
    }

    driveKinematic(body, position, quaternion) {
      const s=state(this),record=owned(this,body,false);
      if(record.metadata.spec.kind!=='kinematic'||body.type!==this.C.Body.KINEMATIC||body.world!==this.raw||!this.raw.bodies.includes(body))fail('등록된 키네마틱 본체만 이동할 수 있습니다.');
      if(!Array.isArray(position)||position.length!==3||!position.every(Number.isFinite)||position.some(value=>Math.abs(value)>1e6)||
         !Array.isArray(quaternion)||quaternion.length!==4||!quaternion.every(Number.isFinite)||Math.abs(Math.hypot(...quaternion)-1)>1e-6)fail('키네마틱 목표 변환을 확인하세요.');
      const dt=STEP, target=quaternion, current=body.quaternion, px=body.position.x,py=body.position.y,pz=body.position.z;
      body.velocity.set((position[0]-px)/dt,(position[1]-py)/dt,(position[2]-pz)/dt);
      // World-space shortest-arc angular velocity from the current to target orientation.
      let x=-target[3]*current.x+target[0]*current.w-target[1]*current.z+target[2]*current.y;
      let y=-target[3]*current.y+target[1]*current.w-target[2]*current.x+target[0]*current.z;
      let z=-target[3]*current.z+target[2]*current.w-target[0]*current.y+target[1]*current.x;
      let w=target[3]*current.w+target[0]*current.x+target[1]*current.y+target[2]*current.z;
      if(w<0){x=-x;y=-y;z=-z;w=-w;}
      const angle=2*Math.acos(Math.max(-1,Math.min(1,w))),sin=Math.sqrt(Math.max(0,1-w*w));
      if(angle<1e-9||sin<1e-9)body.angularVelocity.setZero();
      else body.angularVelocity.set(x/sin*angle/dt,y/sin*angle/dt,z/sin*angle/dt);
      if(body.sleepState!==this.C.Body.AWAKE)body.wakeUp();
      s.revision++;
    }

    markKinematicStepDownUnsafe(body) {
      const s=state(this),record=owned(this,body,false);
      if(record.metadata.spec.kind!=='kinematic'||body.type!==this.C.Body.KINEMATIC||record.status!=='attached'||body.world!==this.raw||!this.raw.bodies.includes(body))
        fail('계단 하향 보정 제한에는 연결된 등록 키네마틱 본체가 필요합니다.');
      if(s.busy||s.stepping||s.pending)fail('진행 중인 물리 변경을 먼저 완료하세요.');
      // Updates before integration guard the current step; updates after the
      // controller check guard the next one. No-op drives never clear a mark.
      markKinematicStepDownUnsafe(s,body);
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
          const logicalStep=s.logicalStep+1;
          s.activeLogicalStep=logicalStep;s.advancePhase='before';
          const proceed=before?.(STEP);
          state(this); // A before-step callback must finish its transaction.
          if (proceed===false) { this.accumulator=0; break; }
          finalizePendingImpulseLimits(this,s);
          const substeps=collisionSubsteps(this,STEP,s),substep=STEP/substeps;
          const forces=this.raw.bodies.map(body=>({body,force:body.force.clone(),torque:body.torque.clone()})),contacts=new Map();
          s.advancePhase='step';
          s.stepping=true;
          try{
            for(let index=0;index<substeps;index++){
              if(index)for(const entry of forces){entry.body.force.copy(entry.force);entry.body.torque.copy(entry.torque);}
              this.updateHingeLimits(substep);
              this.raw.step(substep);
              for(const contact of this.raw.contacts){
                const first=contact.bi.index<=contact.bj.index?contact.bi:contact.bj,second=first===contact.bi?contact.bj:contact.bi;
                contacts.set(first.index+':'+second.index,{bi:first,bj:second});
              }
            }
            s.stepContacts=[...contacts.values()];
          }finally{s.stepping=false;s.revision++;}
          s.logicalStep=logicalStep;s.advancePhase='after';
          after?.(STEP);
          for(const body of s.owned){const marked=s.kinematicStepDownUnsafeStep.get(body);if(marked!==undefined&&marked<=logicalStep)s.kinematicStepDownUnsafeStep.delete(body);}
          s.activeLogicalStep=null;s.advancePhase=null;
        }
      }finally{s.activeLogicalStep=null;s.advancePhase=null;s.advancing=false;}
    }

    dispose() {
      const s=worlds.get(this);
      if(s.disposed)return;
      state(this);
      const bodies=new Set([...s.owned,...this.raw.bodies]),saved=checkpoint(this);
      s.busy=true;
      try{
        for(const joint of s.joints.values())if(joint.active)this.raw.removeConstraint(joint.constraint);
        s.joints.clear();
        for(const body of this.raw.bodies.slice())this.raw.removeBody(body);
        cleanMembership(this,bodies,[]);
        for(const body of bodies)release(body);
        s.owned.clear();s.impulseLimits.clear();s.disposed=true;this.accumulator=0;s.revision++;
      }catch(error){restoreWorld(this,saved);throw error;}
      finally{s.busy=false;}
    }
  }

  window.VibePhysics = {World, prepareCheckpoint, fixedStep:STEP, limits:Object.freeze({activeBodies:MAX_BODIES,ownedBodies:MAX_OWNED,controllerStepHeight:CONTROLLER_STEP_HEIGHT})};
})();
