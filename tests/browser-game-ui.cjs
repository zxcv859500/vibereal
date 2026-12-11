'use strict';
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),http=require('node:http');
const {spawnSync}=require('node:child_process');
const {chromium}=require('playwright');

const root=path.resolve(__dirname,'..');

function exportFixture(directory){
  const file=path.join(directory,'game.html');
  const result=spawnSync('go',['test','./internal/studio','-run','^TestWriteGameUISampleHTMLForBrowser$','-count=1'],{
    cwd:root,encoding:'utf8',timeout:120000,
    env:{...process.env,VIBEREAL_BROWSER_HTML_OUT:file},
  });
  if(result.stdout)process.stdout.write(result.stdout);
  if(result.stderr)process.stderr.write(result.stderr);
  if(result.error||result.status!==0)throw result.error||new Error('Go HTML export fixture failed with status '+result.status);
  if(!fs.existsSync(file))throw new Error('Go HTML exporter did not create the browser fixture');
  return fs.readFileSync(file,'utf8');
}

async function main(){
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'vibereal-game-ui-browser-'));
  let browser,server;
  try{
    const html=exportFixture(directory);
    const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':undefined);
    browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{}),args:['--no-sandbox','--disable-gpu']});
    server=http.createServer((_request,response)=>{
      response.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store'});
      response.end(html);
    });
    await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
    const address=server.address();
    const page=await browser.newPage({viewport:{width:1280,height:720}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(`http://127.0.0.1:${address.port}/game.html`);
    const button=id=>page.locator('button[data-ui-node="'+id+'"]');
    await button('new_game').waitFor({state:'visible',timeout:15000});
    if(await button('quest_talk').isVisible())throw new Error('title phase exposed gameplay HUD before New Game');
    await button('new_game').click();
    await button('quest_talk').waitFor({state:'visible',timeout:15000});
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
    if(errors.length)throw new Error(errors.join('\n'));
    process.stdout.write('PASS: Go-exported GAME-03 HTML opens at title, starts and resets sessions, returns to title, passes nonmodal clicks to the game canvas, opens/closes details, applies accept/decline actions, branches both outcomes, resumes, and restarts gameplay\n');
  }finally{
    await browser?.close();
    if(server)await new Promise(resolve=>server.close(resolve));
    fs.rmSync(directory,{recursive:true,force:true});
  }
}

main().catch(error=>{process.stderr.write((error.stack||String(error))+'\n');process.exitCode=1;});
