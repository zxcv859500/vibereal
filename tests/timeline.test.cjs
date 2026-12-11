const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
global.window=global;global.THREE=require('../web/vendor/three.min.js');global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/behavior','runtime/simulation','commands','runtime/levels'])require('../web/'+name+'.js');
const clone=structuredClone;
const actor=actor=>({kind:'actor',actor}),param=parameter=>({kind:'parameter',parameter}),ref=variable=>({kind:'variable',variable}),event=field=>({kind:'event',field});
const op=(op,...args)=>({kind:'operation',op,args});
const property=(property,target=actor('door'))=>({kind:'property',property,target});
const variable=(id,type='number',initial=type==='number'?0:type==='boolean'?false:'',extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const local=(id,type='number',initial=0)=>({id,name:id,type,initial});
const parameter=(id,type='number',extra={})=>({id,name:id,type,...extra});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,locals,returnType,actions});
const rule=(id,actions,event={type:'start'},extra={})=>({id,name:id,event,conditions:[],actions,once:false,...extra});
const set=(id,value)=>({type:'set',variable:id.includes(':')?id:'level:'+id,value});
const add=(id,value=1)=>({type:'add',variable:id.includes(':')?id:'level:'+id,value});
const wait=seconds=>({type:'wait',seconds}),ret=value=>({type:'return',...(value===undefined?{}:{value})});
const call=(id,args={},result,scope)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{}),...(scope?{scope}:{})});
const task=(name='motion',target=actor('door'),id='work',args={},scope)=>({...call(id,args,undefined,scope),type:'startTask',name,target});
const cancel=(name='motion',target=actor('door'))=>({type:'cancelTask',name,target});
const move=(x,target='door')=>({type:'move',target,value:[x,0,0]});
const tween=(type='tweenMove',value=[9,0,0],seconds=1,target=actor('door'),easing='linear')=>({type,target,value,seconds,easing});
const entity=(id,x=0,y=0,z=0,components={})=>({id,name:id,type:'entity',x,y,z,scale:1,components});
const trigger={shape:'box',size:[3,3,3],offset:[0,1,0]};
const collider={kind:'static',shape:'box',mass:2,friction:.4,bounce:.2,size:[1,2,1],offset:[0,1,0]};
function scene(variables=[],rules=[],functions=[]){return {version:10,name:'타임라인 검사',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},
  objects:[entity('hero',0,0,0,{controller:{speed:4,jump:7.35}}),entity('door',5,0,0,{render:{shape:'box'},collider:clone(collider)}),entity('sensor',0,0,0,{trigger:clone(trigger)})],
  logic:{version:6,variables,signals:[],functions,rules}};}
const valid=(s,f=[])=>VibeEngine.validate(s,f);
const sim=(s,f=[])=>VibeSimulation.create(valid(s,f),[],f);
const values=r=>r.snapshot().logic?r.snapshot().logic.variables:r.snapshot().variables;
const near=(a,b,eps=1e-8)=>assert.ok(Math.abs(a-b)<eps,`${a} ≈ ${b}`);
function advance(runtime,seconds){while(seconds>1e-10){const dt=Math.min(seconds,.05);runtime.advance(dt);seconds-=dt;}}
function behavior(s,f=[]){const performed=[],runtime=VibeBehavior.create(valid(s,f),a=>performed.push(a),f);runtime.tick(0);return {runtime,performed};}

test('timeline grammar requires its new formats while shared-only calls preserve scene8/logic4',()=>{
  const s=scene([], [rule('r',[wait(0)])]);assert.equal(valid(s).version,10);
  const old=clone(s);old.version=9;old.logic.version=5;assert.throws(()=>valid(old),/지원하지 않는 행동/);
  const library=[fn('work',[],[wait(.1)])];assert.throws(()=>VibeComponents.projectFunctions(library,9),/10/);
  const caller=scene([], [rule('r',[call('work',{},undefined,'project')])]);caller.version=8;caller.logic.version=4;
  assert.equal(valid(caller,library).version,8);assert.equal(valid(caller,library).logic.version,4);
  assert.equal(VibeComponents.properties.length,58);assert.ok(!VibeComponents.propertyByID.has('has.tween'));
  assert.equal(VibeComponents.actorRequirements.length,6);
  for(const version of [1,2,3,4,5]){const v=scene([],[]);v.version=9;v.logic.version=version;if(version<3)delete v.logic.functions;if(version<2)delete v.logic.signals;assert.equal(valid(v).logic.version,version);}
});

test('all unused timeline syntax, target capabilities and transitive parameter requirements validate before execution',()=>{
  const good=scene([],[],[fn('work',[parameter('who','actor',{requires:['tween']})],[tween('tweenMove',[2,0,0],1,param('who'))])]);
  valid(good);
  const bad=[
    s=>s.logic.functions[0].parameters[0].requires=['render'],
    s=>s.logic.functions[0].actions[0].seconds=-.1,
    s=>s.logic.functions[0].actions[0].seconds=601,
    s=>s.logic.functions[0].actions[0].seconds='1',
    s=>s.logic.functions[0].actions[0].easing='spring',
    s=>s.logic.functions[0].actions[0].value=[0,0],
    s=>s.logic.functions[0].actions[0].extra=true,
    s=>delete s.logic.functions[0].actions[0].easing,
    s=>s.logic.functions[0].actions[0].target=actor('hero'),
    s=>s.logic.functions[0].parameters[0].requires=['tween','tween'],
    s=>{s.logic.version=5;s.logic.functions[0].actions=[ret()];},
    s=>{s.logic.rules=[rule('start',[task('x',actor('door'),'work',{who:actor('hero')})])];},
    s=>{s.logic.functions.push(fn('relay',[parameter('who','actor')],[call('work',{who:param('who')})]));},
  ];
  for(const change of bad){const s=clone(good);change(s);assert.throws(()=>valid(s));}
  for(const action of [{...wait(1),body:[]},{...task(),result:'level:x'},{...task(),name:' '},{...cancel(),target:null}]){
    const s=scene([variable('x')],[rule('r',[action])],[fn('work',[],[ret()])]);assert.throws(()=>valid(s));
  }
  const typed=scene([variable('x')],[rule('r',[task()])],[fn('work',[],[ret(1)],'number')]);assert.throws(()=>valid(typed),/void/);
  const shared=[fn('work',[parameter('who','actor',{requires:['tween']})],[tween('tweenMove',[2,0,0],1,param('who'))])];
  assert.throws(()=>VibeComponents.projectFunctions(shared,9),/10/);assert.equal(VibeComponents.projectFunctions(shared,10).length,1);
});

test('every supported static target is tween-capable without implying body or render',()=>{
  for(const type of ['tree','rock','lamp','platform','gate','entity'])assert.ok(VibeComponents.capabilities({type}).has('tween'),type);
  for(const type of ['player','crystal','hazard'])assert.ok(!VibeComponents.capabilities({type}).has('tween'),type);
  for(const extra of [{body:{kind:'dynamic'}},{body:{kind:'kinematic'}},{components:{collider:{kind:'dynamic'}}},{components:{controller:{}}}])assert.ok(!VibeComponents.canTween({type:'entity',...extra}));
  assert.ok(VibeComponents.canTween({type:'entity',components:{collider:{kind:'kinematic'}}}));
  assert.deepEqual([...VibeComponents.capabilities({type:'entity'})],['tween']);
  assert.deepEqual([...VibeComponents.parameterCapabilities({requires:['tween']})],['tween']);
});

test('task names preserve Go White_Space semantics and count Unicode code points without trimming keys',()=>{
  const whitespace='\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000';
  for(const action of [task,cancel]){
    for(const name of ['',...whitespace,whitespace,'x'.repeat(81),'😀'.repeat(81)]){
      assert.throws(()=>valid(scene([],[rule('r',[action(name)])],[fn('work',[],[ret()])])),/작업 이름/);
    }
    for(const name of ['\ufeff','\u200b','x'.repeat(80),'😀'.repeat(80),'\u0085 exact key \u0085']){
      const s=valid(scene([],[rule('r',[action(name)])],[fn('work',[],[ret()])]));
      assert.equal(s.logic.rules[0].actions[0].name,name);
    }
  }
});

test('wait suspends nested typed calls and chosen branches, then assigns each result once with independent locals',()=>{
  const s=scene([variable('answer'),variable('calls'),variable('flag','boolean',true)],[
    rule('start',[call('outer',{n:3},'level:answer'),add('calls')]),
    rule('change',[set('flag',false)],{type:'timer',seconds:.05}, {once:true}),
  ],[
    fn('inner',[parameter('n')],[set('local:saved',param('n')),{type:'if',condition:ref('level:flag'),then:[wait(.1),ret(op('add',ref('local:saved'),2))],else:[ret(100)]}],'number',[local('saved')]),
    fn('outer',[parameter('n')],[call('inner',{n:param('n')},'local:answer'),ret(op('multiply',ref('local:answer'),2))],'number',[local('answer')]),
  ]);
  const {runtime}=behavior(s);assert.equal(values(runtime)['level:answer'],0);runtime.tick(.05);assert.equal(values(runtime)['level:flag'],false);runtime.tick(.05);
  assert.equal(values(runtime)['level:answer'],10);assert.equal(values(runtime)['level:calls'],1);runtime.tick(.2);assert.equal(values(runtime)['level:calls'],1);
  assert.deepEqual(Object.keys(runtime.snapshot()).sort(),['collision','once','transforms','variables','visible']);assert.ok(!JSON.stringify(runtime.snapshot()).includes('local:'));
});

test('shared wait suspends an old caller and captures scalar parameters while properties remain live',()=>{
  const library=[fn('work',[parameter('who','actor'),parameter('old')],[wait(.1),ret(op('add',param('old'),property('transform.local.position.x',param('who'))))],'number')];
  const s=scene([variable('answer')],[rule('start',[call('work',{who:actor('door'),old:2},'level:answer','project')]),rule('move',[move(7)],{type:'timer',seconds:.05},{once:true})]);
  s.version=8;s.logic.version=4;
  const r=sim(s,library);advance(r,.1);assert.equal(values(r)['level:answer'],9);assert.equal(s.version,8);
});

test('event payload/old/new are captured across waits while later global reads use current values',()=>{
  const s=scene([variable('n'),variable('seen'),variable('live'),variable('payload')],[
    rule('start',[set('n',2),{type:'emit',name:'score',payload:ref('level:n')},set('n',9)]),
    rule('change',[wait(.1),set('seen',op('subtract',event('new'),event('old'))),set('live',ref('level:n'))],{type:'change',variable:'level:n'}),
    rule('signal',[wait(.1),set('payload',event('payload'))],{type:'signal',name:'score'}),
  ]);s.logic.signals=[{name:'score',type:'number'}];
  const {runtime}=behavior(s);runtime.tick(.1);assert.equal(values(runtime)['level:seen'],7);assert.equal(values(runtime)['level:live'],9);assert.equal(values(runtime)['level:payload'],2);
});

test('zero wait yields to another tick, positive waits consume simulation time, and 600 seconds is accepted',()=>{
  const {runtime}=behavior(scene([variable('n')],[rule('r',[wait(0),add('n'),wait(600),add('n')])]));
  assert.equal(values(runtime)['level:n'],0);runtime.tick(0);assert.equal(values(runtime)['level:n'],1);runtime.tick(599.9);assert.equal(values(runtime)['level:n'],1);runtime.tick(.1);assert.equal(values(runtime)['level:n'],2);
  for(const value of [-1,601,Infinity]){const s=scene([variable('n','number',value===Infinity?1e6:value)],[rule('r',[wait(value===Infinity?op('multiply',ref('level:n'),1e6):ref('level:n'))])]);assert.throws(()=>behavior(s),/기간|범위/);}
});

test('named task arguments capture at fork, same event finishes before task FIFO, and owner/name keys stay distinct',()=>{
  const s=scene([variable('n'),variable('sum')],[rule('r',[task('x',actor('door'),'work',{n:ref('level:n')}),set('n',7),task('x',actor('sensor'),'work',{n:ref('level:n')}),task(' X ',actor('door'),'work',{n:3})]),rule('next',[set('n',9)])],[fn('work',[parameter('n')],[wait(.1),add('sum',param('n')),add('sum',ref('level:n'))])]);
  const {runtime}=behavior(s);assert.equal(values(runtime)['level:sum'],0);runtime.tick(.1);assert.equal(values(runtime)['level:sum'],37);
});

test('replacement cancels an entire sleeping call chain and does not write its outstanding return value',()=>{
  const s=scene([variable('answer'),variable('finished')],[rule('r',[task()]),rule('replace',[task()],{type:'timer',seconds:.05},{once:true})],[
    fn('work',[],[call('slow',{},'level:answer'),add('finished')]),fn('slow',[],[wait(.1),ret(7)],'number'),
  ]);const {runtime}=behavior(s);runtime.tick(.05);runtime.tick(.05);assert.equal(values(runtime)['level:answer'],0);runtime.tick(.05);assert.equal(values(runtime)['level:answer'],7);assert.equal(values(runtime)['level:finished'],1);
});

test('input cancellation wins over a due continuation; missing cancel and self cancellation skip all trailing actions',()=>{
  const s=scene([variable('n')],[rule('r',[task()]),rule('cancel',[cancel(),cancel('absent')],{type:'interact',source:'sensor'})],[fn('work',[],[wait(.1),add('n')])]);
  const {runtime}=behavior(s);runtime.tick(.1,{triggers:new Set(['sensor']),interactions:1});assert.equal(values(runtime)['level:n'],0);runtime.tick(1);assert.equal(values(runtime)['level:n'],0);
  const self=scene([variable('n')],[rule('r',[task()])],[fn('work',[],[cancel(),add('n')])]);assert.equal(values(behavior(self).runtime)['level:n'],0);
});

test('self replacement starts a fresh task without returning to the cancelled caller and generated spawn cycles share the budget',()=>{
  const s=scene([variable('n'),variable('after')],[rule('r',[task()])],[fn('work',[],[add('n'),{type:'if',condition:op('lt',ref('level:n'),3),then:[task(),add('after')],else:[ret()]}])]);
  assert.equal(values(behavior(s).runtime)['level:n'],3);assert.equal(values(behavior(s).runtime)['level:after'],0);
  s.logic.functions[0].actions=[task()];assert.throws(()=>behavior(s),/2,048/);
});

test('128 retained flows are allowed, the 129th is rejected, and a full scheduler can still cancel or replace',()=>{
  const s=scene([], [rule('timer',[wait(600)],{type:'timer',seconds:.05})]);const {runtime}=behavior(s);
  for(let i=0;i<128;i++)runtime.tick(.05);assert.throws(()=>runtime.tick(.05),/128/);
  const rules=[];for(let group=0;group<4;group++)rules.push(rule('group'+group,Array.from({length:32},(_,i)=>task('task'+(group*32+i)))));
  rules.push(rule('cancel',[task('task1'),cancel('task0')],{type:'interact',source:'sensor'}));
  const full=behavior(scene([],rules,[fn('work',[],[wait(600)])])).runtime;assert.doesNotThrow(()=>full.tick(.01,{triggers:new Set(['sensor']),interactions:1}));
});

test('waiting recursive calls retain depth and all resumed work shares the one tick budget',()=>{
  const s=scene([], [rule('start',[call('f')])],[fn('f',[],[wait(0),call('f')])]);const {runtime}=behavior(s);
  for(let i=0;i<7;i++)runtime.tick(.01);assert.throws(()=>runtime.tick(.01),/깊이 8/);
  const rules=Array.from({length:32},(_,i)=>rule('r'+i,[wait(0),...Array.from({length:31},()=>set('n',op('add',1,2)))]));
  const busy=behavior(scene([variable('n')],rules)).runtime;assert.throws(()=>busy.tick(.01),/2,048/);
});

test('local tweens apply exact easing midpoints and endpoints then continue, including zero-duration without yielding',()=>{
  for(const [easing,middle] of [['linear',.5],['easeIn',.25],['easeOut',.75],['easeInOut',.5]]){
    const r=sim(scene([variable('done')],[rule('r',[tween('tweenMove',[9,0,0],1,actor('door'),easing),add('done'),tween('tweenRotate',[0,90,0],0),add('done')])]));
    advance(r,.5);near(r.snapshot().logic.transforms.door.position[0],5+4*middle);assert.equal(values(r)['level:done'],0);
    advance(r,.5);assert.deepEqual(r.snapshot().logic.transforms.door.position,[9,0,0]);assert.deepEqual(r.snapshot().logic.transforms.door.rotation,[0,90,0]);assert.equal(values(r)['level:done'],2);
  }
});

test('rotation starts from authored local angles rather than canonical Euler and follows a moving nonuniform parent',()=>{
  const s=scene([variable('seen')],[rule('r',[tween('tweenRotate',[0,10,0],1),set('seen',property('transform.local.rotation.y'))]),rule('parent',[move(2,'parent')],{type:'timer',seconds:.5},{once:true})]);
  s.objects.push(entity('parent',0,0,0));s.objects[3].scale3=[2,1,3];s.objects[1].parentId='parent';s.objects[1].rotation=[0,350,0];
  const r=sim(s);advance(r,.5);near(r.snapshot().logic.transforms.door.rotation[1],180);near(r.snapshot().poses.find(p=>p.id==='door').p[0],12);
  advance(r,.5);assert.deepEqual(r.snapshot().logic.transforms.door.rotation,[0,10,0]);near(values(r)['level:seen'],10);
});

test('same-channel instantaneous movement cancels the waiting flow; distinct channels can run together',()=>{
  const s=scene([variable('moveDone'),variable('rotateDone')],[rule('move',[tween(),add('moveDone')]),rule('rotate',[tween('tweenRotate',[0,90,0]),add('rotateDone')]),rule('override',[move(6)],{type:'timer',seconds:.5},{once:true})]);
  const r=sim(s);advance(r,1);assert.equal(values(r)['level:moveDone'],0);assert.equal(values(r)['level:rotateDone'],1);assert.deepEqual(r.snapshot().logic.transforms.door.position,[6,0,0]);
});

test('named tween replacement begins at its current value and invalid replacements preserve the last applied transform',()=>{
  const s=scene([variable('done')],[rule('start',[task('motion',actor('door'),'work',{x:9})]),rule('replace',[task('motion',actor('door'),'work',{x:5})],{type:'timer',seconds:.5},{once:true})],[fn('work',[parameter('x')],[tween('tweenMove',[param('x'),0,0]),add('done')])]);
  const r=sim(s);advance(r,.5);near(r.snapshot().logic.transforms.door.position[0],7);advance(r,.5);near(r.snapshot().logic.transforms.door.position[0],6);advance(r,.5);assert.equal(values(r)['level:done'],1);
  const invalid=clone(s);invalid.logic.rules[1].actions=[tween('tweenMove',[op('add',64,1),0,0])];const failed=sim(invalid);assert.throws(()=>advance(failed,.5),/범위/);near(failed.snapshot().logic.transforms.door.position[0],7);
});

test('tween state is applied before trigger sensing and current property reads, while static physical velocity stays zero',()=>{
  const s=scene([variable('entered'),variable('x'),variable('speed')],[rule('tween',[tween('tweenMove',[0,0,0],1)]),rule('enter',[add('entered'),set('x',property('transform.local.position.x')),set('speed',property('physics.speed'))],{type:'enter',source:'door'})]);s.objects[1].components.trigger=clone(trigger);
  const r=sim(s);advance(r,1);assert.equal(values(r)['level:entered'],1);assert.ok(values(r)['level:x']<1.6);assert.equal(values(r)['level:speed'],0);
});

test('pause freezes waits/tweens and restart/visit retain applied values but never pending frames or goals',()=>{
  const s=scene([variable('done')],[rule('r',[tween(),wait(.1),add('done')],{type:'start'},{once:true})]);const r=sim(s);advance(r,.5);const before=r.snapshot();
  r.input({keys:[],jump:0,paused:true});advance(r,10);assert.deepEqual(r.snapshot().logic,before.logic);
  r.input({keys:[],jump:0,paused:false});advance(r,.1);near(r.snapshot().logic.transforms.door.position[0],7.4);
  const visited=VibeSimulation.create({...valid(s),visit:{logic:r.snapshot().logic}});advance(visited,2);assert.equal(values(visited)['level:done'],0);near(visited.snapshot().logic.transforms.door.position[0],7.4);
  const restarted=sim(s);assert.equal(restarted.snapshot().poses.find(p=>p.id==='door').p[0],5);advance(restarted,1.1);assert.equal(values(restarted)['level:done'],1);
});

test('terminal outcomes discard ready/sleeping tasks and their outstanding results without leaking snapshot state',()=>{
  for(const type of ['win','lose','portal']){
    const terminal=type==='portal'?{type,levelId:'next'}:{type,text:'끝'};
    const s=scene([variable('n')],[rule('sleep',[wait(.1),add('n')]),rule('end',[terminal],{type:'timer',seconds:.05},{once:true})]);const {runtime}=behavior(s);runtime.tick(.05);runtime.tick(.1);assert.equal(values(runtime)['level:n'],0);assert.deepEqual(Object.keys(runtime.snapshot()).sort(),['collision','once','transforms','variables','visible']);
  }
});

test('external events precede due flows by deadline/creation order, then generated signals and forks keep FIFO order',()=>{
  const message=text=>({type:'message',text});
  const s=scene([], [
    rule('late',[wait(.2),message('late')]),rule('first',[wait(.1),message('first')]),rule('second',[wait(.1),message('second')]),
    rule('external',[message('external'),{type:'emit',name:'generated'},task()],{type:'timer',seconds:.2},{once:true}),
    rule('generated',[message('generated')],{type:'signal',name:'generated'}),
  ],[fn('work',[],[message('fork')])]);
  const {runtime,performed}=behavior(s);runtime.tick(.2);assert.deepEqual(performed.map(a=>a.text),['external','first','second','late','generated','fork']);
});

test('concurrent typed calls keep distinct local frames, captured durations, and delayed result validation',()=>{
  const s=scene([variable('a'),variable('b'),variable('duration','number',.2)],[
    rule('a',[call('delayed',{n:2,seconds:ref('level:duration')},'level:a')]),
    rule('change',[set('duration',.1)]),rule('b',[call('delayed',{n:8,seconds:ref('level:duration')},'level:b')]),
  ],[fn('delayed',[parameter('n'),parameter('seconds')],[set('local:n',param('n')),wait(param('seconds')),ret(ref('local:n'))],'number',[local('n')])]);
  const {runtime}=behavior(s);runtime.tick(.1);assert.equal(values(runtime)['level:a'],0);assert.equal(values(runtime)['level:b'],8);runtime.tick(.1);assert.equal(values(runtime)['level:a'],2);
  const invalid=scene([variable('state','string','closed',{options:['closed','open']})],[rule('r',[call('state',{},'level:state')])],[fn('state',[],[wait(.1),ret('invalid')],'string')]);
  const failed=behavior(invalid).runtime;assert.throws(()=>failed.tick(.1),/규칙 r.*함수 level:state.result.*상태/);assert.equal(values(failed)['level:state'],'closed');
});

test('128 actual tween tasks coexist, capacity replacement stays bounded, and the 129th named task is rejected',()=>{
  const s=scene([],[],[fn('work',[parameter('who','actor',{requires:['tween']})],[tween('tweenMove',[2,0,0],1,param('who'))])]);
  s.objects=s.objects.slice(0,1);s.objects.push(entity('sensor',0,0,0,{trigger:clone(trigger)}));
  for(let i=0;i<128;i++)s.objects.push(entity('door'+i,0,0,0));
  for(let group=0;group<4;group++)s.logic.rules.push(rule('g'+group,Array.from({length:32},(_,i)=>{const who=actor('door'+(group*32+i));return task('motion',who,'work',{who});})));
  s.logic.rules.push(rule('replace',[task('motion',actor('door0'),'work',{who:actor('door0')})],{type:'interact',source:'sensor'}));
  const r=sim(s);advance(r,.1);for(let i=0;i<128;i++)near(r.snapshot().logic.transforms['door'+i].position[0],.2);
  r.input({keys:['KeyE'],jump:0,interact:1});advance(r,.1);assert.ok(r.snapshot().logic.transforms.door0.position[0]<r.snapshot().logic.transforms.door1.position[0]);
  const invalid=clone(s);invalid.logic.rules.at(-1).actions[0].name='new';const blocked=sim(invalid);blocked.input({keys:['KeyE'],jump:0,interact:1});assert.throws(()=>advance(blocked,.05),/128/);
});

test('tween preflight rejects an invalid complete hierarchy before changing any transform',()=>{
  const s=scene([], [rule('r',[tween('tweenMove',[3,0,0],1)])]);s.objects[1].x=0;delete s.objects[1].components.collider;
  for(let i=0;i<3;i++){const parent=entity('p'+i,0,0,0);parent.scale=4;parent.scale3=[20,20,20];if(i)parent.parentId='p'+(i-1);s.objects.push(parent);}
  s.objects[1].parentId='p2';const before=JSON.stringify(s);valid(s);assert.throws(()=>sim(s),/규칙 r.*합성 변환/);assert.equal(JSON.stringify(s),before);
});

test('runtime tween capability is rechecked and errors discard other pending continuations',()=>{
  const s=valid(scene([variable('n')],[rule('sleep',[wait(.1),add('n')]),rule('tween',[wait(.05),tween()])]));
  const r=VibeBehavior.create(s,()=>{},[],undefined,{read:()=>[5,0,0],validate(){}});r.tick(0);s.objects[1].components.collider.kind='dynamic';
  assert.throws(()=>r.tick(.05),/tween 기능/);r.tick(.1);assert.equal(values(r)['level:n'],0);
});

test('built-in victory, loss, timeout and physical portal stop pending work before further behavior runs',()=>{
  for(const mode of ['collect','survive','race','portal']){
    const s=scene([variable('n')],[rule('pending',[wait(.1),add('n')]),rule('timer',[add('n')],{type:'timer',seconds:.05})]);
    s.rules={mode:mode==='portal'?'collect':mode,seconds:5};s.goal=0;
    const object={id:'end',name:'종료',type:mode==='survive'?'hazard':'gate',x:0,y:0,z:0,scale:1};
    if(mode==='portal')object.portal={levelId:'next'};
    if(mode!=='race')s.objects.push(object);else s.objects.push({...object,x:10});
    if(mode==='survive')s.objects.push({id:'gate',name:'관문',type:'gate',x:10,y:0,z:0,scale:1});
    const r=sim(s);if(mode==='race')r.advance(6);else advance(r,.05);
    const snap=r.snapshot();assert.ok(snap.portal||snap.status.mode!=='play');advance(r,1);assert.equal(values(r)['level:n'],0,mode);
  }
});

test('Timeline Lab completes its 1+3+1 second motion and preserves only applied state across portal/revisit/restart',()=>{
  const source=fs.readFileSync(require('node:path').join(__dirname,'../examples/Timeline-Lab.vibereal.json'),'utf8'),data=JSON.parse(source),library=VibeComponents.projectFunctions(data.projectFunctions,data.version);
  const enter=(index,visit,gameState)=>VibeSimulation.create({...valid(data.levels[index].scene,library),...(visit?{visit}:{}),...(gameState?{gameState}:{})},[],library);
  const press=r=>{r.input({keys:[],jump:0});advance(r,.025);r.input({keys:['KeyE'],jump:0});advance(r,.025);};
  const lab=enter(0);advance(lab,.1);assert.equal(values(lab)['level:typedResult'],7);press(lab);advance(lab,5);assert.equal(values(lab)['level:completed'],1);assert.deepEqual(lab.snapshot().logic.transforms.door.rotation,[0,0,0]);
  const interrupted=enter(0);press(interrupted);advance(interrupted,.45);assert.ok(interrupted.snapshot().logic.transforms.door.rotation[1]>30);press(interrupted);advance(interrupted,.45);press(interrupted);
  const cancelled=interrupted.snapshot().logic.transforms.door.rotation[1];advance(interrupted,5);near(interrupted.snapshot().logic.transforms.door.rotation[1],cancelled);assert.equal(values(interrupted)['level:completed'],0);
  press(interrupted);advance(interrupted,.3);const departing=interrupted.snapshot();assert.equal(departing.portal.levelId,'report');assert.equal(values(interrupted)['game:trips'],1);
  const games=snap=>Object.fromEntries(Object.entries(snap.logic.variables).filter(([name])=>name.startsWith('game:')));
  const report=enter(1,undefined,games(departing));assert.equal(data.levels[1].scene.version,8);assert.equal(data.levels[1].scene.logic.version,4);advance(report,.1);assert.equal(values(report)['level:doorX'],9);press(report);const back=report.snapshot();assert.equal(back.portal.levelId,'lab');
  const revisited=enter(0,departing.visit,games(back));near(values(revisited)['level:beforeAngle'],departing.logic.transforms.door.rotation[1]);advance(revisited,6);assert.equal(values(revisited)['level:completed'],0);assert.equal(values(revisited)['game:trips'],2);
  const restarted=enter(0);near(values(restarted)['level:beforeAngle'],0);assert.equal(values(restarted)['game:trips'],0);
  assert.equal(JSON.stringify(data),JSON.stringify(JSON.parse(source)));
});

test('named keys cross function scopes while shared task bodies require explicit actor parameters and shared callees',()=>{
  const library=[fn('work',[parameter('who','actor')],[wait(.1),{type:'message',text:'shared'}])];
  const s=scene([], [rule('r',[task('same',actor('door'),'work'),task('same',actor('door'),'work',{who:actor('door')},'project')])],[fn('work',[],[wait(.1),{type:'message',text:'level'}])]);
  const {runtime,performed}=behavior(s,library);runtime.tick(.1);assert.deepEqual(performed.map(x=>x.text),['shared']);
  const self=[fn('work',[parameter('who','actor')],[cancel('self',param('who')),{type:'message',text:'never'}])];
  const own=behavior(scene([], [rule('r',[task('self',actor('door'),'work',{who:actor('door')},'project')])]),self);assert.deepEqual(own.performed,[]);
  for(const target of ['door',actor('door')]){
    const invalid=[fn('work',[parameter('who','actor')],[cancel('self',target)])];assert.throws(()=>VibeComponents.projectFunctions(invalid,10),/인자|actor/);
  }
  const missingScope=[fn('work',[parameter('who','actor')],[task('self',param('who'),'work',{who:param('who')})])];assert.throws(()=>VibeComponents.projectFunctions(missingScope,10),/scope:project/);
});

test('debugger pause, single step and resume leave authored state and checkpoints independent',()=>{
  const s=scene([variable('n')],[rule('r',[add('n'),add('n'),add('n')])]);
  const runtime=VibeBehavior.create(valid(s),()=>{});
  runtime.configureDebugger({paused:true,breakpoints:[]});
  runtime.tick(0);
  assert.equal(values(runtime)['level:n'],0);
  assert.equal(runtime.debuggerTrace().reason,'manual');
  runtime.debugCommand({sequence:1,command:'step',breakpoints:[]});
  assert.equal(values(runtime)['level:n'],1);
  assert.equal(runtime.debuggerTrace().reason,'step');
  assert.equal(runtime.debuggerTrace().location,'world/rule/r#action:0');
  runtime.debugCommand({sequence:2,command:'step',breakpoints:[]});
  assert.equal(values(runtime)['level:n'],2);
  runtime.debugCommand({sequence:3,command:'resume',breakpoints:[]});
  runtime.tick(.01);
  assert.equal(values(runtime)['level:n'],3);
  assert.deepEqual(Object.keys(runtime.snapshot()).sort(),['collision','once','transforms','variables','visible']);
});

test('breakpoints stop before their action and step executes it once without immediately re-hitting',()=>{
  const s=scene([variable('n')],[rule('r',[add('n'),add('n'),add('n')])]);
  const runtime=VibeBehavior.create(valid(s),()=>{});
  runtime.configureDebugger({paused:false,breakpoints:['world/rule/r#action:1']});
  runtime.tick(0);
  assert.equal(values(runtime)['level:n'],1);
  assert.equal(runtime.debuggerTrace().reason,'breakpoint');
  assert.equal(runtime.debuggerTrace().location,'world/rule/r#action:1');
  runtime.debugCommand({sequence:1,command:'pause',breakpoints:['world/rule/r#action:1']});
  assert.equal(runtime.debuggerTrace().reason,'breakpoint');
  runtime.debugCommand({sequence:2,command:'step',breakpoints:['world/rule/r#action:1']});
  assert.equal(values(runtime)['level:n'],2);
  assert.equal(runtime.debuggerTrace().reason,'step');
  runtime.debugCommand({sequence:3,command:'resume',breakpoints:['world/rule/r#action:1']});
  runtime.tick(.01);
  assert.equal(values(runtime)['level:n'],3);
});

test('debug trace includes branch, call and return locations and remains bounded',()=>{
  const s=scene([variable('n')],[rule('r',[{type:'if',condition:{kind:'literal',value:true},then:[call('f')],else:[]}])],[fn('f',[],[add('n')])]);
  const runtime=VibeBehavior.create(valid(s),()=>{});runtime.tick(0);
  const events=runtime.debuggerTrace().events;
  assert.ok(events.some(event=>event.kind==='branch'&&event.detail==='then'));
  assert.ok(events.some(event=>event.kind==='call'&&event.actionType==='call'));
  const returned=events.find(event=>event.kind==='return');
  assert.ok(returned);
  assert.equal(returned.key,'world/rule/r#0-then/action:0');
  const actions=Array.from({length:32},()=>({type:'if',condition:{kind:'literal',value:true},then:[{type:'message',text:'x'}],else:[]}));
  const many=scene([], [rule('many',actions)]);
  const bounded=VibeBehavior.create(valid(many),()=>{});bounded.tick(0);
  const trace=bounded.debuggerTrace();
  assert.ok(trace.events.length<=64&&trace.events.length>16);assert.equal(trace.truncated,true);assert.ok(trace.omitted>0);
});

test('deep valid function paths stay within the Go debugger trace byte limit',()=>{
  const functions=Array.from({length:8},(_,index)=>{
    const id='f'+String(index).padStart(2,'0')+'_'+'x'.repeat(60);
    const actions=index===7?[add('n')]:[call('f'+String(index+1).padStart(2,'0')+'_'+'x'.repeat(60))];
    return {...fn(id,[],actions),name:'n'.repeat(80)};
  });
  const s=scene([variable('n')],[rule('deep',[call(functions[0].id)])],functions);
  const runtime=VibeBehavior.create(valid(s),()=>{});runtime.tick(0);
  const action=runtime.debuggerTrace().events.find(entry=>entry.kind==='action'&&entry.actionType==='add');
  assert.ok(action,'deep function action should be traced');
  assert.ok(Buffer.byteLength(action.actionPath,'utf8')<=512);
  assert.ok(action.actionPath.endsWith('…'),'truncated paths should be visibly marked');
});

test('simulation debugger input pauses physics and exposes transient trace in frames',()=>{
  const s=scene([variable('n')],[rule('r',[add('n'),add('n')])]);
  const runtime=VibeSimulation.create(valid(s),[],[],undefined,{debugger:{paused:true,breakpoints:[]}});
  const paused=runtime.snapshot();assert.equal(paused.debuggerTrace.paused,true);assert.equal(paused.logic.variables['level:n'],0);
  runtime.advance(.1);assert.equal(runtime.snapshot().playTime,0);
  runtime.input({keys:[],jump:0,debugger:{sequence:1,command:'step',breakpoints:[]}});
  const stepped=runtime.snapshot();assert.equal(stepped.logic.variables['level:n'],1);assert.equal(stepped.debuggerTrace.reason,'step');
  runtime.advance(.1);assert.equal(runtime.snapshot().playTime,0);
  runtime.input({keys:[],jump:0,debugger:{sequence:2,command:'resume',breakpoints:[]}});runtime.advance(.01);
  assert.equal(runtime.snapshot().logic.variables['level:n'],2);assert.ok(runtime.snapshot().playTime>0);runtime.dispose();
});

test('single-step yields after a wait without advancing it while paused',()=>{
  const s=scene([variable('n')],[rule('r',[wait(.2),add('n')])]);
  const runtime=VibeSimulation.create(valid(s),[],[],undefined,{debugger:{paused:true,breakpoints:[]}});
  runtime.input({keys:[],jump:0,debugger:{sequence:1,command:'step',breakpoints:[]}});
  assert.equal(runtime.snapshot().debuggerTrace.reason,'step');
  assert.equal(runtime.snapshot().debuggerTrace.paused,true);
  assert.equal(runtime.snapshot().logic.variables['level:n'],0);
  runtime.advance(.5);
  assert.equal(runtime.snapshot().playTime,0);
  runtime.input({keys:[],jump:0,debugger:{sequence:2,command:'resume',breakpoints:[]}});
  runtime.advance(.1);
  assert.equal(runtime.snapshot().logic.variables['level:n'],0);
  runtime.advance(.2);
  assert.equal(runtime.snapshot().logic.variables['level:n'],1);
  runtime.dispose();
});
