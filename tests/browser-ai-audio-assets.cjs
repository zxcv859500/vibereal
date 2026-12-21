'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

function wav({frames=24,sampleRate=24000}={}){
  const dataBytes=frames*2,out=Buffer.alloc(44+dataBytes);
  out.write('RIFF',0);out.writeUInt32LE(out.length-8,4);out.write('WAVEfmt ',8);
  out.writeUInt32LE(16,16);out.writeUInt16LE(1,20);out.writeUInt16LE(1,22);out.writeUInt32LE(sampleRate,24);
  out.writeUInt32LE(sampleRate*2,28);out.writeUInt16LE(2,32);out.writeUInt16LE(16,34);
  out.write('data',36);out.writeUInt32LE(dataBytes,40);
  return out;
}

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[],requests=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.addInitScript(()=>{HTMLMediaElement.prototype.play=function(){return Promise.resolve();};});
    let openAIConfigured=true,elevenLabsConfigured=false;
    await page.route('**/api/settings',async route=>{
      if(route.request().method()==='GET')return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({provider:openAIConfigured?'openai':'mistral',model:'fixture-model',endpoint:openAIConfigured?'https://api.openai.com/v1':'https://api.mistral.ai/v1',hasKey:openAIConfigured,hasKeys:{openai:openAIConfigured,elevenlabs:elevenLabsConfigured}})});
      return route.continue();
    });
    await page.route('**/api/settings/sound-effects',async route=>{
      assert.equal(route.request().method(),'PUT');
      const body=route.request().postDataJSON();
      if(body.clearKey){assert.deepEqual(body,{clearKey:true});elevenLabsConfigured=false;}
      else{assert.deepEqual(Object.keys(body),['apiKey']);assert.equal(body.apiKey,'elevenlabs-fixture-key');elevenLabsConfigured=true;}
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({hasKey:elevenLabsConfigured})});
    });
    const generatedWav=wav(),soundEffectRequests=[];
    await page.route('**/api/assets/generate-audio',async route=>{
      const request=route.request();assert.equal(request.method(),'POST');
      const body=request.postDataJSON();assert.deepEqual(Object.keys(body),['text','voice'],'the Realtime request must send only the explicitly entered script and voice');
      requests.push(body);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({
        audioWav:generatedWav.toString('base64'),model:'gpt-realtime-2.1-mini',voice:body.voice,creator:'OpenAI',
        creationTool:`OpenAI Realtime API · gpt-realtime-2.1-mini · ${body.voice}`,sourceUrl:'https://api.openai.com/v1/realtime?model=gpt-realtime-2.1-mini',durationMs:1,
      })});
    });
    await page.route('**/api/assets/generate-sound-effect',async route=>{
      const request=route.request();assert.equal(request.method(),'POST');
      const body=request.postDataJSON();assert.deepEqual(Object.keys(body),['description','durationSeconds'],'the sound-effect request must send only the explicit description and duration');
      soundEffectRequests.push(body);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({
        audioWav:generatedWav.toString('base64'),model:'eleven_text_to_sound_v2',creator:'ElevenLabs',
        creationTool:'ElevenLabs Sound Generation API · eleven_text_to_sound_v2',sourceUrl:'https://api.elevenlabs.io/v1/sound-generation?output_format=wav_24000',durationMs:1,
      })});
    });
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    const seeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json(),scene=window.VibeEngine.starter('grove');delete scene.assets;
      const game={version:36,name:'AI 음성 테스트',startLevelId:'level-ai-audio',activeLevelId:'level-ai-audio',assets:[],levels:[{id:'level-ai-audio',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(seeded,{ok:true,error:''},'the server must accept the generated format 36 audio project');
    await page.reload({waitUntil:'domcontentloaded'});await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="audio-assets"]').click();
    await page.locator('#audio-assets-dialog[open]').waitFor();
    assert.match(await page.locator('#audio-assets-dialog .audio-ai-generation .field-note').first().innerText(),/대본은 프로젝트에 저장하지 않습니다/,'the input privacy and persistence boundary must be visible');
    await page.locator('#audio-ai-script').fill('문을 열고 바람의 숲으로 출발하세요.');
    await page.locator('#audio-ai-voice').selectOption('coral');
    await page.locator('#audio-ai-name').fill('숲의 안내 음성');
    await page.locator('#audio-ai-license').fill('OpenAI 약관 확인 · AI 생성 음성 표시');
    await page.locator('#audio-ai-generate').click();
    await page.locator('#audio-ai-preview').waitFor({state:'visible'});
    assert.equal(await page.locator('#audio-ai-save').isDisabled(),false,'a valid generated WAV can be saved after preview');
    assert.deepEqual(requests[0],{text:'문을 열고 바람의 숲으로 출발하세요.',voice:'coral'});
    await page.locator('#audio-ai-script').fill('대본이 바뀌면 이전 음성은 저장할 수 없어야 합니다.');
    assert.equal(await page.locator('#audio-ai-save').isDisabled(),true,'editing the narration invalidates the old generated audio');
    assert.equal(await page.locator('#audio-ai-preview').isHidden(),true,'the old preview is removed after the narration changes');
    await page.locator('#audio-ai-generate').click();
    await page.locator('#audio-ai-preview').waitFor({state:'visible'});
    assert.deepEqual(requests[1],{text:'대본이 바뀌면 이전 음성은 저장할 수 없어야 합니다.',voice:'coral'});
    await page.locator('#audio-ai-voice').selectOption('echo');
    assert.equal(await page.locator('#audio-ai-save').isDisabled(),true,'changing the selected voice invalidates the prior generated audio');
    assert.equal(await page.locator('#audio-ai-preview').isHidden(),true,'the prior voice preview is removed after the voice changes');
    await page.locator('#audio-ai-script').fill('문을 열고 바람의 숲으로 출발하세요.');
    await page.locator('#audio-ai-voice').selectOption('coral');
    await page.locator('#audio-ai-generate').click();
    await page.locator('#audio-ai-preview').waitFor({state:'visible'});
    assert.equal(requests.length,3,'only the three explicit generation actions reach the endpoint');
    assert.deepEqual(requests[2],{text:'문을 열고 바람의 숲으로 출발하세요.',voice:'coral'});
    await page.locator('#audio-ai-save').click();
    await page.waitForFunction(()=>['자동 저장됨','자동 저장 실패','다른 창에서 변경됨'].includes(document.querySelector('#save-state').lastElementChild.textContent),null,{timeout:15000});
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;
      return game?.version===36&&game.assets?.some(asset=>asset.kind==='audio'&&asset.name==='숲의 안내 음성');
    },null,{timeout:15000});
    const game=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(game.assets.length,1);
    const asset=game.assets[0];
    assert.equal(asset.kind,'audio');assert.equal(asset.audioWav,generatedWav.toString('base64'));
    assert.equal(asset.license,'OpenAI 약관 확인 · AI 생성 음성 표시');
    assert.equal(asset.sourceUrl,'https://api.openai.com/v1/realtime?model=gpt-realtime-2.1-mini');
    assert.equal(asset.creator,'OpenAI');assert.equal(asset.creationTool,'OpenAI Realtime API · gpt-realtime-2.1-mini · coral');
    assert.deepEqual(asset.tags,['ai-generated']);
    assert.equal(JSON.stringify(asset).includes('문을 열고 바람의 숲으로 출발하세요.'),false,'the narration script must not be persisted with the WAV asset');
    assert.equal(requests.length,3);
    assert.match(await page.locator('#audio-sfx-generation-title').innerText(),/AI 효과음 생성/);
    assert.match(await page.locator('#audio-assets-dialog .audio-ai-generation').nth(1).locator('.field-note').first().innerText(),/설명은 프로젝트에 저장하지 않습니다/,'the sound-effect prompt privacy boundary must be visible');
    assert.equal(await page.locator('#audio-sfx-generate').isDisabled(),true,'generation requires a separately stored ElevenLabs key');
    await page.locator('#audio-sfx-api-key').fill('elevenlabs-fixture-key');
    await page.locator('#audio-sfx-key-save').click();
    await page.waitForFunction(()=>document.querySelector('#audio-sfx-generate').disabled===false);
    assert.equal(await page.locator('#audio-sfx-api-key').inputValue(),'','the credential input is cleared after storing');
    assert.match(await page.locator('#audio-sfx-key-status').innerText(),/credential|자격 증명 저장소/,'the UI confirms the key is stored in the operating-system vault');
    await page.locator('#audio-sfx-prompt').fill('작은 금속 열쇠가 돌바닥에 떨어져 한 번 울리는 소리');
    await page.locator('#audio-sfx-name').fill('돌바닥의 열쇠');
    await page.locator('#audio-sfx-license').fill('ElevenLabs 약관 확인');
    await page.locator('#audio-sfx-generate').click();
    await page.locator('#audio-sfx-preview').waitFor({state:'visible'});
    assert.equal(await page.locator('#audio-sfx-save').isDisabled(),false,'a valid effect can be saved after preview');
    assert.deepEqual(soundEffectRequests[0],{description:'작은 금속 열쇠가 돌바닥에 떨어져 한 번 울리는 소리',durationSeconds:5});
    await page.locator('#audio-sfx-prompt').fill('설명을 바꾸면 이전 효과음을 저장할 수 없어야 합니다.');
    assert.equal(await page.locator('#audio-sfx-save').isDisabled(),true,'editing the effect description invalidates its preview');
    assert.equal(await page.locator('#audio-sfx-preview').isHidden(),true,'editing the effect description removes the old preview');
    await page.locator('#audio-sfx-prompt').fill('작은 금속 열쇠가 돌바닥에 떨어져 한 번 울리는 소리');
    await page.locator('#audio-sfx-generate').click();
    await page.locator('#audio-sfx-preview').waitFor({state:'visible'});
    await page.locator('#audio-sfx-duration').fill('7');
    assert.equal(await page.locator('#audio-sfx-save').isDisabled(),true,'changing effect duration invalidates its preview');
    assert.equal(await page.locator('#audio-sfx-preview').isHidden(),true,'changing effect duration removes the old preview');
    await page.locator('#audio-sfx-duration').fill('5');
    await page.locator('#audio-sfx-generate').click();
    await page.locator('#audio-sfx-preview').waitFor({state:'visible'});
    assert.equal(soundEffectRequests.length,3,'only explicit effect generation actions reach the endpoint');
    await page.locator('#audio-sfx-save').click();
    await page.waitForFunction(()=>['자동 저장됨','자동 저장 실패','다른 창에서 변경됨'].includes(document.querySelector('#save-state').lastElementChild.textContent),null,{timeout:15000});
    assert.equal(await page.locator('#save-state span').textContent(),'자동 저장됨','the sound-effect asset and existing narration must finish saving together');
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;
      const complete=game?.assets?.length===2&&game.assets.some(asset=>asset.kind==='audio'&&asset.name==='돌바닥의 열쇠')&&game.assets.some(asset=>asset.kind==='audio'&&asset.name==='숲의 안내 음성');
      window.__aiAudioAssetsStableCount=complete?(window.__aiAudioAssetsStableCount||0)+1:0;
      return window.__aiAudioAssetsStableCount>=3;
    },null,{timeout:15000});
    const withSoundEffect=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(withSoundEffect.assets.length,2,JSON.stringify(withSoundEffect.assets.map(value=>value.name)));
    const effect=withSoundEffect.assets.find(value=>value.name==='돌바닥의 열쇠');
    assert.equal(effect.audioWav,generatedWav.toString('base64'));
    assert.equal(effect.license,'ElevenLabs 약관 확인');
    assert.equal(effect.sourceUrl,'https://api.elevenlabs.io/v1/sound-generation?output_format=wav_24000');
    assert.equal(effect.creator,'ElevenLabs');assert.equal(effect.creationTool,'ElevenLabs Sound Generation API · eleven_text_to_sound_v2');
    assert.equal(JSON.stringify(effect).includes('작은 금속 열쇠가 돌바닥에 떨어져 한 번 울리는 소리'),false,'the sound-effect prompt must not be persisted with the WAV asset');
    const bundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:withSoundEffect,headers:{'content-type':'application/json'}});
    assert.equal(bundle.status(),200,'generated audio should use the regular portable project pipeline');
    const reopened=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await bundle.body(),headers:{'content-type':'application/zip'}});
    assert.equal(reopened.status(),200,'generated WAV assets should reopen from a bundle');
    const reopenedAssets=(await reopened.json()).assets.filter(value=>value.kind==='audio');
    assert.equal(reopenedAssets.length,2);
    assert.deepEqual(reopenedAssets.map(value=>value.name).sort(),['돌바닥의 열쇠','숲의 안내 음성']);

    await page.locator('#audio-assets-dialog .dialog-foot button[data-close]').click();
    await page.locator('#undo').click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project',{cache:'no-store'})).json()).game?.assets||[]).length===1,null,{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project',{cache:'no-store'})).json()).game?.assets||[]).length===2,null,{timeout:15000});
    openAIConfigured=false;await page.reload({waitUntil:'domcontentloaded'});await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();await page.locator('[data-action="audio-assets"]').click();
    await page.locator('#audio-assets-dialog[open]').waitFor();
    assert.equal(await page.locator('#audio-ai-generate').isDisabled(),true,'custom providers cannot receive the OpenAI Realtime key or script');
    assert.equal(await page.locator('#audio-sfx-generate').isDisabled(),false,'the separate ElevenLabs credential is independent from the general AI provider');
    page.once('dialog',dialog=>dialog.accept());
    await page.locator('#audio-sfx-key-clear').click();
    await page.waitForFunction(()=>document.querySelector('#audio-sfx-generate').disabled===true);
    assert.equal(await page.locator('#audio-sfx-generate').isDisabled(),true,'clearing the ElevenLabs key disables sound-effect generation');
    assert.deepEqual(errors,[],'the editor raised no exception while generating or saving the WAV');
    console.log('Browser AI audio authoring passed: narration and ElevenLabs sound-effect requests, separate credential save/clear, stale preview invalidation, preview, terms/provenance, prompt non-persistence, project bundle round trip, undo and redo.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
