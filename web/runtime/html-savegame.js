/* Full active-world save slots for standalone HTML exports (IndexedDB). */
(() => {
  'use strict';

  const DB_NAME='vibereal-html-savegame-v1',DB_VERSION=1,STORE='slots',SLOT_COUNT=3;
  const MAX_BYTES=16*1024*1024,ID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/,HASH=/^[0-9a-f]{64}(?![\s\S])/;
  const own=(value,key)=>Object.hasOwn(value,key),bytes=value=>new TextEncoder().encode(value).length;

  function plainJSON(root){
    const active=new Set();let nodes=0;
    function visit(value,depth){
      if(++nodes>250000||depth>128)return false;
      if(value===null||typeof value==='string'||typeof value==='boolean')return true;
      if(typeof value==='number')return Number.isFinite(value);
      if(!value||typeof value!=='object'||active.has(value))return false;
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

  function create(identity,contentHash,indexedDB=globalThis.indexedDB){
    if(!identity||typeof identity!=='object'||![1,2].includes(identity.version)||typeof identity.gameId!=='string'||!ID.test(identity.gameId)||
      !Number.isSafeInteger(identity.dataVersion)||identity.dataVersion<1||identity.saveEnabled!==true||typeof contentHash!=='string'||!HASH.test(contentHash)){
      throw new Error('HTML 전체 저장 설정을 확인하세요.');
    }
    if(!indexedDB||typeof indexedDB.open!=='function')throw new Error('이 브라우저에서는 IndexedDB 전체 저장을 사용할 수 없습니다.');
    let opening;
    function db(){
      if(opening)return opening;
      opening=new Promise((resolve,reject)=>{
        let request;
        try{request=indexedDB.open(DB_NAME,DB_VERSION);}catch(error){reject(storageError(error));return;}
        request.onupgradeneeded=()=>{
          const database=request.result;
          if(!database.objectStoreNames.contains(STORE)){
            const store=database.createObjectStore(STORE,{keyPath:['gameId','slot']});
            store.createIndex('gameId','gameId',{unique:false});
          }
        };
        request.onsuccess=()=>resolve(request.result);
        request.onerror=()=>reject(storageError(request.error));
        request.onblocked=()=>reject(new Error('다른 탭에서 브라우저 저장소를 업데이트 중입니다. 탭을 닫고 다시 시도하세요.'));
      }).catch(error=>{opening=null;throw error;});
      return opening;
    }
    function storageError(error){
      if(error?.name==='QuotaExceededError')return new Error('브라우저 저장 공간이 부족합니다. 기존 슬롯은 변경하지 않았습니다.');
      if(error?.name==='SecurityError'||error?.name==='InvalidStateError')return new Error('이 파일을 연 브라우저에서 사이트별 저장소를 사용할 수 없습니다. 브라우저 저장 권한을 확인하세요.');
      return new Error(error?.message||'브라우저 전체 저장소에 접근할 수 없습니다.');
    }
    function transaction(mode,operation){
      return db().then(database=>new Promise((resolve,reject)=>{
        let tx,result;
        try{
          tx=database.transaction(STORE,mode);
          result=operation(tx.objectStore(STORE));
        }catch(error){reject(storageError(error));return;}
        tx.oncomplete=()=>resolve(result?.result);
        tx.onerror=()=>reject(storageError(tx.error));
        tx.onabort=()=>reject(storageError(tx.error));
      }));
    }
    function checkSlot(slot){if(!Number.isSafeInteger(slot)||slot<1||slot>SLOT_COUNT)throw new Error('저장 슬롯은 1~3번 중에서 선택하세요.');}
    function decode(value){
      if(value===undefined)return null;
      const expected=['checkpoint','contentHash','dataVersion','gameId','gameState','levelId','phase','savedAt','sourceSession','slot','version','visits'];
      if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).sort().join(',')!==expected.sort().join(',')||
        value.version!==1||value.gameId!==identity.gameId||!Number.isSafeInteger(value.dataVersion)||value.dataVersion<1||
        !Number.isSafeInteger(value.slot)||value.slot<1||value.slot>SLOT_COUNT||!ID.test(value.levelId)||!HASH.test(value.contentHash)||
        !ID.test(value.sourceSession)||!['title','playing','paused'].includes(value.phase)||typeof value.savedAt!=='string'||!Number.isFinite(Date.parse(value.savedAt))||
        typeof value.checkpoint!=='string'||!value.checkpoint.startsWith('VIBE-WORLD-CHECKPOINT/1\n')||!value.gameState||typeof value.gameState!=='object'||Array.isArray(value.gameState)||
        !value.visits||typeof value.visits!=='object'||Array.isArray(value.visits)||!plainJSON(value)){
        throw new Error('브라우저 전체 저장 슬롯 자료의 형식이 올바르지 않습니다.');
      }
      if(bytes(JSON.stringify(value))>MAX_BYTES)throw new Error('전체 저장 슬롯은 16 MiB까지입니다.');
      return value;
    }
    function createRecord(slot,input){
      checkSlot(slot);
      if(!input||typeof input!=='object'||!ID.test(input.levelId)||input.contentHash!==contentHash||!ID.test(input.sourceSession)||
        !['title','playing','paused'].includes(input.phase)||typeof input.checkpoint!=='string'||!input.gameState||typeof input.gameState!=='object'||Array.isArray(input.gameState)||
        !input.visits||typeof input.visits!=='object'||Array.isArray(input.visits)||!plainJSON(input.gameState)||!plainJSON(input.visits)){
        throw new Error('저장할 전체 체크포인트 자료를 확인하세요.');
      }
      const record={version:1,gameId:identity.gameId,dataVersion:identity.dataVersion,slot,levelId:input.levelId,contentHash,
        sourceSession:input.sourceSession,phase:input.phase,savedAt:new Date().toISOString(),checkpoint:input.checkpoint,gameState:input.gameState,visits:input.visits};
      if(bytes(JSON.stringify(record))>MAX_BYTES)throw new Error('전체 체크포인트가 16 MiB 저장 한도를 초과했습니다. 기존 슬롯은 변경하지 않았습니다.');
      return record;
    }
    function listSlots(){
      return db().then(database=>new Promise((resolve,reject)=>{
        let tx,values,keys,slots,settled=false;
        const fail=error=>{if(settled)return;settled=true;reject(storageError(error));};
        try{
          tx=database.transaction(STORE,'readonly');
          const index=tx.objectStore(STORE).index('gameId'),valuesRequest=index.getAll(identity.gameId),keysRequest=index.getAllKeys(identity.gameId);
          const collect=()=>{
            if(!values||!keys)return;
            const records=new Map(),count=Math.min(values.length,keys.length);
            for(let i=0;i<count;i++){
              const raw=values[i],key=keys[i],slot=Array.isArray(key)&&key.length===2&&key[0]===identity.gameId?key[1]:raw?.slot;
              if(!Number.isSafeInteger(slot)||slot<1||slot>SLOT_COUNT)continue;
              try{
                const value=decode(raw);
                if(value.slot!==slot)throw new Error('IndexedDB key and slot value differ.');
                records.set(slot,{slot,saved:true,savedAt:value.savedAt,levelId:value.levelId,
                  compatible:value.dataVersion===identity.dataVersion&&value.contentHash===contentHash,dataVersion:value.dataVersion,
                  contentHash:value.contentHash});
              }catch{records.set(slot,{slot,saved:false,corrupt:true});}
            }
            slots=Object.freeze(Array.from({length:SLOT_COUNT},(_,index)=>Object.freeze(records.get(index+1)||{slot:index+1,saved:false})));
          };
          valuesRequest.onsuccess=()=>{values=valuesRequest.result;collect();};
          keysRequest.onsuccess=()=>{keys=keysRequest.result;collect();};
          tx.onerror=()=>fail(tx.error);
          tx.onabort=()=>fail(tx.error);
          tx.oncomplete=()=>{
            if(settled)return;
            if(!slots){fail(new Error('저장 슬롯 목록을 읽지 못했습니다.'));return;}
            settled=true;resolve(slots);
          };
        }catch(error){fail(error);}
      }));
    }
    function loadSlot(slot){checkSlot(slot);return transaction('readonly',store=>store.get([identity.gameId,slot])).then(decode);}
    function saveSlot(slot,input){
      const record=createRecord(slot,input);
      return transaction('readwrite',store=>store.put(record)).then(()=>record);
    }
    function deleteSlot(slot){checkSlot(slot);return transaction('readwrite',store=>store.delete([identity.gameId,slot])).then(()=>true);}
    function clearSlots(){
      return transaction('readwrite',store=>{
        const request=store.index('gameId').getAllKeys(identity.gameId);
        request.onsuccess=()=>{for(const key of request.result)store.delete(key);};
        return request;
      }).then(()=>undefined);
    }
    return Object.freeze({listSlots,loadSlot,saveSlot,deleteSlot,clearSlots});
  }
  globalThis.VibeHTMLSavegame=Object.freeze({create,maxBytes:MAX_BYTES,slotCount:SLOT_COUNT});
})();
