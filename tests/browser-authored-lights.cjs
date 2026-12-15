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
  try{
    const page=await browser.newPage({acceptDownloads:true,viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    const before=await page.evaluate(async()=>{
      const response=await(await fetch('/api/project')).json();
      const scene={version:12,name:'브라우저 광원',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
        {id:'lamp',name:'광원 엔티티',type:'entity',x:0,y:1,z:0,scale:1,components:{render:{shape:'box'}}}
      ]};
      const saved=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({scene,baseRevision:response.revision,replaceProject:true})});
      if(!saved.ok)throw new Error('could not seed a single-scene project: '+saved.status+' '+await saved.text());
      return saved.status;
    });
    assert.equal(before,200);
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('.object-row[data-id="lamp"]').waitFor({timeout:20000});
    await page.locator('.object-row[data-id="lamp"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    await page.locator('#component-dialog[open]').waitFor();
    await page.locator('#component-add-select').selectOption('light');
    await page.locator('#component-add').click();
    await page.locator('#component-fields select[data-component-key="kind"]').selectOption('spot');
    await page.locator('#component-fields input[data-component-key="color"]').fill('#80a0ff');
    await page.locator('#component-fields input[data-component-key="intensity"]').fill('4.5');
    await page.locator('#component-fields input[data-component-key="distance"]').fill('14');
    await page.locator('#component-fields input[data-component-key="castShadow"]').check();
    await page.locator('#component-fields select[data-component-key="shadowResolution"]').selectOption('1024');
    const savedResponse=page.waitForResponse(response=>response.url().endsWith('/api/project')&&response.request().method()==='PUT');
    await page.locator('#component-form button[type="submit"]').click();
    assert.equal((await savedResponse).status(),200);
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),undefined,{timeout:15000});
    const stored=await page.evaluate(async()=>(await(await fetch('/api/project')).json()));
    assert.equal(stored.game.version,28,'first authored light promotes the former single-scene file to a portable project format');
    const savedLight=stored.game.levels[0].scene.objects.find(object=>object.id==='lamp').components.light;
    assert.deepEqual(savedLight,{kind:'spot',color:'#80a0ff',intensity:4.5,distance:14,angle:.65,penumbra:.2,decay:2,castShadow:true,shadowResolution:1024});

    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:20000});
    await page.evaluate(()=>{
      const T=window.THREE,OriginalRenderer=T.WebGLRenderer;
      window.__authoredLightProbe=null;
      T.WebGLRenderer=class extends OriginalRenderer{
        constructor(options){
          super(options);
          const render=this.render.bind(this);
          this.render=(world,camera)=>{
            if(!window.__authoredLightProbe){
              const lights=[];
              world.traverse(node=>{if(node.userData.authoredLight)lights.push({type:node.type,castShadow:node.castShadow,resolution:node.shadow?.mapSize?.x||0,shadowFar:node.castShadow?node.shadow?.camera?.far:null});});
              if(lights.length===3)window.__authoredLightProbe=lights;
            }
            return render(world,camera);
          };
        }
      };
      const host=document.createElement('div');host.style.cssText='position:fixed;left:-1000px;top:0;width:320px;height:240px';document.body.append(host);
      const scene=window.VibeEngine.starter('grove');
      scene.version=12;scene.rules={mode:'custom',seconds:60};scene.goal=0;scene.speed=4;
      scene.objects=['directional','point','spot'].map((kind,index)=>({id:'light-'+kind,name:kind,type:'entity',x:index-1,y:1,z:0,scale:1,
        components:{render:{shape:'box'},light:{kind,color:'#80a0ff',intensity:4.5,distance:14,angle:.65,penumbra:.2,decay:2,castShadow:kind==='directional',shadowResolution:kind==='directional'?1024:512}}}));
      const authoring={projectVersion:28,prefabs:[],componentTypes:[]};
      window.__authoredLightProbeEngine=window.VibeEngine.mount(host,scene,{projectVersion:28,projectFunctions:[],authoring});
      window.__authoredLightProbeHost=host;
      window.__authoredLightRenderer=OriginalRenderer;
    });
    await page.waitForFunction(()=>window.__authoredLightProbe?.length===3,null,{timeout:20000});
    const runtimeLights=await page.evaluate(()=>window.__authoredLightProbe.sort((a,b)=>a.type.localeCompare(b.type)));
    assert.deepEqual(runtimeLights.map(({type,castShadow,resolution})=>({type,castShadow,resolution})),[
      {type:'DirectionalLight',castShadow:true,resolution:1024},
      {type:'PointLight',castShadow:false,resolution:512},
      {type:'SpotLight',castShadow:false,resolution:512}
    ],'a real WebGL render frame contains each authored light type and its configured shadow map');
    const directionalShadowFar=runtimeLights.find(light=>light.type==='DirectionalLight').shadowFar;
    assert.ok(directionalShadowFar>=48&&directionalShadowFar>14,'directional shadow range is based on level reach rather than the light distance field');
    await page.evaluate(()=>{window.__authoredLightProbeEngine.dispose();window.__authoredLightProbeHost.remove();window.THREE.WebGLRenderer=window.__authoredLightRenderer;});
    await page.evaluate(()=>{
      const T=window.THREE,OriginalRenderer=T.WebGLRenderer;
      window.__shortRangeShadowProbe=null;
      T.WebGLRenderer=class extends OriginalRenderer{
        constructor(options){
          super(options);
          const render=this.render.bind(this);
          this.render=(world,camera)=>{
            if(!window.__shortRangeShadowProbe)world.traverse(node=>{
              if(node.isPointLight&&node.userData.authoredLight)window.__shortRangeShadowProbe={near:node.shadow.camera.near,far:node.shadow.camera.far};
            });
            return render(world,camera);
          };
        }
      };
      const host=document.createElement('div');host.style.cssText='position:fixed;left:-1000px;top:0;width:320px;height:240px';document.body.append(host);
      const scene=window.VibeEngine.starter('grove');
      scene.version=12;scene.rules={mode:'custom',seconds:60};scene.goal=0;scene.speed=4;
      scene.objects=[{id:'short-range-point',name:'short range point',type:'entity',x:0,y:1,z:0,scale:1,
        components:{render:{shape:'box'},light:{kind:'point',color:'#ffffff',intensity:1,distance:.05,angle:.65,penumbra:.2,decay:2,castShadow:true,shadowResolution:256}}}];
      window.__shortRangeShadowEngine=window.VibeEngine.mount(host,scene,{projectVersion:28,projectFunctions:[],authoring:{projectVersion:28,prefabs:[],componentTypes:[]}});
      window.__shortRangeShadowHost=host;
      window.__shortRangeShadowOriginalRenderer=OriginalRenderer;
    });
    await page.waitForFunction(()=>window.__shortRangeShadowProbe!==null,null,{timeout:20000});
    const shortRangeShadow=await page.evaluate(()=>window.__shortRangeShadowProbe);
    assert.equal(shortRangeShadow.far,.05,'a finite point shadow range remains the authored light distance');
    assert.ok(shortRangeShadow.near>0&&shortRangeShadow.near<.01&&shortRangeShadow.far===.05,'the inner 0.01 units of a short point shadow range remain inside its frustum');
    await page.evaluate(()=>{window.__shortRangeShadowEngine.dispose();window.__shortRangeShadowHost.remove();window.THREE.WebGLRenderer=window.__shortRangeShadowOriginalRenderer;});
    const downloadPromise=page.waitForEvent('download');
    await page.locator('#export').click();
    const download=await downloadPromise;
    assert.equal(await download.failure(),null);
    const html=await fs.readFile(await download.path(),'utf8');
    const match=html.match(/\nconst scene=(.*?);\nconst gameUI=/s);
    assert(match,'standalone HTML contains its runtime project payload');
    const runtime=JSON.parse(match[1]);
    assert.equal(runtime.authoringProjectVersion,28);
    assert.deepEqual(runtime.levels[0].scene.objects.find(object=>object.id==='lamp').components.light,savedLight);
    const gamePage=await browser.newPage({viewport:{width:1280,height:800}});
    const exportedServer=http.createServer((_request,response)=>{
      response.writeHead(200,{'Content-Type':'text/html; charset=utf-8'});
      response.end(html);
    });
    try{
      await new Promise((resolve,reject)=>{exportedServer.once('error',reject);exportedServer.listen(0,'127.0.0.1',resolve);});
      gamePage.on('pageerror',error=>errors.push(error.message));
      await gamePage.goto('http://127.0.0.1:'+exportedServer.address().port+'/export.html',{waitUntil:'domcontentloaded'});
      await gamePage.waitForFunction(()=>Boolean(window.VibeLevels),null,{timeout:20000});
      await gamePage.locator('#input-settings').waitFor({timeout:20000});
      assert.deepEqual(errors,[],'Studio and exported game start without client errors');
    }finally{await gamePage.close();await new Promise(resolve=>exportedServer.close(resolve));}
    console.log('PASS Browser Studio authors, promotes, saves and reloads a format-28 spot light; standalone HTML preserves it, directional shadow range ignores distance, and runtime starts');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
