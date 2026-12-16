'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
require('../web/scene/value_types.js');
require('../web/scene/components.js');

const controller={idleClip:'Idle',moveClip:'Walk',attackClip:'Attack',fadeSeconds:.2};
const actor={type:'entity',assetId:'hero',components:{controller:{speed:4,jump:7}}};

test('format 30 animation controllers require three distinct named clips and a controlled skeletal actor',()=>{
  const authored={controller:actor.components.controller,animation:controller};
  const checked=VibeComponents.components(authored,actor,{projectVersion:30,prefabs:[],componentTypes:[]});
  assert.deepEqual(checked.animation,controller);
  assert.throws(()=>VibeComponents.components(authored,actor,{projectVersion:29,prefabs:[],componentTypes:[]}),/프로젝트 형식 30/);
  for(const invalid of [
    {...controller,moveClip:'Idle'},
    {...controller,attackClip:'Walk'},
    {...controller,fadeSeconds:2.01},
    {...controller,extra:true},
  ])assert.throws(()=>VibeComponents.components({...authored,animation:invalid},actor,{projectVersion:30,prefabs:[],componentTypes:[]}));
  assert.throws(()=>VibeComponents.components({animation:controller},{...actor,components:{}},{projectVersion:30,prefabs:[],componentTypes:[]}),/플레이어 조작/);
  assert.throws(()=>VibeComponents.components({controller:actor.components.controller,animation:controller},{...actor,assetId:''},{projectVersion:30,prefabs:[],componentTypes:[]}),/스켈레탈 에셋/);
});

test('format 31 attack markers are ordered, bounded and no-payload signal declarations',()=>{
  const markers=[{time:.25,signal:'attack-windup'},{time:.75,signal:'attack-hit'}];
  const authored={controller:actor.components.controller,animation:{...controller,events:markers}};
  const checked=VibeComponents.components(authored,actor,{projectVersion:31,prefabs:[],componentTypes:[]});
  assert.deepEqual(checked.animation.events,markers);
  assert.throws(()=>VibeComponents.components(authored,actor,{projectVersion:30,prefabs:[],componentTypes:[]}),/프로젝트 형식 31/);
  for(const events of [
    Array.from({length:17},(_,index)=>({time:index*.01,signal:'hit'})),
    [{time:.5,signal:'late'},{time:.2,signal:'early'}],
    [{time:-.01,signal:'hit'}],
    [{time:.2,signal:''}],
    [{time:.2,signal:'hit',payload:1}],
  ])assert.throws(()=>VibeComponents.components({controller:actor.components.controller,animation:{...controller,events}},actor,{projectVersion:31,prefabs:[],componentTypes:[]}));
  assert.deepEqual(VibeComponents.components({controller:actor.components.controller,animation:controller},actor,{projectVersion:30,prefabs:[],componentTypes:[]}).animation,controller,
    'format 30 controllers remain unchanged when no markers are authored');
});

test('format 32 upper-body layers require an optional named glTF root bone',()=>{
  const layered={...controller,upperBodyRoot:'Spine'};
  const authored={controller:actor.components.controller,animation:layered};
  const checked=VibeComponents.components(authored,actor,{projectVersion:32,prefabs:[],componentTypes:[]});
  assert.deepEqual(checked.animation,layered);
  assert.throws(()=>VibeComponents.components(authored,actor,{projectVersion:31,prefabs:[],componentTypes:[]}),/프로젝트 형식 32/);
  for(const upperBodyRoot of ['', ' '.repeat(1), 'x'.repeat(81), null])
    assert.throws(()=>VibeComponents.components({controller:actor.components.controller,animation:{...controller,upperBodyRoot}},actor,{projectVersion:32,prefabs:[],componentTypes:[]}));
  assert.deepEqual(VibeComponents.components({controller:actor.components.controller,animation:controller},actor,{projectVersion:31,prefabs:[],componentTypes:[]}).animation,controller,
    'existing format-31 controllers remain unchanged when no layer is authored');
});

test('format 33 root motion promotes the optional planar extraction joint',()=>{
  const authored={controller:actor.components.controller,animation:{...controller,rootMotionNode:'hips'}};
  const checked=VibeComponents.components(authored,actor,{projectVersion:33,prefabs:[],componentTypes:[]});
  assert.equal(checked.animation.rootMotionNode,'hips');
  assert.throws(()=>VibeComponents.components(authored,actor,{projectVersion:32,prefabs:[],componentTypes:[]}),/프로젝트 형식 33/);
  for(const rootMotionNode of ['', ' '.repeat(1), 'x'.repeat(81), null])
    assert.throws(()=>VibeComponents.components({controller:actor.components.controller,animation:{...controller,rootMotionNode}},actor,{projectVersion:33,prefabs:[],componentTypes:[]}));
  assert.deepEqual(VibeComponents.components({controller:actor.components.controller,animation:controller},actor,{projectVersion:32,prefabs:[],componentTypes:[]}).animation,controller,
    'existing format-32 controllers remain unchanged when root motion is unset');
});

test('custom component IDs reserve the same built-ins as the Go and native editors',()=>{
  for(const id of ['render','collider','trigger','controller','gameplay','light','animation','custom']){
    assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:30,prefabs:[],componentTypes:[componentType(id)]}),/예약되지 않아야 합니다/,id);
  }
});

test('new built-in IDs remain available to custom types in legacy project formats',()=>{
  assert.equal(VibeComponents.authoringCatalog({projectVersion:29,prefabs:[],componentTypes:[componentType('light')]}).componentTypes.size,1);
  assert.equal(VibeComponents.authoringCatalog({projectVersion:29,prefabs:[],componentTypes:[componentType('animation')]}).componentTypes.size,1);
  assert.equal(VibeComponents.authoringCatalog({projectVersion:31,prefabs:[],componentTypes:[]}).projectVersion,31);
  assert.equal(VibeComponents.authoringCatalog({projectVersion:32,prefabs:[],componentTypes:[]}).projectVersion,32);
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:30,prefabs:[],componentTypes:[componentType('light')]}),/예약되지 않아야 합니다/);
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:30,prefabs:[],componentTypes:[componentType('animation')]}),/예약되지 않아야 합니다/);
});

function componentType(id){return{id,name:'검증 타입',typeSchema:{version:1,root:{kind:'record',fields:[{name:'value',type:{kind:'string'}}]}},initial:{value:''}};}
