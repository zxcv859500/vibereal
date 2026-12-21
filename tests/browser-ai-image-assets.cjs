'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const path=require('node:path');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const png=await fs.readFile(path.join(__dirname,'../docs/windows-project-assets.png'));
  const encoded=png.toString('base64');
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[],prompts=[],projectWrites=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('request',request=>{if(request.url().endsWith('/api/project')&&request.method()==='PUT')projectWrites.push({body:request.postDataJSON()});});
    page.on('response',response=>{if(response.url().endsWith('/api/project')&&response.request().method()==='PUT')projectWrites.push({status:response.status()});});
    await page.route('**/api/settings',async route=>{
      if(route.request().method()==='GET')return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({provider:'openai',model:'gpt-image-1',endpoint:'https://api.openai.com/v1',hasKey:true,hasKeys:{openai:true}})});
      return route.continue();
    });
    await page.route('**/api/assets/generate-image',async route=>{
      const request=route.request();
      assert.equal(request.method(),'POST');
      const body=request.postDataJSON();
      assert.deepEqual(Object.keys(body),['prompt'],'generation must send only the explicit image prompt, never project data');
      prompts.push(body.prompt);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({
        png:encoded,model:'gpt-image-1',creator:'OpenAI',creationTool:'OpenAI Images API · gpt-image-1',
        sourceUrl:'https://api.openai.com/v1/images/generations',width:512,height:512,
      })});
    });
    await page.goto(url,{waitUntil:'domcontentloaded'});
    const seeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const scene=window.VibeEngine.starter('grove');delete scene.assets;
      const game={version:35,name:'AI 이미지 테스트',startLevelId:'level-ai-image',activeLevelId:'level-ai-image',assets:[],levels:[{id:'level-ai-image',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(seeded,{ok:true,error:''},'the server must accept the source project fixture');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    await page.locator('#project-menu-button').click();
    const menu=page.locator('[data-action="ai-image-assets"]');
    assert.equal(await menu.isDisabled(),false,'AI image generation must be available in browser project edit mode');
    await menu.click();
    await page.locator('#ai-image-dialog[open]').waitFor();
    assert.match(await page.locator('#ai-image-dialog .field-note').first().innerText(),/프로젝트 장면·파일·다른 에셋은 보내지 않습니다/,'the privacy boundary must be stated in the dialog');
    await page.locator('#ai-image-prompt').fill('2D game inventory icon, blue crystal');
    await page.locator('#ai-image-generate').click();
    await page.locator('#ai-image-preview').waitFor({state:'visible'});
    await page.locator('#ai-image-name').fill('푸른 수정');
    await page.locator('#ai-image-license').fill('OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용');
    await page.locator('#ai-image-save').click();
    await page.waitForFunction(()=>!document.querySelector('#ai-image-dialog').open,null,{timeout:5000});
    await page.waitForFunction(()=>['자동 저장됨','자동 저장 실패','다른 창에서 변경됨'].includes(document.querySelector('#save-state').lastElementChild.textContent),null,{timeout:15000});
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;
      return game.version===36&&game.assets?.length===1&&game.assets[0].name==='푸른 수정';
    },null,{timeout:15000});
    const first=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.ok(first?.assets?.length===1,`generated image project was not persisted: ${JSON.stringify(first)}; save=${await page.locator('#save-state').innerText()}; writes=${JSON.stringify(projectWrites)}; toast=${await page.locator('#toast-message').innerText()}`);
    const image=first.assets[0];
    assert.equal(image.kind,'image');
    assert.equal(image.png,encoded);
    assert.equal(image.license,'OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용');
    assert.equal(image.sourceUrl,'https://api.openai.com/v1/images/generations');
    assert.equal(image.creator,'OpenAI');
    assert.equal(image.creationTool,'OpenAI Images API · gpt-image-1');
    assert.deepEqual(image.tags,['ai-generated']);
    assert.equal(prompts.length,1);

    const bundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:first,headers:{'content-type':'application/json'}});
    assert.equal(bundle.status(),200,'generated assets must use the ordinary portable project pipeline');
    const unbundled=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await bundle.body(),headers:{'content-type':'application/zip'}});
    assert.equal(unbundled.status(),200,'the generated asset bundle must reopen');
    const reopened=(await unbundled.json()).assets[0];
    assert.equal(reopened.id,image.id);assert.equal(reopened.license,image.license);assert.equal(reopened.sourceUrl,image.sourceUrl);assert.equal(reopened.png,image.png);

    await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json(),game=current.game;
      game.assets[0].tags.push('reviewed');
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      if(!response.ok)throw new Error('could not seed preserved image metadata: '+await response.text());
    });
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="ai-image-assets"]').click();
    await page.locator('#ai-image-dialog[open]').waitFor();
    await page.locator('#ai-image-target').selectOption(image.id);
    assert.equal(await page.locator('#ai-image-save').innerText(),'기존 이미지 바꾸기','the save action must describe replacement when an existing image is selected');
    await page.locator('#ai-image-prompt').fill('same asset, night palette');
    await page.locator('#ai-image-generate').click();
    await page.locator('#ai-image-preview').waitFor({state:'visible'});
    await page.locator('#ai-image-name').fill('푸른 수정 밤 버전');
    await page.locator('#ai-image-license').fill('OpenAI 사용 조건 재확인');
    assert.equal(await page.locator('#ai-image-license').inputValue(),'OpenAI 사용 조건 재확인');
    await page.locator('#ai-image-save').click();
    await page.waitForFunction(async({id,name})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets;
      return assets.length===1&&assets[0].id===id&&assets[0].name===name&&assets[0].license==='OpenAI 사용 조건 재확인'&&assets[0].tags.includes('reviewed');
    },{id:image.id,name:'푸른 수정 밤 버전'},{timeout:15000});
    assert.deepEqual(prompts,['2D game inventory icon, blue crystal','same asset, night palette']);
    await page.locator('#undo').click();
    await page.waitForFunction(async({id})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets;
      return assets.length===1&&assets[0].id===id&&assets[0].name==='푸른 수정'&&assets[0].license==='OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용'&&assets[0].tags.includes('reviewed');
    },{id:image.id},{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async({id})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets;
      return assets.length===1&&assets[0].id===id&&assets[0].name==='푸른 수정 밤 버전'&&assets[0].license==='OpenAI 사용 조건 재확인';
    },{id:image.id},{timeout:15000});
    assert.deepEqual(errors,[],'the browser editor raised an exception during image generation');
    console.log('Browser AI image asset flow passed: prompt-only request, privacy/cost notice, preview, required usage terms, provenance, portable bundle round trip, stable-ID replacement, metadata preservation, save, undo, and redo.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
