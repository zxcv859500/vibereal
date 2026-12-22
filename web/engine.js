/* Editor and exported player viewport. */
(() => {
  'use strict';

  const clamp = (n,min,max) => Math.max(min,Math.min(max,n));
  const tau = 2*Math.PI;

  function mount(container, input, options={}) {
    const {validate,bounds}=window.VibeEngine;
    const {palettes,makeArt,asset,terrain,background}=window.VibeArt;
    let authoring=options.authoring|| (Number.isInteger(options.projectVersion)?{projectVersion:options.projectVersion}:undefined);
    let projectFunctionAuthoring={...(authoring||{})};
    if((options.projectVersion??10)<17)delete projectFunctionAuthoring.componentTypes;
    let projectFunctions=globalThis.VibeComponents.projectFunctions(options.projectFunctions===undefined?[]:options.projectFunctions,options.projectVersion??10,projectFunctionAuthoring);
    let scene=validate(input,projectFunctions,authoring);
    const fixedMovementCodes=new Set(['KeyW','KeyA','KeyS','KeyD']);
    const movementKeys=new Set(['KeyW','KeyS','KeyA','KeyD','ArrowUp','ArrowDown','ArrowLeft','ArrowRight']);
    const defaultInputBindings={jump:'Space',interact:'KeyE',restart:'KeyR'};
    const gamepadInputKeys=Object.freeze(['left','right','up','down','jump','interact','restart']);
    const emptyGamepadInput=()=>({left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false});
    const validGamepadInput=value=>Boolean(value&&typeof value==='object'&&!Array.isArray(value)&&
      Object.keys(value).length===gamepadInputKeys.length&&gamepadInputKeys.every(key=>Object.hasOwn(value,key)&&typeof value[key]==='boolean'));
    const isBindableActionCode=code=>typeof code==='string'&&/^(?:Key[A-Z]|Digit[0-9])$/.test(code)&&!fixedMovementCodes.has(code);
    const isInteractionCode=code=>isBindableActionCode(code)&&code!=='KeyR';
    const validInputBindings=value=>Boolean(value&&typeof value==='object'&&!Array.isArray(value)&&
      Object.hasOwn(value,'jump')&&Object.hasOwn(value,'interact')&&Object.hasOwn(value,'restart')&&
      (value.jump==='Space'||isBindableActionCode(value.jump))&&isBindableActionCode(value.interact)&&isBindableActionCode(value.restart)&&
      new Set([value.jump,value.interact,value.restart]).size===3);
    let inputBindings={...defaultInputBindings};
    if(validInputBindings(options.inputBindings))inputBindings={jump:options.inputBindings.jump,interact:options.inputBindings.interact,restart:options.inputBindings.restart};
    else if(isInteractionCode(options.interactionCode)){
      const legacy={...inputBindings,interact:options.interactionCode};
      if(validInputBindings(legacy))inputBindings=legacy;
    }
    const T=window.THREE, H=globalThis.VibeTransforms;
    if(!T) throw new Error('3D 라이브러리를 불러올 수 없습니다.');
    let renderer=null;
    try {
      renderer=new T.WebGLRenderer({antialias:true,alpha:true,powerPreference:'high-performance'});
    } catch {
      // The scene graph, camera, game and native GPU snapshot work without a WebGL context.
    }
    if(renderer){
      renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1,2));
      renderer.shadowMap.enabled=true;
      renderer.shadowMap.type=T.PCFSoftShadowMap;
      renderer.outputColorSpace=T.SRGBColorSpace;
      renderer.setClearColor(0x000000,0);
    }
    const canvas=renderer?.domElement || document.createElement('canvas');
    const map=renderer ? null : canvas.getContext('2d');
    const fallbackNote=renderer ? null : document.createElement('small');
    canvas.style.cssText='display:block;width:100%;height:100%;position:absolute;inset:0;touch-action:none;outline:none;user-select:none;';
    const canvasDescription=[renderer ? '3D 게임 장면. 오브젝트를 눌러 선택하고 Ctrl 또는 ⌘와 함께 클릭하면 여러 오브젝트를 선택할 수 있습니다. 선택한 오브젝트는 이동·회전·크기 도구로 조정하고, 빈 곳을 드래그해 시점을 회전하며 휠로 확대합니다.' : '간이 지도 화면입니다. 변환 도구를 사용하려면 WebGL 그래픽을 켜세요.'];
    if(options.onGeometryEdit&&renderer)canvasDescription.push('선택한 collider·trigger 핸들로 중심과 크기를 조정할 수 있습니다.');
    if(typeof options.onSelect==='function')canvasDescription.push('보라색 표시는 렌더 없는 논리 엔티티이며, 눌러 선택하고 초점 버튼으로 카메라를 이동합니다.');
    canvas.setAttribute('aria-label',canvasDescription.join(' '));
    canvas.tabIndex=0;
    if(getComputedStyle(container).position==='static') container.style.position='relative';
    container.appendChild(canvas);
    if(fallbackNote){
      fallbackNote.textContent=map ? '간이 지도 · WebGL 비활성' : '이 브라우저에서 WebGL을 사용할 수 없습니다.';
      fallbackNote.style.cssText='position:absolute;left:8px;bottom:8px;z-index:1;padding:4px 8px;background:#20332bd9;color:white;border-radius:4px;font:12px system-ui;pointer-events:none;';
      container.appendChild(fallbackNote);
    }
    const world=new T.Scene();
    const art=makeArt(T);
    const editorCamera=new T.OrthographicCamera(-10,10,10,-10,0.1,450);
    const firstPersonCamera=options.playerCameraSettings===true?new T.PerspectiveCamera(68,1,0.1,900):null;
    let camera=editorCamera;
    const ambient=new T.HemisphereLight(0xffffff,0xb0a893,1.86);
    function applyThemeLighting(theme) {
      const palette=palettes[theme]||palettes.grove;
      ambient.color.set(palette.ambient);
      ambient.groundColor.set(palette.haze);
    }
    applyThemeLighting(scene.theme);
    const sun=new T.DirectionalLight(0xfff0cc,2.5);
    sun.castShadow=true;
    sun.shadow.mapSize.set(2048,2048);
    sun.shadow.camera.near=0.5;
    sun.shadow.bias=-0.00035;
    sun.shadow.normalBias=0.035;
    world.add(ambient,sun,sun.target);
    let content=null, records=new Map(), runtimeAssetsByID=new Map(), extent=bounds(scene), selected=null, selectedIds=[], selectionGizmo=null, selectionHandles=null;
    const skeletalGLTFCache=new Map(),animationMixers=new Map();let contentGeneration=0;
    let transformTool='translate',transformSpace='world',transformPivot='shared',transformSnap=false,transformDrag=null;
    function materialForObject(object, libraryAsset) {
      if(!renderer||!libraryAsset)return null;
      const roughness=libraryAsset.roughness??0.96,metalness=libraryAsset.metalness??0;
      const uvOrigin=libraryAsset.uvOrigin||(/\.(?:gltf|glb)$/i.test(libraryAsset.model?.name||'')?'top-left':'bottom-left');
      const imageFor=id=>{
        const image=id?runtimeAssetsByID.get(id):null;
        return image?.kind==='image'?{id:image.id,png:image.png}:null;
      };
      const maps={baseColor:imageFor(libraryAsset.baseColorImageId),normal:imageFor(libraryAsset.normalImageId),metalRoughness:imageFor(libraryAsset.metalRoughnessImageId)};
      if(maps.baseColor||maps.normal||maps.metalRoughness)return art.importedPBRMaterial(maps,uvOrigin,roughness,metalness,libraryAsset.alphaMode||'OPAQUE',libraryAsset.alphaCutoff??0.5);
      if(roughness!==0.96||metalness!==0)return art.importedMeshMaterial(roughness,metalness);
      return null;
    }
    function addAuthoredLight(component, objectMesh, reach) {
      if (!component) return null;
      const color = new T.Color(component.color);
      let light;
      if (component.kind === 'directional') light = new T.DirectionalLight(color, component.intensity);
      else if (component.kind === 'point') light = new T.PointLight(color, component.intensity, component.distance, component.decay);
      else light = new T.SpotLight(color, component.intensity, component.distance, component.angle, component.penumbra, component.decay);
      light.name = 'vibe-authored-light';
      light.position.set(0,0,0);
      light.castShadow = component.castShadow;
      objectMesh.add(light);
      if (light.target) {
        light.target.position.set(0, -1, 0);
        objectMesh.add(light.target);
      }
      if (light.castShadow) {
        const resolution = component.shadowResolution;
        light.shadow.mapSize.set(resolution, resolution);
        light.shadow.bias = -0.0003;
        light.shadow.normalBias = 0.025;
        light.shadow.camera.far = component.kind === 'directional' ? Math.max(48, reach * 4) : component.distance || Math.max(48, reach * 4);
        // Keep Three.js's shadow-camera frustum valid for short finite light ranges.
        light.shadow.camera.near = Math.min(0.1, light.shadow.camera.far * 0.0001);
        if (component.kind === 'directional') {
          const extent = Math.max(24, reach * 1.3);
          Object.assign(light.shadow.camera, {left:-extent,right:extent,top:extent,bottom:-extent});
        } else if (component.kind === 'spot') {
          light.shadow.camera.fov = Math.min(175, component.angle * 2 * 180 / Math.PI);
        }
        light.shadow.camera.updateProjectionMatrix();
      }
      light.userData.authoredLight = true;
      return light;
    }
    const transformOverlay=document.createElementNS('http://www.w3.org/2000/svg','svg');
    transformOverlay.classList.add('transform-overlay');transformOverlay.setAttribute('aria-hidden','true');
    container.appendChild(transformOverlay);
    const lookAt=new T.Vector3(), ray=new T.Raycaster(), ndc=new T.Vector2();
    let target=new T.Vector3(0,0,0), yaw=0.56, pitch=0.53, zoom=1;
    const cameraModes=new Set(['follow','firstPerson','topDown','fixed']);
    let cameraMode=cameraModes.has(options.cameraMode)?options.cameraMode:'follow',fixedCameraBoundsCache=null,cameraTransition=null,cameraObstructionDistance=null,cameraObstructionElapsed=0;
    let mode='edit', actor=null, score=0, remaining=null;
    let runtime=null, runtimeReady=false, generation=0, jumps=0,uiViewportRevision=1,uiViewportSize=null;
    let previousRenderPoses=null,currentRenderPoses=null,previousRenderAt=0,currentRenderAt=0;
    let savedView=null, message='', lastTime=0, frame=0, disposed=false;
    let width=1, height=1, drag=null, shapeDrag=null;
    const held=new Set();
    const previousMatrix=new T.Matrix4(),currentMatrix=new T.Matrix4();
    const previousRotationMatrix=new T.Matrix4(),currentRotationMatrix=new T.Matrix4(),interpolatedRotationMatrix=new T.Matrix4();
    const interpolatedBasis=new Float64Array(9);
    const previousPosition=new T.Vector3(),currentPosition=new T.Vector3();
    const previousQuaternion=new T.Quaternion(),currentQuaternion=new T.Quaternion();
    const previousScale=new T.Vector3(),currentScale=new T.Vector3();
    const portalMaterial=new T.MeshBasicMaterial({color:0x9af7dd,transparent:true,opacity:0.42,depthWrite:false,side:T.DoubleSide});
    const modePreset=()=>VibeComponents.modePresetFor(scene.rules);
    const gameMode=()=>modePreset().mode;
    const ringMat=new T.MeshBasicMaterial({color:0xffdf88,transparent:true,opacity:0.92,depthWrite:false,side:T.DoubleSide});
    const ring=new T.Mesh(new T.RingGeometry(0.90,1.0,48),ringMat);
    ring.rotation.x=-Math.PI/2; ring.visible=false;
    world.add(ring);

    function tell(text='') {
      message=text;
      options.onStatus?.({mode,collected:score,goal:scene.goal,message,remaining,gameMode:gameMode()});
    }

    function resize() {
      width=Math.max(1,container.clientWidth); height=Math.max(1,container.clientHeight);
      syncUIViewport();
      if(renderer) renderer.setSize(width,height,false);
      else {canvas.width=width;canvas.height=height;}
      updateCamera(0,true);
      updateSelectionGizmo();
      updateTransformGizmo();
    }

    function syncUIViewport() {
      if(uiViewportSize && (uiViewportSize.width!==width || uiViewportSize.height!==height))uiViewportRevision++;
      uiViewportSize={width,height};
      const viewport={...uiViewportSize,revision:uiViewportRevision};
      runtime?.uiViewport?.(viewport);
      return viewport;
    }

    function fixedCameraBounds(){
      let minX=Infinity,maxX=-Infinity,minY=Infinity,maxY=-Infinity,minZ=Infinity,maxZ=-Infinity;
      const point=new T.Vector3();
      world.updateMatrixWorld(true);
      for(const {mesh} of records.values())mesh.traverse(node=>{
        if(!node.isMesh||!node.geometry)return;
        node.geometry.computeBoundingBox();
        const box=node.geometry.boundingBox;
        if(!box||!Number.isFinite(box.min.x)||!Number.isFinite(box.max.x)||!Number.isFinite(box.min.y)||!Number.isFinite(box.max.y)||!Number.isFinite(box.min.z)||!Number.isFinite(box.max.z))return;
        node.updateWorldMatrix(true,false);
        for(const x of [box.min.x,box.max.x])for(const y of [box.min.y,box.max.y])for(const z of [box.min.z,box.max.z]){
          point.set(x,y,z).applyMatrix4(node.matrixWorld);
          minX=Math.min(minX,point.x);maxX=Math.max(maxX,point.x);
          minY=Math.min(minY,point.y);maxY=Math.max(maxY,point.y);
          minZ=Math.min(minZ,point.z);maxZ=Math.max(maxZ,point.z);
        }
      });
      if(!Number.isFinite(minX)||!Number.isFinite(minY)||!Number.isFinite(minZ))return {center:new T.Vector3(0,0.65,0),halfX:5.1,halfY:1,halfZ:5.1};
      return {center:new T.Vector3((minX+maxX)/2,(minY+maxY)/2,(minZ+maxZ)/2),halfX:(maxX-minX)/2,halfY:(maxY-minY)/2,halfZ:(maxZ-minZ)/2};
    }

    function updateCamera(delta, instant=false) {
      const playing=mode!=='edit';
      if(options.playerCameraSettings!==true){
        camera=editorCamera;
        if(playing&&actor){
          const a=actor.mesh.position;
          const t=instant?1:1-Math.exp(-delta*4);
          target.lerp(lookAt.set(a.x*0.78,0.60+a.y*0.34,a.z*0.78),t);
        }
        const aspect=width/height,base=playing?Math.max(5.1,7.7/aspect):Math.max(extent.rz*0.96,extent.rx*1.20/aspect);
        const half=base/zoom,distance=Math.max(45,Math.hypot(extent.rx,extent.rz)*1.85);
        camera.left=-half*aspect;camera.right=half*aspect;camera.top=half;camera.bottom=-half;
        camera.far=distance+extent.rx+extent.rz+100;camera.up.set(0,1,0);camera.updateProjectionMatrix();
        camera.position.set(target.x+Math.sin(yaw)*Math.cos(pitch)*distance,target.y+Math.sin(pitch)*distance,target.z+Math.cos(yaw)*Math.cos(pitch)*distance);
        camera.lookAt(target);camera.updateMatrixWorld();updateLogicalEntityMarkers();
        world.fog.near=distance+Math.min(extent.rx,extent.rz)*0.8;
        world.fog.far=distance+Math.max(36,extent.rx*1.8);
        return;
      }
      camera=playing&&cameraMode==='firstPerson'?firstPersonCamera:editorCamera;
      if(playing && actor && cameraMode!=='fixed' && cameraMode!=='firstPerson') {
        const a=actor.mesh.position;
        const t=instant ? 1 : 1-Math.exp(-delta*4);
        target.lerp(lookAt.set(a.x*0.78,0.60+a.y*0.34,a.z*0.78),t);
      }
      const aspect=width/height;
      const base=playing ? Math.max(5.1,7.7/aspect) : Math.max(extent.rz*0.96, extent.rx*1.20/aspect);
      let half=base/zoom;
      let fixedDepthHalf=0;
      let distance=Math.max(45,Math.hypot(extent.rx,extent.rz)*1.85);
      let desiredPosition,desiredTarget=target.clone();
      if(camera===firstPersonCamera&&actor){
        const direction=actor.mesh.getWorldDirection(new T.Vector3()).normalize();
        desiredPosition=actor.mesh.position.clone().add(new T.Vector3(0,1.32,0)).addScaledVector(direction,0.12);
        desiredTarget=desiredPosition.clone().addScaledVector(direction,12);
        camera.fov=68;camera.aspect=aspect;camera.near=0.08;camera.far=900;camera.updateProjectionMatrix();
        camera.up.set(0,1,0);
      }else{
        if(playing&&cameraMode==='topDown'){yaw=0;pitch=1.52;}
        if(playing&&cameraMode==='fixed'){
          if(!fixedCameraBoundsCache)fixedCameraBoundsCache=fixedCameraBounds();
          desiredTarget.copy(fixedCameraBoundsCache.center);target.copy(fixedCameraBoundsCache.center);
          const bounds=fixedCameraBoundsCache,rightX=Math.cos(yaw),rightZ=-Math.sin(yaw);
          const upX=-Math.sin(yaw)*Math.sin(pitch),upY=Math.cos(pitch),upZ=-Math.cos(yaw)*Math.sin(pitch);
          const projectedHalfWidth=Math.abs(rightX)*bounds.halfX+Math.abs(rightZ)*bounds.halfZ;
          const projectedHalfHeight=Math.abs(upX)*bounds.halfX+Math.abs(upY)*bounds.halfY+Math.abs(upZ)*bounds.halfZ;
          const viewX=Math.sin(yaw)*Math.cos(pitch),viewY=Math.sin(pitch),viewZ=Math.cos(yaw)*Math.cos(pitch);
          fixedDepthHalf=Math.abs(viewX)*bounds.halfX+Math.abs(viewY)*bounds.halfY+Math.abs(viewZ)*bounds.halfZ;
          distance=Math.max(distance,fixedDepthHalf+1);
          half=Math.max(half,Math.max(projectedHalfHeight,projectedHalfWidth/aspect)*1.08);
        }
        if(playing&&cameraMode==='topDown')camera.up.set(0,0,-1);else camera.up.set(0,1,0);
        camera.left=-half*aspect;camera.right=half*aspect;camera.top=half;camera.bottom=-half;
        camera.far=distance+Math.max(extent.rx+extent.rz+100,fixedDepthHalf+10);
        camera.updateProjectionMatrix();
        desiredPosition=new T.Vector3(
          desiredTarget.x+Math.sin(yaw)*Math.cos(pitch)*distance,
          desiredTarget.y+Math.sin(pitch)*distance,
          desiredTarget.z+Math.cos(yaw)*Math.cos(pitch)*distance
        );
        if(playing&&options.playerCameraSettings===true&&(cameraMode==='follow'||cameraMode==='topDown')&&actor&&content){
          const direction=desiredPosition.clone().sub(desiredTarget).normalize();
          cameraObstructionElapsed+=Math.max(0,delta);
          if(instant||cameraObstructionElapsed>=0.05){
            ray.set(desiredTarget,direction);ray.far=distance;
            const obstruction=ray.intersectObject(content,true).find(hit=>{
              let node=hit.object;
              while(node){if(node===actor.mesh)return false;node=node.parent;}
              return hit.distance>0.45&&hit.object.visible&&!(hit.object.material?.transparent&&hit.object.material.opacity<0.8);
            });
            cameraObstructionDistance=obstruction?Math.max(0.25,obstruction.distance-0.45):null;
            cameraObstructionElapsed=0;
          }
          if(Number.isFinite(cameraObstructionDistance))distance=Math.min(distance,cameraObstructionDistance);
          desiredPosition.copy(desiredTarget).addScaledVector(direction,distance);
        }else{
          cameraObstructionDistance=null;cameraObstructionElapsed=0;
        }
      }
      if(cameraTransition&&playing){
        const progress=1-cameraTransition.remaining/0.38,blend=progress*progress*(3-2*progress);
        camera.position.lerpVectors(cameraTransition.fromPosition,desiredPosition,blend);
        lookAt.lerpVectors(cameraTransition.fromTarget,desiredTarget,blend);
        cameraTransition.remaining=Math.max(0,cameraTransition.remaining-Math.max(0,delta));
        if(cameraTransition.remaining===0)cameraTransition=null;
      }else{camera.position.copy(desiredPosition);lookAt.copy(desiredTarget);}
      camera.lookAt(lookAt); camera.updateMatrixWorld();
      updateLogicalEntityMarkers();
      // Fog begins behind the main island and affects the distant islands first.
      world.fog.near=distance+Math.min(extent.rx,extent.rz)*0.8;
      world.fog.far=distance+Math.max(36,extent.rx*1.8);
    }

    function preparePlayerCameraForRuntime() {
      // Keep the player's selected preset across runs and level changes while
      // rebuilding level-specific framing and discarding stale collision data.
      yaw=cameraMode==='topDown'?0:0.34;
      pitch=cameraMode==='topDown'?1.52:0.62;
      zoom=1;
      fixedCameraBoundsCache=options.playerCameraSettings===true&&cameraMode==='fixed'?fixedCameraBounds():null;
      cameraTransition=null;
      cameraObstructionDistance=null;
      cameraObstructionElapsed=0;
      updateCamera(0,true);
    }

    function resetView() {
      target.set(0,-0.24,0); yaw=0.56; pitch=0.53; zoom=1;
    }

    function clearContent() {
      contentGeneration++;
      for(const controller of animationMixers.values())controller.mixer.stopAllAction();
      animationMixers.clear();
      if(!content) return;
      world.remove(content);
      content.traverse(o=>{
        if(o.isLight)o.shadow?.map?.dispose();
        if(!o.isMesh)return;
        if(o.userData.vibeSkeletalGLTF)return;
        o.geometry.dispose();
        if(o.userData.editorLogicalEntityMarker)o.material.dispose();
      });
      records.clear(); actor=null;
    }

    function setMatrix(mesh,m) {
      mesh.matrixAutoUpdate=false;
      mesh.matrix.fromArray(m);
      mesh.matrix.decompose(mesh.position,mesh.quaternion,mesh.scale);
      mesh.matrixWorldNeedsUpdate=true;
    }
    function loadSkeletalGLTF(sourceAsset) {
      if(!globalThis.VibeGLTF?.GLTFLoader)throw new Error('glTF 애니메이션 loader를 불러올 수 없습니다.');
      const payload=sourceAsset.skeletalGltf;
      let task=skeletalGLTFCache.get(payload);
      if(!task){
        const loader=new VibeGLTF.GLTFLoader();
        task=new Promise((resolve,reject)=>loader.parse(payload,'',resolve,reject));
        skeletalGLTFCache.set(payload,task);
        task.catch(()=>{if(skeletalGLTFCache.get(payload)===task)skeletalGLTFCache.delete(payload);});
      }
      return task;
    }
    function nodeInSubtree(node,rootNode){
      for(let current=node;current;current=current.parent)if(current===rootNode)return true;
      return false;
    }
    function clipWithNodeMask(gltf,clip,rootNode,includeSubtree,nameSuffix){
      const tracks=clip.tracks.filter(track=>{
        let binding;try{binding=T.PropertyBinding.parseTrackName(track.name);}catch{return false;}
        const target=T.PropertyBinding.findNode(gltf.scene,binding.nodeName);
        return !!target&&nodeInSubtree(target,rootNode)===includeSubtree;
      });
      if(!tracks.length)throw new Error('애니메이션 클립에 지정한 본 영역의 트랙이 없습니다: '+clip.name);
      return new T.AnimationClip(clip.name+'::'+nameSuffix,clip.duration,tracks.map(track=>track.clone()),clip.blendMode);
    }
    function clipWithoutRootTranslation(gltf,clip,rootNode){
      const tracks=clip.tracks.filter(track=>{
        let binding;try{binding=T.PropertyBinding.parseTrackName(track.name);}catch{return true;}
        const target=T.PropertyBinding.findNode(gltf.scene,binding.nodeName);
        return target!==rootNode||binding.propertyName!=='position';
      });
      return new T.AnimationClip(clip.name+'::rootMotionExtracted',clip.duration,tracks.map(track=>track.clone()),clip.blendMode);
    }
    function cloneCorrespondingNode(sourceRoot,cloneRoot,target){
      let result=null;
      const visit=(source,clone)=>{
        if(source===target)result=clone;
        for(let index=0;index<source.children.length;index++)if(clone.children[index])visit(source.children[index],clone.children[index]);
      };
      visit(sourceRoot,cloneRoot);return result;
    }
    async function installSkeletalGLTF(root,sourceAsset,generationToken,object) {
      try {
        const gltf=await loadSkeletalGLTF(sourceAsset);
        if(disposed||generationToken!==contentGeneration||!root.parent)return;
        const model=VibeGLTF.SkeletonUtils.clone(gltf.scene);
        const center=sourceAsset.skeletalCenter||[0,0,0];
        model.position.set(-center[0],-center[1],-center[2]);
        model.traverse(node=>{
          if(!node.isMesh)return;
          node.userData.vibeSkeletalGLTF=true;
          node.castShadow=true;node.receiveShadow=true;
          node.userData.objectId=root.userData.objectId;
        });
        root.add(model);
        const mixer=new T.AnimationMixer(model),config=object?.components?.animation;
        if(config){
          let rootMotionRoot=null,rootMotionSource=null;
          if(config.rootMotionNode){
            const nodeDefs=gltf.parser?.json?.nodes||[],rootIndices=[];nodeDefs.forEach((node,index)=>{if(node?.name===config.rootMotionNode)rootIndices.push(index);});
            if(rootIndices.length!==1)throw new Error('루트 모션 본 이름이 glTF에서 고유하지 않습니다: '+config.rootMotionNode);
            gltf.scene.traverse(node=>{if(gltf.parser.associations?.get(node)?.nodes===rootIndices[0])rootMotionSource=node;});
            rootMotionRoot=rootMotionSource&&cloneCorrespondingNode(gltf.scene,model,rootMotionSource);
            if(!rootMotionRoot?.isBone)throw new Error('루트 모션 본을 스켈레톤에서 찾을 수 없습니다: '+config.rootMotionNode);
          }
          const playbackClip=clip=>rootMotionSource?clipWithoutRootTranslation(gltf,clip,rootMotionSource):clip;
          const names={idle:config.idleClip,move:config.moveClip,attack:config.attackClip},actions={};
          for(const [state,name] of Object.entries(names)){
            const sourceClip=gltf.animations.find(candidate=>candidate.name===name);
            if(!sourceClip)throw new Error('애니메이션 상태 클립을 에셋에서 찾을 수 없습니다: '+name);
            const clip=playbackClip(sourceClip);
            const action=mixer.clipAction(clip);
            action.setLoop(state==='attack'?T.LoopOnce:T.LoopRepeat,state==='attack'?1:Infinity);
            if(state==='attack')action.clampWhenFinished=true;
            actions[state]=action;
          }
          let lowerActions=null,upperBodyAction=null;
          if(config.upperBodyRoot){
            const nodeDefs=gltf.parser?.json?.nodes||[],rootIndices=[];
            nodeDefs.forEach((node,index)=>{if(node?.name===config.upperBodyRoot)rootIndices.push(index);});
            if(rootIndices.length!==1)throw new Error('상체 루트 본 이름이 glTF에서 고유하지 않습니다: '+config.upperBodyRoot);
            let sourceUpperRoot=null;
            gltf.scene.traverse(node=>{if(gltf.parser.associations?.get(node)?.nodes===rootIndices[0])sourceUpperRoot=node;});
            const upperRoot=sourceUpperRoot&&cloneCorrespondingNode(gltf.scene,model,sourceUpperRoot);
            if(!sourceUpperRoot?.isBone||!upperRoot?.isBone)throw new Error('상체 루트 본을 스켈레톤에서 찾을 수 없습니다: '+config.upperBodyRoot);
            lowerActions={};
            for(const state of ['idle','move']){
              const sourceClip=playbackClip(gltf.animations.find(candidate=>candidate.name===names[state]));
              const masked=clipWithNodeMask(gltf,sourceClip,sourceUpperRoot,false,'lowerBody');
              const action=mixer.clipAction(masked);action.setLoop(T.LoopRepeat,Infinity);lowerActions[state]=action;
            }
            const sourceAttack=playbackClip(gltf.animations.find(candidate=>candidate.name===config.attackClip));
            const maskedAttack=clipWithNodeMask(gltf,sourceAttack,sourceUpperRoot,true,'upperBody');
            upperBodyAction=mixer.clipAction(maskedAttack);upperBodyAction.setLoop(T.LoopOnce,1);upperBodyAction.clampWhenFinished=true;
          }
          actions.idle.reset().setEffectiveWeight(1).play();
          animationMixers.set(root.uuid,{id:root.userData.objectId,mixer,actions,lowerActions,upperBodyAction,baseAction:actions.idle,state:'idle',attackSequence:0,upperBodyActive:false,fadeSeconds:config.fadeSeconds,rootMotion:!!rootMotionRoot});
        }else{
          const clipName=sourceAsset.animationClip||sourceAsset.animationClips?.[0]?.name;
          const clip=gltf.animations.find(candidate=>candidate.name===clipName)||gltf.animations[0];
          if(!clip)throw new Error('실행할 애니메이션 클립이 없습니다.');
          const action=mixer.clipAction(clip);action.setLoop(T.LoopRepeat,Infinity);action.play();
          animationMixers.set(root.uuid,{id:root.userData.objectId,mixer,actions:null,state:'preview',attackSequence:0,fadeSeconds:0});
        }
      } catch(error) {
        if(!disposed&&generationToken===contentGeneration)tell('스켈레탈 메시를 미리 볼 수 없습니다. '+error.message);
      }
    }
    function addRuntimeActor(record,pose) {
      const runtime=options.getRuntimeLevel?.(),prototype=runtime?.prototypes?.find(item=>item.id===record.prototypeId);
      if(!prototype)throw new Error('실행 액터의 표시 원본을 찾을 수 없습니다: '+record.prototypeId);
      const o={...prototype.object,id:record.id,...(record.parentId?{parentId:record.parentId}:{})};
      if(!record.parentId)delete o.parentId;
      const libraryAsset=runtimeAssetsByID.get(o.assetId),imageMaterial=materialForObject(o,libraryAsset);
      const mesh=libraryAsset?.skeletalGltf?new T.Group():asset(art,{...o,scale:1},palettes[scene.theme],scene.theme,libraryAsset?.model,imageMaterial);
      mesh.userData.objectId=o.id;
      if(pose?.matrix)setMatrix(mesh,pose.matrix);else mesh.position.set(o.x,o.y,o.z);
      const light=addAuthoredLight(o.components?.light,mesh,Math.max(extent.rx,extent.rz)*1.55);
      content.add(mesh);
      if(libraryAsset?.skeletalGltf)installSkeletalGLTF(mesh,libraryAsset,contentGeneration,o);
      const entry={o,mesh,light,generation:record.generation,prototypeId:record.prototypeId};
      if(typeof options.onSelect==='function'&&o.type==='entity'&&!o.components?.render){
        const marker=new T.Mesh(new T.OctahedronGeometry(1,0),new T.MeshBasicMaterial({color:0xa98df0,depthTest:false,depthWrite:false}));
        marker.name='vibe-logical-entity-marker';marker.userData={objectId:o.id,editorLogicalEntityMarker:true};
        marker.renderOrder=20;marker.position.copy(mesh.position);if(o.components?.light){marker.material.color.set(o.components.light.color);marker.scale.setScalar(.12);}content.add(marker);entry.marker=marker;
      }
      if(VibeComponents.objectHasRole(o,'exit')&&!o.model&&!o.assetId){
        const opening=new T.Shape();opening.moveTo(-0.83,0.14);opening.lineTo(0.83,0.14);opening.lineTo(0.83,2.38);opening.absarc(0,2.38,0.83,0,Math.PI);opening.closePath();
        const portal=new T.Mesh(new T.ShapeGeometry(opening,12),portalMaterial);portal.position.z=-0.13;mesh.add(portal);entry.portal=portal;
      }
      records.set(o.id,entry);
      return entry;
    }
    function removeRuntimeActor(id,entry) {
      content?.remove(entry.mesh);
      const controller=animationMixers.get(entry.mesh.uuid);controller?.mixer.stopAllAction();animationMixers.delete(entry.mesh.uuid);
      entry.mesh.traverse(node=>{if(node.isLight)node.shadow?.map?.dispose();if(node.isMesh&&!node.userData.vibeSkeletalGLTF)node.geometry?.dispose();});
      if(entry.marker){content?.remove(entry.marker);entry.marker.geometry.dispose();entry.marker.material.dispose();}
      records.delete(id);
      if(actor===entry)actor=null;
    }
    function syncRuntimeActors(snapshot) {
      const actors=snapshot.registry?.actors;
      if(!Array.isArray(actors))return;
      const dynamic=new Map(actors.filter(record=>record.generation>0).map(record=>[record.id,record]));
      for(const [id,entry] of records)if(entry.generation>0&&!dynamic.has(id))removeRuntimeActor(id,entry);
      const poses=new Map(snapshot.poses.map(pose=>[pose.id,pose]));
      for(const record of dynamic.values())if(!records.has(record.id))addRuntimeActor(record,poses.get(record.id));
    }
    function sameMatrix(a,b){
      if(!a||!b||a.length!==16||b.length!==16)return false;
      for(let index=0;index<16;index++)if(a[index]!==b[index])return false;
      return true;
    }
    function authoredMatrices() {
      const matrices=H.world(scene.objects);
      if(scene.version<4) for(const o of scene.objects) if(VibeComponents.objectHasRole(o,'controller'))
        matrices.set(o.id,H.multiply(matrices.get(o.id),H.rotation(H.quaternion(0,.65,0))));
      return matrices;
    }
    function build() {
      const p=palettes[scene.theme];
      clearContent();
      art.disposeImportedImages();
      extent=bounds(scene);
      const reach=Math.max(extent.rx,extent.rz)*1.55;
      world.fog=new T.Fog(p.haze,50,100);
      canvas.style.background='linear-gradient(158deg,'+p.sky[0]+' 0%,'+p.sky[1]+' 59%,'+p.sky[2]+' 100%)';
      const authoredLights=scene.objects.filter(object=>object.components?.light);
      ambient.color.set(p.ambient); ambient.intensity=authoredLights.length?0.68:1.86;
      sun.visible=authoredLights.length===0; sun.color.set(p.sun);
      sun.position.set(-reach*0.9,reach*1.75,reach*0.65);
      Object.assign(sun.shadow.camera,{left:-reach,right:reach,top:reach,bottom:-reach,far:reach*5});
      sun.shadow.camera.updateProjectionMatrix();
      content=new T.Group(); world.add(content);
      content.add(background(art,p,extent),terrain(art,p,extent,scene));
      const assetsByID=new Map((scene.assets || []).map(a=>[a.id,a]));runtimeAssetsByID=assetsByID;
      const matrices=authoredMatrices();
      for(const o of scene.objects){
        const libraryAsset=assetsByID.get(o.assetId),imageMaterial=materialForObject(o,libraryAsset);
        const mesh=libraryAsset?.skeletalGltf?new T.Group():asset(art,{...o,scale:1},p,scene.theme,libraryAsset?.model,imageMaterial);
        mesh.userData.objectId=o.id;
        setMatrix(mesh,matrices.get(o.id));
        const light=addAuthoredLight(o.components?.light,mesh,reach);
        content.add(mesh);
        if(libraryAsset?.skeletalGltf)installSkeletalGLTF(mesh,libraryAsset,contentGeneration,o);
        const entry={o,mesh,light};
        if(typeof options.onSelect==='function'&&o.type==='entity'&&!o.components?.render){
          const marker=new T.Mesh(new T.OctahedronGeometry(1,0),new T.MeshBasicMaterial({color:0xa98df0,depthTest:false,depthWrite:false}));
          marker.name='vibe-logical-entity-marker';marker.userData={objectId:o.id,editorLogicalEntityMarker:true};
          marker.renderOrder=20;marker.position.copy(mesh.position);marker.scale.setScalar(o.components?.light ? .12 : .08);
          if(o.components?.light)marker.material.color.set(o.components.light.color);
          content.add(marker);entry.marker=marker;
        }
        if(VibeComponents.objectHasRole(o,'exit') && !o.model && !o.assetId){
          const opening=new T.Shape();
          opening.moveTo(-0.83,0.14); opening.lineTo(0.83,0.14);
          opening.lineTo(0.83,2.38); opening.absarc(0,2.38,0.83,0,Math.PI);
          opening.closePath();
          const portal=new T.Mesh(new T.ShapeGeometry(opening,12),portalMaterial);
          portal.position.z=-0.13;
          mesh.add(portal); entry.portal=portal;
        }
        records.set(o.id,entry);
        if(VibeComponents.objectHasRole(o,'controller')||o.components?.controller) actor=entry;
      }
      select(selectedIds);
    }

    function select(value) {
      const requested=Array.isArray(value)?value:[value],nextIds=[...new Set(requested.filter(id=>records.has(id)))],next=nextIds.at(-1)||null;
      const changed=nextIds.length!==selectedIds.length||nextIds.some((id,index)=>selectedIds[index]!==id);
      if(transformDrag&&changed)finishTransformDrag(false);
      if(shapeDrag&&changed)finishShapeDrag(false);
      selectedIds=nextIds;selected=next;
      ring.visible=Boolean(selected) && mode==='edit';
      if(ring.visible){
        const o=records.get(selected).o;
        let radius=0.83;
        if(VibeComponents.objectHasRole(o,'exit')) radius=1.62;
        if(o.type==='platform') radius=1.25;
        ring.scale.setScalar(radius*o.scale);
        ring.position.copy(records.get(selected).mesh.position);ring.position.y+=.055;
      }
      updateLogicalEntityMarkers();
      updateSelectionGizmo();
      updateTransformGizmo();
    }

    function updateLogicalEntityMarkers(){
      const visible=typeof options.onSelect==='function'&&mode==='edit';
      const size=Math.max(0.008,(camera.right-camera.left)/width*5);
      for(const entry of records.values()){
        const marker=entry.marker;
        if(!marker)continue;
        marker.visible=visible;
        marker.scale.setScalar(size);
        marker.material.color.set(selectedIds.includes(entry.o.id)?0xffe48e:0xa98df0);
      }
    }

    function clearSelectionGizmo(){
      if(!selectionGizmo)return;
      world.remove(selectionGizmo);
      selectionGizmo.traverse(node=>node.geometry?.dispose());
      for(const material of selectionGizmo.userData.materials||[])material.dispose();
      selectionGizmo=null;
    }

    function clearSelectionHandles(){
      if(!selectionHandles)return;
      world.remove(selectionHandles);
      selectionHandles.traverse(node=>node.geometry?.dispose());
      for(const material of selectionHandles.userData.materials||[])material.dispose();
      selectionHandles=null;
    }

    function clearTransformGizmo(){transformOverlay.replaceChildren();transformOverlay.style.display='none';}

    function translation(offset){
      const matrix=H.identity();
      matrix[12]=offset[0];matrix[13]=offset[1];matrix[14]=offset[2];
      return matrix;
    }

    function sphereScale(matrix,size){
      const columns=[0,4,8].map(k=>matrix.slice(k,k+3));
      const bound=Math.sqrt(Math.max(...columns.map(a=>columns.reduce((sum,b)=>sum+Math.abs(a.reduce((dot,v,k)=>dot+v*b[k],0)),0))));
      return Math.max(...size)/2*bound;
    }

    function capsuleGeometry(size){
      const half=size.map(n=>n/2),[rx,hy,rz]=half,cap=Math.min(rx,hy,rz),center=Math.max(0,hy-cap),segments=12;
      // Match the affine capsule facet ring in web/physics.js.
      const angles=center>0?[3*Math.PI/4,Math.PI/2,Math.PI/2,25*Math.PI/180]:[3*Math.PI/4,Math.PI/2,25*Math.PI/180];
      const centers=center>0?[-center,-center,center,center]:[0,0,0],vertices=[[0,-hy,0]];
      for(let ringIndex=0;ringIndex<angles.length;ringIndex++){
        const angle=angles[ringIndex],y=centers[ringIndex]+cap*Math.cos(angle),radial=Math.sin(angle);
        for(let i=0;i<segments;i++){
          const theta=2*Math.PI*i/segments;
          vertices.push([rx*radial*Math.cos(theta),y,rz*radial*Math.sin(theta)]);
        }
      }
      const top=vertices.length;vertices.push([0,hy,0]);
      const faces=[];
      for(let i=0;i<segments;i++)faces.push([0,1+i,1+(i+1)%segments]);
      for(let ringIndex=0;ringIndex<angles.length-1;ringIndex++){
        const lower=1+ringIndex*segments,upper=lower+segments;
        for(let i=0;i<segments;i++)faces.push([lower+i,upper+i,upper+(i+1)%segments,lower+(i+1)%segments]);
      }
      const last=1+(angles.length-1)*segments;
      for(let i=0;i<segments;i++)faces.push([top,last+(i+1)%segments,last+i]);
      const indices=[];
      for(const face of faces)for(let i=1;i<face.length-1;i++)indices.push(face[0],face[i],face[i+1]);
      const geometry=new T.BufferGeometry();
      geometry.setAttribute('position',new T.Float32BufferAttribute(vertices.flat(),3));
      geometry.setIndex(indices);geometry.computeVertexNormals();geometry.computeBoundingSphere();
      return geometry;
    }

    function meshColliderGeometry(model,size){
      if(!model?.vertices?.length||!model?.indices?.length)return null;
      const lower=[Infinity,Infinity,Infinity],upper=[-Infinity,-Infinity,-Infinity];
      for(let i=0;i<model.vertices.length;i+=3)for(let axis=0;axis<3;axis++){
        const value=model.vertices[i+axis];lower[axis]=Math.min(lower[axis],value);upper[axis]=Math.max(upper[axis],value);
      }
      const center=lower.map((value,i)=>(value+upper[i])/2),extent=lower.map((value,i)=>upper[i]-value),vertices=[];
      for(let i=0;i<model.vertices.length;i+=3)for(let axis=0;axis<3;axis++)
        vertices.push(extent[axis]>1e-12?(model.vertices[i+axis]-center[axis])*size[axis]/extent[axis]:0);
      const geometry=new T.BufferGeometry();
      geometry.setAttribute('position',new T.Float32BufferAttribute(vertices,3));geometry.setIndex(model.indices);
      geometry.computeVertexNormals();geometry.computeBoundingSphere();
      return geometry;
    }

    function updateSelectionGizmo(previewEdit=null){
      clearSelectionGizmo();
      clearSelectionHandles();
      if(!selected||selectedIds.length!==1||mode!=='edit')return;
      const object=records.get(selected)?.o;
      if(!object||object.type!=='entity')return;
      const collider=object.components?.collider,trigger=object.components?.trigger;
      if(!collider&&!trigger)return;
      const base=authoredMatrices().get(object.id),gizmo=new T.Group();
      gizmo.name='vibe-collider-gizmos';gizmo.userData.materials=[];gizmo.userData.shapeCount=0;
      const handles=options.onGeometryEdit&&renderer?new T.Group():null;
      if(handles){handles.name='vibe-collider-edit-handles';handles.userData.materials=[];handles.userData.targets=[];}
      const models=new Map((scene.assets||[]).map(asset=>[asset.id,asset.model]));
      const model=object.model||models.get(object.assetId);
      const shapeSlots=(collider?1+(collider.parts?.length||0):0)+(trigger?1:0);
      const axisColors=[0xff5d65,0x65d68a,0x6a9bff];
      const handleScale=(camera.right-camera.left)/width;
      const hitRadius=handleScale*8, handleGap=handleScale*15;
      const cameraRight=new T.Vector3(1,0,0).applyQuaternion(camera.quaternion).normalize();
      function editValue(role,partIndex,field,value){
        if(previewEdit?.role===role&&previewEdit.partIndex===partIndex&&previewEdit.field===field)return previewEdit.value;
        return value;
      }
      function addHandle(position,color,edit){
        if(!handles)return;
        const geometry=new T.SphereGeometry(hitRadius,12,8),material=new T.MeshBasicMaterial({color,depthTest:false,depthWrite:false});
        handles.userData.materials.push(material);
        const target=new T.Mesh(geometry,material);target.position.fromArray(position);target.renderOrder=20;target.userData.editorHandle=true;
        target.userData.editHandle=edit;handles.userData.targets.push(target);handles.add(target);
      }
      function addAxisLine(start,end,color){
        if(!handles)return;
        const geometry=new T.BufferGeometry().setFromPoints([new T.Vector3(...start),new T.Vector3(...end)]);
        const material=new T.LineBasicMaterial({color,depthTest:false,depthWrite:false,transparent:true,opacity:.95});
        handles.userData.materials.push(material);const line=new T.Line(geometry,material);line.renderOrder=19;line.userData.editorHandle=true;handles.add(line);
      }
      const materials={
        collider:{fill:new T.MeshBasicMaterial({color:0x39a9e8,transparent:true,opacity:0.16,depthWrite:false,side:T.DoubleSide}),line:new T.LineBasicMaterial({color:0x53d3ff,transparent:true,opacity:0.96,depthTest:false,depthWrite:false})},
        trigger:{fill:new T.MeshBasicMaterial({color:0xff9c3b,transparent:true,opacity:0.16,depthWrite:false,side:T.DoubleSide}),line:new T.LineBasicMaterial({color:0xffc06a,transparent:true,opacity:0.96,depthTest:false,depthWrite:false})}
      };
      gizmo.userData.materials.push(...Object.values(materials).flatMap(pair=>[pair.fill,pair.line]));
      function addShape(role,shape,authoredSize,offset,rotation=[0,0,0],source=null,partIndex=null,authoredHandleOffset=offset){
        const shapeOrdinal=gizmo.userData.shapeCount;
        const size=editValue(role,partIndex,'size',authoredSize);
        let geometry,matrix,radiusMatrix;
        const rotate=H.rotation(H.quaternion(...rotation.map(value=>value*Math.PI/180)));
        radiusMatrix=H.multiply(base,rotate);
        const targetOffset=offset,handleOffset=editValue(role,partIndex,'offset',authoredHandleOffset);
        if(shape==='sphere'){
          const center=H.point(base,targetOffset);
          geometry=new T.SphereGeometry(sphereScale(radiusMatrix,size),16,12);
          matrix=H.identity();matrix[12]=center[0];matrix[13]=center[1];matrix[14]=center[2];
        }else{
          if(shape==='box')geometry=new T.BoxGeometry(...size);
          else if(shape==='capsule')geometry=capsuleGeometry(size);
          else if(shape==='cylinder')geometry=new T.CylinderGeometry(size[0]/2,size[0]/2,size[1],16);
          else if(shape==='mesh')geometry=meshColliderGeometry(source,size);
          if(!geometry)return;
          matrix=H.multiply(H.multiply(base,translation(targetOffset)),rotate);
        }
        geometry.computeBoundingSphere?.();
        const group=new T.Group();group.name='vibe-'+role+'-'+gizmo.userData.shapeCount;
        group.userData.gizmoShape=role+':'+gizmo.userData.shapeCount++;
        setMatrix(group,matrix);
        const pair=materials[role],surface=new T.Mesh(geometry,pair.fill);
        surface.userData.gizmoRole=role;surface.renderOrder=4;
        const edges=new T.LineSegments(new T.EdgesGeometry(geometry,1),pair.line);
        edges.userData.gizmoRole=role;edges.renderOrder=5;
        group.add(surface,edges);gizmo.add(group);
        if(!handles)return;
        const center=H.point(base,targetOffset),centerColor=role==='collider'?0x9feaff:0xffd5a5;
        const markerOffset=cameraRight.clone().multiplyScalar((shapeOrdinal-(shapeSlots-1)/2)*handleGap*1.45);
        const centerMarker=center.map((value,index)=>value+markerOffset.toArray()[index]);
        const edit={role,partIndex,kind:'offset',shape,base,center,startValue:handleOffset.slice()};
        addHandle(centerMarker,centerColor,edit);
        addAxisLine(center,centerMarker,centerColor);
        const axes=shape==='sphere'?[0]:shape==='capsule'||shape==='cylinder'?[0,1]:[0,1,2];
        for(const axis of axes){
          const index=shape==='sphere'?0:axis,unit=[0,0,0];unit[index]=1;
          const dimension=shape==='sphere'?sphereScale(radiusMatrix,[1,1,1]):null;
          const worldAxis=shape==='sphere'?cameraRight.clone().multiplyScalar(dimension):new T.Vector3(...H.vector(radiusMatrix,unit));
          const end=center.map((value,i)=>value+worldAxis.toArray()[i]*(shape==='sphere'?Math.max(...size):size[index]/2)+cameraRight.toArray()[i]*handleGap+markerOffset.toArray()[i]);
          addAxisLine(center,end,axisColors[shape==='sphere'?0:axis]);
          const fieldBasis=shape==='sphere'?cameraRight.clone().multiplyScalar(dimension):worldAxis.clone().multiplyScalar(.5);
          addHandle(end,axisColors[shape==='sphere'?0:axis],{
            role,partIndex,kind:'size',shape,axis:shape==='sphere'?'uniform':axis,center,base,size:size.slice(),basis:fieldBasis.toArray(),
            startValue:size.slice()
          });
        }
      }
      if(collider){
        const rootOffset=editValue('collider',null,'offset',collider.offset);
        addShape('collider',collider.shape,collider.size,rootOffset,[0,0,0],model,null,collider.offset);
        for(const [partIndex,part] of (collider.parts||[]).entries()){
          const partOffset=editValue('collider',partIndex,'offset',part.offset);
          addShape('collider',part.shape,part.size,rootOffset.map((value,i)=>value+partOffset[i]),part.rotation||[0,0,0],null,partIndex,part.offset);
        }
      }
      if(trigger)addShape('trigger',trigger.shape,trigger.size,editValue('trigger',null,'offset',trigger.offset),[0,0,0],null,null,trigger.offset);
      if(!gizmo.userData.shapeCount){for(const material of gizmo.userData.materials)material.dispose();return;}
      selectionGizmo=gizmo;world.add(selectionGizmo);
      if(handles){selectionHandles=handles;world.add(selectionHandles);}
    }

    function svgNode(name,attributes={}){
      const node=document.createElementNS('http://www.w3.org/2000/svg',name);
      for(const [key,value] of Object.entries(attributes))node.setAttribute(key,String(value));
      return node;
    }
    function transformAxis(index,space,orientation){
      const axis=new T.Vector3(index===0?1:0,index===1?1:0,index===2?1:0);
      if(space==='local')axis.applyQuaternion(orientation);
      return axis.normalize();
    }
    function transformRoots(){
      const selectedSet=new Set(selectedIds);
      return selectedIds.filter(id=>{
        let parentId=records.get(id)?.o.parentId,visited=new Set();
        while(parentId&&!visited.has(parentId)){
          if(selectedSet.has(parentId))return false;
          visited.add(parentId);parentId=records.get(parentId)?.o.parentId;
        }
        return true;
      }).map(id=>records.get(id)).filter(Boolean);
    }
    function transformPivotPosition(matrices){
      const active=matrices.get(selected);
      if(!active)return null;
      if(transformPivot==='active'||selectedIds.length===1)return H.position(active);
      const positions=selectedIds.map(id=>matrices.get(id)).filter(Boolean).map(H.position);
      if(!positions.length)return H.position(active);
      const min=[0,1,2].map(axis=>Math.min(...positions.map(point=>point[axis])));
      const max=[0,1,2].map(axis=>Math.max(...positions.map(point=>point[axis])));
      return min.map((value,axis)=>(value+max[axis])/2);
    }
    function updateTransformGizmo(){
      clearTransformGizmo();
      if(!selected||!selectedIds.length||mode!=='edit'||!renderer||typeof options.onTransformEdit!=='function')return;
      const entry=records.get(selected);if(!entry)return;
      const matrices=authoredMatrices(),matrix=matrices.get(selected),center=transformPivotPosition(matrices);if(!matrix||!center)return;
      const orientation=new T.Quaternion(...H.orientation(matrix)).normalize();
      const rect=canvas.getBoundingClientRect();
      const overlayPoint=point=>{const projected=screenPoint(point,rect);return [projected[0]-rect.left,projected[1]-rect.top];};
      transformOverlay.setAttribute('viewBox',`0 0 ${Math.max(1,rect.width)} ${Math.max(1,rect.height)}`);
      transformOverlay.style.display='block';
      const centerScreen=overlayPoint(center),pixelScale=(camera.right-camera.left)/width;
      const length=pixelScale*82,radius=pixelScale*72;
      const colors=['#f05d68','#43b776','#5785ed'];
      const labels=['X','Y','Z'];
      for(let index=0;index<3;index++){
        const axis=transformAxis(index,transformTool==='scale'?'local':transformSpace,orientation);
        const key=labels[index].toLowerCase();
        if(transformTool==='rotate'){
          const normal=axis,seed=Math.abs(normal.y)<.88?new T.Vector3(0,1,0):new T.Vector3(1,0,0);
          const u=new T.Vector3().crossVectors(normal,seed).normalize(),v=new T.Vector3().crossVectors(normal,u).normalize();
          let d='';
          for(let segment=0;segment<=72;segment++){
            const angle=segment/72*tau;
            const point=center.map((value,axisIndex)=>value+radius*(u.toArray()[axisIndex]*Math.cos(angle)+v.toArray()[axisIndex]*Math.sin(angle)));
            const projected=overlayPoint(point),command=segment===0?'M':'L';
            d+=`${command}${projected[0].toFixed(2)} ${projected[1].toFixed(2)} `;
          }
          const hit=svgNode('path',{d,class:'transform-ring-hit','data-transform-axis':key,'data-transform-mode':'rotate','data-transform-handle':`rotate-${key}`,'aria-label':`${labels[index]}축 회전 핸들`});
          const visible=svgNode('path',{d,class:'transform-ring','stroke':colors[index]});
          transformOverlay.append(visible,hit);
          continue;
        }
        const endpoint=center.map((value,axisIndex)=>value+axis.toArray()[axisIndex]*length);
        const endScreen=overlayPoint(endpoint),dx=endScreen[0]-centerScreen[0],dy=endScreen[1]-centerScreen[1];
        const visible=svgNode('line',{x1:centerScreen[0],y1:centerScreen[1],x2:endScreen[0],y2:endScreen[1],class:'transform-axis-line',stroke:colors[index]});
        const hit=svgNode('line',{x1:centerScreen[0],y1:centerScreen[1],x2:endScreen[0],y2:endScreen[1],class:'transform-axis-hit','data-transform-axis':key,'data-transform-mode':transformTool,'data-transform-handle':`${transformTool}-${key}`,'data-axis-dx':dx,'data-axis-dy':dy,'aria-label':`${labels[index]}축 ${transformTool==='translate'?'이동':'크기'} 핸들`});
        const knob=transformTool==='scale'
          ?svgNode('rect',{x:endScreen[0]-6,y:endScreen[1]-6,width:12,height:12,rx:2,class:'transform-axis-knob','data-transform-axis':key,'data-transform-mode':transformTool,'data-transform-handle':`${transformTool}-${key}`,'data-axis-dx':dx,'data-axis-dy':dy,'fill':colors[index],'aria-label':`${labels[index]}축 크기 핸들`})
          :svgNode('circle',{cx:endScreen[0],cy:endScreen[1],r:7,class:'transform-axis-knob','data-transform-axis':key,'data-transform-mode':transformTool,'data-transform-handle':`${transformTool}-${key}`,'data-axis-dx':dx,'data-axis-dy':dy,'fill':colors[index],'aria-label':`${labels[index]}축 이동 핸들`});
        transformOverlay.append(visible,hit,knob);
      }
    }

    function transformSnapshot(object){
      return {x:object.x,y:object.y,z:object.z,rotation:(object.rotation||[0,0,0]).slice(),scale3:(object.scale3||[1,1,1]).slice(),hasRotation:Array.isArray(object.rotation),hasScale3:Array.isArray(object.scale3)};
    }
    function setTransformSnapshot(object,value){
      object.x=value.x;object.y=value.y;object.z=value.z;
      if(value.hasRotation||value.rotation.some(part=>Math.abs(part)>1e-9))object.rotation=value.rotation.slice();else delete object.rotation;
      if(value.hasScale3||value.scale3.some(part=>Math.abs(part-1)>1e-9))object.scale3=value.scale3.slice();else delete object.scale3;
    }
    function transformChanged(a,b){
      return ['x','y','z'].some(key=>Math.abs(a[key]-b[key])>1e-9)||
        a.rotation.some((value,index)=>Math.abs(value-b.rotation[index])>1e-9)||
        a.scale3.some((value,index)=>Math.abs(value-b.scale3[index])>1e-9);
    }
    function rebuildTransformPreview(){
      const matrices=authoredMatrices();
      for(const [id,item] of records){const matrix=matrices.get(id);if(matrix)setMatrix(item.mesh,matrix);if(item.marker)item.marker.position.copy(item.mesh.position);}
      if(ring.visible&&selected){const item=records.get(selected),object=item?.o;if(item&&object){ring.scale.setScalar((VibeComponents.objectHasRole(object,'exit')?1.62:object.type==='platform'?1.25:.83)*object.scale);ring.position.copy(item.mesh.position);ring.position.y+=.055;}}
      updateSelectionGizmo();updateTransformGizmo();
    }
    function previewTransformDrag(event){
      const state=transformDrag;if(!state||state.pointerId!==event.pointerId)return;
      if(state.selectionIds.length===1){
        const target=state.targets[0],next={...target.original,rotation:target.original.rotation.slice(),scale3:target.original.scale3.slice()};
        if(state.kind==='rotate'){
          rayFromEvent(event);
          const hit=ray.ray.intersectPlane(state.plane,new T.Vector3());if(!hit)return;
          const current=new T.Vector3().subVectors(hit,state.center).normalize();
          const cross=new T.Vector3().crossVectors(state.startVector,current);
          let angle=Math.atan2(state.axisWorld.dot(cross),state.startVector.dot(current));
          let degrees=angle*180/Math.PI;if(transformSnap)degrees=Math.round(degrees/15)*15;angle=degrees*Math.PI/180;
          const old=new T.Quaternion().setFromEuler(new T.Euler(...target.original.rotation.map(value=>value*Math.PI/180),'XYZ'));
          const delta=new T.Quaternion();
          if(state.space==='local'){
            const localAxis=new T.Vector3(state.axisIndex===0?1:0,state.axisIndex===1?1:0,state.axisIndex===2?1:0);
            delta.setFromAxisAngle(localAxis,angle);old.multiply(delta);
          }else{
            delta.setFromAxisAngle(state.axisWorld,angle);
            old.premultiply(target.parentRotation).premultiply(delta).premultiply(target.parentRotation.clone().invert());
          }
          const euler=new T.Euler().setFromQuaternion(old,'XYZ');
          next.rotation=[euler.x,euler.y,euler.z].map(value=>clamp(value*180/Math.PI,-360,360));
        }else{
          const rect=canvas.getBoundingClientRect(),origin=screenPoint(state.center.toArray(),rect);
          const axisEnd=screenPoint(state.center.clone().add(state.axisWorld).toArray(),rect);
          const projected=[axisEnd[0]-origin[0],axisEnd[1]-origin[1]],lengthSq=projected[0]*projected[0]+projected[1]*projected[1];
          if(lengthSq<1e-6)return;
          const raw=((event.clientX-state.startX)*projected[0]+(event.clientY-state.startY)*projected[1])/lengthSq;
          if(state.kind==='translate'){
            const amount=transformSnap?Math.round(raw/.25)*.25:raw;
            const worldDelta=state.axisWorld.clone().multiplyScalar(amount),localDelta=H.vector(target.inverseParent,worldDelta.toArray());
            next.x=clamp(target.original.x+localDelta[0],-64,64);
            next.y=clamp(target.original.y+localDelta[1],target.object.parentId?-64:0,target.object.parentId?64:12);
            next.z=clamp(target.original.z+localDelta[2],-64,64);
          }else{
            const amount=transformSnap?Math.round(raw/.1)*.1:raw;
            next.scale3[state.axisIndex]=clamp(target.original.scale3[state.axisIndex]+amount,.05,20);
          }
        }
        target.preview=next;setTransformSnapshot(target.object,next);rebuildTransformPreview();return;
      }

      let amount;
      if(state.kind==='rotate'){
        rayFromEvent(event);
        const hit=ray.ray.intersectPlane(state.plane,new T.Vector3());if(!hit)return;
        const current=new T.Vector3().subVectors(hit,state.center).normalize();
        const cross=new T.Vector3().crossVectors(state.startVector,current);
        let angle=Math.atan2(state.axisWorld.dot(cross),state.startVector.dot(current));
        let degrees=angle*180/Math.PI;if(transformSnap)degrees=Math.round(degrees/15)*15;angle=degrees*Math.PI/180;
        const worldDelta=new T.Quaternion().setFromAxisAngle(state.axisWorld,angle);
        for(const target of state.targets){
          const next={...target.original,rotation:target.original.rotation.slice(),scale3:target.original.scale3.slice()};
          const position=new T.Vector3(...target.worldPosition).sub(state.center).applyQuaternion(worldDelta).add(state.center);
          const localPosition=H.point(target.inverseParent,position.toArray());
          next.x=clamp(localPosition[0],-64,64);next.y=clamp(localPosition[1],target.object.parentId?-64:0,target.object.parentId?64:12);next.z=clamp(localPosition[2],-64,64);
          const localDelta=target.parentRotation.clone().invert().multiply(worldDelta).multiply(target.parentRotation);
          const old=new T.Quaternion().setFromEuler(new T.Euler(...target.original.rotation.map(value=>value*Math.PI/180),'XYZ'));
          const euler=new T.Euler().setFromQuaternion(localDelta.multiply(old),'XYZ');
          next.rotation=[euler.x,euler.y,euler.z].map(value=>clamp(value*180/Math.PI,-360,360));
          target.preview=next;setTransformSnapshot(target.object,next);
        }
      }else{
        const rect=canvas.getBoundingClientRect(),origin=screenPoint(state.center.toArray(),rect);
        const axisEnd=screenPoint(state.center.clone().add(state.axisWorld).toArray(),rect);
        const projected=[axisEnd[0]-origin[0],axisEnd[1]-origin[1]],lengthSq=projected[0]*projected[0]+projected[1]*projected[1];
        if(lengthSq<1e-6)return;
        const raw=((event.clientX-state.startX)*projected[0]+(event.clientY-state.startY)*projected[1])/lengthSq;
        amount=state.kind==='translate'?(transformSnap?Math.round(raw/.25)*.25:raw):(transformSnap?Math.round(raw/.1)*.1:raw);
        let scaleFactor=1;
        if(state.kind==='scale'){
          const activeScale=state.activeOriginal.scale3[state.axisIndex];
          const minimum=Math.max(...state.targets.map(target=>.05/target.original.scale3[state.axisIndex]));
          const maximum=Math.min(...state.targets.map(target=>20/target.original.scale3[state.axisIndex]));
          scaleFactor=clamp((activeScale+amount)/activeScale,minimum,maximum);
        }
        const worldDelta=state.axisWorld.clone().multiplyScalar(amount);
        for(const target of state.targets){
          const next={...target.original,rotation:target.original.rotation.slice(),scale3:target.original.scale3.slice()};
          if(state.kind==='translate'){
            const localDelta=H.vector(target.inverseParent,worldDelta.toArray());
            next.x=clamp(target.original.x+localDelta[0],-64,64);
            next.y=clamp(target.original.y+localDelta[1],target.object.parentId?-64:0,target.object.parentId?64:12);
            next.z=clamp(target.original.z+localDelta[2],-64,64);
          }else{
            const offset=new T.Vector3(...target.worldPosition).sub(state.center);
            const coordinate=offset.dot(state.axisWorld),position=offset.addScaledVector(state.axisWorld,coordinate*(scaleFactor-1)).add(state.center);
            const localPosition=H.point(target.inverseParent,position.toArray());
            next.x=clamp(localPosition[0],-64,64);next.y=clamp(localPosition[1],target.object.parentId?-64:0,target.object.parentId?64:12);next.z=clamp(localPosition[2],-64,64);
            next.scale3[state.axisIndex]=clamp(target.original.scale3[state.axisIndex]*scaleFactor,.05,20);
          }
          target.preview=next;setTransformSnapshot(target.object,next);
        }
      }
      rebuildTransformPreview();
    }
    function finishTransformDrag(commit){
      if(!transformDrag)return;
      const state=transformDrag,updates=state.targets.map(target=>({id:target.id,transform:transformSnapshot(target.object)}));transformDrag=null;
      for(const target of state.targets)setTransformSnapshot(target.object,target.original);
      rebuildTransformPreview();
      const changed=updates.filter(update=>{const target=state.targets.find(item=>item.id===update.id);return transformChanged(target.original,update.transform);});
      if(commit&&state.selectionIds.length===1&&changed.length===1)options.onTransformEdit?.(changed[0]);
      else if(commit&&changed.length>0)options.onTransformEdit?.({transforms:changed});
    }
    function beginTransformDrag(event,node){
      const modeName=node.getAttribute('data-transform-mode');if(modeName!==transformTool||!selected)return false;
      const item=records.get(selected),targets=transformRoots();if(!item||!targets.length)return false;
      const axisIndex=['x','y','z'].indexOf(node.getAttribute('data-transform-axis'));if(axisIndex<0)return false;
      const matrices=authoredMatrices(),matrix=matrices.get(selected);if(!matrix)return false;
      const targetsWithState=targets.map(target=>{
        const worldMatrix=matrices.get(target.o.id),parentMatrix=target.o.parentId?matrices.get(target.o.parentId):H.identity();
        if(!worldMatrix||!parentMatrix)return null;
        return {id:target.o.id,object:target.o,original:transformSnapshot(target.o),worldMatrix,worldPosition:H.position(worldMatrix),parentMatrix,inverseParent:H.inverse(parentMatrix),parentRotation:new T.Quaternion(...H.orientation(parentMatrix)).normalize(),preview:null};
      }).filter(Boolean);
      if(!targetsWithState.length)return false;
      const orientation=new T.Quaternion(...H.orientation(matrix)).normalize();
      const space=modeName==='scale'?'local':transformSpace;
      const axisWorld=transformAxis(axisIndex,space,orientation);
      const pivot=transformPivotPosition(matrices),center=new T.Vector3(...pivot),activeTarget=targetsWithState.find(target=>target.id===selected)||targetsWithState[0];
      const state={kind:modeName==='translate'?'translate':modeName,object:item.o,objectId:selected,targetIds:targetsWithState.map(target=>target.id),selectionIds:selectedIds.slice(),targets:targetsWithState,activeOriginal:transformSnapshot(item.o),axisIndex,axisWorld,space,center,original:activeTarget.original,parentMatrix:activeTarget.parentMatrix,inverseParent:activeTarget.inverseParent,pointerId:event.pointerId,startX:event.clientX,startY:event.clientY,preview:null};
      if(modeName==='rotate'){
        rayFromEvent(event);state.plane=new T.Plane().setFromNormalAndCoplanarPoint(axisWorld,center);
        const hit=ray.ray.intersectPlane(state.plane,new T.Vector3());if(!hit)return false;
        state.startVector=new T.Vector3().subVectors(hit,center).normalize();
      }
      transformDrag=state;transformOverlay.setPointerCapture(event.pointerId);event.preventDefault();event.stopPropagation();return true;
    }

    function colliderBounds(runtimeLevel=options.getRuntimeLevel?.()) {
      const colliders=[];
      if(runtimeLevel){
        for(const prototype of runtimeLevel.prototypes||[]){
          const o=prototype.object;if(!o.body)continue;
          const libraryAsset=runtimeAssetsByID.get(o.assetId);
          const mesh=asset(art,{...o,scale:1},palettes[scene.theme],scene.theme,libraryAsset?.model);
          if(!mesh.geometry.boundingBox)mesh.geometry.computeBoundingBox();
          const box=mesh.geometry.boundingBox;
          colliders.push({id:prototype.id,half:box.getSize(new T.Vector3()).multiplyScalar(o.scale/2).toArray(),offset:box.getCenter(new T.Vector3()).multiplyScalar(o.scale).toArray()});
          mesh.geometry.dispose();
        }
        return colliders;
      }
      for (const {o} of records.values()) {
        if (!o.body) continue;
        const libraryAsset=runtimeAssetsByID.get(o.assetId),mesh=asset(art,{...o,scale:1},palettes[scene.theme],scene.theme,libraryAsset?.model);
        if (!mesh.geometry.boundingBox) mesh.geometry.computeBoundingBox();
        const box=mesh.geometry.boundingBox;
        colliders.push({
          id:o.id,
          half:box.getSize(new T.Vector3()).multiplyScalar(o.scale/2).toArray(),
          offset:box.getCenter(new T.Vector3()).multiplyScalar(o.scale).toArray()
        });
        mesh.geometry.dispose();
      }
      return colliders;
    }
    function runtimeRenderBudget(runtimeLevel) {
      const vertices=mesh=>mesh?.geometry?.attributes?.position?.count||0;
      const environmentVertices=content.children.slice(0,2).reduce((sum,mesh)=>sum+vertices(mesh),0);
      const prototypeVertices=[];
      for(const prototype of runtimeLevel.prototypes||[]){
        const o=prototype.object;
        if(o.type==='entity'&&!o.components?.render){prototypeVertices.push({prototypeId:prototype.id,vertices:0});continue;}
        const model=runtimeAssetsByID.get(o.assetId)?.model,mesh=asset(art,{...o,scale:1},palettes[scene.theme],scene.theme,model);
        prototypeVertices.push({prototypeId:prototype.id,vertices:vertices(mesh)});mesh.geometry.dispose();
      }
      return {environmentVertices,prototypeVertices};
    }

    let interactions=0,interactHeld=false,gamepadInput=emptyGamepadInput(),lastGamepadActionInput={jump:false,interact:false,restart:false};
    function inputChanged() {
      const keys=new Set(held);
      if(gamepadInput.left)keys.add('ArrowLeft');
      if(gamepadInput.right)keys.add('ArrowRight');
      if(gamepadInput.up)keys.add('ArrowUp');
      if(gamepadInput.down)keys.add('ArrowDown');
      const interactionDown=keys.has(inputBindings.interact)||gamepadInput.interact;
      if(interactionDown&&!interactHeld)interactions++;
      interactHeld=interactionDown;
      runtime?.input({keys:[...keys], jump:jumps,interact:interactions, paused:Boolean(document.hidden)});
    }

    function setInputBindings(value) {
      if(!validInputBindings(value))return false;
      inputBindings={jump:value.jump,interact:value.interact,restart:value.restart};
      held.clear();
      interactHeld=gamepadInput.interact;
      inputChanged();
      return true;
    }

    function setGamepadInput(value) {
      if(!validGamepadInput(value))return false;
      const previous=lastGamepadActionInput;
      lastGamepadActionInput={jump:value.jump,interact:value.interact,restart:value.restart};
      gamepadInput={...value};
      if(mode==='play'){
        if(gamepadInput.jump&&!previous.jump)jumps++;
        if(gamepadInput.restart&&!previous.restart){
          const activeInput={...gamepadInput};
          (options.onRestart||play)();
          if(mode==='play')return restoreGamepadInput(activeInput);
        }
      }
      inputChanged();
      return true;
    }

    function restoreGamepadInput(value) {
      if(!validGamepadInput(value))return false;
      gamepadInput={...value};
      lastGamepadActionInput={jump:value.jump,interact:value.interact,restart:value.restart};
      interactHeld=gamepadInput.interact||held.has(inputBindings.interact);
      inputChanged();
      return true;
    }

    function setInteractionCode(code) {
      if(!isInteractionCode(code))return false;
      return setInputBindings({...inputBindings,interact:code});
    }

    function clearRuntime() {
      generation++;
      runtime?.close();
      runtime=null;
      runtimeReady=false;
      options.onRuntimeReadiness?.(false);
      for(const [id,entry] of records)if(entry.generation>0)removeRuntimeActor(id,entry);
      previousRenderPoses=currentRenderPoses=null;previousRenderAt=currentRenderAt=0;
      held.clear();
      gamepadInput=emptyGamepadInput();
      jumps=0;
      interactions=0;interactHeld=false;
    }

    function resetMeshes() {
      const matrices=authoredMatrices();
      for (const {o,mesh} of records.values()) {
        mesh.visible=true;
        setMatrix(mesh,matrices.get(o.id));
      }
    }

    function stop(report=true) {
      finishTransformDrag(false);
      clearRuntime();
      mode='edit'; score=0; remaining=null;
      if(savedView) {
        target.copy(savedView.target); yaw=savedView.yaw; pitch=savedView.pitch; zoom=savedView.zoom; savedView=null;
      }
      fixedCameraBoundsCache=null;cameraTransition=null;cameraObstructionDistance=null;cameraObstructionElapsed=0;camera=editorCamera;
      resetMeshes();
      select(selectedIds);
      updateCamera(0,true);
      if(report) tell();
    }

    function updateSkeletalAnimationStates(animations){
      const states=new Map((animations||[]).map(entry=>[entry.id,entry]));
      const syncRootMotionTime=(controller,action,state)=>{
        if(!controller.rootMotion||!action||state.locomotionState!=='move'||!Number.isFinite(state.rootMotionTime))return;
        const duration=action.getClip().duration;if(!Number.isFinite(duration)||duration<=0)return;
        action.paused=true;action.time=((state.rootMotionTime%duration)+duration)%duration;action.enabled=true;action.play();
      };
      for(const controller of animationMixers.values()){
        if(!controller.actions)continue;
        const state=states.get(controller.id);
        if(!state||!['idle','move','attack'].includes(state.state))continue;
        const repeatedAttack=state.state==='attack'&&state.attackSequence!==controller.attackSequence;
        if(controller.upperBodyAction){
          const locomotion=state.locomotionState==='move'?'move':'idle';
          const next=(state.state==='attack'?controller.lowerActions:controller.actions)[locomotion];
          const previous=controller.baseAction;
          if(next!==previous){
            const previousTime=previous?.time||0;
            next.reset();next.time=previousTime%next.getClip().duration;next.setEffectiveWeight(1).play();
            if(previous&&controller.fadeSeconds>0)previous.crossFadeTo(next,controller.fadeSeconds,false);
            else{previous?.stop();next.setEffectiveWeight(1);}
            controller.baseAction=next;
          }
          syncRootMotionTime(controller,next,state);
          if(repeatedAttack){
            const attack=controller.upperBodyAction;
            attack.reset().setEffectiveWeight(1).play();
            if(controller.fadeSeconds>0)attack.fadeIn(controller.fadeSeconds);
          }
          if(state.state!=='attack'&&controller.upperBodyActive){
            if(controller.fadeSeconds>0)controller.upperBodyAction.fadeOut(controller.fadeSeconds);
            else controller.upperBodyAction.stop();
          }
          controller.upperBodyActive=state.state==='attack';
          controller.attackSequence=state.attackSequence;
          controller.state=state.state;
          continue;
        }
        const next=controller.actions[state.state],previous=controller.actions[controller.state];
        if(state.state===controller.state&&!repeatedAttack){if(state.state==='move')syncRootMotionTime(controller,controller.actions.move,state);continue;}
        controller.attackSequence=state.attackSequence;
        if(next===previous){if(repeatedAttack)next.reset().setEffectiveWeight(1).play();controller.state=state.state;continue;}
        next.reset().setEffectiveWeight(1).play();
        if(previous&&controller.fadeSeconds>0)previous.crossFadeTo(next,controller.fadeSeconds,false);
        else{previous?.stop();next.setEffectiveWeight(1);}
        if(state.state==='move')syncRootMotionTime(controller,next,state);
        controller.state=state.state;
      }
    }

    function applyFrame(snapshot) {
      syncRuntimeActors(snapshot);
      updateSkeletalAnimationStates(snapshot.animations);
      if(Object.hasOwn(snapshot,'camera'))actor=snapshot.camera?.controller?records.get(snapshot.camera.controller.actorId)||null:null;
      const receivedAt=performance.now(),firstFrame=!currentRenderPoses,nextPoses=new Map(snapshot.poses.map(pose=>[pose.id,pose]));
      if(currentRenderPoses){previousRenderPoses=currentRenderPoses;previousRenderAt=currentRenderAt;}
      else{previousRenderPoses=nextPoses;previousRenderAt=receivedAt;}
      currentRenderPoses=nextPoses;currentRenderAt=receivedAt;
      if(firstFrame)applyInterpolatedFrame(receivedAt);
      // Collection only grows during one run. Every packet contains its full
      // set, so dropped intermediate frames cannot make a crystal reappear.
      const hidden=new Set(snapshot.hidden);
      const actorStates=new Map((snapshot.registry?.actors||[]).map(record=>[record.id,record.active]));
      for(const [id,item] of records)item.mesh.visible=!hidden.has(id)&&(!actorStates.has(id)||actorStates.get(id)!==false);
      for (const id of snapshot.hidden) {
        const item=records.get(id);
        if (item) item.mesh.visible=false;
      }
      const status=snapshot.status;
      if (status.mode===mode && status.collected===score && status.remaining===remaining && status.message===message) return;
      mode=status.mode; score=status.collected; remaining=status.remaining;
      updateLogicalEntityMarkers();
      tell(status.message);
    }

    function applyInterpolatedPose(mesh,previous,current,alpha) {
      if(previous?.matrix?.length===16&&current?.matrix?.length===16&&sameMatrix(previous.matrix,current.matrix)){
        if(!sameMatrix(current.matrix,mesh.matrix.elements))setMatrix(mesh,current.matrix);
        return;
      }
      if(alpha<=0&&previous?.matrix){setMatrix(mesh,previous.matrix);return;}
      if(alpha>=1&&current?.matrix){setMatrix(mesh,current.matrix);return;}
      if(previous?.matrix?.length===16&&current?.matrix?.length===16){
        previousMatrix.fromArray(previous.matrix).decompose(previousPosition,previousQuaternion,previousScale);
        currentMatrix.fromArray(current.matrix).decompose(currentPosition,currentQuaternion,currentScale);
        previousQuaternion.normalize();currentQuaternion.normalize();
        previousRotationMatrix.makeRotationFromQuaternion(previousQuaternion);
        currentRotationMatrix.makeRotationFromQuaternion(currentQuaternion);
        const previousElements=previousMatrix.elements,currentElements=currentMatrix.elements;
        const previousRotation=previousRotationMatrix.elements,currentRotation=currentRotationMatrix.elements;
        for(let column=0;column<3;column++)for(let row=0;row<3;row++){
          let previousValue=0,currentValue=0;
          for(let axis=0;axis<3;axis++){
            previousValue+=previousRotation[row*4+axis]*previousElements[column*4+axis];
            currentValue+=currentRotation[row*4+axis]*currentElements[column*4+axis];
          }
          interpolatedBasis[column*3+row]=previousValue+(currentValue-previousValue)*alpha;
        }
        mesh.position.lerpVectors(previousPosition,currentPosition,alpha);
        mesh.quaternion.copy(previousQuaternion).slerp(currentQuaternion,alpha);
        mesh.scale.lerpVectors(previousScale,currentScale,alpha);
        interpolatedRotationMatrix.makeRotationFromQuaternion(mesh.quaternion);
        const rotation=interpolatedRotationMatrix.elements,elements=mesh.matrix.elements;
        for(let column=0;column<3;column++)for(let row=0;row<3;row++){
          let value=0;
          for(let axis=0;axis<3;axis++)value+=rotation[axis*4+row]*interpolatedBasis[column*3+axis];
          elements[column*4+row]=value;
        }
        elements[3]=elements[7]=elements[11]=0;
        elements[12]=mesh.position.x;elements[13]=mesh.position.y;elements[14]=mesh.position.z;elements[15]=1;
        mesh.matrixAutoUpdate=false;mesh.matrixWorldNeedsUpdate=true;
        return;
      }else{
        previousPosition.fromArray(previous?.p||current.p);
        previousQuaternion.fromArray(previous?.q||current.q);
        previousScale.copy(mesh.scale);
        currentPosition.fromArray(current.p);
        currentQuaternion.fromArray(current.q);
        currentScale.copy(mesh.scale);
      }
      mesh.position.lerpVectors(previousPosition,currentPosition,alpha);
      mesh.quaternion.copy(previousQuaternion).slerp(currentQuaternion,alpha);
      mesh.scale.lerpVectors(previousScale,currentScale,alpha);
      mesh.matrix.compose(mesh.position,mesh.quaternion,mesh.scale);
      mesh.matrixWorldNeedsUpdate=true;
    }

    function applyInterpolatedFrame(time) {
      if(mode==='edit'||!currentRenderPoses)return;
      const interval=currentRenderAt-previousRenderAt;
      const alpha=interval>0?clamp((time-currentRenderAt)/interval,0,1):1;
      for(const [id,current] of currentRenderPoses){
        const mesh=records.get(id)?.mesh;
        if(mesh)applyInterpolatedPose(mesh,previousRenderPoses?.get(id)||current,current,alpha);
      }
    }

    function play(entry, heldKeys = []) {
      finishTransformDrag(false);clearTransformGizmo();
      clearRuntime();
      for (const key of heldKeys) held.add(key);
      const run=generation;
      if(mode==='edit') savedView={target:target.clone(),yaw,pitch,zoom};
      mode='play'; score=0; remaining=modePreset().countdown ? scene.rules.seconds : null;
      updateLogicalEntityMarkers();
      ring.visible=false;
      finishShapeDrag(false);clearSelectionGizmo();clearSelectionHandles();
      resetMeshes();
      if (entry) {
        const arrival=records.get(entry.actorId)?.o;
        if (actor&&arrival&&VibeComponents.objectHasRole(arrival,'exit')) {
          const m=actor.mesh.matrix.elements.slice(), p=records.get(arrival.id).mesh.position;
          m[12]=p.x;m[13]=p.y;m[14]=p.z;setMatrix(actor.mesh,m);
        }
        for (const id of entry.visit?.hidden || []) {
          const crystal=records.get(id);
          if (crystal&&VibeComponents.objectHasRole(crystal.o,'collectible') && crystal.mesh.visible) {
            crystal.mesh.visible=false;
            score++;
          }
        }
        if (remaining!==null && Number.isFinite(entry.visit?.remaining)) remaining=Math.ceil(entry.visit.remaining);
      }
      lastTime=performance.now();
      preparePlayerCameraForRuntime();
      canvas.focus({preventScroll:true});
      tell('엔진 시작 중…');
      function failed(error) {
        if (run!==generation) return;
        entry?.onFailure?.(error instanceof Error?error:new Error(String(error)));
        stop(false);
        const detail=(error?.message || '엔진 연결이 끊어졌습니다.')+' 다시 플레이할 수 있습니다.';
        tell(detail);
        options.onRuntimeError?.(detail);
      }
      try {
        const connect=options.connectRuntime || window.VibeRuntime.desktop;
        const playable=entry?.checkpoint ? scene : entry ? {...scene, arrivalGateId:entry.actorId || '',
          ...(entry.visit!==undefined?{visit:entry.visit}:{}),...(entry.gameState!==undefined?{gameState:entry.gameState}:{})} : scene;
        let travelling=false,readyNotified=false;
        const gameUI=options.getGameUIConfig?.(scene,playable)??options.gameUI??null;
        const runtimeLevel=options.getRuntimeLevel?.()||null;
        const runtimePayload=runtimeLevel?{...runtimeLevel,renderBudget:runtimeRenderBudget(runtimeLevel)}:null;
        const actorSession=entry?.actorSession||options.getActorSession?.()||options.actorSession;
        runtime=connect({scene:playable,colliders:colliderBounds(runtimeLevel),projectFunctions,...(authoring?{projectVersion:options.projectVersion,authoringProjectVersion:authoring.projectVersion}: {}),
          ...(runtimePayload?{runtimeLevel:runtimePayload}:{}),
          ...(actorSession&&options.getActorLevelId?{actorSession,levelId:options.getActorLevelId()}:{}),
          ...(options.savegameBasis?{savegameBasis:options.savegameBasis,checkpointPortalCatalog:options.checkpointPortalCatalog}:{}),
          ...(entry?.checkpoint?{checkpoint:entry.checkpoint}:{}),
          ...(gameUI?{gameUI,uiViewport:syncUIViewport()}: {})}, (snapshot,ui) => {
          if (run!==generation || travelling) return;
          options.onRuntimeFrame?.(snapshot,ui);
          options.onGameUI?.(ui,command=>runtime?.uiCommand?.(command));
          if (snapshot.portal && options.onPortal) {
            travelling=true;
            queueMicrotask(() => {
              if (run!==generation) return;
              try { options.onPortal(snapshot.portal,snapshot.visit,snapshot.playTime); }
              catch (error) { failed(error); }
            });
          } else applyFrame(snapshot);
          if(!readyNotified){readyNotified=true;runtimeReady=true;options.onRuntimeReadiness?.(true);entry?.onReady?.();}
        }, failed, receipt=>{
          if(run!==generation||travelling)return;
          if(receipt?.status==='transition'&&receipt.transition)options.onUITransition?.(receipt.transition,receipt);
        });
        inputChanged();
      } catch (error) { failed(error); }
    }

    function setScene(next, nextAuthoring, nextProjectFunctions) {
      finishTransformDrag(false);
      finishShapeDrag(false);
      if (nextAuthoring !== undefined) {
        authoring = nextAuthoring && Object.keys(nextAuthoring).length ? nextAuthoring : {projectVersion:next.version >= 12 ? 12 : 10};
        options.projectVersion = authoring.projectVersion ?? (next.version >= 12 ? 12 : 10);
        projectFunctionAuthoring = {...authoring};
        if (options.projectVersion < 17) delete projectFunctionAuthoring.componentTypes;
      }
      if (nextProjectFunctions !== undefined) {
        const projectVersion = authoring?.projectVersion ?? options.projectVersion ?? (next.version >= 12 ? 12 : 10);
        projectFunctions = globalThis.VibeComponents.projectFunctions(nextProjectFunctions, projectVersion, projectFunctionAuthoring);
      }
      if(next.assets?.some(asset=>asset?.skeletalGltf)){
        const projectVersion=Math.max(authoring?.projectVersion||options.projectVersion||10,29);
        const componentTypes=Array.isArray(authoring?.componentTypes)?authoring.componentTypes:[];
        authoring={...(authoring||{}),projectVersion,componentTypes};
        projectFunctionAuthoring.projectVersion=projectVersion;
        projectFunctionAuthoring.componentTypes=componentTypes;
        options.projectVersion=projectVersion;
      }
      if(next.objects?.some(object=>object.components?.animation)&&(!authoring||authoring.projectVersion<30)){
        const componentTypes=Array.isArray(authoring?.componentTypes)?authoring.componentTypes:[];
        authoring={...(authoring||{}),projectVersion:30,componentTypes};
        projectFunctionAuthoring.projectVersion=30;
        projectFunctionAuthoring.componentTypes=componentTypes;
        options.projectVersion=30;
      }
      if(next.objects?.some(object=>object.components?.animation?.events?.length)&&(!authoring||authoring.projectVersion<31)){
        const componentTypes=Array.isArray(authoring?.componentTypes)?authoring.componentTypes:[];
        authoring={...(authoring||{}),projectVersion:31,componentTypes};
        projectFunctionAuthoring.projectVersion=31;
        projectFunctionAuthoring.componentTypes=componentTypes;
        options.projectVersion=31;
      }
      if(next.objects?.some(object=>object.components?.animation?.upperBodyRoot)&&(!authoring||authoring.projectVersion<32)){
        const componentTypes=Array.isArray(authoring?.componentTypes)?authoring.componentTypes:[];
        authoring={...(authoring||{}),projectVersion:32,componentTypes};
        projectFunctionAuthoring.projectVersion=32;
        projectFunctionAuthoring.componentTypes=componentTypes;
        options.projectVersion=32;
      }
      if(next.objects?.some(object=>object.components?.animation?.rootMotionNode)&&(!authoring||authoring.projectVersion<33)){
        const componentTypes=Array.isArray(authoring?.componentTypes)?authoring.componentTypes:[];
        authoring={...(authoring||{}),projectVersion:33,componentTypes};
        projectFunctionAuthoring.projectVersion=33;
        projectFunctionAuthoring.componentTypes=componentTypes;
        options.projectVersion=33;
      }
      if(next.objects?.some(object=>object.components?.light)&&(!authoring||authoring.projectVersion<28)){
        authoring={...(authoring||{}),projectVersion:28,componentTypes:authoring?.componentTypes||[]};
        projectFunctionAuthoring.projectVersion=28;
        projectFunctionAuthoring.componentTypes=authoring.componentTypes;
        options.projectVersion=28;
      }
      const confirmed=validate(next,projectFunctions,authoring);
      stop(false);
      const largeChange=scene.theme!==confirmed.theme || scene.name!==confirmed.name;
      scene=confirmed;
      applyThemeLighting(scene.theme);
      if(largeChange) resetView();
      build(); updateCamera(0,true); tell();
    }

    function enterLevel(next, entry) {
      const carry = entry ? [...held] : [];
      setScene(next);
      play(entry,carry);
    }

    function captureProgressVisit(){
      if(!canCaptureProgressVisit())throw new Error('게임을 시작하고 런타임 준비가 끝난 뒤에 진행 상태를 저장할 수 있습니다.');
      return runtime.captureProgressVisit();
    }
    function canCaptureProgressVisit(){return mode==='play'&&runtimeReady&&typeof runtime?.captureProgressVisit==='function';}
    function captureWorldCheckpoint(identityLevels=[]){
      if(!runtimeReady||mode!=='play'||typeof runtime?.captureWorldCheckpoint!=='function')throw new Error('게임을 시작하고 런타임 준비가 끝난 뒤에 전체 상태를 저장할 수 있습니다.');
      return runtime.captureWorldCheckpoint(identityLevels);
    }

    function setView(view) {
      if(mode!=='edit') return;
      if(view==='top') {pitch=1.53; yaw=0;}
      else if(view==='front') {pitch=0.22; yaw=0;}
      else resetView();
      updateCamera(0,true);
      updateSelectionGizmo();
      updateTransformGizmo();
    }
    function setCameraMode(value){
      if(options.playerCameraSettings!==true||!cameraModes.has(value))return false;
      if(cameraMode===value)return true;
      if(mode==='edit'){cameraMode=value;return true;}
      const fromPosition=camera.position.clone(),fromDirection=camera.getWorldDirection(new T.Vector3()).normalize();
      const fromTarget=fromPosition.clone().addScaledVector(fromDirection,camera===firstPersonCamera?12:Math.max(1,camera.position.distanceTo(target)));
      cameraMode=value;
      fixedCameraBoundsCache=value==='fixed'?fixedCameraBounds():null;
      if(value==='topDown'){yaw=0;pitch=1.52;}else if(value==='follow'||value==='fixed'){yaw=0.34;pitch=0.62;}
      cameraTransition={fromPosition,fromTarget,remaining:0.38};
      updateCamera(0,false);
      return true;
    }
    function focus(id){
      const entry=records.get(id);
      if(!entry || mode!=='edit') return;
      target.copy(entry.mesh.position); target.y+=0.55*entry.o.scale;
      zoom=clamp(Math.max(extent.rx,extent.rz)/7,1.25,5);
      updateCamera(0,true);
      updateSelectionGizmo();
      updateTransformGizmo();
    }

    function setTransformTool(tool){
      if(!['translate','rotate','scale'].includes(tool)||mode!=='edit')return;
      finishTransformDrag(false);transformTool=tool;updateTransformGizmo();
    }
    function setTransformSpace(space){
      if(!['world','local'].includes(space)||mode!=='edit')return;
      finishTransformDrag(false);transformSpace=space;updateTransformGizmo();
    }
    function setTransformPivot(pivot){
      if(!['shared','active'].includes(pivot)||mode!=='edit')return;
      finishTransformDrag(false);transformPivot=pivot;updateTransformGizmo();
    }
    function setTransformSnap(enabled){transformSnap=Boolean(enabled);}

    const mapSymbols={
          entity:[[0,-0.78],[0.72,0],[0,0.78],[-0.72,0]],
          tree:[[-1,0],[-0.7,-0.85],[-0.96,-0.75],[0,-3.1],[0.96,-0.75],[0.7,-0.85],[1,0]],
          crystal:[[0,-1.95],[0.68,-1.04],[0,-0.22],[-0.68,-1.04]],
          rock:[[-1.2,-0.1],[-0.82,-1.15],[0.36,-1.35],[1.12,-0.7],[0.99,0.06]],
          platform:[[-1.35,-0.1],[-1.35,-1.16],[1.35,-1.16],[1.35,-0.1]],
          hazard:[[-1,0],[-0.6,-1.1],[-0.35,-0.4],[0,-1.5],[0.32,-0.45],[0.65,-1.05],[1,0]],
          player:[[-0.63,0],[-0.46,-1.65],[0,-2.13],[0.46,-1.65],[0.63,0]],
          gate:[[-1.50,0],[-1.50,-2.5],[-0.68,-3.12],[0.67,-3.12],[1.5,-2.5],[1.5,0],[0.88,0],[0.88,-2.0],[0.35,-2.45],[-0.35,-2.45],[-.88,-2],[-.88,0]],
          lamp:[[-0.18,0],[-.18,-1.2],[-.58,-1.35],[-.48,-2.05],[0,-2.25],[.48,-2.05],[.58,-1.35],[.18,-1.2],[.18,0]]
        };
    // The fallback map uses the same camera and game state. Picking and movement
    // stay aligned with the native snapshot, even on a browser with blocked WebGL.
    function drawMap(){
      if(!map) return;
      const p=palettes[scene.theme];
      const point=new T.Vector3();
      function project(x,y,z){
        point.set(x,y,z).project(camera);
        return [(point.x+1)*width/2,(1-point.y)*height/2];
      }
      function polygon(points,fill,stroke){
        map.beginPath();
        points.forEach(([x,y],i)=>{if(i===0)map.moveTo(x,y);else map.lineTo(x,y);});
        map.closePath();map.fillStyle=fill;map.fill();
        if(stroke){map.strokeStyle=stroke;map.lineWidth=1.25;map.stroke();}
      }
      map.clearRect(0,0,width,height);
      const top=[],base=[];
      for(let i=0;i<40;i++){
        const a=tau*i/40, x=Math.cos(a)*extent.rx,z=Math.sin(a)*extent.rz;
        top.push(project(x,0,z));base.push(project(x*0.94,-0.75,z*0.94));
      }
      polygon(base,p.cliff[0]);polygon(top,p.grass[2],p.cliff[1]);
      const pixels=width/(camera.right-camera.left);
      const visible=[...records.values()].filter(e=>e.mesh.visible&&(e.o.type!=='entity'||e.o.components?.render||e.marker?.visible));
      visible.sort((a,b)=>b.mesh.position.distanceToSquared(camera.position)-a.mesh.position.distanceToSquared(camera.position));
      const colors={entity:'#a98df0',tree:p.needle[2],rock:p.cliff[2],platform:p.cliff[1],lamp:p.flame,gate:p.gem,crystal:p.gem,player:'#bf6841',hazard:'#ba6257'};
      for(const {o,mesh,marker} of visible){
        const point=marker||mesh,{x,y,z}=point.position;
        const [px,py]=project(x,y,z), [gx,gy]=project(x,0,z);
        const r=marker?Math.max(4,pixels*marker.scale.x):Math.max(2,pixels*o.scale*0.50);
        map.fillStyle='#31433140';
        map.beginPath();map.ellipse(gx,gy,r*0.92,r*0.36,0,0,tau);map.fill();
        const shape=marker?'entity':o.type==='entity'?o.components.render.shape:o.type;
        const shade=marker?(selected===o.id?'#ffe48e':'#a98df0'):o.color || colors[shape] || p.cliff[1];
        polygon((mapSymbols[shape]||mapSymbols.rock).map(([dx,dy])=>[px+dx*r,py+dy*r]),shade,selected===o.id && mode==='edit'?'#ffe48e':'#34443e');
      }
      if(selectionGizmo&&mode==='edit'){
        world.updateMatrixWorld(true);
        const from=new T.Vector3(),to=new T.Vector3();
        selectionGizmo.traverse(node=>{
          if(!node.isLineSegments)return;
          const positions=node.geometry.attributes.position;
          map.strokeStyle=node.material.color.getStyle();map.globalAlpha=node.material.opacity||1;map.lineWidth=1.5;
          for(let i=0;i+1<positions.count;i+=2){
            from.fromBufferAttribute(positions,i).applyMatrix4(node.matrixWorld);
            to.fromBufferAttribute(positions,i+1).applyMatrix4(node.matrixWorld);
            const a=project(from.x,from.y,from.z),b=project(to.x,to.y,to.z);
            map.beginPath();map.moveTo(a[0],a[1]);map.lineTo(b[0],b[1]);map.stroke();
          }
        });
        map.globalAlpha=1;
      }
    }

    function render(time) {
      if(disposed) return;
      frame=requestAnimationFrame(render);
      const elapsed=Math.max(0,(time-lastTime)/1000);lastTime=time;
      if(document.hidden || !width || !height) return;
      const dt=Math.min(elapsed,0.10);
      portalMaterial.color.set(palettes[scene.theme].gem);
      portalMaterial.opacity=0.37+Math.sin(time*0.002)*0.08;
      const gatePolicy=modePreset().gatePolicy;
      for(const {o,mesh,portal} of records.values()){
        if(portal) portal.visible=!!o.portal || mode==='edit' || gatePolicy==='always' || (gatePolicy==='afterGoal' && score>=scene.goal);
        if(mode==='edit' && scene.version<4 && VibeComponents.objectHasRole(o,'collectible') && mesh.visible && !transformDrag?.targetIds.includes(o.id)) {
          const phase=time*0.002+o.x;
          mesh.position.y=o.y+0.11+Math.sin(phase)*0.08*o.scale;
          mesh.rotation.y=time*0.00048+o.z;
          mesh.matrix.compose(mesh.position,mesh.quaternion,mesh.scale);mesh.matrixWorldNeedsUpdate=true;
        }
      }
      for(const controller of animationMixers.values())controller.mixer.update(dt);
      applyInterpolatedFrame(time);
      updateCamera(dt);
      if(renderer) renderer.render(world,camera);
      else drawMap();
    }

    const listeners=[];
    function listen(node,name,fn,config) {
      node.addEventListener(name,fn,config);
      listeners.push(()=>node.removeEventListener(name,fn,config));
    }
    listen(transformOverlay,'pointerdown',event=>{
      if(event.button!==0)return;
      const node=event.target.closest?.('[data-transform-axis]');
      if(node)beginTransformDrag(event,node);
    });
    listen(transformOverlay,'pointermove',event=>{if(transformDrag?.pointerId===event.pointerId)previewTransformDrag(event);});
    listen(transformOverlay,'pointerup',event=>{if(transformDrag?.pointerId===event.pointerId)finishTransformDrag(true);});
    listen(transformOverlay,'pointercancel',event=>{if(transformDrag?.pointerId===event.pointerId)finishTransformDrag(false);});
    listen(transformOverlay,'lostpointercapture',event=>{if(transformDrag?.pointerId===event.pointerId)finishTransformDrag(false);});
    function picked(event) {
      const rect=canvas.getBoundingClientRect();
      ndc.set(2*(event.clientX-rect.left)/rect.width-1,1-2*(event.clientY-rect.top)/rect.height);
      world.updateMatrixWorld(true);ray.setFromCamera(ndc,camera);
      const entries=[...records.values()];
      const markers=entries.map(entry=>entry.marker).filter(marker=>marker?.visible);
      const markerHit=ray.intersectObjects(markers,false)[0];
      const sceneHit=markerHit ? null : ray.intersectObjects(entries.map(entry=>entry.mesh),true)[0];
      const id=(markerHit||sceneHit)?.object.userData.objectId || null;
      select(id);options.onSelect?.(id,event);
    }
    function rayFromEvent(event){
      const rect=canvas.getBoundingClientRect();
      ndc.set(2*(event.clientX-rect.left)/rect.width-1,1-2*(event.clientY-rect.top)/rect.height);
      world.updateMatrixWorld(true);ray.setFromCamera(ndc,camera);
    }
    function screenPoint(point,rect){
      const projected=new T.Vector3(...point).project(camera);
      return [rect.left+(projected.x+1)*rect.width/2,rect.top+(1-projected.y)*rect.height/2];
    }
    function previewShapeDrag(event){
      if(!shapeDrag||shapeDrag.pointerId!==event.pointerId)return;
      const state=shapeDrag,rect=canvas.getBoundingClientRect();
      if(state.kind==='offset'){
        rayFromEvent(event);
        const hit=ray.ray.intersectPlane(state.plane,new T.Vector3());
        if(!hit)return;
        const delta=H.vector(state.inverseBase,[hit.x-state.startHit.x,hit.y-state.startHit.y,hit.z-state.startHit.z]);
        state.value=state.startValue.map((value,index)=>clamp(value+delta[index],-20,20));
      }else{
        const origin=screenPoint(state.center,rect),end=screenPoint(state.center.map((value,index)=>value+state.basis[index]),rect);
        const axis=[end[0]-origin[0],end[1]-origin[1]],lengthSq=axis[0]*axis[0]+axis[1]*axis[1];
        if(lengthSq<1e-6)return;
        const amount=((event.clientX-state.startX)*axis[0]+(event.clientY-state.startY)*axis[1])/lengthSq;
        const value=state.startValue.slice();
        if(state.shape==='sphere'){
          const delta=clamp(amount,.05-Math.min(...value),20-Math.max(...value));
          state.value=value.map(size=>size+delta);
        }else if(state.shape==='capsule'&&state.axis===0){
          const radius=clamp(value[0]+amount,.05,Math.min(20,value[1]));state.value=[radius,value[1],radius];
        }else if(state.shape==='capsule'&&state.axis===1){
          state.value=[value[0],clamp(value[1]+amount,Math.max(.05,value[0]),20),value[2]];
        }else if(state.shape==='cylinder'&&state.axis===0){
          const diameter=clamp(value[0]+amount,.05,20);state.value=[diameter,value[1],diameter];
        }else{
          const axisIndex=Number(state.axis);value[axisIndex]=clamp(value[axisIndex]+amount,.05,20);state.value=value;
        }
      }
      updateSelectionGizmo({role:state.role,partIndex:state.partIndex,field:state.kind,value:state.value});
    }
    function finishShapeDrag(commit){
      if(!shapeDrag)return;
      const state=shapeDrag;shapeDrag=null;
      if(commit&&state.value.some((value,index)=>Math.abs(value-state.startValue[index])>1e-9)){
        options.onGeometryEdit?.({id:state.objectId,role:state.role,partIndex:state.partIndex,field:state.kind,value:state.value});
      }
      updateSelectionGizmo();
    }
    listen(canvas,'pointerdown',event=>{
      if(mode==='play'){
        if(event.button!==0||document.hidden)return;
        interactions++;inputChanged();return;
      }
      if(mode!=='edit' || (event.button!==0 && event.button!==2)) return;
      canvas.focus({preventScroll:true});
      if(event.button===0&&selectionHandles?.userData.targets.length){
        rayFromEvent(event);
        const hits=ray.intersectObjects(selectionHandles.userData.targets,false);
        if(hits.length){
          const handle=hits[0].object.userData.editHandle,center=new T.Vector3(...handle.center);
          const state={...handle,objectId:selected,pointerId:event.pointerId,startX:event.clientX,startY:event.clientY,value:handle.startValue.slice()};
          if(handle.kind==='offset'){
            const normal=camera.getWorldDirection(new T.Vector3());
            state.plane=new T.Plane().setFromNormalAndCoplanarPoint(normal,center);
            state.startHit=ray.ray.intersectPlane(state.plane,new T.Vector3());
            state.inverseBase=H.inverse(handle.base);
            if(!state.startHit)return;
          }
          shapeDrag=state;canvas.setPointerCapture(event.pointerId);event.preventDefault();return;
        }
      }
      canvas.setPointerCapture(event.pointerId);
      drag={id:event.pointerId,x:event.clientX,y:event.clientY,lastX:event.clientX,lastY:event.clientY,moved:false};
    });
    listen(canvas,'pointermove',event=>{
      if(shapeDrag&&event.pointerId===shapeDrag.pointerId){previewShapeDrag(event);return;}
      if(!drag || event.pointerId!==drag.id) return;
      const x=event.clientX,y=event.clientY;
      drag.moved ||= Math.hypot(x-drag.x,y-drag.y)>4;
      if(drag.moved){
        yaw-=(x-drag.lastX)*0.008; pitch=clamp(pitch+(y-drag.lastY)*0.006,0.12,1.54); updateCamera(0,true);updateSelectionGizmo();updateTransformGizmo();
      }
      drag.lastX=x;drag.lastY=y;
    });
    listen(canvas,'pointerup',event=>{
      if(shapeDrag&&shapeDrag.pointerId===event.pointerId){finishShapeDrag(true);return;}
      if(!drag || drag.id!==event.pointerId) return;
      if(!drag.moved && event.button===0) picked(event);
      drag=null;
    });
    listen(canvas,'pointercancel',event=>{if(shapeDrag?.pointerId===event.pointerId)finishShapeDrag(false);if(drag?.id===event.pointerId)drag=null;});
    listen(canvas,'lostpointercapture',event=>{if(shapeDrag?.pointerId===event.pointerId)finishShapeDrag(false);if(drag?.id===event.pointerId)drag=null;});
    listen(canvas,'contextmenu',e=>e.preventDefault());
    listen(canvas,'wheel',event=>{
      if(mode!=='edit') return;
      event.preventDefault(); zoom=clamp(zoom*Math.exp(-clamp(event.deltaY,-120,120)*0.0018),0.45,6);updateCamera(0,true);updateSelectionGizmo();updateTransformGizmo();
    },{passive:false});
    listen(window,'keydown',e=>{
      if(e.code==='Escape'&&transformDrag){e.preventDefault();finishTransformDrag(false);return;}
      if(e.code==='Escape'&&shapeDrag){e.preventDefault();finishShapeDrag(false);return;}
      if(mode==='edit' || (!movementKeys.has(e.code)&&!Object.values(inputBindings).includes(e.code)) || e.altKey || e.metaKey || e.ctrlKey ||
         e.target instanceof Element && e.target.closest('input,textarea,select,[contenteditable="true"],dialog')) return;
      e.preventDefault();
      if(e.code===inputBindings.restart){if(!e.repeat)(options.onRestart || play)();return;}
      if(mode!=='play') return;
      if(e.code===inputBindings.jump) {
        if(!e.repeat) { jumps++; inputChanged(); }
      } else if(!held.has(e.code)) {
        held.add(e.code);
        inputChanged();
      }
    });
    listen(window,'keyup',e=>{if(held.delete(e.code)) inputChanged();});
    listen(window,'blur',()=>{held.clear();gamepadInput=emptyGamepadInput(); inputChanged();});
    listen(document,'visibilitychange',()=>{held.clear();gamepadInput=emptyGamepadInput(); lastTime=performance.now(); inputChanged();});
    listen(window,'pagehide',()=>{if (mode!=='edit') stop();});
    listen(canvas,'webglcontextlost',e=>{e.preventDefault(); held.clear();gamepadInput=emptyGamepadInput(); inputChanged(); tell('그래픽 연결을 복구하는 중입니다.');});
    listen(canvas,'webglcontextrestored',()=>tell(mode==='edit' ? '' : '그래픽 연결을 복구했습니다.'));
    const observer=new ResizeObserver(resize);observer.observe(container);
    resetView();build();resize();frame=requestAnimationFrame(render);
    function graphicsInfo(){
      if(!renderer) return {api:'Unavailable',renderer:'WebGL 컨텍스트를 만들 수 없습니다.',vendor:'',drawCalls:0,triangles:0,unavailable:true};
      const gl=renderer.getContext();
      const info=gl.getExtension('WEBGL_debug_renderer_info');
      return {
        api:renderer.capabilities.isWebGL2 ? 'WebGL 2' : 'WebGL 1',
        renderer:gl.getParameter(info ? info.UNMASKED_RENDERER_WEBGL : gl.RENDERER),
        vendor:gl.getParameter(info ? info.UNMASKED_VENDOR_WEBGL : gl.VENDOR),
        drawCalls:renderer.info.render.calls,triangles:renderer.info.render.triangles
      };
    }

    function nativeFrame(frameVersion=2){
      if(frameVersion!==1&&frameVersion!==2)throw new Error('네이티브 뷰포트 프레임 형식을 확인하세요.');
      world.updateMatrixWorld(true);camera.updateMatrixWorld(true);
      const viewProjection=new T.Matrix4().multiplyMatrices(camera.projectionMatrix,camera.matrixWorldInverse);
      const matrix=new Float32Array(viewProjection.elements);
      const draws=[],nativeLines=[];
      let unsupportedTextureMaps=false,unsupportedAlpha=false;
      let hasPBRMaterials=false;
      let count=0;
      world.traverseVisible(mesh=>{
        const mat=mesh.material;
        if(!mesh.isMesh || mesh.userData.editorHandle || mesh.userData.editorLogicalEntityMarker || !mat?.visible || mat.opacity<0.15) return;
        unsupportedTextureMaps ||= !!(mat.map||mat.normalMap||mat.metalnessMap||mat.roughnessMap||mat.alphaMap);
        unsupportedAlpha ||= !!(mat.transparent||mat.alphaTest>0||mat.opacity<1);
        const geom=mesh.geometry;
        const available=geom.index ? geom.index.count : geom.attributes.position.count;
        const start=geom.drawRange.start;
        const length=Math.floor(Math.min(available-start,geom.drawRange.count)/3)*3;
        if(count+length>600000) throw new Error('네이티브 미리보기는 한 장면에 삼각형 200,000개까지 표시할 수 있습니다.');
        if(length>0){draws.push({mesh,geom,mat,start,length}); count+=length;}
        hasPBRMaterials ||= !!(mat.isMeshStandardMaterial||mat.isMeshPhysicalMaterial);
      });
      if(selectionGizmo&&mode==='edit'){
        const radius=(camera.right-camera.left)/width*0.9;
        const from=new T.Vector3(),to=new T.Vector3(),direction=new T.Vector3(),side=new T.Vector3(),radial=new T.Vector3(),axis=new T.Vector3();
        selectionGizmo.traverse(line=>{
          if(!line.isLineSegments||!line.visible||!line.material?.visible)return;
          const positions=line.geometry.attributes.position;
          for(let i=0;i+1<positions.count;i+=2){
            from.fromBufferAttribute(positions,i).applyMatrix4(line.matrixWorld);
            to.fromBufferAttribute(positions,i+1).applyMatrix4(line.matrixWorld);
            direction.subVectors(to,from);
            if(direction.lengthSq()<1e-12)continue;
            direction.normalize();
            if(Math.abs(direction.x)<=Math.abs(direction.y)&&Math.abs(direction.x)<=Math.abs(direction.z))axis.set(1,0,0);
            else if(Math.abs(direction.y)<=Math.abs(direction.z))axis.set(0,1,0);
            else axis.set(0,0,1);
            side.crossVectors(direction,axis).normalize().multiplyScalar(radius);
            radial.crossVectors(direction,side).normalize().multiplyScalar(radius);
            const rings=Array.from({length:3},(_,ring)=>{
              const angle=ring*2*Math.PI/3;
              return side.clone().multiplyScalar(Math.cos(angle)).addScaledVector(radial,Math.sin(angle));
            });
            const points=[];
            for(let ring=0;ring<3;ring++){
              const next=(ring+1)%3,a0=from.clone().add(rings[ring]),a1=from.clone().add(rings[next]);
              const b0=to.clone().add(rings[ring]),b1=to.clone().add(rings[next]);
              points.push(a0,a1,b1,a0,b1,b0);
            }
            if(count+points.length>600000)throw new Error('네이티브 미리보기는 한 장면에 삼각형 200,000개까지 표시할 수 있습니다.');
            nativeLines.push({points,color:line.material.color.clone(),opacity:line.material.opacity,transparent:line.material.transparent});
            count+=points.length;
          }
        });
      }
      const vertexStride=frameVersion===2?13:6;
      const vertices=new Float32Array(count*vertexStride);
      const position=new T.Vector3(),normal=new T.Vector3(),pigment=new T.Color();
      const faceA=new T.Vector3(),faceB=new T.Vector3(),faceC=new T.Vector3(),faceEdge=new T.Vector3(),faceNormal=new T.Vector3();
      const normalMatrix=new T.Matrix3();
      const light=sun.position.clone().sub(sun.target.position).normalize();
      const tint=world.fog.color;
      const view=camera.matrixWorldInverse.elements;
      const cameraPosition=camera.getWorldPosition(new T.Vector3());
      const lightColor=sun.color;
      let cursor=0;
      for(const {mesh,geom,mat,start,length} of draws){
        normalMatrix.getNormalMatrix(mesh.matrixWorld);
        const points=geom.attributes.position, normals=geom.attributes.normal, colors=geom.attributes.color;
        const pbrMaterial=frameVersion===2&&(mat.isMeshStandardMaterial||mat.isMeshPhysicalMaterial)&&!mat.transparent&&mat.opacity>=0.999&&!(mat.alphaTest>0);
        const roughness=clamp(Number.isFinite(mat.roughness)?mat.roughness:0.96,0,1);
        const metalness=clamp(Number.isFinite(mat.metalness)?mat.metalness:0,0,1);
        let pbrFaceOffset=-1;
        for(let j=start;j<start+length;j++){
          const i=geom.index ? geom.index.getX(j) : j;
          position.fromBufferAttribute(points,i).applyMatrix4(mesh.matrixWorld);
          vertices[cursor++]=position.x;vertices[cursor++]=position.y;vertices[cursor++]=position.z;
          normal.set(0,0,1);
          pigment.copy(mat.color);
          if(mat.vertexColors && colors){
            pigment.r*=colors.getX(i);pigment.g*=colors.getY(i);pigment.b*=colors.getZ(i);
          }
          if(normals){
            normal.fromBufferAttribute(normals,i).applyNormalMatrix(normalMatrix);
          }
          if(pbrMaterial&&(!normals||normal.lengthSq()<1e-12)){
            const faceOffset=j-((j-start)%3);
            if(faceOffset!==pbrFaceOffset){
              const a=geom.index?geom.index.getX(faceOffset):faceOffset;
              const b=geom.index?geom.index.getX(faceOffset+1):faceOffset+1;
              const c=geom.index?geom.index.getX(faceOffset+2):faceOffset+2;
              faceA.fromBufferAttribute(points,a).applyMatrix4(mesh.matrixWorld);
              faceB.fromBufferAttribute(points,b).applyMatrix4(mesh.matrixWorld);
              faceC.fromBufferAttribute(points,c).applyMatrix4(mesh.matrixWorld);
              faceNormal.subVectors(faceB,faceA);faceEdge.subVectors(faceC,faceA);
              faceNormal.cross(faceEdge).normalize();
              if(faceNormal.lengthSq()<1e-12)faceNormal.set(0,1,0);
              pbrFaceOffset=faceOffset;
            }
            normal.copy(faceNormal);
          }
          if(!pbrMaterial&&!mat.isMeshBasicMaterial&&normals){
            const directional=Math.max(0,normal.dot(light))*sun.intensity*0.42;
            const sky=0.47+0.15*normal.y;
            pigment.r*=sky+sun.color.r*directional;
            pigment.g*=sky+sun.color.g*directional;
            pigment.b*=sky+sun.color.b*directional;
          }
          const depth=-(view[2]*position.x+view[6]*position.y+view[10]*position.z+view[14]);
          const fog=T.MathUtils.smoothstep(depth,world.fog.near,world.fog.far);
          if(!pbrMaterial){
            pigment.lerp(tint,Math.max(fog,mat.transparent ? 1-mat.opacity : 0));
            pigment.convertLinearToSRGB();
          }
          vertices[cursor++]=clamp(pigment.r,0,1);
          vertices[cursor++]=clamp(pigment.g,0,1);
          vertices[cursor++]=clamp(pigment.b,0,1);
          if(frameVersion===2){
            vertices[cursor++]=normal.x;vertices[cursor++]=normal.y;vertices[cursor++]=normal.z;
            vertices[cursor++]=pbrMaterial?roughness:1;
            vertices[cursor++]=pbrMaterial?metalness:0;
            vertices[cursor++]=pbrMaterial?1:0;
            vertices[cursor++]=pbrMaterial?fog:0;
          }
        }
      }
      for(const line of nativeLines)for(const point of line.points){
        vertices[cursor++]=point.x;vertices[cursor++]=point.y;vertices[cursor++]=point.z;
        pigment.copy(line.color);
        const depth=-(view[2]*point.x+view[6]*point.y+view[10]*point.z+view[14]);
        const fog=T.MathUtils.smoothstep(depth,world.fog.near,world.fog.far);
        pigment.lerp(tint,Math.max(fog,line.transparent?1-line.opacity:0));
        pigment.convertLinearToSRGB();
        vertices[cursor++]=clamp(pigment.r,0,1);vertices[cursor++]=clamp(pigment.g,0,1);vertices[cursor++]=clamp(pigment.b,0,1);
        if(frameVersion===2){
          vertices[cursor++]=0;vertices[cursor++]=0;vertices[cursor++]=1;
          vertices[cursor++]=1;vertices[cursor++]=0;vertices[cursor++]=0;vertices[cursor++]=0;
        }
      }
      const pivot=new Float32Array([target.x,target.y,target.z]);
      let header=null;
      if(frameVersion===2){
        header=new Float32Array(33);
        header.set(matrix,0);header.set(pivot,16);header.set(cameraPosition.toArray(),19);
        header.set(light.toArray(),22);header.set([lightColor.r,lightColor.g,lightColor.b],25);
        header[28]=sun.intensity;header.set([tint.r,tint.g,tint.b],29);header[32]=2;
      }
      const unsupportedAuthoredLights=scene.objects.some(object=>!!object.components?.light);
      return {vertices,matrix,pivot,header,previewProtocolVersion:frameVersion,hasPBRMaterials,unsupportedTextureMaps,unsupportedAlpha,unsupportedAuthoredLights};
    }

    function dispose(){
      disposed=true;cancelAnimationFrame(frame);observer.disconnect();
      finishTransformDrag(false);for(const remove of listeners) remove();clearSelectionGizmo();clearSelectionHandles();clearTransformGizmo();transformOverlay.remove();
      clearRuntime();clearContent();
      for(const task of skeletalGLTFCache.values())task.then(gltf=>{
        const geometries=new Set(),materials=new Set(),textures=new Set();
        gltf.scene.traverse(node=>{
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
      },()=>{});
      skeletalGLTFCache.clear();art.dispose();ring.geometry.dispose();ringMat.dispose();portalMaterial.dispose();
      sun.shadow.dispose();renderer?.dispose();fallbackNote?.remove();canvas.remove();
    }
    return {setScene,select,play,enterLevel,stop,dispose,setView,setCameraMode,focus,graphicsInfo,nativeFrame,setTransformTool,setTransformSpace,setTransformPivot,setTransformSnap,setInteractionCode,setInputBindings,setGamepadInput,restoreGamepadInput,canCaptureProgressVisit,captureProgressVisit,captureWorldCheckpoint};
  }
  window.VibeEngine.mount=mount;
})();
