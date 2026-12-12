/* Play bounded project WAV events in the standalone browser player. */
(() => {
  'use strict';

  const maxVoices=8,maxPending=32,maxDistance=24,defaultVolume=100;
  const buses=new Set(['music','effects']);

  function create(assets=[],onStatus=()=>{},environment=globalThis,settingsKey=''){
    if(!Array.isArray(assets)||typeof onStatus!=='function')throw new Error('브라우저 오디오 설정을 확인하세요.');
    // Project JSON uses audioWav; accept the older in-memory alias too.
    const audioWAV=asset=>typeof asset?.audioWav==='string'?asset.audioWav:asset?.audioWAV;
    const audioAssets=new Map(assets.filter(asset=>asset?.kind==='audio'&&typeof asset.id==='string'&&typeof audioWAV(asset)==='string').map(asset=>[asset.id,audioWAV(asset)]));
    const AudioContext=environment.AudioContext||environment.webkitAudioContext;
    const document=environment.document;
    let storage=null;try{storage=environment.localStorage;}catch{}
    let context=null,unlocked=false,disposed=false,uiPaused=false,generation=0;
    const pending=[],voices=[],decoded=new Map();
    const mixer={music:defaultVolume,effects:defaultVolume};

    function status(message){try{onStatus(message);}catch{}}
    function normalizedVolume(value){return Number.isFinite(value)?Math.max(0,Math.min(100,Math.round(value))):null;}
    function restoreSettings(){
      if(!settingsKey||!storage)return;
      try{
        const saved=JSON.parse(storage.getItem('vibereal.audio.v1.'+settingsKey)||'null');
        if(!saved||saved.version!==1||!Number.isInteger(saved.music)||saved.music<0||saved.music>100||!Number.isInteger(saved.effects)||saved.effects<0||saved.effects>100)return;
        mixer.music=saved.music;mixer.effects=saved.effects;
      }catch{}
    }
    function persistSettings(){
      if(!settingsKey||!storage)return false;
      try{storage.setItem('vibereal.audio.v1.'+settingsKey,JSON.stringify({version:1,music:mixer.music,effects:mixer.effects}));return true;}catch{return false;}
    }
    restoreSettings();
    function suspended(){return uiPaused||!!document?.hidden;}
    function setParam(target,key,value){
      const param=target?.[key];
      if(param&&typeof param.setTargetAtTime==='function')param.setTargetAtTime(value,context?.currentTime||0,.04);
      else if(param&&typeof param==='object')param.value=value;
    }
    function setPosition(target,position){
      if(!Array.isArray(position)||position.length!==3||position.some(value=>!Number.isFinite(value)))return;
      if(target?.positionX!==undefined){setParam(target,'positionX',position[0]);setParam(target,'positionY',position[1]);setParam(target,'positionZ',position[2]);}
      else if(typeof target?.setPosition==='function')target.setPosition(...position);
    }
    function posePosition(snapshot,id){
      if(typeof id!=='string'||!Array.isArray(snapshot?.poses))return null;
      const pose=snapshot.poses.find(item=>item?.id===id),position=pose?.p;
      return Array.isArray(position)&&position.length===3&&position.every(Number.isFinite)?position:null;
    }
    function listenerPosition(snapshot){
      const focus=snapshot?.camera?.focus;
      if(Array.isArray(focus)&&focus.length===3&&focus.every(Number.isFinite))return focus;
      const actorID=snapshot?.camera?.controller?.actorId;
      return posePosition(snapshot,actorID)||[0,0,0];
    }
    function snapshotSourcePosition(event,snapshot){return posePosition(snapshot,event.sourceActorId);}
    function spatialize(entry,snapshot){
      if(!entry.panner)return;
      setPosition(context.listener,listenerPosition(snapshot));
      const position=posePosition(snapshot,entry.sourceActorId);
      if(position){entry.position=position.slice();setPosition(entry.panner,entry.position);}
    }
    function updateSpatial(snapshot){
      if(!context||!snapshot)return;
      const listener=listenerPosition(snapshot);setPosition(context.listener,listener);
      for(const entry of voices)spatialize(entry,snapshot);
    }
    function setBusVolume(bus,value){
      if(!buses.has(bus))throw new Error('오디오 버스를 확인하세요.');
      const volume=normalizedVolume(value);if(volume===null)throw new Error('오디오 음량은 0~100이어야 합니다.');
      mixer[bus]=volume;
      for(const entry of voices)if(entry.bus===bus)setParam(entry.gain,'gain',volume/100);
      return Object.freeze({settings:Object.freeze({music:mixer.music,effects:mixer.effects}),saved:persistSettings()});
    }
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
      removeVoice(entry);entry.source.onended=null;
      try{entry.source.stop();}catch{}
      for(const node of [entry.panner,entry.gain])try{node?.disconnect();}catch{}
      try{entry.source.disconnect();}catch{}
    }
    function stop(){
      generation++;pending.length=0;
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
      decoded.set(id,result);result.catch(()=>decoded.delete(id));
      return result;
    }
    async function play(event,token=generation){
      try{
        const buffer=await bufferFor(event.assetId);
        if(disposed||token!==generation)return;
        if(suspended()||context.state!=='running'){enqueue(event);return;}
        if(voices.length>=maxVoices)stopEntry(voices[0]);
        const source=context.createBufferSource(),gain=context.createGain(),bus=buses.has(event.bus)?event.bus:'effects';
        gain.gain.value=mixer[bus]/100;gain.connect(context.destination);
        const initialPosition=snapshotSourcePosition(event,lastSnapshot),spatial=bus==='effects'&&initialPosition&&typeof context.createPanner==='function';
        let panner=null;
        if(spatial){
          panner=context.createPanner();panner.panningModel='HRTF';panner.distanceModel='linear';panner.refDistance=1;panner.maxDistance=maxDistance;panner.rolloffFactor=1;
          setPosition(panner,initialPosition);panner.connect(gain);setPosition(context.listener,listenerPosition(lastSnapshot));
        }
        source.buffer=buffer;source.loop=event.loop===true;source.connect(panner||gain);
        const entry={source,gain,panner,bus,...(spatial?{sourceActorId:event.sourceActorId,position:initialPosition.slice()}:{})};
        voices.push(entry);source.onended=()=>{removeVoice(entry);try{panner?.disconnect();gain.disconnect();source.disconnect();}catch{}};source.start(0);
      }catch{if(!disposed)status('WAV 오디오를 재생하지 못했습니다. 파일 형식이나 브라우저 지원을 확인하세요.');}
    }
    function enqueue(event){
      if(event.type==='stop'){stop();return;}
      if(!AudioContext)return;
      if(event.type!=='play'||typeof event.assetId!=='string'||!audioAssets.has(event.assetId)){
        status('재생할 WAV 오디오 에셋을 찾을 수 없습니다.');return;
      }
      const normalized={type:'play',assetId:event.assetId,loop:event.loop===true,bus:buses.has(event.bus)?event.bus:'effects',...(typeof event.sourceActorId==='string'?{sourceActorId:event.sourceActorId}:{})};
      if(unlocked&&context?.state==='running'&&!suspended()){void play(normalized);return;}
      if(normalized.loop){const old=pending.findIndex(item=>item.loop&&item.assetId===normalized.assetId);if(old>=0)pending.splice(old,1);}
      if(pending.length>=maxPending)pending.shift();pending.push(normalized);
    }
    async function unlock(){
      if(disposed||unlocked||!AudioContext)return;
      try{
        if(!context)context=new AudioContext();
        await context.resume();
        if(disposed||context.state!=='running')return;
        unlocked=true;status('');syncPause();
      }catch{status('소리를 켜지 못했습니다. 화면을 한 번 더 클릭하거나 키를 눌러 보세요.');}
    }
    function activate(){void unlock();}
    function visibilityChanged(){syncPause();}
    let lastSnapshot=null;

    if(audioAssets.size){
      if(!AudioContext)status('이 브라우저는 게임 WAV 오디오 출력을 지원하지 않습니다.');
      else{
        status('WAV 오디오를 켜려면 화면을 클릭하거나 키를 누르세요.');
        document?.addEventListener('pointerdown',activate,true);document?.addEventListener('keydown',activate,true);
        document?.addEventListener('visibilitychange',visibilityChanged);
      }
    }

    function frame(snapshot,ui){
      if(disposed||!snapshot)return;
      lastSnapshot=snapshot;updateSpatial(snapshot);uiPaused=ui?.phase==='paused'||ui?.phase==='title';
      for(const event of Array.isArray(snapshot.audioEvents)?snapshot.audioEvents:[])enqueue(event);
      const mode=snapshot.status?.mode;
      if(snapshot.portal||mode==='won'||mode==='lost'){stop();return;}
      syncPause();
    }
    function setPaused(value){if(disposed)return;uiPaused=value===true;syncPause();}
    function close(){
      if(disposed)return;
      disposed=true;stop();
      document?.removeEventListener('pointerdown',activate,true);document?.removeEventListener('keydown',activate,true);
      document?.removeEventListener('visibilitychange',visibilityChanged);
      if(context)context.close().catch(()=>{});
    }
    function settings(){return Object.freeze({music:mixer.music,effects:mixer.effects});}
    return Object.freeze({frame,setPaused,stop,close,settings,setVolume:setBusVolume,resetSettings(){
      const music=setBusVolume('music',defaultVolume),effects=setBusVolume('effects',defaultVolume);
      return Object.freeze({settings:effects.settings,saved:music.saved&&effects.saved});
    },hasAssets:audioAssets.size>0});
  }

  globalThis.VibeRuntimeAudio={create,maxVoices,maxPending,maxDistance};
})();
