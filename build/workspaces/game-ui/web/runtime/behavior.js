/* Bounded FIFO interpreter for validated data. Deliberately has no code or I/O API. */
(() => {
  'use strict';
  function create(scene,perform,projectFunctions=[],readProperty,transforms={},lifecycle=null,programs) {
    const schema=globalThis.VibeComponents, logic=scene.logic || {version:1,variables:[],rules:[]};
    const programMode=programs!==undefined, catalog=new Map((programs||[]).map(p=>{const value=JSON.parse(JSON.stringify(p));function freeze(v){if(v&&typeof v==='object'){for(const x of Object.values(v))freeze(x);Object.freeze(v);}}freeze(value);return [value.id,value];}));
    let instances=new Map(), eventSequence=0, behaviorRevision=0;
    const own=(o,k)=>Object.hasOwn(o,k), copy=v=>JSON.parse(JSON.stringify(v));
    const contextKey=ref=>ref===null?null:JSON.stringify([ref.session,ref.levelId,ref.actorId,ref.generation]);
    const frameContext=frame=>frame?.context===undefined?null:frame.context;
    const instanceFor=(key,all=instances)=>{const item=all.get(key);if(!item)throw new Error('삭제된 프로그램 문맥입니다.');return item;};
    // UI actions have their own dialect. Actor/instance context still selects
    // storage and lifetime; world event subscriptions create fresh rule frames.
    const version=frame=>frame?.actionVersion??(frameContext(frame)===null?logic.version:7);
    function actorNamed(id,frame){
      if(frameContext(frame)===null)return lifecycle?lifecycle.reference(id):id;
      const item=instanceFor(frame.context);
      if(id.startsWith('binding:')){const key=id.slice(8);if(!own(item.bindings.actors,key))throw new Error('액터 입력이 없습니다: '+id);return item.bindings.actors[key];}
      const ref=item.nodes.get(id);if(!ref)throw new Error('프로그램 액터가 없습니다: '+id);return ref;
    }
    if(lifecycle)for(const name of ['reference','resolve','exists','isActive','object','spawn','destroy','setActive'])if(typeof lifecycle[name]!=='function')throw new Error('객체 수명 실행기가 없습니다: '+name);
    function actorReference(value){
      if(!lifecycle)throw new Error('객체 수명 실행기가 없습니다.');
      lifecycle.exists(value); // Syntax validation also accepts null and dead weak references.
      return value===null?null:Object.freeze({...value});
    }
    function checkedValue(value,definition){
      if(lifecycle&&definition.type==='actor')return actorReference(value);
      return schema.value(value,definition);
    }
    function same(a,b){return a===b||(!!lifecycle&&a!==null&&b!==null&&typeof a==='object'&&typeof b==='object'&&a.session===b.session&&a.levelId===b.levelId&&a.actorId===b.actorId&&a.generation===b.generation);}
    const definitions=new Map(logic.variables.map(v=>[schema.ref(v),v]));
    const advanced=logic.version>=3,functions=new Map((logic.functions||[]).map(f=>[f.id,f])),shared=new Map(projectFunctions.map(f=>[f.id,f]));
    const saved=scene.visit?.logic;
    const state={variables:Object.create(null),once:[],visible:Object.create(null),collision:Object.create(null),transforms:Object.create(null)};
    for(const [key,v] of definitions){if(lifecycle&&v.scope==='entity'&&!lifecycle.exists(lifecycle.reference(v.owner)))continue;let initial=v.initial;if(saved?.variables&&Object.hasOwn(saved.variables,key))initial=saved.variables[key];if(v.scope==='game'&&scene.gameState&&Object.hasOwn(scene.gameState,key))initial=scene.gameState[key];state.variables[key]=checkedValue(initial,v);}
    const ruleIDs=new Set(logic.rules.map(r=>r.id)),actors=new Map(scene.objects.map(o=>[o.id,o]));
    const object=id=>lifecycle?lifecycle.object(id):actors.get(id);
    const once=new Set((saved?.once||[]).filter(id=>ruleIDs.has(id)));
    for(const name of ['visible','collision'])for(const [id,value] of Object.entries(saved?.[name]||{})){if(!object(id)||typeof value!=='boolean')throw new Error('잘못된 방문 행동 상태입니다.');state[name][id]=value;}
    for(const [id,value] of Object.entries(saved?.transforms||{})) {
      const o=object(id);if(!o||!value||typeof value!=='object')throw new Error('잘못된 방문 변환 상태입니다.');
      const copy={};for(const key of Object.keys(value)){const v=value[key],min=key==='rotation'?-360:-64,max=key==='rotation'?360:64;if(!['position','rotation'].includes(key)||!Array.isArray(v)||v.length!==3||v.some(n=>!Number.isFinite(n)||n<min||n>max)||(key==='position'&&!o.parentId&&(v[1]<0||v[1]>12)))throw new Error('방문 변환 범위를 확인하세요.');copy[key]=v.slice();}state.transforms[id]=copy;
    }
    let queue=[{type:'start',context:null,serial:++eventSequence}], spent=0, activeRule='', previousTriggers=new Set(),previousContacts=new Set();
    const timerTimes=new Map(logic.rules.filter(r=>r.event.type==='timer').map(r=>[r.id,0]));
    function use(){if(++spent>2048)throw new Error('행동 처리 예산 2,048을 초과했습니다 (규칙 '+(activeRule||'이벤트')+'). 신호·변수 변경의 순환을 확인하세요.');}
    function enqueue(event){
      use();
      if(lifecycle&&!Object.hasOwn(event,'sourceRef')){
        const owner=event.source||(event.type==='change'&&definitions.get(event.variable)?.owner);
        if(owner)event={...event,sourceRef:lifecycle.reference(owner)};
      }
      queue.push({...event,serial:++eventSequence});
    }
    function address(key,frame,kind='variable'){
      if(typeof key!=='string'||kind==='variable'&&key.startsWith('local:'))throw new Error('입력에는 지속 슬롯이 필요합니다.');
      const context=frameContext(frame),item=context===null?null:instanceFor(context);
      if(item&&key.startsWith('binding:')){
        const map=kind==='variable'?item.bindings.variables:item.bindings.signals,name=key.slice(8);
        if(!own(map,name))throw new Error('입력 연결을 찾을 수 없습니다: '+key);
        return map[name];
      }
      return {instance:item?item.root:null,[kind==='variable'?'key':'name']:key};
    }
    function addressedSlot(at,all=instances,base=state.variables,access=lifecycle){
      const item=at.instance===null?null:instanceFor(contextKey(at.instance),all);
      if(item&&!access.exists(item.root))throw new Error('변수 연결 소유자가 삭제됐습니다.');
      const definition=(item?item.definitions:definitions).get(at.key);
      if(!definition)throw new Error('변수를 찾을 수 없습니다: '+at.key);
      const owner=definition.scope==='entity'?(item?item.nodes.get(definition.owner):access?.reference(definition.owner)):null;
      if(access&&definition.scope==='entity'&&!access.exists(owner))throw new Error('변수 소유 액터가 없습니다: '+at.key);
      return {values:item?item.variables:base,definition,local:false,address:at,owner};
    }
    function storage(key,frame){
      if(key.startsWith('local:')){if(!frame||!frame.definitions?.has(key))throw new Error('지역 변수를 찾을 수 없습니다: '+key);return {values:frame.values,definition:frame.definitions.get(key),local:true,key};}
      if(frame?.project)throw new Error('프로젝트 공용 함수에서는 지역 변수만 접근할 수 있습니다: '+key);
      const at=address(key,frame);return {...addressedSlot(at),key:at.key};
    }
    function read(key,frame){const slot=storage(key,frame);return slot.values[slot.key];}
    function changeEvent(slot,old,next){return {type:'change',variable:slot.key,address:slot.address,old,new:next,...(slot.owner?{sourceRef:slot.owner}:{})};}
    function set(key,next,frame){const slot=storage(key,frame);next=checkedValue(next,slot.definition);const old=slot.values[slot.key];if(!same(old,next)){slot.values[slot.key]=next;if(!slot.local)enqueue(changeEvent(slot,old,next));}}
    function signalType(at,all=instances){
      const item=at.instance===null?null:instanceFor(contextKey(at.instance),all);
      const source=item?item.program.logic:logic;
      return (source.signals||[]).find(s=>s.name===at.name)?.type||'none';
    }
    const sameAddress=(a,b,field)=>!!a&&!!b&&same(a.instance,b.instance)&&a[field]===b[field];
    const compare={eq:same,ne:(a,b)=>!same(a,b),lt:(a,b)=>a<b,lte:(a,b)=>a<=b,gt:(a,b)=>a>b,gte:(a,b)=>a>=b};
    function matches(r,e,frame){
      const own=r.event,ctx=frameContext(frame);
      if(own.type!==e.type)return false;
      if(own.type==='start')return e.context===ctx;
      if(own.type==='timer')return e.context===ctx&&e.rule===r.id;
      if(own.source){const ref=actorNamed(own.source,frame);if(lifecycle?!same(ref,e.sourceRef||lifecycle.reference(e.source)):own.source!==e.source)return false;}
      if(own.variable&&!sameAddress(address(own.variable,frame),e.address||{instance:null,key:e.variable},'key'))return false;
      if(own.name&&!sameAddress(address(own.name,frame,'signal'),e.address||{instance:null,name:e.name},'name'))return false;
      return true;
    }
    function evaluate(node,event,frame) {
      if(version(frame)===1)return node;
      use();let result;
      if(frame?.project&&['actor','event'].includes(node?.kind))throw new Error('프로젝트 공용 함수에는 액터·이벤트 값을 인자로 전달하세요.');
      if(node===null||typeof node!=='object')result=node;
      else if(node.kind==='literal')result=node.value;
      else if(node.kind==='variable')result=read(node.variable,frame);
      else if(node.kind==='parameter')result=frame?.parameters[node.parameter];
      else if(node.kind==='actor')result=actorNamed(node.actor,frame);
      else if(node.kind==='event')result=node.field==='actor'?(lifecycle?(event?.sourceRef??null):event?.source):node.field==='other'&&lifecycle?(event?.otherRef??null):event?.[node.field];
      else if(node.kind==='property'){
        let id;
        try {
          if(lifecycle&&['actor.exists','actor.active'].includes(node.property)){
            const ref=actorReference(evaluate(node.target,event,frame));
            return node.property==='actor.exists'?lifecycle.exists(ref):lifecycle.isActive(ref);
          }
          const info=schema.propertyByID.get(node.property);
          if((frame?.project?5:version(frame))<5||!info)throw new Error('지원하지 않는 액터 속성입니다.');
          if(typeof readProperty!=='function')throw new Error('속성 조회 실행기가 없습니다.');
          if(!lifecycle&&(!['actor','parameter','event'].includes(node.target?.kind)||(node.target.kind==='event'&&node.target.field!=='actor')))throw new Error('속성 대상에는 actor 참조가 필요합니다.');
          const actor=actorValue(node.target,event,frame,false,false,info.requires?[info.requires]:[]);id=actor.id;
          result=readProperty(node.property,id);
          if(typeof result!==info.type)throw new Error('속성 반환 타입은 '+info.type+'이어야 합니다.');
          schema.scalar(result);
        }catch(error){throw new Error('속성 '+node.property+' 대상 '+(id||JSON.stringify(node.target))+': '+error.message);}
      }
      else if(node.kind==='operation'){
        const args=node.args,first=evaluate(args[0],event,frame);
        if(node.op==='and'&&!first)return false;
        if(node.op==='or'&&first)return true;
        const second=args.length>1?evaluate(args[1],event,frame):undefined;
        switch(node.op){
          case 'add':result=first+second;break;
          case 'subtract':result=first-second;break;
          case 'multiply':result=first*second;break;
          case 'divide':case 'modulo':
            if(second===0)throw new Error(node.op==='divide'?'0으로 나눌 수 없습니다.':'0으로 나머지를 구할 수 없습니다.');
            result=node.op==='divide'?first/second:first%second;break;
          case 'min':result=Math.min(first,second);break;
          case 'max':result=Math.max(first,second);break;
          case 'negate':result=-first;break;
          case 'abs':result=Math.abs(first);break;
          case 'clamp':{
            const third=evaluate(args[2],event,frame);
            if(second>third)throw new Error('clamp 최솟값이 최댓값보다 큽니다.');
            result=Math.min(Math.max(first,second),third);break;
          }
          case 'not':result=!first;break;
          case 'and':case 'or':result=second;break;
          case 'concat':result=first+second;break;
          default:
            if(!Object.hasOwn(compare,node.op))throw new Error('지원하지 않는 수식 연산입니다.');
            result=compare[node.op](first,second);
        }
      }else throw new Error('지원하지 않는 수식 노드입니다.');
      if(lifecycle&&(result===null||typeof result==='object'))return actorReference(result);
      schema.scalar(result);return result;
    }
    function actorValue(node,event,frame,raw=false,collision=false,requires=[]){
      if(!lifecycle&&frame?.project&&node?.kind!=='parameter')throw new Error('프로젝트 공용 함수의 대상에는 actor 인자를 사용하세요.');
      let id,actor;
      if(lifecycle){
        const ref=actorReference(raw&&typeof node==='string'?actorNamed(node,frame):evaluate(node,event,frame));
        const resolved=lifecycle.resolve(ref);id=resolved?.id;actor=resolved&&object(id);
      }else {id=raw&&typeof node==='string'?node:evaluate(node,event,frame);actor=actors.get(id);}
      if(!actor)throw new Error('대상 액터를 찾을 수 없습니다: '+id);
      if(collision&&!schema.hasCollision(actor))throw new Error('대상 액터에 충돌체가 없습니다: '+id);
      const available=schema.capabilities(actor);
      for(const name of requires){
        const present=name==='body'&&typeof readProperty==='function'?readProperty('has.body',id):available.has(name);
        if(present!==true)throw new Error('대상 액터에 '+name+' 기능이 없습니다: '+id);
      }
      return actor;
    }
    function concrete(a,event,frame,resolvedActor){
      if(version(frame)<3)return a;
      if(['visible','collision','move','rotate'].includes(a.type)){
        const actor=resolvedActor||actorValue(a.target,event,frame,true,a.type==='collision');
        if(a.type==='visible'||a.type==='collision'){
          const enabled=evaluate(a.enabled,event,frame);if(typeof enabled!=='boolean')throw new Error('켜기는 불리언이어야 합니다.');
          return {...a,target:actor.id,enabled};
        }
        // All axes are calculated before one transform is submitted to the simulation.
        const value=a.value.map(node=>evaluate(node,event,frame));
        for(const [axis,n] of value.entries()){
          const min=a.type==='rotate'?-360:a.type==='move'&&axis===1&&!actor.parentId?0:-64;
          const max=a.type==='rotate'?360:a.type==='move'&&axis===1&&!actor.parentId?12:64;
          if(!Number.isFinite(n)||n<min||n>max)throw new Error(a.type+' 축 '+axis+' 값은 '+min+'~'+max+' 범위여야 합니다.');
        }
        return {...a,target:actor.id,value};
      }
      if(['message','win','lose'].includes(a.type)){
        let text;if(typeof a.text==='string'){use();text=a.text;}else text=evaluate(a.text,event,frame);
        if(typeof text!=='string'||!text.trim()||[...text].length>240)throw new Error('안내는 비어 있지 않은 문자열이어야 합니다.');
        return {...a,text};
      }
      if(a.type==='portal'&&a.levelId.startsWith('binding:'))return {...a,...portalValue({levelId:a.levelId},frame)};
      return a;
    }
    // Explicit continuations keep private call frames alive across simulation ticks.
    const records=new Set(),named=new Map(),channels=new Map();
    let clock=0,tickID=0,sequence=0,currentFlow=null;
    let previousTriggerPairs=new Map(),previousContactPairs=new Map();
    // Level-local addresses match the compiler's body namespaces. Execution
    // context/dialect remain separate: a project function can run for a prefab
    // instance or a legacy caller without becoming that caller's code body.
    let originLevelId=lifecycle?.snapshot?.().levelId??null,uiRoots=null;
    const originIdentifier=v=>typeof v==='string'&&/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(v);
    const bodyAddress=(container,containerId,kind,id)=>({container,...(containerId?{containerId}:{}),kind,id});
    function contextBody(kind,id,context=null){
      return context===null?bodyAddress('world','',kind,id):bodyAddress('program',instanceFor(context).program.id,kind,id);
    }
    function bindUIActions(levelId,entries){
      if(uiRoots!==null||sequence!==0)throw new Error('UI 실행 출처는 실행 전에 한 번만 연결할 수 있습니다.');
      if(!originIdentifier(levelId)||(originLevelId!==null&&originLevelId!==levelId))throw new Error('UI 실행 출처 레벨이 다릅니다.');
      if(!Array.isArray(entries)||entries.length>512)throw new Error('UI 실행 출처 목록을 확인하세요.');
      const pending=new Map();
      for(const entry of entries){
        shape(entry,['screenId','nodeId','actions']);
        if(!originIdentifier(entry.screenId)||!originIdentifier(entry.nodeId)||!Array.isArray(entry.actions)||entry.actions.length<1||entry.actions.length>16)throw new Error('UI 실행 출처 본문을 확인하세요.');
        const key=JSON.stringify([entry.screenId,entry.nodeId]);
        if(pending.has(key))throw new Error('중복된 UI 실행 출처입니다.');
        pending.set(key,{body:bodyAddress('ui',entry.screenId,'uiAction',entry.nodeId),actions:copy(entry.actions)});
      }
      // Commit only after every root and its owned body have been prepared.
      originLevelId=levelId;uiRoots=pending;
    }
    function uiBody(actions,origin){
      if(origin===undefined)return null; // Existing internal unbound dispatch.
      shape(origin,['levelId','screenId','nodeId']);
      if(![origin.levelId,origin.screenId,origin.nodeId].every(originIdentifier))throw new Error('UI 실행 출처 식별자를 확인하세요.');
      const entry=uiRoots?.get(JSON.stringify([origin.screenId,origin.nodeId]));
      if(origin.levelId!==originLevelId||!entry||!sameBody(actions,entry.actions))throw new Error('UI 실행 출처와 등록된 본문이 다릅니다.');
      return entry.body;
    }
    function sameBody(value,expected){
      if(value===expected)return true;
      if(!value||!expected||typeof value!=='object'||typeof expected!=='object'||Array.isArray(value)!==Array.isArray(expected))return false;
      if(Array.isArray(value)&&value.length!==expected.length)return false;
      if(!Array.isArray(value)&&![Object.prototype,null].includes(Object.getPrototypeOf(value)))return false;
      const keys=Object.keys(expected);
      return Object.keys(value).length===keys.length&&keys.every(key=>own(value,key)&&sameBody(value[key],expected[key]));
    }
    const taskKey=(id,name)=>JSON.stringify([id,name]);
    const names=flow=>flow.calls.map(frame=>frame.name);
    function cancel(flow){
      if(!flow||flow.cancelled)return;
      flow.cancelled=true;records.delete(flow);
      if(flow.key&&named.get(flow.key)===flow)named.delete(flow.key);
      if(flow.tween&&channels.get(flow.tween.channel)===flow)channels.delete(flow.tween.channel);
      flow.stack=[];flow.calls=[];flow.tween=null;
    }
    function cancelAll(){for(const flow of [...records])cancel(flow);queue=[];}
    function retain(flow,replacing){
      if(records.has(flow))return;
      if(records.size-(replacing&&records.has(replacing)?1:0)>=128)throw new Error('보관하는 행동 흐름은 128개까지입니다.');
      records.add(flow);
    }
    function fresh(rule,event,context=null,root=null){return {rule,event,context,root,current:null,forkedFrom:null,stack:[],calls:[],cancelled:false,order:++sequence,...(lifecycle&&event?.sourceRef?{owner:actorReference(event.sourceRef)}:{})};}
    function pushBlock(flow,actions,event,frame,path,body,branches=[]){flow.stack.push({kind:'block',actions,index:0,event,frame,path,body,branches});}
    function prepareCall(a,event,caller,flow){
      if(caller?.project&&a.scope!=='project')throw new Error('프로젝트 공용 함수에서는 공용 함수만 호출할 수 있습니다.');
      const project=a.scope==='project',fn=(project?shared:frameContext(caller)===null?functions:instanceFor(caller.context).functions).get(a.function);
      const name=(version(caller)>=4?(project?'project:':'level:'):'')+a.function;
      if(!fn)throw new Error('함수를 찾을 수 없습니다: '+name);
      if(flow.calls.length>=8)throw new Error('함수 호출 깊이 8을 초과했습니다: '+[...names(flow),name].join(' → '));
      const supplied=new Map(a.arguments.map(arg=>[arg.parameter,arg.value]));
      const frame={project,name,fn,body:project?bodyAddress('project','','function',fn.id):contextBody('function',fn.id,frameContext(caller)),context:frameContext(caller),actionVersion:version(caller),parameters:Object.create(null),values:Object.create(null),definitions:new Map()};
      for(const p of fn.parameters){
        try {
          const node=supplied.get(p.id);
          let next;
          if(p.type==='actor'&&lifecycle){
            next=actorReference(evaluate(node,event,caller));
            if(p.requiresCollision||schema.parameterCapabilities(p).size)actorValue(node,event,caller,false,p.requiresCollision,[...schema.parameterCapabilities(p)]);
          }else next=p.type==='actor'?actorValue(node,event,caller,false,p.requiresCollision,[...schema.parameterCapabilities(p)]).id:evaluate(node,event,caller);
          if(p.type!=='actor')schema.value(next,p);frame.parameters[p.id]=next;
        }catch(error){throw new Error('함수 '+[...names(flow),name].join(' → ')+'.arguments.'+p.id+': '+error.message);}
      }
      for(const [index,v] of fn.locals.entries()){
        try {use();const key='local:'+v.id;frame.definitions.set(key,v);frame.values[key]=checkedValue(v.initial,v);}
        catch(error){throw new Error('함수 '+[...names(flow),name].join(' → ')+'.locals['+index+']: '+error.message);}
      }
      return frame;
    }
    function pushCall(flow,a,caller,frame,callsite=flow.current){
      flow.calls.push(frame);flow.stack.push({kind:'call',frame,caller,action:a,callsite});
      pushBlock(flow,frame.fn.actions,undefined,frame,'함수 '+names(flow).join(' → ')+'.actions',frame.body);
    }
    function finishCall(flow,outcome){
      let index=flow.stack.length-1;while(index>=0&&flow.stack[index].kind!=='call')index--;
      if(index<0)throw new Error('함수 밖에서 반환할 수 없습니다.');
      const {frame,caller,action:a}=flow.stack[index];
      try {
        if(frame.fn.returnType!=='void'){
          if(!outcome)throw new Error('함수 반환값이 없습니다: '+frame.fn.id);
          checkedValue(outcome.value,{name:frame.fn.name,type:frame.fn.returnType});
          if(Object.hasOwn(a,'result'))set(a.result,outcome.value,caller);
        }
      }catch(error){throw new Error('함수 '+names(flow).join(' → ')+'.result: '+error.message);}
      flow.stack.length=index;flow.calls.pop();
    }
    function seconds(node,event,frame){
      const n=evaluate(node,event,frame);
      if(typeof n!=='number'||!Number.isFinite(n)||n<0||n>600)throw new Error('기간은 0~600초여야 합니다.');
      return n;
    }
    function suspend(flow,duration){retain(flow);flow.wake=clock+duration;flow.eligible=tickID+1;flow.suspended=true;}
    function checkTransform(action){
      if(typeof transforms.validate==='function')transforms.validate(action);
    }
    function applyTransform(action,flow,internal=false){
      checkTransform(action);
      const channel=action.target+':'+action.type,previous=channels.get(channel);
      // Validation completes before cancellation or any concrete side effect.
      if(!internal&&previous&&previous!==flow)cancel(previous);
      perform(action);
      (state.transforms[action.target] ||= {})[action.type==='move'?'position':'rotation']=action.value.slice();
    }
    function startTween(a,event,frame,flow,path){
      const actor=actorValue(a.target,event,frame,true,false,['tween']);
      const type=a.type==='tweenMove'?'move':'rotate';
      const concreteAction=concrete({...a,type},event,frame,actor);
      const duration=seconds(a.seconds,event,frame);
      if(!schema.easings.includes(a.easing))throw new Error('보간 방식을 확인하세요.');
      if(typeof transforms.read!=='function'||typeof transforms.validate!=='function')throw new Error('변환 보간 실행기가 없습니다.');
      const start=transforms.read(type,actor.id).slice();
      if(start.length!==3||start.some(n=>!Number.isFinite(n)))throw new Error('보간 시작 변환을 확인하세요.');
      checkTransform(concreteAction);
      const channel=actor.id+':'+type,previous=channels.get(channel);
      if(duration===0){applyTransform(concreteAction,flow);return;}
      if(!records.has(flow)&&records.size-(previous&&records.has(previous)?1:0)>=128)throw new Error('보관하는 행동 흐름은 128개까지입니다.');
      if(channels.size-(previous?1:0)>=128)throw new Error('동시 보간은 128개까지입니다.');
      if(previous&&previous!==flow)cancel(previous);
      suspend(flow,duration);
      flow.tween={channel,type,target:actor.id,start,end:concreteAction.value.slice(),began:clock,duration,easing:a.easing,path,...(lifecycle?{ref:lifecycle.reference(actor.id)}:{})};
      channels.set(channel,flow);
    }
    function action(a,event,frame,path,flow){
      use();if(frame?.project&&['emit','portal'].includes(a.type))throw new Error('프로젝트 공용 함수의 '+a.type+'은 호출하는 레벨에서 처리하세요.');
      switch(a.type){
        case 'set':set(a.variable,evaluate(a.value,event,frame),frame);break;
        case 'add':set(a.variable,read(a.variable,frame)+evaluate(a.value,event,frame),frame);break;
        case 'toggle':set(a.variable,!read(a.variable,frame),frame);break;
        case 'emit':{const at=address(a.name,frame,'signal');signalType(at);enqueue({type:'signal',name:at.name,address:at,...(Object.hasOwn(a,'payload')?{payload:evaluate(a.payload,event,frame)}:{})});break;}
        case 'call':pushCall(flow,a,frame,prepareCall(a,event,frame,flow));break;
        case 'if':{const yes=evaluate(a.condition,event,frame),branch=yes?'then':'else';pushBlock(flow,yes?a.then:a.else,event,frame,path+'.'+branch,flow.current.body,[...flow.current.branches,{actionIndex:flow.current.actionIndex,branch}]);break;}
        case 'return':finishCall(flow,{...(Object.hasOwn(a,'value')?{value:evaluate(a.value,event,frame)}:{})});break;
        case 'destroy':{
          if(!lifecycle)throw new Error('객체 수명 실행기가 없습니다.');
          lifecycle.destroy(actorReference(evaluate(a.target,event,frame)));break;
        }
        case 'active':{
          if(!lifecycle)throw new Error('객체 수명 실행기가 없습니다.');
          const target=actorReference(evaluate(a.target,event,frame)),enabled=evaluate(a.enabled,event,frame);
          if(typeof enabled!=='boolean')throw new Error('활성 여부는 불리언이어야 합니다.');
          lifecycle.setActive(target,enabled);break;
        }
        case 'spawn':{
          if(!lifecycle)throw new Error('객체 수명 실행기가 없습니다.');
          if(a.result&&storage(a.result,frame).definition.type!=='actor')throw new Error('생성 결과에는 actor 변수가 필요합니다.');
          const parent=actorReference(evaluate(a.parent,event,frame));
          const nodes=a.nodes.map(node=>({...node,...(Object.hasOwn(node,'active')?{active:evaluate(node.active,event,frame)}:{}),...(node.transform?{transform:Object.fromEntries(Object.entries(node.transform).map(([key,value])=>[key,Array.isArray(value)?value.map(v=>evaluate(v,event,frame)):evaluate(value,event,frame)]))}:{})}));
          const intent=spawnIntent(a,frame);const result=lifecycle.spawn({nodes,parent},intent);
          finishIntent(intent,result,frame,a);break;
        }
        case 'spawnProgram':{
          if(!programMode||!lifecycle)throw new Error('프로그램 생성 실행기가 없습니다.');
          const program=catalog.get(a.programId);if(!program)throw new Error('프로그램 원본을 찾을 수 없습니다.');
          const bindings=bindInputs(program,a.bindings,event,frame);
          const parent=actorReference(evaluate(a.parent??null,event,frame)),active=evaluate(a.active??true,event,frame);
          if(typeof active!=='boolean')throw new Error('활성 여부는 불리언이어야 합니다.');
          const transform=a.transform?Object.fromEntries(Object.entries(a.transform).map(([k,v])=>[k,Array.isArray(v)?v.map(n=>evaluate(n,event,frame)):evaluate(v,event,frame)])):undefined;
          const nodes=program.nodes.map((n,i)=>({prototypeId:n.prototypeId,...(n.portal?{portal:copy(bindings.portals[n.portal.levelId.slice(8)])}:{}),...(i?{parentIndex:n.parentIndex}:{active,...(transform?{transform}:{})})}));
          const intent=spawnIntent(a,frame,{programId:program.id,bindings});
          const result=lifecycle.spawn({nodes,parent},intent);finishIntent(intent,result,frame,a);break;
        }
        case 'wait':suspend(flow,seconds(a.seconds,event,frame));break;
        case 'startTask':{
          const owner=actorValue(a.target,event,frame,true),key=taskKey(owner.id,a.name),previous=named.get(key);
          const next=fresh(flow.rule,undefined,flow.context,flow.root),prepared=prepareCall(a,event,frame,next);
          next.forkedFrom=flow.current;
          if(lifecycle)next.owner=lifecycle.reference(owner.id);
          if(prepared.fn.returnType!=='void')throw new Error('작업 시작에는 void 함수가 필요합니다.');
          retain(next,previous); // Reject capacity before replacing a live task.
          if(previous)cancel(previous);
          next.key=key;named.set(key,next);pushCall(next,a,undefined,prepared,flow.current);enqueue({resume:next});break;
        }
        case 'cancelTask':{const owner=actorValue(a.target,event,frame,true);cancel(named.get(taskKey(owner.id,a.name)));break;}
        case 'tweenMove':case 'tweenRotate':startTween(a,event,frame,flow,path);break;
        case 'visible':case 'collision':{const result=concrete(a,event,frame);perform(result);state[result.type][result.target]=result.enabled;break;}
        case 'move':case 'rotate':applyTransform(concrete(a,event,frame),flow);break;
        default:perform(concrete(a,event,frame));if(version(frame)>=3&&['portal','win','lose'].includes(a.type)){cancelAll();cancel(flow);return 'halt';}
      }
    }
    function run(flow){
      const outer=currentFlow;currentFlow=flow;
      try {
      activeRule=flow.rule;
      while(!flow.cancelled&&!flow.suspended&&flow.stack.length){
        if(!flowAlive(flow)){cancel(flow);break;}
        const top=flow.stack[flow.stack.length-1];
        if(top.kind==='call'){finishCall(flow);continue;}
        if(top.index===top.actions.length){flow.stack.pop();continue;}
        const index=top.index++,path=top.path+'['+index+']';
        flow.current={body:top.body,branches:top.branches,actionIndex:index};
        try {if(action(top.actions[index],top.event,top.frame,path,flow)==='halt')return 'halt';}
        catch(error){throw new Error(path+': '+error.message);}
      }
      if(!flow.stack.length)cancel(flow);
      }finally{currentFlow=outer;}
    }
    function easing(name,t){
      if(name==='easeIn')return t*t;
      if(name==='easeOut')return 1-(1-t)*(1-t);
      if(name==='easeInOut')return t<.5?2*t*t:1-(-2*t+2)**2/2;
      return t;
    }
    function reconcileActors(change){
      if(!lifecycle)return;
      const flows=new Set(records);if(currentFlow)flows.add(currentFlow);
      for(const flow of flows)if(!flowAlive(flow))cancel(flow);
      // Keep queue indices stable while an action deletes its own source. The
      // dequeue gate below rejects obsolete subjects and cancelled resumes.
      const removed=new Set(change.removed.map(ref=>ref.actorId));
      for(const id of removed)for(const field of ['visible','collision','transforms'])delete state[field][id];
      for(const [key,definition] of definitions)if(definition.scope==='entity'&&removed.has(definition.owner))delete state.variables[key];
      for(const id of [...previousTriggers])if(!lifecycle.isActive(lifecycle.reference(id)))previousTriggers.delete(id);
      for(const id of [...previousContacts])if(!lifecycle.isActive(lifecycle.reference(id)))previousContacts.delete(id);
      for(const map of [previousTriggerPairs,previousContactPairs])for(const [key,pair] of map)if(!lifecycle.isActive(pair.source)||!lifecycle.isActive(pair.other))map.delete(key);
    }
    const pairKey=pair=>JSON.stringify([pair.source.session,pair.source.levelId,pair.source.actorId,pair.source.generation,pair.other.session,pair.other.levelId,pair.other.actorId,pair.other.generation]);
    function pairSet(input){
      if(!Array.isArray(input))throw new Error('접촉·감지 쌍은 배열이어야 합니다.');
      const result=new Map();
      for(const pair of input){
        use();const source=actorReference(pair.source),other=actorReference(pair.other);
        if(!source||!other)throw new Error('접촉·감지 쌍에는 두 액터 참조가 필요합니다.');
        if(lifecycle.isActive(source)&&lifecycle.isActive(other)){const value={source,other};result.set(pairKey(value),value);}
      }
      return result;
    }
    function pairEvent(type,pair){return {type,source:pair.source.actorId,sourceRef:pair.source,otherRef:pair.other};}
    function pairEvents(current,previous,begin,end){
      for(const [key,pair] of current)if(!previous.has(key))enqueue(pairEvent(begin,pair));
      for(const [key,pair] of previous)if(!current.has(key)&&lifecycle.isActive(pair.source)&&lifecycle.isActive(pair.other))enqueue(pairEvent(end,pair));
    }
    function liveEvent(event){return !lifecycle||((!event.address?.instance||lifecycle.exists(event.address.instance))&&(!Object.hasOwn(event,'sourceRef')||lifecycle.isActive(event.sourceRef))&&(!Object.hasOwn(event,'otherRef')||lifecycle.isActive(event.otherRef)));}
    // Context records share validated ASTs; only values and lifecycle metadata
    // are copied for a world transaction. Frames retain identities, not map pointers.
    const intents=new WeakMap(),plans=new WeakMap(),receipts=new WeakMap();
    let pendingReceipt=null;
    function shape(value,names){if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).length!==names.length||names.some(k=>!own(value,k)))throw new Error('프로그램 상태의 필수/알 수 없는 속성을 확인하세요.');}
    function flowAlive(flow){return (!lifecycle||(!flow.owner||lifecycle.isActive(flow.owner))&&(!flow.tween?.ref||lifecycle.isActive(flow.tween.ref)))&&(flow.context===null||flow.context===undefined||instances.has(flow.context)&&lifecycle.isActive(instances.get(flow.context).root));}
    function signalNames(source){
      const names=new Set((source.signals||[]).map(s=>s.name));
      function visit(value){if(!value||typeof value!=='object')return;if(value.type==='emit')names.add(value.name);if(value.type==='spawnProgram')for(const name of Object.values(value.bindings?.signals||{}))names.add(name);if(value.event?.type==='signal')names.add(value.event.name);for(const child of Object.values(value))if(typeof child==='object')visit(child);}
      visit(source.rules);visit(source.functions);return names;
    }
    function privateAddress(at,field,access=lifecycle){
      shape(at,['instance',field]);if(typeof at[field]!=='string'||!at[field]||(field==='key'&&(at[field].startsWith('binding:')||at[field].startsWith('local:')))||(field==='name'&&at.instance!==null&&at[field].startsWith('binding:')))throw new Error('지속 입력 주소를 확인하세요.');
      if(field==='key'&&!/^(?:game:[A-Za-z0-9_-]{1,64}|level:[A-Za-z0-9_-]{1,64}|entity:[A-Za-z0-9_-]{1,64}:[A-Za-z0-9_-]{1,64})$/.test(at.key))throw new Error('변수 주소를 확인하세요.');
      if(field==='name'&&([...at.name].length>80||!at.name.trim()))throw new Error('신호 주소를 확인하세요.');
      if(at.instance!==null){
        const ref=actorReference(at.instance),registry=access.snapshot();
        if(ref.session!==registry.session||ref.levelId!==registry.levelId||ref.generation<1||ref.generation>=registry.nextGeneration||ref.actorId!=='rt_'+ref.generation.toString(36)+'_0')throw new Error('프로그램 연결 소유 세대를 확인하세요.');
        if(field==='key'&&at.key.startsWith('game:'))throw new Error('프로그램은 게임 변수를 소유하지 않습니다.');
      }
    }
    function portalValue(value,frame){
      if(value?.levelId?.startsWith('binding:')){const item=instanceFor(frameContext(frame));value=item.bindings.portals[value.levelId.slice(8)];}
      if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).some(k=>!['levelId','actorId'].includes(k))||!/^[A-Za-z0-9_-]{1,64}$/.test(value.levelId)||own(value,'actorId')&&!/^[A-Za-z0-9_-]{1,64}$/.test(value.actorId))throw new Error('포탈 입력 목적지를 확인하세요.');
      return copy(value);
    }
    function validateBindings(program,bindings,all,access,allowDead){
      shape(bindings,['actors','variables','signals','portals']);
      for(const kind of ['actors','variables','signals','portals']){
        const declared=program.inputs[kind];shape(bindings[kind],declared.map(d=>d.id));
        for(const input of declared){
          const value=bindings[kind][input.id];
          if(kind==='actors'){
            actorReference(value);const record=access.resolve(value);
            if(!record){if(!allowDead&&(input.requires||[]).length)throw new Error('액터 입력 대상이 없습니다.');continue;}
            const caps=schema.capabilities(access.object(record.id));for(const name of input.requires||[])if(!caps.has(name))throw new Error('액터 입력에 '+name+' 기능이 필요합니다.');
          }else if(kind==='portals')portalValue(value);
          else {
            privateAddress(value,kind==='variables'?'key':'name',access);
            const owner=value.instance===null?null:all.get(contextKey(value.instance));
            if(value.instance!==null&&!owner){if(!allowDead||access.exists(value.instance))throw new Error('입력 소유 프로그램이 없습니다.');continue;}
            if(kind==='variables'){
              const definition=(owner?owner.definitions:definitions).get(value.key);
              if(!definition||definition.type!==input.type||JSON.stringify(definition.options||[])!==JSON.stringify(input.options||[]))throw new Error('변수 입력 타입/선택지가 다릅니다.');
              const entity=definition.scope==='entity'?(owner?owner.nodes.get(definition.owner):access.reference(definition.owner)):null;
              if(!allowDead&&definition.scope==='entity'&&!access.exists(entity))throw new Error('변수 입력 소유자가 삭제됐습니다.');
            }else {
              const source=owner?owner.program.logic:logic;
              if(!signalNames(source).has(value.name)||signalType(value,all)!==input.type)throw new Error('신호 입력 타입이 다릅니다.');
            }
          }
        }
      }
    }
    function bindInputs(program,value,event,frame){
      shape(value,['actors','variables','signals','portals']);
      const bindings={actors:{},variables:{},signals:{},portals:{}};
      for(const kind of Object.keys(bindings)){
        shape(value[kind],program.inputs[kind].map(i=>i.id));
        for(const input of program.inputs[kind]){
          const v=value[kind][input.id];bindings[kind][input.id]=kind==='actors'?actorReference(evaluate(v,event,frame)):kind==='portals'?portalValue(v,frame):copy(address(v,frame,kind==='variables'?'variable':'signal'));
        }
      }
      validateBindings(program,bindings,instances,lifecycle,false);return bindings;
    }
    function makeInstance(program,root,nodeValues,bindings,started,variables,onceValues,access,restoring){
      actorReference(root);const registry=access.snapshot();
      if(!access.exists(root)||root.session!==registry.session||root.levelId!==registry.levelId||root.generation<1||root.generation>=registry.nextGeneration||root.actorId!=='rt_'+root.generation.toString(36)+'_0')throw new Error('프로그램 루트 세대를 확인하세요.');
      if(!Array.isArray(nodeValues)||nodeValues.length!==program.nodes.length||typeof started!=='boolean')throw new Error('프로그램 노드/시작 상태를 확인하세요.');
      const nodes=new Map();
      for(const [i,node] of program.nodes.entries()){
        const value=nodeValues[i];shape(value,['id','ref']);actorReference(value.ref);
        const expected={...root,actorId:'rt_'+root.generation.toString(36)+'_'+i.toString(36)};
        if(value.id!==node.id||!same(value.ref,expected))throw new Error('프로그램 노드 세대/순서가 다릅니다.');
        const record=access.resolve(value.ref);
        if(record&&(record.prototypeId!==node.prototypeId||(i&&record.parentId!==nodeValues[node.parentIndex].ref.actorId)))throw new Error('프로그램 노드 원본/부모가 다릅니다.');
        if(record&&i&&!access.exists(nodeValues[node.parentIndex].ref))throw new Error('삭제된 부모의 자손이 살아 있습니다.');
        nodes.set(node.id,actorReference(value.ref));
      }
      const knownNodes=new Set([...nodes.values()].map(ref=>ref.actorId));
      if(registry.actors.some(actor=>actor.generation===root.generation&&!knownNodes.has(actor.id)))throw new Error('프로그램 세대에 모르는 노드가 있습니다.');
      const defs=new Map(program.logic.variables.map(v=>[schema.ref(v),v])),values=Object.create(null);
      const keys=[...defs].filter(([,d])=>d.scope!=='entity'||access.exists(nodes.get(d.owner))).map(([k])=>k);
      if(restoring)shape(variables,keys);
      for(const key of keys)values[key]=checkedValue(restoring?variables[key]:defs.get(key).initial,defs.get(key));
      const ids=new Set(program.logic.rules.filter(r=>r.once).map(r=>r.id));
      if(!Array.isArray(onceValues)||new Set(onceValues).size!==onceValues.length||onceValues.some(id=>!ids.has(id)))throw new Error('프로그램 once 규칙을 확인하세요.');
      return {program,root:actorReference(root),nodes,bindings:copy(bindings),started,variables:values,definitions:defs,functions:new Map(program.logic.functions.map(f=>[f.id,f])),once:new Set(onceValues),timerTimes:new Map(program.logic.rules.filter(r=>r.event.type==='timer').map(r=>[r.id,0])),bornAfter:0};
    }
    function budgets(all){
      const total={variables:logic.variables.length,rules:logic.rules.length,functions:(logic.functions||[]).length,signals:(logic.signals||[]).length};
      if(all.size>256)throw new Error('프로그램 문맥은 256개까지입니다.');
      for(const item of all.values())for(const kind of Object.keys(total))total[kind]+=(item.program.logic[kind]||[]).length;
      for(const [kind,max] of Object.entries({variables:128,rules:128,functions:32,signals:32}))if(total[kind]>max)throw new Error('설치된 프로그램 '+kind+' 합산 예산 '+max+'을 초과했습니다.');
    }
    function initializePrograms(){
      if(!programMode){if(saved&&own(saved,'instances'))throw new Error('프로그램 형식 1에는 instances를 저장할 수 없습니다.');return;}
      if(!lifecycle||typeof lifecycle.snapshot!=='function')throw new Error('프로그램 등록부가 없습니다.');
      if(saved&&!own(saved,'instances'))throw new Error('복원할 프로그램 instances가 필요합니다.');
      if(saved){
        shape(saved,['variables','once','visible','collision','transforms','instances']);
        shape(saved.variables,[...definitions].filter(([,d])=>d.scope!=='entity'||lifecycle.exists(lifecycle.reference(d.owner))).map(([key])=>key));
        const allowed=new Set(logic.rules.filter(r=>r.once).map(r=>r.id));
        if(!Array.isArray(saved.once)||new Set(saved.once).size!==saved.once.length||saved.once.some(id=>!allowed.has(id)))throw new Error('기본 문맥 once 규칙을 확인하세요.');
      }
      const values=saved?.instances||[];if(!Array.isArray(values)||values.length>256)throw new Error('프로그램 문맥 목록을 확인하세요.');
      let previousGeneration=0;
      for(const value of values){
        shape(value,['programId','root','nodes','bindings','started','variables','once']);
        const program=catalog.get(value.programId);if(!program)throw new Error('복원할 프로그램 원본이 없습니다.');
        const item=makeInstance(program,value.root,value.nodes,value.bindings,value.started,value.variables,value.once,lifecycle,true),key=contextKey(item.root);
        if(item.root.generation<=previousGeneration)throw new Error('프로그램 문맥은 생성 세대 순서여야 합니다.');previousGeneration=item.root.generation;
        if(instances.has(key))throw new Error('프로그램 루트가 중복됐습니다.');instances.set(key,item);
      }
      for(const item of instances.values())validateBindings(item.program,item.bindings,instances,lifecycle,true);
      budgets(instances);
      for(const [key,item] of instances)if(!item.started&&lifecycle.isActive(item.root))queue.push({type:'start',context:key,serial:++eventSequence});
    }
    function spawnIntent(action,frame,program){
      const token=Object.freeze(Object.create(null));
      const result=action.result?storage(action.result,frame):null;
      if(result&&result.definition.type!=='actor')throw new Error('생성 결과에는 actor 변수가 필요합니다.');
      intents.set(token,{program,result,used:false});return token;
    }
    function finishIntent(token,result,frame,action){
      const intent=intents.get(token);intents.delete(token);
      // Legacy unit adapters predate transactional behavior. Actual simulation
      // advertises transaction support and must consume the intent atomically.
      if(!intent?.used){if(lifecycle.transactional)throw new Error('생성 결과 트랜잭션이 확정되지 않았습니다.');if(intent?.program)throw new Error('프로그램 생성 트랜잭션이 없습니다.');if(action.result)set(action.result,result.rootRef,frame);}
    }
    function snapshotState(base,all){
      const value={...base,once:Array.from(once)};
      if(programMode)value.instances=[...all.values()].map(i=>({programId:i.program.id,root:i.root,nodes:[...i.nodes].map(([id,ref])=>({id,ref})),bindings:i.bindings,started:i.started,variables:i.variables,once:[...i.once]}));
      return copy(value);
    }
    function prepareChange(change,access,intentToken){
      if(pendingReceipt)throw new Error('행동 변경이 아직 완료되지 않았습니다.');
      const intent=intentToken&&intents.get(intentToken);if(intentToken&&(!intent||intent.used))throw new Error('다른/이미 사용한 생성 계획입니다.');
      const nextState={...state,variables:{...state.variables},visible:{...state.visible},collision:{...state.collision},transforms:{...state.transforms}},all=new Map();
      for(const [key,item] of instances){
        if(!access.exists(item.root))continue;
        const next={...item,variables:{...item.variables},once:new Set(item.once),timerTimes:new Map(item.timerTimes)};
        for(const [key,d] of next.definitions)if(d.scope==='entity'&&!access.exists(next.nodes.get(d.owner)))delete next.variables[key];all.set(key,next);
      }
      for(const ref of change.removed)for(const name of ['visible','collision','transforms'])delete nextState[name][ref.actorId];
      for(const [key,d] of definitions)if(d.scope==='entity'&&!access.exists(access.reference(d.owner)))delete nextState.variables[key];
      let spawnOrigin=null;
      if(intent?.program){
        const program=catalog.get(intent.program.programId);if(!program||change.added.length!==program.nodes.length)throw new Error('생성 원본과 실제 노드가 다릅니다.');
        const nodes=program.nodes.map((n,i)=>({id:n.id,ref:change.added[i]}));
        const item=makeInstance(program,change.rootRef,nodes,intent.program.bindings,false,null,[],access,false);item.bornAfter=eventSequence;
        all.set(contextKey(item.root),item);validateBindings(program,item.bindings,all,access,false);
        spawnOrigin=Object.freeze({kind:'program',programId:program.id});
      }
      budgets(all);
      const events=[];let write=null;
      if(intent?.result){
        const original=intent.result,slot=original.local?original:{...addressedSlot(original.address,all,nextState.variables,access),key:original.key};
        const next=checkedValue(change.rootRef,slot.definition),old=slot.values[slot.key];
        if(!same(old,next)){
          if(slot.local)write={slot,old,next};else{slot.values[slot.key]=next;events.push(changeEvent(slot,old,next));}
        }
      }
      for(const [key,item] of all)if(!item.started&&access.isActive(item.root)&&!queue.some(e=>e.type==='start'&&e.context===key))events.push({type:'start',context:key});
      if(spent+events.length>2048)throw new Error('행동 처리 예산 2,048: 생성 결과/시작 이벤트를 예약할 수 없습니다.');
      let serial=eventSequence;const nextQueue=queue.concat(events.map(e=>({...e,serial:++serial})));
      const token=Object.freeze(Object.create(null));plans.set(token,{revision:behaviorRevision,nextState,all,nextQueue,serial,cost:events.length,write,intent,change,access,spawnOrigin});return token;
    }
    function checkedPlan(token){const p=plans.get(token);if(!p||p.revision!==behaviorRevision)throw new Error('오래된 행동 계획입니다.');return p;}
    function planSnapshot(token){const p=checkedPlan(token);return snapshotState(p.nextState,p.all);}
    function planSpawnOrigin(token){return checkedPlan(token).spawnOrigin;}
    function commitChange(token){
      const p=plans.get(token);if(!p||p.revision!==behaviorRevision||pendingReceipt)throw new Error('다른/오래된/사용한 행동 계획입니다.');
      plans.delete(token);const receipt=Object.freeze(Object.create(null));
      const old={state:{...state},instances,queue,eventSequence,spent,revision:behaviorRevision};
      for(const name of ['variables','visible','collision','transforms'])state[name]=p.nextState[name];
      instances=p.all;queue=p.nextQueue;eventSequence=p.serial;spent+=p.cost;
      if(p.write)p.write.slot.values[p.write.slot.key]=p.write.next;
      if(p.intent)p.intent.used=true;behaviorRevision++;receipts.set(receipt,{old,plan:p});pendingReceipt=receipt;return receipt;
    }
    function rollbackChange(receipt=pendingReceipt){
      if(!receipt)return;
      const entry=receipts.get(receipt);if(!entry||pendingReceipt!==receipt)throw new Error('복원할 행동 변경이 없습니다.');
      const {old,plan:p}=entry;for(const name of ['variables','visible','collision','transforms'])state[name]=old.state[name];
      instances=old.instances;queue=old.queue;eventSequence=old.eventSequence;spent=old.spent;if(p.write)p.write.slot.values[p.write.slot.key]=p.write.old;if(p.intent)p.intent.used=false;
      behaviorRevision++;receipts.delete(receipt);pendingReceipt=null;
    }
    function finalizeChange(receipt){
      const entry=receipts.get(receipt);if(!entry||pendingReceipt!==receipt)throw new Error('완료할 행동 변경이 없습니다.');
      receipts.delete(receipt);pendingReceipt=null;
      reconcileActors(entry.plan.change);
    }
    function processTick(dt,sensors={}) {
      spent=0;activeRule='';clock+=dt;tickID++;
      const ready=[];
      for(const flow of records){
        activeRule=flow.rule;use();
        if(lifecycle&&(!flowAlive(flow))){cancel(flow);continue;}
        if(!flow.suspended||flow.eligible>tickID)continue;
        if(flow.tween){
          const tween=flow.tween;use();
          const t=Math.min(1,Math.max(0,(clock-tween.began)/tween.duration));
          const done=clock+1e-12>=flow.wake;
          const factor=easing(tween.easing,t);
          const value=done?tween.end.slice():tween.start.map((n,i)=>n+(tween.end[i]-n)*factor);
          try {applyTransform({type:tween.type,target:tween.target,value},flow,true);}
          catch(error){throw new Error(tween.path+': '+error.message);}
          if(done){channels.delete(tween.channel);flow.tween=null;}
        }
        if(clock+1e-12>=flow.wake)ready.push(flow);
      }
      activeRule='';
      const sensed=typeof sensors==='function'?sensors():sensors;
      const {triggers=new Set(),contacts=new Set(),interactions=0}=sensed;
      if(lifecycle&&Object.hasOwn(sensed,'triggerPairs')){
        const next=pairSet(sensed.triggerPairs);pairEvents(next,previousTriggerPairs,'enter','exit');previousTriggerPairs=next;
        const controller=actorReference(sensed.controller??null);
        for(let n=0;n<interactions;n++){use();for(const pair of next.values())if(same(pair.other,controller))enqueue(pairEvent('interact',pair));}
      }else{
        for(const id of triggers)if(!previousTriggers.has(id))enqueue({type:'enter',source:id});
        for(const id of previousTriggers)if(!triggers.has(id))enqueue({type:'exit',source:id});
        for(let n=0;n<interactions;n++){use();for(const id of triggers)enqueue({type:'interact',source:id});}
      }
      if(lifecycle&&Object.hasOwn(sensed,'contactPairs')){
        const next=pairSet(sensed.contactPairs);pairEvents(next,previousContactPairs,'contactBegin','contactEnd');previousContactPairs=next;
      }else{
        for(const id of contacts)if(!previousContacts.has(id))enqueue({type:'contactBegin',source:id});
        for(const id of previousContacts)if(!contacts.has(id))enqueue({type:'contactEnd',source:id});
      }
      previousTriggers=new Set(triggers);previousContacts=new Set(contacts);
      const contexts=[{context:null,source:logic,once,times:timerTimes},...[...instances].filter(([,i])=>lifecycle.isActive(i.root)).map(([key,i])=>({context:key,source:i.program.logic,once:i.once,times:i.timerTimes}))];
      for(const context of contexts)for(const r of context.source.rules)if(r.event.type==='timer'&&!context.once.has(r.id)){
        let time=context.times.get(r.id)+dt;while(time+1e-12>=r.event.seconds){time-=r.event.seconds;enqueue({type:'timer',rule:r.id,context:context.context});}context.times.set(r.id,time);
      }
      ready.sort((a,b)=>a.wake-b.wake||a.order-b.order);
      for(const flow of ready)enqueue({resume:flow});
      drainEvents(true);
    }
    function drainEvents(allowStart,allowResume=true) {
      const deferred=[];
      for(let cursor=0;cursor<queue.length;cursor++){
        const event=queue[cursor];
        if(!liveEvent(event))continue;
        if(event.resume&&(event.resume.cancelled||!flowAlive(event.resume))){cancel(event.resume);continue;}
        if(event.type==='start'&&event.context!==null){
          const item=instances.get(event.context);if(!item||item.started||!lifecycle.isActive(item.root))continue;
        }
        use();
        // UI actions can run before New Game without consuming the world's
        // initial start subscriptions (including installed prefab programs).
        if(event.type==='start'&&!allowStart||event.resume&&!allowResume){deferred.push(event);continue;}
        if(event.resume){
          const flow=event.resume;if(flow.cancelled)continue;
          use();flow.suspended=false;
          if(run(flow)==='halt')return;
          continue;
        }
        if(event.type==='start'&&event.context!==null){
          const item=instances.get(event.context);if(!item||item.started||!lifecycle.isActive(item.root))continue;item.started=true;
        }
        // Snapshot subscriptions for this event. Later instances cannot observe
        // events queued before their installation, including the current event.
        const entries=logic.rules.map(rule=>({rule,context:null}));
        for(const [key,item] of instances)if(lifecycle.isActive(item.root)&&event.serial>item.bornAfter)for(const rule of item.program.logic.rules)entries.push({rule,context:key});
        for(const entry of entries){
          if(!liveEvent(event))break;
          const r=entry.rule,frame={context:entry.context},item=entry.context===null?null:instances.get(entry.context);
          if(entry.context!==null&&(!item||!lifecycle.isActive(item.root)))continue;
          const ran=item?item.once:once;
          use();if(ran.has(r.id)||!matches(r,event,frame))continue;activeRule=r.id;
          let passes=true;for(const c of r.conditions){use();if(!compare[c.op](read(c.variable,frame),evaluate(c.value,event,frame))){passes=false;break;}}
          if(!passes)continue;if(r.once)ran.add(r.id);
          const localEvent={...event,...(r.event.type==='change'?{variable:r.event.variable}:{}),...(r.event.type==='signal'?{name:r.event.name}:{})};
          const root=contextBody('rule',r.id,entry.context);
          const flow=fresh(r.id,localEvent,entry.context,root);pushBlock(flow,r.actions,localEvent,frame,'규칙 '+r.id+'.actions',root);
          if(run(flow)==='halt')return;
        }
      }
      queue=deferred;
    }
    function tick(...args){try{return processTick(...args);}catch(error){cancelAll();throw new Error('규칙 '+(activeRule||'이벤트')+': '+error.message);}}
    function dispatch(actions,origin) {
      // This is an internal entry for already validated/compiled UI actions.
      // Do not use tick(0): even a zero tick advances scheduler eligibility,
      // senses contacts and can resume an existing wait(0) while paused.
      if(!Array.isArray(actions)||actions.length<1||actions.length>16)throw new Error('UI 행동 목록을 확인하세요.');
      // Reject a forged/stale root or mismatched body before modifying budgets,
      // sequence numbers or the queue, and outside the cancelAll error boundary.
      const root=uiBody(actions,origin),owned=copy(actions);
      spent=0;activeRule='UI';
      try {
        const flow=fresh('UI',undefined,null,root);pushBlock(flow,owned,undefined,{context:null,actionVersion:7},'UI.actions',root);
        if(run(flow)!=='halt')drainEvents(false,false);
      }catch(error){cancelAll();throw new Error('UI 행동: '+error.message);}
    }
    function snapshot(){return snapshotState(state,instances);}
    function executionOrigins(){
      // Inspection only, deliberately separate from visit state and engine wire.
      // This omits values, timers and physics and is not a restorable checkpoint.
      const reference=context=>{
        if(context===null||context===undefined)return null;
        const [session,levelId,actorId,generation]=JSON.parse(context);
        return {session,levelId,actorId,generation};
      };
      const flows=new Set(records);if(currentFlow&&!currentFlow.cancelled)flows.add(currentFlow);
      return copy({version:1,levelId:originLevelId,flows:[...flows].sort((a,b)=>a.order-b.order).map(flow=>({
        order:flow.order,root:flow.root,context:reference(flow.context),owner:flow.owner??null,
        task:flow.key?{actorId:JSON.parse(flow.key)[0],name:JSON.parse(flow.key)[1]}:null,
        forkedFrom:flow.forkedFrom,current:flow.current,suspended:!!flow.suspended,
        stack:flow.stack.map(entry=>entry.kind==='block'?{
          kind:'block',body:entry.body,branches:entry.branches,nextIndex:entry.index,length:entry.actions.length,
          context:reference(frameContext(entry.frame)),actionVersion:version(entry.frame)
        }:{kind:'call',body:entry.frame.body,callsite:entry.callsite,
          context:reference(frameContext(entry.frame)),actionVersion:version(entry.frame)})
      }))});
    }
    function restore(){for(const type of ['visible','collision'])for(const [target,enabled] of Object.entries(state[type]))perform({type,target,enabled});for(const [target,fields] of Object.entries(state.transforms))for(const [key,value] of Object.entries(fields))perform({type:key==='position'?'move':'rotate',target,value});}
    function gameState(){return Object.fromEntries(Object.entries(state.variables).filter(([key])=>key.startsWith('game:')));}
    initializePrograms();
    return {tick,dispatch,bindUIActions,executionOrigins,snapshot,restore,gameState,state,cancelAll,reconcileActors,prepareChange,commitChange,rollbackChange,finalizeChange,planSnapshot,planSpawnOrigin,seedTriggers:ids=>{previousTriggers=new Set(ids);}};
  }
  globalThis.VibeBehavior={create};
})();
