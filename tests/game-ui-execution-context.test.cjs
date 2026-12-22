'use strict';
// Actual validation, interpreter, lifecycle registry and Cannon world. The UI
// dialect must not promote the authored world's legacy rules or saved state.
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/value_types','scene/components','scene/format','scene/runtime_programs','physics','runtime/actors','runtime/simulation_lifecycle','runtime/behavior','runtime/simulation'])require('../web/'+name+'.js');
const clone=structuredClone,op=(op,...args)=>({kind:'operation',op,args}),actor=actor=>({kind:'actor',actor});
const variable=(id,type='number',initial=0)=>({id,name:id,scope:'level',type,initial});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const fn=(id,actions,extra={})=>({id,name:id,parameters:[],locals:[],returnType:'void',actions,...extra});
const call=(id,extra={})=>({type:'call',scope:'project',function:id,arguments:[],...extra});
const message=text=>({type:'message',text}),add=(variable,value=1)=>({type:'add',variable,value});
function scene(version=1){
  return {version:10,name:'UI dialect isolation',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'hero',name:'hero',type:'player',x:0,y:0,z:0,scale:1}],...(version===null?{}:{logic:{version,
      variables:[variable('count'),variable('starts'),variable('result')],rules:[],...(version>=2?{signals:[]}:{}),...(version>=3?{functions:[]}:{})}})};
}
const source=version=>VibeEngine.validate(scene(version));
const world=(s,functions=[])=>VibeSimulation.create(s,[],functions,undefined,{deferStart:true});
const value=(w,id)=>w.snapshot().logic.variables['level:'+id];
function send(w,actions){const checked=w.validateActions(actions);w.dispatch(checked);return checked;}
const step=w=>w.advance(1/60);

test('UI7 direct expressions, branches and wait survive absent and legacy world dialects',()=>{
  for(const version of [null,1,2,3,4,5,6]){
    const s=source(version),before=clone(s),w=world(s);
    try {
      const actions=[{type:'move',target:actor('hero'),value:[op('add',2,3),0,0]},
        {type:'if',condition:op('eq',1,1),then:[message(op('concat','UI',' direct'))],else:[message('wrong')]},
        {type:'wait',seconds:op('subtract',1,1)},message(op('concat','UI',' resumed'))];
      const original=clone(actions),checked=w.validateActions(actions);assert.deepEqual(actions,original);
      checked[1].then[0].text.args[0]='checked';assert.deepEqual(actions,original);
      send(w,actions);assert.equal(w.snapshot().status.message,'UI direct',String(version));
      assert.equal(w.snapshot().poses.find(p=>p.id==='hero').p[0],5);assert.equal(w.isStarted(),false);
      assert.equal(w.snapshot().playTime,0);w.start();assert.equal(w.snapshot().status.message,'UI resumed');
      assert.deepEqual(s,before);assert.equal(s.logic?.version,version===null?undefined:version);
    }finally{w.dispose();}
  }
});

test('UI project calls accept descriptor-matching composite variables and literals without composite expressions',()=>{
  const schema={version:1,root:{kind:'array',items:{kind:'string'}}},wrongSchema={version:1,root:{kind:'array',items:{kind:'number'}}};
  const nestedSchema={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'string'}}}};
  const s=scene(8);
  s.version=13;
  s.logic.variables.push(
    {id:'tasks',name:'tasks',scope:'game',type:'array',typeSchema:schema,initial:['one','two','three']},
    {id:'wrongTasks',name:'wrongTasks',scope:'game',type:'array',typeSchema:wrongSchema,initial:[1,2,3]},
    {id:'taskGroups',name:'taskGroups',scope:'game',type:'array',typeSchema:nestedSchema,initial:[['one','two']]},
    {id:'taskCount',name:'taskCount',scope:'game',type:'number',initial:0}
  );
  const projectFunction=fn('countTasks',[{type:'return',value:op('length',{kind:'parameter',parameter:'tasks'})}],{
    parameters:[{id:'tasks',name:'tasks',type:'array',typeSchema:schema}],returnType:'number'
  });
  const w=world(VibeEngine.validate(s,[],{projectVersion:13}),[projectFunction]);
  const compositeCall=value=>call('countTasks',{arguments:[{parameter:'tasks',value}],result:'game:taskCount'});
  try{
    const actions=[compositeCall({kind:'variable',variable:'game:tasks'}),compositeCall({kind:'literal',value:['a','b']})];
    send(w,actions);
    assert.equal(w.snapshot().logic.variables['game:taskCount'],2);
    assert.throws(()=>w.validateActions([compositeCall({kind:'variable',variable:'game:wrongTasks'})]),/descriptor가 다릅니다/);
    assert.throws(()=>w.validateActions([compositeCall({kind:'literal',value:[false]})]),/string 값/);
    assert.throws(()=>w.validateActions([compositeCall({kind:'operation',op:'append',args:[{kind:'variable',variable:'game:tasks'},'x']})]),/get 결과 descriptor/);
    assert.throws(()=>w.validateActions([compositeCall(op('get',op('append',{kind:'variable',variable:'game:taskGroups'},['three']),0))]),/get 결과 descriptor/,
      'nested get paths must not smuggle a collection mutation into a read-only composite argument');
    assert.equal(w.snapshot().logic.variables['game:taskCount'],2,'rejected composite expressions must not mutate the running world');
  }finally{w.dispose();}
});

test('UI project calls pass descriptor-matching nested composite get results at runtime',()=>{
  const rowSchema={version:1,root:{kind:'array',items:{kind:'number'}}};
  const matrixMapSchema={version:1,root:{kind:'map',values:{kind:'array',items:{kind:'array',items:{kind:'number'}}}}};
  const entityMatrixSchema={version:1,root:{kind:'map',values:{kind:'array',items:rowSchema.root}}};
  const scalarSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
  const arrayMatrixSchema={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const s=scene(8);s.version=13;
  s.logic.variables.push(
    {id:'matrixMap',name:'matrixMap',scope:'game',type:'map',typeSchema:matrixMapSchema,initial:{selected:[[5,50],[7,70]]}},
    {id:'arrayMatrix',name:'arrayMatrix',scope:'game',type:'array',typeSchema:arrayMatrixSchema,initial:[[1,2],[3,4]]},
    {id:'index',name:'index',scope:'game',type:'number',initial:0},
    {id:'entityMatrix',name:'entityMatrix',scope:'entity',owner:'hero',type:'map',typeSchema:entityMatrixSchema,initial:{selected:[[8,80],[9,90]]}},
    {id:'scalarItems',name:'scalarItems',scope:'game',type:'array',typeSchema:scalarSchema,initial:['one']},
    {id:'rowValue',name:'rowValue',scope:'game',type:'number',initial:0}
  );
  const projectFunction=fn('readRowValue',[{type:'return',value:op('get',{kind:'parameter',parameter:'row'},1)}],{
    parameters:[{id:'row',name:'row',type:'array',typeSchema:rowSchema}],returnType:'number'
  });
  const w=world(VibeEngine.validate(s,[],{projectVersion:13}),[projectFunction]);
  const row=op('get',op('get',{kind:'variable',variable:'game:matrixMap'},'selected'),0);
  const entityRow=op('get',op('get',{kind:'variable',variable:'entity:hero:entityMatrix'},'selected'),0);
  const read=value=>call('readRowValue',{arguments:[{parameter:'row',value}],result:'game:rowValue'});
  try{
    const actions=[read(row)],before=clone(actions);
    send(w,actions);
    assert.deepEqual(actions,before,'UI validation must leave nested source expressions unchanged');
    assert.equal(w.snapshot().logic.variables['game:rowValue'],50,'the nested get result must reach the project function intact');
    send(w,[read(entityRow)]);
    assert.equal(w.snapshot().logic.variables['game:rowValue'],80,'owner-qualified entity variables must resolve as composite get sources');
    assert.throws(()=>w.validateActions([read(op('get',{kind:'variable',variable:'game:matrixMap'},'selected'))]),/get 결과 descriptor/,'the returned nested array has a different descriptor');
    assert.throws(()=>w.validateActions([read(op('get',{kind:'variable',variable:'game:scalarItems'},0))]),/get 결과 descriptor|복합 get 결과/,'scalar get results must remain unavailable');
    assert.throws(()=>w.validateActions([read(op('append',{kind:'variable',variable:'game:matrixMap'},'x'))]),/get 결과 descriptor|복합 get 결과/,'collection mutations must not become composite argument expressions');
    const wrappedExpressionIndex=op('get',{kind:'variable',variable:'game:arrayMatrix'},{kind:'literal',value:{kind:'variable',variable:'game:index'}});
    assert.throws(()=>w.validateActions([read(wrappedExpressionIndex)]),/get 결과 descriptor|복합 get 결과/,'literal keys must not smuggle an unevaluated expression into a composite get');
    assert.equal(w.snapshot().logic.variables['game:rowValue'],80,'rejected composite expressions must not mutate the world');
  }finally{w.dispose();}
});

test('UI calls retain version7 through nested project frames, local values, return and wait',()=>{
  for(const version of [1,2,3,6]){
    const s=source(version),functions=[
      fn('inner',[{type:'if',condition:op('eq',{kind:'parameter',parameter:'n'},5),then:[{type:'wait',seconds:0}],else:[]},
        {type:'return',value:op('add',{kind:'parameter',parameter:'n'},2)}],{parameters:[{id:'n',name:'n',type:'number'}],returnType:'number'}),
      fn('outer',[{type:'set',variable:'local:answer',value:op('add',2,3)},call('inner',{arguments:[{parameter:'n',value:{kind:'variable',variable:'local:answer'}}],result:'local:answer'}),
        {type:'return',value:op('multiply',{kind:'variable',variable:'local:answer'},2)}],{locals:[{id:'answer',name:'answer',type:'number',initial:0}],returnType:'number'})];
    const original=clone({s,functions}),w=world(s,functions);
    try {
      send(w,[call('outer',{result:'level:result'}),message(op('concat','returned',' UI7'))]);
      assert.equal(value(w,'result'),0);assert.equal(w.isStarted(),false);
      w.start();assert.equal(value(w,'result'),14);assert.equal(w.snapshot().status.message,'returned UI7');
      assert.deepEqual({s,functions},original);
    }finally{w.dispose();}
  }
});

test('UI level calls also carry the UI dialect into nested shared calls',()=>{
  const s=scene(4),shared=[fn('shared',[message(op('concat','shared',' UI7')),{type:'wait',seconds:0}])];
  s.logic.functions=[fn('level',[call('shared'),add('level:count',op('add',3,4))])];
  const valid=VibeEngine.validate(s,shared),w=world(valid,shared),before=clone(valid);
  try{send(w,[{type:'call',function:'level',arguments:[]}]);assert.equal(w.snapshot().status.message,'shared UI7');w.start();assert.equal(value(w,'count'),7);assert.deepEqual(valid,before);}
  finally{w.dispose();}
});

test('UI startTask carries version7 through deferred start, nested call and later resume',()=>{
  for(const version of [null,1,2,6]){
    const s=source(version),functions=[fn('inner',[{type:'wait',seconds:0},message(op('concat','task',' resumed'))]),
      fn('task',[message(op('concat','task',' began')),call('inner')])],w=world(s,functions);
    try{
      send(w,[{type:'startTask',scope:'project',target:actor('hero'),name:'ui-task',function:'task',arguments:[]}]);
      assert.notEqual(w.snapshot().status.message,'task began');assert.equal(w.isStarted(),false);
      w.start();assert.equal(w.snapshot().status.message,'task began');step(w);assert.equal(w.snapshot().status.message,'task resumed');
    }finally{w.dispose();}
  }
});

test('UI terminals halt nested project calls and delayed tasks even over world2',()=>{
  for(const task of [false,true]){
    const functions=[fn('inner',[...(task?[{type:'wait',seconds:0}]:[]),{type:'win',text:'nested UI won'},message('inner must stop')]),
      fn('outer',[call('inner'),message('outer must stop')])],w=world(source(2),functions);
    try{
      send(w,[task?{type:'startTask',scope:'project',target:actor('hero'),name:'terminal',function:'outer',arguments:[]}:call('outer')]);
      if(task){w.start();step(w);}assert.equal(w.snapshot().status.message,'nested UI won');
    }finally{w.dispose();}
  }
});

test('UI signal/change subscriptions retain world1/2 terminal semantics while UI terminals halt',()=>{
  for(const version of [1,2])for(const event of ['signal','change']){
    const s=scene(version),trigger=event==='signal'?{type:'signal',name:'ping'}:{type:'change',variable:'level:count'};
    s.logic.rules=[rule('start',[add('level:starts')]),rule('world',[{type:'win',text:'world won'},message('world continues')],trigger)];
    const valid=VibeEngine.validate(s),w=world(valid),before=clone(valid);
    try{
      send(w,[event==='signal'?{type:'emit',name:'ping'}:{type:'set',variable:'level:count',value:op('add',1,1)}]);
      assert.equal(w.snapshot().status.message,'world continues');assert.equal(value(w,'starts'),0);
      send(w,[{type:'win',text:op('concat','UI',' won')},message('UI must stop')]);
      assert.equal(w.snapshot().status.message,'UI won');assert.equal(value(w,'starts'),0);assert.deepEqual(valid,before);
    }finally{w.dispose();}
  }
});

test('world1 start keeps literal and nonhalting semantics after a UI7 dispatch',()=>{
  const s=scene(1);s.logic.variables.push(variable('text','string',''));
  s.logic.rules=[rule('start',[{type:'set',variable:'level:text',value:'literal'},
    {type:'win',text:'world won'},add('level:starts'),message('world after terminal')])];
  const w=world(VibeEngine.validate(s));
  try{send(w,[message(op('concat','UI',' before start'))]);w.start();assert.equal(value(w,'text'),'literal');assert.equal(value(w,'starts'),1);assert.equal(w.snapshot().status.message,'world after terminal');}
  finally{w.dispose();}
});

function lifecycleWorld(version,programs=[],visit){
  const s=source(version),hero=clone(s.objects[0]),plain={id:'plain',name:'plain',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'}}};
  const context={config:{session:'ui-dialect',levelId:'room',catalog:[{id:'heroProto',controller:true},{id:'plain',controller:false}],actors:[{id:'hero',prototypeId:'heroProto',active:true}]},
    prototypes:[{id:'heroProto',object:hero},{id:'plain',object:plain}],programs};
  context.programs=VibeRuntimePrograms.validate({version:2,logic:{version:7,variables:[],signals:[],functions:[],rules:[]},projectFunctions:[],programs},s.objects,context.prototypes).programs;
  if(visit){s.visit=clone(visit);context.visit=clone(visit.lifecycle);}
  return {s,context,w:VibeSimulation.create(s,[],[],context,{deferStart:true})};
}

test('compiled lifecycle UI validates separate v7 actions over v1/2 worlds without public lowering',()=>{
  for(const version of [1,2]){
    const {s,context,w}=lifecycleWorld(version),before=clone({s,context});
    try{
      send(w,[{type:'active',target:actor('hero'),enabled:op('eq',1,2)},
        {type:'if',condition:{kind:'property',property:'actor.active',target:actor('hero')},then:[message('wrong')],else:[message(op('concat','lifecycle',' UI7'))]}]);
      assert.equal(w.isActive(w.reference('hero')),false);assert.equal(w.snapshot().status.message,'lifecycle UI7');
      send(w,[{type:'active',target:actor('hero'),enabled:true},{type:'spawn',nodes:[{prototypeId:'plain'}]}]);
      assert.equal(w.snapshot().registry.actors.length,2);assert.deepEqual({s,context},before);
    }finally{w.dispose();}
  }
});

test('UI-spawned prefab keeps v7 private frames and restores beside legacy world variables',()=>{
  const program={id:'widget',nodes:[{id:'root',prototypeId:'plain'}],inputs:{actors:[],variables:[],signals:[],portals:[]},
    logic:{version:7,variables:[variable('n')],signals:[],functions:[fn('inc',[add('level:n',op('add',2,3)),{type:'wait',seconds:0},add('level:n',10)])],
      rules:[rule('start',[{type:'call',function:'inc',arguments:[]}])]}};
  for(const version of [1,2]){
    const {w}=lifecycleWorld(version,[program]);let restored;
    try{
      send(w,[{type:'spawnProgram',programId:'widget',bindings:{actors:{},variables:{},signals:{},portals:{}}}]);
      assert.equal(w.snapshot().logic.instances[0].started,false);assert.equal(w.snapshot().logic.instances[0].variables['level:n'],0);
      w.start();assert.equal(w.snapshot().logic.instances[0].variables['level:n'],5);step(w);assert.equal(w.snapshot().logic.instances[0].variables['level:n'],15);
      const saved=w.visitSnapshot();restored=lifecycleWorld(version,[program],saved).w;
      assert.deepEqual(restored.snapshot().logic,saved.logic);restored.start();assert.equal(restored.snapshot().logic.instances[0].variables['level:n'],15);
    }finally{restored?.dispose();w.dispose();}
  }
});

test('invalid UI7 actions fail before dispatch and caller actions/world stay unchanged',()=>{
  for(const version of [null,1,2,6]){
    const s=source(version),w=world(s),before=w.snapshot(),original=clone(s);
    try{
      for(const actions of [[],Array.from({length:17},()=>message('x')),[{type:'wait',seconds:-1}],
        [{type:'move',target:actor('missing'),value:[0,0,0]}],[{type:'call',function:'missing',arguments:[]}],
        [{type:'set',variable:'level:missing',value:0}],[{type:'wait',seconds:0,unknown:true}],[message({kind:'event',field:'payload'})]]){
        const copy=clone(actions);assert.throws(()=>w.validateActions(actions));assert.deepEqual(actions,copy);assert.deepEqual(w.snapshot(),before);
      }
      assert.deepEqual(s,original);assert.equal(w.isStarted(),false);
    }finally{w.dispose();}
  }
});

test('UI7 shared recursion retains the existing depth budget and dispose rejects further actions',()=>{
  const w=world(source(1),[fn('loop',[call('loop')])]);
  assert.throws(()=>send(w,[call('loop')]),/깊이 8/);assert.equal(w.isStarted(),false);w.dispose();
  assert.throws(()=>w.validateActions([message('x')]),/종료/);assert.throws(()=>w.dispatch([message('x')]),/종료/);
});

test('nondeferred legacy world without logic keeps its existing snapshot shape',()=>{
  const w=VibeSimulation.create(source(null));try{assert.equal(Object.hasOwn(w.snapshot(),'logic'),false);}finally{w.dispose();}
});
