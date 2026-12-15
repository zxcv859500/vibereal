const test=require('node:test'),assert=require('node:assert/strict');
global.window=globalThis;global.THREE=require('../web/vendor/three.min.js');
for(const name of ['scene/transforms','scene/components','scene/format','render/art','runtime/mesh'])require('../web/'+name+'.js');
global.encodeVertices=values=>Buffer.from(values.buffer,values.byteOffset,values.byteLength).toString('base64');
const object=(id,extra={})=>({id,type:'entity',name:id,x:0,y:0,z:0,scale:1,components:{},...extra});
const hero=object('hero',{components:{controller:{speed:4,jump:6}}});
const scene=(assets=[])=>({version:5,name:'runtime visit',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[hero],assets});
const count=part=>part.indices?Buffer.from(part.indices,'base64').length/4:Buffer.from(part.vertices,'base64').length/(part.pbr?36:24);
const model=n=>({name:'triangle',vertices:[-1,0,-1,1,0,-1,0,2,1],indices:Array.from({length:n*3},(_,i)=>i%3)});

test('runtime visit includes exactly the real legacy environment and immutable shared prototype geometry',()=>{
  const input={scene:scene([{id:'triangle',name:'triangle',model:model(1),roughness:.3,metalness:.4}]),prototypes:[{id:'hero',object:hero},
    {id:'a',object:object('shape',{type:'rock',components:undefined,assetId:'triangle',scale:2,body:{kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0}})},
    {id:'b',object:object('copy',{type:'rock',components:undefined,assetId:'triangle',x:9})}]};
  // Use a JSON transport-shaped input rather than undefined optional keys.
  const clean=JSON.parse(JSON.stringify(input)),before=JSON.stringify(clean);
  const result=VibeMesh.bakeRuntimeVisit(clean),old=VibeMesh.bake(clean.scene);
  assert.equal(result.parts[0].id,result.environmentMeshKey);assert.equal(result.parts[0].vertices,old.parts[0].vertices);
  assert.equal(result.parts.length,2);assert.equal(result.prototypeMeshes[0].meshKey,null);
  assert.deepEqual(result.parts[1].pbr,{roughness:.3,metalness:.4});
  assert.equal(result.prototypeMeshes[1].meshKey,result.prototypeMeshes[2].meshKey);
  assert.deepEqual(result.colliders,[{prototypeId:'a',half:[1,1,1],offset:[0,1,0]}]);
  assert.equal(JSON.stringify(clean),before);
});

test('runtime resident budget includes environment once and accepts exact 600000 decoded vertices',()=>{
  const environment=count(VibeMesh.bake(scene()).parts[0]),capacity=600000-environment;
  assert.ok(capacity>0&&capacity%3===0);
  const large=8192*3,full=Math.floor(capacity/large),tail=capacity%large;
  const assets=[{id:'large',name:'large',model:model(8192)},...(tail?[{id:'tail',name:'tail',model:model(tail/3)}]:[])];
  const prototypes=[{id:'hero',object:hero}];
  for(let i=0;i<full;i++)prototypes.push({id:'full_'+i,object:{id:'source',type:'rock',name:'source',x:0,y:0,z:0,scale:1,assetId:'large',color:'#'+(0x100000+i*0x10000).toString(16)}});
  if(tail)prototypes.push({id:'tail',object:{id:'tail',type:'rock',name:'tail',x:0,y:0,z:0,scale:1,assetId:'tail'}});
  const input={scene:scene(assets),prototypes};
  const exact=VibeMesh.bakeRuntimeVisit(input);assert.equal(exact.parts.reduce((sum,part)=>sum+count(part),0),600000);
  input.prototypes.push({...prototypes[1],id:'shared_copy'});
  assert.equal(VibeMesh.bakeRuntimeVisit(input).parts.length,exact.parts.length);
  input.prototypes.push({id:'over',object:{id:'one',type:'rock',name:'one',x:0,y:0,z:0,scale:1,model:model(1)}});
  assert.throws(()=>VibeMesh.bakeRuntimeVisit(input),/환경.*600,000/);
});
