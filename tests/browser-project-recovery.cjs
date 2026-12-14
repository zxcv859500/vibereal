'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');
const dataDir=process.env.VIBEREAL_DATA_DIR;
if(!dataDir)throw new Error('Set VIBEREAL_DATA_DIR to the isolated test app data folder.');

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  const browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{}),args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']});
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('dialog',dialog=>dialog.accept());
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    const first=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json();
      const scene=VibeEngine.starter('grove');
      scene.name='복구 전 프로젝트';
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({scene,baseRevision:current.revision})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(first,{ok:true,error:''},'the initial project must be saved to app storage');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="project-recovery"]').click();
    await page.locator('#project-recovery-dialog[open]').waitFor();
    await page.waitForFunction(()=>!document.querySelector('#project-recovery-status')?.textContent.includes('불러오는 중'),null,{timeout:10000});
    assert.match(await page.locator('#project-recovery-status').innerText(),/현재 프로젝트를 읽을 수 있습니다/);
    await page.locator('#project-checkpoint-name').fill('첫 복구 지점');
    await page.locator('#project-checkpoint-create').click();
    await page.locator('.project-recovery-item').filter({hasText:'첫 복구 지점'}).waitFor();
    assert.match(await page.locator('.project-recovery-item').filter({hasText:'첫 복구 지점'}).innerText(),/복구 지점/);
    await page.locator('.project-recovery-item').filter({hasText:'첫 복구 지점'}).getByRole('button',{name:'삭제'}).click();
    await page.locator('.project-recovery-item').filter({hasText:'첫 복구 지점'}).waitFor({state:'detached'});
    await page.locator('#project-recovery-dialog [data-close]').last().click();

    const changed=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json();
      const scene=current.scene;
      scene.name='현재 프로젝트';
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({scene,baseRevision:current.revision})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(changed,{ok:true,error:''},'the replacement save must create an automatic generation');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="project-recovery"]').click();
    await page.locator('#project-recovery-dialog[open]').waitFor();
    await page.waitForFunction(()=>!document.querySelector('#project-recovery-status')?.textContent.includes('불러오는 중'),null,{timeout:10000});
    const generation=page.locator('.project-recovery-item').filter({hasText:'자동 저장 세대'}).first();
    await generation.waitFor();
    await generation.getByRole('button',{name:'복구'}).click();
    await page.waitForFunction(()=>document.querySelector('#project-title')?.textContent==='복구 전 프로젝트',{},{timeout:15000}).catch(()=>{});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).scene?.name)==='복구 전 프로젝트',{},{timeout:15000});

    const changedAgain=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json();
      current.scene.name='손상 전 프로젝트';
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({scene:current.scene,baseRevision:current.revision})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(changedAgain,{ok:true,error:''});
    await fs.writeFile(path.join(dataDir,'project.json'),'{broken project bytes');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="project-recovery"]').click();
    await page.locator('#project-recovery-dialog[open]').waitFor();
    await page.waitForFunction(()=>!document.querySelector('#project-recovery-status')?.textContent.includes('불러오는 중'),null,{timeout:10000});
    assert.match(await page.locator('#project-recovery-status').innerText(),/현재 저장본을 읽을 수 없습니다/);
    await page.locator('.project-recovery-item').filter({hasText:'자동 저장 세대'}).first().getByRole('button',{name:'복구'}).click();
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).scene?.name)==='복구 전 프로젝트',{},{timeout:15000});
    assert.deepEqual(errors,[],'browser project recovery raised an exception');
    console.log('Browser project recovery passed: named checkpoint create/delete, automatic-generation restore, and recovery over corrupt current project.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
