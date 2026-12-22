/* The viewport owns input and rendering. Each transport owns one play session. */
(() => {
  'use strict';

  async function post(path, body, options = {}) {
    const response = await fetch('/api/runtime/' + path, {
      method:'POST', headers:{'Content-Type':'application/json'},
      body:JSON.stringify(body), ...options
    });
    const data = await response.json();
    if (!response.ok) throw new Error(data.error || '엔진과 통신할 수 없습니다.');
    return data;
  }

  function desktop({scene, colliders, projectFunctions=[], projectVersion=13}, onFrame, onError) {
    let id = '', events = null, closed = false;
    let queuedInput = null, sending = false, inputSeq = 0, frameSeq = 0;
    const startRequest = new AbortController(), inputs = new AbortController();
    const startTimeout = setTimeout(() => startRequest.abort(), 15000);
    const endpoint = name => name + '?id=' + encodeURIComponent(id);

    function stopProcess() {
      if (id) post(endpoint('stop'), {}, {keepalive:true}).catch(() => {});
    }
    function close() {
      if (closed) return;
      closed = true;
      inputs.abort();
      events?.close();
      stopProcess();
      // An in-flight start may already have created a process. Its reply carries
      // the ID that we need to stop it even after a new play session has begun.
    }
    function fail(error) {
      if (closed) return;
      close();
      onError(error instanceof Error ? error : new Error('엔진 연결이 끊어졌습니다.'));
    }
    async function flush() {
      if (!id || sending || closed) return;
      sending = true;
      try {
        while (queuedInput && !closed) {
          const input = queuedInput;
          queuedInput = null;
          await post(endpoint('input'), input, {signal:inputs.signal});
        }
      } catch (error) { fail(error); }
      finally { sending = false; }
    }
    post('start', {version:1,authoringProjectVersion:projectVersion,scene,colliders,projectFunctions}, {signal:startRequest.signal}).then(result => {
      if (result.version !== 1 || !result.id) throw new Error('호환되지 않는 엔진 연결입니다.');
      id = result.id;
      if (closed) { stopProcess(); return; }
      events = new EventSource('/api/runtime/' + endpoint('events'));
      events.onmessage = event => {
        if (closed) return;
        try {
          const packet = JSON.parse(event.data);
          if (packet.version !== 1) throw new Error('호환되지 않는 엔진 응답입니다.');
          if (packet.type === 'error') throw new Error(packet.message || '엔진이 중단되었습니다.');
          if (packet.type !== 'frame' || !Number.isSafeInteger(packet.seq) || !packet.frame)
            throw new Error('엔진에서 장면 상태를 읽을 수 없습니다.');
          if (packet.seq <= frameSeq) return;
          frameSeq = packet.seq;
          onFrame(packet.frame);
        } catch (error) { fail(error); }
      };
      events.onerror = () => fail(new Error('엔진 연결이 끊어졌습니다.'));
      flush();
    }).catch(error => fail(error.name === 'AbortError' ? new Error('엔진 시작 시간이 초과되었습니다.') : error))
      .finally(() => clearTimeout(startTimeout));
    return {
      input(state) {
        queuedInput = {...state, seq:++inputSeq};
        flush();
      },
      close
    };
  }

  function standalone({scene, colliders, projectFunctions=[], projectVersion=10, authoringProjectVersion=13, gameUI=null, uiViewport=null, actorSession=null, levelId=null, runtimeLevel=null,
    savegameBasis=null,checkpointPortalCatalog=null,checkpoint=null}, onFrame, onError, onUIReceipt=()=>{}) {
    const source = document.getElementById('simulation-worker').textContent;
    const url = URL.createObjectURL(new Blob([source], {type:'text/javascript'}));
    let worker;
    try { worker = new Worker(url); }
    finally { URL.revokeObjectURL(url); }
    let closed = false,nextRequestId=0;
    const progressRequests=new Map();
    function close() {
      if (closed) return;
      closed = true;
      worker.terminate();
      for(const {reject} of progressRequests.values())reject(new Error('게임 세션이 종료되었습니다.'));
      progressRequests.clear();
    }
    function fail(message) {
      if (closed) return;
      close();
      onError(new Error(message || '게임 작업자를 시작할 수 없습니다.'));
    }
    worker.onerror = event => fail(event.message);
    worker.onmessageerror = () => fail('게임 상태를 읽을 수 없습니다.');
    worker.onmessage = ({data}) => {
      if (closed) return;
      if (data.type === 'error') { fail(data.message); return; }
      if(data.type==='captureProgressVisitResult'){
        const request=progressRequests.get(data.requestId);
        if(!request)return;
        progressRequests.delete(data.requestId);
        if(data.error)request.reject(new Error(data.error));else request.resolve(data.visit);
        return;
      }
      if(data.type==='captureWorldCheckpointResult'){
        const request=progressRequests.get(data.requestId);
        if(!request)return;
        progressRequests.delete(data.requestId);
        if(data.error)request.reject(new Error(data.error));else request.resolve(data.result);
        return;
      }
      try {
        onFrame(data.frame,data.ui||null);
        if(data.type==='uiReceipt')onUIReceipt(data.receipt);
        worker.postMessage({type:'ack'});
      } catch (error) { fail(error.message); }
    };
    try { worker.postMessage({type:'start', scene, colliders, projectFunctions, projectVersion,authoringProjectVersion,
      ...(actorSession&&levelId?{actorSession,levelId}:{}),
      ...(runtimeLevel?{runtimeLevel}:{}),
      ...(savegameBasis?{savegameBasis,checkpointPortalCatalog}:{}),
      ...(checkpoint?{checkpoint}:{}),
      ...(gameUI?{gameUI,uiViewport}: {})}); }
    catch (error) { close(); throw error; }
    return {
      input:state => worker.postMessage({type:'input',state}),
      uiCommand:command=>{if(!closed&&gameUI)worker.postMessage({type:'uiCommand',command});},
      uiViewport:viewport=>{if(!closed&&gameUI)worker.postMessage({type:'uiViewport',viewport});},
      captureProgressVisit(){
        if(closed)return Promise.reject(new Error('게임 세션이 종료되었습니다.'));
        const requestId=++nextRequestId;
        return new Promise((resolve,reject)=>{
          progressRequests.set(requestId,{resolve,reject});
          try{worker.postMessage({type:'captureProgressVisit',requestId});}
          catch(error){progressRequests.delete(requestId);reject(error);}
        });
      },
      captureWorldCheckpoint(identityLevels=[]){
        if(closed)return Promise.reject(new Error('게임 세션이 종료되었습니다.'));
        const requestId=++nextRequestId;
        return new Promise((resolve,reject)=>{
          progressRequests.set(requestId,{resolve,reject});
          try{worker.postMessage({type:'captureWorldCheckpoint',requestId,identityLevels});}
          catch(error){progressRequests.delete(requestId);reject(error);}
        });
      },
      close
    };
  }

  window.VibeRuntime = {desktop, standalone};
})();
