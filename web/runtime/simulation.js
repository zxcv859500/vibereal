/* Authoritative gameplay. Only plain scene data, input, and snapshots cross the process boundary. */
(() => {
  'use strict';

  const yaw = 0.34;
  const defaultProps = new Map(globalThis.VibeComponents.actorProfiles
    .filter(profile=>profile.role==='prop'&&profile.defaultCollider)
    .map(profile=>[profile.type,[profile.defaultCollider.size[0]/2,profile.defaultCollider.size[1]]]));
  const defaultBody = globalThis.VibeComponents.actorProfile('tree').defaultCollider;
  const defaultController = globalThis.VibeComponents.actorProfile('player').defaultCollider;
  // Diagnostic capture is bounded independently of live gameplay. Exhaustion
  // makes history incomplete; it must never reject a valid actor transaction.
  const generationOriginLimits=Object.freeze({generations:4096,rawNodes:16384});

  // Full candidates stay private until the bundle owner explicitly consumes them.
  const checkpointRequests=new WeakMap(),checkpointCandidates=new WeakMap(),checkpointWorlds=new WeakMap();
    const checkpointFields=['version','sourceSession','levelId','started','mode','timer','playTime','visitTime','message','gateHint','hidden','collectedCount','blockedGates','portal','placements','rawPortals','sceneCache','bases','poses','controller','initialFacing','facing','stepTime','position','playerOffset','height','speed','grounded','airSpeed','cameraFocus','input','bodyInfo','rigid','attached','extent','extentBasis','navigation','navigationBodies'];
  function cpFail(message){throw new Error('세계 체크포인트: '+message);}
  function cpFields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))cpFail('소유한 평문 객체가 필요합니다.');
    const keys=Reflect.ownKeys(value);if(required.some(k=>!Object.hasOwn(value,k))||keys.some(k=>typeof k!=='string'||!required.includes(k)&&!optional.includes(k)))cpFail('필수/알 수 없는 속성을 확인하세요.');
    for(const key of keys){const descriptor=Object.getOwnPropertyDescriptor(value,key);if(!descriptor.enumerable||!Object.hasOwn(descriptor,'value'))cpFail('소유한 enumerable data 속성이 필요합니다.');}
  }
  function cpList(value,max=256){if(!Array.isArray(value)||value.length>max)cpFail('목록 한도를 확인하세요.');return value;}
  function cpID(value){if(typeof value!=='string'||!/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(value))cpFail('ID 형식을 확인하세요.');return value;}
  function cpHash(value){if(typeof value!=='string'||!/^[0-9a-f]{64}(?![\s\S])/.test(value))cpFail('원본 지문을 확인하세요.');return value;}
  function cpNumber(value,min=-Infinity,max=Infinity){if(!Number.isFinite(value)||value<min||value>max)cpFail('유한한 숫자 범위를 확인하세요.');return value;}
  function cpCount(value,max=Number.MAX_SAFE_INTEGER){if(!Number.isSafeInteger(value)||Object.is(value,-0)||value<0||value>max)cpFail('안전한 정수 범위를 확인하세요.');return value;}
  function cpBool(value){if(typeof value!=='boolean')cpFail('불리언이 필요합니다.');return value;}
  function cpVector(value,n=3,min=-Infinity,max=Infinity){if(!Array.isArray(value)||value.length!==n)cpFail('벡터 크기를 확인하세요.');return value.map(x=>cpNumber(x,min,max));}
  function cpQuaternion(value){const q=cpVector(value,4);if(Math.abs(Math.hypot(...q)-1)>1e-6)cpFail('회전 quaternion 길이를 확인하세요.');return q;}
  function cpSame(a,b){if(typeof a!=='object'||a===null||typeof b!=='object'||b===null)return Object.is(a,b);const ka=Object.keys(a),kb=Object.keys(b);return Array.isArray(a)===Array.isArray(b)&&ka.length===kb.length&&ka.every(k=>Object.hasOwn(b,k)&&cpSame(a[k],b[k]));}
  function cpCopy(value){if(value===null||typeof value!=='object')return value;if(Array.isArray(value))return value.map(cpCopy);return Object.fromEntries(Object.entries(value).map(([k,v])=>[k,cpCopy(v)]));}
  function cpMatrix(value){
    const m=cpVector(value,16,-1e6,1e6),det=m[0]*(m[5]*m[10]-m[9]*m[6])-m[4]*(m[1]*m[10]-m[9]*m[2])+m[8]*(m[1]*m[6]-m[5]*m[2]);
    if(m[3]!==0||m[7]!==0||m[11]!==0||m[15]!==1||!Number.isFinite(det)||det<1e-12)cpFail('퇴화하지 않은 affine 행렬이 필요합니다.');return m;
  }
  function cpKeys(value,unique=true){const list=cpList(value,128);if(list.some(k=>typeof k!=='string'||k.length>64)||unique&&new Set(list).size!==list.length)cpFail('입력 key 목록을 확인하세요.');return list.slice();}
  function cpSource(options){
    cpFields(options,['source','context','identity','declarations','portalCatalog','simulation','physics','behavior','history','contentHash','catalogHash'],['colliders','projectFunctions','uiActions','debugger','budget']);
    if(!options.context||!options.source)cpFail('독립 원본과 수명 설정이 필요합니다.');
    if(['visit','gameState','arrivalGateId'].some(k=>Object.hasOwn(options.source,k))||['visit','generationHistory'].some(k=>Object.hasOwn(options.context,k)))cpFail('후보 원본에 방문/도착 overlay를 넣을 수 없습니다.');
    cpHash(options.contentHash);cpHash(options.catalogHash);
  }
  function uiAudioValidationCopy(actions,assets){
    const normalized=JSON.parse(JSON.stringify(actions));
    const known=new Set((Array.isArray(assets)?assets:[]).filter(asset=>asset?.kind==='audio'&&typeof asset.id==='string').map(asset=>asset.id));
    function visit(items){
      if(!Array.isArray(items))return;
      for(let index=0;index<items.length;index++){
        const action=items[index];
        if(action?.type==='playAudio'){
          const allowed=['type','audioAssetId','loop','bus'];
          if(Object.keys(action).some(key=>!allowed.includes(key))||typeof action.audioAssetId!=='string'||!known.has(action.audioAssetId))throw new Error('게임 UI 효과음은 프로젝트에 있는 WAV 에셋이어야 합니다.');
          if(Object.hasOwn(action,'loop')&&typeof action.loop!=='boolean'||action.loop===true||Object.hasOwn(action,'bus')&&action.bus!=='effects')throw new Error('게임 UI 버튼은 한 번 재생하는 effects WAV만 사용할 수 있습니다.');
          items[index]={type:'message',text:'Game UI WAV validation'};continue;
        }
        if(action?.type==='stopAudio')throw new Error('게임 UI 버튼에서는 전체 오디오를 정지할 수 없습니다.');
        visit(action?.then);visit(action?.else);visit(action?.actions);
      }
    }
    visit(normalized);return normalized;
  }
  function restoreUIAudioActions(original,checked){
    if(!Array.isArray(original)||!Array.isArray(checked))return checked;
    for(let index=0;index<original.length;index++){
      const sourceAction=original[index];
      if(sourceAction?.type==='playAudio')checked[index]=JSON.parse(JSON.stringify(sourceAction));
      else {restoreUIAudioActions(sourceAction?.then,checked[index]?.then);restoreUIAudioActions(sourceAction?.else,checked[index]?.else);restoreUIAudioActions(sourceAction?.actions,checked[index]?.actions);}
    }
    return checked;
  }
  function validateCheckpointActions(options,actions){
    cpFields(options,['source','context'],['projectFunctions']);const {source,context,projectFunctions=[]}=options;
    if(!source||!context||!Array.isArray(actions)||actions.length<1||actions.length>16)cpFail('UI 행동 원본을 확인하세요.');
    const audioChecked=uiAudioValidationCopy(actions,source.assets);
    const logic={version:7,variables:source.logic?.variables||[],signals:source.logic?.signals||[],functions:source.logic?.functions||[],rules:[{id:'ui',name:'ui',event:{type:'start'},conditions:[],actions:audioChecked,once:false}]};
    const checked=globalThis.VibeComponents.runtimeLogic(logic,source.objects,projectFunctions,context.prototypes,context.programs===undefined?null:{programs:new Map(context.programs.map(p=>[p.id,p]))}).logic.rules[0].actions;
    return restoreUIAudioActions(actions,checked);
  }
  function prepareCheckpoint(options){
    cpSource(options);const codec=globalThis.VibeCheckpointCodec;
    if(!codec)cpFail('자료 codec이 필요합니다.');
    return codec.transaction(options.budget,()=>{
      const data=codec.decode(options.simulation,{budget:options.budget,maxBytes:2*1024*1024});
      cpFields(data,checkpointFields,['respawns','navigation']);if(data.version!==1)cpFail('지원하지 않는 세계 형식입니다.');
      const token=Object.freeze(Object.create(null));checkpointRequests.set(token,{options,data});
      try{
        const world=create(options.source,options.colliders||[],options.projectFunctions||[],options.context,token);
        const result=Object.freeze(Object.create(null));checkpointCandidates.set(result,{world,status:'prepared'});return result;
      }finally{checkpointRequests.delete(token);}
    });
  }
  function checkpointCandidate(token){const value=checkpointCandidates.get(token);if(!value||value.status!=='prepared')cpFail('살아 있는 비공개 후보 token이 필요합니다.');return value;}
  function checkpointWorld(token){return checkpointCandidate(token).world;}
  function activateCheckpoint(token){const value=checkpointCandidate(token);checkpointWorlds.get(value.world).activate();checkpointCandidates.delete(token);return value.world;}
  function disposeCheckpoint(token){const value=checkpointCandidates.get(token);if(!value||value.status!=='prepared')return false;checkpointCandidates.delete(token);checkpointWorlds.get(value.world).dispose();return true;}
  function isCheckpointWorld(world){const value=checkpointWorlds.get(world);return !!value&&value.live()&&!value.private();}

  function quaternion(yaw, roll = 0) {
    const sy = Math.sin(yaw / 2), cy = Math.cos(yaw / 2);
    const sz = Math.sin(roll / 2), cz = Math.cos(roll / 2);
    return [sy * sz, sy * cz, cy * sz, cy * cz];
  }

  function create(source, colliders = [], projectFunctions = [], context, execution = {}) {
    const restored=checkpointRequests.get(execution);
    if(!restored&&(!execution||typeof execution!=='object'||Array.isArray(execution)||Object.keys(execution).some(k=>!['deferStart','debugger'].includes(k))||(Object.hasOwn(execution,'deferStart')&&typeof execution.deferStart!=='boolean')))throw new Error('게임 시작 옵션을 확인하세요.');
    let started=false,operationDepth=0,capturing=false,privateReady=!!restored;
    let audioSequence=0,audioEvents=[];
    const H=globalThis.VibeTransforms;
    const lifecycle=restored?globalThis.VibeSimulationLifecycle.prepareCheckpoint(source,context,{identity:restored.options.identity,registry:restored.options.identity.projection.levels.find(v=>v.levelId===context.config.levelId)?.registry,placements:restored.data.placements,rawPortals:restored.data.rawPortals,portalCatalog:restored.options.portalCatalog,camera:{controller:restored.options.identity.remapReference(restored.data.controller),focus:restored.data.cameraFocus},collected:restored.data.collectedCount}):context===undefined?null:globalThis.VibeSimulationLifecycle.create(source,context);
    let registry=lifecycle?.registry,mutating=false,ready=false,physicsStepping=false,disposed=false;
    let generationHistory=lifecycle?(lifecycle.generationHistory||{initialNextGeneration:registry.snapshot().nextGeneration,
      rawNodeCount:0,omittedFromGeneration:null,generations:Object.freeze([])}):null;
    if(lifecycle)source={...source,objects:lifecycle.objects};
    const physicsModels=new Map((source.assets||[]).map(asset=>[asset.id,asset.model]));
    function physicsSpec(o,spec){
      if(spec.shape!=='mesh')return spec;
      const model=o.model||physicsModels.get(o.assetId);
      if(!model)throw new Error('메시 충돌체의 모델을 찾을 수 없습니다: '+o.id);
      return {...spec,mesh:{vertices:model.vertices,indices:model.indices}};
    }
    let authored=source.objects.map(o=>({...o,rotation:o.rotation?.slice(),scale3:o.scale3?.slice()}));
    let originalByID=new Map(authored.map(o=>[o.id,o]));
    const initialTransform=o=>({position:[o.x,o.y,o.z],rotation:(o.rotation||[0,0,0]).slice()});
    let respawnTransforms=new Map(authored.map(o=>[o.id,initialTransform(o)]));
    const active=id=>!registry||registry.isActive(registry.reference(id));
    const adapter=lifecycle?{
      reference:id=>disposed?null:registry.reference(id),resolve:ref=>disposed?null:registry.resolve(ref),exists:ref=>!disposed&&registry.exists(ref),isActive:ref=>!disposed&&registry.isActive(ref),
      snapshot:()=>registry.snapshot(),transactional:true,object:id=>disposed?null:originalByID.get(id)||null,spawn:(request,intent)=>spawn(request,intent),destroy:ref=>destroy(ref),setActive:(ref,enabled)=>setActive(ref,enabled)
    }:undefined;
    const queryPhysics=(origin,direction,distance)=>{
      const sourceInfo=bodyInfo.get(origin);
      if(!world||!sourceInfo||!world.isAttached(sourceInfo.body))return null;
      const hit=world.raycast(sourceInfo.body,direction,distance);
      if(!hit)return null;
      for(const [id,info] of bodyInfo)if(info.body===hit.body){
        if(lifecycle){const ref=registry.reference(id);return ref&&active(id)?ref:null;}
        return id;
      }
      return null;
    };
    const queryShapeOverlap=(first,second)=>{
      const firstInfo=bodyInfo.get(first),secondInfo=bodyInfo.get(second);
      if(!world||!firstInfo||!secondInfo||!active(first)||!active(second)||
         !world.isAttached(firstInfo.body)||!world.isAttached(secondInfo.body))return false;
      return world.overlaps(firstInfo.body,secondInfo.body);
    };
    const preparedBehavior=!restored&&(source.logic||lifecycle?.programs!==undefined||execution.deferStart)?globalThis.VibeBehavior.create(source,action=>perform(action),projectFunctions,readProperty,{read:readTransform,validate:validateTransform},adapter,lifecycle?.programs,undefined,queryPhysics,queryShapeOverlap):null;
    for(const o of authored){const restored=preparedBehavior?.state.transforms[o.id];if(restored?.position)[o.x,o.y,o.z]=restored.position;if(restored?.rotation)o.rotation=restored.rotation.slice();}
    let bases=H.world(authored);
    const scene={...source,objects:authored.map(o=>{
      const m=bases.get(o.id), p=H.position(m);
      return {...o,x:p[0],y:p[1],z:p[2],scale:Math.max(...H.lengths(m))};
    })};
    const modern=source.version>=4||!!lifecycle;
    const extent = restored?cpCopy(restored.data.extent):globalThis.VibeEngine.bounds(source);
    let extentBasis=lifecycle?(restored?null:source.objects.map(o=>({ref:registry.reference(o.id),parentRef:o.parentId?registry.reference(o.parentId):null,position:[o.x,o.y,o.z],rotation:(o.rotation||[0,0,0]).slice(),scale:o.scale,scale3:(o.scale3||[1,1,1]).slice()}))):null;
    const controlled=o=>globalThis.VibeComponents.objectHasRole(o,'controller')||!!o.components?.controller;
    let actor = scene.objects.find(o => controlled(o)&&active(o.id));
    let props = scene.objects.filter(o => !controlled(o)&&(defaultProps.has(o.type)||o.components?.collider));
    const controllerlessCustom=scene.version>=12&&scene.rules?.mode==='custom';
    if (!actor&&!lifecycle&&!controllerlessCustom) throw new Error('플레이어가 필요합니다.');
    const modePreset = globalThis.VibeComponents.modePresetFor(scene.rules);
    let triggers = scene.objects.filter(o => ['collectible','hazard','exit'].some(role=>globalThis.VibeComponents.objectHasRole(o,role)));
    if(lifecycle&&source.visit&&(!Array.isArray(source.visit.hidden)||new Set(source.visit.hidden).size!==source.visit.hidden.length))throw new Error('방문 숨김 목록을 확인하세요.');
    const collected = new Set(scene.visit?.hidden || []);
    const hidden = new Set(triggers.filter(o => globalThis.VibeComponents.objectHasRole(o,'collectible') && collected.has(o.id)).map(o => o.id));
    let collectedCount=lifecycle?lifecycle.collected:hidden.size;
    if(lifecycle&&(collected.size!==hidden.size||hidden.size>collectedCount))throw new Error('방문 수집 기록과 살아 있는 수정 또는 누적 점수가 다릅니다.');
    if(!restored)lifecycle?.checkDraw(registry,hidden,preparedBehavior?.state.visible);
    const poses = new Map();
    const arrival = triggers.find(o => globalThis.VibeComponents.objectHasRole(o,'exit') && o.id === scene.arrivalGateId&&active(o.id)) || actor || {x:0,y:0,z:0};
    if(!restored&&actor&&Object.hasOwn(scene,'arrivalGateId')){
      const baseline=respawnTransforms.get(actor.id),parent=actor.parentId?bases.get(actor.parentId):null;
      const position=parent?H.point(H.inverse(parent),[arrival.x,arrival.y,arrival.z]):[arrival.x,arrival.y,arrival.z];
      respawnTransforms.set(actor.id,{position,rotation:baseline.rotation.slice()});
    }
    const blockedGates = new Set();
    let portal = null;
    function insideGate(gate, x, y, z, transform=bases.get(gate.id)) {
      if(!actor||!active(gate.id))return false;
      const sensor=globalThis.VibeComponents.profileForRole(gate,'exit')?.sensor;
      if(!sensor)return false;
      if(modern) {
        const inverse=H.inverse(transform), p=H.point(inverse,[x,y,z]);
        const radius=actor.scale*Math.max(...H.lengths(inverse));
        return Math.hypot(p[0],p[2])<sensor.objectRadius+sensor.actorRadius*radius && p[1]<sensor.maxAltitudeObjectScale && p[1]>sensor.minAltitudeActorScale*radius;
      }
      return Math.hypot(x-gate.x,z-gate.z) < sensor.objectRadius*gate.scale + sensor.actorRadius*actor.scale &&
        y-gate.y < sensor.maxAltitudeObjectScale*gate.scale && y-gate.y > sensor.minAltitudeActorScale*actor.scale;
    }
    if (!restored&&Object.hasOwn(scene,'arrivalGateId')) {
      for (const gate of triggers)
        if (globalThis.VibeComponents.objectHasRole(gate,'exit') && insideGate(gate,arrival.x,arrival.y,arrival.z)) blockedGates.add(gate.id);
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
    if (modePreset.hazardMotion === 'pursue') {
      for (const o of triggers) if (globalThis.VibeComponents.objectHasRole(o,'hazard')) addPose(o);
    }
    let timer = scene.rules?.seconds || 60, playTime = 0, visitTime = 0;
    if (Number.isFinite(scene.visit?.remaining)) timer = Math.max(0, Math.min(timer,scene.visit.remaining));
    let mode = 'play', gateHint = false;
    let message = modePreset.objective === 'logic' ? 'E키로 상호작용하세요.' :
      modePreset.objective === 'reachExit' ? '시간 안에 관문에 도착하세요.' :
      modePreset.objective === 'surviveTimer' ? '시간이 끝날 때까지 가시 덤불을 피하세요.' :
      scene.goal === 0 ? '관문으로 이동하세요.' : '수정을 모아 관문에 도착하세요.';
    let keys = new Set(), lastJump = 0,lastInteract=0, jumpPending = false, paused = false, interactions=0,debuggerInputSequence=0;
    let animationMoving=false,animationAttackSequence=0,animationAttackUntil=0,animationAttackStart=-1,animationAttackEventIndex=0;
    let airSpeed = 0, grounded = arrival.y === 0;
    let world, playerBody;
    let height = 0.6 * (actor?.scale||1),rigid = [],bodyInfo=new Map(),navigationTasks=new Map(),navigationStatuses=new Map(),navigationOffsets=new Map(),navigationGoals=new Map();
    let playerOffset=[0,height,0],behavior;
    let speed=actor?.components?.controller?.speed ?? scene.speed;
    let attached=[];
    let cameraFocus=lifecycle?lifecycle.camera.focus.slice():[0,0,0];
    if(actor)cameraFocus=pos.slice();
    if (!restored&&(lifecycle || modern || scene.physics || props.some(o => o.body))) {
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
      const authoredCollider=actor.components?.collider;
      const controllerCollider=authoredCollider||globalThis.VibeComponents.actorProfile(actor.type)?.defaultCollider||defaultController;
      const half=controllerCollider.size.map(n=>n/2);
      playerBody = world.add(authoredCollider?defaultController:controllerCollider,
        {x:arrival.x, y:arrival.y + height, z:arrival.z}, {x:0.25 * actor.scale, y:height, z:0.25 * actor.scale}, true);
      playerOffset=authoredCollider?H.vector(bases.get(actor.id),controllerCollider.offset):[0,height,0];
      const halfObject=Object.fromEntries(['x','y','z'].map((k,i)=>[k,authoredCollider?half[i]:half[i]*actor.scale]));
      if(authoredCollider)world.reshapeAffine(playerBody,controllerCollider,halfObject,bases.get(actor.id));
      playerBody.mass=controllerCollider.mass;playerBody.material.friction=controllerCollider.friction;playerBody.material.restitution=controllerCollider.bounce;playerBody.updateMassProperties();
      playerBody.position.set(arrival.x+playerOffset[0],arrival.y+playerOffset[1],arrival.z+playerOffset[2]);
      bodyInfo.set(actor.id,{body:playerBody,spec:controllerCollider,half:halfObject,localOffset:controllerCollider.offset.slice()});
      }
      const byId = new Map(colliders.map(c => [c.id, c]));
      for (const o of props) {
        const original=originalByID.get(o.id), base=bases.get(o.id);
        const profileCollider=globalThis.VibeComponents.actorProfile(o.type)?.defaultCollider;
        const [radius, h] = defaultProps.get(o.type)||[.5,1];
        let half = [radius * o.scale, h * o.scale / 2, radius * o.scale];
        let offset = [0, half[1], 0];
        const component=o.components?.collider,specification=component?physicsSpec(o,component):o.body||profileCollider||defaultBody;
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
          world.add(o.body || profileCollider || defaultBody, center, {x:half[0], y:half[1], z:half[2]});
        const info={id:o.id,body,base,localOffset,spec:specification,half:{x:half[0],y:half[1],z:half[2]}};bodyInfo.set(o.id,info);
        if(modern && specification.kind!=='dynamic')attached.push(info);
        if (specification.kind === 'dynamic') {
          rigid.push({id:o.id,pose:addPose(o), body, center, offset:new world.C.Vec3(...offset), rotated:new world.C.Vec3()});
        }
      }
      }
    }

    if(world)world.replaceHinges(hingeEntries(authored,bodyInfo,bases));

    function bodyDescriptor(o,record){
      const isController=controlled(o);
      if(!isController&&!defaultProps.has(o.type)&&!o.components?.collider)return null;
      const prototype=lifecycle.prototype(record.prototypeId),component=o.components?.collider;
      let spec,half,localOffset;
      if(component){spec=physicsSpec(o,component);half=component.size.map(n=>n/2);localOffset=component.offset.slice();}
      else if(isController){spec=globalThis.VibeComponents.actorProfile(o.type)?.defaultCollider||defaultController;half=spec.size.map(n=>n/2);localOffset=spec.offset.slice();}
      else if(o.body){spec=o.body;half=prototype.collider.half.slice();localOffset=prototype.collider.offset.slice();}
      else {spec=globalThis.VibeComponents.actorProfile(o.type)?.defaultCollider;half=spec.size.map(n=>n/2);localOffset=spec.offset.slice();}
      return {isController,spec,half,localOffset};
    }
    function prepareBody(o,matrix,record){
      const descriptor=bodyDescriptor(o,record);if(!descriptor)return null;
      const {isController,spec,half,localOffset}=descriptor;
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

    function hingeEntries(objects,bodies,basesByID){
      if(!world)return [];
      const C=world.C,entries=[];
      for(const object of objects){
        const hinge=object.components?.hinge;if(!hinge)continue;
        const owner=bodies.get(object.id),target=bodies.get(hinge.connectedTo),ownerBase=basesByID.get(object.id),targetBase=basesByID.get(hinge.connectedTo);
        if(!owner||!target||!ownerBase||!targetBase)throw new Error('경첩에 연결된 활성/비활성 강체를 찾을 수 없습니다. '+object.id);
        const pivot=(info,matrix,anchor)=>{
          const point=H.vector(matrix,anchor),offset=H.vector(matrix,info.localOffset);
          return point.map((value,index)=>value-offset[index]);
        };
        const axis=(matrix,value)=>{
          const local=H.vector(matrix,value),length=Math.hypot(...local);
          if(length<1e-9)throw new Error('경첩 축이 퇴화했습니다. '+object.id);
          return local.map(value=>value/length);
        };
        const axisA=axis(ownerBase,hinge.axis),axisB=axis(targetBase,hinge.connectedAxis),reference=new C.Quaternion();
        reference.setFromVectors(new C.Vec3(...axisB),new C.Vec3(...axisA));
        entries.push({id:object.id,bodyA:owner.body,bodyB:target.body,pivotA:pivot(owner,ownerBase,hinge.anchor),pivotB:pivot(target,targetBase,hinge.connectedAnchor),
          axisA,axisB,lowerLimit:hinge.lowerLimit,upperLimit:hinge.upperLimit,maxForce:hinge.maxForce,
          collideConnected:hinge.collideConnected,referenceRelative:reference.toArray()});
      }
      return entries;
    }

    function checkPlannedFrame(logic,registration,objects,matrices,positions,controller){
      const hiddenIDs=new Set([...hidden].filter(id=>objects.some(o=>o.id===id)));
      for(const [id,visible] of Object.entries(logic.visible))if(!visible)hiddenIDs.add(id);
      const candidate=lifecycle.restoreRegistry(registration);
      for(const o of objects)if(!candidate.isActive(candidate.reference(o.id)))hiddenIDs.add(o.id);
      const camera={controller:controller?candidate.reference(controller.id):null,focus:controller?H.position(matrices.get(controller.id)):cameraFocus.slice()};
      const frame={visitEpoch:'x'.repeat(64),resourceRevision:9007199254740991,
        playTime:Math.round(visitTime*1e9)/1e9,status:{mode,collected:collectedCount,goal:scene.goal,remaining:modePreset.countdown?Math.ceil(timer):null,message},
        registry:registration,camera,hidden:[...hiddenIDs],logic,
        poses:objects.map(o=>{const matrix=matrices.get(o.id),pose=positions.get(o.id);return {id:o.id,p:H.position(matrix),q:pose?pose.q.slice():H.orientation(matrix),matrix:matrix.slice()};})};
      // A portal can follow spawn in this same tick. Reserve both duplicated
      // visit snapshots and worst legal wire identity/sequence spellings.
      frame.status.message='<'.repeat(240);
      frame.portal={levelId:'x'.repeat(64),actorId:'x'.repeat(64)};
      frame.visit={hidden:[...hidden].filter(id=>objects.some(o=>o.id===id)),remaining:modePreset.countdown?timer:null,logic,lifecycle:{registry:registration,placements:lifecycle.placements(objects),camera,collected:collectedCount}};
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
        const nextRespawnTransforms=new Map([...respawnTransforms].filter(([id])=>nextByID.has(id)));
        const nextPoses=new Map([...poses].filter(([id])=>nextByID.has(id)));
        const nextBodies=new Map([...bodyInfo].filter(([id])=>nextByID.has(id)));
        const nextRigid=rigid.filter(info=>nextByID.has(info.id));let nextAttached=attached.filter(info=>nextByID.has(info.id));
        for(const record of preview.snapshot.actors)if(addedIDs.has(record.id)){
          const object=nextByID.get(record.id),matrix=nextMatrices.get(record.id);nextBases.set(record.id,matrix);nextRespawnTransforms.set(record.id,initialTransform(object));
          const made=prepareBody(object,matrix,record);
          if(made){
            created.push(made.info.body);nextBodies.set(record.id,made.info);
            if(made.pose)nextPoses.set(record.id,made.pose);
            if(made.rigid)nextRigid.push(made.rigid);
            if(made.attached)nextAttached.push(made.info);
          }
          if(globalThis.VibeComponents.objectHasRole(object,'hazard')&&modePreset.hazardMotion==='pursue'&&!nextPoses.has(record.id))nextPoses.set(record.id,{id:record.id,p:H.position(matrix),q:[0,0,0,1]});
        }
        const replacedBodies=[];
        for(const ref of preview.activated){
          const old=bodyInfo.get(ref.actorId);
          if(!old||controlled(nextByID.get(ref.actorId))||old.spec?.kind==='dynamic')continue;
          const made=prepareBody(nextByID.get(ref.actorId),nextMatrices.get(ref.actorId),candidateRegistry.resolve(ref));
          world.setCollisionEnabled(made.info.body,behavior?.state.collision[ref.actorId]!==false);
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
        previous={registry:before,authored,originalByID,bases,respawnTransforms,poses:new Map(poses),bodyInfo,rigid,attached,objects:scene.objects,props,triggers,actor,player,pos,playerBody,playerOffset,height,speed,initialFacing,facing,stepTime,grounded,cameraFocus:cameraFocus.slice(),jumpPending,interactions,airSpeed,gateHint,hidden:[...hidden],blockedGates:[...blockedGates]};
        receipt=world.commitChange(physicsPlan);
        world.replaceHinges(hingeEntries(nextObjects,nextBodies,nextBases),receipt);
        const result=registry.commit(plan);committed=true;
        if(behaviorPlan)behaviorReceipt=behavior.commitChange(behaviorPlan);
        authored=nextObjects;originalByID=nextByID;bases=nextBases;respawnTransforms=nextRespawnTransforms;
        poses.clear();for(const [id,pose] of nextPoses)poses.set(id,pose);
        bodyInfo=nextBodies;rigid=nextRigid;attached=nextAttached;
        scene.objects=authored.map(o=>{const matrix=nextMatrices.get(o.id),p=H.position(matrix);return {...o,x:p[0],y:p[1],z:p[2],scale:Math.max(...H.lengths(matrix))};});
        props=scene.objects.filter(o=>!controlled(o)&&(defaultProps.has(o.type)||o.components?.collider));
        triggers=scene.objects.filter(o=>['collectible','hazard','exit'].some(role=>globalThis.VibeComponents.objectHasRole(o,role)));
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
        for(const ref of preview.deactivated)finishNavigation(ref.actorId,'stopped');
        for(const id of removedIDs){navigationTasks.delete(id);navigationStatuses.delete(id);navigationOffsets.delete(id);navigationGoals.delete(id);}
        return result;
      }catch(error){
        behavior?.rollbackChange(behaviorReceipt);
        if(receipt)world.rollbackChange(receipt);
        if(committed&&previous){
          registry=lifecycle.restoreRegistry(previous.registry);authored=previous.authored;originalByID=previous.originalByID;bases=previous.bases;respawnTransforms=previous.respawnTransforms;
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
    function matrices(){return matrixCache||(matrixCache=calculateMatrices());}
    function calculateMatrices() {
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
      if(playTime>0) for(const o of authored) if(globalThis.VibeComponents.objectHasRole(o,'collectible') && !hidden.has(o.id)&&active(o.id)) {
        const p=[o.x,o.y+.11+Math.sin(playTime*2+o.x)*.08*o.scale,o.z];
        locals.set(o.id,H.delta(H.local(o),quaternion(playTime*.48+o.z),p));
      }
      return H.world(authored,overrides,locals);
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
      else if(property==='collision.enabled')result=active(id)&&behavior?.state.collision[id]!==false;
      else if(property==='navigation.status')result=navigationStatuses.get(id)||'idle';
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
        const change=H.multiply(m,H.inverse(entry.base)), q=H.orientation(change), rotation=H.rotation(q);
        // A rotating child below nonuniform scale can change shear/scale each tick.
        // Reuse the collision shape only when the change is a rigid rotation.
        const rigid=[0,1,2,4,5,6,8,9,10].every(i=>Math.abs(change[i]-rotation[i])<1e-8);
        if(entry.spec.kind==='kinematic'){
          if(rigid){world.driveKinematic(entry.body,p,q);continue;}
          // A changing affine shape is rebuilt at its authored transform. Deformation
          // is not converted into an angular motor, so only rigid motion pushes bodies.
          world.reshapeAffine(entry.body,entry.spec,entry.half,m);
          entry.base=m.slice();entry.body.position.set(...p);entry.body.quaternion.set(0,0,0,1);
          entry.body.velocity.setZero();entry.body.angularVelocity.setZero();entry.body.aabbNeedsUpdate=true;entry.body.updateInertiaWorld(true);
          world.markKinematicStepDownUnsafe(entry.body);
          continue;
        }
        entry.body.position.set(...p);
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
      if(action.type==='navigate'){
        const id=action.target,object=originalByID.get(id),info=bodyInfo.get(id);
        const isController=object&&controlled(object),isDynamicCollider=object?.components?.collider?.kind==='dynamic';
        if(!object||!active(id)||!world||!info||!world.isAttached(info.body)||info.spec.kind!=='dynamic'||!(isController||isDynamicCollider))throw new Error('경로 이동에는 활성 controller 또는 동적 collider가 필요합니다.');
        const sameGoal=(left,right)=>left&&Math.hypot(left[0]-right[0],left[1]-right[1],left[2]-right[2])<=0.5;
        const previousGoal=navigationGoals.get(id),currentTask=navigationTasks.get(id),status=navigationStatuses.get(id);
        if(sameGoal(previousGoal,action.value)&&(currentTask||status==='blocked'))return;
        if(sameGoal(previousGoal,action.value)&&status==='arrived'){
          const arrivedRoot=H.position(matrices().get(id));
          if(Math.hypot(arrivedRoot[0]-previousGoal[0],arrivedRoot[1]-previousGoal[1],arrivedRoot[2]-previousGoal[2])<=0.2)return;
        }
        if(currentTask&&currentTask.repathElapsed<0.25)return;
        const root=H.position(matrices().get(id)),body=info.body,offset=[body.position.x-root[0],body.position.y-root[1],body.position.z-root[2]];
        const destination=action.value.map((value,index)=>value+offset[index]);
        const path=world.findNavigationPath(body,destination,{halfHeight:info.half.y});
        if(!path){
          finishNavigation(id,'blocked');
          navigationGoals.set(id,action.value.slice());
          navigationStatuses.set(id,'blocked');
          throw new Error('경로를 찾을 수 없습니다. 목적지 주변에 바닥과 빈 공간이 있는지 확인하세요.');
        }
        if(!isController)world.lockNavigationBody(body);
        const speed=object.components?.controller?.speed??scene.speed;
        navigationGoals.set(id,action.value.slice());
        navigationTasks.set(id,{path,index:1,destination:action.value.slice(),speed,offset,last:[body.position.x,body.position.y,body.position.z],stalled:0,repathElapsed:0});
        navigationOffsets.set(id,offset.slice());navigationStatuses.set(id,'moving');return;
      }
      if(action.type==='playAudio'||action.type==='stopAudio'){
        if(action.type==='stopAudio'&&audioEvents.length>=128)audioEvents.length=0;
        if(audioEvents.length>=128)throw new Error('한 프레임의 WAV 오디오 이벤트는 128개까지입니다.');
        const seq=++audioSequence;
        if(!Number.isSafeInteger(seq))throw new Error('오디오 이벤트 순서가 안전한 정수 범위를 넘었습니다.');
        if(action.type==='playAudio'){
          const assetId=action.audioAssetId,asset=(source.assets||[]).find(item=>item.id===assetId&&item.kind==='audio');
          if(!asset||typeof assetId!=='string')throw new Error('재생할 프로젝트 WAV 에셋을 찾을 수 없습니다.');
          const bus=action.bus==='music'?'music':'effects';
          audioEvents.push({seq,type:'play',assetId,loop:action.loop===true,bus,...(typeof action.sourceActorId==='string'?{sourceActorId:action.sourceActorId}:{})});
        }else audioEvents.push({seq,type:'stop'});
        return;
      }
      if(action.type==='visible'){
        // The interpreter writes state.visible only after this preparation succeeds.
        lifecycle?.checkDraw(registry,hidden,behavior?.state.visible,{id:action.target,enabled:action.enabled});
        return;
      }
      if(action.type==='collision'){
        const info=bodyInfo.get(action.target),body=info?.body;
        if(!body)throw new Error('행동의 충돌체를 찾을 수 없습니다: '+action.target);
        world.setCollisionEnabled(body,action.enabled);return;
      }
      if(action.type==='impulse'){
        const info=bodyInfo.get(action.target),body=info?.body;
        if(!body)throw new Error('충격량의 물리 본체를 찾을 수 없습니다: '+action.target);
        world.applyImpulse(body,action.value);return;
      }
      if(action.type==='applyForce'){
        const info=bodyInfo.get(action.target),body=info?.body;
        if(!body)throw new Error('힘의 물리 본체를 찾을 수 없습니다: '+action.target);
        world.applyForce(body,action.value);return;
      }
      if(action.type==='setVelocity'){
        const info=bodyInfo.get(action.target),body=info?.body;
        if(!body)throw new Error('선속도의 물리 본체를 찾을 수 없습니다: '+action.target);
        world.setLinearVelocity(body,action.value);return;
      }
      if(action.type==='setAngularVelocity'){
        const info=bodyInfo.get(action.target),body=info?.body;
        if(!body)throw new Error('각속도의 물리 본체를 찾을 수 없습니다: '+action.target);
        world.setAngularVelocity(body,action.value);return;
      }
      if(action.type==='respawn'){respawnActor(action.target);return;}
      if(action.type==='setRespawnPoint'){setRespawnPoint(action.target);return;}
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
        if(pointInTrigger(trigger,values.get(o.id),controllerCenter))inside.add(o.id);
      }
      return inside;
    }
    function pointInTrigger(trigger,matrix,point){
      const local=H.point(H.inverse(matrix),point).map((v,i)=>v-trigger.offset[i]);
      if(trigger.shape==='capsule'){
        const shape=world.capsuleShape(trigger.size),sample=new world.C.Vec3(...local);
        return shape.faces.every((face,index)=>{
          const delta=sample.vsub(shape.vertices[face[0]]);
          return shape.faceNormals[index].dot(delta)<=1e-8;
        });
      }
      return trigger.shape==='sphere'?Math.hypot(...local)<=Math.max(...trigger.size)/2:local.every((v,i)=>Math.abs(v)<=trigger.size[i]/2);
    }
    let triggerNarrowphase,triggerContacts=[],triggerFriction=[];
    function triggerBody(trigger,matrix){
      const C=world.C,body=new C.Body({mass:0}),position=H.point(matrix,trigger.offset);
      body.position.set(...position);body.collisionResponse=false;
      if(trigger.shape==='sphere'){
        const columns=[0,4,8].map(k=>matrix.slice(k,k+3));
        const scale=Math.sqrt(Math.max(...columns.map(a=>columns.reduce((sum,b)=>sum+Math.abs(a.reduce((dot,v,k)=>dot+v*b[k],0)),0))));
        body.addShape(new C.Sphere(Math.max(...trigger.size)*scale/2));
      }else if(trigger.shape==='capsule'){
        const source=world.capsuleShape(trigger.size),vertices=source.vertices.map(vertex=>new C.Vec3(...H.vector(matrix,vertex.toArray())));
        body.addShape(new C.ConvexPolyhedron(vertices,source.faces.map(face=>face.slice())));
      }else{
        const box=new C.Box(new C.Vec3(...trigger.size.map(n=>n/2))).convexPolyhedronRepresentation;
        const vertices=box.vertices.map(vertex=>new C.Vec3(...H.vector(matrix,vertex.toArray())));
        body.addShape(new C.ConvexPolyhedron(vertices,box.faces.map(face=>face.slice())));
      }
      return body;
    }
    function volumeOverlaps(sensor,target){
      if(sensor.position.distanceTo(target.position)>sensor.boundingRadius+target.boundingRadius)return false;
      if(!triggerNarrowphase)triggerNarrowphase=new world.C.Narrowphase(world.raw);
      try{
        triggerNarrowphase.getContacts([sensor],[target],world.raw,triggerContacts,[],triggerFriction,[]);
        return triggerContacts.length>0;
      }finally{
        triggerContacts.length=0;triggerFriction.length=0;
        triggerNarrowphase.result=triggerContacts;triggerNarrowphase.frictionResult=triggerFriction;
        triggerNarrowphase.contactPointPool=[];triggerNarrowphase.frictionEquationPool=[];triggerNarrowphase.currentContactMaterial=null;
      }
    }
    function filterAllows(source,target){
      const a=bodyInfo.get(source),b=bodyInfo.get(target);
      const groupA=a?.spec.collisionGroup??1,maskA=a?.body.collisionFilterMask??a?.spec.collisionMask??-1;
      const groupB=b?.spec.collisionGroup??1,maskB=b?.body.collisionFilterMask??b?.spec.collisionMask??-1;
      return (groupA&maskB)!==0&&(groupB&maskA)!==0;
    }
    function sensedPairs(){
      const values=matrices(),triggerPairs=[],contactPairs=[],seen=new Set();
      for(const source of authored){
        const trigger=source.components?.trigger;if(!trigger||!active(source.id))continue;
        const matrix=values.get(source.id),sensor=world?triggerBody(trigger,matrix):null;
        for(const other of authored){
          if(other.id===source.id||!active(other.id)||!filterAllows(source.id,other.id))continue;
          const body=bodyInfo.get(other.id)?.body;
          // Controller behavior deliberately keeps its historical center-point
          // rule. Other physical actors use their full Cannon collision volume;
          // render-only actors retain point sensing because they have no body.
          const point=other.id===actor?.id||!body;
          const overlaps=point?pointInTrigger(trigger,matrix,other.id===actor?.id&&body?body.position.toArray():H.position(values.get(other.id))):volumeOverlaps(sensor,body);
          if(overlaps)triggerPairs.push({source:registry.reference(source.id),other:registry.reference(other.id)});
        }
      }
      const byBody=new Map([...bodyInfo].map(([id,value])=>[value.body,id]));
      if(world)for(const contact of world.contactsForStep()){
        const a=byBody.get(contact.bi),b=byBody.get(contact.bj);
        if(!a||!b||!active(a)||!active(b)||!filterAllows(a,b))continue;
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
        const bodyIDs=new Map([...bodyInfo].map(([id,info])=>[info.body,id]));
        if(world)for(const contact of world.contactsForStep()){
          const other=contact.bi===playerBody?contact.bj:contact.bj===playerBody?contact.bi:null;
          if(other===world.raw.bodies[0]){
            const info=bodyInfo.get(actor.id),ground=world.raw.bodies[0];
            const group=info?.spec.collisionGroup??1,mask=info?.body.collisionFilterMask??info?.spec.collisionMask??-1;
            if((group&(ground.collisionFilterMask??-1))!==0&&((ground.collisionFilterGroup??1)&mask)!==0)contacts.add(actor.id);
            continue;
          }
          const otherID=bodyIDs.get(other);
          if(otherID&&filterAllows(actor.id,otherID)){contacts.add(actor.id);if(active(otherID))contacts.add(otherID);}
        }
        const count=interactions;interactions=0;
        return {triggers:inside,contacts,interactions:count,...(lifecycle?sensedPairs():{})};
      });
    }

    function input(state) {
      if(disposed)return;
      if(state.debugger&&Number.isSafeInteger(state.debugger.sequence)&&state.debugger.sequence>debuggerInputSequence){
        behavior?.debugCommand(state.debugger);debuggerInputSequence=state.debugger.sequence;
      }
      if(!started)state={...state,paused:true};
      const inputBlocked=!!state.paused||!!state.blocked;
      const nextKeys=new Set(inputBlocked?[]:state.keys);
      const triggerAnimationAttack=count=>{
        const component=actor?.components?.animation;
        if(!component||mode!=='play'||count<=0)return;
        const asset=scene.assets?.find(item=>item.id===actor.assetId),clip=asset?.animationClips?.find(item=>item.name===component.attackClip);
        animationAttackSequence+=count;animationAttackStart=visitTime;animationAttackEventIndex=0;animationAttackUntil=visitTime+(clip?.duration||.6);
      };
      if(Number.isSafeInteger(state.interact)&&state.interact>=0){if(state.interact>lastInteract){const count=state.interact-lastInteract;if(!inputBlocked&&actor){interactions+=count;triggerAnimationAttack(count);}lastInteract=state.interact;}}
      else if(!inputBlocked&&actor&&nextKeys.has('KeyE')&&!keys.has('KeyE')){interactions++;triggerAnimationAttack(1);}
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

    const rootMotionCurves=new Map();
    function rootMotionCurve(object){
      const component=object?.components?.animation,nodeName=component?.rootMotionNode;
      if(!nodeName)return null;
      const asset=scene.assets?.find(item=>item.id===object.assetId);
      if(!asset?.skeletalGltf)throw new Error('루트 모션 스켈레탈 에셋을 찾을 수 없습니다.');
      const key=[asset.id,nodeName,component.moveClip].join('\0');if(rootMotionCurves.has(key))return rootMotionCurves.get(key);
      const document=JSON.parse(asset.skeletalGltf),nodes=document.nodes||[],matches=[];
      nodes.forEach((node,index)=>{if(node?.name===nodeName)matches.push(index);});
      if(matches.length!==1)throw new Error('루트 모션 본 이름이 고유하지 않습니다: '+nodeName);
      const clip=(document.animations||[]).find(value=>value?.name===component.moveClip),channel=clip?.channels?.find(value=>value?.target?.node===matches[0]&&value.target.path==='translation');
      if(!clip||!channel||clip.channels.filter(value=>value?.target?.node===matches[0]&&value.target.path==='translation').length!==1)throw new Error('이동 클립의 루트 모션 translation 트랙을 찾을 수 없습니다.');
      const sampler=clip.samplers?.[channel.sampler],input=document.accessors?.[sampler?.input],output=document.accessors?.[sampler?.output],interpolation=sampler?.interpolation||'LINEAR';
      if(!input||input.type!=='SCALAR'||input.componentType!==5126||input.sparse||!output||output.type!=='VEC3'||output.componentType!==5126||output.sparse||!['LINEAR','STEP','CUBICSPLINE'].includes(interpolation)||output.count!==input.count*(interpolation==='CUBICSPLINE'?3:1))throw new Error('루트 모션 accessor를 확인하세요.');
      const decodedBuffers=new Map();
      function bufferBytes(index){
        if(decodedBuffers.has(index))return decodedBuffers.get(index);
        if(!Number.isSafeInteger(index)||index<0||index>=(document.buffers||[]).length)throw new Error('루트 모션 buffer 인덱스가 올바르지 않습니다.');
        const spec=document.buffers[index],uri=spec?.uri,comma=typeof uri==='string'?uri.indexOf(','):-1;
        if(!Number.isSafeInteger(spec?.byteLength)||spec.byteLength<0)throw new Error('루트 모션 buffer byteLength가 올바르지 않습니다.');
        if(comma<0||!/^data:[^,]*;base64$/i.test(uri.slice(0,comma)))throw new Error('루트 모션 버퍼는 포함된 base64 data URI여야 합니다.');
        const encoded=uri.slice(comma+1),alphabet='ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/',padding=encoded.endsWith('==')?2:encoded.endsWith('=')?1:0;
        if(encoded.length%4||!/^([A-Za-z0-9+/]{4})*([A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(encoded))throw new Error('루트 모션 버퍼 base64 형식이 올바르지 않습니다.');
        const bytes=new Uint8Array(encoded.length/4*3-padding);let out=0,acc=0,bits=0;
        for(const char of encoded){if(char==='=')break;const value=alphabet.indexOf(char);if(value<0)throw new Error('루트 모션 버퍼 base64 형식이 올바르지 않습니다.');acc=(acc<<6)|value;bits+=6;if(bits>=8){bits-=8;bytes[out++]=(acc>>bits)&255;}}
        if(bytes.length<spec.byteLength)throw new Error('루트 모션 buffer byteLength가 실제 데이터보다 큽니다.');decodedBuffers.set(index,bytes);return bytes;
      }
      function accessor(index,components){
        const value=Number.isSafeInteger(index)&&index>=0?document.accessors?.[index]:null,viewIndex=value?.bufferView,view=Number.isSafeInteger(viewIndex)&&viewIndex>=0?document.bufferViews?.[viewIndex]:null,buffer=view&&bufferBytes(view.buffer),element=components*4;
        const viewOffset=view?.byteOffset??0,viewLength=view?.byteLength,accessorOffset=value?.byteOffset??0,stride=view?.byteStride??element;
        const count=value?.count,endInView=accessorOffset+(count-1)*stride+element,start=viewOffset+accessorOffset,end=start+(count-1)*stride+element;
        if(!value||!view||value.componentType!==5126||value.normalized||value.sparse||!Number.isSafeInteger(count)||count<1||
          !Number.isSafeInteger(viewOffset)||viewOffset<0||!Number.isSafeInteger(viewLength)||viewLength<0||!Number.isSafeInteger(accessorOffset)||accessorOffset<0||
          !Number.isSafeInteger(stride)||stride<element||stride>252||stride%4!==0||!Number.isSafeInteger(endInView)||endInView>viewLength||
          !Number.isSafeInteger(end)||start<0||end>buffer.length)throw new Error('루트 모션 accessor 범위가 올바르지 않습니다.');
        const data=new DataView(buffer.buffer,buffer.byteOffset,buffer.byteLength);
        return {count:value.count,read(sample,component){return data.getFloat32(start+sample*stride+component*4,true);}};
      }
      const times=accessor(sampler.input,1),values=accessor(sampler.output,3),keyTimes=Array.from({length:times.count},(_,index)=>times.read(index,0));
      if(keyTimes.some((time,index)=>!Number.isFinite(time)||time<0||index>0&&time<=keyTimes[index-1]))throw new Error('루트 모션 시간 key는 엄격히 증가해야 합니다.');
      const vectorAt=key=>{const index=interpolation==='CUBICSPLINE'?key*3+1:key;return [values.read(index,0),values.read(index,1),values.read(index,2)];};
      const sample=time=>{
        if(time<=keyTimes[0])return vectorAt(0);
        if(time>=keyTimes[keyTimes.length-1])return vectorAt(keyTimes.length-1);
        let low=0,high=keyTimes.length-1;while(high-low>1){const mid=(low+high)>>1;if(keyTimes[mid]<=time)low=mid;else high=mid;}
        if(interpolation==='STEP')return vectorAt(low);
        const span=keyTimes[high]-keyTimes[low],u=(time-keyTimes[low])/span,p0=vectorAt(low),p1=vectorAt(high);
        if(interpolation==='LINEAR')return p0.map((value,index)=>value+(p1[index]-value)*u);
        const outgoing=[0,1,2].map(index=>values.read(low*3+2,index)),incoming=[0,1,2].map(index=>values.read(high*3,index)),u2=u*u,u3=u2*u;
        return p0.map((value,index)=>(2*u3-3*u2+1)*value+(u3-2*u2+u)*span*outgoing[index]+(-2*u3+3*u2)*p1[index]+(u3-u2)*span*incoming[index]);
      };
      const duration=asset.animationClips?.find(value=>value.name===component.moveClip)?.duration;
      if(!Number.isFinite(duration)||duration<=0)throw new Error('루트 모션 이동 클립 길이가 올바르지 않습니다.');
      const start=sample(0),end=sample(duration),cycle=end.map((value,index)=>value-start[index]);
      const at=time=>{const cycles=Math.floor(time/duration),position=sample(time-cycles*duration);return position.map((value,index)=>value+cycles*cycle[index]);};
      const result={at};
      if(rootMotionCurves.size>=4)rootMotionCurves.delete(rootMotionCurves.keys().next().value);
      rootMotionCurves.set(key,result);return result;
    }
    let movementDisplacement=[0,0];

    function movement(dt) {
      invalidateMatrices();
      movementDisplacement=[0,0];
      if(!actor){animationMoving=false;return [0,0];}
      const pressed = (a, b) => Number(keys.has(a) || keys.has(b));
      const right = pressed('KeyD','ArrowRight') - pressed('KeyA','ArrowLeft');
      const forward = pressed('KeyW','ArrowUp') - pressed('KeyS','ArrowDown');
      const length = Math.hypot(right, forward);
      if (!length) { animationMoving=false;player.q = quaternion(facing); return [0, 0]; }
      const dx = (right * Math.cos(yaw) - forward * Math.sin(yaw)) / length;
      const dz = (-right * Math.sin(yaw) - forward * Math.cos(yaw)) / length;
      const turn = Math.atan2(dx, dz) - facing;
      facing += Math.atan2(Math.sin(turn), Math.cos(turn)) * (1 - Math.exp(-18 * dt));
      const previousMotionTime=speed>0?stepTime/(speed*3.8):0;
      stepTime += dt * speed * 3.8;
      const configuredRootMotion=rootMotionCurve(actor);
      if(configuredRootMotion){
        const previous=configuredRootMotion.at(previousMotionTime),next=configuredRootMotion.at(speed>0?stepTime/(speed*3.8):previousMotionTime);
        const worldDelta=H.vector(matrices().get(actor.id),[next[0]-previous[0],0,next[2]-previous[2]]);
        movementDisplacement=[worldDelta[0],worldDelta[2]];
        const distance=Math.hypot(...movementDisplacement),maximum=Math.max(0,speed*dt);
        if(distance>maximum&&distance>0)movementDisplacement=movementDisplacement.map(value=>value*maximum/distance);
      }else movementDisplacement=[dx*speed*dt,dz*speed*dt];
      player.q = quaternion(facing, Math.sin(stepTime) * 0.045);
      animationMoving=true;
      return [dx, dz];
    }

    function finishNavigation(id,status) {
      const hadTask=navigationTasks.delete(id);
      if(status==='cancelled'||status==='stopped')navigationGoals.delete(id);
      if(!hadTask){if(status==='cancelled'||status==='stopped')navigationStatuses.set(id,status);return false;}
      const info=bodyInfo.get(id),object=originalByID.get(id);
      if(info?.body&&!controlled(object)&&info.spec.kind==='dynamic')world.stopNavigationDrive(info.body);
      navigationStatuses.set(id,status);return true;
    }

    function driveNavigationTasks(dt) {
      for(const [id,task] of navigationTasks){
        task.repathElapsed+=dt;
        const info=bodyInfo.get(id),body=info?.body;
        if(!active(id)||!body||!world.isAttached(body)){finishNavigation(id,'stopped');continue;}
        let point=task.path[task.index];
        while(point&&Math.hypot(point[0]-body.position.x,point[2]-body.position.z)<0.13&&Math.abs(point[1]-body.position.y)<0.24){
          task.index++;point=task.path[task.index];
        }
        if(!point){finishNavigation(id,'arrived');const support=world.supportVelocity(body);world.drive(body,support?.x??0,support?.z??0,dt);continue;}
        const dx=point[0]-body.position.x,dz=point[2]-body.position.z,distance=Math.hypot(dx,dz),support=world.supportVelocity(body);
        const vx=(distance>1e-6?dx/distance*task.speed:0)+(support?.x??0),vz=(distance>1e-6?dz/distance*task.speed:0)+(support?.z??0);
        world.driveNavigation(body,vx,vz,dt);
        if(support&&distance>1e-6)world.tryStepUp(body,[dx/distance*task.speed*dt,dz/distance*task.speed*dt],[dx,dz]);
        const moved=Math.hypot(body.position.x-task.last[0],body.position.z-task.last[2]);
        task.stalled=moved<0.005&&distance>0.25?task.stalled+dt:0;
        task.last=[body.position.x,body.position.y,body.position.z];
        if(task.stalled>=0.75){finishNavigation(id,'blocked');const support=world.supportVelocity(body);world.drive(body,support?.x??0,support?.z??0,dt);continue;}
        if(id===actor?.id&&distance>1e-6){
          const turn=Math.atan2(dx,dz)-facing;facing+=Math.atan2(Math.sin(turn),Math.cos(turn))*(1-Math.exp(-18*dt));
          stepTime+=dt*task.speed*3.8;player.q=quaternion(facing,Math.sin(stepTime)*0.045);animationMoving=true;
        }else if(poses.has(id))poses.get(id).q=quaternion(Math.atan2(dx,dz));
      }
    }

    function setRespawnPoint(id){
      const o=originalByID.get(id);
      if(!o||!active(id))throw new Error('리스폰 지점을 설정할 액터가 없거나 비활성 상태입니다: '+id);
      const values=matrices(),worldMatrix=values.get(id);
      const local=o.parentId?H.multiply(H.inverse(values.get(o.parentId)),worldMatrix):worldMatrix;
      const position=H.position(local),rotation=euler(local);
      const lowY=o.parentId?-64:0,highY=o.parentId?64:12;
      // Grounded controller integration can leave the root a few sub-microns
      // below zero. Store the intended floor plane rather than rejecting the
      // checkpoint for floating-point contact drift.
      if(!o.parentId&&position[1]<0&&position[1]>=-1e-5)position[1]=0;
      if(position.some((value,index)=>!Number.isFinite(value)||value<(index===1?lowY:-64)||value>(index===1?highY:64))||rotation.some(value=>!Number.isFinite(value)||value < -360||value > 360))throw new Error('리스폰 지점은 액터의 로컬 위치·회전 허용 범위 안에 있어야 합니다: '+id);
      respawnTransforms.set(id,{position,rotation});
    }
    function respawnActor(id){
      const o=originalByID.get(id),saved=respawnTransforms.get(id);
      if(!o||!saved||!active(id))throw new Error('리스폰 대상 액터가 없거나 비활성 상태입니다: '+id);
      finishNavigation(id,'cancelled');
      const before=matrices(),candidate={...o,x:saved.position[0],y:saved.position[1],z:saved.position[2],rotation:saved.rotation.slice()};
      const matrix=o.parentId?H.multiply(before.get(o.parentId),H.local(candidate)):H.local(candidate);
      H.world(authored.map(object=>object.id===id?candidate:object),new Map([...poses].filter(([key])=>key!==id).map(([key])=>[key,before.get(key)])));
      Object.assign(o,candidate);bases.set(id,matrix);
      const pose=poses.get(id);
      if(pose){pose.p=H.position(matrix);pose.q=[0,0,0,1];}
      const info=bodyInfo.get(id);
      if(info){
        const offset=H.vector(matrix,info.localOffset);
        world.reshapeAffine(info.body,info.spec,info.half,matrix);info.base=matrix.slice();
        world.reset(info.body,{x:matrix[12]+offset[0],y:matrix[13]+offset[1],z:matrix[14]+offset[2]});
        navigationOffsets.set(id,offset.slice());
        const moving=rigid.find(entry=>entry.id===id);
        if(moving){moving.offset.set(...offset);moving.center={x:info.body.position.x,y:info.body.position.y,z:info.body.position.z};}
        if(id===actor?.id)playerOffset=offset;
      }
        if(id===actor?.id&&pose){
        [pos[0],pos[1],pos[2]]=pose.p;pose.p=pos;
        initialFacing=facing=Math.atan2(matrix[8],matrix[10]);
        cameraFocus=pos.slice();airSpeed=0;grounded=matrix[13]===0;stepTime=0;gateHint=false;jumpPending=false;interactions=0;
      }
      invalidateMatrices();syncAttached();
    }
    function respawn() {
      if(!actor)return;
      invalidateMatrices();
      const spawn=H.position(bases.get(actor.id));
      [pos[0], pos[1], pos[2]] = spawn;
      airSpeed = 0; grounded = spawn[1] === 0; stepTime = 0; gateHint = false; jumpPending = false;
      animationAttackUntil=0;animationMoving=false;animationAttackStart=-1;animationAttackEventIndex=0;
      if (world) world.reset(playerBody, {x:spawn[0]+playerOffset[0], y:spawn[1]+playerOffset[1], z:spawn[2]+playerOffset[2]});
    }

    function interact(dt){try{return interactStep(dt);}finally{invalidateMatrices();}}
    function dispatchAnimationEvents(){
      const markers=actor?.components?.animation?.events;
      if(!Array.isArray(markers)||animationAttackStart<0||mode!=='play'||portal)return;
      const elapsed=visitTime-animationAttackStart;
      while(animationAttackEventIndex<markers.length&&markers[animationAttackEventIndex].time<=elapsed+1e-12){
        behavior?.emitSignal(markers[animationAttackEventIndex].signal);
        animationAttackEventIndex++;
      }
      if(visitTime+1e-12>=animationAttackUntil){animationAttackStart=-1;animationAttackEventIndex=0;}
    }
    function interactStep(dt) {
      const current=syncObjects();
      if(modePreset.objective==='logic'||!actor){playTime+=dt;return;}
      let atGate = false;
      for (const o of triggers) {
        if(!active(o.id))continue;
        let x = o.x, y = o.y, z = o.z;
        if (globalThis.VibeComponents.objectHasRole(o,'hazard') && modePreset.hazardMotion === 'pursue') {
          const hazard = poses.get(o.id);
          const dx = pos[0] - hazard.p[0], dz = pos[2] - hazard.p[2];
          const distance = Math.hypot(dx, dz);
          const step = Math.min(distance, dt * Math.min(modePreset.hazardMaxSpeed, Math.max(modePreset.hazardMinSpeed, scene.speed * modePreset.hazardSpeedScale)));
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
        const hazardSensor=globalThis.VibeComponents.profileForRole(o,'hazard')?.sensor;
        if (hazardSensor && globalThis.VibeComponents.objectHasRole(o,'hazard') &&
            distance < hazardSensor.objectRadius * objectScale + hazardSensor.actorRadius * actorScale &&
            altitude < hazardSensor.maxAltitudeObjectScale * objectScale + hazardSensor.maxAltitudeOffset &&
            altitude > hazardSensor.minAltitudeActorScale * actorScale) {
          if (modePreset.hazardContact === 'lost') { mode = 'lost'; message = '가시에 닿았습니다. R로 다시 시작하세요.'; return; }
          respawn(); atGate = false; message = '가시에 닿아 출발점으로 돌아왔습니다.'; break;
        }
        const collectibleSensor=globalThis.VibeComponents.profileForRole(o,'collectible')?.sensor;
        if (collectibleSensor && globalThis.VibeComponents.objectHasRole(o,'collectible') && !hidden.has(o.id) &&
            distance < collectibleSensor.objectRadius * objectScale + collectibleSensor.actorRadius * actorScale &&
            altitude < collectibleSensor.maxAltitudeObjectScale * objectScale + collectibleSensor.maxAltitudeOffset &&
            altitude > collectibleSensor.minAltitudeActorScale * actorScale) {
          hidden.add(o.id);
          if(lifecycle)collectedCount=Math.min(256,collectedCount+1);
          if (modePreset.gatePolicy === 'afterGoal') message = (lifecycle?collectedCount:hidden.size) >= scene.goal ? '관문이 열렸습니다.' : '수정을 모았습니다.';
        }
        if (globalThis.VibeComponents.objectHasRole(o,'exit')) {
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
      if (atGate && (modePreset.gatePolicy === 'always' || (modePreset.gatePolicy === 'afterGoal' && (lifecycle?collectedCount:hidden.size) >= scene.goal))) {
        mode = 'won'; message = '관문에 도착했습니다!';
      } else if (modePreset.gatePolicy === 'afterGoal') {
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
        const profile=globalThis.VibeComponents.actorProfile(o.type);
        if (pos[1] + 0.1 >= o.y + 1.08 * o.scale || pos[1] + 1.13 * actor.scale < o.y) continue;
        if (profile?.legacyFloorTop && pos[1] >= o.y + profile.legacyFloorTop * o.scale - 0.04) continue;
        const obstacle = profile?.legacyBlockRadius||0;
        if (Math.hypot(x - o.x, z - o.z) < obstacle * o.scale + radius) return false;
      }
      return true;
    }

    function legacyStep(dt) {
      visitTime+=dt;
      movement(dt);
      const [moveX,moveZ]=movementDisplacement;
      if (canMove(pos[0] + moveX, pos[2])) pos[0] += moveX;
      if (canMove(pos[0], pos[2] + moveZ)) pos[2] += moveZ;
      let floor = 0;
      for (const o of props) {
        const profile=globalThis.VibeComponents.actorProfile(o.type);
        const radius=profile?.legacyFloorRadius||0;
        if (!radius || Math.hypot(pos[0] - o.x, pos[2] - o.z) > radius * o.scale + 0.16 * actor.scale) continue;
        const top = o.y + profile.defaultCollider.size[1] * o.scale;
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
      driveNavigationTasks(dt);
      if(!actor){jumpPending=false;interactions=0;behavior?.prePhysicsTick();return mode==='play'&&!portal&&!behavior?.debuggerPaused();}
      const manual=jumpPending||['KeyD','ArrowRight','KeyA','ArrowLeft','KeyW','ArrowUp','KeyS','ArrowDown'].some(key=>keys.has(key));
      if(navigationTasks.has(actor.id)&&manual)finishNavigation(actor.id,'cancelled');
      if(navigationTasks.has(actor.id)){
        movementDisplacement=[0,0];animationMoving=true;
        jumpPending=false;behavior?.prePhysicsTick();return mode==='play'&&!portal&&!behavior?.debuggerPaused();
      }
      movement(dt);
      const [moveX,moveZ]=movementDisplacement;
      const support=grounded?world.supportVelocity(playerBody,true):null;
      const inverseStep=dt>0?1/dt:0;
      if(support&&support.y<-.01&&Number.isFinite(world.raw.gravity.y)){
        // Kinematic contacts cannot pull a controller after a support moves
        // downward. Match the contact-point vertical speed for this fixed
        // step, compensating the gravity integration that follows.
        playerBody.velocity.y=support.y-world.raw.gravity.y*dt;
      }
      if(grounded||moveX!==0||moveZ!==0){
        // Keep takeoff momentum while airborne and idle. Active input still
        // uses the motor for air control, but no-input ticks must not brake a
        // moving support's inherited velocity back to zero.
        world.drive(playerBody, moveX*inverseStep + (support?.x ?? 0), moveZ*inverseStep + (support?.z ?? 0), dt);
      }
      if (jumpPending && grounded) {
        const g = scene.physics?.gravity ?? 9.81;
        if(support&&(Math.abs(support.x)>1e-9||Math.abs(support.z)>1e-9)){
          // The bounded ground motor may only approach a moving support's
          // contact-point velocity by a fraction in one fixed tick. A jump
          // must leave with the full support motion plus the current input.
          playerBody.velocity.x=support.x+moveX*inverseStep;
          playerBody.velocity.z=support.z+moveZ*inverseStep;
        }
        playerBody.velocity.y = (actor.components?.controller?.jump ?? (g > 0 ? Math.sqrt(2 * g * 1.7) : 3)) + (support?.y ?? 0);
        grounded = false;
      }
      if(grounded&&(moveX!==0||moveZ!==0))world.tryStepUp(playerBody,[moveX,moveZ],[moveX,moveZ]);
      jumpPending = false;
      behavior?.prePhysicsTick();
      return mode==='play'&&!portal&&!behavior?.debuggerPaused();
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
      const movedHorizontally=movementDisplacement[0]!==0||movementDisplacement[1]!==0;
      const hasSupport=world.isSupported(playerBody,grounded);
      const steppedDown=grounded&&movedHorizontally&&!hasSupport&&world.tryStepDown(playerBody);
      grounded = steppedDown || hasSupport;
      pos[0] = center.x-playerOffset[0]; pos[1] = center.y-playerOffset[1]; pos[2] = center.z-playerOffset[2];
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
      for(const [id,offset] of navigationOffsets){
        if(id===actor?.id||!active(id))continue;
        const info=bodyInfo.get(id),pose=poses.get(id);if(!info||!pose||!world.isAttached(info.body))continue;
        pose.p=[info.body.position.x-offset[0],info.body.position.y-offset[1],info.body.position.z-offset[2]];
      }
      invalidateMatrices();
      interact(dt);
      dispatchAnimationEvents();
      behaviorTick(dt);
      syncAttached();
    }

    function advance(elapsed) {
      if (disposed || !started || paused || behavior?.debuggerPaused() || mode !== 'play' || portal || !Number.isFinite(elapsed) || elapsed <= 0) return;
      if (modePreset.countdown) {
        timer = Math.max(0, timer - elapsed);
        if (timer <= 0) {
          mode = modePreset.timeoutOutcome;
          message = modePreset.timeoutOutcome === 'won' ? '끝까지 살아남았습니다!' : '시간이 끝났습니다. R로 다시 시작하세요.';
          behavior?.cancelAll();return;
        }
      }
      const dt = Math.min(elapsed, 0.1);
      if (world) {try{world.advance(dt, beforePhysics, afterPhysics);}finally{physicsStepping=false;}}
      else {
        const steps = Math.ceil(dt / (1 / 90));
        for (let i = 0; i < steps && mode === 'play' && !portal && !behavior?.debuggerPaused(); i++) legacyStep(dt / steps);
      }
    }

    function snapshot(){return frameSnapshot(false);}
    function preview(){return frameSnapshot(true);}
    function componentRuntimeTrace(){
      const entries=[];
      let omitted=Math.max(0,authored.length-256);
      for(const o of authored.slice(0,256)){
        const isActive=active(o.id),renderPresent=o.type!=='entity'||!!o.components?.render;
        const info=bodyInfo.get(o.id);
        let body=null;
        if(info){
          const attached=!!world?.isAttached(info.body),velocity=info.body.velocity,angular=info.body.angularVelocity,
            collisionGroup=info.body.collisionFilterGroup,collisionMask=info.body.collisionFilterMask;
          const vector=(value,scale=1)=>{
            const result=[value.x*scale,value.y*scale,value.z*scale];
            return result.every(component=>Number.isFinite(component)&&Math.abs(component)<=1e6)?result:null;
          };
          body={kind:info.spec.kind,attached,collisionGroup,collisionMask,collisionEnabled:attached&&collisionGroup!==0&&collisionMask!==0,
            linearVelocity:vector(velocity),angularVelocityDegrees:vector(angular,180/Math.PI)};
        }
        const isCurrentController=!!actor&&actor.id===o.id;
        const controller=controlled(o)?{
          grounded:isCurrentController?grounded:null,
          facingDegrees:isCurrentController&&Number.isFinite(facing)?((facing*180/Math.PI%360)+360)%360:null,
        }:null;
        entries.push({id:o.id,active:isActive,renderPresent,visible:isActive&&renderPresent&&!hidden.has(o.id)&&behavior?.state.visible[o.id]!==false,body,controller,navigation:navigationStatuses.get(o.id)||'idle'});
      }
      const encoder=new TextEncoder(),entryBytes=entries.map(entry=>encoder.encode(JSON.stringify(entry)).length);
      let size=encoder.encode('{"version":1,"entries":[],"truncated":true,"omitted":1000000}').length+
        entryBytes.reduce((total,value)=>total+value,0)+Math.max(0,entries.length-1);
      while(entries.length&&size>32*1024){
        size-=entryBytes.pop();entries.pop();if(entries.length)size--;omitted++;
      }
      const trace={version:1,entries,truncated:false,omitted:0};
      trace.omitted=omitted;trace.truncated=omitted>0;
      return trace;
    }
    function frameSnapshot(pure) {
      if(disposed)throw new Error('종료한 실행 세계는 조회할 수 없습니다.');
      const values=pure?calculateMatrices():matrices();
      const logic=behavior?.snapshot(),hiddenIDs=new Set(hidden);
      for(const [id,visible] of Object.entries(logic?.visible||{}))if(!visible&&(!lifecycle||originalByID.has(id)))hiddenIDs.add(id);
      if(lifecycle)for(const o of authored)if(!active(o.id))hiddenIDs.add(o.id);
      const focus=actor?H.position(values.get(actor.id)):cameraFocus.slice();
      if(!pure&&actor)cameraFocus=focus;
      const camera=lifecycle?{controller:actor?registry.reference(actor.id):null,focus:focus.slice()}:null;
      const runtimeVisit=lifecycle?{registry:registry.snapshot(),placements:lifecycle.placements(authored),camera,collected:collectedCount}:null;
      const remaining=modePreset.countdown?Math.ceil(timer):null;
      const pendingAudioEvents=pure?[]:audioEvents.splice(0);
      const animation=actor?.components?.animation?{id:actor.id,state:animationAttackUntil>visitTime?'attack':animationMoving?'move':'idle',locomotionState:animationMoving?'move':'idle',attackSequence:animationAttackSequence,...(actor.components.animation.rootMotionNode?{rootMotionTime:speed>0?stepTime/(speed*3.8):0}:{})}:null;
      return {
        playTime:Math.round(visitTime*1e9)/1e9,
        status:{mode, collected:lifecycle?collectedCount:hidden.size, goal:scene.goal, remaining, message},
        poses:authored.map(o=>{
          const matrix=values.get(o.id), pose=poses.get(o.id);
          return {id:o.id,p:H.position(matrix),q:pose ? pose.q.slice() : H.orientation(matrix),matrix:matrix.slice()};
        }),
        hidden:Array.from(hiddenIDs),
        ...(animation?{animations:[animation]}:{}),
        ...(lifecycle?{registry:runtimeVisit.registry,camera}:{}),
        ...(pendingAudioEvents.length?{audioEvents:pendingAudioEvents}:{}),
        ...(logic?{logic}:{}),
        // Rule diagnostics are ephemeral UI data, never part of visit/checkpoint state.
        ...(!pure&&behavior?{ruleTrace:behavior.ruleTrace(),functionTrace:behavior.functionTrace(),debuggerTrace:behavior.debuggerTrace()}:{}),
        ...(!pure?{componentTrace:componentRuntimeTrace()}:{}),
        ...(portal ? {portal, visit:{hidden:Array.from(hidden), remaining:modePreset.countdown?timer:null,...(logic?{logic}:{}),...(lifecycle?{lifecycle:runtimeVisit}:{})}} : {})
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
    function uiActionFunctionSignatures(functions,allowCompositeParameters=false){
      return (Array.isArray(functions)?functions:[]).filter(fn=>
        ['void','boolean','number','string','actor'].includes(fn.returnType)&&fn.returnSchema===undefined&&Array.isArray(fn.parameters)&&fn.parameters.every(p=>
          ['boolean','number','string','actor'].includes(p.type)&&p.typeSchema===undefined||allowCompositeParameters&&['array','map','record'].includes(p.type)&&p.typeSchema?.root?.kind===p.type
        )
      ).map(fn=>{
        const actions=fn.returnType==='void'
          ?[{type:'message',text:'UI call signature'}]
          :[{type:'return',value:fn.returnType==='actor'?null:fn.returnType==='boolean'?false:fn.returnType==='number'?0:''}];
        return {
          id:fn.id,name:fn.name,
          parameters:fn.parameters.map(p=>({id:p.id,name:p.name,type:['array','map','record'].includes(p.type)?'string':p.type,...(Object.hasOwn(p,'requiresCollision')?{requiresCollision:p.requiresCollision}:{}),...(Object.hasOwn(p,'requires')?{requires:p.requires}:{})})),
          locals:[],returnType:fn.returnType,actions
        };
      });
    }
    function uiActionValidationCopy(actions){
      const normalized=JSON.parse(JSON.stringify(actions));
      const functions=new Map((Array.isArray(projectFunctions)?projectFunctions:[]).map(fn=>[fn.id,fn]));
      const variables=new Map((source.logic?.variables||[]).map(variable=>[variable.scope==='entity'?'entity:'+variable.owner+':'+variable.id:variable.scope+':'+variable.id,variable]));
      function visit(items){
        if(!Array.isArray(items))return;
        for(const action of items){
          if(action?.type==='call'&&action.scope==='project'){
            const fn=functions.get(action.function);
            for(const parameter of fn?.parameters||[]){
              if(!['array','map','record'].includes(parameter.type)||!parameter.typeSchema)continue;
              const argument=(Array.isArray(action.arguments)?action.arguments:[]).find(item=>item?.parameter===parameter.id);
              const value=argument?.value;
              if(value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='literal'&&Object.keys(value).length===2&&Object.hasOwn(value,'value')){
                const types=globalThis.VibeValueTypes;
                if(!types||typeof types.validate!=='function')throw new Error('UI 복합 literal descriptor validator가 없습니다: '+parameter.id);
                types.validate(value.value,parameter.typeSchema);
                argument.value='';
                continue;
              }
              if(value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='operation'){
                const types=globalThis.VibeValueTypes;
                if(!types||typeof types.compositeGetOnly!=='function'||!types.compositeGetOnly(value))throw new Error('UI 복합 함수 인자의 get 결과 descriptor는 읽기 전용 중첩 get만 허용합니다: '+parameter.id);
                const result=types&&typeof types.compositeExpressionSchema==='function'?types.compositeExpressionSchema(value,variables):null;
                if(!result||JSON.stringify(result)!==JSON.stringify(parameter.typeSchema))throw new Error('UI 복합 함수 인자의 get 결과 descriptor가 매개변수와 다릅니다: '+parameter.id);
                argument.value='';
                continue;
              }
              if(!value||typeof value!=='object'||Array.isArray(value)||value.kind!=='variable'||typeof value.variable!=='string'||Object.keys(value).length!==2)
                throw new Error('UI 복합 함수 인자는 descriptor가 맞는 literal·get 결과 또는 직접 game·level 변수 참조여야 합니다: '+parameter.id);
              const variable=variables.get(value.variable);
              if(!variable||!['game','level'].includes(variable.scope)||variable.type!==parameter.type||!variable.typeSchema||JSON.stringify(variable.typeSchema)!==JSON.stringify(parameter.typeSchema))
                throw new Error('UI 복합 함수 인자와 현재 레벨의 변수 descriptor가 다릅니다: '+parameter.id);
              argument.value='';
            }
          }
          visit(action?.then);visit(action?.else);visit(action?.actions);
        }
      }
      visit(normalized);
      return normalized;
    }
    function restoreUICompositeArguments(original,checked){
      const functions=new Map((Array.isArray(projectFunctions)?projectFunctions:[]).map(fn=>[fn.id,fn]));
      function visit(sourceActions,checkedActions){
        if(!Array.isArray(sourceActions)||!Array.isArray(checkedActions))return;
        for(let index=0;index<sourceActions.length;index++){
          const sourceAction=sourceActions[index],checkedAction=checkedActions[index];
          if(sourceAction?.type==='playAudio'){checkedActions[index]=JSON.parse(JSON.stringify(sourceAction));continue;}
          if(sourceAction?.type==='call'&&sourceAction.scope==='project'){
            const fn=functions.get(sourceAction.function);
            for(const parameter of fn?.parameters||[]){
              if(!['array','map','record'].includes(parameter.type)||!parameter.typeSchema)continue;
              const sourceArgument=(Array.isArray(sourceAction.arguments)?sourceAction.arguments:[]).find(item=>item?.parameter===parameter.id);
              const checkedArgument=(Array.isArray(checkedAction?.arguments)?checkedAction.arguments:[]).find(item=>item?.parameter===parameter.id);
              if(sourceArgument&&checkedArgument)checkedArgument.value=JSON.parse(JSON.stringify(sourceArgument.value));
            }
          }
          visit(sourceAction?.then,checkedAction?.then);visit(sourceAction?.else,checkedAction?.else);visit(sourceAction?.actions,checkedAction?.actions);
        }
      }
      visit(original,checked);return checked;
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
      const audioChecked=uiAudioValidationCopy(actions,source.assets);
      // Validate the UI entry independently of the world's legacy dialect.
      // Its shared declarations remain unchanged; this never promotes world
      // rules (v1/v2 retain their literal and terminal-action semantics).
      // UI click programs use the v7 action contract. Do not pass v8 composite
      // declarations into that older validator; buttons cannot author or mutate
      // those values, while screen bindings still project them from the world.
      const uiVariables=(source.logic?.variables||[]).filter(value=>!['array','map','record'].includes(value.type)&&value.typeSchema===undefined);
      // Level functions are validated by the world's own action version. The
      // UI v7 pass needs only callable scalar signatures; revalidating v8
      // function bodies against this synthetic v7 logic can hide their typed
      // variables and reject an otherwise valid world.
      const uiProjectFunctions=uiActionFunctionSignatures(projectFunctions,true);
      const logic={version:7,variables:uiVariables,signals:source.logic?.signals||[],functions:uiActionFunctionSignatures(source.logic?.functions),rules:[{id:'ui',name:'UI',event:{type:'start'},conditions:[],actions:uiActionValidationCopy(audioChecked),once:false}]};
      const schema=globalThis.VibeComponents;
      const checked=lifecycle
        ?schema.runtimeLogic(logic,source.objects,uiProjectFunctions,context.prototypes,lifecycle.programs===undefined?null:{programs:new Map(lifecycle.programs.map(p=>[p.id,p]))}).logic
        :schema.logic(logic,source.objects,uiProjectFunctions,{projectVersion:17,componentTypes:[]});
      return restoreUIAudioActions(actions,restoreUICompositeArguments(audioChecked,checked.rules[0].actions));
    }
    function guard(fn){return function(...args){if(privateReady)cpFail('비공개 후보는 소비한 뒤 실행하세요.');if(capturing)cpFail('캡처 도중 세계를 변경할 수 없습니다.');operationDepth++;try{return fn(...args);}finally{operationDepth--;}};}
    function checkCheckpointInput(value){
      if(disposed)cpFail('폐기한 입력 후보입니다.');cpFields(value,['keys','jump','interact','paused','blocked']);
      const expected=[...new Set(cpKeys(value.keys,false))];cpCount(value.jump);cpCount(value.interact);cpBool(value.paused);cpBool(value.blocked);
      if(!cpSame([...keys],expected)||lastJump!==value.jump||lastInteract!==value.interact||paused!==value.paused||(value.blocked&&(jumpPending||interactions!==0)))cpFail('UI와 세계가 수락한 입력이 다릅니다.');
      return true;
    }
    function captureCheckpoint(options){
      if(!lifecycle||!behavior||!world||disposed||privateReady||!ready||mutating||physicsStepping||operationDepth||capturing||portal!==null)cpFail('확정된 비공개 전환 없는 실행 세계가 필요합니다.');
      cpFields(options,['contentHash','catalogHash'],['budget']);cpHash(options.contentHash);cpHash(options.catalogHash);const codec=globalThis.VibeCheckpointCodec;if(!codec)cpFail('자료 codec이 필요합니다.');
      const history=generationOrigins();if(!history.complete||history.initialNextGeneration!==1||history.omittedFromGeneration!==null)cpFail('완전한 최초 생성 이력이 필요합니다.');
      const registration=registry.snapshot(),witnesses=new Map(history.generations.map(v=>[v.generation,v]));
      capturing=true;
      try{return codec.transaction(options.budget,()=>{
      const value={version:1,sourceSession:registration.session,levelId:registration.levelId,started,mode,timer,playTime,visitTime,message,gateHint,hidden:[...hidden],collectedCount,blockedGates:[...blockedGates],portal:null,respawns:[...respawnTransforms].map(([id,value])=>({id,position:value.position.slice(),rotation:value.rotation.slice()})),
          placements:lifecycle.placements(authored),rawPortals:authored.filter(o=>{const r=registry.resolve(registry.reference(o.id));return globalThis.VibeComponents.objectHasRole(o,'exit')&&r.generation>0&&witnesses.get(r.generation)?.kind==='raw';}).map(o=>({actorId:o.id,portal:Object.hasOwn(o,'portal')?cpCopy(o.portal):null})),
          sceneCache:scene.objects.map(o=>({id:o.id,position:[o.x,o.y,o.z],scale:o.scale})),bases:[...bases].map(([id,matrix])=>({id,matrix:matrix.slice()})),poses:[...poses].map(([id,pose])=>({id,p:pose.p.slice(),q:pose.q.slice()})),
          controller:actor?registry.reference(actor.id):null,initialFacing,facing,stepTime,position:pos.slice(),playerOffset:playerOffset.slice(),height,speed,grounded,airSpeed,cameraFocus:cameraFocus.slice(),input:{keys:[...keys],lastJump,lastInteract,jumpPending,interactions,paused},
          bodyInfo:[...bodyInfo].map(([actorId,info])=>({actorId,base:info.base.slice(),localOffset:info.localOffset.slice(),half:[info.half.x,info.half.y,info.half.z]})),
          navigation:[...navigationTasks].sort(([a],[b])=>a.localeCompare(b)).map(([actorId,task])=>({actorId,destination:task.destination.slice(),speed:task.speed})),navigationBodies:[...navigationOffsets.keys()].sort(),
          rigid:rigid.map(info=>({actorId:info.id,center:[info.center.x,info.center.y,info.center.z],offset:info.offset.toArray()})),attached:attached.map(info=>info.id),extent:{rx:extent.rx,rz:extent.rz},extentBasis:cpCopy(extentBasis)};
        validateStoredScalars(value);
        return {identityLevel:{levelId:registration.levelId,catalogHash:options.catalogHash,registry:registration,history:cpCopy(history)},
          simulation:codec.encode(value,{budget:options.budget,maxBytes:2*1024*1024}),
          physics:world.captureCheckpoint({bodies:[...bodyInfo].map(([id,info])=>({body:info.body,ref:registry.reference(id)})),budget:options.budget}),
          behavior:behavior.captureCheckpoint({contentHash:options.contentHash,catalogHash:options.catalogHash,budget:options.budget})};
      });}finally{capturing=false;}
    }
    function validateStoredScalars(value){
      cpFields(value,checkpointFields,['respawns','navigation','navigationBodies']);if(value.version!==1)cpFail('세계 형식을 확인하세요.');cpID(value.sourceSession);cpID(value.levelId);
      cpBool(value.started);cpBool(value.gateHint);cpBool(value.grounded);if(!['play','won','lost'].includes(value.mode)||value.portal!==null)cpFail('확정된 게임 모드를 확인하세요.');
      for(const key of ['timer','playTime','visitTime','stepTime','height','speed'])cpNumber(value[key],0);for(const key of ['initialFacing','facing','airSpeed'])cpNumber(value[key]);
      if(typeof value.message!=='string'||Array.from(value.message).length>240)cpFail('게임 메시지 한도를 확인하세요.');cpCount(value.collectedCount,256);
      for(const entry of cpList(value.navigation||[],256)){cpFields(entry,['actorId','destination','speed']);cpID(entry.actorId);cpVector(entry.destination,3,-64,64);cpNumber(entry.speed,.1,20);}
      const navigationBodies=cpList(value.navigationBodies||[],256).map(cpID);if(new Set(navigationBodies).size!==navigationBodies.length)cpFail('경로 이동 본체 목록에 중복 액터가 있습니다.');
      cpFields(value.input,['keys','lastJump','lastInteract','jumpPending','interactions','paused']);cpKeys(value.input.keys);cpCount(value.input.lastJump);cpCount(value.input.lastInteract);cpCount(value.input.interactions);cpBool(value.input.jumpPending);cpBool(value.input.paused);
      for(const key of ['position','playerOffset','cameraFocus'])cpVector(value[key]);cpFields(value.extent,['rx','rz']);cpNumber(value.extent.rx,11);cpNumber(value.extent.rz,8.5);
      if(Object.hasOwn(value,'respawns'))for(const entry of cpList(value.respawns)){cpFields(entry,['id','position','rotation']);cpID(entry.id);cpVector(entry.position,3,-64,64);cpVector(entry.rotation,3,-360,360);}
    }
    function hydrateCheckpoint(value,options){
      validateStoredScalars(value);const identity=options.identity,current=registry.snapshot();
      if(value.sourceSession!==identity.sourceSession||value.levelId!==current.levelId||current.session!==context.config.session||identity.projection.sourceSession!==current.session||identity.projection.contentHash!==options.contentHash)cpFail('원본/대상 실행의 연결이 다릅니다.');
      const sourceLevel=identity.projection.levels.find(v=>v.levelId===current.levelId);if(!sourceLevel||sourceLevel.catalogHash!==options.catalogHash||!cpSame(sourceLevel.registry,current))cpFail('등록부와 identity 원본이 다릅니다.');
      const actorIDs=current.actors.map(v=>v.id),records=new Map(current.actors.map(v=>[v.id,v]));
      if(Object.hasOwn(value,'respawns')){
        const savedRespawns=entries(value.respawns,['id','position','rotation']);respawnTransforms=new Map([...savedRespawns].map(([id,entry])=>{
          const object=originalByID.get(id),position=cpVector(entry.position,3,-64,64),rotation=cpVector(entry.rotation,3,-360,360);
          if(!object.parentId&&(position[1]<0||position[1]>12))cpFail('리스폰 기준 위치 범위를 확인하세요.');
          return [id,{position,rotation}];
        }));
      }else if(respawnTransforms.size!==actorIDs.length||actorIDs.some(id=>!respawnTransforms.has(id)))cpFail('리스폰 기준 목록이 다릅니다.');
      function entries(values,fields,key='id',ordered=false,expected=actorIDs){
        const map=new Map();for(const entry of cpList(values)){cpFields(entry,fields);const id=cpID(entry[key]);if(!records.has(id)||map.has(id))cpFail('목록 액터가 없거나 중복됩니다.');map.set(id,entry);}
        if(expected&&(map.size!==expected.length||expected.some((id,i)=>!map.has(id)||ordered&&values[i][key]!==id)))cpFail('목록과 실제 액터 구성이 다릅니다.');return map;
      }
      const cached=entries(value.sceneCache,['id','position','scale'],'id',true);for(const entry of cached.values()){cpVector(entry.position);cpNumber(entry.scale,Number.MIN_VALUE);}
      const savedBases=entries(value.bases,['id','matrix']);bases=new Map([...savedBases].map(([id,entry])=>[id,cpMatrix(entry.matrix)]));
      const descriptors=new Map();for(const record of current.actors){const descriptor=bodyDescriptor(originalByID.get(record.id),record);if(descriptor)descriptors.set(record.id,descriptor);}
      const poseIDs=actorIDs.filter(id=>{const d=descriptors.get(id),o=originalByID.get(id);return d&&(d.isController||d.spec.kind==='dynamic')||modePreset.hazardMotion==='pursue'&&globalThis.VibeComponents.objectHasRole(o,'hazard');});
      const savedPoses=entries(value.poses,['id','p','q'],'id',false,poseIDs);poses.clear();for(const [id,entry]of savedPoses)poses.set(id,{id,p:cpVector(entry.p),q:cpQuaternion(entry.q)});
      scene.objects=authored.map(o=>{const entry=cached.get(o.id);return {...o,x:entry.position[0],y:entry.position[1],z:entry.position[2],scale:entry.scale};});
      props=scene.objects.filter(o=>!controlled(o)&&(defaultProps.has(o.type)||o.components?.collider));triggers=scene.objects.filter(o=>['collectible','hazard','exit'].some(role=>globalThis.VibeComponents.objectHasRole(o,role)));actor=scene.objects.find(o=>controlled(o)&&active(o.id));
      const remapped=value.controller===null?null:identity.remapReference(value.controller);if((actor?.id||null)!==(remapped?.actorId||null)||remapped&&!registry.isActive(remapped))cpFail('현재 controller가 다릅니다.');
      function setIDs(values,set,role){set.clear();for(const id of cpList(values)){cpID(id);if(!globalThis.VibeComponents.objectHasRole(originalByID.get(id),role)||set.has(id))cpFail('숨김/관문 목록이 다릅니다.');set.add(id);}}
      setIDs(value.hidden,hidden,'collectible');setIDs(value.blockedGates,blockedGates,'exit');if(hidden.size>value.collectedCount)cpFail('누적 수집 점수보다 숨김 수정이 많습니다.');
      started=value.started;mode=value.mode;timer=value.timer;playTime=value.playTime;visitTime=value.visitTime;message=value.message;gateHint=value.gateHint;collectedCount=value.collectedCount;portal=null;
      initialFacing=value.initialFacing;facing=value.facing;stepTime=value.stepTime;playerOffset=cpVector(value.playerOffset);height=value.height;speed=value.speed;grounded=value.grounded;airSpeed=value.airSpeed;cameraFocus=cpVector(value.cameraFocus);
      keys=new Set(value.input.keys);lastJump=value.input.lastJump;lastInteract=value.input.lastInteract;jumpPending=value.input.jumpPending;interactions=value.input.interactions;paused=value.input.paused;
      extentBasis=prepareExtentBasis(value.extentBasis,identity);const derived=globalThis.VibeEngine.bounds({objects:extentBasis.map(entry=>({id:entry.ref.actorId,...(entry.parentRef?{parentId:entry.parentRef.actorId}:{}),x:entry.position[0],y:entry.position[1],z:entry.position[2],rotation:entry.rotation,scale:entry.scale,scale3:entry.scale3}))});
      if(!cpSame(derived,extent))cpFail('방문 생성 당시 지형 경계가 다릅니다.');
      const bodyValues=entries(value.bodyInfo,['actorId','base','localOffset','half'],'actorId',false,[...descriptors.keys()]),bindings=[];
      const navigationBodyIDs=new Set([...(value.navigationBodies||[]),...(value.navigation||[]).map(entry=>entry.actorId)]);
      const navigationDriveIDs=new Set((value.navigation||[]).map(entry=>entry.actorId));
      bodyInfo=new Map();for(const [id,entry]of bodyValues){const d=descriptors.get(id),base=cpMatrix(entry.base);if(!cpSame(cpVector(entry.localOffset),d.localOffset)||!cpSame(cpVector(entry.half),d.half))cpFail('충돌체 원본 크기/offset이 다릅니다.');if(navigationBodyIDs.has(id)&&!d.isController&&d.spec.kind!=='dynamic')cpFail('경로 이동 본체는 controller 또는 동적 강체여야 합니다.');const half={x:d.half[0],y:d.half[1],z:d.half[2]};bodyInfo.set(id,{id,body:null,base,localOffset:d.localOffset.slice(),spec:d.spec,half});bindings.push({ref:registry.reference(id),spec:d.spec,half,shapeMatrix:base,fixedRotation:d.isController||navigationBodyIDs.has(id),navigationDrive:navigationDriveIDs.has(id)&&!d.isController,attachedExpected:active(id)});}
      const physical=globalThis.VibePhysics.prepareCheckpoint({checkpoint:options.physics,gravity:scene.physics?.gravity??9.81,extent,bindings,actors:registry,identity,budget:options.budget});world=physical.world;
      for(const [id,info]of bodyInfo){info.body=physical.bodyByActorID.get(id);if(!info.body)cpFail('준비한 충돌체가 없습니다.');}
      const rigidIDs=[...descriptors].filter(([,d])=>!d.isController&&d.spec.kind==='dynamic').map(([id])=>id),rigidValues=entries(value.rigid,['actorId','center','offset'],'actorId',false,rigidIDs);
      rigid=[...rigidValues].map(([id,entry])=>{const c=cpVector(entry.center),v=new world.C.Vec3();v.set(...cpVector(entry.offset));return {id,pose:poses.get(id),body:bodyInfo.get(id).body,center:{x:c[0],y:c[1],z:c[2]},offset:v,rotated:new world.C.Vec3()};});
      const attachedIDs=[...descriptors].filter(([,d])=>!d.isController&&d.spec.kind!=='dynamic').map(([id])=>id),seen=new Set();attached=cpList(value.attached).map(id=>{cpID(id);if(!attachedIDs.includes(id)||seen.has(id))cpFail('부착 충돌체 목록이 다릅니다.');seen.add(id);return bodyInfo.get(id);});if(seen.size!==attachedIDs.length)cpFail('부착 충돌체가 누락되었습니다.');
      if(actor){player=poses.get(actor.id);pos=player.p;playerBody=bodyInfo.get(actor.id).body;if(!cpSame(pos,value.position)||!cpSame(playerOffset,H.vector(bodyInfo.get(actor.id).base,bodyInfo.get(actor.id).localOffset))||!Object.is(height,.6*actor.scale)||!Object.is(speed,actor.components?.controller?.speed??scene.speed))cpFail('controller 원본/위치 alias가 다릅니다.');}
      else{player=null;playerBody=null;pos=cpVector(value.position);if(jumpPending||interactions!==0)cpFail('controller 없는 입력 상태입니다.');}
      invalidateMatrices();
      world.replaceHinges(hingeEntries(authored,bodyInfo,bases));
      navigationTasks=new Map();navigationStatuses=new Map();navigationOffsets=new Map();navigationGoals=new Map();
      for(const id of navigationBodyIDs){const info=bodyInfo.get(id),object=originalByID.get(id);if(!info||!object||!controlled(object)&&info.spec.kind!=='dynamic')cpFail('복원할 경로 이동 본체가 없습니다.');const root=H.position(matrices().get(id));navigationOffsets.set(id,[info.body.position.x-root[0],info.body.position.y-root[1],info.body.position.z-root[2]]);}
      for(const saved of value.navigation||[]){
        const info=bodyInfo.get(saved.actorId),object=originalByID.get(saved.actorId);
        if(!info||!object||!controlled(object)&&info.spec.kind!=='dynamic'||!active(saved.actorId)||!world.isAttached(info.body))cpFail('저장된 경로 이동 본체가 없습니다.');
        const root=H.position(matrices().get(saved.actorId)),body=info.body,offset=[body.position.x-root[0],body.position.y-root[1],body.position.z-root[2]];
        const destination=saved.destination.map((value,index)=>value+offset[index]),path=world.findNavigationPath(body,destination,{halfHeight:info.half.y});
        if(!path)cpFail('저장된 경로 이동 목적지에 경로가 없습니다.');
        navigationTasks.set(saved.actorId,{path,index:1,destination:saved.destination.slice(),speed:saved.speed,offset,last:[body.position.x,body.position.y,body.position.z],stalled:0,repathElapsed:0});navigationOffsets.set(saved.actorId,offset.slice());navigationStatuses.set(saved.actorId,'moving');navigationGoals.set(saved.actorId,saved.destination.slice());
      }
      behavior=globalThis.VibeBehavior.prepareCheckpoint({scene:source,perform:action=>perform(action),projectFunctions,readProperty,transforms:{read:readTransform,validate:validateTransform},lifecycle:adapter,programs:lifecycle.programs,uiActions:options.uiActions,checkpoint:options.behavior,identity,declarations:options.declarations,contentHash:options.contentHash,catalogHash:options.catalogHash,budget:options.budget,queryPhysics,queryShapeOverlap});
      if(!options.history||options.history.session!==identity.sourceSession||options.history.levelId!==current.levelId||options.history.nextGeneration!==current.nextGeneration)cpFail('활성 방문의 생성 이력이 다릅니다.');
      const history=cpCopy(options.history);history.session=current.session;
      globalThis.VibeSimulationLifecycle.finishCheckpoint(lifecycle,{history,instances:behavior.snapshot().instances||[]});generationHistory=lifecycle.generationHistory;
      const finished=new Map(lifecycle.objects.map(o=>[o.id,o]));for(const list of [authored,scene.objects])for(const object of list){const next=finished.get(object.id);if(Object.hasOwn(next,'portal'))object.portal=cpCopy(next.portal);else delete object.portal;}
      for(const [id,values]of Object.entries(behavior.state.transforms)){const object=originalByID.get(id);if(!object||values.position&&!cpSame(values.position,[object.x,object.y,object.z])||values.rotation&&!cpSame(values.rotation,object.rotation||[0,0,0]))cpFail('행동과 실제 배치 변환이 다릅니다.');}
      for(const id of Object.keys(behavior.state.collision))if(!bodyInfo.has(id))cpFail('행동 충돌 대상에 물리 본체가 없습니다.');
      for(const [id,info]of bodyInfo){const enabled=behavior.state.collision[id],expectedMask=enabled===false?0:info.spec.collisionMask??-1;
        if(info.body.collisionFilterGroup!==(info.spec.collisionGroup??1)||info.body.collisionFilterMask!==expectedMask)cpFail('행동과 실제 충돌 그룹·마스크가 다릅니다.');}
      lifecycle.checkDraw(registry,hidden,behavior.state.visible);checkPlannedFrame(behavior.snapshot(),current,authored,calculateMatrices(),poses,actor?registry.resolve(registry.reference(actor.id)):null);
    }
    function prepareExtentBasis(input,identity){
      const list=cpList(input),seen=new Map(),seeds=new Map(lifecycle.config.actors.map(v=>[v.id,v]));
      for(const entry of list){
        cpFields(entry,['ref','parentRef','position','rotation','scale','scale3']);const ref=entry.ref;
        if(!ref||ref.session!==identity.sourceSession||ref.levelId!==lifecycle.config.levelId||seen.has(ref.actorId)||!['live','dead'].includes(identity.classifyReference(ref)))cpFail('초기 경계 액터 출처가 다릅니다.');
        cpCount(ref.generation,Number.MAX_SAFE_INTEGER-1);
        const position=cpVector(entry.position,3,-64,64),rotation=cpVector(entry.rotation,3,-360,360),scale=cpNumber(entry.scale,.2,4),scale3=cpVector(entry.scale3,3,.05,20);
        if(entry.parentRef===null&&(position[1]<0||position[1]>12))cpFail('초기 루트의 높이 범위를 확인하세요.');
        let parent=null;if(entry.parentRef!==null){parent=entry.parentRef;cpCount(parent.generation,Number.MAX_SAFE_INTEGER-1);if(parent.session!==ref.session||parent.levelId!==ref.levelId||!['live','dead'].includes(identity.classifyReference(parent)))cpFail('초기 경계 부모 출처가 다릅니다.');}
        if(ref.generation===0){if((seeds.get(ref.actorId)?.parentId||null)!==(parent?.actorId||null)||parent&&parent.generation!==0)cpFail('제작 액터의 초기 부모가 다릅니다.');}
        else{const witness=identity.lookupGeneration(ref.levelId,ref.generation),ordinal=Number.parseInt(ref.actorId.slice(ref.actorId.lastIndexOf('_')+1),36),node=witness?.nodes[ordinal];if(!node)cpFail('초기 생성 노드가 없습니다.');if(ordinal){if(!parent||parent.generation!==ref.generation||parent.actorId!=='rt_'+ref.generation.toString(36)+'_'+node.parentIndex.toString(36))cpFail('생성 자식의 초기 부모가 다릅니다.');}else if(parent&&parent.generation>=ref.generation)cpFail('생성 루트의 초기 부모 세대가 다릅니다.');}
        seen.set(ref.actorId,{ref:identity.remapReference(ref),parentRef:parent?identity.remapReference(parent):null,position,rotation,scale,scale3});
      }
      const visiting=new Set(),depths=new Map();function depth(entry){const id=entry.ref.actorId;if(depths.has(id))return depths.get(id);if(visiting.has(id))cpFail('초기 부모가 순환합니다.');visiting.add(id);let result=1;if(entry.parentRef){const parent=seen.get(entry.parentRef.actorId);if(!parent||!cpSame(parent.ref,entry.parentRef))cpFail('초기 경계 부모가 없습니다.');result+=depth(parent);}visiting.delete(id);if(result>32)cpFail('초기 경계 깊이를 초과했습니다.');depths.set(id,result);return result;}for(const entry of seen.values())depth(entry);return [...seen.values()];
    }

    if(restored){try{hydrateCheckpoint(restored.data,restored.options);behavior.configureDebugger(restored.options.debugger);}catch(error){dispose();throw error;}}
    ready=true;
    try{
    if(preparedBehavior){
      behavior=preparedBehavior;
      behavior.configureDebugger(execution.debugger);
      if(lifecycle){
        const removed=lifecycle.config.actors.filter(seed=>!registry.reference(seed.id)).map(seed=>({session:lifecycle.config.session,levelId:lifecycle.config.levelId,actorId:seed.id,generation:0}));
        const deactivated=registry.snapshot().actors.filter(record=>!active(record.id)).map(record=>registry.reference(record.id));
        behavior.reconcileActors?.({removed,deactivated,added:[],activated:[]});
      }
      if(lifecycle?.programs!==undefined)checkPlannedFrame(behavior.snapshot(),registry.snapshot(),authored,matrices(),poses,actor?registry.resolve(registry.reference(actor.id)):null);
      behavior.restore();
    }
    if(!restored&&!execution.deferStart)start();
    }catch(error){dispose();throw error;}
    const api={input:guard(input),advance:guard(advance),snapshot:guard(snapshot),pendingPortal:()=>portal===null?null:cpCopy(portal),preview,start:guard(start),isStarted:()=>started,dispatch:guard(dispatch),validateActions,bindUIActions:guard(bindUIActions),executionOrigins,dispose:guard(dispose),captureCheckpoint,checkCheckpointInput,checkpointInputBaseline:()=>({jump:lastJump,interact:lastInteract}),captureProgressVisit:guard(function(){
      if(portal!==null)throw new Error('레벨 이동 중에는 현재 진행을 저장할 수 없습니다.');
      const frame=preview();
      return {hidden:[...hidden],...(modePreset.countdown?{remaining:timer}:{}),...(frame.logic?{logic:frame.logic}:{}),...(lifecycle?{
        lifecycle:{registry:frame.registry,placements:lifecycle.placements(authored),camera:frame.camera,collected:collectedCount}
      }:{})};
    }),...(lifecycle?{
      spawn:guard(spawn),destroy:guard(destroy),setActive:guard(setActive),generationOrigins,reference:adapter.reference,exists:adapter.exists,isActive:adapter.isActive,resolve:adapter.resolve,
      readProperty:guard(function(property,ref){const record=adapter.resolve(ref);if(!record)throw new Error('속성 대상을 찾을 수 없습니다.');return readProperty(property,record.id);}),
      visitSnapshot:guard(function(){const frame=snapshot();return {hidden:[...hidden],remaining:modePreset.countdown?timer:null,...(frame.logic?{logic:frame.logic}:{}),lifecycle:{registry:frame.registry,placements:lifecycle.placements(authored),camera:frame.camera,collected:collectedCount}};})
    }:{})};
    checkpointWorlds.set(api,{live:()=>!disposed,private:()=>privateReady,activate:()=>{if(disposed||!privateReady)cpFail('활성화할 비공개 세계가 없습니다.');privateReady=false;},dispose});
    return api;
  }

  globalThis.VibeSimulation = {create,generationOriginLimits,prepareCheckpoint,checkpointWorld,activateCheckpoint,disposeCheckpoint,isCheckpointWorld,validateCheckpointActions};
})();
