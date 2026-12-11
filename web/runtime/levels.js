/* Start and travel through the levels embedded in a standalone game. */
(() => {
  'use strict';

  function mount(container, project, options={}) {
    const multiple = Array.isArray(project.levels);
    if(multiple){
      if(![3,4,5,6,7,8,9,10,13].includes(project.version))throw new Error('프로젝트 형식 버전을 확인하세요.');
      if(project.version>=8&&!Object.hasOwn(project,'projectFunctions'))throw new Error('형식 8 이상 프로젝트에는 projectFunctions 배열이 필요합니다.');
      if(project.version<8&&Object.hasOwn(project,'projectFunctions'))throw new Error('프로젝트 공용 함수는 형식 8에 저장하세요.');
    }
    const authoring=multiple?{projectVersion:project.version,prefabs:project.prefabs||[]}:undefined;
    const projectFunctions=globalThis.VibeComponents.projectFunctions(multiple?(project.version>=8?project.projectFunctions:[]):(options.projectFunctions===undefined?[]:options.projectFunctions),multiple?project.version:10,authoring||{});
    const levels = multiple ? project.levels : [{id:'main', scene:project}];
    const byID = new Map(levels.map(level => [level.id, level.scene]));
    const first = multiple ? project.startLevelId : 'main';
    const visits = new Map();
    const progressStore=options.progressStore||null;
    let current = first,gameState={},quickTransitions=0,transitionTimes=[],uiVisit=0,uiSessionPhase='';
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
      const used = new Set(scene.objects.map(o => o.assetId));
      return {...scene, assets:(project.assets || []).filter(a => used.has(a.id))};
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
      getGameUIConfig:options.gameUI?()=>({...options.gameUI,...(uiSessionPhase?{phase:uiSessionPhase}:{}),levelId:current,visitEpoch:'html:'+current+':'+(++uiVisit),resourceRevision:1,gameState:gameUIState()}):undefined,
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
        const next = sceneFor(target.levelId);
        allowTransition(target.levelId,playTime);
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
    function restart() { beginSession('playing',true); }
    function savedProgress(){return progressStore?.load()??null;}
    function continueSaved(){
      if(!progressStore)throw new Error('이 HTML 게임에는 브라우저 저장 진행 기능이 없습니다.');
      const record=progressStore.load(),next=record&&sceneFor(record.levelId);
      if(!record||!next)throw new Error('이어 할 포털 진행 자료를 찾을 수 없습니다.');
      if(Object.keys(record.visits).some(id=>!byID.has(id)))throw new Error('저장된 방문 레벨이 현재 게임에 없습니다.');
      visits.clear();for(const [id,value] of Object.entries(record.visits))visits.set(id,value);
      gameState={...record.gameState};current=record.levelId;quickTransitions=0;transitionTimes=[];uiSessionPhase='playing';
      options.onLevel?.(next.name,multiple);
      game.enterLevel(next,{gameState});
      game.restoreGamepadInput(lastGamepadInput);
      options.onProgressStatus?.('continued',record);
      return true;
    }
    function setGamepadInput(value){
      const accepted=game.setGamepadInput(value);
      if(accepted)lastGamepadInput={...value};
      return accepted;
    }
    return {start,restart,savedProgress,continueSaved, dispose:game.dispose, setInteractionCode:game.setInteractionCode, setInputBindings:game.setInputBindings, setGamepadInput};
  }

  window.VibeLevels = {mount};
})();
