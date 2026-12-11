const test=require('node:test');
const assert=require('node:assert/strict');

global.window={};
require('../web/player-controls.js');
const controls=window.VibePlayerControls;

function element(){
  const handlers=new Map(),attributes=new Map();
  return {
    textContent:'',open:false,
    addEventListener(name,handler){handlers.set(name,handler);},
    setAttribute(name,value){attributes.set(name,String(value));},
    getAttribute(name){return attributes.get(name);},
    showModal(){this.open=true;},
    close(){this.open=false;handlers.get('close')?.();},
    click(){handlers.get('click')?.();}
  };
}

class MapStorage{
  constructor(){this.values=new Map();}
  getItem(key){return this.values.get(key)||null;}
  setItem(key,value){this.values.set(key,String(value));}
}

function harness(storage=new MapStorage()){
  const ids=['input-dialog','bind-jump','jump-key','bind-interact','interact-key','bind-restart','restart-key',
    'input-settings-status','reset-input','input-settings','close-input-settings','jump-hint','interaction-hint','restart-hint'];
  const elements=Object.fromEntries(ids.map(id=>[id,element()]));
  const document={getElementById(id){return elements[id]||null;}};
  const listeners=new Map();
  const win={
    addEventListener(name,handler,capture){listeners.set(name,{handler,capture});},
    removeEventListener(name,handler,capture){if(listeners.get(name)?.handler===handler&&listeners.get(name)?.capture===capture)listeners.delete(name);},
    dispatch(name,event){listeners.get(name)?.handler(event);}
  };
  return {elements,win,settings:controls.create('game.html:quest',{document,window:win,storage}),storage};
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
  mounted.dispose();

  const deniedWindow={addEventListener(){},removeEventListener(){},get localStorage(){throw new Error('security policy');}};
  const denied=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:deniedWindow});
  assert.deepEqual(denied.bindings,controls.DEFAULT_BINDINGS,'a browser that blocks localStorage retains default controls');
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
