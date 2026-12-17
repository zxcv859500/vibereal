/* Authoritative UI state for one engine visit. No renderer, I/O or wall clock.
 * The host owns project-wide resets and level transitions. A transition receipt
 * freezes this visit until the host installs a newly prepared visit; it does
 * not pretend that restarting only the current world is a complete New Game.
 */
(function(root,factory){
  'use strict';
  const api=factory(typeof module==='object'&&module.exports?require('./layout.js'):root.VibeGameUI);
  if(typeof module==='object'&&module.exports)module.exports=api;else root.VibeGameUIRuntime=api;
}(typeof globalThis!=='undefined'?globalThis:this,function(layout){
  'use strict';
  const own=(v,k)=>Object.hasOwn(v,k),copy=v=>JSON.parse(JSON.stringify(v));
  const MaxSequence=Number.MAX_SAFE_INTEGER-1,MaxHistoryBytes=8*1024*1024;
  const intents=['newGame','pause','resume','restart','returnToTitle'];
  const MaxCheckpointBytes=1024*1024,checkpointSources=new WeakMap(),checkpointCandidates=new WeakMap(),checkpointRuntimes=new WeakMap();
  function fail(message){throw new Error('Game UI runtime: '+message);}
  function object(v){if(!v||Object.prototype.toString.call(v)!=='[object Object]')fail('object required');}
  function fields(v,required,optional=[]){object(v);for(const k of Object.keys(v))if(!required.includes(k)&&!optional.includes(k))fail('unknown field '+k);for(const k of required)if(!own(v,k))fail('missing field '+k);}
  function integer(v,min=1){if(!Number.isSafeInteger(v)||v<min||v>MaxSequence)fail('invalid sequence or revision');}
  function identifier(v){if(typeof v!=='string'||!/^[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(v))fail('invalid identifier');}
  function identity(v){if(typeof v!=='string'||v.length<1||v.length>128||/[^A-Za-z0-9_:.-]/.test(v))fail('invalid visit epoch');}
  function hit(projections,x,y){for(let i=projections.length-1;i>=0;i--){const r=layout.hitTest(projections[i],x,y);if(r.kind!=='pass')return r;}return {kind:'pass'};}
  function bytes(v){return new TextEncoder().encode(JSON.stringify(v)).length;}
  function errorMessage(error){
    let result='',count=0;
    for(const char of String(error?.message??error)){
      if(count++===1024)break;
      const unit=char.charCodeAt(0);
      result+=char.length===1&&unit>=0xd800&&unit<=0xdfff?'\ufffd':char;
    }
    return result||'게임 UI 행동 실행에 실패했습니다.';
  }
  function boundedStringList(value){
    if(!Array.isArray(value)||value.length>8)return false;
    const lines=[];
    for(let i=0;i<value.length;i++){
      if(!own(value,i)||typeof value[i]!=='string'||Array.from(value[i]).length>120||/[\uD800-\uDFFF]/u.test(value[i]))return false;
      lines.push(value[i]);
    }
    return Array.from(lines.join('\n')).length<=1024;
  }
  function projectionVariables(screen,variables){
    const displayed=Object.create(null);
    for(const node of screen.nodes)for(const binding of Object.values(node.bindings||{})){
      if(!own(variables,binding.variable))continue;
      const value=variables[binding.variable];
      // A gameplay collection may grow beyond the compact journal widget's
      // display budget. Keep the game state and use the authored fallback.
      if(binding.type==='stringList'&&!boundedStringList(value))continue;
      displayed[binding.variable]=value;
    }
    return displayed;
  }

  function bindCompiledActions(ui,levelId,table){
    fields(table,['version','actionVersion','entries']);
    if(table.version!==1||table.actionVersion!==7)fail('unsupported compiled action table');
    if(!Array.isArray(table.entries)||table.entries.length>512||bytes(table)>4*1024*1024)fail('compiled action table exceeds limits');
    const pending=new Map();
    for(const entry of table.entries){
      fields(entry,['screenId','nodeId','actions']);identifier(entry.screenId);identifier(entry.nodeId);
      if(!Array.isArray(entry.actions)||entry.actions.length<1||entry.actions.length>16)fail('compiled actions must contain 1..16 actions');
      const key=JSON.stringify([entry.screenId,entry.nodeId]);
      if(pending.has(key))fail('duplicate compiled UI action target');pending.set(key,entry.actions);
    }
    for(const screen of ui.screens)if(!screen.levels.length||screen.levels.includes(levelId)){
      for(const node of screen.nodes)if(node.onClick?.kind==='actions'){
        const key=JSON.stringify([screen.id,node.id]);
        if(!pending.has(key))fail('missing compiled UI action target');
        node.onClick.actions=pending.get(key);pending.delete(key);
      }
    }
    if(pending.size)fail('compiled UI actions target an inapplicable or non-action node');
  }

  function validateConfig(config){
    fields(config,['ui','imageSizes','levelId','visitEpoch','resourceRevision'],['phase','gameState','compiledActions']);
    identifier(config.levelId);identity(config.visitEpoch);integer(config.resourceRevision);
    layout.validateUI(config.ui,config.imageSizes);
    if(own(config,'gameState')){
      object(config.gameState);
      for(const [key,value] of Object.entries(config.gameState)){
        if(!/^game:[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(key))fail('invalid shared variable key');
        if(typeof value==='boolean')continue;
        if(typeof value==='number'&&Number.isFinite(value))continue;
        if(typeof value==='string'&&Array.from(value).length<=160&&!/[\uD800-\uDFFF]/u.test(value))continue;
        if(boundedStringList(value))continue;
        fail('shared UI variables must be public primitive or bounded string-list values');
      }
    }
    let catalog=config;
    if(own(config,'compiledActions')){
      if(bytes(config.compiledActions)>4*1024*1024)fail('compiled action table exceeds limits');
      const {compiledActions,...visual}=config;catalog=visual;
    }
    if(bytes(catalog)>8*1024*1024)fail('catalog exceeds 8 MiB');
  }

  function checkWorld(world,prepared=false){
    for(const method of ['start','isStarted','input','advance','snapshot','dispatch','validateActions','bindUIActions','dispose',...(prepared?['preview','checkCheckpointInput']:[])])if(typeof world?.[method]!=='function')fail('world adapter missing '+method);
  }

  function prepareCatalog(config,validateActions){
    const data=copy(config),ui=data.ui;
    if(own(data,'compiledActions')){
      bindCompiledActions(ui,data.levelId,data.compiledActions);
      delete data.compiledActions;
      if(bytes(data)>8*1024*1024)fail('compiled catalog exceeds 8 MiB');
    }
    const projector=layout.createProjector(ui,data.imageSizes);
    const applicable=s=>!s.levels.length||s.levels.includes(data.levelId);
    for(const screen of ui.screens)if(applicable(screen))for(const node of screen.nodes)if(node.onClick?.kind==='actions')node.onClick.actions=copy(validateActions(node.onClick.actions));
    return {data,ui,projector,applicable};
  }

  function sourceActions(source){
    return {levelId:source.data.levelId,entries:copy(source.ui.screens.filter(source.applicable).flatMap(screen=>screen.nodes.filter(node=>node.onClick?.kind==='actions').map(node=>({screenId:screen.id,nodeId:node.id,actions:node.onClick.actions}))))};
  }
  function create(config,world){
    validateConfig(config);checkWorld(world);
    if(world.isStarted())fail('world must defer start before UI initialization');
    const source=prepareCatalog(config,actions=>world.validateActions(actions));
    const initial=world.snapshot(),variables={...(config.gameState||{}),...(initial.logic?.variables||{})};
    for(const screen of source.ui.screens)if(source.applicable(screen))for(const node of screen.nodes)if(node.onClick?.kind==='branch'&&typeof variables[node.onClick.variable]!=='boolean')fail('branch condition must be a declared boolean variable');
    return makeRuntime(source,world).runtime;
  }

  function makeRuntime(source,world,restored,owner){
    const {ui,projector,applicable}=source;
    const data=restored?{...source.data,visitEpoch:owner.visitEpoch,resourceRevision:owner.resourceRevision,gameState:{...restored.gameState}}:source.data;
    const initialSnapshot=restored?world.preview():world.snapshot();
    const initialVariables={...(data.gameState||{}),...(initialSnapshot.logic?.variables||{})};
    // Reject a mistyped carried/current binding before any start rule can
    // mutate the world. Later phases must be valid too, not just the first HUD.
    for(const screen of ui.screens)if(applicable(screen))projector.projectScreen(screen.id,ui.referenceSize[0],ui.referenceSize[1],projectionVariables(screen,initialVariables));
    let phase=restored?.phase??data.phase??(ui.screens.some(s=>applicable(s)&&s.role==='title')?'title':'playing');
    let activePauseScreenId=restored?.activePauseScreenId??'';
    if(!['title','playing','paused'].includes(phase))fail('invalid phase');
    if(phase==='title'&&!ui.screens.some(s=>applicable(s)&&s.role==='title'))fail('title phase needs an applicable title screen');
    let frame=0,processedSeq=0,transition=null,failure=null,disposed=false,viewport=restored?{...owner.viewport}:null;
    let operationDepth=0,pending=!!restored;
    let history=new Map(),historyBytes=0,receipts=new Map();
    let held=restored?{...restored.held,keys:restored.held.keys.slice()}:{keys:[],jump:0,interact:0,paused:false};
    if(!restored){
      const actions=sourceActions(source);world.bindUIActions(actions.levelId,actions.entries);
      if(phase!=='title')world.start();
    }

    function live(){if(disposed)fail('visit is disposed');if(pending)fail('checkpoint candidate is not active');}
    function operation(fn){operationDepth++;try{return fn();}finally{operationDepth--;}}
    function screens(){
      // HUD is the base, phase UI follows, overlay is the top stratum. Within
      // each stratum authored screen order is paint/input order.
      const roles=phase==='title'?['title','overlay']:phase==='paused'?['hud','pause','overlay']:['hud','overlay'];
      return roles.flatMap(role=>role==='pause'&&activePauseScreenId
        ?ui.screens.filter(s=>s.id===activePauseScreenId&&applicable(s))
        :ui.screens.filter(s=>s.role===role&&applicable(s)));
    }
    function suspended(){return phase!=='playing'||!!transition||!!failure;}
    function blocked(){return suspended()||screens().some(s=>s.modal);}
    function sendInput(){world.input({...held,keys:blocked()?[]:held.keys.slice(),blocked:blocked(),paused:held.paused||suspended()});}
    function release(){held={...held,keys:[]};sendInput();}
    function project(snapshot,size=viewport){
      // The host retains game values across levels. A level need not declare
      // every displayed game binding; its actual local values override the
      // carried snapshot where it does own the declaration. Only values read
      // by this screen cross the isolated projection boundary.
      const variables={...(data.gameState||{}),...(snapshot.logic?.variables||{})};
      return screens().map(s=>projector.projectScreen(s.id,size.width,size.height,projectionVariables(s,variables)));
    }
    function input(state){
      live();object(state);
      if(!Array.isArray(state.keys)||state.keys.some(k=>typeof k!=='string')||typeof state.paused!=='boolean')fail('invalid input');
      integer(state.jump,0);integer(state.interact,0);
      if(state.jump<held.jump||state.interact<held.interact)fail('input counters went backwards');
      held={keys:state.keys.slice(),jump:state.jump,interact:state.interact,paused:state.paused};
      sendInput();
    }
    function advance(dt){live();sendInput();if(!suspended()&&!held.paused)world.advance(dt);}
    function frameData(value,size,nextFrame){
      const projections=project(value,size),entry={phase,viewportRevision:size.revision,projections};
      if(nextFrame>MaxSequence)fail('frame sequence exhausted');
      const ui={version:1,visitEpoch:data.visitEpoch,resourceRevision:data.resourceRevision,frame:nextFrame,viewportRevision:size.revision,phase,processedSeq,transition,failure,blocksGameplay:blocked(),projections};
      // A staged preview and ordinary snapshot use the same frame budget.
      if(bytes(ui)>512*1024)fail('UI frame exceeds 512 KiB');
      return {value,ui,entry,size:bytes(entry)};
    }
    function snapshot(width,height,viewportRevision){
      live();integer(viewportRevision);
      if(!Number.isFinite(width)||!Number.isFinite(height)||width<1||height<1||width>16384||height>16384)fail('invalid viewport');
      if(viewport&&(viewportRevision<viewport.revision||(viewportRevision===viewport.revision&&(width!==viewport.width||height!==viewport.height))))fail('viewport revision must advance when size changes');
      const nextViewport={width,height,revision:viewportRevision},staged=frameData(world.snapshot(),nextViewport,frame+1);
      // Preserve the normal visit's viewport/input and hit-history semantics.
      if(!viewport||viewportRevision!==viewport.revision){history.clear();historyBytes=0;release();}
      viewport=nextViewport;
      history.set(++frame,{entry:staged.entry,size:staged.size});historyBytes+=staged.size;
      while(history.size>32||historyBytes>MaxHistoryBytes){const key=history.keys().next().value;historyBytes-=history.get(key).size;history.delete(key);}
      return {world:staged.value,ui:copy(staged.ui)};
    }
    function intent(name){
      if(name==='pause'){if(phase!=='playing')return 'notPlaying';phase='paused';activePauseScreenId='';release();return null;}
      if(name==='resume'){if(phase!=='paused')return 'notPaused';phase='playing';activePauseScreenId='';release();return null;}
      if(name==='newGame'&&phase!=='title')return 'notTitle';
      if(name==='restart'&&phase==='title')return 'notPlaying';
      if(name==='returnToTitle'&&phase==='title')return 'alreadyTitle';
      transition={intent:name,seq:processedSeq+1};release();return null;
    }
    function showScreen(id){
      if(phase!=='playing'&&phase!=='paused')return 'notPlaying';
      const target=ui.screens.find(s=>s.id===id&&applicable(s)&&s.role==='pause'&&s.modal);
      if(!target)return 'screenUnavailable';
      phase='paused';activePauseScreenId=id;release();return null;
    }
    function apply(command){
      live();
      const common=['seq','visitEpoch','resourceRevision','frame','viewportRevision','kind'];
      fields(command,common,command.kind==='activate'?['screenId','nodeId','x','y']:['intent']);
      for(const key of ['seq','resourceRevision','frame','viewportRevision'])integer(command[key]);identity(command.visitEpoch);
      if(command.kind==='activate'){
        for(const key of ['screenId','nodeId'])identifier(command[key]);
        for(const key of ['x','y'])if(typeof command[key]!=='number'||!Number.isFinite(command[key]))fail('invalid pointer');
      }else if(command.kind!=='intent'||!intents.includes(command.intent))fail('invalid intent');
      // Canonical field order makes retransmission independent of JSON key order.
      const signature=JSON.stringify(Object.fromEntries(Object.keys(command).sort().map(k=>[k,command[k]])));
      if(command.seq<=processedSeq){
        const previous=receipts.get(command.seq);
        if(!previous)fail('receipt expired; do not replay old events');
        if(previous.signature!==signature)fail('event ID reused with different contents');
        return copy(previous.receipt);
      }
      if(command.seq!==processedSeq+1)fail('event sequence gap');
      let reason=null,action=null,status='applied',currentSnapshot=null;
      const displayed=history.get(command.frame)?.entry;
      if(command.visitEpoch!==data.visitEpoch||command.resourceRevision!==data.resourceRevision)reason='staleVisit';
      else if(failure)reason='failedVisit';
      else if(transition)reason='transitionPending';
      else if(!displayed||command.viewportRevision!==viewport?.revision||command.viewportRevision!==displayed.viewportRevision||displayed.phase!==phase)reason='staleDisplay';
      else if(command.kind==='intent')action={kind:'intent',intent:command.intent};
      else {
        currentSnapshot=typeof world.preview==='function'?world.preview():world.snapshot();const before=hit(displayed.projections,command.x,command.y),now=hit(project(currentSnapshot),command.x,command.y);
        if([before,now].some(h=>h.kind!=='activate'||h.screenId!==command.screenId||h.nodeId!==command.nodeId))reason='notAnActiveButton';
        else action=ui.screens.find(s=>s.id===command.screenId)?.nodes.find(n=>n.id===command.nodeId)?.onClick;
        if(!reason&&!action)reason='noAction';
      }
      if(!reason)try {
        if(action.kind==='intent'){reason=intent(action.intent);if(transition)status='transition';}
        else if(action.kind==='screen')reason=showScreen(action.screenId);
        else if(action.kind==='branch'){
          const variables={...(data.gameState||{}),...(currentSnapshot?.logic?.variables||{})},value=variables[action.variable];
          if(typeof value!=='boolean')reason='branchConditionUnavailable';
          else reason=showScreen(value?action.trueScreenId:action.falseScreenId);
        }
        else {
          world.dispatch(copy(action.actions),{levelId:data.levelId,screenId:command.screenId,nodeId:command.nodeId});
          const portal=typeof world.pendingPortal==='function'?world.pendingPortal():typeof world.preview==='function'?world.preview().portal:world.snapshot().portal;
          if(portal){transition={intent:'portal',seq:processedSeq+1,portal:copy(portal)};status='transition';release();}
        }
      }catch(error){failure=errorMessage(error);status='failed';release();}
      if(reason)status='rejected';
      processedSeq=command.seq;
      const receipt={seq:processedSeq,visitEpoch:data.visitEpoch,status,phase,...(reason?{reason}:{}),...(status==='failed'?{message:failure}:{}),...(status==='transition'?{transition:copy(transition)}:{})};
      receipts.set(processedSeq,{signature,receipt});if(receipts.size>64)receipts.delete(receipts.keys().next().value);
      // Deliver this receipt through reliable transport before retiring a
      // portal/reset visit. A frame-only ACK can be lost during replacement.
      return copy(receipt);
    }
    function dispose(){if(disposed)return;disposed=true;history.clear();receipts.clear();historyBytes=0;world.dispose();}
    function captureCheckpoint(options){
      live();
      if(operationDepth||transition||failure)fail('checkpoint requires a stable UI boundary');
      options=options===undefined?{}:options;checkpointFields(options,[],['budget']);
      validateCheckpointHeld(held);
      const value={version:1,levelId:data.levelId,sourceVisitEpoch:data.visitEpoch,phase,worldStarted:world.isStarted(),gameState:{...(data.gameState||{})},held:{...held,keys:held.keys.slice()}};
      if(activePauseScreenId)value.activePauseScreenId=activePauseScreenId;
      validateCheckpoint(value,source);
      return checkpointCodec().encode(value,{maxBytes:MaxCheckpointBytes,budget:options.budget});
    }
    const runtime={
      input(value){return operation(()=>input(value));},
      advance(dt){return operation(()=>advance(dt));},
      snapshot(width,height,revision){return operation(()=>snapshot(width,height,revision));},
      apply(command){return operation(()=>apply(command));},
      dispose(){return operation(dispose);},
      captureCheckpoint
    };
    checkpointRuntimes.set(runtime,{world,live});
    if(restored){
      world.checkCheckpointInput({...held,keys:blocked()?[]:held.keys.slice(),paused:held.paused||suspended(),blocked:blocked()});
      // Allocate and validate everything before the coordinator consumes us.
      // Preview is independent from the private projection retained for hits.
      const staged=frameData(initialSnapshot,viewport,1);
      const stagedHistory=new Map([[1,{entry:staged.entry,size:staged.size}]]);
      const result={runtime,preview:{world:staged.value,ui:copy(staged.ui)},inputBaseline:Object.freeze({jump:held.jump,interact:held.interact})};
      return {
        result,
        consume(){history=stagedHistory;historyBytes=staged.size;frame=1;pending=false;return result;},
        retire(){disposed=true;pending=false;history.clear();receipts.clear();historyBytes=0;}
      };
    }
    sendInput();
    return {runtime};
  }

  function checkpointCodec(){
    const codec=globalThis.VibeCheckpointCodec;
    if(!codec||typeof codec.encode!=='function'||typeof codec.decode!=='function'||typeof codec.transaction!=='function')fail('checkpoint codec is unavailable');
    return codec;
  }
  function checkpointFields(value,required,optional=[]){
    if(!value||typeof value!=='object'||Array.isArray(value)||![Object.prototype,null].includes(Object.getPrototypeOf(value)))fail('checkpoint object required');
    const keys=Reflect.ownKeys(value);
    for(const key of keys){
      const property=Object.getOwnPropertyDescriptor(value,key);
      if(typeof key!=='string'||!required.includes(key)&&!optional.includes(key)||!property?.enumerable||!own(property,'value'))fail('invalid checkpoint field');
    }
    for(const key of required)if(!own(value,key))fail('missing checkpoint field '+key);
  }
  function validateCheckpoint(value,source){
    checkpointFields(value,['version','levelId','sourceVisitEpoch','phase','worldStarted','gameState','held'],['activePauseScreenId']);
    if(value.version!==1||value.levelId!==source.data.levelId)fail('checkpoint version or level mismatch');
    identity(value.sourceVisitEpoch);
    if(!['title','playing','paused'].includes(value.phase)||typeof value.worldStarted!=='boolean'||(value.phase==='title')===value.worldStarted)fail('checkpoint phase and start state disagree');
    if(value.phase==='title'&&!source.ui.screens.some(screen=>source.applicable(screen)&&screen.role==='title'))fail('title phase needs an applicable title screen');
    if(own(value,'activePauseScreenId')){
      identifier(value.activePauseScreenId);
      if(value.phase!=='paused'||!source.ui.screens.some(screen=>screen.id===value.activePauseScreenId&&source.applicable(screen)&&screen.role==='pause'&&screen.modal))fail('checkpoint dialogue page is unavailable');
    }
    validateCheckpointHeld(value.held);
    if(!value.gameState||typeof value.gameState!=='object'||Array.isArray(value.gameState))fail('checkpoint shared variables must be an object');
    checkpointFields(value.gameState,[],Object.keys(value.gameState));
    for(const [key,item] of Object.entries(value.gameState)){
      if(!/^game:[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(key))fail('invalid shared variable key');
      if(typeof item==='boolean'||typeof item==='number'&&Number.isFinite(item))continue;
      if(typeof item==='string'&&Array.from(item).length<=160&&!/[\uD800-\uDFFF]/u.test(item))continue;
      if(boundedStringList(item))continue;
      fail('shared UI variables must be public primitive or bounded string-list values');
    }
  }
  function validateCheckpointHeld(held){
    checkpointFields(held,['keys','jump','interact','paused']);
    if(!Array.isArray(held.keys)||Object.getPrototypeOf(held.keys)!==Array.prototype||held.keys.length>128||typeof held.paused!=='boolean')fail('invalid checkpoint held input');
    for(let index=0;index<held.keys.length;index++)if(!own(held.keys,index)||typeof held.keys[index]!=='string'||held.keys[index].length>64)fail('checkpoint keys exceed bounded string policy');
    integer(held.jump,0);integer(held.interact,0);
    if(Object.is(held.jump,-0)||Object.is(held.interact,-0))fail('checkpoint input counters cannot be negative zero');
  }
  function checkpointWorld(runtime){
    const saved=checkpointRuntimes.get(runtime);if(!saved)fail('actual UI runtime required');
    saved.live();return saved.world;
  }
  function prepareCheckpointSource(config,validateActions){
    if(typeof validateActions!=='function')fail('checkpoint action validator required');
    validateConfig(config);
    const source=prepareCatalog(config,validateActions),token=Object.freeze(Object.create(null));
    checkpointSources.set(token,source);return token;
  }
  function checkpointSourceActions(token){
    const source=checkpointSources.get(token);if(!source)fail('checkpoint source token required');
    return sourceActions(source);
  }
  function prepareCheckpoint(options){
    checkpointFields(options,['source','world','checkpoint','owner'],['budget']);
    const source=checkpointSources.get(options.source);if(!source)fail('checkpoint source token required');
    const codec=checkpointCodec();
    return codec.transaction(options.budget,()=>{
      const owner=options.owner;checkpointFields(owner,['visitEpoch','resourceRevision','viewport']);
      identity(owner.visitEpoch);integer(owner.resourceRevision);
      checkpointFields(owner.viewport,['width','height','revision']);integer(owner.viewport.revision);
      if(!Number.isFinite(owner.viewport.width)||!Number.isFinite(owner.viewport.height)||owner.viewport.width<1||owner.viewport.height<1||owner.viewport.width>16384||owner.viewport.height>16384)fail('invalid checkpoint viewport');
      const value=codec.decode(options.checkpoint,{maxBytes:MaxCheckpointBytes,budget:options.budget});
      validateCheckpoint(value,source);
      if(value.sourceVisitEpoch===owner.visitEpoch)fail('a fresh checkpoint visit epoch is required');
      checkWorld(options.world,true);
      if(options.world.isStarted()!==value.worldStarted)fail('checkpoint world start state mismatch');
      const prepared=makeRuntime(source,options.world,value,owner),token=Object.freeze(Object.create(null));
      checkpointCandidates.set(token,prepared);return token;
    });
  }
  function consumeCheckpoint(token){
    const prepared=checkpointCandidates.get(token);if(!prepared)fail('unconsumed checkpoint candidate required');
    checkpointCandidates.delete(token);return prepared.consume();
  }
  function disposeCheckpoint(token){
    const prepared=checkpointCandidates.get(token);if(!prepared)fail('unconsumed checkpoint candidate required');
    checkpointCandidates.delete(token);prepared.retire();
  }
  return {create,checkpointWorld,prepareCheckpointSource,checkpointSourceActions,prepareCheckpoint,consumeCheckpoint,disposeCheckpoint};
}));
