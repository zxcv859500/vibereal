/* Private active-visit preparation only. This is not a slot format, IPC purpose,
 * native resource swap or authority to execute source supplied by a checkpoint. */
(() => {
  'use strict';
  const MAGIC='VIBE-WORLD-CHECKPOINT/1\n',names=['metadata','identity','simulation','physics','behavior','ui'];
  const limits=Object.freeze({aggregateBytes:16*1024*1024,metadata:64*1024,identity:4*1024*1024,simulation:2*1024*1024,physics:4*1024*1024,behavior:4*1024*1024,ui:1024*1024,framing:128});
  const CANNON_SHA='54e8b646e97daef2cff3c7af99fcd0fe768dc74e7d46498f68a869c7dc9dc906',candidates=new WeakMap();
  const own=(o,k)=>Object.hasOwn(o,k);
  function fail(message){throw new Error('전체 세계 후보: '+message);}
  function fields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('소유한 평문 객체가 필요합니다.');
    const keys=Reflect.ownKeys(value);if(required.some(k=>!own(value,k))||keys.some(k=>typeof k!=='string'||!required.includes(k)&&!optional.includes(k)))fail('필수/알 수 없는 속성을 확인하세요.');
    for(const key of keys){const descriptor=Object.getOwnPropertyDescriptor(value,key);if(!descriptor.enumerable||!own(descriptor,'value'))fail('소유한 enumerable data 속성이 필요합니다.');}
  }
  function id(value){if(typeof value!=='string'||!/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(value))fail('ID 형식을 확인하세요.');return value;}
  function hash(value){if(typeof value!=='string'||!/^[0-9a-f]{64}(?![\s\S])/.test(value))fail('SHA-256 원본 지문이 필요합니다.');return value;}
  function codec(){const value=globalThis.VibeCheckpointCodec;if(!value?.reserveFramingBytes)fail('전체 예산 codec이 먼저 준비되어야 합니다.');return value;}
  function budgetFor(value){const c=codec();return value===undefined?c.createBudget():value;}
  function header(value){
    fields(value,['version','contentHash','catalogHash','levelId','sourceSession','simulationABI','physicsABI','behaviorABI','uiABI','cannonSHA256','hasUI']);
    if(value.version!==1||value.simulationABI!==1||![1,2].includes(value.physicsABI)||value.behaviorABI!==1||value.uiABI!==1||value.cannonSHA256!==CANNON_SHA||typeof value.hasUI!=='boolean')fail('지원하지 않는 실행 ABI입니다.');
    hash(value.contentHash);hash(value.catalogHash);id(value.levelId);id(value.sourceSession);return value;
  }
  function assemble(parts,budget){
    const c=codec();let framing=MAGIC.length,total=framing;
    for(const name of names){const text=parts[name];if(typeof text!=='string'||text.length>limits[name]||(name!=='ui'&&!text.length)||/[^\x00-\x7f]/.test(text))fail('ASCII 구성 요소 한도를 확인하세요.');const count=String(text.length).length+2;framing+=count;total+=count+text.length;}
    if(total>limits.aggregateBytes||framing>limits.framing)fail('전체 세계 자료 한도를 초과했습니다.');c.reserveFramingBytes(budget,framing);
    return MAGIC+names.map(name=>String(parts[name].length)+':'+parts[name]+'\n').join('');
  }
  function split(text,budget){
    if(typeof text!=='string'||text.length>limits.aggregateBytes||!text.startsWith(MAGIC)||/[^\x00-\x7f]/.test(text))fail('한도 안의 ASCII 전체 자료가 필요합니다.');
    const c=codec();if(text.length>c.getBudget(budget).remainingBytes)fail('남은 전체 예산보다 자료가 큽니다.');const ranges=[];let at=MAGIC.length,framing=at;
    for(const name of names){
      const colon=text.indexOf(':',at);if(colon<at||colon-at<1||colon-at>7)fail('구성 요소 길이를 확인하세요.');
      const decimal=text.slice(at,colon);if(!/^(0|[1-9][0-9]*)(?![\s\S])/.test(decimal))fail('표준 십진 길이가 필요합니다.');
      const length=Number(decimal),start=colon+1,end=start+length;
      if(length>limits[name]||(name!=='ui'&&length===0)||end>=text.length||text[end]!=='\n')fail('구성 요소 범위가 다릅니다.');
      ranges.push([name,start,end]);framing+=decimal.length+2;at=end+1;
    }
    if(at!==text.length||framing>limits.framing)fail('전체 자료의 끝/프레임이 다릅니다.');
    // All section ranges are bounded before allocating a section string.
    c.reserveFramingBytes(budget,framing);return Object.fromEntries(ranges.map(([name,start,end])=>[name,text.slice(start,end)]));
  }
  const migrationVariableKey=/^(?:game|level):[A-Za-z0-9_-]{1,64}(?![\s\S])|^entity:[A-Za-z0-9_-]{1,64}:[A-Za-z0-9_-]{1,64}(?![\s\S])/;
  function migrationPath(plan,from,to){
    fields(plan,['steps']);if(!Array.isArray(plan.steps)||plan.steps.length<1||plan.steps.length>256||!Number.isInteger(from)||!Number.isInteger(to)||from<1||to<=from)fail('게임 데이터 변환 경로를 확인하세요.');
    const path=[];let current=from;
    for(const step of plan.steps){
      fields(step,['fromVersion','toVersion','variableRenames','variableDefaults','enumMappings','levelFallbacks','continuationPolicy']);
      if(!Number.isInteger(step.fromVersion)||!Number.isInteger(step.toVersion)||step.fromVersion<1||step.toVersion!==step.fromVersion+1||!Array.isArray(step.variableRenames)||!Array.isArray(step.variableDefaults)||!Array.isArray(step.enumMappings)||!Array.isArray(step.levelFallbacks)||!['preserve-compatible','cancel-pending-actions'].includes(step.continuationPolicy))fail('게임 데이터 변환 단계가 올바르지 않습니다.');
      if(step.fromVersion!==current)continue;
      if(path.length>=256)fail('게임 데이터 변환 단계 한도를 초과했습니다.');
      for(const list of [step.variableRenames,step.variableDefaults,step.enumMappings,step.levelFallbacks])if(list.length>128)fail('게임 데이터 변환 작업 한도를 초과했습니다.');
      path.push(step);current=step.toVersion;if(current===to)return path;if(current>to)break;
    }
    fail('게임 데이터 변환 경로가 끊겼거나 목표 버전에 도달하지 못했습니다.');
  }
  function migrationRenameKey(key,path){
    if(typeof key!=='string'||!migrationVariableKey.test(key))return key;
    for(const step of path)for(const rename of step.variableRenames){fields(rename,['from','to']);if(key===rename.from)key=rename.to;}
    return key;
  }
  function migrationClone(value,maxBytes){const c=codec();return c.decode(c.encode(value,{maxBytes}),{maxBytes});}
  function migrateLevelID(levelId,path){
    let next=levelId;
    for(const step of path)for(const fallback of step.levelFallbacks){fields(fallback,['from','to']);if(next===fallback.from)next=fallback.to;}
    return next;
  }
  function migrateCheckpointLevelIDs(value,path,depth=0){
    if(depth>64)fail('레벨 참조 변환 깊이가 너무 깊습니다.');
    if(value===null||typeof value!=='object')return;
    if(Array.isArray(value)){for(const child of value)migrateCheckpointLevelIDs(child,path,depth+1);return;}
    if(![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('레벨 참조 변환에는 JSON 객체가 필요합니다.');
    for(const key of Object.keys(value)){
      const descriptor=Object.getOwnPropertyDescriptor(value,key);
      if(!descriptor?.enumerable||!own(descriptor,'value'))fail('레벨 참조 변환에는 JSON data 속성이 필요합니다.');
      if(key==='levelId'&&typeof descriptor.value==='string')value[key]=migrateLevelID(descriptor.value,path);
      else migrateCheckpointLevelIDs(descriptor.value,path,depth+1);
    }
  }
  function migrateVariableMap(values,path,defaultsAllowed){
    if(!values||typeof values!=='object'||Array.isArray(values)||![Object.prototype,null].includes(Object.getPrototypeOf(values)))fail('저장 변수 값 객체가 필요합니다.');
    for(const step of path){
      for(const rename of step.variableRenames){if(!own(values,rename.from))continue;if(own(values,rename.to))fail('변수 이름 변환 대상이 이미 존재합니다.');values[rename.to]=values[rename.from];delete values[rename.from];}
      for(const value of step.variableDefaults){fields(value,['key','value']);if(defaultsAllowed.has(value.key)&&!own(values,value.key))values[value.key]=migrationClone(value.value,64*1024);}
      for(const mapping of step.enumMappings){fields(mapping,['key','values']);if(!own(values,mapping.key))continue;if(typeof values[mapping.key]!=='string')fail('열거값 변환에는 문자열 변수가 필요합니다.');for(const value of mapping.values){fields(value,['from','to']);if(values[mapping.key]===value.from){values[mapping.key]=value.to;break;}}}
    }
  }
  function migrateEvent(event,path){
    if(event.type!=='change')return;
    if(typeof event.variable!=='string'||!event.address||typeof event.address.key!=='string')fail('변수 변경 이벤트 주소가 없습니다.');
    let key=event.variable;
    for(const step of path){
      for(const rename of step.variableRenames)if(key===rename.from)key=rename.to;
      for(const mapping of step.enumMappings)if(mapping.key===key){for(const value of mapping.values){if(event.old===value.from)event.old=value.to;if(event.new===value.from)event.new=value.to;}}
    }
    event.variable=key;event.address.key=key;
  }
  function rewriteActionVariables(value,path){
    if(Array.isArray(value)){for(const child of value)rewriteActionVariables(child,path);return;}
    if(!value||typeof value!=='object'||![Object.prototype,null].includes(Object.getPrototypeOf(value)))return;
    for(const key of Object.keys(value)){
      if(['variable','itemVariable','indexVariable'].includes(key)&&typeof value[key]==='string')value[key]=migrationRenameKey(value[key],path);
      else rewriteActionVariables(value[key],path);
    }
  }
  function migrateCheckpointParts(parts,options){
    const c=codec(),path=migrationPath(options.migrationPlan,options.fromDataVersion,options.toDataVersion),savedMeta=header(c.decode(parts.metadata,{maxBytes:limits.metadata})),identity=c.decode(parts.identity,{maxBytes:limits.identity});
    const simulation=c.decode(parts.simulation,{maxBytes:limits.simulation}),physics=c.decode(parts.physics,{maxBytes:limits.physics});
    fields(identity,['version','contentHash','levels']);if(identity.version!==1||identity.contentHash!==savedMeta.contentHash||!Array.isArray(identity.levels)||identity.levels.length<1||identity.levels.length>256)fail('원본 저장 identity를 확인하세요.');
    const hasLevelFallbacks=path.some(step=>step.levelFallbacks.length>0),behavior=c.decode(parts.behavior,{maxBytes:limits.behavior}),uiData=parts.ui.length?c.decode(parts.ui,{maxBytes:limits.ui}):null;
    if(hasLevelFallbacks){
      migrateCheckpointLevelIDs(savedMeta,path);migrateCheckpointLevelIDs(identity,path);
      migrateCheckpointLevelIDs(simulation,path);migrateCheckpointLevelIDs(physics,path);
      migrateCheckpointLevelIDs(behavior,path);if(uiData)migrateCheckpointLevelIDs(uiData,path);
    }
    for(const saved of identity.levels){
      fields(saved,['levelId','catalogHash','registry','history']);const nextLevel=saved.levelId;
      if(saved.registry?.levelId!==nextLevel||saved.history?.levelId!==nextLevel)fail('변환된 identity·등록부·생성 이력의 레벨이 다릅니다.');
      const catalogHash=globalThis.VibeCheckpointIdentity.currentCatalogHash(options.basis,nextLevel);if(!catalogHash)fail('저장 레벨을 현재 checkpoint 기준에 연결할 수 없습니다.');
      saved.catalogHash=catalogHash;saved.registry.levelId=nextLevel;saved.history.levelId=nextLevel;
    }
    if(identity.levels[0].levelId!==savedMeta.levelId)fail('저장 metadata와 활성 checkpoint identity가 다릅니다.');
    const activeCatalogHash=globalThis.VibeCheckpointIdentity.currentCatalogHash(options.basis,identity.levels[0].levelId);if(!activeCatalogHash)fail('활성 레벨을 현재 checkpoint 기준에 연결할 수 없습니다.');
    fields(behavior,['version','source','clocks','state','instances','frames','events','flows','retainedFlowIds','named','channels','queue','timerTimes','previous']);
    const logic=options.source.logic||{variables:[]},worldKeys=new Set((logic.variables||[]).map(variable=>VibeComponents.ref(variable))),programs=options.context?.programs||[];
    migrateVariableMap(behavior.state.variables,path,worldKeys);
    for(const instance of behavior.instances){
      const program=programs.find(value=>value.id===instance.programId),keys=new Set((program?.logic?.variables||[]).map(variable=>VibeComponents.ref(variable)));
      migrateVariableMap(instance.variables,path,keys);
      for(const address of Object.values(instance.bindings?.variables||{}))if(address&&typeof address.key==='string')address.key=migrationRenameKey(address.key,path);
    }
    let cancelPending=false;for(const step of path)if(step.continuationPolicy==='cancel-pending-actions')cancelPending=true;
    if(cancelPending){behavior.frames=[];behavior.events=[];behavior.flows=[];behavior.retainedFlowIds=[];behavior.named=[];behavior.channels=[];behavior.queue=[];}
    else{
      for(const event of behavior.events)migrateEvent(event,path);for(const event of behavior.queue)migrateEvent(event,path);
      for(const flow of behavior.flows){rewriteActionVariables(flow.root,path);rewriteActionVariables(flow.current,path);for(const entry of flow.stack||[])rewriteActionVariables(entry.body,path);}
      for(const frame of behavior.frames)rewriteActionVariables(frame.body,path);
    }
    if(uiData){fields(uiData,['version','levelId','sourceVisitEpoch','phase','worldStarted','gameState','held'],['activePauseScreenId']);migrateVariableMap(uiData.gameState,path,new Set([...worldKeys].filter(key=>key.startsWith('game:'))));}
    const currentContentHash=globalThis.VibeCheckpointIdentity.currentContentHash(options.basis);
    identity.contentHash=currentContentHash;savedMeta.contentHash=currentContentHash;savedMeta.catalogHash=activeCatalogHash;behavior.source.contentHash=currentContentHash;behavior.source.catalogHash=activeCatalogHash;
    try{parts.metadata=c.encode(savedMeta,{maxBytes:limits.metadata});}catch(error){fail('마이그레이션 metadata 인코딩에 실패했습니다: '+error.message);}
    try{parts.identity=c.encode(identity,{maxBytes:limits.identity});}catch(error){fail('마이그레이션 identity 인코딩에 실패했습니다: '+error.message);}
    try{parts.simulation=c.encode(simulation,{maxBytes:limits.simulation});}catch(error){fail('마이그레이션 simulation 인코딩에 실패했습니다: '+error.message);}
    try{parts.physics=c.encode(physics,{maxBytes:limits.physics});}catch(error){fail('마이그레이션 physics 인코딩에 실패했습니다: '+error.message);}
    try{parts.behavior=c.encode(behavior,{maxBytes:limits.behavior});}catch(error){fail('마이그레이션 behavior 인코딩에 실패했습니다: '+error.message);}
    if(uiData)try{parts.ui=c.encode(uiData,{maxBytes:limits.ui});}catch(error){fail('마이그레이션 UI 인코딩에 실패했습니다: '+error.message);}
    // The caller already validated the aggregate source bundle. Each changed
    // section is re-encoded under its own hard limit and is charged by the
    // normal restore preparation immediately after this function returns.
    return parts;
  }
  function capture(options){
    fields(options,['world','contentHash','catalogHash'],['runtime','identityLevels','budget']);const sim=globalThis.VibeSimulation,ui=globalThis.VibeGameUIRuntime;
    if(!sim?.isCheckpointWorld(options.world))fail('실제 살아 있는 실행 세계가 필요합니다.');
    const runtime=options.runtime??null;if(runtime&&(!ui?.checkpointWorld||ui.checkpointWorld(runtime)!==options.world))fail('UI와 세계 소유자가 다릅니다.');
    hash(options.contentHash);hash(options.catalogHash);const c=codec(),budget=budgetFor(options.budget);
    return c.transaction(budget,()=>{
      // Additional provenance is JSON data, not an adapter. The uncharged
      // bounded round trip owns it before any iterator/field is read. Only the
      // final combined identity section debits the shared aggregate budget.
      const additional=options.identityLevels===undefined?[]:c.decode(c.encode(options.identityLevels,{maxBytes:limits.identity}),{maxBytes:limits.identity});
      const saved=options.world.captureCheckpoint({contentHash:options.contentHash,catalogHash:options.catalogHash,budget}),active=saved.identityLevel;
      if(!Array.isArray(additional)||additional.length>255)fail('추가 레벨 identity 목록을 확인하세요.');
      const levels=[active,...additional],seen=new Set();for(const level of levels){
        fields(level,['levelId','catalogHash','registry','history']);id(level.levelId);hash(level.catalogHash);if(seen.has(level.levelId))fail('활성/추가 레벨이 중복되었습니다.');seen.add(level.levelId);
        if(level.registry?.session!==active.registry.session||level.registry?.levelId!==level.levelId||level.history?.session!==active.registry.session||level.history?.levelId!==level.levelId||level.history?.nextGeneration!==level.registry.nextGeneration||level.history?.version!==1||level.history?.initialNextGeneration!==1||level.history?.complete!==true||level.history?.omittedFromGeneration!==null)fail('모든 생성 이력은 같은 실행의 완전한 등록부와 짝이어야 합니다.');
      }
      const meta=header({version:1,contentHash:options.contentHash,catalogHash:options.catalogHash,levelId:active.levelId,sourceSession:active.registry.session,simulationABI:1,physicsABI:2,behaviorABI:1,uiABI:1,cannonSHA256:CANNON_SHA,hasUI:runtime!==null});
      return assemble({metadata:c.encode(meta,{budget,maxBytes:limits.metadata}),identity:c.encode({version:1,contentHash:meta.contentHash,levels},{budget,maxBytes:limits.identity}),simulation:saved.simulation,physics:saved.physics,behavior:saved.behavior,ui:runtime?runtime.captureCheckpoint({budget}):''},budget);
    });
  }
  function prepare(options){
    fields(options,['checkpoint','source','context','basis','declarations','targetSession','portalCatalog'],['colliders','projectFunctions','ui','debugger','budget','migrationPlan','fromDataVersion','toDataVersion']);
    const c=codec(),budget=budgetFor(options.budget),sim=globalThis.VibeSimulation,ui=globalThis.VibeGameUIRuntime;
    let simulationToken=null,uiToken=null;
    try{return c.transaction(budget,()=>{
      let parts=split(options.checkpoint,budget),meta=header(c.decode(parts.metadata,{budget,maxBytes:limits.metadata}));
      const hasMigration=own(options,'migrationPlan');
      if(hasMigration!==own(options,'fromDataVersion')||hasMigration!==own(options,'toDataVersion'))fail('게임 데이터 변환 버전 정보가 불완전합니다.');
      if(hasMigration){
        parts=migrateCheckpointParts(parts,options);
        meta=header(c.decode(parts.metadata,{budget,maxBytes:limits.metadata}));
      }
      if(meta.hasUI!==(parts.ui.length>0)||meta.hasUI!==(options.ui!==undefined&&options.ui!==null))fail('UI 구성 여부가 다릅니다.');
      const captureIdentity=c.decode(parts.identity,{budget,maxBytes:limits.identity});
      const identity=globalThis.VibeCheckpointIdentity.prepareCaptured(options.basis,captureIdentity,options.targetSession);
      if(identity.sourceSession!==meta.sourceSession||identity.projection.contentHash!==meta.contentHash||options.context?.config?.session!==options.targetSession||options.context?.config?.levelId!==meta.levelId)fail('원본/대상 세계 연결이 다릅니다.');
      const level=identity.projection.levels.find(value=>value.levelId===meta.levelId),active=captureIdentity.levels.find(value=>value.levelId===meta.levelId);
      if(!level||!active||level.catalogHash!==meta.catalogHash||captureIdentity.levels[0]!==active)fail('활성 레벨/catalog이 다릅니다.');
      let sourceToken=null,uiActions;
      if(meta.hasUI){fields(options.ui,['config','owner']);if(options.ui.config?.levelId!==meta.levelId)fail('UI 원본 레벨이 다릅니다.');sourceToken=ui.prepareCheckpointSource(options.ui.config,actions=>sim.validateCheckpointActions({source:options.source,projectFunctions:options.projectFunctions||[],context:options.context},actions));uiActions=ui.checkpointSourceActions(sourceToken);}
      simulationToken=sim.prepareCheckpoint({source:options.source,colliders:options.colliders||[],projectFunctions:options.projectFunctions||[],context:options.context,identity,declarations:options.declarations,portalCatalog:options.portalCatalog,uiActions,debugger:options.debugger,simulation:parts.simulation,physics:parts.physics,behavior:parts.behavior,history:active.history,contentHash:meta.contentHash,catalogHash:meta.catalogHash,budget});
      const world=sim.checkpointWorld(simulationToken);let preview=null,inputBaseline;
      if(meta.hasUI)uiToken=ui.prepareCheckpoint({source:sourceToken,world,checkpoint:parts.ui,owner:options.ui.owner,budget});
      else{preview=world.preview();inputBaseline=world.checkpointInputBaseline();}
      const token=Object.freeze(Object.create(null));candidates.set(token,{status:'prepared',simulationToken,uiToken,preview,inputBaseline});return token;
    });}catch(error){if(uiToken)ui?.disposeCheckpoint(uiToken);if(simulationToken)sim?.disposeCheckpoint(simulationToken);throw error;}
  }
  function consumeCandidate(token){
    const value=candidates.get(token);if(!value||value.status!=='prepared')fail('한 번 소비할 비공개 전체 후보가 필요합니다.');
    const sim=globalThis.VibeSimulation,ui=globalThis.VibeGameUIRuntime;
    // Neither operation performs gameplay; both were fully checked at prepare.
    const readyUI=value.uiToken?ui.consumeCheckpoint(value.uiToken):null;
    const world=sim.activateCheckpoint(value.simulationToken);candidates.delete(token);
    return {world,runtime:readyUI?.runtime||null,preview:readyUI?readyUI.preview:value.preview,inputBaseline:readyUI?readyUI.inputBaseline:value.inputBaseline};
  }
  function disposeCandidate(token){
    const value=candidates.get(token);if(!value||value.status!=='prepared')return false;candidates.delete(token);
    if(value.uiToken)globalThis.VibeGameUIRuntime.disposeCheckpoint(value.uiToken);globalThis.VibeSimulation.disposeCheckpoint(value.simulationToken);return true;
  }
  globalThis.VibeWorldCheckpoint=Object.freeze({capture,prepare,consumeCandidate,disposeCandidate,limits});
})();
