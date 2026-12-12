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

    const actionSaved=await page.evaluate(async(id)=>{
      const current=await(await fetch('/api/project')).json(),game=current.game;
      const logic=game.levels[0].scene.logic||{};
      game.levels[0].scene.logic={...logic,version:17,variables:logic.variables||[],signals:logic.signals||[],functions:logic.functions||[],stateMachines:logic.stateMachines||[],rules:[...(logic.rules||[]),{id:'wav-reference',name:'WAV 참조',event:{type:'start'},conditions:[],actions:[{type:'playAudio',audioAssetId:id}],once:false}]};
      game.levels[0].scene.version=12;
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    },originalID);
    assert.deepEqual(actionSaved,{ok:true,error:''},'format 23 audio references must remain valid through browser autosave');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="audio-assets"]').click();
    const referencedRemove=page.locator('.audio-asset-row').first().getByRole('button',{name:/사용 중/});
    assert.equal(await referencedRemove.isDisabled(),true,'an audio asset referenced by a level action must not be deletable');

    const unreferenced=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json(),game=current.game;
      game.levels[0].scene.logic.rules=game.levels[0].scene.logic.rules.filter(rule=>rule.id!=='wav-reference');
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(unreferenced,{ok:true,error:''});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="audio-assets"]').click();
    await page.locator('.audio-asset-row').first().getByRole('button',{name:'삭제'}).click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[]).length===0);
    await page.locator('#audio-assets-dialog .dialog-foot button[data-close]').click();
    await page.locator('#undo').click();
    await page.waitForFunction(async id=>((await(await fetch('/api/project')).json()).game?.assets||[])[0]?.id===id,originalID);
    await page.locator('#redo').click();
    await page.waitForFunction(async()=>((await(await fetch('/api/project')).json()).game?.assets||[]).length===0);
    assert.deepEqual(errors,[],'the browser editor raised an exception during WAV authoring');
    console.log('Browser WAV authoring passed: v23 project open/save, import, preview, rename, stable-ID replacement, bundle round trip, referenced deletion protection, and asset-aware undo/redo.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
