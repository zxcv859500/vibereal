'use strict';

const {test} = require('node:test');
const assert = require('node:assert/strict');
require('../web/scene/clipboard.js');

const object=(id,parentId,x=0,extra={})=>({id,...(parentId?{parentId}:{}),name:id,type:'entity',x,y:1,z:0,scale:1,components:{},...extra});
function idFactory(){let next=0;return kind=>kind+'_'+(++next);}

test('copy selection clones the selected hierarchy with fresh IDs and reconnects internal parents',()=>{
  const scene={objects:[object('root','',4),object('child','root',2),object('leaf','child',1),object('outside','',0)]};
  const result=VibeClipboard.cloneSelection(scene,['root','child'],idFactory(),'child');
  assert.deepEqual(result.objects.map(item=>item.id),['actor_1','actor_2','actor_3']);
  assert.equal(result.objects[0].parentId,undefined);
  assert.equal(result.objects[0].x,5,'a duplicated subtree root gets a small offset');
  assert.equal(result.objects[1].parentId,'actor_1');
  assert.equal(result.objects[2].parentId,'actor_2');
  assert.equal(result.activeId,'actor_2');
  assert.equal(result.selectedIds.length,3);
  assert.equal(scene.objects.length,4,'copying does not mutate the scene');
  assert.equal(scene.objects[1].parentId,'root');
});

test('only top selected ancestors define roots, while external parents and outgoing references retain their meaning',()=>{
  const scene={objects:[
    object('parent','',0),
    object('selected','parent',5,{portal:{levelId:'other-level',actorId:'arrival'}}),
    object('child','selected',2),
    object('external','',0),
  ]};
  assert.deepEqual(VibeClipboard.selectionRoots(scene.objects,['selected','child']).map(item=>item.id),['selected']);
  const result=VibeClipboard.cloneSelection(scene,['selected'],idFactory());
  assert.equal(result.objects.length,2);
  assert.equal(result.objects[0].parentId,'parent','a copied root stays under its existing parent');
  assert.deepEqual(result.objects[0].portal,{levelId:'other-level',actorId:'arrival'},'cross-level portal targets are external and stay unchanged');
  assert.equal(result.objects[1].parentId,result.objects[0].id);
});

test('copy duplicates source-bound behavior rules and remaps internal actor operands only',()=>{
  const scene={
    objects:[object('sensor','',0),object('door','sensor',1),object('other','',0)],
    logic:{version:6,variables:[],signals:[],functions:[],rules:[
      {id:'sensor_rule',name:'Sensor rule',event:{type:'enter',source:'sensor'},conditions:[],actions:[
        {type:'visible',target:{kind:'actor',actor:'door'},enabled:{kind:'literal',value:false}},
        {type:'visible',target:{kind:'actor',actor:'other'},enabled:{kind:'literal',value:false}},
      ]},
      {id:'other_rule',name:'Other rule',event:{type:'enter',source:'other'},conditions:[],actions:[]},
    ]},
  };
  const result=VibeClipboard.cloneSelection(scene,['sensor'],idFactory());
  assert.equal(result.logic.rules.length,3);
  const duplicated=result.logic.rules[1];
  assert.equal(duplicated.event.source,result.objects[0].id);
  assert.equal(duplicated.actions[0].target.actor,result.objects[1].id);
  assert.equal(duplicated.actions[1].target.actor,'other','external actor references remain attached to their original actor');
  assert.equal(result.logic.rules[2].id,'other_rule');
  assert.equal(scene.logic.rules.length,2,'copying does not mutate authored behavior');
});
