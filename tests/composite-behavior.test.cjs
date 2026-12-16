'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
require('../web/scene/value_types.js');
require('../web/scene/components.js');
require('../web/runtime/actors.js');
require('../web/runtime/behavior.js');
require('../web/runtime/checkpoint_identity.js');

const schema={version:1,root:{kind:'record',fields:[{name:'slots',type:{kind:'array',items:{kind:'string'}}}]}};
const logic={version:8,signals:[],functions:[],variables:[{
  id:'inventory',name:'인벤토리',scope:'level',type:'record',typeSchema:schema,initial:{slots:[]}
}],rules:[{
  id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,
  actions:[{type:'set',variable:'level:inventory',value:{kind:'literal',value:{slots:['key']}}}]
}]};

test('version eight composite variables validate, execute assignment and validate runtime state',()=>{
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  assert.deepEqual(behavior.snapshot().variables['level:inventory'],{slots:['key']});
  assert.throws(()=>VibeComponents.logic({...logic,variables:[{...logic.variables[0],initial:{slots:[false]}}]},[],[],{projectVersion:13,prefabs:[]}));
  const mismatchedCondition=structuredClone(logic);
  mismatchedCondition.variables.push({id:'otherInventory',name:'다른 인벤토리',scope:'level',type:'record',typeSchema:{version:1,root:{kind:'record',fields:[{name:'slots',type:{kind:'array',items:{kind:'number'}}}]}},initial:{slots:[1]}});
  mismatchedCondition.rules[0].conditions=[{variable:'level:inventory',op:'eq',value:{kind:'variable',variable:'level:otherInventory'}}];
  assert.throws(()=>VibeComponents.logic(mismatchedCondition,[],[],{projectVersion:13,prefabs:[]}));
  assert.throws(()=>VibeComponents.logic(logic,[],[],{projectVersion:12,prefabs:[]}));
});

test('nested actor descriptor values validate, compare and remap without mutating their source',()=>{
  const actorSchema={version:1,root:{kind:'record',fields:[{name:'targets',type:{kind:'array',items:{kind:'actor'}}},{name:'byName',type:{kind:'map',values:{kind:'actor'}}}]}};
  const original={session:'source',levelId:'room',actorId:'door',generation:2},byName={door:original};
  Object.defineProperty(byName,'__proto__',{value:original,enumerable:true,writable:true,configurable:true});
  const input={targets:[null,original],byName};
  assert.equal(VibeValueTypes.validate(input,actorSchema),input);
  const sameMap={door:{...original}};Object.defineProperty(sameMap,'__proto__',{value:{...original},enumerable:true,writable:true,configurable:true});
  assert.ok(VibeValueTypes.equals(input,{targets:[null,{...original}],byName:sameMap},actorSchema));
  assert.throws(()=>VibeValueTypes.validateInitial(input,actorSchema));
  assert.throws(()=>VibeValueTypes.validate({targets:[{...original,extra:true}],byName:{}},actorSchema));
  const mapped=VibeValueTypes.remapActors(input,actorSchema,value=>({...value,session:'restored'}));
  assert.equal(mapped.targets[1].session,'restored');assert.equal(mapped.byName.__proto__.session,'restored');
  assert.equal(input.targets[1].session,'source');
});

test('version nine hierarchical state machines lower entry exit actions and prioritized transitions',()=>{
  const setTrue=id=>({type:'set',variable:'level:'+id,value:{kind:'literal',value:true}});
  const stateLogic={version:9,signals:[],functions:[],rules:[],variables:[
    {id:'state',name:'Door state',scope:'level',type:'string',initial:'closed',options:['closed','open','done']},
    {id:'allowed',name:'Allowed',scope:'level',type:'boolean',initial:true},
    ...['rootEntered','closedEntered','closedExited','openEntered','doneEntered','transitionRan','lowerPriorityRan'].map(id=>({id,name:id,scope:'level',type:'boolean',initial:false}))
  ],stateMachines:[{
    id:'door',name:'Door',variable:'level:state',initial:'closed',states:[
      {id:'door',name:'Door composite',parentId:'',onEnter:[setTrue('rootEntered')],onExit:[]},
      {id:'closed',name:'Closed',parentId:'door',onEnter:[setTrue('closedEntered')],onExit:[setTrue('closedExited')]},
      {id:'open',name:'Open',parentId:'door',onEnter:[setTrue('openEntered')],onExit:[]},
      {id:'done',name:'Done',parentId:'door',onEnter:[setTrue('doneEntered')],onExit:[]}
    ],transitions:[
      {id:'open',name:'Open door',from:'door',to:'open',priority:200,event:{type:'start'},conditions:[{variable:'level:allowed',op:'eq',value:{kind:'literal',value:true}}],actions:[setTrue('transitionRan')]},
      {id:'done',name:'Finish from closed',from:'closed',to:'done',priority:100,event:{type:'start'},conditions:[],actions:[setTrue('lowerPriorityRan')]}
    ]
  }]};
  const authored=VibeComponents.logic(stateLogic,[],[],{projectVersion:13,prefabs:[]});
  assert.equal(authored.rules.length,0);assert.equal(authored.stateMachines.length,1);
  const lowered=VibeComponents.lowerStateMachines(authored);
  assert.equal(lowered.rules.length,5);assert.match(lowered.rules[1].id,/^fsm_/);
  assert.equal(lowered.rules[1].name,'Door · Open door','transition trace retains its authored human-readable reason');
  const behavior=VibeBehavior.create({objects:[],logic:authored},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  const transitionTrace=behavior.ruleTrace().entries.find(entry=>entry.ruleId===lowered.rules[1].id);
  assert.equal(transitionTrace.name,'Door · Open door');assert.equal(transitionTrace.result,'condition-pass');
  assert.equal(values['level:state'],'open');
  assert.equal(values['level:rootEntered'],true);assert.equal(values['level:closedEntered'],true);
  assert.equal(values['level:closedExited'],true);assert.equal(values['level:openEntered'],true);
  assert.equal(values['level:doneEntered'],false);assert.equal(values['level:transitionRan'],true);
  assert.equal(values['level:lowerPriorityRan'],false);
  const cycle=structuredClone(stateLogic);cycle.stateMachines[0].states[0].parentId='closed';
  assert.throws(()=>VibeComponents.logic(cycle,[],[],{projectVersion:13,prefabs:[]}));
  const compositeTarget=structuredClone(stateLogic);compositeTarget.stateMachines[0].transitions[0].to='door';
  assert.throws(()=>VibeComponents.logic(compositeTarget,[],[],{projectVersion:13,prefabs:[]}));
});

test('version eight composite conditions compare nested values by descriptor',()=>{
  const compareSchema={version:1,root:{kind:'record',fields:[
    {name:'slots',type:{kind:'array',items:{kind:'string'}}},
    {name:'counts',type:{kind:'map',values:{kind:'number'}}}
  ]}};
  const compareLogic={version:8,signals:[],functions:[],variables:[
    {id:'inventory',name:'인벤토리',scope:'level',type:'record',typeSchema:compareSchema,initial:{slots:['key','door'],counts:{east:2,west:1}}},
    {id:'matched',name:'일치',scope:'level',type:'boolean',initial:false}
  ],rules:[{id:'compare',name:'비교',event:{type:'start'},once:false,conditions:[
    {variable:'level:inventory',op:'eq',value:{kind:'literal',value:{slots:['key','door'],counts:{west:1,east:2}}}},
    {variable:'level:inventory',op:'ne',value:{kind:'literal',value:{slots:['door','key'],counts:{east:2,west:1}}}}
  ],actions:[{type:'set',variable:'level:matched',value:{kind:'literal',value:true}}]}]};
  const authored=VibeComponents.logic(compareLogic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  assert.equal(behavior.snapshot().variables['level:matched'],true);
});

test('version eight functions preserve composite parameter, local, return and result descriptors',()=>{
  const matrixType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const rowType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const variable=name=>({kind:'variable',variable:name});
  const logic={version:8,signals:[],variables:[
    {id:'matrix',name:'Matrix',scope:'level',type:'array',typeSchema:matrixType,initial:[[4,9],[2]]},
    {id:'row',name:'Row',scope:'level',type:'array',typeSchema:rowType,initial:[]}
  ],functions:[{
    id:'read-row',name:'Read Row',returnType:'array',returnSchema:rowType,
    parameters:[{id:'matrix',name:'Matrix',type:'array',typeSchema:matrixType}],
    locals:[{id:'row',name:'Row',type:'array',typeSchema:rowType,initial:[]}],
    actions:[
      {type:'set',variable:'local:row',value:{kind:'operation',op:'get',args:[{kind:'parameter',parameter:'matrix'},0]}},
      {type:'return',value:variable('local:row')}
    ]
  }],
  rules:[{id:'start',name:'Start',event:{type:'start'},conditions:[],once:false,actions:[{
    type:'call',function:'read-row',arguments:[{parameter:'matrix',value:variable('level:matrix')}],result:'level:row'
  }]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  assert.deepEqual(behavior.snapshot().variables['level:row'],[4,9]);

  const wrongResult=structuredClone(logic);
  wrongResult.variables[1].typeSchema=matrixType;
  assert.throws(()=>VibeComponents.logic(wrongResult,[],[],{projectVersion:13,prefabs:[]}));
  const wrongLocal=structuredClone(logic);
  wrongLocal.functions[0].locals[0].initial=['bad'];
  assert.throws(()=>VibeComponents.logic(wrongLocal,[],[],{projectVersion:13,prefabs:[]}));
  assert.throws(()=>VibeComponents.logic(logic,[],[],{projectVersion:12,prefabs:[]}));
});

test('version eight collection length reads typed array elements and map keys',()=>{
  const arrayType={version:1,root:{kind:'array',items:{kind:'string'}}};
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const nestedType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const recordType={version:1,root:{kind:'record',fields:[{name:'slots',type:{kind:'array',items:{kind:'string'}}}]}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:['key','map']},
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1,two:2}},
    {id:'inventory',name:'인벤토리',scope:'level',type:'record',typeSchema:recordType,initial:{slots:[]}},
    {id:'nested',name:'중첩',scope:'level',type:'array',typeSchema:nestedType,initial:[[7,8],[]]},
    {id:'itemCount',name:'아이템 수',scope:'level',type:'number',initial:0},
    {id:'scoreCount',name:'점수 항목 수',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:itemCount',value:operation('length',variable('level:items'))},
    {type:'set',variable:'level:scoreCount',value:operation('length',variable('level:scores'))},
    {type:'set',variable:'level:itemCount',value:operation('length',operation('get',variable('level:nested'),0))}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  assert.equal(behavior.snapshot().variables['level:itemCount'],2);
  assert.equal(behavior.snapshot().variables['level:scoreCount'],2);

  assert.throws(()=>VibeComponents.logic({...logic,version:7},[],[],{projectVersion:12,prefabs:[]}));
  const recordLength=structuredClone(logic);
  recordLength.rules[0].actions[0].value=operation('length',variable('level:inventory'));
  assert.throws(()=>VibeComponents.logic(recordLength,[],[],{projectVersion:13,prefabs:[]}));
  const computedArgument=structuredClone(logic);
  computedArgument.rules[0].actions[0].value=operation('length',operation('concat','a','b'));
  assert.throws(()=>VibeComponents.logic(computedArgument,[],[],{projectVersion:13,prefabs:[]}));
});

test('version eight get reads scalar array indexes and own map keys',()=>{
  const arrayType={version:1,root:{kind:'array',items:{kind:'string'}}};
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const nestedType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const recordType={version:1,root:{kind:'record',fields:[{name:'slots',type:{kind:'array',items:{kind:'string'}}}]}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:['key','map']},
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1,two:2}},
    {id:'nested',name:'중첩',scope:'level',type:'array',typeSchema:nestedType,initial:[[1]]},
    {id:'inventory',name:'인벤토리',scope:'level',type:'record',typeSchema:recordType,initial:{slots:[]}},
    {id:'itemName',name:'아이템 이름',scope:'level',type:'string',initial:''},
    {id:'score',name:'점수 값',scope:'level',type:'number',initial:0},
    {id:'nestedScore',name:'중첩 값',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:itemName',value:operation('get',variable('level:items'),1)},
    {type:'set',variable:'level:score',value:operation('get',variable('level:scores'),'two')},
    {type:'set',variable:'level:nestedScore',value:operation('get',operation('get',variable('level:nested'),0),0)}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  assert.equal(behavior.snapshot().variables['level:itemName'],'map');
  assert.equal(behavior.snapshot().variables['level:score'],2);
  assert.equal(behavior.snapshot().variables['level:nestedScore'],1);

  const recordRead=structuredClone(logic);
  recordRead.rules[0].actions[0].value=operation('get',variable('level:inventory'),0);
  assert.throws(()=>VibeComponents.logic(recordRead,[],[],{projectVersion:13,prefabs:[]}));
  const nestedRead=structuredClone(logic);
  nestedRead.rules[0].actions[0].value=operation('get',variable('level:nested'),0);
  assert.throws(()=>VibeComponents.logic(nestedRead,[],[],{projectVersion:13,prefabs:[]}));
  const wrongIndex=structuredClone(logic);
  wrongIndex.rules[0].actions[0].value=operation('get',variable('level:items'),'one');
  assert.throws(()=>VibeComponents.logic(wrongIndex,[],[],{projectVersion:13,prefabs:[]}));
  const wrongKey=structuredClone(logic);
  wrongKey.rules[0].actions[0].value=operation('get',variable('level:scores'),1);
  assert.throws(()=>VibeComponents.logic(wrongKey,[],[],{projectVersion:13,prefabs:[]}));

  for(const index of [1.5,-1,2]){
    const outOfBounds=structuredClone(logic);
    outOfBounds.rules[0].actions[0].value=operation('get',variable('level:items'),index);
    const valid=VibeComponents.logic(outOfBounds,[],[],{projectVersion:13,prefabs:[]});
    const runtime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...valid,version:7},[]).logic},()=>{},[],()=>{}, {},null);
    assert.throws(()=>runtime.tick(0),/인덱스/);
  }
  const missingKey=structuredClone(logic);
  missingKey.rules[0].actions[1].value=operation('get',variable('level:scores'),'missing');
  const validMissing=VibeComponents.logic(missingKey,[],[],{projectVersion:13,prefabs:[]});
  const missingRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...validMissing,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  assert.throws(()=>missingRuntime.tick(0),/키가 없/);
});

test('version eight contains and hasKey search typed arrays and own map keys',()=>{
  const arrayType={version:1,root:{kind:'array',items:{kind:'string'}}};
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const nestedArrayType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:['key','map']},
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1,two:2}},
    {id:'nested',name:'중첩',scope:'level',type:'array',typeSchema:nestedArrayType,initial:[[1]]},
    ...['hasKey','contains','missingKey','missingItem'].map(id=>({id,name:id,scope:'level',type:'boolean',initial:false}))
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:hasKey',value:operation('hasKey',variable('level:scores'),'one')},
    {type:'set',variable:'level:contains',value:operation('contains',variable('level:items'),'map')},
    {type:'set',variable:'level:missingKey',value:operation('hasKey',variable('level:scores'),'missing')},
    {type:'set',variable:'level:missingItem',value:operation('contains',variable('level:items'),'missing')}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.equal(values['level:hasKey'],true);
  assert.equal(values['level:contains'],true);
  assert.equal(values['level:missingKey'],false);
  assert.equal(values['level:missingItem'],false);

  const wrongContains=structuredClone(logic);
  wrongContains.rules[0].actions[1].value=operation('contains',variable('level:items'),1);
  assert.throws(()=>VibeComponents.logic(wrongContains,[],[],{projectVersion:13,prefabs:[]}));
  const mapContains=structuredClone(logic);
  mapContains.rules[0].actions[1].value=operation('contains',variable('level:scores'),1);
  assert.throws(()=>VibeComponents.logic(mapContains,[],[],{projectVersion:13,prefabs:[]}));
  const arrayHasKey=structuredClone(logic);
  arrayHasKey.rules[0].actions[0].value=operation('hasKey',variable('level:items'),'key');
  assert.throws(()=>VibeComponents.logic(arrayHasKey,[],[],{projectVersion:13,prefabs:[]}));
  const nestedContains=structuredClone(logic);
  nestedContains.rules[0].actions[1].value=operation('contains',variable('level:nested'),[1]);
  assert.throws(()=>VibeComponents.logic(nestedContains,[],[],{projectVersion:13,prefabs:[]}));
  const computedCollection=structuredClone(logic);
  computedCollection.rules[0].actions[1].value=operation('contains',operation('length',variable('level:items')),'key');
  assert.throws(()=>VibeComponents.logic(computedCollection,[],[],{projectVersion:13,prefabs:[]}));
  const oldVersion=structuredClone(logic);
  oldVersion.version=7;
  assert.throws(()=>VibeComponents.logic(oldVersion,[],[],{projectVersion:13,prefabs:[]}));
});

test('version eight sort returns deterministic typed scalar arrays without mutating sources',()=>{
  const numberArray={version:1,root:{kind:'array',items:{kind:'number'}}};
  const stringArray={version:1,root:{kind:'array',items:{kind:'string'}}};
  const booleanArray={version:1,root:{kind:'array',items:{kind:'boolean'}}};
  const nestedArray={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'numbers',name:'숫자',scope:'level',type:'array',typeSchema:numberArray,initial:[10,-1,2,2]},
    {id:'words',name:'문자',scope:'level',type:'array',typeSchema:stringArray,initial:['z','a','é','\uE000','\u{10000}']},
    {id:'flags',name:'논리값',scope:'level',type:'array',typeSchema:booleanArray,initial:[true,false,true]},
    {id:'nested',name:'중첩',scope:'level',type:'array',typeSchema:nestedArray,initial:[[2],[1]]},
    {id:'sortedNumbers',name:'정렬된 숫자',scope:'level',type:'array',typeSchema:numberArray,initial:[]},
    {id:'sortedWords',name:'정렬된 문자',scope:'level',type:'array',typeSchema:stringArray,initial:[]},
    {id:'sortedFlags',name:'정렬된 논리값',scope:'level',type:'array',typeSchema:booleanArray,initial:[]}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:sortedNumbers',value:operation('sort',variable('level:numbers'))},
    {type:'set',variable:'level:sortedWords',value:operation('sort',variable('level:words'))},
    {type:'set',variable:'level:sortedFlags',value:operation('sort',variable('level:flags'))}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.deepEqual(values['level:numbers'],[10,-1,2,2]);
  assert.deepEqual(values['level:sortedNumbers'],[-1,2,2,10]);
  assert.deepEqual(values['level:words'],['z','a','é','\uE000','\u{10000}']);
  assert.deepEqual(values['level:sortedWords'],['a','z','é','\u{10000}','\uE000']);
  assert.deepEqual(values['level:sortedFlags'],[false,true,true]);

  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const mapSort=structuredClone(logic);
  mapSort.variables.push({id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1}});
  mapSort.rules[0].actions[0].value=operation('sort',variable('level:scores'));
  assert.throws(()=>VibeComponents.logic(mapSort,[],[],{projectVersion:13,prefabs:[]}));
  const nestedSort=structuredClone(logic);
  nestedSort.rules[0].actions[0].value=operation('sort',variable('level:nested'));
  assert.throws(()=>VibeComponents.logic(nestedSort,[],[],{projectVersion:13,prefabs:[]}));
  const computedSort=structuredClone(logic);
  computedSort.rules[0].actions[0].value=operation('sort',operation('length',variable('level:numbers')));
  assert.throws(()=>VibeComponents.logic(computedSort,[],[],{projectVersion:13,prefabs:[]}));
  const extraArg=structuredClone(logic);
  extraArg.rules[0].actions[0].value=operation('sort',variable('level:numbers'),0);
  assert.throws(()=>VibeComponents.logic(extraArg,[],[],{projectVersion:13,prefabs:[]}));
  const oldVersion=structuredClone(logic);
  oldVersion.version=7;
  assert.throws(()=>VibeComponents.logic(oldVersion,[],[],{projectVersion:13,prefabs:[]}));
});

test('version eight append and removeAt create same-descriptor array results',()=>{
  const arrayType={version:1,root:{kind:'array',items:{kind:'string'}}};
  const nestedType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const rowType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:['key','map']},
    {id:'nested',name:'중첩',scope:'level',type:'array',typeSchema:nestedType,initial:[[1]]},
    {id:'row',name:'행',scope:'level',type:'array',typeSchema:rowType,initial:[2]},
    {id:'copiedRows',name:'복사한 행',scope:'level',type:'array',typeSchema:nestedType,initial:[]},
    {id:'wrongRow',name:'다른 행',scope:'level',type:'array',typeSchema:arrayType,initial:['wrong']},
    {id:'count',name:'개수',scope:'level',type:'number',initial:0},
    {id:'last',name:'마지막',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:items',value:operation('append',variable('level:items'),'new')},
    {type:'set',variable:'level:nested',value:operation('append',variable('level:nested'),operation('get',variable('level:nested'),0))},
    {type:'set',variable:'level:copiedRows',value:operation('append',variable('level:copiedRows'),variable('level:row'))},
    {type:'set',variable:'level:row',value:operation('append',variable('level:row'),99)},
    {type:'set',variable:'level:nested',value:operation('removeAt',variable('level:nested'),0)},
    {type:'set',variable:'level:items',value:operation('removeAt',variable('level:items'),0)},
    {type:'set',variable:'level:count',value:operation('length',variable('level:items'))},
    {type:'set',variable:'level:last',value:operation('get',variable('level:row'),1)}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const variables=behavior.snapshot().variables;
  assert.deepEqual(variables['level:items'],['map','new']);
  assert.equal(variables['level:count'],2);
  assert.equal(variables['level:last'],99);
  assert.deepEqual(variables['level:nested'],[[1]]);
  assert.deepEqual(variables['level:row'],[2,99]);
  assert.deepEqual(variables['level:copiedRows'],[[2]],'appended composite values are deep-copied before their source is changed');

  const badAppend=structuredClone(logic);
  badAppend.rules[0].actions[0].value=operation('append',variable('level:items'),1);
  assert.throws(()=>VibeComponents.logic(badAppend,[],[],{projectVersion:13,prefabs:[]}));
  const nestedAppend=structuredClone(logic);
  nestedAppend.rules[0].actions[0].variable='level:nested';
  nestedAppend.rules[0].actions[0].value=operation('append',variable('level:nested'),operation('get',variable('level:nested'),0));
  assert.doesNotThrow(()=>VibeComponents.logic(nestedAppend,[],[],{projectVersion:13,prefabs:[]}));
  const mismatchedAppend=structuredClone(logic);
  mismatchedAppend.rules[0].actions[0].variable='level:nested';
  mismatchedAppend.rules[0].actions[0].value=operation('append',variable('level:nested'),variable('level:wrongRow'));
  assert.throws(()=>VibeComponents.logic(mismatchedAppend,[],[],{projectVersion:13,prefabs:[]}),/descriptor/);

  const badIndex=structuredClone(logic);
  badIndex.rules[0].actions[5].value=operation('removeAt',variable('level:items'),1.5);
  const validBadIndex=VibeComponents.logic(badIndex,[],[],{projectVersion:13,prefabs:[]});
  const indexRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...validBadIndex,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  assert.throws(()=>indexRuntime.tick(0),/인덱스/);
});

test('version eight put and delete create same-descriptor maps atomically',()=>{
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const nestedType={version:1,root:{kind:'map',values:{kind:'array',items:{kind:'number'}}}};
  const rowType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const wrongRowType={version:1,root:{kind:'array',items:{kind:'string'}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1,two:2}},
    {id:'nested',name:'중첩',scope:'level',type:'map',typeSchema:nestedType,initial:{items:[]}},
    {id:'row',name:'행',scope:'level',type:'array',typeSchema:rowType,initial:[5]},
    {id:'wrongRow',name:'다른 행',scope:'level',type:'array',typeSchema:wrongRowType,initial:['wrong']},
    {id:'count',name:'개수',scope:'level',type:'number',initial:0},
    {id:'score',name:'점수 값',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:scores',value:operation('put',variable('level:scores'),'three',3)},
    {type:'set',variable:'level:nested',value:operation('put',variable('level:nested'),'copy',variable('level:row'))},
    {type:'set',variable:'level:row',value:operation('append',variable('level:row'),9)},
    {type:'set',variable:'level:scores',value:operation('delete',variable('level:scores'),'one')},
    {type:'set',variable:'level:count',value:operation('length',variable('level:scores'))},
    {type:'set',variable:'level:score',value:operation('get',variable('level:scores'),'three')}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const variables=behavior.snapshot().variables;
  assert.deepEqual(variables['level:scores'],{two:2,three:3});
  assert.deepEqual(variables['level:nested'],{items:[],copy:[5]},'put clones its composite value before a later source mutation');
  assert.deepEqual(variables['level:row'],[5,9]);
  assert.equal(variables['level:count'],2);
  assert.equal(variables['level:score'],3);

  const badValue=structuredClone(logic);
  badValue.rules[0].actions[0].value=operation('put',variable('level:scores'),'three','3');
  assert.throws(()=>VibeComponents.logic(badValue,[],[],{projectVersion:13,prefabs:[]}));
  const nestedPut=structuredClone(logic);
  nestedPut.rules[0].actions[1].value=operation('put',variable('level:nested'),'items',variable('level:row'));
  assert.doesNotThrow(()=>VibeComponents.logic(nestedPut,[],[],{projectVersion:13,prefabs:[]}));
  const mismatchedPut=structuredClone(logic);
  mismatchedPut.rules[0].actions[1].value=operation('put',variable('level:nested'),'items',variable('level:wrongRow'));
  assert.throws(()=>VibeComponents.logic(mismatchedPut,[],[],{projectVersion:13,prefabs:[]}),/descriptor/);

  const missingDelete=structuredClone(logic);
  missingDelete.rules[0].actions[3].value=operation('delete',variable('level:scores'),'missing');
  const validMissing=VibeComponents.logic(missingDelete,[],[],{projectVersion:13,prefabs:[]});
  const missingRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...validMissing,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  assert.throws(()=>missingRuntime.tick(0),/키가 없/);

  const full=structuredClone(logic);
  full.variables[0].initial=Object.fromEntries(Array.from({length:128},(_,index)=>['key'+index,index]));
  full.rules[0].actions=[{type:'set',variable:'level:scores',value:operation('put',variable('level:scores'),'overflow',129)}];
  const validFull=VibeComponents.logic(full,[],[],{projectVersion:13,prefabs:[]});
  const fullRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...validFull,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  assert.throws(()=>fullRuntime.tick(0),/128개/);
  assert.equal(Object.keys(fullRuntime.snapshot().variables['level:scores']).length,128);
});

test('version eight collection operations compose through typed computed inputs',()=>{
  const matrixType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const rowType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'matrix',name:'행렬',scope:'level',type:'array',typeSchema:matrixType,initial:[[4,2,6]]},
    {id:'row',name:'행',scope:'level',type:'array',typeSchema:rowType,initial:[]},
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{one:1}},
    {id:'updatedScores',name:'수정된 점수',scope:'level',type:'map',typeSchema:mapType,initial:{}},
    {id:'found',name:'발견',scope:'level',type:'boolean',initial:false},
    {id:'hasThree',name:'셋 있음',scope:'level',type:'boolean',initial:false}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:row',value:operation('removeAt',operation('append',operation('sort',operation('get',variable('level:matrix'),0)),9),0)},
    {type:'set',variable:'level:updatedScores',value:operation('put',variable('level:scores'),'three',3)},
    {type:'set',variable:'level:found',value:operation('contains',operation('sort',operation('get',variable('level:matrix'),0)),6)},
    {type:'set',variable:'level:hasThree',value:operation('hasKey',operation('put',variable('level:scores'),'three',3),'three')}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.deepEqual(values['level:row'],[4,6,9]);
  assert.deepEqual(values['level:updatedScores'],{one:1,three:3});
  assert.equal(values['level:found'],true);
  assert.equal(values['level:hasThree'],true);

  const mismatched=structuredClone(logic);
  mismatched.rules[0].actions[0].value=operation('append',operation('get',variable('level:matrix'),0),'wrong');
  assert.throws(()=>VibeComponents.logic(mismatched,[],[],{projectVersion:13,prefabs:[]}));
});

test('checkpoint declaration projection preserves and enforces composite descriptors',()=>{
  const contentHash='a'.repeat(64),catalogHash='b'.repeat(64),levelId='room',sourceSession='source',targetSession='restored';
  const catalog=[{id:'plain',controller:false}],seeds=[{id:'player',prototypeId:'plain',active:true}];
  const identity=VibeCheckpointIdentity.createBasis({contentHash,levels:[{levelId,catalogHash,prototypes:catalog,seeds,programs:[]}]});
  const declarations=VibeCheckpointIdentity.createBindingBasis(identity,{version:1,contentHash,levels:[{
    levelId,catalogHash,world:{variables:[{id:'inventory',scope:'level',type:'record',typeSchema:schema}],signals:[],implicitSignals:[]},programs:[]
  }]});
  const registry=VibeActors.create({session:sourceSession,levelId,catalog,actors:seeds});
  const candidate=VibeCheckpointIdentity.prepare(identity,{version:1,sourceSession,contentHash,levels:[{
    levelId,catalogHash,registry:registry.snapshot(),generations:[]
  }]},targetSession);
  const value={slots:['key']};
  assert.deepEqual(VibeCheckpointIdentity.prepareVariableValues(declarations,candidate,{levelId,instance:null},{'level:inventory':value})['level:inventory'],value);
  assert.throws(()=>VibeCheckpointIdentity.prepareVariableValues(declarations,candidate,{levelId,instance:null},{'level:inventory':{slots:[false]}}));
});

test('version eight forEach snapshots primitive arrays and charges bounded synchronous iterations',()=>{
  const arrayType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'items',name:'아이템',scope:'level',type:'array',typeSchema:arrayType,initial:[3,1,2]},
    {id:'item',name:'현재 아이템',scope:'level',type:'number',initial:99},
    {id:'index',name:'현재 인덱스',scope:'level',type:'number',initial:99},
    {id:'sum',name:'합계',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'forEach',variable:'level:items',itemVariable:'level:item',indexVariable:'level:index',actions:[
      {type:'add',variable:'level:sum',value:variable('level:item')},
      {type:'set',variable:'level:items',value:operation('append',variable('level:items'),variable('level:item'))}
    ]}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.equal(values['level:sum'],6);
  assert.equal(values['level:item'],2);
  assert.equal(values['level:index'],2);
  assert.deepEqual(values['level:items'],[3,1,2,3,1,2]);

  const empty=structuredClone(logic);
  empty.variables[0].initial=[];
  const emptyAuthored=VibeComponents.logic(empty,[],[],{projectVersion:13,prefabs:[]});
  const emptyRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...emptyAuthored,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  emptyRuntime.tick(0);
  assert.equal(emptyRuntime.snapshot().variables['level:item'],99);
  assert.equal(emptyRuntime.snapshot().variables['level:index'],99);
  const bypassValidation=structuredClone(compiled);
  bypassValidation.rules[0].actions[0].actions=[{type:'wait',seconds:1}];
  const defensiveRuntime=VibeBehavior.create({objects:[],logic:bypassValidation},()=>{},[],()=>{}, {},null);
  assert.throws(()=>defensiveRuntime.tick(0),/작업 제어/);

  const overBudget=structuredClone(logic);
  overBudget.variables[0].initial=Array.from({length:128},(_,index)=>index);
  overBudget.rules[0].actions[0].actions=Array.from({length:16},()=>({type:'message',text:'x'}));
  const overBudgetAuthored=VibeComponents.logic(overBudget,[],[],{projectVersion:13,prefabs:[]});
  const overBudgetRuntime=VibeBehavior.create({objects:[],logic:VibeComponents.runtimeLogic({...overBudgetAuthored,version:7},[]).logic},()=>{},[],()=>{}, {},null);
  assert.throws(()=>overBudgetRuntime.tick(0),/행동 처리 예산/);

  const oldVersion=structuredClone(logic);
  oldVersion.version=7;
  assert.throws(()=>VibeComponents.logic(oldVersion,[],[],{projectVersion:13,prefabs:[]}));
  for(const bodyAction of [{type:'wait',seconds:1},{type:'startTask'},{type:'cancelTask'},{type:'tweenMove'},{type:'call',function:'missing',arguments:[]},{type:'portal',levelId:'next'},{type:'win',text:'done'},{type:'destroy'},{type:'active'}]){
    const suspending=structuredClone(logic);
    suspending.rules[0].actions[0].actions=[bodyAction];
    assert.throws(()=>VibeComponents.logic(suspending,[],[],{projectVersion:13,prefabs:[]}));
  }
  const reused=structuredClone(logic);
  reused.rules[0].actions[0].actions.push({type:'forEach',variable:'level:items',itemVariable:'level:other',indexVariable:'level:otherIndex',actions:[{type:'set',variable:'level:sum',value:0}]});
  reused.variables.push({id:'other',name:'안쪽 값',scope:'level',type:'number',initial:0},{id:'otherIndex',name:'안쪽 인덱스',scope:'level',type:'number',initial:0});
  assert.throws(()=>VibeComponents.logic(reused,[],[],{projectVersion:13,prefabs:[]}));
  const wrongIndex=structuredClone(logic);
  wrongIndex.rules[0].actions[0].indexVariable='level:item';
  assert.throws(()=>VibeComponents.logic(wrongIndex,[],[],{projectVersion:13,prefabs:[]}));
});

test('version eight forEach snapshots map entries in sorted key order',()=>{
  const mapType={version:1,root:{kind:'map',values:{kind:'number'}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'scores',name:'점수',scope:'level',type:'map',typeSchema:mapType,initial:{z:3,a:1,m:2}},
    {id:'key',name:'현재 키',scope:'level',type:'string',initial:''},
    {id:'item',name:'현재 값',scope:'level',type:'number',initial:0},
    {id:'index',name:'현재 인덱스',scope:'level',type:'number',initial:0},
    {id:'sum',name:'합계',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'forEach',variable:'level:scores',keyVariable:'level:key',itemVariable:'level:item',indexVariable:'level:index',actions:[
      {type:'add',variable:'level:sum',value:variable('level:item')},
      {type:'set',variable:'level:scores',value:operation('delete',variable('level:scores'),variable('level:key'))}
    ]}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.equal(values['level:sum'],6);
  assert.equal(values['level:key'],'z');
  assert.equal(values['level:item'],3);
  assert.equal(values['level:index'],2);
  assert.deepEqual(values['level:scores'],{});

  const wrongKey=structuredClone(compiled);
  wrongKey.rules[0].actions[0].keyVariable='level:item';
  const defensive=VibeBehavior.create({objects:[],logic:wrongKey},()=>{},[],()=>{}, {},null);
  assert.throws(()=>defensive.tick(0),/string keyVariable/);
  const missingKey=structuredClone(compiled);
  delete missingKey.rules[0].actions[0].keyVariable;
  const noKey=VibeBehavior.create({objects:[],logic:missingKey},()=>{},[],()=>{}, {},null);
  assert.throws(()=>noKey.tick(0),/string keyVariable/);
});

test('version eight get and forEach bind matching nested composite descriptors',()=>{
  const rowType={version:1,root:{kind:'array',items:{kind:'number'}}};
  const mapType={version:1,root:{kind:'map',values:{kind:'array',items:{kind:'number'}}}};
  const matrixType={version:1,root:{kind:'array',items:{kind:'array',items:{kind:'number'}}}};
  const recordType={version:1,root:{kind:'record',fields:[{name:'coins',type:{kind:'number'}}]}};
  const recordMapType={version:1,root:{kind:'map',values:{kind:'record',fields:[{name:'coins',type:{kind:'number'}}]}}};
  const variable=name=>({kind:'variable',variable:name}),operation=(op,...args)=>({kind:'operation',op,args});
  const logic={version:8,signals:[],functions:[],variables:[
    {id:'scores',name:'점수 행',scope:'level',type:'map',typeSchema:mapType,initial:{z:[3,30],a:[1,10],m:[2,20]}},
    {id:'matrix',name:'행렬',scope:'level',type:'array',typeSchema:matrixType,initial:[[5,50],[7,70]]},
    {id:'records',name:'기록',scope:'level',type:'map',typeSchema:recordMapType,initial:{z:{coins:20},a:{coins:10}}},
    {id:'selected',name:'선택 행',scope:'level',type:'array',typeSchema:rowType,initial:[]},
    {id:'selectedRecord',name:'선택 기록',scope:'level',type:'record',typeSchema:recordType,initial:{coins:0}},
    {id:'key',name:'현재 키',scope:'level',type:'string',initial:''},
    {id:'item',name:'현재 행',scope:'level',type:'array',typeSchema:rowType,initial:[]},
    {id:'recordItem',name:'현재 기록',scope:'level',type:'record',typeSchema:recordType,initial:{coins:0}},
    {id:'index',name:'현재 인덱스',scope:'level',type:'number',initial:0},
    {id:'first',name:'첫 값',scope:'level',type:'number',initial:0},
    {id:'mapSum',name:'맵 합계',scope:'level',type:'number',initial:0},
    {id:'arraySum',name:'배열 합계',scope:'level',type:'number',initial:0}
  ],rules:[{id:'start',name:'시작',event:{type:'start'},conditions:[],once:false,actions:[
    {type:'set',variable:'level:selected',value:operation('get',variable('level:scores'),'a')},
    {type:'set',variable:'level:selectedRecord',value:operation('get',variable('level:records'),'a')},
    {type:'forEach',variable:'level:scores',keyVariable:'level:key',itemVariable:'level:item',indexVariable:'level:index',actions:[
      {type:'set',variable:'level:first',value:operation('get',variable('level:item'),0)},
      {type:'add',variable:'level:mapSum',value:variable('level:first')}
    ]},
    {type:'forEach',variable:'level:matrix',itemVariable:'level:item',indexVariable:'level:index',actions:[
      {type:'set',variable:'level:first',value:operation('get',variable('level:item'),0)},
      {type:'add',variable:'level:arraySum',value:variable('level:first')}
    ]},
    {type:'forEach',variable:'level:records',keyVariable:'level:key',itemVariable:'level:recordItem',indexVariable:'level:index',actions:[
      {type:'set',variable:'level:selectedRecord',value:variable('level:recordItem')}
    ]}
  ]}]};
  const authored=VibeComponents.logic(logic,[],[],{projectVersion:13,prefabs:[]});
  const compiled=VibeComponents.runtimeLogic({...authored,version:7},[]).logic;
  const behavior=VibeBehavior.create({objects:[],logic:compiled},()=>{},[],()=>{}, {},null);
  behavior.tick(0);
  const values=behavior.snapshot().variables;
  assert.deepEqual(values['level:selected'],[1,10]);
  assert.deepEqual(values['level:selectedRecord'],{coins:20});
  assert.deepEqual(values['level:recordItem'],{coins:20});
  assert.equal(values['level:mapSum'],6);
  assert.equal(values['level:arraySum'],12);
  assert.equal(values['level:key'],'z');
  assert.deepEqual(values['level:item'],[7,70]);
  assert.equal(values['level:index'],1);
  assert.equal(values['level:first'],7);

  const wrongItem=structuredClone(logic);
  wrongItem.variables.find(value=>value.id==='item').typeSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
  assert.throws(()=>VibeComponents.logic(wrongItem,[],[],{projectVersion:13,prefabs:[]}));
  const wrongSelection=structuredClone(logic);
  wrongSelection.variables.find(value=>value.id==='selected').typeSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
  assert.throws(()=>VibeComponents.logic(wrongSelection,[],[],{projectVersion:13,prefabs:[]}));
});
