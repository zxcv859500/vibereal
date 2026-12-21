'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const http=require('node:http');
const {chromium}=require('playwright');

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

function binary(){
  const bytes=Buffer.alloc(224);
  const put=(offset,values)=>values.forEach((value,index)=>bytes.writeFloatLE(value,offset+index*4));
  put(0,[0,0,0,1,0,0,0,1,0]);bytes.fill(0,36,48);put(48,[1,0,0,0,1,0,0,0,1,0,0,0]);
  [0,1,2].forEach((value,index)=>bytes.writeUInt16LE(value,96+index*2));
  put(104,[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]);put(168,[0,1]);put(176,[0,0,0,0,1,0]);put(200,[0,0,0,0,2,0]);
  return bytes;
}
function document(uri='character.bin',includeScene=true){
  return {
    asset:{version:'2.0'},...(includeScene?{scene:0,scenes:[{nodes:[0]}]}:{}),nodes:[{children:[1,2]},{mesh:0,skin:0},{name:'hips',children:[3]},{name:'joint',children:[4]},{name:'hand'}],
    meshes:[{primitives:[{attributes:{POSITION:0,JOINTS_0:1,WEIGHTS_0:2},indices:3}]}],skins:[{joints:[2,3,4]}],
    animations:[
      {name:'Walk',samplers:[{input:5,output:6}],channels:[2,3,4].map(node=>({sampler:0,target:{node,path:'translation'}}))},
      {name:'Attack',samplers:[{input:5,output:7}],channels:[2,3,4].map(node=>({sampler:0,target:{node,path:'translation'}}))},
      {name:'Idle',samplers:[{input:5,output:6}],channels:[2,3,4].map(node=>({sampler:0,target:{node,path:'translation'}}))}
    ],buffers:[{uri,byteLength:224}],
    bufferViews:[{buffer:0,byteOffset:0,byteLength:36},{buffer:0,byteOffset:36,byteLength:12},{buffer:0,byteOffset:48,byteLength:48},{buffer:0,byteOffset:96,byteLength:6},{buffer:0,byteOffset:104,byteLength:64},{buffer:0,byteOffset:168,byteLength:8},{buffer:0,byteOffset:176,byteLength:24},{buffer:0,byteOffset:200,byteLength:24}],
    accessors:[
      {bufferView:0,componentType:5126,count:3,type:'VEC3',min:[0,0,0],max:[1,1,0]},
      {bufferView:1,componentType:5121,count:3,type:'VEC4'},
      {bufferView:2,componentType:5126,count:3,type:'VEC4'},
      {bufferView:3,componentType:5123,count:3,type:'SCALAR'},
      {bufferView:4,componentType:5126,count:1,type:'MAT4'},
      {bufferView:5,componentType:5126,count:2,type:'SCALAR',min:[0],max:[1]},
      {bufferView:6,componentType:5126,count:2,type:'VEC3'},
      {bufferView:7,componentType:5126,count:2,type:'VEC3'}
    ]
  };
}
function patchAnimationProbe(){
  if(window.__skeletalProbeInstalled||!window.THREE?.AnimationMixer)return;
  window.__skeletalProbeInstalled=true;window.__skeletalBoneSamples=[];window.__skeletalHipSamples=[];window.__skeletalHandSamples=[];window.__skeletalRootMotionZSamples=[];window.__skeletalActiveClips=[];window.__skeletalActionWeights=[];
  const update=THREE.AnimationMixer.prototype.update;
  THREE.AnimationMixer.prototype.update=function(delta){
    const result=update.call(this,delta),root=this.getRoot(),scheduled=this._actions.filter(action=>action.isScheduled()),weighted=scheduled.filter(action=>action.enabled&&action.getEffectiveWeight()>.001);window.__skeletalActiveClips.push(...scheduled.map(action=>action._clip.name));window.__skeletalActionWeights.push(Object.fromEntries(weighted.map(action=>[action._clip.name,action.getEffectiveWeight()])));root.updateMatrixWorld(true);
    root.traverse(node=>{if(!node.isBone)return;if(node.name==='joint')window.__skeletalBoneSamples.push(node.position.y);if(node.name==='hips'){window.__skeletalHipSamples.push(node.position.y);if(window.__rootMotionProbeEnabled)window.__skeletalRootMotionZSamples.push(node.position.z);}if(node.name==='hand')window.__skeletalHandSamples.push(node.position.y);});
    return result;
  };
}
async function clearAnimationWeights(page){await page.evaluate(()=>{window.__skeletalActionWeights.length=0;});}
async function waitForAnimationWeight(page,clip,after=1){
  const result=await page.waitForFunction(([name,start])=>{const index=window.__skeletalActionWeights.findIndex((weights,i)=>i>=start-1&&weights[name]>.8);return index<0?false:index+1;},[clip,after],{timeout:10000});
  return result.jsonValue();
}
async function waitForAnimationBlend(page,first,second,after=1){
  try{
    const result=await page.waitForFunction(([a,b,start])=>{const index=window.__skeletalActionWeights.findIndex((weights,i)=>i>=start-1&&weights[a]>.1&&weights[b]>.1);return index<0?false:index+1;},[first,second,after],{timeout:10000});
    return result.jsonValue();
  }
  catch(error){const weights=await page.evaluate(()=>window.__skeletalActionWeights.slice(-20));throw new Error(error.message+'; expected blend '+first+'/'+second+'; recent weights='+JSON.stringify(weights));}
}
async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(() => ''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({viewport:{width:1280,height:800},acceptDownloads:true}),errors=[],exportTraffic=[],projectTraffic=[],runtimeInputs=[],runtimeTraffic=[],animationRequests=[];
    await page.route('**/api/settings',async route=>{
      if(route.request().method()==='GET')return route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({provider:'openai',model:'fixture-animation-model',endpoint:'https://api.openai.com/v1',hasKey:true,hasKeys:{openai:true}})});
      return route.continue();
    });
    await page.route('**/api/assets/generate-animation',async route=>{
      const body=route.request().postDataJSON();animationRequests.push(body);
      assert.deepEqual(Object.keys(body),['prompt','name','duration','joints'],'generation sends only a prompt and bounded rig description');
      assert.ok(body.joints.length>0&&body.joints.length<=256);assert.equal(body.joints.some(joint=>Object.hasOwn(joint,'vertices')||Object.hasOwn(joint,'buffer')),false);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({name:body.name,duration:body.duration,model:'fixture-animation-model',creator:'OpenAI',creationTool:'OpenAI Responses API · fixture-animation-model',sourceUrl:'https://api.openai.com/v1/responses',tracks:[{node:3,path:'translation',times:[0,2],values:[[0,0,0],[0,.4,0]]}]})});
    });
    page.on('request',request=>{if(new URL(request.url()).pathname==='/api/export'){const body=request.postDataJSON();exportTraffic.push({method:request.method(),jobID:request.headers()['x-vibe-job-id'],version:body?.version,assetVersion:body?.game?.version,assetCount:body?.assets?.length??body?.game?.assets?.length,skeletalAssets:(body?.assets||body?.game?.assets||[]).filter(asset=>asset.skeletalGltf).length});}});
    page.on('request',request=>{if(new URL(request.url()).pathname==='/api/project'&&request.method()==='PUT'){try{const game=request.postDataJSON()?.game,hero=game?.levels?.[0]?.scene?.objects?.find(object=>object.components?.animation),skeletal=game?.assets?.filter(asset=>asset.skeletalGltf).map(asset=>asset.animationClip);projectTraffic.push({version:game?.version,upperBodyRoot:hero?.components?.animation?.upperBodyRoot,skeletalClips:skeletal});}catch{projectTraffic.push({parseError:true});}}});
    page.on('request',request=>{const pathname=new URL(request.url()).pathname;if(!pathname.startsWith('/api/runtime/'))return;if(pathname==='/api/runtime/start'){try{const body=request.postDataJSON(),actor=body.scene?.objects?.find(object=>object.components?.animation);runtimeTraffic.push({method:request.method(),path:pathname,authoringProjectVersion:body.authoringProjectVersion,animation:actor?.components?.animation});}catch{runtimeTraffic.push({path:pathname,parseError:true});}}else if(pathname==='/api/runtime/input'){try{runtimeInputs.push(request.postDataJSON())}catch{runtimeInputs.push({parseError:true})}}else runtimeTraffic.push({method:request.method(),path:pathname});});
    page.on('response',async response=>{const pathname=new URL(response.url()).pathname;if(pathname==='/api/project'&&response.request().method()==='PUT')projectTraffic.push({status:response.status()});if(pathname.startsWith('/api/runtime/')&&!pathname.endsWith('/events')){const event={path:pathname,status:response.status()};if(response.status()>=400)try{event.error=(await response.json()).error}catch{}runtimeTraffic.push(event)}if(pathname==='/api/export'){const event={status:response.status(),contentType:response.headers()['content-type']};if(response.status()>=400)try{event.error=(await response.text()).slice(0,1000)}catch{}exportTraffic.push(event);}});
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    const seeded=await page.evaluate(async()=>{
      const scene=window.VibeEngine.starter('grove');
      const target=scene.objects.find(object=>object.type==='rock');
      const game={version:28,name:'스켈레탈 애니메이션 브라우저 프로젝트',startLevelId:'level-anim',activeLevelId:'level-anim',assets:[],levels:[{id:'level-anim',scene},{id:'level-other',scene:{...scene,name:'보조 레벨'}}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project/bundle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(game)});
      const bytes=new Uint8Array(await response.arrayBuffer());
      const reopened=await fetch('/api/project/unbundle',{method:'POST',headers:{'Content-Type':'application/zip'},body:new Blob([bytes])}),decoded=await reopened.json().catch(()=>({}));
      return {ok:response.ok&&reopened.ok,error:response.ok&&reopened.ok?'':JSON.stringify(decoded),id:target?.id,bytes:Array.from(bytes),sent:{version:game.version,name:game.name,levels:game.levels.length,keys:Object.keys(game)},decoded:{version:decoded.version,name:decoded.name,levels:decoded.levels?.length,keys:Object.keys(decoded)}};
    });
    assert.equal(seeded.ok,true,'the Browser Studio server must create and reopen a portable format-28 project: '+seeded.error+' '+JSON.stringify(seeded.decoded));
    assert.equal(seeded.decoded.version,28,'the portable format-28 project preserves its project document: sent='+JSON.stringify(seeded.sent)+' decoded='+JSON.stringify(seeded.decoded));
    assert.equal(seeded.decoded.levels,2,'the portable format-28 project preserves its levels');
    await page.locator('#project-file').setInputFiles({name:'skeletal-animation.vibereal',mimeType:'application/zip',buffer:Buffer.from(seeded.bytes)});
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('프로젝트를 열었습니다.'),null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});
    const openedProject=await page.evaluate(async()=>{const response=await fetch('/api/project',{cache:'no-store'}),data=await response.json();return {status:response.status,keys:Object.keys(data),version:data.game?.version,sceneVersion:data.scene?.version,error:data.error};});
    assert.equal(openedProject.version,28,'the browser must save the seeded format-28 project: '+JSON.stringify(openedProject));
    await page.evaluate(patchAnimationProbe);
    await page.locator('.object-row[data-id="'+seeded.id+'"]').click();
    await page.getByRole('button',{name:'모델 가져오기'}).click();
    await page.evaluate(()=>{
      window.__toastHistory=[];
      window.__skeletalAuthoringVersions=[];
      const validate=window.VibeEngine.validate;
      window.VibeEngine.validate=function(value,functions,authoring){if(value.assets?.some(asset=>asset?.skeletalGltf))window.__skeletalAuthoringVersions.push(authoring?.projectVersion);try{return validate(value,functions,authoring);}catch(error){window.__skeletalValidationError={message:error.message,stack:error.stack,projectVersion:authoring?.projectVersion,componentTypes:authoring?.componentTypes};throw error;}};
      new MutationObserver(()=>window.__toastHistory.push(document.querySelector('#toast-message')?.textContent||'')).observe(document.querySelector('#toast-message'),{childList:true,subtree:true,characterData:true});
      document.querySelector('#model-file').addEventListener('change',event=>{window.__selectedModelFiles=Array.from(event.target.files,file=>file.name)});
    });
    await page.locator('#model-file').setInputFiles([
      {name:'character.gltf',mimeType:'model/gltf+json',buffer:Buffer.from(JSON.stringify(document('character.bin',false)))},
      {name:'character.bin',mimeType:'application/octet-stream',buffer:binary()}
    ]);
    try{await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('스켈레탈 메시와 애니메이션 클립을 가져왔습니다.'),null,{timeout:15000});}catch(error){
      const diagnostic=await page.evaluate(async()=>({toast:document.querySelector('#toast-message').textContent,history:window.__toastHistory||[],authoringVersions:window.__skeletalAuthoringVersions||[],validationError:window.__skeletalValidationError||null,files:window.__selectedModelFiles||[],currentFiles:document.querySelector('#model-file').files.length,title:document.querySelector('#project-title')?.textContent,project:(await(await fetch('/api/project',{cache:'no-store'})).json()).game?.version}));
      throw new Error(error.message+'; import diagnostic='+JSON.stringify(diagnostic)+'; page errors='+JSON.stringify(errors));
    }
    assert.deepEqual(await page.evaluate(()=>window.__selectedModelFiles),['character.gltf','character.bin'],'the browser importer receives the selected glTF and sibling binary together');
    try{await page.waitForFunction(()=>{
      const state=document.querySelector('#save-state');
      return state.textContent.includes('자동 저장됨')||state.dataset.error==='true';
    },null,{timeout:5000});}catch(error){
      const state=await page.locator('#save-state').evaluate(node=>({text:node.textContent,error:node.dataset.error,html:node.innerHTML}));
      const storage=await page.evaluate(()=>{try{return JSON.parse(localStorage.getItem('vibereal.project.v1')||'null')}catch{return null}});
      const stored=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
      throw new Error(error.message+'; save state='+JSON.stringify(state)+'; browser project version='+(storage?.version||storage?.game?.version)+'; api version='+stored?.version+'; traffic='+JSON.stringify(projectTraffic)+'; page errors='+JSON.stringify(errors));
    }
    assert.equal(await page.locator('#save-state').getAttribute('data-error'),'false','skeletal import autosave state: '+await page.locator('#save-state').textContent());
    const importedOnDisk=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(importedOnDisk.version,29,'skeletal import promotes the saved project to format 29');
    assert.ok(importedOnDisk.assets.some(asset=>asset.skeletalGltf&&asset.animationClips?.length===3),'skeletal import persists the glTF and all three named state clips');
    assert.ok((await page.evaluate(()=>window.__skeletalAuthoringVersions)).includes(29),'Browser Studio validates the imported asset with project format 29');
    const imported=await page.evaluate(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,object=game.levels[0].scene.objects.find(item=>item.type==='rock'),asset=game.assets.find(item=>item.id===object.assetId);
      return {version:game.version,objectID:object.id,asset,projectName:game.name};
    });
    assert.equal(imported.version,29);
    assert.equal(imported.asset.animationClip,'Walk');
    assert.deepEqual(imported.asset.animationClips.map(clip=>clip.name),['Walk','Attack','Idle']);
    assert.equal(JSON.parse(imported.asset.skeletalGltf).animations.length,3);
    assert.ok(imported.asset.skeletalGltf.includes('data:application/octet-stream;base64,'),'the project stores the binary resource inline');
    assert.equal(JSON.parse(imported.asset.skeletalGltf).scene,0,'a scene-less GLTF source is normalized to a renderable default scene');
    assert.deepEqual(JSON.parse(imported.asset.skeletalGltf).scenes[0].nodes,[0],'scene-less GLTF roots are preserved in the stored playback scene');
    await page.waitForFunction(()=>window.__skeletalBoneSamples?.length>8,null,{timeout:20000});
    let samples=await page.evaluate(()=>window.__skeletalBoneSamples.slice());
    assert.ok(Math.max(...samples)-Math.min(...samples)>.15,'Browser Studio preview animates the selected Walk clip');

    const clip=page.getByLabel('애니메이션 미리보기');
    await clip.selectOption('Attack');
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,asset=game.assets.find(item=>item.skeletalGltf);
      return asset?.animationClip==='Attack';
    },null,{timeout:20000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:20000});
    await page.evaluate(()=>{window.__skeletalBoneSamples.length=0;window.__skeletalActiveClips.length=0;});
    await page.waitForFunction(()=>window.__skeletalBoneSamples?.length>8,null,{timeout:20000});
    samples=await page.evaluate(()=>window.__skeletalBoneSamples.slice());
    const activeClips=await page.evaluate(()=>window.__skeletalActiveClips.slice());
    assert.ok(activeClips.includes('Attack'),'the Attack clip action runs in the Browser Studio preview');
    assert.ok(Math.max(...samples)-Math.min(...samples)>.4,'the selected Attack clip moves the skeleton; range='+(Math.max(...samples)-Math.min(...samples))+' samples='+JSON.stringify(samples.slice(0,24)));

    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.evaluate(patchAnimationProbe);
    await page.waitForFunction(()=>window.__skeletalBoneSamples?.length>8,null,{timeout:20000});
    const reopened=await page.evaluate(async()=>({game:(await(await fetch('/api/project',{cache:'no-store'})).json()).game,clips:window.__skeletalActiveClips.slice()}));
    assert.equal(reopened.game.version,29,'the browser reopens the saved project as format 29');
    assert.equal(reopened.game.assets.find(asset=>asset.skeletalGltf)?.animationClip,'Attack','the selected clip survives project reopen');
    assert.ok(reopened.clips.includes('Attack'),'the reopened Browser Studio plays the saved clip');

    const converted=await page.evaluate(async(targetID)=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,scene=game.levels[0].scene;
      const hero=scene.objects.find(object=>object.type==='player'),imported=scene.objects.find(object=>object.id===targetID);
      if(!hero||!imported?.assetId)throw new Error('the starter player and imported skeletal asset must be available');
      const assetID=imported.assetId;
      hero.type='entity';delete hero.body;hero.components={render:{shape:'player'},controller:{speed:4,jump:7.35}};hero.assetId=assetID;
      scene.logic={version:2,variables:[{id:'markerCount',name:'마커 횟수',scope:'level',type:'number',initial:0}],signals:[],rules:[{id:'attack-hit-rule',name:'공격 적중',event:{type:'signal',name:'attack-hit'},conditions:[],actions:[{type:'add',variable:'level:markerCount',value:1}],once:false}]};
      delete imported.assetId;delete imported.model;game.version=29;
      const response=await fetch('/api/project/bundle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(game)}),bytes=new Uint8Array(await response.arrayBuffer());
      if(!response.ok)throw new Error('could not bundle skeletal player project: '+new TextDecoder().decode(bytes));
      return {heroID:hero.id,bytes:Array.from(bytes)};
    },seeded.id);
    await page.locator('#project-file').setInputFiles({name:'skeletal-player.vibereal',mimeType:'application/zip',buffer:Buffer.from(converted.bytes)});
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('프로젝트를 열었습니다.'),null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});
    await page.locator('.object-row[data-id="'+converted.heroID+'"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정'}).click();
    await page.locator('#component-add-select').selectOption('animation');
    await page.locator('#component-add').click();
    assert.equal(await page.locator('[data-component-key="idleClip"]').inputValue(),'Idle','the authoring form selects the named idle clip');
    assert.equal(await page.locator('[data-component-key="moveClip"]').inputValue(),'Walk','the authoring form selects the named locomotion clip');
    assert.equal(await page.locator('[data-component-key="attackClip"]').inputValue(),'Attack','the authoring form selects the named attack clip');
    await page.locator('[data-component-key="events"]').fill('[{"time":0.25,"signal":"attack-hit"}]');
    const animationSave=page.waitForResponse(response=>{
      const request=response.request();
      if(new URL(response.url()).pathname!=="/api/project"||request.method()!=="PUT")return false;
      try{
        const game=request.postDataJSON()?.game,hero=game?.levels?.[0]?.scene?.objects?.find(object=>object.id===converted.heroID);
        return game?.version===31&&hero?.components?.animation?.attackClip==="Attack"&&hero?.components?.animation?.events?.[0]?.signal==="attack-hit";
      }catch{return false;}
    },{timeout:20000});
    await page.locator('#component-form button[type="submit"]').click();
    let animationSaveResponse;
    try{animationSaveResponse=await animationSave;}catch(error){console.error('animation editor diagnostics',await page.locator('#component-error').textContent(),await page.locator('#save-state').textContent(),await page.locator('[data-component-key="events"]').inputValue());throw error;}
    assert.equal(animationSaveResponse.status(),200,'the state controller is persisted through the project save endpoint');
    await page.waitForFunction(()=>{
      const state=document.querySelector('#save-state');
      return state.textContent.includes('자동 저장됨')&&state.dataset.error==='false';
    },null,{timeout:20000});
    const configured=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    const configuredActor=configured.levels[0].scene.objects.find(object=>object.id===converted.heroID);
    assert.equal(configured.version,31,'saving an attack event marker promotes the project to format 31');
    assert.deepEqual(configuredActor.components.animation,{idleClip:'Idle',moveClip:'Walk',attackClip:'Attack',fadeSeconds:.2,events:[{time:.25,signal:'attack-hit'}]});

    await page.evaluate(()=>{window.__skeletalActionWeights.length=0;window.__skeletalActiveClips.length=0;});
    await page.evaluate(()=>{window.__playButtonProbe={clicks:0,status:[],packets:[],streamErrors:[]};const NativeEventSource=window.EventSource;window.EventSource=class extends NativeEventSource{constructor(...args){super(...args);this.addEventListener('message',event=>{window.__playButtonProbe.packets.push(event.data);if(window.__playButtonProbe.packets.length>24)window.__playButtonProbe.packets.shift()});this.addEventListener('error',()=>{window.__playButtonProbe.streamErrors.push(this.readyState);if(window.__playButtonProbe.streamErrors.length>8)window.__playButtonProbe.streamErrors.shift()});}};document.querySelector('#play').addEventListener('click',()=>window.__playButtonProbe.clicks++,{once:true});new MutationObserver(()=>{window.__playButtonProbe.status.push({mode:document.querySelector('#mode-indicator').textContent,toast:document.querySelector('#toast-message').textContent});if(window.__playButtonProbe.status.length>12)window.__playButtonProbe.status.shift()}).observe(document.querySelector('#mode-indicator'),{subtree:true,childList:true,characterData:true});});
    await page.locator('#play').click();
    try{await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),null,{timeout:15000});}catch(error){console.error('play mode diagnostics',await page.evaluate(()=>({probe:window.__playButtonProbe,button:document.querySelector('#play').outerHTML,disabled:document.querySelector('#play').disabled,toast:document.querySelector('#toast-message').textContent,mode:document.querySelector('#mode-indicator').textContent,save:document.querySelector('#save-state').textContent,stage:document.querySelector('#stage').innerHTML.slice(0,500),dialogs:Array.from(document.querySelectorAll('dialog')).map(dialog=>({id:dialog.id,open:dialog.open})),pageState:document.readyState})),errors, 'runtime traffic='+JSON.stringify(runtimeTraffic));throw error;}
    try{await waitForAnimationWeight(page,'Idle');}catch(error){throw new Error(error.message+'; layered idle diagnostics='+JSON.stringify(await page.evaluate(()=>({weights:window.__skeletalActionWeights.slice(-30),clips:window.__skeletalActiveClips.slice(-30),hips:window.__skeletalHipSamples.slice(-12),spine:window.__skeletalBoneSamples.slice(-12),hands:window.__skeletalHandSamples.slice(-12)}))));}
    await clearAnimationWeights(page);
    await page.evaluate(()=>{window.__skeletalKeyEvents=[];window.addEventListener('keydown',event=>window.__skeletalKeyEvents.push({code:event.code,target:event.target?.tagName,defaultPrevented:event.defaultPrevented}),true)});
    await page.keyboard.down('w');
    let studioMoveBlend;try{studioMoveBlend=await waitForAnimationBlend(page,'Idle','Walk');}catch(error){throw new Error(error.message+'; ui='+JSON.stringify(await page.evaluate(()=>({mode:document.querySelector('#mode-indicator').textContent,toast:document.querySelector('#toast-message').textContent,history:window.__toastHistory?.slice(-12),keyEvents:window.__skeletalKeyEvents,probe:window.__playButtonProbe})))+'; runtime traffic='+JSON.stringify(runtimeTraffic.slice(-20))+'; runtime inputs='+JSON.stringify(runtimeInputs.slice(-12))+'; active clips='+JSON.stringify(await page.evaluate(()=>window.__skeletalActiveClips.slice(-12))));}
    const studioMoveDominant=await waitForAnimationWeight(page,'Walk',studioMoveBlend);
    await clearAnimationWeights(page);
    await page.keyboard.up('w');
    const studioIdleBlend=await waitForAnimationBlend(page,'Walk','Idle');
    await waitForAnimationWeight(page,'Idle',studioIdleBlend);
    await clearAnimationWeights(page);
    await page.keyboard.press('e');
    const studioAttackBlend=await waitForAnimationBlend(page,'Idle','Attack');
    const studioAttackDominant=await waitForAnimationWeight(page,'Attack',studioAttackBlend);
    let studioReturnBlend;try{studioReturnBlend=await waitForAnimationBlend(page,'Attack','Idle',studioAttackDominant+1);}catch(error){throw new Error(error.message+'; return-state diagnostics='+JSON.stringify(await page.evaluate(()=>({weights:window.__skeletalActionWeights.slice(-30),clips:window.__skeletalActiveClips.slice(-30),packets:(window.__playButtonProbe?.packets||[]).slice(-8).map(raw=>{try{const packet=JSON.parse(raw);return{type:packet.type,frame:packet.frame?.animations,status:packet.frame?.status}}catch{return raw}})})))+'; runtime inputs='+JSON.stringify(runtimeInputs.slice(-12)));}
    await waitForAnimationWeight(page,'Idle',studioReturnBlend);
    assert.ok([studioMoveBlend,studioMoveDominant,studioIdleBlend,studioAttackBlend,studioAttackDominant,studioReturnBlend].every(index=>Number.isInteger(index)&&index>0),'Browser Studio observes ordered locomotion, attack, and return crossfade samples');
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('편집 모드'),null,{timeout:15000});

    await page.locator('.object-row[data-id="'+converted.heroID+'"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정'}).click();
    await page.locator('#component-current').selectOption('animation');
    await page.locator('[data-component-key="upperBodyRoot"]').fill('joint');
    const layerSave=page.waitForResponse(response=>{
      const request=response.request();
      if(new URL(response.url()).pathname!=="/api/project"||request.method()!=="PUT")return false;
      try{
        const game=request.postDataJSON()?.game,hero=game?.levels?.[0]?.scene?.objects?.find(object=>object.id===converted.heroID);
        return game?.version===32&&hero?.components?.animation?.upperBodyRoot==="joint";
      }catch{return false;}
    },{timeout:20000});
    await page.locator('#component-form button[type="submit"]').click();
    let layerSaveResponse;
    try{layerSaveResponse=await layerSave;}catch(error){
      console.error('upper-body save diagnostics',await page.evaluate(async()=>({root:document.querySelector('[data-component-key="upperBodyRoot"]')?.value,componentError:document.querySelector('#component-error')?.textContent,save:document.querySelector('#save-state')?.textContent,project:(await(await fetch('/api/project',{cache:'no-store'})).json()).game?.levels?.[0]?.scene?.objects?.map(object=>({id:object.id,animation:object.components?.animation}))})),projectTraffic.slice(-6));
      throw error;
    }
    assert.equal(layerSaveResponse.status(),200,'the upper-body root is persisted in the project');
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨')&&document.querySelector('#save-state').dataset.error==='false',null,{timeout:20000});
    const layeredProject=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(layeredProject.version,32,'authoring an upper-body root promotes the project to format 32');
    assert.equal(layeredProject.levels[0].scene.objects.find(object=>object.id===converted.heroID).components.animation.upperBodyRoot,'joint');
    const unusedSkinValidation=await page.evaluate(({project,heroID})=>{
      const scene=structuredClone(project.levels[0].scene);scene.assets=structuredClone(project.assets);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),rootIndex=gltf.nodes.length,handIndex=rootIndex+1;
      gltf.nodes[0].children.push(rootIndex);
      gltf.nodes.push({name:'unused-spine',children:[handIndex]},{name:'unused-hand'});
      gltf.skins.push({joints:[rootIndex,handIndex]});
      const attack=gltf.animations.find(clip=>clip.name==='Attack'),channel=structuredClone(attack.channels[0]);
      channel.target.node=handIndex;attack.channels.push(channel);asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.id===heroID);hero.components.animation.upperBodyRoot='unused-spine';
      try{window.VibeEngine.validate(scene,project.projectFunctions||[],{projectVersion:32,componentTypes:project.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    },{project:layeredProject,heroID:converted.heroID});
    assert.equal(unusedSkinValidation.accepted,false,'the Browser Studio rejects upper-body roots and Attack tracks from skins unused by every mesh');
    assert.match(unusedSkinValidation.error,/실제 스키닝 메시/);
    const nonDefaultSceneSkinValidation=await page.evaluate(({project,heroID})=>{
      const scene=structuredClone(project.levels[0].scene);scene.assets=structuredClone(project.assets);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),sceneRoot=gltf.nodes.length,meshNode=sceneRoot+1,spine=sceneRoot+2,hand=sceneRoot+3;
      gltf.nodes.push({children:[meshNode,spine]},{mesh:0,skin:1},{name:'non-default-spine',children:[hand]},{name:'non-default-hand'});
      gltf.scenes.push({nodes:[sceneRoot]});gltf.skins.push({joints:[spine,hand]});
      const attack=gltf.animations.find(clip=>clip.name==='Attack'),channel=structuredClone(attack.channels[0]);channel.target.node=hand;attack.channels.push(channel);asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.id===heroID);hero.components.animation.upperBodyRoot='non-default-spine';
      try{window.VibeEngine.validate(scene,project.projectFunctions||[],{projectVersion:32,componentTypes:project.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    },{project:layeredProject,heroID:converted.heroID});
    assert.equal(nonDefaultSceneSkinValidation.accepted,false,'the Browser Studio rejects a root used only by a skinned mesh outside the active glTF scene');
    assert.match(nonDefaultSceneSkinValidation.error,/실제 스키닝 메시/);
    const offSceneJointValidation=await page.evaluate(({project,heroID})=>{
      const scene=structuredClone(project.levels[0].scene);scene.assets=structuredClone(project.assets);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),spine=gltf.nodes.length,hand=spine+1;
      gltf.nodes.push({name:'off-scene-spine',children:[hand]},{name:'off-scene-hand'});gltf.skins[0].joints=[spine,hand];
      const attack=gltf.animations.find(clip=>clip.name==='Attack'),channel=structuredClone(attack.channels[0]);channel.target.node=hand;attack.channels=[channel];asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.id===heroID);hero.components.animation.upperBodyRoot='off-scene-spine';
      try{window.VibeEngine.validate(scene,project.projectFunctions||[],{projectVersion:32,componentTypes:project.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    },{project:layeredProject,heroID:converted.heroID});
    assert.equal(offSceneJointValidation.accepted,false,'the Browser Studio rejects skin joints outside the selected glTF scene even when an active mesh references that skin');
    assert.match(offSceneJointValidation.error,/실제 스키닝 메시/);
    const unusedAttackTrackValidation=await page.evaluate(({project,heroID})=>{
      const scene=structuredClone(project.levels[0].scene);scene.assets=structuredClone(project.assets);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),parentIndex=gltf.nodes.findIndex(node=>node.name==='joint'),rootIndex=gltf.nodes.length,handIndex=rootIndex+1;
      gltf.nodes[parentIndex].children.push(rootIndex);
      gltf.nodes.push({name:'unused-spine',children:[handIndex]},{name:'unused-hand'});
      gltf.skins.push({joints:[rootIndex,handIndex]});
      const attack=gltf.animations.find(clip=>clip.name==='Attack'),channel=structuredClone(attack.channels[0]);
      channel.target.node=handIndex;attack.channels=[channel];asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.id===heroID);hero.components.animation.upperBodyRoot='joint';
      try{window.VibeEngine.validate(scene,project.projectFunctions||[],{projectVersion:32,componentTypes:project.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    },{project:layeredProject,heroID:converted.heroID});
    assert.equal(unusedAttackTrackValidation.accepted,false,'the Browser Studio rejects Attack tracks from an unused skin even below a used root');
    assert.match(unusedAttackTrackValidation.error,/공격 클립/);
    const ancestorLocomotionValidation=await page.evaluate(({project,heroID})=>{
      const scene=structuredClone(project.levels[0].scene);scene.assets=structuredClone(project.assets);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf);
      for(const name of ['Idle','Walk']){
        const clip=gltf.animations.find(value=>value.name===name),channel=structuredClone(clip.channels[0]);
        channel.target.node=0;clip.channels=[channel];
      }
      asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.id===heroID);hero.components.animation.upperBodyRoot='joint';
      try{window.VibeEngine.validate(scene,project.projectFunctions||[],{projectVersion:32,componentTypes:project.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    },{project:layeredProject,heroID:converted.heroID});
    assert.equal(ancestorLocomotionValidation.accepted,true,'the Browser Studio accepts locomotion tracks on an ancestor transform that affects the active skinned mesh');

    await page.evaluate(()=>{window.__skeletalActionWeights.length=0;window.__skeletalActiveClips.length=0;window.__skeletalHipSamples.length=0;window.__skeletalBoneSamples.length=0;window.__skeletalHandSamples.length=0;});
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),null,{timeout:15000});
    try{await waitForAnimationWeight(page,'Idle');}catch(error){throw new Error(error.message+'; layered idle diagnostics='+JSON.stringify(await page.evaluate(()=>({weights:window.__skeletalActionWeights.slice(-30),clips:window.__skeletalActiveClips.slice(-30),hips:window.__skeletalHipSamples.slice(-12),spine:window.__skeletalBoneSamples.slice(-12),hands:window.__skeletalHandSamples.slice(-12)}))));}
    await page.keyboard.down('w');
    await waitForAnimationWeight(page,'Walk');
    await page.evaluate(()=>{window.__skeletalActionWeights.length=0;window.__skeletalHipSamples.length=0;window.__skeletalBoneSamples.length=0;window.__skeletalHandSamples.length=0;});
    await page.keyboard.press('e');
    try{await page.waitForFunction(()=>window.__skeletalActionWeights.some(weights=>weights['Walk::lowerBody']>.5&&weights['Attack::upperBody']>.5),null,{timeout:10000});}catch(error){throw new Error(error.message+'; upper-body diagnostics='+JSON.stringify(await page.evaluate(()=>({weights:window.__skeletalActionWeights.slice(-40),clips:window.__skeletalActiveClips.slice(-40),hips:window.__skeletalHipSamples.slice(-20),spine:window.__skeletalBoneSamples.slice(-20),hands:window.__skeletalHandSamples.slice(-20),mode:document.querySelector('#mode-indicator').textContent,toast:document.querySelector('#toast-message').textContent}))));}
    const studioLayerSamples=await page.evaluate(()=>({weights:window.__skeletalActionWeights.slice(),hips:window.__skeletalHipSamples.slice(),spine:window.__skeletalBoneSamples.slice(),hands:window.__skeletalHandSamples.slice()}));
    assert.ok(studioLayerSamples.weights.some(weights=>weights['Walk::lowerBody']>.5&&weights['Attack::upperBody']>.5),'Browser Studio keeps lower-body locomotion and the upper-body attack active together');
    assert.ok(studioLayerSamples.weights.every(weights=>(weights.Attack||0)<.01),'the full-body attack action is not also playing');
    assert.ok(studioLayerSamples.hips.length>2&&Math.max(...studioLayerSamples.hips)<=1.05,'lower-body hips follow the masked Walk clip, not the full-body Attack clip');
    assert.ok(Math.max(...studioLayerSamples.spine)-Math.min(...studioLayerSamples.spine)>.5&&Math.max(...studioLayerSamples.hands)-Math.min(...studioLayerSamples.hands)>.5,'the selected spine root and its hand descendant receive the filtered Attack tracks');
    await page.keyboard.up('w');
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('편집 모드'),null,{timeout:15000});

    const legacyReopen=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json(),game=structuredClone(current.game),asset=game.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf);
      delete gltf.scene;delete gltf.scenes;asset.skeletalGltf=JSON.stringify(gltf);
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      const stored=await(await fetch('/api/project',{cache:'no-store'})).json(),reopenedAsset=stored.game.assets.find(value=>value.id===asset.id),normalized=JSON.parse(reopenedAsset.skeletalGltf);
      return {status:response.status,version:stored.game.version,upperBodyRoot:stored.game.levels[0].scene.objects.find(object=>object.components?.animation)?.components?.animation?.upperBodyRoot,payload:reopenedAsset.skeletalGltf,scene:normalized.scene,roots:normalized.scenes?.[0]?.nodes};
    });
    assert.equal(legacyReopen.status,200,'the Browser Studio accepts a saved format-29 style asset with a scene-less glTF payload');
    assert.equal(legacyReopen.version,32);
    assert.equal(legacyReopen.upperBodyRoot,'joint');
    assert.equal(legacyReopen.scene,0,'reopening an older saved skeletal project adds its default playback scene');
    assert.deepEqual(legacyReopen.roots,[0],'legacy hierarchy roots remain rendered after the project is reopened');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.evaluate(patchAnimationProbe);
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),null,{timeout:15000});
    await waitForAnimationWeight(page,'Idle');
    await page.waitForFunction(()=>window.__skeletalBoneSamples.length>2,null,{timeout:10000});
    const reopenedPlayback=await page.evaluate(()=>({clips:window.__skeletalActiveClips.slice(),samples:window.__skeletalBoneSamples.slice()}));
    assert.ok(reopenedPlayback.clips.includes('Idle')&&reopenedPlayback.samples.length>2,'a reopened legacy scene-less skeletal project plays in Browser Studio: '+JSON.stringify(reopenedPlayback));
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('편집 모드'),null,{timeout:15000});

    const rootMotionBundle=await page.evaluate(async({heroID})=>{
      const current=await(await fetch('/api/project',{cache:'no-store'})).json(),game=structuredClone(current.game),scene=game.levels[0].scene;
      const hero=scene.objects.find(object=>object.id===heroID),asset=game.assets.find(value=>value.id===hero.assetId),gltf=JSON.parse(asset.skeletalGltf),rootIndex=gltf.nodes.findIndex(node=>node.name==='hips');
      if(rootIndex<0||gltf.buffers.length!==1)throw new Error('the test asset must contain a unique hips joint and one embedded buffer');
      const walk=gltf.animations.find(clip=>clip.name==='Walk'),rootChannel=walk?.channels.find(channel=>channel.target.node===rootIndex&&channel.target.path==='translation');
      if(!walk||!rootChannel)throw new Error('the test Walk clip must contain a hips translation track');
      const legIndex=gltf.nodes.length;gltf.nodes[rootIndex].children.push(legIndex);gltf.nodes.push({name:'leg'});gltf.skins[0].joints.push(legIndex);
      for(const clip of gltf.animations){const channel=clip.channels.find(value=>value.target.node===rootIndex&&value.target.path==='translation');if(!channel)throw new Error('the '+clip.name+' test clip must contain the root translation track');clip.channels.push({...structuredClone(channel),target:{node:legIndex,path:'translation'}});}
      const sourceURI=gltf.buffers[0].uri,comma=sourceURI.indexOf(','),source=Uint8Array.from(atob(sourceURI.slice(comma+1)),character=>character.charCodeAt(0));
      const bytes=new Uint8Array(source.length+24);bytes.set(source);const values=new DataView(bytes.buffer);
      [0,0,0,0,0,1].forEach((value,index)=>values.setFloat32(source.length+index*4,value,true));
      gltf.buffers[0].byteLength=bytes.length;gltf.buffers[0].uri='data:application/octet-stream;base64,'+btoa(String.fromCharCode(...bytes));
      gltf.bufferViews.push({buffer:0,byteOffset:source.length,byteLength:24});
      const output=gltf.accessors.length;gltf.accessors.push({bufferView:gltf.bufferViews.length-1,componentType:5126,count:2,type:'VEC3'});
      walk.samplers.push({input:walk.samplers[rootChannel.sampler].input,output,interpolation:'LINEAR'});rootChannel.sampler=walk.samplers.length-1;
      asset.skeletalGltf=JSON.stringify(gltf);hero.components.animation.rootMotionNode='hips';game.version=33;
      const response=await fetch('/api/project/bundle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(game)}),bytesOut=new Uint8Array(await response.arrayBuffer());
      if(!response.ok)throw new Error('could not bundle the format-33 root-motion project: '+new TextDecoder().decode(bytesOut));
      return {bytes:Array.from(bytesOut)};
    },{heroID:converted.heroID});
    await page.locator('#project-file').setInputFiles({name:'root-motion.vibereal',mimeType:'application/zip',buffer:Buffer.from(rootMotionBundle.bytes)});
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('프로젝트를 열었습니다.'),null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨')&&document.querySelector('#save-state').dataset.error==='false',null,{timeout:20000});
    const rootMotionProject=await page.evaluate(async()=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,hero=game.levels[0].scene.objects.find(object=>object.components?.animation);return {version:game.version,rootMotionNode:hero.components.animation.rootMotionNode,skeletalGltf:game.assets.find(asset=>asset.skeletalGltf).skeletalGltf};});
    assert.equal(rootMotionProject.version,33,'root-motion authoring promotes and saves project format 33');
    assert.equal(rootMotionProject.rootMotionNode,'hips','root-motion authoring saves the selected active skin joint');
    const extractedLowerTrackValidation=await page.evaluate(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,scene=structuredClone(game.levels[0].scene);scene.assets=structuredClone(game.assets||[]);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),rootIndex=gltf.nodes.findIndex(node=>node.name==='hips'),legIndex=gltf.nodes.findIndex(node=>node.name==='leg');
      if(rootIndex<0||legIndex<0)throw new Error('the root-motion fixture must contain hips and leg joints');
      gltf.nodes[rootIndex].children=gltf.nodes[rootIndex].children.filter(index=>index!==legIndex);gltf.skins[0].joints=gltf.skins[0].joints.filter(index=>index!==legIndex);
      for(const clip of gltf.animations)clip.channels=clip.channels.filter(channel=>channel.target.node!==legIndex);
      gltf.nodes.splice(legIndex,1);asset.skeletalGltf=JSON.stringify(gltf);
      const hero=scene.objects.find(object=>object.components?.animation);hero.components.animation.upperBodyRoot='joint';
      try{window.VibeEngine.validate(scene,game.projectFunctions||[],{projectVersion:33,componentTypes:game.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    });
    assert.equal(extractedLowerTrackValidation.accepted,false,'the Browser Studio rejects a root-motion-only lower layer after extracting its translation');
    assert.match(extractedLowerTrackValidation.error,/상체 루트 본 바깥의 트랙/);
    const rotatedRootMotionValidation=await page.evaluate(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,scene=structuredClone(game.levels[0].scene);scene.assets=structuredClone(game.assets||[]);
      const asset=scene.assets.find(value=>value.skeletalGltf),gltf=JSON.parse(asset.skeletalGltf),rootIndex=gltf.nodes.findIndex(node=>node.name==='hips');gltf.nodes[rootIndex].rotation=[0,.70710678,0,.70710678];asset.skeletalGltf=JSON.stringify(gltf);
      try{window.VibeEngine.validate(scene,game.projectFunctions||[],{projectVersion:33,componentTypes:game.componentTypes||[]});return{accepted:true,error:''};}
      catch(error){return{accepted:false,error:error.message};}
    });
    assert.equal(rotatedRootMotionValidation.accepted,false,'the Browser Studio rejects a rotated root-motion joint whose local planar curve would not match actor movement');
    assert.match(rotatedRootMotionValidation.error,/루트 모션 본은 회전·크기/);
    await page.evaluate(()=>{
      window.__rootMotionProbeEnabled=true;window.__skeletalRootMotionZSamples.length=0;window.__skeletalActionWeights.length=0;window.__skeletalActiveClips.length=0;
      window.__playButtonProbe={packets:[]};const NativeEventSource=window.EventSource;window.EventSource=class extends NativeEventSource{constructor(...args){super(...args);this.addEventListener('message',event=>{window.__playButtonProbe.packets.push(event.data);if(window.__playButtonProbe.packets.length>48)window.__playButtonProbe.packets.shift();});}};
    });
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),null,{timeout:15000});
    await page.waitForFunction(()=>window.__skeletalActiveClips.includes('Idle::rootMotionExtracted'),null,{timeout:10000});
    await page.waitForFunction(heroID=>window.__playButtonProbe.packets.some(raw=>{try{return JSON.parse(raw).frame?.poses?.some(item=>item.id===heroID)}catch{return false}}),converted.heroID,{timeout:10000});
    const rootMotionStart=await page.evaluate(heroID=>{
      for(const raw of window.__playButtonProbe.packets.slice().reverse())try{const packet=JSON.parse(raw),pose=packet.frame?.poses?.find(item=>item.id===heroID);if(pose)return pose.p;}catch{}
      return null;
    },converted.heroID);
    assert.ok(rootMotionStart,'the Browser Studio runtime streams the selected actor pose');
    await page.keyboard.down('w');
    try{await page.waitForFunction(([heroID,start])=>window.__playButtonProbe.packets.some(raw=>{try{const packet=JSON.parse(raw),pose=packet.frame?.poses?.find(item=>item.id===heroID),animation=packet.frame?.animations?.find(item=>item.id===heroID);return pose&&animation&&animation.rootMotionTime>.25&&Math.hypot(pose.p[0]-start[0],pose.p[2]-start[2])>.25;}catch{return false;}}),[converted.heroID,rootMotionStart],{timeout:10000});}catch(error){throw new Error(error.message+'; root-motion runtime diagnostics='+JSON.stringify(await page.evaluate(()=>({mode:document.querySelector('#mode-indicator').textContent,toast:document.querySelector('#toast-message').textContent,clips:window.__skeletalActiveClips.slice(-12),hipZ:window.__skeletalRootMotionZSamples.slice(-12),frames:window.__playButtonProbe.packets.slice(-8)}))));}
    await page.keyboard.up('w');
    const rootMotionSamples=await page.evaluate(heroID=>{
      const packets=window.__playButtonProbe.packets.map(raw=>{try{return JSON.parse(raw)}catch{return null}}).filter(packet=>packet?.frame?.poses);
      const poses=packets.map(packet=>packet.frame.poses.find(item=>item.id===heroID)?.p).filter(Boolean),times=packets.map(packet=>packet.frame.animations?.find(item=>item.id===heroID)?.rootMotionTime).filter(Number.isFinite);
      const range=window.__skeletalRootMotionZSamples.length?Math.max(...window.__skeletalRootMotionZSamples)-Math.min(...window.__skeletalRootMotionZSamples):Infinity;
      return {poses,times,rootZRange:range,clips:window.__skeletalActiveClips.slice()};
    },converted.heroID);
    const rootMotionDistance=Math.max(...rootMotionSamples.poses.map(pose=>Math.hypot(pose[0]-rootMotionStart[0],pose[2]-rootMotionStart[2])));
    assert.ok(rootMotionDistance>.25,'Browser Studio physics moves the actor from its authored joint curve: '+JSON.stringify(rootMotionSamples));
    assert.ok(rootMotionSamples.times.some(time=>time>.25),'the browser frame exposes fixed-step root-motion time');
    assert.ok(rootMotionSamples.rootZRange<1e-6,'the renderer removes extracted root translation instead of applying it twice: '+rootMotionSamples.rootZRange);
    assert.ok(rootMotionSamples.clips.includes('Walk::rootMotionExtracted'),'the renderer plays locomotion with the extracted root translation removed');
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('편집 모드'),null,{timeout:15000});
    await page.evaluate(()=>{window.__rootMotionProbeEnabled=false;});

    const downloadPromise=page.waitForEvent('download',{timeout:10000}).catch(async error=>{
      const diagnostic=await page.evaluate(()=>({toast:document.querySelector('#toast-message').textContent,status:document.querySelector('#export-status-message').textContent,disabled:document.querySelector('#export').disabled,save:document.querySelector('#save-state').textContent,error:document.querySelector('#save-state').dataset.error}));
      throw new Error(error.message+'; export diagnostic='+JSON.stringify(diagnostic)+' traffic='+JSON.stringify(exportTraffic));
    });
    await page.locator('#export').click();
    const download=await downloadPromise;
    assert.equal(await download.failure(),null);
    const html=await fs.readFile(await download.path(),'utf8'),match=html.match(/\nconst scene=(.*?);\nconst gameUI=/s);
    assert(match,'standalone HTML contains the serialized game');
    assert.ok(html.includes('var VibeGLTF='),'standalone HTML bundles the GLTF animation runtime');
    const runtime=JSON.parse(match[1]);
    assert.equal(runtime.authoringProjectVersion,33);
    const exported=runtime.assets.find(asset=>asset.id===imported.asset.id);
    assert.equal(exported.animationClip,'Attack');
    assert.equal(exported.skeletalGltf,rootMotionProject.skeletalGltf,'standalone HTML preserves the saved root-motion glTF payload');
    const gamePage=await browser.newPage({viewport:{width:1280,height:800}});
    gamePage.on('pageerror',error=>errors.push(error.message));
    const server=http.createServer((_request,response)=>{response.writeHead(200,{'Content-Type':'text/html; charset=utf-8'});response.end(html);});
    try{
      await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
      await gamePage.goto('http://127.0.0.1:'+server.address().port+'/game.html',{waitUntil:'domcontentloaded'});
      await gamePage.waitForFunction(()=>Boolean(window.VibeLevels),null,{timeout:20000});
      await gamePage.locator('#input-settings').waitFor({timeout:20000});
      await gamePage.evaluate(patchAnimationProbe);
      await gamePage.evaluate(()=>{window.__rootMotionProbeEnabled=true;});
      try{await gamePage.waitForFunction(()=>window.__skeletalBoneSamples?.length>8,null,{timeout:20000});}catch(error){throw new Error(error.message+'; standalone animation diagnostics='+JSON.stringify(await gamePage.evaluate(()=>({state:document.querySelector('#state')?.textContent,probeInstalled:window.__skeletalProbeInstalled,threeAnimationMixer:!!window.THREE?.AnimationMixer,levels:typeof window.VibeLevels,clips:window.__skeletalActiveClips?.slice(-12),weights:window.__skeletalActionWeights?.slice(-12),body:document.querySelector('#world')?.textContent?.slice(0,300)})))+'; page errors='+JSON.stringify(errors));}
      await gamePage.waitForFunction(()=>window.__skeletalActionWeights.some(weights=>weights['Idle::rootMotionExtracted']>.8),null,{timeout:10000});
      const exportedPlayback=await gamePage.evaluate(()=>({clips:window.__skeletalActiveClips.slice(),samples:window.__skeletalBoneSamples.slice()}));
      assert.ok(exportedPlayback.clips.includes('Idle::rootMotionExtracted'),'standalone HTML starts the root-extracted idle clip');
      await clearAnimationWeights(gamePage);
      await gamePage.keyboard.down('w');
      const exportMoveBlend=await waitForAnimationBlend(gamePage,'Idle::rootMotionExtracted','Walk::rootMotionExtracted');
      await waitForAnimationWeight(gamePage,'Walk::rootMotionExtracted',exportMoveBlend);
      await gamePage.waitForFunction(()=>window.__skeletalRootMotionZSamples.length>8,null,{timeout:10000});
      const exportedMoveRootZRange=await gamePage.evaluate(()=>Math.max(...window.__skeletalRootMotionZSamples)-Math.min(...window.__skeletalRootMotionZSamples));
      assert.ok(exportedMoveRootZRange<1e-6,'standalone HTML strips the extracted root translation from the moving skeletal action');
      await clearAnimationWeights(gamePage);
      await gamePage.keyboard.up('w');
      const exportIdleBlend=await waitForAnimationBlend(gamePage,'Walk::rootMotionExtracted','Idle::rootMotionExtracted');
      await waitForAnimationWeight(gamePage,'Idle::rootMotionExtracted',exportIdleBlend);
      assert.ok(Math.max(...exportedPlayback.samples)-Math.min(...exportedPlayback.samples)>.5,'the standalone HTML animates the skeletal mesh');
      assert.deepEqual(errors,[],'Browser Studio and exported standalone HTML start without client errors');
    }finally{await gamePage.close();await new Promise(resolve=>server.close(resolve));}
    const skeletalObjectID=await page.evaluate(async()=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,assetIDs=new Set(game.assets.filter(asset=>asset.skeletalGltf).map(asset=>asset.id));return game.levels.find(level=>level.id===game.activeLevelId)?.scene.objects.find(object=>assetIDs.has(object.assetId))?.id||null;});
    assert.ok(skeletalObjectID,'the final project has an active object linked to the skeletal asset');
    await page.locator('.object-row[data-id="'+skeletalObjectID+'"]').click();
    await page.locator('#project-menu-button').click();
    const aiAnimationMenu=page.locator('[data-action="ai-animation"]');
    assert.equal(await aiAnimationMenu.isDisabled(),false,'AI animation is available for the selected skeletal asset');
    await aiAnimationMenu.click();await page.locator('#ai-animation-dialog[open]').waitFor();
    assert.match(await page.locator('#ai-animation-dialog .field-note').first().innerText(),/메시 정점, 텍스처와 프로젝트 장면은 보내지 않습니다/,'the dialog states the animation privacy boundary');
    await page.locator('#ai-animation-prompt').fill('천천히 손을 들어 인사하는 동작');
    await page.locator('#ai-animation-name').fill('Wave');
    await page.locator('#ai-animation-generate').click();
    await page.waitForFunction(()=>!document.querySelector('#ai-animation-save').disabled);
    await page.locator('#ai-animation-save').click();
    await page.waitForFunction(()=>document.querySelector('#ai-animation-error').textContent.includes('확인한 사용 조건'));
    assert.equal(await page.locator('#ai-animation-dialog').evaluate(node=>node.open),true,'saving generated animation requires recorded usage terms');
    await page.locator('#ai-animation-license').fill('OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용');
    await page.locator('#ai-animation-save').click();
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game,asset=game.assets.find(item=>item.skeletalGltf);
      return game.version===36&&asset?.animationClips?.some(clip=>clip.name==='Wave')&&JSON.parse(asset.skeletalGltf).animations.some(clip=>clip.name==='Wave');
    },null,{timeout:20000});
    const generated=await page.evaluate(async()=>({game:(await(await fetch('/api/project',{cache:'no-store'})).json()).game,errors:document.querySelector('#ai-animation-error').textContent}));
    const generatedAsset=generated.game.assets.find(asset=>asset.skeletalGltf);
    assert.equal(generated.game.version,36,'AI-generated animation provenance promotes the project to format 36');
    assert.deepEqual(generatedAsset.animationClips.map(item=>item.name).slice(-1),['Wave']);
    assert.equal(JSON.parse(generatedAsset.skeletalGltf).animations.at(-1).name,'Wave','generated keyframes are persisted in standard glTF animation data');
    assert.ok(generatedAsset.tags.includes('ai-generated')&&generatedAsset.creationTool.includes('fixture-animation-model'),'the project records AI generation provenance');
    assert.equal(generatedAsset.license,'OpenAI 사용 조건 확인 · 프로젝트 내 사용 허용');
    assert.equal(generatedAsset.sourceUrl,'https://api.openai.com/v1/responses');
    assert.equal(generatedAsset.creator,'OpenAI');
    assert.equal(generatedAsset.creationTool,'OpenAI Responses API · fixture-animation-model');
    const previewClip=page.locator('#inspector-content label.field').filter({hasText:'애니메이션 미리보기'}).locator('select');
    assert.ok((await previewClip.locator('option').allTextContents()).some(option=>option.includes('Wave')),'the generated clip appears in the existing preview selector');
    await previewClip.selectOption('Wave');
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨')&&document.querySelector('#save-state').dataset.error==='false',null,{timeout:20000});
    await page.waitForFunction(async()=>{const game=(await(await fetch('/api/project',{cache:'no-store'})).json()).game;return game.assets.find(item=>item.skeletalGltf)?.animationClip==='Wave';});
    generated.game=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(generated.game.assets.find(asset=>asset.skeletalGltf)?.animationClip,'Wave','selected generated preview is saved before bundling');
    assert.equal(animationRequests.length,1,'AI animation makes one provider request');
    assert.deepEqual(Object.keys(animationRequests[0]),['prompt','name','duration','joints']);
    assert.ok(animationRequests[0].joints.length>0&&animationRequests[0].joints.length<=256,'only the bounded requested skeleton joints are sent');
    const generatedBundle=await page.request.post(new URL('/api/project/bundle',url).href,{data:generated.game,headers:{'content-type':'application/json'} });
    assert.equal(generatedBundle.status(),200,'generated animation uses the normal project bundler');
    const generatedUnbundle=await page.request.post(new URL('/api/project/unbundle',url).href,{data:await generatedBundle.body(),headers:{'content-type':'application/zip'} });
    assert.equal(generatedUnbundle.status(),200,'generated glTF clips survive project bundle round-trip');
    const generatedUnbundled=(await generatedUnbundle.json()).assets;
    const generatedRoundTrip=generatedUnbundled.find(asset=>asset.skeletalGltf);
    assert.equal(generatedRoundTrip?.animationClips.at(-1).name,'Wave');
    assert.equal(generatedRoundTrip?.animationClip,'Wave','the selected generated preview survives bundle round trip: '+JSON.stringify({input:generated.game.assets.filter(asset=>asset.skeletalGltf).map(asset=>asset.animationClip),output:generatedUnbundled.filter(asset=>asset.skeletalGltf).map(asset=>asset.animationClip)}));
    assert.equal(generatedRoundTrip?.license,generatedAsset.license);
    assert.equal(generatedRoundTrip?.sourceUrl,generatedAsset.sourceUrl);
    assert.equal(generatedRoundTrip?.creator,generatedAsset.creator);
    assert.equal(generatedRoundTrip?.creationTool,generatedAsset.creationTool);
    console.log('PASS: skeletal GLTF import, AI-generated animation privacy/storage, clip preview selection, and standalone HTML export.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
