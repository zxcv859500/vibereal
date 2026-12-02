const test=require('node:test');
const assert=require('node:assert/strict');
global.window=global;global.THREE=require('../web/vendor/three.min.js');global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/behavior','runtime/simulation','commands','runtime/levels'])require('../web/'+name+'.js');

const variable=(id,type='number',initial=0,extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const local=(id,type='number',initial=0)=>({id,name:id,type,initial});
const parameter=(id,type='number',extra={})=>({id,name:id,type,...extra});
const rule=(id,event,actions,extra={})=>({id,name:id,event,conditions:[],actions,once:false,...extra});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,locals,returnType,actions});
const ref=variable=>({kind:'variable',variable}),param=parameter=>({kind:'parameter',parameter});
const actor=actor=>({kind:'actor',actor}),event=field=>({kind:'event',field});
const op=(op,...args)=>({kind:'operation',op,args}),literal=value=>({kind:'literal',value});
const set=(variable,value)=>({type:'set',variable,value});
const ret=value=>({type:'return',...(value!==undefined?{value}:{})});
const branch=(condition,yes=[],no=[])=>({type:'if',condition,then:yes,else:no});
const call=(id,args={},result)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{})});
const collider={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,2,1],offset:[0,1,0]};
const trigger={shape:'box',size:[3,3,3],offset:[0,1,0]};
const entity=(id,x,components)=>({id,name:id,type:'entity',x,y:0,z:0,scale:1,components});
function scene(variables=[],rules=[],functions=[]){return {version:7,name:'함수 실험',theme:'grove',goal:0,speed:4,
  objects:[entity('hero',0,{render:{shape:'player'},controller:{speed:4,jump:7.35}}),entity('door',5,{render:{shape:'box'},collider:structuredClone(collider)}),entity('other',-5,{render:{shape:'box'},collider:structuredClone(collider)}),entity('sensor',0,{trigger:structuredClone(trigger)})],
  rules:{mode:'custom',seconds:60},logic:{version:3,variables,signals:[],functions,rules}};}
const valid=s=>VibeEngine.validate(s),simulate=s=>VibeSimulation.create(valid(s));
function run(s){const performed=[],runtime=VibeBehavior.create(valid(s),a=>performed.push(a));runtime.tick(0);return {runtime,performed,values:runtime.snapshot().variables};}

test('logic 3 promotes to scene 7 and keeps old logic 1/2 and existing version 7 intact',()=>{
  const s=scene([],[],[fn('noop',[],[ret()])]),copy=structuredClone(s);copy.version=1;
  assert.deepEqual(valid(copy),s);assert.deepEqual(valid(JSON.parse(JSON.stringify(s))),s);
  for(const version of [1,2]){
    const old=scene([variable('n')],[rule('start',{type:'start'},[set('level:n',1)])]);
    old.logic.version=version;delete old.logic.functions;if(version===1)delete old.logic.signals;
    old.version=version===1?5:6;assert.equal(valid(old).version,old.version);assert.equal(run(old).values['level:n'],1);
    old.version=7;assert.equal(valid(old).version,7);
    for(const action of [call('noop'),branch(true),{type:'visible',target:actor('door'),enabled:true},{type:'move',target:'door',value:[literal(1),0,0]},ret()]){
      const broken=structuredClone(old);broken.logic.rules[0].actions=[action];assert.throws(()=>valid(broken));
    }
    old.logic.functions=[];assert.throws(()=>valid(old));
  }
  assert.equal(VibeCommands.plan('레벨 숫자 변수 score를 0으로 만들어 줘',s).scene.version,7);
});

test('one actor function applies typed dynamic properties to different real colliders and returns a scalar',()=>{
  const configure=fn('configure',[parameter('who','actor',{requiresCollision:true}),parameter('open','boolean'),parameter('x'),parameter('label','string')],[
    {type:'move',target:param('who'),value:[param('x'),op('add',0,0),0]},
    {type:'rotate',target:param('who'),value:[0,op('multiply',90,1),0]},
    {type:'visible',target:param('who'),enabled:op('not',param('open'))},
    {type:'collision',target:param('who'),enabled:op('not',param('open'))},
    {type:'message',text:op('concat',param('label'),' 완료')},ret(op('add',param('x'),2))
  ],'number');
  const s=scene([variable('first'),variable('second')],[rule('start',{type:'start'},[
    call('configure',{label:'문 하나',x:6,open:true,who:actor('door')},'level:first'),
    call('configure',{who:actor('other'),open:false,x:-6,label:'문 둘'},'level:second')])],[configure]);
  const before=JSON.stringify(s),runtime=simulate(s),state=runtime.snapshot(),logic=state.logic;
  assert.equal(logic.variables['level:first'],8);assert.equal(logic.variables['level:second'],-4);
  assert.deepEqual(logic.transforms.door,{position:[6,0,0],rotation:[0,90,0]});assert.deepEqual(logic.transforms.other.position,[-6,0,0]);
  assert.equal(logic.collision.door,false);assert.equal(logic.collision.other,true);assert.ok(state.hidden.includes('door'));assert.ok(!state.hidden.includes('other'));
  assert.equal(state.status.message,'문 둘 완료');assert.equal(JSON.stringify(s),before);
  assert.deepEqual(Object.keys(logic).sort(),['collision','once','transforms','variables','visible']);
  const reordered=structuredClone(s);reordered.logic.functions[0].parameters.reverse();reordered.logic.functions[0].name='이름만 변경';
  assert.deepEqual(simulate(reordered).snapshot().logic,logic);
});

test('locals are fresh for each recursive frame, parameter values are captured and result assignment supports locals',()=>{
  const sum=fn('sum',[parameter('n')],[
    set('local:n',param('n')),
    branch(op('lte',param('n'),0),[ret(0)]),
    call('sum',{n:op('subtract',param('n'),1)},'local:child'),
    ret(op('add',ref('local:n'),ref('local:child')))
  ],'number',[local('n'),local('child')]);
  const capture=fn('capture',[parameter('before'),parameter('other')],[set('level:source',99),ret(op('add',param('before'),param('other')))],'number');
  const s=scene([variable('answer'),variable('again'),variable('source','number',3),variable('captured')],[rule('start',{type:'start'},[
    call('sum',{n:6},'level:answer'),call('sum',{n:1},'level:again'),call('capture',{other:ref('level:source'),before:ref('level:source')},'level:captured'),call('sum',{n:2})])],[sum,capture]);
  const result=run(s);assert.equal(result.values['level:answer'],21);assert.equal(result.values['level:again'],1);assert.equal(result.values['level:captured'],6);assert.equal(result.values['level:source'],99);
  assert.ok(!JSON.stringify(result.runtime.snapshot()).includes('local:'));
  const restored=VibeBehavior.create({...valid(s),visit:{logic:result.runtime.snapshot()}},()=>{});restored.tick(0);
  assert.equal(restored.snapshot().variables['level:answer'],21);
});

test('arguments evaluate in declaration order and failures identify the callee and parameter',()=>{
  const s=scene([], [rule('start',{type:'start'},[call('ordered',{second:op('modulo',1,0),first:op('divide',1,0)})])],
    [fn('ordered',[parameter('first'),parameter('second')],[ret()])]);
  assert.throws(()=>run(s),/규칙 start.*actions\[0\].*함수 ordered.arguments.first.*나눌/);
  s.logic.functions[0].parameters.reverse();
  assert.throws(()=>run(s),/규칙 start.*actions\[0\].*함수 ordered.arguments.second.*나머지/);
});

test('functions explicitly capture event actor, old/new and payload while event.source remains string and events stay FIFO',()=>{
  const save=fn('save',[parameter('old'),parameter('next')],[set('level:old',param('old')),set('level:next',param('next')),set('level:trace',op('concat',ref('level:trace'),'F'))]);
  const receive=fn('receive',[parameter('n')],[set('level:received',param('n')),set('local:temporary',5),{type:'emit',name:'after'}], 'void',[local('temporary')]);
  const hide=fn('hide',[parameter('who','actor')],[{type:'visible',target:param('who'),enabled:false}]);
  const s=scene([variable('source'),variable('old'),variable('next'),variable('received'),variable('actorSource','string',''),variable('trace','string','')],[
    rule('start',{type:'start'},[set('level:source',4),{type:'emit',name:'value',payload:ref('level:source')},set('level:source',9),set('level:trace','S')]),
    rule('change',{type:'change',variable:'level:source'},[call('save',{old:event('old'),next:event('new')})]),
    rule('receive',{type:'signal',name:'value'},[call('receive',{n:event('payload')}),set('level:trace',op('concat',ref('level:trace'),'R'))]),
    rule('after',{type:'signal',name:'after'},[set('level:trace',op('concat',ref('level:trace'),'A'))]),
    rule('touch',{type:'enter',source:'sensor'},[call('hide',{who:event('actor')}),set('level:actorSource',event('source'))])
  ],[save,receive,hide]);s.logic.signals=[{name:'value',type:'number'}];
  const {runtime}=run(s);runtime.tick(.02,{triggers:new Set(['sensor'])});const state=runtime.snapshot();
  assert.equal(state.variables['level:old'],4);assert.equal(state.variables['level:next'],9);assert.equal(state.variables['level:received'],4);
  assert.equal(state.variables['level:trace'],'SFRFA');assert.equal(state.variables['level:actorSource'],'sensor');assert.equal(state.visible.sensor,false);
  assert.ok(!Object.keys(state.variables).some(key=>key.startsWith('local:')));
});

test('function schema rejects unused, unreachable and nested invalid references rather than dropping them',()=>{
  const good=scene([variable('n')],[rule('start',{type:'start'},[call('f',{n:1})])],[fn('f',[parameter('n')],[ret(param('n'))],'number')]);
  const changes=[
    s=>delete s.logic.functions,s=>s.logic.functions=null,s=>s.logic.functions.push({...s.logic.functions[0]}),
    s=>s.logic.functions[0].parameters.push(parameter('n')),s=>s.logic.functions[0].parameters[0].requiresCollision=true,
    s=>s.logic.functions[0].locals=[{...local('n'),options:['x']}],s=>s.logic.functions[0].locals=[local('n','actor','hero')],
    s=>s.logic.functions[0].actions=[ret(event('type'))],s=>s.logic.functions[0].actions=[ret(),set('level:missing',1)],
    s=>s.logic.functions[0].actions=[branch(true,[ret(1)],[set('level:missing',1)])],
    s=>s.logic.functions[0].actions=[ret(param('missing'))],s=>s.logic.functions[0].actions=[ret(ref('local:missing'))],
    s=>s.logic.rules[0].actions=[set('level:n',param('n'))],s=>s.logic.rules[0].actions=[set('local:n',1)],
    s=>s.logic.rules[0].actions=[ret(1)],s=>s.logic.rules[0].actions=[call('missing')],
    s=>s.logic.rules[0].actions=[call('f')],s=>s.logic.rules[0].actions=[call('f',{unknown:1})],
    s=>s.logic.rules[0].actions=[{...call('f',{n:1}),arguments:[{parameter:'n',value:1},{parameter:'n',value:2}]}],
    s=>s.logic.rules[0].actions=[call('f',{n:'1'})],s=>s.logic.rules[0].actions=[call('f',{n:1},'level:missing')],
    s=>s.logic.functions[0].returnType='actor',s=>s.logic.functions[0].actions=[{type:'message',text:'no return'}],
    s=>s.logic.functions[0].actions=[branch(true,[ret(1)],[])],
    s=>{s.logic.functions[0].returnType='void';s.logic.rules[0].actions=[call('f',{n:1},'level:n')];},
    s=>{s.logic.functions[0].returnType='void';s.logic.functions[0].actions=[ret(1)];},
    s=>s.logic.functions[0].actions=[ret(1),{type:'visible',target:'missing',enabled:true}]
  ];
  for(const change of changes){const s=structuredClone(good);change(s);assert.throws(()=>valid(s));}
  const unused=structuredClone(good);unused.logic.rules=[];unused.logic.functions[0].actions=[set('level:missing',1),ret(0)];assert.throws(()=>valid(unused));
});

test('actor capability typing disallows strings and prevents unchecked collision parameter forwarding',()=>{
  const collision=fn('collide',[parameter('who','actor',{requiresCollision:true})],[{type:'collision',target:param('who'),enabled:false}]);
  const s=scene([], [rule('start',{type:'start'},[call('collide',{who:actor('door')})])],[collision]);
  assert.doesNotThrow(()=>valid(s));
  for(const value of ['door',literal('door'),actor('sensor'),actor('missing'),op('concat','do','or')]){const bad=structuredClone(s);bad.logic.rules[0].actions=[call('collide',{who:value})];assert.throws(()=>valid(bad));}
  const forward=fn('forward',[parameter('who','actor')],[call('collide',{who:param('who')})]);s.logic.functions.push(forward);
  assert.throws(()=>valid(s),/requiresCollision/);forward.parameters[0].requiresCollision=true;assert.doesNotThrow(()=>valid(s));
  for(const expression of [op('eq',actor('door'),actor('door')),op('concat',actor('door'),'!')]){const bad=scene([], [rule('start',{type:'start'},[branch(expression)])]);assert.throws(()=>valid(bad));}
  const touch=structuredClone(s);touch.logic.rules=[rule('touch',{type:'enter',source:'sensor'},[call('collide',{who:event('actor')})])];assert.throws(()=>valid(touch),/충돌/);
  touch.objects.find(o=>o.id==='sensor').components.collider=structuredClone(collider);assert.doesNotThrow(()=>valid(touch));
});

test('each selected action evaluates once and invalid dynamic axes or text have no partial concrete effect',()=>{
  const failures=[{type:'move',target:'door',value:[ref('level:n'),op('divide',1,0),0]},
    {type:'move',target:'door',value:[1,op('negate',1),0]}, {type:'rotate',target:'door',value:[0,op('multiply',180,3),0]},
    {type:'message',text:op('concat',' ',' ')}, {type:'message',text:op('concat','a'.repeat(160),'b')}];
  for(const bad of failures){
    const s=scene([variable('n')],[rule('start',{type:'start'},[set('level:n',2),bad,set('level:n',3)])]),applied=[];
    const runtime=VibeBehavior.create(valid(s),a=>applied.push(a));assert.throws(()=>runtime.tick(0),/규칙 start.*actions\[1\]/);
    assert.equal(runtime.snapshot().variables['level:n'],2);assert.deepEqual(applied,[]);assert.deepEqual(runtime.snapshot().transforms,{});
  }
  const s=scene([], [rule('start',{type:'start'},[branch(op('and',false,op('eq',op('divide',1,0),0)),[{type:'message',text:'wrong'}],[{type:'message',text:'right'}])])]);
  assert.equal(run(s).performed[0].text,'right');
  // A simulation callback failure must not claim a persisted transform/collision.
  const action={type:'move',target:'door',value:[1,0,0]};s.logic.rules[0].actions=[action];
  const runtime=VibeBehavior.create(valid(s),()=>{throw new Error('rejected hierarchy');});assert.throws(()=>runtime.tick(0));assert.deepEqual(runtime.snapshot().transforms,{});
});

test('raw 240-codepoint messages survive while AST strings remain limited to 160',()=>{
  for(const type of ['message','win','lose']){
    const s=scene([], [rule('text',{type:'start'},[{type,text:'😀'.repeat(240)}])]);assert.equal(run(s).performed[0].text,[...'😀'.repeat(240)].join(''));
    s.logic.rules[0].actions[0].text=literal('😀'.repeat(160));assert.doesNotThrow(()=>run(s));
    s.logic.rules[0].actions[0].text=literal('😀'.repeat(161));assert.throws(()=>valid(s),/160/);
    s.logic.rules[0].actions[0].text=literal(' ');assert.throws(()=>valid(s));
  }
});

test('scalar return results validate destination state options at assignment time',()=>{
  const s=scene([variable('state','string','closed',{options:['closed','open']})],[rule('start',{type:'start'},[call('name',{},'level:state')])],[fn('name',[],[ret('invalid')],'string')]);
  assert.doesNotThrow(()=>valid(s));assert.throws(()=>run(s),/규칙 start.*actions\[0\].*함수 name.result.*허용되지 않은 상태/);
  s.logic.functions[0].actions=[ret('open')];assert.equal(run(s).values['level:state'],'open');
});

test('return ends only its function, but logic 3 terminal actions unwind the whole tick and discard queued events/results',()=>{
  for(const type of ['portal','win','lose']){
    const terminal=type==='portal'?{type,levelId:'next'}:{type,text:'finished'};
    const s=scene([variable('result','number',-1),variable('after'),variable('queued')],[
      rule('start',{type:'start'},[call('outer',{},'level:result'),set('level:after',1)]),
      rule('later',{type:'start'},[set('level:after',2)]),rule('signal',{type:'signal',name:'queued'},[set('level:queued',1)])
    ],[fn('inner',[],[{type:'emit',name:'queued'},terminal,ret(9)],'number'),fn('outer',[],[call('inner',{},'local:r'),ret(ref('local:r'))],'number',[local('r')])]);
    const result=run(s);assert.deepEqual({...result.values},{'level:result':-1,'level:after':0,'level:queued':0});assert.deepEqual(result.performed,[terminal]);
    result.runtime.tick(0);assert.equal(result.runtime.snapshot().variables['level:queued'],0);
  }
  const s=scene([variable('n')],[rule('start',{type:'start'},[call('early',{},'level:n'),{type:'add',variable:'level:n',value:1}])],[fn('early',[],[ret(3),ret(9)],'number')]);assert.equal(run(s).values['level:n'],4);
  for(const version of [1,2]){const old=scene([variable('n')],[rule('start',{type:'start'},[{type:'portal',levelId:'one'},set('level:n',1),{type:'portal',levelId:'two'}])]);old.logic.version=version;delete old.logic.functions;if(version===1)delete old.logic.signals;assert.equal(run(old).values['level:n'],1);assert.equal(run(old).performed.length,2);}
});

test('call-depth 8 passes and 9 fails with rule/function/action path; recursion consumes the shared budget',()=>{
  const f=fn('recur',[parameter('n')],[branch(op('gt',param('n'),0),[call('recur',{n:op('subtract',param('n'),1)})])]);
  const s=scene([], [rule('start',{type:'start'},[call('recur',{n:7})])],[f]);assert.doesNotThrow(()=>run(s));
  s.logic.rules[0].actions=[call('recur',{n:8})];assert.throws(()=>run(s),/규칙 start.*함수 recur.*깊이 8/);
  const busy=fn('busy',[parameter('n')],[branch(op('gt',param('n'),0),[call('busy',{n:op('subtract',param('n'),1)}),call('busy',{n:op('subtract',param('n'),1)})])],'void',Array.from({length:8},(_,i)=>local('v'+i)));
  s.logic.functions=[busy];s.logic.rules[0].actions=[call('busy',{n:7})];assert.throws(()=>run(s),/2,048/);
});

test('function, parameter, local, action count and block depth limits include unused branches',()=>{
  const s=scene([],[],Array.from({length:32},(_,i)=>fn('f'+i,Array.from({length:8},(_,j)=>parameter('p'+j)),[ret()], 'void',Array.from({length:8},(_,j)=>local('v'+j)))));
  assert.doesNotThrow(()=>valid(s));const tooMany=structuredClone(s);tooMany.logic.functions.push(fn('extra',[],[ret()]));assert.throws(()=>valid(tooMany),/32/);
  for(const key of ['parameters','locals']){const bad=structuredClone(s);bad.logic.functions[0][key].push(key==='parameters'?parameter('extra'):local('extra'));assert.throws(()=>valid(bad),/8/);}
  let body=[ret()];for(let n=0;n<7;n++)body=[branch(true,body,[])];s.logic.functions=[fn('deep',[],body)];assert.doesNotThrow(()=>valid(s));
  s.logic.functions[0].actions=[branch(true,body,[])];assert.throws(()=>valid(s),/깊이.*8/);
  const msg=()=>({type:'message',text:'x'}),items=()=>Array.from({length:31},msg);
  const nodes=[branch(true,items(),items()),branch(true,items(),items()),msg(),msg()]; // 128 statements.
  s.logic.functions=[fn('nodes',[],nodes)];assert.doesNotThrow(()=>valid(s));s.logic.functions[0].actions.push(msg());assert.throws(()=>valid(s),/128/);
  s.logic.functions[0].actions=Array.from({length:33},msg);assert.throws(()=>valid(s),/32/);
});

test('HTML coordinator validates unused functions and nested portal destinations before creating a viewport',()=>{
  const a=scene([],[],[fn('hidden',[],[branch(false,[{type:'portal',levelId:'missing'}],[])])]),b=scene();
  const project={version:7,name:'project',startLevelId:'a',activeLevelId:'a',assets:[],levels:[{id:'a',scene:a},{id:'b',scene:b}]};
  const original=VibeEngine.mount;let mounted=0;VibeEngine.mount=()=>{mounted++;return {dispose(){},play(){}};};
  try {
    assert.throws(()=>VibeLevels.mount({},project,{}),/포탈/);assert.equal(mounted,0);
    const action=a.logic.functions[0].actions[0].then[0];action.levelId='b';action.actorId='hero';assert.throws(()=>VibeLevels.mount({},project,{}),/관문/);
    delete action.actorId;assert.doesNotThrow(()=>VibeLevels.mount({},project,{}));assert.equal(mounted,1);
  } finally {VibeEngine.mount=original;}
});

test('Function Workshop plays its two levels, preserves only scoped state and starts fresh on restart',()=>{
  const fs=require('node:fs'),path=require('node:path');
  const text=fs.readFileSync(path.join(__dirname,'../examples/Function-Workshop.vibereal.json'),'utf8'),project=JSON.parse(text);
  const workshop=project.levels[0].scene,report=project.levels[1].scene,first=simulate(workshop);
  const interact=runtime=>{runtime.input({keys:['KeyE'],jump:0,interact:1});runtime.advance(.02);return runtime.snapshot();};
  let frame=interact(first),vars=frame.logic.variables;
  assert.equal(vars['level:angles'],150);assert.equal(vars['game:score'],15);assert.equal(vars['level:source'],'console');
  assert.equal(vars['level:stage'],'open');assert.equal(vars['entity:console:activations'],1);
  assert.deepEqual(frame.logic.transforms.doorA,{position:[4,0,0],rotation:[0,90,0]});
  assert.deepEqual(frame.logic.transforms.doorB,{position:[-4,0,0],rotation:[0,60,0]});
  assert.equal(frame.logic.collision.doorA,false);assert.equal(frame.logic.collision.doorB,false);assert.ok(!frame.portal);
  first.input({keys:['KeyE'],jump:0,interact:2});first.advance(.02);frame=first.snapshot();
  assert.deepEqual(frame.portal,{levelId:'report'});assert.equal(frame.logic.variables['level:travelResult'],-1);assert.equal(frame.logic.variables['level:afterPortal'],0);assert.equal(frame.logic.variables['level:queued'],0);
  const visit=frame.visit,games=frame=>Object.fromEntries(Object.entries(frame.logic.variables).filter(([key])=>key.startsWith('game:')));
  const second=VibeSimulation.create({...valid(report),arrivalGateId:'',gameState:games(frame)});
  assert.equal(second.snapshot().logic.variables['level:received'],15);assert.match(second.snapshot().status.message,/결과 15/);
  frame=interact(second);assert.deepEqual(frame.portal,{levelId:'workshop'});
  const returned=VibeSimulation.create({...valid(workshop),arrivalGateId:'',visit,gameState:games(frame)}).snapshot();
  assert.equal(returned.logic.variables['level:visits'],2);assert.equal(returned.logic.variables['game:trips'],2);
  assert.equal(returned.logic.variables['entity:console:activations'],1);assert.equal(returned.logic.variables['level:angles'],150);assert.equal(returned.logic.variables['level:queued'],0);
  assert.ok(!JSON.stringify(returned.logic).includes('local:'));assert.equal(simulate(workshop).snapshot().logic.variables['game:score'],0);
  assert.deepEqual(JSON.parse(text),project);
});
