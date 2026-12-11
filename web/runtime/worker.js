/* The self-contained HTML export runs its game clock inside a dedicated Worker. */
(() => {
  'use strict';
  let simulation, timer, lastTick = 0, awaitingDisplay = false;

  function tick() {
    const now = performance.now();
    simulation.advance((now - lastTick) / 1000);
    lastTick = now;
    if (!awaitingDisplay) {
      postMessage({type:'frame', frame:simulation.snapshot()});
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
        if(data.projectVersion>=13&&scene.logic?.version>=8){
          const compiled=self.VibeRuntimePrograms.validate({version:2,logic:{...scene.logic,version:7},projectFunctions,programs:[]},scene.objects,[]);
          scene={...scene,logic:compiled.logic};projectFunctions=compiled.projectFunctions;
        }
        simulation = self.VibeSimulation.create(scene,data.colliders,projectFunctions);
        lastTick = performance.now();
        tick();
        timer = setInterval(() => {
          try { tick(); } catch (error) { fail(error); }
        }, 1000 / 30);
      } else if (data.type === 'input') {
        // Apply elapsed time under the previous pause/input state.
        tick();
        simulation.input(data.state);
      } else if (data.type === 'ack') {
        awaitingDisplay = false;
      }
    } catch (error) { fail(error); }
  };
})();
