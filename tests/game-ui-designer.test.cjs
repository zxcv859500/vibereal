'use strict';

const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const layout=require('../web/game-ui/layout.js');
const designer=require('../web/game-ui/designer.js');

test('browser Game UI starter creates a validated playable title screen',()=>{
  const ui=designer.createTitleUI();
  designer.validate(ui);
  const projection=layout.projectScreen(ui,'title',640,360,{},{});
  assert.equal(projection.nodes.find(node=>node.id==='new_game').resolvedText,'새 게임');
  assert.equal(projection.nodes.find(node=>node.id==='new_game').rect[2],160);
  assert.equal(ui.screens[0].nodes.find(node=>node.id==='new_game').onClick.intent,'newGame');
});

test('screen and node edits preserve parent contracts and can remove a subtree',()=>{
  let ui=designer.createTitleUI();
  const created=designer.createScreen(ui,'pause','일시 정지');
  ui=created.ui;
  const nested=designer.createNode(ui,created.screenID,'container',ui.screens[1].root);
  ui=nested.ui;
  const button=designer.createNode(ui,created.screenID,'button',nested.nodeID);
  ui=button.ui;
  designer.validate(ui);
  assert.equal(ui.version,2);
  const removed=designer.deleteNode(ui,created.screenID,nested.nodeID);
  assert.equal(removed.screens[1].nodes.some(node=>node.id===button.nodeID),false);
  assert.equal(removed.screens[1].nodes.length,1);
  assert.equal(ui.screens[1].nodes.length,3,'draft helpers do not mutate the source UI');
});

test('PNG metadata uses the embedded Game UI image dimensions',()=>{
  const fixture=JSON.parse(fs.readFileSync(path.join(__dirname,'../internal/studio/testdata/game-ui-v1.json'),'utf8'));
  const ui=fixture.ui;
  assert.deepEqual(designer.imageSizes(ui).logo,{width:2,height:1,fileBytes:74,rgbaBytes:8});
  assert.doesNotThrow(()=>designer.validate(ui));
});

test('invalid image identifiers and unsupported component types are rejected',()=>{
  const ui=designer.createTitleUI();
  assert.throws(()=>designer.createNode(ui,'title','image','root'),/PNG/);
  assert.throws(()=>designer.createNode(ui,'title','script','root'),/요소 종류/);
  assert.throws(()=>designer.deleteNode(ui,'title','root'),/배경/);
  ui.images=[{id:'bad',name:'invalid',png:'A'.repeat(32)+'!!!!'}];
  assert.throws(()=>designer.imageSizes(ui),/base64/,'Node Buffer must not silently accept malformed base64');
});
