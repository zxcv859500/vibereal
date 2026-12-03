/* Authoritative gameplay. Only plain scene data, input, and snapshots cross the process boundary. */
(() => {
  'use strict';

  const yaw = 0.34;
  const defaultProps = new Map(Object.entries({
    tree: [0.22, 1.45], rock: [0.6, 0.92], lamp: [0.16, 1.72], platform: [1, 0.99]
  }));
  const defaultBody = {kind:'static', shape:'box', mass:1, friction:0.5, bounce:1};
  // Diagnostic capture is bounded independently of live gameplay. Exhaustion
  // makes history incomplete; it must never reject a valid actor transaction.
  const generationOriginLimits=Object.freeze({generations:4096,rawNodes:16384});

  function quaternion(yaw, roll = 0) {
    const sy = Math.sin(yaw / 2), cy = Math.cos(yaw / 2);
    const sz = Math.sin(roll / 2), cz = Math.cos(roll / 2);
    return [sy * sz, sy * cz, cy * sz, cy * cz];
  }

  function create(source, colliders = [], projectFunctions = [], context, execution = {}) {
    if(!execution||typeof execution!=='object'||Array.isArray(execution)||Object.keys(execution).some(k=>k!=='deferStart')||(Object.hasOwn(execution,'deferStart')&&typeof execution.deferStart!=='boolean'))throw new Error('게임 시작 옵션을 확인하세요.');
    let started=false;
    const H=globalThis.VibeTransforms;
    const lifecycle=context===undefined?null:globalThis.VibeSimulationLifecycle.create(source,context);
    let registry=lifecycle?.registry,mutating=false,ready=false,physicsStepping=false,disposed=false;
    let generationHistory=lifecycle?(lifecycle.generationHistory||{initialNextGeneration:registry.snapshot().nextGeneration,
      rawNodeCount:0,omittedFromGeneration:null,generations:Object.freeze([])}):null;
    if(lifecycle)source={...source,objects:lifecycle.objects};
    let authored=source.objects.map(o=>({...o,rotation:o.rotation?.slice(),scale3:o.scale3?.slice()}));
    let originalByID=new Map(authored.map(o=>[o.id,o]));
    const active=id=>!registry||registry.isActive(registry.reference(id));
    const adapter=lifecycle?{
      reference:id=>disposed?null:registry.reference(id),resolve:ref=>disposed?null:registry.resolve(ref),exists:ref=>!disposed&&registry.exists(ref),isActive:ref=>!disposed&&registry.isActive(ref),
      snapshot:()=>registry.snapshot(),transactional:true,object:id=>disposed?null:originalByID.get(id)||null,spawn:(request,intent)=>spawn(request,intent),destroy:ref=>destroy(ref),setActive:(ref,enabled)=>setActive(ref,enabled)
    }:undefined;
    const preparedBehavior=source.logic||lifecycle?.programs!==undefined||execution.deferStart?globalThis.VibeBehavior.create(source,action=>perform(action),projectFunctions,readProperty,{read:readTransform,validate:validateTransform},adapter,lifecycle?.programs):null;
    for(const o of authored){const restored=preparedBehavior?.state.transforms[o.id];if(restored?.position)[o.x,o.y,o.z]=restored.position;if(restored?.rotation)o.rotation=restored.rotation.slice();}
    let bases=H.world(authored);
    const scene={...source,objects:authored.map(o=>{
      const m=bases.get(o.id), p=H.position(m);
      return {...o,x:p[0],y:p[1],z:p[2],scale:Math.max(...H.lengths(m))};
    })};
    const modern=source.version>=4||!!lifecycle;
    const extent = globalThis.VibeEngine.bounds(source);
    const controlled=o=>o.type==='player'||!!o.components?.controller;
    let actor = scene.objects.find(o => controlled(o)&&active(o.id));
    let props = scene.objects.filter(o => !controlled(o)&&(defaultProps.has(o.type)||o.components?.collider));
    if (!actor&&!lifecycle) throw new Error('플레이어가 필요합니다.');
    const rule = scene.rules?.mode || 'collect';
    let triggers = scene.objects.filter(o => ['crystal','hazard','gate'].includes(o.type));
    if(lifecycle&&source.visit&&(!Array.isArray(source.visit.hidden)||new Set(source.visit.hidden).size!==source.visit.hidden.length))throw new Error('방문 숨김 목록을 확인하세요.');
    const collected = new Set(scene.visit?.hidden || []);
    const hidden = new Set(triggers.filter(o => o.type === 'crystal' && collected.has(o.id)).map(o => o.id));
    let collectedCount=lifecycle?lifecycle.collected:hidden.size;
    if(lifecycle&&(collected.size!==hidden.size||hidden.size>collectedCount))throw new Error('방문 수집 기록과 살아 있는 수정 또는 누적 점수가 다릅니다.');
    lifecycle?.checkDraw(registry,hidden,preparedBehavior?.state.visible);
    const poses = new Map();
    const arrival = triggers.find(o => o.type === 'gate' && o.id === scene.arrivalGateId&&active(o.id)) || actor || {x:0,y:0,z:0};
    const blockedGates = new Set();
    let portal = null;
    function insideGate(gate, x, y, z, transform=bases.get(gate.id)) {
      if(!actor||!active(gate.id))return false;
      if(modern) {
        const inverse=H.inverse(transform), p=H.point(inverse,[x,y,z]);
        const radius=actor.scale*Math.max(...H.lengths(inverse));
        return Math.hypot(p[0],p[2])<.94+.22*radius && p[1]<2.2 && p[1]>-.8*radius;
      }
      return Math.hypot(x-gate.x,z-gate.z) < .94*gate.scale + .22*actor.scale &&
        y-gate.y < 2.2*gate.scale && y-gate.y > -.8*actor.scale;
    }
    if (Object.hasOwn(scene,'arrivalGateId')) {
      for (const gate of triggers)
        if (gate.type === 'gate' && insideGate(gate,arrival.x,arrival.y,arrival.z)) blockedGates.add(gate.id);
    }
    function addPose(o, rotation = 0) {
      const pose = {id:o.id, p:[o.x, o.y, o.z], q:quaternion(rotation)};
      poses.set(o.id, pose);
      return pose;
    }
    let initialFacing=modern&&actor ? Math.atan2(bases.get(actor.id)[8],bases.get(actor.id)[10]) : 0;
    let facing = modern ? initialFacing : 0.65, stepTime = 0;
    let player = actor?addPose(actor, facing):null, pos = player?player.p:[0,0,0];
    [pos[0],pos[1],pos[2]] = [arrival.x,arrival.y,arrival.z];
    if (rule === 'survive') {
      for (const o of triggers) if (o.type === 'hazard') addPose(o);
    }
    let timer = scene.rules?.seconds || 60, playTime = 0, visitTime = 0;
    if (Number.isFinite(scene.visit?.remaining)) timer = Math.max(0, Math.min(timer,scene.visit.remaining));
    let mode = 'play', gateHint = false;
    let message = rule==='custom' ? 'E키로 상호작용하세요.' : rule === 'race' ? '시간 안에 관문에 도착하세요.' : rule === 'survive' ? '시간이 끝날 때까지 가시 덤불을 피하세요.' :
      scene.goal === 0 ? '관문으로 이동하세요.' : '수정을 모아 관문에 도착하세요.';
    let keys = new Set(), lastJump = 0,lastInteract=0, jumpPending = false, paused = false, interactions=0;
    let airSpeed = 0, grounded = arrival.y === 0;
    let world, playerBody;
    let height = 0.6 * (actor?.scale||1),rigid = [],bodyInfo=new Map();
    let playerOffset=[0,height,0],behavior;
    let speed=actor?.components?.controller?.speed ?? scene.speed;
    let attached=[];
    let cameraFocus=lifecycle?lifecycle.camera.focus.slice():[0,0,0];
    if(actor)cameraFocus=pos.slice();
    if (lifecycle || modern || scene.physics || props.some(o => o.body)) {
      world = new globalThis.VibePhysics.World({gravity:scene.physics?.gravity ?? 9.81, extent});
      if(lifecycle){
        const prepared=[];
        try{
          for(const o of authored){
            const made=prepareBody(o,bases.get(o.id),registry.resolve(registry.reference(o.id)));
            if(!made)continue;
            prepared.push(made.info.body);bodyInfo.set(o.id,made.info);
            if(made.pose)poses.set(o.id,made.pose);
            if(made.rigid)rigid.push(made.rigid);
            if(made.attached)attached.push(made.info);
          }
          const receipt=world.commitChange(world.prepareChange({attach:[...bodyInfo].filter(([id])=>active(id)).map(([,entry])=>entry.body),detach:[],destroy:[]}));
          world.finalizeChange(receipt);
          if(actor){player=poses.get(actor.id);pos=player.p;playerBody=bodyInfo.get(actor.id).body;playerOffset=H.vector(bodyInfo.get(actor.id).base,bodyInfo.get(actor.id).localOffset);}
        }catch(error){world.dispose();throw error;}
      }else{
      if(actor){
        playerBody = world.add({kind:'dynamic', shape:'box', mass:7, friction:0, bounce:0},
        {x:arrival.x, y:arrival.y + height, z:arrival.z}, {x:0.25 * actor.scale, y:height, z:0.25 * actor.scale}, true);
      const controllerCollider=actor.components?.collider;
      if(controllerCollider){
        playerOffset=H.vector(bases.get(actor.id),controllerCollider.offset);
        const half=Object.fromEntries(['x','y','z'].map((k,i)=>[k,controllerCollider.size[i]/2]));
        world.reshapeAffine(playerBody,controllerCollider,half,bases.get(actor.id));
        playerBody.mass=controllerCollider.mass;playerBody.material.friction=controllerCollider.friction;playerBody.material.restitution=controllerCollider.bounce;playerBody.updateMassProperties();
        playerBody.position.set(arrival.x+playerOffset[0],arrival.y+playerOffset[1],arrival.z+playerOffset[2]);
        bodyInfo.set(actor.id,{body:playerBody,spec:controllerCollider,half,localOffset:controllerCollider.offset.slice()});
      } else bodyInfo.set(actor.id,{body:playerBody});
      }
      const byId = new Map(colliders.map(c => [c.id, c]));
      for (const o of props) {
        const original=originalByID.get(o.id), base=bases.get(o.id);
        const [radius, h] = defaultProps.get(o.type)||[.5,1];
        let half = [radius * o.scale, h * o.scale / 2, radius * o.scale];
        let offset = [0, half[1], 0];
        const component=o.components?.collider,specification=component||o.body||defaultBody;
        if (component) {half=component.size.map(n=>n/2);offset=component.offset.slice();}
        else if (o.body) {
          const spec = byId.get(o.id);
          const vector = a => Array.isArray(a) && a.length === 3 && a.every(Number.isFinite);
          if (!spec || !vector(spec.half) || !vector(spec.offset) || spec.half.some(n => n < 0)) {
            throw new Error('충돌 형상을 읽을 수 없습니다. ' + o.id);
          }
          half = spec.half;
          offset = spec.offset;
        }
        let center = {x:o.x + offset[0], y:o.y + offset[1], z:o.z + offset[2]};
        let localOffset;
        if(modern) {
          const divisor=component?1:o.body ? original.scale : o.scale;
          half=half.map(n=>n/divisor);localOffset=offset.map(n=>n/divisor);
          offset=H.vector(base,localOffset);
          const p=H.point(base,localOffset);center={x:p[0],y:p[1],z:p[2]};
        }
        const body = modern ? world.addAffine(specification,center,{x:half[0],y:half[1],z:half[2]},base) :
          world.add(o.body || defaultBody, center, {x:half[0], y:half[1], z:half[2]});
        const info={id:o.id,body,base,localOffset,spec:specification,half:{x:half[0],y:half[1],z:half[2]}};bodyInfo.set(o.id,info);
        if(modern && specification.kind!=='dynamic')attached.push(info);
        if (specification.kind === 'dynamic') {
          rigid.push({id:o.id,pose:addPose(o), body, center, offset:new world.C.Vec3(...offset), rotated:new world.C.Vec3()});
        }
      }
      }
    }

    function prepareBody(o,matrix,record){
      const isController=controlled(o);
      if(!isController&&!defaultProps.has(o.type)&&!o.components?.collider)return null;
      const prototype=lifecycle.prototype(record.prototypeId),component=o.components?.collider;
      let spec,half,localOffset;
      if(component){spec=component;half=component.size.map(n=>n/2);localOffset=component.offset.slice();}
      else if(isController){spec={kind:'dynamic',shape:'box',mass:7,friction:0,bounce:0};half=[.25,.6,.25];localOffset=[0,.6,0];}
      else if(o.body){spec=o.body;half=prototype.collider.half.slice();localOffset=prototype.collider.offset.slice();}
      else {const [radius,h]=defaultProps.get(o.type);spec=defaultBody;half=[radius,h/2,radius];localOffset=[0,h/2,0];}
      const offset=H.vector(matrix,localOffset),position=H.position(matrix);
      if(!ready&&isController&&o.id===actor?.id)[position[0],position[1],position[2]]=[arrival.x,arrival.y,arrival.z];
      const center={x:position[0]+offset[0],y:position[1]+offset[1],z:position[2]+offset[2]},size=Object.fromEntries(['x','y','z'].map((key,i)=>[key,half[i]]));
      const body=world.prepareAffine(spec,center,size,matrix,isController);
      const info={id:o.id,body,base:matrix.slice(),localOffset,spec,half:size};
      let pose;
      if(isController||spec.kind==='dynamic')pose={id:o.id,p:position,q:[0,0,0,1]};
      return {info,pose,attached:!isController&&spec.kind!=='dynamic',
        ...(spec.kind==='dynamic'&&!isController?{rigid:{id:o.id,pose,body,center,offset:new world.C.Vec3(...offset),rotated:new world.C.Vec3()}}:{})};
    }

    function checkPlannedFrame(logic,registration,objects,matrices,positions,controller){
      const hiddenIDs=new Set([...hidden].filter(id=>objects.some(o=>o.id===id)));
      for(const [id,visible] of Object.entries(logic.visible))if(!visible)hiddenIDs.add(id);
      const candidate=lifecycle.restoreRegistry(registration);
      for(const o of objects)if(!candidate.isActive(candidate.reference(o.id)))hiddenIDs.add(o.id);
      const camera={controller:controller?candidate.reference(controller.id):null,focus:controller?H.position(matrices.get(controller.id)):cameraFocus.slice()};
      const frame={visitEpoch:'x'.repeat(64),resourceRevision:9007199254740991,
        playTime:Math.round(visitTime*1e9)/1e9,status:{mode,collected:collectedCount,goal:scene.goal,remaining:['collect','custom'].includes(rule)?null:Math.ceil(timer),message},
        registry:registration,camera,hidden:[...hiddenIDs],logic,
        poses:objects.map(o=>{const matrix=matrices.get(o.id),pose=positions.get(o.id);return {id:o.id,p:H.position(matrix),q:pose?pose.q.slice():H.orientation(matrix),matrix:matrix.slice()};})};
      // A portal can follow spawn in this same tick. Reserve both duplicated
      // visit snapshots and worst legal wire identity/sequence spellings.
      frame.status.message='<'.repeat(240);
      frame.portal={levelId:'x'.repeat(64),actorId:'x'.repeat(64)};
      frame.visit={hidden:[...hidden].filter(id=>objects.some(o=>o.id===id)),remaining:['collect','custom'].includes(rule)?null:timer,logic,lifecycle:{registry:registration,placements:lifecycle.placements(objects),camera,collected:collectedCount}};
      const packet={version:5,type:'frame',seq:9007199254740990,frame};
      // Go's JSON writer escapes HTML and line separators, including RawMessage.
      const json=JSON.stringify(packet).replace(/[<>&\u2028\u2029]/g,c=>'\\u'+c.charCodeAt(0).toString(16).padStart(4,'0'));
      let bytes=1;for(const c of json){const n=c.codePointAt(0);bytes+=n<128?1:n<2048?2:n<65536?3:4;}
      if(bytes>512*1024)throw new Error('전체 실행 프레임 512 KiB 예산을 초과했습니다.');
    }
    function planGenerationOrigin(change,behaviorPlan){
      if(generationHistory.omittedFromGeneration!==null)return generationHistory;
      const origin=behaviorPlan?behavior.planSpawnOrigin(behaviorPlan):null;
      const rawNodes=origin?0:change.added.length,generation=change.rootRef.generation;
      if(generationHistory.generations.length>=generationOriginLimits.generations||
        generationHistory.rawNodeCount+rawNodes>generationOriginLimits.rawNodes){
        return {...generationHistory,omittedFromGeneration:generation};
      }
      let entry;
      if(origin)entry={generation,kind:'program',programId:origin.programId};
      else{
        // Capture the registry's validated, owned allocation result, not a
        // mutable request or a program guessed from matching prototypes.
        const records=new Map(change.snapshot.actors.map(record=>[record.id,record]));
        const indices=new Map(change.added.map((ref,index)=>[ref.actorId,index]));
        const nodes=change.added.map((ref,index)=>{
          const record=records.get(ref.actorId);
          return Object.freeze({prototypeId:record.prototypeId,...(index?{parentIndex:indices.get(record.parentId)}:{})});
        });
        entry={generation,kind:'raw',nodes:Object.freeze(nodes)};
      }
      return {...generationHistory,rawNodeCount:generationHistory.rawNodeCount+rawNodes,
        generations:Object.freeze([...generationHistory.generations,Object.freeze(entry)])};
    }
    function generationOrigins(){
      if(disposed||!ready||mutating||physicsStepping)throw new Error('확정된 실행 세계에서만 생성 출처를 조회할 수 있습니다.');
      const current=registry.snapshot(),history=generationHistory;
      // History is immutable and is not added to existing frame/visit payloads.
      return Object.freeze({version:1,session:current.session,levelId:current.levelId,
        initialNextGeneration:history.initialNextGeneration,nextGeneration:current.nextGeneration,
        complete:history.initialNextGeneration===1&&history.omittedFromGeneration===null,
        omittedFromGeneration:history.omittedFromGeneration,generations:history.generations});
    }
    function lifecycleChange(kind,value,enabled,intent){
      if(!lifecycle||!ready)throw new Error('실행 액터 수명을 아직 변경할 수 없습니다.');
      if(mutating||physicsStepping)throw new Error('물리 처리 또는 다른 수명 변경 중에는 액터를 변경할 수 없습니다.');
      mutating=true;
      const created=[];let receipt,behaviorReceipt,committed=false,previous;
      try{
        const request=kind==='spawn'?lifecycle.nodeRequest(value):null;
        const plan=kind==='spawn'?registry.planSpawn(request):kind==='destroy'?registry.planDestroy(value):registry.planSetActive(value,enabled);
        const preview=registry.inspectPlan(plan);
        if(!preview.changed)return registry.commit(plan);
        const before=registry.snapshot(),currentMatrices=matrices(),addedIDs=new Set(preview.added.map(ref=>ref.actorId));
        const removedIDs=new Set(preview.removed.map(ref=>ref.actorId));
        const nextObjects=preview.snapshot.actors.map(record=>{
          if(!addedIDs.has(record.id))return originalByID.get(record.id);
          const index=preview.added.findIndex(ref=>ref.actorId===record.id);
          return lifecycle.objectFor(record,value.nodes[index].transform,value.nodes[index].portal);
        });
        const nextByID=new Map(nextObjects.map(o=>[o.id,o]));
        lifecycle.checkObjects(nextObjects);
        const candidateRegistry=lifecycle.restoreRegistry(preview.snapshot);
        lifecycle.checkDraw(candidateRegistry,hidden,behavior?.state.visible);
        const overrides=new Map([...poses.keys()].filter(id=>nextByID.has(id)).map(id=>[id,currentMatrices.get(id)]));
        const nextMatrices=H.world(nextObjects,overrides);
        const nextBases=new Map([...bases].filter(([id])=>nextByID.has(id)));
        const nextPoses=new Map([...poses].filter(([id])=>nextByID.has(id)));
        const nextBodies=new Map([...bodyInfo].filter(([id])=>nextByID.has(id)));
        const nextRigid=rigid.filter(info=>nextByID.has(info.id));let nextAttached=attached.filter(info=>nextByID.has(info.id));
        for(const record of preview.snapshot.actors)if(addedIDs.has(record.id)){
          const object=nextByID.get(record.id),matrix=nextMatrices.get(record.id);nextBases.set(record.id,matrix);
          const made=prepareBody(object,matrix,record);
          if(made){
            created.push(made.info.body);nextBodies.set(record.id,made.info);
            if(made.pose)nextPoses.set(record.id,made.pose);
            if(made.rigid)nextRigid.push(made.rigid);
            if(made.attached)nextAttached.push(made.info);
          }
          if(object.type==='hazard'&&rule==='survive'&&!nextPoses.has(record.id))nextPoses.set(record.id,{id:record.id,p:H.position(matrix),q:[0,0,0,1]});
        }
        const replacedBodies=[];
        for(const ref of preview.activated){
          const old=bodyInfo.get(ref.actorId);
          if(!old||controlled(nextByID.get(ref.actorId))||old.spec?.kind==='dynamic')continue;
          const made=prepareBody(nextByID.get(ref.actorId),nextMatrices.get(ref.actorId),candidateRegistry.resolve(ref));
          made.info.body.collisionFilterMask=old.body.collisionFilterMask;
          created.push(made.info.body);replacedBodies.push(old.body);nextBodies.set(ref.actorId,made.info);
          nextAttached=nextAttached.filter(info=>info.id!==ref.actorId);nextAttached.push(made.info);
        }
        const nextController=preview.snapshot.actors.find(record=>controlled(nextByID.get(record.id))&&candidateRegistry.isActive(candidateRegistry.reference(record.id)));
        const changedController=(actor?.id||null)!==(nextController?.id||null);
        if(changedController){
          // Once a controller stops being driven, its last displayed orientation
          // becomes its own base. The next controller starts with zero yaw delta.
          for(const id of [actor?.id,nextController?.id])if(id&&nextByID.has(id)&&nextPoses.has(id)){
            const matrix=currentMatrices.get(id)||nextMatrices.get(id);
            nextBases.set(id,matrix.slice());nextPoses.set(id,{id,p:H.position(matrix),q:[0,0,0,1]});
          }
        }
        const attach=preview.added.filter(ref=>candidateRegistry.isActive(ref)).map(ref=>nextBodies.get(ref.actorId)?.body).filter(Boolean);
        attach.push(...preview.activated.map(ref=>nextBodies.get(ref.actorId)?.body).filter(Boolean));
        const detach=preview.deactivated.map(ref=>bodyInfo.get(ref.actorId)?.body).filter(Boolean);
        const destroyBodies=preview.removed.map(ref=>bodyInfo.get(ref.actorId)?.body).filter(Boolean).concat(replacedBodies);
        const physicsPlan=world.prepareChange({attach,detach,destroy:destroyBodies});
        const candidate={snapshot:()=>candidateRegistry.snapshot(),reference:id=>candidateRegistry.reference(id),exists:ref=>candidateRegistry.exists(ref),resolve:ref=>candidateRegistry.resolve(ref),isActive:ref=>candidateRegistry.isActive(ref),object:id=>nextByID.get(id)||null};
        const behaviorPlan=behavior?.prepareChange(preview,candidate,intent);
        if(behaviorPlan)checkPlannedFrame(behavior.planSnapshot(behaviorPlan),preview.snapshot,nextObjects,nextMatrices,nextPoses,nextController);
        const nextGenerationHistory=kind==='spawn'?planGenerationOrigin(preview,behaviorPlan):generationHistory;
        previous={registry:before,authored,originalByID,bases,poses:new Map(poses),bodyInfo,rigid,attached,objects:scene.objects,props,triggers,actor,player,pos,playerBody,playerOffset,height,speed,initialFacing,facing,stepTime,grounded,cameraFocus:cameraFocus.slice(),jumpPending,interactions,airSpeed,gateHint,hidden:[...hidden],blockedGates:[...blockedGates]};
        receipt=world.commitChange(physicsPlan);
        const result=registry.commit(plan);committed=true;
        if(behaviorPlan)behaviorReceipt=behavior.commitChange(behaviorPlan);
        authored=nextObjects;originalByID=nextByID;bases=nextBases;
        poses.clear();for(const [id,pose] of nextPoses)poses.set(id,pose);
        bodyInfo=nextBodies;rigid=nextRigid;attached=nextAttached;
        scene.objects=authored.map(o=>{const matrix=nextMatrices.get(o.id),p=H.position(matrix);return {...o,x:p[0],y:p[1],z:p[2],scale:Math.max(...H.lengths(matrix))};});
        props=scene.objects.filter(o=>!controlled(o)&&(defaultProps.has(o.type)||o.components?.collider));
        triggers=scene.objects.filter(o=>['crystal','hazard','gate'].includes(o.type));
        if(actor)cameraFocus=H.position(currentMatrices.get(actor.id));
        actor=nextController?scene.objects.find(o=>o.id===nextController.id):undefined;
        if(actor){
          player=poses.get(actor.id);pos=player.p;playerBody=bodyInfo.get(actor.id).body;
          playerOffset=H.vector(bodyInfo.get(actor.id).base,bodyInfo.get(actor.id).localOffset);
          height=.6*actor.scale;speed=actor.components?.controller?.speed??scene.speed;
          if(changedController){initialFacing=facing=Math.atan2(bases.get(actor.id)[8],bases.get(actor.id)[10]);stepTime=0;grounded=false;cameraFocus=pos.slice();}
        }else{player=null;playerBody=null;pos=cameraFocus.slice();grounded=false;}
        if(changedController){jumpPending=false;interactions=0;airSpeed=0;gateHint=false;}
        for(const id of removedIDs){hidden.delete(id);blockedGates.delete(id);}
        invalidateMatrices();
        world.finalizeChange(receipt);receipt=null;
        if(behaviorReceipt){behavior.finalizeChange(behaviorReceipt);behaviorReceipt=null;}
        // All validation and allocation happened before commit. This final
        // pointer publication cannot leave a witness for a rolled-back spawn.
        generationHistory=nextGenerationHistory;
        return result;
      }catch(error){
        behavior?.rollbackChange(behaviorReceipt);
        if(receipt)world.rollbackChange(receipt);
        if(committed&&previous){
          registry=lifecycle.restoreRegistry(previous.registry);authored=previous.authored;originalByID=previous.originalByID;bases=previous.bases;
          poses.clear();for(const [id,pose] of previous.poses)poses.set(id,pose);
          bodyInfo=previous.bodyInfo;rigid=previous.rigid;attached=previous.attached;scene.objects=previous.objects;props=previous.props;triggers=previous.triggers;
          actor=previous.actor;player=previous.player;pos=previous.pos;playerBody=previous.playerBody;playerOffset=previous.playerOffset;height=previous.height;speed=previous.speed;
          initialFacing=previous.initialFacing;facing=previous.facing;stepTime=previous.stepTime;grounded=previous.grounded;cameraFocus=previous.cameraFocus;invalidateMatrices();
          jumpPending=previous.jumpPending;interactions=previous.interactions;airSpeed=previous.airSpeed;gateHint=previous.gateHint;
          hidden.clear();for(const id of previous.hidden)hidden.add(id);blockedGates.clear();for(const id of previous.blockedGates)blockedGates.add(id);
        }
        for(const body of created)world.discard(body);
        throw error;
      }finally{mutating=false;}
    }
    function spawn(request,intent){return lifecycleChange('spawn',request,undefined,intent);}
    function destroy(ref){return lifecycleChange('destroy',ref);}
    function setActive(ref,enabled){return lifecycleChange('active',ref,enabled);}

    let matrixCache;
    function invalidateMatrices(){matrixCache=undefined;}
    function matrices() {
      if(matrixCache)return matrixCache;
      const overrides=new Map();
      for(const [id,pose] of poses) {
        let q=pose.q;
        if(modern && id===actor?.id) {
          const delta=facing-initialFacing;
          q=quaternion(delta,Math.sin(stepTime)*.045);
        }
        overrides.set(id,H.delta(bases.get(id),q,pose.p));
      }
      const locals=new Map();
      // Local animation is inherited by descendants, including nonuniform parent scale.
      if(playTime>0) for(const o of authored) if(o.type==='crystal' && !hidden.has(o.id)&&active(o.id)) {
        const p=[o.x,o.y+.11+Math.sin(playTime*2+o.x)*.08*o.scale,o.z];
        locals.set(o.id,H.delta(H.local(o),quaternion(playTime*.48+o.z),p));
      }
      return matrixCache=H.world(authored,overrides,locals);
    }

    function euler(matrix){
      const r=H.rotation(H.orientation(matrix)),y=Math.asin(Math.max(-1,Math.min(1,r[8])));
      const locked=Math.abs(r[8])>=1-1e-12;
      const x=locked?Math.atan2(r[6],r[5]):Math.atan2(-r[9],r[10]);
      const z=locked?0:Math.atan2(-r[4],r[0]);
      return [x,y,z].map((value,i)=>{const angle=value*180/Math.PI;return i!==1&&angle<=-180?180:angle;});
    }

    function readProperty(property,id){
      const info=globalThis.VibeComponents.propertyByID.get(property),o=originalByID.get(id);
      if(!info)throw new Error('지원하지 않는 액터 속성입니다: '+property);
      if(!o)throw new Error('현재 레벨의 액터를 찾을 수 없습니다: '+id);
      const body=bodyInfo.get(id)?.body,parts=property.split('.');
      if(info.requires==='body'&&!body)throw new Error('액터 '+id+'에 물리 본체가 없습니다.');
      if(info.requires&&info.requires!=='body'&&!o.components?.[info.requires])throw new Error('액터 '+id+'에 '+info.requires+' 컴포넌트가 없습니다.');
      let result;
      if(parts[0]==='transform'){
        const values=matrices(),worldMatrix=values.get(id);
        const matrix=parts[1]==='local'&&o.parentId?H.multiply(H.inverse(values.get(o.parentId)),worldMatrix):worldMatrix;
        const xyz=parts[2]==='position'?H.position(matrix):parts[2]==='rotation'?euler(matrix):H.lengths(matrix);
        result=xyz[['x','y','z'].indexOf(parts[3])];
      }else if(parts[0]==='actor')result=o[parts[1]];
      else if(property==='visible')result=active(id)&&(o.type!=='entity'||!!o.components?.render)&&!hidden.has(id)&&behavior?.state.visible[id]!==false;
      else if(parts[0]==='has')result=parts[1]==='body'?!!body:!!o.components?.[parts[1]];
      else if(property==='collision.enabled')result=active(id)&&body.collisionFilterMask!==0;
      else if(parts[0]==='physics'){
        if(parts[1]==='velocity')result=body.velocity[parts[2]];
        else if(parts[1]==='angularVelocity')result=body.angularVelocity[parts[2]]*180/Math.PI;
        else if(parts[1]==='speed')result=Math.hypot(body.velocity.x,body.velocity.y,body.velocity.z);
        else if(parts[1]==='mass')result=body.mass;
        else result=body.material?.[parts[1]==='bounce'?'restitution':'friction'];
      }else {
        const component=o.components[parts[0]],field=component[parts[1]];
        result=parts.length===3?field[['x','y','z'].indexOf(parts[2])]:field;
      }
      if(typeof result!==info.type)throw new Error('속성 '+property+'의 '+info.type+' 값을 읽을 수 없습니다.');
      globalThis.VibeComponents.scalar(result);return result;
    }

    function syncObjects() {
      const values=matrices();
      for(const o of scene.objects) {
        const m=values.get(o.id), p=H.position(m);
        o.x=p[0];o.y=p[1];o.z=p[2];
      }
      return values;
    }
    function syncAttached() {
      if(!attached.length) return;
      const values=matrices();
      for(const entry of attached) {
        if(!active(entry.id))continue;
        const m=values.get(entry.id), p=H.point(m,entry.localOffset);
        entry.body.position.set(...p);
        const change=H.multiply(m,H.inverse(entry.base)), q=H.orientation(change), rotation=H.rotation(q);
        // A rotating child below nonuniform scale can change shear/scale each tick.
        // Reuse the collision shape only when the change is a rigid rotation.
        const rigid=[0,1,2,4,5,6,8,9,10].every(i=>Math.abs(change[i]-rotation[i])<1e-8);
        if(rigid) entry.body.quaternion.set(...q);
        else {
          world.reshapeAffine(entry.body,entry.spec,entry.half,m);
          entry.base=m.slice();
          entry.body.quaternion.set(0,0,0,1);
        }
        entry.body.aabbNeedsUpdate=true;entry.body.updateInertiaWorld(true);
      }
    }

    function readTransform(type,id){
      const o=originalByID.get(id);
      if(!o)throw new Error('변환 대상을 찾을 수 없습니다: '+id);
      return type==='move'?[o.x,o.y,o.z]:(o.rotation||[0,0,0]).slice();
    }
    function validateTransform(action){
      const o=originalByID.get(action.target),before=matrices();
      if(!o)throw new Error('변환 대상을 찾을 수 없습니다: '+action.target);
      const candidate={...o};
      if(action.type==='move')[candidate.x,candidate.y,candidate.z]=action.value;else candidate.rotation=action.value.slice();
      const matrix=o.parentId?H.multiply(before.get(o.parentId),H.local(candidate)):H.local(candidate);
      H.world(authored.map(object=>object.id===o.id?candidate:object),new Map([...poses].filter(([id])=>id!==o.id).map(([id])=>[id,before.get(id)])));
      return {o,before,candidate,matrix};
    }
    function perform(action) {
      if(action.type==='visible'){
        // The interpreter writes state.visible only after this preparation succeeds.
        lifecycle?.checkDraw(registry,hidden,behavior?.state.visible,{id:action.target,enabled:action.enabled});
        return;
      }
      if(action.type==='collision'){
        const body=bodyInfo.get(action.target)?.body;
        if(!body)throw new Error('행동의 충돌체를 찾을 수 없습니다: '+action.target);
        body.collisionFilterMask=action.enabled?-1:0;body.wakeUp();world.raw.broadphase.dirty=true;return;
      }
      if(action.type==='move'||action.type==='rotate'){
        const {o,before,candidate,matrix}=validateTransform(action);
        Object.assign(o,candidate);
        if(poses.has(o.id)){
          if(action.type==='rotate')for(let k=12;k<15;k++)matrix[k]=before.get(o.id)[k];
          bases.set(o.id,matrix);const pose=poses.get(o.id);pose.p=H.position(matrix);pose.q=[0,0,0,1];
          if(o.id===actor?.id){[pos[0],pos[1],pos[2]]=pose.p;pose.p=pos;initialFacing=facing=Math.atan2(matrix[8],matrix[10]);}
          const info=bodyInfo.get(o.id);
          if(info){
            let offset=o.id===actor?.id?playerOffset:H.vector(matrix,info.localOffset);
            if(info.localOffset){offset=H.vector(matrix,info.localOffset);world.reshapeAffine(info.body,info.spec,info.half,matrix);info.base=matrix.slice();}
            if(o.id===actor?.id)playerOffset=offset;
            const velocity=info.body.velocity.clone(),angular=info.body.angularVelocity.clone();
            world.reset(info.body,{x:matrix[12]+offset[0],y:matrix[13]+offset[1],z:matrix[14]+offset[2]});
            info.body.velocity.copy(velocity);info.body.angularVelocity.copy(angular);
            const moving=rigid.find(x=>x.id===o.id);if(moving){moving.offset.set(...offset);moving.center={x:info.body.position.x,y:info.body.position.y,z:info.body.position.z};}
          }
        }
        invalidateMatrices();syncAttached();return;
      }
      if(action.type==='portal'){portal={levelId:action.levelId,...(action.actorId?{actorId:action.actorId}:{})};message='연결된 레벨로 이동합니다.';return;}
      if(action.type==='message'){message=action.text;return;}
      if(action.type==='win'||action.type==='lose'){mode=action.type==='win'?'won':'lost';message=action.text;}
    }

    function sensedTriggers() {
      const values=matrices(),inside=new Set();
      if(!actor)return inside;
      const controllerCenter=playerBody?playerBody.position.toArray():[pos[0],pos[1]+height,pos[2]];
      for(const o of authored){const trigger=o.components?.trigger;if(!trigger||!active(o.id))continue;
        const local=H.point(H.inverse(values.get(o.id)),controllerCenter).map((v,i)=>v-trigger.offset[i]);
        if(trigger.shape==='sphere'?Math.hypot(...local)<=Math.max(...trigger.size)/2:local.every((v,i)=>Math.abs(v)<=trigger.size[i]/2))inside.add(o.id);
      }
      return inside;
    }
    function sensedPairs(){
      const values=matrices(),triggerPairs=[],contactPairs=[],seen=new Set();
      for(const source of authored){
        const trigger=source.components?.trigger;if(!trigger||!active(source.id))continue;
        const inverse=H.inverse(values.get(source.id));
        for(const other of authored){
          if(other.id===source.id||!active(other.id))continue;
          const body=bodyInfo.get(other.id)?.body,point=body?body.position.toArray():H.position(values.get(other.id));
          const local=H.point(inverse,point).map((n,i)=>n-trigger.offset[i]);
          if(trigger.shape==='sphere'?Math.hypot(...local)<=Math.max(...trigger.size)/2:local.every((n,i)=>Math.abs(n)<=trigger.size[i]/2))triggerPairs.push({source:registry.reference(source.id),other:registry.reference(other.id)});
        }
      }
      const byBody=new Map([...bodyInfo].map(([id,value])=>[value.body,id]));
      if(world)for(const contact of world.raw.contacts){
        const a=byBody.get(contact.bi),b=byBody.get(contact.bj);
        if(!a||!b||!active(a)||!active(b)||!contact.bi.collisionFilterMask||!contact.bj.collisionFilterMask)continue;
        const ids=[a,b].sort(),key=JSON.stringify(ids);if(seen.has(key))continue;seen.add(key);
        const source=registry.reference(ids[0]),other=registry.reference(ids[1]);
        contactPairs.push({source,other},{source:other,other:source});
      }
      const order=(a,b)=>a.source.actorId<b.source.actorId?-1:a.source.actorId>b.source.actorId?1:a.other.actorId<b.other.actorId?-1:a.other.actorId>b.other.actorId?1:0;
      triggerPairs.sort(order);contactPairs.sort(order);
      return {triggerPairs,contactPairs,controller:actor?registry.reference(actor.id):null};
    }
    function behaviorTick(dt) {
      if(!behavior)return;
      if(mode!=='play'||portal){behavior.cancelAll();return;}
      behavior.tick(dt,()=>{
        const inside=sensedTriggers(),contacts=new Set();
        if(world)for(const contact of world.raw.contacts){
          const other=contact.bi===playerBody?contact.bj:contact.bj===playerBody?contact.bi:null;
          if(other?.collisionFilterMask&&playerBody?.collisionFilterMask){contacts.add(actor.id);for(const [id,info] of bodyInfo)if(info.body===other&&active(id))contacts.add(id);}
        }
        const count=interactions;interactions=0;
        return {triggers:inside,contacts,interactions:count,...(lifecycle?sensedPairs():{})};
      });
    }

    function input(state) {
      if(disposed)return;
      if(!started)state={...state,paused:true};
      const inputBlocked=!!state.paused||!!state.blocked;
      const nextKeys=new Set(inputBlocked?[]:state.keys);
      if(Number.isSafeInteger(state.interact)&&state.interact>=0){if(state.interact>lastInteract){if(!inputBlocked&&actor)interactions+=state.interact-lastInteract;lastInteract=state.interact;}}
      else if(!inputBlocked&&actor&&nextKeys.has('KeyE')&&!keys.has('KeyE'))interactions++;
      paused = !!state.paused;
      keys = nextKeys;
      if (state.jump > lastJump) {
        lastJump = state.jump;
        if (!inputBlocked && actor && mode === 'play' && grounded) {
          if (world) jumpPending = true;
          else { airSpeed = 7.35; grounded = false; }
        }
      }
      if (inputBlocked) {jumpPending = false;interactions=0;}
    }

    function movement(dt) {
      invalidateMatrices();
      if(!actor)return [0,0];
      const pressed = (a, b) => Number(keys.has(a) || keys.has(b));
      const right = pressed('KeyD','ArrowRight') - pressed('KeyA','ArrowLeft');
      const forward = pressed('KeyW','ArrowUp') - pressed('KeyS','ArrowDown');
      const length = Math.hypot(right, forward);
      if (!length) { player.q = quaternion(facing); return [0, 0]; }
      const dx = (right * Math.cos(yaw) - forward * Math.sin(yaw)) / length;
      const dz = (-right * Math.sin(yaw) - forward * Math.cos(yaw)) / length;
      const turn = Math.atan2(dx, dz) - facing;
      facing += Math.atan2(Math.sin(turn), Math.cos(turn)) * (1 - Math.exp(-18 * dt));
      stepTime += dt * speed * 3.8;
      player.q = quaternion(facing, Math.sin(stepTime) * 0.045);
      return [dx, dz];
    }

    function respawn() {
      if(!actor)return;
      invalidateMatrices();
      const spawn=H.position(bases.get(actor.id));
      [pos[0], pos[1], pos[2]] = spawn;
      airSpeed = 0; grounded = spawn[1] === 0; stepTime = 0; gateHint = false; jumpPending = false;
      if (world) world.reset(playerBody, {x:spawn[0]+playerOffset[0], y:spawn[1]+playerOffset[1], z:spawn[2]+playerOffset[2]});
    }

    function interact(dt){try{return interactStep(dt);}finally{invalidateMatrices();}}
    function interactStep(dt) {
      const current=syncObjects();
      if(rule==='custom'||!actor){playTime+=dt;return;}
      let atGate = false;
      for (const o of triggers) {
        if(!active(o.id))continue;
        let x = o.x, y = o.y, z = o.z;
        if (o.type === 'hazard' && rule === 'survive') {
          const hazard = poses.get(o.id);
          const dx = pos[0] - hazard.p[0], dz = pos[2] - hazard.p[2];
          const distance = Math.hypot(dx, dz);
          const step = Math.min(distance, dt * Math.min(2, Math.max(0.45, scene.speed * 0.46)));
          if (distance > 0.001) { hazard.p[0] += dx / distance * step; hazard.p[2] += dz / distance * step; }
          hazard.q = quaternion(playTime + dt);
          [x, y, z] = hazard.p;
        }
        let distance = Math.hypot(pos[0] - x, pos[2] - z), altitude = pos[1] - y;
        let objectScale=o.scale, actorScale=actor.scale;
        if(modern) {
          const pose=poses.get(o.id);
          const matrix=pose ? H.delta(bases.get(o.id),pose.q,pose.p) : current.get(o.id);
          const inverse=H.inverse(matrix), local=H.point(inverse,pos);
          distance=Math.hypot(local[0],local[2]);altitude=local[1];objectScale=1;
          actorScale=actor.scale*Math.max(...H.lengths(inverse));
        }
        if (o.type === 'hazard' && distance < 0.64 * objectScale + 0.2 * actorScale &&
            altitude < 0.61 * objectScale && altitude > -actorScale) {
          if (rule === 'survive') { mode = 'lost'; message = '가시에 닿았습니다. R로 다시 시작하세요.'; return; }
          respawn(); atGate = false; message = '가시에 닿아 출발점으로 돌아왔습니다.'; break;
        }
        if (o.type === 'crystal' && !hidden.has(o.id) && distance < 0.55 * objectScale + 0.37 * actorScale &&
            altitude < 1.04 * objectScale + 0.38 && altitude > -1.42 * actorScale) {
          hidden.add(o.id);
          if(lifecycle)collectedCount=Math.min(256,collectedCount+1);
          if (rule === 'collect') message = (lifecycle?collectedCount:hidden.size) >= scene.goal ? '관문이 열렸습니다.' : '수정을 모았습니다.';
        }
        if (o.type === 'gate') {
          if (!insideGate(o,...pos,current.get(o.id))) {
            blockedGates.delete(o.id);
          } else if (!blockedGates.has(o.id)) {
            if (o.portal) {
              portal = o.portal;
              message = '연결된 레벨로 이동합니다.';
              return;
            }
            atGate = true;
          }
        }
      }
      if (atGate && (rule === 'race' || (rule === 'collect' && (lifecycle?collectedCount:hidden.size) >= scene.goal))) {
        mode = 'won'; message = '관문에 도착했습니다!';
      } else if (rule === 'collect') {
        if (atGate && !gateHint) message = '수정 ' + (scene.goal - (lifecycle?collectedCount:hidden.size)) + '개를 더 모으세요.';
        gateHint = atGate;
      }
      playTime += dt;
    }

    function canMove(x, z) {
      if (Math.hypot(x / extent.rx, z / extent.rz) > 0.926) return false;
      const radius = Math.min(0.55, 0.24 * actor.scale);
      for (const o of props) {
        if(!active(o.id))continue;
        if (pos[1] + 0.1 >= o.y + 1.08 * o.scale || pos[1] + 1.13 * actor.scale < o.y) continue;
        if (o.type === 'platform' && pos[1] >= o.y + 0.99 * o.scale - 0.04) continue;
        const obstacle = o.type === 'rock' ? 0.62 : defaultProps.get(o.type)[0];
        if (Math.hypot(x - o.x, z - o.z) < obstacle * o.scale + radius) return false;
      }
      return true;
    }

    function legacyStep(dt) {
      visitTime+=dt;
      const [dx, dz] = movement(dt), stride = scene.speed * dt;
      if (canMove(pos[0] + dx * stride, pos[2])) pos[0] += dx * stride;
      if (canMove(pos[0], pos[2] + dz * stride)) pos[2] += dz * stride;
      let floor = 0;
      for (const o of props) {
        const radius = o.type === 'platform' ? 1.05 : o.type === 'rock' ? 0.6 : 0;
        if (!radius || Math.hypot(pos[0] - o.x, pos[2] - o.z) > radius * o.scale + 0.16 * actor.scale) continue;
        const top = o.y + defaultProps.get(o.type)[1] * o.scale;
        if (pos[1] >= top - 0.06) floor = Math.max(floor, top);
      }
      airSpeed -= 15.5 * dt;
      pos[1] += airSpeed * dt;
      grounded = pos[1] <= floor;
      if (grounded) { pos[1] = floor; airSpeed = 0; }
      interact(dt);
    }

    function beforePhysics(dt) {
      if (mode !== 'play' || portal) return false;
      syncAttached();
      physicsStepping=true;
      if(!actor){jumpPending=false;interactions=0;return;}
      const [dx, dz] = movement(dt);
      world.drive(playerBody, dx * speed, dz * speed, dt);
      if (jumpPending && grounded) {
        const g = scene.physics?.gravity ?? 9.81;
        playerBody.velocity.y = actor.components?.controller?.jump ?? (g > 0 ? Math.sqrt(2 * g * 1.7) : 3);
        grounded = false;
      }
      jumpPending = false;
    }

    function afterPhysics(dt) {
      physicsStepping=false;
      visitTime+=dt;
      if(actor){
      const center = playerBody.position;
      const edge = Math.hypot(center.x / extent.rx, center.z / extent.rz);
      if (edge > 0.926) {
        center.x *= 0.926 / edge; center.z *= 0.926 / edge; playerBody.aabbNeedsUpdate = true;
      }
      pos[0] = center.x-playerOffset[0]; pos[1] = center.y-playerOffset[1]; pos[2] = center.z-playerOffset[2];
      grounded = world.isSupported(playerBody) && playerBody.velocity.y < 0.15;
      if (center.y < -15) respawn();
      cameraFocus=pos.slice();
      }
      for (const {id,pose, body, center:spawn, offset, rotated} of rigid) {
        if(!active(id))continue;
        if (body.position.y < -24) world.reset(body, spawn);
        body.quaternion.vmult(offset, rotated);
        pose.q = body.quaternion.toArray();
        pose.p = [body.position.x - rotated.x, body.position.y - rotated.y, body.position.z - rotated.z];
      }
      invalidateMatrices();
      interact(dt);
      behaviorTick(dt);
      syncAttached();
    }

    function advance(elapsed) {
      if (disposed || !started || paused || mode !== 'play' || portal || !Number.isFinite(elapsed) || elapsed <= 0) return;
      if (rule !== 'collect'&&rule!=='custom') {
        timer = Math.max(0, timer - elapsed);
        if (timer <= 0) {
          mode = rule === 'survive' ? 'won' : 'lost';
          message = rule === 'survive' ? '끝까지 살아남았습니다!' : '시간이 끝났습니다. R로 다시 시작하세요.';
          behavior?.cancelAll();return;
        }
      }
      const dt = Math.min(elapsed, 0.1);
      if (world) {try{world.advance(dt, beforePhysics, afterPhysics);}finally{physicsStepping=false;}}
      else {
        const steps = Math.ceil(dt / (1 / 90));
        for (let i = 0; i < steps && mode === 'play' && !portal; i++) legacyStep(dt / steps);
      }
    }

    function snapshot() {
      if(disposed)throw new Error('종료한 실행 세계는 조회할 수 없습니다.');
      const values=matrices();
      const logic=behavior?.snapshot(),hiddenIDs=new Set(hidden);
      for(const [id,visible] of Object.entries(logic?.visible||{}))if(!visible&&(!lifecycle||originalByID.has(id)))hiddenIDs.add(id);
      if(lifecycle)for(const o of authored)if(!active(o.id))hiddenIDs.add(o.id);
      if(actor)cameraFocus=H.position(values.get(actor.id));
      const camera=lifecycle?{controller:actor?registry.reference(actor.id):null,focus:cameraFocus.slice()}:null;
      const runtimeVisit=lifecycle?{registry:registry.snapshot(),placements:lifecycle.placements(authored),camera,collected:collectedCount}:null;
      const remaining=['collect','custom'].includes(rule)?null:Math.ceil(timer);
      return {
        playTime:Math.round(visitTime*1e9)/1e9,
        status:{mode, collected:lifecycle?collectedCount:hidden.size, goal:scene.goal, remaining, message},
        poses:authored.map(o=>{
          const matrix=values.get(o.id), pose=poses.get(o.id);
          return {id:o.id,p:H.position(matrix),q:pose ? pose.q.slice() : H.orientation(matrix),matrix:matrix.slice()};
        }),
        hidden:Array.from(hiddenIDs),
        ...(lifecycle?{registry:runtimeVisit.registry,camera}:{}),
        ...(logic?{logic}:{}),
        ...(portal ? {portal, visit:{hidden:Array.from(hidden), remaining:remaining===null?null:timer,...(logic?{logic}:{}),...(lifecycle?{lifecycle:runtimeVisit}:{})}} : {})
      };
    }
    function dispose(){if(disposed)return;behavior?.cancelAll();world?.dispose();disposed=true;ready=false;}
    function start(){
      if(disposed)throw new Error('종료한 실행 세계는 시작할 수 없습니다.');
      if(started)return false;
      started=true;
      try {
        const initial=Object.hasOwn(source,'arrivalGateId')?sensedTriggers():new Set();
        behavior?.seedTriggers(initial);
        behavior?.tick(0,{triggers:initial,...(lifecycle?sensedPairs():{})});syncAttached();
      }catch(error){dispose();throw error;}
      return true;
    }
    function dispatch(actions,origin){
      if(disposed)throw new Error('종료한 실행 세계에는 UI 행동을 실행할 수 없습니다.');
      if(!behavior)throw new Error('UI 행동을 실행할 게임 행동 정의가 없습니다.');
      behavior.dispatch(actions,origin);syncAttached();
    }
    function bindUIActions(levelId,entries){
      if(disposed||started||!behavior)throw new Error('UI 실행 출처는 시작 전 세계에 연결하세요.');
      if(!Array.isArray(entries)||entries.length>512)throw new Error('UI 실행 출처 목록을 확인하세요.');
      // Normalize every body before committing any binding in the interpreter.
      const checked=entries.map(entry=>({...entry,actions:validateActions(entry.actions)}));
      behavior.bindUIActions(levelId,checked);
    }
    function executionOrigins(){
      if(disposed)throw new Error('종료한 실행 세계의 출처를 조회할 수 없습니다.');
      return behavior?behavior.executionOrigins():{version:1,levelId:lifecycle?.config.levelId??null,flows:[]};
    }
    function validateActions(actions){
      if(disposed)throw new Error('종료한 실행 세계의 행동을 검증할 수 없습니다.');
      if(!Array.isArray(actions)||actions.length<1||actions.length>16)throw new Error('UI 행동은 1~16개여야 합니다.');
      // Validate the UI entry independently of the world's legacy dialect.
      // Its shared declarations remain unchanged; this never promotes world
      // rules (v1/v2 retain their literal and terminal-action semantics).
      const logic={version:7,variables:source.logic?.variables||[],signals:source.logic?.signals||[],functions:source.logic?.functions||[],rules:[{id:'ui',name:'UI',event:{type:'start'},conditions:[],actions,once:false}]};
      const schema=globalThis.VibeComponents;
      const checked=lifecycle
        ?schema.runtimeLogic(logic,source.objects,projectFunctions,context.prototypes,lifecycle.programs===undefined?null:{programs:new Map(lifecycle.programs.map(p=>[p.id,p]))}).logic
        :schema.logic(logic,source.objects,projectFunctions,{projectVersion:Math.max(12,source.version)});
      return checked.rules[0].actions;
    }
    ready=true;
    try{
    if(preparedBehavior){
      behavior=preparedBehavior;
      if(lifecycle){
        const removed=lifecycle.config.actors.filter(seed=>!registry.reference(seed.id)).map(seed=>({session:lifecycle.config.session,levelId:lifecycle.config.levelId,actorId:seed.id,generation:0}));
        const deactivated=registry.snapshot().actors.filter(record=>!active(record.id)).map(record=>registry.reference(record.id));
        behavior.reconcileActors?.({removed,deactivated,added:[],activated:[]});
      }
      if(lifecycle?.programs!==undefined)checkPlannedFrame(behavior.snapshot(),registry.snapshot(),authored,matrices(),poses,actor?registry.resolve(registry.reference(actor.id)):null);
      behavior.restore();
    }
    if(!execution.deferStart)start();
    }catch(error){dispose();throw error;}
    return {input, advance, snapshot, start, isStarted:()=>started, dispatch, validateActions, bindUIActions, executionOrigins, dispose,...(lifecycle?{
      spawn,destroy,setActive,dispose,generationOrigins,reference:adapter.reference,exists:adapter.exists,isActive:adapter.isActive,resolve:adapter.resolve,
      readProperty(property,ref){const record=adapter.resolve(ref);if(!record)throw new Error('속성 대상을 찾을 수 없습니다.');return readProperty(property,record.id);},
      visitSnapshot(){const frame=snapshot();return {hidden:[...hidden],remaining:['collect','custom'].includes(rule)?null:timer,...(frame.logic?{logic:frame.logic}:{}),lifecycle:{registry:frame.registry,placements:lifecycle.placements(authored),camera:frame.camera,collected:collectedCount}};}
    }:{})};
  }

  globalThis.VibeSimulation = {create,generationOriginLimits};
})();
