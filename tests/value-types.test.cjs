'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const types=require('../web/scene/value_types.js');

const fixtures=JSON.parse(fs.readFileSync(path.join(__dirname,'../testdata/logic-type-cases.json'),'utf8'));

test('versioned composite descriptors validate shared cross-language fixtures',()=>{
  for(const fixture of fixtures.valid){
    assert.doesNotThrow(()=>types.validate(fixture.value,fixture.schema),fixture.name);
  }
  for(const fixture of fixtures.invalidSchemas){
    assert.throws(()=>types.descriptor(fixture.schema),undefined,fixture.name);
  }
  for(const fixture of fixtures.invalidValues){
    assert.throws(()=>types.validate(fixture.value,fixture.schema),undefined,fixture.name);
  }
});

test('composite descriptors and values enforce depth, element, and byte budgets',()=>{
  let node={kind:'number'};
  for(let i=0;i<types.limits.maxDepth;i++)node={kind:'array',items:node};
  assert.throws(()=>types.descriptor({version:1,root:node}),/depth|노드/);

  const arrayType={version:1,root:{kind:'array',items:{kind:'number'}}};
  assert.throws(()=>types.validate(new Array(types.limits.maxElements+1).fill(0),arrayType),/128/);

  const mapType={version:1,root:{kind:'map',values:{kind:'string'}}};
  const longKey='x'.repeat(types.limits.maxKeyLength+1);
  assert.throws(()=>types.validate({[longKey]:'value'},mapType),/key/);
  assert.throws(()=>types.validate(['x'.repeat(types.limits.maxValueBytes)],{version:1,root:{kind:'array',items:{kind:'string'}}}),/256 KiB/);
});

test('composite equality compares typed arrays, maps, and records by value',()=>{
  const schema={version:1,root:{kind:'record',fields:[
    {name:'items',type:{kind:'array',items:{kind:'string'}}},
    {name:'scores',type:{kind:'map',values:{kind:'number'}}}
  ]}};
  const first={items:['key','door'],scores:{east:2,west:1}};
  const same={items:['key','door'],scores:{west:1,east:2}};
  const differentOrder={items:['door','key'],scores:{east:2,west:1}};
  assert.equal(types.equals(first,same,schema),true);
  assert.equal(types.equals(first,differentOrder,schema),false);
  assert.throws(()=>types.equals(first,{items:['key'],scores:{east:'2'}},schema));
});

test('composite clone preserves descriptors, own prototype-like keys, signed zero, and isolation',()=>{
  const schema={version:1,root:{kind:'record',fields:[
    {name:'__proto__',type:{kind:'string'}},
    {name:'score',type:{kind:'number'}},
    {name:'details',type:{kind:'map',values:{kind:'array',items:{kind:'number'}}}}
  ]}};
  const source=JSON.parse('{"__proto__":"safe","score":-0,"details":{"west":[1,2]}}');
  const copy=types.clone(source,schema);
  assert.notEqual(copy,source);
  assert.notEqual(copy.details,source.details);
  assert.notEqual(copy.details.west,source.details.west);
  assert.equal(Object.getPrototypeOf(copy),Object.prototype);
  assert.equal(Object.hasOwn(copy,'__proto__'),true);
  assert.equal(copy.__proto__,'safe');
  assert.equal(Object.is(copy.score,-0),true);
  copy.details.west.push(3);copy.__proto__='changed';
  assert.deepEqual(source.details.west,[1,2]);
  assert.equal(source.__proto__,'safe');
  assert.doesNotThrow(()=>types.validate(copy,schema));
  assert.throws(()=>types.clone(source,{version:1,root:{kind:'record',fields:[{name:'score',type:{kind:'string'}}]}}));
});

test('composite get expressions infer exact nested array, map, and record descriptors',()=>{
  const record={kind:'record',fields:[{name:'score',type:{kind:'number'}}]};
  const row={kind:'array',items:{kind:'number'}};
  const rows={version:1,root:{kind:'map',values:{kind:'array',items:record}}};
  const variables=[
    {id:'rows',type:'map',typeSchema:rows},
    {id:'matrix',type:'array',typeSchema:{version:1,root:{kind:'array',items:row}}},
    {id:'people',type:'array',typeSchema:{version:1,root:{kind:'array',items:record}}},
    {id:'personMap',type:'map',typeSchema:{version:1,root:{kind:'map',values:record}}},
    {id:'scalarRows',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'string'}}}},
    {id:'key',type:'string'},
    {id:'index',type:'number'},
    {id:'wrongKey',type:'number'}
  ];
  const variable=id=>({kind:'variable',variable:id}),get=(source,key)=>({kind:'operation',op:'get',args:[source,key]});
  const profile=get(get(variable('rows'),'current'),0),nestedRow=get(variable('matrix'),1);
  const mutatingGet=get({kind:'operation',op:'append',args:[variable('people'),get(variable('people'),0)]},0);
  assert.equal(types.compositeGetOnly(profile),true,'nested read-only get paths are valid composite arguments');
  assert.equal(types.compositeGetOnly({kind:'operation',op:'append',args:[variable('people'),get(variable('people'),0)]}),false,'direct collection mutations are not read-only composite arguments');
  assert.equal(types.compositeGetOnly(mutatingGet),false,'nested get must not hide a collection mutation');
  assert.equal(types.compositeGetOnly({kind:'operation',op:'get',args:[variable('matrix'),{kind:'literal',value:0}]}),true,'typed literal array indices are allowed inside get paths');
  assert.deepEqual(types.compositeExpressionSchema(profile,variables),{version:1,root:record});
  assert.deepEqual(types.compositeExpressionSchema(nestedRow,variables),{version:1,root:row});
  assert.deepEqual(types.compositeExpressionSchema(get(variable('rows'),variable('key')),variables),{version:1,root:{kind:'array',items:record}});
  assert.deepEqual(types.compositeExpressionSchema(get(variable('matrix'),variable('index')),variables),{version:1,root:row});
  assert.deepEqual(types.compositeExpressionSchema({kind:'operation',op:'append',args:[variable('people'),get(variable('people'),0)]},variables),{version:1,root:{kind:'array',items:record}});
  assert.deepEqual(types.compositeExpressionSchema({kind:'operation',op:'removeAt',args:[variable('people'),0]},variables),{version:1,root:{kind:'array',items:record}});
  assert.deepEqual(types.compositeExpressionSchema({kind:'operation',op:'put',args:[variable('personMap'),'next',get(variable('people'),0)]},variables),{version:1,root:{kind:'map',values:record}});
  assert.equal(types.compositeExpressionSchema(get(variable('scalarRows'),0),variables),null,'scalar get results must not be treated as composite expressions');
  assert.equal(types.compositeExpressionSchema(get(variable('rows'),0),variables),null,'map get requires a string key');
  assert.equal(types.compositeExpressionSchema(get(variable('rows'),variable('wrongKey')),variables),null,'map get key variables must be strings');
  assert.equal(types.compositeExpressionSchema(get(variable('matrix'),-1),variables),null,'array get literals must be non-negative integers');
  assert.equal(types.compositeExpressionSchema(get(variable('rows'),'   '),variables),null,'map get literals must be valid keys');
  assert.equal(types.compositeExpressionSchema(get(variable('matrix'),{kind:'literal',value:{kind:'variable',variable:'index'}}),variables),null,'a literal key must contain a scalar value, not a nested expression');
  assert.deepEqual(types.compositeExpressionSchema({kind:'operation',op:'append',args:[variable('matrix'),variable('matrix')]},variables),{version:1,root:{kind:'array',items:row}},'mutation results retain their destination descriptor for subsequent composite expressions');

  let deepSchemaRoot=record,deepExpression=variable('game:deep');
  for(let index=0;index<6;index++){
    deepSchemaRoot={kind:'map',values:deepSchemaRoot};
    deepExpression=get(deepExpression,{kind:'literal',value:'key'});
  }
  const deepSchema={version:1,root:deepSchemaRoot};
  const deepVariables=new Map([['game:deep',{id:'deep',type:'map',typeSchema:deepSchema}],['entity:door:rows',{id:'rows',owner:'door',scope:'entity',type:'map',typeSchema:rows}]]);
  assert.deepEqual(types.compositeExpressionSchema(deepExpression,deepVariables),{version:1,root:record},'the maximum valid descriptor-depth literal-key get path must fit the editor limit');
  let invalidDeepRoot=record;
  for(let index=0;index<7;index++)invalidDeepRoot={kind:'map',values:invalidDeepRoot};
  assert.throws(()=>types.descriptor({version:1,root:invalidDeepRoot}),/depth|노드/,'seven map gets ending in a record would place its required field descriptor beyond the depth limit');
  assert.deepEqual(types.compositeExpressionSchema(get(get(variable('entity:door:rows'),'current'),0),deepVariables),{version:1,root:record},'entity variables use owner-qualified references');
});
