'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
global.window=global;
require('../web/scene/transforms.js');require('../web/scene/components.js');require('../web/scene/format.js');
const entity=(id='object',extra={})=>({id,type:'entity',name:' entity ',x:0,y:0,z:0,scale:1,components:{},...extra});
const model={name:'triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]};

test('prototype validation shares authored rules without requiring a controller or synthetic parent',()=>{
  const item=entity('child',{y:-12,rotation:[0,10,0],scale3:[1,2,1],components:{render:{shape:'box'}}});
  const before=structuredClone(item),out=VibeEngine.validateRuntimeObject(item,[],{parented:true});
  assert.equal(out.y,-12);assert.equal(out.parentId,undefined);assert.equal(out.name,'entity');assert.deepEqual(item,before);
  assert.throws(()=>VibeEngine.validateRuntimeObject(item),/Y/);
  item.rotation[1]=90;item.components.render.shape='sphere';assert.equal(out.rotation[1],10);assert.equal(out.components.render.shape,'box');
});

test('runtime batch validates assets once even when no prototype is requested',()=>{
  assert.deepEqual(VibeEngine.validateRuntimeObjects([],[]),[]);
  const asset={id:'mesh',name:'mesh',model:structuredClone(model)};
  const objects=VibeEngine.validateRuntimeObjects([entity('a',{assetId:'mesh',components:{render:{shape:'model'}}}),entity('b',{model})],[asset]);
  model.vertices[0]=.5;assert.equal(objects[1].model.vertices[0],0);model.vertices[0]=0;
  for(const assets of [[asset,asset],[{...asset,model:null}],null])assert.throws(()=>VibeEngine.validateRuntimeObjects([],assets));
  assert.throws(()=>VibeEngine.validateRuntimeObjects(Array(4353).fill(entity())));
  assert.throws(()=>VibeEngine.validateRuntimeObjects([,]));
});

test('runtime object boundaries preserve component, legacy body, portal and asset contracts',()=>{
  for(const change of [
    {x:65},{scale3:[1,0,1]},{rotation:[0,361,0]},{parentId:'object'},
    {components:null},{components:{controller:{speed:0,jump:1}}},{body:{kind:'static',shape:'box',mass:1,friction:0,bounce:0}},
    {portal:{levelId:'room'}},{assetId:'missing'},{unknown:true}
  ])assert.throws(()=>VibeEngine.validateRuntimeObject(entity('object',change)));
  assert.throws(()=>VibeEngine.validateRuntimeObject(entity(),[],{parented:1}));
  assert.throws(()=>VibeEngine.validateRuntimeObject(entity(),[],{unknown:true}));
  const controller=entity('hero',{components:{controller:{speed:4,jump:7}}});assert.equal(VibeEngine.validateRuntimeObject(controller).components.controller.speed,4);
});

test('authored scene validation retains hierarchy, controller and aggregate model checks',()=>{
  const source={version:10,name:'test',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[entity('hero',{components:{controller:{speed:4,jump:7}}}),entity('a')]};
  assert.deepEqual(VibeEngine.validate(source).objects,source.objects.map(o=>VibeEngine.validateRuntimeObject(o)));
  assert.throws(()=>VibeEngine.validate({...source,objects:[entity('a')]}),/컨트롤러/);
  assert.throws(()=>VibeEngine.validate({...source,objects:[...source.objects,entity('a')]}),/중복/);
  assert.throws(()=>VibeEngine.validate({...source,objects:[source.objects[0],entity('a',{parentId:'missing'})]}),/부모/);
});

test('direct runtime object APIs reject sparse vectors and geometry arrays',()=>{
  for(const item of [entity('a',{rotation:Array(3)}),entity('a',{scale3:Array(3)}),
    entity('a',{components:{trigger:{shape:'box',size:Array(3),offset:[0,0,0]}}}),
    entity('a',{components:{trigger:{shape:'box',size:[1,1,1],offset:Array(3)}}}),
    entity('a',{model:{...model,vertices:Array(9)}}),entity('a',{model:{...model,indices:Array(3)}})
  ])assert.throws(()=>VibeEngine.validateRuntimeObject(item));
  assert.throws(()=>VibeEngine.validateRuntimeObjects([],[{id:'bad',name:'bad',model:{...model,vertices:Array(9)}}]));
});
