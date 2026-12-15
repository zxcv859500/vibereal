/* Builds native GPU triangle buffers in the authoring process. */
(() => {
  'use strict';

  function bake(scene,projectFunctions=[],environmentOnly=false,authoring={},viewportAlphaSupported=true) {
    scene=globalThis.VibeEngine.validate(scene,projectFunctions,authoring);
    const T = globalThis.THREE;
    const {palettes, makeArt, background, terrain, asset} = globalThis.VibeArt;
    const extent = globalThis.VibeEngine.bounds(scene);
    const palette = palettes[scene.theme];
    const art = makeArt(T);
    const parts = [], colliders = [], textures = [], warnings = [];
    const transforms=globalThis.VibeTransforms.world(scene.objects);
    const light = new T.Vector3(-0.9, 1.75, 0.65).normalize();
    const sunlight = new T.Color(palette.sun);
    const haze = new T.Color(palette.haze);
    const pigment = new T.Color();
    const assets=new Map((scene.assets||[]).map(entry=>[entry.id,entry]));
    const textureSlots=new Map(),warningSet=new Set();
    let total = 0;

    // Positions stay relative to the object origin. Its live translation and
    // quaternion are applied by the native renderer when drawing each part.
    function part(id, meshes, pbr=null) {
      const worldMatrix=transforms.get(id);
      const inverse=worldMatrix ? globalThis.VibeTransforms.inverse(worldMatrix) : null;
      const count = meshes.reduce((sum, mesh) => sum + mesh.geometry.attributes.position.count, 0);
      const drawCount = meshes.reduce((sum,mesh)=>sum+(mesh.geometry.index?.count ?? mesh.geometry.attributes.position.count),0);
      total += drawCount;
      if (total > 600000) throw new Error('한 장면에 삼각형 200,000개까지 표시할 수 있습니다.');
      const textured=!!pbr;
      const values = new Float32Array(count * (textured?11:6));
      const indexed = meshes.some(mesh=>!!mesh.geometry.index);
      const indexValues = indexed ? new Uint32Array(drawCount) : null;
      let next = 0;
      let nextIndex = 0, vertexOffset = 0;
      for (const mesh of meshes) {
        const geometry = mesh.geometry;
        const {position, normal, color} = geometry.attributes;
        const uv=geometry.attributes.uv;
        const sourceIndex=geometry.index;
        const scale = mesh.scale.x;
        const distant = mesh.userData.distant;
        for (let i = 0; i < position.count; i++) {
          values[next++] = position.getX(i) * scale;
          values[next++] = position.getY(i) * scale;
          values[next++] = position.getZ(i) * scale;
          let nx=normal.getX(i),ny=normal.getY(i),nz=normal.getZ(i);
          if(inverse&&!textured){
            const x=inverse[0]*nx+inverse[1]*ny+inverse[2]*nz;
            const y=inverse[4]*nx+inverse[5]*ny+inverse[6]*nz;
            const z=inverse[8]*nx+inverse[9]*ny+inverse[10]*nz;
            const size=Math.hypot(x,y,z) || 1;nx=x/size;ny=y/size;nz=z/size;
          }
          if(textured){
            if(!uv||uv.count!==position.count)throw new Error('PBR 텍스처 맵을 사용하는 메시에는 정점마다 UV 좌표가 필요합니다.');
            values[next++]=Math.min(1,Math.max(0,color.getX(i)));
            values[next++]=Math.min(1,Math.max(0,color.getY(i)));
            values[next++]=Math.min(1,Math.max(0,color.getZ(i)));
            const normalLength=Math.hypot(nx,ny,nz)||1;
            values[next++]=nx/normalLength;values[next++]=ny/normalLength;values[next++]=nz/normalLength;
            values[next++]=uv.getX(i);values[next++]=uv.getY(i);
          }else{
            const sun = Math.max(0, nx*light.x + ny*light.y + nz*light.z) * 1.05;
            const sky = 0.47 + 0.15*ny;
            pigment.setRGB(color.getX(i)*(sky+sunlight.r*sun),
              color.getY(i)*(sky+sunlight.g*sun), color.getZ(i)*(sky+sunlight.b*sun));
            if (distant) pigment.lerp(haze, 0.40);
            pigment.convertLinearToSRGB();
            values[next++] = Math.min(1, pigment.r);
            values[next++] = Math.min(1, pigment.g);
            values[next++] = Math.min(1, pigment.b);
          }
        }
        if(indexValues){
          for(let i=0;i<(sourceIndex?.count ?? position.count);i++)
            indexValues[nextIndex++]=vertexOffset+(sourceIndex ? sourceIndex.getX(i) : i);
        }
        vertexOffset+=position.count;
        geometry.dispose();
      }
      const part={id,vertices:globalThis.encodeVertices(values)};
      if(indexValues)part.indices=globalThis.encodeVertices(indexValues);
      if(pbr)part.pbr=pbr;
      parts.push(part);
    }

    const outcrops = background(art, palette, extent);
    outcrops.userData.distant = true;
    part('', [outcrops, terrain(art, palette, extent, scene)]);
    if(environmentOnly){art.dispose();return {parts,colliders,extent};}
    const models = new Map((scene.assets || []).map(a => [a.id, a.model]));
    for (const obj of scene.objects) {
      if(obj.type==='entity'&&!obj.components?.render)continue;
      const sourceAsset=assets.get(obj.assetId);
      const imageFor=id=>{
        if(!id)return null;
        const image=assets.get(id);
        if(!image||image.kind!=='image'||typeof image.png!=='string'||!image.png)throw new Error('PBR 재질이 참조하는 PNG 에셋을 찾을 수 없습니다.');
        return image;
      };
      let alphaMode=sourceAsset?.alphaMode||'OPAQUE';
      let baseImage=imageFor(sourceAsset?.baseColorImageId),normalImage=imageFor(sourceAsset?.normalImageId),metalRoughnessImage=imageFor(sourceAsset?.metalRoughnessImageId);
      if(baseImage&&alphaMode!=='OPAQUE'&&!viewportAlphaSupported){
        const warning='기본색 투명도 MASK/BLEND는 이 네이티브 호스트에서 지원되지 않아 불투명 재질로 표시합니다.';
        if(!warningSet.has(obj.assetId)){warnings.push(warning);warningSet.add(obj.assetId);}
        baseImage=null;alphaMode='OPAQUE';
      }
      const uvOrigin=sourceAsset?.uvOrigin||'bottom-left';
      const hasTextureMaps=!!(baseImage||normalImage||metalRoughnessImage);
      let pbr=null,material=null;
      if(hasTextureMaps){
        const roughness=sourceAsset?.roughness??0.96,metalness=sourceAsset?.metalness??0;
        pbr={roughness,metalness};
        if(viewportAlphaSupported){
          pbr.alphaMode=alphaMode;
          if(alphaMode==='MASK')pbr.alphaCutoff=sourceAsset?.alphaCutoff??0.5;
        }
        for(const [role,field,image] of [
          ['baseColor','baseColorTextureId',baseImage],
          ['normal','normalTextureId',normalImage],
          ['metalRoughness','metalRoughnessTextureId',metalRoughnessImage]]){
          if(!image)continue;
          const key=image.id+'\0'+uvOrigin;
          let slot=textureSlots.get(key);
          if(!slot){
            slot='viewport_texture_'+textures.length;
            textureSlots.set(key,slot);
            textures.push({id:slot,imageId:image.id,uvOrigin});
          }
          pbr[field]=slot;
        }
        // The engine worker only bakes vertex data. It must not instantiate
        // browser texture loaders; native upload resolves these map references
        // against the separate, bounded PNG catalog below.
        material={map:baseImage?{}:null,normalMap:normalImage?{}:null,
          roughnessMap:metalRoughnessImage?{}:null,metalnessMap:metalRoughnessImage?{}:null};
      }
      const mesh = asset(art, {...obj,scale:1}, palette, scene.theme, models.get(obj.assetId),material);
      if (obj.body) {
        mesh.geometry.computeBoundingBox();
        const box = mesh.geometry.boundingBox;
        colliders.push({id:obj.id,
          half:box.getSize(new T.Vector3()).multiplyScalar(obj.scale/2).toArray(),
          offset:box.getCenter(new T.Vector3()).multiplyScalar(obj.scale).toArray()});
      }
      part(obj.id, [mesh],pbr);
    }
    art.dispose();
    return {parts, colliders, extent, textures, warnings};
  }

  // Prepares immutable, unit-local geometry resources separately from live actor
  // identities. Lighting is baked in the prototype's local basis, not recomputed
  // by a shader after a pose changes. Only byte-identical vertex colors/geometry
  // share a resource; this is not material instancing or dynamic lighting.
  function runtimeFields(value, allowed, required, label) {
    if(!value || typeof value!=='object' || Array.isArray(value))throw new Error(label+' 형식을 확인하세요.');
    for(const key of Object.keys(value))if(!allowed.includes(key))throw new Error(label+'의 알 수 없는 속성: '+key);
    for(const key of required)if(!Object.hasOwn(value,key))throw new Error(label+'의 필수 속성: '+key);
  }
  function runtimePrototypeItems(prototypes) {
    if(!Array.isArray(prototypes)||prototypes.length>4352)throw new Error('실행 원본은 4,352개 이하의 배열이어야 합니다.');
    const ids=new Set();
    return Array.from(prototypes,prototype=>{
      runtimeFields(prototype,['id','object'],['id','object'],'실행 원본');
      if(typeof prototype.id!=='string'||!/^[a-zA-Z0-9_-]{1,64}$/.test(prototype.id)||ids.has(prototype.id))throw new Error('실행 원본 ID가 중복되었거나 올바르지 않습니다.');
      ids.add(prototype.id);return prototype.object;
    });
  }
  function bakeRuntimeCatalog(input) {
    runtimeFields(input,['prototypes','assets','theme','alphaSupported'],['prototypes','theme'],'실행 메시 카탈로그');
    const {prototypes,theme}=input, assets=input.assets===undefined?[]:input.assets, alphaSupported=input.alphaSupported===true;
    if(!Array.isArray(assets))throw new Error('프로젝트 에셋 목록을 확인하세요.');
    const {palettes,makeArt,asset}=globalThis.VibeArt;
    if(typeof theme!=='string'||!Object.hasOwn(palettes,theme))throw new Error('실행 메시 테마를 확인하세요.');
    // Referenced image PNGs already have their own bounded project asset
    // budget; they are runtime texture payloads, not mesh/catalog metadata.
    const metadata={...input,assets:assets.filter(entry=>entry?.kind!=='image')};
    if(globalThis.VibeComponents.jsonBytes(metadata)>3*1024*1024)throw new Error('실행 메시 카탈로그는 JSON UTF-8 합계 3 MiB까지입니다.');
    const items=runtimePrototypeItems(prototypes);
    const objects=globalThis.VibeEngine.validateRuntimeObjects(items,assets,{parented:true});
    const assetById=new Map(assets.map(entry=>[entry.id,entry]));
    const usedAssetIds=new Set(objects.map(object=>object.assetId).filter(Boolean));
    const models=new Map(assets.map(entry=>[entry.id,entry.model]));
    const parts=[],prototypeMeshes=[],colliders=[],prepared=new Map(),encodedResources=new Map();
    const T=globalThis.THREE, palette=palettes[theme], art=makeArt(T);
    const light=new T.Vector3(-0.9,1.75,0.65).normalize(),sunlight=new T.Color(palette.sun),pigment=new T.Color();
    let residentVertices=0,residentDrawElements=0;
    try {
      for(let index=0;index<objects.length;index++){
        const obj=objects[index],prototypeId=prototypes[index].id;
        if(obj.type==='entity'&&!obj.components.render){
          prototypeMeshes.push({prototypeId,meshKey:null});continue;
        }
        // Procedural shapes use the authored object ID as their random seed.
        // Placement, parents and body settings do not change local geometry.
        // JSON normally collapses -0 to 0; preserve that bit in the preparation
        // cache too, so it never aliases two different Float32 vertex buffers.
        const sourceAsset=obj.assetId?assetById.get(obj.assetId):null;
        const baseColorImageId=sourceAsset?.baseColorImageId||'';
        const alphaMode=sourceAsset?.alphaMode||'OPAQUE';
        if(baseColorImageId&&alphaMode!=='OPAQUE'&&!alphaSupported)throw new Error('이 네이티브 플레이어는 MASK/BLEND 투명도 기능을 알리지 않았습니다. 지원되는 최신 플레이어를 실행하세요.');
        const normalImageId=sourceAsset?.normalImageId||'',metalRoughnessImageId=sourceAsset?.metalRoughnessImageId||'';
        const hasTextureMaps=!!(baseColorImageId||normalImageId||metalRoughnessImageId);
        const pbr=sourceAsset&&(hasTextureMaps||Object.hasOwn(sourceAsset,'roughness')||Object.hasOwn(sourceAsset,'metalness'))?{roughness:sourceAsset.roughness??0.96,metalness:sourceAsset.metalness??0}:null;
        if(pbr&&hasTextureMaps){
          if(baseColorImageId)pbr.baseColorImageId=baseColorImageId;
          if(normalImageId)pbr.normalImageId=normalImageId;
          if(metalRoughnessImageId)pbr.metalRoughnessImageId=metalRoughnessImageId;
          pbr.uvOrigin=sourceAsset.uvOrigin||'bottom-left';
          if(alphaMode!=='OPAQUE'){
            pbr.alphaMode=alphaMode;
            if(alphaMode==='MASK')pbr.alphaCutoff=sourceAsset.alphaCutoff??0.5;
          }
        }
        if(pbr&&(!Number.isFinite(pbr.roughness)||pbr.roughness<0||pbr.roughness>1||!Number.isFinite(pbr.metalness)||pbr.metalness<0||pbr.metalness>1))throw new Error('실행 메시의 roughness·metalness 범위는 0~1이어야 합니다.');
        const signature=JSON.stringify([obj.id,obj.type,obj.color,obj.components?.render?.shape,!!obj.portal,obj.assetId,obj.model,pbr],(_key,value)=>Object.is(value,-0)?{negativeZero:true}:value);
        let resource=prepared.get(signature);
        if(!resource){
          const mesh=asset(art,{...obj,scale:1},palette,theme,models.get(obj.assetId));
          const geometry=mesh.geometry;
          try {
            const {position,normal,color}=geometry.attributes,count=position.count,index=geometry.index,uv=geometry.attributes.uv;
            if(hasTextureMaps&&(!uv||uv.count!==count))throw new Error('PBR 텍스처 맵을 사용하는 메시에는 정점마다 UV 좌표가 필요합니다.');
            const drawCount=index?.count ?? count;
            if(!Number.isSafeInteger(count)||count<3||!Number.isSafeInteger(drawCount)||drawCount<3||drawCount%3)throw new Error('실행 메시의 삼각형을 확인하세요.');
            const textured=!!(pbr&&hasTextureMaps),stride=textured?11:pbr?9:6;
            const values=new Float32Array(count*stride);
            let next=0;
            for(let i=0;i<count;i++){
              values[next++]=position.getX(i);values[next++]=position.getY(i);values[next++]=position.getZ(i);
              let nx=normal.getX(i),ny=normal.getY(i),nz=normal.getZ(i);
              const normalLength=Math.hypot(nx,ny,nz);
              if(!Number.isFinite(normalLength)||normalLength<1e-8){nx=0;ny=pbr?1:0;nz=0;}else{nx/=normalLength;ny/=normalLength;nz/=normalLength;}
              if(pbr){
                values[next++]=Math.min(1,Math.max(0,color.getX(i)));values[next++]=Math.min(1,Math.max(0,color.getY(i)));values[next++]=Math.min(1,Math.max(0,color.getZ(i)));
                values[next++]=nx;values[next++]=ny;values[next++]=nz;
                if(textured){values[next++]=uv.getX(i);values[next++]=uv.getY(i);}
              }else{
                const sun=Math.max(0,nx*light.x+ny*light.y+nz*light.z)*1.05,sky=0.47+0.15*ny;
                pigment.setRGB(color.getX(i)*(sky+sunlight.r*sun),color.getY(i)*(sky+sunlight.g*sun),color.getZ(i)*(sky+sunlight.b*sun));
                pigment.convertLinearToSRGB();
                values[next++]=Math.min(1,pigment.r);values[next++]=Math.min(1,pigment.g);values[next++]=Math.min(1,pigment.b);
              }
            }
            if(!values.every(Number.isFinite))throw new Error('실행 메시 좌표와 색상은 유한한 숫자여야 합니다.');
            const vertices=globalThis.encodeVertices(values);
            const indexValues=index?new Uint32Array(index.count):null;
            if(indexValues)for(let i=0;i<index.count;i++)indexValues[i]=index.getX(i);
            const indices=indexValues?globalThis.encodeVertices(indexValues):'';
            // Production encodeVertices returns lossless Float32 little-endian
            // base64 for either stream. The array fallback supports test hooks.
            const encodedVertices=typeof vertices==='string'?vertices:JSON.stringify(Array.from(new Uint32Array(values.buffer)));
            const encodedIndices=typeof indices==='string'?indices:indexValues?JSON.stringify(Array.from(indexValues)):'';
            const encoded=encodedVertices+'\0'+encodedIndices+'\0'+JSON.stringify(pbr);
            let meshKey=encodedResources.get(encoded);
            if(meshKey===undefined){
              if(residentVertices+count>600000||residentDrawElements+drawCount>600000)throw new Error('실행 메시 카탈로그에는 삼각형 200,000개까지 준비할 수 있습니다.');
              residentVertices+=count;residentDrawElements+=drawCount;meshKey='mesh_'+parts.length;
              encodedResources.set(encoded,meshKey);parts.push({id:meshKey,vertices});
              if(encodedIndices)parts[parts.length-1].indices=indices;
              if(pbr)parts[parts.length-1].pbr=pbr;
            }
            geometry.computeBoundingBox();
            const box=geometry.boundingBox;
            resource={meshKey,half:box.getSize(new T.Vector3()).multiplyScalar(0.5).toArray(),offset:box.getCenter(new T.Vector3()).toArray()};
            prepared.set(signature,resource);
          } finally {geometry.dispose();}
        }
        prototypeMeshes.push({prototypeId,meshKey:resource.meshKey});
        // Legacy bodies derive their shape from visual bounds. Component
        // colliders already declare local size/offset, including renderless ones.
        if(obj.body)colliders.push({prototypeId,half:[...resource.half],offset:[...resource.offset]});
      }
      // The host must add the separate terrain/environment resource when checking
      // the complete visit's resident budget before installing any GPU resources.
      return {parts,prototypeMeshes,colliders};
    } finally {art.dispose();}
  }

  function bakeRuntimeVisit(input){
    if(!input||typeof input!=='object'||Array.isArray(input)||Object.keys(input).some(k=>!['scene','prototypes','projectFunctions','alphaSupported'].includes(k)))throw new Error('실행 화면 준비 입력을 확인하세요.');
    const scene=globalThis.VibeEngine.validate(input.scene,input.projectFunctions||[]);
    const sceneAssets=scene.assets||[];
    const objects=globalThis.VibeEngine.validateRuntimeObjects(runtimePrototypeItems(input.prototypes),sceneAssets,{parented:true});
    const usedAssetIds=new Set(objects.map(object=>object.assetId).filter(Boolean));
    const usedTextureIDs=new Set(sceneAssets.filter(asset=>usedAssetIds.has(asset.id)&&asset.kind!=='image').flatMap(asset=>[asset.baseColorImageId,asset.normalImageId,asset.metalRoughnessImageId]).filter(Boolean));
    const runtimeAssets=sceneAssets.filter(asset=>asset.kind!=='image'?usedAssetIds.has(asset.id):usedTextureIDs.has(asset.id));
    const catalog=bakeRuntimeCatalog({theme:scene.theme,assets:runtimeAssets,prototypes:input.prototypes,alphaSupported:input.alphaSupported===true});
    const environment=bake(scene,input.projectFunctions||[],true).parts[0];
    environment.id='environment';
    const vertexStride=part=>part.pbr&&(part.pbr.baseColorImageId||part.pbr.normalImageId||part.pbr.metalRoughnessImageId)?44:part.pbr?36:24;
    const drawElements=part=>part.indices?((part.indices.length*3/4-(part.indices.endsWith('==')?2:part.indices.endsWith('=')?1:0))/4):typeof part.vertices==='string'?(part.vertices.length*3/4-(part.vertices.endsWith('==')?2:part.vertices.endsWith('=')?1:0))/vertexStride(part):part.vertices.length/(vertexStride(part)/4);
    if([environment,...catalog.parts].reduce((sum,part)=>sum+drawElements(part),0)>600000)throw new Error('환경과 실행 메시 카탈로그는 합계 정점 600,000개까지 준비할 수 있습니다.');
    return {...catalog,parts:[environment,...catalog.parts],environmentMeshKey:environment.id};
  }
  globalThis.VibeMesh = {bake:(scene,projectFunctions,authoring,viewportAlphaSupported)=>bake(scene,projectFunctions,false,authoring,viewportAlphaSupported),bakeRuntimeCatalog,bakeRuntimeVisit};
})();
