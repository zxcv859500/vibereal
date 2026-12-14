/* Full active-world save slots for standalone HTML exports (IndexedDB). */
(() => {
  'use strict';

  const DB_NAME='vibereal-html-savegame-v1',DB_VERSION=3,STORE='slots',META='state',SLOT_COUNT=3;
  const MAX_BYTES=16*1024*1024,ID=/^[A-Za-z0-9_-]{1,64}(?![\s\S])/,HASH=/^[0-9a-f]{64}(?![\s\S])/;
  const REVISION_TOKEN=/^(?:[0-9a-f]{32})?:[0-9]+$/;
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
        let request,settled=false;
        const fail=error=>{if(settled)return;settled=true;reject(storageError(error));};
        try{request=indexedDB.open(DB_NAME,DB_VERSION);}catch(error){fail(error);return;}
        request.onupgradeneeded=event=>{
          const database=request.result;
          if(!database.objectStoreNames.contains(STORE)){
            const store=database.createObjectStore(STORE,{keyPath:['gameId','slot']});
            store.createIndex('gameId','gameId',{unique:false});
          }
          if(database.objectStoreNames.contains(META)&&event.oldVersion<3)database.deleteObjectStore(META);
          if(!database.objectStoreNames.contains(META))database.createObjectStore(META,{keyPath:'gameId'});
        };
        request.onsuccess=()=>{
          const database=request.result;
          if(settled){database.close();return;}
          settled=true;database.onversionchange=()=>database.close();resolve(database);
        };
        request.onerror=()=>fail(request.error);
        request.onblocked=()=>fail(new Error('다른 탭에서 이전 브라우저 저장소를 사용 중입니다. 이전 게임 탭을 닫고 다시 시도하세요.'));
      }).catch(error=>{opening=null;throw error;});
      return opening;
    }
    function storageError(error){
      if(error?.name==='QuotaExceededError')return new Error('브라우저 저장 공간이 부족합니다. 기존 슬롯은 변경하지 않았습니다.');
      if(error?.name==='SecurityError'||error?.name==='InvalidStateError')return new Error('이 파일을 연 브라우저에서 사이트별 저장소를 사용할 수 없습니다. 브라우저 저장 권한을 확인하세요.');
      return new Error(error?.message||'브라우저 전체 저장소에 접근할 수 없습니다.');
    }
    function newEpoch(){
      if(typeof globalThis.crypto?.getRandomValues!=='function')throw new Error('브라우저가 안전한 저장 변경 토큰을 만들 수 없어 손상 슬롯 기록을 복구할 수 없습니다.');
      const bytes=new Uint8Array(16);globalThis.crypto.getRandomValues(bytes);
      return Array.from(bytes,value=>value.toString(16).padStart(2,'0')).join('');
    }
    function revisionToken(value){return `${value.epoch}:${value.revision}`;}
    function readRevision(value,allowCorrupt=false){
      if(value===undefined)return {epoch:'',revision:0};
      if(value&&value.gameId===identity.gameId&&value.version===2&&Object.keys(value).sort().join(',')==='epoch,gameId,revision,version'&&/^[0-9a-f]{32}$/.test(value.epoch)&&Number.isSafeInteger(value.revision)&&value.revision>=1)return {epoch:value.epoch,revision:value.revision};
      if(allowCorrupt)return {epoch:newEpoch(),revision:0};
      throw new Error('브라우저 슬롯 변경 기록이 손상되었습니다. 모든 슬롯을 삭제한 뒤 다시 시도하세요.');
    }
    function mutationError(){return new Error('다른 탭에서 저장 슬롯이 바뀌었습니다. 목록을 새로 고친 뒤 다시 시도하세요.');}
    function mutate(expectedRevision,operation,allowCorruptRevision=false){
      if(expectedRevision!==undefined&&(typeof expectedRevision!=='string'||!REVISION_TOKEN.test(expectedRevision)))return Promise.reject(new Error('저장 슬롯 목록을 새로 고친 뒤 다시 시도하세요.'));
      return db().then(database=>new Promise((resolve,reject)=>{
        let tx,result,error,settled=false;
        const fail=reason=>{if(settled)return;settled=true;reject(storageError(reason));};
        try{
          tx=database.transaction([STORE,META],'readwrite');
          const store=tx.objectStore(STORE),metadata=tx.objectStore(META),request=metadata.get(identity.gameId);
          request.onsuccess=()=>{
            let revision;
            try{revision=readRevision(request.result,allowCorruptRevision);}
            catch(reason){error=reason;try{tx.abort();}catch{}return;}
            if(expectedRevision!==undefined&&revisionToken(revision)!==expectedRevision){error=mutationError();try{tx.abort();}catch{}return;}
            if(revision.revision>=Number.MAX_SAFE_INTEGER){error=new Error('저장 슬롯 변경 횟수가 한도를 넘었습니다.');try{tx.abort();}catch{}return;}
            try{
              result=operation(store);
              metadata.put({gameId:identity.gameId,version:2,epoch:revision.epoch||newEpoch(),revision:revision.revision+1});
            }catch(reason){error=reason;try{tx.abort();}catch{}}
          };
          tx.onerror=()=>fail(error||tx.error);
          tx.onabort=()=>fail(error||tx.error);
          tx.oncomplete=()=>{if(settled)return;settled=true;resolve(result);};
        }catch(reason){fail(reason);}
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
        let tx,values,keys,revision,revisionReady=false,slots,failure,settled=false;
        const fail=error=>{if(settled)return;settled=true;reject(storageError(error));};
        try{
          tx=database.transaction([STORE,META],'readonly');
          const index=tx.objectStore(STORE).index('gameId'),valuesRequest=index.getAll(identity.gameId),keysRequest=index.getAllKeys(identity.gameId),revisionRequest=tx.objectStore(META).get(identity.gameId);
          const collect=()=>{
            if(!values||!keys||!revisionReady||failure)return;
            const records=new Map(),count=Math.min(values.length,keys.length);
            for(let i=0;i<count;i++){
              const raw=values[i],key=keys[i],slot=Array.isArray(key)&&key.length===2&&key[0]===identity.gameId?key[1]:raw?.slot;
              if(!Number.isSafeInteger(slot)||slot<1||slot>SLOT_COUNT)continue;
              try{
                const value=decode(raw);
                if(value.slot!==slot)throw new Error('IndexedDB key and slot value differ.');
                records.set(slot,{slot,saved:true,savedAt:value.savedAt,levelId:value.levelId,
                  compatible:value.dataVersion===identity.dataVersion&&value.contentHash===contentHash,dataVersion:value.dataVersion,
                  contentHash:value.contentHash,revision:revisionToken(revision)});
              }catch{records.set(slot,{slot,saved:false,corrupt:true,revision:revisionToken(revision)});}
            }
            slots=Object.freeze(Array.from({length:SLOT_COUNT},(_,index)=>Object.freeze(records.get(index+1)||{slot:index+1,saved:false,revision:revisionToken(revision)})));
          };
          valuesRequest.onsuccess=()=>{values=valuesRequest.result;collect();};
          keysRequest.onsuccess=()=>{keys=keysRequest.result;collect();};
          revisionRequest.onsuccess=()=>{try{revision=readRevision(revisionRequest.result);}catch(error){failure=error;}revisionReady=true;collect();};
          tx.onerror=()=>fail(tx.error);
          tx.onabort=()=>fail(tx.error);
          tx.oncomplete=()=>{
            if(settled)return;
            if(failure){fail(failure);return;}
            if(!slots){fail(new Error('저장 슬롯 목록을 읽지 못했습니다.'));return;}
            settled=true;resolve(slots);
          };
        }catch(error){fail(error);}
      }));
    }
    function loadSlot(slot,expectedRevision){
      checkSlot(slot);
      if(typeof expectedRevision!=='string'||!REVISION_TOKEN.test(expectedRevision))return Promise.reject(new Error('저장 슬롯 목록을 새로 고친 뒤 다시 시도하세요.'));
      return db().then(database=>new Promise((resolve,reject)=>{
        let tx,value,revision,settled=false;
        const fail=error=>{if(settled)return;settled=true;reject(storageError(error));};
        try{
          tx=database.transaction([STORE,META],'readonly');
          const recordRequest=tx.objectStore(STORE).get([identity.gameId,slot]),revisionRequest=tx.objectStore(META).get(identity.gameId);
          recordRequest.onsuccess=()=>{value=recordRequest.result;};
          revisionRequest.onsuccess=()=>{try{revision=readRevision(revisionRequest.result);}catch(error){fail(error);try{tx.abort();}catch{}}};
          tx.onerror=()=>fail(tx.error);
          tx.onabort=()=>fail(tx.error);
          tx.oncomplete=()=>{
            if(settled)return;
            if(expectedRevision!==undefined&&revisionToken(revision)!==expectedRevision){fail(mutationError());return;}
            try{settled=true;resolve(decode(value));}catch(error){fail(error);}
          };
        }catch(error){fail(error);}
      }));
    }
    function saveSlot(slot,input,expectedRevision){
      const record=createRecord(slot,input);
      if(typeof expectedRevision!=='string'||!REVISION_TOKEN.test(expectedRevision))return Promise.reject(new Error('저장 슬롯 목록을 새로 고친 뒤 다시 시도하세요.'));
      return mutate(expectedRevision,store=>{store.put(record);return record;});
    }
    function deleteSlot(slot,expectedRevision){
      checkSlot(slot);
      if(typeof expectedRevision!=='string'||!REVISION_TOKEN.test(expectedRevision))return Promise.reject(new Error('저장 슬롯 목록을 새로 고친 뒤 다시 시도하세요.'));
      return mutate(expectedRevision,store=>{store.delete([identity.gameId,slot]);return true;});
    }
    function clearSlots(expectedRevision){
      return mutate(expectedRevision,store=>{
        const request=store.index('gameId').openCursor(identity.gameId);
        request.onsuccess=()=>{
          const cursor=request.result;if(!cursor)return;
          cursor.delete();
          cursor.continue();
        };
        return true;
      },true).then(()=>undefined);
    }
    return Object.freeze({listSlots,loadSlot,saveSlot,deleteSlot,clearSlots});
  }
  globalThis.VibeHTMLSavegame=Object.freeze({create,maxBytes:MAX_BYTES,slotCount:SLOT_COUNT});
})();
