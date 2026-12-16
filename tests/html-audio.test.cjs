const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');

require('../web/runtime/audio.js');

function environment(){
  const listeners=new Map(),contexts=[];
  const parameter=()=>({value:0,setTargetAtTime(value){this.value=value;}});
  const document={hidden:false,addEventListener(type,handler){if(!listeners.has(type))listeners.set(type,new Set());listeners.get(type).add(handler);},
    removeEventListener(type,handler){listeners.get(type)?.delete(handler);},dispatch(type){for(const handler of listeners.get(type)||[])handler();},
    listenerCount(type){return listeners.get(type)?.size||0;}};
  class FakeAudioContext{
    constructor(){this.state='suspended';this.destination={};this.listener={positionX:parameter(),positionY:parameter(),positionZ:parameter()};this.sources=[];this.gains=[];this.panners=[];this.decoded=[];contexts.push(this);}
    resume(){this.state='running';return Promise.resolve();}
    suspend(){this.state='suspended';return Promise.resolve();}
    close(){this.state='closed';return Promise.resolve();}
    decodeAudioData(buffer){this.decoded.push(new Uint8Array(buffer));return Promise.resolve({duration:1});}
    createGain(){const node={gain:parameter(),connection:null,connect(target){this.connection=target;},disconnect(){}};this.gains.push(node);return node;}
    createPanner(){const node={positionX:parameter(),positionY:parameter(),positionZ:parameter(),connect(target){this.connection=target;},disconnect(){}};this.panners.push(node);return node;}
    createBufferSource(){const source={loop:false,stopped:false,started:false,connect(target){this.connection=target;},disconnect(){},start(){this.started=true;},stop(){this.stopped=true;}};this.sources.push(source);return source;}
  }
  return {document,contexts,AudioContext:FakeAudioContext,atob:value=>Buffer.from(value,'base64').toString('binary')};
}
const asset={id:'audio_tone',kind:'audio',audioWav:Buffer.from([1,2,3]).toString('base64')};
const playing={status:{mode:'playing'}};
const drain=()=>new Promise(resolve=>setImmediate(resolve));

function memoryStorage(){
  const values=new Map();
  return {getItem:key=>values.get(key)??null,setItem:(key,value)=>values.set(key,String(value)),removeItem:key=>values.delete(key),values};
}

test('standalone WAV playback waits for a gesture, loops, pauses with the game, and stops cleanly',async()=>{
  const env=environment(),messages=[];
  const audio=VibeRuntimeAudio.create([asset],message=>messages.push(message),env);
  assert.match(messages.at(-1),/화면을 클릭하거나 키/);
  audio.frame({...playing,audioEvents:[{seq:1,type:'play',assetId:asset.id,loop:true}]},{phase:'playing'});
  assert.equal(env.contexts.length,0,'locked playback should not create an AudioContext');
  env.document.dispatch('pointerdown');
  await drain();
  const context=env.contexts[0];
  assert.equal(context.sources.length,1);
  assert.equal(context.sources[0].started,true);
  assert.equal(context.sources[0].loop,true);
  assert.equal(context.decoded.length,1);
  assert.equal(messages.at(-1),'');

  audio.setPaused(true);
  await drain();
  assert.equal(context.state,'suspended');
  audio.setPaused(false);
  await drain();
  assert.equal(context.state,'running');
  env.document.hidden=true;env.document.dispatch('visibilitychange');
  await drain();
  assert.equal(context.state,'suspended');
  env.document.hidden=false;env.document.dispatch('visibilitychange');
  await drain();
  assert.equal(context.state,'running');

  audio.frame({...playing,audioEvents:[{seq:2,type:'stop'}]},{phase:'playing'});
  assert.equal(context.sources[0].stopped,true);
  audio.close();
  assert.equal(context.state,'closed');
  assert.equal(env.document.listenerCount('pointerdown'),0);
  assert.equal(env.document.listenerCount('keydown'),0);
  assert.equal(env.document.listenerCount('visibilitychange'),0);
});

test('standalone WAV playback caps voices at eight and drops events after a stop boundary',async()=>{
  const env=environment(),audio=VibeRuntimeAudio.create([asset],()=>{},env);
  audio.frame({...playing,audioEvents:[{seq:1,type:'play',assetId:asset.id,loop:true},{seq:2,type:'stop'}]},{phase:'playing'});
  env.document.dispatch('keydown');
  await drain();
  const context=env.contexts[0];
  assert.equal(context.sources.length,0,'stop should clear locked queued playback');

  audio.frame({...playing,audioEvents:Array.from({length:9},(_,i)=>({seq:i+3,type:'play',assetId:asset.id,loop:false}))},{phase:'playing'});
  await drain();
  assert.equal(context.sources.length,9);
  assert.equal(context.sources[0].stopped,true,'the oldest voice is evicted at the eight-voice limit');
  assert.equal(context.sources.slice(1).every(source=>source.started&&!source.stopped),true);
  assert.equal(VibeRuntimeAudio.maxVoices,8);
  assert.equal(VibeRuntimeAudio.maxPending,32);
  audio.close();
});

test('HTML mixer persists per-game music/effects volumes and spatial effects follow actor and listener poses',async()=>{
  const env=environment(),storage=memoryStorage(),key='test-game';env.localStorage=storage;
  storage.setItem('vibereal.audio.v1.'+key,JSON.stringify({version:1,music:55,effects:70}));
  const audio=VibeRuntimeAudio.create([asset],()=>{},env,key);
  assert.deepEqual(audio.settings(),{music:55,effects:70});
  const frame={...playing,camera:{focus:[2,0,0]},poses:[{id:'speaker',p:[9,0,0]}],audioEvents:[
    {seq:1,type:'play',assetId:asset.id,bus:'effects',sourceActorId:'speaker'},
    {seq:2,type:'play',assetId:asset.id,bus:'music',sourceActorId:'speaker',loop:true}
  ]};
  audio.frame(frame,{phase:'playing'});env.document.dispatch('pointerdown');await drain();
  const context=env.contexts[0];
  assert.equal(context.sources.length,2);
  assert.equal(context.panners.length,1,'music remains non-spatial and the sourced effect is spatial');
  assert.equal(context.panners[0].distanceModel,'linear');
  assert.equal(context.panners[0].maxDistance,VibeRuntimeAudio.maxDistance);
  assert.equal(context.panners[0].positionX.value,9);
  assert.equal(context.listener.positionX.value,2);
  assert.equal(context.gains[0].gain.value,.7);
  assert.equal(context.gains[1].gain.value,.55);
  assert.equal(context.sources[0].connection,context.panners[0]);
  assert.equal(context.sources[1].connection,context.gains[1]);

  const changed=audio.setVolume('effects',30);
  assert.deepEqual(changed.settings,{music:55,effects:30});
  assert.equal(changed.saved,true);
  assert.equal(context.gains[0].gain.value,.3,'active voice gain changes immediately');
  audio.frame({...playing,camera:{focus:[4,0,0]},poses:[{id:'speaker',p:[12,0,0]}]},{phase:'playing'});
  assert.equal(context.panners[0].positionX.value,12);
  assert.equal(context.listener.positionX.value,4);
  const saved=JSON.parse(storage.getItem('vibereal.audio.v1.'+key));
  assert.deepEqual(saved,{version:1,music:55,effects:30});

  const other=VibeRuntimeAudio.create([asset],()=>{},env,'other-game');
  assert.deepEqual(other.settings(),{music:100,effects:100},'another game starts with independent defaults');
  other.close();audio.close();
});

test('invalid saved mixer settings fall back to safe defaults and inaccessible storage does not block playback',()=>{
  const env=environment();env.localStorage={getItem(){return '{bad';},setItem(){throw new Error('storage denied');}};
  const audio=VibeRuntimeAudio.create([asset],()=>{},env,'game');
  assert.deepEqual(audio.settings(),{music:100,effects:100});
  const result=audio.setVolume('music',40);
  assert.equal(result.saved,false);
  assert.deepEqual(result.settings,{music:40,effects:100});
  assert.throws(()=>audio.setVolume('ambient',50),/버스/);
  audio.close();
});

test('runtime accepts the legacy in-memory audioWAV alias as well as canonical project audioWav',()=>{
  const env=environment();
  const legacy=VibeRuntimeAudio.create([{id:asset.id,kind:'audio',audioWAV:asset.audioWav}],()=>{},env);
  assert.equal(legacy.hasAssets,true);
  legacy.close();
  const canonical=VibeRuntimeAudio.create([asset],()=>{},env);
  assert.equal(canonical.hasAssets,true);
  canonical.close();
});

test('standalone player exposes saved music and effects sliders when the project has WAV audio',()=>{
  const template=fs.readFileSync('web/player.tmpl','utf8');
  assert.equal((template.match(/@@AUDIO_ASSETS@@\n@@SCENE_FORMAT@@/g)||[]).length,2,'the player and worker must load the WAV parser before scene validation');
  assert.match(template,/id="audio-mixer-settings"/);
  assert.match(template,/id="music-volume"/);
  assert.match(template,/id="effects-volume"/);
  assert.match(template,/browserAudio\.setVolume\(bus,Number\(input\.value\)\)/);
  assert.match(template,/browserAudio\.resetSettings\(\)/);
  assert.match(template,/id="player-camera-mode"/);
  assert.match(template,/cameraMode:inputSettings\.cameraMode/);
  assert.match(template,/playerCameraSettings:true/);
  assert.match(template,/inputSettings\.mount\(game\.setInputBindings,game\.setGamepadInput,game\.setCameraMode\)/);
  assert.match(template,/globalThis,identity\)/);
});

test('multi-level HTML keeps WAV assets referenced by rules, local functions, and state machines',()=>{
  let startedScene=null;
  const components={
    projectFunctions:()=>[],
    objectHasRole:()=>false,
    walkActions(logic,visit){
      function block(actions=[]){for(const action of actions){visit(action);if(action.type==='if'){block(action.then);block(action.else);}if(action.type==='forEach')block(action.actions);}}
      for(const rule of logic?.rules||[])block(rule.actions);
      for(const fn of logic?.functions||[])block(fn.actions);
      for(const machine of logic?.stateMachines||[]){for(const state of machine.states||[]){block(state.onEnter);block(state.onExit);}for(const transition of machine.transitions||[])block(transition.actions);}
    }
  };
  const engine={validate(){},mount(_container,scene){startedScene=scene;return {dispose(){}};}};
  const context={VibeComponents:components,VibeEngine:engine,window:{VibeComponents:components,VibeEngine:engine}};
  vm.createContext(context);
  vm.runInContext(fs.readFileSync('web/runtime/levels.js','utf8'),context);
  const project={
    version:13,startLevelId:'village',projectFunctions:[],prefabs:[],
    assets:[asset,{id:'audio_function',kind:'audio',audioWav:asset.audioWav},{id:'audio_state',kind:'audio',audioWav:asset.audioWav},
      {id:'audio_unused',kind:'audio',audioWav:asset.audioWav},{id:'mesh_used',kind:'mesh',model:{vertices:[],indices:[]}}],
    levels:[
      {id:'village',scene:{version:13,name:'마을',objects:[{id:'rock',assetId:'mesh_used'}],logic:{
        rules:[{actions:[{type:'playAudio',audioAssetId:asset.id}]}],
        functions:[{actions:[{type:'playAudio',audioAssetId:'audio_function'}]}],
        stateMachines:[{states:[{onEnter:[{type:'playAudio',audioAssetId:'audio_state'}]}]}]
      }}},
      {id:'vault',scene:{version:13,name:'금고',objects:[],logic:{rules:[],functions:[{actions:[{type:'playAudio',audioAssetId:'audio_unused'}]}],stateMachines:[]}}}
    ]
  };
  context.window.VibeLevels.mount({},project,{});
  assert.deepEqual(Array.from(startedScene.assets,entry=>entry.id),['audio_tone','audio_function','audio_state','mesh_used']);
});
