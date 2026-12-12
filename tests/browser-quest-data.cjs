'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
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
    const page=await browser.newPage({viewport:{width:1280,height:800}}),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.goto(url,{waitUntil:'domcontentloaded'});
    await page.waitForFunction(()=>!document.querySelector('#level-control').hidden,{timeout:15000});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    assert.equal(await page.locator('[data-action="quest-data"]').evaluate(button=>button.hidden),false,'the quest-data menu should appear for a format-13 Game UI project');
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="quest-data"]').click();
    await page.locator('#quest-data-dialog[open]').waitFor();

    const variableID='quest_reward_browser';
    const existingIndex=await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.findIndex(input=>input.value==='quest_reward_browser'));
    let row;
    if(existingIndex<0){
      await page.locator('#quest-data-add').click();
      row=page.locator('[data-quest-row]').last();
    }else row=page.locator('[data-quest-row]').nth(existingIndex);
    await row.locator('[data-quest-field="id"]').fill(variableID);
    await row.locator('[data-quest-field="name"]').fill('브라우저 보상 목록');
    await row.locator('[data-quest-field="type"]').selectOption('stringList');
    await row.locator('[data-quest-field="initial"]').fill('["열쇠", "보석"]');
    await page.locator('#quest-data-apply').click();
    await page.waitForFunction(()=>!document.querySelector('#quest-data-dialog').open||!document.querySelector('#quest-data-error').hidden,{timeout:15000});
    if(await page.locator('#quest-data-dialog').evaluate(dialog=>dialog.open))
      throw new Error('quest data save was rejected: '+await page.locator('#quest-data-error').textContent());

    const saved=await page.evaluate(async()=>await(await fetch('/api/project')).json());
    assert.equal(saved.game.levels.length,2,'fixture must exercise shared data across multiple levels');
    for(const level of saved.game.levels){
      const variable=level.scene.logic.variables.find(item=>item.id===variableID);
      assert.ok(variable,`shared variable missing from level ${level.id}`);
      assert.equal(variable.scope,'game');
      assert.equal(variable.type,'array');
      assert.deepEqual(variable.initial,['열쇠','보석']);
      assert.equal(variable.typeSchema.root.items.kind,'string');
    }

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="quest-data"]').click();
    const questIndex=await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.findIndex(input=>input.value==='questAccepted'));
    assert.notEqual(questIndex,-1,'the fixture must reference questAccepted from gameplay rules');
    await page.locator('[data-quest-row]').nth(questIndex).locator('.inline-action').click();
    await page.locator('#quest-data-apply').click();
    await page.waitForFunction(()=>!document.querySelector('#quest-data-error').hidden,{timeout:15000});
    assert.equal(await page.locator('#quest-data-dialog').evaluate(dialog=>dialog.open),true,'a rejected referenced-variable deletion must keep the draft open');
    assert.equal(await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.some(input=>input.value==='questAccepted')),false,'the rejected draft should remain available for repair');
    await page.locator('#quest-data-dialog').getByRole('button',{name:'취소',exact:true}).click();
    const afterReject=await page.evaluate(async()=>await(await fetch('/api/project')).json());
    assert.ok(afterReject.game.levels.every(level=>level.scene.logic.variables.some(item=>item.id==='questAccepted')),'a rejected edit must not change the saved project');
    assert.deepEqual(errors,[],'the editor raised a browser exception');
    console.log('Browser quest data flow saved a shared string-list and retained a rejected draft without changing disk state.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
