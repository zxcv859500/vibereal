'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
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

test('custom component IDs reserve the same built-ins as the Go and native editors',()=>{
  for(const id of ['render','collider','trigger','controller','gameplay','light','animation','custom']){
    assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:30,prefabs:[],componentTypes:[{
      id,name:'검증 타입',typeSchema:{version:1,root:{kind:'record',fields:[]}},initial:{}
    }]}),/예약되지 않아야 합니다/,id);
  }
});
