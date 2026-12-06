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
