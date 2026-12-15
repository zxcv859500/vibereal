'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {chromium}=require('playwright');
const png='iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAAEUlEQVR4nGP4nyLyX6TifwMAFGYEgqm7UaIAAAAASUVORK5CYII=';
function crc32(bytes){let value=0xffffffff;for(const byte of bytes){value^=byte;for(let bit=0;bit<8;bit++)value=value&1?0xedb88320^(value>>>1):value>>>1;}return (value^0xffffffff)>>>0;}
function pngChunk(type,payload){const chunk=Buffer.alloc(payload.length+12);chunk.writeUInt32BE(payload.length,0);chunk.write(type,4,4,'ascii');payload.copy(chunk,8);chunk.writeUInt32BE(crc32(chunk.subarray(4,8+payload.length)),8+payload.length);return chunk;}
function animatedPNG(){const bytes=Buffer.from(png,'base64'),ihdrEnd=33,animationControl=pngChunk('acTL',Buffer.from([0,0,0,1,0,0,0,0]));return Buffer.concat([bytes.subarray(0,ihdrEnd),animationControl,bytes.subarray(ihdrEnd)]);}
function pngWithDimensions(width,height){const bytes=Buffer.from(png,'base64');bytes.writeUInt32BE(width,16);bytes.writeUInt32BE(height,20);bytes.writeUInt32BE(crc32(bytes.subarray(12,29)),29);return bytes;}

const instanceFile=process.env.VIBEREAL_INSTANCE;
if(!instanceFile)throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main(){
  const {url}=JSON.parse(await fs.readFile(instanceFile,'utf8'));
  const config={headless:true,args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath=process.env.CHROMIUM_BIN||(await fs.stat('/usr/bin/chromium').then(()=>'/usr/bin/chromium').catch(()=>''));
  if(executablePath)config.executablePath=executablePath;
  const browser=await chromium.launch(config);
  try{
    const page=await browser.newPage({acceptDownloads:true,viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});

    const seeded=await page.evaluate(async(png)=>{
      const current=await(await fetch('/api/project')).json(),scene=window.VibeEngine.starter('grove');
      const rock=scene.objects.find(item=>item.type==='rock');
      const mesh={id:'pbr_mesh',name:'PBR mesh',kind:'mesh',model:{name:'triangle.obj',vertices:[-.5,0,0,.5,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]}};
      const noUVMesh={id:'pbr_mesh_without_uvs',name:'PBR mesh without UVs',kind:'mesh',model:{name:'no-uv.obj',vertices:[-.5,0,0,.5,0,0,0,1,0],indices:[0,1,2]}};
      const noUVRock={...rock,id:'rock-no-uv',name:'No UV mesh',x:3,assetId:noUVMesh.id};
      rock.assetId=mesh.id;
      scene.objects.push(noUVRock);
      const game={version:24,name:'PBR 브라우저 프로젝트',startLevelId:'level-pbr',activeLevelId:'level-pbr',
        assets:[mesh,noUVMesh],levels:[{id:'level-pbr',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    },png);
    assert.deepEqual(seeded,{ok:true,error:''},'the server must accept an unmodified format 24 mesh project');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    const rockID=await page.evaluate(async()=>{
      const game=(await(await fetch('/api/project')).json()).game;
      return game.levels[0].scene.objects.find(object=>object.assetId==='pbr_mesh').id;
    });
    await page.locator('.object-row[data-id="'+rockID+'"]').click();

    const roughness=page.getByLabel('표면 거칠기'),metalness=page.getByLabel('금속성');
    await roughness.waitFor({timeout:10000});
    assert.equal(await roughness.inputValue(),'0.96','default mesh roughness is visible');
    assert.equal(await metalness.inputValue(),'0','default mesh metalness is visible');
    await roughness.fill('0.27');
    await roughness.press('Tab');
    await page.waitForFunction(async()=>{
      const asset=(await(await fetch('/api/project')).json()).game?.assets?.find(item=>item.id==='pbr_mesh');
      return asset?.roughness===0.27;
    },null,{timeout:15000});
    await page.getByLabel('금속성').fill('0.73');
    await page.getByLabel('금속성').press('Tab');
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project')).json()).game,asset=game?.assets?.find(item=>item.id==='pbr_mesh');
      return game?.version===25&&asset?.roughness===0.27&&asset?.metalness===0.73;
    },null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});

    const imageFile={name:'normal.png',mimeType:'image/png',buffer:Buffer.from(png,'base64')};
    const noUVRockID=await page.evaluate(async()=> (await(await fetch('/api/project')).json()).game.levels[0].scene.objects.find(item=>item.assetId==='pbr_mesh_without_uvs').id);
    await page.locator('.object-row[data-id="'+noUVRockID+'"]').click();
    await page.getByRole('button',{name:'법선 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles(imageFile);
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('UV 좌표'),null,{timeout:10000});
    const rejectedMap=await page.evaluate(async()=>{const game=(await(await fetch('/api/project')).json()).game;return {version:game.version,imageCount:game.assets.filter(item=>item.kind==='image').length};});
    assert.deepEqual(rejectedMap,{version:25,imageCount:0},'rejecting a map without mesh UVs leaves the project unchanged');
    await page.locator('.object-row[data-id="'+rockID+'"]').click();

    await page.getByRole('button',{name:'법선 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles({name:'animated.png',mimeType:'image/png',buffer:animatedPNG()});
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('애니메이션 PNG'),null,{timeout:10000});
    const rejectedAnimation=await page.evaluate(async()=>{const game=(await(await fetch('/api/project')).json()).game;return {version:game.version,imageCount:game.assets.filter(item=>item.kind==='image').length};});
    assert.deepEqual(rejectedAnimation,{version:25,imageCount:0},'rejecting APNG leaves the project unchanged');
    await page.getByRole('button',{name:'법선 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles({name:'oversized.png',mimeType:'image/png',buffer:pngWithDimensions(2049,1)});
    await page.waitForFunction(()=>document.querySelector('#toast-message').textContent.includes('1~2048픽셀'),null,{timeout:10000});
    const rejectedOversize=await page.evaluate(async()=>{const game=(await(await fetch('/api/project')).json()).game;return {version:game.version,imageCount:game.assets.filter(item=>item.kind==='image').length};});
    assert.deepEqual(rejectedOversize,{version:25,imageCount:0},'rejecting an oversized image leaves the project unchanged');

    await page.getByRole('button',{name:'법선 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles(imageFile);
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='저장 중…',null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const normalImageID=await page.evaluate(async()=> (await(await fetch('/api/project')).json()).game.assets.find(item=>item.id==='pbr_mesh').normalImageId);
    assert.ok(normalImageID,'a fresh Browser Studio project must save its imported normal PNG asset');
    assert.equal(await page.getByLabel('법선 맵').inputValue(),normalImageID,'the imported normal PNG is assigned immediately');
    await page.getByRole('button',{name:'금속·거칠기 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles({name:'metalrough.png',mimeType:'image/png',buffer:Buffer.from(png,'base64')});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='저장 중…',null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const metalRoughnessImageID=await page.evaluate(async()=> (await(await fetch('/api/project')).json()).game.assets.find(item=>item.id==='pbr_mesh').metalRoughnessImageId);
    assert.ok(metalRoughnessImageID,'a fresh Browser Studio project must save its imported packed map asset');
    assert.equal(await page.getByLabel('금속·거칠기 맵').inputValue(),metalRoughnessImageID,'the imported packed PNG is assigned immediately');
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project')).json()).game,asset=game?.assets?.find(item=>item.id==='pbr_mesh');
      return game?.version===26&&Boolean(asset?.normalImageId)&&Boolean(asset?.metalRoughnessImageId);
    },null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});

    await page.getByRole('button',{name:'기본색 PNG 가져오기'}).click();
    await page.locator('#project-image-file').setInputFiles({name:'base-color-alpha.png',mimeType:'image/png',buffer:Buffer.from(png,'base64')});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='저장 중…',null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent==='자동 저장됨',null,{timeout:15000});
    const baseColorImageID=await page.evaluate(async()=> (await(await fetch('/api/project')).json()).game.assets.find(item=>item.id==='pbr_mesh').baseColorImageId);
    assert.ok(baseColorImageID,'a fresh Browser Studio project must save its imported base-color PNG');
    assert.equal(await page.getByLabel('기본색 맵').inputValue(),baseColorImageID,'the imported base-color PNG is assigned immediately');
    await page.getByLabel('기본색 알파').selectOption('MASK');
    await page.waitForFunction(async()=>{
      const game=(await(await fetch('/api/project')).json()).game,asset=game?.assets?.find(item=>item.id==='pbr_mesh');
      return game?.version===27&&asset?.alphaMode==='MASK';
    },null,{timeout:15000});
    await page.getByLabel('컷아웃 기준값').fill('0.4');
    await page.getByLabel('컷아웃 기준값').press('Tab');
    await page.waitForFunction(async()=>{
      const asset=(await(await fetch('/api/project')).json()).game?.assets?.find(item=>item.id==='pbr_mesh');
      return asset?.alphaMode==='MASK'&&asset?.alphaCutoff===0.4;
    },null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});

    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    const reloadedID=await page.evaluate(async()=>{
      const game=(await(await fetch('/api/project')).json()).game;
      return game.levels[0].scene.objects.find(object=>object.assetId==='pbr_mesh').id;
    });
    await page.locator('.object-row[data-id="'+reloadedID+'"]').click();
    assert.equal(await page.getByLabel('표면 거칠기').inputValue(),'0.27','roughness survives editor reload');
    assert.equal(await page.getByLabel('금속성').inputValue(),'0.73','metalness survives editor reload');
    assert.equal(await page.getByLabel('법선 맵').inputValue(),normalImageID,'normal image assignment survives editor reload');
    assert.equal(await page.getByLabel('금속·거칠기 맵').inputValue(),metalRoughnessImageID,'packed map assignment survives editor reload');
    assert.equal(await page.getByLabel('기본색 맵').inputValue(),baseColorImageID,'base-color image assignment survives editor reload');
    assert.equal(await page.getByLabel('기본색 알파').inputValue(),'MASK','MASK mode survives editor reload');
    assert.equal(await page.getByLabel('컷아웃 기준값').inputValue(),'0.4','MASK cutoff survives editor reload');

    const alphaPixels=await page.evaluate(async(png)=>{
      const T=window.THREE,art=window.VibeArt.makeArt(T),renderer=new T.WebGLRenderer({canvas:document.createElement('canvas'),antialias:false,preserveDrawingBuffer:true});
      renderer.setPixelRatio(1);renderer.setSize(2,1,false);renderer.outputColorSpace=T.SRGBColorSpace;renderer.toneMapping=T.NoToneMapping;renderer.setClearColor(0xff0000,1);
      const geometry=new T.PlaneGeometry(2,1);geometry.setAttribute('color',new T.Float32BufferAttribute(new Array(geometry.attributes.position.count*3).fill(1),3));const scene=new T.Scene();scene.background=new T.Color(0xff0000);const light=new T.DirectionalLight(0xffffff,3);light.position.set(0,0,2);scene.add(light);
      const camera=new T.OrthographicCamera(-1,1,.5,-.5,.1,10);camera.position.z=2;camera.lookAt(0,0,0);
      const read=async(mode,cutoff)=>{
        const material=art.importedPBRMaterial({baseColor:{id:'alpha-sample',png}},'bottom-left',0.96,0,mode,cutoff);
        await new Promise((resolve,reject)=>{const started=performance.now(),poll=()=>{const image=material.map?.image;if(image?.complete&&image.naturalWidth){resolve();return;}if(performance.now()-started>5000){reject(new Error('base-color PNG texture did not load'));return;}setTimeout(poll,10);};poll();});
        const mesh=new T.Mesh(geometry,material);scene.add(mesh);renderer.render(scene,camera);
        const pixel=new Uint8Array(4);renderer.getContext().readPixels(1,0,1,1,renderer.getContext().RGBA,renderer.getContext().UNSIGNED_BYTE,pixel);
        scene.remove(mesh);material.dispose();return [...pixel];
      };
      try{return {opaque:await read('OPAQUE',.5),maskDiscard:await read('MASK',.6),maskKeep:await read('MASK',.4),blend:await read('BLEND',.5)};}
      finally{geometry.dispose();renderer.dispose();art.dispose();}
    },png);
    console.log('Browser alpha-mode pixels: '+JSON.stringify(alphaPixels));
    assert.ok(alphaPixels.opaque[2]>alphaPixels.opaque[0],'OPAQUE keeps the base-color pixel solid');
    assert.ok(alphaPixels.maskDiscard[0]>220&&alphaPixels.maskDiscard[2]<40,'MASK discards pixels below alphaCutoff');
    assert.ok(alphaPixels.maskKeep[2]>alphaPixels.maskKeep[0],'MASK keeps pixels above alphaCutoff');
    assert.ok(alphaPixels.blend[0]>alphaPixels.opaque[0]+40&&alphaPixels.blend[2]<alphaPixels.opaque[2]-30,'BLEND composites the base-color alpha over the scene');

    const downloadPromise=page.waitForEvent('download');
    await page.locator('#export').click();
    const download=await downloadPromise,downloadPath=await download.path();
    assert.equal(await download.failure(),null);
    const html=await fs.readFile(downloadPath,'utf8'),match=html.match(/\nconst scene=(.*?);\nconst gameUI=/s);
    assert(match,'the exported HTML contains a runtime scene payload');
    const runtime=JSON.parse(match[1]);
    assert.equal(runtime.version,13,'PBR authoring data is lowered only to the supported HTML runtime envelope');
    const exported=runtime.assets.find(item=>item.id==='pbr_mesh');
    assert.equal(exported.roughness,0.27);
    assert.equal(exported.metalness,0.73);
    assert.equal(exported.baseColorImageId,baseColorImageID);
    assert.equal(exported.alphaMode,'MASK');
    assert.equal(exported.alphaCutoff,0.4);
    assert.equal(exported.normalImageId,normalImageID);
    assert.equal(exported.metalRoughnessImageId,metalRoughnessImageID);
    assert.equal(runtime.assets.find(item=>item.id===normalImageID).png,png,'HTML export closes the normal-map PNG dependency');
    assert.equal(runtime.assets.find(item=>item.id===metalRoughnessImageID).png,png,'HTML export closes the metal-roughness PNG dependency');
    assert.equal(runtime.assets.find(item=>item.id===baseColorImageID).png,png,'HTML export closes the alpha base-color PNG dependency');

    const standaloneSeeded=await page.evaluate(async()=>{
      const current=await(await fetch('/api/project')).json(),scene=window.VibeEngine.starter('grove');
      const rock=scene.objects.find(item=>item.type==='rock');
      const mesh={id:'standalone_mesh',name:'Standalone mesh',model:{name:'standalone.obj',vertices:[-.5,0,0,.5,0,0,0,1,0],indices:[0,1,2]}};
      rock.assetId=mesh.id;
      scene.assets=[mesh];
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({scene,baseRevision:current.revision,replaceProject:true})});
      return {ok:response.ok,error:response.ok?'':await response.text()};
    });
    assert.deepEqual(standaloneSeeded,{ok:true,error:''},'the server must accept a standalone mesh scene without PBR data');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    const standaloneRockID=await page.evaluate(async()=>{
      const saved=(await(await fetch('/api/project')).json()).scene;
      return saved.objects.find(object=>object.assetId==='standalone_mesh').id;
    });
    await page.locator('.object-row[data-id="'+standaloneRockID+'"]').click();
    assert.equal(await page.getByLabel('표면 거칠기').count(),0,'standalone scene mode does not expose unsaveable PBR controls');
    assert.equal(await page.getByLabel('금속성').count(),0,'standalone scene mode does not expose unsaveable PBR controls');
    await page.getByText('단일 장면 편집에서는 PBR 재질 값을 저장할 수 없습니다.',{exact:false}).waitFor({timeout:10000});
    await page.getByLabel('위치 X').fill('3.25');
    await page.getByLabel('위치 X').press('Tab');
    await page.waitForFunction(async()=>{
      const saved=(await(await fetch('/api/project')).json()).scene;
      return saved?.objects?.find(object=>object.assetId==='standalone_mesh')?.x===3.25;
    },null,{timeout:15000});
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),null,{timeout:15000});
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.locator('.object-row[data-id="'+standaloneRockID+'"]').click();
    assert.equal(await page.getByLabel('위치 X').inputValue(),'3.25','standalone scene edits still save and reload');
    assert.equal(await page.getByLabel('표면 거칠기').count(),0,'standalone reload still hides unsupported PBR controls');
    assert.deepEqual(errors,[],'the browser editor raised no exceptions during PBR material authoring');
    console.log('Browser PBR authoring passed: project-mode format 27 scalar/maps/base-color alpha save/reload/HTML export, Chromium opaque/mask/blend pixels, and standalone scene save/reload guard.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
