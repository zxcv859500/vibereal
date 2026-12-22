/* The self-contained HTML export runs its game clock inside a dedicated Worker. */
(() => {
  'use strict';
  let simulation, uiRuntime=null, timer, lastTick = 0, awaitingDisplay = false;
  let savegameBasis=null,savegameIdentity=null,savegameDeclarations=null,portalCatalog=null;
  let uiViewport={width:1,height:1,revision:1};

  function publishFrame(type='frame', receipt) {
    const frame=simulation.snapshot();
    if(frame.portal&&frame.visit&&typeof simulation.generationOrigins==='function')frame.visit.generationHistory=simulation.generationOrigins();
    const ui=uiRuntime?.snapshot(uiViewport.width,uiViewport.height,uiViewport.revision).ui;
    postMessage({type,frame,...(ui?{ui}:{}),...(receipt?{receipt}:{})});
  }

  function tick() {
    const now = performance.now();
    const elapsed=(now-lastTick)/1000;
    if(uiRuntime)uiRuntime.advance(elapsed);else simulation.advance(elapsed);
    lastTick = now;
    if (!awaitingDisplay) {
      publishFrame();
      awaitingDisplay = true;
    }
  }
  function fail(error) {
    clearInterval(timer);
    postMessage({type:'error',message:error.message});
    self.close();
  }
  self.onmessage = ({data}) => {
    try {
      if (data.type === 'start') {
        let scene=data.scene,projectFunctions=data.projectFunctions;
        savegameBasis=null;savegameIdentity=null;savegameDeclarations=null;portalCatalog=null;
        if(data.uiViewport)uiViewport=data.uiViewport;
        let runtimeLifecycle;
        if(data.runtimeLevel){
          if(data.projectVersion!==13||!data.actorSession||!data.levelId)throw new Error('HTML 동적 액터 실행 문맥이 없습니다.');
          const compiled=self.VibeRuntimePrograms.validate(data.runtimeLevel.behavior,scene.objects,data.runtimeLevel.prototypes);
          scene={...scene,logic:compiled.logic};projectFunctions=compiled.projectFunctions;
          runtimeLifecycle={prototypes:data.runtimeLevel.prototypes,programs:compiled.programs,...(data.runtimeLevel.renderBudget?{renderBudget:data.runtimeLevel.renderBudget}:{})};
        }else if(data.projectVersion>=13&&scene.logic?.version>=8){
          const compiled=self.VibeRuntimePrograms.validate({version:2,logic:{...scene.logic,version:7},projectFunctions,programs:[]},scene.objects,[]);
          scene={...scene,logic:compiled.logic};projectFunctions=compiled.projectFunctions;
        }
        const actorContext=data.actorSession&&data.levelId
          ?self.VibeSimulationLifecycle.staticContext(scene,data.actorSession,data.levelId,data.colliders,runtimeLifecycle,data.authoringProjectVersion||13)
          :undefined;
        if(data.savegameBasis){
          if(!actorContext||!data.checkpointPortalCatalog||!self.VibeCheckpointIdentity||!self.VibeWorldCheckpoint)throw new Error('HTML 전체 저장 체크포인트 자료가 없습니다.');
          savegameBasis=data.savegameBasis;
          savegameIdentity=self.VibeCheckpointIdentity.createBasis(savegameBasis.identity);
          savegameDeclarations=self.VibeCheckpointIdentity.createBindingBasis(savegameIdentity,savegameBasis.declarations);
          portalCatalog=data.checkpointPortalCatalog;
        }
        if(data.checkpoint){
          if(!savegameIdentity||!savegameDeclarations||!data.actorSession||!Array.isArray(portalCatalog))throw new Error('HTML 체크포인트 복원 원본이 없습니다.');
          const candidate=self.VibeWorldCheckpoint.prepare({checkpoint:data.checkpoint,source:scene,context:actorContext,basis:savegameIdentity,
            declarations:savegameDeclarations,targetSession:data.actorSession,portalCatalog,colliders:data.colliders,projectFunctions,
            ...(data.gameUI?{ui:{config:data.gameUI,owner:{visitEpoch:data.gameUI.visitEpoch,resourceRevision:data.gameUI.resourceRevision,viewport:uiViewport}}}:{})});
          const restored=self.VibeWorldCheckpoint.consumeCandidate(candidate);
          simulation=restored.world;uiRuntime=restored.runtime;
        }else{
          simulation = self.VibeSimulation.create(scene,data.colliders,projectFunctions,actorContext,{deferStart:!!data.gameUI});
        }
        if(data.gameUI&&!data.checkpoint){
          uiRuntime=self.VibeGameUIRuntime.create(data.gameUI,simulation);
        }
        lastTick = performance.now();
        tick();
        timer = setInterval(() => {
          try { tick(); } catch (error) { fail(error); }
        }, 1000 / 30);
      } else if (data.type === 'input') {
        // Apply elapsed time under the previous pause/input state.
        tick();
        if(uiRuntime)uiRuntime.input(data.state);else simulation.input(data.state);
      } else if (data.type === 'ack') {
        awaitingDisplay = false;
      } else if(data.type==='uiViewport'){
        uiViewport=data.viewport;
      } else if(data.type==='uiCommand'){
        if(!uiRuntime)throw new Error('이 게임에는 Game UI가 없습니다.');
        const receipt=uiRuntime.apply(data.command);
        publishFrame('uiReceipt',receipt);
      } else if(data.type==='captureProgressVisit'){
        try{
          const visit=simulation.captureProgressVisit();
          if(typeof simulation.generationOrigins==='function')visit.generationHistory=simulation.generationOrigins();
          postMessage({type:'captureProgressVisitResult',requestId:data.requestId,visit});
        }
        catch(error){postMessage({type:'captureProgressVisitResult',requestId:data.requestId,error:error.message});}
      } else if(data.type==='captureWorldCheckpoint'){
        try{
          if(!savegameBasis||!savegameIdentity||!savegameDeclarations||!portalCatalog)throw new Error('이 HTML 게임에는 전체 체크포인트 저장 자료가 없습니다.');
          const frame=simulation.snapshot(),contentHash=self.VibeCheckpointIdentity.currentContentHash(savegameIdentity);
          const catalogHash=self.VibeCheckpointIdentity.currentCatalogHash(savegameIdentity,frame.registry?.levelId);
          if(!catalogHash||!frame.registry?.session)throw new Error('현재 레벨의 저장 identity가 없습니다.');
          const checkpoint=self.VibeWorldCheckpoint.capture({world:simulation,contentHash,catalogHash,runtime:uiRuntime||undefined,identityLevels:data.identityLevels||[]});
          const ui=uiRuntime?.snapshot(uiViewport.width,uiViewport.height,uiViewport.revision).ui;
          postMessage({type:'captureWorldCheckpointResult',requestId:data.requestId,result:{checkpoint,sourceSession:frame.registry.session,phase:ui?.phase||'playing'}});
        }catch(error){postMessage({type:'captureWorldCheckpointResult',requestId:data.requestId,error:error.message});}
      }
    } catch (error) { fail(error); }
  };
})();
