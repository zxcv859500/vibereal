'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/value_types','scene/components','scene/runtime_programs','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');
const gameUILayout=require('../web/game-ui/layout.js'),gameUIRuntime=require('../web/game-ui/runtime.js');

function open({deferStart=false}={}){
  const source=fs.readFileSync(path.join(__dirname,'../examples/Generic-Health-Inventory.vibereal.json'),'utf8');
  const project=JSON.parse(source),original=structuredClone(project);
  assert.equal(project.version,13);assert.equal(project.levels.length,2);
  gameUILayout.validateUI(project.ui,{});
  assert.equal(project.ui.version,5);
  assert.deepEqual(project.ui.screens.map(screen=>({id:screen.id,role:screen.role,levels:screen.levels,modal:screen.modal})),[
    {id:'title',role:'title',levels:['main'],modal:true},
    {id:'hud',role:'hud',levels:['main','vault'],modal:false},
    {id:'quest_dialogue',role:'pause',levels:['main','vault'],modal:true},
    {id:'quest_details',role:'pause',levels:['main','vault'],modal:true},
    {id:'quest_accepted',role:'pause',levels:['main','vault'],modal:true},
    {id:'quest_declined',role:'pause',levels:['main','vault'],modal:true}
  ]);
  const scenes=Object.fromEntries(project.levels.map(level=>{
    const authored=VibeEngine.validate(level.scene,project.projectFunctions,{projectVersion:project.version});
    const compiled=VibeRuntimePrograms.validate({version:2,logic:{...authored.logic,version:7},projectFunctions:project.projectFunctions||[],programs:[]},authored.objects,[]);
    return [level.id,{...authored,logic:compiled.logic,projectFunctions:compiled.projectFunctions}];
  }));
  for(const scene of Object.values(scenes)){
    assert.equal(scene.rules.mode,'custom');
    assert.ok(scene.objects.some(object=>object.id==='hero'&&object.components?.controller));
  }
  return {project,original,scenes,scene:scenes.main,sim:VibeSimulation.create(scenes.main,[],[],undefined,{deferStart})};
}
function startUI(project,levelId,sim){
  // These gameplay assertions begin after New Game; the title/newGame lifecycle
  // is covered by the dedicated Game UI player and browser integration tests.
  const ui={...project.ui,screens:project.ui.screens.filter(screen=>screen.role!=='title')};
  return gameUIRuntime.create({ui,imageSizes:{},levelId,visitEpoch:'recipe-'+levelId,resourceRevision:1},sim);
}
function click(ui,screenId,nodeId,seq){
  const frame=ui.snapshot(1280,720,1),screen=frame.ui.projections.find(p=>p.screenId===screenId);
  assert.ok(screen,`visible screen ${screenId}`);
  const node=screen.nodes.find(n=>n.id===nodeId);
  assert.ok(node?.visible,`visible button ${screenId}/${nodeId}`);
  const [x,y,w,h]=node.rect;
  return ui.apply({seq,visitEpoch:frame.ui.visitEpoch,resourceRevision:frame.ui.resourceRevision,frame:frame.ui.frame,viewportRevision:frame.ui.viewportRevision,kind:'activate',screenId,nodeId,x:x+w/2,y:y+h/2});
}
function acceptQuest(project,sim){
  const ui=startUI(project,'main',sim);
  assert.equal(click(ui,'hud','quest_talk',1).status,'applied');
  let frame=ui.snapshot(1280,720,1);
  assert.equal(frame.ui.phase,'paused');assert.equal(frame.ui.blocksGameplay,true);
  assert.equal(frame.ui.projections.find(p=>p.screenId==='quest_dialogue').nodes.find(n=>n.id==='quest_accept').visible,true);
  assert.deepEqual(frame.ui.projections.map(screen=>screen.screenId),['hud','quest_dialogue']);
  assert.equal(click(ui,'quest_dialogue','quest_more_details',2).status,'applied');
  frame=ui.snapshot(1280,720,1);
  assert.equal(frame.ui.phase,'paused');assert.equal(frame.ui.blocksGameplay,true);
  assert.deepEqual(frame.ui.projections.map(screen=>screen.screenId),['hud','quest_details']);
  const playTime=sim.snapshot().playTime;ui.advance(.5);assert.equal(sim.snapshot().playTime,playTime);
  assert.equal(click(ui,'quest_details','details_back',3).status,'applied');
  frame=ui.snapshot(1280,720,1);assert.deepEqual(frame.ui.projections.map(screen=>screen.screenId),['hud','quest_dialogue']);
  assert.equal(click(ui,'quest_dialogue','quest_accept',4).status,'applied');
  assert.equal(sim.snapshot().logic.variables['game:questAccepted'],true);
  frame=ui.snapshot(1280,720,1);
  assert.equal(frame.ui.projections.find(p=>p.screenId==='quest_dialogue').nodes.find(n=>n.id==='quest_accept').visible,false);
  assert.equal(frame.ui.projections.find(p=>p.screenId==='quest_dialogue').nodes.find(n=>n.id==='dialogue_continue').visible,true);
  assert.equal(click(ui,'quest_dialogue','dialogue_continue',5).status,'applied');
  assert.deepEqual(ui.snapshot(1280,720,1).ui.projections.map(screen=>screen.screenId),['hud','quest_accepted']);
  assert.equal(click(ui,'quest_accepted','quest_accepted_resume',6).status,'applied');
  assert.equal(ui.snapshot(1280,720,1).ui.phase,'playing');
  return ui;
}
function declineQuest(project,sim){
  const ui=startUI(project,'main',sim);
  assert.equal(click(ui,'hud','quest_talk',1).status,'applied');
  assert.equal(click(ui,'quest_dialogue','quest_decline',2).status,'applied');
  assert.equal(sim.snapshot().logic.variables['game:questAccepted'],false);
  const continuation=click(ui,'quest_dialogue','dialogue_continue',3);assert.equal(continuation.status,'applied',JSON.stringify(continuation));
  assert.deepEqual(ui.snapshot(1280,720,1).ui.projections.map(screen=>screen.screenId),['hud','quest_declined']);
  assert.equal(click(ui,'quest_declined','quest_declined_resume',4).status,'applied');
  assert.equal(ui.snapshot(1280,720,1).ui.phase,'playing');
  return ui;
}
function hudValues(project,snapshot,levelId){
  const screen=project.ui.screens.find(value=>value.id==='hud'&&value.levels.includes(levelId));
  assert.ok(screen,`HUD should apply to ${levelId}`);
  const frame=gameUILayout.projectScreen(project.ui,screen.id,1280,720,snapshot.logic.variables,{});
  const value=id=>frame.nodes.find(node=>node.id===id+'_value')?.resolvedText;
  return {health:value('health'),keys:value('keys'),runes:value('runes')};
}
function journalText(project,snapshot,levelId){
  const screen=project.ui.screens.find(value=>value.id==='hud'&&value.levels.includes(levelId));
  const frame=gameUILayout.projectScreen(project.ui,screen.id,1280,720,snapshot.logic.variables,{});
  return frame.nodes.find(node=>node.id==='quest_log')?.resolvedText;
}
function pose(sim,id='hero'){return sim.snapshot().poses.find(object=>object.id===id);}
function walk(sim,x,z=0){
  for(let i=0;i<600;i++){
    const [px,,pz]=pose(sim).p,snapshot=sim.snapshot();
    if(Math.hypot(x-px,z-pz)<.15||snapshot.status.mode!=='play'||snapshot.portal)return;
    const dx=x-px,dz=z-pz,right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
    const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
    sim.input({keys,jump:0,paused:false});sim.advance(1/60);
  }
  assert.fail('unreachable waypoint '+[x,z]);
}

test('generic health and inventory carries a key and health from the first level to unlock the vault',()=>{
  const game=open({deferStart:true});
  let vault,gameUI,vaultUI;
  try{
    gameUI=acceptQuest(game.project,game.sim);
    assert.equal(game.sim.snapshot().logic.variables['game:questAccepted'],true);
    assert.deepEqual(hudValues(game.project,game.sim.snapshot(),'main'),{health:'3',keys:'0',runes:'0'});
    assert.deepEqual(game.sim.snapshot().logic.variables['game:questLog'],['가시밭을 건너 열쇠와 룬을 찾으세요','퀘스트 수락: 열쇠와 룬을 찾아 금고로 갑니다.']);
    assert.equal(journalText(game.project,game.sim.snapshot(),'main'),game.sim.snapshot().logic.variables['game:questLog'].join('\n'));
    walk(game.sim,2);assert.equal(game.sim.snapshot().logic.variables['game:health'],2);
    assert.deepEqual(hudValues(game.project,game.sim.snapshot(),'main'),{health:'2',keys:'0',runes:'0'});
    walk(game.sim,4);assert.equal(game.sim.snapshot().logic.variables['game:health'],3);
    assert.deepEqual(hudValues(game.project,game.sim.snapshot(),'main'),{health:'3',keys:'0',runes:'0'});
    walk(game.sim,9);let result=game.sim.snapshot();
    assert.equal(result.status.mode,'play');assert.equal(result.status.message,'출구가 잠겼습니다. 열쇠를 찾아야 합니다.');
    assert.equal(result.logic.variables['game:health'],3);assert.equal(result.logic.variables['game:keys'],0);assert.equal(result.logic.variables['game:runes'],0);
    assert.ok(result.hidden.includes('medkit'));
    walk(game.sim,6,3);result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:keys'],1);assert.ok(result.hidden.includes('key'));
    assert.deepEqual(hudValues(game.project,result,'main'),{health:'3',keys:'1',runes:'0'});
    assert.deepEqual(result.logic.variables['game:questLog'],['가시밭을 건너 열쇠와 룬을 찾으세요','퀘스트 수락: 열쇠와 룬을 찾아 금고로 갑니다.','치료제 확보: 체력을 회복했습니다.','열쇠 획득: 금고 문을 여세요.']);
    assert.equal(journalText(game.project,result,'main'),result.logic.variables['game:questLog'].join('\n'));
    walk(game.sim,9);result=game.sim.snapshot();
    assert.equal(result.status.mode,'play');assert.equal(result.status.message,'출구가 잠겼습니다. 룬을 찾아야 합니다.');
    walk(game.sim,6,-3);result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:runes'],1);assert.ok(result.hidden.includes('rune'));
    assert.deepEqual(hudValues(game.project,result,'main'),{health:'3',keys:'1',runes:'1'});
    assert.equal(result.logic.variables['game:questLog'].at(-1),'룬 획득: 금고 문에 필요한 룬을 찾았습니다.');
    walk(game.sim,9);result=game.sim.snapshot();
    assert.deepEqual(result.portal,{levelId:'vault',actorId:'vault_arrival'});
    const gameState=Object.fromEntries(Object.entries(result.logic.variables).filter(([id])=>id.startsWith('game:')));
    vault=VibeSimulation.create({...game.scenes.vault,arrivalGateId:'vault_arrival',gameState},[],[],undefined,{deferStart:true});
    assert.deepEqual(hudValues(game.project,vault.snapshot(),'vault'),{health:'3',keys:'1',runes:'1'});
    assert.equal(vault.snapshot().logic.variables['game:questLog'].at(-1),'룬 획득: 금고 문에 필요한 룬을 찾았습니다.');
    assert.equal(journalText(game.project,vault.snapshot(),'vault'),vault.snapshot().logic.variables['game:questLog'].join('\n'));
    assert.equal(vault.snapshot().logic.variables['game:health'],3,'the second level starts with the first level health total');
    assert.equal(vault.snapshot().logic.variables['game:keys'],1,'the second level starts with the first level inventory');
    assert.equal(vault.snapshot().logic.variables['game:runes'],1,'the second inventory type also carries into the second level');
    vaultUI=startUI(game.project,'vault',vault);
    walk(vault,0,-3);walk(vault,4,-3);
    assert.equal(vault.snapshot().logic.variables['game:rewardReady'],true);
    const rewardFrame=vaultUI.snapshot(1280,720,1);
    const reward=rewardFrame.ui.projections.find(p=>p.screenId==='hud').nodes.find(n=>n.id==='reward_claim');
    assert.equal(reward.visible,true);
    assert.equal(click(vaultUI,'hud','reward_claim',1).status,'applied');
    assert.equal(vault.snapshot().logic.variables['game:coins'],5);
    assert.equal(vault.snapshot().logic.variables['game:rewardReady'],false);
    assert.equal(vault.snapshot().logic.variables['game:questLog'].at(-1),'보상 수령: 코인 5개를 받았습니다.');
    walk(vault,2);assert.equal(vault.snapshot().logic.variables['game:health'],2);
    assert.deepEqual(hudValues(game.project,vault.snapshot(),'vault'),{health:'2',keys:'1',runes:'1'});
    walk(vault,6);result=vault.snapshot();
    assert.equal(result.logic.variables['game:health'],2,'damage taken in the vault shares the health total from level one');
    assert.equal(result.logic.variables['game:keys'],0,'opening the vault consumes the key');
    assert.equal(result.logic.variables['game:runes'],0,'opening the vault consumes the rune');
    assert.equal(result.status.mode,'won');assert.equal(result.status.message,'열쇠와 룬을 사용해 금고를 열었습니다.');
    assert.deepEqual(hudValues(game.project,result,'vault'),{health:'2',keys:'0',runes:'0'});
    assert.deepEqual(result.logic.variables['game:questLog'],[
      '가시밭을 건너 열쇠와 룬을 찾으세요','퀘스트 수락: 열쇠와 룬을 찾아 금고로 갑니다.',
      '치료제 확보: 체력을 회복했습니다.','열쇠 획득: 금고 문을 여세요.',
      '룬 획득: 금고 문에 필요한 룬을 찾았습니다.','보상 상자를 찾았습니다. HUD에서 코인을 받아 가세요.',
      '보상 수령: 코인 5개를 받았습니다.','임무 완료: 금고를 열었습니다.'
    ]);
    assert.equal(result.logic.variables['game:questLog'].at(-1),'임무 완료: 금고를 열었습니다.');
    assert.equal(journalText(game.project,result,'vault'),result.logic.variables['game:questLog'].join('\n'));
    assert.deepEqual(game.project,game.original,'playing the recipe must not change authored project data');
  }finally{vaultUI?.dispose();gameUI?.dispose();vault?.dispose();game.sim.dispose();}
});

test('quest dialogue continue branches to accepted and declined modal pages',()=>{
  const accepted=open({deferStart:true}),declined=open({deferStart:true});
  try{
    const acceptedUI=acceptQuest(accepted.project,accepted.sim);
    const declinedUI=declineQuest(declined.project,declined.sim);
    assert.equal(acceptedUI.snapshot(1280,720,1).ui.phase,'playing');
    assert.equal(declinedUI.snapshot(1280,720,1).ui.phase,'playing');
  }finally{
    accepted.sim.dispose();declined.sim.dispose();
  }
});

test('quest dialogue records a decline and presents the restart branch without accepting the quest',()=>{
  const game=open({deferStart:true}),ui=startUI(game.project,'main',game.sim);
  try{
    assert.equal(click(ui,'hud','quest_talk',1).status,'applied');
    let frame=ui.snapshot(1280,720,1),dialogue=frame.ui.projections.find(p=>p.screenId==='quest_dialogue');
    assert.equal(frame.ui.phase,'paused');assert.equal(frame.ui.blocksGameplay,true);
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_accept').visible,true);
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_decline').visible,true);
    assert.equal(click(ui,'quest_dialogue','quest_decline',2).status,'applied');
    const variables=game.sim.snapshot().logic.variables;
    assert.equal(variables['game:questAccepted'],false);
    assert.equal(variables['game:questDeclined'],true);
    assert.equal(variables['game:questCanChoose'],false);
    assert.equal(variables['game:questDecisionMade'],true);
    assert.deepEqual(variables['game:questLog'],['가시밭을 건너 열쇠와 룬을 찾으세요','퀘스트 거절: 새 게임에서 다시 선택할 수 있습니다.']);
    dialogue=ui.snapshot(1280,720,1).ui.projections.find(p=>p.screenId==='quest_dialogue');
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_accept').visible,false);
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_decline').visible,false);
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_accepted_result').visible,false);
    assert.equal(dialogue.nodes.find(n=>n.id==='quest_declined_result').visible,true);
    assert.equal(dialogue.nodes.find(n=>n.id==='dialogue_continue').visible,true);
  assert.equal(dialogue.nodes.find(n=>n.id==='dialogue_continue').visible,true);
  assert.equal(click(ui,'quest_dialogue','dialogue_continue',3).status,'applied');
  const declined=ui.snapshot(1280,720,1).ui.projections.find(p=>p.screenId==='quest_declined');
  assert.equal(declined.nodes.find(n=>n.id==='quest_declined_restart').visible,true);
  }finally{ui.dispose();game.sim.dispose();}
});

test('the second-level vault remains locked when entered without the first-level key',()=>{
  const game=open(),vault=VibeSimulation.create({...game.scenes.vault,gameState:{'game:questAccepted':true}});
  try{
    walk(vault,6);const result=vault.snapshot();
    assert.equal(result.logic.variables['game:keys'],0);
    assert.equal(result.status.mode,'play');
    assert.equal(result.status.message,'금고가 잠겨 있습니다. 첫 레벨에서 열쇠를 가져오세요.');
  }finally{vault.dispose();game.sim.dispose();}
});

test('the vault requires every inventory type and does not consume items while locked',()=>{
  const game=open();
  try{
    for(const item of [
      {state:{'game:questAccepted':true,'game:keys':1,'game:runes':0},message:'금고가 잠겨 있습니다. 첫 레벨에서 룬을 가져오세요.'},
      {state:{'game:questAccepted':true,'game:keys':0,'game:runes':1},message:'금고가 잠겨 있습니다. 첫 레벨에서 열쇠를 가져오세요.'}
    ]){
      const vault=VibeSimulation.create({...game.scenes.vault,arrivalGateId:'vault_arrival',gameState:{'game:health':3,...item.state}});
      try{
        assert.deepEqual(hudValues(game.project,vault.snapshot(),'vault'),{health:'3',keys:String(item.state['game:keys']),runes:String(item.state['game:runes'])});
        walk(vault,6);const result=vault.snapshot();
        assert.equal(result.status.mode,'play');assert.equal(result.status.message,item.message);
        assert.equal(result.logic.variables['game:keys'],item.state['game:keys']);
        assert.equal(result.logic.variables['game:runes'],item.state['game:runes']);
        assert.deepEqual(hudValues(game.project,result,'vault'),{health:'3',keys:String(item.state['game:keys']),runes:String(item.state['game:runes'])});
      }finally{vault.dispose();}
    }
  }finally{game.sim.dispose();}
});

test('generic health reaches zero and ends the run after repeated hazard contact',()=>{
  const game=open();
  try{
    for(let hit=0;hit<3;hit++){
      walk(game.sim,2);
      if(hit<2)walk(game.sim,-2);
    }
    const result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:health'],0);
    assert.equal(result.status.mode,'lost');assert.equal(result.status.message,'체력이 모두 소진되었습니다.');
    assert.deepEqual(game.project,game.original);
  }finally{game.sim.dispose();}
});

test('generic healing pickup does not exceed maximum health when reached at full health',()=>{
  const game=open();
  try{
    walk(game.sim,0,3);walk(game.sim,4,3);walk(game.sim,4,0);
    const result=game.sim.snapshot();
    assert.equal(result.logic.variables['game:health'],3);
    assert.ok(result.hidden.includes('medkit'));
    assert.deepEqual(game.project,game.original);
  }finally{game.sim.dispose();}
});
