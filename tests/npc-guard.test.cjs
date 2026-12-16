const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+name+'.js');
const item=(type,x,y,z,extra={})=>({id:type,type,x,y,z,scale:1,...extra});
const frames=(sim,count)=>{for(let i=0;i<count;i++)sim.advance(1/60);};
const pose=(sim,id)=>sim.snapshot().poses.find(value=>value.id===id);

test('NPC guard patrol senses by raycast, chases, attacks, returns out of sight, and names its transition trace',()=>{
  const guard=item('entity',0,0,0,{id:'guard',components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1.2,.5],offset:[0,.6,0]}}});
  const player=item('player',5,0,0,{components:{controller:{speed:4,jump:7.35}}});
  const wall=item('entity',4.25,0,0,{id:'wall',components:{render:{shape:'box'},collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[.25,2,2],offset:[0,1,0]}}});
  const actor=id=>({kind:'actor',actor:id}),literal=value=>({kind:'literal',value}),variable=id=>({kind:'variable',variable:id});
  const property=(id,target)=>({kind:'property',property:id,target:actor(target)}),op=(id,...args)=>({kind:'operation',op:id,args});
  const set=(variable,value)=>({type:'set',variable,value}),condition=(variable,operator,value)=>({variable,op:operator,value:literal(value)});
  const state='entity:guard:state',distance='entity:guard:distance',visible='entity:guard:visible',route='entity:guard:route';
  const xDelta=op('subtract',property('transform.world.position.x','player'),property('transform.world.position.x','guard'));
  const zDelta=op('subtract',property('transform.world.position.z','player'),property('transform.world.position.z','guard'));
  const dist=op('hypot',xDelta,zDelta);
  const rayVisible=op('eq',op('raycast',actor('guard'),op('divide',xDelta,variable(distance)),literal(0),op('divide',zDelta,variable(distance)),variable(distance)),actor('player'));
  const toPlayerX=op('subtract',property('transform.world.position.x','player'),op('multiply',op('divide',xDelta,variable(distance)),literal(1.5)));
  const toPlayerZ=op('subtract',property('transform.world.position.z','player'),op('multiply',op('divide',zDelta,variable(distance)),literal(1.5)));
  const nav=(x,z)=>({type:'navigate',target:actor('guard'),value:[literal(x),literal(0),literal(z)]});
  const variables=[
    {id:'state',name:'경비 상태',scope:'entity',owner:'guard',type:'string',initial:'patrolA',options:['patrolA','patrolB','chase','attack','return']},
    {id:'distance',name:'플레이어 거리',scope:'entity',owner:'guard',type:'number',initial:0},
    {id:'visible',name:'플레이어 시야',scope:'entity',owner:'guard',type:'boolean',initial:false},
    {id:'route',name:'경로 상태',scope:'entity',owner:'guard',type:'string',initial:'idle',options:['idle','moving','arrived','blocked','stopped','cancelled']},
    {id:'health',name:'체력',scope:'entity',owner:'player',type:'number',initial:100}
  ];
  const states=[
    {id:'patrolA',name:'순찰 A',parentId:'',onEnter:[set(route,literal('moving')),nav(-3,0)],onExit:[]},
    {id:'patrolB',name:'순찰 B',parentId:'',onEnter:[set(route,literal('moving')),nav(0,2)],onExit:[]},
    {id:'chase',name:'추적',parentId:'',onEnter:[],onExit:[]},
    {id:'attack',name:'공격',parentId:'',onEnter:[],onExit:[]},
    {id:'return',name:'복귀',parentId:'',onEnter:[set(route,literal('moving')),nav(-3,0)],onExit:[]}
  ];
  const transitions=[];let priority=100;
  for(const from of ['patrolA','patrolB'])transitions.push({id:from+'Chase',name:'감지하면 추적',from,to:'chase',priority:priority--,event:{type:'update'},conditions:[condition(visible,'eq',true),condition(distance,'lte',8)],actions:[]});
  transitions.push({id:'patrolTurnA',name:'A 지점 도착',from:'patrolA',to:'patrolB',priority:priority--,event:{type:'update'},conditions:[condition(route,'eq','arrived')],actions:[]});
  transitions.push({id:'patrolTurnB',name:'B 지점 도착',from:'patrolB',to:'patrolA',priority:priority--,event:{type:'update'},conditions:[condition(route,'eq','arrived')],actions:[]});
  transitions.push({id:'chaseAttack',name:'공격 사거리 진입',from:'chase',to:'attack',priority:priority--,event:{type:'update'},conditions:[condition(visible,'eq',true),condition(distance,'lte',1.8)],actions:[]});
  for(const from of ['chase','attack']){
    transitions.push({id:from+'Lost',name:'시야를 잃어 복귀',from,to:'return',priority:priority--,event:{type:'update'},conditions:[condition(visible,'eq',false)],actions:[]});
    transitions.push({id:from+'Leash',name:'추적 범위를 벗어나 복귀',from,to:'return',priority:priority--,event:{type:'update'},conditions:[condition(distance,'gt',12)],actions:[]});
  }
  transitions.push({id:'attackChase',name:'공격 거리 이탈',from:'attack',to:'chase',priority:priority--,event:{type:'update'},conditions:[condition(distance,'gt',1.8),condition(visible,'eq',true)],actions:[]});
  transitions.push({id:'returnPatrol',name:'복귀 완료',from:'return',to:'patrolA',priority:priority--,event:{type:'update'},conditions:[condition(route,'eq','arrived')],actions:[]});
  const logic={version:18,variables,signals:[],functions:[],rules:[
    {id:'hideWall',name:'시작 때 벽 충돌 끄기',event:{type:'start'},conditions:[],actions:[{type:'collision',target:'wall',enabled:literal(false)}],once:true},
    {id:'sense',name:'거리와 시야 계산',event:{type:'update'},conditions:[],once:false,actions:[
      set(distance,dist),
      {type:'if',condition:op('gt',variable(distance),literal(.05)),then:[set(visible,rayVisible)],else:[set(visible,literal(true))]},
      set(route,property('navigation.status','guard'))
    ]},
    {id:'follow',name:'현재 플레이어 추적',event:{type:'update'},conditions:[{variable:state,op:'eq',value:literal('chase')}],once:false,actions:[
      {type:'if',condition:op('gt',variable(distance),literal(.05)),then:[{type:'navigate',target:actor('guard'),value:[toPlayerX,literal(0),toPlayerZ]}],else:[]}
    ]},
    {id:'strike',name:'사거리 안에서 공격',event:{type:'timer',seconds:.4},conditions:[condition(state,'eq','attack'),condition(visible,'eq',true),condition(distance,'lte',1.8)],actions:[{type:'add',variable:'entity:player:health',value:literal(-10)}],once:false},
    {id:'revealWall',name:'시야 차단 시작',event:{type:'timer',seconds:3.2},conditions:[],actions:[{type:'collision',target:'wall',enabled:literal(true)}],once:true}
  ],stateMachines:[{id:'guard',name:'경비병',variable:state,initial:'patrolA',states,transitions}]};
  const level={version:12,name:'guard',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[guard,player,wall],logic};
  assert.doesNotThrow(()=>VibeComponents.logic(logic,level.objects,[],{projectVersion:34,componentTypes:[]}));
  const sim=VibeSimulation.create(level);frames(sim,45);
  assert.ok(['chase','attack'].includes(sim.snapshot().logic.variables[state]),'guard detects the player and leaves patrol');
  frames(sim,90);assert.ok(sim.snapshot().logic.variables['entity:player:health']<100,'timer attack lowers player health');
  frames(sim,180);
  const snapshot=sim.snapshot(),values=snapshot.logic.variables;
  assert.equal(values[visible],false,'the wall blocks the guard raycast');
  assert.equal(values[state],'patrolB','guard returns home and resumes the next patrol waypoint');
  assert.ok(snapshot.ruleTrace.entries.some(entry=>entry.name==='경비병 · 복귀 완료'),'return transition reason appears in diagnostics');
  assert.ok(snapshot.ruleTrace.entries.some(entry=>entry.name==='경비병 · 시야를 잃어 복귀'),'transition diagnostics show the authored reason');
  sim.dispose();
});
