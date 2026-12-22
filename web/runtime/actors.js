/* Runtime actor identity and membership only. Physics, behavior and rendering
 * prepare their resources before committing one of these opaque plans. */
(() => {
  'use strict';
  const ID=/^[A-Za-z0-9_-]{1,64}$/, MAX=Number.MAX_SAFE_INTEGER;
  const LIMITS=Object.freeze({actors:256,catalog:4352,depth:32});
  const own=(o,k)=>Object.hasOwn(o,k);
  function fail(message){throw new Error('실행 액터: '+message);}
  function object(value,required,optional=[]){
    if(value===null||typeof value!=='object'||Array.isArray(value)||
      ![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('객체 형식을 확인하세요.');
    const names=Object.getOwnPropertyNames(value);
    if(Object.getOwnPropertySymbols(value).length||names.some(k=>!required.includes(k)&&!optional.includes(k))||required.some(k=>!own(value,k)))fail('필수 속성과 알 수 없는 속성을 확인하세요.');
    for(const k of names){const d=Object.getOwnPropertyDescriptor(value,k);if(!d.enumerable||!own(d,'value'))fail('JSON 데이터 속성만 사용할 수 있습니다.');}
    return value;
  }
  function identifier(value){if(typeof value!=='string'||!ID.test(value))fail('ID는 영문·숫자·밑줄·하이픈 1~64자여야 합니다.');return value;}
  function integer(value,min,max=MAX){if(!Number.isSafeInteger(value)||value<min||value>max)fail('정수 범위를 확인하세요.');return value;}
  function boolean(value){if(typeof value!=='boolean')fail('활성 여부는 불리언이어야 합니다.');return value;}
  function array(value,min,max){if(!Array.isArray(value)||value.length<min||value.length>max)fail('배열 개수 범위를 확인하세요.');for(let i=0;i<value.length;i++)if(!own(value,i))fail('배열에 빈 항목을 둘 수 없습니다.');return value;}
  function freeze(value){if(value&&typeof value==='object'){for(const item of Object.values(value))freeze(item);Object.freeze(value);}return value;}
  function copy(value){return JSON.parse(JSON.stringify(value));}
  function referenceValue(ref){
    if(ref===null)return null;
    object(ref,['session','levelId','actorId','generation']);
    identifier(ref.session);identifier(ref.levelId);identifier(ref.actorId);integer(ref.generation,0);
    return ref;
  }
  function actorRecord(value,seed=false){
    object(value,seed?['id','prototypeId','active']:['id','generation','prototypeId','active'],['parentId']);
    const next={id:identifier(value.id),generation:seed?0:integer(value.generation,0,MAX-1),prototypeId:identifier(value.prototypeId),active:boolean(value.active)};
    if(own(value,'parentId'))next.parentId=identifier(value.parentId);
    return Object.freeze(next);
  }
  function configValue(config){
    object(config,['session','levelId','catalog','actors'],['projectVersion']);
    const session=identifier(config.session),levelId=identifier(config.levelId),catalog=new Map(),seeds=new Map();
    const projectVersion=own(config,'projectVersion')?integer(config.projectVersion,1,37):null;
    for(const entry of array(config.catalog,0,LIMITS.catalog)){
      object(entry,['id','controller']);const id=identifier(entry.id);
      if(catalog.has(id))fail('중복 prototype ID입니다: '+id);
      catalog.set(id,Object.freeze({id,controller:boolean(entry.controller)}));
    }
    for(const entry of array(config.actors,0,LIMITS.actors)){
      const actor=actorRecord(entry,true);if(seeds.has(actor.id))fail('중복 액터 ID입니다: '+actor.id);seeds.set(actor.id,actor);
    }
    validateForest(seeds,catalog);
    return {session,levelId,catalog,seeds,...(projectVersion===null?{}:{projectVersion})};
  }
  function validateForest(actors,catalog){
    if(actors.size>LIMITS.actors)fail('살아 있는 액터는 256개까지입니다.');
    const active=new Map(),depths=new Map(),visiting=new Set();let controllers=0;
    function visit(actor){
      if(active.has(actor.id))return;
      if(visiting.has(actor.id))fail('부모 순환입니다: '+actor.id);
      if(!catalog.has(actor.prototypeId))fail('prototype을 찾을 수 없습니다: '+actor.prototypeId);
      visiting.add(actor.id);
      let depth=1,parentActive=true;
      if(actor.parentId!==undefined){
        const parent=actors.get(actor.parentId);if(!parent)fail('부모 액터를 찾을 수 없습니다: '+actor.parentId);
        visit(parent);depth=depths.get(parent.id)+1;parentActive=active.get(parent.id);
      }
      if(depth>LIMITS.depth)fail('부모 깊이는 32까지입니다.');
      const enabled=actor.active&&parentActive;
      if(enabled&&catalog.get(actor.prototypeId).controller&&++controllers>1)fail('활성 controller는 하나까지입니다.');
      active.set(actor.id,enabled);depths.set(actor.id,depth);visiting.delete(actor.id);
    }
    for(const actor of actors.values())visit(actor);
    return active;
  }
  function dynamicIdentity(actor){
    const match=/^rt_([1-9a-z][0-9a-z]*)_([0-9a-z]+)$/.exec(actor.id);
    if(!match)fail('생성 액터 ID 형식을 확인하세요.');
    const generation=parseInt(match[1],36),ordinal=parseInt(match[2],36);
    if(!Number.isSafeInteger(generation)||generation!==actor.generation||generation.toString(36)!==match[1]||!Number.isSafeInteger(ordinal)||ordinal<0||ordinal>=LIMITS.actors||ordinal.toString(36)!==match[2])fail('생성 액터 ID와 세대를 확인하세요.');
    return ordinal;
  }
  function stateValue(config,snapshot){
    object(snapshot,['session','levelId','revision','nextGeneration','actors']);
    if(snapshot.session!==config.session||snapshot.levelId!==config.levelId)fail('다른 실행 또는 레벨의 snapshot입니다.');
    const revision=integer(snapshot.revision,0),nextGeneration=integer(snapshot.nextGeneration,1),actors=new Map();
    for(const entry of array(snapshot.actors,0,LIMITS.actors)){
      const actor=actorRecord(entry);if(actors.has(actor.id))fail('중복 액터 ID입니다: '+actor.id);
      const seed=config.seeds.get(actor.id);
      if(actor.generation===0){
        if(!seed||actor.prototypeId!==seed.prototypeId||actor.parentId!==seed.parentId)fail('제작 액터의 원본 identity가 다릅니다.');
      }else{
        if(seed||actor.generation>=nextGeneration)fail('생성 액터의 세대가 유효하지 않습니다.');
        dynamicIdentity(actor);
      }
      actors.set(actor.id,actor);
    }
    const active=validateForest(actors,config.catalog);
    for(const actor of actors.values())if(actor.generation>0){
      const ordinal=dynamicIdentity(actor),parent=actors.get(actor.parentId);
      if(ordinal===0){
        if(parent&&parent.generation>=actor.generation)fail('생성 루트의 부모는 이전 세대여야 합니다.');
      }else if(!parent||parent.generation!==actor.generation)fail('생성 자손은 같은 세대의 루트에 연결해야 합니다.');
      if(!actors.has('rt_'+actor.generation.toString(36)+'_0'))fail('생성 세대의 루트가 없습니다.');
    }
    return {revision,nextGeneration,actors,active};
  }
  function registry(config,input){
    const context=configValue(config);
    let state=input===undefined?{revision:0,nextGeneration:1,actors:new Map(context.seeds),active:validateForest(context.seeds,context.catalog)}:stateValue(context,input);
    const plans=new WeakMap();
    function ref(actor){return Object.freeze({session:context.session,levelId:context.levelId,actorId:actor.id,generation:actor.generation});}
    function find(value){
      const r=referenceValue(value);if(!r||r.session!==context.session||r.levelId!==context.levelId)return null;
      const actor=state.actors.get(r.actorId);return actor?.generation===r.generation?actor:null;
    }
    function snapshot(value=state){return freeze({session:context.session,levelId:context.levelId,revision:value.revision,nextGeneration:value.nextGeneration,actors:[...value.actors.values()].map(a=>({...a}))});}
    function plan(next,rootID=null){
      const active=validateForest(next.actors,context.catalog),added=[],removed=[],activated=[],deactivated=[];
      let changed=next.nextGeneration!==state.nextGeneration;
      for(const actor of next.actors.values()){
        const before=state.actors.get(actor.id);
        if(!before){added.push(ref(actor));changed=true;}
        else {
          if(actor.active!==before.active)changed=true;
          if(active.get(actor.id)!==state.active.get(actor.id))(active.get(actor.id)?activated:deactivated).push(ref(actor));
        }
      }
      for(const actor of state.actors.values())if(!next.actors.has(actor.id)){removed.push(ref(actor));changed=true;}
      if(changed&&state.revision===MAX)fail('변경 revision 한도에 도달했습니다.');
      const candidate={...next,revision:state.revision+(changed?1:0),active};
      const result=freeze({changed,rootRef:rootID?ref(candidate.actors.get(rootID)):null,added,removed,activated,deactivated,snapshot:snapshot(candidate)});
      const token=Object.freeze(Object.create(null));plans.set(token,{revision:state.revision,candidate,result});return token;
    }
    function planned(token){
      const entry=token&&typeof token==='object'?plans.get(token):null;
      if(!entry)fail('다른 등록부의 계획이거나 이미 사용한 계획입니다.');
      if(entry.revision!==state.revision)fail('오래된 변경 계획입니다.');
      return entry;
    }
    function planSpawn(request){
      object(request,['nodes','parent']);const nodes=array(request.nodes,1,LIMITS.actors);
      if(state.actors.size+nodes.length>LIMITS.actors)fail('살아 있는 액터는 256개까지입니다.');
      const parent=find(request.parent);if(request.parent!==null&&!parent)fail('생성 부모가 살아 있지 않습니다.');
      const prepared=nodes.map((node,index)=>{
        object(node,index===0?['prototypeId']:['prototypeId','parentIndex'],['active']);
        const prototypeId=identifier(node.prototypeId),active=own(node,'active')?boolean(node.active):true;
        if(!context.catalog.has(prototypeId))fail('prototype을 찾을 수 없습니다: '+prototypeId);
        return {prototypeId,active,...(index===0?{}:{parentIndex:integer(node.parentIndex,0,nodes.length-1)})};
      });
      let generation=state.nextGeneration,ids;
      while(generation<MAX){
        ids=prepared.map((_,i)=>'rt_'+generation.toString(36)+'_'+i.toString(36));
        if(!ids.some(id=>context.seeds.has(id)||state.actors.has(id)))break;
        generation++;
      }
      if(generation>=MAX)fail('생성 세대 한도에 도달했습니다.');
      const actors=new Map(state.actors);
      for(let i=0;i<prepared.length;i++){
        const node=prepared[i],parentId=i===0?parent?.id:ids[node.parentIndex];
        actors.set(ids[i],Object.freeze({id:ids[i],generation,prototypeId:node.prototypeId,active:node.active,...(parentId===undefined?{}:{parentId})}));
      }
      return plan({actors,nextGeneration:generation+1},ids[0]);
    }
    function planDestroy(value){
      const actor=find(value),actors=new Map(state.actors);
      if(actor){
        const removed=new Set([actor.id]);let changed=true;
        while(changed){changed=false;for(const item of actors.values())if(item.parentId!==undefined&&removed.has(item.parentId)&&!removed.has(item.id)){removed.add(item.id);changed=true;}}
        for(const id of removed)actors.delete(id);
      }
      return plan({actors,nextGeneration:state.nextGeneration});
    }
    function planSetActive(value,enabled){
      boolean(enabled);const actor=find(value);if(!actor)fail('활성 대상을 찾을 수 없습니다.');
      const actors=new Map(state.actors);actors.set(actor.id,Object.freeze({...actor,active:enabled}));
      return plan({actors,nextGeneration:state.nextGeneration});
    }
    return Object.freeze({
      planSpawn,planDestroy,planSetActive,
      inspectPlan:token=>freeze(copy(planned(token).result)),
      commit(token){const entry=planned(token);plans.delete(token);state=entry.candidate;return freeze(copy(entry.result));},
      reference(id){identifier(id);const actor=state.actors.get(id);return actor?ref(actor):null;},
      exists:value=>find(value)!==null,
      isActive(value){const actor=find(value);return actor?state.active.get(actor.id):false;},
      resolve(value){const actor=find(value);return actor?Object.freeze({...actor,effectiveActive:state.active.get(actor.id)}):null;},
      snapshot:()=>snapshot()
    });
  }
  globalThis.VibeActors=Object.freeze({
    create:config=>registry(config),
    restore(config,snapshot){if(snapshot===undefined)fail('복원할 snapshot이 필요합니다.');return registry(config,snapshot);},
    limits:LIMITS
  });
})();
