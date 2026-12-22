/* Authored component and behavior schema. No executable user code is accepted. */
(() => {
  'use strict';
  const id=v=>typeof v==='string' && /^[A-Za-z0-9_-]{1,64}$/.test(v);
  const text=(v,max,label)=>{if(typeof v!=='string' || !v.trim() || [...v].length>max) throw new Error(label+'을 확인하세요.');return v;};
  // Task keys follow Go validName / Unicode White_Space exactly; JS trim also
  // removes FEFF and omits 0085, so it would change the accepted wire grammar.
  const taskName=v=>{if(typeof v!=='string'||!/[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/u.test(v)||[...v].length>80)throw new Error('작업 이름을 확인하세요.');return v;};
  const number=(v,min,max,label)=>{if(!Number.isFinite(v)||v<min||v>max)throw new Error(label+' 범위를 확인하세요.');return v;};
  const capsuleDimensions=(shape,size)=>shape!=='capsule'||Math.abs(size[0]-size[2])<=1e-6&&size[1]+1e-6>=size[0];
  const colliderDimensions=(shape,size)=>capsuleDimensions(shape,size)&&(shape!=='cylinder'||Math.abs(size[0]-size[2])<=1e-6);
  const actorProfiles=Object.freeze([
    Object.freeze({type:'player',label:'탐험가',shape:'player',role:'controller',legacy:true,body:true,defaultBodyShape:'box',tween:false,rigidBody:false,defaultCollider:{kind:'dynamic',shape:'box',mass:7,friction:0,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]},defaultController:{speed:4,jump:7.35},sensor:null,legacyBlockRadius:0,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'crystal',label:'수정',shape:'crystal',role:'collectible',legacy:true,body:false,defaultBodyShape:'',tween:false,rigidBody:false,defaultCollider:null,defaultController:null,sensor:{kind:'collectible',objectRadius:.55,actorRadius:.37,maxAltitudeObjectScale:1.04,maxAltitudeOffset:.38,minAltitudeActorScale:-1.42},legacyBlockRadius:0,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'tree',label:'가문비나무',shape:'tree',role:'prop',legacy:true,body:true,defaultBodyShape:'box',tween:true,rigidBody:true,defaultCollider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:1,size:[.44,1.45,.44],offset:[0,.725,0]},defaultController:null,sensor:null,legacyBlockRadius:.22,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'rock',label:'이끼 바위',shape:'rock',role:'prop',legacy:true,body:true,defaultBodyShape:'sphere',tween:true,rigidBody:true,defaultCollider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:1,size:[1.2,.92,1.2],offset:[0,.46,0]},defaultController:null,sensor:null,legacyBlockRadius:.62,legacyFloorRadius:.6,legacyFloorTop:0}),
    Object.freeze({type:'gate',label:'별빛 관문',shape:'gate',role:'exit',legacy:true,body:false,defaultBodyShape:'',tween:true,rigidBody:false,defaultCollider:null,defaultController:null,sensor:{kind:'exit',objectRadius:.94,actorRadius:.22,maxAltitudeObjectScale:2.2,maxAltitudeOffset:0,minAltitudeActorScale:-.8},legacyBlockRadius:0,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'platform',label:'돌 단상',shape:'platform',role:'prop',legacy:true,body:true,defaultBodyShape:'box',tween:true,rigidBody:true,defaultCollider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:1,size:[2,.99,2],offset:[0,.495,0]},defaultController:null,sensor:null,legacyBlockRadius:1,legacyFloorRadius:1.05,legacyFloorTop:.99}),
    Object.freeze({type:'hazard',label:'가시 덤불',shape:'hazard',role:'hazard',legacy:true,body:false,defaultBodyShape:'',tween:false,rigidBody:false,defaultCollider:null,defaultController:null,sensor:{kind:'hazard',objectRadius:.64,actorRadius:.2,maxAltitudeObjectScale:.61,maxAltitudeOffset:0,minAltitudeActorScale:-1},legacyBlockRadius:0,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'lamp',label:'등불',shape:'lamp',role:'prop',legacy:true,body:true,defaultBodyShape:'box',tween:true,rigidBody:true,defaultCollider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:1,size:[.32,1.72,.32],offset:[0,.86,0]},defaultController:null,sensor:null,legacyBlockRadius:.16,legacyFloorRadius:0,legacyFloorTop:0}),
    Object.freeze({type:'entity',label:'엔티티',shape:'',role:'generic',legacy:false,body:false,defaultBodyShape:'',tween:true,rigidBody:false,defaultCollider:null,defaultController:null,sensor:null,legacyBlockRadius:0,legacyFloorRadius:0,legacyFloorTop:0}),
  ]);
  const actorProfilesByType=new Map(actorProfiles.map(profile=>[profile.type,profile]));
  const actorRenderShapes=Object.freeze(actorProfiles.map(profile=>profile.shape).filter(Boolean));
  const actorProfile=type=>actorProfilesByType.get(type)||null;
  const actorProfileForRole=role=>actorProfiles.find(profile=>profile.legacy&&profile.role===role)||null;
  const actorHasRole=(type,role)=>actorProfile(type)?.role===role;
  const objectHasRole=(object,role)=>!!object&&(actorHasRole(object.type,role)||object.components?.gameplay?.role===role);
  const profileForRole=(object,role)=>{
    if(!object)return null;
    const direct=actorProfile(object.type);
    return direct?.role===role?direct:object.components?.gameplay?.role===role?actorProfileForRole(role):null;
  };
  const builtinModePresets=Object.freeze([
    Object.freeze({mode:'collect',version:1,objective:'collectThenExit',countdown:false,gatePolicy:'afterGoal',hazardMotion:'static',hazardContact:'respawn',timeoutOutcome:'none',hazardSpeedScale:0,hazardMinSpeed:0,hazardMaxSpeed:0}),
    Object.freeze({mode:'race',version:1,objective:'reachExit',countdown:true,gatePolicy:'always',hazardMotion:'static',hazardContact:'respawn',timeoutOutcome:'lost',hazardSpeedScale:0,hazardMinSpeed:0,hazardMaxSpeed:0}),
    Object.freeze({mode:'survive',version:1,objective:'surviveTimer',countdown:true,gatePolicy:'editOnly',hazardMotion:'pursue',hazardContact:'lost',timeoutOutcome:'won',hazardSpeedScale:.46,hazardMinSpeed:.45,hazardMaxSpeed:2}),
  ]);
  const builtinModePresetsByKey=new Map(builtinModePresets.map(preset=>[preset.mode+':'+preset.version,preset]));
  const customModePreset=Object.freeze({mode:'custom',version:null,objective:'logic',countdown:false,gatePolicy:'logic',hazardMotion:'none',hazardContact:'none',timeoutOutcome:'none',hazardSpeedScale:0,hazardMinSpeed:0,hazardMaxSpeed:0});
  function modePresetFor(rules){
    const mode=rules?.mode||'collect';
    if(mode==='custom'){
      if(rules&&Object.hasOwn(rules,'presetVersion'))throw new Error('사용자 모드에는 기본 모드 프리셋 버전을 지정할 수 없습니다.');
      return customModePreset;
    }
    const version=rules?.presetVersion===undefined?1:rules.presetVersion;
    if(!Number.isInteger(version)||version<1)throw new Error('기본 모드 프리셋 버전을 확인하세요.');
    const preset=builtinModePresetsByKey.get(mode+':'+version);
    if(!preset)throw new Error('지원하지 않는 기본 모드 프리셋 버전입니다.');
    return preset;
  }
  function keys(value,allowed,required=allowed,label='속성') {
    if(!value || typeof value!=='object' || Array.isArray(value))throw new Error(label+'은 객체여야 합니다.');
    for(const key of Object.keys(value))if(!allowed.split(' ').includes(key))throw new Error(label+'의 알 수 없는 속성: '+key);
    for(const key of required.split(' ').filter(Boolean))if(!Object.hasOwn(value,key)||value[key]===null)throw new Error(label+'의 필수 속성: '+key);
  }
  function vector(v,min,max,label){if(!Array.isArray(v)||v.length!==3)throw new Error(label+'에는 숫자 세 개가 필요합니다.');return Array.from(v,n=>number(n,min,max,label));}
  function containsActor(type){
    if(type.kind==='actor')return true;
    if(type.items&&containsActor(type.items))return true;
    if(type.values&&containsActor(type.values))return true;
    return (type.fields||[]).some(field=>containsActor(field.type));
  }
  function components(value,o,authoring={}) {
    keys(value,'render collider trigger controller gameplay light animation hinge custom','','컴포넌트');
    if(o.type!=='entity')throw new Error('컴포넌트는 일반 엔티티에 추가하세요.');
    if(o.body!==undefined)throw new Error('일반 엔티티에는 기존 body를 혼용할 수 없습니다.');
    if(o.portal!==undefined&&!objectHasRole({...o,components:value},'exit'))throw new Error('포탈 연결에는 출구 역할이 필요합니다.');
    const out={};
    for(const [kind,c] of Object.entries(value)) {
      if(kind==='render') {
        keys(c,'shape');if(!['box','sphere','model',...actorRenderShapes].includes(c.shape))throw new Error('표시 모양을 확인하세요.');
        if(c.shape==='model'&&!o.model&&!o.assetId)throw new Error('모델 표시에는 모델 또는 에셋이 필요합니다.');out.render={shape:c.shape};
      } else if(kind==='controller') {
        keys(c,'speed jump');out.controller={speed:number(c.speed,1,15,'이동 속도'),jump:number(c.jump,0,20,'점프')};
      } else if(kind==='gameplay') {
        if((authoring.projectVersion||0)<17)throw new Error('게임 역할 컴포넌트에는 프로젝트 형식 17이 필요합니다.');
        keys(c,'role');if(!['collectible','hazard','exit'].includes(c.role))throw new Error('게임 역할은 수집·위험·출구 중 하나여야 합니다.');
        out.gameplay={role:c.role};
      } else if(kind==='light') {
        if((authoring.projectVersion||0)<28)throw new Error('광원 컴포넌트에는 프로젝트 형식 28이 필요합니다.');
        keys(c,'kind color intensity distance angle penumbra decay castShadow shadowResolution');
        if(!['directional','point','spot'].includes(c.kind)||typeof c.color!=='string'||!/^#[a-fA-F0-9]{6}$/.test(c.color)||
           typeof c.castShadow!=='boolean'||![256,512,1024,2048].includes(c.shadowResolution))throw new Error('광원의 종류·색·그림자 해상도를 확인하세요.');
        out.light={kind:c.kind,color:c.color.toLowerCase(),intensity:number(c.intensity,0,50,'광원 밝기'),distance:number(c.distance,0,100,'광원 거리'),angle:number(c.angle,.01,1.55,'스폿 반각'),penumbra:number(c.penumbra,0,1,'스폿 가장자리'),decay:number(c.decay,0,2,'거리 감쇠'),castShadow:c.castShadow,shadowResolution:c.shadowResolution};
      } else if(kind==='animation') {
        if((authoring.projectVersion||0)<30)throw new Error('애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.');
        keys(c,'idleClip moveClip attackClip fadeSeconds events upperBodyRoot rootMotionNode','idleClip moveClip attackClip fadeSeconds');
        if(!o.assetId||!(objectHasRole({...o,components:value},'controller')||value.controller))throw new Error('애니메이션 상태에는 스켈레탈 에셋과 플레이어 조작 컴포넌트가 필요합니다.');
        const clip=name=>text(name,80,'애니메이션 클립 이름').trim();
        const idleClip=clip(c.idleClip),moveClip=clip(c.moveClip),attackClip=clip(c.attackClip);
        if(idleClip===moveClip||attackClip===idleClip||attackClip===moveClip)throw new Error('대기·이동·공격에는 서로 다른 애니메이션 클립을 지정하세요.');
        let events;
        if(Object.hasOwn(c,'events')){
          if(!Array.isArray(c.events)||c.events.length>16)throw new Error('공격 애니메이션 이벤트 마커는 16개까지입니다.');
          let previousTime=-1;
          events=c.events.map(marker=>{
            keys(marker,'time signal');
            const time=number(marker.time,0,600,'공격 이벤트 시간'),signal=text(marker.signal,80,'공격 이벤트 신호');
            if(time<previousTime)throw new Error('공격 애니메이션 이벤트는 시간순으로 입력하세요.');
            previousTime=time;
            return {time,signal};
          });
          if(events.length&&(authoring.projectVersion||0)<31)throw new Error('공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.');
        }
        let upperBodyRoot;
        if(Object.hasOwn(c,'upperBodyRoot')){
          if((authoring.projectVersion||0)<32)throw new Error('상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.');
          upperBodyRoot=text(c.upperBodyRoot,80,'상체 루트 본 이름').trim();
          if(!upperBodyRoot)throw new Error('상체 루트 본 이름을 확인하세요.');
        }
        let rootMotionNode;
        if(Object.hasOwn(c,'rootMotionNode')){
          if((authoring.projectVersion||0)<33)throw new Error('루트 모션에는 프로젝트 형식 33이 필요합니다.');
          rootMotionNode=text(c.rootMotionNode,80,'루트 모션 본 이름').trim();
          if(!rootMotionNode)throw new Error('루트 모션 본 이름을 확인하세요.');
        }
        out.animation={idleClip,moveClip,attackClip,fadeSeconds:number(c.fadeSeconds,0,2,'클립 전환 시간'),...(events?.length?{events}:{}),...(upperBodyRoot?{upperBodyRoot}:{}),...(rootMotionNode?{rootMotionNode}:{})};
      } else if(kind==='hinge') {
        if((authoring.projectVersion||0)<37)throw new Error('경첩 관절에는 프로젝트 형식 37이 필요합니다.');
        keys(c,'connectedTo anchor connectedAnchor axis connectedAxis lowerLimit upperLimit maxForce collideConnected');
        const unitAxis=(value,label)=>{
          const axis=vector(value,-1,1,label),length=Math.hypot(...axis);
          if(Math.abs(length-1)>.001)throw new Error(label+'는 길이가 1인 방향이어야 합니다.');
          return axis;
        };
        const connectedTo=text(c.connectedTo,64,'연결 액터 ID');
        if(!/^[A-Za-z0-9_-]{1,64}$/.test(connectedTo)||connectedTo===o.id)throw new Error('경첩은 자신이 아닌 다른 액터 ID와 연결해야 합니다.');
        if(!value.collider||value.controller)throw new Error('경첩 액터에는 조작 기능 없이 충돌체가 필요합니다.');
        if(typeof c.collideConnected!=='boolean')throw new Error('연결된 두 강체의 충돌 설정을 확인하세요.');
        const lowerLimit=number(c.lowerLimit,-180,180,'최소 각도'),upperLimit=number(c.upperLimit,-180,180,'최대 각도');
        if(lowerLimit>upperLimit)throw new Error('최소 각도는 최대 각도보다 클 수 없습니다.');
        out.hinge={connectedTo,anchor:vector(c.anchor,-20,20,'고정점'),connectedAnchor:vector(c.connectedAnchor,-20,20,'연결 고정점'),
          axis:unitAxis(c.axis,'회전 축'),connectedAxis:unitAxis(c.connectedAxis,'연결 회전 축'),lowerLimit,upperLimit,
          maxForce:number(c.maxForce,1,1e6,'관절 최대 힘'),collideConnected:c.collideConnected};
      } else if(kind==='custom') {
        if((authoring.projectVersion||0)<17||!(authoring.componentTypes instanceof Map))throw new Error('사용자 컴포넌트에는 프로젝트 형식 17과 선언이 필요합니다.');
        strictJSON(c);
        const entries=Object.entries(c),registry=authoring.componentTypes;
        if(entries.length>16||jsonBytes(c)>512*1024)throw new Error('엔티티 사용자 컴포넌트는 16개·512 KiB까지입니다.');
        const custom={};
        for(const [id,instance] of entries){
          const definition=registry.get(id);if(!definition)throw new Error('선언되지 않은 사용자 컴포넌트 타입: '+id);
          globalThis.VibeValueTypes.validate(instance,definition.typeSchema);
          Object.defineProperty(custom,id,{value:instance,enumerable:true,writable:true,configurable:true});
        }
        out.custom=custom;
      } else {
        keys(c,kind==='collider'?'kind shape mass friction bounce size offset parts collisionGroup collisionMask':'shape size offset',kind==='collider'?'kind shape mass friction bounce size offset':'shape size offset');
        if(!(kind==='collider'?['box','sphere','capsule','cylinder','mesh']:['box','sphere','capsule']).includes(c.shape))throw new Error('충돌·감지 모양을 확인하세요.');
        const size=vector(c.size,.05,20,'크기');
        if(!colliderDimensions(c.shape,size))throw new Error(c.shape==='cylinder'?'원통 collider는 X/Z 지름이 같아야 합니다.':'캡슐은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 합니다.');
        out[kind]={shape:c.shape,size,offset:vector(c.offset,-20,20,'중심')};
        if(kind==='collider') {
          if(Object.hasOwn(c,'parts')){
            if(!Array.isArray(c.parts)||c.parts.length>7||c.shape==='mesh'&&c.parts.length)throw new Error('메시 충돌체는 복합 형상을 지원하지 않으며 추가 형상은 7개까지입니다.');
            out[kind].parts=c.parts.map(part=>{
              keys(part,'shape size offset rotation','shape size offset','추가 충돌 형상');
              if(!['box','sphere','capsule','cylinder'].includes(part.shape))throw new Error('추가 충돌 형상은 box, sphere, capsule, cylinder 중 하나여야 합니다.');
              const partSize=vector(part.size,.05,20,'추가 크기');
              if(!colliderDimensions(part.shape,partSize))throw new Error(part.shape==='cylinder'?'추가 원통은 X/Z 지름이 같아야 합니다.':'추가 캡슐은 X/Z 지름이 같고 Y 전체 크기가 그 지름 이상이어야 합니다.');
              return {shape:part.shape,size:partSize,offset:vector(part.offset,-20,20,'추가 중심'),rotation:Object.hasOwn(part,'rotation')?vector(part.rotation,-360,360,'추가 회전'):[0,0,0]};
            });
          }
          if(!['static','dynamic','kinematic'].includes(c.kind))throw new Error('강체 종류를 확인하세요.');
          if(c.shape==='mesh'&&(!['static','kinematic'].includes(c.kind)||!o.model&&!o.assetId))throw new Error('메시 충돌체에는 모델이 있는 정적 또는 키네마틱 엔티티가 필요합니다.');
          Object.assign(out[kind],{kind:c.kind,mass:number(c.mass,.1,100,'질량'),friction:number(c.friction,0,1,'마찰'),bounce:number(c.bounce,0,1,'반발')});
          for(const key of ['collisionGroup','collisionMask'])if(Object.hasOwn(c,key)){
            const bits=c[key];if(!Number.isInteger(bits)||bits< -2147483648||bits>2147483647)throw new Error('충돌 그룹·마스크는 32비트 정수여야 합니다.');
            out[kind][key]=bits;
          }
        }
      }
    }
    if(out.controller&&out.collider&&out.collider.kind!=='dynamic')throw new Error('컨트롤러의 충돌체는 dynamic이어야 합니다.');
    return out;
  }
  function ref(v){return v.scope==='entity'?'entity:'+v.owner+':'+v.id:v.scope+':'+v.id;}
  const fsmID=value=>typeof value==='string'&&/^[A-Za-z0-9_-]{1,16}$/.test(value);
  function stateMachineRules(machines,definitions){
    if(!Array.isArray(machines)||machines.length>16)throw new Error('상태 머신은 16개까지입니다.');
    const generated=[],machineIDs=new Set(),variables=new Set();
    const ruleID=(machine,action,state)=>'fsm_'+String(machine.length).padStart(2,'0')+'_'+machine+'_'+String(action.length).padStart(2,'0')+'_'+action+'_'+String(state.length).padStart(2,'0')+'_'+state;
    const condition=(variable,state)=>({variable,op:'eq',value:{kind:'literal',value:state}});
    const statePath=(states,id)=>{
      const path=[],seen=new Set();let state=states.get(id);
      while(state){if(seen.has(state.id))throw new Error('상태 계층에 순환이 있습니다.');seen.add(state.id);path.push(state.id);state=state.parentId?states.get(state.parentId):null;}
      path.reverse();return path;
    };
    for(const machine of machines){
      keys(machine,'id name variable initial states transitions','id name variable initial states transitions','상태 머신');
      if(!fsmID(machine.id)||machineIDs.has(machine.id))throw new Error('상태 머신 ID는 고유한 1~16자여야 합니다.');machineIDs.add(machine.id);text(machine.name,80,'상태 머신 이름');
      const variable=definitions.get(machine.variable);
      if(!variable||variable.type!=='string'||variable.typeSchema||!Array.isArray(variable.options)||!variable.options.length||variables.has(machine.variable))throw new Error('상태 머신에는 고유한 문자열 선택 변수가 필요합니다.');variables.add(machine.variable);
      if(!Array.isArray(machine.states)||machine.states.length<2||machine.states.length>64||!Array.isArray(machine.transitions)||machine.transitions.length>128)throw new Error('상태는 2~64개, 전이는 0~128개여야 합니다.');
      const states=new Map(),children=new Map();
      for(const state of machine.states){
        keys(state,'id name parentId onEnter onExit','id name parentId onEnter onExit','상태');
        if(!fsmID(state.id)||states.has(state.id))throw new Error('상태 ID는 고유한 1~16자여야 합니다.');text(state.name,80,'상태 이름');
        if(state.parentId!==''&&!fsmID(state.parentId))throw new Error('상태 부모 ID를 확인하세요.');
        for(const field of ['onEnter','onExit'])if(!Array.isArray(state[field])||state[field].length>32)throw new Error('상태 진입·종료 행동은 각각 32개까지입니다.');
        states.set(state.id,state);
      }
      for(const state of machine.states)if(state.parentId){
        if(!states.has(state.parentId)||state.parentId===state.id)throw new Error('상태 부모를 찾을 수 없습니다.');
        children.set(state.parentId,[...(children.get(state.parentId)||[]),state.id]);
      }
      const leaves=[];
      for(const state of machine.states){const path=statePath(states,state.id);if(path.length>8)throw new Error('상태 계층은 8단계까지입니다.');if(!children.has(state.id))leaves.push(state.id);}
      if(leaves.length<2||!leaves.includes(machine.initial))throw new Error('초기 상태는 자식이 없는 leaf 상태여야 합니다.');
      if(typeof variable.initial!=='string'||variable.initial!==machine.initial||new Set(variable.options).size!==leaves.length||variable.options.some(value=>!leaves.includes(value)))throw new Error('상태 선택지·초기값은 leaf 상태 ID와 같아야 합니다.');
      const transitionIDs=new Set(),transitions=[];
      for(const [index,transition] of machine.transitions.entries()){
        keys(transition,'id name from to priority event conditions actions');
        if(!fsmID(transition.id)||transition.id==='initial'||transitionIDs.has(transition.id)||!Number.isSafeInteger(transition.priority)||transition.priority<0||transition.priority>32767)throw new Error('전이 ID·우선순위를 확인하세요.');
        transitionIDs.add(transition.id);text(transition.name,80,'전이 이름');
        if(!states.has(transition.from)||!states.has(transition.to)||children.has(transition.to))throw new Error('전이 from/to는 존재해야 하며 to는 leaf 상태여야 합니다.');
        if(!Array.isArray(transition.conditions)||transition.conditions.length>16||!Array.isArray(transition.actions)||transition.actions.length>32)throw new Error('전이 조건·행동 한도를 확인하세요.');
        transitions.push({transition,index});
      }
      if(machine.states.reduce((n,state)=>n+(state.onEnter?.length||0)+(state.onExit?.length||0),0)>4096)throw new Error('상태 진입·종료 행동 총량이 너무 큽니다.');
      const initialActions=statePath(states,machine.initial).flatMap(id=>states.get(id).onEnter||[]);
      if(initialActions.length)generated.push({id:ruleID(machine.id,'initial',machine.initial),name:machine.name+' · '+states.get(machine.initial).name,event:{type:'start'},conditions:[condition(machine.variable,machine.initial)],actions:initialActions,once:true});
      transitions.sort((a,b)=>b.transition.priority-a.transition.priority||a.index-b.index);
      for(const {transition} of transitions)for(const leaf of leaves){
        if(!statePath(states,leaf).includes(transition.from))continue;
        const fromPath=statePath(states,leaf),toPath=statePath(states,transition.to);let common=0;
        while(common<fromPath.length&&common<toPath.length&&fromPath[common]===toPath[common])common++;
        if(leaf===transition.to&&common)common--;
        const actions=[];
        for(let i=fromPath.length-1;i>=common;i--)actions.push(...(states.get(fromPath[i]).onExit||[]));
        actions.push(...transition.actions,{type:'set',variable:machine.variable,value:{kind:'literal',value:transition.to}});
        for(let i=common;i<toPath.length;i++)actions.push(...(states.get(toPath[i]).onEnter||[]));
        generated.push({id:ruleID(machine.id,transition.id,leaf),name:machine.name+' · '+transition.name,event:transition.event,conditions:[condition(machine.variable,leaf),...transition.conditions],actions,once:false});
      }
      if(generated.length>128)throw new Error('상태 머신 전개 후 규칙은 128개까지입니다.');
    }
    return generated;
  }
  function lowerStateMachines(logic){
    if(!logic||logic.version<9)return logic;
    const generated=stateMachineRules(logic.stateMachines,new Map(logic.variables.map(variable=>[ref(variable),variable])));
    if(generated.length+(logic.rules?.length||0)>128)throw new Error('상태 머신 전개 후 규칙은 128개까지입니다.');
    return {...logic,rules:[...generated,...logic.rules]};
  }
  function value(v,definition) {
    if(definition.typeSchema){
      if(!globalThis.VibeValueTypes)throw new Error('복합 타입 검증기가 필요합니다.');
      if(definition.typeSchema.root?.kind!==definition.type)throw new Error('변수 '+definition.name+'의 descriptor 종류가 다릅니다.');
      return globalThis.VibeValueTypes.validate(v,definition.typeSchema);
    }
    if(typeof v!==definition.type)throw new Error('변수 '+definition.name+'의 타입이 다릅니다.');
    if(definition.type==='number')number(v,-1e6,1e6,'변수 '+definition.name);
    if(definition.type==='string'&&[...v].length>160)throw new Error('문자열 변수는 160자까지입니다.');
    if(definition.options&&!definition.options.includes(v))throw new Error('허용되지 않은 상태: '+v);
    return v;
  }
  const operators={
    add:['number','number'],subtract:['number','number'],multiply:['number','number'],divide:['number','number'],modulo:['number','number'],min:['number','number'],max:['number','number'],
    negate:['number'],abs:['number'],hypot:['number','number'],clamp:['number','number','number'],not:['boolean'],and:['boolean','boolean'],or:['boolean','boolean'],
    eq:['scalar','same'],ne:['scalar','same'],lt:['number','number'],lte:['number','number'],gt:['number','number'],gte:['number','number'],concat:['string','string'],
    raycast:['actor','number','number','number','number'],overlaps:['actor','actor']
  };
  function scalar(v) {
    const type=typeof v;
    if(!['boolean','number','string'].includes(type))throw new Error('수식 값은 불리언·숫자·문자열이어야 합니다.');
    if(type==='number')number(v,-1e6,1e6,'수식 숫자');
    if(type==='string'&&[...v].length>160)throw new Error('수식 문자열은 160자까지입니다.');
    return type;
  }
  const primitive=type=>['boolean','number','string'].includes(type);
  // Validation-only input witnesses carry exactly their declared capabilities.
  // They are never returned as authored objects or installed in the simulation.
  const inputCapabilities=new WeakMap();
  const hasCollision=o=>inputCapabilities.has(o)?['collider','controller'].some(name=>inputCapabilities.get(o).has(name)):!!(o&&(o.body||o.components?.collider||o.components?.controller||objectHasRole(o,'controller')));
  const actorRequirements=['body','render','collider','trigger','controller','tween'];
  const timelineActions=['wait','startTask','cancelTask','tweenMove','tweenRotate'];
  const easings=['linear','easeIn','easeOut','easeInOut'];
  const canTween=o=>inputCapabilities.has(o)?inputCapabilities.get(o).has('tween'):!!(o&&actorProfile(o.type)?.tween&&!o.components?.controller&&(!o.body||o.body.kind==='static')&&(!o.components?.collider||['static','kinematic'].includes(o.components.collider.kind)));
  const properties=[];
  function property(id,type='number',requires='',minimumVersion=0){properties.push(Object.freeze({id,type,requires,minimumVersion}));}
  for(const space of ['local','world'])for(const field of ['position','rotation','scale'])for(const axis of ['x','y','z'])property('transform.'+space+'.'+field+'.'+axis);
  for(const field of ['name','type'])property('actor.'+field,'string');
  property('visible','boolean');
  for(const name of actorRequirements.filter(name=>name!=='tween'))property('has.'+name,'boolean');
  for(const field of ['velocity','angularVelocity'])for(const axis of ['x','y','z'])property('physics.'+field+'.'+axis,'number','body');
  for(const field of ['speed','mass','friction','bounce'])property('physics.'+field,'number','body');
  property('collision.enabled','boolean','body');
  property('navigation.status','string','body',18);
  for(const field of ['speed','jump'])property('controller.'+field,'number','controller');
  for(const name of ['collider','trigger']){
    property(name+'.shape','string',name);
    for(const field of ['size','offset'])for(const axis of ['x','y','z'])property(name+'.'+field+'.'+axis,'number',name);
  }
  property('collider.kind','string','collider');
  for(const field of ['mass','friction','bounce'])property('collider.'+field,'number','collider');
  property('render.shape','string','render');
  Object.freeze(properties);
  const propertyByID=new Map(properties.map(p=>[p.id,p]));
  function capabilities(actor){
    if(inputCapabilities.has(actor))return new Set(inputCapabilities.get(actor));
    const result=new Set();
    if(!actor)return result;
    for(const name of ['render','collider','trigger','controller'])if(actor.components?.[name])result.add(name);
    if(actorProfile(actor.type)?.role==='controller')result.add('controller');
    if(canTween(actor))result.add('tween');
    if(actorProfile(actor.type)?.body||result.has('controller')||result.has('collider'))result.add('body');
    return result;
  }
  function parameterCapabilities(parameter){
    const result=new Set(parameter?.requires||[]);
    if(parameter?.requiresCollision||result.has('collider')||result.has('controller'))result.add('body');
    return result;
  }
  const parameterCollision=p=>!!(p?.requiresCollision||p?.requires?.includes('collider')||p?.requires?.includes('controller'));
  function targetCapabilities(node,{actors,parameters,event}){
    if(node?.kind==='actor')return capabilities(actors.get(node.actor));
    if(node?.kind==='event'&&node.field==='actor')return capabilities(actors.get(event?.source));
    if(node?.kind==='parameter'&&parameters.get(node.parameter)?.type==='actor')return parameterCapabilities(parameters.get(node.parameter));
    throw new Error('속성 대상에는 액터·이벤트 액터·actor 인자가 필요합니다.');
  }
  // A compiled actor value may be nullable or refer to a future instance. Only
  // an authored actor/event source is statically known; the runtime checks all
  // dereferences and capability requirements again against the live instance.
  function runtimeActor(node,{actors,event}) {
    if(node?.kind==='actor')return actors.get(node.actor);
    if(node?.kind==='event'&&node.field==='actor')return actors.get(event?.source);
  }
  // The library has no per-function format field; the owning project supplies its gate.
  function usesProperties(value){
    if(!value||typeof value!=='object')return false;
    if(Array.isArray(value))return value.some(usesProperties);
    return value.kind==='property'||Object.hasOwn(value,'requires')||Object.values(value).some(usesProperties);
  }
  function usesTimeline(value){
    if(!value||typeof value!=='object')return false;
    if(Array.isArray(value))return value.some(usesTimeline);
    return timelineActions.includes(value.type)||(Array.isArray(value.requires)&&value.requires.includes('tween'))||Object.values(value).some(usesTimeline);
  }
  function expression(input,ctx) {
    const {definitions,signals,event,version=2,parameters=new Map(),actors=new Map(),project=false,runtime=false}=ctx;
    let count=0;
    function collectionType(node,ctx,depth=0){
      if(depth>8||!node||typeof node!=='object')return null;
      if(node.kind==='variable'){
        const source=ctx.definitions.get(node.variable);
        if(!source?.typeSchema)return null;
        try{return globalThis.VibeValueTypes.descriptor(source.typeSchema);}catch{return null;}
      }
      if(node.kind==='parameter'){
        const source=ctx.parameters.get(node.parameter);
        if(!source?.typeSchema)return null;
        try{return globalThis.VibeValueTypes.descriptor(source.typeSchema);}catch{return null;}
      }
      if(node.kind==='operation'&&node.op==='get'&&Array.isArray(node.args)&&node.args.length===2){
        const parent=collectionType(node.args[0],ctx,depth+1);
        if(!parent||!['array','map'].includes(parent.kind))return null;
        const child=parent.kind==='array'?parent.items:parent.values;
        return child&&['array','map','record'].includes(child.kind)?child:null;
      }
      if(node.kind==='operation'&&['sort','append','removeAt','put','delete'].includes(node.op)&&Array.isArray(node.args)&&node.args.length>0)
        return collectionType(node.args[0],ctx,depth+1);
      return null;
    }
    function visit(node,depth) {
      if(depth>8)throw new Error('수식 깊이는 8까지입니다.');
      if(++count>64)throw new Error('수식 노드는 64개까지입니다.');
      if(node===null&&version>=7)return 'actor';
      if(node===null||typeof node!=='object')return scalar(node);
      if(project&&['actor','event'].includes(node.kind))throw new Error('프로젝트 공용 함수에는 액터·이벤트 값을 인자로 전달하세요.');
      if(node.kind==='literal'){
        keys(node,'kind value',version>=7?'kind':'kind value');
        if(!Object.hasOwn(node,'value'))throw new Error('수식의 값이 필요합니다.');
        return node.value===null&&version>=7?'actor':scalar(node.value);
      }
      if(node.kind==='variable'){
        keys(node,'kind variable');const v=definitions.get(node.variable);
        if(!v)throw new Error('수식 변수를 찾을 수 없습니다: '+node.variable);return v.type;
      }
      if(node.kind==='parameter'&&version>=3){
        keys(node,'kind parameter');const parameter=parameters.get(node.parameter);
        if(!parameter)throw new Error('함수 인자를 찾을 수 없습니다: '+node.parameter);return parameter.type;
      }
      if(node.kind==='actor'&&version>=3){
        keys(node,'kind actor');if(!actors.has(node.actor))throw new Error('대상 액터를 찾을 수 없습니다: '+node.actor);return 'actor';
      }
      if(node.kind==='event'){
        keys(node,'kind field');
        if(!event)throw new Error('함수에서는 이벤트 값을 인자로 전달하세요.');
        if(node.field==='type')return 'string';
        if(node.field==='actor'&&version>=3&&['enter','exit','interact','contactBegin','contactEnd'].includes(event.type))return 'actor';
        if(node.field==='other'&&version>=7&&['enter','exit','interact','contactBegin','contactEnd'].includes(event.type))return 'actor';
        if(node.field==='source'&&['enter','exit','interact','contactBegin','contactEnd'].includes(event.type))return 'string';
        if(event.type==='change'){
          if(node.field==='variable')return 'string';
          if(['old','new'].includes(node.field))return definitions.get(event.variable).type;
        }
        if(event.type==='signal'){
          if(node.field==='name')return 'string';
          if(node.field==='payload'&&signals.has(event.name))return signals.get(event.name);
        }
        throw new Error('이 이벤트에서 사용할 수 없는 수식 필드입니다: '+node.field);
      }
      if(node.kind==='property'&&version>=5){
        keys(node,'kind property target',version>=7?'kind property':'kind property target');
        if(!Object.hasOwn(node,'target'))throw new Error('속성 대상이 필요합니다.');
        const safe=version>=7&&['actor.exists','actor.active'].includes(node.property);
        const info=safe?{type:'boolean',requires:''}:propertyByID.get(node.property);
        if(!info)throw new Error('지원하지 않는 액터 속성입니다: '+node.property);
        if(info.minimumVersion>version)throw new Error('속성 '+node.property+'에는 행동 형식 '+info.minimumVersion+'이 필요합니다.');
        if(visit(node.target,depth+1)!=='actor')throw new Error('속성 대상에는 actor 참조가 필요합니다.');
        const known=version>=7?runtimeActor(node.target,{actors,event}):null;
        const available=version>=7?(known?capabilities(known):!runtime&&node.target?.kind==='parameter'?parameterCapabilities(parameters.get(node.target.parameter)):null):targetCapabilities(node.target,{actors,parameters,event});
        if(!safe&&version>=7&&(node.target===null||(node.target?.kind==='literal'&&node.target.value===null)))throw new Error('일반 속성의 대상은 null일 수 없습니다.');
        if(info.requires&&available&&!available.has(info.requires))throw new Error('속성 '+node.property+'의 대상에는 '+info.requires+' 기능이 필요합니다.');
        return info.type;
      }
      if(node.kind==='operation'){
        keys(node,'kind op args');
        if(node.op==='hypot'&&version<16&&!(runtime&&version===7))throw new Error('2D 길이 수식에는 행동 형식 16이 필요합니다.');
        if(node.op==='raycast'){
          if(version<9&&!(runtime&&version===7))throw new Error('광선 질의에는 행동 형식 9가 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==5)throw new Error('광선 질의에는 원점 액터, 방향 XYZ, 거리 값이 필요합니다.');
          const origin=node.args[0],originType=visit(origin,depth+1);
          if(originType!=='actor'||origin===null||origin?.kind==='literal'&&origin.value===null)throw new Error('광선 질의 원점에는 살아 있는 물리 본체 액터가 필요합니다.');
          if(origin?.kind==='actor'){
            const known=actors.get(origin.actor);if(!capabilities(known).has('body'))throw new Error('광선 질의 원점에는 물리 본체가 필요합니다.');
          }else if(origin?.kind==='event'&&origin.field==='actor'){
            const known=actors.get(event?.source);if(!capabilities(known).has('body'))throw new Error('광선 질의 원점에는 물리 본체가 필요합니다.');
          }else if(origin?.kind==='parameter'){
            if(!parameterCapabilities(parameters.get(origin.parameter)).has('body'))throw new Error('광선 질의 actor 인자에는 물리 본체 요구가 필요합니다.');
          }
          for(const argument of node.args.slice(1))if(visit(argument,depth+1)!=='number')throw new Error('광선 방향 XYZ와 거리는 숫자여야 합니다.');
          return 'actor';
        }
        if(node.op==='overlaps'){
          if(version<10&&!(runtime&&version===7))throw new Error('형상 겹침 질의에는 행동 형식 10이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==2)throw new Error('형상 겹침 질의에는 두 액터가 필요합니다.');
          for(const argument of node.args){
            const type=visit(argument,depth+1);
            if(type!=='actor'||argument===null||argument?.kind==='literal'&&argument.value===null)throw new Error('형상 겹침 대상에는 살아 있는 물리 본체 액터가 필요합니다.');
            if(argument?.kind==='actor'&&!capabilities(actors.get(argument.actor)).has('body'))throw new Error('형상 겹침 대상에는 물리 본체가 필요합니다.');
            if(argument?.kind==='event'&&argument.field==='actor'&&!capabilities(actors.get(event?.source)).has('body'))throw new Error('형상 겹침 이벤트 액터에는 물리 본체가 필요합니다.');
            if(argument?.kind==='parameter'&&!parameterCapabilities(parameters.get(argument.parameter)).has('body'))throw new Error('형상 겹침 함수 인자에는 body 요구가 필요합니다.');
          }
          return 'boolean';
        }
        if(node.op==='length'){
          if(version<8&&!(runtime&&version===7))throw new Error('collection 길이 조회에는 행동 형식 8이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==1)throw new Error('collection 길이 조회에는 array/map 수식 하나가 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(!['array','map'].includes(type)||!root||root.kind!==type)throw new Error('길이 조회에는 descriptor가 있는 array 또는 map 수식이 필요합니다.');
          return 'number';
        }
        if(node.op==='get'){
          if(version<8&&!(runtime&&version===7))throw new Error('collection 값 조회에는 행동 형식 8이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==2)throw new Error('collection 값 조회에는 array/map 수식과 인덱스/키가 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(!['array','map'].includes(type)||!root||root.kind!==type)throw new Error('값 조회에는 descriptor가 있는 array 또는 map 수식이 필요합니다.');
          const indexType=visit(node.args[1],depth+1);
          if(indexType!==(type==='array'?'number':'string'))throw new Error(type+' 값 조회 인덱스/키 타입이 다릅니다.');
          const element=type==='array'?root.items:root.values;
          if(!element||!primitive(element.kind)&&element.kind!=='actor'&&!['array','map','record'].includes(element.kind))throw new Error('collection 값 descriptor를 확인하세요.');
          return element.kind;
        }
        if(node.op==='contains'||node.op==='hasKey'){
          if(version<8&&!(runtime&&version===7))throw new Error('collection 검색에는 행동 형식 8이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==2)throw new Error('collection 검색에는 array/map 수식과 값/키가 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(!['array','map'].includes(type)||!root||root.kind!==type)throw new Error('collection 검색에는 descriptor가 있는 array 또는 map 수식이 필요합니다.');
          let expected;
          if(node.op==='contains'){
            if(type!=='array'||!root.items||!primitive(root.items.kind)&&root.items.kind!=='actor')throw new Error('contains는 기본 타입 또는 actor 원소 array만 지원합니다.');
            expected=root.items.kind;
          }else{
            if(type!=='map')throw new Error('hasKey에는 map 변수가 필요합니다.');
            expected='string';
          }
          if(visit(node.args[1],depth+1)!==expected)throw new Error('collection '+node.op+' 인수의 타입이 descriptor와 다릅니다.');
          return 'boolean';
        }
        if(node.op==='sort'){
          if(version<8&&!(runtime&&version===7))throw new Error('array 정렬에는 행동 형식 8이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==1)throw new Error('array 정렬에는 array 수식 하나가 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(type!=='array'||!root||root.kind!=='array')throw new Error('정렬에는 descriptor가 있는 array 수식이 필요합니다.');
          if(!root.items||!primitive(root.items.kind))throw new Error('정렬은 기본 타입 원소 array만 지원합니다.');
          return 'array';
        }
        if(node.op==='append'||node.op==='removeAt'){
          if(version<8&&!(runtime&&version===7))throw new Error('array 수정에는 행동 형식 8이 필요합니다.');
          if(!Array.isArray(node.args)||node.args.length!==2)throw new Error('array 수정에는 array 수식과 값/인덱스가 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(type!=='array'||!root||root.kind!=='array')throw new Error('array 수정에는 descriptor가 있는 array 수식이 필요합니다.');
          const element=root.items;
          if(!element)throw new Error('array 원소 descriptor를 확인하세요.');
          const valueType=visit(node.args[1],depth+1),expected=node.op==='append'?element.kind:'number';
          if(valueType!==expected)throw new Error('array '+node.op+'의 값/인덱스 타입이 다릅니다.');
          if(node.op==='append'&&['array','map','record'].includes(element.kind)){
            const actual=collectionType(node.args[1],ctx);
            if(!actual||!globalThis.VibeValueTypes.sameType(element,actual))throw new Error('append 값의 descriptor가 array 원소와 다릅니다.');
          }else if(node.op==='append'&&!primitive(element.kind)&&element.kind!=='actor')throw new Error('append에는 기본 타입·actor 또는 복합 descriptor 원소가 필요합니다.');
          return 'array';
        }
        if(node.op==='put'||node.op==='delete'){
          if(version<8&&!(runtime&&version===7))throw new Error('map 수정에는 행동 형식 8이 필요합니다.');
          const want=node.op==='put'?3:2;
          if(!Array.isArray(node.args)||node.args.length!==want)throw new Error('map 수정에는 map 수식·문자열 키와 값이 필요합니다.');
          const type=visit(node.args[0],depth+1),root=collectionType(node.args[0],ctx);
          if(type!=='map'||!root||root.kind!=='map')throw new Error('map 수정에는 descriptor가 있는 map 수식이 필요합니다.');
          const value=root.values;
          if(!value)throw new Error('map 값 descriptor를 확인하세요.');
          if(visit(node.args[1],depth+1)!=='string')throw new Error('map 수정 키에는 문자열이 필요합니다.');
          if(node.op==='put'){
            if(visit(node.args[2],depth+1)!==value.kind)throw new Error('map 수정 값의 타입이 descriptor와 다릅니다.');
            if(['array','map','record'].includes(value.kind)){
              const actual=collectionType(node.args[2],ctx);
              if(!actual||!globalThis.VibeValueTypes.sameType(value,actual))throw new Error('put 값의 descriptor가 map 값과 다릅니다.');
            }else if(!primitive(value.kind)&&value.kind!=='actor')throw new Error('put에는 기본 타입·actor 또는 복합 descriptor 값이 필요합니다.');
          }
          return 'map';
        }
        const inputs=typeof node.op==='string'&&Object.hasOwn(operators,node.op)?operators[node.op]:null;
        if(!inputs||!Array.isArray(node.args)||node.args.length!==inputs.length)throw new Error('수식 연산과 인수 개수를 확인하세요.');
        const types=Array.from(node.args,arg=>visit(arg,depth+1));
        const actorEquality=version>=7&&['eq','ne'].includes(node.op)&&types.every(type=>type==='actor');
        const compositeSchemas=node.args.map(argument=>collectionType(argument,ctx));
        const compositeEquality=(version>=8||runtime&&version===7)&&['eq','ne'].includes(node.op)&&types.length===2&&['array','map','record'].includes(types[0])&&types[0]===types[1]&&!!compositeSchemas[0]&&!!compositeSchemas[1]&&globalThis.VibeValueTypes.sameType(compositeSchemas[0],compositeSchemas[1]);
        for(let i=0;i<types.length;i++)if(!actorEquality&&!compositeEquality&&(!primitive(types[i])||(inputs[i]!=='scalar'&&types[i]!== (inputs[i]==='same'?types[0]:inputs[i]))))throw new Error('수식 '+node.op+'의 인수 타입이 다릅니다.');
        return ['not','and','or','eq','ne','lt','lte','gt','gte'].includes(node.op)?'boolean':node.op==='concat'?'string':'number';
      }
      throw new Error('지원하지 않는 수식 노드입니다.');
    }
    return visit(input,1);
  }
  // Only authoring signatures and hierarchy are needed here. Full prefab
  // object/assets/logic and destination validation remain the Go project's job.
  function authoringCatalog(options={},defaultProjectVersion=10) {
    strictJSON(options);keys(options,'projectVersion prefabs componentTypes','','작성 문맥');
    const projectVersion=Object.hasOwn(options,'projectVersion')?options.projectVersion:defaultProjectVersion;
    if(!Number.isInteger(projectVersion)||projectVersion<1||projectVersion>13&&!(projectVersion>=17&&projectVersion<=37))throw new Error('작성 프로젝트 버전을 확인하세요.');
    const componentTypesPresent=Object.hasOwn(options,'componentTypes');
    if(projectVersion>=17&&(!componentTypesPresent||!Array.isArray(options.componentTypes))||projectVersion<17&&componentTypesPresent)throw new Error('사용자 컴포넌트에는 프로젝트 형식 17의 componentTypes 배열이 필요합니다.');
    const componentTypeValues=componentTypesPresent?options.componentTypes:[];
    if(!Array.isArray(componentTypeValues)||componentTypeValues.length>32||jsonBytes(componentTypeValues)>1024*1024)throw new Error('사용자 컴포넌트 정의는 32개·1 MiB까지입니다.');
    const componentTypes=new Map(),reserved=new Set(['render','collider','trigger','controller','gameplay','custom']);
    if(projectVersion>=30){reserved.add('light');reserved.add('animation');}
    if(projectVersion>=37)reserved.add('hinge');
    for(const definition of componentTypeValues){
      keys(definition,'id name typeSchema initial','id name typeSchema initial','사용자 컴포넌트 타입');
      if(!id(definition.id)||componentTypes.has(definition.id)||reserved.has(definition.id.toLowerCase()))throw new Error('사용자 컴포넌트 타입 ID는 고유하고 예약되지 않아야 합니다.');
      text(definition.name,80,'사용자 컴포넌트 타입 이름');
      const root=globalThis.VibeValueTypes.descriptor(definition.typeSchema);
      if(root.kind!=='record'||containsActor(root))throw new Error('사용자 컴포넌트는 actor 참조가 없는 record descriptor여야 합니다.');
      globalThis.VibeValueTypes.validateInitial(definition.initial,definition.typeSchema);
      componentTypes.set(definition.id,definition);
    }
    const values=Object.hasOwn(options,'prefabs')?options.prefabs:[];
    if(!Array.isArray(values)||values.length>64||jsonBytes(values)>1024*1024)throw new Error('프리팹 원본은 64개·1 MiB까지입니다.');
    if(values.length&&projectVersion<11)throw new Error('프리팹에는 프로젝트 형식 11 이상이 필요합니다.');
    const prefabs=new Map();
    for(const prefab of values){
      keys(prefab,'id name rootId objects inputs logic nested','id name rootId objects inputs','프리팹');
      if(!id(prefab.id)||prefabs.has(prefab.id)||!id(prefab.rootId))throw new Error('프리팹 ID·루트를 확인하세요.');
      text(prefab.name,80,'프리팹 이름');
      if(!Array.isArray(prefab.objects)||prefab.objects.length<1||prefab.objects.length>64)throw new Error('프리팹 객체는 1~64개입니다.');
      const objects=new Map();
      for(const object of prefab.objects){
        keys(object,'id type name x y z scale color model assetId body portal rotation scale3 parentId components','id type name x y z scale','프리팹 객체');
        if(!id(object.id)||objects.has(object.id))throw new Error('프리팹 객체 ID를 확인하세요.');
        objects.set(object.id,object);
      }
      const nested=Object.hasOwn(prefab,'nested')?prefab.nested:[];
      if(!Array.isArray(nested)||nested.length>64)throw new Error('하위 프리팹은 64개까지입니다.');
      const nestedIDs=new Set();
      for(const child of nested){
        keys(child,'id prefabId parentId placement','id prefabId parentId placement','하위 프리팹');
        if(!id(child.id)||nestedIDs.has(child.id)||!id(child.prefabId)||!id(child.parentId)||!objects.has(child.parentId))throw new Error('하위 프리팹 ID·부모를 확인하세요.');
        nestedIDs.add(child.id);
        const placement=child.placement;
        keys(placement,'x y z scale rotation scale3','x y z scale','하위 프리팹 배치');
        for(const key of ['x','y','z'])number(placement[key],-64,64,'하위 프리팹 위치');
        number(placement.scale,.2,4,'하위 프리팹 배율');
        if(Object.hasOwn(placement,'rotation'))vector(placement.rotation,-360,360,'하위 프리팹 회전');
        if(Object.hasOwn(placement,'scale3'))vector(placement.scale3,.05,20,'하위 프리팹 축별 배율');
      }
      const root=objects.get(prefab.rootId);
      if(!root||root.parentId!==undefined||root.x!==0||root.y!==0||root.z!==0||root.scale!==1||root.rotation!==undefined||root.scale3!==undefined)throw new Error('프리팹 원본 루트는 항등 배치여야 합니다.');
      const depths=new Map([[prefab.rootId,1]]),visiting=new Set();
      function depth(key){
        if(depths.has(key))return depths.get(key);
        const object=objects.get(key);if(!object||!id(object.parentId)||!objects.has(object.parentId)||visiting.has(key))throw new Error('프리팹 연결 계층을 확인하세요.');
        visiting.add(key);const n=1+depth(object.parentId);visiting.delete(key);if(n>32)throw new Error('프리팹 계층 깊이는 32까지입니다.');depths.set(key,n);return n;
      }
      let maxDepth=1;for(const key of objects.keys())maxDepth=Math.max(maxDepth,depth(key));
      keys(prefab.inputs,'actors variables signals portals');const ids=new Set();
      for(const category of ['actors','variables','signals','portals']){
        const entries=prefab.inputs[category];if(!Array.isArray(entries)||entries.length>32)throw new Error('정적 프리팹 입력은 종류별 32개까지입니다.');
        for(const entry of entries){
          keys(entry,'id name'+(category==='actors'?' requires':category==='variables'?' type options':category==='signals'?' type':''),'id name'+(['variables','signals'].includes(category)?' type':''),'프리팹 입력');
          if(!id(entry.id)||ids.has(entry.id))throw new Error('프리팹 입력 ID는 네 종류 전체에서 고유해야 합니다.');ids.add(entry.id);text(entry.name,80,'입력 이름');
          if(category==='actors'&&Object.hasOwn(entry,'requires')){
            const v=entry.requires;if(!Array.isArray(v)||!v.length||v.length>6||new Set(v).size!==v.length||v.some(x=>!actorRequirements.includes(x))||(v.includes('controller')&&v.includes('tween')))throw new Error('액터 입력 기능 요구를 확인하세요.');
          }
          if(category==='variables'){
            if(!primitive(entry.type)&&!(projectVersion>=12&&entry.type==='actor'))throw new Error('프리팹 변수 입력 타입을 확인하세요.');
            if(Object.hasOwn(entry,'options')&&(entry.type!=='string'||!Array.isArray(entry.options)||!entry.options.length||entry.options.length>32||new Set(entry.options).size!==entry.options.length||entry.options.some(x=>typeof x!=='string'||!x.trim()||[...x].length>160)))throw new Error('프리팹 변수 선택지를 확인하세요.');
          }
          if(category==='signals'&&!['none','boolean','number','string'].includes(entry.type))throw new Error('프리팹 신호 입력은 none 또는 scalar 타입입니다.');
        }
      }
      const actorInputs=new Map(prefab.inputs.actors.map(entry=>[entry.id,entry]));
      for(const object of prefab.objects){
        const connectedTo=object.components?.hinge?.connectedTo;
        if(connectedTo===undefined)continue;
        if(objects.has(connectedTo))continue;
        const binding=typeof connectedTo==='string'?/^binding:([A-Za-z0-9_-]{1,64})$/.exec(connectedTo):null;
        const input=binding?actorInputs.get(binding[1]):null;
        if(!input||!Array.isArray(input.requires)||!input.requires.includes('body'))throw new Error('프리팹 경첩 대상은 내부 액터 또는 body 기능이 필요한 actor 입력이어야 합니다.');
      }
      if(prefab.logic!==undefined&&(!prefab.logic||![6,...(projectVersion>=12?[7]:[]),...(projectVersion>=13?[8,9,10,11,12,13,14,15,16]:[]),...(projectVersion>=23?[17]:[]),...(projectVersion>=34?[18]:[])].includes(prefab.logic.version)))throw new Error('프리팹 행동 버전을 확인하세요.');
      if(prefab.logic?.version>=9&&prefab.logic.stateMachines?.length)throw new Error('계층형 상태 머신은 프리팹 동작에서 아직 지원하지 않습니다.');
      prefabs.set(prefab.id,{source:prefab,depth:maxDepth,inputCount:ids.size,nested});
    }
    const active=new Set(),compositionStats=new Map();
    function prefabStats(prefabId){
      if(active.has(prefabId))throw new Error('프리팹 중첩에 순환 참조가 있습니다.');
      if(compositionStats.has(prefabId))return compositionStats.get(prefabId);
      active.add(prefabId);
      const current=prefabs.get(prefabId);
      let depth=1,objectCount=current.source.objects.length;
      for(const nested of current.nested){
        const child=prefabs.get(nested.prefabId);
        if(!child)throw new Error('하위 프리팹 원본을 찾을 수 없습니다.');
        if(child.inputCount!==0)throw new Error('중첩 프리팹에는 외부 입력이 없는 원본만 연결할 수 있습니다.');
        const childStats=prefabStats(nested.prefabId);
        depth=Math.max(depth,childStats.depth+1);
        objectCount+=childStats.objectCount;
      }
      active.delete(prefabId);
      if(depth>8)throw new Error('프리팹 중첩 깊이는 8단계까지입니다.');
      if(objectCount>64)throw new Error('중첩 프리팹의 전체 액터는 64개까지입니다.');
      const stats={depth,objectCount};compositionStats.set(prefabId,stats);return stats;
    }
    for(const prefabId of prefabs.keys()){
      const stats=prefabStats(prefabId),entry=prefabs.get(prefabId);
      entry.compositionDepth=stats.depth;entry.expandedObjectCount=stats.objectCount;
    }
    return {projectVersion,prefabs,componentTypes,modePresets:builtinModePresets};
  }
  function validateLogic(input,objects,projectFunctions=[],dialect={kind:'public'},programContext=null) {
    const runtime=dialect.kind==='runtime',runtimePrototypes=runtime?dialect.prototypes:null,authoring=runtime?null:dialect.authoring;
    const modern=runtime||input?.version>=7,sharedVersion=runtime?8:authoring?.projectVersion>=13?8:authoring?.projectVersion>=12?7:6,sharedModern=sharedVersion>=7;
    if(!Array.isArray(projectFunctions)||projectFunctions.length>32)throw new Error('프로젝트 공용 함수는 32개까지입니다.');
    if(jsonBytes(projectFunctions)>512*1024)throw new Error('프로젝트 공용 함수는 JSON UTF-8 512 KiB까지입니다.');
    if(!input||!(runtime?[7]:[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18]).includes(input.version))throw new Error('행동 형식 버전을 확인하세요.');
    keys(input,(input.version>=3?'version variables signals functions rules':input.version>=2?'version variables signals rules':'version variables rules')+(input.version>=9?' stateMachines':''));
    if(!Array.isArray(input.variables)||input.variables.length>128||!Array.isArray(input.rules)||input.rules.length>128)throw new Error('변수·규칙은 각각 128개까지입니다.');
    const actors=new Map(objects.map(o=>[o.id,o])), definitions=new Map(),ruleIDs=new Set(),signals=new Map(),functions=new Map(),shared=new Map();
    if(input.version>=2){
      if(!Array.isArray(input.signals)||input.signals.length>32)throw new Error('신호 선언은 32개까지입니다.');
      for(const s of input.signals){keys(s,'name type');text(s.name,80,'신호');if(signals.has(s.name)||!['boolean','number','string'].includes(s.type))throw new Error('신호 이름 중복·타입을 확인하세요.');signals.set(s.name,s.type);}
    }
    const variables=input.variables.map(v=>{
      const composite=['array','map','record'].includes(v.type),schemaAllowed=runtime||input.version>=8;
      keys(v,'id name scope type initial owner options'+(schemaAllowed?' typeSchema':''),modern?'id name scope type':'id name scope type initial','변수');
      if(!id(v.id)||!['game','level','entity'].includes(v.scope)||(!primitive(v.type)&&!(modern&&v.type==='actor')&&!(schemaAllowed&&composite&&v.typeSchema)))throw new Error('변수 ID·범위·타입을 확인하세요.');
      if(Object.hasOwn(v,'typeSchema')){
        if(!schemaAllowed||!composite||!globalThis.VibeValueTypes)throw new Error('행동 버전 또는 복합 변수 descriptor를 확인하세요.');
        globalThis.VibeValueTypes.descriptor(v.typeSchema);
        if(v.typeSchema.root.kind!==v.type)throw new Error('복합 변수와 typeSchema 종류가 다릅니다.');
      }else if(composite)throw new Error('복합 변수에는 typeSchema가 필요합니다.');
      text(v.name,80,'변수 이름');
      if(v.scope==='entity' ? !id(v.owner)||!actors.has(v.owner) : Object.hasOwn(v,'owner'))throw new Error('엔티티 변수의 소유자를 확인하세요.');
      if(Object.hasOwn(v,'options')&&(v.type!=='string'||!Array.isArray(v.options)||v.options.length<1||v.options.length>32||new Set(v.options).size!==v.options.length||v.options.some(x=>typeof x!=='string'||!x.trim()||[...x].length>160)))throw new Error('상태 목록을 확인하세요.');
      initial(v);const name=ref(v);if(definitions.has(name))throw new Error('중복된 변수 참조: '+name);definitions.set(name,v);return JSON.parse(JSON.stringify(v));
    });
    if(programContext?.inputs){
      if(variables.some(v=>v.scope==='game'))throw new Error('비공개 프로그램의 게임 변수는 입력으로 연결하세요.');
      if(input.signals.some(s=>s.name.startsWith('binding:')))throw new Error('비공개 신호 이름에는 binding: 접두사를 사용할 수 없습니다.');
      for(const entry of programContext.inputs.actors){
        const requirements=parameterCapabilities(entry),witness={id:'binding:'+entry.id,type:'entity',parentId:'_program_parent',components:{}};
        for(const name of ['render','collider','trigger','controller'])if(requirements.has(name))witness.components[name]={};
        inputCapabilities.set(witness,requirements);actors.set(witness.id,witness);
      }
      for(const entry of programContext.inputs.variables)definitions.set('binding:'+entry.id,entry);
      for(const entry of programContext.inputs.signals)if(entry.type!=='none')signals.set('binding:'+entry.id,entry.type);
    }
    function initial(v){
      if(!Object.hasOwn(v,'initial'))throw new Error('변수 초기값이 필요합니다.');
      if(v.type==='actor'){if(v.initial!==null)throw new Error('actor 초기값은 null이어야 합니다.');}
      else if(v.typeSchema)globalThis.VibeValueTypes.validateInitial(v.initial,v.typeSchema);
      else value(v.initial,v);
    }
    function target(name){const o=actors.get(name);if(!o)throw new Error('대상 액터를 찾을 수 없습니다: '+name);return o;}
    function definition(name,context){const v=context.definitions.get(name);if(!v)throw new Error('변수를 찾을 수 없습니다: '+name);return v;}
    function context(event,fn,project=false){
      const all=new Map(project?[]:definitions),parameters=new Map();
      if(fn){for(const p of fn.parameters)parameters.set(p.id,p);for(const v of fn.locals)all.set('local:'+v.id,v);}
      return {definitions:all,signals:project?new Map():signals,event,version:project?sharedVersion:input.version,runtime,parameters,actors:project?new Map():actors,fn,project};
    }
    function collectionDescriptor(node,ctx,depth=0){
      if(depth>8||!node||typeof node!=='object')return null;
      let schema;
      if(node.kind==='variable')schema=definition(node.variable,ctx)?.typeSchema;
      else if(node.kind==='parameter')schema=ctx.parameters.get(node.parameter)?.typeSchema;
      else if(node.kind==='operation'&&node.op==='get'&&Array.isArray(node.args)&&node.args.length===2){
        const parent=collectionDescriptor(node.args[0],ctx,depth+1);
        if(!parent||!['array','map'].includes(parent.kind))return null;
        const child=parent.kind==='array'?parent.items:parent.values;
        return child&&['array','map','record'].includes(child.kind)?child:null;
      }else if(node.kind==='operation'&&['sort','append','removeAt','put','delete'].includes(node.op)&&Array.isArray(node.args)&&node.args.length>0){
        return collectionDescriptor(node.args[0],ctx,depth+1);
      }else return null;
      if(!schema)return null;
      try{return globalThis.VibeValueTypes.descriptor(schema);}catch{return null;}
    }
    function operand(node,v,ctx){
      if(v.typeSchema){
        if(node?.kind==='literal'){
          keys(node,'kind value');if(!Object.hasOwn(node,'value'))throw new Error('복합 literal 값이 필요합니다.');
          globalThis.VibeValueTypes.validate(node.value,v.typeSchema);return;
        }
        if(node?.kind==='variable'){
          const source=definition(node.variable,ctx);
          if(source.type!==v.type||JSON.stringify(source.typeSchema)!==JSON.stringify(v.typeSchema))throw new Error('복합 변수 참조의 descriptor가 다릅니다.');return;
        }
        if(node?.kind==='operation'&&node.op==='get'){
          const result=collectionDescriptor(node,ctx);
          if(expression(node,ctx)!==v.type||!result||!globalThis.VibeValueTypes.sameType(result,v.typeSchema.root))throw new Error('복합 get 결과의 descriptor가 다릅니다.');
          return;
        }
        if(node?.kind==='operation'&&['append','removeAt','put','delete','sort'].includes(node.op)){
          if(expression(node,ctx)!==v.type)throw new Error('복합 수식 결과의 타입이 다릅니다.');
          const result=collectionDescriptor(node,ctx);
          if(!result||!globalThis.VibeValueTypes.sameType(result,v.typeSchema.root))throw new Error('복합 수식과 변수의 descriptor가 다릅니다.');
          return;
        }
        throw new Error('복합 변수에는 같은 descriptor의 literal·변수 참조 또는 지원되는 연산이 필요합니다.');
      }
      if(ctx.version===1){value(node,v);return;}
      if(expression(node,ctx)!==v.type)throw new Error('변수 '+v.name+'와 수식의 타입이 다릅니다.');
      if(ctx.version>=7&&v.type==='actor')return;
      if(node===null||typeof node!=='object')value(node,v);
      else if(node.kind==='literal')value(node.value,v);
    }
    function validateFunctionSchema(type,typeSchema,allowed){
      const composite=['array','map','record'].includes(type);
      if(composite){
        if(!allowed||!typeSchema||!globalThis.VibeValueTypes)throw new Error('복합 함수 값에는 행동 형식 8의 typeSchema가 필요합니다.');
        const root=globalThis.VibeValueTypes.descriptor(typeSchema);
        if(root.kind!==type)throw new Error('복합 함수 값과 typeSchema 종류가 다릅니다.');
      }else if(typeSchema!==undefined&&typeSchema!==null){
        throw new Error('기본 함수 값에는 typeSchema를 지정하지 않습니다.');
      }
    }
    function constant(node){return node&&typeof node==='object'?(node.kind==='literal'?{value:node.value}:null):{value:node};}
    function actorValue(node,ctx,collision=false,raw=false,requires=[],nullable=false){
      let actor;
      if(ctx.version>=7){
        if(raw&&typeof node==='string'){
          if(ctx.project)throw new Error('프로젝트 공용 함수에는 액터를 인자로 전달하세요.');
          actor=target(node);
        }else {
          if(expression(node,ctx)!=='actor')throw new Error('대상에는 actor 타입의 값이 필요합니다.');
          if(!nullable&&(node===null||(node?.kind==='literal'&&node.value===null)))throw new Error('이 행동의 대상은 null일 수 없습니다.');
          actor=runtimeActor(node,ctx);
        }
        const parameter=!runtime&&node?.kind==='parameter'?ctx.parameters.get(node.parameter):null;
        if(parameter&&collision&&!parameterCollision(parameter))throw new Error('충돌 대상 인자에는 충돌 기능 요구가 필요합니다.');
        if(parameter)for(const name of requires)if(!parameterCapabilities(parameter).has(name))throw new Error('대상 인자에 '+name+' 기능 요구가 필요합니다.');
        if(actor&&collision&&!hasCollision(actor))throw new Error('충돌 행동에는 충돌체가 필요합니다.');
        if(actor)for(const name of requires)if(!capabilities(actor).has(name))throw new Error('대상 액터에 '+name+' 기능이 필요합니다.');
        return actor;
      }
      if(ctx.project&&node?.kind!=='parameter')throw new Error('프로젝트 공용 함수의 대상에는 actor 인자를 사용하세요.');
      if(raw&&typeof node==='string')actor=target(node);
      else {
        if(expression(node,ctx)!=='actor')throw new Error('대상에는 actor 타입의 값이 필요합니다.');
        if(node.kind==='actor')actor=target(node.actor);
        else if(node.kind==='event')actor=target(ctx.event.source);
        else if(collision&&!parameterCollision(ctx.parameters.get(node.parameter)))throw new Error('충돌 대상 인자에는 requiresCollision:true 또는 collider/controller 요구가 필요합니다.');
      }
      if(collision&&actor&&!hasCollision(actor))throw new Error('충돌 행동에는 충돌체가 필요합니다.');
      const available=actor?capabilities(actor):targetCapabilities(node,ctx);
      for(const name of requires)if(!available.has(name))throw new Error('대상 액터 또는 인자에 '+name+' 기능이 필요합니다.');
      return actor;
    }
    function register(list,registry,scope){
      if(!Array.isArray(list)||list.length>32)throw new Error('함수는 32개까지입니다.');
      // Register signatures before inspecting bodies: recursion is a runtime budget concern.
      for(const [index,f] of list.entries()){
        try {
          const functionVersion=scope==='project:'?sharedVersion:input.version,modernFunction=runtime||functionVersion>=7,schemaAllowed=runtime||functionVersion>=8;
          keys(f,'id name parameters locals returnType actions'+(schemaAllowed?' returnSchema':''),'id name parameters locals returnType actions');
          if(!id(f.id)||registry.has(f.id))throw new Error('함수 ID를 확인하세요.');text(f.name,80,'함수 이름');
          if(!Array.isArray(f.parameters)||f.parameters.length>8||!Array.isArray(f.locals)||f.locals.length>8)throw new Error('함수 인자·지역 변수는 각각 8개까지입니다.');
          if(f.returnType==='void'){if(Object.hasOwn(f,'returnSchema'))throw new Error('void 함수는 반환 typeSchema를 가질 수 없습니다.');}
          else if(!primitive(f.returnType)&&!(modernFunction&&f.returnType==='actor')&&!(schemaAllowed&&['array','map','record'].includes(f.returnType)))throw new Error('함수 반환 타입을 확인하세요.');
          if(f.returnType!=='void')validateFunctionSchema(f.returnType,f.returnSchema,schemaAllowed);
          const parameterIDs=new Set(),localIDs=new Set();
          for(const p of f.parameters){
            keys(p,'id name type requiresCollision requires'+(schemaAllowed?' typeSchema':''),'id name type');
            if(!id(p.id)||parameterIDs.has(p.id)||(!primitive(p.type)&&p.type!=='actor'&&!(schemaAllowed&&['array','map','record'].includes(p.type))))throw new Error('함수 인자 ID·타입을 확인하세요.');
            validateFunctionSchema(p.type,p.typeSchema,schemaAllowed);
            text(p.name,80,'인자 이름');parameterIDs.add(p.id);
            if(Object.hasOwn(p,'requiresCollision')&&(p.type!=='actor'||typeof p.requiresCollision!=='boolean'))throw new Error('requiresCollision은 actor 인자의 불리언이어야 합니다.');
            if(Object.hasOwn(p,'requires')&&((scope!=='project:'&&input.version<5)||p.type!=='actor'||!Array.isArray(p.requires)||p.requires.length<1||p.requires.length>6||new Set(p.requires).size!==p.requires.length||p.requires.some(name=>!actorRequirements.includes(name)||(name==='tween'&&scope!=='project:'&&input.version<6))))throw new Error('requires는 actor 인자의 중복 없는 기능 목록(1~6개)이며 tween은 행동 6이 필요합니다.');
          }
          for(const v of f.locals){
            keys(v,'id name type initial'+(schemaAllowed?' typeSchema':''),modernFunction?'id name type':'id name type initial');if(!id(v.id)||localIDs.has(v.id)||(!primitive(v.type)&&!(modernFunction&&v.type==='actor')&&!(schemaAllowed&&['array','map','record'].includes(v.type))))throw new Error('지역 변수 ID·타입을 확인하세요.');
            validateFunctionSchema(v.type,v.typeSchema,schemaAllowed);
            text(v.name,80,'지역 변수 이름');localIDs.add(v.id);initial(v);
          }
          registry.set(f.id,f);
        }catch(error){throw new Error('함수 '+scope+(f?.id||'['+index+']')+': '+error.message);}
      }
    }
    if(input.version>=3)register(input.functions,functions,input.version>=4?'level:':'');
    register(projectFunctions,shared,'project:');
    function spawn(a,ctx){
      if(!Array.isArray(a.nodes)||a.nodes.length<1||a.nodes.length>256)throw new Error('생성 노드는 1~256개여야 합니다.');
      if(!Object.hasOwn(a,'parent'))a.parent=null;
      if(expression(a.parent,ctx)!=='actor')throw new Error('생성 부모에는 actor 참조 또는 null이 필요합니다.');
      if(Object.hasOwn(a,'result')&&definition(a.result,ctx).type!=='actor')throw new Error('생성 결과에는 actor 변수가 필요합니다.');
      const parent=runtimeActor(a.parent,ctx),parentValue=constant(a.parent);
      // A declared input proves capabilities, never a live parent's depth.
      // Its value may be null; actual ancestry is checked by the registry plan.
      let parentDepth=0,ancestor=inputCapabilities.has(parent)?null:parent;
      const parentIDs=new Set();
      while(ancestor){
        if(parentIDs.has(ancestor.id)||++parentDepth>32)throw new Error('부모 계층을 확인하세요.');
        parentIDs.add(ancestor.id);ancestor=ancestor.parentId?actors.get(ancestor.parentId):null;
      }
      for(const [index,node] of a.nodes.entries()){
        keys(node,'prototypeId parentIndex active transform',index?'prototypeId parentIndex':'prototypeId','생성 노드');
        if(!id(node.prototypeId)||!runtimePrototypes.has(node.prototypeId))throw new Error('생성 원본을 찾을 수 없습니다: '+node.prototypeId);
        if(index===0&&Object.hasOwn(node,'parentIndex'))throw new Error('첫 생성 노드에는 parentIndex를 지정할 수 없습니다.');
        if(index>0&&(!Number.isSafeInteger(node.parentIndex)||node.parentIndex<0||node.parentIndex>=a.nodes.length||node.parentIndex===index))throw new Error('생성 부모 인덱스를 확인하세요.');
        if(Object.hasOwn(node,'active'))operand(node.active,{name:'활성',type:'boolean'},ctx);
        if(Object.hasOwn(node,'transform')){
          keys(node.transform,'position rotation scale scale3','','생성 변환');
          for(const [field,nodes] of Object.entries(node.transform)){
            const min=field==='position'?-64:field==='rotation'?-360:field==='scale' ? .2 : .05;
            const max=field==='position'?64:field==='rotation'?360:field==='scale'?4:20;
            if(field!=='scale'&&(!Array.isArray(nodes)||nodes.length!==3))throw new Error('생성 변환에는 XYZ 값 세 개가 필요합니다.');
            for(const [axis,value] of (field==='scale'?[nodes]:nodes).entries()){
              operand(value,{name:'생성 변환',type:'number'},ctx);const c=constant(value);
              if(c)number(c.value,index===0&&field==='position'&&axis===1&&parentValue?.value===null?0:min,index===0&&field==='position'&&axis===1&&parentValue?.value===null?12:max,'생성 변환');
            }
          }
        }
      }
      const depths=new Map([[0,1]]),visiting=new Set();
      function depth(index){
        if(depths.has(index))return depths.get(index);
        if(visiting.has(index))throw new Error('생성 계층에 순환이 있습니다.');
        visiting.add(index);const result=1+depth(a.nodes[index].parentIndex);visiting.delete(index);depths.set(index,result);return result;
      }
      for(let index=0;index<a.nodes.length;index++)if(depth(index)+parentDepth>32)throw new Error('생성 계층 깊이는 32까지입니다.');
    }
    function publicSpawn(a,ctx){
      if(authoring.projectVersion<12)throw new Error('프리팹 생성에는 프로젝트 형식 12가 필요합니다.');
      if(!id(a.prefabId))throw new Error('생성 프리팹 ID를 확인하세요.');
      const target=authoring.prefabs.get(a.prefabId);if(!target)throw new Error('생성 프리팹을 찾을 수 없습니다: '+a.prefabId);
      if(target.inputCount>32)throw new Error('생성 프리팹 입력은 네 종류 합계 32개까지입니다.');
      keys(a.bindings,'actors variables signals portals');
      for(const category of ['actors','variables','signals','portals']){
        const supplied=a.bindings[category],declared=target.source.inputs[category];
        if(!supplied||typeof supplied!=='object'||Array.isArray(supplied)||Object.keys(supplied).length!==declared.length||declared.some(entry=>!Object.hasOwn(supplied,entry.id)))throw new Error('생성 입력 연결이 선언과 다릅니다: '+category);
        for(const entry of declared){
          const binding=supplied[entry.id];
          if(category==='actors')actorValue(binding,ctx,false,false,entry.requires||[],!entry.requires?.length);
          if(category==='variables'){
            if(ctx.project||typeof binding!=='string'||binding.startsWith('local:'))throw new Error('생성 변수 입력에는 호출 문맥의 지속 슬롯이 필요합니다.');
            const slot=definition(binding,ctx);if(slot.type!==entry.type||JSON.stringify(slot.options||[])!==JSON.stringify(entry.options||[]))throw new Error('생성 변수 입력 타입·선택지가 다릅니다.');
          }
          if(category==='signals'){
            if(ctx.project)throw new Error('공용 함수에는 신호 연결을 넣을 수 없습니다.');text(binding,80,'생성 신호');
            if((ctx.signals.get(binding)||'none')!==entry.type)throw new Error('생성 신호 입력 타입이 다릅니다.');
          }
          if(category==='portals'){
            if(ctx.project)throw new Error('공용 함수에는 포탈 연결을 넣을 수 없습니다.');portal(binding);
          }
        }
      }
      const parentExpression=Object.hasOwn(a,'parent')?a.parent:null;
      const activeExpression=Object.hasOwn(a,'active')?a.active:true;
      actorValue(parentExpression,ctx,false,false,[],true);
      operand(activeExpression,{name:'생성 활성',type:'boolean'},ctx);
      if(Object.hasOwn(a,'result')&&definition(a.result,ctx).type!=='actor')throw new Error('생성 결과에는 actor 변수가 필요합니다.');
      const knownParent=runtimeActor(parentExpression,ctx),parentValue=constant(parentExpression);let parentDepth=0,parent=knownParent;const seen=new Set();
      while(parent){if(seen.has(parent.id)||++parentDepth>32)throw new Error('부모 계층을 확인하세요.');seen.add(parent.id);parent=parent.parentId?actors.get(parent.parentId):null;}
      if(parentDepth+target.depth>32)throw new Error('생성 계층 깊이는 32까지입니다.');
      if(Object.hasOwn(a,'transform')){
        keys(a.transform,'position rotation scale scale3','','생성 변환');
        for(const [field,nodes] of Object.entries(a.transform)){
          const min=field==='position'?-64:field==='rotation'?-360:field==='scale'?.2:.05;
          const max=field==='position'?64:field==='rotation'?360:field==='scale'?4:20;
          if(field!=='scale'&&(!Array.isArray(nodes)||nodes.length!==3))throw new Error('생성 변환에는 XYZ 값 세 개가 필요합니다.');
          for(const [axis,node] of (field==='scale'?[nodes]:nodes).entries()){
            operand(node,{name:'생성 변환',type:'number'},ctx);const c=constant(node);
            if(c)number(c.value,field==='position'&&axis===1&&parentValue?.value===null?0:min,field==='position'&&axis===1&&parentValue?.value===null?12:max,'생성 변환');
          }
        }
      }
    }
    function spawnProgram(a,ctx){
      const program=programContext?.programs.get(a.programId);
      if(!program)throw new Error('생성 프로그램을 찾을 수 없습니다: '+a.programId);
      keys(a.bindings,'actors variables signals portals');
      for(const category of ['actors','variables','signals','portals']){
        const supplied=a.bindings[category],declared=program.inputs[category];
        if(!supplied||typeof supplied!=='object'||Array.isArray(supplied)||Object.keys(supplied).length!==declared.length||declared.some(entry=>!Object.hasOwn(supplied,entry.id)))throw new Error('생성 프로그램 입력 연결이 선언과 다릅니다: '+category);
        for(const entry of declared){
          const binding=supplied[entry.id];
          if(category==='actors')actorValue(binding,ctx,false,false,entry.requires||[],!entry.requires?.length);
          if(category==='variables'){
            if(typeof binding!=='string'||binding.startsWith('local:'))throw new Error('프로그램 변수 입력에는 지속 변수 슬롯이 필요합니다.');
            const target=definition(binding,ctx);
            if(target.type!==entry.type||JSON.stringify(target.options||[])!==JSON.stringify(entry.options||[]))throw new Error('프로그램 변수 입력 타입·선택지가 다릅니다.');
          }
          if(category==='signals'){
            if(ctx.project)throw new Error('프로젝트 공용 함수에는 신호 연결을 넣을 수 없습니다.');
            text(binding,80,'신호 연결');
            if(programContext.inputs&&binding.startsWith('binding:')&&!programContext.inputs.signals.some(s=>'binding:'+s.id===binding))throw new Error('선언하지 않은 외부 신호입니다.');
            if((ctx.signals.get(binding)||'none')!==entry.type)throw new Error('프로그램 신호 입력 타입이 다릅니다.');
          }
          if(category==='portals'){
            if(ctx.project)throw new Error('프로젝트 공용 함수에는 포탈 연결을 넣을 수 없습니다.');
            portal(binding);
          }
        }
      }
      const nodes=program.nodes.map((node,index)=>({prototypeId:node.prototypeId,...(index?{parentIndex:node.parentIndex}:{}),...(index===0&&Object.hasOwn(a,'transform')?{transform:a.transform}:{}),...(index===0&&Object.hasOwn(a,'active')?{active:a.active}:{})}));
      const request={nodes,...(Object.hasOwn(a,'parent')?{parent:a.parent}:{}),...(Object.hasOwn(a,'result')?{result:a.result}:{})};
      spawn(request,ctx);a.parent=request.parent;
      if(!Object.hasOwn(a,'active'))a.active=true;
    }
    function portal(value){
      keys(value,'levelId actorId','levelId','포탈');
      if(programContext?.inputs){
        if(Object.hasOwn(value,'actorId')||!programContext.inputs.portals.some(p=>'binding:'+p.id===value.levelId))throw new Error('프로그램 포탈 입력을 확인하세요.');
      }else if(!id(value.levelId)||(Object.hasOwn(value,'actorId')&&!id(value.actorId)))throw new Error('포탈 목적지를 확인하세요.');
    }
    function actions(list,ctx,label){
      let count=0;const iterationVariables=new Set();
      function hasLoopEscapeAction(items){
        for(const action of items||[]){
          if(['wait','startTask','cancelTask','tweenMove','tweenRotate','call','return','portal','win','lose','destroy','active'].includes(action.type))return true;
          if(hasLoopEscapeAction(action.then)||hasLoopEscapeAction(action.else)||hasLoopEscapeAction(action.actions))return true;
        }
        return false;
      }
      function block(items,depth,path){
        if(depth>8)throw new Error('행동 블록 깊이는 8까지입니다.');
        if(!Array.isArray(items)||items.length>(32)||(!items.length&&depth===1))throw new Error('행동은 최상위 1~32개, 갈래 0~32개입니다.');
        let exits=false;
        for(const [index,a] of items.entries()){
          if(++count>128)throw new Error('갈래를 포함한 행동은 128개까지입니다.');
          try {
            if(ctx.project&&['respawn','setRespawnPoint'].includes(a?.type))throw new Error('프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다.');
            const fields={set:'type variable value',add:'type variable value',toggle:'type variable',visible:'type target enabled',collision:'type target enabled',move:'type target value',rotate:'type target value',emit:'type name',message:'type text',win:'type text',lose:'type text',portal:'type levelId actorId',
              ...(ctx.version>=11||runtime&&ctx.version===7?{impulse:'type target value'}:{}),
              ...(ctx.version>=12||runtime&&ctx.version===7?{setVelocity:'type target value'}:{}),
              ...(ctx.version>=13||runtime&&ctx.version===7?{setAngularVelocity:'type target value'}:{}),
              ...(ctx.version>=14||runtime&&ctx.version===7?{applyForce:'type target value'}:{}),
              ...(ctx.version>=15||runtime&&ctx.version===7?{respawn:'type target'}:{}),
              ...(ctx.version>=16||runtime&&ctx.version===7?{setRespawnPoint:'type target'}:{}),
              ...(ctx.version>=17||runtime&&ctx.version===7?{playAudio:'type audioAssetId loop bus',stopAudio:'type'}:{}),
              ...(ctx.version>=18||runtime&&ctx.version===7?{navigate:'type target value'}:{}),
              ...(ctx.version>=7?{destroy:'type target',active:'type target enabled',spawn:runtime?'type nodes parent result':'type prefabId bindings parent active transform result'}:{}),
              ...(runtime&&programContext?{spawnProgram:'type programId bindings parent active transform result'}:{}),
              ...(ctx.version>=6?{wait:'type seconds',startTask:'type name target function arguments scope',cancelTask:'type name target',tweenMove:'type target value seconds easing',tweenRotate:'type target value seconds easing'}:{}),
              ...(ctx.version>=3?{call:'type function arguments result'+(ctx.version>=4?' scope':''),if:'type condition then else',return:'type value'}:{}),
              ...((ctx.version>=8||runtime&&ctx.version===7)?{forEach:'type variable itemVariable indexVariable keyVariable actions'}:{})};
            if(typeof a?.type!=='string'||!Object.hasOwn(fields,a.type))throw new Error('지원하지 않는 행동입니다.');
            if(ctx.project&&['emit','portal'].includes(a.type))throw new Error('프로젝트 공용 함수의 '+a.type+'은 호출하는 레벨에서 처리하세요.');
            if(ctx.project&&['impulse','applyForce','setVelocity','setAngularVelocity'].includes(a.type))throw new Error('물리 제어는 프로젝트 공용 함수에서 사용할 수 없습니다.');
            const required={portal:'type levelId',call:'type function arguments',startTask:'type name target function arguments',return:'type',spawn:runtime?'type nodes':'type prefabId bindings',spawnProgram:'type programId bindings',destroy:'type',forEach:'type variable itemVariable indexVariable actions',playAudio:'type audioAssetId',stopAudio:'type',...(ctx.version>=7?{set:'type variable'}:{})}[a.type]||fields[a.type];
            keys(a,a.type==='emit'&&ctx.version>=2?'type name payload':fields[a.type],required);
            if(ctx.project&&['playAudio','stopAudio'].includes(a.type))throw new Error('프로젝트 공용 함수에서는 레벨 WAV 오디오를 재생하거나 정지할 수 없습니다.');
            if(ctx.project&&a.type==='navigate')throw new Error('경로 이동은 레벨 행동에서만 사용할 수 있습니다.');
            if(a.type==='playAudio'){
              if(!id(a.audioAssetId)||Object.hasOwn(a,'loop')&&typeof a.loop!=='boolean')throw new Error('WAV 오디오 에셋 ID와 반복 여부를 확인하세요.');
              if(Object.hasOwn(a,'bus')&&!['effects','music'].includes(a.bus))throw new Error('오디오 버스는 effects 또는 music이어야 합니다.');
            }
            if(a.type==='spawn'){if(runtime)spawn(a,ctx);else publicSpawn(a,ctx);}
            if(a.type==='spawnProgram')spawnProgram(a,ctx);
            if(a.type==='respawn'){
              if(ctx.version<15&&!(runtime&&ctx.version===7))throw new Error('생성 위치로 되돌리기에는 행동 형식 15가 필요합니다.');
              if(!Object.hasOwn(a,'target'))throw new Error('되돌릴 actor 값이 필요합니다.');
              actorValue(a.target,ctx,false,true);
            }
            if(a.type==='setRespawnPoint'){
              if(ctx.version<16&&!(runtime&&ctx.version===7))throw new Error('리스폰 지점 설정에는 행동 형식 16이 필요합니다.');
              if(!Object.hasOwn(a,'target'))throw new Error('리스폰 지점을 설정할 actor 값이 필요합니다.');
              actorValue(a.target,ctx,false,true);
            }
            if(a.type==='destroy'||a.type==='active'){
              if(!Object.hasOwn(a,'target'))throw new Error('대상 actor 값이 필요합니다.');
              actorValue(a.target,ctx,false,false,[],a.type==='destroy');
              if(a.type==='active')operand(a.enabled,{name:'활성',type:'boolean'},ctx);
            }
            if(['set','add','toggle'].includes(a.type)){
              const v=definition(a.variable,ctx);
              if(a.type==='set'){if(!Object.hasOwn(a,'value'))throw new Error('설정할 값이 필요합니다.');operand(a.value,v,ctx);}
              else if(a.type==='add'){if(v.type!=='number')throw new Error('더하기에는 숫자 변수가 필요합니다.');operand(a.value,v,ctx);}
              else if(v.type!=='boolean')throw new Error('반전에는 불리언 변수가 필요합니다.');
            }
            if(a.type==='navigate'){
              if(ctx.version<18&&!(runtime&&ctx.version===7))throw new Error('경로 이동에는 행동 형식 18이 필요합니다.');
              if(!Object.hasOwn(a,'target')||!Object.hasOwn(a,'value'))throw new Error('경로 이동에는 controller 또는 동적 collider 대상과 월드 XYZ 목적지가 필요합니다.');
              const target=actorValue(a.target,ctx,true);
              if(target&&actorProfile(target.type)?.role!=='controller'&&!target.components?.controller&&target.components?.collider?.kind!=='dynamic')throw new Error('경로 이동 대상에는 controller 또는 동적 collider가 필요합니다.');
              if(!Array.isArray(a.value)||a.value.length!==3)throw new Error('경로 목적지에는 숫자 XYZ 값 세 개가 필요합니다.');
              for(const node of a.value){operand(node,{name:'목적지 XYZ',type:'number'},ctx);const c=constant(node);if(c)number(c.value,-64,64,'목적지 XYZ');}
            }
            if(a.type==='forEach'){
              if(ctx.version<8&&!(runtime&&ctx.version===7))throw new Error('array 순회에는 행동 형식 8이 필요합니다.');
              const source=definition(a.variable,ctx),item=definition(a.itemVariable,ctx),indexVariable=definition(a.indexVariable,ctx);
              if(!['array','map'].includes(source.type)||!source.typeSchema||source.typeSchema.root?.kind!==source.type)throw new Error('순회에는 descriptor가 있는 직접 array/map 변수가 필요합니다.');
              const root=globalThis.VibeValueTypes.descriptor(source.typeSchema),element=source.type==='array'?root.items:root.values;
              const keysToBind=[a.variable,a.itemVariable,a.indexVariable];
              if(source.type==='map'){
                if(typeof a.keyVariable!=='string')throw new Error('map 순회에는 string keyVariable이 필요합니다.');
                const keyVariable=definition(a.keyVariable,ctx);
                if(keyVariable.type!=='string')throw new Error('map 순회 keyVariable은 string이어야 합니다.');
                keysToBind.push(a.keyVariable);
              }else if(Object.hasOwn(a,'keyVariable'))throw new Error('array 순회에는 keyVariable을 지정하지 않습니다.');
              const itemDescriptor=primitive(element?.kind)||element?.kind==='actor'?!item.typeSchema:!!item.typeSchema&&globalThis.VibeValueTypes.sameType(element,item.typeSchema.root);
              if(!element||!primitive(element.kind)&&element.kind!=='actor'&&!['array','map','record'].includes(element.kind)||item.type!==element.kind||!itemDescriptor||indexVariable.type!=='number'||new Set(keysToBind).size!==keysToBind.length)throw new Error('순회 collection의 원소·key·인덱스 변수 타입을 확인하세요.');
              if(keysToBind.some(key=>iterationVariables.has(key)))throw new Error('중첩 순회는 바깥 순회의 collection·key·값·인덱스 변수를 재사용할 수 없습니다.');
              if(hasLoopEscapeAction(a.actions))throw new Error('컬렉션 순회 본문에는 대기·작업 제어·액터 수명 변경·함수 호출·레벨 이동·종료 행동을 넣을 수 없습니다.');
              for(const key of keysToBind)iterationVariables.add(key);
              try {if(block(a.actions,depth+1,path+'['+index+'].actions'))throw new Error('array 순회 본문은 함수 경로를 종료할 수 없습니다.');}
              finally {for(const key of keysToBind)iterationVariables.delete(key);}
            }
            if(['visible','collision','move','rotate','tweenMove','tweenRotate','impulse','applyForce','setVelocity','setAngularVelocity'].includes(a.type)){
              const tween=a.type==='tweenMove'||a.type==='tweenRotate',rotating=a.type==='rotate'||a.type==='tweenRotate';
              const physical=a.type==='impulse'||a.type==='applyForce'||a.type==='setVelocity'||a.type==='setAngularVelocity';
              const collision=a.type==='collision';
              const requirements=tween?['tween']:[];
              const o=ctx.version>=3?actorValue(a.target,ctx,collision,true,requirements):target(a.target);
              if(physical){
                const label=a.type==='impulse'?'충격량':a.type==='applyForce'?'힘 적용':a.type==='setVelocity'?'선속도 설정':'각속도 설정';
                const inputRequirements=inputCapabilities.get(o);
                const parameter=a.target?.kind==='parameter'?ctx.parameters.get(a.target.parameter):null;
                const guaranteed=parameter?parameterCapabilities(parameter):null;
                if(inputRequirements){
                  if(!inputRequirements.has('body')&&!inputRequirements.has('collider'))throw new Error(label+' 입력에는 body 또는 collider 기능 요구가 필요합니다.');
                  if(inputRequirements.has('controller'))throw new Error(label+' 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.');
                }else if(parameter){
                  if(!guaranteed.has('body')&&!guaranteed.has('collider'))throw new Error(label+' 인자에는 body 또는 collider 기능 요구가 필요합니다.');
                  if(guaranteed.has('controller'))throw new Error(label+' 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.');
                }else if(o){
                  const collider=o.components?.collider||o.body;
                  if(!collider||collider.kind!=='dynamic'||o.components?.controller||objectHasRole(o,'controller'))throw new Error(label+' 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.');
                }
              }
              if(['visible','collision'].includes(a.type)){
                if(ctx.version>=3)operand(a.enabled,{name:'켜기',type:'boolean'},ctx);
                else if(typeof a.enabled!=='boolean')throw new Error('켜기는 불리언이어야 합니다.');
                if(collision&&o&&!hasCollision(o))throw new Error('충돌 행동에는 충돌체가 필요합니다.');
              }else{
                const angular=a.type==='setAngularVelocity';
                const min=angular?-720:physical?-100:rotating?-360:-64,max=angular?720:physical?100:rotating?360:64;
                if(ctx.version>=3){
                  if(!Array.isArray(a.value)||a.value.length!==3)throw new Error('XYZ에는 숫자 값 세 개가 필요합니다.');
                  for(const [axis,node] of a.value.entries()){
                    operand(node,{name:'XYZ',type:'number'},ctx);const c=constant(node);
                    const rootHeight=['move','tweenMove'].includes(a.type)&&axis===1&&o&&!o.parentId;
                    if(c)number(c.value,rootHeight?0:min,rootHeight?12:max,'XYZ');
                  }
                }else {vector(a.value,min,max,a.type);if(a.type==='move'&&!o.parentId)number(a.value[1],0,12,'루트 높이');}
              }
            }
            if(a.type==='emit'){
              text(a.name,80,'신호');
              if(programContext?.inputs&&a.name.startsWith('binding:')&&!programContext.inputs.signals.some(s=>'binding:'+s.id===a.name))throw new Error('선언하지 않은 외부 신호입니다.');
              if(signals.has(a.name)){
                if(!Object.hasOwn(a,'payload'))throw new Error('타입 있는 신호에는 payload가 필요합니다.');
                operand(a.payload,{name:a.name,type:signals.get(a.name)},ctx);
              }else if(Object.hasOwn(a,'payload'))throw new Error('payload를 보내려면 신호 타입을 선언하세요.');
            }
            if(['message','win','lose'].includes(a.type)){
              if(ctx.version>=3&&typeof a.text!=='string'){
                operand(a.text,{name:'안내',type:'string'},ctx);const c=constant(a.text);if(c)text(c.value,160,'안내');
              }else text(a.text,240,'안내');
            }
            if(a.type==='portal')portal({levelId:a.levelId,...(Object.hasOwn(a,'actorId')?{actorId:a.actorId}:{})});
            if(['wait','tweenMove','tweenRotate'].includes(a.type)){
              operand(a.seconds,{name:'기간',type:'number'},ctx);const c=constant(a.seconds);if(c)number(c.value,0,600,'기간');
              if(a.type!=='wait'&&!easings.includes(a.easing))throw new Error('보간 방식을 확인하세요.');
            }
            if(a.type==='startTask'||a.type==='cancelTask'){taskName(a.name);actorValue(a.target,ctx,false,true);}
            if(a.type==='call'||a.type==='startTask'){
              if(Object.hasOwn(a,'scope')&&a.scope!=='project')throw new Error('함수 scope는 project만 명시할 수 있습니다. 레벨 함수는 생략하세요.');
              if(ctx.project&&a.scope!=='project')throw new Error('프로젝트 공용 함수에서는 scope:project로 공용 함수를 호출하세요.');
              const registry=a.scope==='project'?shared:functions;
              const f=registry.get(a.function);if(!f)throw new Error('함수를 찾을 수 없습니다: '+(ctx.version>=4?(a.scope==='project'?'project:':'level:'):'')+a.function);
              if(a.type==='startTask'&&f.returnType!=='void')throw new Error('작업 시작에는 void 함수가 필요합니다.');
              if(!Array.isArray(a.arguments)||a.arguments.length!==f.parameters.length)throw new Error('함수 인자 개수를 확인하세요.');
              const supplied=new Map();
              for(const arg of a.arguments){keys(arg,'parameter value',ctx.version>=7?'parameter':'parameter value');if(!Object.hasOwn(arg,'value')||!id(arg.parameter)||supplied.has(arg.parameter)||!f.parameters.some(p=>p.id===arg.parameter))throw new Error('함수 인자 중복·참조를 확인하세요.');supplied.set(arg.parameter,arg.value);}
              for(const p of f.parameters){if(!supplied.has(p.id))throw new Error('함수 인자가 누락되었습니다.');if(p.type==='actor')actorValue(supplied.get(p.id),ctx,p.requiresCollision,false,p.requires,ctx.version>=7&&!p.requiresCollision&&!p.requires?.length);else operand(supplied.get(p.id),p,ctx);}
              if(Object.hasOwn(a,'result')){const result=definition(a.result,ctx);if(f.returnType==='void'||result.type!==f.returnType||JSON.stringify(result.typeSchema??null)!==JSON.stringify(f.returnSchema??null))throw new Error('함수 결과 변수의 타입과 descriptor를 확인하세요.');}
            }
            if(a.type==='if'){
              operand(a.condition,{name:'분기',type:'boolean'},ctx);
              const yes=block(a.then,depth+1,path+'['+index+'].then'),no=block(a.else,depth+1,path+'['+index+'].else');
              exits=exits||(yes&&no);
            }
            if(a.type==='return'){
              if(!ctx.fn)throw new Error('return은 함수 안에서만 사용할 수 있습니다.');
              if(ctx.fn.returnType==='void'){if(Object.hasOwn(a,'value'))throw new Error('void 함수는 반환값을 가질 수 없습니다.');}
              else {if(!Object.hasOwn(a,'value'))throw new Error('함수 반환값이 필요합니다.');operand(a.value,{name:'반환값',type:ctx.fn.returnType,typeSchema:ctx.fn.returnSchema},ctx);}
              exits=true;
            }
            if(ctx.version>=3&&['portal','win','lose'].includes(a.type))exits=true;
          }catch(error){throw new Error(path+'['+index+']: '+error.message);}
        }
        return exits;
      }
      return block(list,1,label+'.actions');
    }
    for(const f of functions.values()){
      const returns=actions(f.actions,context(undefined,f),'함수 '+(input.version>=4?'level:':'')+f.id);
      if(f.returnType!=='void'&&!returns)throw new Error('함수 '+(input.version>=4?'level:':'')+f.id+'의 모든 정상 경로에 반환값이 필요합니다.');
    }
    for(const f of shared.values()){
      const returns=actions(f.actions,context(undefined,f,true),'함수 project:'+f.id);
      if(f.returnType!=='void'&&!returns)throw new Error('함수 project:'+f.id+'의 모든 정상 경로에 반환값이 필요합니다.');
    }
    const machineRules=input.version>=9?stateMachineRules(input.stateMachines,definitions):[];
    if(machineRules.length+input.rules.length>128)throw new Error('상태 머신 전개 후 규칙은 128개까지입니다.');
    const checkedRules=[...machineRules,...input.rules].map(r=>{
      keys(r,'id name event conditions actions once');if(!id(r.id)||ruleIDs.has(r.id)||input.version>=9&&!machineRules.includes(r)&&r.id.startsWith('fsm_'))throw new Error('규칙 ID는 고유해야 하며 fsm_ 접두사는 예약되어 있습니다.');ruleIDs.add(r.id);text(r.name,80,'규칙 이름');
      if(typeof r.once!=='boolean'||!Array.isArray(r.conditions)||r.conditions.length>16)throw new Error('규칙의 조건·한 번 실행 값을 확인하세요.');
      const e=r.event,type=e?.type,ctx=context(e);
      const eventFields={start:'type',update:'type',enter:'type source',exit:'type source',interact:'type source',contactBegin:'type source',contactEnd:'type source',timer:'type seconds',change:'type variable',signal:'type name'};
      if(typeof type!=='string'||!Object.hasOwn(eventFields,type))throw new Error('지원하지 않는 이벤트입니다.');keys(e,eventFields[type]);
      if(type==='update'&&ctx.version<14&&!(runtime&&ctx.version===7))throw new Error('물리 업데이트 이벤트에는 행동 형식 14가 필요합니다.');
      if(['enter','exit','interact'].includes(type)&&!target(e.source).components?.trigger)throw new Error('감지 이벤트에는 trigger 컴포넌트가 필요합니다.');
      if(['contactBegin','contactEnd'].includes(type)&&!hasCollision(target(e.source)))throw new Error('접촉 이벤트에는 충돌체가 필요합니다.');
      if(programContext?.inputs&&type==='signal'&&typeof e.name==='string'&&e.name.startsWith('binding:')&&!programContext.inputs.signals.some(s=>'binding:'+s.id===e.name))throw new Error('선언하지 않은 외부 신호입니다.');
      if(type==='timer')number(e.seconds,.05,600,'타이머');if(type==='change')definition(e.variable,ctx);if(type==='signal')text(e.name,80,'신호');
      for(const c of r.conditions){keys(c,'variable op value',ctx.version>=7?'variable op':'variable op value');if(!Object.hasOwn(c,'value'))throw new Error('조건 비교값이 필요합니다.');const v=definition(c.variable,ctx);operand(c.value,v,ctx);if(!['eq','ne','lt','lte','gt','gte'].includes(c.op)||(!['eq','ne'].includes(c.op)&&(v.type!=='number'||v.typeSchema)))throw new Error('조건 비교 연산을 확인하세요.');}
      actions(r.actions,ctx,'규칙 '+r.id);
      return JSON.parse(JSON.stringify(r));
    });
    const rules=checkedRules.slice(machineRules.length);
    return {version:input.version,variables,...(input.version>=2?{signals:JSON.parse(JSON.stringify(input.signals))}:{}),...(input.version>=3?{functions:JSON.parse(JSON.stringify(input.functions))}:{}),...(input.version>=9?{stateMachines:JSON.parse(JSON.stringify(input.stateMachines))}:{}),rules};
  }
  function strictJSON(value){
    const active=new Set();
    function json(value,depth=0){
      if(depth>64)throw new Error('실행 행동 자료의 깊이를 확인하세요.');
      if(value===null||typeof value==='boolean'||typeof value==='string')return;
      if(typeof value==='number'){if(!Number.isFinite(value))throw new Error('실행 행동 숫자는 유한해야 합니다.');return;}
      if(!value||typeof value!=='object'||active.has(value))throw new Error('실행 행동은 순환 없는 JSON 자료여야 합니다.');
      active.add(value);
      if(Array.isArray(value)){
        for(let index=0;index<value.length;index++){
          if(!Object.hasOwn(value,index))throw new Error('실행 행동 배열에 빈 요소가 있습니다.');
          json(value[index],depth+1);
        }
        if(Object.keys(value).length!==value.length)throw new Error('실행 행동 배열에 추가 속성이 있습니다.');
      }else {
        if(Object.getPrototypeOf(value)!==Object.prototype&&Object.getPrototypeOf(value)!==null)throw new Error('실행 행동에는 JSON 객체가 필요합니다.');
        for(const key of Object.keys(value))json(value[key],depth+1);
      }
      active.delete(value);
    }
    json(value);
  }
  function logic(input,objects,projectFunctions=[],options={}){
    const authoring=authoringCatalog(options,input?.version>=8?13:input?.version===7?12:10);
    if(input?.version===7&&authoring.projectVersion<12)throw new Error('공개 행동 7에는 작성 프로젝트 형식 12가 필요합니다.');
    if(input?.version===8&&authoring.projectVersion<13)throw new Error('복합 변수 행동 8에는 작성 프로젝트 형식 13이 필요합니다.');
    if(input?.version===9&&authoring.projectVersion<13)throw new Error('상태 머신 행동 9에는 작성 프로젝트 형식 13이 필요합니다.');
    if(input?.version===10&&authoring.projectVersion<13)throw new Error('형상 겹침 행동 10에는 작성 프로젝트 형식 13이 필요합니다.');
    if(input?.version===11&&authoring.projectVersion<13)throw new Error('물리 충격량 행동 11에는 작성 프로젝트 형식 13이 필요합니다.');
    if(input?.version===12&&authoring.projectVersion<13)throw new Error('월드 선속도 설정 행동 12에는 작성 프로젝트 형식 13이 필요합니다.');
    if((input?.version===13||input?.version===14||input?.version===15||input?.version===16)&&authoring.projectVersion<13)throw new Error('행동 형식 13 이상에는 작성 프로젝트 형식 13이 필요합니다.');
    if(input?.version===17&&authoring.projectVersion<23)throw new Error('게임 오디오 행동 17에는 작성 프로젝트 형식 23이 필요합니다.');
    if(input?.version===18&&authoring.projectVersion<34)throw new Error('경로 이동 행동 18에는 작성 프로젝트 형식 34가 필요합니다.');
    if(input?.version>=7||authoring.projectVersion>=12){strictJSON(input);strictJSON(projectFunctions);input=JSON.parse(JSON.stringify(input));projectFunctions=JSON.parse(JSON.stringify(projectFunctions));}
    return validateLogic(input,objects,projectFunctions,{kind:'public',authoring});
  }
  function runtimeLogic(input,objects,projectFunctions=[],prototypes=[],programContext=null){
    // This is a separate, explicit compiled boundary. Public logic/project
    // validation selects a different dialect even when both use version 7.
    strictJSON(input);strictJSON(projectFunctions);
    if(jsonBytes({logic:input,projectFunctions})>4*1024*1024)throw new Error('실행 행동은 JSON UTF-8 4 MiB까지입니다.');
    if(!Array.isArray(objects)||objects.length>256)throw new Error('실행 액터는 256개까지입니다.');
    const ids=new Set();
    for(const object of objects){if(!id(object?.id)||ids.has(object.id))throw new Error('실행 액터 ID를 확인하세요.');ids.add(object.id);}
    if(!Array.isArray(prototypes)||prototypes.length>4352)throw new Error('생성 원본은 4,352개까지입니다.');
    const catalog=new Map();
    for(const prototype of prototypes){
      if(!id(prototype?.id)||catalog.has(prototype.id))throw new Error('생성 원본 ID를 확인하세요.');
      catalog.set(prototype.id,prototype);
    }
    const program=JSON.parse(JSON.stringify({logic:input,projectFunctions}));
    return {logic:validateLogic(program.logic,objects,program.projectFunctions,{kind:'runtime',prototypes:catalog},programContext),projectFunctions:program.projectFunctions};
  }
  function jsonBytes(value){return new TextEncoder().encode(JSON.stringify(value)).length;}
  function projectFunctions(list,version=10,options={}){
    // Check the complete central library even when no level declares behavior or calls it.
    if(version<10&&usesTimeline(list))throw new Error('대기·작업·보간에는 프로젝트 형식 10이 필요합니다.');
    if(version<9&&usesProperties(list))throw new Error('액터 속성과 기능 요구에는 프로젝트 형식 9가 필요합니다.');
    logic({version:6,variables:[],signals:[],functions:[],rules:[]},[],list,{...options,projectVersion:version});
    return JSON.parse(JSON.stringify(list));
  }
  function walkActions(logic,visit){
    function block(actions){for(const action of actions){visit(action);if(action.type==='if'){block(action.then);block(action.else);}if(action.type==='forEach')block(action.actions);}}
    for(const rule of logic?.rules||[])block(rule.actions);
    for(const fn of logic?.functions||[])block(fn.actions);
    for(const machine of logic?.stateMachines||[]){for(const state of machine.states||[]){block(state.onEnter||[]);block(state.onExit||[]);}for(const transition of machine.transitions||[])block(transition.actions||[]);}
  }
  globalThis.VibeComponents={components,logic,runtimeLogic,lowerStateMachines,projectFunctions,authoringCatalog,jsonBytes,ref,value,scalar,expression,hasCollision,walkActions,properties,propertyByID,actorProfiles,actorProfile,actorProfileForRole,profileForRole,actorHasRole,objectHasRole,actorRenderShapes,actorRequirements,builtinModePresets,modePresetFor,capabilities,parameterCapabilities,parameterCollision,usesProperties,usesTimeline,canTween,timelineActions,easings};
})();
