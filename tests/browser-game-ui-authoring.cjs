'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');
const fixture=JSON.parse(fs.readFileSync(path.join(__dirname,'../internal/studio/testdata/game-ui-v1.json'),'utf8'));
function tinyWAV(){
  const bytes=Buffer.alloc(52);bytes.write('RIFF',0);bytes.writeUInt32LE(44,4);bytes.write('WAVEfmt ',8);bytes.writeUInt32LE(16,16);bytes.writeUInt16LE(1,20);
  bytes.writeUInt16LE(1,22);bytes.writeUInt32LE(8000,24);bytes.writeUInt32LE(8000,28);bytes.writeUInt16LE(1,32);bytes.writeUInt16LE(8,34);
  bytes.write('data',36);bytes.writeUInt32LE(8,40);bytes.fill(128,44);return bytes.toString('base64');
}

async function main(){
  const {url}=JSON.parse(fs.readFileSync(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':'');
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[],projectWrites=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('request',request=>{if(request.url().endsWith('/api/project')&&request.method()==='PUT'){try{projectWrites.push(request.postDataJSON());}catch{}}});
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#prompt-help').click();
    await page.locator('#help-dialog[open]').waitFor();
    assert.equal(await page.locator('#help-dialog').getAttribute('aria-labelledby'),'help-title','the help dialog should expose its visible title to assistive technology');
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'help-game-ui-ai','the prompt help shortcut should focus the relevant Game UI AI guidance');
    const helpGuidance=await page.locator('#help-game-ui-ai + p').innerText();
    assert.match(helpGuidance,/descriptor/,'the contextual help should explain descriptor matching');
    assert.match(helpGuidance,/거절되면/,'the contextual help should explain a recovery step');
    const manual=await page.evaluate(async()=>await(await fetch('/manual.html')).text());
    assert.match(manual,/AI는 동적 맵·레코드의 직접 composite literal을 생성하지 않습니다/,'the manual should state the same AI literal limitation');
    assert.match(manual,/다른 collection 연산은 이 AI 경로에서 지원하지 않습니다/,'the manual should state the same unsupported AI operations');
    assert.match(manual,/범위·타입이 맞지 않으면 AI 요청을 거절/,'the manual should explain when the AI rejects an invalid request');
    assert.match(manual,/선택 언어와 명시 script에 맞춰 Text·Button의 쓰기 방향/,'the manual should explain locale-aware HTML text direction');
    await page.locator('#help-dialog [data-close]').click();
    await page.waitForFunction(()=>!document.querySelector('#help-dialog')?.open);
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'prompt-help','closing contextual help should return focus to its shortcut');
    await page.evaluate(async(fixture)=>{
      const current=await(await fetch('/api/project')).json();
      delete fixture.ui;fixture.version=12;
      const first=fixture.levels.find(level=>level.id==='a');
      const second=fixture.levels.find(level=>level.id==='b');
      const taskListSchema={version:1,root:{kind:'array',items:{kind:'string'}}};
      const numberListSchema={version:1,root:{kind:'array',items:{kind:'number'}}};
      const profileSchema={version:1,root:{kind:'record',fields:[{name:'label',type:{kind:'string'}},{name:'score',type:{kind:'number'}}]}};
      const scoreMapSchema={version:1,root:{kind:'map',values:{kind:'number'}}};
      const profileRowsSchema={version:1,root:{kind:'map',values:{kind:'array',items:profileSchema.root}}};
      let deepProfileSchemaRoot=profileSchema.root,deepProfileInitial={label:'깊은 프로필',score:17};
      for(let depth=0;depth<6;depth++){
        const key='depth'+depth;deepProfileSchemaRoot={kind:'map',values:deepProfileSchemaRoot};deepProfileInitial={[key]:deepProfileInitial};
      }
      const deepProfileSchema={version:1,root:deepProfileSchemaRoot};
      first.scene.logic.version=Math.max(first.scene.logic.version||1,8);
      second.scene.logic.version=Math.max(second.scene.logic.version||1,8);
      const actor=(id,name,render)=>({ ...structuredClone(first.scene.objects[0]),id,name,
        components:render?structuredClone(first.scene.objects[0].components):{} });
      const tree=(id,name,collision)=>{
        const value={ ...structuredClone(first.scene.objects[0]),id,name };
        if(collision)value.components={collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]}};
        else {delete value.components;value.type='tree';}
        return value;
      };
      first.scene.objects.push(actor('hero','첫 레벨 영웅',true),actor('onlyA','첫 레벨 전용 액터',true),actor('capabilityMismatch','기능 불일치 액터',true));
      first.scene.objects.push(tree('treeNoCollision','충돌 없는 트리',false),tree('treeWithCollider','충돌 트리',true));
      second.scene.objects.push(actor('hero','두 번째 레벨 영웅',true),actor('capabilityMismatch','기능 불일치 액터',false));
      second.scene.objects.push(tree('treeNoCollision','충돌 없는 트리',false),tree('treeWithCollider','충돌 트리',true));
      first.scene.logic.variables.push({id:'levelScore',name:'레벨 점수',scope:'level',type:'number',initial:3},{id:'onlyLevelA',name:'첫 레벨 한정 수치',scope:'level',type:'number',initial:5});
      second.scene.logic.variables.push({id:'levelScore',name:'레벨 점수',scope:'level',type:'number',initial:7});
      first.scene.logic.variables.push({id:'taskList',name:'공유 작업 목록',scope:'game',type:'array',typeSchema:taskListSchema,initial:['열쇠','지도']},{id:'scores',name:'공유 점수 맵',scope:'game',type:'map',typeSchema:scoreMapSchema,initial:{first:3}},{id:'profiles',name:'공유 프로필 표',scope:'game',type:'map',typeSchema:profileRowsSchema,initial:{active:[{label:'첫 레벨',score:3}]}},{id:'deepProfiles',name:'깊은 프로필 경로',scope:'game',type:'map',typeSchema:deepProfileSchema,initial:deepProfileInitial},{id:'profile',name:'레벨 프로필',scope:'level',type:'record',typeSchema:profileSchema,initial:{label:'첫 레벨',score:3}});
      second.scene.logic.variables.push({id:'taskList',name:'공유 작업 목록',scope:'game',type:'array',typeSchema:structuredClone(taskListSchema),initial:['수정']},{id:'scores',name:'공유 점수 맵',scope:'game',type:'map',typeSchema:structuredClone(scoreMapSchema),initial:{second:7}},{id:'profiles',name:'공유 프로필 표',scope:'game',type:'map',typeSchema:structuredClone(profileRowsSchema),initial:{active:[{label:'두 번째 레벨',score:7}]}},{id:'deepProfiles',name:'깊은 프로필 경로',scope:'game',type:'map',typeSchema:structuredClone(deepProfileSchema),initial:structuredClone(deepProfileInitial)},{id:'profile',name:'레벨 프로필',scope:'level',type:'record',typeSchema:structuredClone(profileSchema),initial:{label:'두 번째 레벨',score:7}});
      fixture.projectFunctions=[
        {id:'browserBonus',name:'보너스 계산',parameters:[{id:'amount',name:'보너스',type:'number'},{id:'enabled',name:'활성화',type:'boolean'},{id:'label',name:'설명',type:'string'}],locals:[],returnType:'number',actions:[{type:'return',value:{kind:'operation',op:'add',args:[{kind:'parameter',parameter:'amount'},2]}}]},
        {id:'browserNotice',name:'알림',parameters:[],locals:[],returnType:'void',actions:[{type:'message',text:'알림'}]},
        {id:'actorOnly',name:'액터 이름 조회',parameters:[{id:'target',name:'대상',type:'actor',requires:['render']}],locals:[],returnType:'string',actions:[{type:'return',value:{kind:'property',property:'actor.name',target:{kind:'parameter',parameter:'target'}}}]},
        {id:'collisionActorOnly',name:'충돌 액터 이름 조회',parameters:[{id:'target',name:'충돌 대상',type:'actor',requiresCollision:true}],locals:[],returnType:'string',actions:[{type:'return',value:{kind:'property',property:'actor.name',target:{kind:'parameter',parameter:'target'}}}]},
        {id:'browserTaskCount',name:'작업 개수',parameters:[{id:'items',name:'작업 목록',type:'array',typeSchema:taskListSchema}],locals:[],returnType:'number',actions:[{type:'return',value:{kind:'operation',op:'length',args:[{kind:'parameter',parameter:'items'}]}}]},
        {id:'browserLiteralOnly',name:'직접 복합 인자',parameters:[{id:'numbers',name:'수치 목록',type:'array',typeSchema:numberListSchema}],locals:[],returnType:'number',actions:[{type:'return',value:{kind:'operation',op:'length',args:[{kind:'parameter',parameter:'numbers'}]}}]},
        {id:'browserProfileNotice',name:'프로필 확인',parameters:[{id:'profile',name:'프로필',type:'record',typeSchema:profileSchema},{id:'scores',name:'점수',type:'map',typeSchema:scoreMapSchema},{id:'deepProfile',name:'깊은 프로필',type:'record',typeSchema:profileSchema}],locals:[],returnType:'void',actions:[{type:'return'}]},
      ];
      first.scene.logic.variables.push({id:'actionLabel',name:'행동 문구',scope:'game',type:'string',initial:'기본'},{id:'onlyA',name:'첫 레벨 전용 수치',scope:'game',type:'number',initial:4});
      second.scene.logic.variables.push({id:'coins',name:'보유 코인',scope:'game',type:'number',initial:0},{id:'canUse',name:'사용 가능',scope:'game',type:'boolean',initial:true},{id:'actionLabel',name:'행동 문구',scope:'game',type:'string',initial:'기본'});
      const commonSignals=[{name:'buttonNotice',type:'number'},{name:'buttonFlag',type:'boolean'},{name:'buttonText',type:'string'}];
      first.scene.logic.signals=[...(first.scene.logic.signals||[]),...commonSignals,{name:'onlyInFirst',type:'number'}];
      second.scene.logic.signals=[...(second.scene.logic.signals||[]),...commonSignals];
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:fixture,baseRevision:current.revision,replaceProject:true})});
      if(!response.ok)throw new Error('Could not seed the format-12 project: '+response.status+' '+await response.text());
    },fixture);
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.evaluate(()=>{
      const player=window.VibeGameUIPlayer,create=player.create.bind(player);
      window.__gameUIPreviewActionDispatches=0;
      player.create=(...args)=>{
        const renderer=create(...args),render=renderer.render.bind(renderer);
        renderer.render=(frame,send)=>render(frame,(...command)=>{
          window.__gameUIPreviewActionDispatches++;
          return typeof send==='function'?send(...command):undefined;
        });
        return renderer;
      };
    });
    await page.locator('#project-menu-button').click();
    assert.equal(await page.locator('[data-action="game-ui"]').evaluate(button=>button.hidden),false,'Game UI authoring should be available for a project with levels');
    await page.locator('#project-menu-button').focus();
    await page.locator('[data-action="game-ui"]').evaluate(button=>button.click());
    await page.locator('#game-ui-dialog[open]').waitFor();
    await page.locator('#game-ui-preview [data-ui-node="new_game"]').waitFor({timeout:5000});
    const previewSemantics=await page.locator('#game-ui-preview .vibe-game-ui').evaluate(stage=>({role:stage.getAttribute('role'),modal:stage.getAttribute('aria-modal'),label:stage.getAttribute('aria-label')}));
    assert.equal(previewSemantics.role,'region','the preview does not nest a modal dialog inside the Browser Studio editor dialog');
    assert.equal(previewSemantics.modal,null,'the Browser Studio editor dialog owns modal semantics');
    assert.equal(previewSemantics.label,'게임 UI 요소 미리보기. Tab으로 요소를 탐색하고 Enter 또는 Space로 편집 대상을 선택합니다.','the preview is labeled as a nonmodal keyboard-selectable Game UI region');
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>!document.querySelector('#game-ui-dialog')?.open&&!document.querySelector('#game-ui-preview .vibe-game-ui'),null,{timeout:3000});
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'project-menu-button','closing a modal preview restores focus to the Browser Studio editor opener');
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu-button').focus();
    await page.locator('[data-action="game-ui"]').evaluate(button=>button.click());
    await page.locator('#game-ui-dialog[open]').waitFor();
    await page.locator('#game-ui-node').selectOption('title_text');
    const rootPreviewSemantics=await page.locator('#game-ui-preview [data-ui-node="root"]').evaluate(element=>({role:element.getAttribute('role'),name:element.getAttribute('aria-label'),current:element.getAttribute('aria-current')}));
    assert.deepEqual(rootPreviewSemantics,{role:'button',name:'편집 요소 선택: 화면 배경 (컨테이너)',current:null},'a flat container preview should expose its keyboard selection action as a button');
    await page.locator('#game-ui-dialog [data-close].icon-button').focus();
    let keyboardPreviewTarget='';
    for(let step=0;step<20&&keyboardPreviewTarget!=='new_game';step++){
      await page.keyboard.press('Tab');
      keyboardPreviewTarget=await page.evaluate(()=>document.activeElement?.dataset?.uiNode||'');
    }
    assert.equal(keyboardPreviewTarget,'new_game','Tab from the editor close control should reach every preview element in document order');
    const previewButtonSemantics=await page.locator('#game-ui-preview [data-ui-node="new_game"]').evaluate(button=>({role:button.getAttribute('role'),name:button.getAttribute('aria-label'),pressed:button.getAttribute('aria-pressed'),keyshortcuts:button.getAttribute('aria-keyshortcuts')}));
    assert.deepEqual(previewButtonSemantics,{role:'button',name:'편집 요소 선택: 새 게임 버튼 (버튼)',pressed:'false',keyshortcuts:'Enter Space'},'a preview button should identify the editor selection action rather than execute its authored game action');
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('#game-ui-node').inputValue(),'new_game','Enter in the keyboard preview should select its node in the property editor');
    assert.equal(await page.locator('#game-ui-preview [data-ui-node="new_game"]').getAttribute('aria-pressed'),'true','the selected preview node should be announced as pressed');
    assert.equal(await page.evaluate(()=>document.activeElement?.dataset?.uiNode),'new_game','selecting from the preview should retain keyboard focus');
    await page.keyboard.press('Tab');
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'game-ui-screen-name','Tab should continue from the preview into the matching property controls');
    await page.keyboard.press('Shift+Tab');
    assert.equal(await page.evaluate(()=>document.activeElement?.dataset?.uiNode),'new_game','Shift+Tab should return from the property controls to the selected preview node');
    await page.keyboard.press('Tab');
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'game-ui-screen-name','Tab should move forward from the selected preview node back into the property controls');
    await page.locator('#game-ui-node').selectOption('title_text');
    const titlePreviewSemantics=await page.locator('#game-ui-preview [data-ui-node="title_text"]').evaluate(element=>({role:element.getAttribute('role'),name:element.getAttribute('aria-label'),pressed:element.getAttribute('aria-pressed')}));
    assert.deepEqual(titlePreviewSemantics,{role:'button',name:'편집 요소 선택: 게임 제목 (텍스트)',pressed:'true'},'the element list and preview selection should stay synchronized');
    await page.locator('#game-ui-preview [data-ui-node="title_text"]').focus();
    await page.keyboard.press(' ');
    assert.equal(await page.locator('#game-ui-node').inputValue(),'title_text','Space should select non-button preview elements without invoking game behavior');
    assert.equal(await page.locator('#game-ui-preview [data-ui-node="new_game"]').getAttribute('aria-pressed'),'false','keyboard selection should clear the previous preview selection');
    await page.locator('#game-ui-preview [data-ui-node="new_game"]').click();
    assert.equal(await page.locator('#game-ui-node').inputValue(),'new_game','pointer selection should use the same editor selection path');
    assert.equal(await page.locator('#game-ui-preview [data-ui-node="new_game"]').getAttribute('aria-pressed'),'true','pointer selection should update the accessible preview state');
    assert.equal(await page.evaluate(()=>document.activeElement?.dataset?.uiNode),'new_game','pointer selection should move keyboard focus to the selected preview node');
    await page.keyboard.press('Tab');
    assert.equal(await page.evaluate(()=>document.activeElement?.id),'game-ui-screen-name','Tab should continue from the pointer-selected preview node into the property controls');
    const enabledControl=page.locator('#game-ui-node-fields label').filter({hasText:'활성'}).locator('input[type="checkbox"]');
    await enabledControl.uncheck();
    const disabledPreviewSemantics=await page.locator('#game-ui-preview [data-ui-node="new_game"]').evaluate(button=>({disabled:button.disabled,ariaDisabled:button.getAttribute('aria-disabled'),tabIndex:button.tabIndex,role:button.getAttribute('role')}));
    assert.deepEqual(disabledPreviewSemantics,{disabled:false,ariaDisabled:'true',tabIndex:0,role:'button'},'a disabled authored action stays focusable and is announced as disabled in the editor preview');
    await page.locator('#game-ui-dialog [data-close].icon-button').focus();
    let disabledKeyboardTarget='';
    for(let step=0;step<20&&disabledKeyboardTarget!=='new_game';step++){
      await page.keyboard.press('Tab');
      disabledKeyboardTarget=await page.evaluate(()=>document.activeElement?.dataset?.uiNode||'');
    }
    assert.equal(disabledKeyboardTarget,'new_game','Tab should reach a disabled authored button so it remains selectable for editing');
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('#game-ui-node').inputValue(),'new_game','Enter on a disabled preview button selects the node in the editor');
    assert.equal(await page.evaluate(()=>window.__gameUIPreviewActionDispatches),0,'authoring selection never dispatches a disabled button’s game action');
    await page.locator('#game-ui-node-fields label').filter({hasText:'활성'}).locator('input[type="checkbox"]').check();
    await page.locator('#game-ui-node').selectOption('new_game');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select option[value="variable:emit"]').count(),0,'an all-level screen must not offer a level signal action');
    await page.locator('#game-ui-screen-name').fill('새 타이틀');
    await page.locator('#game-ui-screen-name').dispatchEvent('change');
    await page.locator('#game-ui-node').selectOption('title_text');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).fill('모험의 시작');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).dispatchEvent('change');
    await page.locator('#game-ui-import-image').click();
    await page.locator('#game-ui-image-file').setInputFiles({name:'invalid.png',mimeType:'image/png',buffer:Buffer.from('not a PNG')});
    await page.locator('#game-ui-error').waitFor({state:'visible',timeout:5000});
    await page.locator('#game-ui-image-file').setInputFiles({name:'logo.png',mimeType:'image/png',buffer:Buffer.from(fixture.ui.images[0].png,'base64')});
    await page.waitForFunction(()=>document.querySelector('#game-ui-new-node-type').value==='image',null,{timeout:5000});
    await page.locator('#game-ui-add-node').click();
    await page.locator('#game-ui-preview [data-ui-type="image"] img').waitFor({timeout:5000});
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.version===13&&project.game.ui?.screens[0]?.name==='새 타이틀'
        &&project.game.ui.screens[0].nodes.find(node=>node.id==='title_text')?.text==='모험의 시작'
        &&project.game.ui.screens[0].nodes.find(node=>node.id==='new_game')?.onClick?.intent==='newGame'
        &&project.game.ui.images?.some(image=>image.name==='logo')
        &&project.game.ui.screens[0].nodes.some(node=>node.type==='image');
    },null,{timeout:15000});
    await page.locator('#undo').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.version===12&&!Object.hasOwn(project.game,'ui');
    },null,{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.version===13&&project.game.ui?.screens[0]?.name==='새 타이틀';
    },null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state')?.lastElementChild?.textContent==='자동 저장됨',null,{timeout:15000});

    await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json(),game=current.game;
      for(const level of game.levels){level.scene.logic.version=8;level.scene.logic.variables.push({id:'longQuestLog',name:'긴 퀘스트 목록',scope:'game',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'string'}}},initial:Array.from({length:10},(_,index)=>'기록 '+index)});}
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed the long-list variable: '+response.status+' '+await response.text());
    });
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-new-node-type').selectOption('text');
    await page.evaluate(()=>{
      const create=window.createImageBitmap.bind(window);
      window.__oldImportDone=false;
      window.createImageBitmap=file=>new Promise((resolve,reject)=>{
        window.__releaseOldImport=()=>create(file).then(bitmap=>{window.__oldImportDone=true;resolve(bitmap);},reject);
      });
    });
    await page.locator('#game-ui-import-image').click();
    await page.locator('#game-ui-image-file').setInputFiles({name:'late.png',mimeType:'image/png',buffer:Buffer.from(fixture.ui.images[0].png,'base64')});
    await page.waitForFunction(()=>typeof window.__releaseOldImport==='function',null,{timeout:5000});
    assert.equal(await page.locator('#game-ui-apply').isDisabled(),true,'apply must wait for asynchronous PNG decoding');
    await page.locator('#game-ui-dialog [data-close]').first().click();
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').waitFor({state:'visible'});
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-preview [data-ui-node="new_game"]').waitFor({timeout:5000});
    await page.evaluate(()=>window.__releaseOldImport());
    await page.waitForFunction(()=>window.__oldImportDone===true,null,{timeout:5000});
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert.equal(await page.locator('#game-ui-new-node-type').inputValue(),'text','a late import must not mutate a reopened editor draft');
    assert.equal(await page.locator('#game-ui-error').isVisible(),false,'a late import must not report into the reopened editor');
    await page.locator('#game-ui-dialog [data-close]').first().click();

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-new-role').selectOption('pause');
    await page.locator('#game-ui-add-screen').click();
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).fill('계속하기');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).dispatchEvent('change');
    await page.locator('#game-ui-node-fields select').last().selectOption('intent:resume');
    await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json();
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not simulate an external project save: '+response.status);
    });
    await page.locator('#game-ui-apply').click();
    await page.locator('#game-ui-error').waitFor({state:'visible',timeout:5000});
    assert.match(await page.locator('#game-ui-error').textContent(),/다른 창/,'a stale project revision should explain the conflict');
    assert.equal(await page.locator('#game-ui-dialog').evaluate(dialog=>dialog.open),true,'the failed save should leave the draft open');
    assert.equal(await page.locator('#game-ui-screen-name').inputValue(),'새 화면','the screen draft should survive a save conflict');
    assert.equal(await page.locator('#game-ui-node-fields input[type="text"]').nth(1).inputValue(),'계속하기','the edited button should survive a save conflict');
    assert.equal(await page.locator('#game-ui-node-fields select').last().inputValue(),'intent:resume','the selected button action should survive a save conflict');
    await page.locator('#game-ui-dialog [data-close]').first().click();
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-new-role').selectOption('pause');
    await page.locator('#game-ui-add-screen').click();
    const pauseID=await page.locator('#game-ui-screen').inputValue();
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).fill('계속하기');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).dispatchEvent('change');
    await page.locator('#game-ui-node-fields select').last().selectOption('intent:resume');
    await page.locator('#game-ui-new-role').selectOption('hud');
    await page.locator('#game-ui-add-screen').click();
    const hudID=await page.locator('#game-ui-screen').inputValue();
    await page.locator('#game-ui-screen-levels').selectOption(['a','b']);
    await page.locator('#game-ui-new-node-type').selectOption('text');
    await page.locator('#game-ui-add-node').click();
    const scoreNodeID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'텍스트'}).locator('input[type="text"]').fill('점수');
    await page.locator('#game-ui-node-fields label').filter({hasText:'문구 변수'}).locator('select').selectOption('game:coins');
    assert.equal((await page.locator('#game-ui-preview [data-ui-node="'+scoreNodeID+'"]').textContent()).trim(),'0','the text preview should use a bound variable fallback');
    await page.locator('#game-ui-new-node-type').selectOption('text');
    await page.locator('#game-ui-add-node').click();
    const questNodeID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'텍스트'}).locator('input[type="text"]').fill('퀘스트 기록');
    const questBinding=page.locator('#game-ui-node-fields label').filter({hasText:'문구 변수'}).locator('select');
    assert.ok((await questBinding.locator('option').allTextContents()).some(label=>label.includes('긴 퀘스트 목록')),'a valid project string list longer than the UI display budget remains bindable');
    const declinedPrompt=page.waitForEvent('dialog');
    const declineSelection=questBinding.selectOption('game:longQuestLog');
    const declineDialog=await declinedPrompt;
    assert.equal(declineDialog.type(),'confirm','string-list bindings should explain the UI3 promotion');
    await declineDialog.dismiss();
    await declineSelection;
    assert.equal(await questBinding.inputValue(),'','declining UI3 promotion should preserve the unbound draft');
    const acceptedPrompt=page.waitForEvent('dialog');
    const acceptSelection=questBinding.selectOption('game:longQuestLog');
    const acceptDialog=await acceptedPrompt;
    await acceptDialog.accept();
    await acceptSelection;
    const questFallback=page.locator('#game-ui-node-fields label').filter({hasText:'문구 fallback'}).locator('textarea');
    assert.equal(await questFallback.inputValue(),'','a source list longer than the UI limit should start with a safe editable fallback');
    const emojiFallback=Array(8).fill('🙂'.repeat(120)).join('\n');
    assert.equal(Array.from(emojiFallback).length,967,'the fallback should stay inside the Unicode-scalar budget');
    assert.ok(emojiFallback.length>1024&&emojiFallback.length<=2048,'supplementary characters should fit the textarea’s UTF-16 limit');
    assert.equal(await questFallback.getAttribute('maxlength'),'2048','the textarea should allow the UTF-16 expansion of the scalar budget');
    await questFallback.fill(emojiFallback);
    await questFallback.dispatchEvent('change');
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    const addCoinsButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').selectOption('variable:add');
    const actionVariable=page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수'}).locator('select');
    await actionVariable.selectOption('game:coins');
    const actionValue=page.locator('#game-ui-node-fields label').filter({hasText:'더할 값'}).locator('input[type="number"]');
    await actionValue.fill('2');await actionValue.dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('set');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수'}).nth(1).locator('select').selectOption('game:coins');
    const secondActionValue=page.locator('#game-ui-node-fields label').filter({hasText:'설정 값'}).locator('input[type="number"]');
    await secondActionValue.fill('5');await secondActionValue.dispatchEvent('change');
    await page.getByRole('button',{name:'동작 1 아래로'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('toggle');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    await page.getByRole('button',{name:'동작 3 삭제'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('emit');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:/^신호/}).locator('select').selectOption('buttonNotice');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:/^신호/}).locator('select option[value="onlyInFirst"]').count(),0,'a signal missing from one applied level must not be selectable');
    const signalPayload=page.locator('#game-ui-node-fields label').filter({hasText:'전달 값'}).locator('input[type="number"]');
    await signalPayload.fill('3');await signalPayload.dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('emit');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:/^신호/}).nth(1).locator('select').selectOption('buttonFlag');
    await page.locator('#game-ui-node-fields label').filter({hasText:'전달 값'}).nth(1).locator('input[type="checkbox"]').check();
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('emit');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:/^신호/}).nth(2).locator('select').selectOption('buttonText');
    const stringSignalPayload=page.locator('#game-ui-node-fields label').filter({hasText:'전달 값'}).nth(2).locator('input[type="text"]');
    await stringSignalPayload.fill('완료');await stringSignalPayload.dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('call');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    const functionAction=page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).locator('select').nth(0);
    assert.equal(await functionAction.locator('option[value="actorOnly"]').count(),1,'project functions with resolvable actor arguments should be offered in an explicit level scope');
    assert.equal(await functionAction.locator('option[value="collisionActorOnly"]').count(),1,'project functions with at least one collision-capable actor should be offered');
    await functionAction.selectOption('collisionActorOnly');
    const collisionActorSelect=page.locator('#game-ui-node-fields label').filter({hasText:'액터 · 충돌 대상'}).locator('select');
    assert.deepEqual(await collisionActorSelect.locator('option').evaluateAll(options=>options.map(option=>option.value)),['treeWithCollider'],'requiresCollision must exclude a legacy body-profile actor without a collision component');
    assert.equal(await collisionActorSelect.inputValue(),'treeWithCollider','a new collision-requiring function call should select a valid actor');
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('call');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    const scalarFunctionAction=page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).locator('select').nth(1);
    await scalarFunctionAction.selectOption('browserBonus');
    for(const [parameter,variable] of [['보너스','game:coins'],['활성화','game:canUse'],['설명','game:actionLabel']]){
      const source=page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · '+parameter}).locator('select');
      assert.equal(await source.locator('option[value="variable"]').count(),1,'same-type game variables must be available for '+parameter);
      await source.selectOption('variable');
      const variableControl=page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · '+parameter}).locator('select');
      assert.equal(await variableControl.locator('option[value="game:canUse"]').count(),parameter==='활성화'?1:0,'boolean variables must only appear for boolean parameters');
      assert.equal(await variableControl.locator('option[value="game:coins"]').count(),parameter==='보너스'?1:0,'number variables must only appear for number parameters');
      assert.equal(await variableControl.locator('option[value="game:onlyA"]').count(),0,'variables absent from one applied level must not be offered');
      assert.equal(await variableControl.locator('option[value="game:actionLabel"]').count(),parameter==='설명'?1:0,'string variables must only appear for string parameters');
      await variableControl.selectOption(variable);
    }
    await page.locator('#game-ui-node-fields label').filter({hasText:'반환값 저장'}).locator('select').nth(1).selectOption('game:coins');
    await page.locator('#game-ui-node-fields label').filter({hasText:'추가할 행동'}).locator('select').selectOption('call');
    await page.locator('#game-ui-node-fields button').filter({hasText:'행동 추가'}).click();
    const voidFunction=page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).nth(2).locator('select');
    await voidFunction.selectOption('browserNotice');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'반환값 저장'}).count(),2,'void project functions must not add a return destination');
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    const toggleButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').selectOption('variable:toggle');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수'}).locator('select').selectOption('game:canUse');
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    const setButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').selectOption('variable:set');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수'}).locator('select').selectOption('game:canUse');
    await page.locator('#game-ui-node-fields label').filter({hasText:'설정 값'}).locator('input[type="checkbox"]').uncheck();
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    const setStringButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').selectOption('variable:set');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수'}).locator('select').selectOption('game:actionLabel');
    await page.locator('#game-ui-node-fields label').filter({hasText:'설정 값'}).locator('input[type="text"]').fill('선택됨');
    await page.locator('#game-ui-node-fields label').filter({hasText:'설정 값'}).locator('input[type="text"]').dispatchEvent('change');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'실행 범위'}).locator('p').textContent(),
      '저장 후 HTML 게임에서 실행됩니다. WAV 효과음은 버튼을 누를 때 effects 버스로 한 번 재생하며, 반복·음악 버스·전체 정지는 지원하지 않습니다. 신호는 화면의 적용 레벨에 같은 이름·타입으로 선언되어야 합니다. 프로젝트 함수 인자는 직접 값, 같은 타입 game 변수, 화면에 명시된 모든 레벨에서 같은 ID·타입으로 선언된 level 변수, 동일 descriptor의 복합 game/명시적 level 변수 또는 boolean·number·string 수식으로 만들 수 있습니다. levels를 비워 모든 레벨에 적용하면 level 변수를 사용할 수 없습니다. 수식은 적용 레벨에 공통 선언된 game 변수와, 명시된 levels에 공통 선언된 level 변수, 기본 연산 및 모든 적용 레벨에 공통으로 있는 액터의 속성 읽기를 사용합니다. actor 인자는 화면의 모든 적용 레벨에 존재하고 요구 기능을 갖춘 액터로 지정합니다. 반환값은 같은 타입 game 변수에 저장하거나 버릴 수 있습니다. 지원하지 않는 기존 수식은 보존하고 편집을 잠시 닫습니다. 실제 버튼 동작은 저장 전에 프로젝트의 행동 규칙으로 검증하며 제작 미리보기는 실행하지 않습니다.');
    await page.locator('#game-ui-new-node-type').selectOption('button');
    await page.locator('#game-ui-add-node').click();
    const pauseButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).fill('일시 정지 메뉴');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).dispatchEvent('change');
    await page.locator('#game-ui-node-fields select').last().selectOption('screen:'+pauseID);
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({pauseID,hudID,pauseButtonID,scoreNodeID,questNodeID,addCoinsButtonID,toggleButtonID,setButtonID,setStringButtonID})=>{
      const project=await(await fetch('/api/project')).json(),ui=project.game.ui,pause=ui?.screens.find(item=>item.id===pauseID),hud=ui?.screens.find(item=>item.id===hudID);
      const sequence=hud?.nodes.find(node=>node.id===addCoinsButtonID)?.onClick?.actions;
      const actionSequenceValid=sequence?.length===8
        &&sequence[0].type==='set'&&sequence[0].variable==='game:coins'&&sequence[0].value===5
        &&sequence[1].type==='add'&&sequence[1].variable==='game:coins'&&sequence[1].value===2
        &&sequence[2].type==='emit'&&sequence[2].name==='buttonNotice'&&sequence[2].payload===3
        &&sequence[3].type==='emit'&&sequence[3].name==='buttonFlag'&&sequence[3].payload===true
        &&sequence[4].type==='emit'&&sequence[4].name==='buttonText'&&sequence[4].payload==='완료'
        &&sequence[5].type==='call'&&sequence[5].scope==='project'&&sequence[5].function==='collisionActorOnly'
        &&sequence[5].arguments?.length===1&&sequence[5].arguments[0].parameter==='target'
        &&sequence[5].arguments[0].value?.kind==='actor'&&sequence[5].arguments[0].value.actor==='treeWithCollider'
        &&sequence[6].type==='call'&&sequence[6].scope==='project'&&sequence[6].function==='browserBonus'
        &&sequence[6].arguments?.length===3&&sequence[6].arguments[0].parameter==='amount'
        &&sequence[6].arguments[0].value?.kind==='variable'&&sequence[6].arguments[0].value.variable==='game:coins'
        &&sequence[6].arguments[1].parameter==='enabled'&&sequence[6].arguments[1].value?.kind==='variable'
        &&sequence[6].arguments[1].value.variable==='game:canUse'&&sequence[6].arguments[2].parameter==='label'
        &&sequence[6].arguments[2].value?.kind==='variable'&&sequence[6].arguments[2].value.variable==='game:actionLabel'
        &&sequence[6].result==='game:coins'&&sequence[7].type==='call'&&sequence[7].scope==='project'
        &&sequence[7].function==='browserNotice'&&!Object.hasOwn(sequence[7],'result');
      return Boolean(project.game.version===13&&ui?.version===4&&pause&&pause.role==='pause'&&pause.modal
        &&pause.nodes.some(node=>node.type==='button'&&node.text==='계속하기'&&node.onClick?.intent==='resume')
        &&hud&&hud.nodes.some(node=>node.id===scoreNodeID&&node.type==='text'&&node.text==='점수'&&node.bindings?.text?.variable==='game:coins'&&node.bindings?.text?.type==='number'&&node.bindings?.text?.fallback===0)
        &&hud&&hud.nodes.some(node=>node.id===questNodeID&&node.type==='text'&&node.bindings?.text?.variable==='game:longQuestLog'&&node.bindings?.text?.type==='stringList'&&node.bindings?.text?.fallback?.length===8&&node.bindings?.text?.fallback.every(line=>Array.from(line).length===120))
        &&hud&&hud.nodes.some(node=>node.id===pauseButtonID&&node.type==='button'&&node.text==='일시 정지 메뉴'&&node.onClick?.kind==='screen'&&node.onClick?.screenId===pauseID)
        &&hud&&hud.levels?.length===2&&hud.levels.includes('a')&&hud.levels.includes('b')
        &&hud&&hud.nodes.some(node=>node.id===addCoinsButtonID&&node.type==='button'&&node.onClick?.kind==='actions'&&actionSequenceValid)
        &&hud&&hud.nodes.some(node=>node.id===toggleButtonID&&node.type==='button'&&node.onClick?.kind==='actions'&&node.onClick.actions?.length===1&&node.onClick.actions[0].type==='toggle'&&node.onClick.actions[0].variable==='game:canUse')
        &&hud&&hud.nodes.some(node=>node.id===setButtonID&&node.type==='button'&&node.onClick?.kind==='actions'&&node.onClick.actions?.length===1&&node.onClick.actions[0].type==='set'&&node.onClick.actions[0].variable==='game:canUse'&&node.onClick.actions[0].value===false)
        &&hud&&hud.nodes.some(node=>node.id===setStringButtonID&&node.type==='button'&&node.onClick?.kind==='actions'&&node.onClick.actions?.length===1&&node.onClick.actions[0].type==='set'&&node.onClick.actions[0].variable==='game:actionLabel'&&node.onClick.actions[0].value==='선택됨')
        &&project.projectFunctions?.length===6&&project.projectFunctions.some(fn=>fn.id==='browserBonus'&&fn.parameters?.length===3&&fn.actions?.[0]?.value?.args?.[0]?.parameter==='amount')&&project.projectFunctions.some(fn=>fn.id==='browserNotice'&&fn.returnType==='void')&&project.projectFunctions.some(fn=>fn.id==='actorOnly'&&fn.parameters?.[0]?.type==='actor')&&project.projectFunctions.some(fn=>fn.id==='collisionActorOnly'&&fn.parameters?.[0]?.requiresCollision===true)&&project.projectFunctions.some(fn=>fn.id==='browserTaskCount'&&fn.parameters?.[0]?.typeSchema?.root?.kind==='array')&&project.projectFunctions.some(fn=>fn.id==='browserProfileNotice'&&fn.parameters?.[0]?.typeSchema?.root?.kind==='record'));
    },{pauseID,hudID,pauseButtonID,scoreNodeID,questNodeID,addCoinsButtonID,toggleButtonID,setButtonID,setStringButtonID},{timeout:15000});
    await page.evaluate(async({hudID,toggleButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===toggleButtonID);
      button.onClick={kind:'actions',actions:[{type:'emit',name:'buttonNotice',payload:{kind:'operation',op:'add',args:[{kind:'variable',variable:'game:coins'},1]}}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed an unsupported existing signal expression: '+response.status+' '+await response.text());
    },{hudID,toggleButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','unsupported signal expressions outside the action editor must remain untouched');
    await page.locator('#game-ui-screen-name').fill('HUD 기존 행동 보존');
    await page.locator('#game-ui-screen-name').dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),button=hud?.nodes.find(item=>item.id===toggleButtonID);
      const payload=button?.onClick?.actions?.[0]?.payload;
      return hud?.name==='HUD 기존 행동 보존'&&hud?.levels?.length===2&&button?.onClick?.kind==='actions'&&button.onClick.actions?.length===1&&button.onClick.actions[0].type==='emit'&&button.onClick.actions[0].name==='buttonNotice'&&payload?.kind==='operation'&&payload.op==='add'&&payload.args?.[0]?.kind==='variable'&&payload.args[0].variable==='game:coins';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.evaluate(async({hudID,setButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===setButtonID);
      button.onClick={kind:'actions',actions:[{type:'call',scope:'project',function:'browserBonus',arguments:[{parameter:'amount',value:{kind:'variable',variable:'game:coins'}},{parameter:'enabled',value:true},{parameter:'label',value:'보존'}],result:'game:coins'}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed a supported existing function variable argument: '+response.status+' '+await response.text());
    },{hudID,setButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','same-type function variable arguments must be editable');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 보너스'}).locator('select').inputValue(),'variable');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 보너스'}).locator('select').inputValue(),'game:coins');
    await page.locator('#game-ui-screen-name').fill('HUD 기존 함수 보존');
    await page.locator('#game-ui-screen-name').dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),button=hud?.nodes.find(item=>item.id===setButtonID),action=button?.onClick?.actions?.[0];
      return hud?.name==='HUD 기존 함수 보존'&&action?.type==='call'&&action.scope==='project'&&action.function==='browserBonus'&&action.arguments?.length===3&&action.arguments[0].value?.kind==='variable'&&action.arguments[0].value.variable==='game:coins'&&action.arguments[1].value===true&&action.arguments[2].value==='보존'&&action.result==='game:coins';
    },{hudID,setButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 보너스'}).locator('select').selectOption('expression');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 연산 · 보너스'}).locator('select').selectOption('multiply');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 보너스 · 피연산자 1'}).locator('select').selectOption('expression');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 연산 · 보너스 · 피연산자 1'}).locator('select').selectOption('add');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 보너스 · 피연산자 1 · 피연산자 1'}).locator('select').selectOption('variable');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 보너스 · 피연산자 1 · 피연산자 1'}).locator('select').selectOption('game:coins');
    const nestedRight=page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 보너스 · 피연산자 1 · 피연산자 2'}).locator('input[type="number"]');
    await nestedRight.fill('1');await nestedRight.dispatchEvent('change');
    const outerRight=page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 보너스 · 피연산자 2'}).locator('input[type="number"]');
    await outerRight.fill('2');await outerRight.dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 활성화'}).locator('select').selectOption('expression');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 연산 · 활성화'}).locator('select').selectOption('eq');
    await page.locator('#game-ui-node-fields label').filter({hasText:'비교 타입 · 활성화'}).locator('select').selectOption('boolean');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 활성화 · 피연산자 1'}).locator('select').selectOption('variable');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 활성화 · 피연산자 1'}).locator('select').selectOption('game:canUse');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 활성화 · 피연산자 1'}).locator('select').selectOption('property');
    const booleanProperty=page.locator('#game-ui-node-fields label').filter({hasText:'액터 속성 · 활성화 · 피연산자 1'}).locator('select');
    assert.equal(await booleanProperty.locator('option[value="actor.exists"]').count(),0,'lifecycle-only actor.exists must not be offered to static Game UI actions');
    assert.equal(await booleanProperty.locator('option[value="actor.active"]').count(),0,'lifecycle-only actor.active must not be offered to static Game UI actions');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 활성화 · 피연산자 1'}).locator('select').selectOption('variable');
    await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 활성화 · 피연산자 1'}).locator('select').selectOption('game:canUse');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 활성화 · 피연산자 2'}).locator('input[type="checkbox"]').check();
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 설명'}).locator('select').selectOption('expression');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 설명 · 피연산자 1'}).locator('select').selectOption('property');
    const nameProperty=page.locator('#game-ui-node-fields label').filter({hasText:'액터 속성 · 설명 · 피연산자 1'}).locator('select');
    assert.equal(await nameProperty.locator('option[value="actor.name"]').count(),1,'a string actor property must be offered to a string expression operand');
    await nameProperty.selectOption('actor.name');
    const propertyActor=page.locator('#game-ui-node-fields label').filter({hasText:'속성 대상 · 설명 · 피연산자 1'}).locator('select');
    assert.equal(await propertyActor.locator('option[value="hero"]').count(),1,'property targets must be common actors across every explicitly selected level');
    await propertyActor.selectOption('hero');
    const expressionSuffix=page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 설명 · 피연산자 2'}).locator('input[type="text"]');
    await expressionSuffix.fill('!');await expressionSuffix.dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0],args=action?.arguments||[];
      const amount=args[0]?.value,enabled=args[1]?.value,label=args[2]?.value;
      return amount?.op==='multiply'&&amount.args?.[0]?.op==='add'&&amount.args[0].args?.[0]?.kind==='variable'&&amount.args[0].args[0].variable==='game:coins'&&amount.args[0].args[1]===1&&amount.args[1]===2
        &&enabled?.op==='eq'&&enabled.args?.[0]?.kind==='variable'&&enabled.args[0].variable==='game:canUse'&&enabled.args?.[1]===true
        &&label?.op==='concat'&&label.args?.[0]?.kind==='property'&&label.args[0].property==='actor.name'&&label.args[0].target?.kind==='actor'&&label.args[0].target.actor==='hero'&&label.args?.[1]==='!'&&action.result==='game:coins';
    },{hudID,setButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    const projectFunctionSelect=page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).locator('select');
    assert.equal(await projectFunctionSelect.locator('option[value="browserLiteralOnly"]').count(),1,'a composite parameter should be callable with a literal even when there is no matching variable');
    await projectFunctionSelect.selectOption('browserLiteralOnly');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 수치 목록'}).locator('select').inputValue(),'literal','composite parameters without a matching variable should default to a literal editor');
    await page.locator('#game-ui-node-fields button').filter({hasText:'배열 항목 추가 · 수치 목록'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 수치 목록 · 항목 1'}).locator('input[type="number"]').fill('4');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 수치 목록 · 항목 1'}).locator('input[type="number"]').dispatchEvent('change');
    await page.locator('#game-ui-node-fields button').filter({hasText:'배열 항목 추가 · 수치 목록'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 수치 목록 · 항목 2'}).locator('input[type="number"]').fill('5');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 수치 목록 · 항목 2'}).locator('input[type="number"]').dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    try { await page.locator('#game-ui-dialog[open]').waitFor({state:'hidden',timeout:3000}); }
    catch(error) {
      const details=await page.evaluate(async({hudID,setButtonID})=>({error:document.querySelector('#game-ui-error')?.innerText,project:(await(await fetch('/api/project')).json()).game.ui?.screens.find(item=>item.id===hudID)?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0]}),{hudID,setButtonID});
      throw new Error('Game UI literal apply left the dialog open: '+JSON.stringify(details)+'; '+error.message);
    }
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),action=project.game.ui?.screens.find(item=>item.id===hudID)?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0];
      return action?.function==='browserLiteralOnly'&&JSON.stringify(action.arguments?.[0]?.value)===JSON.stringify({kind:'literal',value:[4,5]})&&action.result==='game:coins';
    },{hudID,setButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    await page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).locator('select').selectOption('browserTaskCount');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 작업 목록'}).locator('select').inputValue(),'variable','an array parameter should default to a matching composite variable');
    const taskVariable=page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 작업 목록'}).locator('select');
    assert.equal(await taskVariable.locator('option[value="game:taskList"]').count(),1,'same-descriptor composite game variables should be selectable');
    await taskVariable.selectOption('game:taskList');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 작업 목록'}).locator('select').selectOption('literal');
    for(const [index,item] of ['준비','탐색','완료'].entries()){
      await page.locator('#game-ui-node-fields button').filter({hasText:'배열 항목 추가 · 작업 목록'}).click();
      const entry=page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 작업 목록 · 항목 '+(index+1)}).locator('input');
      assert.ok(await entry.count(),`adding composite array item ${index+1} should render its editor; error=${await page.locator('#game-ui-error').innerText()} fields=${await page.locator('#game-ui-node-fields').innerText()}`);
      await entry.fill(item);await entry.dispatchEvent('change');
    }
    await page.locator('#game-ui-node-fields label').filter({hasText:'반환값 저장'}).locator('select').selectOption('game:coins');
    await page.locator('#game-ui-apply').click();
    await page.locator('#game-ui-dialog[open]').waitFor({state:'hidden'});
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),action=project.game.ui?.screens.find(item=>item.id===hudID)?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0];
      return action?.function==='browserTaskCount'&&JSON.stringify(action.arguments?.[0]?.value)===JSON.stringify({kind:'literal',value:['준비','탐색','완료']})&&action.result==='game:coins';
    },{hudID,setButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    await page.locator('#game-ui-node-fields label').filter({hasText:/^프로젝트 함수/}).locator('select').selectOption('browserProfileNotice');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 프로필'}).locator('select').inputValue(),'levelVariable','record parameters should use a descriptor-matched level variable');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'레벨 변수 · 프로필'}).locator('select').inputValue(),'level:profile');
    const profileMap=page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 점수'}).locator('select');
    assert.equal(await profileMap.locator('option[value="game:scores"]').count(),1,'same-descriptor game maps should be selectable for project function parameters');
    assert.equal(await profileMap.inputValue(),'game:scores');
    await page.locator('#game-ui-screen-levels').selectOption([]);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','all-level scope must preserve but lock a composite level argument');
    await page.locator('#game-ui-screen-levels').selectOption(['a','b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring explicit common levels should unlock the composite level argument');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 프로필'}).locator('select').selectOption('expression');
    const compositePath=page.locator('#game-ui-node-fields label').filter({hasText:'복합 결과 경로 · 프로필'}).locator('select');
    assert.equal(await compositePath.locator('option[value="game:profiles|map/array"]').count(),1,'nested map/array paths should be offered when their final descriptor matches the function parameter; labels='+JSON.stringify(await page.locator('#game-ui-node-fields label').evaluateAll(labels=>labels.map(label=>label.innerText)))+'; errors='+JSON.stringify(errors));
    await compositePath.selectOption('game:profiles|map/array');
    const keySource=page.locator('#game-ui-node-fields label').filter({hasText:'키 입력 · 프로필 · 1'}).locator('select');
    assert.equal(await keySource.locator('option[value="game:actionLabel"]').count(),1,'a common string variable should be available as a map key expression');
    await keySource.selectOption('game:actionLabel');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'키 문자열 변수 · 프로필 · 1'}).locator('select').inputValue(),'game:actionLabel');
    await page.locator('#game-ui-node-fields label').filter({hasText:'키 입력 · 프로필 · 1'}).locator('select').selectOption('literal');
    const profileKey=page.locator('#game-ui-node-fields label').filter({hasText:'맵 키 · 프로필 · 1'}).locator('input');
    await profileKey.fill('active');await profileKey.dispatchEvent('change');
    const indexSource=page.locator('#game-ui-node-fields label').filter({hasText:'인덱스 입력 · 프로필 · 2'}).locator('select');
    assert.equal(await indexSource.locator('option[value="game:coins"]').count(),1,'a common number variable should be available as an array index expression');
    await indexSource.selectOption('game:coins');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인덱스 숫자 변수 · 프로필 · 2'}).locator('select').inputValue(),'game:coins');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인덱스 입력 · 프로필 · 2'}).locator('select').selectOption('literal');
    const profileIndex=page.locator('#game-ui-node-fields label').filter({hasText:'배열 인덱스 · 프로필 · 2'}).locator('input[type="number"]');
    await profileIndex.fill('0');await profileIndex.dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 깊은 프로필'}).locator('select').selectOption('expression');
    const deepProfilePath=page.locator('#game-ui-node-fields label').filter({hasText:'복합 결과 경로 · 깊은 프로필'}).locator('select');
    assert.equal(await deepProfilePath.locator('option[value="game:deepProfiles|map/map/map/map/map/map"]').count(),1,'the maximum descriptor-depth map path with literal keys should be offered');
    await deepProfilePath.selectOption('game:deepProfiles|map/map/map/map/map/map');
    await page.locator('#game-ui-apply').click();
    await page.locator('#game-ui-dialog[open]').waitFor({state:'hidden'});
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0];
      const deep=action?.arguments?.[2]?.value;let steps=0,node=deep;while(node?.kind==='operation'&&node.op==='get'){steps++;node=node.args?.[0];}
      return hud?.levels?.length===2&&action?.function==='browserProfileNotice'&&action.arguments?.[0]?.value?.op==='get'&&action.arguments[0].value.args?.[0]?.op==='get'&&action.arguments[0].value.args[0].args?.[0]?.variable==='game:profiles'&&action.arguments[0].value.args[0].args?.[1]==='active'&&action.arguments[0].value.args?.[1]===0&&action.arguments?.[1]?.value?.kind==='variable'&&action.arguments[1].value.variable==='game:scores'&&steps===6&&node?.variable==='game:deepProfiles'&&!Object.hasOwn(action,'result');
    },{hudID,setButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(setButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 프로필'}).locator('select').inputValue(),'expression','a nested composite get result should reopen in the expression editor');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'복합 결과 경로 · 프로필'}).locator('select').inputValue(),'game:profiles|map/array','the exact nested source path should survive save and reopen');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 깊은 프로필'}).locator('select').inputValue(),'expression','a maximum-depth composite get should reopen in the expression editor');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'복합 결과 경로 · 깊은 프로필'}).locator('select').inputValue(),'game:deepProfiles|map/map/map/map/map/map','the maximum descriptor-depth path should remain selected');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 프로필'}).locator('select').selectOption('literal');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 프로필 · label'}).locator('input').fill('새 프로필');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 프로필 · label'}).locator('input').dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 프로필 · score'}).locator('input[type="number"]').fill('9');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 프로필 · score'}).locator('input[type="number"]').dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 점수'}).locator('select').selectOption('literal');
    await page.locator('#game-ui-node-fields button').filter({hasText:'맵 항목 추가 · 점수'}).click();
    await page.locator('#game-ui-node-fields label').filter({hasText:'맵 키 · 점수 · 항목 1'}).locator('input').fill('bonus');
    await page.locator('#game-ui-node-fields label').filter({hasText:'맵 키 · 점수 · 항목 1'}).locator('input').dispatchEvent('change');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 점수 · bonus'}).locator('input[type="number"]').fill('11');
    await page.locator('#game-ui-node-fields label').filter({hasText:'복합 literal · 점수 · bonus'}).locator('input[type="number"]').dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    try { await page.locator('#game-ui-dialog[open]').waitFor({state:'hidden',timeout:3000}); }
    catch(error) { const latest=projectWrites.at(-1)?.game?.ui?.screens.find(item=>item.id===hudID);throw new Error('Applying record/map literals failed: '+JSON.stringify({error:await page.locator('#game-ui-error').innerText(),levels:latest?.levels,button2:latest?.nodes.find(item=>item.id===addCoinsButtonID)?.onClick})+'; '+error.message); }
    await page.waitForFunction(async({hudID,setButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===setButtonID)?.onClick?.actions?.[0];
      return hud?.levels?.length===2&&action?.function==='browserProfileNotice'
        &&JSON.stringify(action.arguments?.[0]?.value)===JSON.stringify({kind:'literal',value:{label:'새 프로필',score:9}})
        &&JSON.stringify(action.arguments?.[1]?.value)===JSON.stringify({kind:'literal',value:{bonus:11}});
    },{hudID,setButtonID},{timeout:15000});
    await page.evaluate(async({hudID,toggleButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===toggleButtonID);
      hud.levels=['a'];
      button.onClick={kind:'actions',actions:[{type:'call',scope:'project',function:'browserBonus',arguments:[{parameter:'amount',value:{kind:'operation',op:'add',args:[{kind:'property',property:'physics.mass',target:{kind:'actor',actor:'treeWithCollider'}},1]}},{parameter:'enabled',value:true},{parameter:'label',value:'범위 보존'}],result:'game:coins'}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed a scoped actor-property function expression: '+response.status+' '+await response.text());
    },{hudID,toggleButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','a same-scope actor-property expression must be editable after reopening');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 보너스 · 피연산자 1'}).locator('select').inputValue(),'property');
    const numberProperty=page.locator('#game-ui-node-fields label').filter({hasText:'액터 속성 · 보너스 · 피연산자 1'}).locator('select');
    assert.equal(await numberProperty.inputValue(),'physics.mass');
    const scopedPropertyActor=page.locator('#game-ui-node-fields label').filter({hasText:'속성 대상 · 보너스 · 피연산자 1'}).locator('select');
    assert.equal(await scopedPropertyActor.locator('option[value="hero"]').count(),0,'properties requiring a body must omit actors without a body-capable component');
    assert.equal(await scopedPropertyActor.locator('option[value="treeWithCollider"]').count(),1,'properties requiring a body must retain a collider-backed actor');
    await numberProperty.selectOption('transform.world.position.x');
    await scopedPropertyActor.selectOption('onlyA');
    await page.locator('#game-ui-screen-levels').selectOption(['b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','a property target missing from the new level scope must be preserved as uneditable');
    await page.locator('#game-ui-screen-levels').selectOption([]);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','an all-level screen scope must preserve but not edit actor property operands');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring the actor property scope must reopen its editor');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 보너스 · 피연산자 2'}).locator('input[type="number"]').fill('2');
    await page.locator('#game-ui-node-fields label').filter({hasText:'수식 값 · 보너스 · 피연산자 2'}).locator('input[type="number"]').dispatchEvent('change');
    await page.locator('#game-ui-screen-name').fill('HUD 속성 수식 보존');
    await page.locator('#game-ui-screen-name').dispatchEvent('change');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===toggleButtonID)?.onClick?.actions?.[0],value=action?.arguments?.[0]?.value;
      return hud?.name==='HUD 속성 수식 보존'&&hud?.levels?.length===1&&hud.levels[0]==='a'&&action?.type==='call'&&value?.op==='add'&&value.args?.[0]?.kind==='property'&&value.args[0].property==='transform.world.position.x'&&value.args[0].target?.actor==='onlyA'&&value.args?.[1]===2;
    },{hudID,toggleButtonID},{timeout:15000});
    await page.evaluate(async({hudID,toggleButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===toggleButtonID);
      hud.levels=['a'];
      button.onClick={kind:'actions',actions:[{type:'call',scope:'project',function:'browserBonus',arguments:[{parameter:'amount',value:{kind:'variable',variable:'game:onlyA'}},{parameter:'enabled',value:true},{parameter:'label',value:'범위'}],result:'game:coins'}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed a function variable for one screen level: '+response.status+' '+await response.text());
    },{hudID,toggleButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','a function argument declared on the current applied level must remain editable');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 보너스'}).locator('select').inputValue(),'game:onlyA');
    await page.locator('#game-ui-screen-levels').selectOption(['b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','a function reference missing from a newly selected level must be preserved as uneditable');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring the level that declares the reference should make the call editable again');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'게임 변수 · 보너스'}).locator('select').inputValue(),'game:onlyA');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),button=hud?.nodes.find(item=>item.id===toggleButtonID),value=button?.onClick?.actions?.[0]?.arguments?.[0]?.value;
      return hud?.levels?.length===1&&hud.levels[0]==='a'&&value?.kind==='variable'&&value.variable==='game:onlyA';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.evaluate(async({hudID,toggleButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===toggleButtonID);
      hud.levels=['a','b'];
      button.onClick={kind:'actions',actions:[{type:'call',scope:'project',function:'browserBonus',arguments:[
        {parameter:'amount',value:{kind:'operation',op:'add',args:[{kind:'variable',variable:'level:levelScore'},1]}},
        {parameter:'enabled',value:true},{parameter:'label',value:'레벨 참조'}
      ],result:'game:coins'}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed a shared level variable function expression: '+response.status+' '+await response.text());
    },{hudID,toggleButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','shared level-scoped function arguments must be editable on explicitly selected levels');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 보너스'}).locator('select').inputValue(),'expression');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'수식 입력 · 보너스 · 피연산자 1'}).locator('select').inputValue(),'levelVariable');
    const sharedLevelVariable=page.locator('#game-ui-node-fields label').filter({hasText:'레벨 변수 · 보너스 · 피연산자 1'}).locator('select');
    assert.equal(await sharedLevelVariable.inputValue(),'level:levelScore');
    assert.deepEqual(await sharedLevelVariable.locator('option').evaluateAll(options=>options.map(option=>option.value)),['level:levelScore'],'only same-type level variables declared on every explicitly selected level are offered');
    await page.locator('#game-ui-screen-levels').selectOption([]);
    assert.deepEqual(await page.locator('#game-ui-screen-levels').evaluate(el=>Array.from(el.selectedOptions).map(option=>option.value)),[],'the all-level scope must have no selected levels');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','level references must be preserved but not editable while the draft applies to all levels');
    await page.locator('#game-ui-screen-levels').selectOption(['a','b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring the explicit levels must make common level references editable again');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'레벨 변수 · 보너스 · 피연산자 1'}).locator('select').inputValue(),'level:levelScore');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    await page.locator('#game-ui-node-fields label').filter({hasText:'인자 입력 · 보너스'}).locator('select').selectOption('levelVariable');
    const oneLevelVariable=page.locator('#game-ui-node-fields label').filter({hasText:'레벨 변수 · 보너스'}).locator('select');
    assert.deepEqual(await oneLevelVariable.locator('option').evaluateAll(options=>options.map(option=>option.value)),['level:levelScore','level:onlyLevelA'],'a one-level screen may use its local level variables');
    await oneLevelVariable.selectOption('level:onlyLevelA');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===toggleButtonID)?.onClick?.actions?.[0],value=action?.arguments?.[0]?.value;
      return hud?.levels?.length===1&&hud.levels[0]==='a'&&value?.kind==='variable'&&value.variable==='level:onlyLevelA';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    await page.locator('#game-ui-screen-levels').selectOption(['b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','a level-only function argument must be preserved when its declaring level is removed');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring the declaring level must make its function argument editable again');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'레벨 변수 · 보너스'}).locator('select').inputValue(),'level:onlyLevelA');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),action=hud?.nodes.find(item=>item.id===toggleButtonID)?.onClick?.actions?.[0],value=action?.arguments?.[0]?.value;
      return hud?.levels?.length===1&&hud.levels[0]==='a'&&value?.kind==='variable'&&value.variable==='level:onlyLevelA';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.evaluate(async({hudID,toggleButtonID})=>{
      const current=await(await fetch('/api/project')).json(),hud=current.game.ui.screens.find(item=>item.id===hudID),button=hud.nodes.find(item=>item.id===toggleButtonID);
      hud.levels=['a','b'];
      button.onClick={kind:'actions',actions:[{type:'call',scope:'project',function:'actorOnly',arguments:[{parameter:'target',value:{kind:'actor',actor:'hero'}}],result:'game:actionLabel'}]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:current.game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('Could not seed a shared actor function argument: '+response.status+' '+await response.text());
    },{hudID,toggleButtonID});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','shared actor function references must be editable');
    const actorSelect=page.locator('#game-ui-node-fields label').filter({hasText:'액터 · 대상'}).locator('select');
    assert.equal(await actorSelect.inputValue(),'hero');
    assert.deepEqual(await actorSelect.locator('option').evaluateAll(options=>options.map(option=>option.value)),['hero','marker'],'actor choices must exist on every applied level and meet the parameter capability requirement');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    const localActorSelect=page.locator('#game-ui-node-fields label').filter({hasText:'액터 · 대상'}).locator('select');
    assert.deepEqual(await localActorSelect.locator('option').evaluateAll(options=>options.map(option=>option.value)),['capabilityMismatch','hero','marker','onlyA'],'a one-level scope may offer local actors that satisfy the function requirements');
    await localActorSelect.selectOption('onlyA');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),value=hud?.nodes.find(item=>item.id===toggleButtonID)?.onClick?.actions?.[0]?.arguments?.[0]?.value;
      return hud?.levels?.length===1&&hud.levels[0]==='a'&&value?.kind==='actor'&&value.actor==='onlyA';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-screen').selectOption(hudID);
    await page.locator('#game-ui-node').selectOption(toggleButtonID);
    await page.locator('#game-ui-screen-levels').selectOption(['b']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'__keep','an actor reference unavailable under the new screen scope must remain preserved and uneditable');
    await page.locator('#game-ui-screen-levels').selectOption(['a']);
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select').inputValue(),'variable:call','restoring the declaring level must make the actor call editable again');
    assert.equal(await page.locator('#game-ui-node-fields label').filter({hasText:'액터 · 대상'}).locator('select').inputValue(),'onlyA');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({hudID,toggleButtonID})=>{
      const project=await(await fetch('/api/project')).json(),hud=project.game.ui?.screens.find(item=>item.id===hudID),value=hud?.nodes.find(item=>item.id===toggleButtonID)?.onClick?.actions?.[0]?.arguments?.[0]?.value;
      return hud?.levels?.length===1&&hud.levels[0]==='a'&&value?.kind==='actor'&&value.actor==='onlyA';
    },{hudID,toggleButtonID},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-node').selectOption('title_text');
    const translation=page.locator('#game-ui-node-fields label').filter({hasText:'번역 문구'}).locator('textarea');
    const promotion=page.waitForEvent('dialog');
    const enterTranslation=translation.fill('A new adventure').then(()=>translation.dispatchEvent('change'));
    const promotionDialog=await promotion;
    assert.equal(promotionDialog.type(),'confirm','adding a translation to UI5 explicitly confirms UI6 promotion');
    await promotionDialog.accept();
    await enterTranslation;
    await page.locator('#game-ui-preview-locale').selectOption('en');
    assert.equal((await page.locator('#game-ui-preview [data-ui-node="title_text"]').textContent()).trim(),'A new adventure','the authored preview resolves the selected translation from source UI');
    await page.locator('#game-ui-node-fields label').filter({hasText:'번역 언어'}).locator('select').selectOption('ar');
    await page.locator('#game-ui-node-fields label').filter({hasText:'정렬'}).locator('select').selectOption('left');
    const arabicTranslation=page.locator('#game-ui-node-fields label').filter({hasText:'번역 문구'}).locator('textarea');
    await arabicTranslation.fill('مرحبا بالمغامرين');await arabicTranslation.dispatchEvent('change');
    await page.locator('#game-ui-preview-locale').selectOption('ar');
    const rtlPreview=await page.locator('#game-ui-preview [data-ui-node="title_text"]').evaluate(element=>({lang:element.lang,dir:element.dir,direction:getComputedStyle(element).direction,textAlign:getComputedStyle(element).textAlign,text:element.textContent.trim()}));
    assert.deepEqual(rtlPreview,{lang:'ar',dir:'rtl',direction:'rtl',textAlign:'start',text:'مرحبا بالمغامرين'},'the authoring preview applies Arabic direction metadata and logical alignment when the locale changes');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json(),node=project.game.ui?.screens.find(item=>item.id==='title')?.nodes.find(item=>item.id==='title_text');
      return project.game.ui?.version===6&&node?.text==='모험의 시작'&&node?.align==='left'&&node?.translations?.en==='A new adventure'&&node?.translations?.ar==='مرحبا بالمغامرين';
    },null,{timeout:15000});
    await page.evaluate(async({audioWav,source})=>{
      const current=await(await fetch('/api/project')).json(),game=structuredClone(source);
      game.version=23;game.componentTypes=[];game.assets=[{id:'audio_click',name:'Click',kind:'audio',audioWav}];game.ui.version=2;
      const screen=game.ui.screens.find(item=>item.id==='title'),button=screen.nodes.find(node=>node.id==='start');
      button.id='new_game';button.onClick={kind:'intent',intent:'newGame'};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      if(!response.ok)throw new Error('Could not seed the project WAV: '+response.status+' '+await response.text());
    },{audioWav:tinyWAV(),source:fixture});
    await page.reload({waitUntil:'domcontentloaded'});await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#project-menu-button').click();await page.locator('[data-action="game-ui"]').click();await page.locator('#game-ui-dialog[open]').waitFor();
    await page.locator('#game-ui-node').selectOption('new_game');
    const clickAction=page.locator('#game-ui-node-fields label').filter({hasText:'클릭 동작'}).locator('select');
    assert.equal(await clickAction.locator('option[value="variable:playAudio"]').count(),1,'a project WAV should enable a one-shot effects action');
    await clickAction.selectOption('variable:playAudio');
    const audioSelector=page.locator('#game-ui-node-fields select').filter({has:page.locator('option[value="audio_click"]')});
    assert.equal(await audioSelector.count(),1,'the selected WAV should have one dedicated selector');
    await audioSelector.selectOption('audio_click');
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json(),button=project.game.ui?.screens.find(item=>item.id==='title')?.nodes.find(item=>item.id==='new_game');
      return button?.onClick?.kind==='actions'&&button.onClick.actions[0]?.type==='playAudio'&&button.onClick.actions[0]?.audioAssetId==='audio_click'&&button.onClick.actions[0]?.bus==='effects';
    },null,{timeout:15000});
    await page.locator('#project-menu-button').click();await page.locator('[data-action="audio-assets"]').click();
    assert.equal(await page.locator('.audio-asset-row').filter({hasText:'Click'}).getByRole('button',{name:/사용 중/}).isDisabled(),true,'a Game UI button must protect its referenced WAV from deletion');
    await page.locator('#audio-assets-dialog .dialog-foot button[data-close]').click();
    assert.deepEqual(errors,[],'the Game UI editor raised a browser exception');
    process.stdout.write('PASS: contextual Game UI AI help navigation and Browser Studio authoring, one-shot effects WAV button action, WAV reference deletion protection, undo/redo, variable bindings, UI3/UI4 navigation, multi-level screen scope, ordered variable/signal/project-function actions, composite array/map/record literals, variables and nested descriptor-matched get results including the maximum descriptor-depth literal-key path, literal-only functions without matching variables, nested typed expressions with scoped actor-property reads, capability-filtered actor arguments, invalid-scope preservation, and UI6 translation preview.\n');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
