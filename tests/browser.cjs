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
    const saved = () => page.evaluate(async () => (await (await fetch('/api/project',{cache:'no-store'})).json()).scene);
    const savedGame = () => page.evaluate(async () => (await (await fetch('/api/project',{cache:'no-store'})).json()).game);
    const waitForSave = async predicate => {
      const deadline = Date.now() + 15000;
      while (Date.now() < deadline) {
        if (predicate(await saved())) return;
        await new Promise(resolve => setTimeout(resolve,100));
      }
      throw new Error('Disk state did not update: ' + await page.locator('#save-state').textContent());
    };
    const waitForGame = async predicate => {
      const deadline=Date.now()+15000;
      while(Date.now()<deadline){const game=await savedGame();if(game&&predicate(game))return game;await page.waitForTimeout(100);}
      throw new Error('Saved project did not reach the expected level state: '+JSON.stringify(await savedGame()));
    };
    if (process.env.VIBEREAL_BROWSER_PROJECT_LEVELS_ONLY) {
      const first=structuredClone(starter),second=structuredClone(starter);
      first.name='첫 레벨';second.name='둘째 레벨';
      const firstGate=first.objects.find(object=>object.type==='gate'),secondGate=second.objects.find(object=>object.type==='gate');
      firstGate.portal={levelId:'level-two',actorId:secondGate.id};
      const game={version:10,name:'레벨 관리 회귀',startLevelId:'level-one',activeLevelId:'level-one',assets:[],
        levels:[{id:'level-one',scene:first},{id:'level-two',scene:second}],projectFunctions:[]};
      const bundle=await page.evaluate(async value=>{
        const response=await fetch('/api/project/bundle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(value)});
        if(!response.ok)throw Error(await response.text());
        return Array.from(new Uint8Array(await response.arrayBuffer()));
      },game);
      await page.locator('#project-file').setInputFiles({name:'levels.vibereal',mimeType:'application/zip',buffer:Buffer.from(bundle)});
      await page.waitForFunction(()=>document.querySelector('#project-title').textContent==='레벨 관리 회귀');
      await waitForGame(project=>Boolean(project.levels?.length));
      await page.locator('#project-menu-button').click();
      await page.locator('[data-action="manage-levels"]').click();
      await page.locator('#project-level-new-name').fill('공중 정원');
      await page.locator('#project-level-duplicate').click();
      await page.waitForFunction(()=>{const status=document.querySelector('#project-levels-status').textContent;return status.length>0&&!status.includes('저장하고 있습니다');});
      const duplicateStatus=await page.locator('#project-levels-status').textContent();
      assert.match(duplicateStatus,/레벨을 복제했습니다/,'duplicate operation failed: '+duplicateStatus);
      let persisted=await waitForGame(project=>project.levels?.length===3&&project.levels.some(level=>level.scene.name==='공중 정원'));
      const duplicate=persisted.levels.find(level=>level.scene.name==='공중 정원');
      assert(duplicate&&persisted.activeLevelId===duplicate.id,'new level is a saved duplicate and becomes active: '+JSON.stringify(persisted));
      let row=page.locator('#project-levels-list .project-level-item').filter({has:page.locator('input[aria-label="공중 정원 레벨 이름"]')});
      await row.locator('input').fill('바람 정원');
      await row.locator('[data-action="rename"]').click();
      await waitForGame(project=>project.levels?.some(level=>level.scene.name==='바람 정원'));
      row=page.locator('#project-levels-list .project-level-item').filter({has:page.locator('input[aria-label="바람 정원 레벨 이름"]')});
      await row.locator('[data-action="start"]').click();
      persisted=await waitForGame(project=>project.startLevelId===project.levels.find(level=>level.scene.name==='바람 정원')?.id);
      await page.locator('#project-levels-done').click();
      const originalRockCount=persisted.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length;
      await page.locator('#add-object').click();
      await page.locator('#object-types button').filter({hasText:'바위'}).click();
      await waitForGame(project=>project.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length>originalRockCount);
      await page.locator('#project-menu-button').click();
      await page.locator('[data-action="manage-levels"]').click();
      const secondRow=page.locator('#project-levels-list .project-level-item').filter({has:page.locator('input[aria-label="둘째 레벨 레벨 이름"]')});
      page.once('dialog',dialog=>dialog.accept());
      await secondRow.locator('[data-action="delete"]').click();
      await waitForGame(project=>project.levels?.length===2&&!project.levels.some(level=>level.id==='level-two')&&!project.levels[0].scene.objects.some(object=>object.portal?.levelId==='level-two'));
      await page.locator('#project-levels-done').click();
      await page.locator('#undo').click();
      await waitForGame(project=>project.levels?.length===3&&project.levels.some(level=>level.id==='level-two')&&project.levels[0].scene.objects.some(object=>object.portal?.levelId==='level-two')&&project.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length>originalRockCount);
      await page.locator('#undo').click();
      await waitForGame(project=>project.levels?.length===3&&project.levels[0].scene.objects.some(object=>object.portal?.levelId==='level-two')&&project.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length===originalRockCount);
      await page.locator('#redo').click();
      await waitForGame(project=>project.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length>originalRockCount);
      await page.locator('#redo').click();
      await waitForGame(project=>project.levels?.length===2&&!project.levels.some(level=>level.id==='level-two')&&!project.levels[0].scene.objects.some(object=>object.portal?.levelId==='level-two')&&project.levels.find(level=>level.scene.name==='바람 정원').scene.objects.filter(object=>object.type==='rock').length>originalRockCount);
      persisted=await savedGame();
      const renamed=persisted.levels.find(level=>level.scene.name==='바람 정원');
      assert.equal(persisted.startLevelId,renamed.id,'starting level is saved');
      assert.equal(persisted.activeLevelId,renamed.id,'editing stays on the active duplicate after deleting another level');
      await page.reload({waitUntil:'domcontentloaded'});
      await page.locator('#stage canvas').waitFor();
      await page.waitForFunction(()=>!document.querySelector('.studio').inert);
      persisted=await savedGame();
      assert.equal(persisted.startLevelId,renamed.id,'start level survives editor reload');
      assert.equal(persisted.levels.length,2,'level changes survive editor reload');
      assert.deepEqual(errors,[]);
      console.log('PASS browser project level management: duplicate, rename, set start, delete/undo/redo with portal repair and preserved scene history, save and reload');
      return;
    }
    if (process.env.VIBEREAL_BROWSER_CUSTOM_NO_CONTROLLER_ONLY) {
      const fixedScene={version:5,name:'고정 모드 삭제 제한',theme:'grove',goal:0,speed:4,rules:{mode:'collect',seconds:60},objects:[
        {id:'player',name:'플레이어',type:'player',x:0,y:0,z:0,scale:1},
        {id:'exit',name:'출구',type:'gate',x:2,y:0,z:0,scale:1},
        {id:'world',name:'월드 액터',type:'entity',x:4,y:0,z:0,scale:1,components:{render:{shape:'box'}}}
      ]};
      await loadScene(fixedScene);
      const remove=page.getByRole('button',{name:'삭제',exact:true});
      await page.locator('.object-row[data-id="player"]').click();
      assert.equal(await remove.isDisabled(),true,'built-in mode keeps its controller');
      await page.locator('.object-row[data-id="exit"]').click();
      assert.equal(await remove.isDisabled(),true,'built-in mode keeps its final exit');

      const custom={...structuredClone(fixedScene),name:'플레이어 없는 사용자 모드',rules:{mode:'custom',seconds:60}};
      await loadScene(custom);
      await page.locator('.object-row[data-id="player"]').click();
      assert.equal(await remove.isEnabled(),true,'custom mode can remove its player');
      await remove.click();
      await waitForSave(scene=>scene.version===12&&!scene.objects.some(object=>object.id==='player'));
      await page.locator('.object-row[data-id="exit"]').click();
      assert.equal(await remove.isEnabled(),true,'custom mode can remove its final exit');
      await remove.click();
      await waitForSave(scene=>scene.version===12&&!scene.objects.some(object=>object.type==='gate'));
      const savedCustom=await saved();
      assert.equal(savedCustom.objects.length,1,'one custom scene actor remains');
      assert(!savedCustom.objects.some(object=>object.type==='player'||object.components?.controller),'custom scene has no controller');
      await page.locator('.object-row[data-id="world"]').click();
      assert.equal(await remove.isDisabled(),true,'the scene cannot remove its last actor');
      await page.locator('#play').click();
      await page.waitForFunction(()=>!document.querySelector('#game-hud').hidden);
      await page.locator('#play').click();
      await page.waitForFunction(()=>document.querySelector('#game-hud').hidden);
      assert.deepEqual(errors,[]);
      console.log('PASS browser authoring and starting a custom scene without a player/controller or gate; built-in requirements and final actor remain protected');
      return;
    }
    if (process.env.VIBEREAL_BROWSER_TRANSFORMS_ONLY) {
      const transformFixture=structuredClone(starter);
      transformFixture.name='변환 도구 검사';
      transformFixture.objects.find(object=>object.id==='crystal-1').rotation=[0,45,0];
      transformFixture.objects.push(
        {id:'group-root',name:'계층 복사 그룹',type:'entity',x:4,y:1,z:0,scale:1,components:{trigger:{shape:'box',size:[1,1,1],offset:[0,0,0]}}},
        {id:'group-child',name:'계층 자식',type:'entity',x:0,y:1,z:1,scale:1,parentId:'group-root',components:{}}
      );
      transformFixture.logic={version:6,variables:[],signals:[],functions:[],rules:[
        {id:'group-enter',name:'그룹 진입',event:{type:'enter',source:'group-root'},conditions:[],once:false,actions:[
          {type:'visible',target:{kind:'actor',actor:'group-child'},enabled:{kind:'literal',value:false}}
        ]}
      ]};
      await loadScene(transformFixture);
      const selected = page.locator('.object-row[data-id="crystal-1"]');
      assert.equal(await page.locator('#transform-tools').isHidden(),true);
      await selected.click();
      await page.locator('#transform-tools').waitFor({state:'visible'});
      const before = (await saved()).objects.find(object=>object.id==='crystal-1');
      const dragAxis = async (handle,distance=32) => {
        const target=page.locator(`[data-transform-handle="${handle}"]`).last();
        await target.waitFor({state:'visible'});
        const box=await target.boundingBox();
        const dx=Number(await target.getAttribute('data-axis-dx'));
        const dy=Number(await target.getAttribute('data-axis-dy'));
        const length=Math.hypot(dx,dy);
        assert(length>5,`${handle} is projected into the viewport`);
        const start={x:box.x+box.width/2,y:box.y+box.height/2};
        await page.mouse.move(start.x,start.y);
        await page.mouse.down();
        await page.mouse.move(start.x+dx/length*distance,start.y+dy/length*distance,{steps:8});
        await page.mouse.up();
      };
      await page.locator('#transform-snap').check();
      await page.locator('#transform-space').selectOption('local');
      await dragAxis('translate-x');
      await waitForSave(scene=>Math.abs(scene.objects.find(object=>object.id==='crystal-1').x-before.x)>0.1);
      let transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      const moved=Math.hypot(transformed.x-before.x,transformed.y-before.y,transformed.z-before.z);
      assert(Math.abs(moved/0.25-Math.round(moved/0.25))<1e-6,'translation snap is 0.25 units');
      assert(Math.abs(Math.abs(transformed.x-before.x)-Math.abs(transformed.z-before.z))<1e-6,'local X translation follows the selected object rotation');
      await page.locator('#transform-tools [data-transform-mode="translate"]').click();
      await page.locator('#transform-space').selectOption('world');
      const beforeWorld={x:transformed.x,y:transformed.y,z:transformed.z};
      await dragAxis('translate-x');
      await waitForSave(scene=>Math.abs(scene.objects.find(object=>object.id==='crystal-1').x-beforeWorld.x)>0.1);
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      assert(Math.abs(transformed.y-beforeWorld.y)<1e-9&&Math.abs(transformed.z-beforeWorld.z)<1e-9,'world X translation changes only X');
      assert(Math.abs((transformed.x-beforeWorld.x)/0.25-Math.round((transformed.x-beforeWorld.x)/0.25))<1e-6,'world translation uses the same snap step');
      const beforeCancel={x:transformed.x,y:transformed.y,z:transformed.z};
      const cancelTarget=page.locator('[data-transform-handle="translate-z"]').last(),cancelBox=await cancelTarget.boundingBox();
      const cancelDx=Number(await cancelTarget.getAttribute('data-axis-dx')),cancelDy=Number(await cancelTarget.getAttribute('data-axis-dy')),cancelLength=Math.hypot(cancelDx,cancelDy);
      await page.mouse.move(cancelBox.x+cancelBox.width/2,cancelBox.y+cancelBox.height/2);
      await page.mouse.down();
      await page.mouse.move(cancelBox.x+cancelBox.width/2+cancelDx/cancelLength*32,cancelBox.y+cancelBox.height/2+cancelDy/cancelLength*32,{steps:6});
      await page.keyboard.press('Escape');
      await page.mouse.up();
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      assert.deepEqual({x:transformed.x,y:transformed.y,z:transformed.z},beforeCancel,'Escape discards the live drag without saving it');
      await page.locator('#transform-tools [data-transform-mode="scale"]').click();
      assert.equal(await page.locator('#transform-space').isDisabled(),true);
      await dragAxis('scale-x');
      await waitForSave(scene=>Boolean(scene.objects.find(object=>object.id==='crystal-1').scale3));
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      const scaled=transformed.scale3[0]-(before.scale3?.[0]??1);
      assert(Math.abs(scaled)>0.05,'scale handle changes the authored axis scale');
      assert(Math.abs(scaled/0.1-Math.round(scaled/0.1))<1e-6,'scale snap is 0.1 units');
      await page.locator('#transform-tools [data-transform-mode="rotate"]').click();
      await page.locator('#transform-space').selectOption('world');
      const ringData=await page.locator('[data-transform-handle^="rotate-"]').evaluateAll(nodes=>nodes.map(node=>[node.dataset.transformAxis,[...node.getAttribute('d').matchAll(/[ML]([+-]?(?:\d+\.?\d*|\.\d+))\s+([+-]?(?:\d+\.?\d*|\.\d+))/g)].map(match=>[Number(match[1]),Number(match[2])])]));
      const points=ringData.find(([axis])=>axis==='y')[1];
      assert(points.length>24,'rotation ring exposes a drag path');
      const overlay=await page.locator('.transform-overlay').boundingBox();
      const ringIndex=await page.evaluate(({points,axis})=>{
        const rect=document.querySelector('.transform-overlay').getBoundingClientRect();
        return points.findIndex((point,index)=>index>8&&index<points.length-8&&document.elementFromPoint(rect.left+point[0],rect.top+point[1])?.getAttribute('data-transform-axis')===axis);
      },{points,axis:'y'});
      assert(ringIndex>8,'rotation axis has an independently hittable ring segment');
      const start={x:overlay.x+points[ringIndex][0],y:overlay.y+points[ringIndex][1]}, tangent={x:points[ringIndex+1][0]-points[ringIndex-1][0],y:points[ringIndex+1][1]-points[ringIndex-1][1]};
      const tangentLength=Math.hypot(tangent.x,tangent.y);
      await page.evaluate(()=>{window.__transformDownAxis=null;document.addEventListener('pointerdown',event=>{window.__transformDownAxis=event.target.getAttribute?.('data-transform-axis')||null;},{once:true,capture:true});});
      await page.mouse.move(start.x,start.y);
      await page.mouse.down();
      await page.mouse.move(start.x+tangent.x/tangentLength*36,start.y+tangent.y/tangentLength*36,{steps:10});
      await page.mouse.up();
      assert.equal(await page.evaluate(()=>window.__transformDownAxis),'y','drag started on the selected rotation axis');
      const originalRotation=before.rotation||[0,0,0];
      const rotationChanged=object=>Math.max(...(object.rotation||[0,0,0]).map((value,index)=>Math.abs(value-originalRotation[index])))>=14.9;
      await waitForSave(scene=>rotationChanged(scene.objects.find(object=>object.id==='crystal-1')));
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      assert(transformed.rotation.every(value=>Math.abs(value/15-Math.round(value/15))<1e-6),'rotation snap is 15 degrees');
      let finalTransform={x:transformed.x,y:transformed.y,z:transformed.z,rotation:transformed.rotation.slice(),scale3:transformed.scale3.slice()};
      await page.locator('#undo').click();
      await waitForSave(scene=>scene.objects.find(object=>object.id==='crystal-1').rotation?.every((value,index)=>Math.abs(value-originalRotation[index])<1e-9));
      await page.locator('#redo').click();
      await waitForSave(scene=>rotationChanged(scene.objects.find(object=>object.id==='crystal-1')));
      assert.equal(await page.locator('#transform-tools').isVisible(),true);
      const second=page.locator('.object-row[data-id="crystal-2"]');
      await selected.click();
      await second.click({modifiers:['Control']});
      assert.equal(await selected.getAttribute('aria-pressed'),'true','the original object stays selected');
      assert.equal(await second.getAttribute('aria-pressed'),'true','Ctrl-click adds another selected object');
      assert.equal(await page.locator('#transform-pivot').isDisabled(),false);
      await page.locator('#transform-pivot').selectOption('active');
      assert.equal(await page.locator('#transform-pivot').inputValue(),'active','the active-object pivot is selectable');
      assert.match(await page.locator('#stage-hint').textContent(),/활성 오브젝트/);
      await page.locator('#transform-pivot').selectOption('shared');
      assert.match(await page.locator('#stage-hint').textContent(),/공유 중심/);
      await page.locator('#transform-space').selectOption('world');
      await page.locator('#transform-tools [data-transform-mode="translate"]').click();
      const beforeGroup=await saved(),beforeGroupObjects=['crystal-1','crystal-2'].map(id=>beforeGroup.objects.find(object=>object.id===id));
      await dragAxis('translate-x');
      await waitForSave(scene=>{
        const moved=['crystal-1','crystal-2'].map(id=>scene.objects.find(object=>object.id===id));
        return moved.every((object,index)=>Math.abs(object.x-beforeGroupObjects[index].x)>0.1)&&Math.abs((moved[0].x-beforeGroupObjects[0].x)-(moved[1].x-beforeGroupObjects[1].x))<1e-6;
      });
      let grouped=await saved();
      const finalGroupTransforms=['crystal-1','crystal-2'].map(id=>{
        const object=grouped.objects.find(item=>item.id===id);
        return {id,x:object.x,y:object.y,z:object.z,rotation:object.rotation||[0,0,0],scale3:object.scale3||[1,1,1]};
      });
      await page.locator('#undo').click();
      await waitForSave(scene=>['crystal-1','crystal-2'].every(id=>{
        const actual=scene.objects.find(object=>object.id===id),beforeObject=beforeGroupObjects.find(object=>object.id===id);
        return Math.abs(actual.x-beforeObject.x)<1e-9;
      }));
      await page.locator('#redo').click();
      await waitForSave(scene=>['crystal-1','crystal-2'].every(id=>{
        const actual=scene.objects.find(object=>object.id===id),expected=grouped.objects.find(object=>object.id===id);
        return Math.abs(actual.x-expected.x)<1e-9;
      }));
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      finalTransform={x:transformed.x,y:transformed.y,z:transformed.z,rotation:transformed.rotation.slice(),scale3:transformed.scale3.slice()};
      await page.screenshot({path:path.join(output,'transform-tools.png')});
      await page.reload({waitUntil:'domcontentloaded'});
      await page.locator('#stage canvas').waitFor();
      await page.waitForFunction(() => !document.querySelector('.studio').inert);
      transformed=(await saved()).objects.find(object=>object.id==='crystal-1');
      assert.deepEqual({x:transformed.x,y:transformed.y,z:transformed.z,rotation:transformed.rotation,scale3:transformed.scale3},finalTransform,'saved transform survives reload: '+JSON.stringify({actual:transformed,expected:finalTransform}));
      const reloadedGroup=(await saved()).objects;
      for(const {id,...expected} of finalGroupTransforms){
        const actual=reloadedGroup.find(object=>object.id===id);
        assert.deepEqual({x:actual.x,y:actual.y,z:actual.z,rotation:actual.rotation||[0,0,0],scale3:actual.scale3||[1,1,1]},expected,`saved group transform survives reload for ${id}`);
      }
      const originalGroup=await saved();
      await page.locator('.object-row[data-id="group-root"]').click();
      await page.locator('.object-row[data-id="group-child"]').click({modifiers:['Control']});
      await page.locator('#copy-selection').click();
      assert.equal(await page.locator('#paste-selection').isDisabled(),false,'copy enables the editor paste action');
      await page.locator('#paste-selection').click();
      await waitForSave(scene=>scene.objects.some(object=>object.id!=='group-child'&&object.parentId!=='group-root'&&object.name==='계층 자식 (복사본)'));
      let afterPaste=await saved();
      let copiedRoot=afterPaste.objects.find(object=>object.name==='계층 복사 그룹 (복사본)');
      let copiedChild=afterPaste.objects.find(object=>object.name==='계층 자식 (복사본)');
      assert(copiedRoot&&copiedChild,'paste creates a fresh hierarchy');
      assert.notEqual(copiedRoot.id,'group-root');
      assert.equal(copiedChild.parentId,copiedRoot.id,'paste reconnects the copied child to the copied parent');
      assert.equal(copiedRoot.x,5,'paste offsets the copied root so it is visible beside the source');
      let copiedRule=afterPaste.logic.rules.find(rule=>rule.event.source===copiedRoot.id);
      assert(copiedRule,'paste copies rules attached to a copied event source');
      assert.equal(copiedRule.actions[0].target.actor,copiedChild.id,'copied rule actor references point to copied actors');
      const pasteCount=afterPaste.objects.length;
      await page.locator('#paste-selection').click();
      await waitForSave(scene=>scene.objects.length===pasteCount+2);
      const secondPaste=await saved();
      assert(secondPaste.logic.rules.some(rule=>rule.id===copiedRule.id),'a later paste preserves earlier copied rules');
      assert.equal(secondPaste.logic.rules.filter(rule=>rule.event.source!=='group-root').length,2,'each pasted hierarchy keeps its source-bound rule');
      const repeatedPasteCount=secondPaste.objects.length;
      await page.locator('#duplicate-selection').click();
      await waitForSave(scene=>scene.objects.length===repeatedPasteCount+2);
      let duplicated=await saved();
      const duplicateRoot=duplicated.objects.find(object=>object.name==='계층 복사 그룹 (복사본) (복사본)');
      const duplicateChild=duplicated.objects.find(object=>object.parentId===duplicateRoot?.id);
      assert(duplicateRoot&&duplicateChild,'duplicate works on the active multi-selection');
      assert(duplicated.logic.rules.some(rule=>rule.event.source===duplicateRoot.id&&rule.actions[0].target.actor===duplicateChild.id),'duplicate remaps behavior source and internal actor references');
      await page.locator('#undo').click();
      await waitForSave(scene=>scene.objects.length===repeatedPasteCount);
      await page.locator('#redo').click();
      await waitForSave(scene=>scene.objects.length===repeatedPasteCount+2);
      duplicated=await saved();
      const copiedObjects=duplicated.objects.filter(object=>object.id.startsWith('copy_actor_'));
      assert.equal(copiedObjects.length,6,'repeated paste and duplicate each preserve both members of the copied hierarchy');
      assert.equal(originalGroup.objects.filter(object=>object.id.startsWith('copy_actor_')).length,0,'the source snapshot stays unchanged');
      const copiedRuleIds=duplicated.logic.rules.filter(rule=>rule.event.source!=='group-root').map(rule=>rule.id);
      await page.reload({waitUntil:'domcontentloaded'});
      await page.locator('#stage canvas').waitFor();
      await page.waitForFunction(() => !document.querySelector('.studio').inert);
      const reloadedCopies=await saved();
      assert.equal(reloadedCopies.objects.filter(object=>object.id.startsWith('copy_actor_')).length,6,'pasted and duplicated hierarchies survive reload');
      for(const ruleId of copiedRuleIds){
        const rule=reloadedCopies.logic.rules.find(item=>item.id===ruleId);
        const source=reloadedCopies.objects.find(object=>object.id===rule?.event.source);
        const target=reloadedCopies.objects.find(object=>object.id===rule?.actions[0]?.target?.actor);
        assert(source&&target&&target.parentId===source.id,`copied behavior ${ruleId} and its internal actor link survive reload`);
      }
      await page.locator('.object-row[data-id="group-root"]').click();
      await page.locator('.object-row[data-id="group-child"]').click({modifiers:['Control']});
      await page.locator('#copy-selection').click();
      const staleSelectedId=(await page.locator('.object-row[aria-pressed="true"]').evaluateAll(rows=>rows.map(row=>row.dataset.id))).at(-1);
      assert(staleSelectedId,'the import regression starts with a real selected object');
      assert.equal(await page.locator('#paste-selection').isDisabled(),false,'copy enables paste before standalone import');
      const replacement=structuredClone(starter);
      replacement.name='단독 장면 선택 초기화 검사';
      replacement.objects.find(object=>object.id==='crystal-1').id=staleSelectedId;
      await loadScene(replacement);
      assert.equal(await page.locator(`.object-row[data-id="${staleSelectedId}"]`).getAttribute('aria-pressed'),'false','opening standalone JSON clears a coincident old selection');
      assert.equal(await page.locator('#transform-tools').isHidden(),true,'the imported scene starts with no active gizmo');
      assert.equal(await page.locator('#paste-selection').isDisabled(),true,'opening standalone JSON clears the prior editor clipboard');
      await page.locator('.object-row[data-id="crystal-2"]').click();
      await page.locator('#copy-selection').click();
      assert.equal(await page.locator('#paste-selection').isDisabled(),false,'copy enables paste before creating a project');
      await page.locator('#project-menu-button').click();
      await page.locator('#project-menu [data-action="new"]').click();
      await page.locator('#create-project').click();
      await waitForSave(scene=>scene.name!==replacement.name);
      assert.equal(await page.locator('.object-row[aria-pressed="true"]').count(),0,'creating a project clears selection from the previous scene');
      assert.equal(await page.locator('#transform-tools').isHidden(),true,'the new project has no inherited transform selection');
      assert.equal(await page.locator('#paste-selection').isDisabled(),true,'the editor clipboard is cleared on project replacement');
      assert.deepEqual(errors,[]);
      console.log('PASS browser move/rotate/scale gizmos, Ctrl multi-selection, shared/active pivot, group undo/redo, hierarchy copy/paste/duplicate, internal parent and behavior reference remapping, autosave and reload');
      return;
    }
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
