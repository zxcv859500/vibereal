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

  function create(config,world){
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
        fail('shared UI variables must be public primitive values');
      }
    }
    let catalog=config;
    if(own(config,'compiledActions')){
      if(bytes(config.compiledActions)>4*1024*1024)fail('compiled action table exceeds limits');
      const {compiledActions,...visual}=config;catalog=visual;
    }
    if(bytes(catalog)>8*1024*1024)fail('catalog exceeds 8 MiB');
    for(const method of ['start','isStarted','input','advance','snapshot','dispatch','validateActions','bindUIActions','dispose'])if(typeof world?.[method]!=='function')fail('world adapter missing '+method);
    if(world.isStarted())fail('world must defer start before UI initialization');
    const data=copy(config),ui=data.ui;
    if(own(data,'compiledActions')){
      bindCompiledActions(ui,data.levelId,data.compiledActions);
      delete data.compiledActions;
      if(bytes(data)>8*1024*1024)fail('compiled catalog exceeds 8 MiB');
    }
    const projector=layout.createProjector(ui,data.imageSizes);
    const applicable=s=>!s.levels.length||s.levels.includes(data.levelId);
    for(const screen of ui.screens)if(applicable(screen))for(const node of screen.nodes)if(node.onClick?.kind==='actions')node.onClick.actions=copy(world.validateActions(node.onClick.actions));
    const initialVariables={...(data.gameState||{}),...(world.snapshot().logic?.variables||{})};
    // Reject a mistyped carried/current binding before any start rule can
    // mutate the world. Later phases must be valid too, not just the first HUD.
    for(const screen of ui.screens)if(applicable(screen))projector.projectScreen(screen.id,ui.referenceSize[0],ui.referenceSize[1],initialVariables);
    let phase=data.phase??(ui.screens.some(s=>applicable(s)&&s.role==='title')?'title':'playing');
    if(!['title','playing','paused'].includes(phase))fail('invalid phase');
    if(phase==='title'&&!ui.screens.some(s=>applicable(s)&&s.role==='title'))fail('title phase needs an applicable title screen');
    let frame=0,processedSeq=0,transition=null,failure=null,disposed=false,viewport=null;
    let history=new Map(),historyBytes=0,receipts=new Map();
    let held={keys:[],jump:0,interact:0,paused:false};
    world.bindUIActions(data.levelId,ui.screens.filter(applicable).flatMap(screen=>screen.nodes.filter(node=>node.onClick?.kind==='actions').map(node=>({screenId:screen.id,nodeId:node.id,actions:node.onClick.actions}))));
    if(phase!=='title')world.start();

    function live(){if(disposed)fail('visit is disposed');}
    function screens(){
      // HUD is the base, phase UI follows, overlay is the top stratum. Within
      // each stratum authored screen order is paint/input order.
      const roles=phase==='title'?['title','overlay']:phase==='paused'?['hud','pause','overlay']:['hud','overlay'];
      return roles.flatMap(role=>ui.screens.filter(s=>s.role===role&&applicable(s)));
    }
    function suspended(){return phase!=='playing'||!!transition||!!failure;}
    function blocked(){return suspended()||screens().some(s=>s.modal);}
    function sendInput(){world.input({...held,keys:blocked()?[]:held.keys.slice(),blocked:blocked(),paused:held.paused||suspended()});}
    function release(){held={...held,keys:[]};sendInput();}
    function project(snapshot,size=viewport){
      // The host retains game values across levels. A level need not declare
      // every displayed game binding; its actual local values override the
      // carried primitive snapshot where it does own the declaration.
      const variables={...(data.gameState||{}),...(snapshot.logic?.variables||{})};
      return screens().map(s=>projector.projectScreen(s.id,size.width,size.height,variables));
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
    function snapshot(width,height,viewportRevision){
      live();integer(viewportRevision);
      if(!Number.isFinite(width)||!Number.isFinite(height)||width<1||height<1||width>16384||height>16384)fail('invalid viewport');
      if(viewport&&(viewportRevision<viewport.revision||(viewportRevision===viewport.revision&&(width!==viewport.width||height!==viewport.height))))fail('viewport revision must advance when size changes');
      const nextViewport={width,height,revision:viewportRevision};
      const value=world.snapshot(),projections=project(value,nextViewport);
      const entry={phase,viewportRevision,projections};
      if(frame===MaxSequence)fail('frame sequence exhausted');
      const ui={version:1,visitEpoch:data.visitEpoch,resourceRevision:data.resourceRevision,frame:frame+1,viewportRevision,phase,processedSeq,transition,failure,blocksGameplay:blocked(),projections};
      // Budget the complete wire payload, including receipts and identity. A
      // rejected projection must not consume a frame or retire valid hit data.
      if(bytes(ui)>512*1024)fail('UI frame exceeds 512 KiB');
      const size=bytes(entry);
      if(!viewport||viewportRevision!==viewport.revision){history.clear();historyBytes=0;release();}
      viewport=nextViewport;
      history.set(++frame,{entry,size});historyBytes+=size;
      while(history.size>32||historyBytes>MaxHistoryBytes){const key=history.keys().next().value;historyBytes-=history.get(key).size;history.delete(key);}
      return {world:value,ui:copy(ui)};
    }
    function intent(name){
      if(name==='pause'){if(phase!=='playing')return 'notPlaying';phase='paused';release();return null;}
      if(name==='resume'){if(phase!=='paused')return 'notPaused';phase='playing';release();return null;}
      if(name==='newGame'&&phase!=='title')return 'notTitle';
      if(name==='restart'&&phase==='title')return 'notPlaying';
      if(name==='returnToTitle'&&phase==='title')return 'alreadyTitle';
      transition={intent:name,seq:processedSeq+1};release();return null;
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
      let reason=null,action=null,status='applied';
      const displayed=history.get(command.frame)?.entry;
      if(command.visitEpoch!==data.visitEpoch||command.resourceRevision!==data.resourceRevision)reason='staleVisit';
      else if(failure)reason='failedVisit';
      else if(transition)reason='transitionPending';
      else if(!displayed||command.viewportRevision!==viewport?.revision||command.viewportRevision!==displayed.viewportRevision||displayed.phase!==phase)reason='staleDisplay';
      else if(command.kind==='intent')action={kind:'intent',intent:command.intent};
      else {
        const before=hit(displayed.projections,command.x,command.y),now=hit(project(world.snapshot()),command.x,command.y);
        if([before,now].some(h=>h.kind!=='activate'||h.screenId!==command.screenId||h.nodeId!==command.nodeId))reason='notAnActiveButton';
        else action=ui.screens.find(s=>s.id===command.screenId)?.nodes.find(n=>n.id===command.nodeId)?.onClick;
        if(!reason&&!action)reason='noAction';
      }
      if(!reason)try {
        if(action.kind==='intent'){reason=intent(action.intent);if(transition)status='transition';}
        else {
          world.dispatch(copy(action.actions),{levelId:data.levelId,screenId:command.screenId,nodeId:command.nodeId});
          const portal=world.snapshot().portal;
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
    sendInput();
    return {input,advance,snapshot,apply,dispose};
  }
  return {create};
}));
