'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
for(const name of ['transforms','value_types','components','format'])require('../web/scene/'+name+'.js');

const authoring={projectVersion:28,prefabs:[],componentTypes:[]};
const light=(extra={})=>({kind:'point',color:'#fff3d6',intensity:3,distance:20,angle:.65,penumbra:.2,decay:2,castShadow:false,shadowResolution:512,...extra});
const object=(id,component=light())=>({id,name:id,type:'entity',x:0,y:0,z:0,scale:1,components:{light:component}});
const scene=objects=>({version:12,name:'광원 장면',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects});

test('format 28 light authoring validates strict directional, point and spot contracts',()=>{
  for(const kind of ['directional','point','spot']){
    const checked=VibeEngine.validate(scene([object('lamp',light({kind,color:'#ABCDEF'}))]),[],authoring);
    assert.equal(checked.objects[0].components.light.kind,kind);
    assert.equal(checked.objects[0].components.light.color,'#abcdef');
  }
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog(authoring));
  assert.throws(()=>VibeEngine.validate(scene([object('lamp')]),[],{...authoring,projectVersion:27}),/프로젝트 형식 28/);
  assert.throws(()=>VibeComponents.authoringCatalog({...authoring,projectVersion:30}),/작성 프로젝트 버전/);
  for(const invalid of [
    light({kind:'ambient'}),light({color:'fff'}),light({intensity:51}),light({distance:101}),
    light({angle:1.56}),light({penumbra:-.01}),light({decay:2.1}),light({castShadow:1}),light({shadowResolution:300}),
    {...light(),extra:true}
  ])assert.throws(()=>VibeComponents.components({light:invalid},{type:'entity'},{projectVersion:28}));
});

test('scene light and shadow limits are enforced before render',()=>{
  assert.doesNotThrow(()=>VibeEngine.validate(scene(Array.from({length:8},(_,i)=>object('light'+i,light({castShadow:i===0})))),[],authoring));
  assert.throws(()=>VibeEngine.validate(scene(Array.from({length:9},(_,i)=>object('light'+i))),[],authoring),/8개/);
  assert.throws(()=>VibeEngine.validate(scene([object('a',light({castShadow:true})),object('b',light({castShadow:true}))]),[],authoring),/하나까지/);
});
