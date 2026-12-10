'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/value_types','scene/components','scene/runtime_programs','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');
const gameUILayout=require('../web/game-ui/layout.js');

function open(){
  const source=fs.readFileSync(path.join(__dirname,'../examples/Generic-Health-Inventory.vibereal.json'),'utf8');
  const project=JSON.parse(source),original=structuredClone(project);
  assert.equal(project.version,13);assert.equal(project.levels.length,2);
  gameUILayout.validateUI(project.ui,{});
  assert.deepEqual(project.ui.screens.map(screen=>({id:screen.id,role:screen.role,levels:screen.levels,modal:screen.modal})),[
    {id:'hud',role:'hud',levels:['main','vault'],modal:false}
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
  return {project,original,scenes,scene:scenes.main,sim:VibeSimulation.create(scenes.main)};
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
  const game=open();
  let vault;
  try{
    assert.deepEqual(hudValues(game.project,game.sim.snapshot(),'main'),{health:'3',keys:'0',runes:'0'});
    assert.equal(journalText(game.project,game.sim.snapshot(),'main'),'가시밭을 건너 열쇠와 룬을 찾으세요');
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
    assert.deepEqual(result.logic.variables['game:questLog'],['가시밭을 건너 열쇠와 룬을 찾으세요','치료제 확보: 체력을 회복했습니다.','열쇠 획득: 금고 문을 여세요.']);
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
    vault=VibeSimulation.create({...game.scenes.vault,arrivalGateId:'vault_arrival',gameState});
    assert.deepEqual(hudValues(game.project,vault.snapshot(),'vault'),{health:'3',keys:'1',runes:'1'});
    assert.equal(vault.snapshot().logic.variables['game:questLog'].at(-1),'금고 도착: 열쇠와 룬으로 문을 여세요.');
    assert.equal(journalText(game.project,vault.snapshot(),'vault'),vault.snapshot().logic.variables['game:questLog'].join('\n'));
    assert.equal(vault.snapshot().logic.variables['game:health'],3,'the second level starts with the first level health total');
    assert.equal(vault.snapshot().logic.variables['game:keys'],1,'the second level starts with the first level inventory');
    assert.equal(vault.snapshot().logic.variables['game:runes'],1,'the second inventory type also carries into the second level');
    walk(vault,2);assert.equal(vault.snapshot().logic.variables['game:health'],2);
    assert.deepEqual(hudValues(game.project,vault.snapshot(),'vault'),{health:'2',keys:'1',runes:'1'});
    walk(vault,6);result=vault.snapshot();
    assert.equal(result.logic.variables['game:health'],2,'damage taken in the vault shares the health total from level one');
    assert.equal(result.logic.variables['game:keys'],0,'opening the vault consumes the key');
    assert.equal(result.logic.variables['game:runes'],0,'opening the vault consumes the rune');
    assert.equal(result.status.mode,'won');assert.equal(result.status.message,'열쇠와 룬을 사용해 금고를 열었습니다.');
    assert.deepEqual(hudValues(game.project,result,'vault'),{health:'2',keys:'0',runes:'0'});
    assert.equal(result.logic.variables['game:questLog'].at(-1),'임무 완료: 금고를 열었습니다.');
    assert.equal(journalText(game.project,result,'vault'),result.logic.variables['game:questLog'].join('\n'));
    assert.deepEqual(game.project,game.original,'playing the recipe must not change authored project data');
  }finally{vault?.dispose();game.sim.dispose();}
});

test('the second-level vault remains locked when entered without the first-level key',()=>{
  const game=open(),vault=VibeSimulation.create(game.scenes.vault);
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
      {state:{'game:keys':1,'game:runes':0},message:'금고가 잠겨 있습니다. 첫 레벨에서 룬을 가져오세요.'},
      {state:{'game:keys':0,'game:runes':1},message:'금고가 잠겨 있습니다. 첫 레벨에서 열쇠를 가져오세요.'}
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
