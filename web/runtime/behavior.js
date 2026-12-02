/* Bounded FIFO interpreter for validated data. Deliberately has no code or I/O API. */
(() => {
  'use strict';
  function create(scene,perform,projectFunctions=[],readProperty,transforms={}) {
    const schema=globalThis.VibeComponents, logic=scene.logic || {version:1,variables:[],rules:[]};
    const definitions=new Map(logic.variables.map(v=>[schema.ref(v),v]));
    const advanced=logic.version>=3,functions=new Map((logic.functions||[]).map(f=>[f.id,f])),shared=new Map(projectFunctions.map(f=>[f.id,f]));
    const saved=scene.visit?.logic;
    const state={variables:Object.create(null),once:[],visible:Object.create(null),collision:Object.create(null),transforms:Object.create(null)};
    for(const [key,v] of definitions){let initial=v.initial;if(saved?.variables&&Object.hasOwn(saved.variables,key))initial=schema.value(saved.variables[key],v);if(v.scope==='game'&&scene.gameState&&Object.hasOwn(scene.gameState,key))initial=schema.value(scene.gameState[key],v);state.variables[key]=initial;}
    const ruleIDs=new Set(logic.rules.map(r=>r.id)),actors=new Map(scene.objects.map(o=>[o.id,o]));
    const once=new Set((saved?.once||[]).filter(id=>ruleIDs.has(id)));
    for(const name of ['visible','collision'])for(const [id,value] of Object.entries(saved?.[name]||{})){if(!actors.has(id)||typeof value!=='boolean')throw new Error('잘못된 방문 행동 상태입니다.');state[name][id]=value;}
    for(const [id,value] of Object.entries(saved?.transforms||{})) {
      const o=actors.get(id);if(!o||!value||typeof value!=='object')throw new Error('잘못된 방문 변환 상태입니다.');
      const copy={};for(const key of Object.keys(value)){const v=value[key],min=key==='rotation'?-360:-64,max=key==='rotation'?360:64;if(!['position','rotation'].includes(key)||!Array.isArray(v)||v.length!==3||v.some(n=>!Number.isFinite(n)||n<min||n>max)||(key==='position'&&!o.parentId&&(v[1]<0||v[1]>12)))throw new Error('방문 변환 범위를 확인하세요.');copy[key]=v.slice();}state.transforms[id]=copy;
    }
    let queue=[{type:'start'}], spent=0, activeRule='', previousTriggers=new Set(),previousContacts=new Set();
    const timerTimes=new Map(logic.rules.filter(r=>r.event.type==='timer').map(r=>[r.id,0]));
    function use(){if(++spent>2048)throw new Error('행동 처리 예산 2,048을 초과했습니다 (규칙 '+(activeRule||'이벤트')+'). 신호·변수 변경의 순환을 확인하세요.');}
    function enqueue(event){use();queue.push(event);}
    function storage(key,frame){
      if(key.startsWith('local:')){if(!frame||!frame.definitions.has(key))throw new Error('지역 변수를 찾을 수 없습니다: '+key);return {values:frame.values,definition:frame.definitions.get(key),local:true};}
      if(frame?.project)throw new Error('프로젝트 공용 함수에서는 지역 변수만 접근할 수 있습니다: '+key);
      const definition=definitions.get(key);if(!definition)throw new Error('변수를 찾을 수 없습니다: '+key);return {values:state.variables,definition,local:false};
    }
    function read(key,frame){return storage(key,frame).values[key];}
    function set(key,next,frame){const slot=storage(key,frame);schema.value(next,slot.definition);const old=slot.values[key];if(old!==next){slot.values[key]=next;if(!slot.local)enqueue({type:'change',variable:key,old,new:next});}}
    const compare={eq:(a,b)=>a===b,ne:(a,b)=>a!==b,lt:(a,b)=>a<b,lte:(a,b)=>a<=b,gt:(a,b)=>a>b,gte:(a,b)=>a>=b};
    function matches(r,e){const own=r.event;return own.type===e.type&&(!own.source||own.source===e.source)&&(!own.variable||own.variable===e.variable)&&(!own.name||own.name===e.name)&&(e.rule===undefined||e.rule===r.id);}
    function evaluate(node,event,frame) {
      if(logic.version===1)return node;
      use();let result;
      if(frame?.project&&['actor','event'].includes(node?.kind))throw new Error('프로젝트 공용 함수에는 액터·이벤트 값을 인자로 전달하세요.');
      if(node===null||typeof node!=='object')result=node;
      else if(node.kind==='literal')result=node.value;
      else if(node.kind==='variable')result=read(node.variable,frame);
      else if(node.kind==='parameter')result=frame?.parameters[node.parameter];
      else if(node.kind==='actor')result=node.actor;
      else if(node.kind==='event')result=node.field==='actor'?event?.source:event?.[node.field];
      else if(node.kind==='property'){
        let id;
        try {
          const info=schema.propertyByID.get(node.property);
          if((frame?.project?5:logic.version)<5||!info)throw new Error('지원하지 않는 액터 속성입니다.');
          if(typeof readProperty!=='function')throw new Error('속성 조회 실행기가 없습니다.');
          if(!['actor','parameter','event'].includes(node.target?.kind)||(node.target.kind==='event'&&node.target.field!=='actor'))throw new Error('속성 대상에는 actor 참조가 필요합니다.');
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
      schema.scalar(result);return result;
    }
    function actorValue(node,event,frame,raw=false,collision=false,requires=[]){
      if(frame?.project&&node?.kind!=='parameter')throw new Error('프로젝트 공용 함수의 대상에는 actor 인자를 사용하세요.');
      const id=raw&&typeof node==='string'?node:evaluate(node,event,frame),actor=actors.get(id);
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
      if(!advanced)return a;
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
      return a;
    }
    // Explicit continuations keep private call frames alive across simulation ticks.
    const records=new Set(),named=new Map(),channels=new Map();
    let clock=0,tickID=0,sequence=0;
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
    function fresh(rule,event){return {rule,event,stack:[],calls:[],cancelled:false,order:++sequence};}
    function pushBlock(flow,actions,event,frame,path){flow.stack.push({kind:'block',actions,index:0,event,frame,path});}
    function prepareCall(a,event,caller,flow){
      if(caller?.project&&a.scope!=='project')throw new Error('프로젝트 공용 함수에서는 공용 함수만 호출할 수 있습니다.');
      const project=a.scope==='project',fn=(project?shared:functions).get(a.function);
      const name=(logic.version>=4?(project?'project:':'level:'):'')+a.function;
      if(!fn)throw new Error('함수를 찾을 수 없습니다: '+name);
      if(flow.calls.length>=8)throw new Error('함수 호출 깊이 8을 초과했습니다: '+[...names(flow),name].join(' → '));
      const supplied=new Map(a.arguments.map(arg=>[arg.parameter,arg.value]));
      const frame={project,name,fn,parameters:Object.create(null),values:Object.create(null),definitions:new Map()};
      for(const p of fn.parameters){
        try {
          const node=supplied.get(p.id);
          const next=p.type==='actor'?actorValue(node,event,caller,false,p.requiresCollision,[...schema.parameterCapabilities(p)]).id:evaluate(node,event,caller);
          if(p.type!=='actor')schema.value(next,p);frame.parameters[p.id]=next;
        }catch(error){throw new Error('함수 '+[...names(flow),name].join(' → ')+'.arguments.'+p.id+': '+error.message);}
      }
      for(const [index,v] of fn.locals.entries()){
        try {use();const key='local:'+v.id;frame.definitions.set(key,v);frame.values[key]=v.initial;}
        catch(error){throw new Error('함수 '+[...names(flow),name].join(' → ')+'.locals['+index+']: '+error.message);}
      }
      return frame;
    }
    function pushCall(flow,a,caller,frame){
      flow.calls.push(frame);flow.stack.push({kind:'call',frame,caller,action:a});
      pushBlock(flow,frame.fn.actions,undefined,frame,'함수 '+names(flow).join(' → ')+'.actions');
    }
    function finishCall(flow,outcome){
      let index=flow.stack.length-1;while(index>=0&&flow.stack[index].kind!=='call')index--;
      if(index<0)throw new Error('함수 밖에서 반환할 수 없습니다.');
      const {frame,caller,action:a}=flow.stack[index];
      try {
        if(frame.fn.returnType!=='void'){
          if(!outcome)throw new Error('함수 반환값이 없습니다: '+frame.fn.id);
          schema.value(outcome.value,{name:frame.fn.name,type:frame.fn.returnType});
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
      flow.tween={channel,type,target:actor.id,start,end:concreteAction.value.slice(),began:clock,duration,easing:a.easing,path};
      channels.set(channel,flow);
    }
    function action(a,event,frame,path,flow){
      use();if(frame?.project&&['emit','portal'].includes(a.type))throw new Error('프로젝트 공용 함수의 '+a.type+'은 호출하는 레벨에서 처리하세요.');
      switch(a.type){
        case 'set':set(a.variable,evaluate(a.value,event,frame),frame);break;
        case 'add':set(a.variable,read(a.variable,frame)+evaluate(a.value,event,frame),frame);break;
        case 'toggle':set(a.variable,!read(a.variable,frame),frame);break;
        case 'emit':enqueue({type:'signal',name:a.name,...(Object.hasOwn(a,'payload')?{payload:evaluate(a.payload,event,frame)}:{})});break;
        case 'call':pushCall(flow,a,frame,prepareCall(a,event,frame,flow));break;
        case 'if':{const yes=evaluate(a.condition,event,frame);pushBlock(flow,yes?a.then:a.else,event,frame,path+(yes?'.then':'.else'));break;}
        case 'return':finishCall(flow,{...(Object.hasOwn(a,'value')?{value:evaluate(a.value,event,frame)}:{})});break;
        case 'wait':suspend(flow,seconds(a.seconds,event,frame));break;
        case 'startTask':{
          const owner=actorValue(a.target,event,frame,true),key=taskKey(owner.id,a.name),previous=named.get(key);
          const next=fresh(flow.rule,undefined),prepared=prepareCall(a,event,frame,next);
          if(prepared.fn.returnType!=='void')throw new Error('작업 시작에는 void 함수가 필요합니다.');
          retain(next,previous); // Reject capacity before replacing a live task.
          if(previous)cancel(previous);
          next.key=key;named.set(key,next);pushCall(next,a,undefined,prepared);enqueue({resume:next});break;
        }
        case 'cancelTask':{const owner=actorValue(a.target,event,frame,true);cancel(named.get(taskKey(owner.id,a.name)));break;}
        case 'tweenMove':case 'tweenRotate':startTween(a,event,frame,flow,path);break;
        case 'visible':case 'collision':{const result=concrete(a,event,frame);perform(result);state[result.type][result.target]=result.enabled;break;}
        case 'move':case 'rotate':applyTransform(concrete(a,event,frame),flow);break;
        default:perform(concrete(a,event,frame));if(advanced&&['portal','win','lose'].includes(a.type)){cancelAll();cancel(flow);return 'halt';}
      }
    }
    function run(flow){
      activeRule=flow.rule;
      while(!flow.cancelled&&!flow.suspended&&flow.stack.length){
        const top=flow.stack[flow.stack.length-1];
        if(top.kind==='call'){finishCall(flow);continue;}
        if(top.index===top.actions.length){flow.stack.pop();continue;}
        const index=top.index++,path=top.path+'['+index+']';
        try {if(action(top.actions[index],top.event,top.frame,path,flow)==='halt')return 'halt';}
        catch(error){throw new Error(path+': '+error.message);}
      }
      if(!flow.stack.length)cancel(flow);
    }
    function easing(name,t){
      if(name==='easeIn')return t*t;
      if(name==='easeOut')return 1-(1-t)*(1-t);
      if(name==='easeInOut')return t<.5?2*t*t:1-(-2*t+2)**2/2;
      return t;
    }
    function processTick(dt,sensors={}) {
      spent=0;activeRule='';clock+=dt;tickID++;
      const ready=[];
      for(const flow of records){
        activeRule=flow.rule;use();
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
      const {triggers=new Set(),contacts=new Set(),interactions=0}=typeof sensors==='function'?sensors():sensors;
      for(const id of triggers)if(!previousTriggers.has(id))enqueue({type:'enter',source:id});
      for(const id of previousTriggers)if(!triggers.has(id))enqueue({type:'exit',source:id});
      for(const id of contacts)if(!previousContacts.has(id))enqueue({type:'contactBegin',source:id});
      for(const id of previousContacts)if(!contacts.has(id))enqueue({type:'contactEnd',source:id});
      for(let n=0;n<interactions;n++){use();for(const id of triggers)enqueue({type:'interact',source:id});}
      previousTriggers=new Set(triggers);previousContacts=new Set(contacts);
      for(const r of logic.rules)if(r.event.type==='timer'&&!once.has(r.id)){
        let time=timerTimes.get(r.id)+dt;while(time+1e-12>=r.event.seconds){time-=r.event.seconds;enqueue({type:'timer',rule:r.id});}timerTimes.set(r.id,time);
      }
      ready.sort((a,b)=>a.wake-b.wake||a.order-b.order);
      for(const flow of ready)enqueue({resume:flow});
      for(let cursor=0;cursor<queue.length;cursor++){
        use();const event=queue[cursor];
        if(event.resume){
          const flow=event.resume;if(flow.cancelled)continue;
          use();flow.suspended=false;
          if(run(flow)==='halt')return;
          continue;
        }
        for(const r of logic.rules){
          use();if(once.has(r.id)||!matches(r,event))continue;activeRule=r.id;
          let passes=true;for(const c of r.conditions){use();if(!compare[c.op](state.variables[c.variable],evaluate(c.value,event))){passes=false;break;}}
          if(!passes)continue;if(r.once)once.add(r.id);
          const flow=fresh(r.id,event);pushBlock(flow,r.actions,event,undefined,'규칙 '+r.id+'.actions');
          if(run(flow)==='halt')return;
        }
      }
      queue=[];
    }
    function tick(...args){try{return processTick(...args);}catch(error){cancelAll();throw new Error('규칙 '+(activeRule||'이벤트')+': '+error.message);}}
    function snapshot(){return JSON.parse(JSON.stringify({...state,once:Array.from(once)}));}
    function restore(){for(const type of ['visible','collision'])for(const [target,enabled] of Object.entries(state[type]))perform({type,target,enabled});for(const [target,fields] of Object.entries(state.transforms))for(const [key,value] of Object.entries(fields))perform({type:key==='position'?'move':'rotate',target,value});}
    function gameState(){return Object.fromEntries(Object.entries(state.variables).filter(([key])=>key.startsWith('game:')));}
    return {tick,snapshot,restore,gameState,state,cancelAll,seedTriggers:ids=>{previousTriggers=new Set(ids);}};
  }
  globalThis.VibeBehavior={create};
})();
