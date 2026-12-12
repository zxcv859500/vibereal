'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const http=require('node:http');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  let server;
  try{
    const page=await browser.newPage({acceptDownloads:true,viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="camera-settings"]').click();
    await page.locator('#project-camera-dialog[open]').waitFor();
    await page.locator('#project-camera-mode').selectOption('topDown');
    await page.locator('#project-camera-apply').click();
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),undefined,{timeout:15000});
    const saved=await page.evaluate(async()=>(await(await fetch('/api/project')).json()).game);
    assert.equal(saved.version,24);
    assert.equal(saved.defaultCameraMode,'topDown');
    assert.equal(saved.levels.length,1,'a single scene is wrapped as a project so its setting has a portable owner');
    const context=page.context(),bundle=await context.request.post(new URL('/api/project/bundle',url).href,{data:saved,headers:{'content-type':'application/json'}});
    assert.equal(bundle.status(),200);
    const unpacked=await context.request.post(new URL('/api/project/unbundle',url).href,{data:await bundle.body(),headers:{'content-type':'application/zip'}});
    assert.equal(unpacked.status(),200);
    assert.equal((await unpacked.json()).defaultCameraMode,'topDown','portable project bundles preserve the default');

    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="camera-settings"]').click();
    assert.equal(await page.locator('#project-camera-mode').inputValue(),'topDown','the authored selection survives app reload');
    await page.locator('#project-camera-dialog [data-close]').first().click();

    const downloadPromise=page.waitForEvent('download');
    await page.locator('#export').click();
    const download=await downloadPromise,downloadPath=await download.path();
    assert.equal(await download.failure(),null);
    const html=await fs.readFile(downloadPath,'utf8');
    const match=html.match(/\nconst scene=(.*?);\nconst gameUI=/s);
    assert(match,'the exported HTML contains a runtime scene payload');
    const runtime=JSON.parse(match[1]);
    assert.equal(runtime.version,13,'HTML uses its supported runtime project format');
    assert.equal(runtime.defaultPlayerCameraMode,'topDown','export retains the project camera default');
    assert.match(html,/defaultCameraMode:scene\.defaultPlayerCameraMode/);
    assert.match(html,/id="reset-camera-mode"/);
    server=http.createServer((request,response)=>{response.writeHead(200,{'content-type':'text/html; charset=utf-8'});response.end(html);});
    await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
    const gamePage=await browser.newPage({viewport:{width:1280,height:800}});
    try{
      await gamePage.goto(`http://127.0.0.1:${server.address().port}/game.html`,{waitUntil:'domcontentloaded'});
      await gamePage.locator('#input-settings').waitFor({timeout:15000});
      await gamePage.locator('#input-settings').click();
      assert.equal(await gamePage.locator('#player-camera-mode').inputValue(),'topDown','the actual exported player starts at the authored default');
      await gamePage.locator('#reset-camera-mode').click();
      assert.equal(await gamePage.locator('#player-camera-mode').inputValue(),'topDown','the player reset action restores the authored default');
    }finally{await gamePage.close();}
    assert.deepEqual(errors,[]);
    console.log('PASS authored camera setting saves as project format 24, survives reload, and reaches exported HTML as the player default');
  }finally{
    if(server?.listening)await new Promise(resolve=>server.close(resolve));
    await browser.close();
  }
}

main().catch(error=>{console.error(error);process.exitCode=1;});
