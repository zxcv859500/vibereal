'use strict';
const test=require('node:test'),assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');
const gameUIRuntime=require('../web/game-ui/runtime.js');

function open(name,{deferStart=false}={}){
  const file=path.join(__dirname,'../examples/Generic-'+name+'.vibereal.json');
  const source=fs.readFileSync(file,'utf8'),project=JSON.parse(source),original=structuredClone(project);
  assert.equal(project.version,['Survive','Checkpoint-Survive'].includes(name)?13:9);assert.equal(project.levels.length,1);
  const scene=VibeEngine.validate(project.levels[0].scene,project.projectFunctions,{projectVersion:project.version});
  assert.equal(scene.rules.mode,'custom');
  assert.ok(scene.objects.some(object=>object.id==='hero'&&object.components?.controller));
  return {project,original,scene,sim:VibeSimulation.create(scene,[],[],undefined,{deferStart})};
}
function pose(sim,id='hero'){return sim.snapshot().poses.find(object=>object.id===id);}
function frames(sim,count){for(let i=0;i<count;i++)sim.advance(1/60);}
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

test('generic collect recipe increments score, hides each item, blocks early exit and wins at the goal',()=>{
  const {project,original,scene,sim}=open('Collect');
  try{
    walk(sim,9);assert.equal(sim.snapshot().status.mode,'play');
    assert.equal(sim.snapshot().status.message,'관문을 열려면 수정 세 개가 필요합니다.');
    for(const [index,id] of ['crystal_a','crystal_b','crystal_c'].entries()){
      walk(sim,2+2*index);const frame=sim.snapshot();
      assert.equal(frame.logic.variables['level:score'],index+1);
      assert.ok(frame.hidden.includes(id));assert.equal(frame.status.message,`수정 ${index+1}/3`);
    }
    walk(sim,9);assert.equal(sim.snapshot().status.mode,'won');
    assert.equal(sim.snapshot().status.message,'수정 세 개를 모아 탈출했습니다!');
    frames(sim,60);assert.equal(sim.snapshot().status.mode,'won');
    assert.deepEqual(project,original,'playing the recipe must not change authored project data');
  }finally{sim.dispose();}
});

test('generic race recipe wins at the exit and loses when its behavior timer expires',()=>{
  const finish=open('Race');
  try{
    walk(finish.sim,10);assert.equal(finish.sim.snapshot().status.mode,'won');
    assert.ok(finish.sim.snapshot().logic.variables['level:elapsed']<30);
  }finally{finish.sim.dispose();}
  const timeout=open('Race');
  try{
    frames(timeout.sim,31*60);const result=timeout.sim.snapshot();
    assert.equal(result.status.mode,'lost');assert.equal(result.status.message,'시간이 끝났습니다. 다시 도전하세요.');
    assert.equal(result.logic.variables['level:elapsed'],30);
    assert.deepEqual(timeout.project,timeout.original);
  }finally{timeout.sim.dispose();}
});

test('generic survival pursuit matches the built-in survive preset speed and diagonal path',()=>{
  const pursuit=open('Survive');
  const generic={...structuredClone(pursuit.scene),objects:pursuit.scene.objects.map(object=>object.id==='hazard'?{...object,z:4}:object)};
  const builtin=structuredClone(generic);
  builtin.version=13;builtin.rules={mode:'survive',seconds:20,presetVersion:1};delete builtin.logic;
  builtin.objects=builtin.objects.map(object=>{
    if(object.id!=='hazard')return object;
    const {components,...hazard}=object;return {...hazard,type:'hazard'};
  });
  builtin.objects.push({id:'gate',type:'gate',name:'먼 관문',x:20,y:0,z:20,scale:1});
  const genericScene=VibeEngine.validate(generic,pursuit.project.projectFunctions,{projectVersion:13});
  const builtinScene=VibeEngine.validate(builtin,[],{projectVersion:13});
  const genericSim=VibeSimulation.create(genericScene),builtinSim=VibeSimulation.create(builtinScene);
  try{
    const before=pose(genericSim,'hazard').p;
    assert.deepEqual(pose(builtinSim,'hazard').p,before);
    frames(genericSim,60);frames(builtinSim,60);
    const actual=pose(genericSim,'hazard').p,expected=pose(builtinSim,'hazard').p;
    assert.ok(Math.abs(Math.hypot(actual[0]-before[0],actual[2]-before[2])-1.932)<1e-9);
    assert.ok(Math.hypot(actual[0]-expected[0],actual[2]-expected[2])<1e-9,'stationary-target pursuit positions must match');
    assert.ok(actual[0]<before[0]&&actual[2]<before[2],'the pursuit must follow a diagonal path');
    for(let i=0;i<60;i++){
      genericSim.input({keys:['KeyA','KeyW'],jump:0,paused:false});builtinSim.input({keys:['KeyA','KeyW'],jump:0,paused:false});
      genericSim.advance(1/60);builtinSim.advance(1/60);
    }
    const movingGeneric=pose(genericSim,'hazard').p,movingBuiltin=pose(builtinSim,'hazard').p;
    assert.ok(Math.hypot(movingGeneric[0]-movingBuiltin[0],movingGeneric[2]-movingBuiltin[2])<1.932/120+1e-9,'moving-target phase drift must remain within one 120Hz pursuit step');
  }finally{genericSim.dispose();builtinSim.dispose();pursuit.sim.dispose();}
});

test('generic checkpoint survival uses the latest of two sequential respawn points',()=>{
  const checkpoint=open('Checkpoint-Survive');
  try{
    const sim=checkpoint.sim;
    let frame=sim.snapshot();
    assert.equal(frame.logic.variables['level:checkpoint_index'],0);
    const moveToCheckpoint=(targetX,targetIndex)=>{
      for(let i=0;i<600;i++){
        frame=sim.snapshot();
        if(frame.logic.variables['level:checkpoint_index']===targetIndex)return pose(sim).p.slice();
        const [x,,z]=pose(sim).p,dx=targetX-x,dz=-z,right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
        const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
        sim.input({keys,jump:0,paused:false});sim.advance(1/60);frame=sim.snapshot();
        if(frame.logic.variables['level:checkpoint_index']===targetIndex)return pose(sim).p.slice();
      }
      assert.fail('checkpoint '+targetIndex+' was not activated at '+targetX);
    };
    const firstAnchor=moveToCheckpoint(3,1);
    assert.equal(frame.logic.variables['level:checkpoint_label'],'체크포인트 1: 활성');
    sim.input({keys:[],jump:0,paused:false});
    let elapsedBeforeContact=frame.logic.variables['level:elapsed'];
    for(let i=0;i<900&&frame.logic.variables['level:deaths']<1;i++){
      elapsedBeforeContact=frame.logic.variables['level:elapsed'];sim.advance(1/60);frame=sim.snapshot();
    }
    assert.equal(frame.logic.variables['level:deaths'],1,'first contact should count one respawn');
    const firstRespawn=pose(sim).p;
    assert.ok(Math.hypot(...firstRespawn.map((value,index)=>value-firstAnchor[index]))<4.2/120+1e-6,'first contact must return to checkpoint 1');
    assert.equal(firstRespawn[1],0);
    assert.equal(frame.logic.variables['level:checkpoint_index'],1);
    assert.equal(frame.logic.variables['level:checkpoint_label'],'체크포인트 1: 활성');
    assert.ok(frame.logic.variables['level:elapsed']>=elapsedBeforeContact,'time must continue across the first respawn');
    assert.equal(frame.status.mode,'play');
    const secondAnchor=moveToCheckpoint(6,2);
    assert.equal(frame.logic.variables['level:checkpoint_label'],'체크포인트 2: 활성');
    sim.input({keys:[],jump:0,paused:false});
    const elapsedBeforeSecondContact=frame.logic.variables['level:elapsed'];
    for(let i=0;i<900&&frame.logic.variables['level:deaths']<2;i++){sim.advance(1/60);frame=sim.snapshot();}
    assert.equal(frame.logic.variables['level:deaths'],2,'the next contact should count a second respawn');
    const secondRespawn=pose(sim).p;
    assert.ok(Math.hypot(...secondRespawn.map((value,index)=>value-secondAnchor[index]))<4.2/120+1e-6,'second contact must return to checkpoint 2');
    assert.ok(secondRespawn[1]>=0&&secondRespawn[1]<0.01,'checkpoint 2 should preserve a grounded position');
    assert.equal(frame.logic.variables['level:checkpoint_index'],2);
    assert.equal(frame.logic.variables['level:checkpoint_label'],'체크포인트 2: 활성');
    assert.ok(frame.logic.variables['level:elapsed']>=elapsedBeforeSecondContact,'time must continue across the second respawn');
    assert.equal(frame.status.mode,'play');
    walk(sim,3);
    assert.equal(sim.snapshot().logic.variables['level:checkpoint_index'],2,'returning to checkpoint 1 must not downgrade active progress');
    sim.input({keys:[],jump:0,paused:false});
    for(let i=0;i<900&&sim.snapshot().logic.variables['level:deaths']<3;i++)sim.advance(1/60);
    frame=sim.snapshot();
    assert.equal(frame.logic.variables['level:deaths'],3,'later contact should still respawn');
    const laterRespawn=pose(sim).p;
    assert.ok(Math.hypot(...laterRespawn.map((value,index)=>value-secondAnchor[index]))<4.2/120+1e-6,'re-entering checkpoint 1 must not replace the newer respawn point');
    assert.equal(frame.logic.variables['level:checkpoint_index'],2);
    assert.deepEqual(checkpoint.project,checkpoint.original,'playing the recipe must not change authored project data');
  }finally{checkpoint.sim.dispose();}
});

test('generic checkpoint survival reports and uses the default start before checkpoint activation',()=>{
  const checkpoint=open('Checkpoint-Survive');
  try{
    const start=pose(checkpoint.sim).p.slice();let frame=checkpoint.sim.snapshot();
    assert.equal(frame.logic.variables['level:checkpoint_active'],false);
    for(let i=0;i<1200&&frame.logic.variables['level:deaths']<1;i++){
      checkpoint.sim.advance(1/60);frame=checkpoint.sim.snapshot();
    }
    assert.equal(frame.logic.variables['level:deaths'],1,'the hazard should contact the stationary player before the checkpoint');
    assert.ok(Math.hypot(...pose(checkpoint.sim).p.map((value,index)=>value-start[index]))<4.2/120+1e-6,'pre-checkpoint contact must return to the default start');
    assert.equal(frame.logic.variables['level:checkpoint_active'],false);
    assert.equal(frame.status.message,'추적 가시에 닿았습니다. 진행을 유지하며 다시 시작합니다.');
    assert.equal(frame.status.mode,'play');
  }finally{checkpoint.sim.dispose();}
});

test('generic checkpoint survival HUD shows the latest checkpoint and preserves it across respawns',()=>{
  const checkpoint=open('Checkpoint-Survive',{deferStart:true});
  const ui=gameUIRuntime.create({ui:checkpoint.project.ui,imageSizes:{},levelId:'main',visitEpoch:'checkpoint-hud',resourceRevision:1},checkpoint.sim);
  const hud=()=>ui.snapshot(1280,720,1).ui.projections[0];
  const node=(projection,id)=>projection.nodes.find(item=>item.id===id);
  const moveToCheckpoint=(targetX,targetIndex)=>{
    let frame=checkpoint.sim.snapshot();
    for(let i=0;i<600&&frame.logic.variables['level:checkpoint_index']!==targetIndex;i++){
      const [x,,z]=pose(checkpoint.sim).p,dx=targetX-x,dz=-z,right=dx*Math.cos(.34)-dz*Math.sin(.34),forward=-dx*Math.sin(.34)-dz*Math.cos(.34);
      const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
      ui.input({keys,jump:0,interact:0,paused:false});ui.advance(1/60);frame=checkpoint.sim.snapshot();
    }
    assert.equal(frame.logic.variables['level:checkpoint_index'],targetIndex,'expected checkpoint activation');
  };
  try{
    let projection=hud();
    assert.equal(node(projection,'elapsed_value').resolvedText,'0');
    assert.equal(node(projection,'deaths_value').resolvedText,'0');
    assert.equal(node(projection,'checkpoint_status').resolvedText,'체크포인트: 미활성');
    moveToCheckpoint(3,1);
    projection=hud();assert.equal(node(projection,'checkpoint_status').resolvedText,'체크포인트 1: 활성');
    ui.input({keys:[],jump:0,interact:0,paused:false});
    let frame=checkpoint.sim.snapshot();
    for(let i=0;i<900&&frame.logic.variables['level:deaths']<1;i++){ui.advance(1/60);frame=checkpoint.sim.snapshot();}
    projection=hud();
    assert.equal(node(projection,'deaths_value').resolvedText,'1');
    const elapsedAfterFirst=Number(node(projection,'elapsed_value').resolvedText);
    assert.ok(elapsedAfterFirst>0,'the HUD must show elapsed survival seconds');
    assert.equal(node(projection,'checkpoint_status').resolvedText,'체크포인트 1: 활성');
    moveToCheckpoint(6,2);
    projection=hud();assert.equal(node(projection,'checkpoint_status').resolvedText,'체크포인트 2: 활성');
    ui.input({keys:[],jump:0,interact:0,paused:false});frame=checkpoint.sim.snapshot();
    for(let i=0;i<900&&frame.logic.variables['level:deaths']<2;i++){ui.advance(1/60);frame=checkpoint.sim.snapshot();}
    projection=hud();
    assert.equal(node(projection,'deaths_value').resolvedText,'2');
    assert.ok(Number(node(projection,'elapsed_value').resolvedText)>=elapsedAfterFirst,'the HUD timer must continue across respawns');
    assert.equal(node(projection,'checkpoint_status').resolvedText,'체크포인트 2: 활성');
    assert.equal(checkpoint.sim.snapshot().status.mode,'play');
  }finally{ui.dispose();}
});

test('generic survival result overlay stays hidden in play and shows the actual win or loss result',()=>{
  const run = (outcome) => {
    const survival=open('Survive',{deferStart:true});
    const ui=gameUIRuntime.create({ui:survival.project.ui,imageSizes:{},levelId:'main',visitEpoch:'survival-result-'+outcome,resourceRevision:1},survival.sim);
    const projection=()=>ui.snapshot(1280,720,1).ui.projections.find(screen=>screen.screenId==='survival_result');
    const node=(screen,id)=>screen.nodes.find(item=>item.id===id);
    try {
      let screen=projection();
      assert.equal(node(screen,'result_card').visible,false,'the authored result card must start hidden');
      assert.equal(survival.sim.snapshot().status.mode,'play');
      if(outcome==='lost'){
        for(let i=0;i<600&&survival.sim.snapshot().status.mode==='play';i++)ui.advance(1/60);
        assert.equal(survival.sim.snapshot().status.mode,'lost');
        screen=projection();
        assert.equal(node(screen,'result_card').visible,true);
        assert.equal(node(screen,'result_message').resolvedText,'추적 가시에 닿았습니다. 다시 도전하세요.');
      }else{
        for(let i=0;i<20*60&&survival.sim.snapshot().status.mode==='play';i++){
          const t=i/60,angle=Math.PI+t*2*Math.PI/15,targetX=5.5*Math.cos(angle),targetZ=5.5*Math.sin(angle);
          const [x,,z]=pose(survival.sim).p,right=(targetX-x)*Math.cos(.34)-(targetZ-z)*Math.sin(.34),forward=-(targetX-x)*Math.sin(.34)-(targetZ-z)*Math.cos(.34);
          const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
          ui.input({keys,jump:0,interact:0,paused:false});ui.advance(1/60);
        }
        assert.equal(survival.sim.snapshot().status.mode,'won');
        screen=projection();
        assert.equal(node(screen,'result_card').visible,true);
        assert.equal(node(screen,'result_message').resolvedText,'20초 동안 살아남았습니다!');
      }
      assert.equal(node(screen,'result_title').visible,true);
    }finally{ui.dispose();}
  };
  run('lost');
  run('won');
});

test('generic survival recipe moves a hazard with timer and property actions, then resolves both outcomes',()=>{
  const pursuit=open('Survive');
  try{
    const start=pose(pursuit.sim,'hazard').p[0];frames(pursuit.sim,8*60);
    const result=pursuit.sim.snapshot();
    assert.ok(pose(pursuit.sim,'hazard').p[0]<start);
    assert.equal(result.status.mode,'lost');assert.equal(result.status.message,'추적 가시에 닿았습니다. 다시 도전하세요.');
    assert.equal(result.logic.variables['level:elapsed'],2);
  }finally{pursuit.sim.dispose();}
  const safe=open('Survive');
  try{
    for(let i=0;i<20*60;i++){
      const t=i/60,angle=Math.PI+t*2*Math.PI/15,targetX=5.5*Math.cos(angle),targetZ=5.5*Math.sin(angle);
      const [x,,z]=pose(safe.sim).p,right=(targetX-x)*Math.cos(.34)-(targetZ-z)*Math.sin(.34),forward=-(targetX-x)*Math.sin(.34)-(targetZ-z)*Math.cos(.34);
      const keys=[right>.07&&'KeyD',right<-.07&&'KeyA',forward>.07&&'KeyW',forward<-.07&&'KeyS'].filter(Boolean);
      safe.sim.input({keys,jump:0,paused:false});safe.sim.advance(1/60);
      if(safe.sim.snapshot().status.mode!=='play')break;
    }
    assert.equal(safe.sim.snapshot().status.mode,'won','the unmodified sample must allow the player to evade the hazard for 20 seconds');
    assert.equal(safe.sim.snapshot().logic.variables['level:elapsed'],20);
    assert.deepEqual(safe.project,safe.original);
  }finally{safe.sim.dispose();}
});
