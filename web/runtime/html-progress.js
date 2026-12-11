/* Browser-local portal progress for standalone HTML exports. This resume
 * record is deliberately not represented as a full physics checkpoint. */
(() => {
  'use strict';

  const MAX_BYTES=4*1024*1024;
  const MAX_DEPTH=128;
  const MAX_NODES=100000;
  const ID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/;
  const own=(value,key)=>Object.hasOwn(value,key);

  function plainJSON(root){
    const active=new Set();
    let nodes=0;
    function visit(value,depth){
      if(++nodes>MAX_NODES||depth>MAX_DEPTH)return false;
      if(value===null||typeof value==='string'||typeof value==='boolean')return true;
      if(typeof value==='number')return Number.isFinite(value);
      if(typeof value!=='object'||active.has(value))return false;
      const array=Array.isArray(value),prototype=Object.getPrototypeOf(value);
      if(array?prototype!==Array.prototype:![Object.prototype,null].includes(prototype))return false;
      if(Object.getOwnPropertySymbols(value).length)return false;
      const keys=Object.getOwnPropertyNames(value);
      if(array&&keys.length!==value.length+1)return false;
      active.add(value);
      for(const key of keys){
        if(array&&key==='length')continue;
        const descriptor=Object.getOwnPropertyDescriptor(value,key);
        if(!descriptor.enumerable||!own(descriptor,'value')||!visit(descriptor.value,depth+1)){active.delete(value);return false;}
      }
      active.delete(value);return true;
    }
    return visit(root,0);
  }

  function create(identity,storage=globalThis.localStorage){
    if(!identity||typeof identity!=='object'||identity.version!==1||typeof identity.gameId!=='string'||!ID.test(identity.gameId)||
      !Number.isSafeInteger(identity.dataVersion)||identity.dataVersion<1||identity.saveEnabled!==true){
      throw new Error('HTML 저장 진행 설정을 확인하세요.');
    }
    if(!storage||typeof storage.getItem!=='function'||typeof storage.setItem!=='function'||typeof storage.removeItem!=='function'){
      throw new Error('이 브라우저에서는 HTML 게임의 로컬 저장소를 사용할 수 없습니다.');
    }
    const key='vibereal-html-progress:v1:'+identity.gameId;
    function decode(raw){
      if(raw===null)return null;
      if(typeof raw!=='string'||new TextEncoder().encode(raw).length>MAX_BYTES)throw new Error('브라우저 저장 진행 자료가 4 MiB 한도를 초과했습니다.');
      let value;
      try{value=JSON.parse(raw);}catch{throw new Error('브라우저 저장 진행 자료가 손상되었습니다.');}
      if(!value||typeof value!=='object'||Array.isArray(value)||
        Object.keys(value).sort().join(',')!=='dataVersion,gameId,gameState,levelId,savedAt,version,visits'||
        value.version!==1||value.gameId!==identity.gameId||!Number.isSafeInteger(value.dataVersion)||value.dataVersion<1||
        typeof value.levelId!=='string'||!ID.test(value.levelId)||typeof value.savedAt!=='string'||
        !value.gameState||typeof value.gameState!=='object'||Array.isArray(value.gameState)||
        !value.visits||typeof value.visits!=='object'||Array.isArray(value.visits)||!plainJSON(value)){
        throw new Error('브라우저 저장 진행 자료의 형식이 올바르지 않습니다.');
      }
      if(value.dataVersion!==identity.dataVersion)throw new Error('저장된 게임 데이터 버전이 다릅니다. 게임 제작자에게 저장 변환 지원을 확인하세요.');
      return value;
    }
    return Object.freeze({
      load(){return decode(storage.getItem(key));},
      save(value){
        if(!value||typeof value!=='object'||!ID.test(value.levelId)||!value.gameState||typeof value.gameState!=='object'||Array.isArray(value.gameState)||
          !value.visits||typeof value.visits!=='object'||Array.isArray(value.visits)||!plainJSON(value.gameState)||!plainJSON(value.visits)){
          throw new Error('저장할 포털 진행 자료를 확인하세요.');
        }
        const record={version:1,gameId:identity.gameId,dataVersion:identity.dataVersion,levelId:value.levelId,
          gameState:value.gameState,visits:value.visits,savedAt:new Date().toISOString()};
        const raw=JSON.stringify(record);
        if(new TextEncoder().encode(raw).length>MAX_BYTES)throw new Error('브라우저 저장 진행 자료는 4 MiB까지입니다.');
        storage.setItem(key,raw);
        return record;
      },
      clear(){storage.removeItem(key);}
    });
  }

  globalThis.VibeHTMLProgress=Object.freeze({create,maxBytes:MAX_BYTES});
})();
