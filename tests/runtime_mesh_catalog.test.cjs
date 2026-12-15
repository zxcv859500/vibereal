const test=require('node:test');
const assert=require('node:assert/strict');
global.window=globalThis;
global.THREE=require('../web/vendor/three.min.js');
require('../web/scene/transforms.js');
require('../web/scene/components.js');
require('../web/scene/format.js');
require('../web/render/art.js');
require('../web/runtime/mesh.js');
global.encodeVertices=values=>Buffer.from(values.buffer,values.byteOffset,values.byteLength).toString('base64');
const object=(id,type='rock',extra={})=>({id,type,name:id,x:0,y:0,z:0,scale:1,...extra});
const model={name:'triangle',vertices:[-1,0,-1,1,0,-1,0,2,1],indices:[0,1,2]};
const body={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
const catalog=(objects,extra={})=>({theme:'grove',prototypes:objects.map((o,i)=>({id:'prototype_'+i,object:o})),...extra});
const bake=input=>VibeMesh.bakeRuntimeCatalog(input);
function freeze(value){if(value&&typeof value==='object'){Object.values(value).forEach(freeze);Object.freeze(value);}return value;}
function vertexStride(part){return part.pbr&&(part.pbr.baseColorImageId||part.pbr.normalImageId||part.pbr.metalRoughnessImageId)?44:part.pbr?36:24;}
function decoded(part){const bytes=Buffer.from(part.vertices,'base64');assert.equal(bytes.length%vertexStride(part),0);return Array.from({length:bytes.length/4},(_,i)=>bytes.readFloatLE(i*4));}
function drawElements(part){return part.indices?Buffer.from(part.indices,'base64').length/4:Buffer.from(part.vertices,'base64').length/vertexStride(part);}

test('imported native meshes retain shared topology and shade vertices from authored normals',()=>{
  const smooth={name:'smooth quad',vertices:[-1,0,0,1,0,0,1,1,0,-1,1,0],indices:[0,1,2,0,2,3],
    normals:[0,1,0,0,-1,0,0,0,1,0,0,-1],texcoords:[0,0,1,0,1,1,0,1]};
  const asset={id:'smooth_asset',name:'smooth quad',model:smooth},source=object('smooth','rock',{assetId:asset.id});
  const baked=VibeMesh.bakeRuntimeCatalog({theme:'grove',assets:[asset],prototypes:[{id:'smooth_proto',object:source}]});
  const part=baked.parts[0],vertices=decoded(part),indices=Buffer.from(part.indices,'base64');
  assert.equal(Buffer.from(part.vertices,'base64').length/24,4);
  assert.equal(indices.length/4,6);
  assert.deepEqual(Array.from({length:6},(_,i)=>indices.readUInt32LE(i*4)),smooth.indices);
  assert.notDeepEqual(vertices.slice(3,6),vertices.slice(9,12),'different source normals produce different smooth vertex lighting');
  const art=VibeArt.makeArt(THREE),mesh=VibeArt.asset(art,source,VibeArt.palettes.grove,'grove',smooth);
  assert.equal(mesh.geometry.index.count,smooth.indices.length);
  assert.equal(mesh.geometry.attributes.normal.count,smooth.vertices.length/3);
  assert.equal(mesh.geometry.attributes.uv.count,smooth.texcoords.length/2);
  mesh.geometry.dispose();art.dispose();
});

test('scalar PBR assets ship linear base color, normalized normals and bounded material factors',()=>{
  const smooth={name:'smooth quad',vertices:[-1,0,0,1,0,0,1,1,0,-1,1,0],indices:[0,1,2,0,2,3],
    normals:[0,1,0,0,-1,0,0,0,1,0,0,-1],texcoords:[0,0,1,0,1,1,0,1]};
  const first={id:'pbr_a',name:'polished',model:smooth,roughness:.18,metalness:.72};
  const second={id:'pbr_b',name:'matte',model:smooth,roughness:.86,metalness:.08};
  const sourceA=object('a','rock',{assetId:first.id,color:'#804020'}),sourceB=object('b','rock',{assetId:second.id,color:'#804020'});
  const result=bake(catalog([sourceA,sourceB],{assets:[first,second]}));
  assert.equal(result.parts.length,2,'different material factors must not alias one resident resource');
  assert.deepEqual(result.parts.map(part=>part.pbr),[{roughness:.18,metalness:.72},{roughness:.86,metalness:.08}]);
  for(const part of result.parts){
    const values=decoded(part);assert.equal(values.length/9,4);
    for(let i=0;i<4;i++){
      const base=i*9;const normal=values.slice(base+6,base+9);
      assert.ok(Math.abs(Math.hypot(...normal)-1)<1e-6);
      assert.ok(values.slice(base+3,base+6).every(value=>value>=0&&value<=1));
    }
  }
  const expected=new THREE.Color('#804020');
  for(const value of decoded(result.parts[0]).slice(3,6))assert.ok(Number.isFinite(value));
  assert.ok(Math.abs(decoded(result.parts[0])[3]-expected.r)<1e-6);
  assert.ok(Math.abs(decoded(result.parts[0])[4]-expected.g)<1e-6);
  assert.ok(Math.abs(decoded(result.parts[0])[5]-expected.b)<1e-6);

  const computed={...smooth};delete computed.normals;
  const generated=bake(catalog([object('generated','rock',{assetId:'computed'})],{assets:[{id:'computed',name:'computed normals',model:computed,roughness:.4}]}));
  assert.deepEqual(decoded(generated.parts[0]).slice(6,9),[0,0,1]);
  assert.throws(()=>bake(catalog([sourceA],{assets:[{...first,roughness:1.01}]})),/거칠기 값/);
});

test('opaque base-color maps preserve UVs and identify the image and UV origin for the native player',()=>{
  const texturedModel={name:'textured quad',vertices:[-1,0,0,1,0,0,1,1,0,-1,1,0],indices:[0,1,2,0,2,3],
    normals:Array(4).fill([0,0,1]).flat(),texcoords:[0,0,1,0,1,1,0,1]};
  const image={id:'base_png',name:'Base map',kind:'image',png:'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aYkAAAAASUVORK5CYII='};
  const textured={id:'textured_mesh',name:'Textured mesh',model:texturedModel,baseColorImageId:image.id,uvOrigin:'top-left'};
  const result=bake(catalog([object('textured_actor','rock',{assetId:textured.id})],{assets:[textured,image]}));
  assert.equal(result.parts.length,1);
  assert.deepEqual(result.parts[0].pbr,{roughness:0.96,metalness:0,baseColorImageId:image.id,uvOrigin:'top-left'});
  const values=decoded(result.parts[0]);
  assert.equal(values.length/11,4);
  assert.deepEqual(Array.from({length:4},(_,i)=>values.slice(i*11+9,i*11+11)),[[0,0],[1,0],[1,1],[0,1]]);
  assert.equal(Buffer.from(result.parts[0].indices,'base64').length/4,6);
});

test('native player keeps OPAQUE base-color and supports normal and packed metal-rough maps',()=>{
  const texturedModel={name:'textured triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]};
  const image={id:'base_png',name:'Base map',kind:'image',png:'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aYkAAAAASUVORK5CYII='};
  const asset={id:'textured_mesh',name:'Textured mesh',model:texturedModel,baseColorImageId:image.id};
  assert.throws(()=>bake(catalog([object('mask','rock',{assetId:asset.id})],{assets:[{...asset,alphaMode:'MASK'},image]})),/OPAQUE/);
  for(const map of ['normalImageId','metalRoughnessImageId']){
    const mapped={...asset,[map]:image.id};
    const baked=bake(catalog([object(map,'rock',{assetId:mapped.id})],{assets:[mapped,image]}));
    assert.equal(baked.parts[0].pbr[map],image.id);
    assert.equal(vertexStride(baked.parts[0]),44);
    assert.equal(decoded(baked.parts[0]).length/11,3);
  }
  assert.throws(()=>bake(catalog([object('missing_uv','rock',{assetId:asset.id})],{assets:[{...asset,model:{...texturedModel,texcoords:undefined}},image]})),/UV 좌표/);
});

test('runtime catalog matches existing actual meshes at identity in all themes and keeps terrain separate',()=>{
  const objects=['player','gate','tree','rock','platform','lamp','hazard','crystal'].map((type,i)=>object('actor_'+i,type));
  objects.push(object('box','entity',{components:{render:{shape:'box'}}}),object('sphere','entity',{components:{render:{shape:'sphere'}}}),object('model','rock',{model}));
  for(const theme of ['grove','dusk','frost']){
    const old=VibeMesh.bake({version:5,name:'comparison',theme,goal:0,speed:4.2,objects});
    const next=bake(catalog(objects,{theme}));
    assert.equal(old.parts.length,objects.length+1);assert.equal(next.prototypeMeshes.length,objects.length);
    objects.forEach((o,i)=>{
      const actual=next.parts.find(p=>p.id===next.prototypeMeshes[i].meshKey);
      assert.ok(actual.vertices===old.parts.find(p=>p.id===o.id).vertices,o.type+' '+theme+' vertex bytes differ');
      assert.ok(decoded(actual).every(Number.isFinite));
    });
    assert.ok(next.parts.every(p=>p.id!==''));
  }
});

test('mesh keys are independent of actors; exact bytes share, color and procedural seed variants stay distinct',()=>{
  const first=object('source','rock',{model,color:'#123456',body});
  const moved={...first,x:12,y:-9,z:-8,scale:3,rotation:[30,70,80],scale3:[2,.5,3],parentId:'absent_parent'};
  const next=bake(catalog([first,moved,{...first,id:'different_actor'},{...first,color:'#abcdef'},object('tree_a','tree'),object('tree_b','tree')]));
  assert.deepEqual(next.prototypeMeshes.slice(0,3).map(p=>p.meshKey),['mesh_0','mesh_0','mesh_0']);
  assert.equal(next.parts.length,4);assert.notEqual(next.prototypeMeshes[4].meshKey,next.prototypeMeshes[5].meshKey);
  assert.ok(next.parts.every(p=>!['source','different_actor','tree_a','tree_b'].includes(p.id)));
  for(const c of next.colliders){assert.deepEqual(c.half,[1,1,1]);assert.deepEqual(c.offset,[0,1,0]);}
  assert.notEqual(next.colliders[0].half,next.colliders[1].half);
});

test('renderless actors retain null mapping and component shapes need no visual bounds or controller witness',()=>{
  const collider={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0,size:[2,3,4],offset:[1,2,3]};
  const next=bake(catalog([object('logic','entity',{y:-64,components:{}}),object('physical','entity',{components:{collider}}),object('controller','entity',{components:{controller:{speed:4,jump:6}}})]));
  assert.deepEqual(next,{parts:[],prototypeMeshes:[0,1,2].map(i=>({prototypeId:'prototype_'+i,meshKey:null})),colliders:[]});
  assert.deepEqual(bake({prototypes:[],theme:'grove'}),{parts:[],prototypeMeshes:[],colliders:[]});
});

test('geometry preparation and array test encoders preserve signed-zero vertex bits before sharing',()=>{
  const positive={name:'triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]},negative=structuredClone(positive);negative.vertices[0]=-0;
  const input=catalog([object('same','rock',{model:positive}),object('same','rock',{model:negative})]);
  const native=bake(input);assert.equal(native.parts.length,2);
  assert.equal(Buffer.from(native.parts[0].vertices,'base64').readUInt32LE(0),0);
  assert.equal(Buffer.from(native.parts[1].vertices,'base64').readUInt32LE(0),0x80000000);
  const encode=global.encodeVertices;global.encodeVertices=values=>Array.from(values);
  try{const hooked=bake(input);assert.equal(hooked.parts.length,2);assert.ok(Object.is(hooked.parts[1].vertices[0],-0));}finally{global.encodeVertices=encode;}
});

test('validated project assets and inline geometry remain unchanged, including frozen inputs',()=>{
  const input=catalog([object('inline','rock',{model,scale:4,body}),object('shared','entity',{assetId:'asset',components:{render:{shape:'model'}}})],{assets:[{id:'asset',name:'model library',model}]});
  const before=JSON.stringify(input);freeze(input);
  const next=bake(input);assert.equal(JSON.stringify(input),before);
  assert.equal(next.parts.length,1);assert.deepEqual(next.colliders[0].half,[1,1,1]);
  const old=VibeMesh.bake({version:2,name:'legacy collider',theme:'grove',goal:0,speed:4.2,objects:[object('hero','player'),object('gate','gate'),input.prototypes[0].object]});
  assert.deepEqual(old.colliders[0].half,[4,4,4]);assert.deepEqual(old.colliders[0].offset,[0,4,0]);
  assert.equal(old.parts.find(p=>p.id==='inline').vertices,next.parts[0].vertices);
});

test('strict catalog, prototype, object, asset, option and model inputs fail before geometry preparation',()=>{
  const base=catalog([object('valid')]);
  const bad=[null,[],{...base,unknown:true},{...base,theme:'__proto__'},{...base,theme:null},{...base,prototypes:null},{...base,prototypes:Array(1)},
    {...base,prototypes:[{id:'bad.id',object:object('valid')}]},{...base,prototypes:[base.prototypes[0],base.prototypes[0]]},
    {...base,prototypes:[{...base.prototypes[0],unknown:1}]},{...base,prototypes:[{id:'missing'}]},
    catalog([object('bad','entity')]),catalog([object('bad','rock',{x:Infinity})]),catalog([object('bad','rock',{assetId:'missing'})]),
    catalog([object('bad','entity',{components:{},rotation:Array(3)})]),catalog([object('bad','entity',{components:{trigger:{shape:'box',size:Array(3),offset:[0,0,0]}}})]),
    catalog([object('bad','rock',{model:{...model,indices:[0,1,3]}})]),catalog([object('bad','rock',{parentId:'bad'})]),
    {prototypes:[],theme:'grove',assets:null},{prototypes:[],theme:'grove',assets:[{id:'a',name:'a',model:null}]},
    {prototypes:[],theme:'grove',assets:[{id:'a',name:'a',model:{...model,vertices:Array(9)}}]},
    {prototypes:[],theme:'grove',assets:[{id:'a',name:'a',model:{...model,indices:Array(3)}}]},
    {prototypes:[],theme:'grove',assets:[{id:'a',name:'a',model},{id:'a',name:'a',model}]}];
  const original=VibeArt.makeArt;let preparations=0;VibeArt.makeArt=(...args)=>{preparations++;return original(...args);};
  try{for(const input of bad)assert.throws(()=>bake(input));assert.equal(preparations,0);}finally{VibeArt.makeArt=original;}
  assert.throws(()=>VibeEngine.validateRuntimeObjects([object('bad')],[],{parented:1}));
  assert.throws(()=>VibeEngine.validateRuntimeObjects([],[],{unknown:true}));
  assert.throws(()=>VibeEngine.validateRuntimeObject(object('low','rock',{y:-1})));
  assert.equal(VibeEngine.validateRuntimeObject(object('low','rock',{y:-64}),[],{parented:true}).y,-64);
  const normalized=VibeEngine.validateRuntimeObjects([object('same','rock',{model}),object('same')]);
  normalized[0].model.vertices[0]=4;assert.equal(model.vertices[0],-1);
});

test('4,352 prototype limit is independent of live actor limit and UTF-8 source size is bounded',()=>{
  const input=catalog(Array.from({length:4352},()=>object('source','entity',{components:{}})));
  assert.equal(bake(input).prototypeMeshes.length,4352);
  input.prototypes.push({id:'overflow',object:object('extra','entity',{components:{}})});assert.throws(()=>bake(input),/4,352/);
  const large=catalog([],{assets:Array.from({length:128},(_,i)=>({id:'asset_'+i,name:'😀'.repeat(80),model:{name:'m',vertices:Array(4096*3).fill(0),indices:[0,1,2]}}))});
  assert.ok(VibeComponents.jsonBytes(large)>3*1024*1024);assert.throws(()=>bake(large),/3 MiB/);
});

test('runtime visit excludes unused PNG payloads and refuses unrendered base-color materials',()=>{
  const scene=VibeEngine.starter(),png='iVBORw0KGgo'+'A'.repeat(4*1024*1024-11);
  scene.assets=[{id:'tile',name:'tile',kind:'image',png}];
  const visit=VibeMesh.bakeRuntimeVisit({scene,prototypes:[]});
  assert.equal(visit.prototypeMeshes.length,0);assert.equal(visit.parts.length,1);
  scene.assets.push({id:'unused_pbr',name:'unused textured mesh',model:{...model,texcoords:[0,0,1,0,0,1]},baseColorImageId:'tile'});
  assert.doesNotThrow(()=>VibeMesh.bakeRuntimeVisit({scene,prototypes:[]}));
  for(const map of ['baseColorImageId','normalImageId','metalRoughnessImageId']){
    const visitScene=structuredClone(scene);
    const mesh={id:'textured',name:'textured',model:{...model,texcoords:[0,0,1,0,0,1]},[map]:'tile'};
    visitScene.assets.push(mesh);
    const prepare=()=>VibeMesh.bakeRuntimeVisit({scene:visitScene,prototypes:[{id:'textured_proto',object:object('textured_actor','rock',{assetId:mesh.id})}]});
    assert.equal(prepare().parts[1].pbr[map],'tile');
  }
});

test('browser project validation preserves safe asset folders and rejects unsafe paths',()=>{
  const source=VibeEngine.starter();
  source.assets=[{id:'mesh_asset',name:'mesh',model,bundleFolder:'props/wood'}];
  const checked=VibeEngine.validate(source);
  assert.equal(checked.assets[0].bundleFolder,'props/wood');
  for(const bundleFolder of ['../escape','/absolute','props//wood','props\\wood','one/two/three/four/five','CON','COM¹','LPT²','folder.',' bad','bad ','bad:name',null]){
    const invalid=structuredClone(source);invalid.assets[0].bundleFolder=bundleFolder;
    assert.throws(()=>VibeEngine.validate(invalid),/에셋 저장 폴더/);
  }
  assert.doesNotThrow(()=>VibeComponents.authoringCatalog({projectVersion:22,componentTypes:[]}));
});

test('resident budget counts unique actual triangles, accepts 200,000 and rejects one additional triangle',()=>{
  const repeated=n=>({...model,indices:Array.from({length:n*3},(_,i)=>i%3)});
  const assets=[{id:'large',name:'large',model:repeated(8192)},{id:'tail',name:'tail',model:repeated(3392)},{id:'one',name:'one',model}];
  const objects=Array.from({length:24},(_,i)=>object('source','rock',{assetId:'large',color:'#'+(0x100000+i*0x10000).toString(16)}));
  objects.push(object('source','rock',{assetId:'tail'}));
  const input=catalog(objects,{assets}),next=bake(input);
  assert.equal(next.parts.reduce((count,p)=>count+drawElements(p),0),600000);
  input.prototypes.push({id:'duplicate',object:{...objects[0],id:'other',scale:4}});
  assert.equal(bake(input).parts.length,25);
  input.prototypes.push({id:'over',object:object('over','rock',{assetId:'one'})});
  assert.throws(()=>bake(input),/200,000/);
});

test('failure disposes preparation resources and leaves prior results and source untouched',()=>{
  const input=catalog([object('source','rock',{model})]),before=JSON.stringify(input),previous=bake(input),saved=JSON.stringify(previous);
  const encode=global.encodeVertices,make=VibeArt.makeArt;let disposed=0;
  VibeArt.makeArt=(...args)=>{const art=make(...args),dispose=art.dispose;art.dispose=()=>{disposed++;dispose();};return art;};
  global.encodeVertices=()=>{throw new Error('encoder failure');};
  try{assert.throws(()=>bake(input),/encoder failure/);assert.equal(disposed,1);}finally{global.encodeVertices=encode;VibeArt.makeArt=make;}
  assert.equal(JSON.stringify(input),before);assert.equal(JSON.stringify(previous),saved);assert.deepEqual(bake(input),previous);
});
