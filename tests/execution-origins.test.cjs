'use strict';
// Real interpreter, Simulation adapter and UI activation. Origins describe live
// code locations only; these tests do not claim a persistent checkpoint/restore.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+name+'.js');
const uiRuntime=require('../web/game-ui/runtime.js'),clone=structuredClone;
const actor=actor=>({kind:'actor',actor}),wait=seconds=>({type:'wait',seconds});
const message=text=>({type:'message',text}),add=(value=1)=>({type:'add',variable:'level:count',value});
const call=(id,scope)=>({type:'call',function:id,arguments:[],...(scope?{scope}:{})});
const fn=(id,actions,extra={})=>({id,name:id,parameters:[],locals:[],returnType:'void',actions,...extra});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const branch=actions=>({type:'if',condition:true,then:actions,else:[]});
const address=(container,kind,id,containerId)=>({container,...(containerId?{containerId}:{}),kind,id});
const uiAddress=(screen='hud',node='button')=>address('ui','uiAction',node,screen);
const position=(body,actionIndex,branches=[])=>({body,branches,actionIndex});
const origin=(screenId='hud',nodeId='button',levelId='room')=>({levelId,screenId,nodeId});
const entry=(actions,screenId='hud',nodeId='button')=>({screenId,nodeId,actions});
function scene(version=6){
  return {version:10,name:'Execution origins',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1},
    {id:'door',name:'door',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}}],logic:{version,
      variables:['count','starts'].map(id=>({id,name:id,scope:'level',type:'number',initial:0})),rules:[],
      ...(version>=2?{signals:[{name:'ping',type:'number'}]}:{}),...(version>=3?{functions:[]}:{})}};
}
function world(source=scene(),shared=[]){return VibeSimulation.create(VibeEngine.validate(source,shared),[],shared,undefined,{deferStart:true});}
const count=w=>w.snapshot().logic.variables['level:count'];
function advance(w,seconds){for(let left=seconds;left>1e-10;left-=1/60)w.advance(Math.min(left,1/60));}
function bind(w,entries){const checked=entries.map(e=>({...e,actions:w.validateActions(e.actions)}));w.bindUIActions('room',checked);return checked;}
function onlyFlow(w){const report=w.executionOrigins();assert.equal(report.flows.length,1);return report.flows[0];}
function uiScreen(id,x,actions){
  const rect={anchor:[0,0],pivot:[0,0],position:[0,0],size:[100,100]};
  return {id,name:id,role:'hud',modal:false,levels:['room'],root:'root',nodes:[
    {id:'root',name:'root',type:'container',parent:'',rect,visible:true,enabled:true,hitTest:'none',layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'},
    {id:'button',name:'button',type:'button',parent:'root',rect:{...rect,position:[x,0],size:[30,20]},visible:true,enabled:true,hitTest:'auto',text:'Run',fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#222222ff',onClick:{kind:'actions',actions}}]};
}
function uiCommand(r,seq,screenId,x,extra={}){const f=r.snapshot(100,100,1);return {seq,visitEpoch:f.ui.visitEpoch,resourceRevision:f.ui.resourceRevision,frame:f.ui.frame,viewportRevision:f.ui.viewportRevision,kind:'activate',screenId,nodeId:'button',x,y:5,...extra};}
function uiIntent(r,seq,intent){const f=r.snapshot(100,100,1);return {seq,visitEpoch:f.ui.visitEpoch,resourceRevision:f.ui.resourceRevision,frame:f.ui.frame,viewportRevision:f.ui.viewportRevision,kind:'intent',intent};}

test('actual UI and Simulation retain screen/node identity for identical compiled bodies without replaying rejected input',()=>{
  const actions=[wait(.2),add()],w=world();let r;
  const config={ui:{version:2,referenceSize:[100,100],images:[],screens:[uiScreen('left',0,clone(actions)),uiScreen('right',60,clone(actions))]},
    imageSizes:{},levelId:'room',visitEpoch:'visit',resourceRevision:1,phase:'playing',
    compiledActions:{version:1,actionVersion:7,entries:[entry(clone(actions),'right'),entry(clone(actions),'left')]}};
  const before=clone(config);
  try{
    r=uiRuntime.create(config,w);
    const first=uiCommand(r,1,'left',5),receipt=r.apply(first);assert.equal(receipt.status,'applied');
    assert.deepEqual(r.apply(clone(first)),receipt);assert.equal(w.executionOrigins().flows.length,1);
    assert.equal(r.apply(uiCommand(r,2,'right',65,{visitEpoch:'old'})).reason,'staleVisit');
    assert.equal(w.executionOrigins().flows.length,1);
    assert.equal(r.apply(uiCommand(r,3,'right',65)).status,'applied');
    const report=w.executionOrigins();assert.equal(report.levelId,'room');
    assert.deepEqual(report.flows.map(f=>f.root),[uiAddress('left'),uiAddress('right')]);
    assert.ok(report.flows[0].order<report.flows[1].order);
    for(const flow of report.flows){assert.deepEqual(flow.current,position(flow.root,0));assert.equal(flow.suspended,true);}
    r.apply(uiIntent(r,4,'pause'));r.advance(.5);assert.equal(count(w),0);assert.equal(w.executionOrigins().flows.length,2);
    r.apply(uiIntent(r,5,'resume'));for(let i=0;i<15;i++)r.advance(1/60);
    assert.equal(count(w),2);assert.deepEqual(w.executionOrigins().flows,[]);assert.deepEqual(config,before);
  }finally{if(r)r.dispose();else w.dispose();}
});

test('nested UI branches and level/project calls retain distinct bodies and caller positions across wait',()=>{
  const source=scene();source.logic.functions=[fn('same',[call('same','project')])];
  const shared=[fn('same',[call('leaf','project')]),fn('leaf',[branch([wait(0),message('leaf resumed')])])];
  const w=world(source,shared),actions=[branch([call('same')]),add()];
  try{
    const [bound]=bind(w,[entry(actions)]);w.dispatch(bound.actions,origin());
    const flow=onlyFlow(w),root=uiAddress(),local=address('world','function','same'),project=address('project','function','same'),leaf=address('project','function','leaf');
    assert.deepEqual(flow.root,root);assert.deepEqual(flow.current,position(leaf,0,[{actionIndex:0,branch:'then'}]));
    const calls=flow.stack.filter(s=>s.kind==='call');assert.deepEqual(calls.map(s=>s.body),[local,project,leaf]);
    assert.deepEqual(calls.map(s=>s.callsite),[position(root,0,[{actionIndex:0,branch:'then'}]),position(local,0),position(project,0)]);
    assert.ok(calls.every(s=>s.context===null&&s.actionVersion===7));
    const waiting=flow.stack.at(-1);assert.equal(waiting.kind,'block');assert.equal(waiting.nextIndex,1);assert.equal(waiting.length,2);
    assert.equal(count(w),0);assert.equal(w.isStarted(),false);w.start();
    assert.equal(count(w),1);assert.equal(w.snapshot().status.message,'leaf resumed');assert.deepEqual(w.executionOrigins().flows,[]);
  }finally{w.dispose();}
});

test('named task replacement keeps the new UI root and fork callsite while deferred work waits for a real tick',()=>{
  const shared=[fn('work',[message({kind:'parameter',parameter:'label'}),wait(0),message('finished')],{parameters:[{id:'label',name:'label',type:'string'}]})];
  const task=label=>branch([{type:'startTask',target:actor('door'),name:'motion',scope:'project',function:'work',arguments:[{parameter:'label',value:label}]}]);
  const w=world(scene(),shared);
  try{
    const [a,b]=bind(w,[entry([task('first')],'left'),entry([task('second')],'right')]);
    w.dispatch(a.actions,origin('left'));const first=onlyFlow(w);assert.equal(first.current,null);
    w.dispatch(b.actions,origin('right'));let flow=onlyFlow(w);assert.ok(flow.order>first.order);
    assert.deepEqual(flow.root,uiAddress('right'));assert.deepEqual(flow.task,{actorId:'door',name:'motion'});
    assert.deepEqual(flow.forkedFrom,position(uiAddress('right'),0,[{actionIndex:0,branch:'then'}]));
    assert.equal(flow.current,null);assert.equal(w.isStarted(),false);
    assert.deepEqual(flow.stack.find(s=>s.kind==='call').body,address('project','function','work'));
    w.start();assert.equal(w.snapshot().status.message,'second');flow=onlyFlow(w);
    assert.deepEqual(flow.current,position(address('project','function','work'),1));
    advance(w,1/60);assert.equal(w.snapshot().status.message,'finished');assert.deepEqual(w.executionOrigins().flows,[]);
  }finally{w.dispose();}
});

test('a tween retains its executed branch location separately from the next cursor and releases it on completion or cancellation',()=>{
  for(const cancel of [false,true]){
    const w=world(),actions=[branch([{type:'tweenMove',target:actor('door'),value:[4,0,0],seconds:.2,easing:'linear'}]),add()];
    try{
      const [bound]=bind(w,[entry(actions)]);w.dispatch(bound.actions,origin());const flow=onlyFlow(w);
      assert.deepEqual(flow.current,position(uiAddress(),0,[{actionIndex:0,branch:'then'}]));
      assert.equal(flow.stack.at(-1).nextIndex,flow.stack.at(-1).length);assert.equal(flow.suspended,true);
      w.start();advance(w,.1);assert.ok(Math.abs(w.snapshot().logic.transforms.door.position[0]-2)<1e-8);
      assert.deepEqual(onlyFlow(w).current,flow.current);
      if(cancel)w.dispatch(w.validateActions([{type:'move',target:actor('door'),value:[1,0,0]}]));
      advance(w,.15);assert.equal(count(w),cancel?0:1);assert.equal(w.snapshot().logic.transforms.door.position[0],cancel?1:4);
      assert.deepEqual(w.executionOrigins().flows,[]);
    }finally{w.dispose();}
  }
});

test('UI-generated signals start world rule roots and preserve deferred start, payload and world action dialect',()=>{
  const source=scene();source.logic.rules=[rule('start',[{type:'add',variable:'level:starts',value:1}]),
    rule('receiver',[wait(0),add({kind:'event',field:'payload'})],{type:'signal',name:'ping'})];
  const w=world(source),actions=[{type:'emit',name:'ping',payload:7},wait(0),add()];
  try{
    const [bound]=bind(w,[entry(actions)]);w.dispatch(bound.actions,origin());
    const flows=w.executionOrigins().flows;assert.deepEqual(flows.map(f=>f.root),[uiAddress(),address('world','rule','receiver')]);
    assert.deepEqual(flows[1].current,position(address('world','rule','receiver'),0));
    assert.equal(flows[0].stack[0].actionVersion,7);assert.equal(flows[1].stack[0].actionVersion,6);
    assert.equal(w.snapshot().logic.variables['level:starts'],0);w.start();
    assert.equal(w.snapshot().logic.variables['level:starts'],1);assert.equal(count(w),8);assert.deepEqual(w.executionOrigins().flows,[]);
  }finally{w.dispose();}
});

test('bound UI origins do not promote old world terminal semantics or change FIFO rule order',()=>{
  for(const version of [1,2]){
    const source=scene(version);source.logic.rules=[rule('first',[message('first')],{type:'signal',name:'ping'}),
      rule('second',[{type:'win',text:'world won'},message('world continues')],{type:'signal',name:'ping'})];
    const w=world(source),before=clone(source);
    try{
      const [signal,end]=bind(w,[entry([{type:'emit',name:'ping',...(version===2?{payload:7}:{})}],'signal'),entry([{type:'win',text:'UI won'},message('must not run')],'end')]);
      w.dispatch(signal.actions,origin('signal'));assert.equal(w.snapshot().status.message,'world continues');
      w.dispatch(end.actions,origin('end'));assert.equal(w.snapshot().status.message,'UI won');assert.deepEqual(w.executionOrigins().flows,[]);
      assert.deepEqual(source,before);assert.equal(source.logic.version,version);
    }finally{w.dispose();}
  }
});

test('invalid UI origin or body is rejected before changing or cancelling an already waiting world flow',()=>{
  const source=scene();source.logic.rules=[rule('normal',[wait(.2),add()])];const w=world(source);
  try{
    const [bound]=bind(w,[entry([branch([add(7)])])]);w.start();const before=w.executionOrigins(),state=clone(w.snapshot().logic);
    for(const invalid of [null,{},[],origin('missing'),origin('hud','missing'),origin('hud','button','other'),{...origin(),extra:true}]){
      assert.throws(()=>w.dispatch(bound.actions,invalid));assert.deepEqual(w.executionOrigins(),before);assert.deepEqual(w.snapshot().logic,state);
    }
    assert.throws(()=>w.dispatch(w.validateActions([add(99)]),origin()));assert.deepEqual(w.executionOrigins(),before);assert.deepEqual(w.snapshot().logic,state);
    const sparse=bound.actions.slice();sparse.length++;
    assert.throws(()=>w.dispatch(sparse,origin()));assert.deepEqual(w.executionOrigins(),before);assert.deepEqual(w.snapshot().logic,state);
    const nestedSparse=clone(bound.actions);nestedSparse[0].then.length++;
    assert.throws(()=>w.dispatch(nestedSparse,origin()));assert.deepEqual(w.executionOrigins(),before);assert.deepEqual(w.snapshot().logic,state);
    const reordered=bound.actions.map(action=>Object.fromEntries(Object.entries(action).reverse()));
    w.dispatch(reordered,{nodeId:'button',screenId:'hud',levelId:'room'});assert.equal(count(w),7);advance(w,.25);assert.equal(count(w),8);assert.deepEqual(w.executionOrigins().flows,[]);
  }finally{w.dispose();}
});

test('binding is atomic and one-time, empty bindings are final, and omitted origins remain compatible',()=>{
  const w=world();
  try{
    const actions=w.validateActions([wait(0),add()]);
    assert.throws(()=>w.bindUIActions('room',[entry(actions),entry(clone(actions))]));
    assert.throws(()=>w.bindUIActions('room',[entry(actions),entry([{type:'unknown'}],'other')]));
    w.bindUIActions('room',[entry(actions)]);assert.throws(()=>w.bindUIActions('other',[]));
    w.dispatch(actions);const flow=onlyFlow(w);assert.equal(flow.root,null);assert.equal(flow.current.body,null);
    w.start();assert.equal(count(w),1);assert.throws(()=>w.bindUIActions('room',[]));
  }finally{w.dispose();}
  const empty=world();try{empty.bindUIActions('room',[]);assert.throws(()=>empty.bindUIActions('room',[]));empty.dispatch(empty.validateActions([add()]));assert.equal(count(empty),1);}finally{empty.dispose();}
});

test('input and returned origin metadata are owned and never become visit snapshot state',()=>{
  const w=world(),actions=[branch([wait(.1),add()])],entries=[entry(clone(actions))];
  try{
    w.bindUIActions('room',entries);entries[0].screenId='changed';entries[0].actions[0].then[0].seconds=600;
    const source=origin();w.dispatch(w.validateActions(actions),source);source.screenId='changed';
    const original=w.executionOrigins(),returned=w.executionOrigins();returned.levelId='other';returned.flows[0].root.id='other';
    returned.flows[0].current.branches[0].actionIndex=99;returned.flows[0].stack.at(-1).branches.push({actionIndex:0,branch:'else'});
    assert.deepEqual(w.executionOrigins(),original);assert.deepEqual(Object.keys(w.snapshot().logic).sort(),['collision','once','transforms','variables','visible']);
    w.start();advance(w,.15);assert.equal(count(w),1);assert.deepEqual(w.executionOrigins().flows,[]);
  }finally{w.dispose();}
  assert.throws(()=>w.executionOrigins());
});

test('program rule and local function bodies retain program identity while a shared callee keeps instance context',()=>{
  const plain={id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}},prototypes=[{id:'plain',object:plain}];
  const body={version:7,variables:[],signals:[],rules:[rule('begin',[call('same')])],functions:[fn('same',[wait(0),call('same','project')])]};
  const wrapper=VibeRuntimePrograms.validate({version:2,logic:{version:7,variables:[],signals:[],rules:[],functions:[]},
    projectFunctions:[fn('same',[wait(0),message('program finished')])],programs:[{id:'program_alpha',nodes:[{id:'root',prototypeId:'plain'}],inputs:{actors:[],variables:[],signals:[],portals:[]},logic:body}]},[],prototypes);
  const source={version:10,name:'Origin program',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[],logic:wrapper.logic};
  const context={config:{session:'origin-run',levelId:'room',catalog:[{id:'plain',controller:false}],actors:[]},prototypes,programs:wrapper.programs};
  const w=VibeSimulation.create(source,[],wrapper.projectFunctions,context,{deferStart:true});
  try{
    assert.throws(()=>w.bindUIActions('other',[]));
    const [bound]=bind(w,[entry([{type:'spawnProgram',programId:'program_alpha',bindings:{actors:{},variables:{},signals:{},portals:{}}}])]);
    w.dispatch(bound.actions,origin());w.start();const ref=w.snapshot().logic.instances[0].root;
    let flow=onlyFlow(w);assert.deepEqual(flow.root,address('program','rule','begin','program_alpha'));assert.deepEqual(flow.context,ref);
    assert.deepEqual(flow.current,position(address('program','function','same','program_alpha'),0));
    // One physics tick reaches the shared wait; a render interval of 1/60
    // contains two fixed ticks and would also complete that wait.
    advance(w,VibePhysics.fixedStep);flow=onlyFlow(w);assert.deepEqual(flow.current,position(address('project','function','same'),0));
    assert.deepEqual(flow.context,ref);assert.ok(flow.stack.filter(s=>s.kind==='call').every(s=>s.actionVersion===7));
    for(const frame of flow.stack)assert.deepEqual(frame.context,ref);
    assert.deepEqual(flow.stack.filter(s=>s.kind==='call').at(-1).callsite,position(address('program','function','same','program_alpha'),1));
    flow.context.actorId='mutated';flow.stack.at(-1).context.generation=999;assert.deepEqual(onlyFlow(w).context,ref);
    advance(w,VibePhysics.fixedStep);assert.equal(w.snapshot().status.message,'program finished');assert.deepEqual(w.executionOrigins().flows,[]);
    assert.equal(Object.hasOwn(w.visitSnapshot().logic,'executionOrigins'),false);
  }finally{w.dispose();}
});
