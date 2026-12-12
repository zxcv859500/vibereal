/* Shared project variables used by quest and reward screens. */
(() => {
  'use strict';

  const listSchema = () => ({version:1,root:{kind:'array',items:{kind:'string'}}});
  const isStringList = variable => variable?.type==='array'
    && variable.typeSchema?.version===1
    && variable.typeSchema.root?.kind==='array'
    && variable.typeSchema.root.items?.kind==='string';
  function editableType(variable) {
    if(variable?.scope!=='game')return '';
    if(isStringList(variable))return 'stringList';
    return ['boolean','number','string'].includes(variable?.type)?variable.type:'';
  }
  function editableGameVariables(variables=[]) {
    if(!Array.isArray(variables))throw new Error('게임 변수 목록을 확인하세요.');
    return variables.filter(variable=>editableType(variable)).map(variable=>({
      id:variable.id,name:variable.name,type:editableType(variable),
      initial:structuredClone(variable.initial),options:Array.isArray(variable.options)?variable.options.slice():[]
    })).sort((a,b)=>a.id<b.id?-1:a.id>b.id?1:0);
  }
  function normalizeEntries(entries) {
    if(!Array.isArray(entries)||entries.length>128)throw new Error('퀘스트·보상 변수는 128개까지입니다.');
    const ids=new Set();
    return entries.map(item=>{
      if(!item||typeof item!=='object'||Array.isArray(item)
          ||typeof item.id!=='string'||!/^[a-zA-Z0-9_-]{1,64}$/.test(item.id)
          ||typeof item.name!=='string'||!item.name.trim()||[...item.name].length>80||ids.has(item.id))
        throw new Error('변수의 고유 ID와 1~80자 이름을 확인하세요.');
      ids.add(item.id);
      if(!['boolean','number','string','stringList'].includes(item.type))throw new Error('지원하지 않는 퀘스트 변수 자료형입니다.');
      if(item.type==='boolean'&&typeof item.initial!=='boolean')throw new Error(item.name+'의 초기값은 참 또는 거짓이어야 합니다.');
      if(item.type==='number'&&(typeof item.initial!=='number'||!Number.isFinite(item.initial)))throw new Error(item.name+'의 초기값은 유한한 숫자여야 합니다.');
      if(item.type==='string'&&typeof item.initial!=='string')throw new Error(item.name+'의 초기값은 문자열이어야 합니다.');
      if(item.type==='stringList'&&(!Array.isArray(item.initial)||item.initial.length>128||item.initial.some(value=>typeof value!=='string')))
        throw new Error(item.name+'의 초기값은 문자열 128개 이하의 목록이어야 합니다.');
      if(new TextEncoder().encode(JSON.stringify(item.initial)).length>256*1024)
        throw new Error(item.name+'의 초기값은 256 KiB까지입니다.');
      const options=item.options===undefined?[]:item.options;
      if(!Array.isArray(options))throw new Error(item.name+'의 선택지는 문자열 목록이어야 합니다.');
      if(item.type==='string'&&(!Array.isArray(options)||options.length>128||options.some(value=>typeof value!=='string')||new Set(options).size!==options.length))
        throw new Error(item.name+'의 선택지는 중복되지 않은 문자열 목록이어야 합니다.');
      if(item.type!=='string'&&options.length)
        throw new Error(item.name+'의 선택지는 문자열 변수에만 지정할 수 있습니다.');
      const normalized={id:item.id,name:item.name.trim(),scope:'game',type:item.type==='stringList'?'array':item.type,
        initial:structuredClone(item.initial)};
      if(item.type==='stringList')normalized.typeSchema=listSchema();
      if(item.type==='string'&&options.length)normalized.options=options.slice();
      return normalized;
    }).sort((a,b)=>a.id<b.id?-1:a.id>b.id?1:0);
  }
  function syncProject(project, entries) {
    if(!project||project.version<13||!project.ui||!Array.isArray(project.levels)||!project.levels.length)
      throw new Error('형식 13 Game UI 프로젝트를 열어야 퀘스트·보상 데이터를 편집할 수 있습니다.');
    const next=structuredClone(project),active=next.levels.find(level=>level.id===next.activeLevelId);
    if(!active)throw new Error('편집 중인 레벨을 찾을 수 없습니다.');
    const activeLogic=active.scene.logic||{version:6,variables:[],signals:[],functions:[],rules:[]};
    const editableIDs=new Set(editableGameVariables(activeLogic.variables||[]).map(item=>item.id));
    const preserved=(activeLogic.variables||[]).filter(variable=>variable.scope==='game'&&!editableIDs.has(variable.id));
    const editable=normalizeEntries(entries);
    const preservedIDs=new Set(preserved.map(variable=>variable.id));
    if(editable.some(variable=>preservedIDs.has(variable.id)))throw new Error('편집할 수 없는 기존 게임 변수와 ID가 겹칩니다.');
    const shared=[...preserved,...editable];
    if(shared.length>128)throw new Error('프로젝트 전체 게임 변수는 128개까지입니다.');
    const hasStringList=shared.some(isStringList);
    for(const level of next.levels){
      const old=level.scene.logic||{version:6,variables:[],signals:[],functions:[],rules:[]};
      const local=(old.variables||[]).filter(variable=>variable.scope!=='game');
      const logicVersion=Math.max(old.version||6,hasStringList?8:6);
      level.scene={...level.scene,...(hasStringList?{version:Math.max(level.scene.version||1,12)}:{}),
        logic:{...old,version:logicVersion,variables:[...local,...structuredClone(shared)]}};
    }
    return next;
  }
  globalThis.VibeQuestData={editableGameVariables,normalizeEntries,syncProject};
})();
