/* Versioned scene format, starter projects and OBJ import. */
(() => {
  'use strict';

  const types = globalThis.VibeComponents.actorProfiles.map(profile=>profile.type);
  const typeNames = Object.fromEntries(globalThis.VibeComponents.actorProfiles.map(profile=>[profile.type,profile.label]));
  const themes = ['grove', 'dusk', 'frost'];

  function checkedKeys(value,keys,label) {
    if(!value || typeof value!=='object' || Array.isArray(value)) throw new Error(label+' 형식을 확인하세요.');
    const allowed=new Set(keys.split(' '));
    const unknown=Object.keys(value).find(key=>!allowed.has(key));
    if(unknown) throw new Error(label+'에 지원하지 않는 속성이 있습니다: '+unknown);
  }

  function checkedNumber(value, min, max, field) {
    if (!Number.isFinite(value) || value < min || value > max) {
      throw new Error(field + ' 값은 ' + min + '~' + max + ' 사이여야 합니다.');
    }
    return value;
  }

  function checkedName(value, field) {
    if (typeof value !== 'string' || !value.trim() || [...value.trim()].length > 80) {
      throw new Error(field + '은 1~80자로 입력하세요.');
    }
    return value.trim();
  }

  function checkedBundleFolder(value) {
    if(value===undefined)return undefined;
    if(typeof value!=='string'||new TextEncoder().encode(value).length>160||value.includes('\\'))
      throw new Error('에셋 저장 폴더는 프로젝트 안의 상대 경로여야 합니다.');
    if(value==='')return '';
    const parts=value.split('/');
    if(parts.length>4)throw new Error('에셋 저장 폴더는 최대 4단계까지 지원합니다.');
    for(const part of parts){
      if(!part||part==='.'||part==='..'||part!==part.trim()||part.endsWith('.')||!checkedName(part,'에셋 저장 폴더')||/[\p{Cc}<>:"|?*\\]/u.test(part))
        throw new Error('에셋 저장 폴더의 이름을 확인하세요.');
      const device=part.split('.',1)[0].toUpperCase();
      if(/^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9]|COM[¹²³]|LPT[¹²³])$/.test(device))
        throw new Error('에셋 저장 폴더 이름은 Windows 예약 장치 이름일 수 없습니다.');
    }
    return value;
  }

  function checkedModel(model) {
    checkedKeys(model,'name vertices indices normals texcoords','모델');
    if (!model || !Array.isArray(model.vertices) || !Array.isArray(model.indices)) {
      throw new Error('모델에는 정점과 면 배열이 필요합니다.');
    }
    const {vertices,indices}=model;
    if (vertices.length<9 || vertices.length>4096*3 || vertices.length%3) {
      throw new Error('모델은 XYZ 좌표를 가진 정점 3~4,096개까지 지원합니다.');
    }
    if (indices.length<3 || indices.length>8192*3 || indices.length%3) {
      throw new Error('모델은 삼각형 1~8,192개까지 지원합니다.');
    }
    if (Array.from(vertices).some(n=>!Number.isFinite(n) || n < -4 || n > 4)) {
      throw new Error('모델 정점 좌표는 -4~4 사이여야 합니다.');
    }
    if (Array.from(indices).some(i=>!Number.isInteger(i) || i<0 || i>=vertices.length/3)) {
      throw new Error('모델의 면이 존재하지 않는 정점을 참조합니다.');
    }
    const result={name:checkedName(model.name,'모델 이름'),vertices:[...vertices],indices:[...indices]};
    if(model.normals!==undefined){
      if(!Array.isArray(model.normals)||model.normals.length!==vertices.length||Array.from(model.normals).some(n=>!Number.isFinite(n)||n< -1.001||n>1.001))throw new Error('모델 법선 수와 값은 정점에 맞아야 합니다.');
      result.normals=[...model.normals];
    }
    if(model.texcoords!==undefined){
      if(!Array.isArray(model.texcoords)||model.texcoords.length!==vertices.length/3*2||Array.from(model.texcoords).some(n=>!Number.isFinite(n)||Math.abs(n)>1e6))throw new Error('모델 UV 수와 값을 확인하세요.');
      result.texcoords=[...model.texcoords];
    }
    return result;
  }

  function importOBJ(text,name,onProgress) {
    if (typeof text!=='string' || !text.trim()) throw new Error('OBJ 파일이 비어 있습니다.');
    if (text.length>2*1024*1024 || new TextEncoder().encode(text).length>2*1024*1024) {
      throw new Error('OBJ 파일은 2 MiB 이하로 선택하세요.');
    }
    const positions=[], texcoords=[], normals=[], polygons=[];
    let triangleCount=0, peak=0;
    const report=(stage,completed,total)=>{if(typeof onProgress==='function'&&onProgress(stage,completed,total)===false)throw new Error('OBJ 변환 진행 상태를 전달하지 못했습니다.');};
    const ignored=new Set(['vp','g','o','s','usemtl','mtllib']);
    const lines=text.replace(/^\uFEFF/,'').replace(/\\[ \t]*\r?\n/g,' ').split(/\r\n|\n|\r/);
    report('parse',0,lines.length);
    for(const [index,line] of lines.entries()){
      const tokens=line.split('#',1)[0].trim().split(/\s+/);
      const tag=tokens.shift();
      if(!tag || ignored.has(tag)) {
        if((index+1)%256===0||index+1===lines.length)report('parse',index+1,lines.length);
        continue;
      }
      const fail=msg=>{throw new Error('OBJ '+(index+1)+'행 · '+msg);};
      if(tag==='v'){
        if(positions.length>=4096) fail('정점은 최대 4,096개입니다.');
        const xyz=tokens.slice(0,3).map(Number);
        if(xyz.length!==3 || !xyz.every(Number.isFinite)) fail('v에는 숫자 좌표 세 개가 필요합니다.');
        if(tokens.length===4) {
          const w=Number(tokens[3]);
          if(!Number.isFinite(w) || w===0) fail('동차 좌표 w가 올바르지 않습니다.');
          for(let k=0;k<3;k++) xyz[k]/=w;
          if(!xyz.every(Number.isFinite)) fail('정점 좌표를 해석할 수 없습니다.');
        }
        peak=Math.max(peak,...xyz.map(Math.abs));
        positions.push(xyz);
      } else if(tag==='vt'){
        if(texcoords.length>=16384) fail('UV 좌표는 최대 16,384개입니다.');
        const uv=tokens.slice(0,2).map(Number);
        if(uv.length<1 || uv.length>2 || !uv.every(Number.isFinite)) fail('vt에는 유한한 UV 좌표가 필요합니다.');
        texcoords.push([uv[0],uv[1]||0]);
      } else if(tag==='vn'){
        if(normals.length>=16384) fail('법선은 최대 16,384개입니다.');
        const normal=tokens.slice(0,3).map(Number);
        if(normal.length!==3 || !normal.every(Number.isFinite)) fail('vn에는 유한한 좌표 세 개가 필요합니다.');
        const length=Math.hypot(...normal);
        if(!length) fail('vn 법선 길이는 0일 수 없습니다.');
        normals.push(normal.map(value=>value/length));
      } else if(tag==='f'){
        const face=[];
        for(const token of tokens){
          if(!/^[+-]?\d+(?:\/(?:[+-]?\d+)?(?:\/[+-]?\d+)?)?$/.test(token)) fail('지원하지 않는 면 인덱스입니다.');
          const parts=token.split('/');
          if((parts.length===2&&!parts[1])||(parts.length===3&&!parts[2])) fail('면의 UV·법선 인덱스가 비어 있습니다.');
          const resolve=(raw,count,label)=>{
            if(!raw) return -1;
            const value=Number(raw);
            if(!Number.isSafeInteger(value)||value===0) fail(label+' 인덱스는 1부터 시작하며 음수도 사용할 수 있습니다.');
            const resolved=value>0?value-1:count+value;
            if(resolved<0) fail(label+' 인덱스가 범위를 벗어났습니다.');
            return resolved;
          };
          const ref={v:resolve(parts[0],positions.length,'정점'),vt:resolve(parts[1],texcoords.length,'UV'),vn:resolve(parts[2],normals.length,'법선')};
          const previous=face.at(-1);
          if(!previous||previous.v!==ref.v||previous.vt!==ref.vt||previous.vn!==ref.vn) face.push(ref);
        }
        const same=(a,b)=>a.v===b.v&&a.vt===b.vt&&a.vn===b.vn;
        if(face.length>1 && same(face.at(-1),face[0])) face.pop();
        if(face.length<3 || new Set(face.map(ref=>ref.v)).size!==face.length) fail('면에는 중복 없는 정점 세 개 이상이 필요합니다.');
        triangleCount+=face.length-2;
        if(triangleCount>8192) fail('삼각형으로 나눈 결과가 8,192개를 초과합니다.');
        polygons.push({face,line:index+1});
      } else fail(tag+' 요소는 지원하지 않습니다. 다각형 메쉬로 내보내세요.');
      if((index+1)%256===0||index+1===lines.length)report('parse',index+1,lines.length);
    }
    if(!polygons.length || positions.length<3) throw new Error('OBJ에서 정점(v)과 표면(f)을 찾을 수 없습니다.');
    // Pre-scale very large/small input coordinates before calculating extents.
    const min=[Infinity,Infinity,Infinity], max=[-Infinity,-Infinity,-Infinity];
    report('normalize',0,positions.length);
    for(const [index,xyz] of positions.entries()) {
      for(let k=0;k<3;k++){
        xyz[k]/=peak || 1;
        min[k]=Math.min(min[k],xyz[k]);max[k]=Math.max(max[k],xyz[k]);
      }
      if((index+1)%64===0||index+1===positions.length)report('normalize',index+1,positions.length);
    }
    const span=Math.max(...max.map((n,k)=>n-min[k]));
    if(!span) throw new Error('모든 정점이 같은 위치에 있습니다.');
    const origin=[(max[0]+min[0])/2,min[1],(max[2]+min[2])/2];
    const vertices=[],indices=[],outNormals=[],outUV=[],remap=new Map();
    const hasNormals=polygons.some(({face})=>face.some(ref=>ref.vn>=0));
    const hasUV=polygons.some(({face})=>face.some(ref=>ref.vt>=0));
    const referenceCount=polygons.reduce((total,{face})=>total+face.length,0);
    const meshTotal=positions.length*2+referenceCount+polygons.length;
    let meshDone=0;
    report('mesh',0,meshTotal);
    const sourceVertices=[];
    for(const [index,xyz] of positions.entries()){
      sourceVertices.push(xyz.map((n,k)=>Math.round((n-origin[k])/span*2e6)/1e6 || 0));
      meshDone++;
      if(meshDone%64===0||index+1===positions.length)report('mesh',meshDone,meshTotal);
    }
    const firstRefs=Array(positions.length).fill(null);
    for(const {face} of polygons) for(const ref of face) {
      if(!firstRefs[ref.v]) firstRefs[ref.v]=ref;
      meshDone++;
      if(meshDone%64===0)report('mesh',meshDone,meshTotal);
    }
    for(let position=0;position<positions.length;position++){
      const ref=firstRefs[position]||{v:position,vt:-1,vn:-1},key=ref.v+'/'+ref.vt+'/'+ref.vn;
      remap.set(key,position);vertices.push(...sourceVertices[position]);
      if(hasNormals) outNormals.push(...(ref.vn>=0?normals[ref.vn]:[0,0,0]));
      if(hasUV) outUV.push(...(ref.vt>=0?texcoords[ref.vt]:[0,0]));
      meshDone++;
      if(meshDone%64===0||position+1===positions.length)report('mesh',meshDone,meshTotal);
    }
    function addTriangle(a,b,c,line){
      const points=[a,b,c].map(ref=>sourceVertices[ref.v]);
      const dx=points[1][0]-points[0][0],dy=points[1][1]-points[0][1],dz=points[1][2]-points[0][2];
      const ex=points[2][0]-points[0][0],ey=points[2][1]-points[0][1],ez=points[2][2]-points[0][2];
      if(Math.hypot(dy*ez-dz*ey,dz*ex-dx*ez,dx*ey-dy*ex)<=1e-14) return;
      for(const ref of [a,b,c]){
        if(ref.v>=positions.length||ref.vt>=texcoords.length&&ref.vt>=0||ref.vn>=normals.length&&ref.vn>=0) throw new Error('OBJ '+line+'행 · 존재하지 않는 정점·UV·법선 인덱스입니다.');
        const key=ref.v+'/'+ref.vt+'/'+ref.vn;
        let index=remap.get(key);
        if(index===undefined){
          if(vertices.length/3>=4096) throw new Error('OBJ '+line+'행 · 속성 경계 분리 후 정점은 최대 4,096개입니다.');
          index=vertices.length/3;remap.set(key,index);vertices.push(...sourceVertices[ref.v]);
          if(hasNormals) outNormals.push(...(ref.vn>=0?normals[ref.vn]:[0,0,0]));
          if(hasUV) outUV.push(...(ref.vt>=0?texcoords[ref.vt]:[0,0]));
        }
        indices.push(index);
      }
    }
    for(const [faceIndex,{face,line}] of polygons.entries()){
      if(face.some(ref=>ref.v>=positions.length||ref.vt>=texcoords.length&&ref.vt>=0||ref.vn>=normals.length&&ref.vn>=0)) throw new Error('OBJ '+line+'행 · 존재하지 않는 정점·UV·법선 인덱스입니다.');
      if(face.length===3){
        addTriangle(...face,line);
        meshDone++;
        if(meshDone%16===0||faceIndex+1===polygons.length)report('mesh',meshDone,meshTotal);
        continue;
      }
      // Project onto the dominant plane to tessellate convex and concave faces.
      const normal=[0,0,0];
      face.forEach((ref,j)=>{
        const a=positions[ref.v],b=positions[face[(j+1)%face.length].v];
        normal[0]+=(a[1]-b[1])*(a[2]+b[2]);
        normal[1]+=(a[2]-b[2])*(a[0]+b[0]);
        normal[2]+=(a[0]-b[0])*(a[1]+b[1]);
      });
      const abs=normal.map(Math.abs), axis=abs.indexOf(Math.max(...abs));
      const u=(axis+1)%3,v=(axis+2)%3;
      const outline=face.map(ref=>new window.THREE.Vector2(positions[ref.v][u],positions[ref.v][v]));
      for(const [a,b,c] of window.THREE.ShapeUtils.triangulateShape(outline,[])){
        const orientation=(outline[b].x-outline[a].x)*(outline[c].y-outline[a].y)-(outline[b].y-outline[a].y)*(outline[c].x-outline[a].x);
        if(orientation*normal[axis]>=0) addTriangle(face[a],face[b],face[c],line);
        else addTriangle(face[a],face[c],face[b],line);
      }
      meshDone++;
      if(meshDone%16===0||faceIndex+1===polygons.length)report('mesh',meshDone,meshTotal);
    }
    if(!indices.length) throw new Error('면적이 있는 삼각형을 찾을 수 없습니다.');
    return checkedModel({name,vertices,indices,...(hasNormals?{normals:outNormals}:{}),...(hasUV?{texcoords:outUV}:{})});
  }

  const validId = id => typeof id === 'string' && /^[a-zA-Z0-9_-]{1,64}$/.test(id);
  const maxAudioBase64Chars=Math.ceil(8*1024*1024/3)*4;
  const validAudioBase64=value=>typeof value==='string'&&value.length>0&&value.length<=maxAudioBase64Chars&&value.length%4===0&&/^[A-Za-z0-9+/]*={0,2}$/.test(value);
  const validEmbeddedGLTFURI=(value,types)=>{
    if(typeof value!=='string'||value.length===0||value.length>16*1024*1024)return false;
    const match=value.match(/^data:([^;,]+);base64,([A-Za-z0-9+/]+={0,2})$/i);
    return !!match&&types.includes(match[1].toLowerCase())&&match[2].length%4===0;
  };
  function checkedProjectAssetMetadata(item, projectVersion) {
    const result={};
    if(Object.hasOwn(item,'tags')){
      if(!Number.isInteger(projectVersion)||projectVersion<35)throw new Error('에셋 태그에는 프로젝트 형식 35가 필요합니다.');
      if(!Array.isArray(item.tags)||item.tags.length>16)throw new Error('에셋 태그는 16개 이하의 배열이어야 합니다.');
      result.tags=item.tags.map(tag=>{
        if(typeof tag!=='string'||!tag||tag.trim()!==tag||tag.normalize('NFC')!==tag||[...tag].length>32||/[\u0000-\u001f\u007f-\u009f,]/.test(tag))throw new Error('에셋 태그는 쉼표·제어 문자 없이 NFC 1~32자로 입력해야 합니다.');
        return tag;
      });
    }
    const limits={license:128,sourceUrl:2048,creator:120,creationTool:120};
    const present=Object.keys(limits).some(field=>Object.hasOwn(item,field));
    if(present&&(!Number.isInteger(projectVersion)||projectVersion<36))throw new Error('에셋 출처 메타데이터에는 프로젝트 형식 36이 필요합니다.');
    if(!present)return result;
    for(const [field,limit] of Object.entries(limits)){
      if(!Object.hasOwn(item,field))continue;
      const value=item[field];
      if(typeof value!=='string'||value.trim()!==value||value.normalize('NFC')!==value||[...value].length>limit||/[\u0000-\u001f\u007f-\u009f]/.test(value))throw new Error('에셋 출처 메타데이터의 공백·Unicode·문자 길이를 확인하세요.');
      if(field==='sourceUrl'&&value){
        const match=value.match(/^(https?):\/\/([^/?#]+)(?:[/?#][\s\S]*)?$/i),authority=match?.[2];
        if(!authority||authority.includes('@')||/[\s\\]/.test(authority))throw new Error('에셋 출처 URL은 사용자 정보가 없는 절대 HTTP 또는 HTTPS 주소여야 합니다.');
        let hostname=authority;
        if(authority.startsWith('[')){
          const end=authority.indexOf(']');
          if(end<2||(authority.length>end+1&&!/^:\d+$/.test(authority.slice(end+1))))throw new Error('에셋 출처 URL은 사용자 정보가 없는 절대 HTTP 또는 HTTPS 주소여야 합니다.');
          hostname=authority.slice(1,end);
        }else{
          const colon=authority.lastIndexOf(':');
          if(colon>=0){if(authority.indexOf(':')!==colon||!/^:\d+$/.test(authority.slice(colon)))throw new Error('에셋 출처 URL은 사용자 정보가 없는 절대 HTTP 또는 HTTPS 주소여야 합니다.');hostname=authority.slice(0,colon);}
        }
        let utf8Bytes=0;
        for(const character of value){const code=character.codePointAt(0);utf8Bytes+=code<=0x7f?1:code<=0x7ff?2:code<=0xffff?3:4;}
        if(!hostname||utf8Bytes>2048)throw new Error('에셋 출처 URL의 호스트 또는 UTF-8 길이를 확인하세요.');
        const normalizedScheme=value.replace(/^(https?):/i,scheme=>scheme.toLowerCase());
        const parts=normalizedScheme.match(/^(https?):\/\/([^/?#]+)([^?#]*)(?:\?([^#]*))?(?:#(.*))?$/i);
        if(!parts||/[^\x00-\x7f]/.test(parts[2]+parts[3]+(parts[5]||'')))throw new Error('에셋 출처 URL은 Go 프로젝트 형식의 정규 URL이어야 합니다.');
        const [,scheme,rawAuthority,rawPath,rawQuery,rawFragment]=parts;
        if(/%(?![0-9a-f]{2})/i.test(rawAuthority+rawPath+(rawFragment||'')))throw new Error('에셋 출처 URL은 Go 프로젝트 형식의 정규 URL이어야 합니다.');
        const escapeGoURLComponent=(input,fragment=false)=>{
          let escaped='';
          const allowed=/^[A-Za-z0-9\-._~!$&'()*+,;=:@\[\]\/\?]$/;
          for(let index=0;index<input.length;index++){
            const character=input[index];
            if(character==='%'&&index+2<input.length){escaped+=input.slice(index,index+3);index+=2;continue;}
            if(allowed.test(character)&& (fragment||character!=='?')){escaped+=character;continue;}
            escaped+=`%${character.charCodeAt(0).toString(16).toUpperCase().padStart(2,'0')}`;
          }
          return escaped;
        };
        const serialized=`${scheme.toLowerCase()}://${rawAuthority}${escapeGoURLComponent(rawPath)}${rawQuery===undefined?'':`?${rawQuery}`}${rawFragment?`#${escapeGoURLComponent(rawFragment,true)}`:''}`;
        if(serialized!==normalizedScheme)throw new Error('에셋 출처 URL은 Go 프로젝트 형식의 정규 URL이어야 합니다.');
        result[field]=normalizedScheme;
        continue;
      }
      result[field]=value;
    }
    return result;
  }
  function checkedAsset(item, library, projectVersion, preserveAuthoringMetadata) {
    checkedKeys(item,'id name kind model png audioWav baseColorImageId normalImageId metalRoughnessImageId uvOrigin bundleFolder tags license sourceUrl creator creationTool roughness metalness alphaMode alphaCutoff skeletalGltf skeletalCenter animationClips animationClip','에셋');
    if(!item || !validId(item.id) || library.has(item.id)) throw new Error('에셋 ID가 중복되었거나 올바르지 않습니다.');
    const name=checkedName(item.name,'에셋 이름');
    const bundleFolder=checkedBundleFolder(item.bundleFolder);
    const metadata=preserveAuthoringMetadata?checkedProjectAssetMetadata(item,projectVersion):{};
    if(item.kind==='image'){
      if(typeof item.png!=='string'||!item.png.startsWith('iVBORw0KGgo')||item.png.length>5592408||item.png.length%4!==0||!/^[A-Za-z0-9+/]*={0,2}$/.test(item.png)||item.model!==undefined||item.audioWav!==undefined||item.skeletalGltf!==undefined||item.skeletalCenter!==undefined||item.animationClips!==undefined||item.animationClip!==undefined||item.baseColorImageId!==undefined||item.normalImageId!==undefined||item.metalRoughnessImageId!==undefined||item.uvOrigin!==undefined||item.roughness!==undefined||item.metalness!==undefined||item.alphaMode!==undefined||item.alphaCutoff!==undefined)
        throw new Error('PNG 이미지 에셋의 형식을 확인하세요.');
      const asset={id:item.id,name,kind:'image',png:item.png,...(bundleFolder===undefined?{}:{bundleFolder}),...metadata};
      library.set(item.id,{model:null,uses:0,asset});
      return asset;
    }
    if(item.kind==='audio'){
      if(typeof item.audioWav!=='string'||item.model!==undefined||item.png!==undefined||item.skeletalGltf!==undefined||item.skeletalCenter!==undefined||item.animationClips!==undefined||item.animationClip!==undefined||item.baseColorImageId!==undefined||item.normalImageId!==undefined||item.metalRoughnessImageId!==undefined||item.uvOrigin!==undefined||item.roughness!==undefined||item.metalness!==undefined||item.alphaMode!==undefined||item.alphaCutoff!==undefined)
        throw new Error('WAV 오디오 에셋의 형식을 확인하세요.');
      // The editor and standalone browser player load the full WAV parser.
      // Native Goja validators only need the bounded serialized shape here;
      // their project input has already passed the Go WAV parser.
      const audioParser=globalThis.VibeAudioAssets;
      if(!audioParser&&!validAudioBase64(item.audioWav))throw new Error('WAV 오디오 에셋의 base64 형식을 확인하세요.');
      const info=audioParser?.inspectBase64(item.audioWav) || null;
      const asset={id:item.id,name,kind:'audio',audioWav:item.audioWav,...(bundleFolder===undefined?{}:{bundleFolder}),...metadata};
      library.set(item.id,{model:null,uses:0,asset,audioInfo:info});
      return asset;
    }
    if(item.kind!==undefined&&item.kind!=='mesh') throw new Error('지원하지 않는 에셋 종류입니다.');
    if(item.png!==undefined||item.audioWav!==undefined) throw new Error('메시 에셋에는 PNG·WAV 파일을 저장할 수 없습니다.');
    const model=checkedModel(item.model),asset={id:item.id,name,model,...(bundleFolder===undefined?{}:{bundleFolder}),...metadata};
    if(item.skeletalGltf!==undefined){
      if(typeof item.skeletalGltf!=='string'||!item.skeletalGltf||item.skeletalGltf.length>16*1024*1024||!Array.isArray(item.skeletalCenter)||item.skeletalCenter.length!==3||!Array.isArray(item.animationClips)||item.animationClips.length<1||item.animationClips.length>32)
        throw new Error('스켈레탈 glTF payload·중심·클립 수를 확인하세요.');
      let gltf;
      try{gltf=JSON.parse(item.skeletalGltf);}catch{throw new Error('스켈레탈 glTF JSON을 읽을 수 없습니다.');}
      if(!gltf||gltf.asset?.version!=='2.0'||!Array.isArray(gltf.skins)||!gltf.skins.length||!Array.isArray(gltf.animations)||gltf.animations.length!==item.animationClips.length||!Array.isArray(gltf.buffers)||gltf.buffers.length<1||gltf.buffers.length>16||gltf.buffers.some(buffer=>!buffer||typeof buffer!=='object'||!Number.isInteger(buffer.byteLength)||buffer.byteLength<1||!validEmbeddedGLTFURI(buffer.uri,['application/octet-stream','application/gltf-buffer']))||!Array.isArray(gltf.bufferViews)||gltf.images!==undefined&&!Array.isArray(gltf.images)||Array.isArray(gltf.images)&&gltf.images.some(image=>!image||typeof image!=='object'||Array.isArray(image)||image.uri!==undefined&&(image.bufferView!==undefined||!validEmbeddedGLTFURI(image.uri,['image/png','image/jpeg']))||image.uri===undefined&&(!Number.isInteger(image.bufferView)||image.bufferView<0||image.bufferView>=gltf.bufferViews.length||!['image/png','image/jpeg'].includes(image.mimeType))))
        throw new Error('스켈레탈 glTF에는 skin·animation과 포함된 buffer·image가 필요합니다.');
      if(item.skeletalCenter.some(value=>!Number.isFinite(value)||Math.abs(value)>1e6))throw new Error('스켈레탈 메시 중심 좌표를 확인하세요.');
      const clips=item.animationClips.map((clip,index)=>{
        if(!clip||typeof clip!=='object'||typeof clip.name!=='string'||!clip.name.trim()||[...clip.name].length>80||!Number.isFinite(clip.duration)||clip.duration<=0||clip.duration>600)throw new Error('애니메이션 클립 '+(index+1)+'의 이름·길이를 확인하세요.');
        return {name:clip.name,duration:clip.duration};
      });
      if(new Set(clips.map(clip=>clip.name)).size!==clips.length)throw new Error('애니메이션 클립 이름은 중복할 수 없습니다.');
      if(gltf.animations.some((animation,index)=>!animation||typeof animation!=='object'||animation.name!==clips[index].name))throw new Error('애니메이션 클립 이름과 glTF track이 일치하지 않습니다.');
      if(item.animationClip!==undefined&&typeof item.animationClip!=='string'||item.animationClip&&!clips.some(clip=>clip.name===item.animationClip))throw new Error('선택한 애니메이션 클립이 에셋에 없습니다.');
      asset.skeletalGltf=item.skeletalGltf;asset.skeletalCenter=[...item.skeletalCenter];asset.animationClips=clips;asset.animationClip=item.animationClip||clips[0].name;
    }else if(item.skeletalCenter!==undefined||item.animationClips!==undefined||item.animationClip!==undefined){
      throw new Error('스켈레탈 클립 메타데이터에는 skeletalGltf payload가 필요합니다.');
    }
    if(item.uvOrigin!==undefined){
      if(!['top-left','bottom-left'].includes(item.uvOrigin)||!model.texcoords)throw new Error('메시 UV 원점과 UV 좌표를 확인하세요.');
      asset.uvOrigin=item.uvOrigin;
    }
    if(item.baseColorImageId!==undefined){
      if(!validId(item.baseColorImageId))throw new Error('기본색 이미지 ID를 확인하세요.');
      asset.baseColorImageId=item.baseColorImageId;
    }
    if(item.normalImageId!==undefined){
      if(!validId(item.normalImageId))throw new Error('법선 이미지 ID를 확인하세요.');
      asset.normalImageId=item.normalImageId;
    }
    if(item.metalRoughnessImageId!==undefined){
      if(!validId(item.metalRoughnessImageId))throw new Error('금속·거칠기 이미지 ID를 확인하세요.');
      asset.metalRoughnessImageId=item.metalRoughnessImageId;
    }
    if(item.roughness!==undefined)asset.roughness=checkedNumber(item.roughness,0,1,'거칠기');
    if(item.metalness!==undefined)asset.metalness=checkedNumber(item.metalness,0,1,'금속성');
    if(item.alphaMode!==undefined){
      if(!['OPAQUE','MASK','BLEND'].includes(item.alphaMode)||!asset.baseColorImageId)throw new Error('기본색 텍스처 알파 모드를 사용하려면 연결된 기본색 PNG가 필요합니다.');
      asset.alphaMode=item.alphaMode;
    }
    if(item.alphaCutoff!==undefined){
      if(asset.alphaMode!=='MASK')throw new Error('alphaCutoff는 MASK 모드에서만 지정할 수 있습니다.');
      asset.alphaCutoff=checkedNumber(item.alphaCutoff,0,1,'알파 컷오프');
    }
    library.set(item.id,{model,uses:0,asset});
    return asset;
  }
  function validateUpperBodyAnimationLayer(asset,animation){
    let gltf;
    try{gltf=JSON.parse(asset.skeletalGltf);}catch{throw new Error('상체 레이어의 스켈레탈 glTF를 읽을 수 없습니다.');}
    const nodes=gltf.nodes||[],skins=gltf.skins||[],jointNodes=new Set(),scenes=gltf.scenes||[];
    let roots;
    if(scenes.length){
      const sceneIndex=Number.isInteger(gltf.scene)?gltf.scene:0,scene=scenes[sceneIndex];
      if(!scene||!Array.isArray(scene.nodes))throw new Error('상체 레이어의 기본 glTF scene을 읽을 수 없습니다.');
      roots=scene.nodes;
    }else{
      const childNodes=new Set();
      nodes.forEach(node=>{for(const child of node?.children||[])if(Number.isInteger(child))childNodes.add(child);});
      roots=nodes.map((_,index)=>index).filter(index=>!childNodes.has(index));
    }
    const activeSceneNodes=new Set(),pendingSceneNodes=roots.slice();
    while(pendingSceneNodes.length){
      const index=pendingSceneNodes.pop();
      if(!Number.isInteger(index)||index<0||index>=nodes.length)throw new Error('상체 레이어의 기본 glTF scene node 인덱스가 올바르지 않습니다.');
      if(activeSceneNodes.has(index))continue;
      activeSceneNodes.add(index);
      for(const child of nodes[index]?.children||[])pendingSceneNodes.push(child);
    }
    for(const index of activeSceneNodes){
      const node=nodes[index];
      if(!Number.isInteger(node?.skin)||!Number.isInteger(node?.mesh))continue;
      for(const joint of skins[node.skin]?.joints||[])if(Number.isInteger(joint)&&activeSceneNodes.has(joint))jointNodes.add(joint);
    }
    const animationNodes=new Set(jointNodes),parents=new Map();
    nodes.forEach((node,index)=>{for(const child of node?.children||[])if(Number.isInteger(child))parents.set(child,index);});
    for(const joint of jointNodes){
      const seen=new Set([joint]);
      for(let parent=parents.get(joint);Number.isInteger(parent)&&!seen.has(parent);parent=parents.get(parent)){
        seen.add(parent);animationNodes.add(parent);
      }
    }
    const matches=[];
    nodes.forEach((node,index)=>{if(node?.name===animation.upperBodyRoot)matches.push(index);});
    if(matches.length!==1||!jointNodes.has(matches[0]))throw new Error('상체 루트 본 이름은 실제 스키닝 메시가 사용하는 glTF joint 하나와 정확히 일치해야 합니다.');
    const upper=new Set(),pending=[matches[0]];
    while(pending.length){const index=pending.pop();if(upper.has(index))continue;upper.add(index);for(const child of nodes[index]?.children||[])pending.push(child);}
    const rootMotionNodes=new Set();
    if(animation.rootMotionNode)nodes.forEach((node,index)=>{if(node?.name===animation.rootMotionNode)rootMotionNodes.add(index);});
    const clips=new Map((gltf.animations||[]).map(clip=>[clip?.name,clip]));
    for(const name of [animation.idleClip,animation.moveClip,animation.attackClip]){
      const clip=clips.get(name);if(!clip)throw new Error('상체 레이어의 클립을 glTF에서 찾을 수 없습니다: '+name);
      let hasUpper=false,hasLower=false;
      for(const channel of clip.channels||[]){const index=channel?.target?.node;if(!Number.isInteger(index)||!animationNodes.has(index))continue;if(channel?.target?.path==='translation'&&rootMotionNodes.has(index))continue;if(upper.has(index))hasUpper=true;else hasLower=true;}
      if(name===animation.attackClip&&!hasUpper)throw new Error('공격 클립에 상체 루트 본 하위의 트랙이 없습니다.');
      if((name===animation.idleClip||name===animation.moveClip)&&!hasLower)throw new Error('대기·이동 클립에는 상체 루트 본 바깥의 트랙이 필요합니다.');
    }
  }
  function validateRootMotionAnimation(asset,animation){
    let document;
    try{document=JSON.parse(asset.skeletalGltf);}catch{throw new Error('루트 모션 스켈레탈 glTF를 읽을 수 없습니다.');}
    const nodes=document.nodes||[],roots=Array.isArray(document.scenes?.[document.scene??0]?.nodes)?document.scenes[document.scene??0].nodes:nodes.map((_,index)=>index).filter(index=>!nodes.some(node=>node?.children?.includes(index)));
    const active=new Set(),pending=roots.slice();
    while(pending.length){const index=pending.pop();if(!Number.isInteger(index)||index<0||index>=nodes.length)throw new Error('루트 모션 기본 scene node 인덱스가 올바르지 않습니다.');if(active.has(index))continue;active.add(index);for(const child of nodes[index]?.children||[])pending.push(child);}
    const joints=new Set();
    for(const index of active){const node=nodes[index];if(!Number.isInteger(node?.skin)||!Number.isInteger(node?.mesh))continue;const skin=document.skins?.[node.skin];if(!skin||!Array.isArray(skin.joints))throw new Error('루트 모션 기본 scene의 skin을 확인하세요.');for(const joint of skin.joints)if(active.has(joint))joints.add(joint);}
    const matches=[];nodes.forEach((node,index)=>{if(node?.name===animation.rootMotionNode)matches.push(index);});
    if(matches.length!==1||!active.has(matches[0])||!joints.has(matches[0]))throw new Error('루트 모션 본은 기본 scene의 스키닝 메시가 사용하는 고유 joint여야 합니다.');
    const parents=new Map();nodes.forEach((node,parent)=>{for(const child of node?.children||[])parents.set(child,parent);});
    const identityBasis=node=>{
      if(Array.isArray(node.matrix)){if(node.matrix.length!==16)return false;for(let index=0;index<16;index++){if(index===12||index===13||index===14)continue;const expected=index===0||index===5||index===10||index===15?1:0;if(!Number.isFinite(node.matrix[index])||Math.abs(node.matrix[index]-expected)>1e-6)return false;}return true;}
      const q=node.rotation||[0,0,0,1],s=node.scale||[1,1,1];return Array.isArray(q)&&q.length===4&&Math.abs(q[0])<=1e-6&&Math.abs(q[1])<=1e-6&&Math.abs(q[2])<=1e-6&&Math.abs(Math.abs(q[3])-1)<=1e-6&&Array.isArray(s)&&s.length===3&&s.every(value=>Number.isFinite(value)&&Math.abs(value-1)<=1e-6);
    };
    if(!identityBasis(nodes[matches[0]]))throw new Error('루트 모션 본은 회전·크기 변환이 없어야 합니다.');
    const ancestors=new Set([matches[0]]);
    for(let current=matches[0];parents.has(current);){const parent=parents.get(current);if(ancestors.has(parent))throw new Error('루트 모션 본의 상위 node 계층에 순환 참조가 있습니다.');ancestors.add(parent);if(!identityBasis(nodes[parent]))throw new Error('루트 모션 본의 상위 node는 회전·크기 변환이 없어야 합니다.');current=parent;}
    const clip=(document.animations||[]).find(item=>item?.name===animation.moveClip);
    if(!clip)throw new Error('루트 모션 이동 클립을 찾을 수 없습니다.');
    const tracks=(clip.channels||[]).filter(channel=>channel?.target?.node===matches[0]&&channel.target.path==='translation');
    if(tracks.length!==1)throw new Error('이동 클립에는 루트 모션 본의 translation 트랙이 하나 필요합니다.');
  }
  const maxPBRTextureLinkDiagnostics=16;
  function validateEarlyPBRAssetLinks(items) {
    const diagnostics=[];
    let total=0;
    const addDiagnostic=message=>{total++;if(diagnostics.length<maxPBRTextureLinkDiagnostics)diagnostics.push(message);};
    for(const item of items){
      if(!item||typeof item!=='object'||Array.isArray(item)||!validId(item.id))continue;
      let name;
      try{name=checkedName(item.name,'에셋 이름');}catch{continue;}
      const references=[['baseColorImageId','기본색'],['normalImageId','법선'],['metalRoughnessImageId','금속·거칠기']].filter(([field])=>Boolean(item[field]));
      if(!references.length)continue;
      const isMesh=item.kind===undefined||item.kind==='mesh';
      const context=`${isMesh?'메시':'에셋'} ‘${name}’ (ID: ${item.id})의 `;
      if(!isMesh){
        for(const [,label] of references)addDiagnostic(context+label+' 텍스처는 정적 메시 에셋에만 연결할 수 있습니다.');
        continue;
      }
      if(item.uvOrigin!==undefined&&(!Array.isArray(item.model?.texcoords)||item.model.texcoords.length===0)){
        for(const [,label] of references)addDiagnostic(context+label+' 텍스처에 UV 좌표가 없습니다.');
      }
    }
    if(total){
      const omitted=total-diagnostics.length;
      throw new Error('PBR 텍스처 연결 오류: '+diagnostics.join(' ')+(omitted?` 그 외 진단 ${omitted}건.`:''));
    }
  }
  function validateAssetLinks(assets, library) {
    const diagnostics=[];
    let total=0;
    const addDiagnostic=message=>{total++;if(diagnostics.length<maxPBRTextureLinkDiagnostics)diagnostics.push(message);};
    for(const asset of assets){
      for(const [field,label] of [['baseColorImageId','기본색'],['normalImageId','법선'],['metalRoughnessImageId','금속·거칠기']]){
        if(!asset[field])continue;
        const context=`${asset.model?'메시':'에셋'} ‘${asset.name}’ (ID: ${asset.id})의 ${label} 텍스처`;
        if(!asset.model){addDiagnostic(context+'는 정적 메시 에셋에만 연결할 수 있습니다.');continue;}
        const image=library.get(asset[field]);
        if(!image)addDiagnostic(`${context}가 PNG 이미지 에셋 ID ‘${asset[field]}’를 찾지 못했습니다.`);
        else if(image.asset.kind!=='image')addDiagnostic(`${context}가 PNG 이미지가 아닌 에셋 ID ‘${asset[field]}’를 가리킵니다.`);
        if(!asset.model.texcoords?.length)addDiagnostic(context+'에 UV 좌표가 없습니다.');
      }
    }
    if(total){
      const omitted=total-diagnostics.length;
      throw new Error('PBR 텍스처 연결 오류: '+diagnostics.join(' ')+(omitted?` 그 외 진단 ${omitted}건.`:''));
    }
  }
  function checkedAssets(items, library, projectVersion, preserveAuthoringMetadata=true) {
    if(!Array.isArray(items))throw new Error('프로젝트 에셋 목록을 확인하세요.');
    validateEarlyPBRAssetLinks(items);
    const assets=items.map(item=>checkedAsset(item,library,projectVersion,preserveAuthoringMetadata));
    const images=assets.filter(asset=>asset.kind==='image');
    if(images.length>64||images.reduce((total,asset)=>total+asset.png.length,0)>16*1024*1024)
      throw new Error('프로젝트 PNG 이미지 한도(64개·base64 16 MiB)를 초과했습니다.');
    const audio=assets.filter(asset=>asset.kind==='audio');
    if(audio.length>32||audio.reduce((total,asset)=>total+asset.audioWav.length,0)>16*1024*1024)
      throw new Error('프로젝트 WAV 오디오 한도(32개·base64 16 MiB)를 초과했습니다.');
    if(audio.length&&globalThis.VibeAudioAssets)globalThis.VibeAudioAssets.validateLibrary(assets);
    if(assets.reduce((total,asset)=>total+(asset.skeletalGltf?.length||0),0)>16*1024*1024)throw new Error('프로젝트 스켈레탈 glTF payload는 16 MiB까지 저장할 수 있습니다.');
    validateAssetLinks(assets,library);
    return assets;
  }
  function sceneBudgetValue(value) {
    if(!Array.isArray(value.assets))return value;
    let images=0,imageBytes=0;
    const assets=value.assets.map(item=>{
      if(!item||item.kind!=='image'&&item.kind!=='audio')return item;
      if(item.kind==='image'){
        images++;
        if(typeof item.png==='string')imageBytes+=item.png.length;
        return {...item,png:''};
      }
      return {...item,audioWav:''};
    });
    if(images>64||imageBytes>16*1024*1024)throw new Error('프로젝트 PNG 이미지 한도(64개·base64 16 MiB)를 초과했습니다.');
    return {...value,assets:assets.map(item=>item?.skeletalGltf?{...item,skeletalGltf:''}:item)};
  }
  function objectValue(item, library, parented=false, authoring={}) {
    checkedKeys(item,'id type name x y z scale color model assetId body portal rotation scale3 parentId components','오브젝트');
    if (!item || !validId(item.id)) {
      throw new Error('오브젝트 ID가 중복되었거나 올바르지 않습니다.');
    }
    if (!types.includes(item.type)) throw new Error('지원하지 않는 오브젝트 유형입니다.');
    const obj = {
      id: item.id, type: item.type, name: checkedName(item.name, '오브젝트 이름'),
      x: checkedNumber(item.x, -64, 64, 'X'), y: checkedNumber(item.y, parented || item.parentId ? -64 : 0, parented || item.parentId ? 64 : 12, 'Y'),
      z: checkedNumber(item.z, -64, 64, 'Z'), scale: checkedNumber(item.scale, 0.2, 4, '크기')
    };
    for(const [field,min,max] of [['rotation',-360,360],['scale3',0.05,20]]) {
      if(item[field]!==undefined) {
        if(!Array.isArray(item[field]) || item[field].length!==3) throw new Error(field+'에는 숫자 세 개가 필요합니다.');
        obj[field]=Array.from(item[field],v=>checkedNumber(v,min,max,field));
      }
    }
    if(item.parentId!==undefined) {
      if(typeof item.parentId!=='string' || (item.parentId && (!validId(item.parentId) || item.parentId===item.id)))
        throw new Error('부모 오브젝트를 확인하세요.');
      if(item.parentId) obj.parentId=item.parentId;
    }
    if(item.body!==undefined){
      const b=item.body;
      checkedKeys(b,'kind shape mass friction bounce','강체');
      if(!globalThis.VibeComponents.actorProfile(item.type)?.rigidBody || !b ||
          !['static','dynamic'].includes(b.kind) || !['box','sphere'].includes(b.shape)) {
        throw new Error('나무, 바위, 단상, 등불에는 상자 또는 구 강체를 설정할 수 있습니다.');
      }
      obj.body={kind:b.kind,shape:b.shape,mass:checkedNumber(b.mass,0.1,100,'질량'),
        friction:checkedNumber(b.friction,0,1,'마찰'),bounce:checkedNumber(b.bounce,0,1,'반발력')};
    }
    if (item.portal !== undefined) {
      const target = item.portal;
      checkedKeys(target,'levelId actorId','포탈');
      if (!globalThis.VibeComponents.objectHasRole(item,'exit')) throw new Error('포탈 연결에는 출구 역할이 필요합니다.');
      if (!target || !validId(target.levelId) || (target.actorId !== undefined && !validId(target.actorId))) throw new Error('관문의 목적지를 확인하세요.');
      obj.portal = {levelId:target.levelId, ...(target.actorId ? {actorId:target.actorId} : {})};
    }
    if (item.assetId !== undefined) {
      const entry = library.get(item.assetId);
      if (!entry?.model || item.model !== undefined) throw new Error('액터가 참조하는 프로젝트 에셋을 확인하세요.');
      obj.assetId = item.assetId;
    } else if(item.model!==undefined){
      obj.model=checkedModel(item.model);
    }
    if (item.color !== undefined) {
      if (typeof item.color !== 'string' || !/^#[a-fA-F0-9]{6}$/.test(item.color)) throw new Error('색상은 #RRGGBB 형식이어야 합니다.');
      obj.color = item.color.toLowerCase();
    }
    if(item.type==='entity'&&item.body!==undefined)throw new Error('일반 엔티티에는 body를 혼용할 수 없습니다.');
    if(item.type==='entity'&&item.portal!==undefined&&!globalThis.VibeComponents.objectHasRole(item,'exit'))throw new Error('포탈 연결에는 출구 역할이 필요합니다.');
    if(item.type==='entity'&&item.components===undefined)throw new Error('일반 엔티티에는 components 객체가 필요합니다.');
    if(item.components!==undefined)obj.components=globalThis.VibeComponents.components(item.components,item,authoring);
    return obj;
  }

  // Single-object validation for preloaded runtime prototypes. This shares the
  // authored object rules without inventing a scene/controller/parent witness.
  // Final identity, hierarchy and aggregate resource budgets belong to the caller.
  function validateRuntimeObjects(items, assets=[], options={}) {
    checkedKeys(options,'parented projectVersion componentTypes','실행 오브젝트 옵션');
    if(Object.hasOwn(options,'parented')&&typeof options.parented!=='boolean')throw new Error('parented는 불리언이어야 합니다.');
    if(!Array.isArray(items)||items.length>4352)throw new Error('실행 원본은 4,352개 이하의 배열이어야 합니다.');
    if(!Array.isArray(assets))throw new Error('프로젝트 에셋 목록을 확인하세요.');
    if(globalThis.VibeComponents.jsonBytes(sceneBudgetValue({objects:items,assets}))>3*1024*1024)throw new Error('오브젝트와 에셋은 JSON UTF-8 합계 3 MiB까지입니다.');
    const library=new Map();
    checkedAssets(assets,library,options.projectVersion,false);
    const authoringOptions={};
    if(Object.hasOwn(options,'projectVersion'))authoringOptions.projectVersion=options.projectVersion;
    if(Object.hasOwn(options,'componentTypes'))authoringOptions.componentTypes=options.componentTypes;
    const componentTypes=globalThis.VibeComponents.authoringCatalog(authoringOptions,options.projectVersion||10).componentTypes;
    const authoring={projectVersion:options.projectVersion||10,componentTypes};
    return Array.from(items,item=>objectValue(item,library,options.parented===true,authoring));
  }
  function validateRuntimeObject(item,assets=[],options={}) {
    return validateRuntimeObjects([item],assets,options)[0];
  }

  function validate(value,projectFunctions=[],authoring={}) {
    checkedKeys(value,'version name theme goal speed objects assets physics rules logic','장면');
    if (!value || ![1,2,4,5,6,7,8,9,10,12,13].includes(value.version)) throw new Error('지원하는 장면 파일 버전은 1, 2, 4, 5, 6, 7, 8, 9, 10, 12, 13입니다.');
    if(globalThis.VibeComponents.jsonBytes(sceneBudgetValue(value))+globalThis.VibeComponents.jsonBytes(projectFunctions)>3*1024*1024)throw new Error('장면과 프로젝트 공용 함수는 JSON UTF-8 합계 3 MiB까지입니다.');
    if(value.logic?.version>=7&&value.logic?.version<=18&&value.version<12)throw new Error('공개 행동 7~18에는 장면 형식 12 이상이 필요합니다.');
    const componentCatalog=globalThis.VibeComponents.authoringCatalog(authoring,value.version>=12?12:10);
    const context={projectVersion:value.version>=12?12:10,...authoring};
    const objectAuthoring={projectVersion:context.projectVersion,componentTypes:componentCatalog.componentTypes};
    if(value.version===12&&context.projectVersion<12)throw new Error('장면 형식 12에는 작성 프로젝트 형식 12가 필요합니다.');
    if(value.logic===undefined)globalThis.VibeComponents.projectFunctions(projectFunctions,context.projectVersion,context);
    if (!themes.includes(value.theme)) throw new Error('지원하지 않는 장면 테마입니다.');
    if (!Array.isArray(value.objects) || value.objects.length < (value.rules?.mode==='custom'?1:2) || value.objects.length > 256) {
      throw new Error('장면에는 기본 모드 2~256개, 사용자 정의 모드 1~256개 오브젝트가 필요합니다.');
    }
    const ids = new Set();
    const library = new Map();
    if (value.assets !== undefined && !Array.isArray(value.assets)) throw new Error('프로젝트 에셋 목록을 확인하세요.');
    const assets = checkedAssets(value.assets || [],library,context.projectVersion);
    if(assets.some(asset=>asset.skeletalGltf)&&(!Number.isInteger(authoring?.projectVersion)||authoring.projectVersion<29))throw new Error('스켈레탈 메시와 애니메이션 클립에는 프로젝트 형식 29가 필요합니다.');
    if(value.objects.some(object=>object.components?.animation)&&(!Number.isInteger(authoring?.projectVersion)||authoring.projectVersion<30))throw new Error('애니메이션 상태 컨트롤러에는 프로젝트 형식 30이 필요합니다.');
    if(value.objects.some(object=>object.components?.animation?.events?.length)&&(!Number.isInteger(authoring?.projectVersion)||authoring.projectVersion<31))throw new Error('공격 애니메이션 이벤트에는 프로젝트 형식 31이 필요합니다.');
    if(value.objects.some(object=>object.components?.animation?.upperBodyRoot)&&(!Number.isInteger(authoring?.projectVersion)||authoring.projectVersion<32))throw new Error('상체 공격 레이어에는 프로젝트 형식 32가 필요합니다.');
    if(value.objects.some(object=>object.components?.animation?.rootMotionNode)&&(!Number.isInteger(authoring?.projectVersion)||authoring.projectVersion<33))throw new Error('루트 모션에는 프로젝트 형식 33이 필요합니다.');
    let totalVertices=0,totalIndices=0;
    const objects = value.objects.map(item => {
      const obj=objectValue(item,library,false,objectAuthoring);
      if(ids.has(obj.id))throw new Error('오브젝트 ID가 중복되었거나 올바르지 않습니다.');
      ids.add(obj.id);
      if(obj.assetId!==undefined)library.get(obj.assetId).uses++;
      else if(obj.model){totalVertices+=obj.model.vertices.length;totalIndices+=obj.model.indices.length;}
      return obj;
    });
    for(const object of objects){
      const animation=object.components?.animation;
      if(!animation)continue;
      const asset=library.get(object.assetId)?.asset;
      if(!asset?.skeletalGltf)throw new Error('애니메이션 상태 컨트롤러에는 스켈레탈 glTF 에셋이 필요합니다.');
      if(animation.upperBodyRoot)validateUpperBodyAnimationLayer(asset,animation);
      if(animation.rootMotionNode)validateRootMotionAnimation(asset,animation);
      for(const name of [animation.idleClip,animation.moveClip,animation.attackClip])
        if(!asset.animationClips.some(clip=>clip.name===name))throw new Error('애니메이션 상태 컨트롤러가 에셋에 없는 클립을 참조합니다: '+name);
      const attack=asset.animationClips.find(clip=>clip.name===animation.attackClip);
      const typedSignals=new Set((value.logic?.signals||[]).map(signal=>signal.name));
      for(const marker of animation.events||[]){
        if(marker.time>attack.duration+1e-12)throw new Error('공격 이벤트 시간은 공격 클립 길이를 넘을 수 없습니다: '+marker.signal);
        if(typedSignals.has(marker.signal))throw new Error('공격 애니메이션 이벤트는 payload 없는 신호를 사용하므로 선언된 typed signal 이름과 겹칠 수 없습니다: '+marker.signal);
      }
    }
    const rigidBodyKind=object=>object.components?.collider?.kind||object.body?.kind||globalThis.VibeComponents.actorProfile(object.type)?.defaultCollider?.kind||"";
    const byObjectID=new Map(objects.map(object=>[object.id,object]));
    for(const object of objects){
      const hinge=object.components?.hinge;if(!hinge)continue;
      const connected=byObjectID.get(hinge.connectedTo),connectedKind=connected?rigidBodyKind(connected):"";
      if(!connected||(!connected.components?.collider&&!connected.body)||connected.components?.controller||globalThis.VibeComponents.objectHasRole(connected,"controller"))
        throw new Error('경첩 연결 액터는 충돌체가 있는 비조작 액터여야 합니다: '+hinge.connectedTo);
      if(rigidBodyKind(object)!=='dynamic'&&connectedKind!=='dynamic')throw new Error('경첩의 한쪽 강체는 dynamic이어야 합니다.');
    }
    const authoredLights=objects.filter(object=>object.components?.light);
    if(authoredLights.length>8)throw new Error('한 레벨에는 광원을 8개까지 추가할 수 있습니다.');
    if(authoredLights.filter(object=>object.components.light.castShadow).length>1)throw new Error('그림자 투사 광원은 한 레벨에 하나까지 설정할 수 있습니다. 해상도와 렌더링 비용을 조절하세요.');
    globalThis.VibeTransforms.world(objects);
    for (const {model, uses} of library.values()) {
      if(!model)continue;
      totalVertices += model.vertices.length * Math.max(1, uses);
      totalIndices += model.indices.length * Math.max(1, uses);
    }
    if(totalVertices>60000 || totalIndices>60000) throw new Error('장면 전체의 가져온 모델은 정점 20,000개와 삼각형 20,000개까지 지원합니다.');
    const custom=value.rules?.mode==='custom';
    const controllers=objects.filter(o => globalThis.VibeComponents.objectHasRole(o,'controller')||o.components?.controller).length;
    if ((value.version>=12&&custom?controllers>1:controllers!==1) || (!custom&&!objects.some(o => globalThis.VibeComponents.objectHasRole(o,'exit')))) {
      throw new Error('장면에는 컨트롤러 또는 플레이어 한 명과, 기본 모드에서 관문이 필요합니다. 형식 12 이상 사용자 모드는 컨트롤러 없이 시작할 수 있습니다.');
    }
    if (!Number.isInteger(value.goal)) throw new Error('수집 목표는 정수여야 합니다.');
    let physics;
    if(value.physics!==undefined) {checkedKeys(value.physics,'gravity','물리');physics={gravity:checkedNumber(value.physics?.gravity,0,30,'중력')};}
    let rules;
    if (value.rules !== undefined) {
      const r=value.rules;
      checkedKeys(r,'mode seconds presetVersion','게임 규칙');
      if (!r || !['collect','race','survive','custom'].includes(r.mode) || !Number.isInteger(r.seconds)) {
        throw new Error('게임 규칙과 정수 제한 시간을 확인하세요.');
      }
      globalThis.VibeComponents.modePresetFor(r);
      rules={mode:r.mode,seconds:checkedNumber(r.seconds,5,600,'제한 시간'),...(Object.hasOwn(r,'presetVersion')?{presetVersion:checkedNumber(r.presetVersion,1,1,'기본 모드 프리셋 버전')}: {})};
    }
    const logic=value.logic!==undefined?globalThis.VibeComponents.logic(value.logic,objects,projectFunctions,context):undefined;
    return {
      ...(logic?{logic}:{}),
      ...(rules ? {rules} : {}), ...(physics ? {physics} : {}), ...(assets.length ? {assets} : {}),
      version: rules?.presetVersion!==undefined || value.version===13 ? 13 : value.version===12 || logic?.version===7 || logic?.version===8 || logic?.version===9 || logic?.version===10 ? 12 : logic?.version===6 || value.version===10 ? 10 : logic?.version===5 || value.version===9 ? 9 : logic?.version===4 || value.version===8 ? 8 : logic?.version===3 || value.version===7 ? 7 : logic?.version===2 || value.version===6 ? 6 : logic || custom || value.version===5 || objects.some(o=>o.type==='entity'||o.components) ? 5 : objects.some(o=>o.rotation || o.scale3 || o.parentId) || value.version===4 ? 4 : assets.length ? 2 : value.version, name: checkedName(value.name, '장면 이름'), theme: value.theme,
      goal: checkedNumber(value.goal, 0, custom?256:objects.filter(o => globalThis.VibeComponents.objectHasRole(o,'collectible')).length, '수집 목표'),
      speed: checkedNumber(value.speed, 1, 15, '이동 속도'), objects
    };
  }

  function starter(kind = 'grove') {
    const theme = themes.includes(kind) ? kind : 'grove';
    const objects = [];
    const counters = {};
    function add(type, x, z, scale = 1, y = 0) {
      const n = (counters[type] || 0) + 1;
      counters[type] = n;
      objects.push({id: type + '-' + n, type, name: typeNames[type] + (n > 1 ? ' ' + n : ''), x, y, z, scale});
    }
    const layouts = {
      grove: {
        name: '솔바람 섬', player: [-4.8, 2.5], gate: [3.8, -2.5],
        crystal: [[-2.7, 2.0], [0.0, 0.65], [2.65, -0.7]],
        tree: [[-7.5,-1,1.35],[-6.4,-3,1.75],[-3.6,-4.9,1.18],[-1.6,-5.6,1.58],[0.5,-6.4,0.85],[6.5,-3.35,1.24],[7.6,-1.15,1.0],[6.8,2.6,0.78],[-7.7,2.6,0.78],[-4.1,5.5,0.65]],
        rock: [[-6.2,0.2,1.15],[-2.2,-3.3,0.75],[5.2,-1.6,0.55],[5.4,3.6,1.4],[3.9,4.4,0.7],[-2.8,5,0.6],[-0.8,-5,1.1]],
        lamp: [[2.35,-2.6,0.9]], hazard: [], platform: []
      },
      dusk: {
        name: '노을 고개', player: [-5.6,-1.8], gate: [5.1,1.6],
        crystal: [[-3.1,-1.25],[-0.6,1.5],[2.3,2.1],[4.1,0.6]],
        tree: [[-7.3,1.7,1.28],[-6.2,3.8,1.65],[-3.9,4.9,1.15],[1.2,-5.1,1.45],[3.6,-4.6,1.7],[5.6,-3.8,1.12],[7.5,-2.2,0.85],[7,2.9,1.2]],
        rock: [[-5.9,-3.55,1.1],[-4.2,-4,0.8],[1.5,-3,1.22],[6.65,0.4,0.65],[1.1,5.3,1.4]],
        lamp: [[-3,0.65],[5.1,3.05]], hazard: [[0.3,-0.1,0.8],[3.3,3.35,0.65]], platform: [[-1.55,-3,0.85]]
      },
      frost: {
        name: '서리 등대', player: [4.9,3.55], gate: [-4.45,-1.55],
        crystal: [[3.1,2.55],[1.55,1.55],[-0.65,-0.35],[-2.8,-0.85]],
        tree: [[-7,-2.5,1.15],[-6.15,-4.0,1.58],[-3.5,-5.25,1.4],[-1.1,-5.75,1.05],[5.7,-3.35,1.45],[7.2,-1.7,1.1],[-5.5,3.6,0.96],[-6.8,1.5,1.2]],
        rock: [[2.55,-3.45,1.25],[4.2,-3.05,0.8],[6.8,1.25,1.15],[-1.35,4.65,0.7],[-2.7,4.05,1.25]],
        lamp: [[-3.2,-2.4,1.12],[5.7,2.75,0.82]], hazard: [[0.55,-2,0.75]], platform: [[0.5,3.8,0.95],[1.9,4.15,0.65]]
      }
    };
    const layout = layouts[theme];
    add('player', ...layout.player);
    add('gate', ...layout.gate);
    for (const type of ['crystal','tree','rock','lamp','hazard','platform']) {
      for (const row of layout[type]) add(type, ...row);
    }
    const scene={version:1,name:layout.name,theme,goal:layout.crystal.length,speed:4.2,objects};
    if(kind==='physics'){
      scene.name='물리 놀이터';
      scene.physics={gravity:9.81};
      const crate={name:'실험 상자',vertices:[-.5,0,-.5,.5,0,-.5,.5,1,-.5,-.5,1,-.5,-.5,0,.5,.5,0,.5,.5,1,.5,-.5,1,.5],
        indices:[0,2,1,0,3,2,4,5,6,4,6,7,3,7,6,3,6,2,0,1,5,0,5,4,0,4,7,0,7,3,1,2,6,1,6,5]};
      for(const [name,x,y,z,color] of [
        ['바닥 상자',-3,0,3.5,'#b77f52'],['낙하 상자',-2.92,3.65,3.47,'#ddaa62'],
        ['밀어보는 상자',-3.6,0,1.8,'#a66348']]){
        add('platform',x,z,1,y);
        Object.assign(objects.at(-1),{name,color,model:structuredClone(crate),
          body:{kind:'dynamic',shape:'box',mass:1,friction:0.5,bounce:0.2}});
      }
      add('rock',-1.1,3.45,0.77,3.3);
      Object.assign(objects.at(-1),{name:'튀어 오르는 바위',color:'#668f98',
        body:{kind:'dynamic',shape:'sphere',mass:1.7,friction:0.46,bounce:0.8}});
      add('platform',-1.1,3.45,0.75);
      Object.assign(objects.at(-1),{name:'고정 받침대',body:{kind:'static',shape:'box',mass:1,friction:0.5,bounce:0.85}});
    }
    return scene;
  }

  function bounds(scene) {
    const transforms=globalThis.VibeTransforms.world(scene.objects);
    const objects=scene.objects.map(o=>{
      const m=transforms.get(o.id), p=globalThis.VibeTransforms.position(m);
      return {x:p[0],z:p[2],scale:Math.max(...globalThis.VibeTransforms.lengths(m))};
    });
    let rx=11, rz=8.5;
    for (const o of objects) {
      rx=Math.max(rx,Math.abs(o.x)+o.scale*1.2+1.6);
      rz=Math.max(rz,Math.abs(o.z)+o.scale*1.2+1.4);
    }
    let factor=1;
    for(const o of objects) factor=Math.max(factor,Math.hypot((Math.abs(o.x)+o.scale*0.45)/rx,(Math.abs(o.z)+o.scale*0.45)/rz)/0.88);
    return {rx:rx*factor,rz:rz*factor};
  }

  window.VibeEngine = {starter, validate, validateRuntimeObject, validateRuntimeObjects, importOBJ, bounds};
})();
