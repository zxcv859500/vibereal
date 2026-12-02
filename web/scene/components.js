/* Authored component and behavior schema. No executable user code is accepted. */
(() => {
  'use strict';
  const id=v=>typeof v==='string' && /^[A-Za-z0-9_-]{1,64}$/.test(v);
  const text=(v,max,label)=>{if(typeof v!=='string' || !v.trim() || [...v].length>max) throw new Error(label+'을 확인하세요.');return v;};
  // Task keys follow Go validName / Unicode White_Space exactly; JS trim also
  // removes FEFF and omits 0085, so it would change the accepted wire grammar.
  const taskName=v=>{if(typeof v!=='string'||!/[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/u.test(v)||[...v].length>80)throw new Error('작업 이름을 확인하세요.');return v;};
  const number=(v,min,max,label)=>{if(!Number.isFinite(v)||v<min||v>max)throw new Error(label+' 범위를 확인하세요.');return v;};
  function keys(value,allowed,required=allowed,label='속성') {
    if(!value || typeof value!=='object' || Array.isArray(value))throw new Error(label+'은 객체여야 합니다.');
    for(const key of Object.keys(value))if(!allowed.split(' ').includes(key))throw new Error(label+'의 알 수 없는 속성: '+key);
    for(const key of required.split(' ').filter(Boolean))if(!Object.hasOwn(value,key)||value[key]===null)throw new Error(label+'의 필수 속성: '+key);
  }
  function vector(v,min,max,label){if(!Array.isArray(v)||v.length!==3)throw new Error(label+'에는 숫자 세 개가 필요합니다.');return v.map(n=>number(n,min,max,label));}
  function components(value,o) {
    keys(value,'render collider trigger controller','','컴포넌트');
    if(o.type!=='entity')throw new Error('컴포넌트는 일반 엔티티에 추가하세요.');
    if(o.body!==undefined||o.portal!==undefined)throw new Error('일반 엔티티에는 기존 body·portal을 혼용할 수 없습니다.');
    const out={};
    for(const [kind,c] of Object.entries(value)) {
      if(kind==='render') {
        keys(c,'shape');if(!['box','sphere','model','player','crystal','tree','rock','gate','platform','hazard','lamp'].includes(c.shape))throw new Error('표시 모양을 확인하세요.');
        if(c.shape==='model'&&!o.model&&!o.assetId)throw new Error('모델 표시에는 모델 또는 에셋이 필요합니다.');out.render={shape:c.shape};
      } else if(kind==='controller') {
        keys(c,'speed jump');out.controller={speed:number(c.speed,1,15,'이동 속도'),jump:number(c.jump,0,20,'점프')};
      } else {
        keys(c,kind==='collider'?'kind shape mass friction bounce size offset':'shape size offset');
        if(!['box','sphere'].includes(c.shape))throw new Error('충돌·감지 모양은 box 또는 sphere입니다.');
        out[kind]={shape:c.shape,size:vector(c.size,.05,20,'크기'),offset:vector(c.offset,-20,20,'중심')};
        if(kind==='collider') {
          if(!['static','dynamic'].includes(c.kind))throw new Error('강체 종류를 확인하세요.');
          Object.assign(out[kind],{kind:c.kind,mass:number(c.mass,.1,100,'질량'),friction:number(c.friction,0,1,'마찰'),bounce:number(c.bounce,0,1,'반발')});
        }
      }
    }
    if(out.controller&&out.collider&&out.collider.kind!=='dynamic')throw new Error('컨트롤러의 충돌체는 dynamic이어야 합니다.');
    return out;
  }
  function ref(v){return v.scope==='entity'?'entity:'+v.owner+':'+v.id:v.scope+':'+v.id;}
  function value(v,definition) {
    if(typeof v!==definition.type)throw new Error('변수 '+definition.name+'의 타입이 다릅니다.');
    if(definition.type==='number')number(v,-1e6,1e6,'변수 '+definition.name);
    if(definition.type==='string'&&[...v].length>160)throw new Error('문자열 변수는 160자까지입니다.');
    if(definition.options&&!definition.options.includes(v))throw new Error('허용되지 않은 상태: '+v);
    return v;
  }
  const operators={
    add:['number','number'],subtract:['number','number'],multiply:['number','number'],divide:['number','number'],modulo:['number','number'],min:['number','number'],max:['number','number'],
    negate:['number'],abs:['number'],clamp:['number','number','number'],not:['boolean'],and:['boolean','boolean'],or:['boolean','boolean'],
    eq:['scalar','same'],ne:['scalar','same'],lt:['number','number'],lte:['number','number'],gt:['number','number'],gte:['number','number'],concat:['string','string']
  };
  function scalar(v) {
    const type=typeof v;
    if(!['boolean','number','string'].includes(type))throw new Error('수식 값은 불리언·숫자·문자열이어야 합니다.');
    if(type==='number')number(v,-1e6,1e6,'수식 숫자');
    if(type==='string'&&[...v].length>160)throw new Error('수식 문자열은 160자까지입니다.');
    return type;
  }
  const primitive=type=>['boolean','number','string'].includes(type);
  const hasCollision=o=>!!(o&&(o.body||o.components?.collider||o.components?.controller||o.type==='player'));
  const actorRequirements=['body','render','collider','trigger','controller','tween'];
  const timelineActions=['wait','startTask','cancelTask','tweenMove','tweenRotate'];
  const easings=['linear','easeIn','easeOut','easeInOut'];
  const canTween=o=>!!(o&&['tree','rock','lamp','platform','gate','entity'].includes(o.type)&&!o.components?.controller&&(!o.body||o.body.kind==='static')&&(!o.components?.collider||o.components.collider.kind==='static'));
  const properties=[];
  function property(id,type='number',requires=''){properties.push(Object.freeze({id,type,requires}));}
  for(const space of ['local','world'])for(const field of ['position','rotation','scale'])for(const axis of ['x','y','z'])property('transform.'+space+'.'+field+'.'+axis);
  for(const field of ['name','type'])property('actor.'+field,'string');
  property('visible','boolean');
  for(const name of actorRequirements.filter(name=>name!=='tween'))property('has.'+name,'boolean');
  for(const field of ['velocity','angularVelocity'])for(const axis of ['x','y','z'])property('physics.'+field+'.'+axis,'number','body');
  for(const field of ['speed','mass','friction','bounce'])property('physics.'+field,'number','body');
  property('collision.enabled','boolean','body');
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
    const result=new Set();
    if(!actor)return result;
    for(const name of ['render','collider','trigger','controller'])if(actor.components?.[name])result.add(name);
    if(canTween(actor))result.add('tween');
    if(actor.type==='player'||['tree','rock','lamp','platform'].includes(actor.type)||result.has('controller')||result.has('collider'))result.add('body');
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
  function expression(input,{definitions,signals,event,version=2,parameters=new Map(),actors=new Map(),project=false}) {
    let count=0;
    function visit(node,depth) {
      if(depth>8)throw new Error('수식 깊이는 8까지입니다.');
      if(++count>64)throw new Error('수식 노드는 64개까지입니다.');
      if(node===null||typeof node!=='object')return scalar(node);
      if(project&&['actor','event'].includes(node.kind))throw new Error('프로젝트 공용 함수에는 액터·이벤트 값을 인자로 전달하세요.');
      if(node.kind==='literal'){keys(node,'kind value');return scalar(node.value);}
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
        keys(node,'kind property target');const info=propertyByID.get(node.property);
        if(!info)throw new Error('지원하지 않는 액터 속성입니다: '+node.property);
        if(visit(node.target,depth+1)!=='actor')throw new Error('속성 대상에는 actor 참조가 필요합니다.');
        const available=targetCapabilities(node.target,{actors,parameters,event});
        if(info.requires&&!available.has(info.requires))throw new Error('속성 '+node.property+'의 대상에는 '+info.requires+' 기능이 필요합니다.');
        return info.type;
      }
      if(node.kind==='operation'){
        keys(node,'kind op args');const inputs=typeof node.op==='string'&&Object.hasOwn(operators,node.op)?operators[node.op]:null;
        if(!inputs||!Array.isArray(node.args)||node.args.length!==inputs.length)throw new Error('수식 연산과 인수 개수를 확인하세요.');
        const types=node.args.map(arg=>visit(arg,depth+1));
        for(let i=0;i<types.length;i++)if(!primitive(types[i])||(inputs[i]!=='scalar'&&types[i]!== (inputs[i]==='same'?types[0]:inputs[i])))throw new Error('수식 '+node.op+'의 인수 타입이 다릅니다.');
        return ['not','and','or','eq','ne','lt','lte','gt','gte'].includes(node.op)?'boolean':node.op==='concat'?'string':'number';
      }
      throw new Error('지원하지 않는 수식 노드입니다.');
    }
    return visit(input,1);
  }
  function logic(input,objects,projectFunctions=[]) {
    if(!Array.isArray(projectFunctions)||projectFunctions.length>32)throw new Error('프로젝트 공용 함수는 32개까지입니다.');
    if(jsonBytes(projectFunctions)>512*1024)throw new Error('프로젝트 공용 함수는 JSON UTF-8 512 KiB까지입니다.');
    if(!input||![1,2,3,4,5,6].includes(input.version))throw new Error('행동 형식 버전을 확인하세요.');
    keys(input,input.version>=3?'version variables signals functions rules':input.version===2?'version variables signals rules':'version variables rules');
    if(!Array.isArray(input.variables)||input.variables.length>128||!Array.isArray(input.rules)||input.rules.length>128)throw new Error('변수·규칙은 각각 128개까지입니다.');
    const actors=new Map(objects.map(o=>[o.id,o])), definitions=new Map(),ruleIDs=new Set(),signals=new Map(),functions=new Map(),shared=new Map();
    if(input.version>=2){
      if(!Array.isArray(input.signals)||input.signals.length>32)throw new Error('신호 선언은 32개까지입니다.');
      for(const s of input.signals){keys(s,'name type');text(s.name,80,'신호');if(signals.has(s.name)||!['boolean','number','string'].includes(s.type))throw new Error('신호 이름 중복·타입을 확인하세요.');signals.set(s.name,s.type);}
    }
    const variables=input.variables.map(v=>{
      keys(v,'id name scope type initial owner options','id name scope type initial','변수');
      if(!id(v.id)||!['game','level','entity'].includes(v.scope)||!['boolean','number','string'].includes(v.type))throw new Error('변수 ID·범위·타입을 확인하세요.');
      text(v.name,80,'변수 이름');
      if(v.scope==='entity' ? !id(v.owner)||!actors.has(v.owner) : Object.hasOwn(v,'owner'))throw new Error('엔티티 변수의 소유자를 확인하세요.');
      if(Object.hasOwn(v,'options')&&(v.type!=='string'||!Array.isArray(v.options)||v.options.length<1||v.options.length>32||new Set(v.options).size!==v.options.length||v.options.some(x=>typeof x!=='string'||!x.trim()||[...x].length>160)))throw new Error('상태 목록을 확인하세요.');
      value(v.initial,v);const name=ref(v);if(definitions.has(name))throw new Error('중복된 변수 참조: '+name);definitions.set(name,v);return JSON.parse(JSON.stringify(v));
    });
    function target(name){const o=actors.get(name);if(!o)throw new Error('대상 액터를 찾을 수 없습니다: '+name);return o;}
    function definition(name,context){const v=context.definitions.get(name);if(!v)throw new Error('변수를 찾을 수 없습니다: '+name);return v;}
    function context(event,fn,project=false){
      const all=new Map(project?[]:definitions),parameters=new Map();
      if(fn){for(const p of fn.parameters)parameters.set(p.id,p);for(const v of fn.locals)all.set('local:'+v.id,v);}
      return {definitions:all,signals:project?new Map():signals,event,version:project?6:input.version,parameters,actors:project?new Map():actors,fn,project};
    }
    function operand(node,v,ctx){
      if(ctx.version===1){value(node,v);return;}
      if(expression(node,ctx)!==v.type)throw new Error('변수 '+v.name+'와 수식의 타입이 다릅니다.');
      if(node===null||typeof node!=='object')value(node,v);
      else if(node.kind==='literal')value(node.value,v);
    }
    function constant(node){return node&&typeof node==='object'?(node.kind==='literal'?{value:node.value}:null):{value:node};}
    function actorValue(node,ctx,collision=false,raw=false,requires=[]){
      let actor;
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
          keys(f,'id name parameters locals returnType actions');
          if(!id(f.id)||registry.has(f.id))throw new Error('함수 ID를 확인하세요.');text(f.name,80,'함수 이름');
          if(!Array.isArray(f.parameters)||f.parameters.length>8||!Array.isArray(f.locals)||f.locals.length>8)throw new Error('함수 인자·지역 변수는 각각 8개까지입니다.');
          if(f.returnType!=='void'&&!primitive(f.returnType))throw new Error('함수 반환 타입을 확인하세요.');
          const parameterIDs=new Set(),localIDs=new Set();
          for(const p of f.parameters){
            keys(p,'id name type requiresCollision requires','id name type');
            if(!id(p.id)||parameterIDs.has(p.id)||(!primitive(p.type)&&p.type!=='actor'))throw new Error('함수 인자 ID·타입을 확인하세요.');
            text(p.name,80,'인자 이름');parameterIDs.add(p.id);
            if(Object.hasOwn(p,'requiresCollision')&&(p.type!=='actor'||typeof p.requiresCollision!=='boolean'))throw new Error('requiresCollision은 actor 인자의 불리언이어야 합니다.');
            if(Object.hasOwn(p,'requires')&&((scope!=='project:'&&input.version<5)||p.type!=='actor'||!Array.isArray(p.requires)||p.requires.length<1||p.requires.length>6||new Set(p.requires).size!==p.requires.length||p.requires.some(name=>!actorRequirements.includes(name)||(name==='tween'&&scope!=='project:'&&input.version<6))))throw new Error('requires는 actor 인자의 중복 없는 기능 목록(1~6개)이며 tween은 행동 6이 필요합니다.');
          }
          for(const v of f.locals){
            keys(v,'id name type initial');if(!id(v.id)||localIDs.has(v.id)||!primitive(v.type))throw new Error('지역 변수 ID·타입을 확인하세요.');
            text(v.name,80,'지역 변수 이름');localIDs.add(v.id);value(v.initial,v);
          }
          registry.set(f.id,f);
        }catch(error){throw new Error('함수 '+scope+(f?.id||'['+index+']')+': '+error.message);}
      }
    }
    if(input.version>=3)register(input.functions,functions,input.version>=4?'level:':'');
    register(projectFunctions,shared,'project:');
    function actions(list,ctx,label){
      let count=0;
      function block(items,depth,path){
        if(depth>8)throw new Error('행동 블록 깊이는 8까지입니다.');
        if(!Array.isArray(items)||items.length>(32)||(!items.length&&depth===1))throw new Error('행동은 최상위 1~32개, 갈래 0~32개입니다.');
        let exits=false;
        for(const [index,a] of items.entries()){
          if(++count>128)throw new Error('갈래를 포함한 행동은 128개까지입니다.');
          try {
            const fields={set:'type variable value',add:'type variable value',toggle:'type variable',visible:'type target enabled',collision:'type target enabled',move:'type target value',rotate:'type target value',emit:'type name',message:'type text',win:'type text',lose:'type text',portal:'type levelId actorId',
              ...(ctx.version>=6?{wait:'type seconds',startTask:'type name target function arguments scope',cancelTask:'type name target',tweenMove:'type target value seconds easing',tweenRotate:'type target value seconds easing'}:{}),
              ...(ctx.version>=3?{call:'type function arguments result'+(ctx.version>=4?' scope':''),if:'type condition then else',return:'type value'}:{})};
            if(typeof a?.type!=='string'||!Object.hasOwn(fields,a.type))throw new Error('지원하지 않는 행동입니다.');
            if(ctx.project&&['emit','portal'].includes(a.type))throw new Error('프로젝트 공용 함수의 '+a.type+'은 호출하는 레벨에서 처리하세요.');
            const required={portal:'type levelId',call:'type function arguments',startTask:'type name target function arguments',return:'type'}[a.type]||fields[a.type];
            keys(a,a.type==='emit'&&ctx.version>=2?'type name payload':fields[a.type],required);
            if(['set','add','toggle'].includes(a.type)){
              const v=definition(a.variable,ctx);
              if(a.type==='set')operand(a.value,v,ctx);
              else if(a.type==='add'){if(v.type!=='number')throw new Error('더하기에는 숫자 변수가 필요합니다.');operand(a.value,v,ctx);}
              else if(v.type!=='boolean')throw new Error('반전에는 불리언 변수가 필요합니다.');
            }
            if(['visible','collision','move','rotate','tweenMove','tweenRotate'].includes(a.type)){
              const tween=a.type==='tweenMove'||a.type==='tweenRotate',rotating=a.type==='rotate'||a.type==='tweenRotate';
              const collision=a.type==='collision';
              const o=ctx.version>=3?actorValue(a.target,ctx,collision,true,tween?['tween']:[]):target(a.target);
              if(['visible','collision'].includes(a.type)){
                if(ctx.version>=3)operand(a.enabled,{name:'켜기',type:'boolean'},ctx);
                else if(typeof a.enabled!=='boolean')throw new Error('켜기는 불리언이어야 합니다.');
                if(collision&&o&&!hasCollision(o))throw new Error('충돌 행동에는 충돌체가 필요합니다.');
              }else{
                const min=rotating?-360:-64,max=rotating?360:64;
                if(ctx.version>=3){
                  if(!Array.isArray(a.value)||a.value.length!==3)throw new Error('XYZ에는 숫자 값 세 개가 필요합니다.');
                  for(const [axis,node] of a.value.entries()){
                    operand(node,{name:'XYZ',type:'number'},ctx);const c=constant(node);
                    if(c)number(c.value,!rotating&&axis===1&&o&&!o.parentId?0:min,!rotating&&axis===1&&o&&!o.parentId?12:max,'XYZ');
                  }
                }else {vector(a.value,min,max,a.type);if(a.type==='move'&&!o.parentId)number(a.value[1],0,12,'루트 높이');}
              }
            }
            if(a.type==='emit'){
              text(a.name,80,'신호');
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
            if(a.type==='portal'&&(!id(a.levelId)||(Object.hasOwn(a,'actorId')&&!id(a.actorId))))throw new Error('포탈 목적지를 확인하세요.');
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
              for(const arg of a.arguments){keys(arg,'parameter value');if(!id(arg.parameter)||supplied.has(arg.parameter)||!f.parameters.some(p=>p.id===arg.parameter))throw new Error('함수 인자 중복·참조를 확인하세요.');supplied.set(arg.parameter,arg.value);}
              for(const p of f.parameters){if(!supplied.has(p.id))throw new Error('함수 인자가 누락되었습니다.');if(p.type==='actor')actorValue(supplied.get(p.id),ctx,p.requiresCollision,false,p.requires);else operand(supplied.get(p.id),p,ctx);}
              if(Object.hasOwn(a,'result')){if(f.returnType==='void'||definition(a.result,ctx).type!==f.returnType)throw new Error('함수 결과 변수의 타입을 확인하세요.');}
            }
            if(a.type==='if'){
              operand(a.condition,{name:'분기',type:'boolean'},ctx);
              const yes=block(a.then,depth+1,path+'['+index+'].then'),no=block(a.else,depth+1,path+'['+index+'].else');
              exits=exits||(yes&&no);
            }
            if(a.type==='return'){
              if(!ctx.fn)throw new Error('return은 함수 안에서만 사용할 수 있습니다.');
              if(ctx.fn.returnType==='void'){if(Object.hasOwn(a,'value'))throw new Error('void 함수는 반환값을 가질 수 없습니다.');}
              else {if(!Object.hasOwn(a,'value'))throw new Error('함수 반환값이 필요합니다.');operand(a.value,{name:'반환값',type:ctx.fn.returnType},ctx);}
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
    const rules=input.rules.map(r=>{
      keys(r,'id name event conditions actions once');if(!id(r.id)||ruleIDs.has(r.id))throw new Error('규칙 ID를 확인하세요.');ruleIDs.add(r.id);text(r.name,80,'규칙 이름');
      if(typeof r.once!=='boolean'||!Array.isArray(r.conditions)||r.conditions.length>16)throw new Error('규칙의 조건·한 번 실행 값을 확인하세요.');
      const e=r.event,type=e?.type,ctx=context(e);
      const eventFields={start:'type',enter:'type source',exit:'type source',interact:'type source',contactBegin:'type source',contactEnd:'type source',timer:'type seconds',change:'type variable',signal:'type name'};
      if(typeof type!=='string'||!Object.hasOwn(eventFields,type))throw new Error('지원하지 않는 이벤트입니다.');keys(e,eventFields[type]);
      if(['enter','exit','interact'].includes(type)&&!target(e.source).components?.trigger)throw new Error('감지 이벤트에는 trigger 컴포넌트가 필요합니다.');
      if(['contactBegin','contactEnd'].includes(type)&&!hasCollision(target(e.source)))throw new Error('접촉 이벤트에는 충돌체가 필요합니다.');
      if(type==='timer')number(e.seconds,.05,600,'타이머');if(type==='change')definition(e.variable,ctx);if(type==='signal')text(e.name,80,'신호');
      for(const c of r.conditions){keys(c,'variable op value');const v=definition(c.variable,ctx);operand(c.value,v,ctx);if(!['eq','ne','lt','lte','gt','gte'].includes(c.op)||(!['eq','ne'].includes(c.op)&&v.type!=='number'))throw new Error('조건 비교 연산을 확인하세요.');}
      actions(r.actions,ctx,'규칙 '+r.id);
      return JSON.parse(JSON.stringify(r));
    });
    return {version:input.version,variables,...(input.version>=2?{signals:JSON.parse(JSON.stringify(input.signals))}:{}),...(input.version>=3?{functions:JSON.parse(JSON.stringify(input.functions))}:{}),rules};
  }
  function jsonBytes(value){return new TextEncoder().encode(JSON.stringify(value)).length;}
  function projectFunctions(list,version=10){
    // Check the complete central library even when no level declares behavior or calls it.
    if(version<10&&usesTimeline(list))throw new Error('대기·작업·보간에는 프로젝트 형식 10이 필요합니다.');
    if(version<9&&usesProperties(list))throw new Error('액터 속성과 기능 요구에는 프로젝트 형식 9가 필요합니다.');
    logic({version:6,variables:[],signals:[],functions:[],rules:[]},[],list);
    return JSON.parse(JSON.stringify(list));
  }
  function walkActions(logic,visit){
    function block(actions){for(const action of actions){visit(action);if(action.type==='if'){block(action.then);block(action.else);}}}
    for(const rule of logic?.rules||[])block(rule.actions);
    for(const fn of logic?.functions||[])block(fn.actions);
  }
  globalThis.VibeComponents={components,logic,projectFunctions,jsonBytes,ref,value,scalar,expression,hasCollision,walkActions,properties,propertyByID,actorRequirements,capabilities,parameterCapabilities,parameterCollision,usesProperties,usesTimeline,canTween,timelineActions,easings};
})();
