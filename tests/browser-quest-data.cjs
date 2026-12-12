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
    await page.evaluate(async()=>{
      const response=await fetch('/api/project');
      if(!response.ok)throw new Error('could not read browser test project: '+response.status);
      const current=await response.json(),game=current.game;
      if(!game||game.levels.length<2)throw new Error('fixture must be a multi-level format-13 Game UI project');
      const inactive=game.levels.find(level=>level.id!==game.activeLevelId);
      if(!inactive)throw new Error('fixture does not have an inactive level');
      const variables=inactive.scene.logic.variables;
      if(!variables.some(item=>item.id==='vaultOnly'))variables.push({id:'vaultOnly',name:'금고 전용 변수',scope:'game',type:'boolean',initial:false});
      if(!variables.some(item=>item.id==='vaultChoice'))variables.push({id:'vaultChoice',name:'금고 선택지',scope:'game',type:'string',initial:'red',options:['red','blue']});
      if(!variables.some(item=>item.id==='vaultPacked'))variables.push({id:'vaultPacked',name:'금고 복합 데이터',scope:'game',type:'array',typeSchema:{version:1,root:{kind:'array',items:{kind:'number'}}},initial:[3,4]});
      const saved=await fetch('/api/project',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({game,baseRevision:current.revision})});
      if(!saved.ok)throw new Error('could not seed inactive-level variables: '+saved.status+' '+await saved.text());
    });
    await page.reload({waitUntil:'domcontentloaded'});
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
    const inactiveOnlyIndex=await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.findIndex(input=>input.value==='vaultOnly'));
    assert.notEqual(inactiveOnlyIndex,-1,'the editor must include a game variable declared only on an inactive level');
    await page.locator('[data-quest-row]').nth(inactiveOnlyIndex).locator('[data-quest-field="initial"]').fill('true');
    const choiceIndex=await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.findIndex(input=>input.value==='vaultChoice'));
    assert.notEqual(choiceIndex,-1,'the editor must include an inactive-level string variable with options');
    const choiceRow=page.locator('[data-quest-row]').nth(choiceIndex);
    await choiceRow.locator('[data-quest-field="type"]').selectOption('number');
    assert.equal(await choiceRow.locator('[data-quest-field="options"]').inputValue(),'[]','changing away from string must discard the hidden options draft');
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
      assert.equal(level.scene.logic.variables.find(item=>item.id==='vaultOnly').initial,true,'an editable variable declared only on an inactive level must be edited and synced');
      const choice=level.scene.logic.variables.find(item=>item.id==='vaultChoice');
      assert.equal(choice.type,'number','the changed variable type should be saved');
      assert.equal(Object.hasOwn(choice,'options'),false,'non-string variables must not retain hidden string options');
    }
    const inactive=saved.game.levels.find(level=>level.id!==saved.game.activeLevelId);
    const active=saved.game.levels.find(level=>level.id===saved.game.activeLevelId);
    assert.deepEqual(inactive.scene.logic.variables.find(item=>item.id==='vaultPacked').initial,[3,4],'unsupported variable should remain on its original level');
    assert.equal(active.scene.logic.variables.some(item=>item.id==='vaultPacked'),false,'unsupported variable should not be copied from another level');

    await page.locator('#undo').click();
    await page.waitForFunction(async id=>{
      const project=await(await fetch('/api/project')).json();
      const active=project.game.levels.find(level=>level.id===project.game.activeLevelId);
      const inactive=project.game.levels.find(level=>level.id!==project.game.activeLevelId);
      return project.game.levels.every(level=>!level.scene.logic.variables.some(item=>item.id===id))
        &&!active.scene.logic.variables.some(item=>item.id==='vaultOnly')
        &&inactive.scene.logic.variables.find(item=>item.id==='vaultOnly')?.initial===false
        &&!active.scene.logic.variables.some(item=>item.id==='vaultChoice')
        &&inactive.scene.logic.variables.find(item=>item.id==='vaultChoice')?.type==='string'
        &&inactive.scene.logic.variables.find(item=>item.id==='vaultChoice')?.options?.length===2;
    },variableID,{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async id=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.levels.every(level=>level.scene.logic.variables.some(item=>item.id===id)
        &&level.scene.logic.variables.find(item=>item.id==='vaultOnly')?.initial===true
        &&level.scene.logic.variables.find(item=>item.id==='vaultChoice')?.type==='number');
    },variableID,{timeout:15000});

    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="quest-data"]').click();
    const vaultOnlyIndex=await page.locator('[data-quest-field="id"]').evaluateAll(inputs=>inputs.findIndex(input=>input.value==='vaultOnly'));
    assert.notEqual(vaultOnlyIndex,-1,'the inactive-level variable must remain editable after redo');
    await page.locator('[data-quest-row]').nth(vaultOnlyIndex).locator('.inline-action').click();
    await page.locator('#quest-data-apply').click();
    await page.waitForFunction(()=>!document.querySelector('#quest-data-dialog').open||!document.querySelector('#quest-data-error').hidden,{timeout:15000});
    if(await page.locator('#quest-data-dialog').evaluate(dialog=>dialog.open))
      throw new Error('quest data deletion was rejected: '+await page.locator('#quest-data-error').textContent());
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.levels.every(level=>!level.scene.logic.variables.some(item=>item.id==='vaultOnly'));
    },null,{timeout:15000});
    await page.locator('#undo').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.levels.every(level=>level.scene.logic.variables.find(item=>item.id==='vaultOnly')?.initial===true);
    },null,{timeout:15000});
    await page.locator('#redo').click();
    await page.waitForFunction(async()=>{
      const project=await(await fetch('/api/project')).json();
      return project.game.levels.every(level=>!level.scene.logic.variables.some(item=>item.id==='vaultOnly'));
    },null,{timeout:15000});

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
    console.log('Browser quest-data flow preserved inactive-level declarations, round-tripped add/delete undo and redo across both levels, and retained a rejected draft.');
  }finally{await browser.close();}
}

main().catch(error=>{console.error(error);process.exitCode=1;});
