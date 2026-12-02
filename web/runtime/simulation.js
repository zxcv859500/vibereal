/* Authoritative gameplay. Only plain scene data, input, and snapshots cross the process boundary. */
(() => {
  'use strict';

  const yaw = 0.34;
  const defaultProps = new Map(Object.entries({
    tree: [0.22, 1.45], rock: [0.6, 0.92], lamp: [0.16, 1.72], platform: [1, 0.99]
  }));
  const defaultBody = {kind:'static', shape:'box', mass:1, friction:0.5, bounce:1};

  function quaternion(yaw, roll = 0) {
    const sy = Math.sin(yaw / 2), cy = Math.cos(yaw / 2);
    const sz = Math.sin(roll / 2), cz = Math.cos(roll / 2);
    return [sy * sz, sy * cz, cy * sz, cy * cz];
  }

  function create(source, colliders = [], projectFunctions = []) {
    const H=globalThis.VibeTransforms;
    const preparedBehavior=source.logic?globalThis.VibeBehavior.create(source,action=>perform(action),projectFunctions,readProperty,{read:readTransform,validate:validateTransform}):null;
    const authored=source.objects.map(o=>({...o,rotation:o.rotation?.slice(),scale3:o.scale3?.slice()}));
    for(const o of authored){const restored=preparedBehavior?.state.transforms[o.id];if(restored?.position)[o.x,o.y,o.z]=restored.position;if(restored?.rotation)o.rotation=restored.rotation.slice();}
    const bases=H.world(authored);
    const scene={...source,objects:authored.map(o=>{
      const m=bases.get(o.id), p=H.position(m);
      return {...o,x:p[0],y:p[1],z:p[2],scale:Math.max(...H.lengths(m))};
    })};
    const originalByID=new Map(authored.map(o=>[o.id,o]));
    const modern=source.version>=4;
    const extent = globalThis.VibeEngine.bounds(source);
    const actor = scene.objects.find(o => o.type === 'player'||o.components?.controller);
    const props = scene.objects.filter(o => o.id!==actor?.id&&(defaultProps.has(o.type)||o.components?.collider));
    if (!actor) throw new Error('플레이어가 필요합니다.');
    const rule = scene.rules?.mode || 'collect';
    const triggers = scene.objects.filter(o => ['crystal','hazard','gate'].includes(o.type));
    const collected = new Set(scene.visit?.hidden || []);
    const hidden = new Set(triggers.filter(o => o.type === 'crystal' && collected.has(o.id)).map(o => o.id));
    const poses = new Map();
    const arrival = triggers.find(o => o.type === 'gate' && o.id === scene.arrivalGateId) || actor;
    const blockedGates = new Set();
    let portal = null;
    function insideGate(gate, x, y, z, transform=bases.get(gate.id)) {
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
    let initialFacing=modern ? Math.atan2(bases.get(actor.id)[8],bases.get(actor.id)[10]) : 0;
    let facing = modern ? initialFacing : 0.65, stepTime = 0;
    const player = addPose(actor, facing), pos = player.p;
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
    const height = 0.6 * actor.scale, rigid = [],bodyInfo=new Map();
    let playerOffset=[0,height,0],behavior;
    const speed=actor.components?.controller?.speed ?? scene.speed;
    const attached=[];
    if (modern || scene.physics || props.some(o => o.body)) {
      world = new globalThis.VibePhysics.World({gravity:scene.physics?.gravity ?? 9.81, extent});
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

    let matrixCache;
    function invalidateMatrices(){matrixCache=undefined;}
    function matrices() {
      if(matrixCache)return matrixCache;
      const overrides=new Map();
      for(const [id,pose] of poses) {
        let q=pose.q;
        if(modern && id===actor.id) {
          const delta=facing-initialFacing;
          q=quaternion(delta,Math.sin(stepTime)*.045);
        }
        overrides.set(id,H.delta(bases.get(id),q,pose.p));
      }
      const locals=new Map();
      // Local animation is inherited by descendants, including nonuniform parent scale.
      if(playTime>0) for(const o of authored) if(o.type==='crystal' && !hidden.has(o.id)) {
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
      else if(property==='visible')result=(o.type!=='entity'||!!o.components?.render)&&!hidden.has(id)&&behavior?.state.visible[id]!==false;
      else if(parts[0]==='has')result=parts[1]==='body'?!!body:!!o.components?.[parts[1]];
      else if(property==='collision.enabled')result=body.collisionFilterMask!==0;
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
      if(action.type==='visible')return;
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
          if(o.id===actor.id){[pos[0],pos[1],pos[2]]=pose.p;pose.p=pos;initialFacing=facing=Math.atan2(matrix[8],matrix[10]);}
          const info=bodyInfo.get(o.id);
          if(info){
            let offset=o.id===actor.id?playerOffset:H.vector(matrix,info.localOffset);
            if(info.localOffset){offset=H.vector(matrix,info.localOffset);world.reshapeAffine(info.body,info.spec,info.half,matrix);}
            if(o.id===actor.id)playerOffset=offset;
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
      const controllerCenter=playerBody?playerBody.position.toArray():[pos[0],pos[1]+height,pos[2]];
      for(const o of authored){const trigger=o.components?.trigger;if(!trigger)continue;
        const local=H.point(H.inverse(values.get(o.id)),controllerCenter).map((v,i)=>v-trigger.offset[i]);
        if(trigger.shape==='sphere'?Math.hypot(...local)<=Math.max(...trigger.size)/2:local.every((v,i)=>Math.abs(v)<=trigger.size[i]/2))inside.add(o.id);
      }
      return inside;
    }
    function behaviorTick(dt) {
      if(!behavior)return;
      if(mode!=='play'||portal){behavior.cancelAll();return;}
      behavior.tick(dt,()=>{
        const inside=sensedTriggers(),contacts=new Set();
        if(world)for(const contact of world.raw.contacts){
          const other=contact.bi===playerBody?contact.bj:contact.bj===playerBody?contact.bi:null;
          if(other?.collisionFilterMask&&playerBody.collisionFilterMask){contacts.add(actor.id);for(const [id,info] of bodyInfo)if(info.body===other)contacts.add(id);}
        }
        const count=interactions;interactions=0;
        return {triggers:inside,contacts,interactions:count};
      });
    }

    function input(state) {
      const nextKeys=new Set(state.paused?[]:state.keys);
      if(Number.isSafeInteger(state.interact)&&state.interact>=0){if(state.interact>lastInteract){if(!state.paused)interactions+=state.interact-lastInteract;lastInteract=state.interact;}}
      else if(!state.paused&&nextKeys.has('KeyE')&&!keys.has('KeyE'))interactions++;
      paused = !!state.paused;
      keys = nextKeys;
      if (state.jump > lastJump) {
        lastJump = state.jump;
        if (!paused && mode === 'play' && grounded) {
          if (world) jumpPending = true;
          else { airSpeed = 7.35; grounded = false; }
        }
      }
      if (paused) {jumpPending = false;interactions=0;}
    }

    function movement(dt) {
      invalidateMatrices();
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
      invalidateMatrices();
      const spawn=H.position(bases.get(actor.id));
      [pos[0], pos[1], pos[2]] = spawn;
      airSpeed = 0; grounded = spawn[1] === 0; stepTime = 0; gateHint = false; jumpPending = false;
      if (world) world.reset(playerBody, {x:spawn[0]+playerOffset[0], y:spawn[1]+playerOffset[1], z:spawn[2]+playerOffset[2]});
    }

    function interact(dt){try{return interactStep(dt);}finally{invalidateMatrices();}}
    function interactStep(dt) {
      const current=syncObjects();
      if(rule==='custom'){playTime+=dt;return;}
      let atGate = false;
      for (const o of triggers) {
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
          if (rule === 'collect') message = hidden.size >= scene.goal ? '관문이 열렸습니다.' : '수정을 모았습니다.';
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
      if (atGate && (rule === 'race' || (rule === 'collect' && hidden.size >= scene.goal))) {
        mode = 'won'; message = '관문에 도착했습니다!';
      } else if (rule === 'collect') {
        if (atGate && !gateHint) message = '수정 ' + (scene.goal - hidden.size) + '개를 더 모으세요.';
        gateHint = atGate;
      }
      playTime += dt;
    }

    function canMove(x, z) {
      if (Math.hypot(x / extent.rx, z / extent.rz) > 0.926) return false;
      const radius = Math.min(0.55, 0.24 * actor.scale);
      for (const o of props) {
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
      visitTime+=dt;
      const center = playerBody.position;
      const edge = Math.hypot(center.x / extent.rx, center.z / extent.rz);
      if (edge > 0.926) {
        center.x *= 0.926 / edge; center.z *= 0.926 / edge; playerBody.aabbNeedsUpdate = true;
      }
      pos[0] = center.x-playerOffset[0]; pos[1] = center.y-playerOffset[1]; pos[2] = center.z-playerOffset[2];
      grounded = world.isSupported(playerBody) && playerBody.velocity.y < 0.15;
      if (center.y < -15) respawn();
      for (const {pose, body, center:spawn, offset, rotated} of rigid) {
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
      if (paused || mode !== 'play' || portal || !Number.isFinite(elapsed) || elapsed <= 0) return;
      if (rule !== 'collect'&&rule!=='custom') {
        timer = Math.max(0, timer - elapsed);
        if (timer <= 0) {
          mode = rule === 'survive' ? 'won' : 'lost';
          message = rule === 'survive' ? '끝까지 살아남았습니다!' : '시간이 끝났습니다. R로 다시 시작하세요.';
          behavior?.cancelAll();return;
        }
      }
      const dt = Math.min(elapsed, 0.1);
      if (world) world.advance(dt, beforePhysics, afterPhysics);
      else {
        const steps = Math.ceil(dt / (1 / 90));
        for (let i = 0; i < steps && mode === 'play' && !portal; i++) legacyStep(dt / steps);
      }
    }

    function snapshot() {
      const values=matrices();
      const logic=behavior?.snapshot(),hiddenIDs=new Set(hidden);
      for(const [id,visible] of Object.entries(logic?.visible||{}))if(!visible)hiddenIDs.add(id);
      const remaining=['collect','custom'].includes(rule)?null:Math.ceil(timer);
      return {
        playTime:Math.round(visitTime*1e9)/1e9,
        status:{mode, collected:hidden.size, goal:scene.goal, remaining, message},
        poses:authored.map(o=>{
          const matrix=values.get(o.id), pose=poses.get(o.id);
          return {id:o.id,p:H.position(matrix),q:pose ? pose.q.slice() : H.orientation(matrix),matrix:matrix.slice()};
        }),
        hidden:Array.from(hiddenIDs),
        ...(logic?{logic}:{}),
        ...(portal ? {portal, visit:{hidden:Array.from(hidden), remaining:remaining===null?null:timer,...(logic?{logic}:{})}} : {})
      };
    }
    if(preparedBehavior){
      behavior=preparedBehavior;behavior.restore();
      const initial=Object.hasOwn(source,'arrivalGateId')?sensedTriggers():new Set();
      behavior.seedTriggers(initial);behavior.tick(0,{triggers:initial});syncAttached();
    }
    return {input, advance, snapshot};
  }

  globalThis.VibeSimulation = {create};
})();
