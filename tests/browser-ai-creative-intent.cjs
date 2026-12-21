'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[],requests=[];
    let settings={provider:'openai',model:'fixture-model',endpoint:'https://api.openai.com/v1',contextScope:'current',agentMode:false,hasKey:true,hasKeys:{openai:true}};
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/api/settings',async route=>{
      if(route.request().method()==='GET')return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(settings)});
      settings={...settings,...route.request().postDataJSON()};
      return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(settings)});
    });
    await page.route('**/api/plan',async route=>{
      const body=route.request().postDataJSON();requests.push(body);
      return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({scene:body.scene,summary:'변경 내용 없음'})});
    });
    await page.goto(url,{waitUntil:'domcontentloaded'});
    const seeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const first=window.VibeEngine.starter('grove');delete first.assets;
      const second=JSON.parse(JSON.stringify(first));second.name='다른 레벨';
      const game={version:35,name:'제작 의도 문맥 테스트',startLevelId:'intent-level-a',activeLevelId:'intent-level-a',assets:[],levels:[{id:'intent-level-a',scene:first},{id:'intent-level-b',scene:second}],ui:window.VibeGameUIDesigner.createTitleUI(),projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(seeded,{ok:true,error:''},'the project fixture must be accepted');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    const objectIDs=await page.evaluate(async()=> (await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels[0].scene.objects.slice(0,2).map(object=>object.id));
    assert.equal(objectIDs.length,2);

    await page.locator('#ai-intent-editor summary').click();
    await page.locator('#ai-intent-text').fill('따뜻한 동화 분위기를 유지해 줘');
    await page.locator('#ai-intent-save').click();
    await page.locator('#ai-intent-text').fill('대화형 퀘스트의 기존 열쇠 규칙을 유지해 줘');
    await page.locator('#ai-intent-save').click();
    assert.equal(await page.locator('#ai-intent-history option').count(),3,'each saved intent revision must be available to restore');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'대화형 퀘스트의 기존 열쇠 규칙을 유지해 줘','the current intent must persist across reloads');
    await page.locator('#ai-intent-history').selectOption('0');
    await page.locator('#ai-intent-restore').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'따뜻한 동화 분위기를 유지해 줘','a saved revision must be restorable');
    await page.locator('#ai-intent-save').click();

    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="manage-levels"]').click();
    await page.locator('#project-levels-dialog[open]').waitFor();
    await page.locator('#project-levels-list [data-action="start"]').nth(1).click();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.startLevelId==='intent-level-b');
    await page.locator('#project-levels-done').click();
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="manage-levels"]').click();
    await page.locator('#project-levels-dialog[open]').waitFor();
    await page.locator('#project-level-new-name').fill('의도 복사 레벨');
    await page.locator('#project-level-duplicate').click();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels.length===3);
    await page.waitForFunction(()=>document.querySelectorAll('#project-levels-list .project-level-item').length===3);
    await page.locator('#project-levels-done').click();
    await page.locator('#level-select').selectOption('intent-level-b');
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.activeLevelId==='intent-level-b');
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="manage-levels"]').click();
    await page.locator('#project-levels-dialog[open]').waitFor();
    page.once('dialog',dialog=>dialog.accept());
    await page.locator('#project-levels-list [data-action="delete"]').nth(0).click();
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;
      return game.levels.length===2&&!game.levels.some(level=>level.id==='intent-level-a');
    });
    await page.waitForFunction(()=>document.querySelectorAll('#project-levels-list .project-level-item').length===2);
    await page.locator('#project-levels-done').click();
    await page.waitForFunction(()=>document.querySelector('#save-state')?.textContent.includes('자동 저장됨'));
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'따뜻한 동화 분위기를 유지해 줘','changing the start level and deleting a level must keep the saved creator intent');
    assert.equal(await page.locator('#ai-intent-history option').count(),4,'changing project levels must keep the complete restore history');
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="game-ui"]').click();
    await page.locator('#game-ui-dialog[open]').waitFor();
    const uiNodeCount=await page.locator('#game-ui-node option').count();
    if(uiNodeCount>1)await page.locator('#game-ui-node').selectOption({index:1});
    await page.getByRole('button',{name:'취소',exact:true}).click();
    await page.waitForFunction(()=>/Game UI:/.test(document.querySelector('#ai-context-summary')?.textContent||''));
    assert.match(await page.locator('#ai-context-summary').innerText(),/Game UI:/,'the most recently selected Game UI screen and element must be visible in request context');

    await page.locator('#settings-button').click();
    await page.locator('#settings-dialog[open]').waitFor();
    await page.locator('#ai-context-scope').selectOption('project');
    await page.locator('#settings-form').evaluate(form=>form.requestSubmit());
    await page.waitForFunction(()=>!document.querySelector('#settings-dialog').open);
    assert.equal(settings.contextScope,'project','the whole-project transfer scope must be persisted');

    await page.locator('.object-row[data-id="'+objectIDs[0]+'"]').click();
    await page.locator('.object-row[data-id="'+objectIDs[1]+'"]').click({modifiers:['Control']});
    assert.match(await page.locator('#ai-context-summary').innerText(),/선택 2개/,'the visible request context must include the complete multi-selection');
    await page.locator('#ai-intent-send').check();
    await page.locator('#prompt').fill('선택한 바위 둘을 같은 색으로 바꿔 줘');
    await page.locator('#send-prompt').click();
    await page.waitForFunction(()=>document.querySelectorAll('#chat-log .message.assistant').length>=1);
    assert.equal(requests.length,1);
    assert.deepEqual(requests[0].selectedIds,objectIDs,'the full selection must reach the plan route');
    assert.equal(requests[0].selectedId,objectIDs[1],'the active selected object must remain identified');
    assert.equal(requests[0].creativeIntent,'따뜻한 동화 분위기를 유지해 줘','only the chosen saved intent revision must be sent');
    assert.equal(requests[0].projectContext.levels.length,2,'full-project scope must include the read-only project context');
    assert.ok(requests[0].uiSelection?.screenId&&requests[0].uiSelection?.screenName,'the selected Game UI screen must reach the request');
    assert.equal(await page.locator('#ai-intent-send').isChecked(),false,'intent opt-in must reset after one request');

    await page.locator('#prompt').fill('선택한 바위를 제자리로 둬');
    await page.locator('#send-prompt').click();
    await page.waitForFunction(()=>document.querySelectorAll('#chat-log .message.assistant').length>=2);
    assert.equal(requests.length,2);
    assert.equal(Object.hasOwn(requests[1],'creativeIntent'),false,'a later request must not inherit the previous opt-in');
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="manage-levels"]').click();
    await page.locator('#project-levels-dialog[open]').waitFor();
    page.once('dialog',dialog=>dialog.accept());
    await page.locator('#project-levels-list [data-action="delete"]').nth(1).click();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels.length===1);
    await page.locator('#project-levels-done').click();
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'따뜻한 동화 분위기를 유지해 줘','deleting an added level must keep the saved creator intent');
    assert.equal(await page.locator('#ai-intent-history option').count(),4,'adding and deleting project levels must keep the complete restore history');
    await page.locator('.object-row[data-id="'+objectIDs[0]+'"]').click();
    const objectName=page.locator('#inspector-content label').filter({hasText:'이름 ·'}).first().locator('input');
    await objectName.fill('저장 뒤에도 문맥이 이어지는 오브젝트');
    await objectName.press('Tab');
    await page.waitForFunction(async id=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels.some(level=>level.scene.objects.some(object=>object.id===id&&object.name==='저장 뒤에도 문맥이 이어지는 오브젝트')),objectIDs[0]);
    await page.waitForFunction(()=>document.querySelector('#save-state')?.textContent.includes('자동 저장됨'));
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'따뜻한 동화 분위기를 유지해 줘','normal project content edits must keep the same project creator intent');
    assert.equal(await page.locator('#ai-intent-history option').count(),4,'normal project content edits must keep the complete restore history');
    const switched=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const game=JSON.parse(JSON.stringify(current.game));
      game.levels[0].scene.name='같은 ID를 사용하지만 장면 내용은 다른 프로젝트';
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(switched,{ok:true,error:''},'a same-named project with the same level IDs and different content can be saved for the isolation check');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','a same-named project with the same level IDs but different content must not load another project\'s saved creator intent');
    assert.equal(await page.locator('#ai-intent-history option').count(),1,'a same-named project with different content must not inherit another project\'s restore history');
    await page.locator('#ai-intent-text').fill('두 번째 프로젝트의 작업 메모');
    await page.locator('#ai-intent-save').click();
    const renamed=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const game={...current.game,name:'다른 이름의 동일 레벨 프로젝트'};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(renamed,{ok:true,error:''},'a differently named copy of the same level layout can be saved');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','differently named projects with the same level IDs must remain isolated');
    assert.equal(await page.locator('#ai-intent-history option').count(),1,'a differently named project must not inherit another project\'s restore history');
    await page.locator('#ai-intent-text').fill('저장 경합 프로젝트 A의 기록');
    await page.locator('#ai-intent-save').click();
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="manage-levels"]').click();
    await page.locator('#project-levels-dialog[open]').waitFor();
    await page.locator('#project-level-new-name').fill('저장 경합 프로젝트 A 보조');
    await page.locator('#project-level-duplicate').click();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels.length===2);
    await page.waitForFunction(()=>document.querySelectorAll('#project-levels-list .project-level-item').length===2);
    await page.locator('#project-levels-done').click();
    await page.waitForFunction(()=>document.querySelector('#save-state')?.textContent.includes('자동 저장됨'));
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'저장 경합 프로젝트 A의 기록','adding a level must keep project A\'s intent before the in-flight save check');
    const projectB=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const game=JSON.parse(JSON.stringify(current.game));
      game.name='저장 경합 프로젝트 B';
      game.levels[0].scene.name='다른 프로젝트의 내용';
      return game;
    });
    const projectBBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:projectB,headers:{'content-type':'application/json'}});
    assert.equal(projectBBundle.status(),200,'the second project bundle must be created for the in-flight save check');
    const projectBPreviewResponse=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await projectBBundle.body(),headers:{'content-type':'application/zip'}});
    const projectBPreview=await projectBPreviewResponse.json();
    assert.equal(projectBPreviewResponse.status(),200,'the second project bundle must decode before the race check');
    assert.equal(projectBPreview.levels.length,projectB.levels.length,'the second project must retain its project-level envelope');
    let releasePendingPut;
    let observePendingPut;
    const pendingPut=new Promise(resolve=>{observePendingPut=resolve;});
    const saveGate=new Promise(resolve=>{releasePendingPut=resolve;});
    let blockedPut=false;
    await page.route('**/api/project',async route=>{
      if(route.request().method()==='PUT'&&!blockedPut){
        blockedPut=true;
        observePendingPut(route.request().postDataJSON().game);
        await saveGate;
      }
      await route.continue();
    });
    await page.locator('.object-row[data-id="'+objectIDs[1]+'"]').click();
    const racedObjectName=page.locator('#inspector-content label').filter({hasText:'이름 ·'}).first().locator('input');
    await racedObjectName.fill('A 저장 중 프로젝트 전환');
    await racedObjectName.press('Tab');
    const projectAInFlight=await pendingPut;
    const projectABundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:projectAInFlight,headers:{'content-type':'application/json'}});
    assert.equal(projectABundle.status(),200,'the in-flight project A snapshot must be bundleable');
    const projectBOpen=page.waitForResponse(response=>response.url().endsWith('/api/project/unbundle'));
    await page.locator('#project-file').setInputFiles({name:'race-project-b.vibereal',mimeType:'application/zip',buffer:await projectBBundle.body()});
    const projectBOpenResponse=await projectBOpen;
    assert.equal(projectBOpenResponse.status(),200,`the second project bundle must open while the first save is in flight: ${await projectBOpenResponse.text()}`);
    await page.waitForFunction(()=>document.querySelector('#ai-context-summary')?.textContent.includes('저장 경합 프로젝트 B'),null,{timeout:10000}).catch(async error=>{
      throw new Error(`${error.message}; summary=${await page.locator('#ai-context-summary').textContent()}; toast=${await page.locator('#toast-message').textContent()}`);
    });
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','a different project must not load the in-flight project\'s intent');
    releasePendingPut();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game?.name==='저장 경합 프로젝트 B');
    await page.unroute('**/api/project');
    await page.locator('#project-file').setInputFiles({name:'race-project-a.vibereal',mimeType:'application/zip',buffer:await projectABundle.body()});
    await page.waitForFunction(()=>document.querySelector('#ai-context-summary')?.textContent.includes('다른 이름의 동일 레벨 프로젝트'));
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'저장 경합 프로젝트 A의 기록','an in-flight save must preserve project A\'s token when project B opens before the response');
    const singleScene=projectB.levels[0].scene;
    const singleSceneBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:singleScene,headers:{'content-type':'application/json'}});
    assert.equal(singleSceneBundle.status(),200,'the single-scene project bundle must be created for the project-switch check');
    await page.locator('#project-file').setInputFiles({name:'single-scene-switch.vibereal',mimeType:'application/zip',buffer:await singleSceneBundle.body()});
    await page.waitForFunction(()=>document.querySelector('#ai-context-summary')?.textContent.includes('다른 프로젝트의 내용'));
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','opening a single-scene project must not retain the previous project\'s intent');
    await page.locator('#project-file').setInputFiles({name:'race-project-a.vibereal',mimeType:'application/zip',buffer:await projectABundle.body()});
    await page.waitForFunction(()=>document.querySelector('#ai-context-summary')?.textContent.includes('다른 이름의 동일 레벨 프로젝트'));
    await page.waitForFunction(()=>document.querySelector('#save-state')?.textContent.includes('자동 저장됨'));
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'저장 경합 프로젝트 A의 기록','the original project intent must remain available before opening a light-bearing scene');
    const lightScene=JSON.parse(JSON.stringify(projectB.levels[0].scene));
    lightScene.name='조명 포함 단일 장면';
    lightScene.objects.push({id:'intent-race-light',name:'전환 광원',type:'entity',x:0,y:1,z:0,scale:1,
      components:{render:{shape:'box'},light:{kind:'point',color:'#fff3d6',intensity:3,distance:20,angle:.65,penumbra:.2,decay:2,castShadow:false,shadowResolution:512}}});
    const lightProject={version:28,name:lightScene.name,startLevelId:'level-1',activeLevelId:'level-1',assets:[],levels:[{id:'level-1',scene:lightScene}],
      projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
    const lightSceneBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:lightProject,headers:{'content-type':'application/json'}});
    assert.equal(lightSceneBundle.status(),200,`the authored-light single-scene bundle must be created: ${await lightSceneBundle.text()}`);
    let releaseLightSave;
    let observeLightSave;
    const pendingLightSave=new Promise(resolve=>{observeLightSave=resolve;});
    const lightSaveGate=new Promise(resolve=>{releaseLightSave=resolve;});
    let blockedLightPut=false;
    await page.route('**/api/project',async route=>{
      if(route.request().method()==='PUT'&&!blockedLightPut){
        blockedLightPut=true;
        observeLightSave(route.request().postDataJSON());
        await lightSaveGate;
      }
      await route.continue();
    });
    const openLightFile=page.waitForResponse(response=>response.url().endsWith('/api/project/unbundle'));
    await page.locator('#project-file').setInputFiles({name:'single-scene-with-light.vibereal',mimeType:'application/zip',buffer:await lightSceneBundle.body()});
    const openLightResponse=await openLightFile;
    assert.equal(openLightResponse.status(),200,'the authored-light single-scene bundle must open');
    const lightSaveRequest=await pendingLightSave;
    assert.equal(lightSaveRequest.game?.name,'조명 포함 단일 장면','an authored-light scene should promote to a project before saving');
    await page.waitForFunction(()=>document.querySelector('#ai-context-summary')?.textContent.includes('조명 포함 단일 장면'));
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','a light-bearing single-scene project must clear the previous project intent before its save completes');
    releaseLightSave();
    await page.waitForFunction(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game?.name==='조명 포함 단일 장면');
    await page.unroute('**/api/project');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#ai-intent-editor summary').click();
    assert.equal(await page.locator('#ai-intent-text').inputValue(),'','saving and reopening a light-bearing single-scene project must not restore another project\'s intent');
    assert.deepEqual(errors,[],'the editor must not raise a browser exception');
    console.log('Browser AI context flow passed: project-scoped local intent, content and level-manager changes, same-name same-ID different-content isolation, in-flight save project switching, single-scene and light-bearing scene isolation, 20-entry restore history, settings-backed project context, visible and transmitted multi-selection, and one-request intent opt-in/reset.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
