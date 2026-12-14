'use strict';
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),http=require('node:http');
const {spawnSync}=require('node:child_process');
const {chromium}=require('playwright');

const root=path.resolve(__dirname,'..');

function exportFixture(directory){
  const file=path.join(directory,'game.html');
  const progressFile=path.join(directory,'progress.html');
  const result=spawnSync('go',['test','./internal/studio','-run','^TestWrite(GameUISampleHTML|HTMLPortalProgressSample)ForBrowser$','-count=1'],{
    cwd:root,encoding:'utf8',timeout:120000,
    env:{...process.env,VIBEREAL_BROWSER_HTML_OUT:file,VIBEREAL_BROWSER_PROGRESS_HTML_OUT:progressFile},
  });
  if(result.stdout)process.stdout.write(result.stdout);
  if(result.stderr)process.stderr.write(result.stderr);
  if(result.error||result.status!==0)throw result.error||new Error('Go HTML export fixture failed with status '+result.status);
  if(!fs.existsSync(file))throw new Error('Go HTML exporter did not create the browser fixture');
  if(!fs.existsSync(progressFile))throw new Error('Go HTML exporter did not create the portal progress fixture');
  return {html:fs.readFileSync(file,'utf8'),progressHTML:fs.readFileSync(progressFile,'utf8')};
}

async function main(){
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'vibereal-game-ui-browser-'));
  let browser,context,server,secondPage;
  try{
    const {html,progressHTML}=exportFixture(directory);
    const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':undefined);
    browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{}),args:['--no-sandbox','--disable-gpu']});
    server=http.createServer((request,response)=>{
      response.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store'});
      response.end(request.url==='/progress.html'?progressHTML:html);
    });
    await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
    const address=server.address();
    context=await browser.newContext({viewport:{width:1280,height:720},locale:'en-US'});
    const page=await context.newPage(),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('console',message=>{if(message.type()==='error')errors.push(message.text());});
    await page.goto(`http://127.0.0.1:${address.port}/game.html`);
    const button=id=>page.locator('button[data-ui-node="'+id+'"]');
    try{await button('new_game').waitFor({state:'visible',timeout:15000});}
    catch(error){const diagnostic=await page.evaluate(()=>({state:document.querySelector('#state')?.textContent,ui:document.querySelector('#world')?.innerText,languageRow:document.querySelector('#game-language-row')?.hidden,layout:typeof window.VibeGameUI,player:typeof window.VibeGameUIPlayer}));throw new Error('localized title button did not render: '+JSON.stringify({diagnostic,errors})+'; '+error.message);}
    const directionResult=await page.evaluate(()=>{
      const container=document.createElement('div');container.style.cssText='position:relative;width:100px;height:40px';document.body.appendChild(container);
      const data={images:[],screens:[{id:'direction',nodes:[{id:'greeting',name:'Greeting',type:'button',text:'Hello',fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#000000ff',translations:{en:'Hello','az-Arab':'سلام',ks:'کٲشُر','sd-Deva':'नमस्ते'}}]}]};
      const renderer=VibeGameUIPlayer.create(container,data),frame={processedSeq:0,blocksGameplay:false,width:100,height:40,projections:[{screenId:'direction',nodes:[{id:'greeting',type:'button',text:'Hello',rect:[0,0,100,40],clip:[0,0,100,40],visible:true,enabled:true,hitTest:'auto',fontSize:16,color:'#ffffffff',align:'left',wrap:false,background:'#000000ff'}]}]};
      renderer.setLocale('az-Arab');renderer.render(frame,()=>{});
      const button=container.querySelector('button'),rtl={stageLang:container.firstChild.lang,stageDir:container.firstChild.dir,lang:button.lang,dir:button.dir,computedDirection:getComputedStyle(button).direction,textAlign:getComputedStyle(button).textAlign,text:button.textContent};
      renderer.setLocale('ks');
      const likelyScriptRTL={stageLang:container.firstChild.lang,stageDir:container.firstChild.dir,lang:button.lang,dir:button.dir,computedDirection:getComputedStyle(button).direction,textAlign:getComputedStyle(button).textAlign,text:button.textContent};
      renderer.setLocale('sd-Deva');
      const ltr={stageLang:container.firstChild.lang,stageDir:container.firstChild.dir,lang:button.lang,dir:button.dir,computedDirection:getComputedStyle(button).direction,text:button.textContent};
      renderer.dispose();container.remove();return{rtl,likelyScriptRTL,ltr};
    });
    if(directionResult.rtl.stageDir!=='rtl'||directionResult.rtl.dir!=='rtl'||directionResult.rtl.computedDirection!=='rtl'||directionResult.rtl.lang!=='az-Arab'||directionResult.rtl.textAlign!=='start'||directionResult.rtl.text!=='سلام')
      throw new Error('Arabic-script locale did not establish RTL text metadata/alignment: '+JSON.stringify(directionResult.rtl));
    if(directionResult.likelyScriptRTL.stageDir!=='rtl'||directionResult.likelyScriptRTL.dir!=='rtl'||directionResult.likelyScriptRTL.computedDirection!=='rtl'||directionResult.likelyScriptRTL.lang!=='ks'||directionResult.likelyScriptRTL.textAlign!=='start'||directionResult.likelyScriptRTL.text!=='کٲشُر')
      throw new Error('Kashmiri locale without a script subtag did not use RTL direction/alignment: '+JSON.stringify(directionResult.likelyScriptRTL));
    if(directionResult.ltr.stageDir!=='ltr'||directionResult.ltr.dir!=='ltr'||directionResult.ltr.computedDirection!=='ltr'||directionResult.ltr.lang!=='sd-Deva'||directionResult.ltr.text!=='नमस्ते')
      throw new Error('explicit Devanagari script did not override the Sindhi RTL default: '+JSON.stringify(directionResult.ltr));
    await page.locator('#input-settings').click();
    await page.locator('#game-language-row').waitFor({state:'visible'});
    const gameLanguage=page.locator('#game-language');
    if(await gameLanguage.inputValue()!=='en'||(await button('new_game').textContent()).trim()!=='New Game')
      throw new Error('browser en-US locale did not select and render the available English Game UI translation');
    await gameLanguage.selectOption('');
    if((await button('new_game').textContent()).trim()!=='새 게임 시작')throw new Error('basic locale did not restore the source Game UI copy');
    await page.reload();
    await button('new_game').waitFor({state:'visible',timeout:15000});
    await page.locator('#input-settings').click();
    await page.locator('#game-language-row').waitFor({state:'visible'});
    if(await gameLanguage.inputValue()!=='')throw new Error('selected basic locale did not persist after reload');
    await gameLanguage.selectOption('en');
    if((await button('new_game').textContent()).trim()!=='New Game')throw new Error('game language change did not update the live title button');
    await page.locator('#close-input-settings').click();
    if(await button('quest_talk').isVisible())throw new Error('title phase exposed gameplay HUD before New Game');
    await button('new_game').click();
    await button('quest_talk').waitFor({state:'visible',timeout:15000});
    const score=page.locator('[data-ui-node="browser_action_score"]');
    await score.waitFor({state:'visible',timeout:5000});
    if((await score.textContent()).trim()!=='0')throw new Error('Game UI score binding did not show its initial game value');
    await button('browser_action_add').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='1',null,{timeout:5000});
    await button('browser_action_add').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='2',null,{timeout:5000});
    await button('browser_action_sequence').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='7',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_signal_count"]')?.textContent.trim()==='3',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_signal_flag"]')?.textContent.trim()==='true',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_signal_text"]')?.textContent.trim()==='완료',null,{timeout:5000});
    if((await page.locator('[data-ui-node="browser_action_flag"]').textContent()).trim()!=='false')throw new Error('boolean Game UI binding did not show its initial value');
    if((await page.locator('[data-ui-node="browser_action_label"]').textContent()).trim()!=='기본')throw new Error('string Game UI binding did not show its initial value');
    await button('browser_action_function').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='0',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_label"]')?.textContent.trim()==='비활성',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_actor_name"]')?.textContent.trim()==='탐험가',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_task_count"]')?.textContent.trim()==='4',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_row_score"]')?.textContent.trim()==='49',null,{timeout:5000});
    await button('browser_action_sequence').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='7',null,{timeout:5000});
    await button('browser_action_set_flag').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_flag"]')?.textContent.trim()==='true',null,{timeout:5000});
    await button('browser_action_function').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='18',null,{timeout:5000});
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_label"]')?.textContent.trim()==='탐험가!',null,{timeout:5000});
    await button('browser_action_toggle_flag').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_flag"]')?.textContent.trim()==='false',null,{timeout:5000});
    await button('browser_action_set_label').click();
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_label"]')?.textContent.trim()==='선택됨',null,{timeout:5000});
    await page.evaluate(()=>{
      const canvas=document.querySelector('#world canvas');
      if(!canvas)throw new Error('game canvas is missing');
      window.__gameUICanvasPointerDown=0;
      canvas.addEventListener('pointerdown',()=>window.__gameUICanvasPointerDown++,true);
    });
    await page.mouse.click(1200,700);
    const canvasPointerDown=await page.evaluate(()=>window.__gameUICanvasPointerDown);
    if(canvasPointerDown!==1)throw new Error('nonmodal full-screen Game UI blocked gameplay canvas pointerdown');
    await button('quest_talk').click();
    await page.locator('button[data-ui-screen="quest_dialogue"][data-ui-node="quest_accept"]').waitFor({state:'visible'});
    await button('quest_more_details').click();
    await page.locator('button[data-ui-screen="quest_details"][data-ui-node="details_back"]').waitFor({state:'visible'});
    await button('details_back').click();
    await page.locator('button[data-ui-screen="quest_dialogue"][data-ui-node="quest_accept"]').waitFor({state:'visible'});
    await button('quest_accept').click();
    await button('dialogue_continue').click();
    await page.locator('button[data-ui-screen="quest_accepted"][data-ui-node="quest_accepted_resume"]').waitFor({state:'visible'});
    await button('quest_accepted_resume').click();
    await button('quest_talk').click();
    await button('return_to_title').waitFor({state:'visible'});
    await button('return_to_title').click();
    await button('new_game').waitFor({state:'visible'});
    if(await button('quest_talk').isVisible())throw new Error('return-to-title left gameplay UI visible');
    await button('new_game').click();
    await button('quest_talk').waitFor({state:'visible'});
    await button('quest_talk').click();
    await button('quest_accept').waitFor({state:'visible'});
    await button('quest_decline').waitFor({state:'visible'});
    if(await button('dialogue_continue').isVisible())throw new Error('new game retained the previous quest decision');
    await button('quest_decline').click();
    await button('dialogue_continue').click();
    await page.locator('button[data-ui-screen="quest_declined"][data-ui-node="quest_declined_resume"]').waitFor({state:'visible'});
    await button('quest_declined_restart').click();
    await button('quest_talk').waitFor({state:'visible'});
    await page.goto(`http://127.0.0.1:${address.port}/progress.html`);
    await page.evaluate(()=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',1);
      open.onupgradeneeded=()=>{const store=open.result.createObjectStore('slots',{keyPath:['gameId','slot']});store.createIndex('gameId','gameId',{unique:false});};
      open.onerror=()=>reject(open.error);
      open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readwrite'),store=tx.objectStore('slots');store.clear();store.put({gameId:'123e4567-e89b-42d3-a456-426614174000',slot:3,version:99});tx.oncomplete=()=>{db.close();resolve();};tx.onerror=()=>reject(tx.error);};
    }));
    await page.locator('[data-ui-node="new_game"]').waitFor({state:'visible',timeout:15000});
    await page.locator('#save-slots').click();
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(3)')?.textContent.includes('손상된 전체 저장'),null,{timeout:10000});
    const migratedCorrupt=await page.evaluate(()=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onerror=()=>reject(open.error);open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readonly'),request=tx.objectStore('slots').get(['123e4567-e89b-42d3-a456-426614174000',3]);request.onsuccess=()=>resolve(request.result);request.onerror=()=>reject(request.error);tx.oncomplete=()=>db.close();};
    }));
    if(migratedCorrupt?.version!==99)throw new Error('database schema upgrade did not preserve a pre-existing v1 slot row');
    await page.evaluate(()=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onerror=()=>reject(open.error);open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readwrite'),request=tx.objectStore('slots').delete(['123e4567-e89b-42d3-a456-426614174000',3]);request.onerror=()=>reject(request.error);tx.oncomplete=()=>{db.close();resolve();};tx.onabort=()=>{db.close();reject(tx.error);};};
    }));
    await page.locator('#close-save-slots').click();
    await page.locator('#save-slots').click();
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(3)')?.textContent.includes('비어 있음'),null,{timeout:10000});
    if(await page.locator('#save-slot-list li').first().getByRole('button',{name:'전체 체크포인트 저장'}).isEnabled())throw new Error('full checkpoint save was enabled before a game runtime was ready');
    await page.locator('#close-save-slots').click();
    await page.locator('[data-ui-node="new_game"]').click();
    try{await page.locator('#continue').waitFor({state:'visible',timeout:15000});}
    catch(error){
      const diagnostic=await page.evaluate(()=>({state:document.querySelector('#state')?.textContent,progress:document.querySelector('#progress-status')?.textContent,level:document.querySelector('#level')?.textContent}));
      throw new Error('portal autosave button remained hidden: '+JSON.stringify(diagnostic)+'; '+error.message);
    }
    await page.waitForFunction(()=>document.querySelector('#level')?.textContent==='유적');
    const progressKey='vibereal-html-progress:v1:123e4567-e89b-42d3-a456-426614174000';
    const savedRaw=await page.evaluate(key=>localStorage.getItem(key),progressKey),saved=JSON.parse(savedRaw);
    if(saved?.levelId!=='b'||saved?.gameState?.['game:coins']!==7)throw new Error('portal progress did not persist the game identity, destination and shared quest variable');
    await page.addInitScript(key=>{
      const setItem=Storage.prototype.setItem;
      Storage.prototype.setItem=function(name,value){if(name===key)throw new DOMException('test blocks writes after reload','QuotaExceededError');return setItem.call(this,name,value);};
    },progressKey);
    await page.reload();
    await page.locator('[data-ui-node="new_game"]').waitFor({state:'visible',timeout:15000});
    await page.locator('#continue').waitFor({state:'visible',timeout:15000});
    const reopenedRaw=await page.evaluate(key=>localStorage.getItem(key),progressKey);
    if(reopenedRaw!==savedRaw)throw new Error('browser reload did not preserve the saved portal record independently of a new portal write');
    await page.locator('#continue').click();
    await page.waitForFunction(()=>document.querySelector('#progress-status')?.textContent==='최근 포털 진행에서 이어 합니다.');
    if(await page.locator('#level').textContent()!=='유적')throw new Error('continue did not reopen the saved destination level');
    await page.reload();
    await page.locator('#continue').waitFor({state:'visible',timeout:15000});
    await page.locator('[data-ui-node="new_game"]').click();
    await page.waitForFunction(key=>localStorage.getItem(key)===null,progressKey);
    if(await page.locator('#continue').isVisible())throw new Error('New Game did not clear the prior continue record');
    await page.waitForFunction(()=>document.querySelector('#level')?.textContent==='유적');
    let overwriteConfirmations=0,acceptOverwriteConfirmation=false;
    page.on('dialog',async dialog=>{
      if(dialog.message().includes('전체 체크포인트를 덮어쓸까요')){overwriteConfirmations++;if(acceptOverwriteConfirmation)await dialog.accept();else await dialog.dismiss();}
      else await dialog.accept();
    });
    const readFullSlot=(slot,target=page)=>target.evaluate(({gameId,slot})=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);
      open.onerror=()=>reject(open.error);
      open.onsuccess=()=>{const database=open.result;let tx;try{tx=database.transaction('slots','readonly');}catch(error){database.close();reject(error);return;}
        const request=tx.objectStore('slots').get([gameId,slot]);request.onsuccess=()=>resolve(request.result||null);request.onerror=()=>reject(request.error);
        tx.oncomplete=()=>database.close();tx.onabort=()=>{database.close();reject(tx.error);};
      };
    }),{gameId:'123e4567-e89b-42d3-a456-426614174000',slot});
    await page.locator('#save-slots').click();
    const firstSlot=page.locator('#save-slot-list li').nth(0);
    try{await page.waitForFunction(()=>{const button=document.querySelector('#save-slot-list li button');return !!button&&!button.disabled;},null,{timeout:10000});}
    catch(error){throw new Error('full checkpoint save did not become available: '+JSON.stringify(await page.evaluate(()=>({state:document.querySelector('#state')?.textContent,level:document.querySelector('#level')?.textContent,progress:document.querySelector('#progress-status')?.textContent,slotStatus:document.querySelector('#save-slots-status')?.textContent,disabled:document.querySelector('#save-slot-list li button')?.disabled})))+'; '+error.message);}
    await firstSlot.getByRole('button',{name:'전체 체크포인트 저장'}).click();
    const saveFeedback=await page.waitForFunction(()=>{
      const status=document.querySelector('#save-slots-status')?.textContent.trim()||'';
      return status?status:null;
    },null,{timeout:15000}).then(handle=>handle.jsonValue());
    if(saveFeedback!=='슬롯 1에 전체 체크포인트를 저장했습니다.')throw new Error('manual checkpoint save failed in Chromium: '+saveFeedback+'; '+JSON.stringify(await page.evaluate(()=>({progress:document.querySelector('#progress-status')?.textContent,errors:window.__browserTestErrors||[]}))));
    await page.waitForFunction(async()=>await new Promise(resolve=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onsuccess=()=>{const request=open.result.transaction('slots').objectStore('slots').get(['123e4567-e89b-42d3-a456-426614174000',1]);request.onsuccess=()=>resolve(request.result?.levelId==='b');};
    }));
    const manualRecord=await readFullSlot(1);
    if(!manualRecord)throw new Error('IndexedDB checkpoint record disappeared after its first read: '+JSON.stringify(await page.evaluate(()=>new Promise(resolve=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onerror=()=>resolve({error:open.error?.message});open.onsuccess=()=>{const db=open.result;const tx=db.transaction('slots','readonly');const request=tx.objectStore('slots').getAll();request.onsuccess=()=>resolve({status:document.querySelector('#save-slots-status')?.textContent,records:request.result});request.onerror=()=>resolve({error:request.error?.message});tx.oncomplete=()=>db.close();};
    }))));
    if(manualRecord.gameState['game:coins']!==7||manualRecord.visits.b.logic.variables['game:coins']!==7)
      throw new Error('manual slot omitted the current level logical/game variable state');
    const actorRefs=manualRecord.visits.b.logic.variables['game:actorRefs'];
    if(actorRefs?.length!==2||actorRefs.some((ref,index)=>ref?.session!=='123e4567-e89b-42d3-a456-426614174000'||ref?.levelId!==['a','b'][index]||ref?.actorId!=='player'||ref?.generation!==0))
      throw new Error('manual slot did not retain a typed reference to the authored actor: '+JSON.stringify(actorRefs));
    await page.evaluate(()=>new Promise((resolve,reject)=>{
      const gameId='123e4567-e89b-42d3-a456-426614174000',open=indexedDB.open('vibereal-html-savegame-v1',3);
      open.onerror=()=>reject(open.error);
      open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readwrite'),request=tx.objectStore('slots').put({gameId,slot:2,version:99});
        request.onerror=()=>reject(request.error);tx.oncomplete=()=>{db.close();resolve();};tx.onabort=()=>{db.close();reject(tx.error);};};
    }));
    await page.locator('#close-save-slots').click();
    await page.reload();
    await page.locator('[data-ui-node="new_game"]').waitFor({state:'visible',timeout:15000});
    await page.locator('[data-ui-node="new_game"]').click();
    await page.locator('#save-slots').click();
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(2)')?.textContent.includes('손상된 전체 저장'),null,{timeout:10000});
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li')?.textContent.includes('전체 체크포인트 · b'),null,{timeout:10000});
    const visibleHealthySlot=page.locator('#save-slot-list li').nth(0),visibleCorruptSlot=page.locator('#save-slot-list li').nth(1);
    const overwriteButton=visibleHealthySlot.getByRole('button',{name:'전체 저장 덮어쓰기'});
    if(!await overwriteButton.isEnabled())throw new Error('a malformed slot hid or disabled a healthy saved slot');
    const overwriteBefore=await readFullSlot(1);
    await overwriteButton.click();
    if(overwriteConfirmations!==1)throw new Error('saving over a healthy checkpoint did not request confirmation');
    const overwriteAfter=await readFullSlot(1);
    if(overwriteAfter?.checkpoint!==overwriteBefore?.checkpoint||overwriteAfter?.savedAt!==overwriteBefore?.savedAt)throw new Error('dismissing overwrite confirmation changed the healthy checkpoint');
    const corruptSaveButton=visibleCorruptSlot.getByRole('button',{name:'손상된 저장 삭제 후 저장'});
    if(await corruptSaveButton.isEnabled())throw new Error('corrupt slot was save-enabled instead of requiring deletion');
    await visibleCorruptSlot.getByRole('button',{name:'손상된 전체 저장 삭제'}).click();
    const corruptDeleteStatus=await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.trim()||null,null,{timeout:10000}).then(handle=>handle.jsonValue());
    if(corruptDeleteStatus!=='슬롯 2의 전체 저장을 삭제했습니다.')throw new Error('deleting the malformed slot failed: '+corruptDeleteStatus);
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(2)')?.textContent.includes('비어 있음'),null,{timeout:10000});
    if(!(await visibleHealthySlot.textContent()).includes('전체 체크포인트 · b'))throw new Error('deleting the corrupt slot also hid the healthy checkpoint');
    secondPage=await context.newPage();
    const secondErrors=[];
    secondPage.on('pageerror',error=>secondErrors.push(error.message));
    secondPage.on('console',message=>{if(message.type()==='error')secondErrors.push(message.text());});
    secondPage.on('dialog',dialog=>dialog.accept());
    await secondPage.goto(`http://127.0.0.1:${address.port}/progress.html`);
    await secondPage.locator('[data-ui-node="new_game"]').waitFor({state:'visible',timeout:15000});
    await secondPage.locator('[data-ui-node="new_game"]').click();
    try{await secondPage.locator('#save-slots').waitFor({state:'visible',timeout:15000});}
    catch(error){throw new Error('checkpoint controls were not initialized in the second tab: '+JSON.stringify(await secondPage.evaluate(()=>({state:document.querySelector('#state')?.textContent,progress:document.querySelector('#progress-status')?.textContent,saveSlotsHidden:document.querySelector('#save-slots')?.hidden})))+'; '+secondErrors.join('\n')+'; '+error.message);}
    await secondPage.locator('#save-slots').click();
    await secondPage.waitForFunction(()=>{const button=document.querySelector('#save-slot-list li:nth-child(3) button');return !!button&&!button.disabled;},null,{timeout:10000});
    await secondPage.locator('#save-slot-list li').nth(2).getByRole('button',{name:'전체 체크포인트 저장'}).click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent==='슬롯 3에 전체 체크포인트를 저장했습니다.',null,{timeout:15000});
    const otherTabRecord=await readFullSlot(3,secondPage);
    if(!otherTabRecord)throw new Error('second tab did not create its checkpoint');
    await page.locator('#save-slot-list li').nth(2).getByRole('button',{name:'전체 체크포인트 저장'}).click();
    await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.includes('다른 탭에서 저장 슬롯이 바뀌었습니다.'),null,{timeout:15000});
    const afterStaleSave=await readFullSlot(3);
    if(afterStaleSave?.checkpoint!==otherTabRecord.checkpoint||afterStaleSave?.savedAt!==otherTabRecord.savedAt)
      throw new Error('a stale first-tab list overwrote a checkpoint saved by another tab');
    if(secondErrors.length)throw new Error('second tab reported a browser error: '+secondErrors.join('\n'));
    await page.locator('#save-slot-list li').nth(0).getByRole('button',{name:'전체 상태 불러오기'}).click();
    await page.waitForFunction(()=>document.querySelector('#progress-status')?.textContent==='전체 체크포인트에서 이어 합니다.');
    if(await page.locator('#level').textContent()!=='유적')throw new Error('manual slot did not restore the saved current level');
    await page.locator('#save-slots').click();
    await page.locator('#save-slot-list li').nth(1).getByRole('button',{name:'전체 체크포인트 저장'}).click();
    await page.waitForFunction(async()=>await new Promise(resolve=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onsuccess=()=>{const request=open.result.transaction('slots').objectStore('slots').get(['123e4567-e89b-42d3-a456-426614174000',2]);request.onsuccess=()=>resolve(request.result?.visits?.b?.logic?.variables?.['game:actorRefs']?.length===2);};
    }));
    const restoredSlot=await readFullSlot(2);
    const restoredRefs=restoredSlot.visits.b.logic.variables['game:actorRefs'];
    if(restoredRefs.length!==actorRefs.length||restoredRefs.some((value,index)=>value?.actorId!==actorRefs[index]?.actorId||value?.levelId!==actorRefs[index]?.levelId||value?.generation!==actorRefs[index]?.generation||value?.session!==restoredSlot.sourceSession))
      throw new Error('loading a full checkpoint did not rebase the typed actor reference into its restored runtime session');
    await secondPage.locator('#close-save-slots').click();
    await secondPage.locator('#save-slots').click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(2)')?.textContent.includes('전체 체크포인트 · b'),null,{timeout:10000});
    await secondPage.locator('#save-slot-list li').nth(1).getByRole('button',{name:'전체 저장 삭제'}).click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent==='슬롯 2의 전체 저장을 삭제했습니다.',null,{timeout:15000});
    if(await readFullSlot(2,secondPage))throw new Error('second tab did not delete its checkpoint');
    acceptOverwriteConfirmation=true;
    await page.locator('#save-slot-list li').nth(1).getByRole('button',{name:'전체 저장 덮어쓰기'}).click();
    acceptOverwriteConfirmation=false;
    await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.includes('다른 탭에서 저장 슬롯이 바뀌었습니다.'),null,{timeout:15000});
    if(await readFullSlot(2))throw new Error('a stale tab recreated a checkpoint deleted by another tab');
    if(!(await page.locator('#save-slot-list li').nth(1).textContent()).includes('비어 있음'))throw new Error('stale overwrite did not refresh the deleted slot row');
    if(secondErrors.length)throw new Error('second tab reported a browser error: '+secondErrors.join('\n'));
    await page.locator('#close-save-slots').click();
    await page.locator('#save-slots').click();
    await page.locator('#save-slot-list li').nth(0).getByRole('button',{name:'전체 저장 삭제'}).click();
    await page.waitForFunction(async()=>await new Promise(resolve=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onsuccess=()=>{const request=open.result.transaction('slots').objectStore('slots').get(['123e4567-e89b-42d3-a456-426614174000',1]);request.onsuccess=()=>resolve(!request.result);};
    }));
    await page.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(1)')?.textContent.includes('비어 있음'),null,{timeout:10000});
    const raceState=await page.evaluate(()=>{
      const row=document.querySelector('#save-slot-list li:nth-child(1)'),save=[...row.querySelectorAll('button')].find(button=>button.textContent==='전체 체크포인트 저장');
      if(!save)throw new Error('empty first slot has no checkpoint save button');
      save.click();
      return {clearDisabled:document.querySelector('#clear-save-slots').disabled,otherSlotDisabled:[...document.querySelectorAll('#save-slot-list li button')].every(button=>button.disabled)};
    });
    if(!raceState.clearDisabled||!raceState.otherSlotDisabled)throw new Error('slot delete/clear controls remained enabled during an in-flight save');
    await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent==='슬롯 1에 전체 체크포인트를 저장했습니다.',null,{timeout:15000});
    await secondPage.locator('#close-save-slots').click();
    await secondPage.locator('#save-slots').click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slot-list li:nth-child(3)')?.textContent.includes('전체 체크포인트'),null,{timeout:10000});
    await secondPage.locator('#save-slot-list li').nth(2).getByRole('button',{name:'전체 저장 삭제'}).click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent==='슬롯 3의 전체 저장을 삭제했습니다.',null,{timeout:15000});
    if(await readFullSlot(3,secondPage))throw new Error('second tab did not delete its checkpoint before the stale clear attempt');
    await page.locator('#clear-save-slots').click();
    await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.includes('다른 탭에서 저장 슬롯이 바뀌었습니다.'),null,{timeout:15000});
    if(!(await page.locator('#save-slot-list li').nth(0).textContent()).includes('전체 체크포인트 · b'))throw new Error('stale clear removed a checkpoint after another tab changed the slots');
    if(!(await page.locator('#save-slot-list li').nth(2).textContent()).includes('비어 있음'))throw new Error('stale clear did not refresh the deleted slot row');
    await page.locator('#clear-save-slots').click();
    const clearFeedback=await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.trim()==='모든 저장 슬롯을 삭제했습니다.'? '모든 저장 슬롯을 삭제했습니다.':null,null,{timeout:15000}).then(handle=>handle.jsonValue());
    if(clearFeedback!=='모든 저장 슬롯을 삭제했습니다.')throw new Error('clearing browser save slots failed: '+clearFeedback+'; '+JSON.stringify(await page.evaluate(()=>({progress:document.querySelector('#progress-status')?.textContent,level:document.querySelector('#level')?.textContent}))));
    await secondPage.evaluate(()=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onerror=()=>reject(open.error);open.onsuccess=()=>{const db=open.result,tx=db.transaction('state','readwrite'),request=tx.objectStore('state').put({gameId:'123e4567-e89b-42d3-a456-426614174000',version:99,revision:1});request.onerror=()=>reject(request.error);tx.oncomplete=()=>{db.close();resolve();};tx.onabort=()=>{db.close();reject(tx.error);};};
    }));
    await secondPage.locator('#close-save-slots').click();
    await secondPage.locator('#save-slots').click();
    const corruptMetadataStatus=await secondPage.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.trim()||null,null,{timeout:10000}).then(handle=>handle.jsonValue());
    if(!corruptMetadataStatus.includes('브라우저 슬롯 변경 기록이 손상되었습니다.'))throw new Error('corrupt metadata was not surfaced to the player: '+corruptMetadataStatus+'; '+secondErrors.join('\n'));
    await secondPage.locator('#clear-save-slots').click();
    await secondPage.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent==='모든 저장 슬롯을 삭제했습니다.',null,{timeout:15000});
    await page.locator('#save-slot-list li').nth(0).getByRole('button',{name:'전체 체크포인트 저장'}).click();
    await page.waitForFunction(()=>document.querySelector('#save-slots-status')?.textContent.includes('다른 탭에서 저장 슬롯이 바뀌었습니다.'),null,{timeout:15000});
    if(await readFullSlot(1))throw new Error('stale revision-1 tab recreated a slot after corrupt-metadata recovery Clear All');
    await secondPage.close();secondPage=null;
    const remainingKeys=await page.evaluate(()=>new Promise((resolve,reject)=>{
      const open=indexedDB.open('vibereal-html-savegame-v1',3);open.onerror=()=>reject(open.error);open.onsuccess=()=>{const db=open.result,tx=db.transaction('slots','readonly'),request=tx.objectStore('slots').index('gameId').getAllKeys('123e4567-e89b-42d3-a456-426614174000');
        request.onsuccess=()=>resolve(request.result);request.onerror=()=>reject(request.error);tx.oncomplete=()=>db.close();tx.onabort=()=>{db.close();reject(tx.error);};};
    }));
    if(remainingKeys.length)throw new Error('Clear All left checkpoint records behind: '+JSON.stringify(remainingKeys));
    if(errors.length)throw new Error(errors.join('\n'));
    process.stdout.write('PASS: Go-exported HTML runs explicit-script and likely-script RTL, explicit LTR, logical text alignment, title/dialogue and portal flows, manual slots, and ordered Game UI project-function actions in Chromium.\n');
  }finally{
    await browser?.close();
    if(server)await new Promise(resolve=>server.close(resolve));
    fs.rmSync(directory,{recursive:true,force:true});
  }
}

main().catch(error=>{process.stderr.write((error.stack||String(error))+'\n');process.exitCode=1;});
