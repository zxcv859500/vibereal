/* Immutable prototype inputs and local placements for the runtime world.
 * This internal contract does not extend the authoring scene format. */
(() => {
  'use strict';
  const own=(o,k)=>Object.hasOwn(o,k),clone=v=>JSON.parse(JSON.stringify(v));
  const placementFields=['x','y','z','rotation','scale','scale3'];
  const generationHistoryLimits=Object.freeze({generations:4096,rawNodes:16384,nodes:256,bytes:4*1024*1024});
  const historyID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/,MAX=Number.MAX_SAFE_INTEGER;
  const checkpointStages=new WeakMap();
  function fail(message){throw new Error('실행 원본: '+message);}
  function fields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||required.some(k=>!own(value,k))||Object.keys(value).some(k=>!required.includes(k)&&!optional.includes(k)))fail('필수 속성과 자료 형식을 확인하세요.');
  }
  function vector(value,min,max){if(!Array.isArray(value)||value.length!==3||[0,1,2].some(i=>!own(value,i)||!Number.isFinite(value[i])||value[i]<min||value[i]>max))fail('벡터 범위를 확인하세요.');return value.slice();}
  function controller(object){return globalThis.VibeComponents.objectHasRole(object,'controller')||!!object.components?.controller;}
  function comparable(object){const value=clone(object);for(const key of ['id','parentId',...placementFields])delete value[key];return value;}
  function equivalent(a,b){
    if(a===null||b===null||typeof a!=='object'||typeof b!=='object')return a===b;
    if(Array.isArray(a)!==Array.isArray(b))return false;
    const keys=Object.keys(a);return keys.length===Object.keys(b).length&&keys.every(k=>own(b,k)&&equivalent(a[k],b[k]));
  }
  function placement(object){return {id:object.id,position:[object.x,object.y,object.z],rotation:(object.rotation||[0,0,0]).slice(),scale:object.scale,scale3:(object.scale3||[1,1,1]).slice()};}
  function transform(object,value){
    fields(value,[],['position','rotation','scale','scale3']);
    const result={...object};
    if(own(value,'position'))[result.x,result.y,result.z]=vector(value.position,-64,64);
    if(own(value,'rotation'))result.rotation=vector(value.rotation,-360,360);
    if(own(value,'scale')){if(!Number.isFinite(value.scale)||value.scale<.2||value.scale>4)fail('크기는 0.2~4여야 합니다.');result.scale=value.scale;}
    if(own(value,'scale3'))result.scale3=vector(value.scale3,.05,20);
    return result;
  }
  // History is a separate bounded input, never an ordinary frame/visit field.
  // Inspect descriptors before reading values: no getters, toJSON, iterators or
  // caller prototypes may run while preparing its owned copy.
  function historyPreflight(input){
    let bytes=0;const active=new Set();
    function add(n){bytes+=n;if(bytes>generationHistoryLimits.bytes)fail('생성 이력은 compact JSON 4 MiB까지입니다.');}
    function text(value){
      if(value.length>64)fail('생성 이력 문자열 길이를 확인하세요.');add(2);
      for(let i=0;i<value.length;i++){
        const n=value.charCodeAt(i);
        if(n===34||n===92)add(2);
        else if(n<32)add([8,9,10,12,13].includes(n)?2:6);
        else if(n<128)add(1);else if(n<2048)add(2);
        else if(n>=0xd800&&n<=0xdbff){const next=value.charCodeAt(i+1);if(next>=0xdc00&&next<=0xdfff){add(4);i++;}else add(6);}
        else if(n>=0xdc00&&n<=0xdfff)add(6);else add(3);
      }
    }
    function visit(value,depth){
      if(depth>32)fail('생성 이력 JSON 깊이를 확인하세요.');
      if(value===null){add(4);return;}
      if(typeof value==='string'){text(value);return;}
      if(typeof value==='boolean'){add(value?4:5);return;}
      if(typeof value==='number'){if(!Number.isFinite(value))fail('유한한 이력 숫자가 필요합니다.');add(String(value).length);return;}
      if(!value||typeof value!=='object'||active.has(value))fail('생성 이력은 순환 없는 JSON 자료여야 합니다.');
      const list=Array.isArray(value),prototype=Object.getPrototypeOf(value);
      if(list?prototype!==Array.prototype:![Object.prototype,null].includes(prototype))fail('생성 이력의 JSON prototype을 확인하세요.');
      if(Object.getOwnPropertySymbols(value).length)fail('생성 이력에 symbol을 둘 수 없습니다.');
      const names=Object.getOwnPropertyNames(value);
      if(list?(value.length>generationHistoryLimits.generations||names.length!==value.length+1):names.length>8)fail('생성 이력 배열/속성 개수를 확인하세요.');
      active.add(value);add(2);
      const keys=list?Array.from({length:value.length},(_,i)=>String(i)):names;
      for(let i=0;i<keys.length;i++){
        const key=keys[i],descriptor=Object.getOwnPropertyDescriptor(value,key);
        if(!descriptor||!descriptor.enumerable||!own(descriptor,'value'))fail('생성 이력에는 소유한 JSON data 속성만 사용할 수 있습니다.');
        if(i)add(1);if(!list){text(key);add(1);}visit(descriptor.value,depth+1);
      }
      active.delete(value);
    }
    visit(input,0);
  }
  function importGenerationHistory(input,config,snapshot,programValues,instanceValues){
    const integer=(value,min,max=MAX)=>{if(!Number.isSafeInteger(value)||value<min||value>max)fail('생성 이력 정수 범위를 확인하세요.');return value;};
    const id=value=>{if(typeof value!=='string'||!historyID.test(value))fail('생성 이력 ID 형식을 확인하세요.');return value;};
    const generated=(generation,index)=>'rt_'+generation.toString(36)+'_'+index.toString(36);
    const list=(value,max,min=0)=>{if(!Array.isArray(value)||value.length<min||value.length>max)fail('생성 이력 목록 개수를 확인하세요.');return value;};
    fields(input,['version','session','levelId','initialNextGeneration','nextGeneration','complete','omittedFromGeneration','generations']);
    const initial=integer(input.initialNextGeneration,1),next=integer(input.nextGeneration,initial);
    const omitted=input.omittedFromGeneration===null?null:integer(input.omittedFromGeneration,initial,next-1);
    if(input.version!==1||id(input.session)!==snapshot.session||id(input.levelId)!==snapshot.levelId||next!==snapshot.nextGeneration||input.complete!==(initial===1&&omitted===null))fail('방문 등록부와 생성 이력의 실행/범위/완전성이 다릅니다.');
    const prototypes=new Set(config.catalog.map(p=>p.id)),seeds=new Set(config.actors.map(a=>a.id)),programs=new Map();
    function nodes(values,program){
      const result=list(values,program?64:generationHistoryLimits.nodes,1).map((node,index)=>{
        fields(node,index?['prototypeId','parentIndex',...(program?['id']:[])]:['prototypeId',...(program?['id']:[])],program?['portal']:[]);
        const prototypeId=id(node.prototypeId);if(!prototypes.has(prototypeId))fail('생성 이력의 원본을 찾을 수 없습니다.');
        const item={prototypeId,...(program?{id:id(node.id)}:{})};
        if(index)item.parentIndex=integer(node.parentIndex,0,values.length-1);
        return Object.freeze(item);
      });
      if(program&&new Set(result.map(n=>n.id)).size!==result.length)fail('프로그램 노드 ID가 중복되었습니다.');
      const depths=new Map([[0,1]]),visiting=new Set();
      function depth(index){
        if(depths.has(index))return depths.get(index);
        if(visiting.has(index))fail('생성 이력 노드의 부모가 순환합니다.');
        visiting.add(index);const value=1+depth(result[index].parentIndex);visiting.delete(index);
        if(value>32)fail('생성 이력 노드 깊이는 32까지입니다.');depths.set(index,value);return value;
      }
      for(let i=0;i<result.length;i++)depth(i);
      return Object.freeze(result);
    }
    for(const program of list(programValues||[],64)){
      const programId=id(program.id);if(programs.has(programId))fail('프로그램 ID가 중복되었습니다.');
      programs.set(programId,nodes(program.nodes,true));
    }
    const witnesses=new Map(),generations=[];let expected=initial,rawNodeCount=0;
    for(const value of list(input.generations,generationHistoryLimits.generations)){
      fields(value,['generation','kind'],['programId','nodes']);
      const generation=integer(value.generation,initial,next-1);
      if(generation<expected||(omitted!==null&&generation>=omitted)||generation-expected>seeds.size)fail('생성 이력 순서/누락 범위를 확인하세요.');
      let entry,graph;
      if(value.kind==='program'){
        fields(value,['generation','kind','programId']);const programId=id(value.programId);graph=programs.get(programId);
        if(!graph)fail('생성 이력의 프로그램을 찾을 수 없습니다.');entry={generation,kind:'program',programId};
      }else if(value.kind==='raw'){
        fields(value,['generation','kind','nodes']);graph=nodes(value.nodes,false);rawNodeCount+=graph.length;
        if(rawNodeCount>generationHistoryLimits.rawNodes)fail('생성 이력 raw 노드는 합계 16,384개까지입니다.');entry={generation,kind:'raw',nodes:graph};
      }else fail('생성 이력 종류를 확인하세요.');
      for(let i=0;i<graph.length;i++)if(seeds.has(generated(generation,i)))fail('생성 이력이 제작 seed ID와 충돌합니다.');
      // Each skipped allocation must be blocked by a reserved authored seed.
      // The seed-count guard above prevents iteration over hostile MAX gaps.
      for(let skipped=expected;skipped<generation;skipped++)if(!graph.some((_,i)=>seeds.has(generated(skipped,i))))fail('seed 충돌로 설명되지 않는 생성 이력 공백입니다.');
      expected=generation+1;generations.push(Object.freeze(entry));witnesses.set(generation,{entry,nodes:graph});
    }
    if(omitted===null&&expected!==next)fail('생성 이력의 마지막 번호와 다음 세대가 다릅니다.');
    const live=new Map(snapshot.actors.map(record=>[record.id,record]));
    const covered=generation=>generation>=initial&&(omitted===null||generation<omitted);
    for(const record of snapshot.actors){
      if(record.generation===0||!covered(record.generation))continue;
      const witness=witnesses.get(record.generation);if(!witness)fail('관찰한 살아 있는 세대의 생성 이력이 없습니다.');
      const index=Number.parseInt(record.id.slice(record.id.lastIndexOf('_')+1),36),node=witness.nodes[index];
      if(!node||record.id!==generated(record.generation,index)||record.prototypeId!==node.prototypeId||(index&&record.parentId!==generated(record.generation,node.parentIndex)))fail('살아 있는 노드와 생성 이력 원본/부모가 다릅니다.');
    }
    const instances=new Map();
    for(const instance of list(instanceValues||[],256)){
      const root=instance.root,generation=root?.generation;if(!covered(generation))continue;
      const witness=witnesses.get(generation);
      if(!witness||witness.entry.kind!=='program'||instance.programId!==witness.entry.programId||instances.has(generation)||root.session!==snapshot.session||root.levelId!==snapshot.levelId||root.actorId!==generated(generation,0)||!live.has(root.actorId))fail('복원 프로그램 문맥과 생성 이력이 다릅니다.');
      const values=list(instance.nodes,witness.nodes.length,witness.nodes.length);
      for(let i=0;i<values.length;i++){
        const node=values[i],ref=node.ref;
        if(node.id!==witness.nodes[i].id||ref?.session!==snapshot.session||ref.levelId!==snapshot.levelId||ref.generation!==generation||ref.actorId!==generated(generation,i))fail('복원 프로그램 노드와 생성 이력이 다릅니다.');
      }
      instances.set(generation,instance);
    }
    for(const [generation,witness] of witnesses)if(witness.entry.kind==='program'&&live.has(generated(generation,0))&&!instances.has(generation))fail('살아 있는 생성 프로그램의 방문 문맥이 없습니다.');
    return Object.freeze({initialNextGeneration:initial,rawNodeCount,omittedFromGeneration:omitted,generations:Object.freeze(generations)});
  }
  function create(source,input){return build(source,input,null);}
  function staticContext(source,session,levelId,colliders=[],runtime,projectVersion){
    if(!source||!Array.isArray(source.objects)||!Array.isArray(colliders))fail('정적 액터 원본을 확인하세요.');
    if(projectVersion!==undefined&&(!Number.isSafeInteger(projectVersion)||projectVersion<1||projectVersion>37))fail('정적 프로젝트 형식을 확인하세요.');
    const versionField=projectVersion===undefined?{}:{projectVersion};
    const shapes=new Map();
    for(const value of colliders){
      fields(value,['id','half','offset']);
      if(shapes.has(value.id))fail('충돌 원본 ID가 중복되었습니다.');
      shapes.set(value.id,{half:value.half,offset:value.offset});
    }
    const objects=source.objects;
    let config,prototypes,result;
    if(runtime===undefined){
      config={session,levelId,...versionField,
        catalog:objects.map(object=>({id:object.id,controller:controller(object)})),
        actors:objects.map(object=>({id:object.id,prototypeId:object.id,active:true,...(object.parentId?{parentId:object.parentId}:{})}))};
      prototypes=objects.map(object=>({id:object.id,object,...(shapes.has(object.id)?{collider:shapes.get(object.id)}:{})}));
      result={config,prototypes};
    }else{
      fields(runtime,['prototypes','programs'],['renderBudget']);
      if(!Array.isArray(runtime.prototypes)||runtime.prototypes.length<objects.length||!Array.isArray(runtime.programs))fail('컴파일된 동적 액터 원본을 확인하세요.');
      const catalog=runtime.prototypes.map(value=>{
        fields(value,['id','object'],['collider']);
        if(typeof value.id!=='string'||!value.object||typeof value.object!=='object')fail('컴파일된 prototype을 확인하세요.');
        return {id:value.id,controller:controller(value.object)};
      });
      const actors=objects.map((object,index)=>{
        const prototype=runtime.prototypes[index];
        if(prototype.object.id!==object.id||prototype.object.parentId!==object.parentId)fail('정적 actor와 컴파일된 prototype 순서가 다릅니다.');
        return {id:object.id,prototypeId:prototype.id,active:true,...(object.parentId?{parentId:object.parentId}:{})};
      });
      config={session,levelId,...versionField,catalog,actors};
      prototypes=runtime.prototypes.map(value=>({id:value.id,object:value.object,...(shapes.has(value.id)?{collider:shapes.get(value.id)}:{})}));
      result={config,prototypes,programs:runtime.programs,...(runtime.renderBudget?{renderBudget:runtime.renderBudget}:{})};
    }
    if(source.visit?.lifecycle){
      result.visit=clone(source.visit.lifecycle);
    }
    if(Object.hasOwn(source.visit||{},'generationHistory'))result.generationHistory=clone(source.visit.generationHistory);
    return result;
  }
  // Only prepareCheckpoint can reach this branch. Normal create/visit behavior
  // retains its existing source validation and import rules below.
  function build(source,input,checkpoint){
    fields(input,['config','prototypes'],['visit','renderBudget','programs','generationHistory']);
    let historyInput;
    if(own(input,'generationHistory')){
      const descriptor=Object.getOwnPropertyDescriptor(input,'generationHistory');
      if(!descriptor.enumerable||!own(descriptor,'value'))fail('생성 이력은 소유한 JSON data 속성이어야 합니다.');
      if(!own(input,'visit')||!own(source,'visit'))fail('생성 이력은 방문 상태와 함께 복원하세요.');
      historyInput=descriptor.value;historyPreflight(historyInput);
    }
    if(input.programs!==undefined){
      if(own(input,'visit')!==own(source,'visit'))fail('프로그램 방문 객체와 행동 상태를 함께 복원하세요.');
      if(own(input,'visit')&&(!source.visit?.logic||!own(source.visit.logic,'instances')))fail('프로그램 방문 행동 instances가 필요합니다.');
    }
    if(!Array.isArray(input.prototypes)||input.prototypes.length>4352)fail('원본 목록은 4,352개까지입니다.');
    const config=clone(input.config),initialRegistry=globalThis.VibeActors.create(input.config),prototypes=new Map(),sourceObjects=new Map(source.objects.map(o=>[o.id,o]));
    if(sourceObjects.size!==source.objects.length||initialRegistry.snapshot().actors.length!==source.objects.length)fail('제작 객체와 초기 등록부가 다릅니다.');
    const validationContext={parented:true,...(config.projectVersion===undefined?{}:{projectVersion:config.projectVersion}),
      ...(config.projectVersion>=17?{componentTypes:[]}:{} )};
    const validate=(value,parented=false)=>globalThis.VibeEngine.validateRuntimeObject(value,source.assets||[],{...validationContext,parented});
    const catalog=new Map(config.catalog.map(p=>[p.id,p]));
    const assets=new Map((source.assets||[]).map(asset=>[asset.id,asset.model]));
    function checkObjects(objects){
      let vertices=0,indices=0;const uses=new Map([...assets.keys()].map(id=>[id,0]));
      for(const object of objects){
        if(object.assetId)uses.set(object.assetId,(uses.get(object.assetId)||0)+1);
        else if(object.model){vertices+=object.model.vertices.length;indices+=object.model.indices.length;}
      }
      for(const [id,model] of assets){const count=Math.max(1,uses.get(id)||0);vertices+=model.vertices.length*count;indices+=model.indices.length*count;}
      if(vertices>60000||indices>60000)fail('살아 있는 장면의 가져온 모델은 정점·삼각형 각각 20,000개까지입니다.');
      return globalThis.VibeTransforms.world(objects);
    }
    for(const item of input.prototypes)fields(item,['id','object'],['collider']);
    const prototypeObjects=globalThis.VibeEngine.validateRuntimeObjects(input.prototypes.map(item=>item.object),source.assets||[],validationContext);
    for(const [index,item] of input.prototypes.entries()){
      fields(item,['id','object'],['collider']);
      if(!catalog.has(item.id)||prototypes.has(item.id))fail('원본 ID가 없거나 중복됐습니다.');
      const object=prototypeObjects[index];
      if(controller(object)!==catalog.get(item.id).controller)fail('원본과 controller 선언이 다릅니다.');
      let collider;
      if(own(item,'collider')){
        fields(item.collider,['half','offset']);
        collider={half:vector(item.collider.half,0,1e6),offset:vector(item.collider.offset,-1e6,1e6)};
      }
      if(object.body&&!collider)fail('원본의 로컬 충돌 형상이 필요합니다: '+item.id);
      prototypes.set(item.id,{id:item.id,object:clone(object),...(collider?{collider}:{})});
    }
    if(prototypes.size!==catalog.size)fail('등록부와 원본 목록이 다릅니다.');
    // Draw cost counts each visible instance. Resident resource deduplication
    // belongs to the host/native catalog and must not sum these per-prototype costs.
    let renderBudget=null;
    if(own(input,'renderBudget')){
      const budget=input.renderBudget;fields(budget,['environmentVertices','prototypeVertices']);
      const count=value=>Number.isSafeInteger(value)&&value>=0&&value<=600000&&value%3===0;
      if(!count(budget.environmentVertices)||!Array.isArray(budget.prototypeVertices)||budget.prototypeVertices.length!==prototypes.size)fail('그리기 정점 예산의 환경과 원본 목록을 확인하세요.');
      const vertices=new Map();
      for(const entry of budget.prototypeVertices){
        fields(entry,['prototypeId','vertices']);
        const prototype=prototypes.get(entry.prototypeId);
        if(!prototype||vertices.has(entry.prototypeId)||!count(entry.vertices))fail('그리기 정점 예산의 원본 ID 또는 정점 수를 확인하세요.');
        const rendered=prototype.object.type!=='entity'||!!prototype.object.components?.render;
        if(rendered?entry.vertices<3:entry.vertices!==0)fail('표시 원본의 정점은 3개 이상이고 표시 없는 원본은 0개여야 합니다.');
        vertices.set(entry.prototypeId,entry.vertices);
      }
      renderBudget={environmentVertices:budget.environmentVertices,vertices};
    }
    function checkDraw(candidate,hidden,visible={},change){
      if(!renderBudget)return;
      let total=renderBudget.environmentVertices;
      for(const record of candidate.snapshot().actors){
        const shown=change?.id===record.id?change.enabled:visible?.[record.id]!==false;
        if(!shown||hidden.has(record.id)||!candidate.isActive(candidate.reference(record.id)))continue;
        total+=renderBudget.vertices.get(record.prototypeId);
        if(total>600000)fail('환경과 표시 중인 인스턴스는 합계 정점 600,000개까지 그릴 수 있습니다.');
      }
      return total;
    }
    for(const record of initialRegistry.snapshot().actors){
      const object=sourceObjects.get(record.id),prototype=prototypes.get(record.prototypeId).object;
      if(!object||record.parentId!==(object.parentId||undefined)||!equivalent(comparable(object),comparable(prototype)))fail('제작 객체와 원본 구성이 다릅니다: '+record.id);
    }
    let registry=initialRegistry,restoredPlacements=null,camera={controller:null,focus:[0,0,0]},collected=(source.visit?.hidden||[]).length;
    if(checkpoint){
      registry=globalThis.VibeActors.restore(config,checkpoint.registry);
      restoredPlacements=checkpoint.placements;camera=checkpoint.camera;collected=checkpoint.collected;
    }else if(own(input,'visit')){
      fields(input.visit,['registry','placements','camera','collected']);
      if(!Number.isInteger(input.visit.collected)||input.visit.collected<0||input.visit.collected>256)fail('수집 점수는 정수 0~256이어야 합니다.');
      collected=input.visit.collected;
      registry=globalThis.VibeActors.restore(config,input.visit.registry);
      if(!Array.isArray(input.visit.placements)||input.visit.placements.length!==registry.snapshot().actors.length)fail('복원 배치와 살아 있는 목록이 다릅니다.');
      restoredPlacements=new Map();
      for(const value of input.visit.placements){
        fields(value,['id','position','rotation','scale','scale3']);
        if(!registry.reference(value.id)||restoredPlacements.has(value.id))fail('복원 배치의 ID가 없거나 중복됐습니다.');
        restoredPlacements.set(value.id,{position:vector(value.position,-64,64),rotation:vector(value.rotation,-360,360),scale:value.scale,scale3:vector(value.scale3,.05,20)});
      }
      fields(input.visit.camera,['controller','focus']);
      const focus=vector(input.visit.camera.focus,-1e6,1e6),ref=input.visit.camera.controller;
      if(ref!==null&&(!registry.isActive(ref)||!catalog.get(registry.resolve(ref).prototypeId).controller))fail('복원 카메라의 controller가 유효하지 않습니다.');
      const expected=registry.snapshot().actors.find(record=>catalog.get(record.prototypeId).controller&&registry.isActive(registry.reference(record.id)));
      if((expected?.id||null)!==(ref?.actorId||null))fail('복원 카메라와 현재 controller가 다릅니다.');
      camera={controller:ref===null?null:clone(ref),focus};
    }
    const ownedPrograms=input.programs===undefined?undefined:clone(input.programs);
    const generationHistory=own(input,'generationHistory')?importGenerationHistory(historyInput,config,registry.snapshot(),ownedPrograms,source.visit?.logic?.instances):null;
    const restoredPortals=new Map();
    if(input.programs!==undefined){
      if(!Array.isArray(input.programs))fail('프로그램 목록이 필요합니다.');
      const programs=new Map(ownedPrograms.map(p=>[p.id,p]));
      for(const item of source.visit?.logic?.instances||[]){
        const program=programs.get(item.programId);if(!program)fail('복원할 프로그램 원본이 없습니다.');
        for(const [i,node] of program.nodes.entries())if(node.portal){
          const ref=item.nodes?.[i]?.ref,portal=item.bindings?.portals?.[node.portal.levelId.slice(8)];
          if(!ref||!portal)fail('복원할 포탈 입력이 없습니다.');restoredPortals.set(ref.actorId,clone(portal));
        }
      }
    }
    function objectFor(record,values,portal){return makeObject(record,values,portal,false);}
    function makeObject(record,values,portal,omitPortal){
      const sourceObject=record.generation===0?sourceObjects.get(record.id):prototypes.get(record.prototypeId).object;
      let object={...clone(sourceObject),id:record.id};delete object.parentId;
      if(record.parentId!==undefined)object.parentId=record.parentId;
      if(values)object=transform(object,values);
      if(omitPortal)delete object.portal;
      if(portal!==undefined)object.portal=clone(portal);
      return validate(object);
    }
    if(checkpoint)prepareCheckpointObjects(checkpoint,config,registry,ownedPrograms,prototypes);
    const objects=registry.snapshot().actors.map(record=>checkpoint
      ?makeObject(record,restoredPlacements.get(record.id),checkpoint.rawPortals.get(record.id),checkpoint.pendingPortals.has(record.id))
      :objectFor(record,restoredPlacements?.get(record.id),restoredPortals.get(record.id)));
    if(checkpoint)for(const object of objects)if(own(object,'portal'))checkpointPortal(object.portal,checkpoint.portalCatalog);
    checkObjects(objects);
    const result={
      config,registry,objects,camera,collected,generationHistory,...(input.programs!==undefined?{programs:ownedPrograms}:{}),
      prototype:id=>{const value=prototypes.get(id);if(!value)fail('원본을 찾을 수 없습니다: '+id);return clone(value);},
      objectFor,
      checkObjects,
      checkDraw,
      nodeRequest(request){
        fields(request,['nodes','parent']);if(!Array.isArray(request.nodes))fail('생성 노드 목록이 필요합니다.');
        const nodes=request.nodes.map((node,i)=>{
          fields(node,i?['prototypeId','parentIndex']:['prototypeId'],i?['active','transform','portal']:['active','transform','portal']);
          if(own(node,'transform'))transform({},node.transform);
          const value={...node};delete value.transform;delete value.portal;return value;
        });
        return {nodes,parent:request.parent};
      },
      placements:values=>values.map(placement),
      restoreRegistry:snapshot=>globalThis.VibeActors.restore(config,snapshot)
    };
    if(checkpoint){checkpoint.makeObject=makeObject;checkpoint.programs=ownedPrograms||[];checkpointStages.set(result,checkpoint);}
    return result;
  }
  // These inputs are owned decoded state plus independently compiled source.
  // Descriptor checks apply before reading checkpoint fields. The identity
  // capability itself is built and branded by the enclosing bundle coordinator.
  function checkpointFields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('체크포인트 객체 형식을 확인하세요.');
    const names=Object.getOwnPropertyNames(value);
    if(Object.getOwnPropertySymbols(value).length||required.some(k=>!own(value,k))||names.some(k=>!required.includes(k)&&!optional.includes(k)))fail('체크포인트 필수 속성과 알 수 없는 속성을 확인하세요.');
    for(const key of names){const d=Object.getOwnPropertyDescriptor(value,key);if(!d.enumerable||!own(d,'value'))fail('체크포인트에는 소유한 data 속성만 사용할 수 있습니다.');}
    return value;
  }
  function checkpointList(value,max,min=0){
    if(!Array.isArray(value)||Object.getPrototypeOf(value)!==Array.prototype||value.length<min||value.length>max||Object.getOwnPropertySymbols(value).length||Object.getOwnPropertyNames(value).length!==value.length+1)fail('체크포인트 배열 개수와 형식을 확인하세요.');
    for(let i=0;i<value.length;i++){const d=Object.getOwnPropertyDescriptor(value,String(i));if(!d||!d.enumerable||!own(d,'value'))fail('체크포인트 배열에는 소유한 항목만 사용할 수 있습니다.');}
    return value;
  }
  function checkpointID(value){if(typeof value!=='string'||!historyID.test(value))fail('체크포인트 ID 형식을 확인하세요.');return value;}
  function checkpointInteger(value,min,max=MAX){if(!Number.isSafeInteger(value)||Object.is(value,-0)||value<min||value>max)fail('체크포인트 정수 범위를 확인하세요.');return value;}
  function checkpointVector(value,min,max){checkpointList(value,3,3);return vector(value,min,max);}
  function checkpointReference(value){
    checkpointFields(value,['session','levelId','actorId','generation']);
    return {session:checkpointID(value.session),levelId:checkpointID(value.levelId),actorId:checkpointID(value.actorId),generation:checkpointInteger(value.generation,0,MAX-1)};
  }
  function checkpointEqual(a,b){
    if(a===null||b===null||typeof a!=='object'||typeof b!=='object')return Object.is(a,b);
    if(Array.isArray(a)!==Array.isArray(b)||Array.isArray(a)&&a.length!==b.length)return false;
    const names=Object.keys(a);return names.length===Object.keys(b).length&&names.every(k=>own(b,k)&&checkpointEqual(a[k],b[k]));
  }
  function checkpointPortal(value,catalog){
    checkpointFields(value,['levelId'],['actorId']);
    const levelId=checkpointID(value.levelId),gates=catalog.get(levelId);
    if(!gates)fail('체크포인트 포탈의 원본 목적지 레벨이 없습니다.');
    if(own(value,'actorId')){const actorId=checkpointID(value.actorId);if(!gates.has(actorId))fail('체크포인트 포탈의 원본 도착 관문이 없습니다.');return {levelId,actorId};}
    return {levelId};
  }
  function checkpointPortalCatalog(values){
    const result=new Map();
    for(const value of checkpointList(values,256)){
      checkpointFields(value,['levelId','gateIds']);const levelId=checkpointID(value.levelId),gates=new Set();
      if(result.has(levelId))fail('체크포인트 포탈 원본 레벨이 중복되었습니다.');
      for(const gateID of checkpointList(value.gateIds,256)){const id=checkpointID(gateID);if(gates.has(id))fail('체크포인트 원본 관문이 중복되었습니다.');gates.add(id);}
      result.set(levelId,gates);
    }
    return result;
  }
  function prepareCheckpoint(source,input,options){
    checkpointFields(input,['config','prototypes'],['renderBudget','programs']);
    if(own(source,'visit')||own(source,'gameState')||own(source,'arrivalGateId'))fail('체크포인트 원본에는 방문 또는 시작 효과를 넣을 수 없습니다.');
    checkpointFields(options,['identity','registry','placements','rawPortals','portalCatalog','camera','collected']);
    const {identity}=options,saved=options.registry;
    checkpointFields(saved,['session','levelId','revision','nextGeneration','actors']);
    checkpointID(saved.session);checkpointID(saved.levelId);checkpointInteger(saved.revision,0);checkpointInteger(saved.nextGeneration,1);
    for(const record of checkpointList(saved.actors,256)){
      checkpointFields(record,['id','generation','prototypeId','active'],['parentId']);checkpointInteger(record.generation,0,MAX-1);
    }
    const projected=identity.projection.levels.find(level=>level.levelId===input.config.levelId);
    if(identity.projection.sourceSession!==input.config.session||!projected||!checkpointEqual(saved,projected.registry))fail('체크포인트 등록부와 준비된 identity가 다릅니다.');
    // Actors owns the copied registry. The scalar/array placements are copied
    // separately rather than JSON-cloned so exact finite values, including -0,
    // survive before and after runtime object validation.
    const registry=globalThis.VibeActors.restore(input.config,saved),snapshot=registry.snapshot(),placements=new Map();
    const values=checkpointList(options.placements,256,snapshot.actors.length);
    if(values.length!==snapshot.actors.length)fail('체크포인트 배치와 등록부 순서/개수가 다릅니다.');
    for(let i=0;i<values.length;i++){
      const value=checkpointFields(values[i],['id','position','rotation','scale','scale3']);
      if(value.id!==snapshot.actors[i].id)fail('체크포인트 배치와 등록부 순서가 다릅니다.');
      const placement={position:checkpointVector(value.position,-64,64),rotation:checkpointVector(value.rotation,-360,360),scale:value.scale,scale3:checkpointVector(value.scale3,.05,20)};
      transform({},placement);placements.set(value.id,placement);
    }
    checkpointFields(options.camera,['controller','focus']);
    const ref=options.camera.controller===null?null:checkpointReference(options.camera.controller),focus=checkpointVector(options.camera.focus,-1e6,1e6);
    const controllers=new Set(input.config.catalog.filter(p=>p.controller).map(p=>p.id));
    const expected=snapshot.actors.find(record=>controllers.has(record.prototypeId)&&registry.isActive(registry.reference(record.id)));
    if(ref!==null&&(!registry.isActive(ref)||!controllers.has(registry.resolve(ref).prototypeId))||!checkpointEqual(ref,expected?registry.reference(expected.id):null))fail('체크포인트 카메라와 현재 controller가 다릅니다.');
    const portalCatalog=checkpointPortalCatalog(options.portalCatalog),rawValues=checkpointList(options.rawPortals,256).map(value=>{
      checkpointFields(value,['actorId','portal']);return {actorId:checkpointID(value.actorId),portal:value.portal===null?null:checkpointPortal(value.portal,portalCatalog)};
    });
    const checkpoint={identity,registry:snapshot,placements,camera:{controller:ref,focus},collected:checkpointInteger(options.collected,0,256),portalCatalog,rawValues,rawPortals:new Map(),pendingPortals:new Set(),projected};
    return build(source,input,checkpoint);
  }
  function prepareCheckpointObjects(checkpoint,config,registry,programValues,prototypes){
    const programs=new Map((programValues||[]).map(program=>[program.id,program]));
    const rawGates=[];
    for(const record of registry.snapshot().actors){
      if(record.generation===0)continue;
      const witness=checkpoint.identity.lookupGeneration(config.levelId,record.generation);
      if(!witness)fail('체크포인트 생성 원본이 없습니다.');
      const index=Number.parseInt(record.id.slice(record.id.lastIndexOf('_')+1),36),node=witness.nodes[index];
      if(!node||record.prototypeId!==node.prototypeId)fail('체크포인트 생성 노드와 원본이 다릅니다.');
      if(witness.kind==='raw'){
        if(globalThis.VibeComponents.objectHasRole(prototypes.get(record.prototypeId).object,'exit'))rawGates.push(record);
      }else{
        const program=programs.get(witness.programId),programNode=program?.nodes?.[index];
        if(!programNode||programNode.id!==node.id||programNode.prototypeId!==record.prototypeId)fail('체크포인트 프로그램 노드 원본이 다릅니다.');
        if(own(programNode,'portal')){
          if(!globalThis.VibeComponents.objectHasRole(prototypes.get(record.prototypeId).object,'exit'))fail('체크포인트 프로그램 포탈은 출구 역할에만 둘 수 있습니다.');
          checkpoint.pendingPortals.add(record.id);
        }
      }
    }
    if(rawGates.length!==checkpoint.rawValues.length)fail('체크포인트 raw 관문 포탈 목록이 완전하지 않습니다.');
    for(let i=0;i<rawGates.length;i++){
      const record=rawGates[i],value=checkpoint.rawValues[i],prototype=prototypes.get(record.prototypeId).object;
      if(record.id!==value.actorId)fail('체크포인트 raw 관문 순서가 다릅니다.');
      if(value.portal===null){if(own(prototype,'portal'))fail('원본 raw 관문의 포탈을 누락할 수 없습니다.');}
      else checkpoint.rawPortals.set(record.id,value.portal);
    }
    delete checkpoint.rawValues;
  }
  function finishCheckpoint(candidate,input){
    // Consume the private brand before touching input; failed completion cannot
    // be retried with a partly inspected preparation or a caller-made facade.
    const checkpoint=candidate&&typeof candidate==='object'?checkpointStages.get(candidate):null;
    if(!checkpoint)fail('다른 lifecycle 후보이거나 이미 사용한 후보입니다.');
    checkpointStages.delete(candidate);
    checkpointFields(input,['history','instances']);
    if(!checkpointEqual(candidate.registry.snapshot(),checkpoint.registry))fail('체크포인트 준비 도중 등록부가 변경되었습니다.');
    historyPreflight(input.history);
    if(input.history.complete!==true||input.history.initialNextGeneration!==1||input.history.omittedFromGeneration!==null)fail('체크포인트에는 완전한 생성 이력이 필요합니다.');
    for(const witness of checkpointList(input.history.generations,generationHistoryLimits.generations)){
      checkpointInteger(witness.generation,1,MAX-1);
      if(witness.kind==='raw')for(const [index,node]of checkpointList(witness.nodes,generationHistoryLimits.nodes,1).entries())if(index)checkpointInteger(node.parentIndex,0,witness.nodes.length-1);
    }
    // The enclosing Simulation has checked the saved source session and made
    // this owned target-session header. Compare all generation witnesses too.
    if(!checkpointEqual(input.history.generations,checkpoint.projected.generations))fail('체크포인트 생성 이력과 준비된 identity가 다릅니다.');
    const instances=checkpointList(input.instances,256),programs=new Map(checkpoint.programs.map(program=>[program.id,program])),portals=new Map();
    for(const item of instances){
      checkpointFields(item,['programId','root','nodes','bindings'],['started','variables','once']);
      const program=programs.get(checkpointID(item.programId));if(!program)fail('체크포인트 프로그램 원본이 없습니다.');
      const root=checkpointReference(item.root);checkpointInteger(root.generation,1,MAX-1);
      checkpointFields(item.bindings,['actors','variables','signals','portals']);
      const declared=(program.inputs?.portals||[]).map(input=>input.id),values=checkpointFields(item.bindings.portals,declared),ownedPortals=new Map();
      for(const id of declared)ownedPortals.set(id,checkpointPortal(values[id],checkpoint.portalCatalog));
      const nodes=checkpointList(item.nodes,64,program.nodes.length);
      if(nodes.length!==program.nodes.length)fail('체크포인트 프로그램 노드 수가 다릅니다.');
      for(let i=0;i<nodes.length;i++){
        const node=checkpointFields(nodes[i],['id','ref']),ref=checkpointReference(node.ref),sourceNode=program.nodes[i];
        if(!own(sourceNode,'portal'))continue;
        checkpointFields(sourceNode.portal,['levelId']);
        if(typeof sourceNode.portal.levelId!=='string'||!sourceNode.portal.levelId.startsWith('binding:'))fail('프로그램 관문의 포탈 입력 원본을 확인하세요.');
        const portal=ownedPortals.get(sourceNode.portal.levelId.slice(8));if(!portal)fail('체크포인트 프로그램 관문의 포탈 입력이 없습니다.');
        if(candidate.registry.exists(ref)){
          if(!checkpoint.pendingPortals.has(ref.actorId)||portals.has(ref.actorId))fail('체크포인트 프로그램 관문 출처가 다릅니다.');
          portals.set(ref.actorId,portal);
        }
      }
    }
    const generationHistory=importGenerationHistory(input.history,candidate.config,checkpoint.registry,checkpoint.programs,instances);
    if(portals.size!==checkpoint.pendingPortals.size)fail('체크포인트 프로그램 관문 포탈이 누락되었습니다.');
    const objects=checkpoint.registry.actors.map(record=>checkpoint.makeObject(record,checkpoint.placements.get(record.id),portals.get(record.id)||checkpoint.rawPortals.get(record.id),false));
    for(const object of objects)if(own(object,'portal'))checkpointPortal(object.portal,checkpoint.portalCatalog);
    candidate.checkObjects(objects);
    // The owner applies final portals to its private authored/cache objects,
    // then checks draw using actual hidden and behavior visibility state.
    candidate.objects=objects;candidate.generationHistory=generationHistory;
    return candidate;
  }
  globalThis.VibeSimulationLifecycle={create,staticContext,generationHistoryLimits,prepareCheckpoint,finishCheckpoint};
})();
