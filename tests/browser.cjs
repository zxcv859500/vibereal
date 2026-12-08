// Run against a fresh app data folder. Requires Playwright and an installed Chromium browser.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const { chromium } = require('playwright');

const instanceFile = process.env.VIBEREAL_INSTANCE;
if (!instanceFile) throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');
const config = {headless:true, args:['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader']};
if (process.env.VIBEREAL_CHROME) config.executablePath = process.env.VIBEREAL_CHROME;

async function run() {
  const {url} = JSON.parse(await fs.readFile(instanceFile, 'utf8'));
  const output = process.env.VIBEREAL_QA_OUTPUT || await fs.mkdtemp(path.join(os.tmpdir(), 'vibereal-browser-'));
  await fs.mkdir(output, {recursive:true});
  const browser = await chromium.launch(config);
  try {
    const context = await browser.newContext({viewport:{width:1440,height:900},acceptDownloads:true});
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(url, {waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor();
    await page.waitForFunction(() => !document.querySelector('.studio').inert);
    const starter = await page.evaluate(() => VibeEngine.starter('grove'));
    const loadScene = async scene => {
      await page.locator('#project-file').setInputFiles({name:'test.vibereal.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(scene))});
      await page.waitForFunction(name => document.querySelector('#project-title').textContent === name, scene.name);
      await page.waitForFunction(() => document.querySelector('#save-state').textContent.includes('자동 저장됨'));
    };
    const command = async text => {
      await page.locator('#prompt').fill(text);
      await page.locator('#send-prompt').click();
      await page.waitForFunction(() => !document.querySelector('#prompt').disabled, undefined, {timeout:165000});
      const message = page.locator('#chat-log .message.assistant').last();
      assert(!(await message.getAttribute('class')).includes('error'), await message.innerText());
    };
    const saved = () => page.evaluate(async () => (await (await fetch('/api/project')).json()).scene);
    const waitForSave = async predicate => {
      const deadline = Date.now() + 15000;
      while (Date.now() < deadline) {
        if (predicate(await saved())) return;
        await new Promise(resolve => setTimeout(resolve,100));
      }
      throw new Error('Disk state did not update: ' + await page.locator('#save-state').textContent());
    };
    await loadScene(starter);
    if (!process.env.VIBEREAL_BROWSER_COMPONENTS_ONLY) {
    const readProject = () => page.evaluate(async () => (await (await fetch('/api/project')).json()));
    const multiLevelProject = await page.evaluate(scene => {
      const start = structuredClone(scene), ice = structuredClone(scene);
      start.name = '바람섬'; ice.name = '서리 유적'; ice.theme = 'frost';
      for (const level of [start, ice]) delete level.assets;
      const startGate = start.objects.find(object => object.type === 'gate');
      const iceGate = ice.objects.find(object => object.type === 'gate');
      startGate.portal = {levelId:'level-ice',actorId:iceGate.id};
      iceGate.portal = {levelId:'level-start',actorId:startGate.id};
      return {
        version:18,name:'이어지는 세계',startLevelId:'level-start',activeLevelId:'level-start',
        levels:[{id:'level-start',scene:start},{id:'level-ice',scene:ice}],
        projectFunctions:[],prefabs:[],prefabInstances:[],prefabRuleOrders:{},componentTypes:[]
      };
    }, starter);
    const originalIceRockCount = multiLevelProject.levels[1].scene.objects.filter(object=>object.type==='rock').length;
    const originalIceLampCount = multiLevelProject.levels[1].scene.objects.filter(object=>object.type==='lamp').length;
    const bundleResponse = await context.request.post(new URL('/api/project/bundle',url).href, {
      data:multiLevelProject,headers:{'content-type':'application/json'}
    });
    assert.equal(bundleResponse.status(),200,await bundleResponse.text());
    await page.locator('#project-file').setInputFiles({name:'multi-level.vibereal',mimeType:'application/zip',buffer:await bundleResponse.body()});
    await page.waitForFunction(() => document.querySelector('#project-title').textContent === '이어지는 세계');
    await page.waitForFunction(() => document.querySelector('#save-state').textContent.includes('자동 저장됨'));
    await page.locator('#level-select').selectOption('level-ice');
    await page.waitForFunction(async () => (await (await fetch('/api/project')).json()).game?.activeLevelId === 'level-ice');
    await page.locator('#add-object').click();
    await page.locator('#object-types button').filter({hasText:'바위'}).click();
    await page.waitForFunction(async originalCount => {
      const game=(await (await fetch('/api/project')).json()).game;
      return game?.levels.find(level=>level.id==='level-ice').scene.objects.filter(object=>object.type==='rock').length > originalCount;
    },originalIceRockCount);
    await page.locator('#project-file').setInputFiles({name:'invalid-scene.json',mimeType:'application/json',buffer:Buffer.from('{}')});
    await page.waitForFunction(() => {
      const toast=document.querySelector('#toast');
      return !toast.hidden&&toast.textContent.startsWith('프로젝트를 열 수 없습니다.');
    });
    assert.equal(await page.locator('#project-title').textContent(),'이어지는 세계');
    assert.equal(await page.locator('#level-select').inputValue(),'level-ice');
    await page.locator('#add-object').click();
    await page.locator('#object-types button').filter({hasText:'등불'}).click();
    await page.waitForFunction(async originalCount => {
      const game=(await (await fetch('/api/project')).json()).game;
      return game?.levels.find(level=>level.id==='level-ice').scene.objects.filter(object=>object.type==='lamp').length > originalCount;
    },originalIceLampCount);
    let savedProject = await readProject();
    assert.equal(savedProject.game.levels.find(level=>level.id==='level-start').scene.objects.length,multiLevelProject.levels[0].scene.objects.length);
    assert.deepEqual(savedProject.game.levels.find(level=>level.id==='level-start').scene.objects.find(object=>object.type==='gate').portal,{levelId:'level-ice',actorId:multiLevelProject.levels[1].scene.objects.find(object=>object.type==='gate').id});
    assert.deepEqual(savedProject.game.levels.find(level=>level.id==='level-ice').scene.objects.find(object=>object.type==='gate').portal,{levelId:'level-start',actorId:multiLevelProject.levels[0].scene.objects.find(object=>object.type==='gate').id});
    await page.locator('#level-select').selectOption('level-start');
    await page.waitForFunction(async () => (await (await fetch('/api/project')).json()).game?.activeLevelId === 'level-start');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor();
    await page.waitForFunction(() => !document.querySelector('.studio').inert);
    assert.equal(await page.locator('#project-title').textContent(),'이어지는 세계');
    savedProject = await readProject();
    assert.equal(savedProject.game.levels.find(level=>level.id==='level-ice').scene.objects.filter(object=>object.type==='rock').length,originalIceRockCount+1);
    assert.equal(savedProject.game.levels.find(level=>level.id==='level-ice').scene.objects.filter(object=>object.type==='lamp').length,originalIceLampCount+1);
    assert.equal(savedProject.game.levels.find(level=>level.id==='level-start').scene.objects.length,multiLevelProject.levels[0].scene.objects.length);
    await loadScene(starter);
    if (process.env.VIBEREAL_BROWSER_MULTISCENE_ONLY) {
      assert.deepEqual(errors,[]);
      console.log('PASS browser multi-level open/switch/edit, failed-open recovery, cross-level portal preservation, reload, and explicit single-scene replacement');
      return;
    }
    }
    const webglRecovery=await page.evaluate(async()=>{
      const canvas=document.querySelector('#stage canvas');
      const gl=canvas?.getContext('webgl2')||canvas?.getContext('webgl');
      const extension=gl?.getExtension('WEBGL_lose_context');
      if(!extension)return {supported:false};
      const result={supported:true,lost:false,prevented:false,restored:false,contextAvailable:false,lostMessage:'',restoredMessage:''};
      let markLost,markRestored;
      const lost=new Promise(resolve=>markLost=resolve),restored=new Promise(resolve=>markRestored=resolve);
      const wait=promise=>new Promise((resolve,reject)=>{
        const timer=setTimeout(()=>reject(new Error('WebGL context event timed out')),5000);
        promise.then(value=>{clearTimeout(timer);resolve(value)},error=>{clearTimeout(timer);reject(error)});
      });
      canvas.addEventListener('webglcontextlost',event=>{
        result.lost=true;result.prevented=event.defaultPrevented;
        result.lostMessage=document.querySelector('#game-message').textContent;
        markLost();
      },{once:true});
      canvas.addEventListener('webglcontextrestored',()=>{
        result.restored=true;
        result.contextAvailable=!gl.isContextLost();
        result.restoredMessage=document.querySelector('#game-message').textContent;
        markRestored();
      },{once:true});
      extension.loseContext();
      await wait(lost);
      await new Promise(resolve=>setTimeout(resolve,50));
      extension.restoreContext();
      await wait(restored);
      return result;
    });
    assert.deepEqual(webglRecovery,{
      supported:true,lost:true,prevented:true,restored:true,contextAvailable:true,
      lostMessage:'그래픽 연결을 복구하는 중입니다.',restoredMessage:''
    });
    await page.screenshot({path:path.join(output,'studio.png')});
    const componentScene=structuredClone(starter), player=componentScene.objects.find(object=>object.type==='player');
    componentScene.name='컴포넌트 편집 검사';
    player.type='entity'; player.components={controller:{speed:4,jump:7.35}};
    componentScene.objects.push({id:'sensor',name:'시험 엔티티',type:'entity',x:0,y:1,z:1,scale:1,components:{}});
    await loadScene(componentScene);
    await page.locator('.object-row[data-id="sensor"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    await page.locator('#component-add-select').selectOption('render');
    await page.locator('#component-add').click();
    await page.locator('#component-fields [data-component-key="shape"]').selectOption('sphere');
    await page.locator('#component-dialog .dialog-foot [data-close]').click();
    assert.deepEqual((await saved()).objects.find(object=>object.id==='sensor').components,{});
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    await page.locator('#component-add-select').selectOption('render');
    await page.locator('#component-add').click();
    await page.locator('#component-fields [data-component-key="shape"]').selectOption('sphere');
    await page.locator('#component-add-select').selectOption('collider');
    await page.locator('#component-add').click();
    await page.locator('#component-fields [data-component-key="mass"]').fill('2');
    await page.locator('#component-add-select').selectOption('trigger');
    await page.locator('#component-add').click();
    await page.locator('#component-fields [data-component-key="shape"]').selectOption('sphere');
    await page.locator('#component-form button[type="submit"]').click();
    await page.waitForFunction(async () => {
      const scene=(await (await fetch('/api/project')).json()).scene, components=scene.objects.find(object=>object.id==='sensor').components;
      return components?.render?.shape==='sphere'&&components?.collider?.mass===2&&components?.trigger?.shape==='sphere';
    });
    await page.locator('#undo').click();
    await page.waitForFunction(async () => Object.keys((await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='sensor').components||{}).length===0);
    await page.locator('#redo').click();
    await page.waitForFunction(async () => (await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='sensor').components?.trigger?.shape==='sphere');
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    while (await page.locator('#component-remove').isEnabled()) await page.locator('#component-remove').click();
    await page.locator('#component-form button[type="submit"]').click();
    await page.waitForFunction(async () => {
      const components=(await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='sensor').components;
      return components&&Object.keys(components).length===0;
    });
    await page.locator('#undo').click();
    await page.waitForFunction(async () => (await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='sensor').components?.render?.shape==='sphere');
    await page.locator('#redo').click();
    await page.waitForFunction(async () => {
      const components=(await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='sensor').components;
      return components&&Object.keys(components).length===0;
    });
    await page.locator('.object-row[data-id="player-1"]').click();
    await page.getByRole('button',{name:'컴포넌트 설정',exact:true}).click();
    await page.locator('#component-fields [data-component-key="speed"]').fill('6.5');
    await page.locator('#component-form button[type="submit"]').click();
    await page.waitForFunction(async () => (await (await fetch('/api/project')).json()).scene.objects.find(object=>object.id==='player-1').components?.controller?.speed===6.5);
    await loadScene(starter);
    if (process.env.VIBEREAL_BROWSER_COMPONENTS_ONLY) {
      assert.deepEqual(errors,[]);
      console.log('PASS browser WebGL context loss/restoration, component add/edit/cancel/remove-last, single undo/redo, and controller settings');
      return;
    }
    const projectDownload = async (button,filename) => {
      const nextFile = page.waitForEvent('download');
      await page.locator(button).click();
      const file = await nextFile;
      await file.saveAs(path.join(output,filename));
    };
    await projectDownload('#export','grove.html');
    await command('노을빛으로 바꾸고 등불 2개를 추가해 줘');
    await waitForSave(scene => scene.theme === 'dusk');
    assert.equal((await saved()).objects.length,starter.objects.length+2);
    await page.locator('#undo').click();
    await waitForSave(scene => scene.theme === 'grove');
    await page.locator('#redo').click();
    await command('30초 안에 출구에 도착하는 레이스로 바꿔 줘');
    await waitForSave(scene => scene.rules?.seconds === 30);
    await page.locator('#play').click();
    await page.locator('#game-hud').waitFor();
    await page.keyboard.press('Escape');
    await page.locator('#prompt').waitFor();
    await page.waitForFunction(() => !document.querySelector('#prompt').disabled, undefined, {timeout:165000});
    await page.locator('.object-row[data-id="crystal-1"]').click();
    const chooser = page.waitForEvent('filechooser');
    await page.getByRole('button',{name:'모델 가져오기',exact:true}).click();
    await (await chooser).setFiles({
      name:'star.obj',mimeType:'text/plain',buffer:Buffer.from('v 0 0 0\nv 1 0 0\nv 0 2 0\nv 0 0 1\nf 1 2 3\nf 1 3 4\nf 1 4 2\nf 2 4 3\n')
    });
    await waitForSave(scene => scene.objects.some(o => o.model?.vertices.length === 12));
    await page.locator('#settings-button').click();
    await page.locator('#provider').selectOption('openai');
    await page.locator('#api-key').fill('vibereal-disposable-ui-fixture');
    await page.locator('#save-settings').click();
    await page.waitForFunction(() => !document.querySelector('#settings-dialog').open);
    const prefs = () => page.evaluate(async () => (await fetch('/api/settings')).json());
    assert.equal((await prefs()).hasKey,true);
    assert(!JSON.stringify(await prefs()).includes('disposable'));
    await page.locator('#settings-button').click();
    assert.equal(await page.locator('#api-key').inputValue(),'');
    await page.locator('#clear-key').check();
    await page.locator('#save-settings').click();
    await page.waitForFunction(() => !document.querySelector('#settings-dialog').open);
    assert.equal((await prefs()).hasKey,false);
    await page.locator('#settings-button').click();
    if (process.env.VIBEREAL_TEST_OLLAMA) {
      await page.locator('#provider').selectOption('ollama');
      await page.locator('#model').fill(process.env.VIBEREAL_TEST_MODEL);
      await page.locator('#endpoint').fill(process.env.VIBEREAL_TEST_OLLAMA);
      await page.locator('#save-settings').click();
      await page.locator('#settings-button').click();
      await page.locator('#test-connection').click();
      await page.waitForFunction(() => document.querySelector('#settings-error').textContent.includes('확인했습니다'));
      await page.locator('#settings-dialog [data-close]').first().click();
      await command('다른 내용은 유지하고 장면 테마만 서리(frost)로 바꿔 줘.');
      await waitForSave(scene => scene.theme === 'frost');
      await page.locator('#settings-button').click();
    }
    await page.locator('#provider').selectOption('local');
    await page.locator('#save-settings').click();
    await page.locator('#project-menu-button').click();
    await projectDownload('[data-action="save"]','roundtrip.vibereal.json');
    const roundtrip=JSON.parse(await fs.readFile(path.join(output,'roundtrip.vibereal.json'),'utf8'));
    assert.equal(roundtrip.rules.mode,'race');
    assert(!JSON.stringify(roundtrip).includes('disposable'));
    await command('물리 실험 장면을 만들어 줘');
    await waitForSave(scene => scene.objects.some(obj => obj.body?.kind === 'dynamic'));
    await command('중력을 4로 바꿔 줘');
    await waitForSave(scene => scene.physics.gravity === 4);
    await projectDownload('#export','physics.html');
    const physicsGame=await context.newPage();
    await physicsGame.goto(pathToFileURL(path.join(output,'physics.html')).href);
    await physicsGame.locator('#world canvas').waitFor();
    assert(await physicsGame.evaluate(() => scene.physics.gravity === 4 && document.querySelector('#simulation-worker').textContent.includes('VibeSimulation')));
    await physicsGame.close();
    const mini={version:1,name:'테스트 관문',theme:'frost',speed:5,goal:1,objects:[
      {id:'p',name:'플레이어',type:'player',x:0,y:0,z:0,scale:1},
      {id:'g',name:'관문',type:'gate',x:0,y:0,z:0,scale:1},
      {id:'c',name:'수정',type:'crystal',x:0,y:0,z:0,scale:1},
    ]};
    await loadScene(mini);
    await projectDownload('#export','win.html');
    await page.reload({waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor();
    assert.equal(await page.locator('#project-title').textContent(),mini.name);
    const game=await context.newPage();
    const networkRequests=[];
    game.on('request',req=>{if (/^https?:/.test(req.url())) networkRequests.push(req.url());});
    game.on('pageerror',err=>errors.push(err.message));
    await context.setOffline(true);
    await game.goto(pathToFileURL(path.join(output,'win.html')).href);
    await game.waitForFunction(() => document.querySelector('#state').textContent.includes('관문에 도착했습니다!'));
    assert.match(await game.locator('#score').textContent(),/1 \/ 1/);
    await game.locator('#restart').click();
    await game.waitForFunction(() => document.querySelector('#score').textContent.includes('1 / 1'));
    assert.deepEqual(networkRequests,[]);
    assert.deepEqual(errors,[]);
    console.log('PASS editor, commands, undo/redo, timed rules, play, credential add/delete, rigid bodies and gravity, project round trip, offline exported game victory and restart');
  } finally {
    await browser.close();
  }
}
run().catch(error=>{console.error(error);process.exitCode=1;});
