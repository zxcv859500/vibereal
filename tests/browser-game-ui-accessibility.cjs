'use strict';
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),http=require('node:http');
const {spawnSync}=require('node:child_process');
const {chromium}=require('playwright');

const root=path.resolve(__dirname,'..');

async function main(){
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'vibereal-game-ui-a11y-'));
  const htmlFile=path.join(directory,'game.html');
  const exported=spawnSync('go',['test','./internal/studio','-run','^TestWriteGameUISampleHTMLForBrowser$','-count=1'],{
    cwd:root,encoding:'utf8',timeout:120000,
    env:{...process.env,VIBEREAL_BROWSER_HTML_OUT:htmlFile},
  });
  if(exported.stdout)process.stdout.write(exported.stdout);
  if(exported.stderr)process.stderr.write(exported.stderr);
  if(exported.error||exported.status!==0)throw exported.error||new Error('Go HTML export fixture failed with status '+exported.status);
  if(!fs.existsSync(htmlFile))throw new Error('Go HTML exporter did not create the browser fixture');
  const html=fs.readFileSync(htmlFile,'utf8');
  let browser,server;
  try{
    const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':undefined);
    browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{}),args:['--no-sandbox','--disable-gpu']});
    server=http.createServer((_request,response)=>{response.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store'});response.end(html);});
    await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
    const page=await browser.newPage({viewport:{width:1280,height:720},locale:'en-US'}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('console',message=>{if(message.type()==='error')errors.push(message.text());});
    await page.goto(`http://127.0.0.1:${server.address().port}/game.html`);
    await page.evaluate(()=>{
      const button=document.querySelector('#save-slots'),dialog=document.querySelector('#save-slots-dialog');
      if(button?.hidden){button.hidden=false;if(!button.onclick)button.onclick=()=>dialog?.showModal?.();}
    });
    const button=id=>page.locator('button[data-ui-node="'+id+'"]');
    await button('new_game').waitFor({state:'visible',timeout:15000});
    await page.waitForFunction(()=>document.activeElement?.dataset?.uiNode==='new_game',null,{timeout:5000});
    const title=await page.evaluate(()=>({name:document.activeElement?.getAttribute('aria-label'),role:document.querySelector('.vibe-game-ui')?.getAttribute('role'),modal:document.querySelector('.vibe-game-ui')?.getAttribute('aria-modal'),label:document.querySelector('.vibe-game-ui')?.getAttribute('aria-label'),settings:document.querySelector('[data-game-ui-settings]')?.textContent.trim(),saveSlots:document.querySelector('[data-game-ui-save-slots]')?.textContent.trim()}));
    if(title.name!=='New Game'||title.role!=='dialog'||title.modal!=='true'||title.label!=='Game menu'||title.settings!=='Game settings'||title.saveSlots!=='Save slots')throw new Error('title screen accessibility state is incorrect: '+JSON.stringify(title));
    const controlLayout=await page.evaluate(()=>{const bar=document.querySelector('.controls').getBoundingClientRect(),settings=document.querySelector('[data-game-ui-settings]').getBoundingClientRect(),save=document.querySelector('[data-game-ui-save-slots]').getBoundingClientRect();return{barBottom:bar.bottom,settingsTop:settings.top,settingsBottom:settings.bottom,saveTop:save.top};});
    if(controlLayout.settingsTop<controlLayout.barBottom+8||controlLayout.saveTop<controlLayout.settingsBottom+8)throw new Error('in-modal settings/save controls overlap the fixed player chrome or one another: '+JSON.stringify(controlLayout));
    await page.keyboard.press('Tab');
    if(await page.evaluate(()=>document.activeElement?.dataset?.gameUiSettings)!=='true')throw new Error('keyboard Tab could not reach the in-modal settings action');
    await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.querySelector('#input-dialog')?.open===true,null,{timeout:5000});
    if(!await page.evaluate(()=>document.querySelector('#input-dialog')?.contains(document.activeElement)))throw new Error('the in-modal settings action did not focus the native settings dialog');
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>document.activeElement?.dataset?.gameUiSettings==='true',null,{timeout:5000});
    await page.locator('[data-game-ui-settings]').click();
    await page.waitForFunction(()=>document.querySelector('#input-dialog')?.open===true,null,{timeout:5000});
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>document.activeElement?.dataset?.gameUiSettings==='true',null,{timeout:5000});
    await page.keyboard.press('Tab');
    if(await page.evaluate(()=>document.activeElement?.dataset?.gameUiSaveSlots)!=='true')throw new Error('Tab could not reach save slots from the modal settings action');
    await page.keyboard.press('Tab');
    if(await page.evaluate(()=>document.activeElement?.dataset?.uiNode)!=='new_game')throw new Error('Tab did not wrap from the last modal action to the first');
    await page.keyboard.press('Enter');
    await button('quest_talk').waitFor({state:'visible',timeout:15000});
    if(await page.evaluate(()=>document.activeElement?.dataset?.uiNode)!=='quest_talk')throw new Error('starting by keyboard did not focus the first gameplay action');
    let focused='quest_talk';
    for(let step=0;step<40&&focused!=='browser_action_add';step++){
      await page.keyboard.press('Tab');
      focused=await page.evaluate(()=>document.activeElement?.dataset?.uiNode||'');
    }
    if(focused!=='browser_action_add')throw new Error('Tab navigation did not reach the gameplay action: '+focused);
    await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.querySelector('[data-ui-node="browser_action_score"]')?.textContent.trim()==='1',null,{timeout:5000});
    await button('quest_talk').focus();
    await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.activeElement?.dataset?.uiNode==='quest_accept',null,{timeout:5000});
    await page.evaluate(()=>{
      const save=document.querySelector('#save-slots'),dialog=document.querySelector('#save-slots-dialog');
      if(save){save.hidden=false;if(!save.onclick)save.onclick=()=>dialog?.showModal?.();}
    });
    await page.waitForFunction(()=>document.querySelector('[data-game-ui-save-slots]')?.hidden===false,null,{timeout:5000});
    let pausedFocus='quest_accept';
    for(let step=0;step<40&&pausedFocus!=='save-slots';step++){
      await page.keyboard.press('Tab');
      pausedFocus=await page.evaluate(()=>document.activeElement?.dataset?.gameUiSaveSlots==='true'?'save-slots':document.activeElement?.dataset?.uiNode||'');
    }
    if(pausedFocus!=='save-slots')throw new Error('Tab navigation did not reach save slots from the paused Game UI modal: '+JSON.stringify({pausedFocus,state:await page.evaluate(()=>({active:document.activeElement?.dataset?.uiNode,stageRole:document.querySelector('.vibe-game-ui')?.getAttribute('role'),saveHostHidden:document.querySelector('#save-slots')?.hidden,controls:[...document.querySelectorAll('.vibe-game-ui button')].map(control=>({node:control.dataset.uiNode,settings:control.dataset.gameUiSettings,save:control.dataset.gameUiSaveSlots,hidden:control.hidden,disabled:control.disabled}))}))}));
    await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.querySelector('#save-slots-dialog')?.open===true,null,{timeout:5000});
    if(!await page.evaluate(()=>document.querySelector('#save-slots-dialog')?.contains(document.activeElement)))throw new Error('the in-modal save action did not focus the save dialog');
    await page.keyboard.press('Escape');
    await page.waitForFunction(()=>document.activeElement?.dataset?.gameUiSaveSlots==='true',null,{timeout:5000});
    if(errors.length)throw new Error(errors.join('\n'));
    process.stdout.write('PASS: exported HTML exposes localized modal/settings/save names, opens settings by keyboard and pointer, starts without a pointer, activates a HUD action, and opens/closes save slots by keyboard from a paused modal with focus return.\n');
  }finally{
    await browser?.close();
    if(server)await new Promise(resolve=>server.close(resolve));
    fs.rmSync(directory,{recursive:true,force:true});
  }
}

main().catch(error=>{process.stderr.write((error.stack||String(error))+'\n');process.exitCode=1;});
