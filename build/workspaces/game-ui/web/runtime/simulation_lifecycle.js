/* Immutable prototype inputs and local placements for the runtime world.
 * This internal contract does not extend the authoring scene format. */
(() => {
  'use strict';
  const own=(o,k)=>Object.hasOwn(o,k),clone=v=>JSON.parse(JSON.stringify(v));
  const placementFields=['x','y','z','rotation','scale','scale3'];
  function fail(message){throw new Error('실행 원본: '+message);}
  function fields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||required.some(k=>!own(value,k))||Object.keys(value).some(k=>!required.includes(k)&&!optional.includes(k)))fail('필수 속성과 자료 형식을 확인하세요.');
  }
  function vector(value,min,max){if(!Array.isArray(value)||value.length!==3||[0,1,2].some(i=>!own(value,i)||!Number.isFinite(value[i])||value[i]<min||value[i]>max))fail('벡터 범위를 확인하세요.');return value.slice();}
  function controller(object){return object.type==='player'||!!object.components?.controller;}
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
  function create(source,input){
    fields(input,['config','prototypes'],['visit','renderBudget','programs']);
    if(input.programs!==undefined){
      if(own(input,'visit')!==own(source,'visit'))fail('프로그램 방문 객체와 행동 상태를 함께 복원하세요.');
      if(own(input,'visit')&&(!source.visit?.logic||!own(source.visit.logic,'instances')))fail('프로그램 방문 행동 instances가 필요합니다.');
    }
    if(!Array.isArray(input.prototypes)||input.prototypes.length>4352)fail('원본 목록은 4,352개까지입니다.');
    const config=clone(input.config),initialRegistry=globalThis.VibeActors.create(input.config),prototypes=new Map(),sourceObjects=new Map(source.objects.map(o=>[o.id,o]));
    if(sourceObjects.size!==source.objects.length||initialRegistry.snapshot().actors.length!==source.objects.length)fail('제작 객체와 초기 등록부가 다릅니다.');
    const validate=(value,parented=false)=>globalThis.VibeEngine.validateRuntimeObject(value,source.assets||[],{parented});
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
    const prototypeObjects=globalThis.VibeEngine.validateRuntimeObjects(input.prototypes.map(item=>item.object),source.assets||[],{parented:true});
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
    if(own(input,'visit')){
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
    function objectFor(record,values,portal){
      const sourceObject=record.generation===0?sourceObjects.get(record.id):prototypes.get(record.prototypeId).object;
      let object={...clone(sourceObject),id:record.id};delete object.parentId;
      if(record.parentId!==undefined)object.parentId=record.parentId;
      if(values)object=transform(object,values);
      if(portal!==undefined)object.portal=clone(portal);
      return validate(object);
    }
    const objects=registry.snapshot().actors.map(record=>objectFor(record,restoredPlacements?.get(record.id),restoredPortals.get(record.id)));
    checkObjects(objects);
    return {
      config,registry,objects,camera,collected,...(input.programs!==undefined?{programs:ownedPrograms}:{}),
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
  }
  globalThis.VibeSimulationLifecycle={create};
})();
