'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
global.window=global;
for(const name of ['transforms','components','format'])require('../web/scene/'+name+'.js');
require('../web/commands.js');
const copy=structuredClone;
const object=(id,components={})=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components});
const objects=[object('hero',{controller:{speed:4,jump:7}}),object('plain')];
const logic=(actions=[],variables=[],functions=[])=>({version:7,variables,signals:[],functions,rules:actions.length?[rule(actions)]:[]});
const rule=(actions,event={type:'start'},id='main')=>({id,name:id,event,conditions:[],actions,once:false});
const variable=(id,type='actor',initial=null,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const fn=(actions,parameters=[],returnType='void',locals=[])=>({id:'function',name:'function',parameters,returnType,locals,actions});
const actor=actor=>({kind:'actor',actor}),param=parameter=>({kind:'parameter',parameter}),ref=variable=>({kind:'variable',variable});
const property=(property,target)=>({kind:'property',property,target});
const set=(variable,value)=>({type:'set',variable,value});
const inputs=()=>({actors:[],variables:[],signals:[],portals:[]});
const bindings=()=>({actors:{},variables:{},signals:{},portals:{}});
const prefab=(id='enemy')=>({id,name:id,rootId:'root',objects:[object('root')],inputs:inputs()});
const options=(prefabs=[prefab()],projectVersion=12)=>({projectVersion,prefabs});
const spawn=extra=>({type:'spawn',prefabId:'enemy',bindings:bindings(),...extra});
const valid=(source,context=options(),shared=[])=>VibeComponents.logic(source,objects,shared,context);
const scene=source=>({version:12,name:'Public',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:copy(objects),...(source?{logic:source}:{})});

test('public7 and internal7 select different spawn dialects despite sharing the number',()=>{
  assert.equal(valid(logic([spawn()])).rules[0].actions[0].prefabId,'enemy');
  for(const action of [{type:'spawn',nodes:[{prototypeId:'internal'}]},{type:'spawnProgram',programId:'internal',bindings:bindings()},spawn({nodes:[]}),spawn({programId:'internal'})])assert.throws(()=>valid(logic([action])));
  assert.throws(()=>VibeComponents.runtimeLogic(logic([spawn()]),objects,[],[{id:'plain',object:object('prototype')}]));
  for(let version=1;version<=6;version++){
    const old={version,variables:[],rules:[],...(version>=2?{signals:[]}:{}),...(version>=3?{functions:[]}:{} )};
    assert.deepEqual(VibeComponents.logic(old,objects),old);
    old.rules=[rule([spawn()])];assert.throws(()=>valid(old));
  }
});

test('scene12 is explicit while standalone scenes cannot invent a prefab library',()=>{
  const value=scene(logic([{type:'destroy',target:null}]));assert.equal(VibeEngine.validate(value).version,12);
  for(const version of [1,2,4,5,6,7,8,9,10,11])assert.throws(()=>VibeEngine.validate({...value,version}));
  assert.throws(()=>VibeEngine.validate(scene(logic([spawn()]))),/프리팹/);
  assert.equal(VibeEngine.validate(scene(logic([spawn()])),[],options()).version,12);
  assert.equal(VibeEngine.validate(scene(logic([spawn()])),[],{prefabs:[prefab()]}).version,12);
  assert.equal(VibeComponents.logic(logic([spawn()]),objects,[],{prefabs:[prefab()]}).version,7);
  assert.equal(VibeEngine.validate({...scene(),version:10}).version,10);
  assert.throws(()=>VibeEngine.validate(value,[],options([],11)),/12/);
  assert.throws(()=>VibeComponents.logic(value.logic,objects,[],options([],11)),/12/);
});

test('version two signals remain valid and prefab state machines fail explicitly',()=>{
  const old={version:2,variables:[],signals:[],rules:[]};
  assert.deepEqual(VibeComponents.logic(old,objects),old);
  const definition=prefab();definition.logic={version:9,variables:[],signals:[],functions:[],rules:[],stateMachines:[{}]};
  assert.throws(()=>valid(logic(),options([definition],13)),/상태 머신은 프리팹/);
});

test('project13 prefab signatures accept behavior12 while project12 rejects it',()=>{
  const definition=prefab();definition.logic={version:12,variables:[],signals:[],functions:[],rules:[],stateMachines:[]};
  assert.doesNotThrow(()=>valid(logic(),options([definition],13)));
  assert.throws(()=>valid(logic(),options([definition],12)),/행동 버전/);
});

test('prefab authoring accepts bounded zero-input composition and rejects cycles or missing children',()=>{
  const child=prefab('child'),parent=prefab('parent');
  parent.nested=[{id:'nested-one',prefabId:'child',parentId:'root',placement:{x:1,y:0,z:0,scale:1}}];
  assert.doesNotThrow(()=>valid(logic(),options([parent,child],13)));
  assert.throws(()=>valid(logic(),options([parent],13)),/하위 프리팹 원본/);
  const recursive=prefab('child');recursive.nested=[{id:'back',prefabId:'parent',parentId:'root',placement:{x:0,y:0,z:0,scale:1}}];
  assert.throws(()=>valid(logic(),options([parent,recursive],13)),/순환 참조/);
  const external=prefab('child');external.inputs.actors=[{id:'actor',name:'외부 액터'}];
  assert.throws(()=>valid(logic(),options([parent,external],13)),/외부 입력/);
  const bad=copy(parent);bad.nested[0].parentId='missing';
  assert.throws(()=>valid(logic(),options([bad,child],13)),/하위 프리팹 ID·부모/);
  for(const placement of [{x:65,y:0,z:0,scale:1},{x:0,y:0,z:0,scale:.1},{x:0,y:0,z:0,scale:1,scale3:[0,1,1]}]){
    const invalid=copy(parent);invalid.nested[0].placement=placement;
    assert.throws(()=>valid(logic(),options([invalid,child],13)),/하위 프리팹/);
  }
  const chain=[prefab('depth-0')];
  for(let depth=1;depth<9;depth++){
    const value=prefab(`depth-${depth}`);
    value.nested=[{id:'nested',prefabId:`depth-${depth-1}`,parentId:'root',placement:{x:0,y:0,z:0,scale:1}}];
    chain.push(value);
  }
  assert.throws(()=>valid(logic(),options(chain,13)),/깊이는 8단계/);
  assert.doesNotThrow(()=>valid(logic(),options(chain.slice(0,8),13)));
  const large=prefab('large-child');
  for(let index=0;index<63;index++)large.objects.push({...object(`part-${index}`),parentId:'root'});
  const oversized=copy(parent);oversized.nested[0].prefabId=large.id;
  assert.throws(()=>valid(logic(),options([oversized,large],13)),/전체 액터는 64개/);
});

test('Go-captured nested prefab wire shape passes the browser authoring catalog',()=>{
  const captured=JSON.parse(fs.readFileSync(path.join(__dirname,'../testdata/prefab_nested_instance_capture.json'),'utf8'));
  const parent=prefab('captured-parent');parent.rootId=captured.parentId;parent.objects=[object(captured.parentId)];parent.nested=[captured];
  const child=prefab(captured.prefabId);
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion:13,prefabs:[parent,child]},13));
  const invalid=copy(captured);invalid.placement.parentId=invalid.parentId;parent.nested=[invalid];
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:13,prefabs:[parent,child]},13),/알 수 없는 속성: parentId/);
});

test('scene validation does not erase an invalid authoring context while adding defaults',()=>{
  for(const context of [null,[],new Map(),{projectVersion:null},{prefabs:null}])assert.throws(()=>VibeEngine.validate(scene(logic()),[],context));
});

test('scene12 custom permits zero or one controller while legacy and duplicate limits remain',()=>{
  const value=scene(logic());value.objects=[object('plain')];
  assert.equal(VibeEngine.validate(value).objects.length,1);
  assert.equal(VibeEngine.validate(scene(logic())).objects.length,2);
  const older=copy(value);older.version=10;delete older.logic;assert.throws(()=>VibeEngine.validate(older),/컨트롤러/);
  const duplicate=scene(logic());duplicate.objects.push(object('second',{controller:{speed:4,jump:7}}));assert.throws(()=>VibeEngine.validate(duplicate),/컨트롤러/);
});

test('nullable authored values require explicit null and never accept persisted weak references',()=>{
  const source=logic([set('game:held',null),set('game:held',{kind:'literal',value:null}),{type:'destroy',target:ref('game:held')}],[variable('held','actor',null,{scope:'game'})]);
  assert.equal(valid(source).variables[0].scope,'game');
  const raw={session:'run',levelId:'level',actorId:'plain',generation:0};
  for(const value of [raw,{kind:'literal',value:raw},'plain',0,false])assert.throws(()=>valid(logic([set('level:held',value)],[variable('held')])));
  for(const value of [raw,actor('plain'),undefined]){const item=variable('held');if(value===undefined)delete item.initial;else item.initial=value;assert.throws(()=>valid(logic([], [item])));}
  for(const type of ['number','boolean','string'])assert.throws(()=>valid(logic([],[variable('bad',type,null)])));
  const signal=logic();signal.signals=[{name:'bad',type:'actor'}];assert.throws(()=>valid(signal));
});

test('safe queries and actor equality use public7 typing without exposing runtime references',()=>{
  const source=logic([set('level:yes',property('actor.exists',null)),set('level:yes',property('actor.active',ref('level:held'))),set('level:yes',{kind:'operation',op:'eq',args:[actor('plain'),ref('level:held')]})],[variable('held'),variable('yes','boolean',false)]);
  assert.equal(valid(source).version,7);
  for(const value of [{kind:'operation',op:'eq',args:[actor('plain'),1]},property('physics.mass',null)])assert.throws(()=>valid(logic([set('level:yes',value)],[variable('yes','boolean',false)])));
  const comparison=fn([{type:'return',value:{kind:'operation',op:'eq',args:[param('a'),param('b')]}}],[{id:'a',name:'a',type:'actor'},{id:'b',name:'b',type:'actor'}],'boolean');
  assert.equal(valid(logic([],[],[comparison])).functions.length,1);
  assert.throws(()=>valid({...logic([],[],[comparison]),version:6}));
  assert.throws(()=>VibeComponents.projectFunctions([comparison],11));
  assert.equal(VibeComponents.projectFunctions([comparison],12).length,1);
});

test('public parameter capabilities remain static while unknown actor values defer to use time',()=>{
  const parameter={id:'who',name:'who',type:'actor'};
  const mass=fn([{type:'return',value:property('physics.mass',param('who'))}],[parameter],'number');
  assert.throws(()=>valid(logic([],[],[mass])),/body/);
  const checked=copy(mass);checked.parameters[0].requires=['body'];assert.equal(valid(logic([],[],[checked])).functions.length,1);
  // Compiled7 retains its existing runtime policy; public7 does not inherit it.
  assert.equal(VibeComponents.runtimeLogic(logic([],[],[mass]),objects).logic.version,7);
  const collision=fn([{type:'collision',target:param('who'),enabled:true}],[parameter]);assert.throws(()=>valid(logic([],[],[collision])),/충돌/);
  collision.parameters[0].requiresCollision=true;assert.equal(valid(logic([],[],[collision])).functions.length,1);
  assert.equal(valid(logic([set('level:n',property('physics.mass',ref('level:held')))],[variable('held'),variable('n','number',0)])).version,7);
  assert.throws(()=>valid(logic([set('level:n',property('physics.mass',actor('plain')))],[variable('n','number',0)])),/body/);
});

test('spawn default validation preserves omitted fields and optional root transform expressions',()=>{
  const source=logic([spawn({result:'level:held',transform:{position:[1,2,3],scale:{kind:'operation',op:'add',args:[1,1]}}})],[variable('held')]),before=copy(source),context=options(),contextBefore=copy(context);
  const checked=valid(source,context);assert.deepEqual(source,before);assert.deepEqual(context,contextBefore);
  const action=checked.rules[0].actions[0];assert.equal(Object.hasOwn(action,'parent'),false);assert.equal(Object.hasOwn(action,'active'),false);assert.deepEqual(action.transform,source.rules[0].actions[0].transform);
  const explicit=valid(logic([spawn({parent:null,active:true})])).rules[0].actions[0];assert.equal(explicit.parent,null);assert.equal(explicit.active,true);
  for(const extra of [{transform:{position:[0,-1,0]}},{transform:{scale:.1}},{transform:{position:[0,1]}},{transform:{ignored:1}},{active:1},{result:'level:n'},{parent:'plain'},{parent:{session:'s',levelId:'l',actorId:'plain',generation:0}}])assert.throws(()=>valid(logic([spawn(extra)],[variable('held'),variable('n','number',0)])));
  assert.equal(valid(logic([spawn({parent:actor('plain'),transform:{position:[0,-1,0]}})])).version,7);
});

test('spawn bindings validate exact actor variable signal and portal input signatures',()=>{
  const d=prefab();d.inputs.actors=[{id:'target',name:'target',requires:['controller']}];d.inputs.variables=[{id:'state',name:'state',type:'string',options:['a','b']}];d.inputs.signals=[{id:'notice',name:'notice',type:'number'}];d.inputs.portals=[{id:'exit',name:'exit'}];
  const action=spawn({bindings:{actors:{target:actor('hero')},variables:{state:'level:state'},signals:{notice:'notice'},portals:{exit:{levelId:'next',actorId:'gate'}}}}),source=logic([action],[variable('state','string','a',{options:['a','b']})]);source.signals=[{name:'notice',type:'number'}];assert.equal(valid(source,options([d])).version,7);
  for(const change of [a=>delete a.bindings.actors.target,a=>a.bindings.actors.target=null,a=>a.bindings.actors.target=actor('plain'),a=>a.bindings.variables.state='local:state',a=>a.bindings.signals.notice='untyped',a=>a.bindings.portals.exit={levelId:'binding:missing'},a=>a.bindings.actors.extra=null,a=>a.bindings.variables=null]){const next=copy(source);change(next.rules[0].actions[0]);assert.throws(()=>valid(next,options([d])));}
  const next=copy(source);next.variables[0].options=['b','a'];assert.throws(()=>valid(next,options([d])),/선택지/);
  d.inputs.actors[0].requires=undefined;delete d.inputs.actors[0].requires;source.rules[0].actions[0].bindings.actors.target=null;assert.equal(valid(source,options([d])).version,7);
});

test('legacy static input limits remain separate from dynamic target totals',()=>{
  const d=prefab();d.inputs.actors=Array.from({length:32},(_,i)=>({id:'actor'+i,name:'Actor'}));d.inputs.portals=[{id:'portal',name:'Portal'}];
  assert.equal(VibeComponents.authoringCatalog(options([d],11)).prefabs.size,1);
  assert.equal(valid(logic(),options([d])).version,7);
  const a=spawn();a.bindings.actors=Object.fromEntries(d.inputs.actors.map(x=>[x.id,null]));a.bindings.portals.portal={levelId:'next'};assert.throws(()=>valid(logic([a]),options([d])),/합계 32/);
  d.inputs.actors.pop();assert.equal(valid(logic([spawn({bindings:{...a.bindings,actors:Object.fromEntries(d.inputs.actors.map(x=>[x.id,null]))}})]),options([d])).version,7);
});

test('authoring catalog rejects malformed signatures hierarchy and internal descriptor shapes',()=>{
  for(const mutate of [d=>d.inputs.actors.push({id:'same',name:'A'},{id:'same',name:'B'}),d=>d.inputs.signals.push({id:'actor',name:'Actor',type:'actor'}),d=>d.objects[0].x=1,d=>d.objects.push(object('orphan')),d=>d.objects[0].parentId='root',d=>d.nodes=[],d=>d.inputs.variables.push({id:'v',name:'V',type:'number',options:['a']})]){const d=prefab();mutate(d);assert.throws(()=>valid(logic(),options([d])));}
  for(const context of [null,new Map(),{projectVersion:null},{projectVersion:14},{projectVersion:15},{projectVersion:16},{projectVersion:12,prefabs:null},options([prefab(),prefab()]),{projectVersion:12,prefabs:[],programs:[]}])assert.throws(()=>valid(logic(),context));
});

test('UI project13 authoring preserves scene12, accepts scene13 and rejects future scene versions',()=>{
  const value=scene(logic([spawn()])),context=options([prefab()],13),before=copy({value,context});
  assert.equal(VibeComponents.authoringCatalog(context).projectVersion,13);
  assert.deepEqual(VibeEngine.validate(value,[],context),VibeEngine.validate(value,[],options([prefab()],12)));
  assert.equal(VibeEngine.validate(value,[],context).version,12);
  assert.equal(VibeEngine.validate({...value,version:13},[],context).version,13);
  assert.throws(()=>VibeEngine.validate({...value,version:14},[],context));
  assert.throws(()=>VibeEngine.validate(value,[],options([prefab()],14)));
  assert.deepEqual({value,context},before);
});

test('known parent depth is checked and nullable unknown parents consume no invented hierarchy',()=>{
  const d=prefab();d.objects=Array.from({length:32},(_,i)=>({...object(i?'n'+i:'root'),...(i?{parentId:i===1?'root':'n'+(i-1)}:{})}));
  assert.equal(valid(logic([spawn()]),options([d])).version,7);
  assert.throws(()=>valid(logic([spawn({parent:actor('plain')})]),options([d])),/깊이/);
  assert.equal(valid(logic([spawn({parent:ref('level:parent')})],[variable('parent')]),options([d])).version,7);
});

test('shared public functions use independent project12 context and cannot capture persistent bindings',()=>{
  const d=prefab();d.inputs.actors=[{id:'who',name:'Who'}];
  const action=spawn({bindings:{actors:{who:param('who')},variables:{},signals:{},portals:{}},parent:null,result:'local:made'});
  const shared=fn([action,{type:'return',value:ref('local:made')}],[{id:'who',name:'Who',type:'actor'}],'actor',[{id:'made',name:'Made',type:'actor',initial:null}]),before=copy(shared);
  assert.equal(VibeComponents.logic({...logic(),version:6},objects,[shared],options([d])).version,6);assert.deepEqual(shared,before);
  assert.throws(()=>VibeComponents.projectFunctions([shared],11,options([d])));
  const oldScene={...scene({...logic(),version:6}),version:10};assert.equal(VibeEngine.validate(oldScene,[shared],options([d])).version,10);
  for(const category of ['variables','signals','portals']){const target=copy(d),f=copy(shared);target.inputs[category]=[{id:'secret',name:'Secret',...(['variables','signals'].includes(category)?{type:'number'}:{})}];f.actions[0].bindings[category].secret=category==='portals'?{levelId:'next'}:category==='signals'?'notice':'local:made';assert.throws(()=>valid(logic(),options([target]),[f]));}
});

test('public event.other is local to supported events and does not leak into shared functions',()=>{
  const source=logic();source.rules=[rule([{type:'destroy',target:{kind:'event',field:'other'}}],{type:'contactBegin',source:'hero'})];assert.equal(valid(source).version,7);
  for(const event of [{type:'start'},{type:'timer',seconds:1},{type:'signal',name:'plain'}]){source.rules[0].event=event;assert.throws(()=>valid(source));}
  const shared=fn([{type:'return',value:{kind:'event',field:'other'}}],[],'actor');assert.throws(()=>valid(logic(),options(),[shared]));
});

test('command validation carries project context without silently compiling public actions',()=>{
  const source=scene(logic([spawn()]));assert.throws(()=>VibeCommands.plan('수집 목표를 0개로 설정해 줘',source,'hero'));
  const result=VibeCommands.plan('수집 목표를 0개로 설정해 줘',source,'hero',[],options());assert.equal(result.scene.logic.rules[0].actions[0].type,'spawn');assert.equal(result.scene.version,12);
  assert.deepEqual(result.scene.logic,source.logic);
});
