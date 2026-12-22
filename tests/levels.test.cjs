const test=require('node:test');
const assert=require('node:assert/strict');
const three=require('../web/vendor/three.min.js');
global.window=globalThis;
window.THREE=three;window.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/value_types','scene/components','scene/format','scene/runtime_programs','render/art','runtime/behavior','physics'])require('../web/'+name+'.js');
globalThis.VibePhysics=window.VibePhysics;
globalThis.VibeEngine=window.VibeEngine;
require('../web/runtime/simulation.js');
require('../web/engine.js');
require('../web/runtime/levels.js');

function level(id,target,seconds=0) {
  return {id,scene:{version:5,name:'레벨 '+id,theme:'grove',goal:0,speed:4,
    objects:[{id:'hero',type:'entity',name:'주인공',x:0,y:0,z:0,scale:1,components:{render:{shape:'player'},controller:{speed:4,jump:7.35}}}],
    rules:{mode:'custom',seconds:60},logic:{version:1,variables:[],rules:target?[{
      id:'travel',name:'다음 레벨',event:seconds?{type:'timer',seconds}:{type:'start'},conditions:[],
      actions:[{type:'portal',levelId:target}],once:false}]:[]}}};
}
const project=levels=>({version:5,name:'전환 검사',startLevelId:levels[0].id,assets:[],levels});

// Use the HTML coordinator, real viewport and authoritative physics/behavior runtime.
// Only DOM/GPU and the worker transport are replaced so the test needs no browser.
function mount(data,{loadDelay=0,progressStore=null,playerCameraSettings=false}={}) {
  const originalPerformance=global.performance;
  let now=0,active,status,sessions=0;
  const errors=[],frames=[],levels=[];
  global.performance={now:()=>now};
  const events={addEventListener(){},removeEventListener(){}};
  const canvas={...events,style:{},setAttribute(){},focus(){},remove(){}};
  three.WebGLRenderer=class {
    constructor(){this.domElement=canvas;this.shadowMap={};}
    setPixelRatio(){}setSize(){}setClearColor(){}dispose(){}render(){}
  };
  Object.assign(window,events);
  global.document={...events,
    createElement:()=>({...canvas,style:{},getContext:()=>null}),
    createElementNS:()=>({...events,style:{},classList:{add(){}},setAttribute(){},replaceChildren(){},append(){},setPointerCapture(){},remove(){}})
  };
  global.Element=class {};
  global.ResizeObserver=class {observe(){}disconnect(){}};
  global.requestAnimationFrame=()=>1;
  global.cancelAnimationFrame=()=>{};
  global.getComputedStyle=()=>({position:'relative'});
  const game=window.VibeLevels.mount({clientWidth:840,clientHeight:520,appendChild(){}},data,{
    progressStore,...(playerCameraSettings?{cameraMode:'follow',playerCameraSettings:true}:{}),onStatus:value=>{status=value;},onRuntimeError:message=>errors.push(message),onLevel:name=>levels.push(name),
    connectRuntime({scene,colliders,projectFunctions,projectVersion},emit){
      // A broken guard must fail the test instead of keeping the microtask queue alive.
      if(++sessions>100)throw new Error('test transition ceiling');
      now+=loadDelay;
      if(projectVersion>=13&&scene.logic?.version>=8){
        const compiled=VibeRuntimePrograms.validate({version:2,logic:{...scene.logic,version:7},projectFunctions,programs:[]},scene.objects,[]);
        scene={...scene,logic:compiled.logic};projectFunctions=compiled.projectFunctions;
      }
      const runtime=VibeSimulation.create(scene,colliders,projectFunctions);
      const record={runtime,emit(){const frame=runtime.snapshot();frames.push(frame);emit(frame);}};
      active=record;record.emit();
      return {input:runtime.input,captureProgressVisit:runtime.captureProgressVisit,close(){if(active===record)active=null;}};
    }
  });
  const flush=()=>new Promise(resolve=>setImmediate(resolve));
  return {errors,frames,levels,get sessions(){return sessions;},get status(){return status;},
    input:value=>active?.runtime.input(value),
    async restart(){game.restart();await flush();},
    savedProgress:()=>game.savedProgress(),
    saveManual:slot=>game.saveProgressSlot(slot),
    savedSlots:()=>game.savedSlots(),
    continueManual:slot=>game.continueSavedSlot(slot),
    deleteManual:slot=>game.deleteSavedSlot(slot),
    async continueSaved(){game.continueSaved();await flush();},
    async advance(seconds){
      for(let elapsed=0;elapsed<seconds-1e-9;){
        const dt=Math.min(.05,seconds-elapsed);elapsed+=dt;now+=dt*1000;
        if(active){active.runtime.advance(dt);active.emit();}
        await flush();
      }
    },setWallTime:value=>{now=value;},setInteractionCode:code=>game.setInteractionCode(code),setInputBindings:value=>game.setInputBindings(value),setGamepadInput:value=>game.setGamepadInput(value),setCameraMode:value=>game.setCameraMode(value),dispose(){game.dispose();global.performance=originalPerformance;}
  };
}

test('HTML format13 runtime keeps authored component support in complete-level validation',()=>{
  const data=project([level('a',null)]);
  data.version=13;
  data.projectFunctions=[];
  data.authoringProjectVersion=17;
  data.levels[0].scene.objects.push({id:'exit_gate',type:'entity',name:'출구',x:1,y:0,z:0,scale:1,components:{gameplay:{role:'exit'}}});
  const originalMount=window.VibeEngine.mount;
  let mountedOptions;
  window.VibeEngine.mount=(container,scene,options)=>{
    mountedOptions=options;
    return originalMount(container,scene,options);
  };
  let h;
  try{
    h=mount(data);
    assert.equal(h.errors.length,0);
    assert.equal(mountedOptions.projectVersion,13,'the simulation worker must keep the runtime version');
    assert.equal(mountedOptions.authoring.projectVersion,17,'scene validation must retain gameplay component support');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const current={...data,authoringProjectVersion:33};
  let currentOptions;
  window.VibeEngine.mount=(container,scene,options)=>{currentOptions=options;return originalMount(container,scene,options);};
  try{
    h=mount(current);
    assert.equal(h.errors.length,0);
    assert.equal(currentOptions.authoring.projectVersion,33,'format-33 animation fields remain available in standalone validation');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const navigation={...data,authoringProjectVersion:34};
  let navigationOptions;
  window.VibeEngine.mount=(container,scene,options)=>{navigationOptions=options;return originalMount(container,scene,options);};
  try{
    h=mount(navigation);
    assert.equal(h.errors.length,0);
    assert.equal(navigationOptions.authoring.projectVersion,34,'format-34 navigation fields remain available in standalone validation');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const tags={...data,authoringProjectVersion:35};
  let tagsOptions;
  window.VibeEngine.mount=(container,scene,options)=>{tagsOptions=options;return originalMount(container,scene,options);};
  try{
    h=mount(tags);
    assert.equal(h.errors.length,0);
    assert.equal(tagsOptions.authoring.projectVersion,35,'format-35 asset metadata remains available in standalone validation');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const provenance={...data,authoringProjectVersion:36};
  let provenanceOptions;
  window.VibeEngine.mount=(container,scene,options)=>{provenanceOptions=options;return originalMount(container,scene,options);};
  try{
    h=mount(provenance);
    assert.equal(h.errors.length,0);
    assert.equal(provenanceOptions.authoring.projectVersion,36,'format-36 asset provenance remains available in standalone validation');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const hinges=structuredClone(data);hinges.authoringProjectVersion=37;
  hinges.levels[0].scene.objects.push(
    {id:'door',type:'entity',name:'door',x:0,y:2,z:0,scale:1,components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]},hinge:{connectedTo:'frame',anchor:[.5,0,0],connectedAnchor:[-.5,0,0],axis:[0,1,0],connectedAxis:[0,1,0],lowerLimit:-35,upperLimit:80,maxForce:2000,collideConnected:false}}},
    {id:'frame',type:'entity',name:'frame',x:1,y:2,z:0,scale:1,components:{collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]}}}
  );
  let hingeOptions;
  window.VibeEngine.mount=(container,scene,options)=>{hingeOptions=options;return originalMount(container,scene,options);};
  try{
    h=mount(hinges);
    assert.equal(h.errors.length,0);
    assert.equal(hingeOptions.authoring.projectVersion,37,'format-37 hinge validation is available in standalone HTML');
  }finally{h?.dispose();window.VibeEngine.mount=originalMount;}

  const unsupported={...data,authoringProjectVersion:18};
  assert.throws(()=>window.VibeLevels.mount({},unsupported),/HTML 작성 프로젝트 버전/);
  assert.throws(()=>window.VibeLevels.mount({}, {...data,authoringProjectVersion:38}),/HTML 작성 프로젝트 버전/);
  const {levels,...singleLevel}=data;
  assert.throws(()=>window.VibeLevels.mount({},singleLevel),/HTML 작성 프로젝트 버전/);
});

test('HTML level wrapper forwards interaction key rebinding to the viewport engine',()=>{
  const h=mount(project([level('a',null)]));
  try{
    assert.equal(h.setInteractionCode('KeyQ'),true);
    assert.equal(h.setInteractionCode('KeyW'),false,'reserved movement keys stay unavailable through the level wrapper');
    assert.equal(h.setCameraMode('topDown'),false,'camera preference controls stay opt-in to the standalone player');
  }finally{h.dispose();}
});

test('HTML level wrapper forwards complete standalone action bindings',()=>{
  const h=mount(project([level('a',null)]));
  try{
    assert.equal(h.setInputBindings({jump:'KeyQ',interact:'Digit4',restart:'KeyT'}),true);
    assert.equal(h.setInputBindings({jump:'KeyW',interact:'KeyI',restart:'KeyT'}),false,'movement keys remain reserved');
    assert.equal(h.setInputBindings({jump:'KeyQ',interact:'KeyQ',restart:'KeyT'}),false,'action keys must be unique');
  }finally{h.dispose();}
});

test('HTML level wrapper forwards supported player camera modes',()=>{
  const h=mount(project([level('a',null)]),{playerCameraSettings:true});
  try{
    assert.equal(h.setCameraMode('topDown'),true);
    assert.equal(h.setCameraMode('firstPerson'),true);
    assert.equal(h.setCameraMode('unknown'),false,'the viewport engine rejects unsupported modes');
  }finally{h.dispose();}
});

test('HTML level wrapper forwards validated gamepad state to the viewport engine',()=>{
  const h=mount(project([level('a',null)]));
  try{
    const neutral={left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false};
    assert.equal(h.setGamepadInput({...neutral,left:true}),true);
    assert.equal(h.setGamepadInput({right:true}),false,'malformed device state is rejected by the wrapped engine');
  }finally{h.dispose();}
});

test('standalone levels keep all PNG dependencies of their placed PBR meshes',()=>{
  const originalMount=window.VibeEngine.mount,seen=[];
  let onPortal,game;
  const model={name:'triangle',vertices:[-1,0,0,1,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]};
  const image=id=>({id,name:id,kind:'image',png:'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/z4QAAAAASUVORK5CYII='});
  const mesh=(id,imageID,normalID,metalRoughnessID)=>({id,name:id,model,baseColorImageId:imageID,normalImageId:normalID,metalRoughnessImageId:metalRoughnessID,uvOrigin:'top-left'});
  const texturedObject=id=>({id,type:'rock',name:id,x:0,y:0,z:0,scale:1,color:'#ffffff',assetId:id});
  const data=project([level('a','b'),level('b',null)]);
  data.version=13;data.projectFunctions=[];data.prefabs=[];data.prefabInstances=[];data.prefabRuleOrders={};
  data.assets=[mesh('mesh_a','image_a','normal_a','metalrough_a'),image('image_a'),image('normal_a'),image('metalrough_a'),mesh('mesh_b','image_b','normal_b','metalrough_b'),image('image_b'),image('normal_b'),image('metalrough_b'),image('unused_image')];
  data.levels[0].scene.objects.push(texturedObject('mesh_a'));
  data.levels[1].scene.objects.push(texturedObject('mesh_b'));
  window.VibeEngine.mount=(_container,scene,options)=>{
    seen.push(scene);onPortal=options.onPortal;
    return {enterLevel(next){seen.push(next);},restoreGamepadInput(){return true;},setGamepadInput(){return true;},play(){},dispose(){}};
  };
  try{
    game=window.VibeLevels.mount({},data);
    assert.deepEqual(seen[0].assets.map(asset=>asset.id),['mesh_a','image_a','normal_a','metalrough_a'],
      'the first runtime scene keeps its three material textures but excludes other levels and unused images');
    onPortal({levelId:'b'},undefined,0.5);
    assert.deepEqual(seen[1].assets.map(asset=>asset.id),['mesh_b','image_b','normal_b','metalrough_b'],
      'the destination runtime scene resolves only its own material texture dependencies');
  }finally{
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

test('standalone format-13 scenes bind PBR maps to the imported mesh material',()=>{
  const originalLoader=three.TextureLoader,originalMake=window.VibeArt.makeArt;
  const loaded=[];
  three.TextureLoader=class {load(src){const texture=new three.Texture();texture.image={src};return texture;}};
  window.VibeArt.makeArt=(...args)=>{
    const art=originalMake(...args),load=art.importedPBRMaterial;
    art.importedPBRMaterial=(maps,uvOrigin,...properties)=>{
      const material=load(maps,uvOrigin,...properties);loaded.push({maps,material,uvOrigin});return material;
    };
    return art;
  };
  const data=project([level('a',null)]);
  data.version=13;data.projectFunctions=[];data.prefabs=[];data.prefabInstances=[];data.prefabRuleOrders={};
  const png='iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/z4QAAAAASUVORK5CYII=';
  const model={name:'triangle',vertices:[-1,0,0,1,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]};
  data.assets=[{id:'mesh',name:'textured mesh',model,baseColorImageId:'image',normalImageId:'normal',metalRoughnessImageId:'metalrough',uvOrigin:'top-left'},
    {id:'image',name:'base color',kind:'image',png},{id:'normal',name:'normal',kind:'image',png},{id:'metalrough',name:'metal roughness',kind:'image',png}];
  data.levels[0].scene.objects.push({id:'textured',type:'rock',name:'텍스처 메시',x:0,y:0,z:0,scale:1,color:'#ffffff',assetId:'mesh'});
  let h;
  try{
    h=mount(data);
    assert.equal(loaded.length,1,'the active standalone scene asks the renderer for one material texture');
    assert.equal(loaded[0].maps.baseColor.id,'image');
    assert.equal(loaded[0].maps.normal.id,'normal');
    assert.equal(loaded[0].maps.metalRoughness.id,'metalrough');
    assert.equal(loaded[0].material.map.image.src,'data:image/png;base64,'+png);
    assert.equal(loaded[0].material.map.flipY,false,'the stored glTF UV origin is applied to the exported game');
    assert.equal(loaded[0].material.map.colorSpace,three.SRGBColorSpace);
    assert.equal(loaded[0].material.normalMap.colorSpace,three.NoColorSpace);
    assert.equal(loaded[0].material.roughnessMap,loaded[0].material.metalnessMap);
    assert.equal(loaded[0].material.roughnessMap.colorSpace,three.NoColorSpace);
  }finally{
    h?.dispose();
    window.VibeArt.makeArt=originalMake;
    three.TextureLoader=originalLoader;
  }
});

test('HTML portal autosave resumes the latest level with shared quest state and restart clears it',async()=>{
  const saved={value:null,clears:0};
  const progressStore={load:()=>saved.value,save:value=>(saved.value=structuredClone(value)),clear:()=>{saved.value=null;saved.clears++;}};
  const data=project([level('a','b'),level('b',null)]);
  for(const entry of data.levels)entry.scene.logic.variables=[{id:'coins',name:'Coins',scope:'game',type:'number',initial:entry.id==='a'?7:0}];
  const h=mount(data,{progressStore});
  try{
    await h.restart();await h.advance(.05);
    assert.equal(saved.value.levelId,'b');
    assert.equal(saved.value.gameState['game:coins'],7);
    assert.ok(saved.value.visits.a,'the leaving level visit is retained for a later return');
    await h.continueSaved();
    assert.equal(h.frames.at(-1).logic.variables['game:coins'],7);
    await h.restart();
    assert.equal(saved.clears,2,'each explicit restart clears the old continue slot before starting a fresh session');
    assert.equal(saved.value.levelId,'b','fresh portal progress can be stored again after restart');
    assert.deepEqual(h.errors,[]);
  }finally{h.dispose();}
});

test('HTML manual slots capture and restore the current logical visit while restart only clears autosave',async()=>{
  const saved={value:null,manual:new Map()};
  const progressStore={
    load:()=>saved.value,save:value=>(saved.value=structuredClone(value)),clear:()=>{saved.value=null;},
    listSlots:()=>Array.from({length:3},(_,index)=>{const slot=index+1,record=saved.manual.get(slot);return record?
      {slot,saved:true,savedAt:record.savedAt,levelId:record.levelId,compatible:true,dataVersion:1}:{slot,saved:false};}),
    saveSlot:(slot,value)=>{const record={...structuredClone(value),savedAt:new Date().toISOString()};saved.manual.set(slot,record);return record;},
    loadSlot:slot=>saved.manual.get(slot)||null,
    deleteSlot:slot=>saved.manual.delete(slot),
  };
  const data=project([level('a','b'),level('b',null)]);
  for(const entry of data.levels)entry.scene.logic.variables=[{id:'coins',name:'Coins',scope:'game',type:'number',initial:entry.id==='a'?7:0}];
  const destination=data.levels[1].scene;
  destination.logic.variables.push({id:'starts',name:'Starts',scope:'level',type:'number',initial:0});
  destination.logic.rules=[{id:'start',name:'Start',event:{type:'start'},conditions:[],actions:[{type:'add',variable:'level:starts',value:1}],once:false}];
  const h=mount(data,{progressStore});
  try{
    await h.restart();await h.advance(.05);
    const record=await h.saveManual(2);
    assert.equal(record.levelId,'b');
    assert.equal(record.gameState['game:coins'],7);
    assert.equal(record.visits.b.logic.variables['game:coins'],7,'the active logical visit is stored in the manual slot');
    assert.equal(record.visits.b.logic.variables['level:starts'],1);
    const staleCapture=assert.rejects(h.saveManual(1),/레벨 이동이나 화면 전환 중에는 저장할 수 없습니다/);
    await h.restart();
    assert.equal(saved.manual.get(2).levelId,'b','restart preserves manual slots while clearing the autosave record');
    await staleCapture;
    assert.equal(saved.manual.has(1),false,'a snapshot captured before restarting cannot be written afterward');
    await h.continueManual(2);
    assert.equal(h.frames.at(-1).logic.variables['game:coins'],7);
    assert.equal(h.frames.at(-1).logic.variables['level:starts'],1,'the saved logical visit restores its start count rather than replaying start actions');
    assert.equal(h.deleteManual(2),true);
    assert.equal(h.savedSlots()[1].saved,false);
    assert.deepEqual(h.errors,[]);
  }finally{h.dispose();}
});

test('HTML level restarts resynchronize held gamepad state without replaying actions',()=>{
  const originalMount=window.VibeEngine.mount;
  const observed=[];
  let keyboardRestart,playCalls=0,game;
  window.VibeEngine.mount=(_container,_scene,options)=>{
    keyboardRestart=options.onRestart;
    return {
      setGamepadInput(value){observed.push({method:'set',value:{...value}});return true;},
      restoreGamepadInput(value){observed.push({method:'restore',value:{...value}});return true;},
      play(){playCalls++;},enterLevel(){},dispose(){}
    };
  };
  const held={left:false,right:true,up:false,down:false,jump:true,interact:true,restart:false};
  try{
    game=window.VibeLevels.mount({},project([level('a',null)]));
    assert.equal(game.setGamepadInput(held),true);

    game.restart();
    assert.deepEqual(observed.at(-1),{method:'restore',value:held},'the on-screen restart preserves the latest gamepad state');
    keyboardRestart();
    assert.deepEqual(observed.at(-1),{method:'restore',value:held},'the keyboard restart callback uses the same resynchronization');
    assert.equal(playCalls,2);
  }finally{
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

test('HTML portal transitions resynchronize held gamepad state without replaying actions',()=>{
  const originalMount=window.VibeEngine.mount;
  const observed=[];
  let onPortal,game;
  window.VibeEngine.mount=(_container,_scene,options)=>{
    onPortal=options.onPortal;
    return {
      setGamepadInput(value){observed.push({method:'set',value:{...value}});return true;},
      restoreGamepadInput(value){observed.push({method:'restore',value:{...value}});return true;},
      enterLevel(scene){observed.push({method:'enterLevel',name:scene.name});},
      play(){},dispose(){}
    };
  };
  const held={left:true,right:false,up:false,down:false,jump:true,interact:true,restart:false};
  try{
    game=window.VibeLevels.mount({},project([level('a','b'),level('b',null)]));
    assert.equal(game.setGamepadInput(held),true);

    onPortal({levelId:'b'},undefined,1);

    assert.deepEqual(observed.at(-2),{method:'enterLevel',name:'레벨 b'});
    assert.deepEqual(observed.at(-1),{method:'restore',value:held},'the portal transition restores the latest gamepad state after creating the destination runtime');
  }finally{
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

test('format13 HTML carries only Game UI referenced shared state into the next level',()=>{
  const originalMount=window.VibeEngine.mount;
  let engineOptions,game;
  const ui={version:5,screens:[{nodes:[
    {bindings:{text:{variable:'game:questLog',type:'stringList'}}},
    {onClick:{kind:'branch',variable:'game:questAccepted'}},
    {bindings:{visible:{variable:'game:coins',type:'number'}}},
  ]}]};
  const data={...project([level('a','b'),level('b',null)]),version:13,projectFunctions:[],prefabs:[],ui};
  window.VibeEngine.mount=(_container,_scene,options)=>{
    engineOptions=options;
    return {setGamepadInput(){return true;},restoreGamepadInput(){return true;},enterLevel(){},play(){},dispose(){}};
  };
  try{
    game=window.VibeLevels.mount({},data,{gameUI:{ui,imageSizes:{}}});
    const first=engineOptions.getGameUIConfig({},{});
    assert.equal(first.levelId,'a');assert.deepEqual(first.gameState,{});
    engineOptions.onPortal({levelId:'b'}, {logic:{variables:{
      'game:questAccepted':true,'game:questLog':['임무 수락'],'game:coins':5,'game:unused':'private',
    }}}, .5);
    const next=engineOptions.getGameUIConfig({},{});
    assert.equal(next.levelId,'b');
    assert.deepEqual(next.gameState,{
      'game:questAccepted':true,'game:questLog':['임무 수락'],'game:coins':5,
    },'only values referenced by Game UI bindings or branches cross into the next UI visit');
    assert.notEqual(first.visitEpoch,next.visitEpoch,'each level visit receives a fresh stale-command boundary');
  }finally{
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

test('format13 HTML title starts deferred, new game and title return create clean start-level sessions',()=>{
  const originalMount=window.VibeEngine.mount,observed=[];
  let engineOptions,game;
  const title={id:'title',role:'title',levels:['a'],nodes:[{onClick:{kind:'intent',intent:'newGame'}}]};
  const hud={id:'hud',role:'hud',levels:['a','b'],nodes:[
    {bindings:{text:{variable:'game:score',type:'number'}}},
    {onClick:{kind:'intent',intent:'returnToTitle'}},
  ]};
  const ui={version:5,screens:[title,hud]};
  const data={...project([level('a','b'),level('b',null)]),version:13,projectFunctions:[],prefabs:[],ui};
  window.VibeEngine.mount=(_container,_scene,options)=>{
    engineOptions=options;
    return {
      setGamepadInput(){return true;},restoreGamepadInput(value){observed.push({method:'restore',value:{...value}});return true;},
      enterLevel(scene){observed.push({method:'enterLevel',name:scene.name});},play(){observed.push({method:'play'});},dispose(){}
    };
  };
  try{
    game=window.VibeLevels.mount({},data,{gameUI:{ui,imageSizes:{}}});
    game.start();
    const titleConfig=engineOptions.getGameUIConfig({},{});
    assert.equal(titleConfig.levelId,'a');assert.equal(titleConfig.phase,'title');
    const firstEpoch=titleConfig.visitEpoch;
    engineOptions.onUITransition({intent:'newGame'},{phase:'title'});
    const playing=engineOptions.getGameUIConfig({},{});
    assert.equal(playing.phase,'playing');assert.notEqual(playing.visitEpoch,firstEpoch);
    assert.deepEqual(playing.gameState,{},'new game clears shared values before the first start-level runtime');
    engineOptions.onGameUI({phase:'paused'});
    engineOptions.onUITransition({intent:'portal'},{phase:'paused'});
    engineOptions.onPortal({levelId:'b'},{logic:{variables:{'game:score':7,'game:private':'not exposed'}}},.5);
    const pausedVisit=engineOptions.getGameUIConfig({},{});
    assert.equal(pausedVisit.levelId,'b');assert.equal(pausedVisit.phase,'paused');
    assert.deepEqual(pausedVisit.gameState,{'game:score':7});
    engineOptions.onUITransition({intent:'returnToTitle'},{phase:'paused'});
    const returned=engineOptions.getGameUIConfig({},{});
    assert.equal(returned.levelId,'a');assert.equal(returned.phase,'title');
    assert.deepEqual(returned.gameState,{},'return to title starts a new project-wide session');
    assert.ok(observed.some(value=>value.method==='enterLevel'&&value.name==='레벨 a'));
    engineOptions.onUITransition({intent:'newGame'},{phase:'title'});
    assert.equal(engineOptions.getGameUIConfig({},{}).phase,'playing');
    assert.equal(observed.filter(value=>value.method==='play').length,3,'initial title, New Game and replay each create a fresh start-level engine visit');
    const missing={...data,ui:{version:5,screens:[hud]}};
    assert.throws(()=>window.VibeLevels.mount({},missing,{gameUI:{ui:missing.ui,imageSizes:{}}}),/시작 레벨에 적용되는 title 화면/);
  }finally{
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

async function walkTo(h,x,z=0,stopOnLevelChange=false) {
  const initialSessions=h.sessions;
  for(let i=0;i<600;i++){
    if(stopOnLevelChange&&h.sessions!==initialSessions){h.input({keys:[],jump:0,paused:false});return;}
    const frame=h.frames.at(-1),position=frame?.poses.find(object=>object.id==='hero')?.p;
    if(!position||frame.status.mode!=='play'||frame.portal){h.input({keys:[],jump:0,paused:false});return;}
    const dx=x-position[0],dz=z-position[2];
    if(Math.hypot(dx,dz)<.15){h.input({keys:[],jump:0,paused:false});return;}
    const right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
    const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
    h.input({keys,jump:0,paused:false});await h.advance(1/60);
  }
  assert.fail('unreachable waypoint '+[x,z]);
}

test('HTML start/portal cycles stop after 16 transitions even when every load takes a minute',async()=>{
  const data=project([level('a','b'),level('b','a')]),before=JSON.stringify(data);
  const h=mount(data,{loadDelay:60000});
  try {
    await h.restart();
    assert.equal(h.sessions,17);assert.equal(h.errors.length,1);
    assert.match(h.errors[0],/레벨 a \(a\) → 레벨 b \(b\).*0\.25.*16/);
    assert.equal(h.status.mode,'edit');assert.ok(h.frames.every(frame=>frame.playTime===0));
    assert.equal(JSON.stringify(data),before);
    await h.restart();
    assert.equal(h.sessions,34);assert.equal(h.errors.length,2,'new game resets the transition budgets');
  } finally {h.dispose();}
});

test('HTML rejects invalid portal play time before changing the visit',()=>{
  const originalMount=window.VibeEngine.mount;
  let onPortal,entered=0;
  window.VibeEngine.mount=(container,scene,options)=>{
    onPortal=options.onPortal;
    return {enterLevel(){entered++;},restoreGamepadInput(){return true;},play(){},dispose(){}};
  };
  let game;
  try {
    game=window.VibeLevels.mount({},project([level('a','b'),level('b',null)]));
    for(const invalid of [undefined,null,-1,NaN,Infinity,-Infinity]){
      assert.throws(()=>onPortal({levelId:'b'}, {}, invalid),/플레이 시간 정보를/);
      assert.equal(entered,0,'invalid play time must not mutate or enter a visit');
    }
    onPortal({levelId:'b'}, {}, .25);
    assert.equal(entered,1,'a valid transition remains available after rejected values');
  } finally {
    game?.dispose();
    window.VibeEngine.mount=originalMount;
  }
});

test('HTML project 9 transports one property library across old/new caller levels and restores visit values',async()=>{
  const data=JSON.parse(require('node:fs').readFileSync(require('node:path').join(__dirname,'../examples/Property-Lab.vibereal.json'),'utf8'));
  const original=JSON.stringify(data),h=mount(data);
  const vars=()=>h.frames.at(-1).logic.variables;
  try {
    await h.restart();assert.equal(vars()['level:beforeX'],5);
    h.input({keys:['KeyE'],jump:0,paused:false});await h.advance(.05);assert.equal(vars()['level:afterX'],6);assert.equal(vars()['level:collision'],false);
    h.input({keys:[],jump:0,paused:false});await h.advance(.05);h.input({keys:['KeyE'],jump:0,paused:false});await h.advance(.05);
    assert.equal(vars()['level:doorX'],9);assert.equal(vars()['level:doorSpeed'],0);assert.equal(vars()['game:trips'],1);
    h.input({keys:[],jump:0,paused:false});await h.advance(.05);h.input({keys:['KeyE'],jump:0,paused:false});await h.advance(.05);
    assert.equal(vars()['level:beforeX'],6);assert.equal(vars()['level:stage'],'opened');assert.equal(vars()['game:trips'],2);
    await h.restart();assert.equal(vars()['level:beforeX'],5);assert.equal(vars()['level:stage'],'ready');assert.equal(vars()['game:trips'],0);
    assert.deepEqual(h.errors,[]);assert.equal(JSON.stringify(data),original);
  } finally {h.dispose();}
});

test('HTML admits format13 core projects only with their required project function library',async()=>{
  const data=project([level('a',null)]);data.version=13;data.projectFunctions=[];
  const h=mount(data);
  try{
    await h.restart();
    assert.equal(h.sessions,1);
    assert.deepEqual(h.errors,[]);
    const missing={...data};delete missing.projectFunctions;
    assert.throws(()=>window.VibeLevels.mount({},missing),/projectFunctions 배열이 필요합니다/);
  }finally{h.dispose();}
});

test('standalone HTML runtime rejects an invalid authored player camera default',()=>{
  const data=project([level('a',null)]);data.version=13;data.projectFunctions=[];data.defaultPlayerCameraMode='orbit';
  assert.throws(()=>window.VibeLevels.mount({},data),/기본 카메라 시점/);
});

test('standalone worker compiles format13 composite behavior before simulation start',()=>{
  const sample=JSON.parse(require('node:fs').readFileSync(require('node:path').join(__dirname,'../examples/Generic-Health-Inventory.vibereal.json'),'utf8'));
  const scene=structuredClone(sample.levels[0].scene);
  scene.logic={
    version:8,
    variables:[{id:'items',name:'Items',scope:'game',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'string'}}},initial:[]}],
    signals:[],functions:[],
    rules:[{
      id:'append_on_start',name:'Append on start',event:{type:'start'},conditions:[],
      actions:[{type:'set',variable:'game:items',value:{kind:'operation',op:'append',args:[{kind:'variable',variable:'game:items'},'worker-ready']}}],once:false
    }]
  };
  const checked=VibeEngine.validate(scene,[],{projectVersion:13});
  const old={self:global.self,postMessage:global.postMessage,performance:global.performance,setInterval:global.setInterval,clearInterval:global.clearInterval};
  const packets=[];global.self=globalThis;global.postMessage=value=>packets.push(value);global.performance={now:()=>0};global.setInterval=()=>1;global.clearInterval=()=>{};
  try{
    delete require.cache[require.resolve('../web/runtime/worker.js')];require('../web/runtime/worker.js');
    self.onmessage({data:{type:'start',scene:checked,colliders:[],projectFunctions:[],projectVersion:13}});
    assert.equal(packets[0]?.type,'frame');
    assert.deepEqual(packets[0].frame.logic.variables['game:items'],['worker-ready']);
  }finally{
    for(const [key,value] of Object.entries(old)){if(value===undefined)delete global[key];else global[key]=value;}
  }
});

test('HTML carries format13 health and inventory gameplay across levels without Game UI',async()=>{
  const data=JSON.parse(require('node:fs').readFileSync(require('node:path').join(__dirname,'../examples/Generic-Health-Inventory.vibereal.json'),'utf8'));
  delete data.ui;
  for(const level of data.levels){const accepted=level.scene.logic.variables.find(value=>value.id==='questAccepted');if(accepted)accepted.initial=true;}
  const original=JSON.stringify(data),h=mount(data),vars=()=>h.frames.at(-1).logic.variables;
  try{
    await h.restart();await walkTo(h,2);assert.equal(vars()['game:health'],2);
    await walkTo(h,4);assert.equal(vars()['game:health'],3);
    await walkTo(h,9);assert.match(h.status.message,/열쇠를 찾아야/);assert.equal(vars()['game:keys'],0);assert.equal(vars()['game:runes'],0);
    await walkTo(h,6,3);assert.equal(vars()['game:keys'],1);
    await walkTo(h,9);assert.equal(h.levels.at(-1),'범용 행동: 열쇠와 룬을 찾아 금고로');
    assert.equal(h.status.mode,'play');assert.match(h.status.message,/룬을 찾아야/);
    await walkTo(h,6,-3);assert.equal(vars()['game:runes'],1);
    await walkTo(h,9,0,true);assert.equal(h.levels.at(-1),'범용 행동: 열쇠와 룬을 쓰는 금고');
    assert.equal(vars()['game:health'],3,'health carries into the vault');
    assert.equal(vars()['game:keys'],1,'keys carry into the vault');
    assert.equal(vars()['game:runes'],1,'runes carry into the vault');
    await walkTo(h,6);assert.equal(h.status.mode,'won');assert.equal(vars()['game:keys'],0);assert.equal(vars()['game:runes'],0);
    assert.equal(vars()['game:health'],3,'the health total from level one remains available at the vault');
    assert.deepEqual(h.errors,[]);assert.equal(JSON.stringify(data),original);
  }finally{h.dispose();}
});

test('HTML timed portal cycles stop at transition 33 within ten real seconds',async()=>{
  const h=mount(project([level('a','b',.25),level('b','a',.25)]));
  try {
    await h.restart();
    for(let n=0;n<32;n++)await h.advance(.25);
    assert.equal(h.sessions,33);assert.equal(h.errors.length,0);
    await h.advance(.25);
    assert.equal(h.sessions,33);assert.equal(h.errors.length,1);
    assert.match(h.errors[0],/레벨 a \(a\) → 레벨 b \(b\).*10초.*32/);
    assert.equal(h.status.mode,'edit');
    assert.ok(h.frames.filter(f=>f.portal).every(f=>f.playTime===.25));
  } finally {h.dispose();}
});

test('a quarter second of actual simulation resets only the consecutive automatic transition budget',async()=>{
  const levels=Array.from({length:34},(_,i)=>level('level'+i,i<33?'level'+(i+1):undefined,i===16?.25:0));
  const h=mount(project(levels),{loadDelay:60000});
  try {
    await h.restart();assert.equal(h.sessions,17);assert.equal(h.errors.length,0);
    await h.advance(.25);
    assert.equal(h.sessions,34);assert.equal(h.errors.length,0);assert.equal(h.status.mode,'play');
  } finally {h.dispose();}
});

test('HTML transition timestamps expire exactly at the ten-second window boundary',async()=>{
  const h=mount(project([level('a','b',.25),level('b','a',.25)]));
  try {
    await h.restart();for(let n=0;n<32;n++)await h.advance(.25);
    h.setWallTime(10000);await h.advance(.25);
    assert.equal(h.sessions,34);assert.equal(h.errors.length,0);
  } finally {h.dispose();}
});

test('HTML coordinator carries format-6 scalar state without replaying captured event data',async()=>{
  const fs=require('node:fs'),path=require('node:path');
  const data=JSON.parse(fs.readFileSync(path.join(__dirname,'../examples/Expression-Lab.vibereal.json'),'utf8'));
  const original=JSON.stringify(data),h=mount(data);
  const vars=()=>h.frames.at(-1).logic.variables;
  const press=count=>h.input({keys:['KeyE'],jump:0,interact:count});
  try {
    await h.restart();assert.equal(vars()['level:health'],10);
    press(1);await h.advance(.05);
    assert.equal(vars()['level:health'],8);assert.equal(vars()['level:sample'],2);assert.equal(vars()['level:sourceAfterEmit'],99);
    press(2);await h.advance(.05);
    assert.equal(h.levels.at(-1),'결과실');assert.equal(vars()['level:received'],2);assert.equal(vars()['game:trips'],1);
    press(1);await h.advance(.05);
    assert.equal(h.levels.at(-1),'연산 실험실');assert.equal(vars()['game:trips'],2);assert.equal(vars()['level:visits'],2);
    assert.equal(vars()['level:signalCount'],2);assert.equal(vars()['entity:console:phase'],'open');
    await h.restart();assert.equal(vars()['level:health'],10);assert.equal(vars()['game:trips'],0);assert.equal(vars()['level:signalCount'],0);
    assert.deepEqual(h.errors,[]);assert.equal(JSON.stringify(data),original);
  } finally {h.dispose();}
});

test('HTML carries one project library across distinct levels, revisits and restart; a central edit reaches both callers',async()=>{
  const fs=require('node:fs'),path=require('node:path');
  const source=JSON.parse(fs.readFileSync(path.join(__dirname,'../examples/Shared-Workshop.vibereal.json'),'utf8'));
  for(const initial of [3,10]){
    const data=structuredClone(source);data.projectFunctions.find(f=>f.id==='bump').locals[0].initial=initial;
    const original=JSON.stringify(data),authoredLevels=JSON.stringify(source.levels),h=mount(data);
    const vars=()=>h.frames.at(-1).logic.variables;
    const press=count=>h.input({keys:['KeyE'],jump:0,interact:count});
    try {
      await h.restart();assert.equal(vars()['level:localResult'],102);assert.equal(vars()['level:sharedResult'],initial+2);
      press(1);await h.advance(.05);
      assert.equal(vars()['level:doorScore'],initial+90);assert.equal(vars()['game:total'],initial+90);
      assert.equal(h.frames.at(-1).logic.collision.westDoor,false);assert.deepEqual(h.frames.at(-1).logic.transforms.westDoor,{position:[4,0,0],rotation:[0,90,0]});
      press(2);await h.advance(.05);
      assert.equal(h.levels.at(-1),'동쪽 공용 함수 작업실');assert.equal(vars()['level:localResult'],102);assert.equal(vars()['level:sharedResult'],initial+2);
      assert.equal(vars()['level:stage'],'closed');assert.equal(vars()['game:trips'],1);
      press(1);await h.advance(.05);
      assert.equal(vars()['level:doorScore'],initial+60);assert.equal(vars()['game:total'],2*initial+150);
      assert.equal(h.frames.at(-1).logic.collision.eastDoor,false);assert.deepEqual(h.frames.at(-1).logic.transforms.eastDoor,{position:[-4,0,0],rotation:[0,60,0]});
      press(2);await h.advance(.05);
      assert.equal(h.levels.at(-1),'서쪽 공용 함수 작업실');assert.equal(vars()['level:visits'],2);assert.equal(vars()['game:trips'],2);
      assert.equal(vars()['level:stage'],'open');assert.equal(vars()['entity:console:activations'],1);assert.equal(vars()['game:total'],2*initial+150);
      assert.equal(h.frames.at(-1).logic.collision.westDoor,false);
      assert.ok(h.frames.every(f=>!JSON.stringify(f.logic).includes('local:')));
      await h.restart();assert.equal(vars()['level:stage'],'closed');assert.equal(vars()['game:trips'],0);assert.equal(vars()['game:total'],0);assert.equal(vars()['level:visits'],1);assert.equal(vars()['level:sharedResult'],initial+2);
      assert.deepEqual(h.errors,[]);assert.equal(JSON.stringify(data),original);assert.equal(JSON.stringify(data.levels),authoredLevels,'central edits never duplicate or rewrite level function definitions');
    } finally {h.dispose();}
  }
});

test('HTML project10 timeline cancels departed continuations while preserving applied transforms and old caller levels',async()=>{
  const data=JSON.parse(require('node:fs').readFileSync(require('node:path').join(__dirname,'../examples/Timeline-Lab.vibereal.json'),'utf8'));
  const original=JSON.stringify(data),h=mount(data),vars=()=>h.frames.at(-1).logic.variables;
  const press=async()=>{h.input({keys:[],jump:0,paused:false});await h.advance(.025);h.input({keys:['KeyE'],jump:0,paused:false});await h.advance(.025);};
  try{
    await h.restart();await h.advance(.15);assert.equal(vars()['level:typedResult'],7);
    await press();await h.advance(.4);await press();await h.advance(.4);await press();
    const cancelled=h.frames.at(-1).logic.transforms.door.rotation[1];await h.advance(1);assert.equal(h.frames.at(-1).logic.transforms.door.rotation[1],cancelled);
    await press();await h.advance(.4);assert.equal(vars()['level:doorX'],9);assert.equal(vars()['game:trips'],1);
    assert.equal(data.levels[1].scene.version,8);assert.equal(data.levels[1].scene.logic.version,4);
    await press();await h.advance(6);assert.equal(vars()['level:completed'],0);assert.equal(vars()['game:trips'],2);assert.equal(vars()['level:command'],0);
    await h.restart();assert.equal(vars()['level:beforeAngle'],0);assert.equal(vars()['game:trips'],0);
    assert.deepEqual(h.errors,[]);assert.equal(JSON.stringify(data),original);
  }finally{h.dispose();}
});
