const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const vm=require('node:vm');
global.window=global;global.THREE=require('../web/vendor/three.min.js');global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation','commands','runtime/levels'])require('../web/'+name+'.js');
global.encodeVertices=values=>Array.from(values);
const clone=structuredClone;
const variable=(id,type='number',initial=0,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const parameter=(id,type='number',extra={})=>({id,name:id,type,...extra});
const local=(id,type='number',initial=0)=>({id,name:id,type,initial});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,locals,returnType,actions});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const ref=variable=>({kind:'variable',variable}),param=parameter=>({kind:'parameter',parameter});
const actor=actor=>({kind:'actor',actor}),event=field=>({kind:'event',field});
const op=(op,...args)=>({kind:'operation',op,args});
const set=(variable,value)=>({type:'set',variable,value});
const ret=value=>({type:'return',...(value!==undefined?{value}:{})});
const branch=(condition,yes=[],no=[])=>({type:'if',condition,then:yes,else:no});
const call=(id,args={},result,scope)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{}),...(scope?{scope}:{})});
const sharedCall=(id,args={},result)=>call(id,args,result,'project');
const message=text=>({type:'message',text});
const entity=(id,x,components)=>({id,name:id,type:'entity',x,y:0,z:0,scale:1,components});
const collider={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,2,1],offset:[0,1,0]};
function scene(variables=[],rules=[],functions=[]){return {version:8,name:'공용 함수',theme:'grove',goal:0,speed:4,
  objects:[entity('hero',0,{render:{shape:'player'},controller:{speed:4,jump:7.35}}),entity('door',5,{render:{shape:'box'},collider:clone(collider)}),entity('sensor',0,{trigger:{shape:'box',size:[3,3,3],offset:[0,1,0]}})],
  rules:{mode:'custom',seconds:60},logic:{version:4,variables,signals:[],functions,rules}};}
const valid=(s,f=[])=>VibeEngine.validate(s,f);
function run(s,f=[]){const performed=[],runtime=VibeBehavior.create(valid(s,f),a=>performed.push(a),f);runtime.tick(0);return {runtime,performed,values:runtime.snapshot().variables};}
const simulate=(s,f=[])=>VibeSimulation.create(valid(s,f),[],f);
const library=()=>[fn('bump',[parameter('n')],[{type:'add',variable:'local:temp',value:param('n')},ret(ref('local:temp'))],'number',[local('temp','number',3)])];

test('logic 4 promotes only its scene, old scenes and local commands retain their versions and never store context',()=>{
  const lib=library();
  const s=scene([variable('n')],[rule('start',[sharedCall('bump',{n:2},'level:n')])]);
  s.version=7;assert.equal(valid(s,lib).version,8);assert.equal(run(s,lib).values['level:n'],5);
  assert.throws(()=>valid(s),/project:bump/);
  for(const version of [1,2,4,5,6,7,8]){
    const old=VibeEngine.starter();old.version=version;
    assert.equal(valid(old,lib).version,version);assert.ok(!Object.hasOwn(valid(old,lib),'projectFunctions'));
  }
  const old=scene();old.version=7;old.logic.version=3;
  assert.equal(valid(old,lib).version,7);assert.equal(VibeCommands.plan('중력을 4로 바꿔 줘',old,null,lib).scene.version,7);
  const before=JSON.stringify(lib),planned=VibeCommands.plan('중력을 4로 바꿔 줘',s,null,lib).scene;
  assert.equal(planned.version,8);assert.deepEqual(planned.logic,s.logic);assert.ok(!Object.hasOwn(planned,'projectFunctions'));assert.equal(JSON.stringify(lib),before);
  for(const scope of ['project','level','',null]){const bad=clone(old);bad.logic.rules=[rule('call',[{...call('bump',{n:1}),scope}])];assert.throws(()=>valid(bad,lib));}
  for(const scope of ['level','',null,1]){const bad=clone(s);bad.logic.rules[0].actions[0].scope=scope;assert.throws(()=>valid(bad,lib));}
  assert.throws(()=>valid({...s,projectFunctions:lib},lib),/projectFunctions/);
  assert.throws(()=>valid(s,null),/프로젝트 공용 함수/);
});

test('same IDs stay in separate namespaces, named arguments survive reordering and shared locals start fresh',()=>{
  const lib=library(),localFn=fn('bump',[parameter('n')],[ret(op('add',param('n'),100))],'number');
  const s=scene([variable('local'),variable('shared'),variable('again')],[rule('start',[
    call('bump',{n:2},'level:local'),sharedCall('bump',{n:2},'level:shared'),sharedCall('bump',{n:7},'level:again')])],[localFn]);
  assert.deepEqual({...run(s,lib).values},{'level:local':102,'level:shared':5,'level:again':10});
  const missing=clone(s);missing.logic.functions=[];assert.throws(()=>valid(missing,lib),/level:bump/);
  const both=clone(s);both.logic.rules[0].actions=[sharedCall('bump',{n:2},'level:shared')];assert.throws(()=>valid(both,[]),/project:bump/);
  lib[0].parameters.push(parameter('label','string'));lib[0].name='이름 변경';
  s.logic.rules[0].actions=s.logic.rules[0].actions.map(a=>a.scope?{...a,arguments:[{parameter:'label',value:'명시적 연결'},...a.arguments]}:a);
  const first=run(s,lib).values;lib[0].parameters.reverse();assert.deepEqual(run(s,lib).values,first);
});

test('shared actor parameters affect real geometry/collision and capability forwarding is checked in every unused body',()=>{
  const apply=fn('apply',[parameter('who','actor',{requiresCollision:true}),parameter('x')],[
    {type:'move',target:param('who'),value:[param('x'),1,0]},
    {type:'rotate',target:param('who'),value:[0,90,0]},
    {type:'collision',target:param('who'),enabled:false},ret(param('x'))],'number');
  const forward=fn('forward',[parameter('who','actor',{requiresCollision:true})],[sharedCall('apply',{who:param('who'),x:6},'local:n'),ret(ref('local:n'))],'number',[local('n')]);
  const lib=[apply,forward],s=scene([variable('n')],[rule('start',[sharedCall('forward',{who:actor('door')},'level:n')])]);
  const mesh=VibeMesh.bake(s,lib);assert.ok(mesh.parts.some(p=>p.id==='door'));assert.throws(()=>VibeMesh.bake(s),/project:forward/);
  const state=simulate(s,lib).snapshot();assert.equal(state.logic.variables['level:n'],6);assert.deepEqual(state.logic.transforms.door,{position:[6,1,0],rotation:[0,90,0]});assert.equal(state.logic.collision.door,false);
  const pose=state.poses.find(p=>p.id==='door');assert.deepEqual(pose.matrix.slice(12,15),[6,1,0]);
  for(const who of ['door',actor('sensor'),actor('missing'),{kind:'literal',value:'door'}]){const bad=clone(s);bad.logic.rules[0].actions=[sharedCall('forward',{who})];assert.throws(()=>valid(bad,lib));}
  const touch=clone(s);touch.logic.rules=[rule('touch',[sharedCall('forward',{who:event('actor')})],{type:'interact',source:'sensor'})];assert.throws(()=>valid(touch,lib),/충돌/);
  touch.objects[2].components.collider=clone(collider);assert.doesNotThrow(()=>valid(touch,lib));
  const bad=clone(lib);bad[1].parameters[0].requiresCollision=false;s.logic.rules=[];assert.throws(()=>valid(s,bad),/project:forward.*requiresCollision/);
  // Runtime rechecks actor existence/capability even after validation, before side effects.
  const checked=valid(touch,lib);delete checked.objects[2].components.collider;
  const interpreter=VibeBehavior.create(checked,()=>{throw new Error('should not perform');},lib);
  assert.throws(()=>interpreter.tick(0,{triggers:new Set(['sensor']),interactions:1}),/project:forward.arguments.who.*충돌체/);
});

test('shared contexts reject level state, event capture, fixed actor IDs, local calls, emit and portal even when never called',()=>{
  const s=scene([variable('n')],[],[fn('local',[],[ret()])]);
  const invalid=[set('level:n',1),set('game:n',1),set('entity:door:n',1),set('local:n',ref('level:n')),set('local:n',event('old')),
    {type:'visible',target:'door',enabled:true},{type:'visible',target:actor('door'),enabled:true},
    {type:'visible',target:event('actor'),enabled:true},message(event('type')),call('local'),call('bad'),
    {type:'emit',name:'event'},{type:'portal',levelId:'next'},sharedCall('missing'),sharedCall('bad',{n:actor('door')})];
  for(const action of invalid){
    const lib=[fn('bad',[],[ret(),branch(false,[action],[])],'void',[local('n')])];
    assert.throws(()=>valid(s,lib),/project:bad/);
    const noLogic=clone(s);delete noLogic.logic;assert.throws(()=>valid(noLogic,lib),/project:bad/);
  }
  const allowed=fn('pure',[parameter('n')],[set('local:n',op('add',param('n'),1)),ret(ref('local:n'))],'number',[local('n')]);
  assert.deepEqual(VibeComponents.projectFunctions([allowed]),[allowed]);
});

test('shared functions cannot apply physics impulses',()=>{
  const apply=fn('apply',[parameter('target','actor',{requiresCollision:true})],[
    {type:'impulse',target:param('target'),value:[1,0,0]}
  ]);
  assert.throws(()=>VibeComponents.projectFunctions([apply],13),/지원하지 않는 행동|프로젝트 공용 함수/);
});

test('runtime shared functions cannot respawn an actor supplied by the caller',()=>{
  const s=scene();
  for(const type of ['respawn','setRespawnPoint']){
    const shared=[fn('reset',[parameter('who','actor')],[{type,target:param('who')}])];
    const logic={version:7,variables:[],signals:[],functions:[],rules:[rule('start',[sharedCall('reset',{who:actor('door')})])]};
    assert.throws(()=>VibeComponents.runtimeLogic(logic,s.objects,shared),/프로젝트 공용 함수에서는 액터 리스폰 지점을 변경할 수 없습니다/);
  }
});

test('event data is explicitly captured by callers, shared results enqueue ordinary FIFO changes and omit call frames',()=>{
  const lib=[fn('delta',[parameter('before'),parameter('after')],[ret(op('subtract',param('after'),param('before')))],'number'),
    fn('hide',[parameter('who','actor')],[{type:'visible',target:param('who'),enabled:false},ret()])];
  const s=scene([variable('source'),variable('delta'),variable('payload'),variable('sourceID','string',''),variable('trace','string','')],[
    rule('start',[set('level:source',4),set('level:source',9),{type:'emit',name:'n',payload:9},set('level:trace','S')]),
    rule('change',[sharedCall('delta',{before:event('old'),after:event('new')},'level:delta'),set('level:trace',op('concat',ref('level:trace'),'C'))],{type:'change',variable:'level:source'}),
    rule('payload',[sharedCall('delta',{before:1,after:event('payload')},'level:payload')],{type:'signal',name:'n'}),
    rule('trace',[set('level:trace',op('concat',ref('level:trace'),'D'))],{type:'change',variable:'level:delta'}),
    rule('touch',[sharedCall('hide',{who:event('actor')}),set('level:sourceID',event('source'))],{type:'enter',source:'sensor'})]);
  s.logic.signals=[{name:'n',type:'number'}];
  const {runtime}=run(s,lib);runtime.tick(0,{triggers:new Set(['sensor'])});const state=runtime.snapshot();
  assert.equal(state.variables['level:delta'],5);assert.equal(state.variables['level:payload'],8);assert.equal(state.variables['level:trace'],'SCCDD');
  assert.equal(state.visible.sensor,false);assert.equal(state.variables['level:sourceID'],'sensor');
  assert.deepEqual(Object.keys(state).sort(),['collision','once','transforms','variables','visible']);
});

test('mixed local/shared recursion shares depth 8 and tick budget 2048 without resetting at scope changes',()=>{
  const recur=fn('recur',[parameter('n')],[branch(op('gt',param('n'),0),[sharedCall('recur',{n:op('subtract',param('n'),1)})])]);
  const s=scene([], [rule('start',[call('entry',{n:6})])],[fn('entry',[parameter('n')],[sharedCall('recur',{n:param('n')})])]);
  assert.doesNotThrow(()=>run(s,[recur]));s.logic.rules[0].actions=[call('entry',{n:7})];
  assert.throws(()=>run(s,[recur]),/level:entry.*project:recur.*깊이 8/);
  const busy=clone(recur);busy.actions[0].then.push(clone(busy.actions[0].then[0]),clone(busy.actions[0].then[0]));busy.locals=Array.from({length:8},(_,i)=>local('v'+i));
  s.logic.rules[0].actions=[call('entry',{n:6})];assert.throws(()=>run(s,[busy]),/2,048/);
  // Mutual project recursion uses the same finite stack and retains both IDs.
  const a=fn('a',[],[sharedCall('b')]),b=fn('b',[],[sharedCall('a')]);s.logic.rules[0].actions=[sharedCall('a')];s.logic.functions=[];
  assert.throws(()=>run(s,[a,b]),/project:a.*project:b.*깊이 8/);
});

test('shared win/lose unwind all callers, skip result storage and discard queued changes while return is local',()=>{
  for(const type of ['win','lose']){
    const lib=[fn('finish',[],[{type,text:'끝'},ret(99)],'number')];
    const s=scene([variable('n','number',-1),variable('queued'),variable('after')],[
      rule('start',[set('level:queued',1),call('outer',{},'level:n'),set('level:after',1)]),
      rule('later',[set('level:after',2)],{type:'change',variable:'level:queued'})
    ],[fn('outer',[],[sharedCall('finish',{},'local:n'),ret(ref('local:n'))],'number',[local('n')])]);
    const {runtime,performed}=run(s,lib);assert.deepEqual({...runtime.snapshot().variables},{'level:n':-1,'level:queued':1,'level:after':0});assert.deepEqual(performed,[{type,text:'끝'}]);runtime.tick(0);assert.equal(runtime.snapshot().variables['level:after'],0);
  }
  const s=scene([variable('n')],[rule('start',[sharedCall('bump',{n:2},'level:n'),{type:'add',variable:'level:n',value:1}])]);assert.equal(run(s,library()).values['level:n'],6);
  const bad=[fn('state',[],[ret('invalid')],'string')],state=scene([variable('state','string','closed',{options:['closed','open']})],[rule('start',[sharedCall('state',{},'level:state')])]);
  assert.throws(()=>run(state,bad),/project:state.result.*허용되지 않은 상태/);
});

function sizedText(bytes){return '😀'.repeat(Math.floor(bytes/4))+['','x','é','한'][bytes%4];}
function fillMessages(value,target){
  let remaining=target-VibeComponents.jsonBytes(value);
  function visit(node){if(!node||typeof node!=='object')return;
    if(node.type==='message'&&remaining>0){const add=Math.min(959,remaining);node.text=sizedText(1+add);remaining-=add;}
    for(const item of Object.values(node))if(item&&typeof item==='object')visit(item);
  }
  visit(value);assert.equal(remaining,0);assert.equal(VibeComponents.jsonBytes(value),target);return value;
}

test('each scope permits 32 functions; central UTF-8 512 KiB and combined scene/context 3 MiB are exact boundaries',()=>{
  const functions=Array.from({length:32},(_,i)=>fn('f'+i,[],[ret()])),s=scene([],[],clone(functions));
  assert.doesNotThrow(()=>valid(s,functions));assert.throws(()=>valid(s,[...functions,fn('overflow',[],[ret()])]),/32/);
  const body=()=>[branch(true,Array.from({length:31},()=>message('x')),Array.from({length:31},()=>message('x'))),branch(true,Array.from({length:31},()=>message('x')),Array.from({length:31},()=>message('x'))),message('x'),message('x')];
  const big=fillMessages(Array.from({length:5},(_,i)=>fn('big'+i,[],body())),512*1024);
  assert.doesNotThrow(()=>VibeComponents.projectFunctions(big));const over=clone(big);over[0].name+='x';assert.throws(()=>VibeComponents.projectFunctions(over),/512 KiB/);
  const large=scene([],Array.from({length:128},(_,i)=>rule('r'+i,Array.from({length:32},()=>message('x')))));
  fillMessages(large,3*1024*1024-VibeComponents.jsonBytes(big));assert.doesNotThrow(()=>valid(large,big));large.name+='x';assert.throws(()=>valid(large,big),/합계 3 MiB/);
  for(const key of ['parameters','locals']){const f=fn('limit',[],[ret()]);f[key]=Array.from({length:9},(_,i)=>key==='parameters'?parameter('p'+i):local('v'+i));assert.throws(()=>VibeComponents.projectFunctions([f]),/8/);}
  let actions=[ret()];for(let i=0;i<7;i++)actions=[branch(true,actions)];assert.doesNotThrow(()=>VibeComponents.projectFunctions([fn('depth',[],actions)]));assert.throws(()=>VibeComponents.projectFunctions([fn('depth',[],[branch(true,actions)])]),/깊이.*8/);
  const tooMany=body();tooMany.push(message('x'));assert.throws(()=>VibeComponents.projectFunctions([fn('nodes',[],tooMany)]),/128/);
});

test('HTML rejects old-envelope libraries, invalid offscreen calls and unused shared bodies before mounting',()=>{
  const a=scene(),b=scene([],[],[fn('unused',[],[sharedCall('bump',{n:'wrong'})])]),lib=library();
  const project={version:8,name:'shared',startLevelId:'a',activeLevelId:'a',assets:[],projectFunctions:lib,levels:[{id:'a',scene:a},{id:'b',scene:b}]};
  const original=VibeEngine.mount;let mounted=0;VibeEngine.mount=()=>{mounted++;return {dispose(){},play(){}};};
  try {
    assert.throws(()=>VibeLevels.mount({},project),/레벨 b.*level:unused/);assert.equal(mounted,0);
    b.logic.functions[0].actions=[sharedCall('bump',{n:2})];assert.doesNotThrow(()=>VibeLevels.mount({},project));assert.equal(mounted,1);
    for(const value of [null,{},undefined]){const bad=clone(project);bad.projectFunctions=value;if(value===undefined)delete bad.projectFunctions;assert.throws(()=>VibeLevels.mount({},bad));}
    const old=clone(project);old.version=7;assert.throws(()=>VibeLevels.mount({},old),/형식 8/);
    const unused=clone(project);unused.projectFunctions.push(fn('unreachable',[],[branch(false,[set('level:missing',1)])]));assert.throws(()=>VibeLevels.mount({},unused),/project:unreachable/);
    assert.equal(mounted,1);
  } finally {VibeEngine.mount=original;}
});

test('desktop HTTP and standalone worker transports send separate scene/library contexts',async()=>{
  const sceneData=scene(),lib=library(),requests=[],posts=[];
  class Worker {constructor(){this.terminate=()=>{};}postMessage(data){posts.push(data);}}
  const context=vm.createContext({window:{},TextEncoder,AbortController,setTimeout,clearTimeout,Blob,Worker,
    URL:{createObjectURL:()=> 'blob:worker',revokeObjectURL(){}},document:{getElementById:()=>({textContent:''})},
    EventSource:class {close(){}},fetch:async(path,options)=>{requests.push({path,body:JSON.parse(options.body)});return {ok:true,json:async()=>({version:1,id:'session'})};}});
  vm.runInContext(fs.readFileSync(path.join(__dirname,'../web/runtime/client.js'),'utf8'),context);
  const standalone=context.window.VibeRuntime.standalone({scene:sceneData,colliders:[],projectFunctions:lib,projectVersion:13,authoringProjectVersion:37,actorSession:'run_1',levelId:'room'},()=>{},()=>{});
  assert.equal(posts[0].projectFunctions,lib);assert.equal(posts[0].authoringProjectVersion,37);assert.equal(posts[0].actorSession,'run_1');assert.equal(posts[0].levelId,'room');assert.ok(!Object.hasOwn(posts[0].scene,'projectFunctions'));standalone.close();
  const desktop=context.window.VibeRuntime.desktop({scene:sceneData,colliders:[],projectFunctions:lib},()=>{},()=>{});
  await new Promise(resolve=>setImmediate(resolve));assert.deepEqual(requests[0].body,{version:1,authoringProjectVersion:13,scene:sceneData,colliders:[],projectFunctions:lib});desktop.close();
  // Exercise the real worker entry with the real simulation, not only a sent packet.
  const frames=[];const worker=vm.createContext({self:{VibeSimulation,VibeSimulationLifecycle,close(){}},performance:{now:()=>0},postMessage:data=>frames.push(data),setInterval:()=>1,clearInterval(){}});
  vm.runInContext(fs.readFileSync(path.join(__dirname,'../web/runtime/worker.js'),'utf8'),worker);
  const playable=scene([variable('n')],[rule('start',[sharedCall('bump',{n:2},'level:n')])]);
  const door=playable.objects.find(object=>object.id==='door');
  door.components.collider=clone(collider);door.components.collider.kind='dynamic';
  door.components.hinge={connectedTo:'frame',anchor:[.5,0,0],connectedAnchor:[-.5,0,0],axis:[0,1,0],connectedAxis:[0,1,0],lowerLimit:-35,upperLimit:80,maxForce:2000,collideConnected:false};
  playable.objects.push(entity('frame',6,{render:{shape:'box'},collider:{...clone(collider),kind:'static'}}));
  playable.version=12;
  worker.self.onmessage({data:{type:'start',scene:playable,colliders:[],projectFunctions:lib,projectVersion:13,authoringProjectVersion:37,actorSession:'run_1',levelId:'room'}});
  assert.equal(frames[0].type,'frame',frames[0].message);assert.equal(frames[0].frame.logic.variables['level:n'],5);
  assert.deepEqual(frames[0].frame.poses.map(value=>value.id),playable.objects.map(value=>value.id));
});
