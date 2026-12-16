/* Bounded FIFO interpreter for validated data. Deliberately has no code or I/O API. */
(() => {
  'use strict';
  const checkpointInputs=new WeakMap();
  function create(scene,perform,projectFunctions=[],readProperty,transforms={},lifecycle=null,programs,checkpointToken,queryPhysics,queryShapeOverlap) {
    const schema=globalThis.VibeComponents, logic=schema.lowerStateMachines(scene.logic || {version:1,variables:[],rules:[]});
    const programMode=programs!==undefined, catalog=new Map((programs||[]).map(p=>{const value=JSON.parse(JSON.stringify(p));function freeze(v){if(v&&typeof v==='object'){for(const x of Object.values(v))freeze(x);Object.freeze(v);}}freeze(value);return [value.id,value];}));
    let instances=new Map(), eventSequence=0, behaviorRevision=0;
    // A small inspection-only window. This is deliberately separate from the
    // restorable behavior state and keyed by rule instance so update rules do
    // not grow the trace on every simulation tick.
    const recentRuleEvaluations=new Map();
    const RULE_TRACE_LIMIT=16,RULE_CONDITION_LIMIT=6;
    const FUNCTION_TRACE_LIMIT=16,FUNCTION_TRACE_MAX_BYTES=64*1024,FUNCTION_TRACE_OMITTED_MAX=1000000;
    const recentFunctionCalls=[];
    let functionCallSequence=0,functionTraceDropped=0;
    const DEBUG_TRACE_LIMIT=64,DEBUG_TRACE_MAX_BYTES=8*1024,DEBUG_TRACE_OMITTED_MAX=1000000;
    const recentDebugEvents=[],debugBreakpoints=new Set();
    let debugEventSequence=0,debugEventsDropped=0,debuggerCommandSequence=0,debuggerPaused=false,debuggerReason='running',debuggerSteps=0,debuggerSkipBreakpoint=null,debuggerLocation=null,activeDebugTraceTransaction=null;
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
      if(definition.typeSchema&&lifecycle)return globalThis.VibeValueTypes.remapActors(value,definition.typeSchema,actorReference);
      return schema.value(value,definition);
    }
    function actorTypedExpression(node,event,frame){
      if(!node||typeof node!=='object')return false;
      if(node.kind==='actor')return true;
      if(node.kind==='variable')return (frame?.definitions?.get(node.variable)||definitions.get(node.variable))?.type==='actor';
      if(node.kind==='parameter')return frame?.fn?.parameters?.find(parameter=>parameter.id===node.parameter)?.type==='actor';
      if(node.kind==='event'){
        if(node.field==='actor'||node.field==='other')return true;
        if(node.field==='old'||node.field==='new'){
          const key=event?.address?.key??event?.variable,owner=event?.address?.instance;
          const item=owner===null||owner===undefined?null:instances.get(contextKey(owner));
          return (item?.definitions||definitions).get(key)?.type==='actor';
        }
      }
      return false;
    }
    function same(a,b,actor=false){
      if(a===b)return true;
      if(!lifecycle||a===null||b===null||typeof a!=='object'||typeof b!=='object')return false;
      const reference=value=>!Array.isArray(value)&&[Object.prototype,null].includes(Object.getPrototypeOf(value))&&Object.keys(value).length===4&&typeof value.session==='string'&&typeof value.levelId==='string'&&typeof value.actorId==='string'&&Number.isSafeInteger(value.generation);
      if(!actor&&(!reference(a)||!reference(b)))return false;
      return a.session===b.session&&a.levelId===b.levelId&&a.actorId===b.actorId&&a.generation===b.generation;
    }
    const definitions=new Map(logic.variables.map(v=>[schema.ref(v),v]));
    const advanced=logic.version>=3,functions=new Map((logic.functions||[]).map(f=>[f.id,f])),shared=new Map(projectFunctions.map(f=>[f.id,f]));
    function collectionDescriptor(node,frame,depth=0){
      if(depth>8||!node||typeof node!=='object')return null;
      if(node.kind==='variable'){
        const definition=frame?.definitions?.get(node.variable)||definitions.get(node.variable);
        if(!definition?.typeSchema)return null;
        try{return globalThis.VibeValueTypes.descriptor(definition.typeSchema);}catch{return null;}
      }
      if(node.kind==='parameter'){
        const parameter=frame?.fn?.parameters?.find(item=>item.id===node.parameter);
        if(!parameter?.typeSchema)return null;
        try{return globalThis.VibeValueTypes.descriptor(parameter.typeSchema);}catch{return null;}
      }
      if(node.kind==='operation'&&node.op==='get'&&Array.isArray(node.args)&&node.args.length===2){
        const parent=collectionDescriptor(node.args[0],frame,depth+1);
        if(!parent||!['array','map'].includes(parent.kind))return null;
        const child=parent.kind==='array'?parent.items:parent.values;
        return child&&['array','map','record'].includes(child.kind)?child:null;
      }
      if(node.kind==='operation'&&['sort','append','removeAt','put','delete'].includes(node.op)&&Array.isArray(node.args)&&node.args.length>0)
        return collectionDescriptor(node.args[0],frame,depth+1);
      return null;
    }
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
    let queue=scene.visit?.resume===true?[]:[{type:'start',context:null,serial:++eventSequence}], spent=0, activeRule='', previousTriggers=new Set(),previousContacts=new Set();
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
    function emitSignal(name){
      const at=address(name,null,'signal');
      if(signalType(at)!=='none')throw new Error('애니메이션 이벤트 마커는 payload 없는 신호만 보낼 수 있습니다: '+name);
      enqueue({type:'signal',name:at.name,address:at});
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
    function set(key,next,frame){const slot=storage(key,frame);next=checkedValue(next,slot.definition);const old=slot.values[slot.key];if(!sameValue(slot.definition,old,next)){slot.values[slot.key]=next;if(!slot.local)enqueue(changeEvent(slot,old,next));}}
    function signalType(at,all=instances){
      const item=at.instance===null?null:instanceFor(contextKey(at.instance),all);
      const source=item?item.program.logic:logic;
      return (source.signals||[]).find(s=>s.name===at.name)?.type||'none';
    }
    const sameAddress=(a,b,field)=>!!a&&!!b&&same(a.instance,b.instance)&&a[field]===b[field];
    const compare={eq:same,ne:(a,b)=>!same(a,b),lt:(a,b)=>a<b,lte:(a,b)=>a<=b,gt:(a,b)=>a>b,gte:(a,b)=>a>=b};
    function sameValue(definition,left,right){
      return definition?.typeSchema?globalThis.VibeValueTypes.equals(left,right,definition.typeSchema):same(left,right,definition?.type==='actor');
    }
    function inspectCondition(condition,event,frame){
      const slot=storage(condition.variable,frame),left=slot.values[slot.key],right=evaluate(condition.value,event,frame);
      let passed;
      if(slot.definition.typeSchema){const equal=globalThis.VibeValueTypes.equals(left,right,slot.definition.typeSchema);passed=condition.op==='eq'?equal:!equal;}
      else passed=compare[condition.op](left,right);
      return {passed,variable:condition.variable,op:condition.op,actual:inspectionValue(left),expected:inspectionValue(right)};
    }
    function inspectionValue(value){
      let text;
      if(value===null)text='null';
      else if(typeof value==='string')text=value;
      else if(typeof value==='object'){
        if(lifecycle&&typeof value.actorId==='string'&&typeof value.session==='string')text='액터 '+value.actorId;
        else try{text=JSON.stringify(value,(_key,item)=>lifecycle&&item&&typeof item==='object'&&typeof item.actorId==='string'&&typeof item.session==='string'?'액터 '+item.actorId:item);}catch{text='[복합 값]';}
      } else text=String(value);
      return [...String(text).replace(/[\u0000-\u001f\u007f]/g,' ')].slice(0,40).join('');
    }
    function recordRuleEvaluation(rule,event,context,conditions,passed,truncated,shortCircuited){
      const item=context===null?null:instances.get(context),owner=item?.root?.actorId;
      const observedEvent={type:event.type};
      if(event.type==='change')observedEvent.variable=event.address?.key??event.variable??'';
      if(event.type==='signal')observedEvent.name=traceText(event.address?.key??event.name??'');
      const value={ruleId:rule.id,name:traceText(rule.name),...(typeof owner==='string'?{owner}:{}),event:observedEvent,
        result:passed?'condition-pass':'condition-fail',conditions:conditions.slice(0,RULE_CONDITION_LIMIT),truncated,shortCircuited};
      const key=JSON.stringify([context??null,rule.id]);
      recentRuleEvaluations.delete(key);recentRuleEvaluations.set(key,value);
      while(recentRuleEvaluations.size>RULE_TRACE_LIMIT)recentRuleEvaluations.delete(recentRuleEvaluations.keys().next().value);
    }
    function recordEventMismatch(rule,event,context,mismatch){
      const item=context===null?null:instances.get(context),owner=item?.root?.actorId,observedEvent={type:event.type};
      if(event.type==='change')observedEvent.variable=event.address?.key??event.variable??'';
      if(event.type==='signal')observedEvent.name=traceText(event.address?.name??event.name??'');
      const value={ruleId:rule.id,name:traceText(rule.name),...(typeof owner==='string'?{owner}:{}),event:observedEvent,result:'event-mismatch',
        conditions:[],truncated:false,shortCircuited:false,mismatch:{reason:mismatch.reason,actual:mismatch.actual,expected:mismatch.expected}};
      const key=JSON.stringify([context??null,rule.id]);recentRuleEvaluations.delete(key);recentRuleEvaluations.set(key,value);
      while(recentRuleEvaluations.size>RULE_TRACE_LIMIT)recentRuleEvaluations.delete(recentRuleEvaluations.keys().next().value);
    }
    function ruleTrace(){return {version:3,entries:[...recentRuleEvaluations.values()].reverse().map(copy)};}
    function traceText(value){return String(value??'').replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g,' ');}
    function traceLabel(value,limit=40){
      let out='',count=0;for(const character of String(value??'')){if(count>=limit)break;const code=character.codePointAt(0);out+=code<=0x1f||code>=0x7f&&code<=0x9f||code===0x2028||code===0x2029?' ':character;count++;}return out;
    }
    function traceValuePreview(value){
      let remaining=64;const seen=new WeakSet();
      function render(item,depth){
        if(remaining--<=0)return '…';
        if(item===null)return 'null';
        if(typeof item==='string')return traceLabel(item);
        if(typeof item==='number'||typeof item==='boolean')return String(item);
        if(typeof item!=='object')return '[값]';
        if(lifecycle&&typeof item.actorId==='string'&&typeof item.session==='string')return traceLabel('액터 '+item.actorId);
        if(depth>=4||seen.has(item))return '…';
        seen.add(item);
        let out;
        if(Array.isArray(item)){
          const values=[];for(let index=0;index<Math.min(item.length,4)&&remaining>0;index++)values.push(render(item[index],depth+1));
          if(item.length>values.length)values.push('…');out='['+values.join(', ')+']';
        }else{
          const keys=[];try{for(const key in item)if(own(item,key)){keys.push(key);if(keys.length>4)break;}}catch{return '[복합 값]';}
          const fields=[];for(const key of keys.slice(0,4)){if(remaining<=0)break;fields.push(traceLabel(key,16)+': '+render(item[key],depth+1));}
          if(keys.length>fields.length)fields.push('…');out='{'+fields.join(', ')+'}';
        }
        seen.delete(item);return out;
      }
      try{return traceLabel(render(value,0));}catch{return '[복합 값]';}
    }
    function functionIdentity(frame){
      const body=frame.body,identity={container:body.container,functionId:body.id,name:traceLabel(frame.fn.name)};
      if(body.containerId)identity.containerId=body.containerId;
      const item=frame.context===null?null:instances.get(frame.context);
      if(item?.root?.actorId)identity.instanceOwner=item.root.actorId;
      return identity;
    }
    function functionOrigin(flow){
      const body=flow.root,origin={kind:flow.key?'task':body?.container==='ui'?'ui':body?.kind==='rule'?'rule':'runtime'};
      if(body)origin.root={container:body.container,kind:body.kind,id:body.id,...(body.containerId?{containerId:body.containerId}:{})};
      if(flow.event?.type)origin.eventType=flow.event.type;
      if(flow.key){const [owner,name]=JSON.parse(flow.key);origin.owner=owner;origin.taskName=traceLabel(name,80);}
      return origin;
    }
    function functionValues(frame,definitions,values){
      return definitions.map(definition=>({id:definition.id,name:traceLabel(definition.name),value:traceValuePreview(values[definition.id])}));
    }
    function updateFunctionValues(entry,frame){
      const parameters=frame.fn.parameters||[],locals=frame.fn.locals||[];
      entry.parameters=functionValues(frame,parameters,frame.parameters);
      const localValues=Object.create(null);for(const local of locals)localValues[local.id]=frame.values['local:'+local.id];
      entry.locals=functionValues(frame,locals,localValues);
    }
    function debugPosition(body,branches,index,actionPath){
      body=body||{container:'runtime',kind:'runtime',id:'runtime'};branches=branches||[];
      const branchKey=branches.map(branch=>branch.actionIndex+'-'+branch.branch).join('/');
      const key=body.container+(body.containerId?'/'+body.containerId:'')+'/'+body.kind+'/'+body.id+'#'+(branchKey?branchKey+'/':'')+'action:'+index;
      return {key,actionPath:boundedTracePath(actionPath||key)};
    }
    function boundedTracePath(value){
      const characters=[];let bytes=0,overflow=false;
      for(const character of String(value??'')){
        const code=character.codePointAt(0),safe=code<=0x1f||code>=0x7f&&code<=0x9f||code===0x2028||code===0x2029?' ':character;
        const size=utf8ByteLength(safe);
        if(bytes+size>512){overflow=true;break;}
        characters.push(safe);bytes+=size;
      }
      if(!overflow)return characters.join('');
      while(bytes>509){const last=characters.pop();bytes-=utf8ByteLength(last);}
      return characters.join('')+'…';
    }
    function debugLocation(flow,top,index){
      return debugPosition(top.body||flow.root,top.branches,index,top.path+'['+index+']');
    }
    function recordDebugEvent(kind,flow,location,actionType,detail){
      if(debugEventSequence>=1_000_000_000){debugEventsDropped=Math.min(DEBUG_TRACE_OMITTED_MAX,debugEventsDropped+1);debuggerLocation=location;return null;}
      const entry={sequence:++debugEventSequence,kind,key:location.key,actionPath:location.actionPath,actionType,...(detail?{detail:traceLabel(detail,512)}:{}),...(flow.event?.type?{eventType:traceLabel(flow.event.type,64)}:{})};
      recentDebugEvents.push(entry);
      while(recentDebugEvents.length>DEBUG_TRACE_LIMIT||utf8ByteLength(JSON.stringify(recentDebugEvents))>DEBUG_TRACE_MAX_BYTES){
        const removed=recentDebugEvents.shift();
        for(let transaction=activeDebugTraceTransaction;transaction;transaction=transaction.previous)transaction.removed.push(removed);
        debugEventsDropped=Math.min(DEBUG_TRACE_OMITTED_MAX,debugEventsDropped+1);
      }
      debuggerLocation=location;
      return entry;
    }
    function beginDebugTraceTransaction(){
      const transaction={sequence:debugEventSequence,dropped:debugEventsDropped,location:debuggerLocation,removed:[],previous:activeDebugTraceTransaction};
      activeDebugTraceTransaction=transaction;
      return transaction;
    }
    function finishDebugTraceTransaction(transaction,rollback=false){
      if(!transaction||activeDebugTraceTransaction!==transaction)throw new Error('디버거 실행 기록 변경을 확인할 수 없습니다.');
      if(rollback){
        for(let i=recentDebugEvents.length-1;i>=0;i--)if(recentDebugEvents[i].sequence>transaction.sequence)recentDebugEvents.splice(i,1);
        for(let i=transaction.removed.length-1;i>=0;i--){const entry=transaction.removed[i];if(entry.sequence<=transaction.sequence)recentDebugEvents.unshift(entry);}
        debugEventSequence=transaction.sequence;debugEventsDropped=transaction.dropped;debuggerLocation=transaction.location;
      }
      activeDebugTraceTransaction=transaction.previous;
    }
    function debuggerTrace(){
      const events=recentDebugEvents.map(copy),breakpoints=[...debugBreakpoints].sort();
      return {version:1,paused:debuggerPaused,reason:debuggerReason,location:debuggerLocation?.key??null,breakpoints,events,truncated:debugEventsDropped>0,omitted:debugEventsDropped};
    }
    function debugCommand(value){
      if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).length!==3||!own(value,'sequence')||!own(value,'command')||!own(value,'breakpoints')||
        !Number.isSafeInteger(value.sequence)||value.sequence<1||value.sequence<=debuggerCommandSequence||!['pause','resume','step','breakpoints'].includes(value.command)||
        !Array.isArray(value.breakpoints)||value.breakpoints.length>16||value.breakpoints.some(path=>typeof path!=='string'||!path.length||path.length>256||!/^[A-Za-z0-9_:/#\.\[\]-]+$/.test(path))||new Set(value.breakpoints).size!==value.breakpoints.length)
        throw new Error('실행 디버거 명령을 확인하세요.');
      debuggerCommandSequence=value.sequence;debugBreakpoints.clear();for(const path of value.breakpoints)debugBreakpoints.add(path);
      if(value.command==='breakpoints')return;
      if(value.command==='pause'){debuggerSteps=0;if(!debuggerPaused)debuggerReason='manual';debuggerPaused=true;return;}
      if(value.command==='resume'){
        if(debuggerPaused&&debuggerReason==='breakpoint'&&debuggerLocation)debuggerSkipBreakpoint=debuggerLocation.key;
        debuggerSteps=0;debuggerPaused=false;debuggerReason='running';return;
      }
      if(debuggerReason==='breakpoint'&&debuggerLocation)debuggerSkipBreakpoint=debuggerLocation.key;
      spent=0;activeRule='디버거';
      debuggerSteps=1;debuggerPaused=false;debuggerReason='running';
      const candidates=[...records].sort((a,b)=>a.order-b.order);
      operationDepth++;
      try{
        for(const flow of candidates){if(flow.cancelled||flow.suspended)continue;const outcome=run(flow);if(debuggerPaused||outcome==='halt')break;}
        if(!debuggerPaused){debuggerPaused=true;debuggerReason='waiting';}
      }catch(error){cancelAll();throw new Error('디버거 한 단계 실행: '+error.message);}
      finally{operationDepth--;debuggerSteps=0;}
    }
    function recordFunctionCall(flow,frame){
      frame.traceSequence=++functionCallSequence;
      const entry={sequence:frame.traceSequence,status:'running',suspended:!!flow.suspended,path:flow.calls.map(functionIdentity),origin:functionOrigin(flow),parameters:[],locals:[]};
      updateFunctionValues(entry,frame);recentFunctionCalls.push(entry);
      if(recentFunctionCalls.length>FUNCTION_TRACE_LIMIT){recentFunctionCalls.shift();functionTraceDropped=Math.min(FUNCTION_TRACE_OMITTED_MAX,functionTraceDropped+1);}
    }
    function activeFunctionFrames(){
      const flows=new Set(records);if(currentFlow&&!currentFlow.cancelled)flows.add(currentFlow);
      const frames=new Map();for(const flow of flows)if(!flow.cancelled)for(const frame of flow.calls)if(Number.isSafeInteger(frame.traceSequence))frames.set(frame.traceSequence,{frame,flow});
      return frames;
    }
    function utf8ByteLength(text){let bytes=0;for(const character of text){const code=character.codePointAt(0);bytes+=code<=0x7f?1:code<=0x7ff?2:code<=0xffff?3:4;}return bytes;}
    function functionTrace(){
      const active=activeFunctionFrames();
      for(let index=recentFunctionCalls.length-1;index>=0;index--){
        const entry=recentFunctionCalls[index];if(entry.status!=='running')continue;
        const live=active.get(entry.sequence);if(live){updateFunctionValues(entry,live.frame);entry.suspended=!!live.flow.suspended;}else recentFunctionCalls.splice(index,1);
      }
      const ordered=recentFunctionCalls.slice().reverse(),entries=[];let bytes=64;
      for(const entry of ordered){
        const encoded=JSON.stringify(entry),extra=utf8ByteLength(encoded)+(entries.length?1:0);
        if(bytes+extra>FUNCTION_TRACE_MAX_BYTES)break;
        entries.push(entry);bytes+=extra;
      }
      let omitted=Math.min(FUNCTION_TRACE_OMITTED_MAX,functionTraceDropped+ordered.length-entries.length);
      let result={version:1,entries:entries.map(copy),truncated:omitted>0,omitted};
      while(utf8ByteLength(JSON.stringify(result))>FUNCTION_TRACE_MAX_BYTES&&result.entries.length){result.entries.pop();omitted=Math.min(FUNCTION_TRACE_OMITTED_MAX,omitted+1);result.omitted=omitted;result.truncated=true;}
      return result;
    }
    function removeRunningFunctionCalls(flow){
      const active=new Set(flow.calls.map(frame=>frame.traceSequence).filter(Number.isSafeInteger));if(!active.size)return;
      for(let index=recentFunctionCalls.length-1;index>=0;index--)if(recentFunctionCalls[index].status==='running'&&active.has(recentFunctionCalls[index].sequence))recentFunctionCalls.splice(index,1);
    }
    function finishFunctionTrace(frame,outcome){
      const entry=recentFunctionCalls.find(candidate=>candidate.sequence===frame.traceSequence);if(!entry)return;
      updateFunctionValues(entry,frame);entry.status='returned';entry.suspended=false;
      if(frame.fn.returnType!=='void'&&outcome)entry.returnValue=traceValuePreview(outcome.value);
    }
    function addressPreview(value,field){
      const owner=value?.instance?.actorId,prefix=typeof owner==='string'?'entity:'+owner+':':'';
      return traceText(prefix+String(value?.[field]??''));
    }
    function eventMatch(r,e,frame){
      const own=r.event,ctx=frameContext(frame);
      if(own.type!==e.type)return {matched:false};
      if(own.type==='start'||own.type==='update')return {matched:e.context===ctx};
      if(own.type==='timer')return {matched:e.context===ctx&&e.rule===r.id};
      if(own.source){
        const expected=actorNamed(own.source,frame),actual=lifecycle?(e.sourceRef||lifecycle.reference(e.source)):e.source;
        if(lifecycle?!same(expected,actual):own.source!==e.source)
          return {matched:false,reason:'source',actual:actual===undefined?'(없음)':inspectionValue(actual),expected:inspectionValue(expected)};
      }
      if(own.variable){
        const expected=address(own.variable,frame),actual=e.address||{instance:null,key:e.variable};
        if(!sameAddress(expected,actual,'key'))return {matched:false,reason:'variable',actual:addressPreview(actual,'key'),expected:addressPreview(expected,'key')};
      }
      if(own.name){
        const expected=address(own.name,frame,'signal'),actual=e.address||{instance:null,name:e.name};
        if(!sameAddress(expected,actual,'name'))return {matched:false,reason:'name',actual:addressPreview(actual,'name'),expected:addressPreview(expected,'name')};
      }
      return {matched:true};
    }
    function matches(r,e,frame){return eventMatch(r,e,frame).matched;}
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
          if(info.minimumVersion>version(frame))throw new Error('속성 '+node.property+'에는 행동 형식 '+info.minimumVersion+'이 필요합니다.');
          if(typeof readProperty!=='function')throw new Error('속성 조회 실행기가 없습니다.');
          if(!lifecycle&&(!['actor','parameter','event'].includes(node.target?.kind)||(node.target.kind==='event'&&node.target.field!=='actor')))throw new Error('속성 대상에는 actor 참조가 필요합니다.');
          const actor=actorValue(node.target,event,frame,false,false,info.requires?[info.requires]:[]);id=actor.id;
          result=readProperty(node.property,id);
          if(typeof result!==info.type)throw new Error('속성 반환 타입은 '+info.type+'이어야 합니다.');
          schema.scalar(result);
        }catch(error){throw new Error('속성 '+node.property+' 대상 '+(id||JSON.stringify(node.target))+': '+error.message);}
      }
      else if(node.kind==='operation'){
        const args=node.args;
        if(node.op==='raycast'){
          // Public authoring gates this operation on version 9; validated
          // project behavior is lowered to runtime dialect 7 before execution.
          if(version(frame)<7)throw new Error('광선 질의에는 행동 형식 9가 필요합니다.');
          if(!Array.isArray(args)||args.length!==5||typeof queryPhysics!=='function')throw new Error('광선 질의 실행기가 없습니다.');
          const origin=actorValue(args[0],event,frame,false,false,['body']);
          const direction=args.slice(1,4).map(value=>evaluate(value,event,frame)),distance=evaluate(args[4],event,frame);
          if(direction.some(value=>typeof value!=='number'||!Number.isFinite(value))||typeof distance!=='number'||!Number.isFinite(distance)||distance<.05||distance>64)throw new Error('광선 방향·거리는 유한한 숫자와 0.05~64 범위여야 합니다.');
          if(Math.hypot(...direction)<1e-9)throw new Error('광선 방향 벡터가 0입니다.');
          result=queryPhysics(origin.id,direction,distance);
          if(result!==null&&(lifecycle?(!result||typeof result!=='object'):typeof result!=='string'))throw new Error('광선 질의 결과는 액터 또는 null이어야 합니다.');
          if(lifecycle)return actorReference(result);
          return result;
        }
        if(node.op==='overlaps'){
          // Public authoring gates this operation on behavior 10. Compiled
          // project behavior uses the internal runtime dialect 7.
          if(version(frame)!==7&&version(frame)<10)throw new Error('형상 겹침 질의에는 행동 형식 10이 필요합니다.');
          if(!Array.isArray(args)||args.length!==2||typeof queryShapeOverlap!=='function')throw new Error('형상 겹침 질의 실행기가 없습니다.');
          const firstActor=actorValue(args[0],event,frame,false,false,['body']);
          const secondActor=actorValue(args[1],event,frame,false,false,['body']);
          result=queryShapeOverlap(firstActor.id,secondActor.id);
          if(typeof result!=='boolean')throw new Error('형상 겹침 질의 결과는 참/거짓이어야 합니다.');
          return result;
        }
        const first=evaluate(args[0],event,frame);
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
          case 'hypot':result=Math.hypot(first,second);break;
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
          case 'contains':case 'hasKey':{
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==2||!root||!['array','map'].includes(root.kind))throw new Error('collection 검색에는 descriptor가 있는 array 또는 map 수식이 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            if(node.op==='contains'){
              const element=root.items;
              if(root.kind!=='array'||!Array.isArray(first)||!element||!['boolean','number','string','actor'].includes(element.kind))throw new Error('contains는 기본 타입 또는 actor 원소 array가 필요합니다.');
              if(element.kind==='actor'){
                if(!lifecycle)throw new Error('actor array 검색에는 객체 수명 실행기가 필요합니다.');
                actorReference(second);for(const value of first)actorReference(value);result=first.some(value=>same(value,second,true));
              }else{if(typeof second!==element.kind||first.some(value=>typeof value!==element.kind))throw new Error('contains 값이 array descriptor와 다릅니다.');result=first.includes(second);}
            }else{
              if(root.kind!=='map'||!first||typeof first!=='object'||Array.isArray(first)||Object.getPrototypeOf(first)!==Object.prototype||typeof second!=='string')throw new Error('hasKey에는 map과 문자열 키가 필요합니다.');
              result=Object.hasOwn(first,second);
            }
            break;
          }
          case 'sort':{
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==1||!root||root.kind!=='array'||!Array.isArray(first))throw new Error('정렬에는 descriptor가 있는 array 수식이 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            const element=root.items;
            if(!element||!['boolean','number','string'].includes(element.kind)||first.some(value=>typeof value!==element.kind))throw new Error('정렬은 기본 타입 원소 array만 지원합니다.');
            result=first.slice().sort((left,right)=>left<right?-1:left>right?1:0);
            break;
          }
          case 'append':case 'removeAt':{
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==2||!root||root.kind!=='array'||!Array.isArray(first))throw new Error('array 수정에는 descriptor가 있는 array 수식이 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            const element=root.items;
            if(!element)throw new Error('array 원소 descriptor를 확인하세요.');
            if(node.op==='append'){
              let appended=second;
              if(element.kind==='actor'){if(!lifecycle)throw new Error('actor array 수정에는 객체 수명 실행기가 필요합니다.');appended=actorReference(appended);}
              else if(['array','map','record'].includes(element.kind)){
                const actual=collectionDescriptor(args[1],frame);
                if(!actual||!globalThis.VibeValueTypes.sameType(element,actual))throw new Error('추가할 값의 descriptor가 array 원소와 다릅니다.');
                globalThis.VibeValueTypes.validate(second,{version:1,root:element});
                appended=globalThis.VibeValueTypes.clone(second,{version:1,root:element});
              }else if(typeof second!==element.kind)throw new Error('추가할 값이 array descriptor와 다릅니다.');
              if(first.length>=globalThis.VibeValueTypes.limits.maxElements)throw new Error('array 값은 128개 이하로 제한됩니다.');
              result=[...first,appended];
            }else{
              if(!Number.isInteger(second)||second<0||second>=first.length)throw new Error('array 삭제 인덱스가 범위를 벗어났거나 정수가 아닙니다.');
              result=first.filter((_,index)=>index!==second);
            }
            globalThis.VibeValueTypes.validate(result,{version:1,root});
            break;
          }
          case 'put':case 'delete':{
            const expectedArgs=node.op==='put'?3:2;
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==expectedArgs||!root||root.kind!=='map'||!first||typeof first!=='object'||Array.isArray(first)||Object.getPrototypeOf(first)!==Object.prototype)throw new Error('map 수정에는 descriptor가 있는 map 수식이 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            const valueType=root.values?.kind;
            if(!valueType||typeof second!=='string')throw new Error('map 수정에는 descriptor 값과 문자열 키가 필요합니다.');
            if(node.op==='put'){
              let value=evaluate(args[2],event,frame);
              if(valueType==='actor'){if(!lifecycle)throw new Error('actor map 수정에는 객체 수명 실행기가 필요합니다.');value=actorReference(value);}
              else if(['array','map','record'].includes(valueType)){
                const actual=collectionDescriptor(args[2],frame);
                if(!actual||!globalThis.VibeValueTypes.sameType(root.values,actual))throw new Error('추가할 값의 descriptor가 map 값과 다릅니다.');
                globalThis.VibeValueTypes.validate(value,{version:1,root:root.values});
                value=globalThis.VibeValueTypes.clone(value,{version:1,root:root.values});
              }else if(['boolean','number','string'].includes(valueType)){if(typeof value!==valueType)throw new Error('추가할 값이 map descriptor와 다릅니다.');}
              else throw new Error('map 값 descriptor를 확인하세요.');
              result={...first,[second]:value};
            }else{
              if(!Object.hasOwn(first,second))throw new Error('삭제할 map 키가 없습니다.');
              result={...first};delete result[second];
            }
            globalThis.VibeValueTypes.validate(result,{version:1,root});
            break;
          }
          case 'get':{
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==2||!root||!['array','map'].includes(root.kind))throw new Error('값 조회에는 descriptor가 있는 array 또는 map 수식과 인덱스/키가 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            const element=root.kind==='array'?root.items:root.values;
            if(!element||!['boolean','number','string','actor','array','map','record'].includes(element.kind))throw new Error('값 조회 descriptor를 확인하세요.');
            if(root.kind==='array'){
              if(!Array.isArray(first)||!Number.isInteger(second)||second<0||second>=first.length)throw new Error('array 인덱스가 범위를 벗어났거나 정수가 아닙니다.');
              result=first[second];
            }else{
              if(!first||typeof first!=='object'||Array.isArray(first)||Object.getPrototypeOf(first)!==Object.prototype||typeof second!=='string'||!Object.hasOwn(first,second))throw new Error('map 키가 없거나 값 조회 형식이 다릅니다.');
              result=first[second];
            }
            if(element.kind==='actor'){if(!lifecycle)throw new Error('actor 조회에는 객체 수명 실행기가 필요합니다.');result=actorReference(result);}
            else if(['boolean','number','string'].includes(element.kind)){if(typeof result!==element.kind)throw new Error('조회된 값이 collection descriptor와 다릅니다.');}
            else globalThis.VibeValueTypes.validate(result,{version:1,root:element});
            break;
          }
          case 'length':{
            const root=collectionDescriptor(args[0],frame);
            if(version(frame)!==7||args.length!==1||!root||!['array','map'].includes(root.kind))throw new Error('길이 조회에는 descriptor가 있는 array 또는 map 수식이 필요합니다.');
            globalThis.VibeValueTypes.validate(first,{version:1,root});
            if(root.kind==='array'&&Array.isArray(first))result=first.length;
            else if(root.kind==='map'&&first&&typeof first==='object'&&!Array.isArray(first)&&Object.getPrototypeOf(first)===Object.prototype)result=Object.keys(first).length;
            else throw new Error('길이 조회 값이 변수 descriptor와 다릅니다.');
            break;
          }
          default:
            if(!Object.hasOwn(compare,node.op))throw new Error('지원하지 않는 수식 연산입니다.');
            result=compare[node.op](first,second);
        }
      }else throw new Error('지원하지 않는 수식 노드입니다.');
      if(lifecycle&&result===null)return actorReference(result);
      if(lifecycle&&typeof result==='object'&&actorTypedExpression(node,event,frame))return actorReference(result);
      if(result!==null&&typeof result==='object')return result;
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
      if(['visible','collision','move','rotate','impulse','applyForce','setVelocity','setAngularVelocity','navigate','respawn','setRespawnPoint'].includes(a.type)){
        const physical=a.type==='impulse'||a.type==='applyForce'||a.type==='setVelocity'||a.type==='setAngularVelocity';
        const actor=resolvedActor||actorValue(a.target,event,frame,true,a.type==='collision'||physical||a.type==='navigate');
        if(a.type==='navigate'&&actor&&schema.objectHasRole(actor,'controller')!==true&&!actor.components?.controller&&actor.components?.collider?.kind!=='dynamic')throw new Error('경로 이동 대상에는 controller 또는 동적 collider가 필요합니다.');
        if(a.type==='respawn'||a.type==='setRespawnPoint'){
          if(lifecycle&&!lifecycle.isActive(lifecycle.reference(actor.id)))throw new Error(a.type==='respawn'?'리스폰 대상 액터는 활성 상태여야 합니다.':'리스폰 지점을 설정할 액터는 활성 상태여야 합니다.');
          return {...a,target:actor.id};
        }
        if(physical){
          const collider=actor.components?.collider||actor.body;
          const label=a.type==='impulse'?'충격량':a.type==='applyForce'?'힘 적용':a.type==='setVelocity'?'선속도 설정':'각속도 설정';
          if(!collider||collider.kind!=='dynamic'||actor.components?.controller||schema.objectHasRole(actor,'controller'))throw new Error(label+' 대상은 조작 컴포넌트가 없는 동적 강체여야 합니다.');
        }
        if(a.type==='visible'||a.type==='collision'){
          const enabled=evaluate(a.enabled,event,frame);if(typeof enabled!=='boolean')throw new Error('켜기는 불리언이어야 합니다.');
          return {...a,target:actor.id,enabled};
        }
        // All axes are calculated before one transform is submitted to the simulation.
        const value=a.value.map(node=>evaluate(node,event,frame));
        for(const [axis,n] of value.entries()){
          const physical=a.type==='impulse'||a.type==='applyForce'||a.type==='setVelocity'||a.type==='setAngularVelocity';
          const angular=a.type==='setAngularVelocity';
          const min=angular?-720:physical?-100:a.type==='rotate'?-360:a.type==='move'&&axis===1&&!actor.parentId?0:-64;
          const max=angular?720:physical?100:a.type==='rotate'?360:a.type==='move'&&axis===1&&!actor.parentId?12:64;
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
    let clock=0,tickID=0,sequence=0,currentFlow=null,operationDepth=0;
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
      removeRunningFunctionCalls(flow);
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
    function fresh(rule,event,context=null,root=null){return {rule,event,context,root,current:null,forkedFrom:null,stack:[],calls:[],cancelled:false,debugPaused:false,order:++sequence,...(lifecycle&&event?.sourceRef?{owner:actorReference(event.sourceRef)}:{})};}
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
      recordFunctionCall(flow,frame);
      if(flow.debugCurrentLocation)recordDebugEvent('call',flow,flow.debugCurrentLocation,'call',frame.fn.id);
      pushBlock(flow,frame.fn.actions,undefined,frame,'함수 '+names(flow).join(' → ')+'.actions',frame.body);
    }
    function finishCall(flow,outcome){
      let index=flow.stack.length-1;while(index>=0&&flow.stack[index].kind!=='call')index--;
      if(index<0)throw new Error('함수 밖에서 반환할 수 없습니다.');
      const {frame,caller,action:a,callsite}=flow.stack[index];
      try {
        if(frame.fn.returnType!=='void'){
          if(!outcome)throw new Error('함수 반환값이 없습니다: '+frame.fn.id);
          checkedValue(outcome.value,{name:frame.fn.name,type:frame.fn.returnType,typeSchema:frame.fn.returnSchema});
          if(Object.hasOwn(a,'result'))set(a.result,outcome.value,caller);
        }
      }catch(error){throw new Error('함수 '+names(flow).join(' → ')+'.result: '+error.message);}
      if(callsite)recordDebugEvent('return',flow,debugPosition(callsite.body,callsite.branches,callsite.actionIndex),'return',frame.fn.id);
      finishFunctionTrace(frame,outcome);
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
    function containsLoopEscapeAction(actions){
      for(const action of actions||[]){
        if(['wait','startTask','cancelTask','tweenMove','tweenRotate','call','return','portal','win','lose','destroy','active'].includes(action.type))return true;
        if(containsLoopEscapeAction(action.then)||containsLoopEscapeAction(action.else)||containsLoopEscapeAction(action.actions))return true;
      }
      return false;
    }
    function action(a,event,frame,path,flow){
      use();if(frame?.project&&['emit','portal'].includes(a.type))throw new Error('프로젝트 공용 함수의 '+a.type+'은 호출하는 레벨에서 처리하세요.');
      switch(a.type){
        case 'set':set(a.variable,evaluate(a.value,event,frame),frame);break;
        case 'add':set(a.variable,read(a.variable,frame)+evaluate(a.value,event,frame),frame);break;
        case 'toggle':set(a.variable,!read(a.variable,frame),frame);break;
        case 'emit':{const at=address(a.name,frame,'signal');signalType(at);enqueue({type:'signal',name:at.name,address:at,...(Object.hasOwn(a,'payload')?{payload:evaluate(a.payload,event,frame)}:{})});break;}
        case 'call':pushCall(flow,a,frame,prepareCall(a,event,frame,flow));break;
        case 'if':{const yes=evaluate(a.condition,event,frame),branch=yes?'then':'else';if(flow.debugCurrentLocation)recordDebugEvent('branch',flow,flow.debugCurrentLocation,'if',branch);pushBlock(flow,yes?a.then:a.else,event,frame,path+'.'+branch,flow.current.body,[...flow.current.branches,{actionIndex:flow.current.actionIndex,branch}]);break;}
        case 'forEach':{
          const source=frame?.definitions?.get(a.variable)||definitions.get(a.variable),item=frame?.definitions?.get(a.itemVariable)||definitions.get(a.itemVariable),index=frame?.definitions?.get(a.indexVariable)||definitions.get(a.indexVariable),key=frame?.definitions?.get(a.keyVariable)||definitions.get(a.keyVariable);
          const first=read(a.variable,frame);
          const root=source?.typeSchema?globalThis.VibeValueTypes.descriptor(source.typeSchema):null,kind=root?.kind;
          if(version(frame)!==7||!['array','map'].includes(source?.type)||kind!==source.type||!source?.typeSchema||!['array','map'].includes(kind)||a.variable===a.itemVariable||a.variable===a.indexVariable||a.itemVariable===a.indexVariable||a.itemVariable===undefined||a.indexVariable===undefined)throw new Error('순회에는 descriptor가 있는 직접 array/map 변수와 출력 변수가 필요합니다.');
          const element=kind==='array'?root.items:root.values;
          const compound=['array','map','record'].includes(element?.kind),itemDescriptorMatches=compound?!!item?.typeSchema&&globalThis.VibeValueTypes.sameType(element,item.typeSchema.root):!item?.typeSchema;
          const itemMatches=value=>{if(element?.kind==='actor'){if(!lifecycle)throw new Error('actor 순회에는 객체 수명 실행기가 필요합니다.');actorReference(value);return true;}if(['boolean','number','string'].includes(element?.kind))return typeof value===element.kind;globalThis.VibeValueTypes.validate(value,{version:1,root:element});return true;};
          if(!element||!['boolean','number','string','actor','array','map','record'].includes(element.kind)||item?.type!==element.kind||!itemDescriptorMatches||index?.type!=='number')throw new Error('순회 descriptor 또는 값·인덱스 타입이 다릅니다.');
          let values,keys;
          if(kind==='array'){
            if(a.keyVariable!==undefined||!Array.isArray(first)||first.length>128)throw new Error('array 순회는 keyVariable 없이 최대 128개까지 처리합니다.');
            for(const value of first)if(!itemMatches(value))throw new Error('array 원소가 itemVariable descriptor와 다릅니다.');
            values=first.slice();
          }else{
            if(typeof a.keyVariable!=='string'||a.keyVariable===a.variable||a.keyVariable===a.itemVariable||a.keyVariable===a.indexVariable||key?.type!=='string'||!first||typeof first!=='object'||Array.isArray(first)||Object.getPrototypeOf(first)!==Object.prototype)throw new Error('map 순회에는 서로 다른 string keyVariable이 필요합니다.');
            // ECMAScript's default sort is a stable UTF-16 code-unit ordering,
            // independent of insertion history or host locale.
            keys=Object.keys(first).sort();
            if(keys.length>128)throw new Error('map 순회는 최대 128개까지 처리합니다.');
            for(const name of keys)if(!itemMatches(first[name]))throw new Error('map 원소가 itemVariable descriptor와 다릅니다.');
            values=keys.map(name=>first[name]);
          }
          if(!Array.isArray(a.actions)||containsLoopEscapeAction(a.actions))throw new Error('컬렉션 순회 본문에는 대기·작업 제어·액터 수명 변경·함수 호출·레벨 이동·종료 행동을 넣을 수 없습니다.');
          flow.stack.push({kind:'iterate',values,...(keys?{keys,keyVariable:a.keyVariable}:{}),nextIndex:0,actions:a.actions,event,frame,path,body:flow.current.body,branches:flow.current.branches,itemVariable:a.itemVariable,indexVariable:a.indexVariable});
          break;
        }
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
        case 'respawn':{
          const result=concrete(a,event,frame);perform(result);
          for(const type of ['move','rotate']){
            const channel=result.target+':'+type,previous=channels.get(channel);
            if(!previous)continue;
            if(previous===flow){channels.delete(channel);previous.tween=null;previous.suspended=false;}
            else cancel(previous);
          }
          delete state.transforms[result.target];break;
        }
        case 'playAudio':{
          const origin=event||flow.event,sourceActorId=origin?.sourceRef?.actorId||origin?.source;
          perform({...a,...(typeof sourceActorId==='string'?{sourceActorId}:{})});break;
        }
        default:perform(concrete(a,event,frame));if(version(frame)>=3&&['portal','win','lose'].includes(a.type)){cancelAll();cancel(flow);return 'halt';}
      }
    }
    function run(flow){
      const outer=currentFlow;currentFlow=flow;
      flow.debugPaused=false;
      try {
      activeRule=flow.rule;
      while(!flow.cancelled&&!flow.suspended&&flow.stack.length){
        if(!flowAlive(flow)){cancel(flow);break;}
        const top=flow.stack[flow.stack.length-1];
        if(top.kind==='iterate'){
          if(top.nextIndex===top.values.length){flow.stack.pop();continue;}
          const index=top.nextIndex++,item=top.values[index];
          use();if(top.keys)set(top.keyVariable,top.keys[index],top.frame);set(top.itemVariable,item,top.frame);set(top.indexVariable,index,top.frame);
          pushBlock(flow,top.actions,top.event,top.frame,top.path+'['+index+'].actions',top.body,top.branches);
          continue;
        }
        if(top.kind==='call'){finishCall(flow);continue;}
        if(top.index===top.actions.length){flow.stack.pop();continue;}
        const index=top.index,path=top.path+'['+index+']',location=debugLocation(flow,top,index);
        if(debuggerPaused){retain(flow);flow.debugPaused=true;return 'debug-paused';}
        if(debuggerSkipBreakpoint===location.key)debuggerSkipBreakpoint=null;
        else if(debugBreakpoints.has(location.key)){
          debuggerLocation=location;recordDebugEvent('breakpoint',flow,location,top.actions[index]?.type||'unknown');
          debuggerPaused=true;debuggerReason='breakpoint';retain(flow);flow.debugPaused=true;return 'debug-paused';
        }
        top.index++;
        flow.current={body:top.body,branches:top.branches,actionIndex:index};
        flow.debugCurrentLocation=location;
        const actionType=top.actions[index]?.type||'unknown';
        const debugTransaction=['spawn','spawnProgram'].includes(actionType)?beginDebugTraceTransaction():null;
        try {
          recordDebugEvent('action',flow,location,actionType);
          const outcome=action(top.actions[index],top.event,top.frame,path,flow);
          let stepped=false;
          if(debuggerSteps>0){debuggerSteps--;if(debuggerSteps===0){debuggerLocation=location;debuggerPaused=true;debuggerReason='step';stepped=true;}}
          if(debugTransaction)finishDebugTraceTransaction(debugTransaction);
          if(stepped){retain(flow);flow.debugPaused=true;return 'debug-paused';}
          if(outcome==='halt')return 'halt';
        }
        catch(error){if(debugTransaction)finishDebugTraceTransaction(debugTransaction,true);throw new Error(path+': '+error.message);}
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
    let physicsBudget=false;
    function processTick(dt,sensors={}) {
      if(physicsBudget)physicsBudget=false;else{spent=0;tickID++;}activeRule='';clock+=dt;
      const ready=[];
      for(const flow of records){
        activeRule=flow.rule;use();
        if(lifecycle&&(!flowAlive(flow))){cancel(flow);continue;}
        if(flow.debugPaused&&debuggerPaused)continue;
        if(flow.debugPaused&&!flow.suspended){ready.push(flow);continue;}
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
      for(const context of contexts){
        for(const r of context.source.rules)if(r.event.type==='timer'&&!context.once.has(r.id)){
          let time=context.times.get(r.id)+dt;while(time+1e-12>=r.event.seconds){time-=r.event.seconds;enqueue({type:'timer',rule:r.id,context:context.context});}context.times.set(r.id,time);
        }
      }
      ready.sort((a,b)=>a.wake-b.wake||a.order-b.order);
      for(const flow of ready)enqueue({resume:flow});
      drainEvents(true,true,event=>event.type!=='update');
    }
    function prePhysicsTick() {
      operationDepth++;
      try {
        spent=0;activeRule='';tickID++;
        const contexts=[{context:null,source:logic,once},...[...instances].filter(([,i])=>lifecycle.isActive(i.root)&&i.started).map(([key,i])=>({context:key,source:i.program.logic,once:i.once}))];
        for(const context of contexts){
          const queued=queue.some(event=>event.type==='update'&&event.context===context.context);
          if(!queued&&context.source.rules.some(r=>r.event.type==='update'&&!context.once.has(r.id)))enqueue({type:'update',context:context.context});
        }
        physicsBudget=true;
        drainEvents(true,true,event=>event.type==='update');
      }catch(error){physicsBudget=false;cancelAll();throw new Error('규칙 '+(activeRule||'물리 업데이트')+': '+error.message);}
      finally{operationDepth--;}
    }
    function drainEvents(allowStart,allowResume=true,accept) {
      const deferred=[];
      for(let cursor=0;cursor<queue.length;cursor++){
        const event=queue[cursor];
        if(!liveEvent(event))continue;
        if(accept&&!accept(event)){deferred.push(event);continue;}
        if(event.resume&&(event.resume.cancelled||!flowAlive(event.resume))){cancel(event.resume);continue;}
        if(event.type==='start'&&event.context!==null){
          const item=instances.get(event.context);if(!item||item.started||!lifecycle.isActive(item.root))continue;
        }
        if(event.type==='update'&&event.context!==null){const item=instances.get(event.context);if(!item||!item.started||!lifecycle.isActive(item.root)){deferred.push(event);continue;}}
        use();
        // UI actions can run before New Game without consuming the world's
        // initial start subscriptions (including installed prefab programs).
        if(event.type==='start'&&!allowStart||event.resume&&!allowResume){deferred.push(event);continue;}
        if(event.resume){
          const flow=event.resume;if(flow.cancelled)continue;
          use();flow.suspended=false;
          const outcome=run(flow);if(outcome==='halt')return;
          if(outcome==='debug-paused'){queue=deferred.concat(queue.slice(cursor+1));return;}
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
          use();if(ran.has(r.id))continue;
          const eventResult=eventMatch(r,event,frame);
          if(!eventResult.matched){if(eventResult.reason)recordEventMismatch(r,event,entry.context,eventResult);continue;}
          activeRule=r.id;
          let passes=true,truncated=r.conditions.length>RULE_CONDITION_LIMIT,evaluated=0;const observed=[];
          for(const c of r.conditions){use();evaluated++;const result=inspectCondition(c,event,frame);if(observed.length<RULE_CONDITION_LIMIT)observed.push(result);if(!result.passed){passes=false;break;}}
          recordRuleEvaluation(r,event,entry.context,observed,passes,truncated,!passes&&evaluated<r.conditions.length);
          if(!passes)continue;if(r.once)ran.add(r.id);
          const localEvent={...event,...(r.event.type==='change'?{variable:r.event.variable}:{}),...(r.event.type==='signal'?{name:r.event.name}:{})};
          const root=contextBody('rule',r.id,entry.context);
          const flow=fresh(r.id,localEvent,entry.context,root);pushBlock(flow,r.actions,localEvent,frame,'규칙 '+r.id+'.actions',root);
          const outcome=run(flow);if(outcome==='halt')return;
          if(outcome==='debug-paused'){queue=deferred.concat(queue.slice(cursor+1));return;}
        }
      }
      queue=deferred;
    }
    function tick(...args){operationDepth++;try{return processTick(...args);}catch(error){cancelAll();throw new Error('규칙 '+(activeRule||'이벤트')+': '+error.message);}finally{operationDepth--;}}
    function dispatch(actions,origin) {
      // This is an internal entry for already validated/compiled UI actions.
      // Do not use tick(0): even a zero tick advances scheduler eligibility,
      // senses contacts and can resume an existing wait(0) while paused.
      if(!Array.isArray(actions)||actions.length<1||actions.length>16)throw new Error('UI 행동 목록을 확인하세요.');
      // Reject a forged/stale root or mismatched body before modifying budgets,
      // sequence numbers or the queue, and outside the cancelAll error boundary.
      const root=uiBody(actions,origin),owned=copy(actions);
      spent=0;activeRule='UI';operationDepth++;
      try {
        const flow=fresh('UI',undefined,null,root);pushBlock(flow,owned,undefined,{context:null,actionVersion:7},'UI.actions',root);
        const outcome=run(flow);if(outcome!=='halt'&&outcome!=='debug-paused')drainEvents(false,false);
      }catch(error){cancelAll();throw new Error('UI 행동: '+error.message);}finally{operationDepth--;}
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
    // Component checkpoint only: a fresh candidate can consume this state, but
    // simulation/physics/UI and publication remain the enclosing owner's job.
    const cpLimits={flows:2176,frames:32768,events:8192,queue:4096,stack:96,pairs:65536};
    const cpFail=message=>{throw new Error('행동 체크포인트: '+message);};
    const cpInt=(value,max=Number.MAX_SAFE_INTEGER,min=0)=>{if(!Number.isSafeInteger(value)||Object.is(value,-0)||value<min||value>max)cpFail('정수 범위를 확인하세요.');return value;};
    const cpNumber=(value,min=0,max=Number.MAX_VALUE)=>{if(typeof value!=='number'||!Number.isFinite(value)||value<min||value>max)cpFail('숫자 범위를 확인하세요.');return value;};
    const cpBool=value=>{if(typeof value!=='boolean')cpFail('불리언이 필요합니다.');return value;};
    const cpList=(value,max,min=0)=>{if(!Array.isArray(value)||value.length<min||value.length>max)cpFail('배열 한도를 확인하세요.');return value;};
    const cpShape=(value,required,optional=[])=>{if(!value||typeof value!=='object'||Array.isArray(value)||required.some(k=>!own(value,k))||Object.keys(value).some(k=>!required.includes(k)&&!optional.includes(k)))cpFail('필수/알 수 없는 속성을 확인하세요.');return value;};
    const cpID=value=>{if(typeof value!=='string'||!/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(value))cpFail('ID를 확인하세요.');return value;};
    const cpHash=value=>{if(typeof value!=='string'||!/^[0-9a-f]{64}(?![\s\S])/.test(value))cpFail('원본 지문을 확인하세요.');return value;};
    const cpContext=key=>{if(key===null||key===undefined)return null;const [session,levelId,actorId,generation]=JSON.parse(key);return {session,levelId,actorId,generation};};
    const cpMap=(pairs,max,read)=>{const result=new Map();for(const pair of cpList(pairs,max)){cpList(pair,2,2);if(result.has(pair[0]))cpFail('중복된 Map 키입니다.');result.set(pair[0],read(pair[1],pair[0]));}return result;};
    function cpBody(body){
      cpShape(body,['container','kind','id'],['containerId']);cpID(body.id);
      let source;
      if(body.container==='world'){if(own(body,'containerId'))cpFail('world body 소유자가 다릅니다.');source=logic;}
      else if(body.container==='program'){cpID(body.containerId);source=catalog.get(body.containerId)?.logic;}
      else if(body.container==='project'){if(own(body,'containerId')||body.kind!=='function')cpFail('공용 함수 body를 확인하세요.');const fn=shared.get(body.id);if(!fn)cpFail('공용 함수를 찾을 수 없습니다.');return {actions:fn.actions,fn};}
      else if(body.container==='ui'){cpID(body.containerId);if(body.kind!=='uiAction')cpFail('UI body를 확인하세요.');const entry=uiRoots?.get(JSON.stringify([body.containerId,body.id]));if(!entry)cpFail('UI 원본 바인딩이 없습니다.');return {actions:entry.actions};}
      else cpFail('body 종류를 확인하세요.');
      if(!source||!['rule','function'].includes(body.kind))cpFail('원본 body를 찾을 수 없습니다.');
      const entry=(body.kind==='rule'?source.rules:source.functions||[]).find(value=>value.id===body.id);
      if(!entry)cpFail('원본 body ID가 다릅니다.');return {actions:entry.actions,...(body.kind==='function'?{fn:entry}:{rule:entry})};
    }
    function cpActions(body,branches){
      let actions=cpBody(body).actions;
      for(const step of cpList(branches,8)){cpShape(step,['actionIndex','branch']);const action=actions[cpInt(step.actionIndex,actions.length-1)];if(action?.type!=='if'||!['then','else'].includes(step.branch))cpFail('분기 위치가 다릅니다.');actions=action[step.branch];}
      return actions;
    }
    function cpPosition(position,nullable=false){
      if(nullable&&position===null)return null;
      cpShape(position,['body','branches','actionIndex']);const actions=cpActions(position.body,position.branches);cpInt(position.actionIndex,actions.length-1);return position;
    }
    function cpRoot(root,rule,cancelled=false){
      const body=cpBody(root);if(root.kind==='function'||root.container==='project'||root.kind==='rule'&&root.id!==rule||root.kind==='uiAction'&&rule!=='UI')cpFail('흐름 루트가 원본 규칙/UI와 다릅니다.');
      return body;
    }
    function captureCheckpoint(options){
      cpShape(options,['contentHash','catalogHash'],['budget']);cpHash(options.contentHash);cpHash(options.catalogHash);
      if(operationDepth||currentFlow||pendingReceipt)cpFail('처리 중에는 캡처할 수 없습니다.');
      if(!lifecycle?.snapshot||!globalThis.VibeCheckpointCodec)cpFail('체크포인트 실행기가 없습니다.');
      cpNumber(clock);cpInt(tickID);cpInt(sequence);cpInt(eventSequence);cpInt(spent,2048);
      const registry=lifecycle.snapshot(),flowIDs=new Map(),frameIDs=new Map(),eventIDs=new Map(),flowValues=[],frameValues=[],eventValues=[];
      const idFor=(map,list,value,max)=>{if(value===undefined||value===null)return null;if(map.has(value))return map.get(value);if(list.length>=max)cpFail('그래프 한도를 초과했습니다.');const id=list.length+1;map.set(value,id);list.push(value);return id;};
      const flowID=value=>idFor(flowIDs,flowValues,value,cpLimits.flows),frameID=value=>idFor(frameIDs,frameValues,value,cpLimits.frames),eventID=value=>idFor(eventIDs,eventValues,value,cpLimits.events);
      cpList([...records],128);cpList([...named],128);cpList([...channels],128);cpList([...instances],256);
      const retainedFlowIds=[...records].map(flowID),queued=queue.map(eventID);cpList(queue,cpLimits.queue);
      const flows=[],frames=[],events=[];
      for(let fi=0,ei=0;fi<flowValues.length||ei<eventValues.length;){
        while(fi<flowValues.length){const flow=flowValues[fi++];cpRoot(flow.root,flow.rule,flow.cancelled);cpList(flow.stack,cpLimits.stack);cpList(flow.calls,8);
          flows.push({id:flowID(flow),rule:flow.rule,event:eventID(flow.event),context:cpContext(flow.context),root:flow.root,current:flow.current??null,forkedFrom:flow.forkedFrom??null,cancelled:!!flow.cancelled,order:flow.order,owner:flow.owner??null,task:flow.key?JSON.parse(flow.key):null,suspended:!!flow.suspended,wake:flow.wake??null,eligible:flow.eligible??null,tween:flow.tween??null,
            stack:flow.stack.map(entry=>entry.kind==='block'?{kind:'block',body:entry.body,branches:entry.branches,index:entry.index,event:eventID(entry.event),frame:frameID(entry.frame),path:entry.path}:{kind:'call',frame:frameID(entry.frame),caller:frameID(entry.caller),callsite:entry.callsite}),calls:flow.calls.map(frameID)});
        }
        while(ei<eventValues.length){const event=eventValues[ei++],value={id:eventID(event)};for(const key of Object.keys(event)){if(event[key]===undefined)continue;value[key]=key==='resume'?flowID(event.resume):key==='context'?cpContext(event.context):event[key];}events.push(value);}
      }
      for(const frame of frameValues){const value={id:frameID(frame),kind:frame.fn?'function':'context',context:cpContext(frameContext(frame)),actionVersion:version(frame)};if(frame.fn)Object.assign(value,{body:frame.body,parameters:frame.parameters,values:frame.values});frames.push(value);}
      const value={version:1,source:{contentHash:options.contentHash,catalogHash:options.catalogHash,levelId:registry.levelId,session:registry.session,behaviorABI:1},clocks:{clock,tickID,sequence,eventSequence,spent,activeRule},state:{variables:state.variables,once:[...once],visible:state.visible,collision:state.collision,transforms:state.transforms},
        instances:[...instances.values()].map(item=>({programId:item.program.id,root:item.root,nodes:[...item.nodes].map(([id,ref])=>({id,ref})),bindings:item.bindings,started:item.started,variables:item.variables,once:[...item.once],timerTimes:[...item.timerTimes],bornAfter:item.bornAfter})),
        frames,events,flows,retainedFlowIds,named:[...named].map(([key,flow])=>[JSON.parse(key),flowID(flow)]),channels:[...channels].map(([key,flow])=>[key,flowID(flow)]),queue:queued,timerTimes:[...timerTimes],previous:{triggers:[...previousTriggers],contacts:[...previousContacts],triggerPairs:[...previousTriggerPairs.values()],contactPairs:[...previousContactPairs.values()]}};
      return globalThis.VibeCheckpointCodec.encode(value,{budget:options.budget});
    }
    function hydrateCheckpoint(data,options){
      cpShape(data,['version','source','clocks','state','instances','frames','events','flows','retainedFlowIds','named','channels','queue','timerTimes','previous']);if(data.version!==1)cpFail('지원하지 않는 행동 형식입니다.');
      cpShape(data.source,['contentHash','catalogHash','levelId','session','behaviorABI']);if(data.source.behaviorABI!==1)cpFail('행동 ABI가 다릅니다.');cpHash(data.source.contentHash);cpHash(data.source.catalogHash);cpID(data.source.levelId);cpID(data.source.session);
      const identity=options.identity,decl=options.declarations,api=globalThis.VibeCheckpointIdentity,registry=lifecycle?.snapshot?.();
      if(!api||!registry)cpFail('후보 실행기가 없습니다.');
      cpShape(data.state,['variables','once','visible','collision','transforms']);
      // Establish both opaque brands before touching any candidate property.
      const worldValues=api.prepareVariableValues(decl,identity,{levelId:data.source.levelId,instance:null},data.state.variables);
      if(data.source.contentHash!==options.contentHash||data.source.catalogHash!==options.catalogHash||identity.projection.contentHash!==options.contentHash||registry.levelId!==data.source.levelId||registry.session===data.source.session||identity.sourceSession!==data.source.session)cpFail('원본/실행 association이 다릅니다.');
      const projected=identity.projection.levels.find(level=>level.levelId===registry.levelId);
      if(!projected||projected.catalogHash!==options.catalogHash||!sameBody(projected.registry,registry))cpFail('후보 등록부가 identity와 다릅니다.');
      const sourceRef=value=>{if(value!==null){cpShape(value,['session','levelId','actorId','generation']);cpID(value.session);cpID(value.levelId);cpID(value.actorId);cpInt(value.generation);}return value;};
      const remap=value=>identity.remapReference(sourceRef(value));
      const context=(value,allowDead=false)=>{if(value===null)return null;const next=remap(value);originalForOwner(value);if(!allowDead&&!instances.has(contextKey(next)))cpFail('살아 있는 프로그램 문맥이 필요합니다.');return contextKey(next);};
      const originalForOwner=value=>{if(value===null)return logic;sourceRef(value);if(value.session!==data.source.session||value.levelId!==data.source.levelId||value.generation<1||value.actorId!=='rt_'+value.generation.toString(36)+'_0')cpFail('지속 주소의 소유자가 다릅니다.');remap(value);const witness=identity.lookupGeneration(value.levelId,value.generation),program=catalog.get(witness?.programId);if(!program||witness.kind==='raw')cpFail('지속 주소의 원본 프로그램이 없습니다.');return program.logic;};
      const addressed=(value,kind)=>{const field=kind==='variable'?'key':'name';cpShape(value,['instance',field]);const source=originalForOwner(value.instance),next={instance:remap(value.instance),[field]:value[field]};privateAddress(next,field,lifecycle);if(kind==='variable'){const definition=source.variables.find(d=>schema.ref(d)===value.key);if(!definition)cpFail('지속 변수 원본을 찾을 수 없습니다.');return {next,definition};}if(!signalNames(source).has(value.name))cpFail('지속 신호 원본을 찾을 수 없습니다.');return {next,definition:{type:source.signals?.find(s=>s.name===value.name)?.type||'none'}};};
      const typed=(value,definition)=>{if(definition.type==='actor')return remap(value);schema.value(value,definition);return value;};
      const values=(input,defs,prefix='')=>{cpShape(input,defs.map(d=>prefix+d.id));const result=Object.create(null);for(const d of defs)result[prefix+d.id]=typed(input[prefix+d.id],d);return result;};
      const onceSet=(values,source)=>{const result=new Set(),allowed=new Set(source.rules.filter(r=>r.once).map(r=>r.id));for(const id of cpList(values,128)){if(!allowed.has(id)||result.has(id))cpFail('once 규칙을 확인하세요.');result.add(id);}return result;};
      const times=(input,source)=>{const expected=source.rules.filter(r=>r.event.type==='timer'),result=cpMap(input,128,(value,id)=>{const rule=expected.find(r=>r.id===id);if(!rule)cpFail('타이머 원본을 확인하세요.');return cpNumber(value,-1e-9,rule.event.seconds);});if(result.size!==expected.length||expected.some(r=>!result.has(r.id)))cpFail('타이머 목록이 다릅니다.');return result;};
      cpShape(data.clocks,['clock','tickID','sequence','eventSequence','spent','activeRule']);if(typeof data.clocks.activeRule!=='string'||data.clocks.activeRule.length>64)cpFail('현재 진단 규칙을 확인하세요.');activeRule=data.clocks.activeRule;clock=cpNumber(data.clocks.clock);tickID=cpInt(data.clocks.tickID);sequence=cpInt(data.clocks.sequence);eventSequence=cpInt(data.clocks.eventSequence);spent=cpInt(data.clocks.spent,2048);
      cpShape(data.state,['variables','once','visible','collision','transforms']);
      state.variables={...worldValues};once.clear();for(const id of onceSet(data.state.once,logic))once.add(id);
      instances=new Map();
      for(const saved of cpList(data.instances,256)){
        cpShape(saved,['programId','root','nodes','bindings','started','variables','once','timerTimes','bornAfter']);const program=catalog.get(cpID(saved.programId));if(!program)cpFail('프로그램 원본이 없습니다.');
        const root=remap(saved.root),witness=identity.lookupGeneration(data.source.levelId,saved.root?.generation);if(witness?.programId!==program.id)cpFail('프로그램 생성 원본이 다릅니다.');
        cpShape(saved.bindings,['actors','variables','signals','portals']);const prepared=api.preparePrivateBindings(decl,identity,saved.root,{variables:saved.bindings.variables,signals:saved.bindings.signals}),bindings={actors:Object.create(null),variables:prepared.variables,signals:prepared.signals,portals:saved.bindings.portals};
        cpShape(saved.bindings.actors,program.inputs.actors.map(d=>d.id));for(const input of program.inputs.actors)bindings.actors[input.id]=remap(saved.bindings.actors[input.id]);
        const persistent=api.prepareVariableValues(decl,identity,{levelId:data.source.levelId,instance:saved.root},saved.variables),nodes=cpList(saved.nodes,64,1).map(node=>{cpShape(node,['id','ref']);return {id:node.id,ref:remap(node.ref)};});
        const item=makeInstance(program,root,nodes,bindings,cpBool(saved.started),persistent,saved.once,lifecycle,true),key=contextKey(root);if(instances.has(key))cpFail('중복된 프로그램입니다.');
        // Keep the independently owned typed values; no JSON clone at this boundary.
        item.bindings=bindings;item.variables={...persistent};item.timerTimes=times(saved.timerTimes,program.logic);item.bornAfter=cpInt(saved.bornAfter,eventSequence);instances.set(key,item);
      }
      for(const actor of registry.actors){
        if(actor.generation<1||actor.id!=='rt_'+actor.generation.toString(36)+'_0')continue;
        const witness=identity.lookupGeneration(registry.levelId,actor.generation);
        if(witness?.programId&&witness.kind!=='raw'){
          const key=contextKey({session:registry.session,levelId:registry.levelId,actorId:actor.id,generation:actor.generation});
          if(instances.get(key)?.program.id!==witness.programId)cpFail('살아 있는 프로그램 문맥이 누락되었습니다.');
        }
      }
      if(!programMode&&instances.size)cpFail('프로그램 실행 형식이 필요합니다.');budgets(instances);for(const item of instances.values())validateBindings(item.program,item.bindings,instances,lifecycle,true);
      const effectTarget=id=>{cpID(id);if(!lifecycle.exists(lifecycle.reference(id)))cpFail('효과 대상 액터가 없습니다.');return id;};
      for(const name of ['visible','collision']){cpShape(data.state[name],[],Object.keys(data.state[name]));state[name]=Object.create(null);for(const [id,value]of Object.entries(data.state[name]))state[name][effectTarget(id)]=cpBool(value);}
      cpShape(data.state.transforms,[],Object.keys(data.state.transforms));state.transforms=Object.create(null);for(const [id,fields]of Object.entries(data.state.transforms)){effectTarget(id);cpShape(fields,[],['position','rotation']);if(!Object.keys(fields).length)cpFail('빈 변환 상태입니다.');const next={};for(const [name,vector]of Object.entries(fields)){cpList(vector,3,3);for(const n of vector)cpNumber(n,name==='position'?-64:-360,name==='position'?64:360);if(name==='position'&&!object(id).parentId&&(vector[1]<0||vector[1]>12))cpFail('부모 없는 위치 범위를 확인하세요.');next[name]=vector.slice();checkTransform({type:name==='position'?'move':'rotate',target:id,value:next[name]});}state.transforms[id]=next;}
      const frames=new Map(),events=new Map(),flows=new Map();
      for(const saved of cpList(data.frames,cpLimits.frames)){
        cpShape(saved,['id','kind','context','actionVersion'],['body','parameters','values']);const id=cpInt(saved.id,cpLimits.frames,1);if(frames.has(id))cpFail('중복 frame ID입니다.');const ctx=context(saved.context),actionVersion=cpInt(saved.actionVersion,16,1);
        let frame={context:ctx,actionVersion};
        if(saved.kind==='function'){
          cpShape(saved,['id','kind','context','actionVersion','body','parameters','values']);const resolved=cpBody(saved.body),fn=resolved.fn;if(!fn)cpFail('함수 frame 원본이 없습니다.');const project=saved.body.container==='project';
          if(saved.body.container==='program'&&instanceFor(ctx).program.id!==saved.body.containerId||saved.body.container==='world'&&ctx!==null)cpFail('함수 frame 소유자가 다릅니다.');
          frame={...frame,project,name:(actionVersion>=4?(project?'project:':'level:'):'')+fn.id,fn,body:saved.body,parameters:values(saved.parameters,fn.parameters),values:values(saved.values,fn.locals,'local:'),definitions:new Map(fn.locals.map(d=>['local:'+d.id,d]))};
        }else if(saved.kind!=='context'||own(saved,'body')||own(saved,'parameters')||own(saved,'values'))cpFail('frame 종류를 확인하세요.');
        frames.set(id,frame);
      }
      const frameAt=id=>{if(id===null)return undefined;const frame=frames.get(cpInt(id,cpLimits.frames,1));if(!frame)cpFail('frame 연결이 없습니다.');return frame;};
      for(const saved of cpList(data.flows,cpLimits.flows)){cpShape(saved,['id','rule','event','context','root','current','forkedFrom','cancelled','order','owner','task','suspended','wake','eligible','tween','stack','calls']);const id=cpInt(saved.id,cpLimits.flows,1);if(flows.has(id))cpFail('중복 flow ID입니다.');flows.set(id,{});}
      const flowAt=id=>{const flow=flows.get(cpInt(id,cpLimits.flows,1));if(!flow)cpFail('flow 연결이 없습니다.');return flow;};
      for(const saved of cpList(data.events,cpLimits.events)){
        cpShape(saved,['id','serial'],['type','context','rule','source','sourceRef','otherRef','variable','address','old','new','name','payload','resume']);const id=cpInt(saved.id,cpLimits.events,1);if(events.has(id))cpFail('중복 event ID입니다.');const event={serial:cpInt(saved.serial,eventSequence,1)};
        if(own(saved,'resume')){cpShape(saved,['id','serial','resume']);event.resume=flowAt(saved.resume);}
        else {
          const type=saved.type;if(!['start','update','timer','enter','exit','interact','contactBegin','contactEnd','change','signal'].includes(type))cpFail('이벤트 종류를 확인하세요.');event.type=type;
          const common=['id','serial','type'],sensor=['source','sourceRef','otherRef'];
          if(type==='start')cpShape(saved,[...common,'context']);
          else if(type==='update')cpShape(saved,[...common,'context']);
          else if(type==='timer')cpShape(saved,[...common,'context','rule']);
          else if(type==='change')cpShape(saved,[...common,'variable','address','old','new'],['source','sourceRef']);
          else if(type==='signal')cpShape(saved,[...common,'name','address'],['payload']);
          else cpShape(saved,[...common,'source'],sensor.slice(1));
          if(own(saved,'context'))event.context=context(saved.context,true);
          if(type==='start'||type==='update'||type==='timer'){if(!own(saved,'context'))cpFail('이벤트 문맥이 없습니다.');if(type==='update'){const source=originalForOwner(saved.context);if(!source.rules.some(r=>r.event.type==='update'))cpFail('업데이트 이벤트 원본이 없습니다.');}if(type==='timer'){const source=originalForOwner(saved.context);if(!source.rules.some(r=>r.id===saved.rule&&r.event.type==='timer'))cpFail('타이머 이벤트 원본이 없습니다.');event.rule=saved.rule;}}
          if(own(saved,'source'))event.source=cpID(saved.source);
          for(const key of ['sourceRef','otherRef'])if(own(saved,key))event[key]=remap(saved[key]);
          if(event.sourceRef&&event.source!==undefined&&event.source!==event.sourceRef.actorId)cpFail('이벤트 액터 표기가 다릅니다.');
          if(type==='change'){const at=addressed(saved.address,'variable');event.address=at.next;if(typeof saved.variable!=='string')cpFail('변수 이벤트 이름이 없습니다.');event.variable=saved.variable;event.old=typed(saved.old,at.definition);event.new=typed(saved.new,at.definition);}
          if(type==='signal'){const at=addressed(saved.address,'signal');event.address=at.next;if(typeof saved.name!=='string')cpFail('신호 이벤트 이름이 없습니다.');event.name=saved.name;if(at.definition.type==='none'){if(own(saved,'payload'))cpFail('이 신호에는 payload가 없습니다.');}else {if(!own(saved,'payload'))cpFail('신호 payload가 없습니다.');event.payload=typed(saved.payload,at.definition);}}
        }
        events.set(id,event);
      }
      const eventAt=id=>{if(id===null)return undefined;const event=events.get(cpInt(id,cpLimits.events,1));if(!event)cpFail('event 연결이 없습니다.');return event;};
      const usedOrders=new Set(),frameOwners=new Map();
      for(const saved of data.flows){
        const flow=flowAt(saved.id),cancelled=cpBool(saved.cancelled);cpRoot(saved.root,saved.rule,cancelled);const ctx=context(saved.context,cancelled),order=cpInt(saved.order,sequence,1);if(usedOrders.has(order))cpFail('flow 실행 순서가 중복됩니다.');usedOrders.add(order);
        if(saved.root?.container==='program'){if(saved.context===null||identity.lookupGeneration(data.source.levelId,saved.context.generation)?.programId!==saved.root.containerId)cpFail('루트 프로그램 문맥이 다릅니다.');}else if(ctx!==null)cpFail('기본/UI 흐름은 프로그램 문맥을 가질 수 없습니다.');
        Object.assign(flow,{rule:saved.rule,event:eventAt(saved.event),context:ctx,root:saved.root,current:cpPosition(saved.current,true),forkedFrom:cpPosition(saved.forkedFrom,true),cancelled,order,stack:[],calls:[],suspended:cpBool(saved.suspended)});if(saved.owner!==null)flow.owner=remap(saved.owner);
        if(saved.task!==null){cpList(saved.task,2,2);cpID(saved.task[0]);if(typeof saved.task[1]!=='string'||!/[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/u.test(saved.task[1])||[...saved.task[1]].length>80)cpFail('작업 이름을 확인하세요.');flow.key=taskKey(...saved.task);if(!flow.owner||flow.owner.actorId!==saved.task[0])cpFail('작업 소유자가 다릅니다.');const origin=flow.forkedFrom&&cpActions(flow.forkedFrom.body,flow.forkedFrom.branches)[flow.forkedFrom.actionIndex];if(origin?.type!=='startTask'||origin.name!==saved.task[1])cpFail('작업 이름/생성 원본이 다릅니다.');}
        if(!flow.key){if(flow.root?.container==='ui'){if(flow.event!==undefined||flow.owner)cpFail('UI 흐름에 규칙 이벤트가 있습니다.');}else if(flow.root){const rule=cpBody(flow.root).rule;if(!flow.event||flow.event.type!==rule.event.type||!cancelled&&!matches(rule,flow.event,{context:ctx})||rule.event.type==='change'&&flow.event.variable!==rule.event.variable||rule.event.type==='signal'&&flow.event.name!==rule.event.name||!same(flow.owner??null,flow.event.sourceRef??null))cpFail('규칙 이벤트/이름/소유자가 원본과 다릅니다.');}}else if(flow.event!==undefined)cpFail('작업 흐름에는 원본 이벤트를 보관하지 않습니다.');
        if(saved.wake!==null)flow.wake=cpNumber(saved.wake);if(saved.eligible!==null)flow.eligible=cpInt(saved.eligible);if((saved.wake===null)!==(saved.eligible===null)||flow.suspended&&saved.wake===null)cpFail('대기 상태가 불완전합니다.');
        if(saved.tween!==null){const tween=saved.tween;cpShape(tween,['channel','type','target','start','end','began','duration','easing','path'],['ref']);cpID(tween.target);if(!['move','rotate'].includes(tween.type)||tween.channel!==tween.target+':'+tween.type||!schema.easings.includes(tween.easing)||typeof tween.path!=='string'||!flow.suspended)cpFail('보간 상태를 확인하세요.');cpList(tween.start,3,3);cpList(tween.end,3,3);for(const value of [...tween.start,...tween.end])cpNumber(value,-1000,1000);cpNumber(tween.began,0,clock);cpNumber(tween.duration,Number.MIN_VALUE,600);if(Math.abs(tween.began+tween.duration-flow.wake)>1e-9)cpFail('보간 종료 시간이 다릅니다.');flow.tween={...tween,start:tween.start.slice(),end:tween.end.slice(),...(own(tween,'ref')?{ref:remap(tween.ref)}:{})};if(!flow.tween.ref||flow.tween.ref.actorId!==tween.target)cpFail('보간 액터 참조가 다릅니다.');}
        const rootContext=flow.root?.container==='program'?catalog.get(flow.root.containerId).logic:logic,dialect=flow.root?.container==='ui'?7:rootContext.version;
        const ownFrame=id=>{const frame=frameAt(id);if(!frame)cpFail('stack frame이 없습니다.');if(frameOwners.has(id)&&frameOwners.get(id)!==flow)cpFail('다른 흐름이 frame을 공유할 수 없습니다.');frameOwners.set(id,flow);if(frame.context!==ctx||frame.actionVersion!==dialect)cpFail('frame 문맥/행동 버전이 다릅니다.');return frame;};
        let previousBlock=null;const callFrames=[];
        for(const entry of cpList(saved.stack,cpLimits.stack)){
          if(entry.kind==='block'){
            cpShape(entry,['kind','body','branches','index','event','frame','path']);const actions=cpActions(entry.body,entry.branches),frame=ownFrame(entry.frame),index=cpInt(entry.index,actions.length);if(typeof entry.path!=='string'||entry.path.length>4096)cpFail('행동 경로를 확인하세요.');
            if(frame.fn?!sameBody(entry.body,frame.body):!sameBody(entry.body,flow.root))cpFail('block/frame 원본이 다릅니다.');
            const block={kind:'block',actions,index,event:eventAt(entry.event),frame,path:entry.path,body:entry.body,branches:entry.branches},parent=flow.stack[flow.stack.length-1];
            if(!parent){if(frame.fn||entry.branches.length||block.event!==flow.event||entry.path!==(flow.root.container==='ui'?'UI.actions':'규칙 '+flow.rule+'.actions'))cpFail('루트 block이 다릅니다.');}
            else if(parent.kind==='call'){if(frame!==parent.frame||entry.branches.length||block.event!==undefined||entry.path!=='함수 '+callFrames.map(f=>f.name).join(' → ')+'.actions')cpFail('함수 block이 다릅니다.');}
            else {const branch=entry.branches[entry.branches.length-1];if(frame!==parent.frame||!sameBody(entry.body,parent.body)||entry.branches.length!==parent.branches.length+1||!sameBody(entry.branches.slice(0,-1),parent.branches)||branch.actionIndex!==parent.index-1||block.event!==parent.event||entry.path!==parent.path+'['+branch.actionIndex+'].'+branch.branch)cpFail('중첩 block 연결이 다릅니다.');}
            flow.stack.push(block);previousBlock=block;
          }else if(entry.kind==='call'){
            cpShape(entry,['kind','frame','caller','callsite']);const frame=ownFrame(entry.frame),caller=frameAt(entry.caller),callsite=cpPosition(entry.callsite),action=cpActions(callsite.body,callsite.branches)[callsite.actionIndex];if(!frame.fn||!['call','startTask'].includes(action.type)||action.function!==frame.fn.id||(action.scope==='project')!==frame.project)cpFail('호출 원본과 함수가 다릅니다.');
            if(previousBlock){if(caller!==previousBlock.frame||!sameBody(callsite.body,previousBlock.body)||!sameBody(callsite.branches,previousBlock.branches)||previousBlock.index!==callsite.actionIndex+1||action.type!=='call')cpFail('caller alias/호출 위치가 다릅니다.');}
            else if(caller!==undefined||action.type!=='startTask'||!flow.key||!sameBody(callsite,flow.forkedFrom))cpFail('작업 루트 호출이 다릅니다.');
            if(callFrames.includes(frame))cpFail('서로 다른 호출이 frame을 공유합니다.');flow.stack.push({kind:'call',frame,caller,action,callsite});callFrames.push(frame);previousBlock=null;
          }else cpFail('stack 항목 종류를 확인하세요.');
        }
        flow.calls=cpList(saved.calls,8).map(ownFrame);if(flow.calls.length!==callFrames.length||flow.calls.some((frame,index)=>frame!==callFrames[index]))cpFail('calls/stack frame alias가 다릅니다.');
        if(cancelled&&(flow.stack.length||flow.calls.length||saved.tween!==null))cpFail('취소된 흐름에 실행 상태가 남았습니다.');if(!cancelled&&!flow.stack.length)cpFail('살아 있는 흐름의 stack이 없습니다.');
        if(!cancelled){const top=flow.stack[flow.stack.length-1];if(top.kind!=='block')cpFail('실행 끝 block이 없습니다.');if(flow.suspended){if(!flow.current||top.index<1||!sameBody(flow.current,{body:top.body,branches:top.branches,actionIndex:top.index-1})||flow.eligible<1||flow.eligible>tickID+1||flow.wake<clock-1e-12||flow.wake>clock+600)cpFail('대기 행동 위치/시간이 다릅니다.');const action=top.actions[top.index-1];if(flow.tween){if(!['tweenMove','tweenRotate'].includes(action.type)||flow.tween.type!==(action.type==='tweenMove'?'move':'rotate')||flow.tween.easing!==action.easing||flow.tween.path!==top.path+'['+(top.index-1)+']')cpFail('보간 행동 원본이 다릅니다.');}else if(action.type!=='wait')cpFail('대기 행동 원본이 다릅니다.');}else if(!flow.key||flow.current!==null||flow.stack.length!==2||top.index!==0)cpFail('실행 전 작업 상태가 다릅니다.');}
      }
      records.clear();const retained=new Set();for(const id of cpList(data.retainedFlowIds,128)){if(retained.has(id))cpFail('보관 flow가 중복됩니다.');const flow=flowAt(id);if(flow.cancelled)cpFail('취소된 flow는 보관할 수 없습니다.');retained.add(id);records.add(flow);}
      named.clear();for(const entry of cpList(data.named,128)){cpList(entry,2,2);cpList(entry[0],2,2);const flow=flowAt(entry[1]),key=taskKey(...entry[0]);if(named.has(key)||flow.key!==key||!records.has(flow))cpFail('named 작업 연결이 다릅니다.');named.set(key,flow);}
      channels.clear();for(const entry of cpList(data.channels,128)){cpList(entry,2,2);const flow=flowAt(entry[1]);if(channels.has(entry[0])||flow.tween?.channel!==entry[0]||!records.has(flow))cpFail('보간 channel 연결이 다릅니다.');channels.set(entry[0],flow);}
      queue=cpList(data.queue,cpLimits.queue).map(eventAt);let previousSerial=0;for(const event of queue){if(!event||event.serial<=previousSerial)cpFail('queue FIFO/serial이 다릅니다.');previousSerial=event.serial;if(event.type==='change'&&event.variable!==event.address.key||event.type==='signal'&&event.name!==event.address.name)cpFail('queue 이벤트 이름은 지속 주소와 같아야 합니다.');}
      const reachableEvents=new Set(queue);for(const flow of flows.values()){if(flow.event)reachableEvents.add(flow.event);for(const entry of flow.stack)if(entry.kind==='block'&&entry.event)reachableEvents.add(entry.event);}if(reachableEvents.size!==events.size)cpFail('도달할 수 없는 event가 있습니다.');
      const reachable=new Set(records);for(const event of queue)if(event.resume)reachable.add(event.resume);if(reachable.size!==flows.size)cpFail('도달할 수 없는 flow가 있습니다.');for(const flow of flows.values()){if(!flow.cancelled&&(!records.has(flow)||!flowAlive(flow)))cpFail('살아 있는 flow 보관/액터 연결이 없습니다.');if(!flow.cancelled&&flow.key&&named.get(flow.key)!==flow||flow.tween&&channels.get(flow.tween.channel)!==flow)cpFail('흐름 index가 누락되었습니다.');}
      if(frameOwners.size!==frames.size)cpFail('도달할 수 없는 frame이 있습니다.');
      timerTimes.clear();for(const [id,value]of times(data.timerTimes,logic))timerTimes.set(id,value);
      cpShape(data.previous,['triggers','contacts','triggerPairs','contactPairs']);const ids=input=>{const result=new Set();for(const id of cpList(input,256)){cpID(id);if(result.has(id))cpFail('중복 sensor ID입니다.');result.add(id);}return result;};previousTriggers=ids(data.previous.triggers);previousContacts=ids(data.previous.contacts);
      const pairs=input=>{const result=new Map();for(const pair of cpList(input,cpLimits.pairs)){cpShape(pair,['source','other']);const value={source:remap(pair.source),other:remap(pair.other)};if(!value.source||!value.other)cpFail('접촉 쌍 액터가 없습니다.');const key=pairKey(value);if(result.has(key))cpFail('중복 sensor pair입니다.');result.set(key,value);}return result;};previousTriggerPairs=pairs(data.previous.triggerPairs);previousContactPairs=pairs(data.previous.contactPairs);
      // Diagnostics are not checkpoint data. Rebuild only fresh, plain snapshots
      // for calls that remain live in the restored continuation.
      for(const flow of records)for(const frame of flow.calls)recordFunctionCall(flow,frame);
      behaviorRevision=0;
    }
    function restore(){for(const type of ['visible','collision'])for(const [target,enabled] of Object.entries(state[type]))perform({type,target,enabled});for(const [target,fields] of Object.entries(state.transforms))for(const [key,value] of Object.entries(fields))perform({type:key==='position'?'move':'rotate',target,value});}
    function gameState(){return Object.fromEntries(Object.entries(state.variables).filter(([key])=>key.startsWith('game:')));}
    initializePrograms();
    if(checkpointToken!==undefined){const input=checkpointInputs.get(checkpointToken);if(!input)cpFail('내부 후보 준비 token이 필요합니다.');if(input.options.uiActions)bindUIActions(input.options.uiActions.levelId,input.options.uiActions.entries);hydrateCheckpoint(input.data,input.options);}
    function configureDebugger(config){
      if(!config)return;
      if(typeof config.paused!=='boolean'||!Array.isArray(config.breakpoints)||config.breakpoints.length>16||config.breakpoints.some(path=>typeof path!=='string'||path.length>256||!/^[A-Za-z0-9_:/#\.\[\]-]+$/.test(path))||new Set(config.breakpoints).size!==config.breakpoints.length)throw new Error('실행 디버거 시작 설정을 확인하세요.');
      debugBreakpoints.clear();for(const path of config.breakpoints)debugBreakpoints.add(path);
      debuggerPaused=config.paused;debuggerReason=debuggerPaused?'manual':'running';debuggerLocation=null;
    }
    return {captureCheckpoint,tick,prePhysicsTick,dispatch,emitSignal,bindUIActions,executionOrigins,ruleTrace,functionTrace,debuggerTrace,debuggerPaused:()=>debuggerPaused,debugCommand,configureDebugger,snapshot,restore,gameState,state,cancelAll,reconcileActors,prepareChange,commitChange,rollbackChange,finalizeChange,planSnapshot,planSpawnOrigin,seedTriggers:ids=>{previousTriggers=new Set(ids);}};
  }
  function prepareCheckpoint(options){
    if(!options||typeof options!=='object'||!globalThis.VibeCheckpointCodec||!options.lifecycle)throw new Error('행동 체크포인트: 후보 준비 입력이 필요합니다.');
    return globalThis.VibeCheckpointCodec.transaction(options.budget,()=>{
      const data=globalThis.VibeCheckpointCodec.decode(options.checkpoint,{budget:options.budget}),token=Object.freeze(Object.create(null));
      checkpointInputs.set(token,{data,options});
      try {const scene={...options.scene};delete scene.visit;delete scene.gameState;return create(scene,options.perform,options.projectFunctions||[],options.readProperty,options.transforms||{},options.lifecycle,options.programs,token,options.queryPhysics,options.queryShapeOverlap);}
      finally {checkpointInputs.delete(token);}
    });
  }
  globalThis.VibeBehavior={create,prepareCheckpoint};
})();
