/* Editor and exported player viewport. */
(() => {
  'use strict';

  const clamp = (n,min,max) => Math.max(min,Math.min(max,n));
  const tau = 2*Math.PI;

  function mount(container, input, options={}) {
    const {validate,bounds}=window.VibeEngine;
    const {palettes,makeArt,asset,terrain,background}=window.VibeArt;
    const projectFunctions=globalThis.VibeComponents.projectFunctions(options.projectFunctions===undefined?[]:options.projectFunctions);
    let scene=validate(input,projectFunctions);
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
    canvas.setAttribute('aria-label','3D 게임 장면. 편집 중 드래그하여 회전하고 휠로 확대합니다.');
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
    const camera=new T.OrthographicCamera(-10,10,10,-10,0.1,450);
    const ambient=new T.HemisphereLight(0xffffff,0xb0a893,1.86);
    const sun=new T.DirectionalLight(0xfff0cc,2.5);
    sun.castShadow=true;
    sun.shadow.mapSize.set(2048,2048);
    sun.shadow.camera.near=0.5;
    sun.shadow.bias=-0.00035;
    sun.shadow.normalBias=0.035;
    world.add(ambient,sun,sun.target);
    let content=null, records=new Map(), extent=bounds(scene), selected=null;
    const lookAt=new T.Vector3(), ray=new T.Raycaster(), ndc=new T.Vector2();
    let target=new T.Vector3(0,0,0), yaw=0.56, pitch=0.53, zoom=1;
    let mode='edit', actor=null, score=0, remaining=null;
    let runtime=null, generation=0, jumps=0;
    let savedView=null, message='', lastTime=0, frame=0, disposed=false;
    let width=1, height=1, drag=null;
    const held=new Set();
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
      if(renderer) renderer.setSize(width,height,false);
      else {canvas.width=width;canvas.height=height;}
      updateCamera(0,true);
    }

    function updateCamera(delta, instant=false) {
      if(mode!=='edit' && actor) {
        const a=actor.mesh.position;
        const t=instant ? 1 : 1-Math.exp(-delta*4);
        target.lerp(lookAt.set(a.x*0.78,0.60+a.y*0.34,a.z*0.78),t);
      }
      const aspect=width/height;
      const base=mode==='edit' ? Math.max(extent.rz*0.96, extent.rx*1.20/aspect) : Math.max(5.1,7.7/aspect);
      const half=base/zoom;
      const distance=Math.max(45,Math.hypot(extent.rx,extent.rz)*1.85);
      camera.left=-half*aspect;camera.right=half*aspect;camera.top=half;camera.bottom=-half;
      camera.far=distance+extent.rx+extent.rz+100;
      camera.updateProjectionMatrix();
      camera.position.set(
        target.x+Math.sin(yaw)*Math.cos(pitch)*distance,
        target.y+Math.sin(pitch)*distance,
        target.z+Math.cos(yaw)*Math.cos(pitch)*distance
      );
      camera.lookAt(target); camera.updateMatrixWorld();
      // Fog begins behind the main island and affects the distant islands first.
      world.fog.near=distance+Math.min(extent.rx,extent.rz)*0.8;
      world.fog.far=distance+Math.max(36,extent.rx*1.8);
    }

    function resetView() {
      target.set(0,-0.24,0); yaw=0.56; pitch=0.53; zoom=1;
    }

    function clearContent() {
      if(!content) return;
      world.remove(content);
      content.traverse(o=>{if(o.isMesh) o.geometry.dispose();});
      records.clear(); actor=null;
    }

    function setMatrix(mesh,m) {
      mesh.matrixAutoUpdate=false;
      mesh.matrix.fromArray(m);
      mesh.matrix.decompose(mesh.position,mesh.quaternion,mesh.scale);
      mesh.matrixWorldNeedsUpdate=true;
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
      extent=bounds(scene);
      const reach=Math.max(extent.rx,extent.rz)*1.55;
      world.fog=new T.Fog(p.haze,50,100);
      canvas.style.background='linear-gradient(158deg,'+p.sky[0]+' 0%,'+p.sky[1]+' 59%,'+p.sky[2]+' 100%)';
      ambient.color.set(p.ambient); sun.color.set(p.sun);
      sun.position.set(-reach*0.9,reach*1.75,reach*0.65);
      Object.assign(sun.shadow.camera,{left:-reach,right:reach,top:reach,bottom:-reach,far:reach*5});
      sun.shadow.camera.updateProjectionMatrix();
      content=new T.Group(); world.add(content);
      content.add(background(art,p,extent),terrain(art,p,extent,scene));
      const models=new Map((scene.assets || []).map(a=>[a.id,a.model]));
      const matrices=authoredMatrices();
      for(const o of scene.objects){
        const mesh=asset(art,{...o,scale:1},p,scene.theme,models.get(o.assetId));
        setMatrix(mesh,matrices.get(o.id));
        content.add(mesh);
        const entry={o,mesh};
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
      select(selected);
    }

    function select(id) {
      selected=records.has(id) ? id : null;
      ring.visible=Boolean(selected) && mode==='edit';
      if(!ring.visible) return;
      const o=records.get(selected).o;
      let radius=0.83;
      if(VibeComponents.objectHasRole(o,'exit')) radius=1.62;
      if(o.type==='platform') radius=1.25;
      ring.scale.setScalar(radius*o.scale);
      ring.position.copy(records.get(selected).mesh.position);ring.position.y+=.055;
    }

    function colliderBounds() {
      const colliders=[];
      for (const {o,mesh} of records.values()) {
        if (!o.body) continue;
        if (!mesh.geometry.boundingBox) mesh.geometry.computeBoundingBox();
        const box=mesh.geometry.boundingBox;
        colliders.push({
          id:o.id,
          half:box.getSize(new T.Vector3()).multiplyScalar(o.scale/2).toArray(),
          offset:box.getCenter(new T.Vector3()).multiplyScalar(o.scale).toArray()
        });
      }
      return colliders;
    }

    let interactions=0,interactHeld=false;
    function inputChanged() {
      if(held.has('KeyE')&&!interactHeld)interactions++;
      interactHeld=held.has('KeyE');
      runtime?.input({keys:[...held], jump:jumps,interact:interactions, paused:Boolean(document.hidden)});
    }

    function clearRuntime() {
      generation++;
      runtime?.close();
      runtime=null;
      held.clear();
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
      clearRuntime();
      mode='edit'; score=0; remaining=null;
      if(savedView) {
        target.copy(savedView.target); yaw=savedView.yaw; pitch=savedView.pitch; zoom=savedView.zoom; savedView=null;
      }
      resetMeshes();
      select(selected);
      updateCamera(0,true);
      if(report) tell();
    }

    function applyFrame(snapshot) {
      for (const {id,p,q,matrix} of snapshot.poses) {
        const mesh=records.get(id)?.mesh;
        if (!mesh) continue;
        if(matrix) setMatrix(mesh,matrix);
        else {
          mesh.position.fromArray(p);mesh.quaternion.fromArray(q);
          mesh.matrix.compose(mesh.position,mesh.quaternion,mesh.scale);mesh.matrixWorldNeedsUpdate=true;
        }
      }
      // Collection only grows during one run. Every packet contains its full
      // set, so dropped intermediate frames cannot make a crystal reappear.
      const hidden=new Set(snapshot.hidden);
      for(const [id,item] of records)item.mesh.visible=!hidden.has(id);
      for (const id of snapshot.hidden) {
        const item=records.get(id);
        if (item) item.mesh.visible=false;
      }
      const status=snapshot.status;
      if (status.mode===mode && status.collected===score && status.remaining===remaining && status.message===message) return;
      mode=status.mode; score=status.collected; remaining=status.remaining;
      tell(status.message);
    }

    function play(entry, heldKeys = []) {
      clearRuntime();
      for (const key of heldKeys) held.add(key);
      const run=generation;
      if(mode==='edit') savedView={target:target.clone(),yaw,pitch,zoom};
      mode='play'; score=0; remaining=modePreset().countdown ? scene.rules.seconds : null;
      ring.visible=false;
      resetMeshes();
      if (entry) {
        const arrival=records.get(entry.actorId)?.o;
        if (arrival&&VibeComponents.objectHasRole(arrival,'exit')) {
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
      yaw=0.34; pitch=0.62; zoom=1;
      updateCamera(0,true);
      canvas.focus({preventScroll:true});
      tell('엔진 시작 중…');
      function failed(error) {
        if (run!==generation) return;
        stop(false);
        const detail=(error?.message || '엔진 연결이 끊어졌습니다.')+' 다시 플레이할 수 있습니다.';
        tell(detail);
        options.onRuntimeError?.(detail);
      }
      try {
        const connect=options.connectRuntime || window.VibeRuntime.desktop;
        const playable=entry ? {...scene, arrivalGateId:entry.actorId || '', visit:entry.visit,gameState:entry.gameState} : scene;
        let travelling=false;
        runtime=connect({scene:playable,colliders:colliderBounds(),projectFunctions}, snapshot => {
          if (run!==generation || travelling) return;
          if (snapshot.portal && options.onPortal) {
            travelling=true;
            queueMicrotask(() => {
              if (run!==generation) return;
              try { options.onPortal(snapshot.portal,snapshot.visit,snapshot.playTime); }
              catch (error) { failed(error); }
            });
          } else applyFrame(snapshot);
        }, failed);
        inputChanged();
      } catch (error) { failed(error); }
    }

    function setScene(next) {
      const confirmed=validate(next,projectFunctions);
      stop(false);
      const largeChange=scene.theme!==confirmed.theme || scene.name!==confirmed.name;
      scene=confirmed;
      if(largeChange) resetView();
      build(); updateCamera(0,true); tell();
    }

    function enterLevel(next, entry) {
      const carry = entry ? [...held] : [];
      setScene(next);
      play(entry,carry);
    }

    function setView(view) {
      if(mode!=='edit') return;
      if(view==='top') {pitch=1.53; yaw=0;}
      else if(view==='front') {pitch=0.22; yaw=0;}
      else resetView();
      updateCamera(0,true);
    }
    function focus(id){
      const entry=records.get(id);
      if(!entry || mode!=='edit') return;
      target.copy(entry.mesh.position); target.y+=0.55*entry.o.scale;
      zoom=clamp(Math.max(extent.rx,extent.rz)/7,1.25,5);
      updateCamera(0,true);
    }

    const mapSymbols={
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
      const visible=[...records.values()].filter(e=>e.mesh.visible&&(e.o.type!=='entity'||e.o.components?.render));
      visible.sort((a,b)=>b.mesh.position.distanceToSquared(camera.position)-a.mesh.position.distanceToSquared(camera.position));
      const colors={tree:p.needle[2],rock:p.cliff[2],platform:p.cliff[1],lamp:p.flame,gate:p.gem,crystal:p.gem,player:'#bf6841',hazard:'#ba6257'};
      for(const {o,mesh} of visible){
        const {x,y,z}=mesh.position;
        const [px,py]=project(x,y,z), [gx,gy]=project(x,0,z);
        const r=Math.max(2,pixels*o.scale*0.50);
        map.fillStyle='#31433140';
        map.beginPath();map.ellipse(gx,gy,r*0.92,r*0.36,0,0,tau);map.fill();
        const shape=o.type==='entity'?o.components.render.shape:o.type;
        const shade=o.color || colors[shape] || p.cliff[1];
        polygon((mapSymbols[shape]||mapSymbols.rock).map(([dx,dy])=>[px+dx*r,py+dy*r]),shade,selected===o.id && mode==='edit'?'#ffe48e':'#34443e');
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
        if(mode==='edit' && scene.version<4 && VibeComponents.objectHasRole(o,'collectible') && mesh.visible) {
          const phase=time*0.002+o.x;
          mesh.position.y=o.y+0.11+Math.sin(phase)*0.08*o.scale;
          mesh.rotation.y=time*0.00048+o.z;
          mesh.matrix.compose(mesh.position,mesh.quaternion,mesh.scale);mesh.matrixWorldNeedsUpdate=true;
        }
      }
      updateCamera(dt);
      if(renderer) renderer.render(world,camera);
      else drawMap();
    }

    const listeners=[];
    function listen(node,name,fn,config) {
      node.addEventListener(name,fn,config);
      listeners.push(()=>node.removeEventListener(name,fn,config));
    }
    function picked(event) {
      const rect=canvas.getBoundingClientRect();
      ndc.set(2*(event.clientX-rect.left)/rect.width-1,1-2*(event.clientY-rect.top)/rect.height);
      world.updateMatrixWorld(true);ray.setFromCamera(ndc,camera);
      const hits=ray.intersectObjects([...records.values()].map(entry=>entry.mesh),false);
      const id=hits.length ? hits[0].object.userData.objectId : null;
      select(id);options.onSelect?.(id);
    }
    listen(canvas,'pointerdown',event=>{
      if(mode!=='edit' || (event.button!==0 && event.button!==2)) return;
      canvas.focus({preventScroll:true}); canvas.setPointerCapture(event.pointerId);
      drag={id:event.pointerId,x:event.clientX,y:event.clientY,lastX:event.clientX,lastY:event.clientY,moved:false};
    });
    listen(canvas,'pointermove',event=>{
      if(!drag || event.pointerId!==drag.id) return;
      const x=event.clientX,y=event.clientY;
      drag.moved ||= Math.hypot(x-drag.x,y-drag.y)>4;
      if(drag.moved){
        yaw-=(x-drag.lastX)*0.008; pitch=clamp(pitch+(y-drag.lastY)*0.006,0.12,1.54); updateCamera(0,true);
      }
      drag.lastX=x;drag.lastY=y;
    });
    listen(canvas,'pointerup',event=>{
      if(!drag || drag.id!==event.pointerId) return;
      if(!drag.moved && event.button===0) picked(event);
      drag=null;
    });
    listen(canvas,'lostpointercapture',()=>{drag=null;});
    listen(canvas,'contextmenu',e=>e.preventDefault());
    listen(canvas,'wheel',event=>{
      if(mode!=='edit') return;
      event.preventDefault(); zoom=clamp(zoom*Math.exp(-clamp(event.deltaY,-120,120)*0.0018),0.45,6);updateCamera(0,true);
    },{passive:false});
    const gameKeys=new Set(['KeyW','KeyS','KeyA','KeyD','KeyE','ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Space','KeyR']);
    listen(window,'keydown',e=>{
      if(mode==='edit' || !gameKeys.has(e.code) || e.altKey || e.metaKey || e.ctrlKey ||
         e.target instanceof Element && e.target.closest('input,textarea,select,[contenteditable="true"],dialog')) return;
      e.preventDefault();
      if(e.code==='KeyR'){if(!e.repeat)(options.onRestart || play)();return;}
      if(mode!=='play') return;
      if(e.code==='Space') {
        if(!e.repeat) { jumps++; inputChanged(); }
      } else if(!held.has(e.code)) {
        held.add(e.code);
        inputChanged();
      }
    });
    listen(window,'keyup',e=>{if(held.delete(e.code)) inputChanged();});
    listen(window,'blur',()=>{held.clear(); inputChanged();});
    listen(document,'visibilitychange',()=>{held.clear(); lastTime=performance.now(); inputChanged();});
    listen(window,'pagehide',()=>{if (mode!=='edit') stop();});
    listen(canvas,'webglcontextlost',e=>{e.preventDefault(); held.clear(); inputChanged(); tell('그래픽 연결을 복구하는 중입니다.');});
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

    function nativeFrame(){
      world.updateMatrixWorld(true);camera.updateMatrixWorld(true);
      const viewProjection=new T.Matrix4().multiplyMatrices(camera.projectionMatrix,camera.matrixWorldInverse);
      const matrix=new Float32Array(viewProjection.elements);
      const draws=[];
      let count=0;
      world.traverseVisible(mesh=>{
        const mat=mesh.material;
        if(!mesh.isMesh || !mat?.visible || mat.opacity<0.15) return;
        const geom=mesh.geometry;
        const available=geom.index ? geom.index.count : geom.attributes.position.count;
        const start=geom.drawRange.start;
        const length=Math.floor(Math.min(available-start,geom.drawRange.count)/3)*3;
        if(count+length>600000) throw new Error('네이티브 미리보기는 한 장면에 삼각형 200,000개까지 표시할 수 있습니다.');
        if(length>0){draws.push({mesh,geom,mat,start,length}); count+=length;}
      });
      const vertices=new Float32Array(count*6);
      const position=new T.Vector3(),normal=new T.Vector3(),pigment=new T.Color();
      const normalMatrix=new T.Matrix3();
      const light=sun.position.clone().sub(sun.target.position).normalize();
      const tint=world.fog.color;
      let cursor=0;
      for(const {mesh,geom,mat,start,length} of draws){
        normalMatrix.getNormalMatrix(mesh.matrixWorld);
        const points=geom.attributes.position, normals=geom.attributes.normal, colors=geom.attributes.color;
        for(let j=start;j<start+length;j++){
          const i=geom.index ? geom.index.getX(j) : j;
          position.fromBufferAttribute(points,i).applyMatrix4(mesh.matrixWorld);
          vertices[cursor++]=position.x;vertices[cursor++]=position.y;vertices[cursor++]=position.z;
          pigment.copy(mat.color);
          if(mat.vertexColors && colors){
            pigment.r*=colors.getX(i);pigment.g*=colors.getY(i);pigment.b*=colors.getZ(i);
          }
          if(!mat.isMeshBasicMaterial && normals){
            normal.fromBufferAttribute(normals,i).applyNormalMatrix(normalMatrix);
            const directional=Math.max(0,normal.dot(light))*sun.intensity*0.42;
            const sky=0.47+0.15*normal.y;
            pigment.r*=sky+sun.color.r*directional;
            pigment.g*=sky+sun.color.g*directional;
            pigment.b*=sky+sun.color.b*directional;
          }
          const view=camera.matrixWorldInverse.elements;
          const depth=-(view[2]*position.x+view[6]*position.y+view[10]*position.z+view[14]);
          const fog=T.MathUtils.smoothstep(depth,world.fog.near,world.fog.far);
          pigment.lerp(tint,Math.max(fog,mat.transparent ? 1-mat.opacity : 0));
          pigment.convertLinearToSRGB();
          vertices[cursor++]=clamp(pigment.r,0,1);
          vertices[cursor++]=clamp(pigment.g,0,1);
          vertices[cursor++]=clamp(pigment.b,0,1);
        }
      }
      return {vertices,matrix,pivot:new Float32Array([target.x,target.y,target.z])};
    }

    function dispose(){
      disposed=true;cancelAnimationFrame(frame);observer.disconnect();
      for(const remove of listeners) remove();
      clearRuntime();clearContent();art.dispose();ring.geometry.dispose();ringMat.dispose();portalMaterial.dispose();
      sun.shadow.dispose();renderer?.dispose();fallbackNote?.remove();canvas.remove();
    }
    return {setScene,select,play,enterLevel,stop,dispose,setView,focus,graphicsInfo,nativeFrame};
  }
  window.VibeEngine.mount=mount;
})();
