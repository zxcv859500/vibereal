const test=require('node:test');
const assert=require('node:assert/strict');
const THREE=require('../web/vendor/three.min.js');
global.window={THREE};global.THREE=THREE;
for(const name of ['scene/transforms','scene/components','scene/format','render/art'])require('../web/'+name+'.js');
global.VibeEngine=window.VibeEngine;global.VibeArt=window.VibeArt;
global.encodeVertices=values=>Buffer.from(values.buffer,values.byteOffset,values.byteLength).toString('base64');
require('../web/runtime/mesh.js');

const png='iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/z4QAAAAASUVORK5CYII=';
const mesh={name:'triangle',vertices:[-1,0,0,1,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]};

test('project validation preserves image assets and checks texture references and UVs',()=>{
  const scene=VibeEngine.starter();
  const rock=scene.objects.find(item=>item.type==='rock');
  scene.assets=[{id:'image',name:'tile',kind:'image',png},{id:'mesh',name:'textured mesh',model:mesh,baseColorImageId:'image',uvOrigin:'top-left'}];
  rock.assetId='mesh';
  const result=VibeEngine.validate(scene);
  assert.deepEqual(result.assets,scene.assets);
  const invalidOrigin=structuredClone(scene);invalidOrigin.assets[1].uvOrigin='sideways';
  assert.throws(()=>VibeEngine.validate(invalidOrigin),/UV/);
  const withoutUV=structuredClone(scene);withoutUV.assets[1].model.texcoords=undefined;
  assert.throws(()=>VibeEngine.validate(withoutUV),error=>error.message.includes('기본색 텍스처에 UV 좌표가 없습니다'));
  const missing=structuredClone(scene);missing.assets[1].baseColorImageId='missing';
  assert.throws(()=>VibeEngine.validate(missing),error=>error.message.includes('메시 ‘textured mesh’ (ID: mesh)의 기본색 텍스처가 PNG 이미지 에셋 ID ‘missing’를 찾지 못했습니다'));
  const missingNormal=structuredClone(scene);missingNormal.assets[1].normalImageId='missing';
  assert.throws(()=>VibeEngine.validate(missingNormal),error=>error.message.includes('법선 텍스처가 PNG 이미지 에셋 ID ‘missing’를 찾지 못했습니다'));
  const missingMetalRoughness=structuredClone(scene);missingMetalRoughness.assets[1].metalRoughnessImageId='missing';
  assert.throws(()=>VibeEngine.validate(missingMetalRoughness),error=>error.message.includes('금속·거칠기 텍스처가 PNG 이미지 에셋 ID ‘missing’를 찾지 못했습니다'));
  const wrongKind=structuredClone(scene);wrongKind.assets[1].normalImageId='mesh';
  assert.throws(()=>VibeEngine.validate(wrongKind),error=>error.message.includes('법선 텍스처가 PNG 이미지가 아닌 에셋 ID ‘mesh’를 가리킵니다'));
  const nonMesh=structuredClone(scene);nonMesh.assets.push({id:'audio_with_map',name:'audio with PBR field',kind:'audio',audioWav:'AAAA',normalImageId:'missing'});
  assert.throws(()=>VibeEngine.validate(nonMesh),error=>error.message.includes('에셋 ‘audio with PBR field’ (ID: audio_with_map)의 법선 텍스처는 정적 메시 에셋에만 연결할 수 있습니다'));
  const severalMissing=structuredClone(scene);Object.assign(severalMissing.assets[1],{baseColorImageId:'missing_base',normalImageId:'missing_normal',metalRoughnessImageId:'missing_mr'});
  let severalError;
  assert.throws(()=>VibeEngine.validate(severalMissing),error=>{severalError=error;return true;});
  assert.ok(severalError.message.includes('missing_base')&&severalError.message.includes('missing_normal')&&severalError.message.includes('missing_mr'),'all broken PBR links are reported together');
  const placedImage=structuredClone(scene);placedImage.objects.find(item=>item.type==='rock').assetId='image';
  assert.throws(()=>VibeEngine.validate(placedImage),/프로젝트 에셋/);
  const badPNG=structuredClone(scene);badPNG.assets[0].png='SGVsbG8=';
  assert.throws(()=>VibeEngine.validate(badPNG),/PNG/);
  const tooMany=structuredClone(scene);tooMany.assets=Array.from({length:65},(_,index)=>({id:'image_'+index,name:'image '+index,kind:'image',png}));
  assert.throws(()=>VibeEngine.validate(tooMany),/한도/);
});

test('project validation preserves bounded PBR values only on mesh assets',()=>{
  const scene=VibeEngine.starter();
  const rock=scene.objects.find(item=>item.type==='rock');
  scene.assets=[{id:'mesh',name:'PBR mesh',kind:'mesh',model:mesh,roughness:0,metalness:1}];
  rock.assetId='mesh';
  assert.deepEqual(VibeEngine.validate(scene).assets,[{id:'mesh',name:'PBR mesh',model:mesh,roughness:0,metalness:1}]);
  for(const [key,value] of [['roughness',-0.01],['roughness',1.01],['metalness',-0.01],['metalness',1.01]]){
    const invalid=structuredClone(scene);invalid.assets[0][key]=value;
    assert.throws(()=>VibeEngine.validate(invalid),/거칠기|금속성/);
  }
  const image=structuredClone(scene);image.assets.push({id:'image',name:'image',kind:'image',png,metalness:0.4});
  assert.throws(()=>VibeEngine.validate(image),/PNG/);
});

test('project validation preserves supported base-color alpha modes and cutoffs',()=>{
  const scene=VibeEngine.starter();
  scene.assets=[{id:'mesh',name:'mesh',kind:'mesh',model:mesh,baseColorImageId:'image',alphaMode:'MASK',alphaCutoff:0.37},{id:'image',name:'image',kind:'image',png}];
  assert.equal(VibeEngine.validate(scene).assets[0].alphaMode,'MASK');
  assert.equal(VibeEngine.validate(scene).assets[0].alphaCutoff,0.37);
  for(const update of [
    {alphaMode:'ADD'},
    {alphaMode:'BLEND',alphaCutoff:0.5},
    {alphaMode:'MASK',alphaCutoff:-0.01},
    {alphaMode:'MASK',alphaCutoff:1.01},
    {alphaMode:'OPAQUE',alphaCutoff:0.5},
  ]){
    const invalid=structuredClone(scene);Object.assign(invalid.assets[0],update);
    assert.throws(()=>VibeEngine.validate(invalid),/알파|alphaCutoff/);
  }
  const noBaseColor=structuredClone(scene);delete noBaseColor.assets[0].baseColorImageId;
  assert.throws(()=>VibeEngine.validate(noBaseColor),/알파|alphaMode/);
  const wrongKind=structuredClone(scene);wrongKind.assets[1].alphaMode='BLEND';
  assert.throws(()=>VibeEngine.validate(wrongKind),/PNG/);
});

test('native editor mesh bake preserves MASK cutoff and BLEND mode for the viewport',()=>{
  const originalLoader=THREE.TextureLoader;
  THREE.TextureLoader=class { load(url){const texture=new THREE.Texture();texture.image={src:url};return texture;} };
  try{
    const makeScene=alphaMode=>{
      const scene=VibeEngine.starter(),object=scene.objects.find(item=>item.type==='rock');
      const alphaAsset={id:'alpha_mesh',name:'alpha mesh',kind:'mesh',model:mesh,baseColorImageId:'alpha_image',alphaMode};
      if(alphaMode==='MASK')alphaAsset.alphaCutoff=.37;
      scene.assets=[alphaAsset,{id:'alpha_image',name:'alpha image',kind:'image',png}];
      object.assetId='alpha_mesh';
      return {scene,object};
    };
    const masked=makeScene('MASK'),maskResult=VibeMesh.bake(masked.scene),maskPart=maskResult.parts.find(part=>part.id===masked.object.id);
    assert.equal(maskPart.pbr.alphaMode,'MASK');
    assert.equal(maskPart.pbr.alphaCutoff,.37);
    assert.equal(maskResult.textures.length,1);
    assert.deepEqual(maskResult.warnings,[]);
    const fallback=VibeMesh.bake(masked.scene,[],undefined,false),fallbackPart=fallback.parts.find(part=>part.id===masked.object.id);
    assert.equal(fallbackPart.pbr,undefined,'older hosts keep the previous opaque/no-map fallback');
    assert.equal(Buffer.from(fallbackPart.vertices,'base64').length/24,3);
    assert.equal(fallback.textures.length,0);
    assert.match(fallback.warnings[0],/불투명 재질로 표시합니다/);
    const blended=makeScene('BLEND'),blendResult=VibeMesh.bake(blended.scene),blendPart=blendResult.parts.find(part=>part.id===blended.object.id);
    assert.equal(blendPart.pbr.alphaMode,'BLEND');
    assert.equal(Object.hasOwn(blendPart.pbr,'alphaCutoff'),false);
    assert.equal(blendResult.textures.length,1);
    assert.deepEqual(blendResult.warnings,[]);
  }finally{THREE.TextureLoader=originalLoader;}
});

test('project PNG bytes do not consume the existing 3 MiB scene and runtime-object JSON budget',()=>{
  const scene=VibeEngine.starter();
  const payload='iVBORw0KGgo'+'A'.repeat(4*1024*1024-11);
  scene.assets=[{id:'large_image',name:'large image',kind:'image',png:payload}];
  assert.ok(JSON.stringify(scene).length>3*1024*1024);
  assert.equal(VibeEngine.validate(scene).assets[0].png.length,payload.length);
  assert.equal(VibeEngine.validateRuntimeObjects([],scene.assets).length,0);
});

test('imported mesh geometry samples its assigned project PNG through UV coordinates',()=>{
  const originalLoader=THREE.TextureLoader;
  THREE.TextureLoader=class { load(url){const texture=new THREE.Texture();texture.image={src:url};return texture;} };
  const art=VibeArt.makeArt(THREE);
  try {
    const material=art.importedImageMaterial('image',png);
    const gltfMaterial=art.importedImageMaterial('gltf-image',png,'top-left');
    const objMaterial=art.importedImageMaterial('obj-image',png,'bottom-left');
    assert.equal(gltfMaterial.map.flipY,false,'glTF uses an upper-left texture origin');
    assert.equal(objMaterial.map.flipY,true,'OBJ uses a lower-left texture origin');
    assert.notEqual(gltfMaterial.map,objMaterial.map,'different UV origins need separate texture objects');
    const object={id:'textured',type:'rock',x:0,y:0,z:0,scale:1,color:'#ffffff'};
    const rendered=VibeArt.asset(art,object,VibeArt.palettes.grove,'grove',mesh,material);
    assert.equal(rendered.material.map.image.src,'data:image/png;base64,'+png);
    assert.equal(rendered.geometry.getAttribute('position').count,3);
    assert.deepEqual(Array.from(rendered.geometry.index.array),[0,1,2]);
    assert.deepEqual(Array.from(rendered.geometry.getAttribute('uv').array),mesh.texcoords);
    assert.equal(rendered.material.vertexColors,true);
  } finally {
    art.dispose();
    THREE.TextureLoader=originalLoader;
  }
});

test('imported mesh materials apply and reuse roughness and metalness',()=>{
  const originalLoader=THREE.TextureLoader;
  THREE.TextureLoader=class { load(url){const texture=new THREE.Texture();texture.image={src:url};return texture;} };
  const art=VibeArt.makeArt(THREE);
  try {
    const material=art.importedMeshMaterial(0.2,0.8);
    assert.equal(material.roughness,0.2);
    assert.equal(material.metalness,0.8);
    assert.equal(art.importedMeshMaterial(0.2,0.8),material,'identical authored values share a material');
    const object={id:'pbr',type:'rock',x:0,y:0,z:0,scale:1,color:'#ffffff'};
    const rendered=VibeArt.asset(art,object,VibeArt.palettes.grove,'grove',mesh,material);
    assert.equal(rendered.material,material,'untextured meshes use the edited PBR material');
    const textured=art.importedImageMaterial('image',png,'top-left',0.35,0.65);
    assert.equal(textured.roughness,0.35);
    assert.equal(textured.metalness,0.65);
    assert.equal(textured.map.flipY,false);
  } finally {
    art.dispose();
    THREE.TextureLoader=originalLoader;
  }
});

test('PBR texture maps use the right color spaces and packed channels',()=>{
  const originalLoader=THREE.TextureLoader;
  THREE.TextureLoader=class { load(url){const texture=new THREE.Texture();texture.image={src:url};return texture;} };
  const art=VibeArt.makeArt(THREE);
  try {
    const maps={
      baseColor:{id:'base',png},
      normal:{id:'normal',png},
      metalRoughness:{id:'packed',png},
    };
    const material=art.importedPBRMaterial(maps,'top-left',0.4,0.2);
    assert.equal(material.map.colorSpace,THREE.SRGBColorSpace,'base color decodes as sRGB');
    assert.equal(material.normalMap.colorSpace,THREE.NoColorSpace,'normal data stays linear');
    assert.equal(material.roughnessMap,material.metalnessMap,'packed texture feeds both glTF channels');
    assert.equal(material.roughnessMap.colorSpace,THREE.NoColorSpace,'packed data stays linear');
    assert.equal(material.normalMap.flipY,false,'all maps follow the mesh UV origin');
    assert.equal(material.roughness,0.4);
    assert.equal(material.metalness,0.2);
    assert.equal(art.importedPBRMaterial(maps,'top-left',0.4,0.2),material,'identical map assignments reuse a material');
    const samePNG={baseColor:{id:'same',png},normal:{id:'same',png}};
    const separateSemantics=art.importedPBRMaterial(samePNG,'bottom-left');
    assert.notEqual(separateSemantics.map,separateSemantics.normalMap,'one PNG uses separate sRGB and linear texture views');
  } finally {
    art.dispose();
    THREE.TextureLoader=originalLoader;
  }
});

test('base-color alpha modes select opaque, cutout, and blended material state',()=>{
  const originalLoader=THREE.TextureLoader;
  THREE.TextureLoader=class { load(url){const texture=new THREE.Texture();texture.image={src:url};return texture;} };
  const art=VibeArt.makeArt(THREE);
  try {
    const maps={baseColor:{id:'alpha',png}};
    const opaque=art.importedPBRMaterial(maps,'top-left',0.96,0,'OPAQUE');
    const mask=art.importedPBRMaterial(maps,'top-left',0.96,0,'MASK',0.37);
    const blend=art.importedPBRMaterial(maps,'top-left',0.96,0,'BLEND');
    assert.equal(opaque.transparent,false);
    assert.equal(opaque.alphaTest,0);
    assert.equal(opaque.depthWrite,true);
    assert.equal(mask.transparent,false);
    assert.equal(mask.alphaTest,0.37);
    assert.equal(mask.depthWrite,true);
    assert.equal(blend.transparent,true);
    assert.equal(blend.alphaTest,0);
    assert.equal(blend.depthWrite,false);
    assert.notEqual(opaque,mask,'opaque and masked materials must not share alpha state');
    assert.notEqual(mask,blend,'masked and blended materials must not share alpha state');
    assert.equal(art.importedPBRMaterial(maps,'top-left',0.96,0,'BLEND'),blend,'identical alpha settings reuse the material');
    const noBaseColor=art.importedPBRMaterial({normal:{id:'normal',png}},'top-left',0.96,0,'BLEND');
    assert.equal(noBaseColor.transparent,false,'normal-map alpha is not used as base-color transparency');
    assert.throws(()=>art.importedPBRMaterial(maps,'top-left',0.96,0,'MASK',1.01),/alphaMode/);
  } finally {
    art.dispose();
    THREE.TextureLoader=originalLoader;
  }
});
