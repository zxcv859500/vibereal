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

function harness(storage=new MapStorage()){
  const ids=['input-dialog','bind-interact','interact-key','input-settings-status','reset-interact','input-settings','close-input-settings','interaction-hint'];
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

class MapStorage{
  constructor(){this.values=new Map();}
  getItem(key){return this.values.get(key)||null;}
  setItem(key,value){this.values.set(key,String(value));}
}

function keyEvent(code,extra={}){
  return {code,repeat:false,prevented:false,stopped:false,preventDefault(){this.prevented=true;},stopPropagation(){this.stopped=true;},stopImmediatePropagation(){this.stopped=true;},...extra};
}

test('player input settings rebind and persist an allowed interaction key per exported game',()=>{
  const h=harness(),changed=[];
  assert.equal(h.settings.interactionCode,'KeyE');
  const mounted=h.settings.mount(code=>changed.push(code));
  assert.equal(h.elements['interact-key'].textContent,'E');
  h.elements['input-settings'].click();
  assert.equal(h.elements['input-dialog'].open,true);
  h.elements['bind-interact'].click();
  h.win.dispatch('keydown',keyEvent('Escape'));
  assert.equal(h.elements['interact-key'].textContent,'E','Escape cancels key capture without changing the binding');
  h.elements['bind-interact'].click();
  const reserved=keyEvent('KeyW');
  h.win.dispatch('keydown',reserved);
  assert.equal(reserved.prevented,true,'capture prevents gameplay from seeing a rejected binding key');
  assert.match(h.elements['input-settings-status'].textContent,/WASD/);
  const selected=keyEvent('KeyQ');
  h.win.dispatch('keydown',selected);
  assert.equal(selected.stopped,true);
  assert.equal(mounted.interactionCode,'KeyQ');
  assert.deepEqual(changed,['KeyQ']);
  assert.equal(h.elements['interact-key'].textContent,'Q');
  assert.equal(h.elements['interaction-hint'].textContent,'Q 또는 화면 클릭 상호작용');
  assert.equal(h.storage.getItem(h.settings.storageKey),'KeyQ');

  const reopened=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:h.win,storage:h.storage});
  assert.equal(reopened.interactionCode,'KeyQ','the browser preference is restored on a later open');
  assert.equal(controls.create('game.html:other',{document:{getElementById(){return null;}},window:h.win,storage:h.storage}).interactionCode,'KeyE','different exported games keep separate preferences');
  mounted.dispose();
});

test('reset restores E and storage failures keep the selected key for the current session',()=>{
  const h=harness(),changed=[];
  const mounted=h.settings.mount(code=>changed.push(code));
  h.elements['bind-interact'].click();
  h.win.dispatch('keydown',keyEvent('Digit4'));
  assert.equal(mounted.interactionCode,'Digit4');
  h.elements['reset-interact'].click();
  assert.equal(mounted.interactionCode,'KeyE');
  assert.equal(h.elements['interaction-hint'].textContent,'E 또는 화면 클릭 상호작용');
  assert.deepEqual(changed,['Digit4','KeyE']);
  mounted.dispose();

  const brokenStorage={getItem(){throw new Error('blocked');},setItem(){throw new Error('blocked');}};
  const blocked=harness(brokenStorage),blockedChanges=[];
  blocked.settings.mount(code=>blockedChanges.push(code));
  assert.match(blocked.elements['input-settings-status'].textContent,/현재 탭에서만/);
  blocked.elements['bind-interact'].click();
  blocked.win.dispatch('keydown',keyEvent('KeyF'));
  assert.deepEqual(blockedChanges,['KeyF']);
  assert.equal(blocked.elements['interact-key'].textContent,'F');
  assert.match(blocked.elements['input-settings-status'].textContent,/현재 탭에서만/);
  blocked.settings.dispose();

  const deniedWindow={addEventListener(){},removeEventListener(){},get localStorage(){throw new Error('security policy');}};
  const denied=controls.create('game.html:quest',{document:{getElementById(){return null;}},window:deniedWindow});
  assert.equal(denied.interactionCode,'KeyE','a browser that blocks localStorage still gets the default control');
});

test('only unreserved letter and digit keys can be assigned',()=>{
  for(const code of ['KeyW','KeyA','KeyS','KeyD','KeyR','Space','ArrowUp','Enter','Escape','F1'])assert.equal(controls.validInteractionCode(code),false,code);
  for(const code of ['KeyE','KeyQ','KeyZ','Digit0','Digit9'])assert.equal(controls.validInteractionCode(code),true,code);
  assert.equal(controls.labelFor('Digit6'),'6');
});
