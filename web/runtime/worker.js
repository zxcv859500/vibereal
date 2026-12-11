/* The self-contained HTML export runs its game clock inside a dedicated Worker. */
(() => {
  'use strict';
  let simulation, uiRuntime=null, timer, lastTick = 0, awaitingDisplay = false;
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
          ?self.VibeSimulationLifecycle.staticContext(scene,data.actorSession,data.levelId,data.colliders,runtimeLifecycle)
          :undefined;
        simulation = self.VibeSimulation.create(scene,data.colliders,projectFunctions,actorContext,{deferStart:!!data.gameUI});
        if(data.gameUI){
          const world={
            start:()=>simulation.start(),isStarted:()=>simulation.isStarted(),
            input:value=>simulation.input(value),advance:dt=>simulation.advance(dt),snapshot:()=>simulation.snapshot(),
            dispatch:(actions,origin)=>simulation.dispatch(actions,origin),validateActions:actions=>simulation.validateActions(actions),
            bindUIActions:(levelId,entries)=>simulation.bindUIActions(levelId,entries),dispose:()=>simulation.dispose()
          };
          uiRuntime=self.VibeGameUIRuntime.create(data.gameUI,world);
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
      }
    } catch (error) { fail(error); }
  };
})();
