'use strict';
const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;
global.CANNON=require('../web/vendor/cannon.min.js');
for(const file of ['scene/transforms','scene/components','runtime/behavior','physics','scene/format','runtime/simulation'])require('../web/'+file+'.js');
require('../web/commands.js');

test('format-17 gameplay roles validate and route through legacy collection and exit behavior',()=>{
  const authoring={projectVersion:17,prefabs:[],componentTypes:[]};
  const source={version:12,name:'roles',theme:'grove',goal:1,speed:4.2,rules:{mode:'collect',seconds:60},objects:[
    {id:'hero',type:'player',name:'hero',x:0,y:0,z:0,scale:1},
    {id:'pickup',type:'entity',name:'pickup',x:0,y:0,z:0,scale:1,components:{render:{shape:'sphere'},gameplay:{role:'collectible'}}},
    {id:'exit',type:'entity',name:'exit',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'},gameplay:{role:'exit'}}}
  ]};
  const scene=VibeEngine.validate(source,[],authoring);
  assert.equal(VibeComponents.objectHasRole(scene.objects[1],'collectible'),true);
  assert.equal(VibeComponents.objectHasRole(scene.objects[2],'exit'),true);
  const runtime=VibeSimulation.create(scene);
  try{
    runtime.advance(1/60);
    assert.deepEqual(runtime.snapshot().hidden,['pickup']);
    assert.equal(runtime.snapshot().status.mode,'won');
  }finally{runtime.dispose();}
});

test('generic hazard role uses the built-in survive collision path',()=>{
  const scene=VibeEngine.validate({version:12,name:'hazard',theme:'grove',goal:0,speed:4,rules:{mode:'survive',seconds:60},objects:[
    {id:'hero',type:'player',name:'hero',x:0,y:0,z:0,scale:1},
    {id:'thorns',type:'entity',name:'thorns',x:0,y:0,z:0,scale:1,components:{render:{shape:'box'},gameplay:{role:'hazard'}}},
    {id:'exit',type:'entity',name:'exit',x:5,y:0,z:0,scale:1,components:{gameplay:{role:'exit'}}}
  ]},[],{projectVersion:17,prefabs:[],componentTypes:[]});
  const runtime=VibeSimulation.create(scene);
  try{runtime.advance(1/60);assert.equal(runtime.snapshot().status.mode,'lost');}
  finally{runtime.dispose();}
});

test('gameplay roles reject old projects, unknown roles, and portals on non-exits',()=>{
  const base={version:12,name:'roles',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'hero',type:'entity',name:'hero',x:0,y:0,z:0,scale:1,components:{controller:{speed:4,jump:7}}},
    {id:'exit',type:'entity',name:'exit',x:0,y:0,z:0,scale:1,components:{gameplay:{role:'exit'}}}
  ]};
  const modern={projectVersion:17,prefabs:[],componentTypes:[]};
  assert.throws(()=>VibeEngine.validate(base,[],{projectVersion:13,prefabs:[]}),/형식 17/);
  assert.throws(()=>VibeEngine.validate({...base,objects:[base.objects[0],{...base.objects[1],components:{gameplay:{role:'controller'}}}]},[],modern),/게임 역할/);
  assert.throws(()=>VibeEngine.validate({...base,objects:[base.objects[0],{...base.objects[1],components:{gameplay:{role:'hazard'}},portal:{levelId:'next'}}]},[],modern),/출구 역할/);
});

test('authoring catalog accepts stored project formats 17 through 37 and rejects the next format',()=>{
  for(const projectVersion of [17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37]){
    assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion,prefabs:[],componentTypes:[]}));
  }
  assert.throws(()=>VibeComponents.authoringCatalog({projectVersion:38,prefabs:[],componentTypes:[]}),/프로젝트 버전/);
});

test('browser asset validation preserves tags and format-36 provenance metadata',()=>{
  const source={version:12,name:'asset metadata',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'hero',type:'entity',name:'hero',x:0,y:0,z:0,scale:1,components:{render:{shape:'player'},controller:{speed:4,jump:7.35}}}
  ],assets:[{id:'asset_mesh',name:'rock',model:{name:'triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]},tags:['environment','stone'],license:'CC-BY-4.0',sourceUrl:'https://example.org/rock.obj',creator:'Maker',creationTool:'Blender'}]};
  const current=VibeEngine.validate(source,[],{projectVersion:36,prefabs:[],componentTypes:[]});
  assert.deepEqual(current.assets[0].tags,['environment','stone']);
  assert.equal(current.assets[0].license,'CC-BY-4.0');
  assert.equal(current.assets[0].sourceUrl,'https://example.org/rock.obj');
  assert.equal(current.assets[0].creator,'Maker');
  assert.equal(current.assets[0].creationTool,'Blender');
  const reopened=VibeEngine.validate(current,[],{projectVersion:36,prefabs:[],componentTypes:[]});
  assert.deepEqual(reopened.assets[0],current.assets[0],'revalidating an opened project must preserve authoring asset metadata');
  const uppercaseScheme={...source,assets:[{...source.assets[0],sourceUrl:'HTTPS://example.org/rock.obj'}]};
  const canonicalScheme=VibeEngine.validate(uppercaseScheme,[],{projectVersion:36,prefabs:[],componentTypes:[]});
  assert.equal(canonicalScheme.assets[0].sourceUrl,'https://example.org/rock.obj','the browser validator matches Go scheme normalization');
  const preservedAuthority={...source,assets:[{...source.assets[0],sourceUrl:'HTTPS://EXAMPLE.org:443/rock.obj'}]};
  assert.equal(VibeEngine.validate(preservedAuthority,[],{projectVersion:36,prefabs:[],componentTypes:[]}).assets[0].sourceUrl,'https://EXAMPLE.org:443/rock.obj','the browser validator preserves Go authority spelling and explicit default ports');
  const encodedPath={...source,assets:[{...source.assets[0],sourceUrl:'https://example.org/models/rock%20file.obj'}]};
  assert.equal(VibeEngine.validate(encodedPath,[],{projectVersion:36,prefabs:[],componentTypes:[]}).assets[0].sourceUrl,'https://example.org/models/rock%20file.obj');
  const rawQueryEscape={...source,assets:[{...source.assets[0],sourceUrl:'https://example.org/a?x=%'}]};
  assert.equal(VibeEngine.validate(rawQueryEscape,[],{projectVersion:36,prefabs:[],componentTypes:[]}).assets[0].sourceUrl,'https://example.org/a?x=%','the browser validator preserves Go RawQuery semantics');
  const emptyQuery={...source,assets:[{...source.assets[0],sourceUrl:'https://example.org/a?'}]};
  assert.equal(VibeEngine.validate(emptyQuery,[],{projectVersion:36,prefabs:[],componentTypes:[]}).assets[0].sourceUrl,'https://example.org/a?','the browser validator preserves Go ForceQuery semantics');
  const emptyFragment={...source,assets:[{...source.assets[0],sourceUrl:'https://example.org/a#'}]};
  assert.throws(()=>VibeEngine.validate(emptyFragment,[],{projectVersion:36,prefabs:[],componentTypes:[]}),/정규 URL/);
  assert.throws(()=>VibeEngine.validate(source,[],{projectVersion:35,prefabs:[],componentTypes:[]}),/프로젝트 형식 36/);
  const invalidURL={...source,assets:[{...source.assets[0],sourceUrl:'file:///private/rock.obj'}]};
  assert.throws(()=>VibeEngine.validate(invalidURL,[],{projectVersion:36,prefabs:[],componentTypes:[]}),/HTTP 또는 HTTPS/);
  const noncanonicalPath={...source,assets:[{...source.assets[0],sourceUrl:'https://example.org/models/rock file.obj'}]};
  assert.throws(()=>VibeEngine.validate(noncanonicalPath,[],{projectVersion:36,prefabs:[],componentTypes:[]}),/정규 URL/);
  const {license,sourceUrl,creator,creationTool,...tagAsset}=source.assets[0];
  const tagOnly={...source,assets:[tagAsset]};
  const format35=VibeEngine.validate(tagOnly,[],{projectVersion:35,prefabs:[],componentTypes:[]});
  assert.deepEqual(format35.assets[0].tags,['environment','stone']);
});

test('legacy actor profiles carry bounded physics, control, and role sensor defaults',()=>{
  assert.equal(VibeComponents.actorProfiles.filter(profile=>profile.legacy).length,8);
  for(const profile of VibeComponents.actorProfiles.filter(profile=>profile.legacy)){
    if(profile.body){
      assert.ok(profile.defaultCollider);
      assert.ok(profile.defaultCollider.size.every(value=>Number.isFinite(value)&&value>=.05&&value<=20));
      assert.ok(profile.defaultCollider.offset.every(value=>Number.isFinite(value)&&value>=-20&&value<=20));
    }
    if(profile.role==='controller'){
      assert.deepEqual(profile.defaultController,{speed:4,jump:7.35});
      assert.deepEqual(profile.defaultCollider.size,[.5,1.2,.5]);
    }
    if(['collectible','hazard','exit'].includes(profile.role))assert.equal(profile.sensor.kind,profile.role);
  }
  for(const role of ['collectible','hazard','exit']){
    const legacy=VibeComponents.actorProfileForRole(role);
    const generic={type:'entity',components:{gameplay:{role}}};
    assert.deepEqual(VibeComponents.profileForRole(generic,role),legacy);
  }
});

test('explicitly converted legacy actors preserve default runtime positions and gameplay state',()=>{
  const legacy={version:12,name:'legacy-parity',theme:'grove',goal:1,speed:4.2,rules:{mode:'collect',seconds:60},objects:[
    {id:'hero',type:'player',name:'hero',x:0,y:0,z:0,scale:1},
    {id:'tree',type:'tree',name:'tree',x:2,y:0,z:0,scale:1},
    {id:'rock',type:'rock',name:'rock',x:4,y:0,z:0,scale:1},
    {id:'platform',type:'platform',name:'platform',x:6,y:0,z:0,scale:1},
    {id:'lamp',type:'lamp',name:'lamp',x:8,y:0,z:0,scale:1},
    {id:'pickup',type:'crystal',name:'pickup',x:12,y:0,z:0,scale:1},
    {id:'thorns',type:'hazard',name:'thorns',x:14,y:0,z:0,scale:1},
    {id:'exit',type:'gate',name:'exit',x:20,y:0,z:0,scale:1}
  ]};
  const converted={...legacy,objects:legacy.objects.map(object=>{
    const profile=VibeComponents.actorProfile(object.type),components={render:{shape:profile.shape}};
    if(profile.role==='controller'){
      components.collider=structuredClone(profile.defaultCollider);
      components.controller={speed:legacy.speed,jump:profile.defaultController.jump};
    }else if(profile.role==='prop')components.collider=structuredClone(profile.defaultCollider);
    else components.gameplay={role:profile.role};
    return {...object,type:'entity',components};
  })};
  const authoring={projectVersion:17,prefabs:[],componentTypes:[]};
  const oldScene=VibeEngine.validate(legacy,[],authoring),newScene=VibeEngine.validate(converted,[],authoring);
  const oldRuntime=VibeSimulation.create(oldScene),newRuntime=VibeSimulation.create(newScene);
  try{
    oldRuntime.input({keys:['KeyD'],jump:0,paused:false});newRuntime.input({keys:['KeyD'],jump:0,paused:false});
    for(let frame=0;frame<30;frame++){oldRuntime.advance(1/60);newRuntime.advance(1/60);}
    const oldFrame=oldRuntime.snapshot(),newFrame=newRuntime.snapshot();
    assert.deepEqual(newFrame.poses,oldFrame.poses);
    assert.deepEqual(newFrame.hidden,oldFrame.hidden);
    assert.deepEqual(newFrame.status,oldFrame.status);
  }finally{oldRuntime.dispose();newRuntime.dispose();}
});

test('offline command editor can assign an explicit gameplay role in format 17',()=>{
  const source={version:12,name:'commands',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'hero',type:'entity',name:'hero',x:0,y:0,z:0,scale:1,components:{controller:{speed:4,jump:7}}},
    {id:'door',type:'entity',name:'door',x:2,y:0,z:0,scale:1,components:{render:{shape:'box'}}}
  ]};
  const authoring={projectVersion:17,prefabs:[],componentTypes:[]};
  const result=VibeCommands.plan('게임 역할 컴포넌트를 출구 역할로 추가해 줘',source,'door',[],authoring);
  assert.deepEqual(result.scene.objects[1].components.gameplay,{role:'exit'});
});
