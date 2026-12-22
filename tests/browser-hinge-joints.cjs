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
    const page=await browser.newPage({acceptDownloads:true,viewport:{width:1280,height:800}}),errors=[],starts=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('request',request=>{if(request.url().endsWith('/api/runtime/start'))starts.push(request.postDataJSON());});
    await page.goto(url,{waitUntil:'domcontentloaded'});
    const project=await page.evaluate(async()=>{
      const saved=await(await fetch('/api/project')).json();
      const collider=(kind)=>({kind,shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]});
      const scene={version:12,name:'경첩 관절 회귀',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
        {id:'door',name:'문',type:'entity',x:0,y:2,z:0,scale:1,components:{render:{shape:'box'},collider:collider('dynamic')}},
        {id:'frame',name:'틀',type:'entity',x:1,y:2,z:0,scale:1,components:{render:{shape:'box'},collider:collider('static')}}
      ],logic:{version:7,variables:[{id:'remembered-door',name:'기억한 문',scope:'level',type:'actor',initial:null}],signals:[],functions:[],rules:[]}};
      const game={version:17,name:'경첩 관절 회귀',startLevelId:'room',activeLevelId:'room',assets:[],
        levels:[{id:'room',scene}],projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]};
      const response=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:saved.revision,replaceProject:true})});
      if(!response.ok)throw new Error('could not seed hinge project: '+response.status+' '+await response.text());
      return response.status;
    });
    assert.equal(project,200);
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('.object-row[data-id="door"]').waitFor({timeout:20000});
    await page.locator('.object-row[data-id="door"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    await page.locator('#component-dialog[open]').waitFor();
    await page.locator('#component-add-select').selectOption('hinge');
    await page.locator('#component-add').click();
    await page.locator('#component-fields select[data-component-key="connectedTo"]').selectOption('frame');
    const field=(name,axis)=>page.locator(`#component-fields input[data-component-key="${name}"]${axis===undefined?'':`[data-component-axis="${axis}"]`}`);
    await field('anchor',0).fill('.5');await field('connectedAnchor',0).fill('-.5');
    await field('lowerLimit').fill('-35');await field('upperLimit').fill('80');await field('maxForce').fill('2000');
    const savedResponse=page.waitForResponse(response=>response.url().endsWith('/api/project')&&response.request().method()==='PUT');
    await page.locator('#component-form button[type="submit"]').click();
    assert.equal((await savedResponse).status(),200);
    await page.waitForFunction(()=>document.querySelector('#save-state').textContent.includes('자동 저장됨'),undefined,{timeout:15000});
    const stored=await page.evaluate(async()=>(await(await fetch('/api/project',{cache:'no-store'})).json()).game);
    assert.equal(stored.version,37,'saving a hinge promotes the project format');
    const hinge=stored.levels[0].scene.objects.find(object=>object.id==='door').components.hinge;
    assert.deepEqual(hinge,{connectedTo:'frame',anchor:[.5,0,0],connectedAnchor:[-.5,0,0],axis:[0,1,0],connectedAxis:[0,1,0],
      lowerLimit:-35,upperLimit:80,maxForce:2000,collideConnected:false});
    await page.locator('#play').click();
    await page.waitForFunction(()=>document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),undefined,{timeout:20000});
    assert.equal(starts.at(-1)?.authoringProjectVersion,37,'desktop runtime receives the saved authoring version');
    await page.locator('#play').click();
    await page.waitForFunction(()=>!document.querySelector('#mode-indicator').textContent.includes('플레이 모드'),undefined,{timeout:20000});
    assert.deepEqual(errors,[],'the authoring and play paths report no browser errors');

    const downloadPromise=page.waitForEvent('download');
    await page.locator('#export').click();
    const download=await downloadPromise;
    assert.equal(await download.failure(),null);
    const html=await fs.readFile(await download.path(),'utf8');
    const match=html.match(/\nconst scene=(.*?);\nconst gameUI=/s);
    assert(match,'standalone HTML contains its runtime project payload');
    const payload=JSON.parse(match[1]);
    assert.equal(payload.version,13,'standalone worker keeps the runtime envelope');
    assert.equal(payload.authoringProjectVersion,37,'standalone worker keeps hinge validation capability');
    assert.equal(payload.actorReferencesEnabled,true,'the exported lifecycle actor context exercises worker transport');
    const instrumentedHTML=html.replace('onRuntimeReadiness(ready,phase){runtimeReady=ready;',
      'onRuntimeReadiness(ready,phase){window.__hingeRuntimeReady=ready;runtimeReady=ready;');
    assert.notEqual(instrumentedHTML,html,'standalone player exposes its positive runtime readiness callback in the test page');
    const gamePage=await browser.newPage({viewport:{width:1280,height:800}}),exportedServer=http.createServer((_request,response)=>{
      response.writeHead(200,{'Content-Type':'text/html; charset=utf-8'});response.end(instrumentedHTML);
    });
    try{
      await new Promise((resolve,reject)=>{exportedServer.once('error',reject);exportedServer.listen(0,'127.0.0.1',resolve);});
      gamePage.on('pageerror',error=>errors.push(error.message));
      await gamePage.goto('http://127.0.0.1:'+exportedServer.address().port+'/hinge.html',{waitUntil:'domcontentloaded'});
      await gamePage.waitForFunction(()=>window.__hingeRuntimeReady===true,undefined,{timeout:20000});
      const status=await gamePage.locator('#state').textContent();
      assert.ok(!status.includes('게임을 열지 못했습니다.')&&!status.includes('경첩 관절에는 프로젝트 형식 37이 필요합니다.'),
        'actor-session standalone worker accepts the exported format-37 hinge: '+status);
      assert.deepEqual(errors,[],'the standalone HTML runtime starts without browser errors');
    }finally{await gamePage.close();await new Promise(resolve=>exportedServer.close(resolve));}
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
