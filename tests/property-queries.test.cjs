const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
global.window=global;global.THREE=require('../web/vendor/three.min.js');global.CANNON=require('../web/vendor/cannon.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','physics','runtime/mesh','runtime/behavior','runtime/simulation','commands','runtime/levels'])require('../web/'+name+'.js');
const clone=structuredClone;
const variable=(id,type='number',initial=type==='number'?0:type==='boolean'?false:'',extra={})=>({id,name:id,scope:'level',type,initial,...extra});
const parameter=(id,type='actor',extra={})=>({id,name:id,type,...extra});
const local=(id,type='number',initial=0)=>({id,name:id,type,initial});
const rule=(id,actions,event={type:'start'})=>({id,name:id,event,conditions:[],actions,once:false});
const fn=(id,parameters,actions,returnType='void',locals=[])=>({id,name:id,parameters,locals,returnType,actions});
const actor=actor=>({kind:'actor',actor}),param=parameter=>({kind:'parameter',parameter}),event=field=>({kind:'event',field});
const property=(property,target=actor('door'))=>({kind:'property',property,target});
const op=(op,...args)=>({kind:'operation',op,args});
const set=(id,value)=>({type:'set',variable:id.includes(':')?id:'level:'+id,value});
const ret=value=>({type:'return',...(value===undefined?{}:{value})});
const call=(id,args={},result,scope)=>({type:'call',function:id,arguments:Object.entries(args).map(([parameter,value])=>({parameter,value})),...(result?{result}:{}),...(scope?{scope}:{})});
const sharedCall=(...args)=>call(...args,'project');
const move=(target,x,y=0,z=0)=>({type:'move',target,value:[x,y,z]});
const entity=(id,x=0,y=0,z=0,components={})=>({id,name:id,type:'entity',x,y,z,scale:1,components});
const collider={kind:'static',shape:'box',mass:3,friction:.4,bounce:.2,size:[1,2,3],offset:[.2,1,.3]};
const trigger={shape:'box',size:[3,3,3],offset:[0,1,0]};
function scene(variables=[],rules=[],functions=[]){return {version:9,name:'속성 검사',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},
  objects:[entity('hero',0,0,0,{render:{shape:'player'},controller:{speed:4,jump:7.35}}),entity('door',5,0,0,{render:{shape:'box'},collider:clone(collider)}),entity('sensor',0,0,0,{trigger:clone(trigger)})],
  logic:{version:5,variables,signals:[],functions,rules}};}
const valid=(s,f=[])=>VibeEngine.validate(s,f);
const simulate=(s,f=[])=>VibeSimulation.create(valid(s,f),[],f);
const values=runtime=>runtime.snapshot().logic.variables;
const near=(actual,expected,epsilon=1e-8)=>assert.ok(Math.abs(actual-expected)<epsilon,`${actual} ≈ ${expected}`);
function capturedSimulation(s,f=[]){
  const Original=VibePhysics.World,bodies=[];let world;
  VibePhysics.World=class extends Original{constructor(...args){super(...args);world=this;}prepare(spec,center,...args){const body=super.prepare(spec,center,...args);bodies.push({body,center:{...center},spec});return body;}};
  try{return {runtime:simulate(s,f),bodies,get world(){return world;}};}finally{VibePhysics.World=Original;}
}

test('the fixed properties read typed current values, explicit settings and actual body state',()=>{
  assert.equal(VibeComponents.properties.length,59);
  const defs=VibeComponents.properties.filter(p=>p.id!=='navigation.status');
  assert.equal(defs.length,58);assert.equal(new Set(defs.map(p=>p.id)).size,58);
  const vars=defs.map((p,i)=>variable('p'+i,p.type)),rules=[];
  for(let i=0;i<defs.length;i+=20)rules.push(rule('read'+i,defs.slice(i,i+20).map((p,j)=>set('p'+(i+j),property(p.id,actor('hero'))))));
  const s=scene(vars,rules),hero=s.objects[0];
  Object.assign(hero.components,{collider:{...clone(collider),kind:'dynamic'},trigger:clone(trigger)});
  const before=JSON.stringify(s),h=capturedSimulation(s),got=values(h.runtime);
  const result=Object.fromEntries(defs.map((p,i)=>[p.id,got['level:p'+i]]));
  for(const p of defs)assert.equal(typeof result[p.id],p.type,p.id);
  assert.equal(result['actor.name'],'hero');assert.equal(result['actor.type'],'entity');assert.equal(result.visible,true);
  for(const name of VibeComponents.actorRequirements.filter(name=>name!=='tween'))assert.equal(result['has.'+name],true,name);
  assert.equal(result['physics.mass'],3);assert.equal(result['physics.friction'],.4);assert.equal(result['physics.bounce'],.2);
  assert.equal(result['physics.speed'],0);assert.equal(result['collision.enabled'],true);
  assert.equal(result['collider.kind'],'dynamic');assert.equal(result['collider.shape'],'box');assert.equal(result['render.shape'],'player');assert.equal(result['trigger.shape'],'box');
  for(const axis of ['x','y','z']){assert.equal(result['physics.velocity.'+axis],0);assert.equal(result['physics.angularVelocity.'+axis],0);near(result['transform.local.scale.'+axis],1);near(result['transform.world.scale.'+axis],1);near(result['transform.world.position.'+axis],0);}
  for(const name of ['collider','trigger'])for(const field of ['size','offset'])for(const [i,axis] of ['x','y','z'].entries())assert.equal(result[name+'.'+field+'.'+axis],hero.components[name][field][i]);
  assert.equal(result['controller.speed'],4);assert.equal(result['controller.jump'],7.35);assert.equal(JSON.stringify(s),before);
  const staticScene=scene([variable('actual'),variable('setting')],[rule('read',[set('actual',property('physics.mass')),set('setting',property('collider.mass'))])]);
  assert.deepEqual({...values(simulate(staticScene))},{'level:actual':0,'level:setting':3});
});

test('navigation.status is a typed format-18 property and reads idle before routing',()=>{
  const actor={id:'guard',type:'entity',name:'guard',x:0,y:0,z:0,scale:1,components:{collider:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[.5,1,.5],offset:[0,.5,0]}}};
  const logic={version:18,variables:[{id:'route',name:'route',scope:'level',type:'string',initial:'pending'}],signals:[],functions:[],stateMachines:[],rules:[{id:'read',name:'read',event:{type:'start'},conditions:[],actions:[{type:'set',variable:'level:route',value:{kind:'property',property:'navigation.status',target:{kind:'actor',actor:'guard'}}}],once:true}]};
  const level={version:12,name:'status',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[actor],logic};
  assert.throws(()=>VibeComponents.logic({...logic,version:17},[actor],[],{projectVersion:34,componentTypes:[]}),/형식 18/);
  assert.doesNotThrow(()=>VibeComponents.logic(logic,[actor],[],{projectVersion:34,componentTypes:[]}));
  const sim=VibeSimulation.create(level);assert.equal(sim.snapshot().logic.variables['level:route'],'idle');
  assert.equal(sim.snapshot().componentTrace.entries.find(entry=>entry.id==='guard').navigation,'idle');sim.dispose();
});

test('property syntax, required components and typed capability forwarding are checked even in unused code',()=>{
  const base=scene([variable('n')],[rule('read',[set('n',property('physics.mass'))])]);
  for(const invalid of [{...property('physics.mass'),extra:1},{...property('physics.mass'),target:null},property('missing'),property('physics.mass','door'),property('physics.mass',{kind:'literal',value:'door'}),property('physics.mass',actor('missing')),property('physics.mass',actor('sensor')),property('collider.mass',actor('hero'))]){
    const bad=clone(base);bad.logic.rules[0].actions[0].value=invalid;assert.throws(()=>valid(bad));
  }
  const component=fn('mass',[parameter('who','actor',{requires:['collider']})],[ret(property('collider.mass',param('who')))],'number');
  const wrapper=fn('wrapper',[parameter('who','actor',{requires:['collider']})],[call('mass',{who:param('who')},'local:n'),ret({kind:'variable',variable:'local:n'})],'number',[local('n')]);
  const s=scene([variable('n')],[rule('start',[call('wrapper',{who:actor('door')},'level:n')])],[component,wrapper]);
  assert.equal(values(simulate(s))['level:n'],3);
  for(const requirements of [[],null,['body','body'],['unknown'],['body',1]]){const bad=clone(s);bad.logic.functions[0].parameters[0].requires=requirements;assert.throws(()=>valid(bad),/requires/);}
  for(const type of ['number','boolean','string']){const bad=clone(s);bad.logic.functions[0].parameters[0].type=type;assert.throws(()=>valid(bad),/requires/);}
  const missing=clone(s);missing.logic.rules=[];missing.logic.functions[1].parameters[0].requires=['body'];assert.throws(()=>valid(missing),/collider/);
  const removed=clone(s);delete removed.objects[1].components.collider;assert.throws(()=>valid(removed),/collider/);
  const optional=clone(s);optional.logic.functions[0].parameters[0].requires=['body'];optional.logic.functions[0].actions=[{type:'if',condition:property('has.collider',param('who')),then:[ret(property('collider.mass',param('who')))],else:[ret(0)]}];assert.throws(()=>valid(optional),/collider/,'presence does not refine static capabilities');
  const collision=clone(s);collision.logic.functions[0].actions=[{type:'collision',target:param('who'),enabled:false},ret(0)];assert.doesNotThrow(()=>valid(collision));
  collision.logic.functions[0].parameters[0].requires=['body'];assert.throws(()=>valid(collision),/requiresCollision/);
  delete component.parameters[0].requires;component.parameters[0].requiresCollision=true;component.actions=[ret(property('physics.mass',param('who')))];assert.doesNotThrow(()=>valid(s));
});

test('same-tick move, rotation, visibility and collision are read after each atomic action',()=>{
  const s=scene([variable('before'),variable('after'),variable('yaw'),variable('shown','boolean'),variable('enabled','boolean')],[rule('start',[
    set('before',property('transform.world.position.x')),move('door',op('add',property('transform.local.position.x'),1)),
    set('after',property('transform.world.position.x')),{type:'rotate',target:'door',value:[0,30,0]},set('yaw',property('transform.world.rotation.y')),
    {type:'visible',target:'door',enabled:false},set('shown',property('visible')),{type:'collision',target:'door',enabled:false},set('enabled',property('collision.enabled'))])]);
  const v=values(simulate(s));assert.equal(v['level:before'],5);assert.equal(v['level:after'],6);near(v['level:yaw'],30);assert.equal(v['level:shown'],false);assert.equal(v['level:enabled'],false);
  const performed=[],bad=clone(s);bad.logic.rules[0].actions=[move('door',property('transform.world.position.x'),op('add',12,1))];
  const runtime=VibeBehavior.create(valid(bad),a=>performed.push(a),[],()=>5);assert.throws(()=>runtime.tick(0),/축 1/);assert.deepEqual(performed,[]);
});

test('local and world transforms include hierarchy shear and use canonical XYZ display orientation',()=>{
  const ids=['lx','ly','lz','wx','wy','wz','rx','ry','rz','sx','sy','sz'];
  const s=scene(ids.map(id=>variable(id)),[rule('start',[
    ...['x','y','z'].map((a,i)=>set(ids[i],property('transform.local.position.'+a))),
    ...['x','y','z'].map((a,i)=>set(ids[i+3],property('transform.world.position.'+a))),
    ...['x','y','z'].map((a,i)=>set(ids[i+6],property('transform.world.rotation.'+a))),
    ...['x','y','z'].map((a,i)=>set(ids[i+9],property('transform.world.scale.'+a)))])]);
  const parent={...entity('parent',10),rotation:[0,90,0],scale3:[2,1,3]};s.objects.push(parent);
  Object.assign(s.objects[1],{parentId:'parent',x:1,y:2,z:3,rotation:[20,35,5],scale:1.2});delete s.objects[1].components.collider;
  const runtime=simulate(s),v=values(runtime),matrix=runtime.snapshot().poses.find(p=>p.id==='door').matrix;
  for(const [i,id] of ['lx','ly','lz','wx','wy','wz'].entries())near(v['level:'+id],[1,2,3,19,2,-2][i]);
  const x=new THREE.Vector3(...matrix.slice(0,3)).normalize(),columnY=new THREE.Vector3(...matrix.slice(4,7));
  const y=columnY.clone().addScaledVector(x,-x.dot(columnY)).normalize(),z=new THREE.Vector3().crossVectors(x,y);
  const rotation=new THREE.Matrix4().makeBasis(x,y,z),expected=new THREE.Euler().setFromRotationMatrix(rotation,'XYZ');
  for(const [i,id] of ['rx','ry','rz'].entries())near(v['level:'+id],[expected.x,expected.y,expected.z][i]*180/Math.PI);
  for(const [i,id] of ['sx','sy','sz'].entries())near(v['level:'+id],new THREE.Vector3(...matrix.slice(i*4,i*4+3)).length());
  // At gimbal lock Z is defined as zero, not the original authored Z.
  const locked=clone(s);delete locked.objects[1].parentId;locked.objects[1].rotation=[25,90,40];const g=values(simulate(locked));near(g['level:ry'],90);near(g['level:rz'],0);near(g['level:rx'],65);
  locked.objects[1].rotation=[25,89.99,40];const almost=values(simulate(locked));near(almost['level:rx'],25,1e-6);near(almost['level:ry'],89.99,1e-6);near(almost['level:rz'],40,1e-6);
});

test('dynamic children keep independent world poses while local reads follow current parent transforms',()=>{
  const s=scene(['world','local','staticVelocity','staticWorld'].map(id=>variable(id)),[rule('start',[
    move('parent',10),set('world',property('transform.world.position.x')),set('local',property('transform.local.position.x')),
    set('staticVelocity',property('physics.velocity.x',actor('attached'))),set('staticWorld',property('transform.world.position.x',actor('attached')))])]);
  s.objects.push(entity('parent',0),{...entity('attached',2,0,0,{collider:clone(collider)}),parentId:'parent'});
  Object.assign(s.objects[1],{parentId:'parent',y:5});s.objects[1].components.collider.kind='dynamic';
  const v=values(simulate(s));assert.equal(v['level:world'],5);assert.equal(v['level:local'],-5);assert.equal(v['level:staticWorld'],12);assert.equal(v['level:staticVelocity'],0);
});

test('body-center world linear/angular velocities and latest controller/crystal animation are observable',()=>{
  const s=scene(['vx','vy','vz','speed','ax','ay','az','height','heroYaw','crystalY'].map(id=>variable(id)),[rule('read',[
    ...['x','y','z'].map(a=>set('v'+a,property('physics.velocity.'+a))),set('speed',property('physics.speed')),
    ...['x','y','z'].map(a=>set('a'+a,property('physics.angularVelocity.'+a))),set('height',property('transform.world.position.y')),
    set('heroYaw',property('transform.world.rotation.y',actor('hero'))),set('crystalY',property('transform.world.position.y',actor('crystal')))
  ],{type:'timer',seconds:.05})]);
  s.objects[1].y=5;s.objects[1].components.collider.kind='dynamic';s.objects.push({id:'crystal',name:'수정',type:'crystal',x:9,y:2,z:0,scale:1});
  const h=capturedSimulation(s),body=h.bodies.find(entry=>entry.center.x===5.2).body;
  body.velocity.set(2,-1,3);body.angularVelocity.set(.4,.5,.6);h.runtime.input({keys:['KeyD'],jump:0,paused:false});h.runtime.advance(.05);
  const v=values(h.runtime),snapshot=h.runtime.snapshot();
  for(const axis of ['x','y','z']){near(v['level:v'+axis],body.velocity[axis]);near(v['level:a'+axis],body.angularVelocity[axis]*180/Math.PI);}
  near(v['level:speed'],body.velocity.length());near(v['level:height'],snapshot.poses.find(p=>p.id==='door').p[1]);
  assert.ok(Math.abs(body.position.y-v['level:height'])>.5,'body center is not the visual origin');
  const heroMatrix=snapshot.poses.find(p=>p.id==='hero').matrix;
  const expected=new THREE.Euler().setFromQuaternion(new THREE.Quaternion(...VibeTransforms.orientation(heroMatrix)),'XYZ');near(v['level:heroYaw'],expected.y*180/Math.PI);
  near(v['level:crystalY'],snapshot.poses.find(p=>p.id==='crystal').p[1]);near(v['level:crystalY'],2+.11+Math.sin(.05*2+9)*.08);
  assert.notEqual(v['level:heroYaw'],0);
});

test('presence, collected visibility and explicit components distinguish legacy implicit bodies',()=>{
  const s=scene([variable('body','boolean'),variable('component','boolean'),variable('visible','boolean'),variable('sensorVisible','boolean')],[rule('start',[
    set('body',property('has.body',actor('tree'))),set('component',property('has.collider',actor('tree'))),
    {type:'visible',target:'crystal',enabled:true},set('visible',property('visible',actor('crystal'))),set('sensorVisible',property('visible',actor('sensor')))])]);
  s.objects.push({id:'tree',name:'나무',type:'tree',x:9,y:0,z:0,scale:1},{id:'crystal',name:'수정',type:'crystal',x:0,y:0,z:0,scale:1});
  const checked=valid(s);checked.visit={hidden:['crystal']};const v=values(VibeSimulation.create(checked));
  assert.deepEqual({...v},{'level:body':true,'level:component':false,'level:visible':false,'level:sensorVisible':false});
  s.logic.rules[0].actions=[{type:'collision',target:'tree',enabled:false}];assert.throws(()=>valid(s),/충돌체/,'implicit body does not expand legacy collision actions');
});

test('property targets count in depth, nodes and tick budgets, while boolean short circuits avoid reads',()=>{
  const s=scene([variable('n'),variable('b','boolean')],[rule('start',[set('n',property('physics.mass'))])]);
  let nested=property('physics.mass');for(let i=0;i<6;i++)nested=op('negate',nested);s.logic.rules[0].actions[0].value=nested;assert.doesNotThrow(()=>valid(s));
  s.logic.rules[0].actions[0].value=op('negate',nested);assert.throws(()=>valid(s),/깊이/);
  const balanced=leaves=>leaves.length===1?leaves[0]:op('add',balanced(leaves.slice(0,leaves.length/2)),balanced(leaves.slice(leaves.length/2)));
  const leaves=Array(32).fill(0);leaves[0]=property('physics.mass');s.logic.rules[0].actions[0].value=balanced(leaves);assert.doesNotThrow(()=>valid(s));
  leaves[1]=property('physics.mass');s.logic.rules[0].actions[0].value=balanced(leaves);assert.throws(()=>valid(s),/노드/);
  s.logic.rules=[rule('skip',[set('b',op('and',false,property('visible'))),set('b',op('or',true,property('visible')))])];let reads=0;
  VibeBehavior.create(valid(s),()=>{},[],()=>{reads++;throw new Error('must skip');}).tick(0);assert.equal(reads,0);
  s.logic.rules=Array.from({length:40},(_,i)=>rule('many'+i,Array.from({length:20},()=>set('n',property('transform.world.position.x')))));
  const runtime=VibeBehavior.create(valid(s),()=>{},[],()=>{reads++;return 0;});assert.throws(()=>runtime.tick(0),/2,048/);assert.ok(reads<800);
});

test('runtime property errors retain rule/property/actor context and preserve authored input',()=>{
  const s=scene([variable('n')],[rule('read',[set('n',property('transform.world.position.x'))])]),before=JSON.stringify(s);
  assert.throws(()=>VibeBehavior.create(valid(s),()=>{}).tick(0),/규칙 read.*transform.world.position.x.*조회 실행기/);
  for(const result of [NaN,Infinity,1e6+1,'wrong',null])assert.throws(()=>VibeBehavior.create(valid(s),()=>{},[],()=>result).tick(0),/규칙 read.*transform.world.position.x.*door/);
  const changed=valid(s);changed.objects=changed.objects.filter(o=>o.id!=='door');assert.throws(()=>VibeBehavior.create(changed,()=>{},[],()=>0).tick(0),/대상 액터/);
  const physical=clone(s);physical.logic.rules[0].actions[0].value=property('physics.mass');assert.throws(()=>VibeBehavior.create(valid(physical),()=>{},[],(id)=>id==='has.body'?false:0).tick(0),/body 기능/);
  assert.equal(JSON.stringify(s),before);
});

test('shared property functions retain old caller formats and actor reads stay live while scalar arguments are captured',()=>{
  const library=[fn('delta',[parameter('who'),parameter('before','number')],[move(param('who'),8),ret(op('subtract',property('transform.world.position.x',param('who')),param('before')))],'number')];
  const s=scene([variable('n')],[rule('start',[sharedCall('delta',{who:actor('door'),before:property('transform.world.position.x')},'level:n')])]);
  assert.equal(values(simulate(s,library))['level:n'],3);
  const old=clone(s);old.version=8;old.logic.version=4;old.logic.rules[0].actions[0].arguments[1].value=5;
  assert.equal(valid(old,library).version,8);assert.equal(values(simulate(old,library))['level:n'],3);
  assert.throws(()=>VibeComponents.projectFunctions(library,8),/형식 9/);assert.doesNotThrow(()=>VibeComponents.projectFunctions(library,9));
  const bad=clone(library);bad[0].actions[1].value=property('transform.world.position.x',actor('door'));assert.throws(()=>valid(old,bad),/인자로 전달/);
  const oldProperty=clone(s);oldProperty.logic.version=4;assert.throws(()=>valid(oldProperty,library),/수식 노드/);
  const requirementsOnly=scene([],[],[fn('reserved',[parameter('who','actor',{requires:['body']})],[ret()])]);requirementsOnly.version=8;assert.equal(valid(requirementsOnly).version,9);requirementsOnly.logic.version=4;assert.throws(()=>valid(requirementsOnly),/requires/);
  for(const version of [1,2,4,5,6,7,8,9]){const legacy=VibeEngine.starter();legacy.version=version;assert.equal(valid(legacy,library).version,version);}
});

test('event actor property reads use the current target and same-ID new levels never reuse old transforms',()=>{
  const s=scene([variable('seen'),variable('count','number',0,{scope:'game'})],[rule('interact',[
    set('seen',property('transform.world.position.x',event('actor'))),{type:'add',variable:'game:count',value:1}
  ],{type:'interact',source:'sensor'})]);
  const run=x=>{const next=clone(s);next.objects[2].x=x;next.objects[2].components.trigger.size=[20,3,3];const runtime=simulate(next);runtime.input({keys:['KeyE'],jump:0,paused:false});runtime.advance(.01);return runtime;};
  const a=run(2),b=run(4);assert.equal(values(a)['level:seen'],2);assert.equal(values(b)['level:seen'],4);
  const restored=valid(s);restored.objects[2].x=3;restored.objects[2].components.trigger.size=[20,3,3];restored.visit={logic:a.snapshot().logic};restored.gameState={'game:count':9};
  const again=VibeSimulation.create(restored);again.input({keys:['KeyE'],jump:0,paused:false});again.advance(.01);assert.equal(values(again)['level:seen'],3);assert.equal(values(again)['game:count'],10);
  assert.equal(values(simulate(s))['game:count'],0);
});

test('matrix reads reuse one state cache and invalidate on physics and transform actions',()=>{
  const s=scene([variable('n')],[rule('start',Array.from({length:30},()=>set('n',property('transform.world.position.x'))))]);
  const original=VibeTransforms.world;let calls=0;VibeTransforms.world=(...args)=>{calls++;return original(...args);};
  try {
    const runtime=simulate(s),initial=calls;for(let i=0;i<30;i++)runtime.snapshot();assert.equal(calls,initial,'snapshots reuse unchanged matrices');
    runtime.advance(.05);assert.ok(calls>initial);const stepped=calls;runtime.snapshot();runtime.snapshot();assert.equal(calls,stepped);
  }finally{VibeTransforms.world=original;}
  const changes=clone(s);changes.logic.rules[0].actions=[move('door',6),set('n',property('transform.world.position.x')),move('door',7),set('n',property('transform.world.position.x'))];assert.equal(values(simulate(changes))['level:n'],7);
});

test('Property Lab exercises shared current-state queries, independent same-ID levels, revisit and restart',()=>{
  const data=JSON.parse(fs.readFileSync(require('node:path').join(__dirname,'../examples/Property-Lab.vibereal.json'),'utf8'));
  const before=JSON.stringify(data),library=VibeComponents.projectFunctions(data.projectFunctions,data.version);
  const enter=(index,visit,gameState)=>{const checked=valid(data.levels[index].scene,library);if(visit)checked.visit=visit;if(gameState)checked.gameState=gameState;return VibeSimulation.create(checked,[],library);};
  const press=(runtime,keys)=>{runtime.input({keys,jump:0,paused:false});runtime.advance(.05);};
  const lab=enter(0);assert.equal(values(lab)['level:beforeX'],5);press(lab,['KeyE']);
  assert.equal(values(lab)['level:afterX'],6);near(values(lab)['level:yaw'],30);assert.equal(values(lab)['level:collision'],false);assert.ok(values(lab)['level:fallSpeed']>0);
  press(lab,[]);press(lab,['KeyE']);const departing=lab.snapshot();assert.equal(departing.portal.levelId,'report');
  const report=enter(1,undefined,{'game:trips':1});assert.equal(values(report)['level:doorX'],9);assert.equal(values(report)['level:doorSpeed'],0);assert.equal(data.levels[1].scene.logic.version,4);
  press(report,['KeyE']);assert.equal(report.snapshot().portal.levelId,'lab');
  const revisited=enter(0,departing.visit,{'game:trips':2});assert.equal(values(revisited)['level:beforeX'],6);assert.equal(values(revisited)['level:stage'],'opened');assert.equal(values(revisited)['game:trips'],2);
  const restarted=enter(0);assert.equal(values(restarted)['level:beforeX'],5);assert.equal(values(restarted)['level:stage'],'ready');assert.equal(values(restarted)['game:trips'],0);assert.equal(JSON.stringify(data),before);
  const old=clone(data);old.version=8;assert.throws(()=>VibeLevels.mount({},old),/형식 9/);
  const missing=clone(data);delete missing.projectFunctions;assert.throws(()=>VibeLevels.mount({},missing),/projectFunctions/);
});
