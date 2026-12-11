const test=require('node:test');
const assert=require('node:assert/strict');
global.window=global;global.THREE=require('../web/vendor/three.min.js');global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/behavior','runtime/simulation','commands'])require('../web/'+name+'.js');

const variable=(id,type='number',initial=0,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const rule=(id,event,actions,extra={})=>({id,name:id,event,conditions:[],actions,once:false,...extra});
const ref=variable=>({kind:'variable',variable});
const event=field=>({kind:'event',field});
const op=(op,...args)=>({kind:'operation',op,args});
const literal=value=>({kind:'literal',value});
const set=(id,value)=>({type:'set',variable:'level:'+id,value});
const scene=(variables=[],rules=[],signals=[])=>({version:6,name:'수식 실험',theme:'grove',goal:0,speed:4,
  objects:[{id:'hero',name:'주인공',type:'entity',x:0,y:0,z:0,scale:1,components:{render:{shape:'player'},controller:{speed:4,jump:7.35}}}],
  rules:{mode:'custom',seconds:60},logic:{version:2,variables,signals,rules}});
const valid=s=>VibeEngine.validate(s);
const simulate=s=>VibeSimulation.create(valid(s));
const values=s=>simulate(s).snapshot().logic.variables;

test('logic 2 promotes to scene 6, preserves AST and does not demote later edits',()=>{
  const s=scene([variable('x')],[rule('copy',{type:'start'},[set('x',op('add',literal(2),3))])]);
  const copy=structuredClone(s);copy.version=1;
  assert.deepEqual(valid(copy),s);assert.deepEqual(valid(JSON.parse(JSON.stringify(s))),s);
  const empty=scene();empty.logic={version:1,variables:[],rules:[]};
  assert.equal(valid(empty).version,6);
  assert.equal(VibeCommands.plan('레벨 숫자 변수 score를 0으로 만들어 줘',empty).scene.version,6);
  const old=structuredClone(s);old.version=5;old.logic={version:1,variables:[variable('x')],rules:[rule('old',{type:'start'},[set('x',3)])]};
  assert.equal(valid(old).version,5);assert.equal(values(old)['level:x'],3);
  for(const mutation of [s=>s.logic.signals=[],s=>s.logic.rules[0].actions[0].value=literal(3),s=>s.logic.rules[0].actions=[{type:'emit',name:'legacy',payload:1}]]){
    const malformed=structuredClone(old);mutation(malformed);assert.throws(()=>valid(malformed));
  }
});

test('typed variable expressions compare, copy and read earlier actions in order',()=>{
  const s=scene([variable('health','number',12),variable('limit','number',10),variable('copy'),variable('ready','boolean',false),variable('title','string','')],[
    rule('compute',{type:'start'},[set('copy',ref('level:health')),set('health',op('subtract',ref('level:health'),2)),
      set('copy',op('clamp',op('multiply',ref('level:health'),3),0,20)),
      set('ready',op('and',op('gte',ref('level:copy'),ref('level:limit')),op('not',false))),set('title',op('concat','상태: ',literal('준비')))],
      {conditions:[{variable:'level:health',op:'gt',value:ref('level:limit')}]}),
    rule('blocked',{type:'start'},[set('copy',99)],{conditions:[{variable:'level:health',op:'lt',value:ref('level:limit')}]})]);
  assert.deepEqual({...values(s)},{'level:health':10,'level:limit':10,'level:copy':20,'level:ready':true,'level:title':'상태: 준비'});
});

test('enum comparisons reject invalid direct constants but allow dynamic strings without allowing invalid assignments',()=>{
  const compared=value=>scene([variable('state','string','closed',{options:['closed','open']}),variable('text','string','wrong'),variable('matched')],[
    rule('compare',{type:'start'},[set('matched',1)],{conditions:[{variable:'level:state',op:'eq',value}]})]);
  for(const value of ['wrong',literal('wrong')])assert.throws(()=>valid(compared(value)),/허용되지 않은 상태/);
  for(const value of ['closed',literal('closed')])assert.equal(values(compared(value))['level:matched'],1);
  const legacy=compared('wrong');legacy.version=5;legacy.logic.version=1;delete legacy.logic.signals;
  assert.throws(()=>valid(legacy),/허용되지 않은 상태/);
  for(const value of [ref('level:text'),op('concat','wr','ong')]){
    const s=compared(value);assert.doesNotThrow(()=>valid(s));
    assert.equal(values(s)['level:matched'],0); // closed === wrong is a valid, false comparison.
    s.logic.rules[0].conditions[0].op='ne';assert.equal(values(s)['level:matched'],1);
    s.logic.rules=[rule('assign',{type:'start'},[set('state',value)])];
    assert.doesNotThrow(()=>valid(s));assert.throws(()=>simulate(s),/규칙 assign:.*허용되지 않은 상태/);
  }
});

test('hypot is a behavior16 operation and evaluates stable two-dimensional lengths',()=>{
  const source=scene([variable('distance')],[rule('length',{type:'start'},[set('distance',op('hypot',3,4))])]);
  source.version=12;source.logic.version=16;source.logic.signals=[];source.logic.functions=[];source.logic.stateMachines=[];
  const accepted=VibeEngine.validate(source,[],{projectVersion:13,prefabs:[]}),sim=VibeSimulation.create(accepted);
  try{assert.equal(sim.snapshot().logic.variables['level:distance'],5);}finally{sim.dispose();}
  const old=structuredClone(source);old.logic.version=15;
  assert.throws(()=>VibeEngine.validate(old,[],{projectVersion:13,prefabs:[]}),/행동 형식 16/);
});

test('scalar operations use typed finite values and codepoint strings',()=>{
  const cases=[['add',[3,2],5],['subtract',[3,2],1],['multiply',[3,2],6],['divide',[3,2],1.5],['modulo',[-7,3],-1],
    ['min',[3,2],2],['max',[3,2],3],['negate',[-3],3],['abs',[-3],3],['clamp',[9,2,4],4],
    ['not',[false],true],['and',[true,false],false],['or',[false,true],true],['eq',['a','a'],true],['ne',[true,false],true],
    ['lt',[2,3],true],['lte',[2,2],true],['gt',[3,2],true],['gte',[2,2],true],['concat',['😀'.repeat(80),'가'.repeat(80)],'😀'.repeat(80)+'가'.repeat(80)]];
  for(const [name,args,expected] of cases){const initial={number:0,boolean:false,string:''}[typeof expected];
    const result=values(scene([variable('x',typeof expected,initial)],[rule(name,{type:'start'},[set('x',op(name,...args))])]))['level:x'];
    assert.equal(result,expected,name);
  }
});

test('raycast authoring is gated to behavior nine and requires a physical actor origin',()=>{
  const expression=op('raycast',{kind:'actor',actor:'hero'},1,0,0,12);
  const source=scene([variable('hit','actor',null)],[rule('scan',{type:'start'},[set('hit',expression)])]);
  source.version=13;source.logic.version=9;source.logic.functions=[];source.logic.stateMachines=[];
  const validateSource=value=>VibeEngine.validate(value,[],{projectVersion:13,prefabs:[]});
  assert.doesNotThrow(()=>validateSource(source));
  const old=structuredClone(source);old.logic.version=8;delete old.logic.stateMachines;
  assert.throws(()=>validateSource(old),/행동 형식 9/);
  const withoutBody=structuredClone(source);withoutBody.objects.push({id:'marker',name:'표식',type:'entity',x:2,y:0,z:0,scale:1,components:{}});
  withoutBody.logic.rules[0].actions[0].value=op('raycast',{kind:'actor',actor:'marker'},1,0,0,12);
  assert.throws(()=>validateSource(withoutBody),/물리 본체/);
  const wrongCount=structuredClone(source);wrongCount.logic.rules[0].actions[0].value=op('raycast',{kind:'actor',actor:'hero'},1,0,0);
  assert.throws(()=>validateSource(wrongCount),/원점 액터, 방향 XYZ, 거리/);
});

test('shape overlap authoring promotes to behavior ten and requires two physical actors',()=>{
  const expression=op('overlaps',{kind:'actor',actor:'hero'},{kind:'actor',actor:'crate'});
  const source=scene([variable('touching','boolean',false)],[rule('check',{type:'start'},[set('touching',expression)])]);
  source.version=13;source.logic.version=10;source.logic.functions=[];source.logic.stateMachines=[];
  source.objects.push({id:'crate',name:'상자',type:'entity',x:0,y:0,z:0,scale:1,components:{collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]}}});
  const validateSource=(value,projectVersion=13)=>VibeEngine.validate(value,[],{projectVersion,prefabs:[]});
  assert.doesNotThrow(()=>validateSource(source));
  assert.equal(VibeSimulation.create(validateSource(source)).snapshot().logic.variables['level:touching'],true);
  assert.throws(()=>validateSource(source,12),/행동 10.*프로젝트 형식 13/);
  const old=structuredClone(source);old.logic.version=9;
  assert.throws(()=>validateSource(old),/행동 형식 10/);
  const withoutBody=structuredClone(source);withoutBody.objects[1].components={};
  withoutBody.logic.rules[0].actions[0].value=op('overlaps',{kind:'actor',actor:'hero'},{kind:'actor',actor:'crate'});
  assert.throws(()=>validateSource(withoutBody),/물리 본체/);
  const wrongCount=structuredClone(source);wrongCount.logic.rules[0].actions[0].value=op('overlaps',{kind:'actor',actor:'hero'});
  assert.throws(()=>validateSource(wrongCount),/두 액터/);
});

test('change old/new and signal payload capture enqueue time while variable refs stay live',()=>{
  const s=scene([variable('source'),variable('oldTotal'),variable('newTotal'),variable('received'),variable('seen'),variable('meta','string','')],[
    rule('begin',{type:'start'},[set('source',1),set('source',2),{type:'emit',name:'damage',payload:ref('level:source')},set('source',3),set('source',3)]),
    rule('changed',{type:'change',variable:'level:source'},[
      {type:'add',variable:'level:oldTotal',value:event('old')},{type:'add',variable:'level:newTotal',value:event('new')},
      set('meta',op('concat',op('concat',event('type'),':'),event('variable')))]),
    rule('received',{type:'signal',name:'damage'},[set('received',event('payload')),set('seen',ref('level:source')),
      set('meta',op('concat',event('type'),op('concat',':',event('name'))))])
  ],[{name:'damage',type:'number'}]);
  const source=JSON.stringify(s),state=simulate(s).snapshot().logic;
  assert.equal(state.variables['level:oldTotal'],3);assert.equal(state.variables['level:newTotal'],6);
  assert.equal(state.variables['level:received'],2);assert.equal(state.variables['level:seen'],3);
  assert.equal(state.variables['level:meta'],'change:level:source'); // The final change was queued after the signal.
  assert.deepEqual(Object.keys(state).sort(),['collision','once','transforms','variables','visible']);
  assert.equal(JSON.stringify(s),source);
});

test('schema rejects invalid expressions, signal declarations and event contexts before play',()=>{
  const base=scene([variable('x')],[rule('begin',{type:'start'},[set('x',3)])]);
  const invalid=[null,[],{},literal(null),{kind:'literal',value:1,extra:true},ref('level:missing'),event('old'),event('payload'),
    op('future',1),op('add',1),op('add',true,1),op('eq',1,'1'),op(['add'],1,2),op('add',Infinity,2),literal('😀'.repeat(161)),
    {kind:'Variable',variable:'level:x'},{kind:'variable',variable:'level:x',value:0}];
  for(const value of invalid){const s=structuredClone(base);s.logic.rules[0].actions[0].value=value;assert.throws(()=>valid(s),JSON.stringify(value));}
  const mutations=[s=>delete s.logic.signals,s=>s.logic.signals=null,s=>s.logic.signals=[{name:'a',type:'number'},{name:'a',type:'string'}],
    s=>s.logic.signals=[{name:'a',type:'object'}],s=>s.logic.signals=Array.from({length:33},(_,i)=>({name:String(i),type:'number'})),
    s=>s.logic.rules[0].actions=[{type:'emit',name:'undeclared',payload:1}],
    s=>{s.logic.signals=[{name:'a',type:'number'}];s.logic.rules[0].actions=[{type:'emit',name:'a'}];},
    s=>{s.logic.signals=[{name:'a',type:'number'}];s.logic.rules[0].actions=[{type:'emit',name:'a',payload:false}];},
    s=>s.logic.rules[0].event.type=['start'],s=>s.logic.rules[0].actions[0].type=['set']];
  for(const mutate of mutations){const s=structuredClone(base);mutate(s);assert.throws(()=>valid(s));}
  const metadata=scene([variable('text','string','')],[rule('meta',{type:'start'},[set('text',event('type'))])]);
  assert.equal(values(metadata)['level:text'],'start');
});

test('expression depth 8 and node 64 boundaries include primitive leaves',()=>{
  const withExpr=value=>scene([variable('x')],[rule('limit',{type:'start'},[set('x',value)])]);
  let deep=1;for(let i=0;i<7;i++)deep=op('negate',deep);assert.equal(values(withExpr(deep))['level:x'],-1);
  assert.throws(()=>valid(withExpr(op('negate',deep))),/깊이.*8/);
  function tree(depth){return depth?op('add',tree(depth-1),tree(depth-1)):1;}
  const sixtyThree=tree(5),sixtyFour=op('abs',sixtyThree);assert.equal(values(withExpr(sixtyFour))['level:x'],32);
  assert.throws(()=>valid(withExpr(op('negate',sixtyFour))),/노드.*64/);
});

test('runtime errors identify the rule and never change authored data',()=>{
  for(const expression of [op('divide',1,0),op('modulo',1,0),op('multiply',1e6,2),op('clamp',1,3,2)]){
    const s=scene([variable('x')],[rule('bad-rule',{type:'start'},[set('x',expression)])]),original=JSON.stringify(s);
    assert.doesNotThrow(()=>valid(s));assert.throws(()=>simulate(s),/규칙 bad-rule:/);assert.equal(JSON.stringify(s),original);
  }
  const s=scene([variable('x','string','closed',{options:['closed','open']}),variable('source','string','invalid')],[rule('state',{type:'start'},[set('x',ref('level:source'))])]);
  assert.doesNotThrow(()=>valid(s));assert.throws(()=>simulate(s),/규칙 state:.*허용되지 않은 상태/);
  s.logic.rules[0].actions[0].value=literal('invalid');assert.throws(()=>valid(s),/허용되지 않은 상태/);
  const strings=scene([variable('x','string','')],[rule('length',{type:'start'},[set('x',op('concat','가'.repeat(160),'😀'))])]);
  assert.throws(()=>simulate(strings),/규칙 length:.*160/);
});

test('boolean and condition short-circuit skip invalid runtime computations',()=>{
  const boom=op('eq',op('divide',1,0),0);
  const s=scene([variable('ready','boolean',false),variable('x')],[
    rule('short',{type:'start'},[set('ready',op('and',false,boom)),set('ready',op('or',true,boom))]),
    rule('condition',{type:'start'},[set('x',9)],{conditions:[{variable:'level:x',op:'eq',value:1},{variable:'level:x',op:'eq',value:op('divide',1,0)}]})]);
  assert.equal(values(s)['level:ready'],true);assert.equal(values(s)['level:x'],0);
});

test('evaluated expression nodes consume the 2048 budget while legacy scalar costs stay unchanged',()=>{
  const make=version=>{const s=scene([variable('x')],[rule('busy',{type:'start'},Array.from({length:32},()=>set('x',1)))]);
    s.logic.rules=Array.from({length:32},(_,i)=>({...structuredClone(s.logic.rules[0]),id:'busy'+i}));
    s.logic.version=version;if(version===1)delete s.logic.signals;return s;};
  assert.equal(values(make(1))['level:x'],1);assert.throws(()=>simulate(make(2)),/2,048/);
});

test('event source and typed payloads use the actual trigger and FIFO runtime path',()=>{
  const s=scene([variable('source','string',''),variable('bool','boolean',false),variable('text','string','')],[
    rule('entered',{type:'enter',source:'sensor'},[set('source',event('source')),{type:'emit',name:'ready',payload:true},{type:'emit',name:'label',payload:op('concat','from ',event('source'))}]),
    rule('bool',{type:'signal',name:'ready'},[set('bool',event('payload'))]),rule('text',{type:'signal',name:'label'},[set('text',event('payload'))])
  ],[{name:'ready',type:'boolean'},{name:'label',type:'string'}]);
  s.objects.push({id:'sensor',name:'감지',type:'entity',x:0,y:0,z:0,scale:1,components:{trigger:{shape:'box',size:[2,2,2],offset:[0,1,0]}}});
  const runtime=simulate(s);runtime.advance(.02);const vars=runtime.snapshot().logic.variables;
  assert.equal(vars['level:source'],'sensor');assert.equal(vars['level:bool'],true);assert.equal(vars['level:text'],'from sensor');
});

test('revisit restores scalar state and once without replaying event payloads; restart starts fresh',()=>{
  const s=scene([variable('visits'),variable('received'),variable('shared','number',0,{scope:'game'})],[
    rule('visit',{type:'start'},[{type:'add',variable:'level:visits',value:1}]),
    rule('send-once',{type:'start'},[{type:'emit',name:'number',payload:4}],{once:true}),
    rule('receive',{type:'signal',name:'number'},[{type:'add',variable:'level:received',value:event('payload')},{type:'set',variable:'game:shared',value:event('payload')}])
  ],[{name:'number',type:'number'}]);
  const first=simulate(s).snapshot().logic;
  const next=VibeSimulation.create({...valid(s),visit:{logic:first},gameState:{'game:shared':9}}).snapshot().logic;
  assert.equal(next.variables['level:visits'],2);assert.equal(next.variables['level:received'],4);assert.equal(next.variables['game:shared'],9);
  assert.equal(simulate(s).snapshot().logic.variables['level:visits'],1);
});

test('Expression Lab example plays both levels and preserves captured signals on revisit',()=>{
  const fs=require('node:fs'),path=require('node:path');
  const text=fs.readFileSync(path.join(__dirname,'../examples/Expression-Lab.vibereal.json'),'utf8');
  const project=JSON.parse(text),lab=project.levels[0].scene,report=project.levels[1].scene;
  const first=simulate(lab);first.input({keys:['KeyE'],jump:0,interact:1});first.advance(.02);
  let frame=first.snapshot(),v=frame.logic.variables;
  assert.equal(v['level:health'],8);assert.equal(v['level:healthCopy'],8);assert.equal(v['level:sample'],2);
  assert.equal(v['level:sourceAfterEmit'],99);assert.equal(v['level:lastOld'],10);assert.equal(v['level:lastNew'],8);
  assert.equal(v['level:signalCount'],2);assert.equal(v['game:lastDamage'],2);assert.equal(v['entity:console:phase'],'open');
  assert.equal(frame.logic.collision.door,false);assert.deepEqual(frame.logic.transforms.door.rotation,[0,90,0]);
  first.input({keys:['KeyE'],jump:0,interact:2});first.advance(.02);frame=first.snapshot();
  assert.deepEqual(frame.portal,{levelId:'report'});const visit=frame.visit;
  const games=frame=>Object.fromEntries(Object.entries(frame.logic.variables).filter(([id])=>id.startsWith('game:')));
  const second=VibeSimulation.create({...valid(report),arrivalGateId:'',gameState:games(frame)});
  assert.equal(second.snapshot().logic.variables['level:received'],2);
  second.input({keys:['KeyE'],jump:0,interact:1});second.advance(.02);frame=second.snapshot();assert.deepEqual(frame.portal,{levelId:'lab'});
  const returned=VibeSimulation.create({...valid(lab),arrivalGateId:'',visit,gameState:games(frame)}).snapshot();
  assert.equal(returned.logic.variables['level:visits'],2);assert.equal(returned.logic.variables['game:trips'],2);
  assert.equal(returned.logic.variables['level:signalCount'],2);assert.equal(returned.logic.variables['level:sample'],2);
  assert.equal(simulate(lab).snapshot().logic.variables['level:health'],10);
  assert.deepEqual(JSON.parse(text),project);
});
