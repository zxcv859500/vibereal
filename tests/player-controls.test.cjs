const test=require('node:test');
const assert=require('node:assert/strict');

global.window={};
require('../web/player-controls.js');
const controls=window.VibePlayerControls;

function element(){
  const handlers=new Map(),attributes=new Map();
  return {
    textContent:'',value:'',open:false,checked:false,disabled:false,
    addEventListener(name,handler){handlers.set(name,handler);},
    setAttribute(name,value){attributes.set(name,String(value));},
    getAttribute(name){return attributes.get(name);},
    showModal(){this.open=true;},
    close(){this.open=false;handlers.get('close')?.();},
    click(){handlers.get('click')?.();},
    dispatch(name,event={}){handlers.get(name)?.({...event,currentTarget:event.currentTarget||this,target:event.target||this});}
  };
}

class MapStorage{
  constructor(){this.values=new Map();}
  getItem(key){return this.values.get(key)||null;}
  setItem(key,value){this.values.set(key,String(value));}
}

function harness(storage=new MapStorage(),navigator={getGamepads(){return [];}}){
  const ids=['input-dialog','bind-jump','jump-key','bind-interact','interact-key','bind-restart','restart-key',
    'input-settings-status','reset-input','input-settings','close-input-settings','jump-hint','interaction-hint','restart-hint','player-camera-mode','reset-camera-mode','camera-mode-status',
    'gamepad-hint','gamepad-vibration','gamepad-vibration-status','gamepad-deadzone','gamepad-deadzone-value'];
  const elements=Object.fromEntries(ids.map(id=>[id,element()]));
  const documentListeners=new Map();
  const document={hidden:false,getElementById(id){return elements[id]||null;},
    addEventListener(name,handler){documentListeners.set(name,handler);},
    removeEventListener(name,handler){if(documentListeners.get(name)===handler)documentListeners.delete(name);},
    dispatch(name,event){documentListeners.get(name)?.(event);}};
  const listeners=new Map();
  const win={
    addEventListener(name,handler,capture){listeners.set(name,{handler,capture});},
    removeEventListener(name,handler,capture){if(listeners.get(name)?.handler===handler&&listeners.get(name)?.capture===capture)listeners.delete(name);},
    dispatch(name,event){listeners.get(name)?.handler(event);},
    requestAnimationFrame(){return 1;},cancelAnimationFrame(){}
  };
  return {elements,win,document,settings:controls.create('game.html:quest',{document,window:win,storage,navigator}),storage};
}

function keyEvent(code,extra={}){
  return {code,repeat:false,prevented:false,stopped:false,preventDefault(){this.prevented=true;},stopPropagation(){this.stopped=true;},stopImmediatePropagation(){this.stopped=true;},...extra};
}

test('standalone player key settings rebind, persist and keep every action unique per exported game',()=>{
  const h=harness(),changed=[];
  assert.deepEqual(h.settings.bindings,{jump:'Space',interact:'KeyE',restart:'KeyR'});
  const mounted=h.settings.mount(value=>changed.push(value));
  assert.equal(h.elements['jump-key'].textContent,'Space');
  assert.equal(h.elements['interact-key'].textContent,'E');
  assert.equal(h.elements['restart-key'].textContent,'R');
  assert.equal(h.elements['jump-hint'].textContent,'Space');
  assert.equal(h.elements['restart-hint'].textContent,'R');
  h.elements['input-settings'].click();
  assert.equal(h.elements['input-dialog'].open,true);

  h.elements['bind-jump'].click();
  h.win.dispatch('keydown',keyEvent('Escape'));
  assert.equal(mounted.bindings.jump,'Space','Escape cancels key capture without changing the binding');
  h.elements['bind-jump'].click();
  const movement=keyEvent('KeyW');
  h.win.dispatch('keydown',movement);
  assert.equal(movement.prevented,true,'capture prevents gameplay from seeing a rejected movement key');
  assert.match(h.elements['input-settings-status'].textContent,/WASD/);
  h.win.dispatch('keydown',keyEvent('KeyQ'));
  assert.equal(mounted.bindings.jump,'KeyQ');
  assert.equal(h.elements['jump-hint'].textContent,'Q','the gameplay hint follows the selected jump key');

  h.elements['bind-interact'].click();
  h.win.dispatch('keydown',keyEvent('KeyQ'));
  assert.equal(mounted.bindings.interact,'KeyE','a key already assigned to jump is rejected');
  assert.match(h.elements['input-settings-status'].textContent,/점프/);
  h.win.dispatch('keydown',keyEvent('KeyI'));
  assert.equal(mounted.bindings.interact,'KeyI');
  assert.equal(h.elements['interaction-hint'].textContent,'I 또는 화면 클릭 상호작용');

  h.elements['bind-restart'].click();
  h.win.dispatch('keydown',keyEvent('KeyI'));
  assert.equal(mounted.bindings.restart,'KeyR');
  assert.match(h.elements['input-settings-status'].textContent,/상호작용/);
  h.win.dispatch('keydown',keyEvent('Digit4'));
  assert.equal(mounted.bindings.restart,'Digit4');
  assert.equal(h.elements['restart-hint'].textContent,'4','the gameplay hint follows the selected restart key');
  assert.equal(h.storage.getItem(h.settings.storageKey),JSON.stringify({jump:'KeyQ',interact:'KeyI',restart:'Digit4'}));
  assert.deepEqual(changed,[
    {jump:'KeyQ',interact:'KeyE',restart:'KeyR'},
    {jump:'KeyQ',interact:'KeyI',restart:'KeyR'},
    {jump:'KeyQ',interact:'KeyI',restart:'Digit4'}
  ]);

  const reopened=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage});
  assert.deepEqual(reopened.bindings,{jump:'KeyQ',interact:'KeyI',restart:'Digit4'},'preferences are restored on a later open');
  assert.deepEqual(controls.create('game.html:other',{document:{getElementById(){return null;}},window:h.win,storage:h.storage}).bindings,
    controls.DEFAULT_BINDINGS,'different exported games keep separate preferences');
  mounted.dispose();
});

test('legacy interaction preference migrates and reset restores all defaults',()=>{
  const h=harness();
  h.storage.setItem(h.settings.legacyStorageKey,'KeyF');
  const migrated=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage});
  assert.deepEqual(migrated.bindings,{jump:'Space',interact:'KeyF',restart:'KeyR'});

  const mounted=h.settings.mount(value=>{});
  h.elements['bind-jump'].click();
  h.win.dispatch('keydown',keyEvent('KeyQ'));
  h.elements['reset-input'].click();
  assert.deepEqual(mounted.bindings,controls.DEFAULT_BINDINGS);
  assert.equal(h.elements['interaction-hint'].textContent,'E 또는 화면 클릭 상호작용');
  mounted.dispose();
});

test('storage failures keep valid key settings for the current session',()=>{
  const brokenStorage={getItem(){throw new Error('blocked');},setItem(){throw new Error('blocked');}};
  const h=harness(brokenStorage),changed=[];
  const mounted=h.settings.mount(value=>changed.push(value));
  assert.match(h.elements['input-settings-status'].textContent,/현재 탭에서만/);
  h.elements['bind-jump'].click();
  h.win.dispatch('keydown',keyEvent('KeyF'));
  assert.deepEqual(mounted.bindings,{jump:'KeyF',interact:'KeyE',restart:'KeyR'});
  assert.deepEqual(changed,[{jump:'KeyF',interact:'KeyE',restart:'KeyR'}]);
  assert.match(h.elements['input-settings-status'].textContent,/현재 탭에서만/);
  h.elements['gamepad-deadzone'].dispatch('input',{currentTarget:{value:'30'}});
  assert.equal(mounted.gamepadDeadzone,0.3,'a blocked store still applies the selected deadzone for this page');
  assert.match(h.elements['input-settings-status'].textContent,/현재 탭에서만/);
  mounted.dispose();

  const deniedWindow={addEventListener(){},removeEventListener(){},get localStorage(){throw new Error('security policy');}};
  const denied=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:deniedWindow});
  assert.deepEqual(denied.bindings,controls.DEFAULT_BINDINGS,'a browser that blocks localStorage retains default controls');
});

test('HTML player camera mode applies immediately and persists independently for each game',()=>{
  const h=harness(),changed=[];
  assert.equal(h.settings.cameraMode,'follow');
  const authored=controls.create('game.html:authored',{document:h.document,window:h.win,storage:new MapStorage(),defaultCameraMode:'topDown'});
  assert.equal(authored.cameraMode,'topDown','the project default is used when the player has no saved preference');
  const invalidDefault=controls.create('game.html:invalid-default',{document:h.document,window:h.win,storage:new MapStorage(),defaultCameraMode:'orbit'});
  assert.equal(invalidDefault.cameraMode,'follow','invalid authored defaults fall back safely');
  const mounted=h.settings.mount(()=>{},()=>{},value=>changed.push(value));
  const select=h.elements['player-camera-mode'];
  assert.equal(select.value,'follow');
  select.value='firstPerson';select.dispatch('change');
  assert.equal(mounted.cameraMode,'firstPerson');
  assert.equal(h.storage.getItem(h.settings.cameraModeStorageKey),'firstPerson');
  select.value='fixed';select.dispatch('change');
  assert.deepEqual(changed,['firstPerson','fixed']);
  const reopened=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage});
  assert.equal(reopened.cameraMode,'fixed','the selected mode is restored for the same exported game');
  assert.equal(controls.create('game.html:other',{document:{getElementById(){return null;}},window:h.win,storage:h.storage}).cameraMode,'follow',
    'camera preferences are isolated by game identity');
  h.elements['reset-camera-mode'].click();
  assert.equal(mounted.cameraMode,'follow','player can clear a personal choice back to the project default');
  assert.equal(h.storage.getItem(h.settings.cameraModeStorageKey),'follow');
  select.value='unknown';select.dispatch('change');
  assert.equal(mounted.cameraMode,'follow','invalid modes are ignored without changing the current mode');
  mounted.dispose();
});

test('key validation reserves movement, rejects duplicates and labels the default jump key',()=>{
  for(const code of ['KeyW','KeyA','KeyS','KeyD','ArrowUp','Enter','Escape','F1'])assert.equal(controls.validBindableCode(code),false,code);
  for(const code of ['KeyE','KeyQ','KeyR','Digit0','Digit9'])assert.equal(controls.validBindableCode(code),true,code);
  assert.equal(controls.validInteractionCode('KeyR'),false,'legacy interaction-only binding keeps its prior contract');
  assert.equal(controls.validBindings({jump:'KeyQ',interact:'KeyQ',restart:'KeyR'}),false);
  assert.equal(controls.validBindings({jump:'Space',interact:'KeyE',restart:'KeyR'}),true);
  assert.equal(controls.labelFor('Digit6'),'6');
  assert.equal(controls.labelFor('Space'),'Space');
});

function standardPad(id='Xbox Wireless Controller'){
  const buttons=Array.from({length:17},()=>({pressed:false,value:0}));
  const effects=[];
  return {id,index:0,mapping:'standard',connected:true,axes:[0,0],buttons,effects,
    vibrationActuator:{type:'dual-rumble',playEffect(type,parameters){effects.push({type,parameters});return Promise.resolve('complete');}}};
}

test('standard gamepad connects, maps movement/actions, updates device hints, vibrates only when enabled and releases on disconnect',()=>{
  let pads=[];
  const h=harness(new MapStorage(),{getGamepads(){return pads;}}),received=[];
  const mounted=h.settings.mount(()=>{},value=>received.push(value));
  assert.match(h.elements['gamepad-hint'].textContent,/게임패드 미연결/);
  assert.equal(h.elements['gamepad-vibration'].disabled,false,'the supported browser allows a future pad preference');

  const pad=standardPad();pads=[pad];
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.match(h.elements['gamepad-hint'].textContent,/A 점프 · X 상호작용 · Menu 재시작/);
  assert.match(h.elements['gamepad-vibration-status'].textContent,/꺼져/);
  h.elements['gamepad-vibration'].dispatch('change',{currentTarget:{checked:true}});
  assert.equal(h.storage.getItem(h.settings.vibrationStorageKey),'true');

  pad.axes[0]=0.7;pad.axes[1]=-0.6;
  pad.buttons[0]={pressed:true,value:1};
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.deepEqual(received.at(-1),{left:false,right:true,up:true,down:false,jump:true,interact:false,restart:false});
  assert.equal(pad.effects.length,1,'a rising jump action requests one short dual-rumble pulse');
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.equal(pad.effects.length,1,'holding a button does not repeat vibration');
  pad.buttons[0]={pressed:false,value:0};pad.buttons[2]={pressed:true,value:0.8};
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.equal(pad.effects.length,2,'the next interaction press can pulse the actuator');

  pad.connected=false;pads=[];
  h.win.dispatch('gamepaddisconnected',{gamepad:pad});
  assert.deepEqual(received.at(-1),{left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false});
  assert.match(h.elements['gamepad-hint'].textContent,/게임패드 미연결/);
  const reopened=harness(h.storage,{getGamepads(){return [];}});
  const restored=controls.create('game.html:quest',{document:reopened.document,window:reopened.win,storage:h.storage,navigator:{getGamepads(){return [];}}});
  const restoredMount=restored.mount();
  assert.equal(reopened.elements['gamepad-vibration'].checked,true,'the per-game haptic preference survives reopening');
  restoredMount.dispose();
  mounted.dispose();
});

test('gamepad gameplay input pauses in the settings UI context and held actions stay blocked after closing',()=>{
  const pad=standardPad();let pads=[pad];
  const h=harness(new MapStorage(),{getGamepads(){return pads;}}),received=[];
  const mounted=h.settings.mount(()=>{},value=>received.push(value));
  pad.axes[0]=0.8;
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.equal(received.at(-1).right,true,'gameplay movement is active before opening settings');
  h.elements['gamepad-vibration'].dispatch('change',{currentTarget:{checked:true}});

  h.elements['input-settings'].click();
  assert.equal(h.elements['input-dialog'].open,true);
  assert.equal(received.at(-1).right,false,'opening settings releases gameplay movement');
  pad.buttons[0]={pressed:true,value:1};pad.buttons[2]={pressed:true,value:1};pad.buttons[9]={pressed:true,value:1};
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.equal(received.at(-1).jump,false,'jump is ignored while settings are open');
  assert.equal(received.at(-1).interact,false,'interaction is ignored while settings are open');
  assert.equal(received.at(-1).restart,false,'restart is ignored while settings are open');
  assert.equal(pad.effects.length,0,'actions in the UI context do not vibrate');

  h.elements['close-input-settings'].click();
  assert.equal(h.elements['input-dialog'].open,false);
  assert.equal(received.at(-1).right,true,'movement resumes when gameplay context returns');
  assert.equal(received.at(-1).jump,false,'held jump does not replay after closing settings');
  assert.equal(received.at(-1).interact,false,'held interaction does not replay after closing settings');
  assert.equal(received.at(-1).restart,false,'held restart does not replay after closing settings');
  assert.equal(pad.effects.length,0,'blocked held actions do not vibrate');

  pad.buttons[0]={pressed:false,value:0};pad.buttons[2]={pressed:false,value:0};pad.buttons[9]={pressed:false,value:0};
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  pad.buttons[0]={pressed:true,value:1};
  h.win.dispatch('gamepadconnected',{gamepad:pad});
  assert.equal(received.at(-1).jump,true,'releasing and pressing again restores gameplay actions');
  assert.equal(pad.effects.length,1,'vibration resumes only for gameplay input');
  mounted.dispose();
});

test('gamepad labels follow common controller layouts and unsupported mappings are reported without input',()=>{
  assert.deepEqual(controls.gamepadLabels('Sony DualSense Wireless Controller'),{jump:'×',interact:'□',restart:'Options'});
  assert.deepEqual(controls.gamepadLabels('Nintendo Switch Pro Controller'),{jump:'B',interact:'Y',restart:'+'});
  assert.deepEqual(controls.gamepadLabels('Generic USB Gamepad'),{jump:'아래쪽 버튼',interact:'왼쪽 버튼',restart:'Start'});

  let pads=[{id:'Unknown device',index:1,mapping:'',connected:true,axes:[1,0],buttons:[]}];
  const h=harness(new MapStorage(),{getGamepads(){return pads;}}),inputs=[],statuses=[];
  const controller=controls.createGamepadController({navigator:{getGamepads(){return pads;}},window:h.win,document:h.document,
    onInput:value=>inputs.push(value),onStatus:value=>statuses.push(value)});
  controller.start();
  assert.match(statuses.at(-1).message,/표준 버튼 배열/);
  assert.equal(statuses.at(-1).usable,false);
  assert.equal(inputs.length,0,'unsupported mappings do not synthesize controls');
  pads=[];controller.refresh();
  assert.match(statuses.at(-1).message,/게임패드 미연결/);
  controller.dispose();
});

test('gamepad API absence is reported and persisted vibration preference reloads',()=>{
  const storage=new MapStorage(),h=harness(storage,{});
  const mounted=h.settings.mount();
  assert.match(h.elements['gamepad-hint'].textContent,/게임패드 API를 지원하지 않습니다/);
  assert.equal(h.elements['gamepad-vibration'].disabled,true);
  assert.equal(h.elements['gamepad-deadzone'].disabled,true);
  mounted.dispose();

  const restored=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage,navigator:{getGamepads(){return [];}}});
  assert.equal(storage.getItem(restored.vibrationStorageKey),null,'default-off does not need a stored override');
  assert.equal(controls.create('game.html:other',{document:{getElementById(){return null;}},window:h.win,storage,navigator:{getGamepads(){return [];}}}).vibrationStorageKey===restored.vibrationStorageKey,false,
    'each exported game keeps a separate vibration preference');
});

test('returning from a hidden tab cannot replay a held gamepad action',()=>{
  const pad=standardPad(),h=harness(new MapStorage(),{getGamepads(){return [pad];}}),received=[];
  const controller=controls.createGamepadController({navigator:{getGamepads(){return [pad];}},window:h.win,document:h.document,
    onInput:value=>received.push(value)});
  controller.start();
  pad.axes[0]=0.8;controller.refresh();
  assert.equal(received.at(-1).right,true,'the controller is active before the page is hidden');
  pad.axes[0]=0;
  pad.buttons[9]={pressed:true,value:1};
  h.document.hidden=true;
  h.document.dispatch('visibilitychange');
  assert.equal(received.at(-1).restart,false,'hiding the page releases all held gamepad input');
  h.document.hidden=false;
  h.document.dispatch('visibilitychange');
  assert.notEqual(received.at(-1).restart,true,'a held restart button is ignored on return');
  pad.buttons[9]={pressed:false,value:0};
  controller.refresh();
  pad.buttons[9]={pressed:true,value:1};
  controller.refresh();
  assert.equal(received.at(-1).restart,true,'releasing and pressing again restores the action');
  controller.dispose();
});

test('device hints recognize common USB vendor identifiers',()=>{
  assert.deepEqual(controls.gamepadLabels('Wireless Controller (STANDARD GAMEPAD Vendor: 054c Product: 09cc)'),
    {jump:'×',interact:'□',restart:'Options'});
  assert.deepEqual(controls.gamepadLabels('Pro Controller (STANDARD GAMEPAD Vendor: 057e Product: 2009)'),
    {jump:'B',interact:'Y',restart:'+'});
  assert.deepEqual(controls.gamepadLabels('USB Gamepad (STANDARD GAMEPAD Vendor: 045e Product: 028e)'),
    {jump:'A',interact:'X',restart:'Menu'});
});

test('gamepad stick deadzone validates, persists per game and changes the live movement threshold',()=>{
  assert.equal(controls.DEFAULT_GAMEPAD_DEADZONE,0.25);
  for(const value of [0.05,0.1,0.25,0.5])assert.equal(controls.validGamepadDeadzone(value),true,String(value));
  for(const value of [0,0.049,0.501,NaN,Infinity])assert.equal(controls.validGamepadDeadzone(value),false,String(value));

  const pad=standardPad();pad.axes[0]=0.3;
  const h=harness(new MapStorage(),{getGamepads(){return [pad];}}),received=[];
  const mounted=h.settings.mount(()=>{},value=>received.push(value));
  assert.equal(mounted.gamepadDeadzone,0.25);
  assert.equal(h.elements['gamepad-deadzone'].value,'25');
  assert.equal(h.elements['gamepad-deadzone-value'].textContent,'25%');
  assert.equal(received.at(-1).right,true,'the default threshold accepts an axis above 0.25');

  h.elements['input-settings'].click();
  assert.equal(received.at(-1).right,false,'the settings dialog suspends gameplay input while adjusting sensitivity');
  h.elements['gamepad-deadzone'].dispatch('input',{currentTarget:{value:'35'}});
  assert.equal(mounted.gamepadDeadzone,0.35);
  assert.equal(h.elements['gamepad-deadzone-value'].textContent,'35%');
  assert.equal(h.storage.getItem(h.settings.gamepadDeadzoneStorageKey),'35');
  h.elements['close-input-settings'].click();
  assert.equal(received.at(-1).right,false,'raising the deadzone filters a 0.3 axis value on return to gameplay');

  h.elements['input-settings'].click();
  h.elements['gamepad-deadzone'].dispatch('input',{currentTarget:{value:'20'}});
  h.elements['close-input-settings'].click();
  assert.equal(received.at(-1).right,true,'lowering the deadzone accepts the held axis again after closing settings');

  const reopened=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage});
  assert.equal(reopened.gamepadDeadzone,0.2,'the preference is restored for the same exported game');
  assert.equal(controls.create('game.html:other',{document:{getElementById(){return null;}},window:h.win,storage:h.storage}).gamepadDeadzone,0.25,
    'a different exported game retains the default threshold');
  h.storage.setItem(reopened.gamepadDeadzoneStorageKey,'13');
  assert.equal(controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage}).gamepadDeadzone,0.25,
    'corrupt or out-of-step stored values fall back to the default');
  assert.deepEqual(controls.gamepadInputFor(pad,0.5).right,false,'the selected deadzone is used by direct input mapping');
  assert.deepEqual(controls.gamepadInputFor(pad,0.01).right,true,'invalid thresholds fall back to the safe default');
  mounted.dispose();
});
