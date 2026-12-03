/* Pure identity projections only. This is neither a checkpoint capture/restore
 * path nor an authenticated source catalog. Load actors.js before this helper. */
(() => {
  'use strict';
  const MAX=Number.MAX_SAFE_INTEGER,ID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/,HASH=/^[0-9a-f]{64}(?![\s\S])/;
  const limits=Object.freeze({levels:256,witnesses:16384,witnessesPerLevel:4096,projectionBytes:16*1024*1024,basisBytes:32*1024*1024,
    rawNodesPerLevel:16384,rawNodes:65536,captureBytes:16*1024*1024,
    actors:256,catalog:4352,programs:64,nodes:64,depth:32,jsonDepth:64,stringLength:64,arrayLength:16384});
  const bases=new WeakMap(),own=(value,key)=>Object.hasOwn(value,key);
  function fail(message){throw new Error('체크포인트 identity: '+message);}
  function identifier(value){if(typeof value!=='string'||!ID.test(value))fail('ID 형식을 확인하세요.');return value;}
  function hash(value){if(typeof value!=='string'||!HASH.test(value))fail('SHA-256 형식을 확인하세요.');return value;}
  function integer(value,min,max=MAX){if(!Number.isSafeInteger(value)||value<min||value>max)fail('정수 범위를 확인하세요.');return value;}
  function boolean(value){if(typeof value!=='boolean')fail('활성 여부는 불리언이어야 합니다.');return value;}
  function object(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('JSON 객체가 필요합니다.');
    const keys=Object.getOwnPropertyNames(value);
    if(required.some(key=>!own(value,key))||keys.some(key=>!required.includes(key)&&!optional.includes(key)))fail('필수/알 수 없는 속성을 확인하세요.');
    return value;
  }
  function array(value,max,min=0){if(!Array.isArray(value)||value.length<min||value.length>max)fail('배열 개수 범위를 확인하세요.');return value;}
  function freeze(value){if(value&&typeof value==='object'){for(const child of Object.values(value))freeze(child);Object.freeze(value);}return value;}

  // Count compact JSON UTF-8 bytes before copying. Never invoke getters or
  // toJSON; exact descriptors, finite numbers and bounded traversal are required.
  function preflight(input,maxBytes){
    let bytes=0;const active=new Set();
    function add(count){bytes+=count;if(bytes>maxBytes)fail('JSON 바이트 한도를 초과했습니다.');}
    function string(value){
      if(value.length>limits.stringLength)fail('문자열 길이 한도를 초과했습니다.');
      add(2);
      for(let i=0;i<value.length;i++){
        const code=value.charCodeAt(i);
        if(code===34||code===92)add(2);
        else if(code<32)add([8,9,10,12,13].includes(code)?2:6);
        else if(code<128)add(1);
        else if(code<2048)add(2);
        else if(code>=0xd800&&code<=0xdbff){
          const next=value.charCodeAt(i+1);
          if(next>=0xdc00&&next<=0xdfff){add(4);i++;}else add(6);
        }else if(code>=0xdc00&&code<=0xdfff)add(6);
        else add(3);
      }
    }
    function visit(value,depth){
      if(depth>limits.jsonDepth)fail('JSON 깊이 한도를 초과했습니다.');
      if(value===null){add(4);return;}
      if(typeof value==='string'){string(value);return;}
      if(typeof value==='boolean'){add(value?4:5);return;}
      if(typeof value==='number'){if(!Number.isFinite(value))fail('유한한 JSON 숫자가 필요합니다.');add(String(value).length);return;}
      if(!value||typeof value!=='object'||active.has(value))fail('순환 없는 JSON 데이터가 필요합니다.');
      const isArray=Array.isArray(value);
      if(isArray&&Object.getPrototypeOf(value)!==Array.prototype)fail('표준 JSON 배열이 필요합니다.');
      if(!isArray&&![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('JSON 객체가 필요합니다.');
      if(Object.getOwnPropertySymbols(value).length)fail('symbol 속성은 사용할 수 없습니다.');
      if(isArray&&value.length>limits.arrayLength)fail('JSON 배열 길이 한도를 초과했습니다.');
      const keys=Object.getOwnPropertyNames(value);
      if(isArray){if(keys.length!==value.length+1)fail('빈 배열 항목이나 추가 속성은 사용할 수 없습니다.');}
      else if(keys.length>64)fail('JSON 객체 속성 한도를 초과했습니다.');
      active.add(value);add(2);
      if(isArray){
        for(let i=0;i<value.length;i++){
          const descriptor=Object.getOwnPropertyDescriptor(value,String(i));
          if(!descriptor||!descriptor.enumerable||!own(descriptor,'value'))fail('배열은 빈 항목 없는 JSON 데이터여야 합니다.');
          if(i)add(1);visit(descriptor.value,depth+1);
        }
      }else for(let i=0;i<keys.length;i++){
        const key=keys[i],descriptor=Object.getOwnPropertyDescriptor(value,key);
        if(!descriptor.enumerable||!own(descriptor,'value'))fail('JSON 데이터 속성만 사용할 수 있습니다.');
        if(i)add(1);string(key);add(1);visit(descriptor.value,depth+1);
      }
      active.delete(value);
    }
    visit(input,0);
  }
  function actor(value,seed){
    object(value,seed?['id','prototypeId','active']:['id','generation','prototypeId','active'],['parentId']);
    const result={id:identifier(value.id),...(seed?{}:{generation:integer(value.generation,0,MAX-1)}),prototypeId:identifier(value.prototypeId),active:boolean(value.active)};
    if(own(value,'parentId'))result.parentId=identifier(value.parentId);
    return result;
  }
  function config(level,session){return {session,levelId:level.levelId,catalog:level.prototypes,actors:level.seeds};}
  function actorAPI(){if(!globalThis.VibeActors?.create||!globalThis.VibeActors?.restore)fail('VibeActors가 먼저 준비되어야 합니다.');return globalThis.VibeActors;}
  function validateParents(nodes){
    const depths=new Map([[0,1]]),visiting=new Set();
    function depth(index){
      if(depths.has(index))return depths.get(index);
      if(visiting.has(index))fail('생성 노드 부모가 순환합니다.');
      visiting.add(index);const result=1+depth(nodes[index].parentIndex);visiting.delete(index);
      if(result>limits.depth)fail('생성 노드 깊이 한도를 초과했습니다.');depths.set(index,result);return result;
    }
    for(let i=0;i<nodes.length;i++)depth(i);
  }
  function createBasis(input){
    preflight(input,limits.basisBytes);object(input,['contentHash','levels']);
    const contentHash=hash(input.contentHash),levels=new Map();
    for(const value of array(input.levels,limits.levels)){
      object(value,['levelId','catalogHash','prototypes','seeds','programs']);
      const levelId=identifier(value.levelId),catalogHash=hash(value.catalogHash);
      if(levels.has(levelId))fail('레벨 ID가 중복되었습니다.');
      const prototypeIDs=new Set(),prototypes=array(value.prototypes,limits.catalog).map(entry=>{
        object(entry,['id','controller']);const id=identifier(entry.id);
        if(prototypeIDs.has(id))fail('prototype ID가 중복되었습니다.');prototypeIDs.add(id);
        return {id,controller:boolean(entry.controller)};
      });
      const seeds=array(value.seeds,limits.actors).map(entry=>actor(entry,true));
      const programs=new Map();
      for(const entry of array(value.programs,limits.programs)){
        object(entry,['id','nodes']);const id=identifier(entry.id);
        if(programs.has(id))fail('프로그램 ID가 중복되었습니다.');
        const nodeIDs=new Set(),nodes=array(entry.nodes,limits.nodes,1).map((node,index)=>{
          object(node,index?['id','prototypeId','parentIndex']:['id','prototypeId']);
          const nodeId=identifier(node.id),prototypeId=identifier(node.prototypeId);
          if(nodeIDs.has(nodeId)||!prototypeIDs.has(prototypeId))fail('프로그램 노드 ID/원본을 확인하세요.');nodeIDs.add(nodeId);
          const result={id:nodeId,prototypeId};
          if(index){result.parentIndex=integer(node.parentIndex,0,entry.nodes.length-1);if(result.parentIndex===index)fail('노드는 자신을 부모로 가질 수 없습니다.');}
          return result;
        });
        validateParents(nodes);
        programs.set(id,freeze({id,nodes}));
      }
      const level={levelId,catalogHash,prototypes:freeze(prototypes),prototypeIDs,seeds:freeze(seeds),seedIDs:new Set(seeds.map(seed=>seed.id)),programs};
      // Reuse the live registry's seed forest/controller rules on a detached copy.
      actorAPI().create(config(level,'checkpoint_basis'));
      levels.set(levelId,level);
    }
    const token=Object.freeze(Object.create(null));bases.set(token,{contentHash,levels});return token;
  }
  function generatedID(generation,ordinal){return 'rt_'+generation.toString(36)+'_'+ordinal.toString(36);}
  function ordinal(actorId,generation,count){
    const match=/^rt_([1-9a-z][0-9a-z]*)_([0-9a-z]+)(?![\s\S])/.exec(actorId);
    if(!match)fail('생성 액터 ID 형식을 확인하세요.');
    const result=parseInt(match[2],36);
    if(!Number.isSafeInteger(result)||result<0||result>=count||actorId!==generatedID(generation,result))fail('생성 액터 ID/세대/노드 순서를 확인하세요.');
    return result;
  }
  function rawNodes(input,level){
    const nodes=input.map((value,index)=>{
      object(value,index?['prototypeId','parentIndex']:['prototypeId']);
      const prototypeId=identifier(value.prototypeId);if(!level.prototypeIDs.has(prototypeId))fail('생성 노드 원본을 찾을 수 없습니다.');
      const node={prototypeId};
      if(index){node.parentIndex=integer(value.parentIndex,0,input.length-1);if(node.parentIndex===index)fail('노드는 자신을 부모로 가질 수 없습니다.');}
      return node;
    });
    validateParents(nodes);return freeze(nodes);
  }
  function prepare(basisToken,input,targetSession){
    const basis=bases.get(basisToken);if(!basis)fail('내부 준비에서 만든 basis token이 필요합니다.');
    preflight(input,limits.projectionBytes);object(input,['version','sourceSession','contentHash','levels']);
    if(input.version!==1&&input.version!==2)fail('지원하지 않는 identity 형식입니다.');
    const version=input.version;
    const sourceSession=identifier(input.sourceSession);identifier(targetSession);
    if(sourceSession===targetSession)fail('새 논리 실행 세션이 필요합니다.');
    if(hash(input.contentHash)!==basis.contentHash)fail('콘텐츠 지문이 다릅니다.');
    let witnessCount=0,rawNodeCount=0;const levels=new Map(),projected=[];
    for(const value of array(input.levels,limits.levels)){
      object(value,['levelId','catalogHash','registry','generations']);
      const levelId=identifier(value.levelId),level=basis.levels.get(levelId);
      if(!level||levels.has(levelId))fail('알 수 없거나 중복된 레벨입니다.');
      if(hash(value.catalogHash)!==level.catalogHash)fail('레벨 catalog 지문이 다릅니다.');
      const saved=object(value.registry,['session','levelId','revision','nextGeneration','actors']);
      if(identifier(saved.session)!==sourceSession||identifier(saved.levelId)!==levelId)fail('등록부 실행/레벨이 다릅니다.');
      const registry={session:sourceSession,levelId,revision:integer(saved.revision,0),nextGeneration:integer(saved.nextGeneration,1),actors:array(saved.actors,limits.actors).map(entry=>actor(entry,false))};
      const generations=array(value.generations,limits.witnessesPerLevel);
      witnessCount+=generations.length;if(witnessCount>limits.witnesses)fail('전체 세대 witness 한도를 초과했습니다.');
      const witnesses=new Map(),generationProjection=[];let levelRawNodeCount=0;
      for(const witness of generations){
        if(version===1)object(witness,['generation','programId']);
        else object(witness,['generation','kind'],['programId','nodes']);
        const generation=integer(witness.generation,1,MAX-1);
        if(generation>=registry.nextGeneration||witnesses.has(generation))fail('세대 witness를 확인하세요.');
        let entry,projectedWitness;
        if(version===1||witness.kind==='program'){
          if(version===2)object(witness,['generation','kind','programId']);
          const programId=identifier(witness.programId),program=level.programs.get(programId);
          if(!program)fail('세대 witness의 프로그램을 확인하세요.');
          projectedWitness={generation,...(version===2?{kind:'program'}:{}),programId};
          entry={...projectedWitness,nodes:program.nodes};
        }else if(witness.kind==='raw'){
          object(witness,['generation','kind','nodes']);const values=array(witness.nodes,limits.actors,1);
          levelRawNodeCount+=values.length;rawNodeCount+=values.length;
          if(levelRawNodeCount>limits.rawNodesPerLevel||rawNodeCount>limits.rawNodes)fail('raw 노드 합계 한도를 초과했습니다.');
          projectedWitness={generation,kind:'raw',nodes:rawNodes(values,level)};entry=projectedWitness;
        }else fail('알 수 없는 세대 witness 종류입니다.');
        for(let i=0;i<entry.nodes.length;i++)if(level.seedIDs.has(generatedID(generation,i)))fail('생성 세대가 제작 액터 ID와 충돌합니다.');
        witnesses.set(generation,freeze(entry));generationProjection.push(projectedWitness);
      }
      actorAPI().restore(config(level,sourceSession),registry);
      const live=new Map();
      for(const record of registry.actors){
        live.set(record.id,record);
        if(record.generation===0)continue;
        const witness=witnesses.get(record.generation);if(!witness)fail('살아 있는 생성 세대의 witness가 없습니다.');
        const index=ordinal(record.id,record.generation,witness.nodes.length),node=witness.nodes[index];
        if(record.prototypeId!==node.prototypeId||(index&&record.parentId!==generatedID(record.generation,node.parentIndex)))fail('생성 노드 원본/부모가 다릅니다.');
      }
      levels.set(levelId,{basis:level,registry,live,witnesses});
      projected.push({levelId,catalogHash:level.catalogHash,registry:{...registry,session:targetSession},generations:generationProjection});
    }
    const projection={version,sourceSession:targetSession,contentHash:basis.contentHash,levels:projected};
    preflight(projection,limits.projectionBytes);freeze(projection);
    function inspect(ref){
      preflight(ref,1024);if(ref===null)return {kind:'null',value:null};
      object(ref,['session','levelId','actorId','generation']);
      const value={session:identifier(ref.session),levelId:identifier(ref.levelId),actorId:identifier(ref.actorId),generation:integer(ref.generation,0)};
      if(value.session!==sourceSession){
        if(value.session===targetSession)fail('외부 약한 참조가 새 세션과 충돌합니다.');
        return {kind:'foreign-dead',value};
      }
      const level=levels.get(value.levelId);if(!level)fail('참조 레벨의 identity projection이 없습니다.');
      if(value.generation===0){if(!level.basis.seedIDs.has(value.actorId))fail('제작 액터 출처를 찾을 수 없습니다.');}
      else {
        if(value.generation===MAX||value.generation>=level.registry.nextGeneration)fail('참조 세대 범위를 확인하세요.');
        const witness=level.witnesses.get(value.generation);if(!witness)fail('참조 세대의 witness가 없습니다.');
        ordinal(value.actorId,value.generation,witness.nodes.length);
      }
      const record=level.live.get(value.actorId);
      return {kind:record?.generation===value.generation?'live':'dead',value};
    }
    return Object.freeze({projection,
      classifyReference:ref=>inspect(ref).kind,
      remapReference(ref){const {kind,value}=inspect(ref);return value===null?null:Object.freeze({...value,session:kind==='foreign-dead'?value.session:targetSession});},
      lookupGeneration(levelId,generation){identifier(levelId);integer(generation,0);return levels.get(levelId)?.witnesses.get(generation)||null;}
    });
  }
  // Consume explicit diagnostic data only. Fingerprint association still belongs
  // to the trusted preparation caller; this does not capture or authenticate a VM.
  function prepareCaptured(basisToken,input,targetSession){
    const basis=bases.get(basisToken);if(!basis)fail('내부 준비에서 만든 basis token이 필요합니다.');
    preflight(input,limits.captureBytes);object(input,['version','contentHash','levels']);
    if(input.version!==1)fail('지원하지 않는 생성 이력 입력 형식입니다.');
    const contentHash=hash(input.contentHash),levels=[];let sourceSession;
    for(const value of array(input.levels,limits.levels,1)){
      object(value,['levelId','catalogHash','registry','history']);
      const levelId=identifier(value.levelId),catalogHash=hash(value.catalogHash);
      const registry=object(value.registry,['session','levelId','revision','nextGeneration','actors']);
      const history=object(value.history,['version','session','levelId','initialNextGeneration','nextGeneration','complete','omittedFromGeneration','generations']);
      if(history.version!==1||history.initialNextGeneration!==1||history.complete!==true||history.omittedFromGeneration!==null)fail('누락 없는 최초 생성 이력이 필요합니다.');
      const session=identifier(history.session),nextGeneration=integer(history.nextGeneration,1);
      if(identifier(history.levelId)!==levelId||identifier(registry.levelId)!==levelId||identifier(registry.session)!==session||integer(registry.nextGeneration,1)!==nextGeneration)fail('등록부와 생성 이력의 실행/레벨/다음 세대가 다릅니다.');
      if(sourceSession!==undefined&&sourceSession!==session)fail('모든 레벨은 같은 원본 실행 세션이어야 합니다.');sourceSession=session;
      levels.push({levelId,catalogHash,registry,generations:history.generations});
    }
    // prepare owns all returned data. Do not publish it until the complete-history
    // allocation sequence also passes; conditional direct projections stay valid.
    const prepared=prepare(basisToken,{version:2,sourceSession,contentHash,levels},targetSession);
    for(const value of prepared.projection.levels){
      const level=basis.levels.get(value.levelId);let expected=1;
      for(const witness of value.generations){
        const generation=witness.generation;
        if(generation<expected||generation-expected>level.seedIDs.size)fail('생성 이력 순서/누락된 세대를 확인하세요.');
        const count=prepared.lookupGeneration(value.levelId,generation).nodes.length;
        // Each skipped allocation must collide with a reserved authored seed for
        // this spawn's node count. The seed-count guard bounds hostile MAX gaps.
        for(let skipped=expected;skipped<generation;skipped++){
          let blocked=false;
          for(let i=0;i<count;i++)if(level.seedIDs.has(generatedID(skipped,i))){blocked=true;break;}
          if(!blocked)fail('seed 충돌로 설명되지 않는 생성 이력 누락입니다.');
        }
        expected=generation+1;
      }
      if(expected!==value.registry.nextGeneration)fail('생성 이력의 마지막 번호와 다음 세대가 다릅니다.');
    }
    return prepared;
  }
  globalThis.VibeCheckpointIdentity=Object.freeze({createBasis,prepare,prepareCaptured,limits});
})();
