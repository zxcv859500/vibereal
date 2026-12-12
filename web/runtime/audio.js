/* Play bounded project WAV events in the standalone browser player. */
(() => {
  'use strict';

  const maxVoices=8,maxPending=32;

  function create(assets=[],onStatus=()=>{},environment=globalThis){
    if(!Array.isArray(assets)||typeof onStatus!=='function')throw new Error('브라우저 오디오 설정을 확인하세요.');
    const audioAssets=new Map(assets.filter(asset=>asset?.kind==='audio'&&typeof asset.id==='string'&&typeof asset.audioWAV==='string').map(asset=>[asset.id,asset.audioWAV]));
    const AudioContext=environment.AudioContext||environment.webkitAudioContext;
    const document=environment.document;
    let context=null,unlocked=false,disposed=false,uiPaused=false,generation=0;
    const pending=[],voices=[],decoded=new Map();

    function status(message){try{onStatus(message);}catch{}}
    function suspended(){return uiPaused||!!document?.hidden;}
    function flushPending(){
      if(!unlocked||context?.state!=='running'||suspended())return;
      for(const event of pending.splice(0))void play(event);
    }
    function syncPause(){
      if(!context||!unlocked)return;
      if(suspended()){
        if(context.state==='running')context.suspend().catch(()=>{});
      }else if(context.state==='suspended')context.resume().then(flushPending).catch(()=>status('WAV 오디오를 다시 시작하지 못했습니다.'));
      else flushPending();
    }
    function removeVoice(entry){const index=voices.indexOf(entry);if(index>=0)voices.splice(index,1);}
    function stopEntry(entry){
      removeVoice(entry);
      entry.source.onended=null;
      try{entry.source.stop();}catch{}
      try{entry.source.disconnect();}catch{}
    }
    function stop(){
      generation++;
      pending.length=0;
      for(const entry of [...voices])stopEntry(entry);
    }
    function bufferFor(id){
      if(decoded.has(id))return decoded.get(id);
      const encoded=audioAssets.get(id);
      if(!encoded)throw new Error('재생할 WAV 오디오 에셋을 찾을 수 없습니다.');
      const binary=environment.atob(encoded),bytes=new Uint8Array(binary.length);
      for(let i=0;i<binary.length;i++)bytes[i]=binary.charCodeAt(i);
      const buffer=bytes.buffer.slice(bytes.byteOffset,bytes.byteOffset+bytes.byteLength);
      const result=context.decodeAudioData(buffer);
      decoded.set(id,result);
      result.catch(()=>decoded.delete(id));
      return result;
    }
    async function play(event,token=generation){
      try{
        const buffer=await bufferFor(event.assetId);
        if(disposed||token!==generation)return;
        if(suspended()||context.state!=='running'){enqueue(event);return;}
        if(voices.length>=maxVoices)stopEntry(voices[0]);
        const source=context.createBufferSource();
        source.buffer=buffer;source.loop=event.loop===true;source.connect(context.destination);
        const entry={source};voices.push(entry);
        source.onended=()=>{removeVoice(entry);try{source.disconnect();}catch{}};
        source.start(0);
      }catch{if(!disposed)status('WAV 오디오를 재생하지 못했습니다. 파일 형식이나 브라우저 지원을 확인하세요.');}
    }
    function enqueue(event){
      if(event.type==='stop'){stop();return;}
      if(!AudioContext)return;
      if(event.type!=='play'||typeof event.assetId!=='string'||!audioAssets.has(event.assetId)){
        status('재생할 WAV 오디오 에셋을 찾을 수 없습니다.');return;
      }
      if(unlocked&&context?.state==='running'&&!suspended()){void play(event);return;}
      if(event.loop){
        const old=pending.findIndex(item=>item.loop&&item.assetId===event.assetId);
        if(old>=0)pending.splice(old,1);
      }
      if(pending.length>=maxPending)pending.shift();
      pending.push({type:'play',assetId:event.assetId,loop:event.loop===true});
    }
    async function unlock(){
      if(disposed||unlocked||!AudioContext)return;
      try{
        if(!context)context=new AudioContext();
        await context.resume();
        if(disposed||context.state!=='running')return;
        unlocked=true;
        status('');
        syncPause();
      }catch{status('소리를 켜지 못했습니다. 화면을 한 번 더 클릭하거나 키를 눌러 보세요.');}
    }
    function activate(){void unlock();}
    function visibilityChanged(){syncPause();}

    if(audioAssets.size){
      if(!AudioContext)status('이 브라우저는 게임 WAV 오디오 출력을 지원하지 않습니다.');
      else{
        status('WAV 오디오를 켜려면 화면을 클릭하거나 키를 누르세요.');
        document?.addEventListener('pointerdown',activate,true);
        document?.addEventListener('keydown',activate,true);
        document?.addEventListener('visibilitychange',visibilityChanged);
      }
    }

    function frame(snapshot,ui){
      if(disposed||!snapshot)return;
      uiPaused=ui?.phase==='paused'||ui?.phase==='title';
      for(const event of Array.isArray(snapshot.audioEvents)?snapshot.audioEvents:[])enqueue(event);
      const mode=snapshot.status?.mode;
      if(snapshot.portal||mode==='won'||mode==='lost'){stop();return;}
      syncPause();
    }
    function setPaused(value){
      if(disposed)return;
      uiPaused=value===true;
      syncPause();
    }
    function close(){
      if(disposed)return;
      disposed=true;stop();
      document?.removeEventListener('pointerdown',activate,true);
      document?.removeEventListener('keydown',activate,true);
      document?.removeEventListener('visibilitychange',visibilityChanged);
      if(context)context.close().catch(()=>{});
    }
    return Object.freeze({frame,setPaused,stop,close});
  }

  globalThis.VibeRuntimeAudio={create,maxVoices,maxPending};
})();
