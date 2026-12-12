/* Start and travel through the levels embedded in a standalone game. */
(() => {
  'use strict';

  function mount(container, project, options={}) {
    const multiple = Array.isArray(project.levels);
    if(Object.hasOwn(project,'defaultPlayerCameraMode')&&!['follow','firstPerson','topDown','fixed'].includes(project.defaultPlayerCameraMode))throw new Error('프로젝트 기본 카메라 시점을 확인하세요.');
    if(multiple){
      if(![3,4,5,6,7,8,9,10,13].includes(project.version))throw new Error('프로젝트 형식 버전을 확인하세요.');
      if(project.version>=8&&!Object.hasOwn(project,'projectFunctions'))throw new Error('형식 8 이상 프로젝트에는 projectFunctions 배열이 필요합니다.');
      if(project.version<8&&Object.hasOwn(project,'projectFunctions'))throw new Error('프로젝트 공용 함수는 형식 8에 저장하세요.');
    }
    let authoringProjectVersion=project.version;
    if(Object.hasOwn(project,'authoringProjectVersion')){
      if(!multiple||project.version!==13||project.authoringProjectVersion!==17)throw new Error('HTML 작성 프로젝트 버전을 확인하세요.');
      authoringProjectVersion=17;
    }
    const authoring=multiple?{
      projectVersion:authoringProjectVersion,
      prefabs:project.prefabs||[],
      ...(authoringProjectVersion>=17?{componentTypes:[]}:{}),
    }:undefined;
    const projectFunctionAuthoring=multiple?{projectVersion:project.version,prefabs:project.prefabs||[]}:{};
    const projectFunctions=globalThis.VibeComponents.projectFunctions(multiple?(project.version>=8?project.projectFunctions:[]):(options.projectFunctions===undefined?[]:options.projectFunctions),multiple?project.version:10,projectFunctionAuthoring);
    const levels = multiple ? project.levels : [{id:'main', scene:project}];
    const byID = new Map(levels.map(level => [level.id, level.scene]));
    const first = multiple ? project.startLevelId : 'main';
    const runtimeLevels=new Map();
    if(Object.hasOwn(project,'runtimeLevels')){
      const raw=project.runtimeLevels,assetIDs=new Set((project.assets||[]).map(asset=>asset.id));
      if(!multiple||project.version!==13||!raw||typeof raw!=='object'||Array.isArray(raw)||Object.getPrototypeOf(raw)!==Object.prototype)throw new Error('HTML 동적 액터 실행 자료의 프로젝트 형식을 확인하세요.');
      for(const [levelId,value] of Object.entries(raw)){
        if(!byID.has(levelId)||!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).some(key=>!['behavior','prototypes','assetIds'].includes(key))||!['behavior','prototypes','assetIds'].every(key=>Object.hasOwn(value,key)))throw new Error('HTML 동적 액터 레벨 자료를 확인하세요.');
        if(!Array.isArray(value.prototypes)||!Array.isArray(value.assetIds)||new Set(value.assetIds).size!==value.assetIds.length||value.assetIds.some(id=>typeof id!=='string'||!assetIDs.has(id)))throw new Error('HTML 동적 액터 prototype·에셋 목록을 확인하세요.');
        try{globalThis.VibeRuntimePrograms.validate(value.behavior,byID.get(levelId).objects,value.prototypes);}
        catch(error){throw new Error('레벨 '+levelId+'의 HTML 동적 액터 원본을 확인하세요. '+error.message);}
        runtimeLevels.set(levelId,value);
      }
    }
    const actorSession=project.actorReferencesEnabled===true||runtimeLevels.size>0
      ?(project.identity?.gameId||newActorSession())
      :null;
    const visits = new Map();
    const progressStore=options.progressStore||null;
    let current = first,gameState={},quickTransitions=0,transitionTimes=[],uiVisit=0,uiSessionPhase='',progressRevision=0;
    let lastGamepadInput={left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false};
    function allowTransition(target, playTime) {
      const now=performance.now();
      const recent=transitionTimes.filter(time=>now-time<10000);
      const route=byID.get(current).name+' ('+current+') → '+byID.get(target).name+' ('+target+')';
      if(!Number.isFinite(playTime)||playTime<0)throw new Error(route+': 레벨의 플레이 시간 정보를 확인할 수 없습니다.');
      const quick=playTime>=.25 ? 0 : quickTransitions+1;
      if(quick>16)throw new Error(route+': 0.25초 미만의 레벨 전환은 연속 16회까지 허용합니다. 시작·포탈 행동의 순환을 확인하세요.');
      if(recent.length>=32)throw new Error(route+': 10초 동안 레벨 전환은 32회까지 허용합니다. 타이머·포탈 행동의 순환을 확인하세요.');
      quickTransitions=quick;transitionTimes=[...recent,now];
    }
    function sceneFor(id) {
      const scene = byID.get(id);
      if (!scene) throw new Error('연결된 레벨을 찾을 수 없습니다.');
      if (!multiple) return scene;
      const used = new Set(scene.objects.map(o => o.assetId).filter(Boolean));
      globalThis.VibeComponents.walkActions(scene.logic,action=>{
        if(action.type==='playAudio'&&typeof action.audioAssetId==='string')used.add(action.audioAssetId);
      });
      for(const assetId of runtimeLevels.get(id)?.assetIds||[])used.add(assetId);
      const assets=project.assets||[];
      // Material images are runtime dependencies of their mesh, even though
      // they are not placed directly by an actor. Keep those bytes in each
      // level scene sent to the renderer, just as the export bundle does.
      for(let changed=true;changed;){
        changed=false;
        for(const asset of assets)if(asset&&used.has(asset.id)&&asset.baseColorImageId&&!used.has(asset.baseColorImageId)){
          used.add(asset.baseColorImageId);changed=true;
        }
      }
      return {...scene, assets:assets.filter(a => used.has(a.id))};
    }
    function gameUIState() {
      const keys=new Set();
      for(const screen of options.gameUI?.ui?.screens||[])for(const node of screen.nodes||[]){
        for(const binding of Object.values(node.bindings||{}))if(binding.variable?.startsWith('game:'))keys.add(binding.variable);
        if(node.onClick?.kind==='branch'&&node.onClick.variable.startsWith('game:'))keys.add(node.onClick.variable);
      }
      return Object.fromEntries([...keys].filter(key=>Object.hasOwn(gameState,key)).map(key=>[key,gameState[key]]));
    }
    function hasStartTitle() {
      return (options.gameUI?.ui?.screens||[]).some(screen=>screen.role==='title'&&(!screen.levels?.length||screen.levels.includes(first)));
    }
    function hasTitleTransition() {
      return (options.gameUI?.ui?.screens||[]).some(screen=>(screen.nodes||[]).some(node=>
        node.onClick?.kind==='intent'&&(node.onClick.intent==='newGame'||node.onClick.intent==='returnToTitle')));
    }
    if(hasTitleTransition()&&!hasStartTitle())throw new Error('HTML Game UI에서 새 게임·타이틀 복귀를 사용하려면 시작 레벨에 적용되는 title 화면이 필요합니다.');
    // A function or unselected branch can hide a broken destination. Validate the
    // complete authored graph and central library before play, not only on travel.
    if(multiple||project.version>=7||levels.some(level=>level.scene.logic?.version>=3)){
      if(byID.size!==levels.length||!byID.has(first))throw new Error('레벨 ID와 시작 레벨을 확인하세요.');
      for(const level of levels){
        try {window.VibeEngine.validate(sceneFor(level.id),projectFunctions,authoring);}
        catch(error){throw new Error('레벨 '+level.id+' ('+level.scene.name+'): '+error.message);}
        function destination(target){
          const next=byID.get(target.levelId);
          if(!next||target.levelId===level.id||(target.actorId&&!next.objects.some(o=>o.id===target.actorId&&globalThis.VibeComponents.objectHasRole(o,'exit'))))throw new Error(level.id+'의 포탈 목적지와 도착 관문을 확인하세요.');
        }
        for(const object of level.scene.objects)if(object.portal)destination(object.portal);
        globalThis.VibeComponents.walkActions(level.scene.logic,a=>{if(a.type==='portal')destination(a);});
      }
    }
    const game = window.VibeEngine.mount(container, sceneFor(first), {
      ...options,projectFunctions,...(authoring?{projectVersion:project.version,authoring}:{}),
      ...(actorSession?{actorSession,getActorLevelId:()=>current}:{}),
      getRuntimeLevel:()=>runtimeLevels.get(current)||null,
      getGameUIConfig:options.gameUI?()=>({...options.gameUI,...(runtimeLevels.get(current)?.behavior?.uiActions?{compiledActions:runtimeLevels.get(current).behavior.uiActions}:{}),...(uiSessionPhase?{phase:uiSessionPhase}:{}),levelId:current,visitEpoch:'html:'+current+':'+(++uiVisit),resourceRevision:1,gameState:gameUIState()}):undefined,
      onGameUI(frame,send){
        if(['title','playing','paused'].includes(frame?.phase))uiSessionPhase=frame.phase;
        options.onGameUI?.(frame,send);
      },
      onUITransition(transition,receipt){
        if(transition?.intent==='newGame')beginSession('playing',true);
        else if(transition?.intent==='restart')beginSession('playing',true);
        else if(transition?.intent==='returnToTitle')beginSession('title');
        else if(transition?.intent==='portal'&&['title','playing','paused'].includes(receipt?.phase))uiSessionPhase=receipt.phase;
        options.onUITransition?.(transition);
      },
      onPortal(target, visit, playTime) {
        options.onRuntimeReset?.();
        const next = sceneFor(target.levelId);
        allowTransition(target.levelId,playTime);
        progressRevision++;
        visits.set(current,visit);
        for(const [key,value] of Object.entries(visit?.logic?.variables||{}))if(key.startsWith('game:'))gameState[key]=value;
        current = target.levelId;
        savePortalProgress();
        options.onLevel?.(next.name,multiple);
        game.enterLevel(next,{actorId:target.actorId, visit:visits.get(current),gameState});
        game.restoreGamepadInput(lastGamepadInput);
      },
      onRestart:restart
    });
    function savePortalProgress(){
      if(!progressStore)return;
      try{
        const record=progressStore.save({levelId:current,gameState:{...gameState},visits:Object.fromEntries(visits)});
        options.onProgressStatus?.('saved',record);
      }catch(error){options.onProgressStatus?.('error',error);}
    }
    function beginSession(phase,clearProgress=false) {
      if(phase==='title'&&!hasStartTitle())throw new Error('HTML Game UI에서 타이틀로 돌아가려면 시작 레벨에 적용되는 title 화면이 필요합니다.');
      if(clearProgress&&progressStore){try{progressStore.clear();options.onProgressStatus?.('cleared');}catch(error){options.onProgressStatus?.('error',error);}}
      progressRevision++;
      visits.clear();
      gameState={};
      quickTransitions=0;transitionTimes=[];
      const next = sceneFor(first);
      const wasFirst=current===first;
      current=first;
      uiSessionPhase=phase;
      if (wasFirst) game.play();
      else game.enterLevel(next);
      options.onLevel?.(next.name,multiple);
      game.restoreGamepadInput(lastGamepadInput);
    }
    function start() {
      if(uiSessionPhase||current!==first)return;
      beginSession(hasStartTitle()?'title':'playing');
    }
    function restart() { options.onRuntimeReset?.();beginSession('playing',true); }
    function savedProgress(){return progressStore?.load()??null;}
    function savedSlots(){return progressStore?.listSlots()??[];}
    function restoreProgress(record,status,resumeVisit=false){
      const next=record&&sceneFor(record.levelId);
      if(!record||!next)throw new Error('저장된 진행 자료를 찾을 수 없습니다.');
      options.onRuntimeReset?.();
      if(Object.keys(record.visits).some(id=>!byID.has(id)))throw new Error('저장된 방문 레벨이 현재 게임에 없습니다.');
      progressRevision++;
      visits.clear();for(const [id,value] of Object.entries(record.visits))visits.set(id,value);
      gameState={...record.gameState};current=record.levelId;quickTransitions=0;transitionTimes=[];uiSessionPhase='playing';
      options.onLevel?.(next.name,multiple);
      const visit=visits.get(current);
      game.enterLevel(next,{gameState,...(visit?{visit:resumeVisit?{...visit,resume:true}:visit}:{})});
      game.restoreGamepadInput(lastGamepadInput);
      options.onProgressStatus?.(status,record);
      return true;
    }
    function continueSaved(){
      if(!progressStore)throw new Error('이 HTML 게임에는 브라우저 저장 진행 기능이 없습니다.');
      return restoreProgress(progressStore.load(),'continued');
    }
    function continueSavedSlot(slot){
      if(!progressStore)throw new Error('이 HTML 게임에는 수동 저장 슬롯이 없습니다.');
      return restoreProgress(progressStore.loadSlot(slot),'slot-continued',true);
    }
    function canSaveProgress(){return !!progressStore&&['playing','paused'].includes(uiSessionPhase);}
    async function saveProgressSlot(slot){
      if(!canSaveProgress())throw new Error('플레이 중이거나 일시 정지했을 때 저장할 수 있습니다.');
      const levelId=current,revision=progressRevision,visit=await game.captureProgressVisit();
      if(progressRevision!==revision||current!==levelId||!canSaveProgress())throw new Error('레벨 이동이나 화면 전환 중에는 저장할 수 없습니다. 다시 시도하세요.');
      const savedGameState={...gameState};
      for(const [key,value] of Object.entries(visit.logic?.variables||{}))if(key.startsWith('game:'))savedGameState[key]=value;
      const savedVisits=new Map(visits);savedVisits.set(levelId,visit);
      const record=progressStore.saveSlot(slot,{levelId,gameState:savedGameState,visits:Object.fromEntries(savedVisits)});
      options.onProgressStatus?.('slot-saved',{slot,record});
      return record;
    }
    function deleteSavedSlot(slot){
      if(!progressStore)throw new Error('이 HTML 게임에는 수동 저장 슬롯이 없습니다.');
      return progressStore.deleteSlot(slot);
    }
    function clearSavedSlots(){
      if(!progressStore)throw new Error('이 HTML 게임에는 수동 저장 슬롯이 없습니다.');
      return progressStore.clearSlots();
    }
    function setGamepadInput(value){
      const accepted=game.setGamepadInput(value);
      if(accepted)lastGamepadInput={...value};
      return accepted;
    }
    return {start,restart,savedProgress,savedSlots,continueSaved,continueSavedSlot,canSaveProgress,saveProgressSlot,deleteSavedSlot,clearSavedSlots,dispose:game.dispose, setInteractionCode:game.setInteractionCode, setInputBindings:game.setInputBindings, setGamepadInput,setCameraMode:game.setCameraMode};
  }

  function newActorSession(){
    const bytes=new Uint8Array(16);
    if(globalThis.crypto?.getRandomValues)globalThis.crypto.getRandomValues(bytes);
    else for(let i=0;i<bytes.length;i++)bytes[i]=Math.floor(Math.random()*256);
    return 'html_'+Array.from(bytes,value=>value.toString(16).padStart(2,'0')).join('');
  }

  window.VibeLevels = {mount};
})();
