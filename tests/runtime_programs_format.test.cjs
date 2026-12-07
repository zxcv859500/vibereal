'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
for(const name of ['components','runtime_programs'])require('../web/scene/'+name+'.js');
const clone=structuredClone,entity=id=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components:{}});
const prototypes=[{id:'plain',object:entity('proto')},{id:'gate',object:{id:'gate',name:'gate',type:'gate',x:0,y:0,z:0,scale:1}}];
const empty=()=>({version:7,variables:[],signals:[],functions:[],rules:[]});
const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
const variable=(id,type='number',initial=0,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const rule=(actions,event={type:'start'},id='start')=>({id,name:id,event,conditions:[],actions,once:false});
const program=(id='enemy')=>({id,nodes:[{id:'root',prototypeId:'plain'}],inputs:inputs(),logic:empty()});
const wrapper=()=>({version:2,logic:empty(),projectFunctions:[],programs:[program()]});
const spawn=(extra={})=>({type:'spawnProgram',programId:'enemy',bindings:bindings(),...extra});
const valid=value=>VibeRuntimePrograms.validate(value,[entity('hero')],prototypes);
const withSpawn=()=>{const value=wrapper();value.logic.rules=[rule([spawn()])];return value;};

test('compiled-v2 is explicit, owns its copy, and keeps the public/v1 grammar closed',()=>{
  const source=withSpawn(),before=clone(source),result=valid(source);
  assert.deepEqual(source,before);assert.equal(result.logic.rules[0].actions[0].parent,null);assert.equal(result.logic.rules[0].actions[0].active,true);
  result.programs[0].nodes[0].id='changed';assert.equal(source.programs[0].nodes[0].id,'root');
  for(const version of [1,4,'2'])assert.throws(()=>valid({...source,version}),/형식 2/);
  assert.throws(()=>VibeComponents.runtimeLogic(source.logic,[entity('hero')],[],prototypes),/행동/);
  const publicLogic=clone(source.logic);publicLogic.version=6;assert.throws(()=>VibeComponents.logic(publicLogic,[entity('hero')]),/행동/);
  assert.throws(()=>valid({...source,ignored:1}),/속성/);
  assert.equal(VibeComponents.properties.length,58);
});

test('strict JSON rejects holes, extra array keys, cycles, invalid numbers and class instances',()=>{
  for(const mutate of [v=>{v.programs.length=2;},v=>{v.programs.extra=true;},v=>{v.programs[0].logic.rules=[v];},v=>{v.programs[0].id=NaN;},v=>{v.programs[0]=new Date();}]){
    const value=wrapper();mutate(value);assert.throws(()=>valid(value));
  }
});

test('all template signatures are registered before recursive program bodies are validated',()=>{
  const value=wrapper();value.programs.push(program('drop'));
  value.programs[0].logic.rules=[rule([spawn({programId:'drop'})])];value.programs[1].logic.rules=[rule([spawn()])];
  assert.equal(valid(value).programs.length,2);
  value.programs[1].logic.rules[0].actions[0].programId='missing';assert.throws(()=>valid(value),/생성 프로그램/);
});

test('program node graph accepts forward parents and rejects cycles, forests and depth overflow',()=>{
  const value=wrapper();value.programs[0].nodes=[{id:'root',prototypeId:'plain'},{id:'child',prototypeId:'plain',parentIndex:2},{id:'middle',prototypeId:'plain',parentIndex:0}];
  assert.equal(valid(value).programs[0].nodes.length,3);
  for(const mutate of [v=>{v.nodes[0].parentIndex=1;},v=>{delete v.nodes[1].parentIndex;},v=>{v.nodes[2].parentIndex=1;},v=>{v.nodes[1].id='root';},v=>{v.nodes[1].prototypeId='missing';}]){
    const next=clone(value);mutate(next.programs[0]);assert.throws(()=>valid(next));
  }
  value.programs[0].nodes=Array.from({length:32},(_,i)=>({id:'n'+i,prototypeId:'plain',...(i?{parentIndex:i-1}:{})}));assert.equal(valid(value).programs[0].nodes.length,32);
  value.programs[0].nodes.push({id:'n32',prototypeId:'plain',parentIndex:31});assert.throws(()=>valid(value),/깊이/);
});

test('a nullable external parent does not consume a statically assumed hierarchy level',()=>{
  const value=withSpawn(),spawner=value.programs[0],chain=program('chain');
  spawner.inputs.actors=[{id:'parent',name:'Parent'}];value.logic.rules[0].actions[0].bindings.actors.parent=null;
  chain.nodes=Array.from({length:32},(_,i)=>({id:'n'+i,prototypeId:'plain',...(i?{parentIndex:i-1}:{})}));
  spawner.logic.rules=[rule([spawn({programId:'chain',parent:{kind:'actor',actor:'binding:parent'}})])];value.programs.push(chain);
  assert.equal(valid(value).programs[1].nodes.length,32);
});

test('typed external variable and signal slots are validated without copying them into private declarations',()=>{
  const value=withSpawn(),p=value.programs[0],a=value.logic.rules[0].actions[0];
  value.logic.variables=[variable('score')];value.logic.signals=[{name:'notice',type:'number'}];
  p.inputs.variables=[{id:'score',name:'Score',type:'number'}];p.inputs.signals=[{id:'notice',name:'Notice',type:'number'}];
  a.bindings.variables.score='level:score';a.bindings.signals.notice='notice';
  p.logic.rules=[rule([{type:'add',variable:'binding:score',value:1},{type:'emit',name:'binding:notice',payload:2}])];
  const result=valid(value);assert.deepEqual(result.programs[0].logic.variables,[]);assert.deepEqual(result.programs[0].logic.signals,[]);
  for(const mutate of [v=>{v.bindings.variables.score='local:temp';},v=>{v.bindings.variables.score='level:missing';},v=>{delete v.bindings.signals.notice;},v=>{v.bindings.signals.notice='untyped';},v=>{v.bindings.actors.extra=null;}]){
    const next=clone(value);mutate(next.logic.rules[0].actions[0]);assert.throws(()=>valid(next));
  }
  p.logic.rules[0].actions[1].name='binding:missing';assert.throws(()=>valid(value),/외부 신호/);
});

test('actor input witnesses require only declared capabilities and preserve nullable actor values',()=>{
  const value=withSpawn(),p=value.programs[0],a=value.logic.rules[0].actions[0];
  p.inputs.actors=[{id:'target',name:'Target'}];a.bindings.actors.target=null;
  p.logic.variables=[variable('remembered','actor',null)];
  p.logic.rules=[rule([{type:'set',variable:'level:remembered',value:{kind:'actor',actor:'binding:target'}}])];assert.equal(valid(value).programs.length,1);
  p.logic.rules[0].actions=[{type:'set',variable:'level:remembered',value:{kind:'property',property:'physics.mass',target:{kind:'actor',actor:'binding:target'}}}];assert.throws(()=>valid(value),/body/);
  p.logic.variables=[variable('mass')];p.logic.rules[0].actions[0].variable='level:mass';p.inputs.actors[0].requires=['body'];
  assert.throws(()=>valid(value),/null/);
  // A dynamic actor expression is checked again against the real object at spawn time.
  value.logic.variables=[variable('target','actor',null)];a.bindings.actors.target={kind:'variable',variable:'level:target'};assert.equal(valid(value).programs.length,1);
  p.logic.rules[0].actions=[{type:'collision',target:{kind:'actor',actor:'binding:target'},enabled:true}];assert.throws(()=>valid(value),/충돌/);
  p.inputs.actors[0].requires=['collider'];assert.equal(valid(value).programs.length,1);
});

test('compiled impulse defers dynamic-body checks for body inputs and rejects forced controllers',()=>{
  const value=withSpawn(),p=value.programs[0];value.logic.rules[0].actions=[{type:'message',text:'ready'}];
  p.inputs.actors=[{id:'target',name:'Target',requires:['collider']}];
  p.logic.rules=[rule([{type:'impulse',target:{kind:'actor',actor:'binding:target'},value:[1,0,0]}])];
  assert.equal(valid(value).programs.length,1);
  p.inputs.actors[0].requires=['body'];assert.equal(valid(value).programs.length,1);
  p.inputs.actors[0].requires=['controller'];
  assert.throws(()=>valid(value),/조작 컴포넌트/,'controller-only input must not receive an impulse');
  p.inputs.actors[0].requires=['collider','controller'];
  assert.throws(()=>valid(value),/조작 컴포넌트/,'a collider guarantee must not hide a forced controller');
  delete p.inputs.actors[0].requires;
  assert.throws(()=>valid(value),/body|collider/,'unconstrained actor input cannot be an impulse target');
});

test('private state cannot own game variables or borrow undeclared actors/functions',()=>{
  const value=wrapper(),p=value.programs[0];p.logic.variables=[variable('bad','number',0,{scope:'game'})];assert.throws(()=>valid(value),/게임 변수/);
  p.logic.variables=[];p.logic.rules=[rule([{type:'destroy',target:{kind:'actor',actor:'hero'}}])];assert.throws(()=>valid(value),/액터/);
  p.logic.rules=[rule([{type:'call',function:'missing',arguments:[]}])];assert.throws(()=>valid(value),/함수/);
});

test('input IDs are unique across categories and choices must match the durable target slot',()=>{
  const value=withSpawn(),p=value.programs[0],a=value.logic.rules[0].actions[0];
  p.inputs.variables=[{id:'mode',name:'Mode',type:'string',options:['idle','attack']}];
  value.logic.variables=[variable('mode','string','idle',{options:['idle','attack']})];a.bindings.variables.mode='level:mode';assert.equal(valid(value).programs.length,1);
  value.logic.variables[0].options=['idle'];assert.throws(()=>valid(value),/선택지/);
  p.inputs.actors=[{id:'mode',name:'Duplicate'}];assert.throws(()=>valid(value),/고유/);
});

test('untyped signals stay private or explicitly aliased and actor signals remain unsupported',()=>{
  const value=withSpawn(),p=value.programs[0],a=value.logic.rules[0].actions[0];
  p.inputs.signals=[{id:'ping',name:'Ping',type:'none'}];a.bindings.signals.ping='outside';
  p.logic.rules=[rule([{type:'emit',name:'binding:ping'}],{type:'signal',name:'binding:ping'})];assert.equal(valid(value).programs.length,1);
  p.logic.rules[0].actions[0].payload=1;assert.throws(()=>valid(value),/payload/);
  delete p.logic.rules[0].actions[0].payload;p.inputs.signals[0].type='actor';assert.throws(()=>valid(value),/신호 입력 타입/);
});

test('program gate and portal actions resolve only declared portal inputs',()=>{
  const value=withSpawn(),p=value.programs[0],a=value.logic.rules[0].actions[0];
  p.nodes[0]={id:'door',prototypeId:'gate',portal:{levelId:'binding:exit'}};p.inputs.portals=[{id:'exit',name:'Exit'}];a.bindings.portals.exit={levelId:'other',actorId:'arrival'};
  p.logic.rules=[rule([{type:'portal',levelId:'binding:exit'}])];assert.equal(valid(value).programs.length,1);
  p.nodes[0].prototypeId='plain';assert.throws(()=>valid(value),/관문/);p.nodes[0].prototypeId='gate';
  p.nodes[0].portal.actorId='no';assert.throws(()=>valid(value),/속성/);delete p.nodes[0].portal.actorId;
  p.logic.rules[0].actions[0].levelId='binding:missing';assert.throws(()=>valid(value),/포탈 입력/);
  p.logic.rules[0].actions[0].levelId='other';assert.throws(()=>valid(value),/포탈 입력/);
  p.logic.rules=[];delete p.nodes[0].portal;
  const staticCatalog=clone(prototypes);staticCatalog[1].object.portal={levelId:'hidden'};
  assert.throws(()=>VibeRuntimePrograms.validate(value,[entity('hero')],staticCatalog),/포탈 입력/);
});

test('shared functions may spawn through actor arguments but cannot capture persistent slots',()=>{
  const value=wrapper(),p=value.programs[0];p.inputs.actors=[{id:'owner',name:'Owner'}];
  const action=spawn();action.bindings.actors.owner={kind:'parameter',parameter:'owner'};
  value.projectFunctions=[{id:'make',name:'Make',parameters:[{id:'owner',name:'Owner',type:'actor'}],locals:[],returnType:'void',actions:[action]}];assert.equal(valid(value).projectFunctions.length,1);
  p.inputs.variables=[{id:'score',name:'Score',type:'number'}];action.bindings.variables.score='level:score';value.logic.variables=[variable('score')];assert.throws(()=>valid(value),/변수/);
});

test('independent catalog byte/count budgets include unused programs and malformed branches',()=>{
  const value=wrapper();value.programs=Array.from({length:64},(_,i)=>program('p'+i));assert.equal(valid(value).programs.length,64);
  value.programs.push(program('tooMany'));assert.throws(()=>valid(value),/0~64/);
  const large=wrapper();large.programs[0].logic.rules=[rule([{type:'message',text:'x'.repeat(1024*1024)}])];assert.throws(()=>valid(large),/1 MiB/);
  const inputsOverflow=wrapper();inputsOverflow.programs[0].inputs.portals=Array.from({length:32},(_,i)=>({id:'p'+i,name:'P'}));inputsOverflow.programs[0].inputs.actors=[{id:'last',name:'Last'}];assert.throws(()=>valid(inputsOverflow),/합쳐 32/);
});

test('retained library byte budget includes normalized defaults, not only the smaller input',()=>{
  const value=wrapper();value.programs=Array.from({length:64},(_,i)=>{
    const p=program('p'+i);p.logic.rules=Array.from({length:4},(_,j)=>rule(Array.from({length:32},()=>spawn({programId:p.id})),{type:'start'},'r'+j));return p;
  });
  assert.ok(VibeComponents.jsonBytes(value.programs)<1024*1024);
  assert.throws(()=>valid(value),/기본값을 포함한 프로그램 원본/);
});
