(function(){
  'use strict';

  const MAX_SOURCE_BYTES=12*1024*1024,MAX_PAYLOAD_BYTES=16*1024*1024,MAX_ASSET_BYTES=12*1024*1024;
  const GLB_JSON=0x4e4f534a,GLB_BIN=0x004e4942;
  function fail(message){throw new Error(message);}
  function abortError(){const error=new Error('모델 가져오기가 취소되었습니다.');error.name='AbortError';return error;}
  function checkAbort(signal){if(signal?.aborted)throw abortError();}
  function awaitAbortable(operation,signal){
    checkAbort(signal);
    if(!signal)return Promise.resolve(operation);
    return new Promise((resolve,reject)=>{
      const cleanup=()=>signal.removeEventListener('abort',onAbort);
      const onAbort=()=>{cleanup();reject(abortError());};
      signal.addEventListener('abort',onAbort,{once:true});
      Promise.resolve(operation).then(value=>{cleanup();resolve(value);},error=>{cleanup();reject(error);});
      if(signal.aborted)onAbort();
    });
  }
  function base64(bytes){
    let binary='';
    for(let offset=0;offset<bytes.length;offset+=32768)binary+=String.fromCharCode(...bytes.subarray(offset,Math.min(offset+32768,bytes.length)));
    return btoa(binary);
  }
  function parseGLB(bytes){
    const view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);
    if(bytes.length<20||view.getUint32(0,true)!==0x46546c67||view.getUint32(4,true)!==2||view.getUint32(8,true)!==bytes.length)fail('GLB 헤더·버전·파일 크기가 올바르지 않습니다.');
    let offset=12,json=null,binary=null;
    while(offset<bytes.length){
      if(offset+8>bytes.length)fail('GLB 청크 헤더가 잘렸습니다.');
      const length=view.getUint32(offset,true),kind=view.getUint32(offset+4,true);offset+=8;
      if(length%4||length>bytes.length-offset)fail('GLB 청크 길이가 올바르지 않습니다.');
      const chunk=bytes.subarray(offset,offset+length);offset+=length;
      if(kind===GLB_JSON){if(json||binary)fail('GLB JSON 청크 위치 또는 개수가 올바르지 않습니다.');json=chunk;}
      else if(kind===GLB_BIN){if(!json||binary)fail('GLB BIN 청크 위치 또는 개수가 올바르지 않습니다.');binary=chunk;}
      else if(!json)fail('GLB JSON 청크가 첫 번째가 아닙니다.');
    }
    if(!json)fail('GLB에 JSON 청크가 없습니다.');
    const text=new TextDecoder('utf-8',{fatal:true}).decode(json).replace(/[\u0000\u0020\t\r\n]+$/g,'');
    return {document:JSON.parse(text),binary};
  }
  function decodeSourceDataURI(uri,allowed){
    const match=typeof uri==='string'&&uri.match(/^data:([^;,]+);base64,([A-Za-z0-9+/]+={0,2})$/i);
    if(!match||!allowed.includes(match[1].toLowerCase())||match[2].length%4)fail('glTF data URI는 지원되는 MIME의 base64여야 합니다.');
    let decoded;try{decoded=atob(match[2]);}catch{fail('glTF data URI의 base64를 읽을 수 없습니다.');}
    if(!decoded.length)fail('glTF data URI payload가 비어 있습니다.');
    return {mime:match[1].toLowerCase(),bytes:Uint8Array.from(decoded,value=>value.charCodeAt(0))};
  }
  function resourcePath(uri){
    if(typeof uri!=='string'||!uri||uri.includes('\\')||uri.includes('\0')||/[?#]/.test(uri)||/^[a-z][a-z0-9+.-]*:/i.test(uri)||uri.startsWith('/'))fail('glTF buffer·image 경로는 선택 파일 옆의 상대 경로여야 합니다.');
    let decoded;try{decoded=decodeURIComponent(uri);}catch{fail('glTF buffer·image 경로의 percent encoding이 잘못되었습니다.');}
    const parts=decoded.split('/').filter(part=>part&&part!=='.');
    if(!parts.length||parts.some(part=>part==='..'))fail('glTF buffer·image 경로가 선택한 파일 폴더를 벗어납니다.');
    return parts.join('/');
  }
  function relativeFilePath(file){return String(file.webkitRelativePath||file.name||'').replace(/\\/g,'/').split('/').filter(Boolean).join('/');}
  function referencedFile(files,sourcePath,uri){
    const relative=resourcePath(uri),base=sourcePath.split('/').slice(0,-1),requested=[...base,...relative.split('/')].filter(part=>part&&part!=='.').join('/');
    const exact=files.filter(file=>relativeFilePath(file)===requested);
    const candidates=exact.length?exact:files.filter(file=>file.name===relative.split('/').at(-1));
    if(candidates.length!==1)fail('glTF 리소스 ‘'+relative+'’ 파일을 함께 선택하세요.');
    return candidates[0];
  }
  async function fileBytes(file,signal){
    checkAbort(signal);
    let bytes;
    if(typeof file.stream==='function'){
      const reader=file.stream().getReader(),chunks=[];let length=0,reachedEnd=false;
      const cancel=()=>{reader.cancel().catch(()=>{});};
      signal?.addEventListener('abort',cancel,{once:true});
      try{
        while(true){
          checkAbort(signal);
          const {value,done}=await reader.read();
          checkAbort(signal);
          if(done){reachedEnd=true;break;}
          const chunk=value instanceof Uint8Array?value:new Uint8Array(value);
          length+=chunk.length;
          if(length>MAX_SOURCE_BYTES)fail('glTF buffer·image 파일은 각각 12 MiB까지 가져올 수 있습니다.');
          chunks.push(chunk);
        }
      }finally{
        signal?.removeEventListener('abort',cancel);
        if(!reachedEnd)await reader.cancel().catch(()=>{});
        reader.releaseLock();
      }
      bytes=new Uint8Array(length);let offset=0;
      for(const chunk of chunks){bytes.set(chunk,offset);offset+=chunk.length;}
    }else{
      const data=await awaitAbortable(Promise.resolve().then(()=>file.arrayBuffer()),signal);
      bytes=new Uint8Array(data);
    }
    checkAbort(signal);
    if(!bytes.length||bytes.length>MAX_SOURCE_BYTES)fail('glTF buffer·image 파일은 각각 12 MiB까지 가져올 수 있습니다.');
    return bytes;
  }
  function imageMime(bytes,file){
    if(bytes.length>=8&&bytes[0]===137&&bytes[1]===80&&bytes[2]===78&&bytes[3]===71)return 'image/png';
    if(bytes.length>=3&&bytes[0]===255&&bytes[1]===216&&bytes[2]===255)return 'image/jpeg';
    const type=String(file.type||'').toLowerCase();
    if(type==='image/png'||type==='image/jpeg')return type;
    fail('glTF 외부 이미지는 PNG 또는 JPEG여야 합니다.');
  }
  function assertImageMime(bytes,mime){
    if(mime==='image/png'&&!(bytes.length>=8&&bytes[0]===137&&bytes[1]===80&&bytes[2]===78&&bytes[3]===71)||mime==='image/jpeg'&&!(bytes.length>=3&&bytes[0]===255&&bytes[1]===216&&bytes[2]===255))fail('glTF 이미지 MIME과 파일 내용이 일치하지 않습니다.');
  }
  function disposeUnclaimedGLTF(parsed){
    const geometries=new Set(),materials=new Set(),textures=new Set();
    parsed?.scene?.traverse?.(node=>{
      if(node.geometry)geometries.add(node.geometry);
      const list=Array.isArray(node.material)?node.material:node.material?[node.material]:[];
      for(const material of list){
        materials.add(material);
        for(const value of Object.values(material))if(value?.isTexture)textures.add(value);
      }
    });
    for(const texture of textures)texture.dispose();
    for(const material of materials)material.dispose();
    for(const geometry of geometries)geometry.dispose();
  }
  function normalizeAnimations(document){
    if(!Array.isArray(document.animations)||document.animations.length<1||document.animations.length>32||!Array.isArray(document.skins)||!document.skins.length)fail('스켈레탈 glTF에는 skin과 animation이 모두 필요합니다.');
    const names=new Set();let totalTracks=0,totalKeys=0;
    const clips=document.animations.map((animation,index)=>{
      if(!animation||typeof animation!=='object'||!Array.isArray(animation.samplers)||!animation.samplers.length||animation.samplers.length>512||!Array.isArray(animation.channels)||!animation.channels.length||animation.channels.length>512)fail('glTF 애니메이션의 채널 또는 sampler를 확인하세요.');
      let name=typeof animation.name==='string'?animation.name.trim():'';
      if(!name)name='클립 '+(index+1);
      if([...name].length>80||/[\u0000-\u001f\u007f]/.test(name)||names.has(name))fail('glTF 애니메이션 이름은 고유한 1~80자여야 합니다.');
      names.add(name);animation.name=name;
      let duration=0;
      for(const channel of animation.channels){
        if(++totalTracks>512)fail('스켈레탈 glTF에는 animation track을 총 512개까지 포함할 수 있습니다.');
        const sampler=animation.samplers[channel.sampler],target=channel.target;
        if(!sampler||!target||!Number.isInteger(target.node)||!['translation','rotation','scale'].includes(target.path))fail('glTF animation target 또는 sampler 형식이 지원되지 않습니다.');
        const input=document.accessors?.[sampler.input],output=document.accessors?.[sampler.output];
        const expected=target.path==='rotation'?'VEC4':'VEC3',interpolation=sampler.interpolation||'LINEAR';
        if(!input||input.type!=='SCALAR'||input.componentType!==5126||!Number.isInteger(input.count)||input.count<1||input.count>100000||!Array.isArray(input.min)||!Array.isArray(input.max)||input.min.length!==1||input.max.length!==1||!Number.isFinite(input.min[0])||!Number.isFinite(input.max[0])||input.min[0]<0||input.max[0]<=input.min[0]||input.max[0]>600||!output||output.componentType!==5126||output.type!==expected||!['LINEAR','STEP','CUBICSPLINE'].includes(interpolation)||output.count!==input.count*(interpolation==='CUBICSPLINE'?3:1))fail('glTF animation accessor를 확인하세요.');
        totalKeys+=input.count;if(totalKeys>500000)fail('스켈레탈 glTF에는 animation key를 총 500,000개까지 포함할 수 있습니다.');
        duration=Math.max(duration,input.max[0]);
      }
      if(!Number.isFinite(duration)||duration<=0)fail('애니메이션 클립 길이는 0초 초과, 600초 이하여야 합니다.');
      return {name,duration};
    });
    return clips;
  }
  function normalizeDefaultScene(document){
    if(document.scenes!==undefined&&!Array.isArray(document.scenes))fail('glTF scene 목록을 확인하세요.');
    if(document.scenes?.length){
      if(document.scene!==undefined&&(!Number.isInteger(document.scene)||document.scene<0||document.scene>=document.scenes.length))fail('glTF 기본 scene 인덱스를 확인하세요.');
      return;
    }
    if(document.scene!==undefined)fail('glTF scene 인덱스에 연결된 scene이 없습니다.');
    const childNodes=new Set();
    for(const node of document.nodes)for(const child of node?.children||[]){
      if(!Number.isInteger(child)||child<0||child>=document.nodes.length)fail('glTF 자식 node 인덱스를 확인하세요.');
      childNodes.add(child);
    }
    const roots=document.nodes.map((_,index)=>index).filter(index=>!childNodes.has(index));
    if(!roots.length)fail('glTF node 계층에 순환이 있거나 scene root가 없습니다.');
    document.scenes=[{nodes:roots}];document.scene=0;
  }
  function animationRig(document){
    const joints=document.skins?.[0]?.joints;
    if(!Array.isArray(joints)||!joints.length||joints.length>256)fail('AI 애니메이션은 첫 스킨의 관절 1~256개까지 지원합니다.');
    const jointSet=new Set(joints),parents=new Map();
    for(let parent=0;parent<(document.nodes||[]).length;parent++)for(const child of document.nodes[parent]?.children||[])parents.set(child,parent);
    return joints.map(index=>{
      const node=document.nodes?.[index];
      if(!Number.isInteger(index)||index<0||!node||typeof node!=='object')fail('스켈레톤 관절 node를 찾을 수 없습니다.');
      const vector=(value,fallback,size)=>Array.isArray(value)&&value.length===size?value.map(Number):fallback;
      let parent=parents.get(index),steps=0;while(parent!==undefined&&!jointSet.has(parent)&&steps++<document.nodes.length)parent=parents.get(parent);
      return {index,name:typeof node.name==='string'&&node.name.trim()?node.name.trim().slice(0,80):'joint_'+index,
        parent:jointSet.has(parent)?parent:null,
        restTranslation:vector(node.translation,[0,0,0],3),restRotation:vector(node.rotation,[0,0,0,1],4)};
    });
  }
  function appendGeneratedAnimation(payload,result){
    const document=JSON.parse(payload),name=String(result?.name||'').trim(),duration=Number(result?.duration),tracks=result?.tracks;
    if(document?.asset?.version!=='2.0'||!Array.isArray(document.animations)||!Array.isArray(document.skins)||!Array.isArray(document.nodes)||!Array.isArray(document.buffers)||!Array.isArray(document.bufferViews)||!Array.isArray(document.accessors))fail('AI 클립을 추가할 glTF 구조를 확인하세요.');
    if(!name||[...name].length>80||/[\u0000-\u001f\u007f]/.test(name)||document.animations.length>=32||document.animations.some(animation=>animation?.name===name))fail('새 클립 이름이 비어 있거나 이미 사용 중입니다.');
    if(!Number.isFinite(duration)||duration<.1||duration>30||!Array.isArray(tracks)||!tracks.length||tracks.length>512)fail('AI 애니메이션 길이 또는 track 수를 확인하세요.');
    if(document.buffers.length>=16)fail('새 애니메이션 버퍼를 추가하려면 기존 glTF 버퍼가 15개 이하여야 합니다.');
    const jointSet=new Set(document.skins[0]?.joints||[]),seen=new Set();let keyCount=0;
    const bufferViews=[],accessors=[],samplers=[],channels=[],chunks=[];let byteLength=0;
    const appendFloat=(values)=>{
      const data=new Uint8Array(values.length*4),view=new DataView(data.buffer);
      values.forEach((value,index)=>view.setFloat32(index*4,value,true));chunks.push(data);const offset=byteLength;byteLength+=data.length;return {offset,length:data.length};
    };
    for(const track of tracks){
      const path=track?.path,node=track?.node,times=track?.times,values=track?.values,width=path==='rotation'?4:path==='translation'?3:0;
      if(!width||!Number.isInteger(node)||!jointSet.has(node)||!Array.isArray(times)||times.length<2||times.length>120||!Array.isArray(values)||values.length!==times.length)fail('AI animation track의 관절 또는 키를 확인하세요.');
      const key=node+':'+path;if(seen.has(key))fail('AI animation track이 중복되었습니다.');seen.add(key);keyCount+=times.length;if(keyCount>50000)fail('AI 애니메이션 키가 허용량을 넘었습니다.');
      if(Math.abs(times[0])>.001||Math.abs(times.at(-1)-duration)>.02)fail('AI 애니메이션 키가 클립 전체 길이를 포함해야 합니다.');
      for(let i=0;i<times.length;i++)if(!Number.isFinite(times[i])||times[i]<0||times[i]>duration||i>0&&times[i]<=times[i-1]||!Array.isArray(values[i])||values[i].length!==width||values[i].some(value=>!Number.isFinite(value)||Math.abs(value)>10))fail('AI 애니메이션 키 값이 유효하지 않습니다.');
      const input=appendFloat(times),flat=values.flat(),output=appendFloat(flat),bufferIndex=document.buffers.length,baseView=document.bufferViews.length,baseAccessor=document.accessors.length;
      bufferViews.push({buffer:bufferIndex,byteOffset:input.offset,byteLength:input.length},{buffer:bufferIndex,byteOffset:output.offset,byteLength:output.length});
      accessors.push({bufferView:baseView,byteOffset:0,componentType:5126,count:times.length,type:'SCALAR',min:[times[0]],max:[times.at(-1)]},
        {bufferView:baseView+1,byteOffset:0,componentType:5126,count:times.length,type:width===4?'VEC4':'VEC3'});
      samplers.push({input:baseAccessor,output:baseAccessor+1,interpolation:'LINEAR'});channels.push({sampler:samplers.length-1,target:{node,path}});
    }
    const bytes=new Uint8Array(byteLength);let offset=0;for(const chunk of chunks){bytes.set(chunk,offset);offset+=chunk.length;}
    document.buffers.push({byteLength,uri:'data:application/octet-stream;base64,'+base64(bytes)});document.bufferViews.push(...bufferViews);document.accessors.push(...accessors);document.animations.push({name,samplers,channels});
    const nextPayload=JSON.stringify(document);if(new TextEncoder().encode(nextPayload).length>16*1024*1024)fail('생성 clip을 포함한 스켈레탈 glTF가 16 MiB 제한을 넘습니다.');
    return {payload:nextPayload,clip:{name,duration}};
  }
  function extractBindPoseModel(scene,name){
    const T=globalThis.THREE;
    scene.updateMatrixWorld(true);
    const vertices=[],indices=[],normals=[],texcoords=[],points=[];
    let allNormals=true,allUVs=true;
    scene.traverse(mesh=>{
      if(!mesh.isMesh)return;
      const geometry=mesh.geometry,position=geometry?.attributes?.position;
      if(!position||position.count<3)fail('스키닝 메시 정점 위치를 찾을 수 없습니다.');
      const sourceIndices=geometry.index?Array.from(geometry.index.array):Array.from({length:position.count},(_,index)=>index);
      if(!sourceIndices.length||sourceIndices.length%3)fail('glTF 메시 index는 삼각형 3개의 배수여야 합니다.');
      const normal=geometry.attributes.normal,uv=geometry.attributes.uv;
      allNormals&&=!!normal;allUVs&&=!!uv;
      const normalMatrix=normal?new T.Matrix3().getNormalMatrix(mesh.matrixWorld):null,remap=new Map();
      const vertex=source=>{
        if(!Number.isInteger(source)||source<0||source>=position.count)fail('glTF triangle index가 정점 범위를 벗어납니다.');
        if(remap.has(source))return remap.get(source);
        if(vertices.length/3>=4096)fail('스켈레탈 bind pose는 4,096 정점까지 지원합니다.');
        const point=new T.Vector3().fromBufferAttribute(position,source).applyMatrix4(mesh.matrixWorld);
        if(!Number.isFinite(point.x)||!Number.isFinite(point.y)||!Number.isFinite(point.z))fail('스켈레탈 bind pose에 유한하지 않은 좌표가 있습니다.');
        const result=vertices.length/3;vertices.push(point.x,point.y,point.z);points.push(point);
        if(normal){const value=new T.Vector3().fromBufferAttribute(normal,source).applyMatrix3(normalMatrix).normalize();normals.push(value.x,value.y,value.z);}
        if(uv){const value=uv.getX(source),v=uv.getY(source);texcoords.push(value,v);}
        remap.set(source,result);return result;
      };
      for(let offset=0;offset<sourceIndices.length;offset+=3){
        if(indices.length/3>=8192)fail('스켈레탈 bind pose는 삼각형 8,192개까지 지원합니다.');
        const tri=[vertex(sourceIndices[offset]),vertex(sourceIndices[offset+1]),vertex(sourceIndices[offset+2])];
        const a=points[tri[0]],b=points[tri[1]],c=points[tri[2]];
        if(new T.Triangle(a,b,c).getArea()<=1e-14)continue;
        indices.push(...tri);
      }
    });
    if(!indices.length)fail('스켈레탈 메시에서 면적이 있는 삼각형을 찾을 수 없습니다.');
    const minimum=[Infinity,Infinity,Infinity],maximum=[-Infinity,-Infinity,-Infinity];
    for(let index=0;index<vertices.length;index+=3)for(let axis=0;axis<3;axis++){minimum[axis]=Math.min(minimum[axis],vertices[index+axis]);maximum[axis]=Math.max(maximum[axis],vertices[index+axis]);}
    const center=minimum.map((value,axis)=>(value+maximum[axis])/2);
    for(let axis=0;axis<3;axis++)if(!Number.isFinite(center[axis])||maximum[axis]-minimum[axis]>8)fail('스켈레탈 bind pose는 중심 기준 각 축 8 m 이하여야 합니다.');
    for(let index=0;index<vertices.length;index+=3)for(let axis=0;axis<3;axis++)vertices[index+axis]-=center[axis];
    return {model:{name:[...String(name)].slice(0,80).join(''),vertices,indices,...(allNormals?{normals}:{}),...(allUVs?{texcoords}:{})},center};
  }
  async function importFiles(selectedFiles,signal){
    checkAbort(signal);
    const files=Array.from(selectedFiles||[]),source=files.find(file=>/\.(gltf|glb)$/i.test(file.name||''));
    if(!source)fail('glTF 또는 GLB 파일을 선택하세요.');
    const totalBytes=files.reduce((sum,file)=>sum+(file.size||0),0);
    if(totalBytes>MAX_SOURCE_BYTES)fail('선택한 glTF와 연결 리소스 전체는 12 MiB까지 가져올 수 있습니다.');
    const sourcePath=relativeFilePath(source),extension=source.name.toLowerCase().split('.').at(-1);
    const sourceBytes=await fileBytes(source,signal);
    checkAbort(signal);
    let document,binary=null;
    try{if(extension==='glb'){({document,binary}=parseGLB(sourceBytes));}else document=JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(sourceBytes));}catch(error){if(error instanceof Error)throw error;fail('glTF JSON을 읽을 수 없습니다.');}
    if(document?.asset?.version!=='2.0'||!Array.isArray(document.buffers)||!Array.isArray(document.bufferViews)||!Array.isArray(document.accessors)||!Array.isArray(document.nodes)||!Array.isArray(document.meshes))fail('glTF 2.0 구조를 확인하세요.');
    normalizeDefaultScene(document);
    if(document.buffers.length<1||document.buffers.length>16||Array.isArray(document.extensionsRequired)&&document.extensionsRequired.length)fail('스켈레탈 glTF 버퍼 수 또는 필수 확장을 지원하지 않습니다.');
    let totalResourceBytes=0;
    for(let index=0;index<document.buffers.length;index++){
      const buffer=document.buffers[index];let data;
      if(typeof buffer.uri==='string'&&buffer.uri.startsWith('data:'))data=decodeSourceDataURI(buffer.uri,['application/octet-stream','application/gltf-buffer']).bytes;
      else if(!buffer.uri&&index===0&&binary)data=binary;
      else {const resource=referencedFile(files,sourcePath,buffer.uri),bytes=await fileBytes(resource,signal);data=bytes;}
      checkAbort(signal);
      if(!Number.isInteger(buffer.byteLength)||buffer.byteLength<1||data.length<buffer.byteLength||data.length-buffer.byteLength>3)fail('glTF buffer byteLength가 실제 파일과 다릅니다.');
      data=data.subarray(0,buffer.byteLength);totalResourceBytes+=data.length;
      if(totalResourceBytes>MAX_SOURCE_BYTES)fail('glTF 연결 buffer 전체는 12 MiB까지 가져올 수 있습니다.');
      buffer.uri='data:application/octet-stream;base64,'+base64(data);
    }
    if(!Array.isArray(document.images))document.images=[];
    for(const image of document.images){
      if(!image||typeof image!=='object'||image.uri!==undefined&&image.bufferView!==undefined)fail('glTF image는 URI 또는 bufferView 중 하나만 지정해야 합니다.');
      if(image.uri===undefined)continue;
      let bytes,mime;
      if(typeof image.uri==='string'&&image.uri.startsWith('data:')){
        const decoded=decodeSourceDataURI(image.uri,['image/png','image/jpeg']);bytes=decoded.bytes;mime=decoded.mime;
      }else{
        const resource=referencedFile(files,sourcePath,image.uri);bytes=await fileBytes(resource,signal);checkAbort(signal);mime=imageMime(bytes,resource);image.uri='data:'+mime+';base64,'+base64(bytes);totalResourceBytes+=bytes.length;
        if(totalResourceBytes>MAX_SOURCE_BYTES)fail('glTF 연결 리소스 전체는 12 MiB까지 가져올 수 있습니다.');
      }
      assertImageMime(bytes,mime);image.mimeType=mime;
    }
    const clips=normalizeAnimations(document),payload=JSON.stringify(document);
    if(new TextEncoder().encode(payload).length>MAX_PAYLOAD_BYTES)fail('스켈레탈 glTF와 포함 리소스는 UTF-8 JSON 16 MiB까지 저장할 수 있습니다.');
    const loader=globalThis.VibeGLTF?.GLTFLoader;
    if(!loader)fail('glTF animation loader를 불러올 수 없습니다.');
    checkAbort(signal);
    const parsePromise=new Promise((resolve,reject)=>new loader().parse(payload,'',resolve,reject));
    parsePromise.then(parsed=>{if(signal?.aborted)disposeUnclaimedGLTF(parsed);},()=>{});
    const parsed=await awaitAbortable(parsePromise,signal);
    checkAbort(signal);
    let hasSkinnedMesh=false;parsed.scene?.traverse(node=>{hasSkinnedMesh||=!!node.isSkinnedMesh;});
    if(!parsed.scene||!hasSkinnedMesh||!parsed.animations?.length)fail('glTF scene에 실제 skin이 연결된 메시와 animation이 필요합니다.');
    const {model,center}=extractBindPoseModel(parsed.scene,source.name);
    if(new TextEncoder().encode(JSON.stringify(model)).length>MAX_ASSET_BYTES)fail('bind-pose 메시 저장 크기는 12 MiB까지입니다.');
    return {model,payload,center,clips};
  }
  globalThis.VibeSkeletalAssets=Object.freeze({importFiles,animationRig,appendGeneratedAnimation});
})();
