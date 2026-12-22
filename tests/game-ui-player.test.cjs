'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/value_types','scene/components','scene/format','physics','runtime/behavior','runtime/simulation','runtime/checkpoint_codec'])require('../web/'+name+'.js');
const layout=require('../web/game-ui/layout.js'),gameUIRuntime=require('../web/game-ui/runtime.js'),player=require('../web/game-ui/player.js');

function node(id,type,parent,position,size){
  const value={id,name:id,type,parent,rect:{anchor:[0,0],pivot:[0,0],position,size},visible:true,enabled:true,hitTest:type==='button'?'auto':'none'};
  if(type==='container')Object.assign(value,{layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000080'});
  if(type==='button')Object.assign(value,{text:id,fontSize:16,color:'#ffffffff',align:'center',wrap:false,background:'#123456ff'});
  return value;
}
function screen(id,role,modal,buttonAction){
  return {id,name:id,role,modal,levels:['A'],root:'root',nodes:[node('root','container','',[0,0],[100,100]),{...node('button','button','root',[10,10],[40,20]),onClick:buttonAction}]};
}
function ui(){return {version:5,referenceSize:[100,100],images:[],screens:[
  screen('hud','hud',false,{kind:'screen',screenId:'pause'}),
  screen('pause','pause',true,{kind:'intent',intent:'resume'})
]};}

function workerHarness({generationHistory=null,portalFrame=false}={}){
  const messages=[],variables={'game:flag':false,'level:count':0};let started=false,lastInput={paused:false},ticks=0,onTick=null,clock=0;
  const world={
    start(){started=true;return true;},isStarted(){return started;},
    input(value){lastInput={...value};},advance(dt){if(started&&!lastInput.paused)ticks+=dt;},
    snapshot(){const frame={playTime:ticks,logic:{variables:{...variables}}};if(portalFrame)Object.assign(frame,{portal:{levelId:'B',actorId:'arrival'},visit:{lifecycle:{registry:{},placements:[],camera:{},collected:0}}});return frame;},
    captureProgressVisit(){return {hidden:['blue-key'],logic:{variables:{...variables}}};},
    ...(generationHistory?{generationOrigins(){return generationHistory;}}:{}),
    dispatch(actions){for(const action of actions)if(action.type==='add')variables[action.variable]+=action.value;},
    validateActions(actions){return actions;},bindUIActions(){},dispose(){},
  };
  const context={
    performance:{now(){clock+=16;return clock;}},setInterval(fn){onTick=fn;return 1;},clearInterval(){},
    postMessage(value){messages.push(value);},close(){},VibeSimulation:{create(_scene,_colliders,_functions,_context,options){assert.equal(options.deferStart,true);return world;}},
    VibeRuntimePrograms:{validate(value){return {logic:value.logic,projectFunctions:value.projectFunctions};}},
    VibeSimulationLifecycle:{staticContext(){return {}; }},VibeGameUIRuntime:gameUIRuntime,
  };
  context.self=context;
  vm.runInNewContext(fs.readFileSync(require.resolve('../web/runtime/worker.js'),'utf8'),context);
  return {messages,world,variables,send:data=>context.onmessage({data}),tick(){onTick?.();},get lastInput(){return lastInput;}};
}

test('standalone worker runs the real Game UI visit and returns screen navigation receipts',()=>{
  const h=workerHarness();
  h.send({type:'start',scene:{logic:{version:8}},colliders:[],projectFunctions:[],projectVersion:13,
    gameUI:{ui:ui(),imageSizes:{},levelId:'A',visitEpoch:'html:A:1',resourceRevision:1},uiViewport:{width:100,height:100,revision:1}});
  assert.equal(h.world.isStarted(),true,'playing UI starts the simulation after bindings are installed');
  let frame=h.messages.find(message=>message.type==='frame');
  assert.ok(frame?.ui);assert.equal(frame.ui.projections[0].screenId,'hud');
  const initialButton=frame.ui.projections[0].nodes.find(item=>item.id==='button');
  assert.equal(layout.hitTest(frame.ui.projections[0],initialButton.rect[0]+1,initialButton.rect[1]+1).kind,'activate',JSON.stringify(frame.ui.projections[0]));
  const activate=(snapshot,seq,screenId)=>{
    const projection=snapshot.ui.projections.find(item=>item.screenId===screenId),button=projection.nodes.find(item=>item.id==='button');
    h.send({type:'uiCommand',command:{seq,visitEpoch:snapshot.ui.visitEpoch,resourceRevision:snapshot.ui.resourceRevision,
      frame:snapshot.ui.frame,viewportRevision:snapshot.ui.viewportRevision,kind:'activate',screenId,nodeId:'button',
      x:button.rect[0]+1,y:button.rect[1]+1}});
    return h.messages.at(-1);
  };
  const opened=activate(frame,1,'hud');
  assert.equal(opened.type,'uiReceipt');assert.equal(opened.receipt.status,'applied',JSON.stringify(opened.receipt));
  assert.equal(opened.ui.phase,'paused');assert.equal(h.lastInput.paused,true,'modal UI blocks gameplay input and world time');
  const resumed=activate(opened,2,'pause');
  assert.equal(resumed.receipt.status,'applied');assert.equal(resumed.ui.phase,'playing');
  assert.equal(h.lastInput.paused,false);
});

test('standalone title phase renders without starting the world or advancing its clock',()=>{
  const h=workerHarness(),title=screen('title','title',true,{kind:'intent',intent:'newGame'}),titleUI=ui();
  titleUI.version=2;titleUI.screens=[title];
  h.send({type:'start',scene:{logic:{version:8}},colliders:[],projectFunctions:[],projectVersion:13,
    gameUI:{ui:titleUI,imageSizes:{},levelId:'A',visitEpoch:'html:A:title',resourceRevision:1},
    uiViewport:{width:100,height:100,revision:1}});
  assert.equal(h.world.isStarted(),false,'title must defer the world start event until the host creates a New Game visit');
  const frame=h.messages.find(message=>message.type==='frame');
  assert.equal(frame.ui.phase,'title');assert.equal(frame.ui.blocksGameplay,true);
  h.tick();h.tick();
  assert.equal(h.world.isStarted(),false);assert.equal(h.world.snapshot().playTime,0,'title ticks must not advance the game clock');
});

test('standalone worker returns a current visit snapshot through a correlated request',()=>{
  const h=workerHarness();
  const title=screen('title','title',true,{kind:'intent',intent:'newGame'}),titleUI=ui();titleUI.version=2;titleUI.screens=[title];
  h.send({type:'start',scene:{logic:{version:8}},colliders:[],projectFunctions:[],projectVersion:13,
    gameUI:{ui:titleUI,imageSizes:{},levelId:'A',visitEpoch:'html:A:1',resourceRevision:1},uiViewport:{width:100,height:100,revision:1}});
  h.send({type:'captureProgressVisit',requestId:41});
  assert.equal(JSON.stringify(h.messages.at(-1)),JSON.stringify({type:'captureProgressVisitResult',requestId:41,
    visit:{hidden:['blue-key'],logic:{variables:{'game:flag':false,'level:count':0}}}}));
});

test('standalone HTML transport keeps generation provenance beside the legacy visit contract',()=>{
  const generationHistory={version:1,session:'html_game',levelId:'A',initialNextGeneration:1,nextGeneration:2,
    complete:true,omittedFromGeneration:null,generations:[{generation:1,kind:'program',programId:'enemy'}]};
  const capture=workerHarness({generationHistory});
  capture.send({type:'start',scene:{logic:{version:8}},colliders:[],projectFunctions:[],projectVersion:13,
    actorSession:'html_game',levelId:'A',gameUI:{ui:ui(),imageSizes:{},levelId:'A',visitEpoch:'html:A:1',resourceRevision:1},uiViewport:{width:100,height:100,revision:1}});
  capture.send({type:'captureProgressVisit',requestId:42});
  assert.deepEqual(capture.messages.at(-1).visit.generationHistory,generationHistory);

  const portal=workerHarness({generationHistory,portalFrame:true});
  portal.send({type:'start',scene:{logic:{version:8}},colliders:[],projectFunctions:[],projectVersion:13,
    actorSession:'html_game',levelId:'A',gameUI:{ui:ui(),imageSizes:{},levelId:'A',visitEpoch:'html:A:1',resourceRevision:1},uiViewport:{width:100,height:100,revision:1}});
  assert.deepEqual(portal.messages.find(message=>message.type==='frame').frame.visit.generationHistory,generationHistory);
});

class Element {
  constructor(tag){this.tagName=tag.toUpperCase();this.dataset={};this.style={};this.children=[];this.listeners={};this.attributes={};this.disabled=false;this.parentNode=null;this.textContent='';}
  appendChild(child){if(child.parentNode)child.remove();this.children.push(child);child.parentNode=this;return child;}
  remove(){if(!this.parentNode)return;if(global.document?.activeElement===this)global.document.activeElement={tagName:'BODY',parentNode:null};this.parentNode.children=this.parentNode.children.filter(value=>value!==this);this.parentNode=null;}
  setAttribute(key,value){this.attributes[key]=String(value);}
  removeAttribute(key){delete this.attributes[key];}
  addEventListener(name,callback){(this.listeners[name]||=[]).push(callback);}
  focus(){global.document.activeElement=this;}
  click(){this.emit('click',{preventDefault(){},stopPropagation(){}});}
  getBoundingClientRect(){return {left:0,top:0,width:100,height:100};}
  get lastChild(){return this.children.at(-1)||null;}
  closest(selector){return this.tagName==='BUTTON'&&((selector==='button[data-ui-type="button"]'&&this.dataset.uiType==='button')||(selector.includes('data-game-ui-settings')&&this.dataset.gameUiSettings==='true')||(selector.includes('data-game-ui-save-slots')&&this.dataset.gameUiSaveSlots==='true'))?this:null;}
  emit(name,event){for(const callback of this.listeners[name]||[])callback(event);}
}

test('HTML DOM renderer maps projected buttons to revisioned worker commands and traps modal clicks',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  global.document={createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const container=new Element('main'),renderer=player.create(container,{...ui(),images:[{id:'logo',png:'AA=='}]}),sent=[];
    const projection=layout.projectScreen(ui(),'hud',100,100,{},{});
    projection.nodes.push({id:'portrait',type:'image',rect:[2,2,10,10],clip:[0,0,100,100],visible:true,enabled:true,
      hitTest:'none',imageId:'logo',fit:'contain',tint:'#80FF00FF'});
    const frame={version:1,visitEpoch:'html:A:1',resourceRevision:1,frame:7,viewportRevision:2,processedSeq:3,
      blocksGameplay:false,projections:[projection],width:100,height:100};
    renderer.render(frame,command=>sent.push(command));
    const stage=container.children[0],button=stage.children.find(value=>value.dataset.uiNode==='button');
    assert.equal(button.textContent,'button');assert.equal(button.style.left,'10px');
    const root=stage.children.find(value=>value.dataset.uiNode==='root');
    assert.equal(root.style.pointerEvents,'none','noninteractive full-screen root must pass gameplay input through to the canvas');
    const portrait=stage.children.find(value=>value.dataset.uiNode==='portrait');
    assert.match(portrait.children[0].style.filter,/^url\(#vibe-game-ui-tint-/);
    assert.equal(portrait.style.pointerEvents,'none','decorative projected nodes must not capture gameplay clicks');
    assert.equal(portrait.style.backgroundColor,'transparent','transparent PNG pixels must not become solid tint blocks');
    const event={target:button,clientX:20,clientY:15,preventDefault(){},stopPropagation(){}};
    stage.emit('pointerdown',event);stage.emit('click',event);
    assert.deepEqual(sent[0],{seq:4,visitEpoch:'html:A:1',resourceRevision:1,frame:7,viewportRevision:2,
      kind:'activate',screenId:'hud',nodeId:'button',x:20,y:15});
    const modal={...frame,blocksGameplay:true,projections:[{...projection,modal:true}]};
    renderer.render(modal,()=>{});assert.equal(stage.style.pointerEvents,'auto');
    renderer.dispose();assert.equal(container.children.length,0);
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});

test('HTML DOM modal localizes its name, exposes keyboard settings, and respects an open native dialog',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  const documentEvents={};let nativeDialogOpen=false,settingsClicks=0,saveSlotsClicks=0;
  const nativeDialog=new Element('dialog'),saveDialog=new Element('dialog'),outsideControl=new Element('input');
  const hostSettings={textContent:'게임 설정',click(){settingsClicks++;}};
  const hostSaveSlots={hidden:false,click(){saveSlotsClicks++;}};
  global.document={activeElement:null,addEventListener:(name,callback)=>{documentEvents[name]=callback;},removeEventListener:name=>{delete documentEvents[name];},
    querySelector:selector=>selector==='#input-settings'?hostSettings:selector==='#input-dialog'?nativeDialog:selector==='#save-slots'?hostSaveSlots:selector==='#save-slots-dialog'?saveDialog:selector==='dialog[open]'&&nativeDialogOpen?nativeDialog:null,
    createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const data=ui();data.version=6;data.screens[0].nodes[1].translations={en:'Open journal'};
    const container=new Element('main'),renderer=player.create(container,data),hud=layout.projectScreen(data,'hud',100,100,{},{}),pause=layout.projectScreen(data,'pause',100,100,{},{});
    const frame=projection=>({version:1,visitEpoch:'html:A:1',resourceRevision:1,frame:1,viewportRevision:1,processedSeq:0,blocksGameplay:projection.modal,projections:[projection],width:100,height:100});
    renderer.setLocale('en');renderer.render(frame(hud),()=>{});
    outsideControl.focus();nativeDialogOpen=true;
    renderer.render(frame(pause),()=>{});
    const stage=container.children[0],pauseButton=stage.children.find(value=>value.dataset.uiScreen==='pause'&&value.dataset.uiNode==='button');
    const settings=stage.children.find(value=>value.dataset.gameUiSettings==='true');
    const saveSlots=stage.children.find(value=>value.dataset.gameUiSaveSlots==='true');
    assert.equal(global.document.activeElement,outsideControl,'rendering a modal preview does not steal focus from an open editor/settings dialog');
    assert.equal(stage.attributes.role,'region','a modal preview inside an open native editor/settings dialog does not create nested dialog semantics');
    assert.equal(Object.hasOwn(stage.attributes,'aria-modal'),false,'an outer native dialog owns modal semantics for its preview');
    assert.equal(stage.attributes['aria-label'],'Game UI','a nested preview is named as Game UI instead of a second modal');
    assert.equal(settings.textContent,'Game settings');assert.equal(settings.hidden,false,'keyboard users can reach the existing settings dialog from inside the modal');
    assert.equal(saveSlots.textContent,'Save slots');assert.equal(saveSlots.hidden,false,'keyboard users can reach the existing save dialog from inside the modal');
    assert.ok(stage.children.indexOf(pauseButton)<stage.children.indexOf(settings)&&stage.children.indexOf(settings)<stage.children.indexOf(saveSlots),'host controls follow authored modal actions in DOM tab order');
    assert.match(settings.style.cssText,/top:88px/,'the in-modal settings control sits below the fixed player chrome');
    assert.match(saveSlots.style.cssText,/top:132px/,'the in-modal save control sits below the fixed player chrome');
    let pointerDefaultPrevented=false;stage.emit('click',{target:settings,preventDefault(){pointerDefaultPrevented=true;},stopPropagation(){}});
    assert.equal(pointerDefaultPrevented,false,'the stage click capture handler leaves host controls alone');
    settings.emit('click',{preventDefault(){},stopPropagation(){}});
    assert.equal(settingsClicks,1,'the in-modal settings action activates the existing settings entry point');
    nativeDialogOpen=false;nativeDialog.emit('close',{});
    assert.equal(global.document.activeElement,settings,'closing settings returns focus to its in-modal opener');
    assert.equal(stage.attributes.role,'dialog','closing the outer native dialog restores the standalone modal semantics');
    assert.equal(stage.attributes['aria-modal'],'true','the standalone modal again owns the modal semantics after close');
    outsideControl.focus();documentEvents.focusin({target:outsideControl});
    assert.equal(global.document.activeElement,pauseButton,'modal focus containment resumes after the native dialog closes');
    saveSlots.emit('click',{preventDefault(){},stopPropagation(){}});
    assert.equal(saveSlotsClicks,1,'the in-modal save action activates the existing save entry point');
    saveDialog.emit('close',{});
    assert.equal(global.document.activeElement,saveSlots,'closing save slots returns focus to its in-modal opener');
    saveSlots.focus();let wrapped=false;documentEvents.keydown({key:'Tab',shiftKey:false,preventDefault(){wrapped=true;}});
    assert.equal(wrapped,true);assert.equal(global.document.activeElement,pauseButton,'Tab wraps from the last host action to the first authored action');
    settings.focus();let keyboardPrevented=false;
    documentEvents.keydown({key:'Enter',preventDefault(){keyboardPrevented=true;},stopPropagation(){}});
    assert.equal(keyboardPrevented,true);assert.equal(settingsClicks,2,'Enter on the in-modal settings action invokes the existing settings entry point');
    renderer.dispose();
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});

test('HTML DOM preview leaves focus restoration to an enclosing native dialog',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  const documentEvents={};let nativeDialogOpen=true;
  const nativeDialog=new Element('dialog'),opener=new Element('button');
  global.document={activeElement:null,addEventListener:(name,callback)=>{documentEvents[name]=callback;},removeEventListener:name=>{delete documentEvents[name];},
    querySelector:selector=>selector==='dialog[open]'&&nativeDialogOpen?nativeDialog:null,
    createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const data=ui(),container=new Element('main'),renderer=player.create(container,data),projection=layout.projectScreen(data,'pause',100,100,{},{});
    renderer.render({version:1,visitEpoch:'editor-preview',resourceRevision:1,frame:1,viewportRevision:1,processedSeq:0,blocksGameplay:true,projections:[projection],width:100,height:100},()=>{});
    const stage=container.children[0];
    assert.equal(stage.attributes.role,'region');assert.equal(Object.hasOwn(stage.attributes,'aria-modal'),false);
    assert.equal(documentEvents.keydown,undefined,'an editor preview does not install a competing keyboard focus trap');
    assert.equal(documentEvents.focusin,undefined,'an editor preview leaves close-time focus restoration to its native dialog');
    nativeDialogOpen=false;global.document.activeElement=opener;
    assert.equal(global.document.activeElement,opener,'closing the outer dialog leaves focus at its restored opener');
    renderer.dispose();
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});

test('HTML DOM renderer switches localized button copy and its accessible name without changing the frame',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  global.document={createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const data=ui();data.version=6;data.screens[0].nodes[1].translations={en:'Open journal',ko:'일지 열기'};
    const container=new Element('main'),renderer=player.create(container,data),projection=layout.projectScreen(data,'hud',100,100,{},{});
    const frame={version:1,visitEpoch:'html:A:1',resourceRevision:1,frame:8,viewportRevision:2,processedSeq:3,blocksGameplay:false,projections:[projection],width:100,height:100};
    assert.equal(Object.hasOwn(projection.nodes.find(value=>value.id==='button'),'translations'),false,'native projection does not receive authoring translations');
    renderer.setLocale('en');renderer.render(frame,()=>{});
    const stage=container.children[0],button=stage.children.find(value=>value.dataset.uiNode==='button');
    assert.equal(button.textContent,'Open journal');assert.equal(button.attributes['aria-label'],'Open journal');
    assert.equal(renderer.setLocale('missing'),false);
    assert.equal(renderer.setLocale('ko'),true);assert.equal(button.textContent,'일지 열기');assert.equal(button.attributes['aria-label'],'일지 열기');
    assert.equal(frame.projections[0].nodes.find(value=>value.id==='button').text,'button','language changes do not mutate simulation frames');
    renderer.dispose();
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});

test('HTML DOM renderer exposes authored text to screen readers and follows keyboard focus into modal UI',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  const documentEvents={};
  global.document={activeElement:null,addEventListener:(name,callback)=>{documentEvents[name]=callback;},removeEventListener:name=>{delete documentEvents[name];},querySelector:()=>null,
    createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const data=ui(),label=node('headline','text','root',[0,0],[50,10]);
    Object.assign(label,{text:'현재 체력 7',fontSize:12,color:'#ffffffff',align:'left',wrap:true});
    data.screens[0].nodes.push(label);
    const second=node('secondary','button','root',[50,10],[40,20]);second.text='다른 동작';data.screens[1].nodes.push(second);
    const container=new Element('main'),renderer=player.create(container,data),hud=layout.projectScreen(data,'hud',100,100,{},{}),pause=layout.projectScreen(data,'pause',100,100,{},{});
    const frame=(projection,number)=>({version:1,visitEpoch:'html:A:1',resourceRevision:1,frame:number,viewportRevision:1,processedSeq:0,blocksGameplay:projection.modal,projections:[projection],width:100,height:100});
    renderer.render(frame(hud,1),()=>{});
    const stage=container.children[0],text=stage.children.find(value=>value.dataset.uiNode==='headline'),hudButton=stage.children.find(value=>value.dataset.uiNode==='button');
    const root=stage.children.find(value=>value.dataset.uiNode==='root');
    assert.equal(root.attributes.role,'group');assert.equal(root.attributes['aria-label'],'root');
    assert.equal(text.textContent,'현재 체력 7');
    assert.equal(Object.hasOwn(text.attributes,'aria-label'),false,'visible text remains the accessible text instead of being replaced by its internal node name');
    assert.equal(hudButton.attributes['aria-label'],'button');
    hudButton.focus();
    renderer.render(frame(hud,2),()=>{});
    assert.equal(global.document.activeElement,hudButton,'normal simulation frames preserve the currently focused button instead of detaching it');
    renderer.render(frame(pause,2),()=>{});
    const pauseButton=stage.children.find(value=>value.dataset.uiScreen==='pause'&&value.dataset.uiNode==='button');
    const pauseSecond=stage.children.find(value=>value.dataset.uiScreen==='pause'&&value.dataset.uiNode==='secondary');
    assert.equal(global.document.activeElement,pauseButton,'opening a modal screen transfers focus to its first enabled UI button');
    assert.equal(stage.attributes.role,'dialog');assert.equal(stage.attributes['aria-modal'],'true');
    global.document.activeElement=pauseSecond;documentEvents.focusin({target:new Element('canvas')});
    assert.equal(global.document.activeElement,pauseButton,'modal focus returns to its first action if the game canvas claims focus');
    global.document.activeElement=pauseSecond;let trapped=false;
    documentEvents.keydown({key:'Tab',shiftKey:false,preventDefault(){trapped=true;}});
    assert.equal(trapped,true);assert.equal(global.document.activeElement,pauseButton,'Tab wraps from the last modal action to the first');
    global.document.activeElement=pauseButton;documentEvents.keydown({key:'Tab',shiftKey:true,preventDefault(){trapped=true;}});
    assert.equal(global.document.activeElement,pauseSecond,'Shift+Tab wraps from the first modal action to the last');
    renderer.render(frame(hud,3),()=>{});
    assert.equal(global.document.activeElement,hudButton,'when a focused modal button disappears, focus returns to a visible game button');
    assert.equal(stage.attributes.role,'region');assert.equal(Object.hasOwn(stage.attributes,'aria-modal'),false);
    renderer.dispose();
    assert.equal(documentEvents.keydown,undefined,'disposing the player removes its global keyboard listener');
    assert.equal(documentEvents.focusin,undefined,'disposing the player removes its global focus listener');
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});

test('HTML DOM renderer applies script-aware locale direction and logical text alignment live',()=>{
  const previousDocument=global.document,previousStyle=global.getComputedStyle;
  global.document={createElement:tag=>new Element(tag),createElementNS:(_namespace,tag)=>new Element(tag)};global.getComputedStyle=()=>({position:'relative'});
  try{
    const data=ui();data.version=6;data.screens[0].nodes[1].align='left';data.screens[0].nodes[1].translations={ar:'مرحبًا', 'az-Arab':'سلام', 'sd-Deva':'नमस्ते'};
    const container=new Element('main'),renderer=player.create(container,data),projection=layout.projectScreen(data,'hud',100,100,{},{});
    const frame={version:1,visitEpoch:'html:A:1',resourceRevision:1,frame:8,viewportRevision:2,processedSeq:3,blocksGameplay:false,projections:[projection],width:100,height:100};
    renderer.setLocale('ar');renderer.render(frame,()=>{});
    const stage=container.children[0],button=stage.children.find(value=>value.dataset.uiNode==='button');
    assert.equal(stage.lang,'ar');assert.equal(stage.dir,'rtl');assert.equal(button.lang,'ar');assert.equal(button.dir,'rtl');
    assert.equal(button.textContent,'مرحبًا');assert.equal(button.style.textAlign,'start');
    renderer.setLocale('az-Arab');
    assert.equal(stage.dir,'rtl','Arabic script uses RTL direction even when the language default is left-to-right');
    assert.equal(button.lang,'az-Arab');assert.equal(button.dir,'rtl');
    projection.nodes.find(value=>value.id==='button').align='right';renderer.render(frame,()=>{});
    assert.equal(button.style.textAlign,'end','authored right alignment becomes the logical end in RTL');
    projection.nodes.find(value=>value.id==='button').align='center';renderer.render(frame,()=>{});
    assert.equal(button.style.textAlign,'center','center alignment remains centered in RTL');
    renderer.setLocale('sd-Deva');
    assert.equal(stage.dir,'ltr','explicit left-to-right script overrides the language default');
    assert.equal(button.lang,'sd-Deva');assert.equal(button.dir,'ltr');
    renderer.dispose();
  }finally{global.document=previousDocument;global.getComputedStyle=previousStyle;}
});
