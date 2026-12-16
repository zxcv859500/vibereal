'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

function wav({frames=800,sampleRate=8000,channels=1,bits=8,fill=128}={}){
  const block=channels*bits/8,dataBytes=frames*block,out=Buffer.alloc(44+dataBytes);
  out.write('RIFF',0);out.writeUInt32LE(out.length-8,4);out.write('WAVEfmt ',8);
  out.writeUInt32LE(16,16);out.writeUInt16LE(1,20);out.writeUInt16LE(channels,22);out.writeUInt32LE(sampleRate,24);
  out.writeUInt32LE(sampleRate*block,28);out.writeUInt16LE(block,32);out.writeUInt16LE(bits,34);
  out.write('data',36);out.writeUInt32LE(dataBytes,40);out.fill(fill,44);
  return out;
}

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.addInitScript(()=>{HTMLMediaElement.prototype.play=function(){return Promise.resolve();};});
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    const seeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json();
      const scene=window.VibeEngine.starter('grove');
      delete scene.assets;
      const game={version:23,name:'WAV 브라우저 프로젝트',startLevelId:'level-audio',activeLevelId:'level-audio',assets:[],levels:[{id:'level-audio',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(seeded,{ok:true,error:''},'the browser server must accept its generated format 23 test project');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});

    await page.locator('#project-menu-button').click();
    const menu=page.locator('[data-action="audio-assets"]');
    assert.equal(await menu.isDisabled(),false,'WAV asset management must be available in edit mode');
    await menu.click();
    await page.locator('#audio-assets-dialog[open]').waitFor();
    await page.locator('#audio-asset-import').click();
    await page.locator('#audio-file').setInputFiles({name:'chime.wav',mimeType:'audio/wav',buffer:wav()});
    await page.locator('.audio-asset-row').waitFor();
    await page.waitForFunction(()=>['자동 저장됨','자동 저장 실패'].includes(document.querySelector('#save-state').textContent),null,{timeout:15000});
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[]).some(asset=>asset.kind==='audio'));
    const first=await page.evaluate(async()=>(await(await fetch('/api/project')).json()).game);
    assert.equal(first.version,23,'WAV authoring must preserve project format 23');
    assert.ok(Array.isArray(first.assets),'WAV assets must persist in the project library');
    assert.equal(first.assets.length,1);
    const originalID=first.assets[0].id;
    assert.equal(first.assets[0].kind,'audio');
    assert.equal(first.assets[0].name,'chime');
    assert.equal(await page.locator('.audio-asset-row').innerText().then(text=>text.includes('8,000 Hz')),true,'WAV metadata should be visible');

    const row=page.locator('.audio-asset-row').first();
    await row.getByRole('button',{name:'미리 듣기'}).click();
    assert.equal(await page.locator('#audio-asset-preview').isVisible(),true,'preview audio element should be shown');
    assert.equal(await page.locator('#audio-asset-preview').evaluate(audio=>audio.src.startsWith('blob:')),true,'preview must use a temporary local Blob URL');
    await row.locator('input').fill('종소리');
    await row.getByRole('button',{name:'이름 변경'}).click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[])[0]?.name==='종소리');

    await page.locator('.audio-asset-row').first().getByRole('button',{name:'WAV 다시 연결'}).click();
    const replacement=wav({frames:1600,sampleRate:16000,channels:2,bits:16,fill:0});
    await page.locator('#audio-file').setInputFiles({name:'new-chime.wav',mimeType:'audio/wav',buffer:replacement});
    await page.waitForFunction(async({id,encoded})=>{
      const assets=(await(await fetch('/api/project')).json()).game?.assets||[];
      return assets.length===1&&assets[0].id===id&&assets[0].audioWav===encoded;
    },{id:originalID,encoded:replacement.toString('base64')});
    const replaced=await page.evaluate(async()=>(await(await fetch('/api/project')).json()).game.assets[0]);
    assert.equal(replaced.name,'종소리','reimport must keep the authored name');
    assert.equal(replaced.id,originalID,'reimport must keep asset references stable');

    const bundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:await page.evaluate(async()=>(await(await fetch('/api/project')).json()).game),headers:{'content-type':'application/json'}});
    assert.equal(bundle.status(),200,'portable project export must accept browser-edited WAV data');
    const unbundled=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await bundle.body(),headers:{'content-type':'application/zip'}});
    assert.equal(unbundled.status(),200,'portable WAV project must reopen in the browser');
    assert.equal((await unbundled.json()).assets[0].audioWav,replaced.audioWav);

    await page.locator('#audio-action-asset').selectOption(originalID);
    await page.locator('#audio-action-bus').selectOption('music');
    await page.locator('#audio-action-loop').check();
    await page.locator('#audio-action-add').click();
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const authoredSnapshot=await page.evaluate(async id=>{
      const game=(await(await fetch('/api/project')).json()).game;
      const level=game.levels.find(item=>item.id===game.activeLevelId);
      return {id:game.activeLevelId,levels:game.levels.map(item=>({id:item.id,version:item.scene?.logic?.version,rules:item.scene?.logic?.rules?.map(rule=>({id:rule.id,actions:rule.actions}))})),action:level?.scene?.logic?.rules?.find(rule=>rule.actions?.[0]?.audioAssetId===id)};
    },originalID);
    const authored=authoredSnapshot.action;
    assert.ok(authored,`the level start action should persist through autosave: ${JSON.stringify(authoredSnapshot)}`);
    assert.equal(authored.event.type,'start','the authored audio action must run on level start');
    assert.equal(authored.actions[0].bus,'music','the Browser Studio must preserve the selected mixer bus');
    assert.equal(authored.actions[0].loop,true,'the Browser Studio must preserve repeat playback');
    assert.equal(await page.locator('#audio-actions-list .audio-action-row').count(),1,'the start action must be visible in the WAV dialog');
    assert.equal(await page.locator('#audio-action-add').isDisabled(),true,'the same WAV must not be added twice through the start-action form');
    const actionGame=await page.evaluate(async()=>(await(await fetch('/api/project')).json()).game);
    const actionBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:actionGame,headers:{'content-type':'application/json'}});
    assert.equal(actionBundle.status(),200,'a project containing the authored audio action must export as a portable bundle');
    const actionReopen=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await actionBundle.body(),headers:{'content-type':'application/zip'}});
    assert.equal(actionReopen.status(),200,'a portable bundle must reopen the authored level-start audio action');
    const reopenedScene=(await actionReopen.json()).levels.find(level=>level.id==='level-audio')?.scene;
    assert.ok(reopenedScene?.logic?.rules?.some(rule=>rule.event?.type==='start'&&rule.actions?.some(action=>action.audioAssetId===originalID&&action.bus==='music'&&action.loop===true)),'the portable bundle must preserve the action settings and WAV reference');
    const referencedRemove=page.locator('.audio-asset-row').first().getByRole('button',{name:/사용 중/});
    assert.equal(await referencedRemove.isDisabled(),true,'an audio asset referenced by a level action must not be deletable');

    await page.locator('#audio-assets-dialog .dialog-foot button[data-close]').click();
    await page.locator('#undo').click();
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const undone=await page.evaluate(async id=>{
      const game=(await(await fetch('/api/project')).json()).game,scene=game.levels.find(level=>level.id===game.activeLevelId)?.scene;
      return !scene?.logic?.rules?.some(rule=>rule.actions?.some(action=>action.audioAssetId===id));
    },originalID);
    assert.equal(undone,true,'undo must remove the new level-start audio action');
    await page.locator('#redo').click();
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const redone=await page.evaluate(async id=>{
      const game=(await(await fetch('/api/project')).json()).game,scene=game.levels.find(level=>level.id===game.activeLevelId)?.scene;
      return scene?.logic?.rules?.some(rule=>rule.event?.type==='start'&&rule.actions?.some(action=>action.audioAssetId===id&&action.bus==='music'&&action.loop===true));
    },originalID);
    assert.equal(redone,true,'redo must restore the selected WAV, bus, and loop settings');
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="audio-assets"]').click();
    await page.locator('#audio-actions-list .audio-action-row button').click();
    await page.waitForFunction(async id=>{
      const game=(await(await fetch('/api/project')).json()).game,scene=game.levels.find(level=>level.id===game.activeLevelId)?.scene;
      return !scene?.logic?.rules?.some(rule=>rule.actions?.some(action=>action.audioAssetId===id));
    },originalID);
    assert.equal(await page.locator('.audio-asset-row').first().getByRole('button',{name:'삭제'}).isDisabled(),false,'the unused WAV can be deleted after its start action is removed');
    await page.locator('.audio-asset-row').first().getByRole('button',{name:'삭제'}).click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[]).length===0);
    await page.locator('#audio-assets-dialog .dialog-foot button[data-close]').click();
    await page.locator('#undo').click();
    await page.waitForFunction(async id=>((await(await fetch('/api/project')).json()).game?.assets||[])[0]?.id===id,originalID);
    await page.locator('#redo').click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[]).length===0);
    assert.deepEqual(errors,[],'the browser editor raised an exception during WAV authoring');
    console.log('Browser WAV authoring passed: v23 project open/save, import, preview, rename, stable-ID replacement, level-start play action with music bus and loop, duplicate prevention, action undo/redo, referenced deletion protection, bundle round trip, and asset-aware undo/redo.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
