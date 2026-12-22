/* Explicit compiled-v2/v3 CPU boundary. Wire5 still accepts only v1/v2.
 * V3 keeps legacy world semantics and has a separate UI action table.
 * Templates are immutable data, not user code. */
(() => {
  'use strict';
  const own=(o,k)=>Object.hasOwn(o,k),clone=v=>JSON.parse(JSON.stringify(v));
  const id=v=>typeof v==='string'&&/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(v);
  const scalarTypes=['boolean','number','string'];
  const limits=Object.freeze({programs:64,nodes:64,inputs:32,programBytes:1024*1024,behaviorBytes:4*1024*1024,instances:256,variables:128,rules:128,functions:32,signals:32});
  function fail(message){throw new Error('실행 프로그램: '+message);}
  function fields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||required.some(k=>!own(value,k))||Object.keys(value).some(k=>!required.includes(k)&&!optional.includes(k)))fail('필수 속성과 자료 형식을 확인하세요.');
  }
  function json(value){
    const active=new Set();
    function visit(v,depth){
      if(depth>64)fail('JSON 깊이는 64까지입니다.');
      if(v===null||typeof v==='string'||typeof v==='boolean')return;
      if(typeof v==='number'){if(!Number.isFinite(v))fail('숫자는 유한해야 합니다.');return;}
      if(!v||typeof v!=='object'||active.has(v))fail('순환 없는 JSON 자료가 필요합니다.');
      if(!Array.isArray(v)&&![Object.prototype,null].includes(Object.getPrototypeOf(v)))fail('JSON 객체가 필요합니다.');
      active.add(v);
      if(Array.isArray(v)){
        if(Object.keys(v).length!==v.length)fail('배열의 빈 요소나 추가 속성을 사용할 수 없습니다.');
        for(let i=0;i<v.length;i++){if(!own(v,i))fail('배열의 빈 요소를 사용할 수 없습니다.');visit(v[i],depth+1);}
      }else for(const v2 of Object.values(v))visit(v2,depth+1);
      active.delete(v);
    }
    visit(value,0);
  }
  function array(value,max,min=0){if(!Array.isArray(value)||value.length<min||value.length>max)fail('배열 개수는 '+min+'~'+max+'여야 합니다.');}
  function name(value){if(typeof value!=='string'||!value.trim()||[...value].length>80)fail('이름은 1~80자여야 합니다.');}
  function inputs(value){
    fields(value,['actors','variables','signals','portals']);
    const ids=new Set();
    for(const category of ['actors','variables','signals','portals']){
      array(value[category],limits.inputs);
      for(const entry of value[category]){
        fields(entry,['id','name',...(['variables','signals'].includes(category)?['type']:[])],category==='actors'?['requires']:category==='variables'?['options']:[]);
        if(!id(entry.id)||ids.has(entry.id))fail('입력 ID는 네 종류 전체에서 고유해야 합니다.');ids.add(entry.id);name(entry.name);
        if(category==='actors'&&own(entry,'requires')){
          const requires=entry.requires;array(requires,6,1);
          if(new Set(requires).size!==requires.length||requires.some(r=>!VibeComponents.actorRequirements.includes(r)))fail('액터 입력 기능 목록을 확인하세요.');
          if(requires.includes('controller')&&requires.includes('tween'))fail('조작과 변환 보간은 동시에 요구할 수 없습니다.');
        }
        if(category==='variables'){
          if(![...scalarTypes,'actor'].includes(entry.type))fail('변수 입력 타입을 확인하세요.');
          if(own(entry,'options')){
            array(entry.options,32,1);
            if(entry.type!=='string'||new Set(entry.options).size!==entry.options.length||entry.options.some(v=>typeof v!=='string'||!v.trim()||[...v].length>160))fail('변수 입력 선택지를 확인하세요.');
          }
        }
        if(category==='signals'&&![...scalarTypes,'none'].includes(entry.type))fail('신호 입력 타입을 확인하세요.');
      }
    }
    if(ids.size>limits.inputs)fail('프로그램 입력은 네 종류를 합쳐 32개까지입니다.');
  }
  function templateObjects(program,prototypes){
    array(program.nodes,limits.nodes,1);
    const ids=new Set(),depths=new Map([[0,1]]),visiting=new Set();
    for(const [index,node] of program.nodes.entries()){
      fields(node,index?['id','prototypeId','parentIndex']:['id','prototypeId'],['portal']);
      if(!id(node.id)||ids.has(node.id)||!id(node.prototypeId)||!prototypes.has(node.prototypeId))fail('프로그램 노드 ID·원본을 확인하세요.');ids.add(node.id);
      if(own(prototypes.get(node.prototypeId).object,'portal'))fail('프로그램 관문의 목적지는 원본에 숨기지 말고 포탈 입력으로 연결하세요.');
      if(index&&(!Number.isSafeInteger(node.parentIndex)||node.parentIndex<0||node.parentIndex>=program.nodes.length||node.parentIndex===index))fail('프로그램 부모 인덱스를 확인하세요.');
      if(own(node,'portal')){
        fields(node.portal,['levelId']);
        const object=prototypes.get(node.prototypeId).object;
        if(!globalThis.VibeComponents.objectHasRole(object,'exit')||own(object,'portal')||!program.inputs.portals.some(p=>'binding:'+p.id===node.portal.levelId))fail('프로그램 관문의 포탈 입력을 확인하세요.');
      }
    }
    function depth(index){
      if(depths.has(index))return depths.get(index);
      if(visiting.has(index))fail('프로그램 노드 계층에 순환이 있습니다.');
      visiting.add(index);const result=1+depth(program.nodes[index].parentIndex);visiting.delete(index);depths.set(index,result);return result;
    }
    for(let i=0;i<program.nodes.length;i++)if(depth(i)>32)fail('프로그램 계층 깊이는 32까지입니다.');
    return program.nodes.map((node,index)=>({...clone(prototypes.get(node.prototypeId).object),id:node.id,parentId:index?program.nodes[node.parentIndex].id:'@external'}));
  }
  function uiActionFunctionSignatures(functions,allowCompositeParameters=false){
    return (Array.isArray(functions)?functions:[]).filter(fn=>
      ['void','boolean','number','string','actor'].includes(fn.returnType)&&fn.returnSchema===undefined&&Array.isArray(fn.parameters)&&fn.parameters.every(p=>
        ['boolean','number','string','actor'].includes(p.type)&&p.typeSchema===undefined||allowCompositeParameters&&['array','map','record'].includes(p.type)&&p.typeSchema?.root?.kind===p.type
      )
    ).map(fn=>({
      id:fn.id,name:fn.name,
      parameters:fn.parameters.map(p=>({id:p.id,name:p.name,type:['array','map','record'].includes(p.type)?'string':p.type,...(Object.hasOwn(p,'requiresCollision')?{requiresCollision:p.requiresCollision}:{}),...(Object.hasOwn(p,'requires')?{requires:p.requires}:{})})),
      locals:[],returnType:fn.returnType,
      actions:fn.returnType==='void'?[{type:'message',text:'UI call signature'}]:[{type:'return',value:fn.returnType==='actor'?null:fn.returnType==='boolean'?false:fn.returnType==='number'?0:''}]
    }));
  }
  function uiActionValidationCopy(actions,logic,shared){
    const normalized=JSON.parse(JSON.stringify(actions));
    const functions=new Map((Array.isArray(shared)?shared:[]).map(fn=>[fn.id,fn]));
    const variables=new Map((logic.variables||[]).map(variable=>[variable.scope==='entity'?'entity:'+variable.owner+':'+variable.id:variable.scope+':'+variable.id,variable]));
    function visit(items){
      if(!Array.isArray(items))return;
      for(const action of items){
        if(action?.type==='call'&&action.scope==='project'){
          const fn=functions.get(action.function);
          for(const parameter of fn?.parameters||[]){
            if(!['array','map','record'].includes(parameter.type)||!parameter.typeSchema)continue;
            const argument=(Array.isArray(action.arguments)?action.arguments:[]).find(item=>item?.parameter===parameter.id),value=argument?.value;
            if(value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='literal'&&Object.keys(value).length===2&&Object.hasOwn(value,'value')){
              const types=globalThis.VibeValueTypes;
              if(!types||typeof types.validate!=='function')throw new Error('UI 복합 literal descriptor validator가 없습니다: '+parameter.id);
              types.validate(value.value,parameter.typeSchema);
              argument.value='';
              continue;
            }
            if(value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='operation'){
              const types=globalThis.VibeValueTypes;
              if(!types||typeof types.compositeGetOnly!=='function'||!types.compositeGetOnly(value))throw new Error('UI 복합 함수 인자의 get 결과 descriptor는 읽기 전용 중첩 get만 허용합니다: '+parameter.id);
              const result=types&&typeof types.compositeExpressionSchema==='function'?types.compositeExpressionSchema(value,variables):null;
              if(!result||JSON.stringify(result)!==JSON.stringify(parameter.typeSchema))throw new Error('UI 복합 함수 인자의 get 결과 descriptor가 매개변수와 다릅니다: '+parameter.id);
              argument.value='';
              continue;
            }
            if(!value||typeof value!=='object'||Array.isArray(value)||value.kind!=='variable'||typeof value.variable!=='string'||Object.keys(value).length!==2)
              throw new Error('UI 복합 함수 인자는 descriptor가 맞는 literal·get 결과 또는 직접 game·level 변수 참조여야 합니다: '+parameter.id);
            const variable=variables.get(value.variable);
            if(!variable||!['game','level'].includes(variable.scope)||variable.type!==parameter.type||!variable.typeSchema||JSON.stringify(variable.typeSchema)!==JSON.stringify(parameter.typeSchema))
              throw new Error('UI 복합 함수 인자와 현재 레벨의 변수 descriptor가 다릅니다: '+parameter.id);
            argument.value='';
          }
        }
        visit(action?.then);visit(action?.else);visit(action?.actions);
      }
    }
    visit(normalized);return normalized;
  }
  function uiActions(value,logic,objects,shared,prototypes,programs){
    fields(value,['version','actionVersion','entries']);
    if(value.version!==1||value.actionVersion!==7)fail('UI 행동 표는 형식 1·행동 7이어야 합니다.');
    array(value.entries,512);const seen=new Set();
    for(const entry of value.entries){
      fields(entry,['screenId','nodeId','actions']);
      if(!id(entry.screenId)||!id(entry.nodeId))fail('UI 화면·버튼 ID를 확인하세요.');
      const key=JSON.stringify([entry.screenId,entry.nodeId]);
      if(seen.has(key))fail('UI 화면·버튼 연결이 중복되었습니다.');seen.add(key);
      array(entry.actions,16,1);
    }
    // A UI may have more than the world's 128 rules. Batches reuse the strict
    // action validator without changing either the world or the UI node limit.
    for(let offset=0;offset<value.entries.length;offset+=128){
      const batch=value.entries.slice(offset,offset+128);
      VibeComponents.runtimeLogic({version:7,variables:logic.variables.filter(value=>!['array','map','record'].includes(value.type)&&value.typeSchema===undefined),signals:logic.signals||[],functions:uiActionFunctionSignatures(logic.functions),
        rules:batch.map((entry,index)=>({id:'ui_'+(offset+index),name:'UI',event:{type:'start'},conditions:[],actions:uiActionValidationCopy(entry.actions,logic,shared),once:false}))},objects,uiActionFunctionSignatures(shared,true),prototypes,{programs});
    }
    return value;
  }
  function validate(input,objects,prototypes){
    json(input);fields(input,['version','logic','projectFunctions','programs',...(input?.version===3?['uiActions']:[])]);
    if(input.version!==2&&input.version!==3)fail('이 경계에는 컴파일된 행동 형식 2 또는 3이 필요합니다.');
    if(VibeComponents.jsonBytes(input)>limits.behaviorBytes)fail('전체 행동 자료는 4 MiB까지입니다.');
    array(input.programs,limits.programs);
    if(VibeComponents.jsonBytes(input.programs)>limits.programBytes)fail('프로그램 원본 합계는 1 MiB까지입니다.');
    array(prototypes,4352);const catalog=new Map();
    for(const prototype of prototypes){
      if(!id(prototype?.id)||catalog.has(prototype.id)||!prototype.object||typeof prototype.object!=='object')fail('원본 목록을 확인하세요.');
      catalog.set(prototype.id,prototype);
    }
    const result=clone(input),programs=new Map();
    for(const program of result.programs){
      fields(program,['id','nodes','inputs','logic']);
      if(!id(program.id)||programs.has(program.id))fail('프로그램 ID를 확인하세요.');
      inputs(program.inputs);programs.set(program.id,program);
    }
    const localObjects=new Map();
    // Every signature and every graph exists before any recursive spawn body is checked.
    for(const program of result.programs)localObjects.set(program.id,templateObjects(program,catalog));
    let base;
    if(result.version===3&&[1,2].includes(result.logic?.version)){
      // Legacy world code cannot contain a lowered spawnProgram or call a
      // shared function. Validate it in its original dialect, independently
      // of the modern shared functions used only by UI/program instances.
      const world=VibeComponents.logic(result.logic,objects,[],{projectVersion:12});
      const shared=VibeComponents.runtimeLogic({version:7,variables:world.variables,signals:world.signals||[],functions:[],rules:[]},objects,result.projectFunctions,prototypes,{programs});
      base={logic:world,projectFunctions:shared.projectFunctions};
    }else base=VibeComponents.runtimeLogic(result.logic,objects,result.projectFunctions,prototypes,{programs});
    result.logic=base.logic;result.projectFunctions=base.projectFunctions;
    for(const program of result.programs){
      const checked=VibeComponents.runtimeLogic(program.logic,localObjects.get(program.id),result.projectFunctions,prototypes,{programs,inputs:program.inputs});
      program.logic=checked.logic;
    }
    if(result.version===3)result.uiActions=uiActions(result.uiActions,result.logic,objects,result.projectFunctions,prototypes,programs);
    // Default insertion also occupies retained immutable program memory.
    if(VibeComponents.jsonBytes(result.programs)>limits.programBytes)fail('기본값을 포함한 프로그램 원본 합계는 1 MiB까지입니다.');
    if(VibeComponents.jsonBytes(result)>limits.behaviorBytes)fail('기본값을 포함한 전체 행동 자료는 4 MiB까지입니다.');
    return {logic:result.logic,projectFunctions:result.projectFunctions,programs:result.programs,...(result.version===3?{uiActions:result.uiActions}:{})};
  }
  globalThis.VibeRuntimePrograms={validate,limits};
})();
