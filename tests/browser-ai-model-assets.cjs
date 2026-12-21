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
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/api/settings',async route=>route.request().method()==='GET'?route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({provider:'openai',model:'fixture-model',endpoint:'https://api.openai.com/v1',hasKey:true,hasKeys:{openai:true}})}):route.continue());
    const vertices=[[.8,.8,.8],[-.8,-.8,.8],[-.8,.8,-.8],[.8,-.8,-.8]],triangles=[[0,2,1],[0,1,3],[0,3,2],[1,2,3]],mesh={name:'AI 생성 메시',vertices:vertices.flat(),indices:triangles.flatMap(face=>face),normals:Array(12).fill(.5)};
    await page.route('**/api/assets/generate-model',async route=>{
      assert.equal(route.request().method(),'POST');
      const body=route.request().postDataJSON();assert.deepEqual(Object.keys(body),['prompt'],'model generation must send only the explicit description, never project or object data');requests.push(body);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({mesh,model:'fixture-model',creator:'OpenAI-compatible provider',creationTool:'OpenAI Responses API · fixture-model',sourceUrl:''})});
    });
    await page.goto(url,{waitUntil:'domcontentloaded'});await page.locator('#stage canvas').waitFor({timeout:15000});
    const seeded=await page.evaluate(async({vertices,triangles})=>{
      const current=await(await fetch('/api/project')).json(),scene=window.VibeEngine.starter('grove');delete scene.assets;
      const source={id:'shared-source-mesh',name:'공유 원본 메시',kind:'mesh',model:{name:'shared.obj',vertices,indices:triangles.flatMap(face=>face)}};
      const target=scene.objects.find(object=>object.type==='rock');if(!target)throw new Error('starter project has no rock object');target.assetId=source.id;delete target.model;
      const second={...JSON.parse(JSON.stringify(target)),id:'rock-shared-copy',name:'공유 원본 복사',x:target.x+2};scene.objects.push(second);
      const game={version:36,name:'AI 모델 생성 테스트',startLevelId:'level-ai-model',activeLevelId:'level-ai-model',assets:[source],levels:[{id:'level-ai-model',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});return {ok:response.ok,error:response.ok?'':await response.text(),targetID:target.id,copyID:second.id};
    },{vertices:[-.5,0,0,.5,0,0,0,1,0],triangles:[[0,1,2]]});
    assert.deepEqual({ok:seeded.ok,error:seeded.error},{ok:true,error:''},'the server must accept the source mesh project fixture');
    await page.reload({waitUntil:'domcontentloaded'});await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('.object-row[data-id="'+seeded.targetID+'"]').click();
    const open=page.getByRole('button',{name:'AI 3D 모델 생성'});assert.equal(await open.isEnabled(),true,'AI model generation is available on project objects');await open.click();
    await page.locator('#ai-model-dialog[open]').waitFor();
    assert.match(await page.locator('#ai-model-dialog .field-note').first().innerText(),/프로젝트, 장면, 오브젝트와 다른 에셋은 전송하지 않습니다/,'the request boundary must be stated in the dialog');
    await page.locator('#ai-model-prompt').fill('작은 푸른 저폴리 보석');await page.locator('#ai-model-generate').click();
    await page.locator('#ai-model-preview').waitFor({state:'visible'});assert.equal(await page.locator('#ai-model-save').isDisabled(),false,'validated mesh can be saved after preview');
    assert.deepEqual(requests,[{prompt:'작은 푸른 저폴리 보석'}]);
    const previewPixels=await page.locator('#ai-model-preview').evaluate(canvas=>{const ctx=canvas.getContext('2d');let nonBackground=0;for(let y=0;y<canvas.height;y+=10)for(let x=0;x<canvas.width;x+=10){const p=ctx.getImageData(x,y,1,1).data;if(p[0]!==17||p[1]!==24||p[2]!==32)nonBackground++;}return nonBackground;});
    assert.ok(previewPixels>0,'the generated mesh preview draws visible geometry');
    await page.locator('#ai-model-name').fill('푸른 저폴리 보석');await page.locator('#ai-model-save').click();
    await page.locator('#ai-model-error').waitFor({state:'visible'});assert.match(await page.locator('#ai-model-error').innerText(),/사용 조건/,'saving requires user-confirmed usage terms');
    await page.locator('#ai-model-license').fill('공급자 약관 확인 · 프로젝트 내 사용 허용');await page.locator('#ai-model-save').click();
    await page.waitForFunction(async({targetID})=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;return game.levels[0].scene.objects.find(object=>object.id===targetID)?.assetId?.startsWith('mesh_');},{targetID:seeded.targetID},{timeout:15000});
    await page.waitForFunction(()=>['자동 저장됨','자동 저장 실패','다른 창에서 변경됨'].includes(document.querySelector('#save-state').lastElementChild.textContent),null,{timeout:15000});
    const game=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game),target=game.levels[0].scene.objects.find(object=>object.id===seeded.targetID),copy=game.levels[0].scene.objects.find(object=>object.id===seeded.copyID),asset=game.assets.find(item=>item.id===target.assetId);
    assert.equal(game.assets.length,2,'a generated mesh is appended without overwriting the shared source asset');assert.equal(copy.assetId,'shared-source-mesh','other objects keep their shared source asset');
    assert.equal(asset.name,'푸른 저폴리 보석');assert.deepEqual(asset.model.vertices,mesh.vertices);assert.deepEqual(asset.model.indices,mesh.indices);assert.ok(asset.kind===undefined||asset.kind==='mesh','the project format treats an omitted mesh kind as mesh');
    assert.equal(asset.license,'공급자 약관 확인 · 프로젝트 내 사용 허용');assert.equal(asset.creator,'OpenAI-compatible provider');assert.equal(asset.sourceUrl,undefined);assert.deepEqual(asset.tags,['ai-generated']);
    const bundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:game,headers:{'content-type':'application/json'}});assert.equal(bundle.status(),200,'generated mesh uses the portable asset bundle pipeline');
    const reopened=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await bundle.body(),headers:{'content-type':'application/zip'} });assert.equal(reopened.status(),200);
    const restored=(await reopened.json()).assets.find(item=>item.id===asset.id);assert.deepEqual(restored.model,asset.model);assert.equal(restored.license,asset.license);assert.equal(restored.creator,asset.creator);
    await page.locator('#undo').click();await page.waitForFunction(async({id})=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;return game.levels[0].scene.objects.find(object=>object.id===id)?.assetId==='shared-source-mesh'&&game.assets.length===1;},{id:seeded.targetID},{timeout:15000});
    await page.locator('#redo').click();await page.waitForFunction(async({id})=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;return game.levels[0].scene.objects.find(object=>object.id===id)?.assetId?.startsWith('mesh_')&&game.assets.length===2;},{id:seeded.targetID},{timeout:15000});
    assert.deepEqual(errors,[],'the browser editor raised no exception during model generation and asset save');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
