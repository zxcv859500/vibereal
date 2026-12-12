'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');
const fixture=JSON.parse(fs.readFileSync(path.join(__dirname,'../internal/studio/testdata/game-ui-v1.json'),'utf8'));

async function main(){
  const {url}=JSON.parse(fs.readFileSync(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':'');
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.evaluate(async(fixture)=>{
      const current=await(await fetch('/api/project')).json();
      delete fixture.ui;fixture.version=12;
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game:fixture,baseRevision:current.revision,replaceProject:true})});
      if(!response.ok)throw new Error('Could not seed the format-12 project: '+response.status+' '+await response.text());
    },fixture);
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#level-control').waitFor({state:'visible',timeout:15000});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    assert.equal(await page.locator('[data-action="game-ui"]').evaluate(button=>button.hidden),false,'Game UI authoring should be available for a project with levels');
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-dialog[open]').waitFor();
    await page.locator('#game-ui-preview [data-ui-node="new_game"]').waitFor({timeout:5000});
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

    await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json(),game=current.game;
      const first=game.levels.find(level=>level.id==='a');first.scene.logic.version=8;
      first.scene.logic.variables.push({id:'longQuestLog',name:'긴 퀘스트 목록',scope:'game',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'string'}}},initial:Array.from({length:10},(_,index)=>'기록 '+index)});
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
    const pauseButtonID=await page.locator('#game-ui-node').inputValue();
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).fill('일시 정지 메뉴');
    await page.locator('#game-ui-node-fields input[type="text"]').nth(1).dispatchEvent('change');
    await page.locator('#game-ui-node-fields select').last().selectOption('screen:'+pauseID);
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async({pauseID,hudID,pauseButtonID,scoreNodeID,questNodeID})=>{
      const project=await(await fetch('/api/project')).json(),ui=project.game.ui,pause=ui?.screens.find(item=>item.id===pauseID),hud=ui?.screens.find(item=>item.id===hudID);
      return Boolean(project.game.version===13&&ui?.version===4&&pause&&pause.role==='pause'&&pause.modal
        &&pause.nodes.some(node=>node.type==='button'&&node.text==='계속하기'&&node.onClick?.intent==='resume')
        &&hud&&hud.nodes.some(node=>node.id===scoreNodeID&&node.type==='text'&&node.text==='점수'&&node.bindings?.text?.variable==='game:coins'&&node.bindings?.text?.type==='number'&&node.bindings?.text?.fallback===0)
        &&hud&&hud.nodes.some(node=>node.id===questNodeID&&node.type==='text'&&node.bindings?.text?.variable==='game:longQuestLog'&&node.bindings?.text?.type==='stringList'&&node.bindings?.text?.fallback?.length===8&&node.bindings?.text?.fallback.every(line=>Array.from(line).length===120))
        &&hud&&hud.nodes.some(node=>node.id===pauseButtonID&&node.type==='button'&&node.text==='일시 정지 메뉴'&&node.onClick?.kind==='screen'&&node.onClick?.screenId===pauseID));
    },{pauseID,hudID,pauseButtonID,scoreNodeID,questNodeID},{timeout:15000});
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
    await page.locator('#game-ui-apply').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json(),node=project.game.ui?.screens.find(item=>item.id==='title')?.nodes.find(item=>item.id==='title_text');
      return project.game.ui?.version===6&&node?.text==='모험의 시작'&&node?.translations?.en==='A new adventure';
    },null,{timeout:15000});
    assert.deepEqual(errors,[],'the Game UI editor raised a browser exception');
    process.stdout.write('PASS: Browser Studio created and saved Game UI, tested undo/redo, variables, UI3/UI4 actions, and added an explicitly promoted UI6 translation whose preview language switch rendered the translated text.\n');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
