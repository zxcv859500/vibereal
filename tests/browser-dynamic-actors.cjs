'use strict';
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),http=require('node:http');
const {spawnSync}=require('node:child_process');
const {chromium}=require('playwright');

const root=path.resolve(__dirname,'..');

function exportFixture(directory){
  const file=path.join(directory,'dynamic-actors.html');
  const result=spawnSync('go',['test','./internal/studio','-run','^TestWriteHTMLDynamicActorsForBrowser$','-count=1'],{
    cwd:root,encoding:'utf8',timeout:120000,
    env:{...process.env,VIBEREAL_BROWSER_DYNAMIC_ACTORS_HTML_OUT:file},
  });
  if(result.stdout)process.stdout.write(result.stdout);
  if(result.stderr)process.stderr.write(result.stderr);
  if(result.error||result.status!==0)throw result.error||new Error('Go dynamic actor HTML fixture failed with status '+result.status);
  if(!fs.existsSync(file))throw new Error('Go HTML exporter did not create the dynamic actor fixture');
  return fs.readFileSync(file,'utf8');
}

async function main(){
  const directory=fs.mkdtempSync(path.join(os.tmpdir(),'vibereal-dynamic-actors-'));
  let browser,server;
  try{
    const html=exportFixture(directory);
    const executablePath=process.env.CHROMIUM_BIN||(fs.existsSync('/usr/bin/chromium')?'/usr/bin/chromium':undefined);
    browser=await chromium.launch({headless:true,...(executablePath?{executablePath}:{}),args:['--no-sandbox','--disable-gpu','--disable-webgl']});
    server=http.createServer((request,response)=>{
      response.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store'});
      response.end(html);
    });
    await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
    const address=server.address(),page=await browser.newPage({viewport:{width:1280,height:720}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.addInitScript(()=>{
      window.__runtimeFrames=[];window.__mapFills=0;
      const descriptor=Object.getOwnPropertyDescriptor(Worker.prototype,'onmessage');
      if(descriptor?.set&&descriptor?.get)Object.defineProperty(Worker.prototype,'onmessage',{
        configurable:descriptor.configurable,enumerable:descriptor.enumerable,
        get(){return descriptor.get.call(this);},
        set(handler){descriptor.set.call(this,event=>{
          if(event.data?.type==='frame'&&event.data.frame?.registry){window.__runtimeFrames.push(event.data.frame);if(window.__runtimeFrames.length>32)window.__runtimeFrames.shift();}
          handler.call(this,event);
        });}
      });
      const clear=CanvasRenderingContext2D.prototype.clearRect,fill=CanvasRenderingContext2D.prototype.fill;
      CanvasRenderingContext2D.prototype.clearRect=function(...args){if(this.canvas?.closest?.('#world'))window.__mapFills=0;return clear.apply(this,args);};
      CanvasRenderingContext2D.prototype.fill=function(...args){if(this.canvas?.closest?.('#world'))window.__mapFills++;return fill.apply(this,args);};
    });
    await page.goto(`http://127.0.0.1:${address.port}/dynamic-actors.html`);
    const button=id=>page.locator('button[data-ui-node="'+id+'"]');
    try{await button('spawn').waitFor({state:'visible',timeout:15000});}
    catch(error){
      const diagnostic=await page.evaluate(()=>({title:document.title,body:document.body.innerText.slice(0,3000),buttons:[...document.querySelectorAll('button')].map(button=>({id:button.dataset.uiNode,text:button.textContent,display:getComputedStyle(button).display})),world:document.querySelector('#world')?.innerHTML.slice(0,800)}));
      throw new Error('dynamic actor HUD did not initialize: '+JSON.stringify({diagnostic,errors})+'; '+error.message);
    }
    await page.waitForFunction(()=>window.__runtimeFrames.length>0,{timeout:15000});
    await page.locator('#world small').waitFor({state:'visible',timeout:15000});
    const baseline=await page.evaluate(()=>window.__mapFills);
    await button('spawn').click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>frame.registry.actors.some(actor=>actor.id==='rt_1_0'&&actor.generation===1&&actor.active)),{timeout:15000});
    await page.waitForFunction(value=>window.__mapFills>=value+2,baseline,{timeout:15000});
    const spawnedFillCount=await page.evaluate(()=>window.__mapFills);

    await button('deactivate').click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>frame.registry.actors.some(actor=>actor.id==='rt_1_0'&&!actor.active)),{timeout:15000});
    await page.waitForFunction(value=>window.__mapFills<=value-2,spawnedFillCount,{timeout:15000});
    const inactiveFillCount=await page.evaluate(()=>window.__mapFills);
    await button('activate').click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>frame.registry.actors.some(actor=>actor.id==='rt_1_0'&&actor.active)),{timeout:15000});
    await page.waitForFunction(value=>window.__mapFills>=value+2,inactiveFillCount,{timeout:15000});

    page.on('dialog',dialog=>dialog.accept());
    await page.locator('#save-slots').click();
    await page.locator('#save-slot-list li').nth(0).getByRole('button',{name:'현재 진행 저장'}).click();
    const key='vibereal-html-save-slots:v1:123e4567-e89b-42d3-a456-426614174000';
    await page.waitForFunction(storageKey=>{
      const value=JSON.parse(localStorage.getItem(storageKey)||'null');
      return value?.slots?.some(entry=>entry.slot===1&&entry.record.visits.a.generationHistory?.generations?.some(item=>item.generation===1&&item.kind==='program'));
    },key,{timeout:15000});

    await page.reload();
    await button('spawn').waitFor({state:'visible',timeout:15000});
    await page.locator('#save-slots').click();
    await page.locator('#save-slot-list li').nth(0).getByRole('button',{name:'불러오기'}).click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>frame.registry.actors.some(actor=>actor.id==='rt_1_0'&&actor.generation===1&&actor.active)),{timeout:15000});
    await button('destroy').click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>!frame.registry.actors.some(actor=>actor.id==='rt_1_0')),{timeout:15000});
    await button('spawn').click();
    await page.waitForFunction(()=>window.__runtimeFrames.some(frame=>frame.registry.actors.some(actor=>actor.id==='rt_2_0'&&actor.generation===2&&actor.active)),{timeout:15000});
    if(errors.length)throw new Error(errors.join('\n'));
    process.stdout.write('PASS: Go-exported HTML spawns, deactivates, reactivates, renders, destroys, saves/restores generation history, and continues actor IDs in Chromium\n');
  }finally{
    await browser?.close();
    if(server)await new Promise(resolve=>server.close(resolve));
    fs.rmSync(directory,{recursive:true,force:true});
  }
}

main().catch(error=>{process.stderr.write((error.stack||String(error))+'\n');process.exitCode=1;});
