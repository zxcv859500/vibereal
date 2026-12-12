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

test('screen deletion protects route destinations and leaves drafts unchanged',()=>{
  let ui=designer.createTitleUI();
  const accepted=designer.createScreen(ui,'pause','수락');ui=accepted.ui;
  const declined=designer.createScreen(ui,'pause','거절');ui=declined.ui;
  ui.version=5;
  ui.screens[0].nodes.find(node=>node.id==='new_game').onClick={kind:'branch',variable:'game:accepted',trueScreenId:accepted.screenID,falseScreenId:declined.screenID};
  designer.validate(ui);
  assert.throws(()=>designer.deleteScreen(ui,accepted.screenID),/이 화면으로 이동하는 버튼/);
  assert.equal(ui.screens.length,3);
  delete ui.screens[0].nodes.find(node=>node.id==='new_game').onClick;
  const deleted=designer.deleteScreen(ui,accepted.screenID);
  assert.equal(deleted.screens.length,2);
  assert.equal(ui.screens.length,3,'screen deletion does not mutate the original UI');
});

test('button screen routes promote UI format 4 and accept only modal pause destinations',()=>{
  let ui=designer.createTitleUI();
  const hud=designer.createScreen(ui,'hud','게임 HUD');ui=hud.ui;
  const button=designer.createNode(ui,hud.screenID,'button',ui.screens[1].root);ui=button.ui;
  const pause=designer.createScreen(ui,'pause','일시 정지');ui=pause.ui;
  const routed=designer.setButtonAction(ui,hud.screenID,button.nodeID,{kind:'screen',screenId:pause.screenID});
  assert.equal(routed.version,4);
  assert.deepEqual(routed.screens.find(item=>item.id===hud.screenID).nodes.find(item=>item.id===button.nodeID).onClick,{kind:'screen',screenId:pause.screenID});
  designer.validate(routed);
  assert.equal(ui.version,2,'setting a button route does not mutate the source draft');

  const cleared=designer.setButtonAction(routed,hud.screenID,button.nodeID,null);
  assert.equal(cleared.version,4,'removing an action does not silently downgrade the UI format');
  assert.equal(cleared.screens.find(item=>item.id===hud.screenID).nodes.find(item=>item.id===button.nodeID).onClick,undefined);

  const overlay=designer.createScreen(ui,'overlay','오버레이');
  assert.throws(()=>designer.setButtonAction(overlay.ui,overlay.screenID,button.nodeID,{kind:'screen',screenId:pause.screenID}),/버튼을 찾을 수 없습니다/);
  const target=overlay.ui.screens.find(item=>item.id===overlay.screenID);
  const routeTarget=overlay.ui.screens.find(item=>item.id===pause.screenID);routeTarget.modal=false;
  const overlayButton=designer.createNode(overlay.ui,overlay.screenID,'button',target.root);
  assert.throws(()=>designer.setButtonAction(overlayButton.ui,overlay.screenID,overlayButton.nodeID,{kind:'screen',screenId:pause.screenID}),/모달 일시 정지 화면/);
  assert.equal(overlayButton.ui.version,2,'a rejected target leaves the draft unchanged');
});

test('browser button variable actions are cloned and promote to UI format 2',()=>{
  const ui=designer.createTitleUI(),button=ui.screens[0].nodes.find(node=>node.id==='new_game');
  const action={kind:'actions',actions:[{type:'set',variable:'game:coins',value:5},{type:'add',variable:'game:coins',value:2},{type:'toggle',variable:'game:canUse'}]};
  const updated=designer.setButtonAction(ui,'title','new_game',action);
  action.actions[0].value=9;action.actions.reverse();
  assert.equal(updated.version,2);
  assert.deepEqual(updated.screens[0].nodes.find(node=>node.id==='new_game').onClick,{kind:'actions',actions:[{type:'set',variable:'game:coins',value:5},{type:'add',variable:'game:coins',value:2},{type:'toggle',variable:'game:canUse'}]});
  assert.deepEqual(button.onClick,{kind:'intent',intent:'newGame'},'editing the action leaves the source draft untouched');
  designer.validate(updated);
  assert.throws(()=>designer.setButtonAction(ui,'title','new_game',{kind:'actions',actions:[]}),/actions/);
  assert.throws(()=>designer.setButtonAction(ui,'title','new_game',{kind:'actions',actions:Array.from({length:17},()=>({type:'toggle',variable:'game:canUse'}))}),/at most 16/);
});

test('browser screen levels and typed signal actions preserve their source drafts',()=>{
  const ui=designer.createTitleUI();
  const scoped=designer.setScreenLevels(ui,'title',['main']);
  assert.deepEqual(scoped.screens[0].levels,['main']);
  assert.deepEqual(ui.screens[0].levels,[],'screen scoping does not mutate the source UI');
  assert.throws(()=>designer.setScreenLevels(ui,'title',['main','main']),/중복/);
  const actions=[{type:'emit',name:'notice',payload:7},{type:'call',scope:'project',function:'bonus',arguments:[{parameter:'amount',value:3},{parameter:'label',value:'보너스'}],result:'game:coins'},{type:'set',variable:'game:coins',value:5}];
  const updated=designer.setButtonAction(scoped,'title','new_game',{kind:'actions',actions});
  actions[0].payload=9;actions[1].arguments[0].value=8;actions.reverse();
  assert.deepEqual(updated.screens[0].nodes.find(node=>node.id==='new_game').onClick.actions,
    [{type:'emit',name:'notice',payload:7},{type:'call',scope:'project',function:'bonus',arguments:[{parameter:'amount',value:3},{parameter:'label',value:'보너스'}],result:'game:coins'},{type:'set',variable:'game:coins',value:5}]);
  assert.deepEqual(scoped.screens[0].nodes.find(node=>node.id==='new_game').onClick,{kind:'intent',intent:'newGame'});
  designer.validate(updated);
});

test('browser bindings use typed fallbacks, update projection, and preserve the source draft',()=>{
  const ui=designer.createTitleUI();
  const text=designer.setBinding(ui,'title','title_text','text',{variable:'game:score',type:'number',fallback:42});
  const visible=designer.setBinding(text,'title','title_text','visible',{variable:'game:show_score',type:'boolean',fallback:false});
  const projected=layout.projectScreen(visible,'title',1280,720,{},{});
  assert.equal(projected.nodes.find(node=>node.id==='title_text').visible,false,'a false visibility binding hides its text node');
  const shown=layout.projectScreen(visible,'title',1280,720,{'game:show_score':true,'game:score':75},{});
  assert.equal(shown.nodes.find(node=>node.id==='title_text').resolvedText,'75','text bindings resolve the current project value');
  assert.deepEqual(visible.screens[0].nodes.find(node=>node.id==='title_text').bindings,{text:{variable:'game:score',type:'number',fallback:42},visible:{variable:'game:show_score',type:'boolean',fallback:false}});
  assert.equal(ui.screens[0].nodes.find(node=>node.id==='title_text').bindings,undefined,'binding edits do not mutate the source draft');
});

test('string-list text bindings promote UI format 3 and removing the final binding cleans up its field',()=>{
  const ui=designer.createTitleUI();
  const bound=designer.setBinding(ui,'title','title_text','text',{variable:'game:log',type:'stringList',fallback:['열쇠 획득','문 열림']});
  assert.equal(bound.version,3);
  assert.deepEqual(layout.projectScreen(bound,'title',1280,720,{},{}).nodes.find(node=>node.id==='title_text').resolvedText,'열쇠 획득\n문 열림');
  const cleared=designer.setBinding(bound,'title','title_text','text',null);
  assert.equal(Object.hasOwn(cleared.screens[0].nodes.find(node=>node.id==='title_text'),'bindings'),false);
  assert.equal(bound.version,3,'clearing a binding does not silently downgrade the UI format');
});

test('localized text adds UI6 resources without replacing the base copy and supports removal',()=>{
  const ui=designer.createTitleUI(),base=ui.screens[0].nodes.find(node=>node.id==='title_text').text;
  const translated=designer.setTranslation(ui,'title','title_text','en','A new adventure');
  assert.equal(translated.version,6);
  assert.equal(translated.screens[0].nodes.find(node=>node.id==='title_text').text,base);
  assert.equal(layout.resolveText(translated.screens[0].nodes.find(node=>node.id==='title_text'),'en'),'A new adventure');
  assert.equal(ui.screens[0].nodes.find(node=>node.id==='title_text').translations,undefined,'translation drafts do not mutate their source');
  const removed=designer.removeTranslation(translated,'title','title_text','en');
  assert.equal(removed.screens[0].nodes.find(node=>node.id==='title_text').translations,undefined);
  assert.equal(removed.version,6,'removing the last translation does not silently downgrade UI format');
  assert.throws(()=>designer.setTranslation(ui,'title','title_text','EN-us','Play'),/언어 코드/);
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
