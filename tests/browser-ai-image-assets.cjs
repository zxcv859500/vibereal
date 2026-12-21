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
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[],prompts=[],textureRequests=[],projectWrites=[];
    const generatedEncoded=await page.evaluate(()=>{const canvas=document.createElement('canvas');canvas.width=2;canvas.height=2;const context=canvas.getContext('2d');context.fillStyle='#4772a1';context.fillRect(0,0,2,2);return canvas.toDataURL('image/png').split(',')[1];});
    let announceDeferredPrompt,releaseDeferredPrompt;
    const deferredPromptRequested=new Promise(resolve=>{announceDeferredPrompt=resolve;});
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
      assert.deepEqual(Object.keys(body),body.textureMap?['prompt','textureMap']:['prompt'],'generation must send only the explicit prompt and map type, never project data');
      prompts.push(body.prompt);
      textureRequests.push(body.textureMap||null);
      if(body.prompt==='stale response candidate'){
        announceDeferredPrompt();
        await new Promise(resolve=>{releaseDeferredPrompt=resolve;});
      }
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({
        png:generatedEncoded,model:'gpt-image-1',creator:'OpenAI',creationTool:'OpenAI Images API · gpt-image-1',
        sourceUrl:'https://api.openai.com/v1/images/generations',width:2,height:2,
      })});
    });
    await page.goto(url,{waitUntil:'domcontentloaded'});
    const seeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json();
      const scene=window.VibeEngine.starter('grove'),rock=scene.objects.find(item=>item.type==='rock');delete scene.assets;
      const mesh={id:'ai-base-color-mesh',name:'AI 기본색 테스트 메시',kind:'mesh',model:{name:'ai-base-color.obj',vertices:[-.5,0,0,.5,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,.5,1]}};
      const noUVMesh={id:'ai-base-color-mesh-no-uv',name:'UV 없는 테스트 메시',kind:'mesh',model:{name:'ai-no-uv.obj',vertices:[-.5,0,0,.5,0,0,0,1,0],indices:[0,1,2]}};
      const noUVRock={...rock,id:'rock-ai-no-uv',name:'UV 없는 바위',x:3,assetId:noUVMesh.id};
      rock.assetId=mesh.id;
      scene.objects.push(noUVRock);
      const game={version:35,name:'AI 이미지 테스트',startLevelId:'level-ai-image',activeLevelId:'level-ai-image',assets:[mesh,noUVMesh],levels:[{id:'level-ai-image',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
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
      return game.version===36&&game.assets?.some(asset=>asset.kind==='image'&&asset.name==='푸른 수정');
    },null,{timeout:15000});
    const first=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(first?.assets?.filter(asset=>asset.kind==='image').length,1,`generated image project was not persisted: ${JSON.stringify(first)}; save=${await page.locator('#save-state').innerText()}; writes=${JSON.stringify(projectWrites)}; toast=${await page.locator('#toast-message').innerText()}`);
    const image=first.assets.find(asset=>asset.kind==='image');
    assert.equal(image.kind,'image');
    assert.equal(image.png,generatedEncoded);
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
    const reopened=(await unbundled.json()).assets.find(asset=>asset.kind==='image');
    assert.equal(reopened.id,image.id);assert.equal(reopened.license,image.license);assert.equal(reopened.sourceUrl,image.sourceUrl);assert.equal(reopened.png,image.png);

    await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json(),game=current.game;
      game.assets.find(asset=>asset.kind==='image').tags.push('reviewed');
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
      const images=assets.filter(asset=>asset.kind==='image');return images.length===1&&images[0].id===id&&images[0].name===name&&images[0].license==='OpenAI 사용 조건 재확인'&&images[0].tags.includes('reviewed');
    },{id:image.id,name:'푸른 수정 밤 버전'},{timeout:15000});
    assert.deepEqual(prompts,['2D game inventory icon, blue crystal','same asset, night palette']);
    await page.locator('#undo').click();
    await page.waitForFunction(async({id})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets;
      const images=assets.filter(asset=>asset.kind==='image');return images.length===1&&images[0].id===id&&images[0].name==='푸른 수정'&&images[0].license==='OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용'&&images[0].tags.includes('reviewed');
    },{id:image.id},{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async({id})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets;
      const images=assets.filter(asset=>asset.kind==='image');return images.length===1&&images[0].id===id&&images[0].name==='푸른 수정 밤 버전'&&images[0].license==='OpenAI 사용 조건 재확인';
    },{id:image.id},{timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="ai-image-assets"]').click();
    await page.locator('#ai-image-dialog[open]').waitFor();
    await page.locator('#ai-image-prompt').fill('stale response candidate');
    await page.locator('#ai-image-generate').click();
    await deferredPromptRequested;
    await page.locator('#ai-image-prompt').fill('replacement prompt after request');
    assert.equal(await page.locator('#ai-image-save').isDisabled(),true,'changing prompt during generation must keep an older result unsaveable');
    releaseDeferredPrompt();
    await page.waitForFunction(()=>document.querySelector('#ai-image-error').innerText.includes('이전 결과를 버렸습니다.'));
    assert.equal(await page.locator('#ai-image-preview').isVisible(),false,'a response for an old prompt must not become a preview');
    assert.equal(await page.locator('#ai-image-save').isDisabled(),true,'a response for an old prompt must not become saveable');
    await page.locator('#ai-image-generate').click();
    await page.locator('#ai-image-preview').waitFor({state:'visible'});
    assert.equal(await page.locator('#ai-image-save').isEnabled(),true,'the new prompt can produce a fresh saveable result');
    await page.locator('#ai-image-prompt').fill('edited after preview');
    assert.equal(await page.locator('#ai-image-preview').isVisible(),false,'editing the prompt after a response must hide its stale preview');
    assert.equal(await page.locator('#ai-image-save').isDisabled(),true,'editing the prompt after a response must invalidate its save action');
    await page.locator('#ai-image-dialog [data-close]').first().click();
    await page.waitForFunction(()=>!document.querySelector('#ai-image-dialog').open);
    assert.deepEqual(prompts,['2D game inventory icon, blue crystal','same asset, night palette','stale response candidate','replacement prompt after request']);
    const meshObjectID=await page.evaluate(async()=> (await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels[0].scene.objects.find(item=>item.assetId==='ai-base-color-mesh').id);
    await page.locator('.object-row[data-id="'+meshObjectID+'"]').click();
    const applyTexture=page.getByRole('button',{name:'AI 기본색 텍스처 생성'});
    assert.equal(await applyTexture.isEnabled(),true,'AI base-color generation is available for UV meshes');
    await applyTexture.click();
    await page.locator('#ai-image-dialog[open]').waitFor();
    assert.equal(await page.locator('#ai-image-title-text').innerText(),'AI 기본색 텍스처');
    assert.equal(await page.locator('#ai-image-target').isVisible(),false,'material texture mode does not offer image replacement');
    assert.match(await page.locator('#ai-image-material-note').innerText(),/tangent-space RGB/,'normal map channel semantics are explicit');
    await page.locator('#ai-image-prompt').fill('flat hand-painted mossy stone surface for a game material');
    await page.locator('#ai-image-generate').click();
    await page.locator('#ai-image-preview').waitFor({state:'visible'});
    await page.locator('#ai-image-name').fill('이끼 낀 돌 기본색');
    await page.locator('#ai-image-license').fill('OpenAI 사용 조건 확인 · 프로젝트 내 재질 사용 허용');
    const materialSave=page.waitForResponse(response=>response.url().endsWith('/api/project')&&response.request().method()==='PUT');
    await page.locator('#ai-image-save').click();
    const materialSaveResponse=await materialSave;
    assert.equal(materialSaveResponse.status(),200,'the project must accept the image and material reference atomically');
    await page.waitForFunction(async()=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets,mesh=assets.find(asset=>asset.id==='ai-base-color-mesh');
      return Boolean(mesh?.baseColorImageId&&assets.some(asset=>asset.id===mesh.baseColorImageId&&asset.name==='이끼 낀 돌 기본색'));
    },null,{timeout:15000});
    const textureState=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    const textureMesh=textureState.assets.find(asset=>asset.id==='ai-base-color-mesh'),texture=textureState.assets.find(asset=>asset.id===textureMesh.baseColorImageId);
    assert.ok(texture,`generated base-color image is missing from project: ${JSON.stringify(textureMesh)}; assets=${JSON.stringify(textureState.assets.map(asset=>({id:asset.id,kind:asset.kind,name:asset.name})))}`);
    assert.equal(texture.license,'OpenAI 사용 조건 확인 · 프로젝트 내 재질 사용 허용');
    assert.equal(texture.creator,'OpenAI');assert.deepEqual(texture.tags,['ai-generated']);
    assert.deepEqual(prompts,['2D game inventory icon, blue crystal','same asset, night palette','stale response candidate','replacement prompt after request','flat hand-painted mossy stone surface for a game material']);
    assert.deepEqual(textureRequests,[null,null,null,null,'baseColor']);
    await page.locator('#undo').click();
    await page.waitForFunction(async()=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets,mesh=assets.find(asset=>asset.id==='ai-base-color-mesh');
      return !mesh?.baseColorImageId&&assets.filter(asset=>asset.kind==='image').length===1;
    },null,{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async({imageID})=>{
      const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets,mesh=assets.find(asset=>asset.id==='ai-base-color-mesh');
      return mesh?.baseColorImageId===imageID&&assets.some(asset=>asset.id===imageID);
    },{imageID:texture.id},{timeout:15000});
    const bundlePayload=JSON.stringify(textureState);
    const textureBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:bundlePayload,headers:{'content-type':'application/json'}});
    assert.equal(textureBundle.status(),200,'generated texture and mesh reference must use ordinary bundle export');
    const textureUnbundle=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await textureBundle.body(),headers:{'content-type':'application/zip'}});
    const bundledGame=await textureUnbundle.json(),bundledMesh=bundledGame.assets.find(asset=>asset.id==='ai-base-color-mesh');
    assert.equal(textureUnbundle.status(),200);assert.ok(bundledMesh.baseColorImageId,`bundle lost material map: ${JSON.stringify(bundledGame.assets.map(asset=>({id:asset.id,kind:asset.kind,name:asset.name,baseColorImageId:asset.baseColorImageId})))}`);
    const bundledTexture=bundledGame.assets.find(asset=>asset.id===bundledMesh.baseColorImageId);
    assert.ok(bundledTexture,`bundle lost the referenced image: ${JSON.stringify(bundledGame.assets.map(asset=>({id:asset.id,kind:asset.kind,name:asset.name})))}`);
    assert.equal(bundledTexture.png,generatedEncoded);
    for(const mapCase of [
      {field:'normalImageId',map:'normal',button:'AI 법선 텍스처 생성',title:'AI 법선 텍스처',name:'AI 법선 맵'},
      {field:'metalRoughnessImageId',map:'metalRoughness',button:'AI 금속·거칠기 텍스처 생성',title:'AI 금속·거칠기 텍스처',name:'AI packed metal roughness'},
    ]){
      await page.getByRole('button',{name:mapCase.button}).click();
      await page.locator('#ai-image-dialog[open]').waitFor();
      assert.equal(await page.locator('#ai-image-title-text').innerText(),mapCase.title);
      await page.locator('#ai-image-prompt').fill('repeatable game material surface');
      await page.locator('#ai-image-generate').click();
      await page.locator('#ai-image-preview').waitFor({state:'visible'});
      await page.locator('#ai-image-name').fill(mapCase.name);
      await page.locator('#ai-image-license').fill('OpenAI 사용 조건 확인 · 프로젝트 내 재질 사용 허용');
      const save=page.waitForResponse(response=>response.url().endsWith('/api/project')&&response.request().method()==='PUT',{timeout:15000}).catch(async error=>{
        throw new Error(`${mapCase.map} save request missing: ${error.message}; dialog=${await page.locator('#ai-image-dialog').evaluate(node=>node.open)}; buttonDisabled=${await page.locator('#ai-image-save').isDisabled()}; formError=${await page.locator('#ai-image-error').innerText()}; toast=${await page.locator('#toast-message').innerText()}; state=${await page.locator('#save-state').innerText()}`);
      });
      await page.locator('#ai-image-save').click();
      assert.equal((await save).status(),200,`${mapCase.map} image and mesh reference must save atomically`);
      await page.waitForFunction(async({field,name})=>{
        const assets=(await(await fetch('/api/project',{cache:'no-store'})).json()).game.assets,mesh=assets.find(asset=>asset.id==='ai-base-color-mesh');
        return Boolean(mesh?.[field]&&assets.some(asset=>asset.id===mesh[field]&&asset.name===name));
      },{field:mapCase.field,name:mapCase.name},{timeout:15000});
      assert.equal(textureRequests.at(-1),mapCase.map,`${mapCase.field} must request its corresponding map type`);
    }
    assert.deepEqual(prompts,['2D game inventory icon, blue crystal','same asset, night palette','stale response candidate','replacement prompt after request','flat hand-painted mossy stone surface for a game material','repeatable game material surface','repeatable game material surface']);
    const noUVObjectID=await page.evaluate(async()=> (await(await fetch('/api/project',{cache:'no-store'})).json()).game.levels[0].scene.objects.find(item=>item.assetId==='ai-base-color-mesh-no-uv').id);
    await page.locator('.object-row[data-id="'+noUVObjectID+'"]').click();
    const noUVGeneration=page.getByRole('button',{name:'AI 기본색 텍스처 생성'});
    assert.equal(await noUVGeneration.isEnabled(),false,'AI base-color assignment is unavailable without mesh UVs');
    assert.match(await noUVGeneration.getAttribute('title'),/UV 좌표/,'the reason the control is disabled is explained');
    assert.equal(await page.getByRole('button',{name:'AI 법선 텍스처 생성'}).isDisabled(),true,'normal generation is unavailable without mesh UVs');
    assert.equal(await page.getByRole('button',{name:'AI 금속·거칠기 텍스처 생성'}).isDisabled(),true,'metal-roughness generation is unavailable without mesh UVs');
    assert.deepEqual(errors,[],'the browser editor raised an exception during image and material texture generation');
    console.log('Browser AI image flow passed: prompt/map-only requests, stale-prompt response invalidation, privacy/cost notice, preview, required usage terms, provenance, portable bundle, stable-ID replacement, metadata preservation, save, undo/redo, and direct base-color/normal/packed metal-roughness material application.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
