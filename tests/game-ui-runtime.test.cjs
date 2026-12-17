'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/value_types','scene/components','scene/format','physics','runtime/behavior','runtime/simulation','runtime/checkpoint_codec'])require('../web/'+name+'.js');
const layout=require('../web/game-ui/layout.js'),runtime=require('../web/game-ui/runtime.js');
const clone=structuredClone;
const add=(id,value=1)=>({type:'add',variable:id,value});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const action=(...actions)=>({kind:'actions',actions});
const intent=intent=>({kind:'intent',intent});
const screenRoute=screenId=>({kind:'screen',screenId});
function scene(){return {version:10,name:'UI execution',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
  {id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1},{id:'exit',name:'exit',type:'gate',x:5,y:0,z:0,scale:1}],
  logic:{version:6,variables:['count','starts','wakes','timers'].map(id=>({id,name:id,scope:'level',type:'number',initial:0})),signals:[{name:'ping',type:'number'}],functions:[
    {id:'later',name:'later',parameters:[],locals:[],returnType:'void',actions:[add('level:count',10),{type:'wait',seconds:0},add('level:count',100)]}],rules:[
    rule('start',[add('level:starts'),{type:'wait',seconds:0},add('level:wakes')]),
    rule('timer',[add('level:timers')],{type:'timer',seconds:.25}),
    rule('signal',[add('level:count',{kind:'event',field:'payload'})],{type:'signal',name:'ping'})]}};}
function tinyWAV(){
  const bytes=Buffer.alloc(52);bytes.write('RIFF',0);bytes.writeUInt32LE(44,4);bytes.write('WAVEfmt ',8);bytes.writeUInt32LE(16,16);bytes.writeUInt16LE(1,20);
  bytes.writeUInt16LE(1,22);bytes.writeUInt32LE(8000,24);bytes.writeUInt32LE(8000,28);bytes.writeUInt16LE(1,32);bytes.writeUInt16LE(8,34);
  bytes.write('data',36);bytes.writeUInt32LE(8,40);bytes.fill(128,44);return bytes.toString('base64');
}
function world(s=scene()){return VibeSimulation.create(VibeEngine.validate(s),[],[],undefined,{deferStart:true});}
function node(id,type='container',parent='root',size=[100,100],position=[0,0]){
  const n={id,name:id,type,parent,rect:{anchor:[0,0],pivot:[0,0],position,size},visible:true,enabled:true,hitTest:type==='button'?'auto':'none'};
  if(type==='container')Object.assign(n,{layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'});
  if(type==='button')Object.assign(n,{text:id,fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#123456ff'});
  return n;
}
function screen(id,role,onClick=action(add('level:count')),extra={}){return {id,name:id,role,modal:role==='title'||role==='pause',levels:['A'],root:'root',nodes:[node('root','container',''),{...node('button','button','root',[40,20],[10,10]),onClick}],...extra};}
function library(screens=[screen('hud','hud')]){return {version:2,referenceSize:[100,100],images:[],screens};}
function setup(ui=library(),phase){const w=world();const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'visit-1',resourceRevision:1,...(phase?{phase}:{})},w);return {r,w};}
const snap=r=>r.snapshot(100,100,1);
const variables=w=>w.snapshot().logic.variables;
function command(f,seq,screenId='hud',extra={}){return {seq,visitEpoch:f.ui.visitEpoch,resourceRevision:f.ui.resourceRevision,frame:f.ui.frame,viewportRevision:f.ui.viewportRevision,kind:'activate',screenId,nodeId:'button',x:20,y:20,...extra};}
const shortcut=(f,seq,name)=>({seq,visitEpoch:f.ui.visitEpoch,resourceRevision:f.ui.resourceRevision,frame:f.ui.frame,viewportRevision:f.ui.viewportRevision,kind:'intent',intent:name});

test('the complete UI wire frame fits 512 KiB and an oversized candidate preserves display history',()=>{
  const ui=library(['one','two'].map(id=>({id,name:id,role:'hud',modal:false,levels:['A'],root:'root',nodes:[
    node('root','container',''),node('payload'),
    ...Array.from({length:249},(_,i)=>({...node('b'+i,'button','payload'),text:''}))]})));
  ui.screens[0].nodes[2].bindings={text:{variable:'level:extra',type:'string',fallback:''}};
  const project=()=>ui.screens.map(s=>layout.projectScreen(ui,s.id,100,100,{'level:extra':'x'.repeat(160)},{}));
  const byteLength=x=>Buffer.byteLength(JSON.stringify(x));
  const entry=projections=>({phase:'playing',viewportRevision:1,projections});
  // The old projection-only test accepted this payload, although the identity
  // and state fields make the actual transported UI exceed its hard budget.
  // Each text appears in both the node hit metadata and its draw command.
  let remaining=Math.floor((512*1024-32-byteLength(entry(project())))/2);
  for(const s of ui.screens)for(const n of s.nodes)if(n.type==='button'&&!n.bindings){
    const size=Math.min(1024,remaining);n.text='x'.repeat(size);remaining-=size;
  }
  assert.equal(remaining,0);assert.ok(Math.abs(byteLength(entry(project()))-(512*1024-32))<=1);
  const source=scene();source.logic.variables.push({id:'extra',name:'extra',scope:'level',type:'string',initial:''});
  const w=world(source),r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'visit-1',resourceRevision:1},w);
  try{
    const first=snap(r);assert.equal(first.ui.frame,1);
    w.dispatch([{type:'set',variable:'level:extra',value:'x'.repeat(160)}]);
    assert.throws(()=>snap(r),/UI frame exceeds 512 KiB/);
    w.dispatch([{type:'set',variable:'level:extra',value:''}]);
    assert.equal(snap(r).ui.frame,2);
    assert.equal(r.apply(shortcut(first,1,'pause')).status,'applied');
  }finally{r.dispose();}
});

test('the live UI sends only its bound string-list state across the projection boundary',()=>{
  const ui=library();ui.version=3;ui.screens[0].nodes[1].bindings={text:{variable:'game:questLog',type:'stringList',fallback:['Find the key']}};
  const {r,w}=setup(ui),snapshot=w.snapshot.bind(w);let questLog=['Find the key','Return to the keeper'];
  w.snapshot=()=>{
    const value=snapshot();value.logic.variables['game:questLog']=questLog;
    value.logic.variables['game:privateInventory']={items:['key']};return value;
  };
  try{
    assert.equal(snap(r).ui.projections[0].nodes[1].resolvedText,'Find the key\nReturn to the keeper');
    questLog=['Open the vault'];
    assert.equal(snap(r).ui.projections[0].nodes[1].resolvedText,'Open the vault');
    questLog=Array.from({length:9},(_,index)=>'Entry '+index);
    assert.equal(snap(r).ui.projections[0].nodes[1].resolvedText,'Find the key','an over-limit gameplay list should use the UI fallback');
  }finally{r.dispose();}
  const invalid=library();invalid.version=3;invalid.screens[0].nodes[1].bindings={text:{variable:'game:questLog',type:'stringList',fallback:[]}};
  const invalidWorld=world();
  assert.throws(()=>runtime.create({ui:invalid,imageSizes:{},levelId:'A',visitEpoch:'visit-1',resourceRevision:1,gameState:{'game:questLog':Array.from({length:9},()=> 'Entry')}},invalidWorld),/shared UI variables/);
  invalidWorld.dispose();
});

test('UI v7 calls retain scalar signatures for world v8 functions using typed collections',()=>{
  const s=scene();s.version=12;s.logic.version=8;
  s.logic.variables.push({id:'questLog',name:'questLog',scope:'game',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'string'}}},initial:[]});
  s.logic.variables.push({id:'callResult',name:'callResult',scope:'game',type:'number',initial:0});
  s.logic.functions=[
    {id:'appendLog',name:'appendLog',parameters:[],locals:[],returnType:'void',actions:[{
      type:'set',variable:'game:questLog',value:{kind:'operation',op:'append',args:[{kind:'variable',variable:'game:questLog'},'added from UI']}
    }]},
    {id:'readCount',name:'readCount',parameters:[],locals:[],returnType:'number',actions:[{type:'return',value:7}]},
    {id:'hasQuest',name:'hasQuest',parameters:[],locals:[],returnType:'boolean',actions:[{type:'return',value:false}]},
    {id:'questName',name:'questName',parameters:[],locals:[],returnType:'string',actions:[{type:'return',value:''}]},
    {id:'findTarget',name:'findTarget',parameters:[],locals:[],returnType:'actor',actions:[{type:'return',value:null}]}
  ];
  const ui=library([screen('hud','hud',action(
    {type:'call',function:'appendLog',arguments:[]},
    {type:'call',function:'readCount',arguments:[],result:'game:callResult'}
  ))]);
  const authored=VibeEngine.validate(s,[],{projectVersion:13}),w=VibeSimulation.create(authored,[],[],undefined,{deferStart:true});
  const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'v8-world',resourceRevision:1},w);
  try{
    assert.equal(r.apply(command(snap(r),1)).status,'applied');
    assert.deepEqual(variables(w)['game:questLog'],['added from UI']);
    assert.equal(variables(w)['game:callResult'],7,'synthetic UI validation preserves the actual world function return');
  }finally{r.dispose();}
});

test('Game UI dispatch keeps one-shot effects WAV events for the audio frame',()=>{
  const s=scene();s.assets=[{id:'audio_click',name:'Click',kind:'audio',audioWav:tinyWAV()}];
  const authored=VibeEngine.validate(s,[],{projectVersion:25,componentTypes:[]});
  const w=VibeSimulation.create(authored,[],[],undefined,{deferStart:true});
  const ui=library([screen('hud','hud',action({type:'playAudio',audioAssetId:'audio_click',bus:'effects'}))]);
  const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'audio-visit',resourceRevision:1},w);
  try{
    const frame=snap(r);
    assert.equal(r.apply(command(frame,1)).status,'applied');
    assert.deepEqual(w.snapshot().audioEvents,[{seq:1,type:'play',assetId:'audio_click',loop:false,bus:'effects'}]);
  }finally{r.dispose();}
});

test('Game UI audio validation rejects music, loops, missing assets, extra fields and stopAudio',()=>{
  const s=scene();s.assets=[{id:'audio_click',name:'Click',kind:'audio',audioWav:tinyWAV()}];
  const w=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:25,componentTypes:[]}),[],[],undefined,{deferStart:true});
  try{
    for(const invalid of [
      {type:'playAudio',audioAssetId:'audio_click',bus:'music'},
      {type:'playAudio',audioAssetId:'audio_click',loop:true},
      {type:'playAudio',audioAssetId:'audio_missing'},
      {type:'playAudio',audioAssetId:'audio_click',sourceActorId:'hero'},
      {type:'stopAudio'}
    ])assert.throws(()=>w.validateActions([invalid]));
    assert.deepEqual(w.validateActions([{type:'playAudio',audioAssetId:'audio_click'}]),[{type:'playAudio',audioAssetId:'audio_click'}]);
  }finally{w.dispose();}
});

test('UI2 onClick has strict carrier shapes, UI1 remains strict, and projection omits behavior',()=>{
  const ui=library(),before=clone(ui),p=layout.projectScreen(ui,'hud',100,100,{},{});
  assert.equal(p.nodes[1].onClick,undefined);assert.deepEqual(ui,before);
  const bad=[x=>x.version=1,x=>x.screens[0].nodes[0].onClick=intent('pause'),x=>x.screens[0].nodes[1].onClick=null,
    x=>x.screens[0].nodes[1].onClick={kind:'intent',intent:'exit'},x=>x.screens[0].nodes[1].onClick={kind:'actions',actions:[]},
    x=>x.screens[0].nodes[1].onClick={kind:'intent',intent:'pause',actions:[]},x=>x.screens[0].nodes[1].onClick.actions[0].value=NaN];
  for(const mutate of bad){const x=clone(ui);mutate(x);assert.throws(()=>layout.projectScreen(x,'hud',100,100,{},{}));}
});

test('retained projector isolates its catalog and every returned frame from callers',()=>{
  const ui=library(),sizes={},projector=layout.createProjector(ui,sizes),expected=projector.projectScreen('hud',100,100,{});
  ui.referenceSize[0]=400;ui.screens[0].nodes[1].text='changed';ui.screens[0].nodes[1].rect.position[0]=70;ui.screens[0].nodes[1].onClick.actions[0].value=99;
  sizes.unknown={width:2,height:2};
  assert.deepEqual(projector.projectScreen('hud',100,100,{}),expected);
  const frame=projector.projectScreen('hud',100,100,{});frame.nodes[1].rect[0]=999;frame.nodes[1].text='mutated';
  assert.deepEqual(projector.projectScreen('hud',100,100,{}),expected);assert.equal(expected.nodes[1].onClick,undefined);
});

test('retained projector preserves legal __proto__ image IDs as own metadata keys',()=>{
  const ui=library(),image=require('../internal/studio/testdata/game-ui-v1.json').ui.images[0];ui.images=[{...image,id:'__proto__'}];
  ui.screens[0].nodes.push({...node('image','image','root',[30,20],[10,40]),imageId:'__proto__',fit:'contain',tint:'#ffffffff'});
  const sizes=JSON.parse('{"__proto__":{"width":2,"height":1}}'),before=JSON.stringify(sizes);
  const expected=layout.projectScreen(ui,'hud',100,100,{},sizes),projector=layout.createProjector(ui,sizes);
  assert.deepEqual(projector.projectScreen('hud',100,100,{}),expected);assert.equal(JSON.stringify(sizes),before);
  assert.equal(Object.getPrototypeOf(sizes),Object.prototype);assert.equal(Object.hasOwn(sizes,'__proto__'),true);
});

test('title defers start/timer/wait, permits explicit UI changes, and New Game requests a host reset',()=>{
  const {r,w}=setup(library([screen('title','title',action(add('level:count',2)))]));
  r.advance(1);assert.equal(w.isStarted(),false);assert.equal(variables(w)['level:starts'],0);assert.equal(w.snapshot().playTime,0);
  const c=command(snap(r),1,'title');assert.equal(r.apply(c).status,'applied');
  assert.equal(variables(w)['level:count'],2);assert.equal(variables(w)['level:starts'],0);assert.equal(variables(w)['level:wakes'],0);
  assert.deepEqual(r.apply({...c}),r.apply(c));assert.equal(variables(w)['level:count'],2);
  const receipt=r.apply(shortcut(snap(r),2,'newGame'));assert.equal(receipt.status,'transition');assert.equal(receipt.transition.intent,'newGame');
  assert.equal(w.isStarted(),false);r.advance(1);assert.equal(w.snapshot().playTime,0);
  assert.equal(r.apply(command(snap(r),3,'title')).reason,'transitionPending');
  const fresh=setup(library([screen('title','title'),screen('hud','hud')]),'playing');
  assert.equal(variables(fresh.w)['level:count'],0);assert.equal(variables(fresh.w)['level:starts'],1);assert.equal(fresh.w.start(),false);
  r.dispose();fresh.r.dispose();
});

test('paused UI dispatch never advances existing wait(0), timers or its own suspended function',()=>{
  const {r,w}=setup(library([screen('hud','hud'),screen('pause','pause',action({type:'call',function:'later',arguments:[]}))]));
  assert.equal(variables(w)['level:starts'],1);assert.equal(variables(w)['level:wakes'],0);
  assert.equal(r.apply(shortcut(snap(r),1,'pause')).phase,'paused');
  assert.equal(r.apply(command(snap(r),2,'pause')).status,'applied');assert.equal(variables(w)['level:count'],10);
  for(let i=0;i<10;i++)r.advance(.1);
  assert.equal(variables(w)['level:wakes'],0);assert.equal(variables(w)['level:timers'],0);assert.equal(variables(w)['level:count'],10);
  r.apply(shortcut(snap(r),3,'resume'));assert.equal(variables(w)['level:wakes'],0);
  r.advance(.05);assert.equal(variables(w)['level:wakes'],1);assert.equal(variables(w)['level:count'],110);assert.ok(w.snapshot().playTime>0);
  r.dispose();
});

test('UI4 dialogue choices route among modal pages, block play and restore the selected page',()=>{
  const hud=screen('hud','hud',screenRoute('dialogue-one'));
  const one=screen('dialogue-one','pause',screenRoute('dialogue-two'));
  const two=screen('dialogue-two','pause',intent('resume'));
  const ui=library([hud,one,two]);ui.version=4;
  const {r,w}=setup(ui,'playing');
  const first=snap(r);assert.deepEqual(first.ui.projections.map(x=>x.screenId),['hud']);
  assert.equal(r.apply(command(first,1,'hud')).status,'applied');
  const dialogueOne=snap(r);assert.equal(dialogueOne.ui.phase,'paused');assert.equal(dialogueOne.ui.blocksGameplay,true);
  assert.deepEqual(dialogueOne.ui.projections.map(x=>x.screenId),['hud','dialogue-one']);
  const before=w.snapshot().playTime;r.advance(.5);assert.equal(w.snapshot().playTime,before);
  const oldPageClick=command(dialogueOne,2,'dialogue-one');
  assert.equal(r.apply(oldPageClick).status,'applied');
  const dialogueTwo=snap(r);assert.deepEqual(dialogueTwo.ui.projections.map(x=>x.screenId),['hud','dialogue-two']);
  assert.equal(r.apply(oldPageClick).status,'applied');
  assert.equal(r.apply({...oldPageClick,seq:3}).reason,'notAnActiveButton');
  const checkpoint=r.captureCheckpoint();
  assert.equal(VibeCheckpointCodec.decode(checkpoint).activePauseScreenId,'dialogue-two');
  const restoredWorld=world();assert.equal(restoredWorld.start(),true);restoredWorld.input({keys:[],jump:0,interact:0,paused:true,blocked:true});
  const config={ui,imageSizes:{},levelId:'A',visitEpoch:'visit-1',resourceRevision:1,phase:'playing'};
  const source=runtime.prepareCheckpointSource(config,actions=>restoredWorld.validateActions(actions));
  const candidate=runtime.prepareCheckpoint({source,world:restoredWorld,checkpoint,owner:{visitEpoch:'visit-2',resourceRevision:2,viewport:{width:100,height:100,revision:1}}});
  const restored=runtime.consumeCheckpoint(candidate);
  assert.deepEqual(restored.preview.ui.projections.map(x=>x.screenId),['hud','dialogue-two']);
  assert.equal(restored.preview.ui.phase,'paused');
  r.dispose();restored.runtime.dispose();
});

test('UI5 boolean dialogue branches select the current quest outcome page',()=>{
  const ui=library([
    screen('hud','hud',{kind:'branch',variable:'game:accepted',trueScreenId:'accepted',falseScreenId:'declined'}),
    screen('accepted','pause',intent('resume')),
    screen('declined','pause',intent('resume'))
  ]);ui.version=5;
  const run=accepted=>{
    const w=world(),snapshot=w.snapshot.bind(w),preview=w.preview.bind(w);
    const inject=value=>{value.logic.variables['game:accepted']=accepted;return value;};
    w.snapshot=()=>inject(snapshot());w.preview=()=>inject(preview());
    const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'branch-'+accepted,resourceRevision:1,gameState:{'game:accepted':false}},w);
    try{
      assert.equal(r.apply(command(snap(r),1,'hud')).status,'applied');
      const frame=snap(r);
      assert.equal(frame.ui.phase,'paused');assert.equal(frame.ui.blocksGameplay,true);
      assert.deepEqual(frame.ui.projections.map(value=>value.screenId),['hud',accepted?'accepted':'declined']);
      const checkpoint=r.captureCheckpoint();
      assert.equal(VibeCheckpointCodec.decode(checkpoint).activePauseScreenId,accepted?'accepted':'declined');
      const restoredWorld=world();assert.equal(restoredWorld.start(),true);restoredWorld.input({keys:[],jump:0,interact:0,paused:true,blocked:true});
      const config={ui,imageSizes:{},levelId:'A',visitEpoch:'branch-'+accepted,resourceRevision:1,phase:'playing'};
      const source=runtime.prepareCheckpointSource(config,actions=>restoredWorld.validateActions(actions));
      const candidate=runtime.prepareCheckpoint({source,world:restoredWorld,checkpoint,owner:{visitEpoch:'restored-'+accepted,resourceRevision:2,viewport:{width:100,height:100,revision:1}}});
      const restored=runtime.consumeCheckpoint(candidate);
      assert.deepEqual(restored.preview.ui.projections.map(value=>value.screenId),['hud',accepted?'accepted':'declined']);
      assert.equal(restored.preview.ui.phase,'paused');
      assert.equal(r.apply(command(frame,2,accepted?'accepted':'declined')).status,'applied');
      assert.equal(snap(r).ui.phase,'playing');
      restored.runtime.dispose();restoredWorld.dispose();
    }finally{r.dispose();}
  };
  run(false);run(true);
  const missing=world();
  assert.throws(()=>runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'missing-branch-condition',resourceRevision:1},missing),/declared boolean variable/);
  missing.dispose();
});

test('UI signals use existing typed rules without consuming the deferred world start',()=>{
  const {r,w}=setup(library([screen('title','title',action({type:'emit',name:'ping',payload:7}))]));
  r.apply(command(snap(r),1,'title'));assert.equal(variables(w)['level:count'],7);assert.equal(variables(w)['level:starts'],0);
  r.dispose();
});

test('UI-created tasks stay queued in title and pause until a real world tick',()=>{
  for(const phase of ['title','paused']){
    const s=scene();s.logic.functions.push({id:'task',name:'task',parameters:[],locals:[],returnType:'void',actions:[add('level:count')]});
    const w=world(s),ui=library([screen('title','title',action({type:'startTask',target:{kind:'actor',actor:'hero'},name:'ui',function:'task',arguments:[]})),screen('pause','pause',action({type:'startTask',target:{kind:'actor',actor:'hero'},name:'ui',function:'task',arguments:[]}))]);
    const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1,phase},w);
    r.apply(command(snap(r),1,phase==='paused'?'pause':'title'));r.advance(.1);
    assert.equal(variables(w)['level:count'],0);assert.equal(variables(w)['level:starts'],phase==='title'?0:1);
    // A title New Game replaces the visit; exercise its deferred scheduler
    // directly here to verify that starts/resumes were preserved, not dropped.
    if(phase==='title'){w.start();assert.equal(variables(w)['level:count'],1);}
    else {r.apply(shortcut(snap(r),2,'resume'));assert.equal(variables(w)['level:count'],0);r.advance(.05);assert.equal(variables(w)['level:count'],1);}
    r.dispose();
  }
});

test('modal gameplay UI consumes movement/jump but world time continues',()=>{
  const {r,w}=setup(library([screen('hud','hud',action(add('level:count')),{modal:true})]));snap(r);
  const before=w.snapshot().poses.find(p=>p.id==='hero').p;
  r.input({keys:['KeyW','Space'],jump:1,interact:1,paused:false});
  for(let i=0;i<8;i++)r.advance(.05);
  const after=w.snapshot().poses.find(p=>p.id==='hero').p;
  assert.equal(after[0],before[0]);assert.equal(after[2],before[2]);assert.ok(w.snapshot().playTime>0);assert.ok(variables(w)['level:timers']>0);
  r.dispose();
});

test('replaced and cancelled UI-created tasks do not accumulate deferred resumes',()=>{
  for(const cancelTask of [false,true]){
    const s=scene();s.logic.functions.push({id:'task',name:'task',parameters:[],locals:[],returnType:'void',actions:[add('level:count')]});
    const w=world(s),start={type:'startTask',target:{kind:'actor',actor:'hero'},name:'ui',function:'task',arguments:[]};
    for(let i=0;i<2200;i++)w.dispatch(cancelTask?[start,{type:'cancelTask',target:{kind:'actor',actor:'hero'},name:'ui'}]:[start]);
    assert.equal(variables(w)['level:count'],0);w.start();assert.equal(variables(w)['level:count'],cancelTask?0:1);w.dispose();
  }
});

test('focus suspension survives Resume and released game keys do not reappear',()=>{
  const {r,w}=setup(library([screen('hud','hud'),screen('pause','pause')]));snap(r);
  r.input({keys:['KeyW'],jump:0,interact:0,paused:true});
  r.apply(shortcut(snap(r),1,'pause'));r.apply(shortcut(snap(r),2,'resume'));r.advance(.1);assert.equal(w.snapshot().playTime,0);
  r.input({keys:[],jump:0,interact:0,paused:false});r.advance(.05);assert.ok(w.snapshot().playTime>0);r.dispose();
});

test('sequence gaps, changed duplicate content, old visits and stale viewports cannot execute',()=>{
  const {r,w}=setup();const f=snap(r),c=command(f,1);
  assert.throws(()=>r.apply({...c,seq:2}),/gap/);assert.equal(variables(w)['level:count'],0);
  const receipt=r.apply({...c,visitEpoch:'old'});assert.equal(receipt.reason,'staleVisit');
  assert.deepEqual(r.apply({...c,visitEpoch:'old'}),receipt);
  assert.throws(()=>r.apply(c),/reused/);
  r.snapshot(200,100,2);assert.equal(r.apply(command(f,2)).reason,'staleDisplay');
  assert.throws(()=>r.snapshot(100,100,2),/revision/);
  const current=r.snapshot(200,100,2);assert.equal(r.apply(command(current,3)).status,'applied');assert.equal(variables(w)['level:count'],1);r.dispose();
});

test('click is rechecked against current visible/enabled state, not only an old drawn frame',()=>{
  const ui=library();ui.screens[0].nodes[1].bindings={enabled:{variable:'level:enabled',type:'boolean',fallback:true}};
  const s=scene();s.logic.variables.push({id:'enabled',name:'enabled',scope:'level',type:'boolean',initial:true});const w=world(s);
  const r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'visit-1',resourceRevision:1},w);
  const c=command(snap(r),1);w.dispatch([{type:'set',variable:'level:enabled',value:false}]);
  assert.equal(r.apply(c).reason,'notAnActiveButton');assert.equal(variables(w)['level:count'],0);r.dispose();
});

test('UI can display a carried game variable absent from the current level declaration',()=>{
  const ui=library();ui.screens[0].nodes[1].bindings={text:{variable:'game:coins',type:'number',fallback:0}};
  const w=world(),r=runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1,gameState:{'game:coins':42}},w);
  assert.equal(snap(r).ui.projections[0].nodes[1].resolvedText,'42');r.dispose();
});

test('mistyped carried bindings fail before any world start action',()=>{
  const ui=library();ui.screens[0].nodes[1].bindings={text:{variable:'game:coins',type:'number',fallback:0}};
  const w=world();assert.throws(()=>runtime.create({ui,imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1,gameState:{'game:coins':true}},w));
  assert.equal(w.isStarted(),false);assert.equal(variables(w)['level:starts'],0);w.dispose();
});

test('HUD, phase and overlay have stable paint order and modal top screens intercept input',()=>{
  const ui=library([screen('overlay','overlay'),screen('pause','pause'),screen('hud','hud')]);
  const {r,w}=setup(ui),f=snap(r);assert.deepEqual(f.ui.projections.map(p=>p.screenId),['hud','overlay']);
  assert.equal(r.apply(command(f,1,'hud')).reason,'notAnActiveButton');
  assert.equal(r.apply(command(f,2,'overlay')).status,'applied');assert.equal(variables(w)['level:count'],1);
  r.apply(shortcut(snap(r),3,'pause'));assert.deepEqual(snap(r).ui.projections.map(p=>p.screenId),['hud','pause','overlay']);r.dispose();
});

test('portal actions halt their remaining list and freeze old visit until host transition',()=>{
  const {r,w}=setup(library([screen('hud','hud',action({type:'portal',levelId:'B'},add('level:count',99)))]));
  const f=snap(r),receipt=r.apply(command(f,1));assert.equal(receipt.status,'transition');assert.equal(receipt.transition.portal.levelId,'B');
  assert.equal(variables(w)['level:count'],0);assert.equal(r.apply(command(f,2)).reason,'transitionPending');
  assert.deepEqual(r.apply(command(f,1)),receipt);r.dispose();
});

test('partial action failure is a terminal receipt, never replayed as successful input',()=>{
  const {r,w}=setup(library([screen('hud','hud',action(add('level:count'),add('level:count',{kind:'operation',op:'divide',args:[1,0]})))]));
  const f=snap(r),c=command(f,1),receipt=r.apply(c);assert.equal(receipt.status,'failed');assert.equal(variables(w)['level:count'],1);
  assert.deepEqual(r.apply(c),receipt);assert.equal(variables(w)['level:count'],1);
  assert.equal(r.apply(command(f,2)).reason,'failedVisit');r.advance(.1);assert.equal(w.snapshot().playTime,0);r.dispose();
});

test('failure receipts preserve Unicode scalars and keep empty-message failures terminal',()=>{
  for(const message of ['x'.repeat(1023)+'😀tail','bad\ud800value','']){
    const w=world(),original=w.dispatch;w.dispatch=()=>{throw new Error(message);};
    const r=runtime.create({ui:library(),imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1},w);
    const f=snap(r),receipt=r.apply(command(f,1));assert.equal(receipt.status,'failed');
    assert.ok(receipt.message.length>0);assert.ok(Array.from(receipt.message).length<=1024);
    assert.equal(/[\uD800-\uDFFF]/u.test(receipt.message),false);
    if(message.startsWith('x'))assert.ok(receipt.message.endsWith('😀'));
    assert.equal(r.apply(command(f,2)).reason,'failedVisit');w.dispatch=original;r.dispose();
  }
});

test('bad action references are rejected before world start; prestarted adapters cannot show title',()=>{
  const w=world();assert.throws(()=>runtime.create({ui:library([screen('title','title',action(add('level:missing')))]),imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1},w));
  assert.equal(w.isStarted(),false);w.dispose();
  const active=world();active.start();assert.throws(()=>runtime.create({ui:library([screen('title','title')]),imageSizes:{},levelId:'A',visitEpoch:'v',resourceRevision:1},active),/defer start/);active.dispose();
});

test('returned frames and receipts are isolated; old display history and closed visits reject input',()=>{
  const {r,w}=setup();const f=snap(r),c=command(f,1);f.ui.projections[0].nodes[1].enabled=false;
  const receipt=r.apply(c);assert.equal(receipt.status,'applied');receipt.status='bad';assert.equal(r.apply(c).status,'applied');
  for(let i=0;i<33;i++)snap(r);assert.equal(r.apply(command(f,2)).reason,'staleDisplay');
  assert.equal(variables(w)['level:count'],1);r.dispose();r.dispose();assert.throws(()=>r.apply(command(f,3)),/disposed/);assert.throws(()=>w.snapshot(),/종료/);
});

test('legacy simulations still start immediately, while explicit deferStart also blocks accumulated input edges',()=>{
  const s=VibeEngine.validate(scene()),legacy=VibeSimulation.create(s);assert.equal(variables(legacy)['level:starts'],1);legacy.dispose();
  const w=world();w.input({keys:['KeyW'],jump:1,interact:1,paused:false});w.advance(.1);assert.equal(w.snapshot().playTime,0);
  w.start();w.input({keys:[],jump:1,interact:1,paused:false});w.advance(.05);assert.equal(variables(w)['level:starts'],1);w.dispose();
});
