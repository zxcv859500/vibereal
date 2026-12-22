'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs');
global.window=global;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','scene/format','physics','runtime/actors','runtime/behavior','runtime/simulation_lifecycle','runtime/simulation'])require('../web/'+file+'.js');
const clone=structuredClone;
const entity=(id,components={})=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components});
const collider={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]};
const objects=[entity('hero',{controller:{speed:4,jump:7}}),entity('door',{render:{shape:'box'},collider}),entity('sensor',{trigger:{shape:'box',size:[2,2,2],offset:[0,0,0]}}),entity('empty')];
const prototypes=[{id:'plain',object:entity('plain')},{id:'box',object:entity('box',{render:{shape:'box'}})}];
const variable=(id,type='actor',initial=null,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const local=(id,type='actor',initial=null)=>({id,name:id,type,initial});
const parameter=(id,type='actor',extra={})=>({id,name:id,type,...extra});
const rule=(actions,event={type:'start'},extra={})=>({id:'main',name:'main',event,conditions:[],actions,once:false,...extra});
const logic=(variables=[],rules=[],functions=[])=>({version:7,variables,signals:[],functions,rules});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,locals,returnType,actions});
const actor=actor=>({kind:'actor',actor}),ref=variable=>({kind:'variable',variable}),param=parameter=>({kind:'parameter',parameter}),event=field=>({kind:'event',field});
const literal=value=>({kind:'literal',value}),property=(property,target)=>({kind:'property',property,target}),op=(op,...args)=>({kind:'operation',op,args});
const set=(variable,value)=>({type:'set',variable,value});
const spawn=(extra={})=>({type:'spawn',nodes:[{prototypeId:'plain'}],...extra});
const call=(name,args={},extra={})=>({type:'call',function:name,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...extra});
const valid=(input,library=[],catalog=prototypes,actors=objects)=>VibeComponents.runtimeLogic(input,actors,library,catalog);
const error=(action,pattern)=>assert.throws(()=>valid(logic([variable('made'),variable('n','number',0)],[rule([action])])),pattern);

test('renderless general entities keep an empty, valid component object',()=>{
  const object=VibeEngine.validateRuntimeObject({id:'logical',name:'논리 엔티티',type:'entity',x:0,y:0,z:0,scale:1,components:{}});
  assert.deepEqual(object.components,{});
});

test('compiled version7 is explicit while all public versions and the 59-property catalogue remain unchanged',()=>{
  for(let version=1;version<=6;version++){
    const source={version,variables:[],rules:[],...(version>=2?{signals:[]}:{}),...(version>=3?{functions:[]}:{})};
    assert.deepEqual(VibeComponents.logic(source,objects),source);
    assert.throws(()=>valid(source),/버전/);
  }
  assert.deepEqual(VibeComponents.logic(logic(),objects),logic());
  assert.throws(()=>VibeComponents.logic(logic(),objects,[],new Map()),/JSON/);
  assert.equal(VibeComponents.properties.length,59);assert.equal(VibeComponents.propertyByID.has('actor.exists'),false);
  const publicActor=logic([variable('held')]);publicActor.version=6;
  assert.throws(()=>VibeComponents.logic(publicActor,objects));
  assert.throws(()=>VibeComponents.projectFunctions([fn('new',[],[{type:'return',value:null}],'actor')],11));
  const source={version:10,name:'public',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects,logic:logic()};
  assert.throws(()=>VibeEngine.validate(source),/형식 12/);
});

test('collider groups and masks normalize signed 32-bit integer bitsets',()=>{
  const source={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0],collisionGroup:0,collisionMask:-2147483648};
  const result=VibeComponents.components({collider:source},{type:'entity'});
  assert.equal(result.collider.collisionGroup,0);assert.equal(result.collider.collisionMask,-2147483648);
  for(const field of ['collisionGroup','collisionMask'])for(const invalid of [1.5,2147483648,-2147483649]){
    assert.throws(()=>VibeComponents.components({collider:{...source,[field]:invalid}},{type:'entity'}),/32비트 정수/);
  }
});

test('capsule collider and trigger shapes use validated Y-axis dimensions',()=>{
  const capsule={kind:'static',shape:'capsule',mass:1,friction:.5,bounce:0,size:[1,2,1],offset:[0,1,0]};
  assert.deepEqual(VibeComponents.components({collider:capsule,trigger:{shape:'capsule',size:[1,2,1],offset:[0,1,0]}},{type:'entity'}),
    {collider:capsule,trigger:{shape:'capsule',size:[1,2,1],offset:[0,1,0]}});
  for(const size of [[1,2,1.2],[1,0.9,1]])assert.throws(()=>VibeComponents.components({collider:{...capsule,size}},{type:'entity'}),/캡슐/);
  assert.throws(()=>VibeComponents.components({trigger:{shape:'capsule',size:[1,2,1.2],offset:[0,1,0]}},{type:'entity'}),/캡슐/);
});

test('cylinder colliders use equal X/Z diameters while triggers stay box, sphere, or capsule',()=>{
  const cylinder={kind:'kinematic',shape:'cylinder',mass:1,friction:.5,bounce:0,size:[2,1,2],offset:[0,.5,0],
    parts:[{shape:'cylinder',size:[.8,.4,.8],offset:[1,0,0]}]};
  const normalized=VibeComponents.components({collider:cylinder},{type:'entity'});
  assert.deepEqual(normalized.collider.parts,[{shape:'cylinder',size:[.8,.4,.8],offset:[1,0,0],rotation:[0,0,0]}]);
  for(const size of [[2,1,2.1],[2,1,1.9]])assert.throws(()=>VibeComponents.components({collider:{...cylinder,size,parts:[]}},{type:'entity'}),/원통/);
  assert.throws(()=>VibeComponents.components({trigger:{shape:'cylinder',size:[2,1,2],offset:[0,0,0]}},{type:'entity'}),/모양/);
});

test('static and kinematic mesh colliders require a source model and reject dynamic bodies',()=>{
  const model={name:'triangle',vertices:[-1,0,-1,1,0,-1,0,0,1],indices:[0,2,1]};
  const mesh={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2,1,2],offset:[0,0,0]};
  assert.deepEqual(VibeComponents.components({collider:mesh},{type:'entity',model}),{collider:mesh});
  assert.deepEqual(VibeComponents.components({collider:mesh},{type:'entity',assetId:'ground'}),{collider:mesh});
  const kinematic={...mesh,kind:'kinematic'};
  assert.deepEqual(VibeComponents.components({collider:kinematic},{type:'entity',model}),{collider:kinematic});
  assert.deepEqual(VibeComponents.components({collider:kinematic},{type:'entity',assetId:'ground'}),{collider:kinematic});
  assert.throws(()=>VibeComponents.components({collider:mesh},{type:'entity'}),/모델이 있는 정적 또는 키네마틱 엔티티/);
  assert.throws(()=>VibeComponents.components({collider:{...mesh,kind:'dynamic'}},{type:'entity',model}),/모델이 있는 정적 또는 키네마틱 엔티티/);
  assert.throws(()=>VibeComponents.components({trigger:{shape:'mesh',size:mesh.size,offset:mesh.offset}},{type:'entity',model}),/모양/);
});

test('nullable actor variables, locals, arguments, returns and eq/ne normalize as owned copies',()=>{
  const input=logic([variable('held'),variable('same','boolean',false)],[rule([
    set('level:held',actor('door')),call('identity',{who:ref('level:held')},{result:'level:held'}),
    call('identity',{who:null},{result:'level:held'}),set('level:held',literal(null)),
    set('level:same',op('eq',ref('level:held'),null)),set('level:same',op('ne',actor('door'),actor('hero')))
  ])],[fn('identity',[parameter('who')],[set('local:kept',param('who')),{type:'return',value:ref('local:kept')}],'actor',[local('kept')])]);
  input.rules[0].conditions=[{variable:'level:held',op:'eq',value:null}];
  const before=clone(input),out=valid(input);assert.deepEqual(input,before);assert.deepEqual(out.logic,input);
  input.functions[0].locals[0].initial='bad';assert.equal(out.logic.functions[0].locals[0].initial,null);
  for(const value of [actor('door'),{session:'s',levelId:'l',actorId:'door',generation:0},'door',{},false,0]){
    assert.throws(()=>valid(logic([variable('held','actor',value)])),/null/);
    assert.throws(()=>valid(logic([],[],[fn('bad',[],[{type:'return',value:null}],'actor',[local('held','actor',value)])])),/null/);
  }
});

test('raw weak-reference literals, mixed actor operations and missing nullable fields are rejected',()=>{
  const raw={session:'run',levelId:'room',actorId:'door',generation:0};
  for(const value of [raw,literal(raw),op('eq',ref('level:made'),1),op('add',ref('level:made'),ref('level:made')),op('not',null)])error(set('level:made',value));
  error({type:'set',variable:'level:made'},/값/);
  const bad=variable('held');delete bad.initial;assert.throws(()=>valid(logic([bad])),/초기값/);
  const missing=logic([variable('held')],[rule([{type:'destroy',target:null}])]);missing.rules[0].conditions=[{variable:'level:held',op:'eq'}];assert.throws(()=>valid(missing),/비교값/);
  error({type:'destroy'},/대상/);error({type:'active',target:null,enabled:true});
  for(const action of [{type:'destroy',target:'door'},{type:'active',target:actor('door'),enabled:0},spawn({result:'level:n'}),spawn({parent:'door'})])error(action);
});

test('safe exists/active handle nullable references without adding public properties',()=>{
  const source=logic([variable('held'),variable('yes','boolean',false)],[rule([
    set('level:yes',property('actor.exists',null)),set('level:yes',property('actor.active',literal(null))),
    set('level:yes',op('and',property('actor.exists',ref('level:held')),op('eq',property('actor.name',ref('level:held')),'door')))
  ])]);assert.equal(valid(source).logic.version,7);
  source.version=6;assert.throws(()=>VibeComponents.logic(source,objects));
  error(set('level:n',property('physics.mass',null)),/null/);
  error(set('level:n',property('physics.mass',actor('empty'))),/body/);
  error(set('level:n',property('missing',actor('door'))),/지원하지/);
  error(set('level:n',property('physics.mass',ref('level:n'))),/actor/);
  assert.equal(valid(logic([variable('held'),variable('n','number',0)],[rule([set('level:n',property('physics.mass',ref('level:held')))])])).logic.version,7);
});

test('event.other is typed only for contact and trigger events and cannot escape a shared function scope',()=>{
  for(const type of ['enter','exit','interact','contactBegin','contactEnd']){
    const source=type.startsWith('contact')?'door':'sensor';
    assert.equal(valid(logic([variable('other')],[rule([set('level:other',event('other')),{type:'destroy',target:event('other')}],{type,source})])).logic.version,7);
  }
  for(const e of [{type:'start'},{type:'timer',seconds:1},{type:'signal',name:'notice'},{type:'change',variable:'level:other'}])assert.throws(()=>valid(logic([variable('other')],[rule([set('level:other',event('other'))],e)])),/이벤트/);
  assert.throws(()=>valid(logic(),[fn('bad',[],[{type:'return',value:event('other')}],'actor')]),/인자로/);
  const actorSignal=logic();actorSignal.signals=[{name:'no',type:'actor'}];assert.throws(()=>valid(actorSignal),/타입/);
});

test('shared compiled functions can create and return nullable actors using only local state and explicit actor inputs',()=>{
  const library=[fn('factory',[parameter('parent')],[spawn({parent:param('parent'),result:'local:made'}),{type:'return',value:ref('local:made')}],'actor',[local('made')])];
  const input=logic([variable('made')],[rule([call('factory',{parent:null},{scope:'project',result:'level:made'})])]);
  const before=clone(library),out=valid(input,library);assert.deepEqual(library,before);assert.deepEqual(out.projectFunctions,library);
  out.projectFunctions[0].locals[0].name='changed';assert.equal(library[0].locals[0].name,'made');
  for(const action of [spawn({parent:actor('door')}),spawn({result:'level:made'}),{type:'destroy',target:event('actor')},set('level:made',null),{type:'emit',name:'signal'},{type:'portal',levelId:'room'},call('factory',{parent:null}),{type:'move',target:'door',value:[0,0,0]}]){
    assert.throws(()=>valid(input,[fn('factory',[parameter('parent')],[action,{type:'return',value:null}],'actor',[local('made')])]),/프로젝트|변수|함수/);
  }
});

test('static capabilities fail early while dynamic actor values are checked at their runtime dereference',()=>{
  const library=[fn('needs',[parameter('who','actor',{requires:['collider'],requiresCollision:true})],[{type:'collision',target:param('who'),enabled:false}])];
  const input=logic([variable('held')],[rule([call('needs',{who:ref('level:held')},{scope:'project'})])]);assert.equal(valid(input,library).logic.version,7);
  for(const who of [actor('empty'),null,literal(null)]){
    const bad=clone(input);bad.rules[0].actions[0].arguments[0].value=who;assert.throws(()=>valid(bad,library));
  }
  const forward=fn('forward',[parameter('value')],[call('needs',{who:param('value')},{scope:'project'})]);
  assert.equal(valid(logic(),[...library,forward]).projectFunctions.length,2);
  assert.throws(()=>VibeComponents.projectFunctions([...library,forward]),/requiresCollision|요구/);
  error({type:'collision',target:actor('empty'),enabled:true},/충돌/);
  error({type:'tweenMove',target:actor('hero'),value:[0,0,0],seconds:1,easing:'linear'},/tween/);
});

test('spawn defaults parent to null, evaluates typed transforms, accepts forward parents and preserves frozen input',()=>{
  const a=spawn({nodes:[{prototypeId:'plain',active:op('eq',1,1),transform:{position:[op('add',1,2),0,0],rotation:[0,10,0],scale:1,scale3:[1,1,1]}},{prototypeId:'box',parentIndex:2},{prototypeId:'plain',parentIndex:0}],result:'level:made'});
  const input=logic([variable('made')],[rule([a])]),before=clone(input);
  function freeze(value){if(value&&typeof value==='object'){Object.freeze(value);Object.values(value).forEach(freeze);}}freeze(input);
  const out=valid(input);assert.equal(out.logic.rules[0].actions[0].parent,null);assert.deepEqual(input,before);
  assert.equal(Object.hasOwn(a,'parent'),false);
  assert.equal(out.logic.rules[0].actions[0].nodes[1].parentIndex,2);
});

test('spawn rejects unknown prototypes, forests, cycles, malformed keys, count and depth overflow',()=>{
  for(const nodes of [[],Array.from({length:257},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:0}:{})})),[{prototypeId:'absent'}],[{prototypeId:'plain',parentIndex:0}],[{prototypeId:'plain'},{prototypeId:'box'}],[{prototypeId:'plain'},{prototypeId:'box',parentIndex:1}],[{prototypeId:'plain'},{prototypeId:'box',parentIndex:2},{prototypeId:'plain',parentIndex:1}],[{prototypeId:'plain'},{prototypeId:'box',parentIndex:.5}],[{prototypeId:'plain',extra:true}]])error(spawn({nodes}));
  const chain=count=>Array.from({length:count},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:i-1}:{})}));
  assert.equal(valid(logic([],[rule([spawn({nodes:chain(32)})])])).logic.rules.length,1);error(spawn({nodes:chain(33)}),/32/);
  const full=Array.from({length:256},(_,i)=>({prototypeId:'plain',...(i?{parentIndex:0}:{})}));assert.equal(valid(logic([],[rule([spawn({nodes:full})])])).logic.rules[0].actions[0].nodes.length,256);
  const parents=Array.from({length:32},(_,i)=>({...entity('p'+i),...(i?{parentId:'p'+(i-1)}:{})}));
  assert.throws(()=>valid(logic([],[rule([spawn({parent:actor('p31')})])]),[],prototypes,parents),/32/);
});

test('spawn transform constants share legal local ranges and defer unknown parent placement until runtime',()=>{
  for(const transform of [{position:[0,-1,0]},{position:[0,13,0]},{rotation:[0,361,0]},{scale:.19},{scale:4.01},{scale3:[1,.04,1]},{position:[1,2]},{scale:[1]},{scale:null},{unknown:1},{position:[0,'0',0]}])error(spawn({nodes:[{prototypeId:'plain',transform}]}));
  const input=logic([variable('parent')],[rule([spawn({parent:ref('level:parent'),nodes:[{prototypeId:'plain',transform:{position:[0,-64,0]}}]})])]);assert.equal(valid(input).logic.version,7);
  error(spawn({nodes:[{prototypeId:'plain',active:1}]}));
  error(spawn({nodes:[{prototypeId:'plain',transform:{scale:ref('level:made')}}]}));
});

test('strict compiled input rejects sparse/non-JSON values and every missing top-level array',()=>{
  for(const key of ['variables','signals','functions','rules']){
    const source=logic();delete source[key];assert.throws(()=>valid(source));
    const sparse=logic();sparse[key]=Array(1);assert.throws(()=>valid(sparse),/빈 요소/);
    const absent=logic();absent[key]=null;assert.throws(()=>valid(absent));
  }
  for(const value of [undefined,NaN,Infinity,()=>0,new Date(),/x/])error(set('level:n',value));
  error(spawn({nodes:[{prototypeId:'plain',transform:{position:Array(3)}}]}),/빈 요소/);
  const cyclic=logic();cyclic.extra=cyclic;assert.throws(()=>valid(cyclic),/JSON/);
  const properties=logic();properties.variables.extra=1;assert.throws(()=>valid(properties),/추가 속성/);
  error({type:'destroy',target:actor('door'),unexpected:1},/알 수 없는/);
  assert.throws(()=>valid(logic(),[],[{id:'x'},{id:'x'}]),/원본 ID/);
  assert.throws(()=>valid(logic(),[],prototypes,[...objects,objects[0]]),/액터 ID/);
});

test('existing function, expression, declaration and byte budgets include unused compiled branches',()=>{
  const source=logic();source.variables=Array.from({length:129},(_,i)=>variable('v'+i));assert.throws(()=>valid(source),/128/);
  const signals=logic();signals.signals=Array.from({length:33},(_,i)=>({name:'s'+i,type:'boolean'}));assert.throws(()=>valid(signals),/32/);
  const functions=Array.from({length:33},(_,i)=>fn('f'+i,[],[{type:'return'}]));assert.throws(()=>valid(logic(),functions),/32/);
  error({type:'if',condition:true,then:[{type:'destroy',target:actor('missing')}],else:[]},/찾을 수/);
  let deep=property('actor.exists',null);for(let i=0;i<8;i++)deep=op('not',deep);error({type:'if',condition:deep,then:[],else:[]},/깊이/);
  error({type:'if',condition:true,then:Array(33).fill({type:'destroy',target:null}),else:[]},/32/);
  const noReturn=fn('bad',[],[{type:'destroy',target:null}],'actor');assert.throws(()=>valid(logic([],[],[noReturn])),/반환/);
  assert.throws(()=>valid(logic(),[fn('big',[],[{type:'message',text:'x'.repeat(512*1024)}])]),/512 KiB/);
  const tooBig=logic();tooBig.extra='x'.repeat(4*1024*1024);assert.throws(()=>valid(tooBig),/4 MiB/);
});

test('the shared Start fixture validates before actual Cannon contact, self-deletion and drop generation',()=>{
  const start=JSON.parse(fs.readFileSync(require('node:path').join(__dirname,'../internal/enginechild/testdata/lifecycle_start.json'),'utf8'));
  const original=clone(start),source=VibeEngine.validate(start.scene,start.projectFunctions);
  const {behavior,...context}=start.lifecycle,program=VibeComponents.runtimeLogic(behavior.logic,source.objects,behavior.projectFunctions,context.prototypes);
  const runtime=VibeSimulation.create({...source,logic:program.logic},start.colliders,program.projectFunctions,context);
  try{
    for(let i=0;i<60;i++)runtime.advance(1/120);
    const frame=runtime.snapshot();
    assert.equal(frame.registry.actors.some(a=>a.id==='bullet'),false);assert.equal(frame.registry.actors.some(a=>a.id==='enemy'),false);
    assert.equal(frame.logic.variables['level:after'],0);
    assert.equal(runtime.exists(frame.logic.variables['level:drop']),true);
    assert.equal(runtime.exists(frame.logic.variables['level:victim']),false);
    assert.deepEqual(start,original);
  }finally{runtime.dispose();}
});
