const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
global.THREE=require('../web/vendor/three.min.js');
global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/value_types','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/behavior','runtime/simulation','commands'])require('../web/'+name+'.js');
global.encodeVertices=values=>Array.from(values);
const entity=(id,components={},extra={})=>({id,type:'entity',name:id,x:0,y:0,z:0,scale:1,components,...extra});
const controller=()=>entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}});
const variable=(id,type='number',initial=0,scope='level',extra={})=>({id,name:id,scope,type,initial,...extra});
const rule=(id,event,actions,extra={})=>({id,name:id,event,conditions:[],actions,once:false,...extra});
const scene=(objects=[controller()],variables=[],rules=[])=>({version:5,name:'행동 실험',theme:'grove',goal:0,speed:4,objects,rules:{mode:'custom',seconds:60},logic:{version:1,variables,rules}});
const valid=s=>VibeEngine.validate(s);
const sim=s=>VibeSimulation.create(valid(s));
const step=(runtime,seconds)=>{for(let t=0;t<seconds-1e-9;t+=1/60)runtime.advance(1/60);};
const trigger={shape:'box',size:[2,2,2],offset:[0,1,0]};
const collider={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,.5,0]};

test('v5 components and typed logic round-trip without a compulsory gate',()=>{
  const s=scene([controller(),entity('sensor',{trigger})],[variable('state','string','closed','entity',{owner:'sensor',options:['closed','open']})],
    [rule('open',{type:'interact',source:'sensor'},[{type:'set',variable:'entity:sensor:state',value:'open'}])]);
  assert.deepEqual(valid(JSON.parse(JSON.stringify(valid(s)))),s);
  assert.equal(valid({...s,version:1}).version,5);
  for(const mutate of [s=>s.objects[1].components.future={},s=>s.objects[1].components.trigger.extra=1,s=>s.objects[1].components=null,
    s=>s.objects[1].components.trigger.size=[1,null,1],s=>s.objects[1].body=collider,
    s=>s.logic.variables[0].owner='missing',s=>s.logic.variables[0].options=['closed','closed'],
    s=>s.logic.rules[0].actions[0].value='unknown',s=>s.logic.rules[0].actions[0].future=1,
    s=>s.logic.rules[0].event.source='missing',s=>s.logic.rules[0].conditions=[{variable:'entity:sensor:state',op:'lt',value:'open'}],
    s=>s.objects.push(controller()),s=>s.objects[0].components.collider=collider]){
    const bad=structuredClone(s);mutate(bad);assert.throws(()=>valid(bad));
  }
});

test('compound collider parts validate as bounded collider-local primitive shapes',()=>{
  const parts=[{shape:'sphere',size:[.5,.5,.5],offset:[1,0,0]},{shape:'capsule',size:[.4,1,.4],offset:[-1,0,0],rotation:[0,30,0]}];
  const source=scene([controller(),entity('compound',{collider:{...collider,parts}})]);
  const normalized=valid(source).objects[1].components.collider.parts;
  assert.deepEqual(normalized,[{...parts[0],rotation:[0,0,0]},parts[1]]);
  const mutations=[
    c=>c.parts=Array.from({length:8},()=>parts[0]),
    c=>c.parts[0].shape='mesh',
    c=>c.parts[0].size=[.5,null,.5],
    c=>c.parts[1].size=[.4,.3,.4],
    c=>c.parts[0].future=true,
    c=>c.parts[0].rotation=[0,361,0],
    c=>{c.shape='mesh';c.parts=[parts[0]];}
  ];
  for(const mutate of mutations){const bad=structuredClone(source);mutate(bad.objects[1].components.collider);assert.throws(()=>valid(bad));}
});

test('hinge components validate actor references and compile into the physics runtime',()=>{
  const hinge={connectedTo:'frame',anchor:[.5,0,0],connectedAnchor:[-.5,0,0],axis:[0,1,0],connectedAxis:[0,1,0],
    lowerLimit:-35,upperLimit:80,maxForce:2000,collideConnected:false};
  const dynamicCollider={...collider,kind:'dynamic'};
  const source=scene([controller(),entity('door',{collider:dynamicCollider,hinge},{x:0,y:2,z:0}),entity('frame',{collider},{x:1,y:2,z:0})]);
  const authoring={projectVersion:37,componentTypes:[]};
  const checked=VibeEngine.validate(source,[],authoring);
  const runtime=VibeSimulation.create(checked);runtime.advance(1/60);
  assert.deepEqual(checked.objects.find(object=>object.id==='door').components.hinge,hinge);
  for(const mutate of [
    value=>value.objects[1].components.hinge.connectedTo='missing',
    value=>value.objects[1].components.hinge.connectedTo='door',
    value=>value.objects[1].components.hinge.axis=[0,0,0],
    value=>value.objects[1].components.hinge.lowerLimit=81,
    value=>value.objects[1].components.hinge.maxForce=1000001,
    value=>value.objects[1].components.controller={speed:4,jump:7},
    value=>value.objects[1].components.collider.kind='static',
    value=>value.objects[2].components.controller={speed:4,jump:7},
  ]){
    const bad=structuredClone(source);mutate(bad);assert.throws(()=>VibeEngine.validate(bad,[],authoring));
  }
  assert.throws(()=>VibeEngine.validate(source,[],{projectVersion:36,componentTypes:[]}),/형식 37/);
});

test('prefab hinges accept remappable internal members and body-capable actor inputs',()=>{
  const hinge={connectedTo:'frame',anchor:[0,0,0],connectedAnchor:[0,0,0],axis:[0,1,0],connectedAxis:[0,1,0],lowerLimit:-45,upperLimit:45,maxForce:500,collideConnected:false};
  const prefab={id:'door-set',name:'Door Set',rootId:'door',objects:[{id:'door',type:'entity',name:'Door',x:0,y:0,z:0,scale:1,
    components:{collider:{...collider,kind:'dynamic'},hinge}},{id:'frame',type:'entity',name:'Frame',x:0,y:0,z:0,scale:1,parentId:'door',
    components:{collider}}],inputs:{actors:[],variables:[],signals:[],portals:[]}};
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion:37,componentTypes:[],prefabs:[prefab]}));
  const external={...structuredClone(prefab),objects:[prefab.objects[0]],inputs:{actors:[{id:'frame-input',name:'Frame',requires:['body']}],variables:[],signals:[],portals:[]}};
  external.objects[0].components.hinge.connectedTo='binding:frame-input';
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion:37,componentTypes:[],prefabs:[external]}));
  external.inputs.actors[0].requires=['render'];
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:37,componentTypes:[],prefabs:[external]}),/body 기능이 필요한 actor 입력/);
  external.inputs.actors[0].requires=['body'];
  external.objects[0].components.hinge.connectedTo='binding:missing';
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:37,componentTypes:[],prefabs:[external]}),/body 기능이 필요한 actor 입력/);
});

test('hinge reserves its component type ID at project format 37',()=>{
  const definition={id:'hinge',name:'Custom hinge data',typeSchema:{version:1,root:{kind:'record',fields:[{name:'value',type:{kind:'number'}}]}},initial:{value:1}};
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion:36,prefabs:[],componentTypes:[definition]}));
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:37,prefabs:[],componentTypes:[definition]}),/예약/);
});

test('FIFO events and rule order are deterministic and once is consumed before recursive emit',()=>{
  const s=scene([controller()],[variable('count')],[
    rule('first',{type:'start'},[{type:'set',variable:'level:count',value:1},{type:'emit',name:'go'},{type:'message',text:'first'}]),
    rule('second',{type:'start'},[{type:'message',text:'second'}]),
    rule('changed',{type:'change',variable:'level:count'},[{type:'message',text:'changed'}]),
    rule('signal',{type:'signal',name:'go'},[{type:'message',text:'signal'},{type:'emit',name:'go'}],{once:true})]);
  const trace=[],runtime=VibeBehavior.create(valid(s),a=>trace.push(a.text));runtime.tick(0);
  assert.deepEqual(trace,['first','second','changed','signal']);assert.deepEqual(runtime.snapshot().once,['signal']);
});

test('animation markers enqueue no-payload signal events for existing gameplay rules',()=>{
  const s=scene([controller()],[],[
    rule('start',{type:'start'},[{type:'message',text:'ready'}]),
    rule('attackHit',{type:'signal',name:'attack-hit'},[{type:'message',text:'hit'}])
  ]);
  const messages=[],runtime=VibeBehavior.create(valid(s),action=>messages.push(action.text));
  runtime.tick(0);
  runtime.emitSignal('attack-hit');
  runtime.tick(1/60);
  assert.deepEqual(messages,['ready','hit']);

  const typed=structuredClone(s);
  typed.logic.version=2;typed.logic.signals=[{name:'damage',type:'number'}];
  const typedRuntime=VibeBehavior.create(valid(typed),()=>{});
  assert.throws(()=>typedRuntime.emitSignal('damage'),/payload 없는 신호/);
});

test('attack markers dispatch on crossed simulation time and retrigger cancels pending markers',()=>{
  const s=scene([controller()],[variable('windupCount'),variable('hitCount')],[
    rule('attackWindup',{type:'signal',name:'attack-windup'},[{type:'add',variable:'level:windupCount',value:1}]),
    rule('attackHit',{type:'signal',name:'attack-hit'},[{type:'add',variable:'level:hitCount',value:1}])
  ]);
  s.objects[0].assetId='hero';
  s.objects[0].components.animation={idleClip:'Idle',moveClip:'Walk',attackClip:'Attack',fadeSeconds:.2,events:[{time:.25,signal:'attack-windup'},{time:.45,signal:'attack-hit'}]};
  s.assets=[{id:'hero',animationClips:[{name:'Walk',duration:1},{name:'Attack',duration:.75},{name:'Idle',duration:1}]}];
  const runtime=VibeSimulation.create(s);
  runtime.input({keys:['KeyE'],jump:0,interact:1});step(runtime,.3);
  assert.equal(runtime.snapshot().logic.variables['level:windupCount'],1,'the first crossed attack marker emits once');
  assert.equal(runtime.snapshot().logic.variables['level:hitCount'],0,'the later marker is still pending');
  runtime.input({keys:['KeyE'],jump:0,interact:2});step(runtime,.3);
  assert.equal(runtime.snapshot().logic.variables['level:windupCount'],2,'retrigger resets the marker cursor for the new attack');
  assert.equal(runtime.snapshot().logic.variables['level:hitCount'],0,'retrigger cancels the previous pending hit marker');
  step(runtime,.2);
  assert.equal(runtime.snapshot().logic.variables['level:hitCount'],1,'the pending hit marker fires for the retriggered attack');
  runtime.dispose();
});

test('recent rule diagnostics explain failed conditions without entering restorable state',()=>{
  const s=scene([controller()],[variable('keyCount')],[
    rule('openDoor',{type:'change',variable:'level:keyCount'},[
      {type:'message',text:'door opened'}
    ],{conditions:[
      {variable:'level:keyCount',op:'gte',value:2},
      {variable:'level:keyCount',op:'lt',value:3}
    ]})
  ]);
  const messages=[],runtime=VibeBehavior.create(valid(s),action=>messages.push(action.text));runtime.tick(0);
  runtime.dispatch([{type:'set',variable:'level:keyCount',value:1}]);
  let trace=runtime.ruleTrace();
  assert.equal(trace.version,3);assert.equal(trace.entries.length,1);
  assert.deepEqual(trace.entries[0],{
    ruleId:'openDoor',name:'openDoor',event:{type:'change',variable:'level:keyCount'},result:'condition-fail',
    conditions:[{variable:'level:keyCount',op:'gte',actual:'1',expected:'2',passed:false}],truncated:false,shortCircuited:true
  });
  assert.deepEqual(messages,[]);
  assert.equal(Object.hasOwn(runtime.snapshot(),'ruleTrace'),false,'diagnostics are not checkpoint state');

  runtime.dispatch([{type:'set',variable:'level:keyCount',value:2}]);
  trace=runtime.ruleTrace();
  assert.equal(trace.entries[0].result,'condition-pass');
  assert.equal(trace.entries[0].conditions[0].passed,true);
  assert.deepEqual(messages,['door opened']);
  for(let count=3;count<40;count++)runtime.dispatch([{type:'set',variable:'level:keyCount',value:count}]);
  assert.equal(runtime.ruleTrace().entries.length,1,'latest evaluation replaces the same rule trace');
});

test('a single failed condition does not claim later conditions were skipped',()=>{
  const s=scene([controller()],[variable('keyCount')],[
    rule('singleCondition',{type:'change',variable:'level:keyCount'},[{type:'message',text:'checked'}],{
      conditions:[{variable:'level:keyCount',op:'gte',value:2}]
    })
  ]);
  const runtime=VibeBehavior.create(valid(s),()=>{});runtime.tick(0);
  runtime.dispatch([{type:'set',variable:'level:keyCount',value:1}]);
  assert.equal(runtime.ruleTrace().entries[0].shortCircuited,false);
});

test('event diagnostics explain source, variable and signal-name filter mismatches',()=>{
  const s=scene([controller(),entity('near',{trigger}),entity('expected',{trigger})],
    [variable('keyCount'),variable('doorOpen','boolean',false)],[
      rule('start',{type:'start'},[
        {type:'set',variable:'level:doorOpen',value:true},
        {type:'emit',name:'other'}
      ]),
      rule('sourceFilter',{type:'enter',source:'expected'},[{type:'message',text:'source matched'}]),
      rule('variableFilter',{type:'change',variable:'level:keyCount'},[{type:'message',text:'variable matched'}]),
      rule('signalFilter',{type:'signal',name:'ready'},[{type:'message',text:'signal matched'}])
    ]);
  const runtime=VibeBehavior.create(valid(s),()=>{});
  runtime.tick(0,{triggers:new Set(['near'])});
  const trace=runtime.ruleTrace(),byRule=new Map(trace.entries.map(entry=>[entry.ruleId,entry]));
  assert.equal(trace.version,3);
  assert.deepEqual(byRule.get('sourceFilter'),{
    ruleId:'sourceFilter',name:'sourceFilter',event:{type:'enter'},result:'event-mismatch',conditions:[],truncated:false,shortCircuited:false,
    mismatch:{reason:'source',actual:'near',expected:'expected'}
  });
  assert.deepEqual(byRule.get('variableFilter').mismatch,{reason:'variable',actual:'level:doorOpen',expected:'level:keyCount'});
  assert.deepEqual(byRule.get('signalFilter').mismatch,{reason:'name',actual:'other',expected:'ready'});
});

test('event diagnostics replace control characters in valid signal names',()=>{
  const signalName='go\n\u0000now';
  const s=scene([controller()],[],[
    rule('start',{type:'start'},[{type:'emit',name:signalName}]),
    rule('signalMatch',{type:'signal',name:signalName},[{type:'message',text:'matched'}]),
    rule('signalFilter',{type:'signal',name:'ready'},[{type:'message',text:'mismatched'}])
  ]);
  const runtime=VibeBehavior.create(valid(s),()=>{});runtime.tick(0);
  const byRule=new Map(runtime.ruleTrace().entries.map(entry=>[entry.ruleId,entry]));
  assert.equal(byRule.get('signalMatch').event.name,'go  now');
  assert.equal(byRule.get('signalFilter').event.name,'go  now');
  assert.deepEqual(byRule.get('signalFilter').mismatch,{reason:'name',actual:'go  now',expected:'ready'});
});

test('simulation frames expose bounded rule diagnostics outside logic and visit snapshots',()=>{
  const s=scene([controller()],[variable('keyCount')],[
    rule('checkKey',{type:'change',variable:'level:keyCount'},[{type:'portal',levelId:'next'}],{conditions:[{variable:'level:keyCount',op:'gte',value:1}]})
  ]);
  const runtime=sim(s);runtime.start();
  runtime.dispatch([{type:'set',variable:'level:keyCount',value:0}]);
  runtime.dispatch([{type:'set',variable:'level:keyCount',value:1}]);
  const frame=runtime.snapshot();
  assert.equal(frame.ruleTrace.entries[0].ruleId,'checkKey');
  assert.equal(frame.ruleTrace.entries[0].result,'condition-pass');
  assert.deepEqual(frame.functionTrace,{version:1,entries:[],truncated:false,omitted:0});
  assert.equal(Object.hasOwn(frame.logic,'ruleTrace'),false);
  assert.ok(frame.visit.logic);
  assert.equal(Object.hasOwn(frame.visit,'ruleTrace'),false,'portal visit snapshots do not persist diagnostics');
  assert.equal(Object.hasOwn(frame.visit,'functionTrace'),false,'portal visit snapshots do not persist function diagnostics');
  assert.equal(Object.hasOwn(runtime.preview(),'functionTrace'),false,'pure previews do not expose runtime diagnostics');
  runtime.dispose();
});

test('component runtime diagnostics distinguish visible state, physics bodies and controller values',()=>{
  const s=scene([
    controller(),
    entity('door',{render:{shape:'box'},collider:{...collider,kind:'static'}}),
    entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}}),
    entity('group_zero',{render:{shape:'box'},collider:{...collider,kind:'static',collisionGroup:0}}),
    entity('ghost')
  ]);
  s.version=13;s.physics={gravity:0};
  s.logic={version:13,variables:[],signals:[],functions:[],stateMachines:[],rules:[
    rule('start',{type:'start'},[
      {type:'visible',target:'door',enabled:false},
      {type:'collision',target:'ball',enabled:false},
      {type:'setVelocity',target:{kind:'actor',actor:'ball'},value:[3,0,0]},
      {type:'setAngularVelocity',target:{kind:'actor',actor:'ball'},value:[0,90,-180]}
    ],{once:true})
  ]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));runtime.start();
  const frame=runtime.snapshot(),trace=frame.componentTrace,byID=new Map(trace.entries.map(entry=>[entry.id,entry]));
  assert.deepEqual(trace,{version:1,entries:trace.entries,truncated:false,omitted:0});
  assert.equal(byID.get('door').visible,false);
  assert.equal(byID.get('door').body.kind,'static');
  assert.equal(byID.get('door').body.collisionEnabled,true,'render visibility does not change collision');
  assert.equal(byID.get('door').body.collisionGroup,1);
  assert.equal(byID.get('door').body.collisionMask,-1);
  assert.equal(byID.get('ball').body.kind,'dynamic');
  assert.equal(byID.get('ball').body.collisionEnabled,false,'collision toggle is reflected in the attached body');
  assert.equal(byID.get('ball').body.collisionMask,0);
  assert.deepEqual(byID.get('ball').body.linearVelocity,[3,0,0]);
  assert.deepEqual(byID.get('ball').body.angularVelocityDegrees,[0,90,-180]);
  assert.equal(byID.get('group_zero').body.collisionGroup,0);
  assert.equal(byID.get('group_zero').body.collisionEnabled,false,'zero collision group excludes every pair');
  assert.equal(byID.get('hero').controller.grounded,true);
  assert.equal(byID.get('hero').controller.facingDegrees,0);
  assert.deepEqual(byID.get('ghost'),{id:'ghost',active:true,renderPresent:false,visible:false,body:null,controller:null,navigation:'idle'});
  assert.equal(Object.hasOwn(frame.logic,'componentTrace'),false);
  assert.equal(Object.hasOwn(runtime.preview(),'componentTrace'),false);
  if(frame.visit)assert.equal(Object.hasOwn(frame.visit,'componentTrace'),false);
  runtime.dispose();
});

test('component runtime diagnostics keep non-finite physics values out of JSON',()=>{
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}},{x:4})]);
  s.version=13;s.physics={gravity:0};
  const Original=VibePhysics.World;let world,runtime;
  VibePhysics.World=class extends Original{constructor(...args){super(...args);world=this;}};
  try {
    runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));
    world.raw.bodies.find(body=>body.position.x>3).velocity.x=Infinity;
    const ball=runtime.snapshot().componentTrace.entries.find(entry=>entry.id==='ball');
    assert.equal(ball.body.linearVelocity,null);
    assert.doesNotMatch(JSON.stringify(runtime.snapshot().componentTrace),/Infinity|NaN/);
  } finally {
    runtime?.dispose();VibePhysics.World=Original;
  }
});

test('component runtime diagnostics stay under the per-frame byte cap and report omitted actors',()=>{
  const objects=[controller()];
  for(let index=0;index<199;index++) {
    const id='actor_'+String(index).padStart(3,'0')+'_'+'x'.repeat(45);
    objects.push(entity(id,{render:{shape:'box'},collider:{...collider,kind:'static'}}));
  }
  const s=scene(objects);s.version=13;s.physics={gravity:0};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));
  const trace=runtime.snapshot().componentTrace;
  assert.ok(Buffer.byteLength(JSON.stringify(trace),'utf8')<=32*1024);
  assert.ok(trace.truncated);
  assert.equal(trace.omitted,objects.length-trace.entries.length);
  assert.ok(trace.entries.length<objects.length);
  runtime.dispose();
});

test('function call diagnostics show nested scope, arguments, changed locals and return previews only in runtime frames',()=>{
  const s=scene([controller()],[variable('observed','string','')],[rule('start',{type:'start'},[
    {type:'call',function:'outer',arguments:[{parameter:'value',value:'line\n\u0000\u0085value'}],result:'level:observed'}
  ])]);
  s.version=13;s.physics={gravity:0};s.logic={version:14,variables:s.logic.variables,signals:[],functions:[
    {id:'inner',name:'Inner\u2029Name',parameters:[{id:'input',name:'Input\u0000',type:'string'}],locals:[{id:'copy',name:'Copied\u2028',type:'string',initial:''}],returnType:'string',actions:[
      {type:'set',variable:'local:copy',value:{kind:'parameter',parameter:'input'}},
      {type:'return',value:{kind:'variable',variable:'local:copy'}}
    ]},
    {id:'outer',name:'Outer\nName',parameters:[{id:'value',name:'Value',type:'string'}],locals:[{id:'memo',name:'Memo',type:'string',initial:''}],returnType:'string',actions:[
      {type:'call',function:'inner',arguments:[{parameter:'input',value:{kind:'parameter',parameter:'value'}}],result:'local:memo'},
      {type:'return',value:{kind:'variable',variable:'local:memo'}}
    ]}
  ],stateMachines:[],rules:s.logic.rules};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));runtime.start();const frame=runtime.snapshot(),trace=frame.functionTrace;
  assert.equal(frame.logic.variables['level:observed'],'line\n\u0000\u0085value','diagnostics do not rewrite runtime values');
  assert.equal(trace.entries.length,2);
  assert.deepEqual(trace.entries[0].path.map(value=>[value.container,value.functionId]),[['world','outer'],['world','inner']]);
  assert.equal(trace.entries[0].parameters[0].value,'line   value');
  assert.equal(trace.entries[0].path[0].name,'Outer Name');assert.equal(trace.entries[0].path[1].name,'Inner Name');
  assert.equal(trace.entries[0].parameters[0].name,'Input ');assert.equal(trace.entries[0].locals[0].name,'Copied ');
  assert.doesNotMatch(JSON.stringify(trace),/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/);
  assert.equal(trace.entries[0].locals[0].value,'line   value');
  assert.equal(trace.entries[0].returnValue,'line   value');
  assert.equal(trace.entries[0].status,'returned');
  assert.equal(trace.entries[1].locals[0].value,'line   value');
  assert.equal(Object.hasOwn(frame.logic,'functionTrace'),false);
  assert.equal(Object.hasOwn(runtime.preview(),'functionTrace'),false);
  runtime.dispose();
});

test('UI function diagnostics retain the source screen and button node',()=>{
  const s=scene([controller()],[],[]);s.version=13;s.physics={gravity:0};s.logic={version:14,variables:[],signals:[],functions:[
    {id:'fromButton',name:'From button',parameters:[],locals:[],returnType:'void',actions:[{type:'wait',seconds:1}]}
  ],stateMachines:[],rules:[]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}),[],[],undefined,{deferStart:true});
  const actions=[{type:'call',function:'fromButton',arguments:[]}],origin={levelId:'room',screenId:'settings',nodeId:'save'};
  const checked=runtime.validateActions(actions);runtime.bindUIActions('room',[{screenId:origin.screenId,nodeId:origin.nodeId,actions:checked}]);
  runtime.dispatch(checked,origin);
  const trace=runtime.snapshot().functionTrace;
  assert.equal(trace.entries.length,1);assert.equal(trace.entries[0].origin.kind,'ui');
  assert.deepEqual(trace.entries[0].origin.root,{container:'ui',containerId:'settings',kind:'uiAction',id:'save'});
  runtime.dispose();
});

test('function diagnostics retain suspended task previews and remove cancelled or replaced calls',()=>{
  const s=scene([controller()],[], [rule('start',{type:'start'},[
    {type:'startTask',target:{kind:'actor',actor:'hero'},name:'worker',function:'sleep',arguments:[]}
  ])]);
  s.version=13;s.physics={gravity:0};s.logic={version:14,variables:[],signals:[],functions:[
    {id:'sleep',name:'Sleep',parameters:[],locals:[],returnType:'void',actions:[{type:'wait',seconds:1}]}
  ],stateMachines:[],rules:s.logic.rules};
  const runtime=VibeBehavior.create(VibeEngine.validate(s,[],{projectVersion:13}),()=>{});runtime.tick(0);
  let trace=runtime.functionTrace();assert.equal(trace.entries.length,1);assert.equal(trace.entries[0].status,'running');assert.equal(trace.entries[0].suspended,true);
  assert.equal(trace.entries[0].origin.kind,'task');assert.equal(trace.entries[0].origin.taskName,'worker');
  runtime.dispatch([{type:'startTask',target:{kind:'actor',actor:'hero'},name:'worker',function:'sleep',arguments:[]}]);
  trace=runtime.functionTrace();assert.equal(trace.entries.length,1,'replacement does not resurrect or retain the old active call');
  assert.equal(trace.entries[0].sequence,2);assert.equal(trace.entries[0].status,'running');
  runtime.dispatch([{type:'cancelTask',target:{kind:'actor',actor:'hero'},name:'worker'}]);
  trace=runtime.functionTrace();assert.equal(trace.entries.length,0);assert.equal(trace.truncated,false);assert.equal(trace.omitted,0);
});

test('function call diagnostic output is capped to 16 entries and 64 KiB',()=>{
  const large='界'.repeat(40),parameters=Array.from({length:8},(_,index)=>({id:'parameter_'+index,name:large,type:'string'}));
  const locals=Array.from({length:8},(_,index)=>({id:'local_'+index,name:large,type:'string',initial:large}));
  const argumentsList=parameters.map(value=>({parameter:value.id,value:large}));
  const s=scene([controller()],[], [rule('start',{type:'start'},Array.from({length:20},()=>({type:'call',function:'wide',arguments:argumentsList})))]);
  s.version=13;s.physics={gravity:0};s.logic={version:14,variables:[],signals:[],functions:[
    {id:'wide',name:large,parameters,locals,returnType:'void',actions:[{type:'return'}]}
  ],stateMachines:[],rules:s.logic.rules};
  const runtime=VibeBehavior.create(VibeEngine.validate(s,[],{projectVersion:13}),()=>{});runtime.tick(0);
  const trace=runtime.functionTrace(),encoded=JSON.stringify(trace);
  assert.equal(trace.entries.length<=16,true);assert.ok(Buffer.byteLength(encoded,'utf8')<=64*1024);
  assert.equal(trace.truncated,true);assert.ok(trace.omitted>0);
  assert.ok(trace.entries[0].sequence>trace.entries.at(-1).sequence,'newest calls remain first');
});

test('rule diagnostics cap the trace window and condition details',()=>{
  const rules=Array.from({length:30},(_,index)=>rule('rule_'+String(index).padStart(2,'0'),
    {type:'change',variable:'level:keyCount'},[{type:'message',text:'checked'}]));
  rules.push(rule('manyConditions',{type:'change',variable:'level:keyCount'},[{type:'message',text:'checked'}],{
    conditions:Array.from({length:10},()=>({variable:'level:keyCount',op:'eq',value:1}))
  }));
  const s=scene([controller()],[variable('keyCount')],rules);
  const runtime=VibeBehavior.create(valid(s),()=>{});runtime.tick(0);
  runtime.dispatch([{type:'set',variable:'level:keyCount',value:1}]);
  const trace=runtime.ruleTrace();
  assert.equal(trace.entries.length,16);
  assert.equal(trace.entries[0].ruleId,'manyConditions');
  assert.equal(trace.entries[0].conditions.length,6);
  assert.equal(trace.entries[0].truncated,true);
  assert.equal(trace.entries.at(-1).ruleId,'rule_15','oldest trace entries are discarded first');

  const value='x'.repeat(160),expected=value;
  const wideRules=Array.from({length:16},(_,index)=>rule('wide_'+String(index).padStart(2,'0'),
    {type:'change',variable:'level:label'},[{type:'message',text:'checked'}],{
      conditions:Array.from({length:6},()=>({variable:'level:label',op:'eq',value:expected}))
    }));
  const wide=VibeBehavior.create(valid(scene([controller()],[variable('label','string','')],wideRules)),()=>{});wide.tick(0);
  wide.dispatch([{type:'set',variable:'level:label',value}]);
  const wideTrace=wide.ruleTrace(),wideJSON=JSON.stringify(wideTrace);
  assert.equal(wideTrace.entries.length,16);
  assert.equal(wideTrace.entries[0].conditions[0].actual.length,40);
  assert.ok(Buffer.byteLength(wideJSON,'utf8')<64*1024,'trace remains inside enginewire diagnostics budget');
});

test('behavior budgets terminate signal cycles and numeric overflow with an actionable error',()=>{
  let s=scene([controller()],[],[rule('begin',{type:'start'},[{type:'emit',name:'again'}]),rule('loop',{type:'signal',name:'again'},[{type:'emit',name:'again'}])]);
  const original=JSON.stringify(s);assert.throws(()=>sim(s),/2,048.*loop/);assert.equal(JSON.stringify(s),original);
  s=scene([controller()],[variable('max','number',1e6)],[rule('overflow',{type:'start'},[{type:'add',variable:'level:max',value:1}])]);
  assert.throws(()=>sim(s),/범위/);
  const empty=sim(scene());empty.input({keys:[],jump:0,interact:Number.MAX_SAFE_INTEGER});assert.throws(()=>empty.advance(.02),/2,048/);
});

test('timer, enter, exit and cumulative interact inputs execute once per actual edge',()=>{
  const s=scene([controller(),entity('zone',{trigger})],[variable('enter'),variable('exit'),variable('press'),variable('timer')],[
    ...['enter','exit','interact'].map(type=>rule(type,{type,source:'zone'},[{type:'add',variable:'level:'+(type==='interact'?'press':type),value:1}])),
    rule('timer',{type:'timer',seconds:.1},[{type:'add',variable:'level:timer',value:1}]),
    rule('move',{type:'timer',seconds:.3},[{type:'move',target:'hero',value:[5,0,0]}],{once:true})]);
  const runtime=sim(s);runtime.input({keys:['KeyE'],jump:0,interact:2});step(runtime,.2);
  runtime.input({keys:[],jump:0,interact:2});step(runtime,.2);
  const v=runtime.snapshot().logic.variables;assert.equal(v['level:enter'],1);assert.equal(v['level:exit'],1);assert.equal(v['level:press'],2);assert.equal(v['level:timer'],4);
});

test('a pointer interaction pulse triggers gameplay without a keyboard key and is not replayed',()=>{
  const s=scene([controller(),entity('zone',{trigger})],[variable('press')],
    [rule('interact',{type:'interact',source:'zone'},[{type:'add',variable:'level:press',value:1}])]);
  const runtime=sim(s);
  runtime.input({keys:[],jump:0,interact:1,paused:false});step(runtime,.02);
  assert.equal(runtime.snapshot().logic.variables['level:press'],1);
  runtime.input({keys:[],jump:0,interact:1,paused:false});step(runtime,.02);
  assert.equal(runtime.snapshot().logic.variables['level:press'],1);
});

test('once, level/entity variables and visual/collision transforms restore while game scope uses incoming state',()=>{
  const s=scene([controller(),entity('door',{render:{shape:'box'},collider,trigger},{x:4})],
    [variable('shared','number',0,'game'),variable('visits'),variable('state','string','closed','entity',{owner:'door',options:['closed','open']})],[
      rule('visit',{type:'start'},[{type:'add',variable:'level:visits',value:1}]),
      rule('once',{type:'start'},[{type:'set',variable:'entity:door:state',value:'open'},{type:'set',variable:'game:shared',value:3},{type:'visible',target:'door',enabled:false},{type:'collision',target:'door',enabled:false},{type:'move',target:'door',value:[6,0,1]},{type:'rotate',target:'door',value:[0,90,0]}],{once:true})]);
  const first=sim(s).snapshot();assert.ok(first.hidden.includes('door'));
  const next=VibeSimulation.create({...valid(s),visit:{logic:first.logic},gameState:{'game:shared':7}}).snapshot();
  assert.equal(next.logic.variables['level:visits'],2);assert.equal(next.logic.variables['game:shared'],7);assert.equal(next.logic.variables['entity:door:state'],'open');
  assert.deepEqual(next.poses.find(p=>p.id==='door').p,[6,0,1]);assert.equal(next.logic.collision.door,false);
  assert.equal(sim(s).snapshot().logic.variables['level:visits'],1);
});

test('component render meshes are unit-local and logical entities emit no native geometry',()=>{
  const s=valid(scene([controller(),entity('sphere',{render:{shape:'sphere'}},{scale:2}),entity('logic',{trigger})]));
  const mesh=VibeMesh.bake(s);assert.ok(mesh.parts.find(p=>p.id==='hero'));assert.ok(!mesh.parts.some(p=>p.id==='logic'));
  const values=mesh.parts.find(p=>p.id==='sphere').vertices;let high=-Infinity;for(let i=1;i<values.length;i+=6)high=Math.max(high,values[i]);assert.ok(Math.abs(high-1)<1e-7);
});

test('component collider contact events follow the real physics contacts',()=>{
  const s=scene([controller(),entity('floor',{collider:{...collider,size:[4,.2,4],offset:[0,.1,0]}})],
    [variable('begin'),variable('end')],[rule('begin',{type:'contactBegin',source:'floor'},[{type:'add',variable:'level:begin',value:1}]),
      rule('end',{type:'contactEnd',source:'floor'},[{type:'add',variable:'level:end',value:1}]),rule('move',{type:'timer',seconds:.5},[{type:'move',target:'hero',value:[8,0,0]}],{once:true})]);
  s.objects[0].y=.25;const runtime=sim(s);step(runtime,.8);const vars=runtime.snapshot().logic.variables;
  assert.ok(vars['level:begin']>=1);assert.ok(vars['level:end']>=1);
});

test('fast collision begin event survives separation within one fixed physics tick',()=>{
  const ballCollider={...collider,kind:'dynamic',shape:'sphere',size:[.4,.4,.4],offset:[0,0,0],friction:0,bounce:1};
  const wallCollider={...collider,size:[.1,2,2],offset:[0,0,0],friction:0,bounce:1};
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:ballCollider},{x:-.5,y:2}),entity('wall',{render:{shape:'box'},collider:wallCollider},{x:0,y:2})],
    [variable('begin')],[]);
  s.version=13;s.physics={gravity:0};
  s.logic={version:12,variables:s.logic.variables,signals:[],functions:[],stateMachines:[],rules:[
    rule('launch',{type:'start'},[{type:'setVelocity',target:{kind:'actor',actor:'ball'},value:[100,0,0]}],{once:true}),
    rule('begin',{type:'contactBegin',source:'wall'},[{type:'add',variable:'level:begin',value:1}])
  ]};
  const original=VibePhysics.World.prototype.contactsForStep;
  const pairKey=pair=>[pair.bi.index,pair.bj.index].sort((a,b)=>a-b).join(':');
  const ballWall=pair=>pair.bi.shapes.some(shape=>shape instanceof CANNON.Sphere)||pair.bj.shapes.some(shape=>shape instanceof CANNON.Sphere);
  let transientContact=false,runtime,values;
  VibePhysics.World.prototype.contactsForStep=function(){
    const contacts=original.call(this),finalPairs=new Set(this.raw.contacts.map(pairKey));
    if(contacts.some(pair=>ballWall(pair)&&!finalPairs.has(pairKey(pair))))transientContact=true;
    return contacts;
  };
  try{
    runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));
    runtime.advance(1/120);
    values=runtime.snapshot().logic.variables;
  }finally{VibePhysics.World.prototype.contactsForStep=original;runtime?.dispose();}
  assert.equal(transientContact,true,'the ball-wall pair is present in the logical-tick contact union but absent from final raw contacts');
  assert.equal(values['level:begin'],1,'transient physical contact emits contactBegin');
});

test('controller contact source includes ground and emits end when jumping away',()=>{
  const s=scene([controller()],[variable('begin'),variable('end')],[
    rule('begin',{type:'contactBegin',source:'hero'},[{type:'add',variable:'level:begin',value:1}]),
    rule('end',{type:'contactEnd',source:'hero'},[{type:'add',variable:'level:end',value:1}])]);
  const runtime=sim(s);step(runtime,.15);runtime.input({keys:[],jump:1});step(runtime,.2);
  assert.ok(runtime.snapshot().logic.variables['level:begin']>=1);assert.ok(runtime.snapshot().logic.variables['level:end']>=1);
});

test('player walks off a raised platform and stays grounded on a shallow static ramp',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const ramp=entity('ramp',{collider:{...collider,size:[6,.2,4],offset:[0,0,0]}},{x:.5,y:.2,rotation:[0,0,5]});
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(scene([hero,upper,ramp]));runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p;
    assert.deepEqual(attempts.map(value=>value.result),[true],'losing upper-platform support reaches the real afterPhysics step-down path');
    assert.ok(attempts[0].x>-.6&&attempts[0].after<attempts[0].before-.1,'horizontal movement lowers the player to the shallow ramp');
    assert.ok(pose[0]>-.3,'the player continues walking after landing');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next runtime snapshot still reports grounded');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform and lands across a seam between static Box colliders',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const left=entity('left-lower',{collider:{...collider,size:[4,.2,4],offset:[0,0,0]}},{x:-2.25,y:.05});
  const right=entity('right-lower',{collider:{...collider,size:[4,.2,4],offset:[0,0,0]}},{x:1.75,y:.05});
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(scene([hero,upper,left,right]));runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p,landing=attempts.find(value=>value.result);
    assert.ok(landing,'the real afterPhysics path accepts two independently registered colliders meeting at the lower landing seam: '+JSON.stringify(attempts));
    assert.ok(landing.after<landing.before-.1,'the controller steps down onto the combined support plane');
    assert.ok(pose[0]>landing.x+.1,'horizontal input continues after crossing the support seam: '+JSON.stringify({landing,pose}));
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next fixed step reports grounded on the adjoining colliders');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform and lands across a static and bounded kinematic Box seam',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const left=entity('left-lower',{collider:{...collider,size:[4,.2,4],offset:[0,0,0]}},{x:-2.25,y:.05});
  const right=entity('right-lower',{collider:{...collider,kind:'kinematic',size:[4,.2,4],offset:[0,0,0]}},{x:1.75,y:.05});
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(scene([hero,upper,left,right]));runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p,landing=attempts.find(value=>value.result);
    assert.ok(landing,'the real afterPhysics path accepts a bounded kinematic Box adjoining a static Box: '+JSON.stringify(attempts));
    assert.ok(landing.after<landing.before-.1,'the controller descends onto the joined support plane');
    assert.ok(pose[0]>landing.x+.1,'horizontal movement continues after landing');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next fixed step reports grounded on the adjoining static and moving supports');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform and keeps moving across a static Trimesh seam',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const left=entity('left-lower',{collider:{...collider,shape:'mesh',size:[2,.2,4],offset:[0,0,0]}},{x:-1.2,y:.15,assetId:'flat-deck'});
  const right=entity('right-lower',{collider:{...collider,shape:'mesh',size:[2,.2,4],offset:[0,0,0]}},{x:.8,y:.15,assetId:'flat-deck'});
  const project=scene([hero,upper,left,right]);
  project.assets=[{id:'flat-deck',name:'flat deck',model:{name:'flat deck',vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]}}];
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    body.computeAABB();
    const supportBodies=new Set(),meshSupportBodies=new Set();
    for(const x of [body.aabb.lowerBound.x,body.position.x,body.aabb.upperBound.x])for(const z of [body.aabb.lowerBound.z,body.position.z,body.aabb.upperBound.z]){
      const hit=this.raycast(body,[0,-1,0],1.2,new CANNON.Vec3(x,body.position.y,z));
      if(hit){supportBodies.add(hit.body);if(hit.body.shapes.some(shape=>shape.type===CANNON.Shape.types.TRIMESH))meshSupportBodies.add(hit.body);}
    }
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result,supportBodyCount:supportBodies.size,meshSupportBodyCount:meshSupportBodies.size});return result;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p,landing=attempts.find(value=>value.result);
    assert.ok(landing,'the runtime afterPhysics path accepts the adjacent Trimesh landing seam: '+JSON.stringify(attempts));
    assert.equal(landing.meshSupportBodyCount,2,'the accepted runtime landing raycasts hit both independent lower Trimesh bodies, excluding the raised platform: '+JSON.stringify(landing));
    assert.ok(landing.after<landing.before-.1,'the controller descends onto the joined mesh plane');
    assert.ok(pose[0]>landing.x+.1,'horizontal input continues after landing across the mesh seam');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next fixed step remains grounded on the mesh colliders');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform and stays grounded on a complete 15-degree ramp',()=>{
  const hero=controller();hero.x=-1.2;hero.y=1.1;
  const upper=entity('upper',{collider:{...collider,size:[1.5,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.9});
  const ramp=entity('ramp',{collider:{...collider,size:[4,.2,4],offset:[0,0,0]}},{x:1.1,y:.428,rotation:[0,0,-15]});
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(scene([hero,upper,ramp]));runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p;
    assert.equal(attempts[0]?.result,true,'the full controller footprint is accepted on a 15-degree static ramp: '+JSON.stringify(attempts));
    assert.ok(attempts[0].after<attempts[0].before,'the controller lowers to the descending ramp');
    assert.ok(pose[0]>-.1,'horizontal movement continues after the ramp landing');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next runtime snapshot remains grounded on the ramp');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform and stays grounded across a shallow compound Box ramp',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const ramp=entity('ramp',{collider:{...collider,size:[3,.2,4],offset:[0,0,0],parts:[{shape:'box',size:[3,.2,4],offset:[3,0,0]}]}},{x:-1.9,y:.05,rotation:[0,0,5]});
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(scene([hero,upper,ramp]));runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p;
    assert.equal(attempts[0]?.result,true,'losing upper-platform support reaches the real afterPhysics compound step-down path');
    assert.ok(attempts[0].x>-.6&&attempts[0].after<attempts[0].before-.05,'horizontal movement lowers the player to the shallow compound ramp');
    assert.ok(pose[0]>-.3,'the player continues walking after landing');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next runtime snapshot still reports grounded');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform onto a static mesh deck and stays grounded',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const deck=entity('deck',{collider:{...collider,shape:'mesh',size:[6,.2,4],offset:[0,0,0]}},{x:.5,y:.2,assetId:'walkable-deck'});
  const project=scene([hero,upper,deck]);
  project.assets=[{id:'walkable-deck',name:'flat deck',model:{name:'flat deck',vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]}}];
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,x=body.position.x,result=original.call(this,body);
    attempts.push({x,before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p;
    assert.equal(attempts[0]?.result,true,'the real afterPhysics path accepts the registered mesh deck');
    assert.ok(attempts[0].x>-.6&&attempts[0].after<attempts[0].before-.1,'the player descends from the upper platform to the deck');
    assert.ok(pose[0]>-.3,'horizontal input continues after the mesh landing');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next runtime snapshot still reports grounded on the deck');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player walks off a raised platform onto a bounded kinematic mesh deck and stays grounded',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const ramp=entity('ramp',{collider:{...collider,kind:'kinematic',shape:'mesh',size:[6,.2,4],offset:[0,0,0]}},{x:.5,y:.2,assetId:'walkable-ramp'});
  const project=scene([hero,upper,ramp],[],[
    rule('move-ramp',{type:'start'},[{type:'tweenMove',target:'ramp',value:[.8,.3,0],seconds:1,easing:'linear'}])
  ]);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  project.assets=[{id:'walkable-ramp',name:'walkable deck',model:{name:'walkable deck',vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]}}];
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,result=original.call(this,body);
    attempts.push({before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),heroPose=snapshot.poses.find(pose=>pose.id==='hero').p,rampPose=snapshot.poses.find(pose=>pose.id==='ramp');
    assert.equal(attempts[0]?.result,true,'the real afterPhysics path accepts a complete bounded kinematic mesh footprint: '+JSON.stringify({attempts,heroPose,rampPose}));
    assert.ok(attempts[0].after<attempts[0].before,'the controller lowers from the upper platform onto the mesh deck');
    assert.ok(heroPose[0]>-.3,'horizontal movement continues after the mesh landing');
    assert.ok(rampPose.p[0]>.5&&rampPose.p[1]>.2,'the registered kinematic mesh continues to move during the user flow');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next fixed step restores grounded state on the moving mesh deck');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('player steps onto a moving mixed-collider ramp seam, keeps walking, and inherits its lift on jump',()=>{
  const angle=15*Math.PI/180,c=Math.cos(angle),s=Math.sin(angle),halfWidth=.25,halfThickness=.025,
    seam=0,start=seam-2*halfWidth*c,rampHeightAtStart=.95,rampHeightAtSeam=rampHeightAtStart-2*halfWidth*s,meshHalfWidth=2;
  const hero=controller();hero.x=start-.7;hero.y=1;
  const upper=entity('upper',{collider:{...collider,size:[2,.05,4],offset:[0,0,0]}},{x:start-1,y:.975});
  const left=entity('ramp-box',{collider:{...collider,kind:'kinematic',size:[2*halfWidth,.05,4],offset:[0,0,0]}},
    {x:start+halfWidth*c-halfThickness*s,y:rampHeightAtStart-halfWidth*s-halfThickness*c,rotation:[0,0,-15]});
  const right=entity('ramp-mesh',{collider:{...collider,kind:'kinematic',shape:'mesh',size:[2*meshHalfWidth,.05,4],offset:[0,0,0]}},
    {x:seam+meshHalfWidth*c,y:rampHeightAtSeam-meshHalfWidth*s,rotation:[0,0,-15],assetId:'mixed-ramp-mesh'});
  const project=scene([hero,upper,left,right],[],[
    rule('lift-box',{type:'timer',seconds:.35},[{type:'tweenMove',target:'ramp-box',value:[left.x,left.y+.2,left.z],seconds:1,easing:'linear'}]),
    rule('lift-mesh',{type:'timer',seconds:.35},[{type:'tweenMove',target:'ramp-mesh',value:[right.x,right.y+.2,right.z],seconds:1,easing:'linear'}])
  ]);
  project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  project.assets=[{id:'mixed-ramp-mesh',name:'flat ramp half',model:{name:'flat ramp half',
    vertices:[-1,0,-1,1,0,-1,1,0,1,-1,0,1],indices:[0,2,1,0,3,2]}}];
  const originalStepDown=VibePhysics.World.prototype.tryStepDown,originalSupportVelocity=VibePhysics.World.prototype.supportVelocity,
    attempts=[],takeoffSupports=[];let captureTakeoff=false,runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const footprint=[],minX=body.aabb.lowerBound.x,maxX=body.aabb.upperBound.x,minZ=body.aabb.lowerBound.z,maxZ=body.aabb.upperBound.z;
    for(const x of [minX,(minX+maxX)/2,maxX])for(const z of [minZ,(minZ+maxZ)/2,maxZ]){
      const hit=this.raycast(body,[0,-1,0],2,new CANNON.Vec3(x,body.position.y,z));
      if(hit)footprint.push({body:hit.body.id,kinematic:hit.body.type===CANNON.Body.KINEMATIC,
        shape:hit.body.shapes[hit.shapeIndex]?.type});
    }
    const before=body.position.y,result=originalStepDown.call(this,body);
    if(result)attempts.push({x:body.position.x,before,after:body.position.y,footprint});
    return result;
  };
  VibePhysics.World.prototype.supportVelocity=function(body,wasGrounded){
    const value=originalSupportVelocity.call(this,body,wasGrounded);
    if(captureTakeoff)takeoffSupports.push(value);
    return value;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.5);
    const walking=runtime.snapshot(),walkPose=walking.poses.find(pose=>pose.id==='hero').p,
      boxPose=walking.poses.find(pose=>pose.id==='ramp-box').p,meshPose=walking.poses.find(pose=>pose.id==='ramp-mesh').p;
    const joinedLanding=attempts.find(value=>{
      const moving=value.footprint.filter(hit=>hit.kinematic);
      return new Set(moving.map(hit=>hit.body)).size>=2&&moving.some(hit=>
        hit.shape===CANNON.Shape.types.BOX||hit.shape===CANNON.Shape.types.CONVEXPOLYHEDRON)&&
        moving.some(hit=>hit.shape===CANNON.Shape.types.TRIMESH);
    });
    assert.ok(joinedLanding,'the real afterPhysics step-down sees both registered moving ramp colliders across the full controller footprint');
    assert.ok(joinedLanding.after<joinedLanding.before-.05,'the controller descends from the raised deck to the sloped seam');
    assert.ok(walkPose[0]>seam+.3,'horizontal movement continues across the ramp after landing: '+walkPose);
    assert.ok(boxPose[1]>left.y+.02&&meshPose[1]>right.y+.02,'both kinematic ramp halves move during the player flow');
    assert.equal(walking.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the controller remains grounded on the moving ramp seam');

    runtime.input({keys:[],jump:1});captureTakeoff=true;step(runtime,.1);captureTakeoff=false;
    const jumped=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    const takeoffSupport=takeoffSupports.find(value=>value&&value.y>.1);
    assert.ok(takeoffSupport,'jump reads upward contact velocity from the moving mixed-collider ramp: '+JSON.stringify(takeoffSupports));
    assert.ok(jumped[1]>walkPose[1]+.4,'the controller leaves the moving ramp with its jump and support lift: '+walkPose+' -> '+jumped);
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=originalStepDown;VibePhysics.World.prototype.supportVelocity=originalSupportVelocity;
  }
});

test('player lands on a moving Capsule support, walks with it, and inherits its lift on jump',()=>{
  const hero=controller();hero.x=-1.4;hero.y=8.8;
  const upper=entity('upper',{collider:{...collider,size:[1.6,.1,2],offset:[0,0,0]}},{x:-2.1,y:8.65});
  const capsule=entity('capsule',{collider:{...collider,kind:'kinematic',shape:'capsule',size:[8,8,8],offset:[0,0,0]}},{x:-.4,y:4.7});
  const project=scene([hero,upper,capsule],[],[
    rule('lift',{type:'start'},[{type:'tweenMove',target:'capsule',value:[-.4,4.9,0],seconds:1,easing:'linear'}]),
    rule('roll',{type:'start'},[{type:'tweenRotate',target:'capsule',value:[0,0,1],seconds:1,easing:'linear'}])
  ]);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  const original=VibePhysics.World.prototype.tryStepDown,originalSupport=VibePhysics.World.prototype.supportVelocity,
    originalAddAffine=VibePhysics.World.prototype.addAffine,
    attempts=[],takeoffSupports=[];let capsuleBodyId=null,captureTakeoff=false,runtime;
  VibePhysics.World.prototype.addAffine=function(spec,...args){
    const body=originalAddAffine.call(this,spec,...args);
    if(spec?.kind==='kinematic'&&spec?.shape==='capsule')capsuleBodyId=body.id;
    return body;
  };
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,hit=this.raycast(body,[0,-1,0],2),result=original.call(this,body);
    attempts.push({x:body.position.x,before,after:body.position.y,result,hit:hit&&{body:hit.body.id,shape:hit.body.shapes[hit.shapeIndex]?.type,normal:hit.normal,point:hit.point}});return result;
  };
  VibePhysics.World.prototype.supportVelocity=function(body,wasGrounded){
    const value=originalSupport.call(this,body,wasGrounded);
    if(captureTakeoff)takeoffSupports.push(value);return value;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.6);
    const walking=runtime.snapshot(),walkPose=walking.poses.find(value=>value.id==='hero').p,
      capsulePose=walking.poses.find(value=>value.id==='capsule').p,
      grounded=walking.componentTrace.entries.find(value=>value.id==='hero').controller.grounded;
    assert.ok(capsuleBodyId!==null&&attempts.some(value=>value.result&&value.hit?.body===capsuleBodyId&&value.hit.shape===CANNON.Shape.types.CONVEXPOLYHEDRON),'the real afterPhysics path accepts a step-down on the moving Capsule convex shape: '+JSON.stringify({capsuleBodyId,attempts,walkPose,capsulePose}));
    assert.ok(walkPose[0]>-.4,'horizontal input continues after landing on the Capsule: '+walkPose);
    assert.ok(capsulePose[1]>4.7,'the Capsule support moved during the player flow');
    assert.equal(grounded,true,'the player remains grounded on the moving Capsule: '+JSON.stringify({attempts,walkPose,capsulePose}));
    runtime.input({keys:[],jump:1});captureTakeoff=true;step(runtime,.1);captureTakeoff=false;
    const jumped=runtime.snapshot().poses.find(value=>value.id==='hero').p,
      support=takeoffSupports.find(value=>value&&value.y>.1);
    assert.ok(support,'jump inherits vertical velocity from the kinematic Capsule: '+JSON.stringify(takeoffSupports));
    assert.ok(jumped[1]>walkPose[1]+.4,'the player jumps from the moving Capsule with its lift: '+walkPose+' -> '+jumped);
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;VibePhysics.World.prototype.supportVelocity=originalSupport;VibePhysics.World.prototype.addAffine=originalAddAffine;
  }
});

test('player lands on a moving cylinder cap, walks with it, and inherits its lift on jump',()=>{
  const hero=controller();hero.x=-1.4;hero.y=8.8;
  const upper=entity('upper',{collider:{...collider,size:[1.6,.1,2],offset:[0,0,0]}},{x:-2.1,y:8.65});
  const cylinder=entity('cylinder',{collider:{...collider,kind:'kinematic',shape:'cylinder',size:[4,7.6,4],offset:[0,0,0]}},{x:1,y:4.65});
  const project=scene([hero,upper,cylinder],[],[
    rule('lift',{type:'start'},[{type:'tweenMove',target:'cylinder',value:[1,4.85,0],seconds:1,easing:'linear'}]),
    rule('roll',{type:'start'},[{type:'tweenRotate',target:'cylinder',value:[0,0,1],seconds:1,easing:'linear'}])
  ]);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  const originalSupport=VibePhysics.World.prototype.supportVelocity,originalAddAffine=VibePhysics.World.prototype.addAffine,
    takeoffSupports=[];let cylinderBodyId=null,captureTakeoff=false,runtime;
  VibePhysics.World.prototype.addAffine=function(spec,...args){
    const body=originalAddAffine.call(this,spec,...args);
    if(spec?.kind==='kinematic'&&spec?.shape==='cylinder')cylinderBodyId=body.id;
    return body;
  };
  VibePhysics.World.prototype.supportVelocity=function(body,wasGrounded){
    const value=originalSupport.call(this,body,wasGrounded);
    if(captureTakeoff)takeoffSupports.push(value);return value;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.6);
    const walking=runtime.snapshot(),walkPose=walking.poses.find(value=>value.id==='hero').p,
      cylinderPose=walking.poses.find(value=>value.id==='cylinder').p,
      grounded=walking.componentTrace.entries.find(value=>value.id==='hero').controller.grounded;
    assert.ok(cylinderBodyId!==null,'the real runtime creates the authored kinematic Cylinder body');
    assert.ok(walkPose[0]>-.4,'horizontal input continues after landing on the Cylinder: '+walkPose);
    assert.ok(cylinderPose[1]>4.7&&Math.abs(walkPose[1]-(cylinderPose[1]+3.8))<.04,'the moving Cylinder cap carries the controller at its surface: '+JSON.stringify({walkPose,cylinderPose}));
    assert.equal(grounded,true,'the player remains grounded on the moving Cylinder');
    runtime.input({keys:[],jump:1});captureTakeoff=true;step(runtime,.1);captureTakeoff=false;
    const jumped=runtime.snapshot().poses.find(value=>value.id==='hero').p,
      support=takeoffSupports.find(value=>value&&value.y>.1);
    assert.ok(support,'jump inherits vertical velocity from the kinematic Cylinder: '+JSON.stringify(takeoffSupports));
    assert.ok(jumped[1]>walkPose[1]+.4,'the player jumps from the moving Cylinder with its lift: '+walkPose+' -> '+jumped);
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.supportVelocity=originalSupport;VibePhysics.World.prototype.addAffine=originalAddAffine;
  }
});

test('player steps down onto a slow kinematic platform and keeps moving with it',()=>{
  const hero=controller();hero.x=-1.2;hero.y=.4;
  const upper=entity('upper',{collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:-1.5,y:.2});
  const platform=entity('platform',{collider:{...collider,kind:'kinematic',size:[6,.2,4],offset:[0,0,0]}},{x:-1.5,y:.15});
  const project=scene([hero,upper,platform],[],[
    rule('slide',{type:'start'},[{type:'tweenMove',target:'platform',value:[-1,.15,0],seconds:1,easing:'linear'}]),
    rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:[0,5,0],seconds:1,easing:'linear'}])
  ]);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  const original=VibePhysics.World.prototype.tryStepDown,attempts=[];let runtime;
  VibePhysics.World.prototype.tryStepDown=function(body){
    const before=body.position.y,result=original.call(this,body);
    attempts.push({before,after:body.position.y,result});return result;
  };
  try{
    runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,.4);
    const snapshot=runtime.snapshot(),heroPose=snapshot.poses.find(pose=>pose.id==='hero').p,platformPose=snapshot.poses.find(pose=>pose.id==='platform');
    assert.equal(attempts[0]?.result,true,'the real afterPhysics path accepts the bounded moving support');
    assert.ok(attempts[0].after<attempts[0].before-.1,'the controller steps down to the lower platform');
    assert.ok(heroPose[0]>-.3,'the controller continues horizontal movement after landing');
    assert.ok(platformPose.p[0]>-1.4,'the platform continued translating during the user flow');
    assert.ok(Math.abs(platformPose.q[1])>.01,'the platform continued rotating during the user flow');
    assert.equal(snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the next fixed step restores grounded state on the kinematic platform');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.tryStepDown=original;
  }
});

test('non-rigid affine kinematic collider updates mark step-down unsafe after clearing velocities',()=>{
  const parent=entity('parent',{}, {scale3:[2,1,1]});
  const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[4,.2,4],offset:[0,0,0]}},{parentId:'parent',y:.65});
  const project=scene([parent,platform],[],[
    rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:[0,30,0],seconds:1,easing:'linear'}])
  ]);project.version=12;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  const original=VibePhysics.World.prototype.markKinematicStepDownUnsafe,marks=[];let runtime;
  VibePhysics.World.prototype.markKinematicStepDownUnsafe=function(body){
    marks.push({linear:[body.velocity.x,body.velocity.y,body.velocity.z],angular:[body.angularVelocity.x,body.angularVelocity.y,body.angularVelocity.z]});
    return original.call(this,body);
  };
  try{
    runtime=sim(project);runtime.advance(1/120);
    assert.ok(marks.length>0,'a rotated child beneath nonuniform parent scale uses the non-rigid affine sync path');
    assert.deepEqual(marks[0],{linear:[0,0,0],angular:[0,0,0]},'the unsafe mark covers the zero-velocity affine update');
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.markKinematicStepDownUnsafe=original;
  }
});

test('controller can jump while moving uphill on a supported slope',()=>{
  const angle=15*Math.PI/180,rampY=4*Math.sin(angle)-.1*Math.cos(angle);
  const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:-5});
  const ramp=entity('ramp',{render:{shape:'box'},collider:{...collider,size:[8,.2,16],offset:[0,0,0]}},{y:rampY,rotation:[0,0,15]});
  const runtime=sim(scene([hero,ramp]));runtime.input({keys:['KeyD'],jump:0});step(runtime,1);
  const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
  runtime.input({keys:['KeyD'],jump:1});step(runtime,.2);
  const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
  assert.ok(before[0]>-2&&after[0]>before[0],'controller continued uphill: '+before+' -> '+after);
  assert.ok(after[1]-before[1]>.5,'jump took off from the slope instead of following its incline: '+before+' -> '+after);
});

test('controller can traverse and jump from a supported 60-degree slope',()=>{
  const degrees=60,angle=degrees*Math.PI/180,rampY=8*Math.sin(angle)-.1*Math.cos(angle);
  const run=jump=>{
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:-9});
    const ramp=entity('ramp',{render:{shape:'box'},collider:{...collider,size:[16,.2,16],offset:[0,0,0]}},{y:rampY,rotation:[0,0,degrees]});
    const runtime=sim(scene([hero,ramp]));runtime.input({keys:['KeyD'],jump:0});step(runtime,1.2);
    const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    runtime.input({keys:[],jump:jump?1:0});step(runtime,.2);
    const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    runtime.dispose();return {before,rise:after[1]-before[1]};
  };
  const noJump=run(false),jumped=run(true);
  assert.ok(jumped.before[0]>-5,'controller traversed the steep slope: '+jumped.before);
  assert.ok(jumped.rise>noJump.rise+.5,'jump adds vertical takeoff beyond released-input slope motion: '+noJump.rise+' vs '+jumped.rise);
});

test('controller climbs and jumps from a vertically moving 15-degree kinematic slope',()=>{
  function climb(moving){
    const angle=15*Math.PI/180,rampY=4*Math.sin(angle)-.1*Math.cos(angle);
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:-5});
    const ramp=entity('ramp',{render:{shape:'box'},collider:{...collider,kind:moving?'kinematic':'static',size:[8,.2,16],offset:[0,0,0]}},{y:rampY,rotation:[0,0,15]});
    const rules=moving?[rule('rise',{type:'start'},[{type:'tweenMove',target:'ramp',value:[0,rampY+.3,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,ramp],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const originalDrive=VibePhysics.World.prototype.drive,originalSupport=VibePhysics.World.prototype.supportVelocity;
    let captureTakeoff=false,zeroTakeoff=false,takeoffSupport,clearedAtTakeoff=false,runtime;
    VibePhysics.World.prototype.supportVelocity=function(body){
      const value=originalSupport.call(this,body);
      if(captureTakeoff){captureTakeoff=false;takeoffSupport=value;}
      return value;
    };
    VibePhysics.World.prototype.drive=function(body,vx,vz,dt){
      if(zeroTakeoff){zeroTakeoff=false;body.velocity.set(0,0,0);clearedAtTakeoff=true;}
      return originalDrive.call(this,body,vx,vz,dt);
    };
    try{
      runtime=sim(project);runtime.input({keys:['KeyD'],jump:0});step(runtime,1);
      const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      runtime.input({keys:['KeyD'],jump:1});captureTakeoff=true;zeroTakeoff=true;step(runtime,.1);
      const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      return {before,support:takeoffSupport,rise:after[1]-before[1],clearedAtTakeoff};
    }finally{
      runtime?.dispose();VibePhysics.World.prototype.drive=originalDrive;VibePhysics.World.prototype.supportVelocity=originalSupport;
    }
  }
  const stationary=climb(false),moving=climb(true);
  assert.ok(stationary.before[0]>-2.5&&moving.before[0]>-2.5,'controller moved uphill on both ramps: '+stationary.before+' vs '+moving.before);
  assert.ok(stationary.clearedAtTakeoff&&moving.clearedAtTakeoff,'both takeoffs start with no accumulated linear velocity');
  assert.ok(Math.abs(stationary.support.y)<1e-9,'static slope has no vertical support velocity: '+stationary.support);
  assert.ok(moving.support.y>.25,'kinematic slope reports upward contact velocity: '+moving.support);
  assert.ok(stationary.rise>.5&&moving.rise>.5,'both jumps left the slope: '+stationary.rise+' vs '+moving.rise);
  assert.ok(moving.rise>stationary.rise+.02,'jump inherits the kinematic slope velocity from rest: '+stationary.rise+' vs '+moving.rise);
});

test('controller inherits vertical velocity from a moving kinematic platform when jumping',()=>{
  function jumpRise(moving){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{y:.4});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:.3});
    const rules=moving?[rule('rise',{type:'start'},[{type:'tweenMove',target:'platform',value:[0,.8,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.4);
    const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    runtime.input({keys:[],jump:1});step(runtime,.1);
    const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    runtime.dispose();return after[1]-before[1];
  }
  const stationary=jumpRise(false),moving=jumpRise(true);
  assert.ok(moving>stationary+.025,'jump inherits the platform\'s upward velocity: '+stationary+' vs '+moving);
});

test('controller inherits mean velocity from two adjoining moving supports when jumping',()=>{
  const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{y:.4});
  const left=entity('left-platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[2,.2,4],offset:[0,0,0]}},{x:-1,y:.3});
  const right=entity('right-platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[2,.2,4],offset:[0,0,0]}},{x:1,y:.3});
  const originalSupport=VibePhysics.World.prototype.supportVelocity,originalDrive=VibePhysics.World.prototype.drive;
  let injectMotion=false,captureSupport=false,captureDrive=false,supportVelocity=null,driveCommand=null,supportCount=0,runtime;
  VibePhysics.World.prototype.supportVelocity=function(body){
    if(injectMotion){
      const supports=this.raw.bodies.filter(value=>value.type===CANNON.Body.KINEMATIC).sort((a,b)=>a.position.x-b.position.x);
      supports[0].velocity.x=2;supports[1].velocity.x=.5;injectMotion=false;
      supportCount=new Set(this.raw.contacts.flatMap(contact=>{
        if(contact.bi===body&&contact.bj.type===CANNON.Body.KINEMATIC)return [contact.bj];
        if(contact.bj===body&&contact.bi.type===CANNON.Body.KINEMATIC)return [contact.bi];
        return [];
      })).size;
    }
    const value=originalSupport.call(this,body);
    if(captureSupport){captureSupport=false;supportVelocity=value;}
    return value;
  };
  VibePhysics.World.prototype.drive=function(body,vx,vz,dt){
    if(captureDrive){captureDrive=false;driveCommand={x:vx,z:vz};}
    return originalDrive.call(this,body,vx,vz,dt);
  };
  try{
    runtime=sim(scene([hero,left,right]));runtime.input({keys:[],jump:0});step(runtime,.4);
    assert.equal(runtime.snapshot().componentTrace.entries.find(value=>value.id==='hero').controller.grounded,true,'the player is grounded on both adjoining supports before takeoff');
    injectMotion=true;captureSupport=true;captureDrive=true;runtime.input({keys:[],jump:1});step(runtime,1/60);
    assert.equal(supportCount,2,'both adjacent kinematic support bodies contribute contacts');
    assert.ok(supportVelocity&&Math.abs(supportVelocity.x-1.25)<.15,'takeoff support velocity is the contact-weighted mean of both bodies: '+JSON.stringify(supportVelocity));
    assert.ok(driveCommand&&Math.abs(driveCommand.x-1.25)<.15,'runtime movement drive consumes the same averaged horizontal support velocity: '+JSON.stringify(driveCommand));
  }finally{
    runtime?.dispose();VibePhysics.World.prototype.drive=originalDrive;VibePhysics.World.prototype.supportVelocity=originalSupport;
  }
});

test('controller follows a moving kinematic platform while grounded',()=>{
  function carriedDistance(moving){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{y:.4});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:.3});
    const rules=moving?[rule('slide',{type:'start'},[{type:'tweenMove',target:'platform',value:[1,0,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.5);
    const heroX=runtime.snapshot().poses.find(pose=>pose.id==='hero').p[0];
    const platformX=runtime.snapshot().poses.find(pose=>pose.id==='platform').p[0];
    runtime.dispose();return {heroX,platformX};
  }
  const stationary=carriedDistance(false),moving=carriedDistance(true);
  assert.ok(moving.platformX>.45,'platform moved during the grounded test: '+moving.platformX);
  assert.ok(moving.heroX>stationary.heroX+.2,'controller is carried by the platform: '+stationary.heroX+' vs '+moving.heroX);
});

test('controller follows the contact-point velocity of a rotating kinematic platform',()=>{
  function carriedZ(rotating){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:2,y:.4});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:.3});
    const rules=rotating?[rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:[0,90,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.5);
    const z=runtime.snapshot().poses.find(pose=>pose.id==='hero').p[2];runtime.dispose();return z;
  }
  const stationary=carriedZ(false),rotating=carriedZ(true);
  assert.ok(rotating<stationary-.2,'controller follows the rotating platform tangentially: '+stationary+' vs '+rotating);
});

test('controller inherits averaged contact velocity from a compound rotating platform',()=>{
  function jump(rotating){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:1,y:.4});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[2,.2,6],offset:[0,0,0],parts:[{shape:'box',size:[2,.2,6],offset:[2,0,0]}]}},{y:.3});
    const rules=rotating?[rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:[0,90,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const originalDrive=VibePhysics.World.prototype.drive,originalSupport=VibePhysics.World.prototype.supportVelocity;
    let captureTakeoff=false,isolateTakeoff=false,takeoffSupport=null,takeoffCommand=null,runtime;
    VibePhysics.World.prototype.supportVelocity=function(body){
      const value=originalSupport.call(this,body);
      if(captureTakeoff){captureTakeoff=false;takeoffSupport=value;}
      return value;
    };
    VibePhysics.World.prototype.drive=function(body,vx,vz,dt){
      if(isolateTakeoff){
        isolateTakeoff=false;body.velocity.x=0;body.velocity.z=0;takeoffCommand=[vx,vz];
        return originalDrive.call(this,body,vx,vz,dt);
      }
      return originalDrive.call(this,body,vx,vz,dt);
    };
    try{
      runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.4);
      const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      runtime.input({keys:[],jump:1});captureTakeoff=true;isolateTakeoff=true;step(runtime,.1);
      const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      return {support:takeoffSupport,command:takeoffCommand,rise:after[1]-before[1]};
    }finally{
      runtime?.dispose();VibePhysics.World.prototype.drive=originalDrive;VibePhysics.World.prototype.supportVelocity=originalSupport;
    }
  }
  const stationary=jump(false),rotating=jump(true);
  assert.ok(stationary.rise>.5&&rotating.rise>.5,'both controllers leave the compound support: '+stationary.rise+' vs '+rotating.rise);
  assert.ok(Math.abs(stationary.command[0])+Math.abs(stationary.command[1])<1e-9,'a stationary compound support adds no tangential takeoff velocity: '+stationary.command);
  assert.ok(rotating.support&&Math.hypot(rotating.support.x,rotating.support.z)>.05,'the rotating compound support has contact-point motion: '+rotating.support);
  assert.ok(Math.hypot(rotating.command[0],rotating.command[1])>.05,'jump inherits the compound support contact velocity: '+rotating.command);
});

test('controller inherits tangential contact velocity when jumping from a rotating kinematic platform',()=>{
  function jump(rotating){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:2,y:.4});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:.3});
    const rules=rotating?[rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:[0,90,0],seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const originalDrive=VibePhysics.World.prototype.drive,originalSupport=VibePhysics.World.prototype.supportVelocity;
    let isolateTakeoff=false,captureSupport=false,takeoff=null,takeoffSupport=null,runtime;
    VibePhysics.World.prototype.supportVelocity=function(body,wasGrounded){
      const value=originalSupport.call(this,body,wasGrounded);
      if(captureSupport){captureSupport=false;takeoffSupport=value;}
      return value;
    };
    VibePhysics.World.prototype.drive=function(body,vx,vz,dt){
      if(isolateTakeoff){
        isolateTakeoff=false;body.velocity.x=0;body.velocity.z=0;
        takeoff={before:[body.velocity.x,body.velocity.z],command:[vx,vz]};
        originalDrive.call(this,body,vx,vz,dt);return;
      }
      return originalDrive.call(this,body,vx,vz,dt);
    };
    try{
      runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.4);
      const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      runtime.input({keys:[],jump:1});captureSupport=true;isolateTakeoff=true;step(runtime,.1);
      const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      return {beforeVelocity:takeoff.before,command:takeoff.command,support:takeoffSupport,
        delta:[after[0]-before[0],after[2]-before[2]],rise:after[1]-before[1]};
    }finally{
      runtime?.dispose();VibePhysics.World.prototype.drive=originalDrive;VibePhysics.World.prototype.supportVelocity=originalSupport;
    }
  }
  const stationary=jump(false),rotating=jump(true);
  assert.ok(stationary.rise>.5&&rotating.rise>.5,'both controllers jumped from their platforms: '+stationary.rise+' vs '+rotating.rise);
  assert.deepEqual(stationary.beforeVelocity,[0,0]);assert.deepEqual(rotating.beforeVelocity,[0,0],'remove any pre-jump carry before observing takeoff');
  assert.ok(Math.abs(stationary.command[0])+Math.abs(stationary.command[1])<1e-9,'stationary support adds no takeoff motion: '+stationary.command);
  assert.ok(rotating.command[1]<stationary.command[1]-.05,'jump tick applies the rotating support tangent: '+stationary.command+' vs '+rotating.command);
  const expectedCarry=Math.hypot(rotating.support?.x??0,rotating.support?.z??0)*.1;
  assert.ok(rotating.support&&Math.hypot(...rotating.delta)>expectedCarry*.5,
    'the jump carries the full contact-point tangent from rest: '+JSON.stringify({support:rotating.support,delta:rotating.delta}));
  assert.ok(Math.hypot(...rotating.delta)>Math.hypot(...stationary.delta)+.15,
    'the rotating support moves the jump tangentially: '+stationary.delta+' vs '+rotating.delta);
});

test('controller inherits vertical contact velocity when jumping from pitching and rolling kinematic platforms',()=>{
  function jump(axis,angle,offset){
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{y:.4,...offset});
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:.3});
    const rotation=axis==='x'?[angle,0,0]:[0,0,angle];
    const rules=angle?[rule('turn',{type:'start'},[{type:'tweenRotate',target:'platform',value:rotation,seconds:1,easing:'linear'}])]:[];
    const project=scene([hero,platform],[],rules);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const originalDrive=VibePhysics.World.prototype.drive,originalSupport=VibePhysics.World.prototype.supportVelocity;
    let captureTakeoff=false,zeroTakeoff=false,takeoffSupport,clearedAtTakeoff=false,runtime;
    VibePhysics.World.prototype.supportVelocity=function(body){
      const value=originalSupport.call(this,body);
      if(captureTakeoff){captureTakeoff=false;takeoffSupport=value;}
      return value;
    };
    VibePhysics.World.prototype.drive=function(body,vx,vz,dt){
      if(zeroTakeoff){zeroTakeoff=false;body.velocity.set(0,0,0);clearedAtTakeoff=true;}
      return originalDrive.call(this,body,vx,vz,dt);
    };
    try{
      runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.4);
      const before=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      runtime.input({keys:[],jump:1});captureTakeoff=true;zeroTakeoff=true;step(runtime,.1);
      const after=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
      return {support:takeoffSupport,rise:after[1]-before[1],clearedAtTakeoff};
    }finally{
      runtime?.dispose();VibePhysics.World.prototype.drive=originalDrive;VibePhysics.World.prototype.supportVelocity=originalSupport;
    }
  }
  const stationary=jump('x',0,{z:2.5}),pitching=jump('x',-20,{z:2.5}),rolling=jump('z',20,{x:2.5});
  assert.ok(stationary.clearedAtTakeoff&&pitching.clearedAtTakeoff&&rolling.clearedAtTakeoff,'takeoff begins with no accumulated linear velocity');
  assert.ok(Math.abs(stationary.support.y)<1e-9,'stationary control has no vertical support velocity: '+stationary.support);
  assert.ok(pitching.support.y>.5&&rolling.support.y>.5,'pitch and roll have upward contact-point velocity: '+pitching.support+' vs '+rolling.support);
  assert.ok(pitching.rise>stationary.rise+.05,'pitch velocity increases takeoff height from zero: '+stationary.rise+' vs '+pitching.rise);
  assert.ok(rolling.rise>stationary.rise+.05,'roll velocity increases takeoff height from zero: '+stationary.rise+' vs '+rolling.rise);
});

test('controller climbs stairs up to 0.30 m with a supported landing and stops above its limit',()=>{
  const stair=(id,index,height)=>entity(id,{render:{shape:'box'},collider:{...collider,size:[.5,height,4],offset:[0,height/2,0]}},{x:.75+index*.5});
  const steps=[.3,.45,.6,.75].map((height,index)=>stair('step'+index,index,height));
  steps.push(entity('landing',{render:{shape:'box'},collider:{...collider,size:[2,.2,4],offset:[0,.1,0]}},{x:3,y:.55}));
  const climb=sim(scene([controller(),...steps]));climb.input({keys:['KeyD'],jump:0});step(climb,1.2);
  const climbed=climb.snapshot().poses.find(pose=>pose.id==='hero').p;
  assert.ok(climbed[0]>2.7,'controller crossed the stairs: '+climbed);
  assert.ok(climbed[1]>.65,'controller reached the supported top landing: '+climbed);

  const wall=entity('wall',{render:{shape:'box'},collider:{...collider,size:[.5,.304,4],offset:[0,.152,0]}},{x:.75});
  const blocked=sim(scene([controller(),wall]));blocked.input({keys:['KeyD'],jump:0});step(blocked,.9);
  const stopped=blocked.snapshot().poses.find(pose=>pose.id==='hero').p;
  assert.ok(stopped[0]<.3,'controller did not auto-step over a wall taller than 0.3 m: '+stopped);
});

test('controller descends supported steps up to 0.30 m without dropping between them',()=>{
  const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:2,y:.9});
  const platform=entity('platform',{render:{shape:'box'},collider:{...collider,size:[3,.2,4],offset:[0,0,0]}},{x:1.5,y:.8});
  const stair=(id,x,height)=>entity(id,{render:{shape:'box'},collider:{...collider,size:[.5,height,4],offset:[0,height/2,0]}},{x});
  const runtime=sim(scene([hero,platform,stair('stepA',-.25,.6),stair('stepB',-.75,.3)]));
  let maxGap=0,maxGapAt=null;
  for(let frame=0;frame<180;frame++){
    runtime.input({keys:['KeyA'],jump:0});runtime.advance(1/120);
    const foot=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    const supportedHeight=foot[0]>=-.3?.9:foot[0]>=-.8?.6:foot[0]>=-1.28?.3:0;
    const gap=Math.abs(foot[1]-supportedHeight);
    if(gap>maxGap){maxGap=gap;maxGapAt=foot;}
  }
  const final=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
  runtime.dispose();
  assert.ok(final[0]<-2,'controller traversed both descending steps: '+final);
  assert.ok(Math.abs(final[1])<.04,'controller landed on the lower floor: '+final);
  assert.ok(maxGap<.08,'controller stayed close to each support instead of free-falling between steps: '+maxGap+' at '+maxGapAt);
});

test('controller falls naturally across a wide horizontal gap',()=>{
  const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:.5,y:.9});
  const upper=entity('upper',{render:{shape:'box'},collider:{...collider,size:[2,.2,4],offset:[0,0,0]}},{y:.8});
  const lower=entity('lower',{render:{shape:'box'},collider:{...collider,size:[2,.2,4],offset:[0,0,0]}},{x:-4,y:.5});
  const runtime=sim(scene([hero,upper,lower]));
  let gapSamples=0,minGapFoot=Infinity;
  for(let frame=0;frame<120;frame++){
    runtime.input({keys:['KeyA'],jump:0});runtime.advance(1/120);
    const foot=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    if(foot[0]>-2.1&&foot[0]<-1.9){gapSamples++;minGapFoot=Math.min(minGapFoot,foot[1]);}
  }
  runtime.dispose();
  assert.ok(gapSamples>0,'the controller crossed the open gap');
  assert.ok(minGapFoot<.85,'the controller began falling while unsupported in the gap: '+minGapFoot);
});

test('controller can jump on the first frame after snapping down a static step',()=>{
  const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{x:2,y:.9});
  const platform=entity('platform',{render:{shape:'box'},collider:{...collider,size:[3,.2,4],offset:[0,0,0]}},{x:1.5,y:.8});
  const step=entity('step',{render:{shape:'box'},collider:{...collider,size:[.5,.6,4],offset:[0,.3,0]}},{x:-.25});
  const runtime=sim(scene([hero,platform,step]));
  let snapped=null;
  for(let frame=0;frame<120;frame++){
    runtime.input({keys:['KeyA'],jump:0});runtime.advance(1/120);
    const foot=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
    if(foot[0]<-.3&&Math.abs(foot[1]-.6)<1e-8){snapped=foot;break;}
  }
  assert.ok(snapped,'the controller reached the lower step');
  runtime.input({keys:[],jump:1});runtime.advance(1/120);
  const jumped=runtime.snapshot().poses.find(pose=>pose.id==='hero').p;
  runtime.dispose();
  assert.ok(jumped[1]>snapped[1]+.02,'jump input is accepted immediately after the snap: '+snapped+' -> '+jumped);
});

test('natural-language key and door recipe is playable with movement and E and leaves authored data unchanged',()=>{
  const initial={version:1,name:'기본',theme:'grove',goal:0,speed:4,objects:[{id:'hero',type:'player',name:'주인공',x:0,y:0,z:0,scale:1},{id:'exit',type:'gate',name:'출구',x:10,y:0,z:5,scale:1}]};
  const s=VibeCommands.plan('열쇠와 문을 만들어 줘',initial).scene,before=JSON.stringify(s);
  const locked=structuredClone(s);locked.objects[0].x=4;const r0=sim(locked);r0.input({keys:['KeyE'],jump:0});step(r0,.05);assert.match(r0.snapshot().status.message,/잠겼/);
  const runtime=sim(s);runtime.input({keys:['KeyD'],jump:0});step(runtime,1.08);runtime.input({keys:['KeyE'],jump:0});step(runtime,.05);
  const frame=runtime.snapshot();assert.equal(frame.logic.variables['level:has_key'],true);assert.equal(frame.logic.variables['entity:door:door_state_door'],'open');assert.equal(frame.logic.collision.door,false);assert.match(frame.status.message,/열었습니다/);
  assert.equal(JSON.stringify(s),before);assert.equal(initial.objects.length,2);
});

test('natural-language variables, rules and component edits validate atomically',()=>{
  let s=scene();s=VibeCommands.plan('숫자 변수 score를 0으로 추가해 줘',s).scene;
  s=VibeCommands.plan('시작하면 변수 score를 1 증가시켜 줘',s).scene;assert.equal(sim(s).snapshot().logic.variables['level:score'],1);
  const before=JSON.stringify(s);assert.throws(()=>VibeCommands.plan('변수 score를 삭제해 줘',s));assert.equal(JSON.stringify(s),before);
  s=VibeCommands.plan('엔티티를 추가해 줘',s).scene;s=VibeCommands.plan('선택한 엔티티에 감지 컴포넌트를 추가해 줘',s,'entity').scene;assert.deepEqual(s.objects.at(-1).components.trigger,trigger);
  s=VibeCommands.plan('규칙 rule를 삭제해 줘',s).scene;s=VibeCommands.plan('변수 score의 초기값을 10으로 설정해 줘',s).scene;assert.equal(s.logic.variables[0].initial,10);
  s=VibeCommands.plan('이동 속도를 8로 설정해 줘',s).scene;assert.equal(s.speed,8);assert.equal(s.objects[0].components.controller.speed,8);
  s=VibeCommands.plan('선택한 엔티티의 컨트롤러 컴포넌트 속도를 3으로 설정해 줘',s,'hero').scene;assert.equal(s.speed,3);assert.equal(s.objects[0].components.controller.speed,3);
});

test('portal actions capture typed state and win/lose actions terminate custom gameplay',()=>{
  const s=scene([controller()],[variable('key','boolean',false,'game')],[rule('travel',{type:'start'},[
    {type:'toggle',variable:'game:key'},{type:'portal',levelId:'next',actorId:'gate'}],{once:true})]);
  const runtime=sim(s),frame=runtime.snapshot();assert.deepEqual(frame.portal,{levelId:'next',actorId:'gate'});assert.equal(frame.visit.logic.variables['game:key'],true);assert.deepEqual(frame.visit.logic.once,['travel']);
  for(const [type,mode] of [['win','won'],['lose','lost']]){
    const r=sim(scene([controller()],[],[rule(type,{type:'start'},[{type,text:'결과'}])]));r.advance(1);assert.equal(r.snapshot().status.mode,mode);assert.equal(r.snapshot().status.message,'결과');
    const terminal=r.snapshot().status;r.advance(10);assert.deepEqual(r.snapshot().status,terminal,'terminal result and message stay stable until restart');
  }
});

test('explicit small component boxes keep their requested physical size',()=>{
  const world=new VibePhysics.World({gravity:0}),spec={...collider,size:[.05,.06,.07]};
  const body=world.addAffine(spec,{x:0,y:0,z:0},{x:.025,y:.03,z:.035},VibeTransforms.identity());
  const values=body.shapes[0].vertices;assert.equal(Math.max(...values.map(v=>v.x)),.025);assert.equal(Math.max(...values.map(v=>v.y)),.03);world.dispose();
});

test('rotating a falling dynamic component preserves its current position and velocity',()=>{
  const s=scene([controller(),entity('falling',{render:{shape:'box'},collider:{...collider,kind:'dynamic'}},{x:4,y:5})],[],[
    rule('turn',{type:'timer',seconds:.25},[{type:'rotate',target:'falling',value:[0,90,0]}],{once:true})]);
  const control=structuredClone(s);control.logic.rules=[];
  const expected=sim(control),actual=sim(s);step(expected,.4);step(actual,.4);
  const a=actual.snapshot().poses.find(p=>p.id==='falling'),b=expected.snapshot().poses.find(p=>p.id==='falling');
  assert.ok(Math.abs(a.p[1]-b.p[1])<1e-6,`${a.p[1]} != ${b.p[1]}`);assert.ok(a.p[1]<4.5);
});

test('portal arrival seeds occupied triggers until exit and re-entry while explicit E still works',()=>{
  const s=valid(scene([controller(),entity('arrival',{trigger})],[variable('press')],[
    rule('back',{type:'enter',source:'arrival'},[{type:'portal',levelId:'previous'}]),
    rule('press',{type:'interact',source:'arrival'},[{type:'add',variable:'level:press',value:1}])]));
  const runtime=VibeSimulation.create({...s,arrivalGateId:''});step(runtime,.1);assert.equal(runtime.snapshot().portal,undefined);
  runtime.input({keys:['KeyE'],jump:0,interact:1});step(runtime,.05);assert.equal(runtime.snapshot().logic.variables['level:press'],1);
  runtime.input({keys:['KeyD'],jump:0,interact:1});step(runtime,.5);assert.equal(runtime.snapshot().portal,undefined);
  runtime.input({keys:['KeyA'],jump:0,interact:1});step(runtime,.5);assert.deepEqual(runtime.snapshot().portal,{levelId:'previous'});
});

test('playTime counts simulation in this visit and excludes loading, paused time and restored state',()=>{
  const s=valid(scene()),runtime=VibeSimulation.create(s);
  assert.equal(runtime.snapshot().playTime,0);
  runtime.input({keys:[],jump:0,paused:true});runtime.advance(120);
  assert.equal(runtime.snapshot().playTime,0);
  runtime.input({keys:[],jump:0,paused:false});runtime.advance(120);
  assert.equal(runtime.snapshot().playTime,.1,'large elapsed gaps only advance the bounded simulation step');
  runtime.advance(.1);runtime.advance(.05);assert.equal(runtime.snapshot().playTime,.25);
  const next=VibeSimulation.create({...s,arrivalGateId:'',visit:runtime.snapshot().visit});
  assert.equal(next.snapshot().playTime,0);
  const start=sim(scene([controller()],[],[rule('travel',{type:'start'},[{type:'portal',levelId:'next'}])]));
  assert.equal(start.snapshot().playTime,0);start.advance(120);assert.equal(start.snapshot().playTime,0);
});

test('behavior 11 applies one bounded world impulse to an active dynamic rigid body',()=>{
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}})],[],[]);
  s.version=12;s.physics={gravity:0};
  s.logic={version:11,variables:[],signals:[],functions:[],stateMachines:[],rules:[
    rule('throw',{type:'start'},[{type:'impulse',target:{kind:'actor',actor:'ball'},value:[10,0,0]}],{once:true})
  ]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));step(runtime,.1);
  const ball=runtime.snapshot().poses.find(p=>p.id==='ball');
  assert.ok(ball.p[0]>.5,'impulse moved the dynamic body to x='+ball.p[0]);
  const stationary=structuredClone(s);stationary.objects[1].components.collider.kind='static';
  assert.throws(()=>VibeEngine.validate(stationary,[],{projectVersion:13}),/동적 강체/);
  const unbounded=structuredClone(s);unbounded.logic.rules[0].actions[0].value=[101,0,0];
  assert.throws(()=>VibeEngine.validate(unbounded,[],{projectVersion:13}),/XYZ/);
  const oldVersion=structuredClone(s);oldVersion.logic.version=10;
  assert.throws(()=>VibeEngine.validate(oldVersion,[],{projectVersion:13}),/행동/);
});

test('behavior 12 sets world linear velocity on dynamic bodies and rejects old versions or controllers',()=>{
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}})],[],[]);
  s.version=13;s.physics={gravity:0};
  s.logic={version:12,variables:[],signals:[],functions:[],stateMachines:[],rules:[
    rule('drive',{type:'start'},[{type:'setVelocity',target:{kind:'actor',actor:'ball'},value:[3,0,0]}],{once:true})
  ]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));step(runtime,.5);
  assert.ok(runtime.snapshot().poses.find(p=>p.id==='ball').p[0]>1,'configured world velocity moved the dynamic body');
  for(const mutate of [value=>{value.logic.version=11;},value=>{value.objects[1].components.collider.kind='static';},value=>{value.objects[1].components.controller={speed:4,jump:7};},value=>{value.logic.rules[0].actions[0].value=[0,101,0];}]){
    const invalid=structuredClone(s);mutate(invalid);assert.throws(()=>VibeEngine.validate(invalid,[],{projectVersion:13}));
  }
});

test('behavior 13 sets bounded world angular velocity in degrees per second and keeps linear velocity',()=>{
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}})],[variable('observed')],[]);
  s.version=13;s.physics={gravity:0};
  const angular={kind:'property',property:'physics.angularVelocity.y',target:{kind:'actor',actor:'ball'}};
  s.logic={version:13,variables:[variable('observed')],signals:[],functions:[],stateMachines:[],rules:[
    rule('spin',{type:'start'},[
      {type:'setVelocity',target:{kind:'actor',actor:'ball'},value:[3,0,0]},
      {type:'setAngularVelocity',target:{kind:'actor',actor:'ball'},value:[0,90,-180]},
      {type:'set',variable:'level:observed',value:angular}
    ],{once:true})
  ]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));step(runtime,.1);
  assert.equal(runtime.snapshot().logic.variables['level:observed'],90,'runtime reports public angular velocity in degrees per second');
  assert.ok(runtime.snapshot().poses.find(p=>p.id==='ball').p[0]>.1,'angular velocity action preserved linear movement');
  for(const mutate of [value=>{value.logic.version=12;},value=>{value.objects[1].components.collider.kind='static';},value=>{value.objects[1].components.controller={speed:4,jump:7};},value=>{value.logic.rules[0].actions[1].value=[0,721,0];}]){
    const invalid=structuredClone(s);mutate(invalid);assert.throws(()=>VibeEngine.validate(invalid,[],{projectVersion:13}));
  }
});

test('behavior 14 update events reapply bounded force before each fixed physics step',()=>{
  const make=once=>{
    const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}},{x:4,y:2})],[],[]);
    s.version=13;s.physics={gravity:0};
    s.logic={version:14,variables:[],signals:[],functions:[],stateMachines:[],rules:[
      rule('push',{type:'update'},[{type:'applyForce',target:{kind:'actor',actor:'ball'},value:[4,0,0]}],{once})
    ]};
    return s;
  };
  const run=s=>VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));
  const continuous=run(make(false)),singleTick=run(make(true));step(continuous,.5);step(singleTick,.5);
  const displacement=r=>r.snapshot().poses.find(p=>p.id==='ball').p[0]-4;
  assert.ok(displacement(continuous)>.3,'fixed-tick force moved the ball '+displacement(continuous));
  assert.ok(displacement(singleTick)<.03,'once update applied force for only one tick: '+displacement(singleTick));
  const firstStep=run(make(false));firstStep.advance(window.VibePhysics.fixedStep);
  assert.ok(displacement(firstStep)>0,'update force was applied before the first physics integration');
  for(const mutate of [value=>{value.logic.version=13;},value=>{value.objects[1].components.collider.kind='static';},value=>{value.objects[1].components.controller={speed:4,jump:7};},value=>{value.logic.rules[0].actions[0].value=[101,0,0];}]){
    const invalid=make(false);mutate(invalid);assert.throws(()=>VibeEngine.validate(invalid,[],{projectVersion:13}));
  }
});

test('behavior 14 update transitions in state machines run before physics integration',()=>{
  const s=scene([controller(),entity('ball',{render:{shape:'sphere'},collider:{...collider,kind:'dynamic',shape:'sphere',offset:[0,0,0]}},{x:4,y:2})],[],[]);
  s.version=13;s.physics={gravity:0};
  s.logic={version:14,variables:[variable('state','string','idle','level',{options:['idle','active']})],signals:[],functions:[],rules:[],stateMachines:[{
    id:'force',name:'지속 힘',variable:'level:state',initial:'idle',
    states:[{id:'idle',name:'대기',parentId:'',onEnter:[],onExit:[]},{id:'active',name:'활성',parentId:'',onEnter:[],onExit:[]}],
    transitions:[{id:'apply',name:'힘 적용',from:'idle',to:'idle',priority:1,event:{type:'update'},conditions:[],actions:[{type:'applyForce',target:{kind:'actor',actor:'ball'},value:[4,0,0]}]}]
  }]};
  const runtime=VibeSimulation.create(VibeEngine.validate(s,[],{projectVersion:13}));
  step(runtime,.5);
  const displacement=runtime.snapshot().poses.find(p=>p.id==='ball').p[0]-4;
  assert.ok(displacement>.3,'state machine update force moved the ball '+displacement);
});

test('impulse preserves legacy bodies and accepts collision-guaranteed function parameters',()=>{
  const body={kind:'dynamic',shape:'sphere',mass:1,friction:.5,bounce:0};
  const legacyRock={id:'rock',name:'rock',type:'rock',x:0,y:0,z:0,scale:1,body};
  const s=scene([controller(),legacyRock],[],[]);
  s.version=13;s.physics={gravity:0};s.logic={version:11,variables:[],signals:[],stateMachines:[],rules:[
    rule('throw',{type:'start'},[{type:'impulse',target:{kind:'actor',actor:'rock'},value:[10,0,0]}],{once:true})
  ],functions:[]};
  const validate13=()=>VibeEngine.validate(s,[],{projectVersion:13});
  assert.doesNotThrow(validate13);

  const parameter={id:'target',name:'Target',type:'actor',requiresCollision:true};
  s.logic.functions=[{id:'push',name:'Push',parameters:[parameter],locals:[],returnType:'void',actions:[
    {type:'impulse',target:{kind:'parameter',parameter:'target'},value:[10,0,0]}
  ]}];
  s.logic.rules=[rule('throw',{type:'start'},[{type:'call',function:'push',arguments:[{parameter:'target',value:{kind:'actor',actor:'rock'}}]}],{once:true})];
  assert.doesNotThrow(validate13);

  s.logic.functions[0].parameters[0]={id:'target',name:'Target',type:'actor',requires:['controller']};
  assert.throws(validate13,/조작 컴포넌트/);
});

test('controller follows downward kinematic support motion while grounded',()=>{
  function ride(motion){
    const offset=motion==='pitch'?{y:.4,z:2.5}:{y:1.4};
    const hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},offset);
    const platform=entity('platform',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[6,.2,6],offset:[0,0,0]}},{y:motion==='pitch'?.3:1.3});
    const actions=motion==='pitch'?
      [{type:'wait',seconds:.05},{type:'tweenRotate',target:'platform',value:[10,0,0],seconds:.5,easing:'linear'}]:
      [{type:'wait',seconds:.05},{type:'tweenMove',target:'platform',value:[0,.8,0],seconds:.5,easing:'linear'}];
    const project=scene([hero,platform],[],[rule('move-support',{type:'start'},actions)]);
    project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
    const runtime=sim(project);runtime.input({keys:[],jump:0});step(runtime,.55);
    const snapshot=runtime.snapshot(),pose=snapshot.poses.find(value=>value.id==='hero').p;
    const supportY=snapshot.poses.find(value=>value.id==='platform').p[1];
    const grounded=snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded;
    runtime.dispose();return {pose,supportY,grounded};
  }
  for(const motion of ['translate','pitch']){
    const result=ride(motion);
    assert.equal(result.grounded,true,motion+' support keeps the controller grounded');
    if(motion==='translate')assert.ok(Math.abs(result.pose[1]-result.supportY-.1)<.02,'controller stays at its authored height above the descending lift: '+JSON.stringify(result));
    else assert.ok(result.pose[1]<.25,'controller descends with the downward pitching contact point: '+JSON.stringify(result));
  }
});

test('controller stays grounded while walking a translating and pitching kinematic ramp downward',()=>{
  const angle=10*Math.PI/180,slope=Math.tan(angle),rampStartY=3,spawnY=rampStartY+.1/Math.cos(angle)+.25*slope,
    hero=entity('hero',{render:{shape:'player'},controller:{speed:4,jump:7.35}},{y:spawnY});
  const ramp=entity('ramp',{render:{shape:'box'},collider:{...collider,kind:'kinematic',size:[10,.2,8],offset:[0,0,0]}},{y:rampStartY,rotation:[0,0,10]});
  const project=scene([hero,ramp],[],[
    rule('move-support',{type:'start'},[
      {type:'tweenMove',target:'ramp',value:[0,1,0],seconds:1,easing:'linear'}
    ]),
    rule('rotate-support',{type:'start'},[
      {type:'tweenRotate',target:'ramp',value:[2,0,12],seconds:1,easing:'linear'}
    ])
  ]);project.version=10;project.logic.version=6;project.logic.signals=[];project.logic.functions=[];
  const runtime=sim(project);runtime.input({keys:['KeyA'],jump:0});step(runtime,.2);
  const snapshot=runtime.snapshot(),heroPose=snapshot.poses.find(value=>value.id==='hero').p,
    rampPose=snapshot.poses.find(value=>value.id==='ramp').p,grounded=snapshot.componentTrace.entries.find(value=>value.id==='hero').controller.grounded;
  runtime.dispose();
  assert.equal(grounded,true,'controller stays grounded during concurrent support translation and pitch/roll rotation');
  assert.ok(heroPose[1]<spawnY-.3,'controller follows the descending support while walking down its ramp: '+JSON.stringify({heroPose,rampPose,spawnY}));
  assert.ok(rampPose[1]<rampStartY-.35,'the ramp has moved downward during the walk: '+JSON.stringify(rampPose));
});
