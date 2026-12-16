'use strict';
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
global.window=globalThis;
global.THREE=require('../web/vendor/three.min.js');
global.ProgressEvent=class ProgressEvent extends Event{constructor(type,init={}){super(type,init);this.lengthComputable=Boolean(init.lengthComputable);this.loaded=init.loaded||0;this.total=init.total||0;}};
vm.runInThisContext(fs.readFileSync(require.resolve('../web/vendor/gltf-loader.min.js'),'utf8'),{filename:'gltf-loader.min.js'});
require('../web/scene/skeletal_assets.js');

function binary(){
  const data=new Uint8Array(200),view=new DataView(data.buffer);
  const put=(offset,values)=>values.forEach((value,index)=>view.setFloat32(offset+index*4,value,true));
  put(0,[0,0,0,1,0,0,0,1,0]);data.fill(0,36,48);put(48,[1,0,0,0,1,0,0,0,1,0,0,0]);
  [0,1,2].forEach((value,index)=>view.setUint16(96+index*2,value,true));
  put(104,[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]);put(168,[0,1]);put(176,[0,0,0,0,1,0]);
  return data;
}
function document(uri='animated.bin'){
  return {
    asset:{version:'2.0'},scene:0,scenes:[{nodes:[0]}],
    nodes:[{children:[1,2]},{mesh:0,skin:0},{name:'joint'}],
    meshes:[{primitives:[{attributes:{POSITION:0,JOINTS_0:1,WEIGHTS_0:2},indices:3}]}],
    skins:[{joints:[2],inverseBindMatrices:4}],
    animations:[{name:'Walk',samplers:[{input:5,output:6}],channels:[{sampler:0,target:{node:2,path:'translation'}}]}],
    buffers:[{uri,byteLength:200}],
    bufferViews:[{buffer:0,byteOffset:0,byteLength:36},{buffer:0,byteOffset:36,byteLength:12},{buffer:0,byteOffset:48,byteLength:48},{buffer:0,byteOffset:96,byteLength:6},{buffer:0,byteOffset:104,byteLength:64},{buffer:0,byteOffset:168,byteLength:8},{buffer:0,byteOffset:176,byteLength:24}],
    accessors:[
      {bufferView:0,componentType:5126,count:3,type:'VEC3',min:[0,0,0],max:[1,1,0]},
      {bufferView:1,componentType:5121,count:3,type:'VEC4'},
      {bufferView:2,componentType:5126,count:3,type:'VEC4'},
      {bufferView:3,componentType:5123,count:3,type:'SCALAR'},
      {bufferView:4,componentType:5126,count:1,type:'MAT4'},
      {bufferView:5,componentType:5126,count:2,type:'SCALAR',min:[0],max:[1]},
      {bufferView:6,componentType:5126,count:2,type:'VEC3'}
    ]
  };
}
function file(name,bytes,type=''){
  const copy=Uint8Array.from(bytes);
  return {name,size:copy.length,type,async arrayBuffer(){return copy.buffer.slice(copy.byteOffset,copy.byteOffset+copy.byteLength);}};
}
function glb(doc,data){
  delete doc.buffers[0].uri;
  let json=Buffer.from(JSON.stringify(doc));while(json.length%4)json=Buffer.concat([json,Buffer.from(' ')]);
  const bin=Buffer.from(data.buffer,data.byteOffset,data.byteLength),output=Buffer.alloc(12+8+json.length+8+bin.length);
  output.writeUInt32LE(0x46546c67,0);output.writeUInt32LE(2,4);output.writeUInt32LE(output.length,8);
  output.writeUInt32LE(json.length,12);output.writeUInt32LE(0x4e4f534a,16);json.copy(output,20);
  const offset=20+json.length;output.writeUInt32LE(bin.length,offset);output.writeUInt32LE(0x004e4942,offset+4);bin.copy(output,offset+8);
  return new Uint8Array(output);
}

test('Browser skeletal asset import embeds sibling files and builds a bind-pose mesh',async()=>{
  const source=file('animated.gltf',Buffer.from(JSON.stringify(document())),'model/gltf+json');
  const payload=file('animated.bin',binary(),'application/octet-stream');
  const result=await VibeSkeletalAssets.importFiles([source,payload]);
  assert.deepEqual(result.clips,[{name:'Walk',duration:1}]);
  assert.ok(result.payload.includes('data:application/octet-stream;base64,'));
  assert.ok(!result.payload.includes('animated.bin'));
  assert.deepEqual(result.center,[.5,.5,0]);
  assert.equal(result.model.indices.length,3);
  assert.equal(result.model.vertices.length,9);
  assert.equal(result.model.texcoords,undefined);
});

test('Browser skeletal asset import handles GLB buffers and rejects missing sibling files',async()=>{
  const data=binary(),source=file('animated.glb',glb(document(),data),'model/gltf-binary');
  const result=await VibeSkeletalAssets.importFiles([source]);
  assert.deepEqual(result.clips,[{name:'Walk',duration:1}]);
  assert.equal(result.model.indices.length,3);
  await assert.rejects(()=>VibeSkeletalAssets.importFiles([file('animated.gltf',Buffer.from(JSON.stringify(document())))]),/함께 선택하세요/);
});

test('Browser skeletal asset import rejects malformed GLB and external paths',async()=>{
  const source=file('animated.gltf',Buffer.from(JSON.stringify(document('../outside.bin'))));
  await assert.rejects(()=>VibeSkeletalAssets.importFiles([source,file('outside.bin',binary())]),/폴더를 벗어납니다/);
  const bad=glb(document(),binary());bad[8]=0;
  await assert.rejects(()=>VibeSkeletalAssets.importFiles([file('bad.glb',bad)]),/GLB 헤더/);
});

test('Browser skeletal asset import cancels an in-flight sibling resource read',async()=>{
  let cancelled=false,blocked;
  const readBlocked=new Promise(resolve=>{blocked=resolve;});
  const source=file('animated.gltf',Buffer.from(JSON.stringify(document())));
  const sibling={name:'animated.bin',size:200,type:'application/octet-stream',stream(){
    let first=true;
    return new ReadableStream({
      pull(controller){if(first){first=false;controller.enqueue(binary().subarray(0,8));}else{blocked();return new Promise(()=>{});}},
      cancel(){cancelled=true;}
    });
  }};
  const controller=new AbortController();
  const importing=VibeSkeletalAssets.importFiles([source,sibling],controller.signal);
  await readBlocked;
  controller.abort();
  await assert.rejects(importing,error=>error.name==='AbortError');
  assert.equal(cancelled,true,'cancel aborts the file stream reader');
});

test('Browser skeletal asset import stops awaiting GLTFLoader parsing when cancelled',async()=>{
  const data=binary(),sourceDoc=document('data:application/octet-stream;base64,'+Buffer.from(data).toString('base64'));
  const source=file('animated.gltf',Buffer.from(JSON.stringify(sourceDoc)));
  const previous=globalThis.VibeGLTF;
  let completeParse,disposed=false;
  globalThis.VibeGLTF={GLTFLoader:class{parse(_payload,_path,onLoad){completeParse=()=>onLoad({scene:{traverse(callback){callback({geometry:{dispose(){disposed=true;}}});}},animations:[{}]});}}};
  try{
    const controller=new AbortController(),importing=VibeSkeletalAssets.importFiles([source],controller.signal);
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(typeof completeParse,'function','GLTFLoader parsing has started');
    controller.abort();
    await assert.rejects(importing,error=>error.name==='AbortError');
    completeParse();
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(disposed,true,'late parser output is disposed after cancellation');
  }finally{
    globalThis.VibeGLTF=previous;
  }
});
