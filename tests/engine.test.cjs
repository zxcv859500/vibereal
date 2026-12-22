const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const three = require('../web/vendor/three.min.js');

global.window = {THREE: three, CANNON:require('../web/vendor/cannon.min.js')};
require('../web/scene/transforms.js');
require('../web/scene/components.js');
require('../web/runtime/behavior.js');
require('../web/physics.js');
globalThis.VibePhysics = window.VibePhysics;
require('../web/runtime/simulation.js');
require('../web/scene/format.js');
globalThis.VibeEngine = window.VibeEngine;
require('../web/render/art.js');
require('../web/engine.js');
const engine = window.VibeEngine;

const concaveObj = [
  '# concave polygon in the XY plane',
  'v 10 20 -3', 'v 14 20 -3', 'v 14 24 -3', 'v 12 22 -3', 'v 10 24 -3',
  'vn 0 0 1', 'f -5//1 -4//1 -3//1 -2//1 -1//1'
].join('\n');

test('OBJ normalizes coordinates and triangulates a concave negative-index face', () => {
  const model = engine.importOBJ(concaveObj, '오각형.obj');
  assert.equal(model.name, '오각형.obj');
  assert.equal(model.vertices.length, 15);
  assert.equal(model.indices.length, 9);
  const area = model.indices.reduce((sum, _, i, indices) => {
    if (i % 3) return sum;
    const [a,b,c] = indices.slice(i, i + 3).map(j => model.vertices.slice(3*j, 3*j + 2));
    const signed = ((b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0])) / 2;
    assert.ok(signed > 0, 'preserves front-face orientation for every triangle');
    return sum + signed;
  }, 0);
  assert.equal(area, 3);
  assert.deepEqual(model.vertices.slice(0, 3), [-1,0,0]);
  assert.deepEqual(model.vertices.slice(6, 9), [1,2,0]);
  assert.equal(engine.importOBJ('f 1/1 2/2 3/3\r\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvt 1 0\nvt 0 1', 'Forward').indices.length, 3);
});

test('OBJ import reports ordered bounded progress without changing its mesh result', () => {
  const progress=[];
  const reported=engine.importOBJ(concaveObj,'진행률.obj',(stage,completed,total)=>{progress.push({stage,completed,total});return true;});
  assert.deepEqual(reported,engine.importOBJ(concaveObj,'진행률.obj'));
  assert.deepEqual([...new Set(progress.map(item=>item.stage))],['parse','normalize','mesh']);
  for(const stage of ['parse','normalize','mesh']){
    const events=progress.filter(item=>item.stage===stage);
    assert.equal(events[0].completed,0);
    assert.equal(events.at(-1).completed,events.at(-1).total);
    assert(events.every(item=>Number.isInteger(item.completed)&&Number.isInteger(item.total)&&item.total>0&&item.completed<=item.total));
    assert(events.every((item,index)=>index===0||item.completed>events[index-1].completed));
  }
});

test('OBJ preserves UV and normal seams as per-vertex mesh attributes', () => {
  const source=[
    'v 0 0 0','v 1 0 0','v 0 1 0',
    'vt 0 0','vt 1 0','vt 0 1','vt .5 .5',
    'vn 0 0 2',
    'f 1/1/1 2/2/1 3/3/1',
    'f 1/4/1 3/3/1 2/2/1'
  ].join('\n');
  const model=engine.importOBJ(source,'seams.obj');
  assert.equal(model.vertices.length/3,4,'a texture seam duplicates its position');
  assert.equal(model.indices.length,6);
  assert.equal(model.normals.length,model.vertices.length);
  assert.deepEqual(model.normals,[0,0,1,0,0,1,0,0,1,0,0,1]);
  assert.equal(model.texcoords.length,8);
  assert.deepEqual(model.texcoords,[0,0,1,0,0,1,.5,.5]);
  const restored=engine.validate({...engine.starter(),objects:engine.starter().objects.map((o,i)=>i?o:{...o,model})});
  assert.deepEqual(restored.objects[0].model.normals,model.normals);
  assert.deepEqual(restored.objects[0].model.texcoords,model.texcoords);
  assert.throws(()=>engine.validate({...engine.starter(),objects:engine.starter().objects.map((o,i)=>i?o:{...o,model:{...model,normals:[0,1]}})}));
});

test('OBJ rejects invalid coordinates, out-of-range references, wireframes and oversized data', () => {
  for (const obj of [
    '', 'v 0 0 0\nv 1 0 0\nl 1 2', 'v NaN 0 0',
    'v 0 0 0\nv 1 0 0\nv 0 0 1\nf 1 2 4',
    'v 0 0 0\nv 1 1 1\nv 2 2 2\nf 1 2 3',
    'v 0 0 0\nv 1 0 0\nv 0 0 1\nf 0 1 2',
    'v 0 0 0\nv 1 0 0\nv 0 0 1\nf 1/ 2/ 3/',
    'v 0 0 0\n'.repeat(4097), '#'.repeat(2*1024*1024+1)
  ]) assert.throws(() => engine.importOBJ(obj, 'QA'));
});

test('old scenes round-trip and model geometry has independent storage and budgets', () => {
  for (const theme of ['grove','dusk','frost']) {
    const scene = engine.starter(theme);
    assert.deepEqual(engine.validate(scene), scene);
  }
  const scene = engine.starter();
  scene.objects[0].model = engine.importOBJ(concaveObj, '탐험가 장식');
  const copy = engine.validate(scene);
  assert.deepEqual(copy, scene);
  copy.objects[0].model.vertices[0] = 0.75;
  assert.notEqual(copy.objects[0].model.vertices[0], scene.objects[0].model.vertices[0]);
  const valid = scene.objects[0].model;
  scene.objects[0].model = {...valid, indices:[0,1,20]};
  assert.throws(() => engine.validate(scene));
  const full = {...valid, vertices: Array(4096*3).fill(0)};
  delete full.normals;
  delete full.texcoords;
  scene.objects.slice(0,5).forEach(o => { o.model = full; });
  assert.throws(() => engine.validate(scene), /전체/);
});

test('browser hemisphere environment lighting follows the active scene theme',()=>{
  const h=gameHarness(false,undefined,undefined,undefined,undefined,engine.starter('grove'));
  const hemisphere=()=>h.world().children.find(node=>node.isHemisphereLight);
  const assertLighting=(sky,ground)=>{
    assert.equal('#'+hemisphere().color.getHexString(),sky,'theme ambient color lights the sky hemisphere');
    assert.equal('#'+hemisphere().groundColor.getHexString(),ground,'theme haze color lights the ground hemisphere');
  };
  try{
    h.start(engine.starter('grove'));
    assertLighting('#dcebe2','#d2dfcf');
    h.game.setScene(engine.starter('dusk'));h.tick();
    assertLighting('#f5d8d4','#dfbeb0');
    h.game.setScene(engine.starter('frost'));h.tick();
    assertLighting('#e2eeff','#d3e3e8');
  }finally{h.game.dispose();}
});

test('project asset references round-trip, render imported topology and account for every placed copy', () => {
  const scene = engine.starter();
  const asset = {id:'garden',name:'정원 의자',model:engine.importOBJ(concaveObj,'seat.obj')};
  scene.assets = [asset];
  const copies = scene.objects.filter(o => o.type === 'rock').slice(0,2);
  copies.forEach(o => { o.assetId = asset.id; });
  const restored = engine.validate(JSON.parse(JSON.stringify(scene)));
  assert.deepEqual(restored, {...scene,version:2});
  assert.notEqual(restored.assets[0].model.vertices, asset.model.vertices);
  const h = gameHarness();
  try {
    h.start(restored);
    copies.forEach(o => {
      assert.equal(h.mesh(o.id).geometry.attributes.position.count,asset.model.vertices.length/3);
      assert.equal(h.mesh(o.id).geometry.index.count,asset.model.indices.length);
    });
  } finally { h.game.dispose(); }
  scene.assets.push(asset);
  assert.throws(() => engine.validate(scene), /ID/);
  scene.assets.pop();
  copies[0].model = asset.model;
  assert.throws(() => engine.validate(scene), /참조/);
  delete copies[0].model;
  copies[0].assetId = 'missing';
  assert.throws(() => engine.validate(scene), /참조/);
  scene.objects.filter(o => o.type === 'rock').forEach(o => { o.assetId = asset.id; });
  delete asset.model.normals;
  delete asset.model.texcoords;
  asset.model.vertices = Array(4096 * 3).fill(0);
  assert.throws(() => engine.validate(scene), /전체/);
});

test('browser scene build binds assigned project PNGs to imported UV meshes and releases them on rebuild',()=>{
  const scene=engine.starter(),rock=scene.objects.find(object=>object.type==='rock');
  const image='iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/z4QAAAAASUVORK5CYII=';
  const model={name:'textured.glb',vertices:[-1,0,0,1,0,0,0,1,0],indices:[0,1,2],texcoords:[0,0,1,0,0,1]};
  scene.assets=[{id:'mesh',name:'textured mesh',model,baseColorImageId:'image'},{id:'image',name:'tile',kind:'image',png:image}];
  rock.assetId='mesh';
  const OriginalLoader=three.TextureLoader,loaded=[];
  three.TextureLoader=class {load(url){const texture=new three.Texture();texture.image={src:url};texture.disposed=false;const dispose=texture.dispose;texture.dispose=function(){this.disposed=true;dispose.call(this);};loaded.push(texture);return texture;}};
  const h=gameHarness(false,undefined,undefined,undefined,undefined,scene);
  try{
    h.tick();
    const rendered=h.mesh(rock.id);
    assert.equal(rendered.material.map.image.src,'data:image/png;base64,'+image);
    assert.equal(rendered.material.map.flipY,false,'legacy glTF assets infer the source texture origin from their retained filename');
    assert.deepEqual(Array.from(rendered.geometry.getAttribute('uv').array),model.texcoords);
    assert.deepEqual(Array.from(rendered.geometry.getAttribute('color').array),Array(9).fill(1),'the authored PNG is not darkened by the procedural rock palette');
    h.game.setScene(engine.starter());
    assert.equal(loaded[0].disposed,true,'rebuilding the scene releases the previous imported texture');
  }finally{h.game.dispose();three.TextureLoader=OriginalLoader;}
});

// Drive a test simulation independently from the display's requestAnimationFrame.
function gameHarness(blockWebGL=false, overrideTransport, onGeometryEdit, onSelect, onTransformEdit, inputScene=engine.starter(), extraOptions={}) {
  const listeners = new Map();
  const events = {
    addEventListener(name, fn) { listeners.set(name, fn); },
    removeEventListener(name, fn) { if (listeners.get(name) === fn) listeners.delete(name); }
  };
  const attributes={};
  let transformOverlay;
  const svgElement=(name)=>{
    const attrs={},handlers=new Map(),children=[];
    const node={name,style:{},children,classList:{add(){}},
      addEventListener(event,handler){handlers.set(event,handler);},
      removeEventListener(event,handler){if(handlers.get(event)===handler)handlers.delete(event);},
      setAttribute(key,value){attrs[key]=String(value);},getAttribute(key){return attrs[key]??null;},
      replaceChildren(...nodes){children.splice(0,children.length,...nodes);},append(...nodes){children.push(...nodes);},
      setPointerCapture(){},remove(){},closest(selector){return selector==='[data-transform-axis]'&&attrs['data-transform-axis']?this:null;},
      dispatch(event,detail){handlers.get(event)?.(detail);}
    };
    if(!transformOverlay)transformOverlay=node;
    return node;
  };
  const canvas = {...events, style:{}, setAttribute(name,value){attributes[name]=value;}, focus(){}, setPointerCapture(){}, getBoundingClientRect(){return {left:0,top:0,width:840,height:520};}, remove(){}};
  let callback, world, view, status, time = performance.now();
  three.WebGLRenderer = class {
    constructor() { if(blockWebGL) throw new Error('WebGL unavailable'); this.domElement = canvas; this.shadowMap = {}; }
    setPixelRatio() {} setSize() {} setClearColor() {} dispose() {}
    render(value,camera) { world = value; view=camera; }
  };
  Object.assign(window, events);
  global.document = {...events,
    createElement:() => ({...canvas,style:{},getContext:() => null}),
    createElementNS:(_namespace,name) => svgElement(name)
  };
  global.Element = class {};
  global.ResizeObserver = class { observe() {} disconnect() {} };
  global.requestAnimationFrame = fn => { callback = fn; return 1; };
  global.cancelAnimationFrame = () => {};
  global.getComputedStyle = () => ({position:'relative'});
  const host = {clientWidth:840,clientHeight:520,appendChild(){}};
  let simTick;
  let selectedId=null;
  function connectRuntime({scene,colliders}, emit) {
    const sim = globalThis.VibeSimulation.create(scene,colliders);
    simTick = () => { sim.advance(1/60); emit(sim.snapshot()); };
    emit(sim.snapshot());
    return {input:sim.input, close() { simTick=null; }};
  }
  const mountOptions={onStatus(value) { status = value; }, connectRuntime:overrideTransport || connectRuntime,onGeometryEdit,onTransformEdit,...extraOptions};
  if(onSelect)mountOptions.onSelect=(id,event)=>{selectedId=id;onSelect(id,event);};
  const game = engine.mount(host, inputScene, mountOptions);
  function pointer(name,props={}) { listeners.get(name)?.({pointerId:1,button:0,clientX:0,clientY:0,preventDefault(){},...props}); }
  function screen(point) {
    const projected=new three.Vector3(...point).project(view);
    return [(projected.x+1)*420,(1-projected.y)*260];
  }
  function key(code, down, extra={}) { listeners.get(down ? 'keydown' : 'keyup')({code, preventDefault(){},...extra}); }
  function blur() { listeners.get('blur')?.(); }
  function canvasEvent(name, props={}) {
    const event={...props,defaultPrevented:false,preventDefault(){this.defaultPrevented=true;}};
    listeners.get(name)?.(event);
    return event;
  }
  function svgPointer(name,target,props={}) {
    transformOverlay?.dispatch(name,{pointerId:1,button:0,target,clientX:0,clientY:0,preventDefault(){},stopPropagation(){},...props});
  }
  function transformHandle(mode,axis) {
    return transformOverlay?.children.find(node=>node.getAttribute('data-transform-mode')===mode&&node.getAttribute('data-transform-axis')===axis);
  }
  function tick(count = 1) {
    for (let i=0; i<count; i++) { time += 1000/60; simTick?.(); callback(time); }
  }
  function renderAt(timestamp){time=timestamp;callback(timestamp);}
  function start(scene) {
    game.setScene(scene); game.play(); time = performance.now(); tick();
  }
  function mesh(id) {
    return world.children.find(node => node.isGroup).children.find(node => node.userData.objectId === id);
  }
  function walk(x,z) {
    let steps = 0;
    const actor = mesh('player-1');
    while (steps++ < 1500 && status.mode === 'play' && Math.hypot(actor.position.x - x, actor.position.z - z) > 0.17) {
      const dx=x-actor.position.x, dz=z-actor.position.z;
      const right=dx*Math.cos(0.34) - dz*Math.sin(0.34);
      const forward=-dx*Math.sin(0.34) - dz*Math.cos(0.34);
      for (const [control,down] of [['KeyD',right>.07],['KeyA',right<-.07],['KeyW',forward>.07],['KeyS',forward<-.07]]) key(control, down);
      tick();
    }
    for (const control of ['KeyD','KeyA','KeyS','KeyW']) key(control, false);
    assert.ok(steps<1500, 'reachable waypoint '+[x,z]);
  }
  return {game, start, mesh, tick, renderAt, key, blur, canvasEvent, walk, pointer, svgPointer, transformHandle, screen, camera:()=>view,world:() => world, status:() => status,selected:()=>selectedId,ariaLabel:()=>attributes['aria-label']};
}

test('HTML player canvas clicks share the cumulative E interaction input',()=>{
  const packets=[];
  const h=gameHarness(false,({scene,colliders},emit)=>{
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  });
  try{
    h.start(engine.starter());
    packets.length=0;
    h.canvasEvent('pointerdown',{button:0});
    assert.equal(packets.at(-1).interact,1,'a left click sends one pointer interaction pulse');
    assert.deepEqual(packets.at(-1).keys,[],'a click does not fabricate a keyboard key');

    const packetCount=packets.length;
    h.canvasEvent('pointerdown',{button:2});
    assert.equal(packets.length,packetCount,'a right click does not trigger gameplay interaction');

    h.key('KeyE',true);
    assert.equal(packets.at(-1).interact,2,'keyboard E increments the same cumulative action');
    const afterKeyDown=packets.length;
    h.key('KeyE',true);
    assert.equal(packets.length,afterKeyDown,'a repeated keydown while held does not retrigger');
    h.key('KeyE',false);
    h.canvasEvent('pointerdown',{button:0});
    assert.equal(packets.at(-1).interact,3,'clicks continue after keyboard interaction');

    const beforeHiddenClick=packets.length;
    global.document.hidden=true;
    h.canvasEvent('pointerdown',{button:0});
    assert.equal(packets.length,beforeHiddenClick,'a hidden page does not accept pointer interactions');
    global.document.hidden=false;
    assert.match(fs.readFileSync('web/player.tmpl','utf8'),/E 또는 화면 클릭 상호작용/,
      'the exported HTML player advertises the pointer interaction');
  }finally{h.game.dispose();global.document.hidden=false;}
});

test('HTML player interaction key can be rebound without changing clicks or reserved controls',()=>{
  const packets=[];
  const h=gameHarness(false,({scene,colliders},emit)=>{
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  },undefined,undefined,undefined,engine.starter(),{interactionCode:'KeyQ'});
  try{
    h.start(engine.starter());
    packets.length=0;
    const beforeOldKey=packets.length;
    h.key('KeyE',true);
    assert.equal(packets.length,beforeOldKey,'the previous key is no longer bound');
    h.key('KeyE',false);
    h.key('KeyQ',true);
    assert.equal(packets.at(-1).interact,1,'the configured key sends one interaction pulse');
    const afterKeyDown=packets.length;
    h.key('KeyQ',true);
    assert.equal(packets.length,afterKeyDown,'a repeated keydown does not retrigger');
    h.key('KeyQ',false);
    h.key('KeyW',true);
    assert.deepEqual(packets.at(-1).keys,['KeyW'],'movement input is active before changing the binding');
    assert.equal(h.game.setInteractionCode('Digit4'),true);
    assert.deepEqual(packets.at(-1).keys,[],'rebinding clears held keys so gameplay cannot remain stuck');
    packets.length=0;
    h.key('Digit4',true);
    assert.equal(packets.at(-1).interact,2,'a changed binding is applied to the active runtime');
    h.key('Digit4',false);
    assert.equal(h.game.setInteractionCode('KeyW'),false,'movement keys cannot replace the interaction binding');
    h.canvasEvent('pointerdown',{button:0});
    assert.equal(packets.at(-1).interact,3,'clicks remain bound to the same interaction action');
  }finally{h.game.dispose();}
});

test('HTML player action bindings route jump, interaction and restart while preserving movement aliases',()=>{
  const packets=[];let restarts=0;
  const h=gameHarness(false,({scene,colliders},emit)=>{
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  },undefined,undefined,undefined,engine.starter(),{
    inputBindings:{jump:'KeyQ',interact:'Digit4',restart:'KeyT'},onRestart(){restarts++;}
  });
  try{
    h.start(engine.starter());packets.length=0;
    h.key('Space',true);
    assert.equal(packets.length,0,'the default jump key stops triggering after rebinding');
    h.key('KeyQ',true);
    assert.equal(packets.at(-1).jump,1,'the configured jump key increments the jump action');
    assert.deepEqual(packets.at(-1).keys,[],'jump bindings are not misreported as movement');
    const beforeRepeat=packets.length;
    h.key('KeyQ',true,{repeat:true});
    assert.equal(packets.at(-1).jump,1,'keyboard auto-repeat does not create extra jump actions');
    assert.equal(packets.length,beforeRepeat,'repeated jump keydown is ignored');
    h.key('KeyQ',false);

    h.key('Digit4',true);
    assert.equal(packets.at(-1).interact,1,'the configured interaction key sends one action');
    h.key('Digit4',false);
    h.key('ArrowUp',true);
    assert.ok(packets.at(-1).keys.includes('ArrowUp'),'arrow movement remains available');
    h.key('ArrowUp',false);
    h.key('KeyW',true);
    assert.ok(packets.at(-1).keys.includes('KeyW'),'WASD movement remains available');
    h.key('KeyW',false);

    h.key('KeyR',true);
    assert.equal(restarts,0,'the old restart key is no longer bound');
    h.key('KeyT',true);
    assert.equal(restarts,1,'the configured restart key reaches the game restart handler');
    assert.equal(h.game.setInputBindings({jump:'KeyW',interact:'KeyI',restart:'KeyT'}),false,'movement keys cannot be assigned');
    assert.equal(h.game.setInputBindings({jump:'KeyQ',interact:'KeyQ',restart:'KeyT'}),false,'duplicate action keys are rejected');

    h.key('KeyA',true);
    assert.ok(packets.at(-1).keys.includes('KeyA'));
    assert.equal(h.game.setInputBindings({jump:'KeyY',interact:'KeyI',restart:'KeyU'}),true);
    assert.deepEqual(packets.at(-1).keys,[],'changing bindings clears held movement keys');
  }finally{h.game.dispose();}
});

test('standard gamepad states share runtime movement and emit jump, interaction and restart only on button edges',()=>{
  const packets=[];let restarts=0;
  const h=gameHarness(false,({scene,colliders},emit)=>{
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  },undefined,undefined,undefined,engine.starter(),{onRestart(){restarts++;}});
  const neutral={left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false};
  try{
    h.start(engine.starter());packets.length=0;
    assert.equal(h.game.setGamepadInput({...neutral,right:true}),true);
    assert.ok(packets.at(-1).keys.includes('ArrowRight'),'the left stick maps into existing runtime movement');
    assert.equal(h.game.setGamepadInput({...neutral,jump:true}),true);
    assert.equal(packets.at(-1).jump,1,'a gamepad jump button sends one jump action');
    h.game.setGamepadInput({...neutral,jump:true});
    assert.equal(packets.at(-1).jump,1,'polling a held button does not create repeated jump actions');
    h.game.setGamepadInput({...neutral,jump:false,interact:true});
    assert.equal(packets.at(-1).interact,1,'the gamepad interaction button shares the cumulative action');
    h.game.setGamepadInput({...neutral,jump:false,interact:true});
    assert.equal(packets.at(-1).interact,1,'polling a held interaction does not retrigger');
    h.game.setGamepadInput({...neutral,interact:false,restart:true});
    assert.equal(restarts,1,'the standard Start button reaches the existing restart handler');
    h.game.setGamepadInput({...neutral,interact:false,restart:true});
    assert.equal(restarts,1,'a held Start button cannot restart every animation frame');

    h.key('KeyW',true);
    h.game.setGamepadInput({...neutral,right:true});
    assert.equal(h.game.setInputBindings({jump:'KeyQ',interact:'KeyI',restart:'KeyT'}),true);
    assert.ok(packets.at(-1).keys.includes('ArrowRight'),'changing keyboard bindings does not release an active gamepad direction');
    assert.ok(!packets.at(-1).keys.includes('KeyW'),'keyboard-held movement is still cleared on rebinding');
    h.blur();
    assert.deepEqual(packets.at(-1).keys,[],'window blur releases gamepad movement too');
    assert.equal(h.game.setGamepadInput({...neutral,unknown:true}),false,'extra input fields are rejected');
    assert.equal(h.game.setGamepadInput({right:true}),false,'incomplete gamepad input is rejected');
  }finally{h.game.dispose();}
});

test('gamepad restart retains held movement and a held Start button does not restart again',()=>{
  const packets=[];let runtimeStarts=0;
  const h=gameHarness(false,({scene,colliders},emit)=>{
    runtimeStarts++;
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  });
  const neutral={left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false};
  try{
    h.start(engine.starter());
    assert.equal(runtimeStarts,1);
    h.game.setGamepadInput({...neutral,right:true});
    h.game.setGamepadInput({...neutral,right:true,restart:true});
    assert.equal(runtimeStarts,2,'the first Start press restarts the current runtime');
    assert.deepEqual(packets.at(-1).keys,['ArrowRight'],'the held movement direction remains active after restart');
    h.game.setGamepadInput({...neutral,right:true,restart:true});
    assert.equal(runtimeStarts,2,'polling the held Start button does not restart a second time');
  }finally{h.game.dispose();}
});

test('restoring held gamepad state after a keyboard or button restart keeps movement without replaying actions',()=>{
  const packets=[];let runtimeStarts=0,restarts=0;
  const h=gameHarness(false,({scene,colliders},emit)=>{
    runtimeStarts++;
    const runtime=globalThis.VibeSimulation.create(scene,colliders);
    emit(runtime.snapshot());
    return {input(value){packets.push({...value,keys:[...value.keys]});runtime.input(value);},close(){runtime.dispose();}};
  },undefined,undefined,undefined,engine.starter(),{onRestart(){restarts++;}});
  const held={left:false,right:true,up:false,down:false,jump:true,interact:true,restart:false};
  const withStartHeld={...held,restart:true};
  try{
    h.start(engine.starter());
    h.game.setGamepadInput(held);
    assert.equal(restarts,0);
    assert.equal(packets.at(-1).jump,1);
    assert.equal(packets.at(-1).interact,1);
    h.game.setGamepadInput(withStartHeld);
    assert.equal(restarts,1);

    h.game.play();
    assert.equal(runtimeStarts,2,'a non-gamepad restart creates a fresh runtime');
    assert.equal(h.game.restoreGamepadInput(withStartHeld),true);
    assert.ok(packets.at(-1).keys.includes('ArrowRight'),'the still-held direction is synchronized into the new runtime');
    assert.equal(packets.at(-1).jump,0,'a held jump is not replayed after restart');
    assert.equal(packets.at(-1).interact,0,'a held interaction is not replayed after restart');
    h.game.setGamepadInput(withStartHeld);
    assert.equal(restarts,1,'a still-held Start button does not trigger another restart after synchronization');
    assert.equal(packets.at(-1).jump,0);
    assert.equal(packets.at(-1).interact,0);
  }finally{h.game.dispose();}
});

test('legacy collectible keeps live rotation preview until its drag is committed',()=>{
  const edits=[],scene=engine.starter('grove'),crystal=scene.objects.find(object=>object.type==='crystal');
  const h=gameHarness(false,undefined,undefined,undefined,edit=>edits.push(edit));
  try{
    h.game.setScene(scene);h.game.select(crystal.id);h.tick();
    const initialRotation=h.mesh(crystal.id).rotation.y;
    h.game.setTransformTool('rotate');
    const handle=h.transformHandle('rotate','y'),points=[...handle.getAttribute('d').matchAll(/[ML]([+-]?(?:\d+\.?\d*|\.\d+))\s+([+-]?(?:\d+\.?\d*|\.\d+))/g)].map(match=>[Number(match[1]),Number(match[2])]);
    assert.ok(points.length>24,'legacy scene has a visible Y rotation ring');
    const index=24,start=points[index],tangent=[points[index+1][0]-points[index-1][0],points[index+1][1]-points[index-1][1]],length=Math.hypot(...tangent);
    h.svgPointer('pointerdown',handle,{clientX:start[0],clientY:start[1]});
    h.svgPointer('pointermove',handle,{clientX:start[0]+tangent[0]/length*36,clientY:start[1]+tangent[1]/length*36});
    h.tick();
    assert.ok(Math.abs(h.mesh(crystal.id).rotation.y-initialRotation)>.05,'legacy spin does not overwrite the in-progress authored rotation preview');
    assert.equal(scene.version,1,'a live drag does not migrate the legacy scene before commit');
    h.svgPointer('pointerup',handle,{clientX:start[0]+tangent[0]/length*36,clientY:start[1]+tangent[1]/length*36});
    assert.equal(edits.length,1);
    assert.equal(edits[0].id,crystal.id);
  }finally{h.game.dispose();}
});

test('multi-selection translates, rotates, and scales around shared and active pivots',()=>{
  const edits=[],scene=engine.starter('grove'),first=scene.objects.find(object=>object.id==='crystal-1'),active=scene.objects.find(object=>object.id==='crystal-2');
  scene.version=4;active.rotation=[0,35,0];
  const h=gameHarness(false,undefined,undefined,undefined,edit=>edits.push(edit));
  const position=id=>h.mesh(id).position.clone();
  const pathPoints=node=>[...node.getAttribute('d').matchAll(/[ML]([+-]?(?:\d+\.?\d*|\.\d+))\s+([+-]?(?:\d+\.?\d*|\.\d+))/g)].map(match=>[Number(match[1]),Number(match[2])]);
  try{
    h.game.setScene(scene);h.tick();h.game.select([first.id,active.id]);h.tick();
    const firstBefore=position(first.id),activeBefore=position(active.id);
    h.game.setTransformTool('translate');
    let handle=h.transformHandle('translate','x'),x1=Number(handle.getAttribute('x1')),y1=Number(handle.getAttribute('y1'));
    let dx=Number(handle.getAttribute('data-axis-dx')),dy=Number(handle.getAttribute('data-axis-dy')),length=Math.hypot(dx,dy);
    h.svgPointer('pointerdown',handle,{clientX:x1,clientY:y1});
    h.svgPointer('pointermove',handle,{clientX:x1+dx/length*30,clientY:y1+dy/length*30});
    h.tick();
    const firstMoved=position(first.id),activeMoved=position(active.id);
    assert.ok(firstMoved.x>firstBefore.x&&activeMoved.x>activeBefore.x,'shared translation moves both selected objects along world X');
    assert.ok(Math.abs((firstMoved.x-firstBefore.x)-(activeMoved.x-activeBefore.x))<1e-6,'shared translation applies the same world delta to each object');
    h.svgPointer('pointerup',handle,{clientX:x1+dx/length*30,clientY:y1+dy/length*30});
    assert.equal(edits.at(-1).transforms.length,2,'one group drag commits all selected transforms together');

    h.game.setTransformPivot('active');h.game.setTransformTool('translate');
    handle=h.transformHandle('translate','x');
    const activeCenter=h.screen(activeBefore.toArray());
    assert.ok(Math.hypot(activeCenter[0]-Number(handle.getAttribute('x1')),activeCenter[1]-Number(handle.getAttribute('y1')))<1e-4,'active-pivot gizmo is centered on the active object');
    h.game.setTransformTool('rotate');handle=h.transformHandle('rotate','y');
    const points=pathPoints(handle),index=24,start=points[index],tangent=[points[index+1][0]-points[index-1][0],points[index+1][1]-points[index-1][1]],tangentLength=Math.hypot(...tangent);
    h.svgPointer('pointerdown',handle,{clientX:start[0],clientY:start[1]});
    h.svgPointer('pointermove',handle,{clientX:start[0]+tangent[0]/tangentLength*36,clientY:start[1]+tangent[1]/tangentLength*36});
    h.tick();
    assert.ok(position(active.id).distanceTo(activeBefore)<1e-6,'active pivot leaves the active object origin in place');
    assert.ok(position(first.id).distanceTo(firstBefore)>.1,'active pivot rotates the other selected object around it');
    h.svgPointer('pointerup',handle,{clientX:start[0]+tangent[0]/tangentLength*36,clientY:start[1]+tangent[1]/tangentLength*36});
    assert.equal(edits.at(-1).transforms.length,2,'group rotation is one undoable commit');

    h.game.setTransformTool('scale');
    handle=h.transformHandle('scale','x');x1=Number(handle.getAttribute('x1'));y1=Number(handle.getAttribute('y1'));
    dx=Number(handle.getAttribute('data-axis-dx'));dy=Number(handle.getAttribute('data-axis-dy'));length=Math.hypot(dx,dy);
    h.svgPointer('pointerdown',handle,{clientX:x1,clientY:y1});
    h.svgPointer('pointermove',handle,{clientX:x1+dx/length*30,clientY:y1+dy/length*30});
    h.tick();
    assert.ok(position(active.id).distanceTo(activeBefore)<1e-6,'active pivot keeps the active object at its origin while scaling');
    assert.ok(position(first.id).distanceTo(firstBefore)>.1,'group scaling moves the other object relative to the active pivot');
    h.svgPointer('pointerup',handle,{clientX:x1+dx/length*30,clientY:y1+dy/length*30});
    assert.equal(edits.at(-1).transforms.length,2,'group scale is one undoable commit');
  }finally{h.game.dispose();}
});

test('viewport selection forwards modifier keys for editor multi-selection',()=>{
  const picked=[],scene=engine.starter('grove'),h=gameHarness(false,undefined,undefined,(id,event)=>picked.push({id,ctrlKey:event.ctrlKey,metaKey:event.metaKey}));
  try{
    h.game.setScene(scene);h.tick();
    const crystal=scene.objects.find(object=>object.id==='crystal-1'),point=h.screen(h.mesh(crystal.id).position.clone().add(new three.Vector3(0,.5,0)).toArray());
    const click={pointerId:1,button:0,clientX:point[0],clientY:point[1],ctrlKey:true,metaKey:false};
    h.canvasEvent('pointerdown',click);h.canvasEvent('pointerup',click);
    assert.deepEqual(picked.at(-1),{id:crystal.id,ctrlKey:true,metaKey:false});
  }finally{h.game.dispose();}
});

test('multi-selection transforms a selected parent and child only once',()=>{
  const edits=[],scene=engine.starter('grove'),parent=scene.objects.find(object=>object.id==='rock-1'),child=scene.objects.find(object=>object.id==='crystal-1');
  scene.version=4;child.parentId=parent.id;child.x=1;child.y=1;child.z=.5;
  const h=gameHarness(false,undefined,undefined,undefined,edit=>edits.push(edit));
  try{
    h.game.setScene(scene);h.game.select([parent.id,child.id]);h.tick();
    const parentBefore=h.mesh(parent.id).position.clone(),childBefore=h.mesh(child.id).position.clone(),relativeBefore=childBefore.clone().sub(parentBefore);
    h.game.setTransformTool('translate');
    const handle=h.transformHandle('translate','x'),x=Number(handle.getAttribute('x1')),y=Number(handle.getAttribute('y1'));
    const dx=Number(handle.getAttribute('data-axis-dx')),dy=Number(handle.getAttribute('data-axis-dy')),length=Math.hypot(dx,dy),end={x:x+dx/length*30,y:y+dy/length*30};
    h.svgPointer('pointerdown',handle,{clientX:x,clientY:y});h.svgPointer('pointermove',handle,{clientX:end.x,clientY:end.y});h.tick();
    const parentMoved=h.mesh(parent.id).position.clone(),childMoved=h.mesh(child.id).position.clone();
    assert.ok(parentMoved.x>parentBefore.x&&childMoved.x>childBefore.x,'the selected parent carries its selected descendant');
    assert.ok(childMoved.clone().sub(parentMoved).distanceTo(relativeBefore)<1e-6,'the descendant is not transformed a second time');
    h.svgPointer('pointerup',handle,{clientX:end.x,clientY:end.y});
    assert.equal(edits.length,1);assert.equal(edits[0].transforms.length,1);assert.equal(edits[0].transforms[0].id,parent.id,'only the selected hierarchy root is authored');
  }finally{h.game.dispose();}
});

test('play viewport interpolates poses and sheared affine transforms at 30, 60, and 120 Hz',()=>{
  const originalNow=performance.now;
  let now=1000;
  performance.now=()=>now;
  try{
    for(const renderHz of [30,60,120]){
      let emit,base;
      const scene=engine.starter('physics');
      const parent=scene.objects.find(o=>o.type==='rock'),child=scene.objects.find(o=>o.type==='lamp');
      parent.rotation=[10,35,0];parent.scale3=[2,.7,1.4];
      child.parentId=parent.id;child.x=1;child.y=2;child.rotation=[0,0,45];child.scale3=[1,2,.5];
      const expectedShear=VibeTransforms.world(scene.objects).get(child.id);
      const shearedMatrix=(index)=>{
        const matrix=new three.Matrix4().fromArray(expectedShear),elements=matrix.elements;
        elements[4]+=index*.11;elements[8]-=index*.035;elements[12]+=index*.25;
        return matrix;
      };
      const expectedAffine=(previousValues,currentValues,alpha)=>{
        const previousMatrix=new three.Matrix4().fromArray(previousValues),currentMatrix=new three.Matrix4().fromArray(currentValues);
        if(alpha<=0)return previousMatrix;
        if(alpha>=1)return currentMatrix;
        const previousPosition=new three.Vector3(),currentPosition=new three.Vector3();
        const previousQuaternion=new three.Quaternion(),currentQuaternion=new three.Quaternion();
        const previousScale=new three.Vector3(),currentScale=new three.Vector3();
        previousMatrix.decompose(previousPosition,previousQuaternion,previousScale);
        currentMatrix.decompose(currentPosition,currentQuaternion,currentScale);
        previousQuaternion.normalize();currentQuaternion.normalize();
        const previousRotation=new three.Matrix4().makeRotationFromQuaternion(previousQuaternion).elements;
        const currentRotation=new three.Matrix4().makeRotationFromQuaternion(currentQuaternion).elements;
        const previousElements=previousMatrix.elements,currentElements=currentMatrix.elements;
        const basis=new Float64Array(9);
        for(let column=0;column<3;column++)for(let row=0;row<3;row++){
          let a=0,b=0;
          for(let axis=0;axis<3;axis++){
            a+=previousRotation[row*4+axis]*previousElements[column*4+axis];
            b+=currentRotation[row*4+axis]*currentElements[column*4+axis];
          }
          basis[column*3+row]=a+(b-a)*alpha;
        }
        const position=previousPosition.clone().lerp(currentPosition,alpha);
        const quaternion=previousQuaternion.clone().slerp(currentQuaternion,alpha);
        const rotation=new three.Matrix4().makeRotationFromQuaternion(quaternion).elements;
        const matrix=new three.Matrix4(),elements=matrix.elements;
        for(let column=0;column<3;column++)for(let row=0;row<3;row++){
          let value=0;
          for(let axis=0;axis<3;axis++)value+=rotation[axis*4+row]*basis[column*3+axis];
          elements[column*4+row]=value;
        }
        elements[3]=elements[7]=elements[11]=0;
        elements[12]=position.x;elements[13]=position.y;elements[14]=position.z;elements[15]=1;
        return matrix;
      };
      const connect=({scene:playScene,colliders},onFrame)=>{
        const runtime=VibeSimulation.create(playScene,colliders);base=runtime.snapshot();runtime.dispose();
        emit=onFrame;onFrame(base);
        return {input(){},close(){}};
      };
      const h=gameHarness(false,connect);
      try{
        h.start(scene);
        const actorID=scene.objects.find(o=>VibeComponents.objectHasRole(o,'controller')).id;
        const actor=h.mesh(actorID),initial=base.poses.find(pose=>pose.id===actorID);
        const baseMatrix=new three.Matrix4().fromArray(initial.matrix),basePosition=new three.Vector3(),baseQuaternion=new three.Quaternion(),baseScale=new three.Vector3();
        baseMatrix.decompose(basePosition,baseQuaternion,baseScale);
        const sample=(index)=>{
          const frame=structuredClone(base),pose=frame.poses.find(entry=>entry.id===actorID);
          const position=basePosition.clone().add(new three.Vector3(index,0,0));
          const quaternion=baseQuaternion.clone().multiply(new three.Quaternion().setFromAxisAngle(new three.Vector3(0,1,0),index*Math.PI/2));
          const scale=baseScale.clone().multiplyScalar(1+index*.2);
          pose.p=position.toArray();pose.q=quaternion.toArray();
          pose.matrix=new three.Matrix4().compose(position,quaternion,scale).toArray();
          frame.poses.find(entry=>entry.id===child.id).matrix=shearedMatrix(index).toArray();
          return frame;
        };
        const interval=1000/30,first=now+interval,steps=renderHz/30,phase=renderHz===30?.5:0;
        for(let sampleIndex=1;sampleIndex<=4;sampleIndex++){
          const receivedAt=first+(sampleIndex-1)*interval;
          now=receivedAt;emit(sample(sampleIndex));
          for(let substep=0;substep<steps;substep++){
            const alpha=phase+substep/steps;
            const timestamp=receivedAt+interval*alpha;now=timestamp;h.renderAt(timestamp);
            const expected=sampleIndex-1+alpha;
            assert.ok(Math.abs(actor.position.x-(basePosition.x+expected))<1e-6,
              renderHz+'Hz position at sample '+sampleIndex+'/'+substep+': '+actor.position.x+' vs '+(basePosition.x+expected));
            const expectedScale=baseScale.clone().multiplyScalar(1+expected*.2);
            assert.ok(actor.scale.distanceTo(expectedScale)<1e-6,
              renderHz+'Hz scale at sample '+sampleIndex+'/'+substep+': '+actor.scale.toArray()+' vs '+expectedScale.toArray());
            const forward=new three.Vector3(0,0,1).applyQuaternion(actor.quaternion);
            const expectedQuaternion=baseQuaternion.clone().multiply(new three.Quaternion().setFromAxisAngle(new three.Vector3(0,1,0),expected*Math.PI/2));
            const expectedForward=new three.Vector3(0,0,1).applyQuaternion(expectedQuaternion);
            assert.ok(forward.distanceTo(expectedForward)<1e-6,
              renderHz+'Hz rotation at sample '+sampleIndex+'/'+substep);
            const expectedPosition=basePosition.clone().add(new three.Vector3(expected,0,0));
            const expectedActorMatrix=new three.Matrix4().compose(expectedPosition,expectedQuaternion,expectedScale);
            expectedActorMatrix.elements.forEach((value,index)=>assert.ok(Math.abs(actor.matrix.elements[index]-value)<1e-8,
              renderHz+'Hz rendered pose matrix entry '+index+' at '+sampleIndex+'/'+substep+': '+actor.matrix.elements[index]+' vs '+value));
            const previousShear=shearedMatrix(sampleIndex-1),currentShear=shearedMatrix(sampleIndex);
            const expectedChildMatrix=expectedAffine(previousShear.elements,currentShear.elements,alpha).elements;
            expectedChildMatrix.forEach((value,index)=>assert.ok(Math.abs(h.mesh(child.id).matrix.elements[index]-value)<1e-8,
              renderHz+'Hz affine matrix entry '+index+' at '+sampleIndex+'/'+substep+': '+h.mesh(child.id).matrix.elements[index]+' vs '+value));
          }
        }
      }finally{h.game.dispose();}
    }
  }finally{performance.now=originalNow;}
});

test('logical entities have selectable viewport markers and can be focused',()=>{
  const scene=engine.starter('physics'),baseline=gameHarness();
  const object={id:'logical-sensor',type:'entity',name:'논리 센서',x:3,y:1,z:-2,scale:1,
    components:{trigger:{shape:'box',size:[1,1,1],offset:[0,0,0]}}};
  let ordinaryVertexCount;
  try{baseline.game.setScene(scene);ordinaryVertexCount=baseline.game.nativeFrame().vertices.length;}finally{baseline.game.dispose();}
  scene.objects.push(object);
  const picked=[],h=gameHarness(false,undefined,()=>{},id=>picked.push(id));
  try{
    h.game.setScene(scene);h.tick();h.world().updateMatrixWorld(true);
    const group=h.world().children.find(node=>node.isGroup),marker=group.children.find(node=>node.userData.editorLogicalEntityMarker&&node.userData.objectId===object.id);
    assert.ok(marker,'a renderless logical entity gets an editor-only viewport marker');
    assert.equal(marker.visible,true);
    assert.equal(h.game.nativeFrame().vertices.length,ordinaryVertexCount,'editor markers stay out of native scene snapshots');
    assert.match(h.ariaLabel(),/collider·trigger 핸들/);
    assert.match(h.ariaLabel(),/보라색 표시는 렌더 없는 논리 엔티티/);
    const point=h.screen(marker.getWorldPosition(new three.Vector3()).toArray());
    assert.equal(marker.material.depthTest,false,'the editor marker is drawn over foreground geometry');
    const blocker=h.mesh('player-1'),markerPosition=marker.getWorldPosition(new three.Vector3());
    const towardCamera=h.camera().position.clone().sub(markerPosition).normalize();
    blocker.geometry.dispose();blocker.geometry=new three.SphereGeometry(.3,16,12);
    blocker.matrixAutoUpdate=true;blocker.position.copy(markerPosition).addScaledVector(towardCamera,.55);blocker.quaternion.identity();blocker.scale.setScalar(1);blocker.updateMatrix();
    h.world().updateMatrixWorld(true);h.camera().updateMatrixWorld(true);
    const raycaster=new three.Raycaster(),ndc=new three.Vector2(2*point[0]/840-1,1-2*point[1]/520);
    raycaster.setFromCamera(ndc,h.camera());
    assert.equal(raycaster.intersectObjects([blocker,marker],false)[0].object,blocker,'foreground geometry is nearer on the marker ray');
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointerup',{clientX:point[0],clientY:point[1]});
    assert.equal(h.selected(),object.id);
    assert.deepEqual(picked,[object.id]);
    h.game.focus(object.id);
    const pivot=h.game.nativeFrame().pivot,position=h.mesh(object.id).position;
    assert.ok(Math.abs(pivot[0]-position.x)<1e-5&&Math.abs(pivot[2]-position.z)<1e-5);
    assert.ok(Math.abs(pivot[1]-(position.y+0.55*object.scale))<1e-5);
    h.game.play();assert.equal(marker.visible,false,'editor marker is hidden during play');
    h.game.stop();assert.equal(marker.visible,true,'stopping play restores the marker');
  }finally{h.game.dispose();}
});

test('arriving viewport shows the destination and visit before the worker posts its first frame', () => {
  const h=gameHarness(false, () => ({input(){}, close(){}}));
  try {
    const scene=engine.starter('frost');
    scene.rules={mode:'race',seconds:45};
    const gate=scene.objects.find(o=>o.type==='gate');
    const crystal=scene.objects.find(o=>o.type==='crystal');
    h.game.enterLevel(scene,{actorId:gate.id,visit:{hidden:[crystal.id],remaining:12.7}});
    h.tick();
    assert.deepEqual(h.mesh('player-1').position.toArray(),[gate.x,gate.y,gate.z]);
    assert.equal(h.mesh(crystal.id).visible,false);
    assert.equal(h.status().collected,1);
    assert.equal(h.status().remaining,13);
  } finally { h.game.dispose(); }
});

test('all starter worlds can be won by moving; timers, hazards, jump and model overrides survive restart', () => {
  const h = gameHarness();
  try {
    for (const theme of ['grove','dusk','frost']) {
      const scene = engine.starter(theme);
      h.start(scene);
      for (const crystal of scene.objects.filter(o => o.type === 'crystal')) h.walk(crystal.x, crystal.z);
      assert.equal(h.status().collected, scene.goal);
      const gate = scene.objects.find(o => o.type === 'gate');
      h.walk(gate.x,gate.z); assert.equal(h.status().mode, 'won');
      h.game.stop(); assert.equal(h.status().mode, 'edit'); assert.equal(h.status().collected, 0);
    }
    const scene = engine.starter();
    scene.objects = scene.objects.filter(o => ['player','gate','crystal'].includes(o.type));
    scene.objects[0].model = engine.importOBJ(concaveObj, '탐험가.obj');
    scene.objects[0].x = 0; scene.objects[0].z = 0;
    const gate = scene.objects.find(o => o.type === 'gate');
    gate.x = 4; gate.z = 0;
    scene.rules = {mode:'race', seconds:5};
    h.start(scene);
    assert.equal(h.mesh('player-1').geometry.attributes.position.count, scene.objects[0].model.vertices.length/3);
    assert.equal(h.mesh('player-1').geometry.index.count, scene.objects[0].model.indices.length);
    h.tick(305); assert.equal(h.status().mode, 'lost'); assert.equal(h.status().remaining, 0);
    h.key('KeyR', true); assert.equal(h.status().mode, 'play'); assert.equal(h.status().remaining, 5);
    h.start(scene); h.walk(4,0); assert.equal(h.status().mode, 'won');

    scene.rules.mode = 'survive';
    h.start(scene); h.tick(305); assert.equal(h.status().mode, 'won');
    scene.objects.push({id:'thorn',type:'hazard',name:'가시',x:3,y:0,z:0,scale:1});
    h.start(scene); h.tick(220); assert.equal(h.status().mode, 'lost'); assert.ok(h.status().remaining>0);
    h.start(scene);
    h.key('Space', true); h.tick(6); assert.ok(h.mesh('player-1').position.y > 0.2);
    h.game.stop(); assert.equal(h.mesh('player-1').position.y, 0);
    assert.equal(h.mesh('thorn').position.x, 3);
  } finally { h.game.dispose(); }
});

test('physics preview synchronizes mesh poses, native GPU geometry and restores the editable scene', () => {
  const scene = engine.starter('physics');
  assert.equal(scene.name,'물리 놀이터');
  assert.deepEqual(engine.validate(scene),scene);
  const h = gameHarness();
  try {
    h.start(scene);
    const crate = scene.objects.find(o => o.name === '낙하 상자');
    const initY = h.mesh(crate.id).position.y;
    const before = h.game.nativeFrame();
    assert.equal(before.matrix.length,16);
    assert.ok(before.vertices.length>=39 && before.vertices.length%39===0);
    assert.ok(before.vertices.every(Number.isFinite));
    h.tick(85);
    assert.ok(h.mesh(crate.id).position.y < initY-1.4);
    assert.notDeepEqual(h.game.nativeFrame().vertices,before.vertices);
    const entry = scene.objects.find(o => o.name === '밀어보는 상자');
    const spawned = h.mesh(entry.id).position.clone();
    h.walk(entry.x+.5,entry.z);
    assert.ok(h.mesh(entry.id).position.distanceTo(spawned) > .4);
    h.game.stop();
    assert.equal(h.mesh(crate.id).position.y,crate.y);
    assert.deepEqual(h.mesh(crate.id).quaternion.toArray(),[0,0,0,1]);
    h.start(scene);
    for (const crystal of scene.objects.filter(o => o.type === 'crystal')) h.walk(crystal.x,crystal.z);
    const gate = scene.objects.find(o => o.type === 'gate');
    h.walk(gate.x,gate.z);assert.equal(h.status().mode,'won');
    const invalid=structuredClone(scene);
    invalid.objects[0].body=entry.body;
    assert.throws(()=>engine.validate(invalid));
    invalid.objects[0].body=undefined; invalid.physics.gravity=-1;
    assert.throws(()=>engine.validate(invalid));
  } finally { h.game.dispose(); }
});

test('native preview frame v2 carries scalar PBR inputs, world normals and explicit unsupported-map limits', () => {
  const h=gameHarness();
  try{
    h.start(engine.starter());
    const mesh=h.mesh('player-1');
    mesh.geometry=new three.BufferGeometry();
    mesh.geometry.setAttribute('position',new three.Float32BufferAttribute([0,0,0,0,1,0,0,0,1],3));
    mesh.material=new three.MeshStandardMaterial({color:0x804020,roughness:0.37,metalness:0.62,side:three.DoubleSide});
    const frame=h.game.nativeFrame(),stride=13,materialColor=mesh.material.color;
    h.world().updateMatrixWorld(true);
    const positions=mesh.geometry.attributes.position;
    const faceA=new three.Vector3().fromBufferAttribute(positions,0).applyMatrix4(mesh.matrixWorld);
    const faceB=new three.Vector3().fromBufferAttribute(positions,1).applyMatrix4(mesh.matrixWorld);
    const faceC=new three.Vector3().fromBufferAttribute(positions,2).applyMatrix4(mesh.matrixWorld);
    const expectedNormal=faceB.sub(faceA).cross(faceC.sub(faceA)).normalize();
    assert.ok(Math.abs(expectedNormal.z)<0.99,'the world-space test triangle is not aligned with the default +Z normal');
    assert.equal(frame.header.length,33);
    assert.equal(frame.header[32],2,'the header identifies the fixed v2 vertex contract');
    assert.ok(Array.from(frame.header).every(Number.isFinite));
    assert.deepEqual(Array.from(frame.pivot),Array.from(frame.header.slice(16,19)));
    assert.ok(frame.vertices.length>0&&frame.vertices.length%stride===0);
    let found=false;
    for(let offset=0;offset<frame.vertices.length;offset+=stride){
      const vertex=frame.vertices;
      if(Math.abs(vertex[offset+3]-materialColor.r)<1e-5&&Math.abs(vertex[offset+4]-materialColor.g)<1e-5&&
         Math.abs(vertex[offset+5]-materialColor.b)<1e-5&&Math.abs(vertex[offset+9]-0.37)<1e-6&&Math.abs(vertex[offset+10]-0.62)<1e-6&&vertex[offset+11]===1){
        const normalLength=Math.hypot(vertex[offset+6],vertex[offset+7],vertex[offset+8]);
        assert.ok(normalLength>0.99&&normalLength<1.01,'missing source normals receive a world-space triangle normal');
        const actualNormal=new three.Vector3(vertex[offset+6],vertex[offset+7],vertex[offset+8]);
        assert.ok(actualNormal.distanceTo(expectedNormal)<1e-5,'the fallback uses the actual non-+Z world-space triangle normal');
        assert.ok(vertex[offset+12]>=0&&vertex[offset+12]<=1,'fog factor stays in the protocol range');
        found=true;break;
      }
    }
    assert.ok(found,'the native snapshot preserves the authored base color, roughness and metalness');
    const legacy=h.game.nativeFrame(1);
    assert.equal(legacy.header,null);
    assert.equal(legacy.previewProtocolVersion,1);
    assert.ok(legacy.vertices.length>0&&legacy.vertices.length%18===0,'older embedded viewers retain their six-float frame');
    assert.throws(()=>h.game.nativeFrame(3),/프레임 형식/);
    mesh.material.map=new three.Texture();mesh.material.transparent=true;
    const limited=h.game.nativeFrame();
    assert.equal(limited.unsupportedTextureMaps,true);
    assert.equal(limited.unsupportedAlpha,true);
  }finally{h.game.dispose();}
});

test('selected renderless collider and trigger gizmos match affine physics shapes', () => {
  const scene=engine.starter('physics');
  const parent=scene.objects.find(object=>object.type==='tree');
  parent.rotation=[21,-17,13];parent.scale3=[1.8,.65,1.25];
  const collider={kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[2,3,4],offset:[.3,.45,-.2],parts:[
    {shape:'sphere',size:[1.2,.8,1],offset:[1.1,-.4,.7],rotation:[19,37,-11]}
  ]};
  const trigger={shape:'capsule',size:[1,3,1],offset:[-.6,1.2,.35]};
  const object={id:'hidden-sensor',type:'entity',name:'숨은 센서',x:1.4,y:2.1,z:-.8,scale:1.1,rotation:[-12,24,9],scale3:[.8,1.25,.7],parentId:parent.id,
    components:{collider,trigger}};
  const meshModel=engine.importOBJ(concaveObj,'숨은 mesh.obj');
  const meshCollider={kind:'static',shape:'mesh',mass:1,friction:.5,bounce:0,size:[2.2,1.4,1.8],offset:[.2,.8,-.45]};
  const meshObject={id:'hidden-mesh',type:'entity',name:'숨은 메시',x:-1,y:.6,z:1.4,scale:.9,rotation:[18,-9,14],scale3:[1.1,.75,1.35],parentId:parent.id,model:meshModel,components:{collider:meshCollider}};
  const cylinderCollider={kind:'kinematic',shape:'cylinder',mass:1,friction:.5,bounce:0,size:[2,1,2],offset:[0,.5,0],parts:[
    {shape:'cylinder',size:[.8,.4,.8],offset:[1.1,0,.2],rotation:[19,37,-11]}
  ]};
  const cylinderObject={id:'hidden-cylinder',type:'entity',name:'숨은 원통',x:.4,y:1.1,z:-1.3,scale:1,rotation:[-8,14,6],scale3:[1.2,.8,.9],parentId:parent.id,
    components:{collider:cylinderCollider}};
  scene.objects.push(object,meshObject,cylinderObject);
  const checked=engine.validate(scene),h=gameHarness(),physicsWorld=new window.VibePhysics.World({gravity:9.81,extent:null});
  const close=(a,b,tolerance=1e-5)=>assert.ok(Math.abs(a-b)<=tolerance,`${a} differs from ${b}`);
  function previewVertices(group){
    h.world().updateMatrixWorld(true);
    const surface=group.children.find(node=>node.isMesh),position=surface.geometry.attributes.position;
    return Array.from({length:position.count},(_,index)=>new three.Vector3().fromBufferAttribute(position,index).applyMatrix4(surface.matrixWorld).toArray());
  }
  function physicsVertices(body,ordinal=0){
    const shape=body.shapes[ordinal],offset=body.shapeOffsets[ordinal];
    return shape.vertices.map(vertex=>[vertex.x+offset.x+body.position.x,vertex.y+offset.y+body.position.y,vertex.z+offset.z+body.position.z]);
  }
  function assertSamePointSet(actual,expected){
    const unique=points=>points.filter((point,index)=>points.findIndex(candidate=>Math.hypot(point[0]-candidate[0],point[1]-candidate[1],point[2]-candidate[2])<1e-6)===index);
    const preview=unique(actual),physics=unique(expected);
    assert.equal(preview.length,physics.length);
    for(const point of preview){
      const nearest=Math.min(...physics.map(candidate=>Math.hypot(point[0]-candidate[0],point[1]-candidate[1],point[2]-candidate[2])));
      assert.ok(nearest<2e-5,`preview vertex ${point} differs from physics by ${nearest}`);
    }
  }
  try{
    h.game.setScene(checked);
    h.tick();
    assert.equal(h.world().children.some(node=>node.name==='vibe-collider-gizmos'),false);
    const noGizmoVertices=h.game.nativeFrame().vertices.length;
    h.game.select(object.id);
    const gizmo=h.world().children.find(node=>node.name==='vibe-collider-gizmos');
    assert.ok(gizmo,'selecting a renderless actor shows its regions');
    assert.equal(gizmo.userData.shapeCount,3);
    assert.deepEqual(gizmo.children.map(node=>node.userData.gizmoShape),['collider:0','collider:1','trigger:2']);
    assert.ok(h.game.nativeFrame().vertices.length>noGizmoVertices,'native viewport snapshots include the selected region surfaces');
    const outlines=gizmo.children.flatMap(group=>group.children.filter(node=>node.isLineSegments));
    const expectedOutlineValues=outlines.reduce((sum,line)=>sum+line.geometry.attributes.position.count/2*18*13,0);
    outlines.forEach(line=>{line.visible=false;});
    const withoutFrame=h.game.nativeFrame(),outlineStart=withoutFrame.vertices.length;
    outlines.forEach(line=>{line.visible=true;});
    const withFrame=h.game.nativeFrame();
    assert.equal(withFrame.vertices.length-outlineStart,expectedOutlineValues,'native snapshots encode each outline edge as a three-sided 3D prism');
    const firstPrism=Array.from({length:18},(_,vertex)=>Array.from(withFrame.vertices.slice(outlineStart+vertex*13,outlineStart+vertex*13+3)));
    const edgeA=firstPrism[1].map((value,index)=>value-firstPrism[0][index]);
    const edgeB=firstPrism[2].map((value,index)=>value-firstPrism[0][index]);
    const normal=[edgeA[1]*edgeB[2]-edgeA[2]*edgeB[1],edgeA[2]*edgeB[0]-edgeA[0]*edgeB[2],edgeA[0]*edgeB[1]-edgeA[1]*edgeB[0]];
    const nonPlanarDistance=Math.max(...firstPrism.slice(3).map(point=>Math.abs(normal.reduce((sum,value,index)=>sum+value*(point[index]-firstPrism[0][index]),0))));
    assert.ok(nonPlanarDistance>1e-7,'native outline geometry has depth independent of the capture camera');
    const base=window.VibeTransforms.world(checked.objects).get(object.id);
    const center=window.VibeTransforms.point(base,collider.offset);
    const body=physicsWorld.prepareAffine(collider,{x:center[0],y:center[1],z:center[2]},
      {x:collider.size[0]/2,y:collider.size[1]/2,z:collider.size[2]/2},base);
    assertSamePointSet(previewVertices(gizmo.children[0]),physicsVertices(body,0));
    const sphere=gizmo.children[1].children.find(node=>node.isMesh),sphereCenter=gizmo.children[1].matrixWorld.elements.slice(12,15);
    close(sphere.geometry.boundingSphere.radius,body.shapes[1].radius);
    close(sphereCenter[0],body.position.x+body.shapeOffsets[1].x);
    close(sphereCenter[1],body.position.y+body.shapeOffsets[1].y);
    close(sphereCenter[2],body.position.z+body.shapeOffsets[1].z);
    const triggerCenter=window.VibeTransforms.point(base,trigger.offset);
    const triggerBody=physicsWorld.prepareAffine({...trigger,kind:'static',mass:1,friction:.5,bounce:0},
      {x:triggerCenter[0],y:triggerCenter[1],z:triggerCenter[2]},
      {x:trigger.size[0]/2,y:trigger.size[1]/2,z:trigger.size[2]/2},base);
    assertSamePointSet(previewVertices(gizmo.children[2]),physicsVertices(triggerBody));
    h.game.select(meshObject.id);
    const meshGizmo=h.world().children.find(node=>node.name==='vibe-collider-gizmos');
    assert.equal(meshGizmo.userData.shapeCount,1);
    const meshBase=window.VibeTransforms.world(checked.objects).get(meshObject.id),meshCenter=window.VibeTransforms.point(meshBase,meshCollider.offset);
    const meshBody=physicsWorld.prepareAffine({...meshCollider,mesh:meshModel},{x:meshCenter[0],y:meshCenter[1],z:meshCenter[2]},
      {x:meshCollider.size[0]/2,y:meshCollider.size[1]/2,z:meshCollider.size[2]/2},meshBase);
    const meshShape=meshBody.shapes[0],meshOffset=meshBody.shapeOffsets[0];
    const meshPhysicsVertices=Array.from({length:meshShape.vertices.length/3},(_,index)=>[
      meshShape.vertices[index*3]+meshOffset.x+meshBody.position.x,
      meshShape.vertices[index*3+1]+meshOffset.y+meshBody.position.y,
      meshShape.vertices[index*3+2]+meshOffset.z+meshBody.position.z
    ]);
    assertSamePointSet(previewVertices(meshGizmo.children[0]),meshPhysicsVertices);
    h.game.select(cylinderObject.id);
    const cylinderGizmo=h.world().children.find(node=>node.name==='vibe-collider-gizmos');
    assert.equal(cylinderGizmo.userData.shapeCount,2,'primary and compound cylinder colliders appear in the selected gizmo');
    const cylinderBase=window.VibeTransforms.world(checked.objects).get(cylinderObject.id),cylinderCenter=window.VibeTransforms.point(cylinderBase,cylinderCollider.offset);
    const cylinderBody=physicsWorld.prepareAffine(cylinderCollider,{x:cylinderCenter[0],y:cylinderCenter[1],z:cylinderCenter[2]},
      {x:cylinderCollider.size[0]/2,y:cylinderCollider.size[1]/2,z:cylinderCollider.size[2]/2},cylinderBase);
    const previewCylinderPoints=(group,height)=>{
      const surface=group.children.find(node=>node.isMesh);
      return [-height/2,height/2].map(y=>new three.Vector3(0,y,0).applyMatrix4(surface.matrixWorld).toArray());
    };
    assertSamePointSet(previewVertices(cylinderGizmo.children[0]),[...physicsVertices(cylinderBody,0),...previewCylinderPoints(cylinderGizmo.children[0],cylinderCollider.size[1])]);
    assertSamePointSet(previewVertices(cylinderGizmo.children[1]),[...physicsVertices(cylinderBody,1),...previewCylinderPoints(cylinderGizmo.children[1],.4)]);
    h.game.select(object.id);h.game.play();
    assert.equal(h.world().children.some(node=>node.name==='vibe-collider-gizmos'),false,'region gizmos are hidden during play');
    h.game.stop();
    assert.equal(h.world().children.some(node=>node.name==='vibe-collider-gizmos'),true,'stopping play restores the selected region gizmo');
    h.game.select(null);
    assert.equal(h.world().children.some(node=>node.name==='vibe-collider-gizmos'),false,'clearing selection removes the overlay');
  }finally{physicsWorld.dispose();h.game.dispose();}
});

test('renderless collider handles preview drags, commit once, and cancel without a commit',()=>{
  const edits=[],h=gameHarness(false,undefined,edit=>edits.push(edit));
  const scene=engine.starter('physics'),object={id:'editable-sensor',type:'entity',name:'편집 센서',x:0,y:1,z:0,scale:1,
    components:{collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[2,2,2],offset:[0,0,0],parts:[
      {shape:'capsule',size:[1,3,1],offset:[3,0,0],rotation:[0,0,0]},
      {shape:'cylinder',size:[.8,1,.8],offset:[-3,0,0],rotation:[0,0,0]}
    ]},trigger:{shape:'sphere',size:[1.4,1.8,1.4],offset:[0,4,0]}}};
  scene.objects.push(object);
  try{
    h.game.setScene(scene);h.game.select(object.id);h.tick();
    const handleGroup=()=>h.world().children.find(node=>node.name==='vibe-collider-edit-handles');
    const targets=()=>handleGroup().userData.targets;
    const withHandles=h.game.nativeFrame().vertices.length;handleGroup().visible=false;
    assert.equal(h.game.nativeFrame().vertices.length,withHandles,'editing handles stay out of native viewport snapshots');handleGroup().visible=true;
    const center=targets().find(target=>target.userData.editHandle.kind==='offset'&&target.userData.editHandle.role==='collider');
    h.world().updateMatrixWorld(true);
    let point=h.screen(center.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+32,clientY:point[1]+8});
    assert.ok(h.world().children.find(node=>node.name==='vibe-collider-gizmos'),'offset drag keeps the preview visible');
    h.pointer('pointerup',{clientX:point[0]+32,clientY:point[1]+8});
    assert.equal(edits.length,1);assert.equal(edits[0].field,'offset');assert.equal(edits[0].role,'collider');
    assert.ok(edits[0].value.some(value=>Math.abs(value)>1e-4),'the center handle changes a local offset');

    const sizeHandle=targets().find(target=>target.userData.editHandle.kind==='size'&&target.userData.editHandle.axis===0);
    const handle=sizeHandle.userData.editHandle,origin=h.screen(handle.center),end=h.screen(handle.center.map((value,index)=>value+handle.basis[index]));
    const dx=end[0]-origin[0],dy=end[1]-origin[1],length=Math.hypot(dx,dy),start=h.screen(sizeHandle.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:start[0],clientY:start[1]});
    h.pointer('pointermove',{clientX:start[0]+dx/length*24,clientY:start[1]+dy/length*24});
    h.pointer('pointerup',{clientX:start[0]+dx/length*24,clientY:start[1]+dy/length*24});
    assert.equal(edits.length,2);assert.equal(edits[1].field,'size');assert.ok(edits[1].value[0]>2);

    const partCenter=targets().find(target=>target.userData.editHandle.kind==='offset'&&target.userData.editHandle.partIndex===0);
    h.world().updateMatrixWorld(true);point=h.screen(partCenter.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+20,clientY:point[1]+4});
    h.pointer('pointerup',{clientX:point[0]+20,clientY:point[1]+4});
    assert.equal(edits.length,3);assert.equal(edits[2].partIndex,0);assert.equal(edits[2].field,'offset');

    const capsuleRadius=targets().find(target=>target.userData.editHandle.kind==='size'&&target.userData.editHandle.partIndex===0&&target.userData.editHandle.axis===0);
    const capsule=capsuleRadius.userData.editHandle,capsuleOrigin=h.screen(capsule.center),capsuleEnd=h.screen(capsule.center.map((value,index)=>value+capsule.basis[index]));
    const capsuleDx=capsuleEnd[0]-capsuleOrigin[0],capsuleDy=capsuleEnd[1]-capsuleOrigin[1],capsuleLength=Math.hypot(capsuleDx,capsuleDy);
    h.world().updateMatrixWorld(true);point=h.screen(capsuleRadius.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+capsuleDx/capsuleLength*1200,clientY:point[1]+capsuleDy/capsuleLength*1200});
    h.pointer('pointerup',{clientX:point[0]+capsuleDx/capsuleLength*1200,clientY:point[1]+capsuleDy/capsuleLength*1200});
    assert.equal(edits.length,4);assert.equal(edits[3].partIndex,0);assert.equal(edits[3].value[0],3);assert.equal(edits[3].value[0],edits[3].value[2]);

    const cylinderRadius=targets().find(target=>target.userData.editHandle.kind==='size'&&target.userData.editHandle.partIndex===1&&target.userData.editHandle.axis===0);
    const cylinder=cylinderRadius.userData.editHandle,cylinderOrigin=h.screen(cylinder.center),cylinderEnd=h.screen(cylinder.center.map((value,index)=>value+cylinder.basis[index]));
    const cylinderDx=cylinderEnd[0]-cylinderOrigin[0],cylinderDy=cylinderEnd[1]-cylinderOrigin[1],cylinderLength=Math.hypot(cylinderDx,cylinderDy);
    h.world().updateMatrixWorld(true);point=h.screen(cylinderRadius.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+cylinderDx/cylinderLength*24,clientY:point[1]+cylinderDy/cylinderLength*24});
    h.pointer('pointerup',{clientX:point[0]+cylinderDx/cylinderLength*24,clientY:point[1]+cylinderDy/cylinderLength*24});
    assert.equal(edits.length,5);assert.equal(edits[4].partIndex,1);assert.ok(edits[4].value[0]>.8);assert.equal(edits[4].value[0],edits[4].value[2]);

    const sphereSize=targets().find(target=>target.userData.editHandle.kind==='size'&&target.userData.editHandle.role==='trigger');
    const sphere=sphereSize.userData.editHandle,sphereOrigin=h.screen(sphere.center),sphereEnd=h.screen(sphere.center.map((value,index)=>value+sphere.basis[index]));
    const sphereDx=sphereEnd[0]-sphereOrigin[0],sphereDy=sphereEnd[1]-sphereOrigin[1],sphereLength=Math.hypot(sphereDx,sphereDy);
    h.world().updateMatrixWorld(true);point=h.screen(sphereSize.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+sphereDx/sphereLength*24,clientY:point[1]+sphereDy/sphereLength*24});
    h.pointer('pointerup',{clientX:point[0]+sphereDx/sphereLength*24,clientY:point[1]+sphereDy/sphereLength*24});
    assert.equal(edits.length,6);assert.equal(edits[5].role,'trigger');assert.ok(edits[5].value.every(value=>value>1.4));
    assert.ok(Math.abs((edits[5].value[0]-1.4)-(edits[5].value[1]-1.8))<1e-6,'sphere dimensions move together from their authored values');

    const cancelHandle=targets().find(target=>target.userData.editHandle.kind==='offset'&&target.userData.editHandle.role==='collider');
    h.world().updateMatrixWorld(true);point=h.screen(cancelHandle.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:point[0],clientY:point[1]});
    h.pointer('pointermove',{clientX:point[0]+24,clientY:point[1]});
    h.pointer('pointercancel');
    assert.equal(edits.length,6,'cancel restores the authored shape and records no edit');
  }finally{h.game.dispose();}
});

test('coincident collider and trigger handles stay independently targetable',()=>{
  const edits=[],h=gameHarness(false,undefined,edit=>edits.push(edit)),scene=engine.starter('physics');
  const object={id:'coincident-regions',type:'entity',name:'겹친 영역',x:0,y:1,z:0,scale:1,components:{
    collider:{kind:'static',shape:'box',mass:1,friction:.5,bounce:0,size:[1,1,1],offset:[0,0,0]},
    trigger:{shape:'box',size:[1,1,1],offset:[0,0,0]}
  }};
  scene.objects.push(object);
  try{
    h.game.setScene(scene);h.game.select(object.id);h.tick();h.world().updateMatrixWorld(true);
    const targets=h.world().children.find(node=>node.name==='vibe-collider-edit-handles').userData.targets;
    for(const kind of ['offset','size']){
      const collider=targets.find(target=>target.userData.editHandle.kind===kind&&target.userData.editHandle.role==='collider'&&target.userData.editHandle.axis!==1);
      const trigger=targets.find(target=>target.userData.editHandle.kind===kind&&target.userData.editHandle.role==='trigger'&&target.userData.editHandle.axis!==1);
      const a=h.screen(collider.getWorldPosition(new three.Vector3()).toArray()),b=h.screen(trigger.getWorldPosition(new three.Vector3()).toArray());
      assert.ok(Math.hypot(a[0]-b[0],a[1]-b[1])>16,kind+' handles have separate hit targets');
    }
    const trigger=targets.find(target=>target.userData.editHandle.kind==='size'&&target.userData.editHandle.role==='trigger'&&target.userData.editHandle.axis===0);
    const edit=trigger.userData.editHandle,origin=h.screen(edit.center),end=h.screen(edit.center.map((value,index)=>value+edit.basis[index]));
    const dx=end[0]-origin[0],dy=end[1]-origin[1],length=Math.hypot(dx,dy),start=h.screen(trigger.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:start[0],clientY:start[1]});
    h.pointer('pointermove',{clientX:start[0]+dx/length*20,clientY:start[1]+dy/length*20});
    h.pointer('pointerup',{clientX:start[0]+dx/length*20,clientY:start[1]+dy/length*20});
    assert.equal(edits.length,1);assert.equal(edits[0].role,'trigger');assert.equal(edits[0].field,'size');
  }finally{h.game.dispose();}
});

test('sphere size handle clamps one shared radius delta at both component bounds',()=>{
  const edits=[],h=gameHarness(false,undefined,edit=>edits.push(edit)),scene=engine.starter('physics');
  const object={id:'bounded-sphere',type:'entity',name:'경계 구',x:0,y:1,z:0,scale:1,
    components:{trigger:{shape:'sphere',size:[20,1,1],offset:[0,0,0]}}};
  scene.objects.push(object);
  function drag(distance){
    h.world().updateMatrixWorld(true);
    const target=h.world().children.find(node=>node.name==='vibe-collider-edit-handles').userData.targets
      .find(item=>item.userData.editHandle.kind==='size');
    const edit=target.userData.editHandle,origin=h.screen(edit.center),end=h.screen(edit.center.map((value,index)=>value+edit.basis[index]));
    const dx=end[0]-origin[0],dy=end[1]-origin[1],length=Math.hypot(dx,dy),start=h.screen(target.getWorldPosition(new three.Vector3()).toArray());
    h.pointer('pointerdown',{clientX:start[0],clientY:start[1]});
    h.pointer('pointermove',{clientX:start[0]+dx/length*distance,clientY:start[1]+dy/length*distance});
    h.pointer('pointerup',{clientX:start[0]+dx/length*distance,clientY:start[1]+dy/length*distance});
  }
  try{
    h.game.setScene(scene);h.game.select(object.id);h.tick();
    drag(100);
    assert.equal(edits.length,0,'growing a sphere already at its maximum is a no-op');
    drag(-100);
    assert.equal(edits.length,1);
    assert.ok(edits[0].value.every(value=>value>=.05&&value<=20));
    assert.ok(edits[0].value[0]<20);
    assert.ok(Math.abs((20-edits[0].value[0])-(1-edits[0].value[1]))<1e-6,'the effective radius changes by one shared delta');
  }finally{h.game.dispose();}
});

test('native preview rejects a complete draw list over its budget before returning partial geometry', () => {
  const h = gameHarness();
  try {
    h.start(engine.starter());
    const geom = h.mesh('player-1').geometry;
    const original = geom.index;
    geom.setIndex(new three.BufferAttribute(new Uint32Array(600003),1));
    assert.throws(() => h.game.nativeFrame(), /200,000/);
    geom.setIndex(original);
    assert.ok(h.game.nativeFrame().vertices.length>0);
  } finally { h.game.dispose(); }
});

test('blocking WebGL keeps scene editing, native snapshots and physical simulation available', () => {
  const h=gameHarness(true);
  try {
    const scene=engine.starter('physics');
    h.start(scene);
    assert.equal(h.game.graphicsInfo().unavailable,true);
    const first=h.game.nativeFrame();
    h.tick(60);
    assert.notDeepEqual(h.game.nativeFrame().vertices,first.vertices);
    h.game.stop();
    h.game.focus('tree-1');
    const pivot=h.game.nativeFrame().pivot;
    const tree=scene.objects.find(o=>o.id==='tree-1');
    assert.ok(Math.abs(pivot[0]-tree.x)<1e-5 && Math.abs(pivot[2]-tree.z)<1e-5);
  } finally { h.game.dispose(); }
});

test('WebGL context loss clears held play input and reports restoration', () => {
  const inputs=[];
  const h=gameHarness(false,()=>({input:value=>inputs.push(structuredClone(value)),close(){}}));
  try {
    h.start(engine.starter());
    h.key('KeyW',true);
    assert.deepEqual(inputs.at(-1).keys,['KeyW']);

    const lost=h.canvasEvent('webglcontextlost');
    assert.equal(lost.defaultPrevented,true);
    assert.deepEqual(inputs.at(-1).keys,[]);
    assert.equal(h.status().mode,'play');
    assert.equal(h.status().message,'그래픽 연결을 복구하는 중입니다.');

    h.canvasEvent('webglcontextrestored');
    assert.equal(h.status().mode,'play');
    assert.equal(h.status().message,'그래픽 연결을 복구했습니다.');
  } finally { h.game.dispose(); }
});

test('stopping a stalled runtime restores the scene and ignores late frames from an old run', () => {
  const runs=[];
  const connect=(_, emit, fail) => {
    const run={emit,fail,closed:false,inputs:[]};
    runs.push(run);
    return {input:s=>run.inputs.push(s), close:()=>{run.closed=true;}};
  };
  const h=gameHarness(false,connect);
  const scene=engine.starter();
  const x=scene.objects[0].x;
  const snapshot={status:{mode:'play',collected:0,remaining:null,message:'playing'},hidden:[],
    poses:[{id:'player-1',p:[x+2,0,3],q:[0,0,0,1]}]};
  try {
    h.start(scene);
    h.key('KeyD',true); h.tick(90);
    assert.equal(h.mesh('player-1').position.x, x);
    assert.deepEqual(runs[0].inputs.at(-1).keys,['KeyD']);
    runs[0].emit(snapshot);
    assert.equal(h.mesh('player-1').position.x,x+2);
    h.game.stop();
    assert.ok(runs[0].closed);
    assert.equal(h.mesh('player-1').position.x,x);
    h.game.play();
    runs[0].emit(snapshot); runs[0].fail(new Error('late failure'));
    assert.equal(h.status().mode,'play');
    assert.equal(h.mesh('player-1').position.x,x);
    runs[1].fail(new Error('엔진 응답 시간 초과'));
    assert.equal(h.status().mode,'edit');
    assert.match(h.status().message,/응답 시간 초과/);
    assert.ok(runs[1].closed);
    h.game.play();
    assert.equal(runs.length,3);
  } finally { h.game.dispose(); }
});

test('browser and native preview retain authored shear through play and stop',()=>{
  const h=gameHarness();
  try {
    const scene=engine.starter();scene.version=4;
    const parent=scene.objects.find(o=>o.type==='rock'), child=scene.objects.find(o=>o.type==='lamp');
    parent.rotation=[10,35,0];parent.scale3=[2,.7,1.4];
    child.parentId=parent.id;child.x=1;child.y=2;child.z=0;child.rotation=[0,0,45];child.scale3=[1,2,.5];
    const expected=VibeTransforms.world(scene.objects).get(child.id);
    h.game.setScene(scene);h.tick();
    expected.forEach((n,i)=>assert.ok(Math.abs(h.mesh(child.id).matrix.elements[i]-n)<1e-9));
    h.start(scene);h.tick(12);
    expected.forEach((n,i)=>assert.ok(Math.abs(h.mesh(child.id).matrix.elements[i]-n)<1e-9));
    h.game.stop();h.tick();
    expected.forEach((n,i)=>assert.ok(Math.abs(h.mesh(child.id).matrix.elements[i]-n)<1e-9));
  } finally {h.game.dispose();}
});

test('browser custom controller renders component meshes and restores visibility in both directions',()=>{
  const h=gameHarness();
  try {
    const scene={version:5,name:'컴포넌트',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
      {id:'hero',type:'entity',name:'조작자',x:0,y:0,z:0,scale:1,components:{render:{shape:'player'},controller:{speed:4,jump:7.35}}},
      {id:'box',type:'entity',name:'상자',x:4,y:0,z:0,scale:1,components:{render:{shape:'box'}}}],logic:{version:1,variables:[],rules:[
        {id:'hide',name:'숨기기',event:{type:'start'},conditions:[],actions:[{type:'visible',target:'box',enabled:false}],once:true},
        {id:'show',name:'보이기',event:{type:'timer',seconds:.15},conditions:[],actions:[{type:'visible',target:'box',enabled:true}],once:true}]}};
    h.start(scene);assert.equal(h.mesh('box').visible,false);assert.equal(h.status().remaining,null);assert.equal(h.status().gameMode,'custom');
    h.tick(15);assert.equal(h.mesh('box').visible,true);h.game.stop();h.tick();assert.equal(h.mesh('box').visible,true);
  }finally {h.game.dispose();}
});

test('format 28 authored lights attach to entity transforms and expose the native-preview boundary',()=>{
  const scene={version:12,name:'조명',theme:'grove',goal:0,speed:4,rules:{mode:'custom',seconds:60},objects:[
    {id:'sun',type:'entity',name:'방향광',x:0,y:2,z:0,scale:1,components:{light:{kind:'directional',color:'#fff3d6',intensity:2,distance:0,angle:.65,penumbra:.2,decay:2,castShadow:false,shadowResolution:512}}},
    {id:'bulb',type:'entity',name:'점광',x:1,y:1,z:0,scale:1,components:{light:{kind:'point',color:'#ff8080',intensity:4,distance:8,angle:.65,penumbra:.2,decay:2,castShadow:false,shadowResolution:512}}},
    {id:'spot',type:'entity',name:'스폿광',x:0,y:2,z:1,scale:1,rotation:[0,0,30],components:{light:{kind:'spot',color:'#80a0ff',intensity:3,distance:.05,angle:.4,penumbra:.3,decay:2,castShadow:true,shadowResolution:1024}}}
  ]};
  const h=gameHarness();
  try{
    assert.equal(h.game.setScene(scene),undefined);
    h.tick();
    const attached=id=>{let found;h.mesh(id).traverse(node=>{if(node.userData.authoredLight)found=node;});return found;};
    const directional=attached('sun'),point=attached('bulb'),spot=attached('spot');
    assert.equal(directional?.isDirectionalLight,true);
    assert.equal(point?.isPointLight,true);assert.equal(point.distance,8);
    assert.equal(spot?.isSpotLight,true);assert.equal(spot.angle,.4);assert.equal(spot.castShadow,true);
    assert.equal(spot.shadow.camera.far,.05);assert.ok(spot.shadow.camera.near>0&&spot.shadow.camera.near<.01,'short authored shadow ranges keep the near light range inside a valid frustum');
    assert.equal(spot.shadow.mapSize.x,1024);assert.equal(spot.target.parent,h.mesh('spot'),'spot direction follows the authored entity rotation');
    assert.equal(h.game.nativeFrame().unsupportedAuthoredLights,true,'native preview reports that its static lighting frame omits authored sources');
  }finally{h.game.dispose();}
});

test('HTML player camera presets switch projection, follow the actor and preserve fixed framing',()=>{
  const h=gameHarness(false,undefined,undefined,undefined,undefined,engine.starter(),{playerCameraSettings:true});
  try{
    h.start(engine.starter());
    assert.equal(h.camera().isOrthographicCamera,true,'the default third-person game view retains the existing orthographic look');
    assert.equal(h.game.setCameraMode('unsupported'),false,'unknown camera modes are rejected');
    assert.equal(h.game.setCameraMode('topDown'),true);
    h.tick(32);
    assert.equal(h.camera().isOrthographicCamera,true);
    assert.ok(h.camera().getWorldDirection(new three.Vector3()).y<-.95,'top-down mode points almost vertically at the actor');
    assert.equal(h.game.setCameraMode('firstPerson'),true);
    h.tick(32);
    assert.equal(h.camera().isPerspectiveCamera,true,'first-person mode uses perspective projection');
    const actor=h.mesh('player-1');
    assert.ok(h.camera().position.distanceTo(actor.position)<1.6,'first-person camera stays at the actor eye position');
    assert.ok(h.camera().getWorldDirection(new three.Vector3()).dot(actor.getWorldDirection(new three.Vector3()))>.98,'first-person view follows actor facing');
    assert.equal(h.game.setCameraMode('fixed'),true);
    h.tick(32);
    const fixedPosition=h.camera().position.clone();
    h.walk(2,0);h.tick(3);
    assert.ok(h.camera().position.distanceTo(fixedPosition)<1e-5,'fixed mode leaves the camera at its level framing while the actor moves');
    h.game.stop();h.game.play();h.tick(2);
    assert.equal(h.camera().isOrthographicCamera,true,'stopping and starting restores the selected mode without keeping the old first-person camera');
    assert.ok(h.camera().position.distanceTo(fixedPosition)<1e-5,'restart keeps the selected fixed framing');
    h.game.setCameraMode('firstPerson');h.tick(32);
    h.game.enterLevel(engine.starter('frost'));h.tick(32);
    assert.equal(h.camera().isPerspectiveCamera,true,'the selected camera mode carries into the next level');
    for(const [mode,perspective,topDown] of [['follow',false,false],['topDown',false,true],['fixed',false,false],['firstPerson',true,false]]){
      assert.equal(h.game.setCameraMode(mode),true);
      h.tick(32);
      const next=engine.starter('frost');
      if(mode==='fixed')for(const object of next.objects){object.x+=50;object.z-=40;}
      h.game.enterLevel(next);h.tick(32);
      assert.equal(!!h.camera().isPerspectiveCamera,perspective,mode+' projection survives a level transition');
      if(topDown)assert.ok(h.camera().getWorldDirection(new three.Vector3()).y<-.95,'top-down direction is rebuilt for the destination level');
      if(mode==='fixed'){
        const actor=h.mesh('player-1').position.clone().project(h.camera());
        assert.ok(Math.abs(actor.x)<1&&Math.abs(actor.y)<1&&actor.z>-1&&actor.z<1,'fixed framing is recomputed for destination-level bounds');
      }
    }
  }finally{h.game.dispose();}
});

test('standalone HTML camera modes keep their view policy when a controller respawns',()=>{
  const spawn=engine.starter(),original=spawn.objects.find(object=>object.type==='player');
  spawn.version=12;
  spawn.logic={version:15,variables:[],signals:[],functions:[],stateMachines:[],rules:[
    {id:'leave-spawn',name:'이동',event:{type:'timer',seconds:.1},conditions:[],actions:[{type:'move',target:{kind:'actor',actor:original.id},value:[4,0,0]}],once:true},
    {id:'return-spawn',name:'복귀',event:{type:'timer',seconds:.5},conditions:[],actions:[{type:'respawn',target:{kind:'actor',actor:original.id}}],once:true}
  ]};
  const modes=['follow','firstPerson','topDown','fixed'];
  for(const mode of modes){
    const h=gameHarness(false,undefined,undefined,undefined,undefined,spawn,{playerCameraSettings:true,authoring:{projectVersion:17,componentTypes:[]}});
    try{
      h.start(spawn);assert.equal(h.game.setCameraMode(mode),true);h.tick(26);
      const actor=h.mesh(original.id),moved=actor.position.clone();
      assert.ok(Math.abs(moved.x-original.x)>1,'test moved the controller before respawn: '+mode);
      const fixedBefore=mode==='fixed'?h.camera().position.clone():null;
      h.tick(28);
      assert.ok(actor.position.distanceTo(new three.Vector3(original.x,original.y,original.z))<.1,'runtime restored controller pose: '+mode);
      assert.equal(!!h.camera().isPerspectiveCamera,mode==='firstPerson',mode+' projection is retained after respawn');
      if(mode==='firstPerson')assert.ok(h.camera().position.distanceTo(actor.position)<1.6,'first-person camera returns to the respawned controller');
      if(mode==='topDown')assert.ok(h.camera().getWorldDirection(new three.Vector3()).y<-.95,'top-down orientation is retained after respawn');
      if(mode==='fixed'){
        assert.ok(h.camera().position.distanceTo(fixedBefore)<1e-5,'fixed framing does not follow a respawn');
        const projected=actor.position.clone().project(h.camera());
        assert.ok(Math.abs(projected.x)<1&&Math.abs(projected.y)<1&&projected.z>-1&&projected.z<1,'respawned controller remains inside the fixed view');
      }
      if(mode==='follow'||mode==='topDown'){
        const projected=actor.position.clone().project(h.camera());
        assert.ok(Math.abs(projected.x)<.5&&Math.abs(projected.y)<.5,'tracking view recenters on the respawned controller: '+mode+' '+projected.toArray());
      }
    }finally{h.game.dispose();}
  }
});

test('third-person camera pulls in before a wall blocks its view of the actor',()=>{
  const scene=engine.starter();scene.objects=scene.objects.filter(object=>['player','gate'].includes(object.type));scene.goal=0;
  const h=gameHarness(false,undefined,undefined,undefined,undefined,scene,{playerCameraSettings:true});
  try{
    h.start(scene);h.tick(4);
    const actor=h.mesh('player-1'),focus=new three.Vector3(actor.position.x*.78,.60+actor.position.y*.34,actor.position.z*.78);
    const rayDirection=h.camera().position.clone().sub(focus).normalize();
    const wall=new three.Mesh(new three.BoxGeometry(10,10,.5),new three.MeshBasicMaterial({color:0xffffff}));
    wall.position.copy(focus).addScaledVector(rayDirection,5);wall.lookAt(focus);
    const content=h.world().children.find(node=>node.isGroup);content.add(wall);content.updateMatrixWorld(true);
    const before=h.camera().position.distanceTo(focus);
    h.tick(6);
    const after=h.camera().position.distanceTo(focus);
    assert.ok(after<before-1,'camera collision shortens the follow distance instead of leaving the wall between camera and actor');
  }finally{h.game.dispose();}
});

test('fixed HTML camera frames levels translated away from world origin',()=>{
  const scene=engine.starter();
  for(const object of scene.objects){object.x+=50;object.z-=40;}
  const h=gameHarness(false,undefined,undefined,undefined,undefined,scene,{playerCameraSettings:true});
  try{
    h.game.setCameraMode('fixed');h.start(scene);h.tick(3);
    const actor=h.mesh('player-1'),projected=actor.position.clone().project(h.camera());
    assert.ok(Math.abs(projected.x)<1&&Math.abs(projected.y)<1&&projected.z>-1&&projected.z<1,
      'the fixed view is calculated from level bounds so an offset player stays inside the viewport: '+projected.toArray().join(','));
  }finally{h.game.dispose();}
});

test('fixed HTML camera fits wide, deep and elevated level geometry in the viewport',()=>{
  const scene=engine.starter();
  for(const object of scene.objects){object.x*=3;object.z*=2.5;}
  const distant=scene.objects.find(object=>object.type==='rock');
  distant.x+=18;distant.y+=8;distant.z-=14;
  const tall=scene.objects.find(object=>object.type==='tree');
  tall.scale=4;tall.scale3=[1,20,1];
  const h=gameHarness(false,undefined,undefined,undefined,undefined,scene,{playerCameraSettings:true});
  try{
    h.game.setCameraMode('fixed');h.start(scene);h.tick(3);
    for(const object of scene.objects){
      const mesh=h.mesh(object.id);
      if(!mesh?.geometry)continue;
      mesh.geometry.computeBoundingBox();mesh.updateWorldMatrix(true,false);
      const box=mesh.geometry.boundingBox;
      for(const x of [box.min.x,box.max.x])for(const y of [box.min.y,box.max.y])for(const z of [box.min.z,box.max.z]){
        const projected=new three.Vector3(x,y,z).applyMatrix4(mesh.matrixWorld).project(h.camera());
        assert.ok(Math.abs(projected.x)<1&&Math.abs(projected.y)<1&&projected.z>-1&&projected.z<1,
          'fixed framing contains every rendered bounds corner for '+object.id+': '+projected.toArray().join(','));
      }
    }
  }finally{h.game.dispose();}
});
