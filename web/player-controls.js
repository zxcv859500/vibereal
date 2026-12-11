/* Saved keyboard preferences for the standalone HTML player. */
(() => {
  'use strict';

  const DEFAULT_BINDINGS=Object.freeze({jump:'Space',interact:'KeyE',restart:'KeyR'});
  const ACTIONS=Object.freeze(['jump','interact','restart']);
  const ACTION_LABELS=Object.freeze({jump:'점프',interact:'상호작용',restart:'다시 시작'});
  const MOVEMENT_CODES=new Set(['KeyW','KeyA','KeyS','KeyD']);

  function validBindableCode(code) {
    return typeof code==='string'&&/^(?:Key[A-Z]|Digit[0-9])$/.test(code)&&!MOVEMENT_CODES.has(code);
  }

  function validBindings(value) {
    if(!value||typeof value!=='object'||Array.isArray(value))return false;
    if(!ACTIONS.every(action=>Object.hasOwn(value,action)))return false;
    if(value.jump!=='Space'&&!validBindableCode(value.jump))return false;
    if(!validBindableCode(value.interact)||!validBindableCode(value.restart))return false;
    return new Set(ACTIONS.map(action=>value[action])).size===ACTIONS.length;
  }

  // Preserve the original public validator for callers that only rebind interaction.
  function validInteractionCode(code) {
    return validBindableCode(code)&&code!=='KeyR';
  }

  function labelFor(code) {
    if(code==='Space')return 'Space';
    return (/^(?:Key|Digit)([A-Z0-9])$/.exec(code)||[])[1]||'E';
  }

  function copyBindings(value) {
    return {jump:value.jump,interact:value.interact,restart:value.restart};
  }

  function create(identity,{document:doc=globalThis.document,window:win=globalThis.window,storage:providedStorage}={}) {
    const suffix=encodeURIComponent(String(identity||'default')).slice(0,512);
    const storageKey='vibereal:player-input:v2:'+suffix;
    const legacyStorageKey='vibereal:player-input:v1:'+suffix;
    let storage=providedStorage,storageAvailable=true;
    if(storage===undefined){
      try{storage=win?.localStorage||null;}catch{storage=null;storageAvailable=false;}
    }
    if(!storage)storageAvailable=false;

    function readBindings(){
      if(!storage)return copyBindings(DEFAULT_BINDINGS);
      let stored;
      try{stored=storage.getItem(storageKey);}catch{storageAvailable=false;return copyBindings(DEFAULT_BINDINGS);}
      if(stored!==null){
        try{
          const parsed=JSON.parse(stored);
          if(validBindings(parsed))return copyBindings(parsed);
        }catch{}
      }
      // Older releases stored only the interaction code as a plain string.
      try{
        const legacy=storage.getItem(legacyStorageKey);
        const migrated={...DEFAULT_BINDINGS,interact:legacy};
        if(validInteractionCode(legacy)&&validBindings(migrated))return migrated;
      }catch{storageAvailable=false;}
      return copyBindings(DEFAULT_BINDINGS);
    }

    let bindings=readBindings(),waitingAction=null,onChange=()=>{},mounted=false;
    let dialog,statusLabel,jumpHint,interactionHint,restartHint;
    const keyLabels={},bindButtons={};

    function updateView(message){
      for(const action of ACTIONS){
        if(keyLabels[action])keyLabels[action].textContent=labelFor(bindings[action]);
        if(bindButtons[action]){
          bindButtons[action].textContent=waitingAction===action?'키를 누르세요…':'키 변경';
          bindButtons[action].setAttribute('aria-pressed',String(waitingAction===action));
        }
      }
      if(jumpHint)jumpHint.textContent=labelFor(bindings.jump);
      if(interactionHint)interactionHint.textContent=labelFor(bindings.interact)+' 또는 화면 클릭 상호작용';
      if(restartHint)restartHint.textContent=labelFor(bindings.restart);
      if(statusLabel)statusLabel.textContent=message||(!storageAvailable?'이 브라우저에서는 설정을 저장할 수 없어 현재 탭에서만 적용됩니다.':'키를 바꾸면 이 브라우저에 저장됩니다. 기본값은 Space, E, R입니다.');
    }

    function persist(){
      if(!storage){storageAvailable=false;return false;}
      try{storage.setItem(storageKey,JSON.stringify(bindings));return true;}
      catch{storageAvailable=false;return false;}
    }

    function save(next,message){
      if(!validBindings(next))return false;
      bindings=copyBindings(next);
      const saved=persist();
      onChange(copyBindings(bindings));
      updateView(saved?message:undefined);
      return true;
    }

    function stopCapture(message){
      waitingAction=null;
      updateView(message);
    }

    function onKeyDown(event){
      if(!waitingAction)return;
      event.preventDefault?.();event.stopPropagation?.();event.stopImmediatePropagation?.();
      if(event.code==='Escape'){stopCapture('키 지정이 취소되었습니다.');return;}
      if(event.repeat||event.altKey||event.ctrlKey||event.metaKey||event.shiftKey){
        updateView('수정 키 조합은 지정할 수 없습니다. 문자 또는 숫자 키를 누르세요.');return;
      }
      if(!validBindableCode(event.code)){
        updateView('WASD 이동 키는 지정할 수 없습니다. 다른 문자 또는 숫자 키를 누르세요.');return;
      }
      const conflict=ACTIONS.find(action=>action!==waitingAction&&bindings[action]===event.code);
      if(conflict){
        updateView(labelFor(event.code)+' 키는 이미 '+ACTION_LABELS[conflict]+'에 지정되어 있습니다.');return;
      }
      const action=waitingAction;
      waitingAction=null;
      save({...bindings,[action]:event.code},ACTION_LABELS[action]+' 키를 저장했습니다.');
    }

    function mount(changeHandler=()=>{}){
      if(mounted)return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},dispose};
      mounted=true;onChange=typeof changeHandler==='function'?changeHandler:()=>{};
      dialog=doc?.getElementById('input-dialog');
      statusLabel=doc?.getElementById('input-settings-status');
      jumpHint=doc?.getElementById('jump-hint');
      interactionHint=doc?.getElementById('interaction-hint');
      restartHint=doc?.getElementById('restart-hint');
      for(const action of ACTIONS){
        bindButtons[action]=doc?.getElementById('bind-'+action);
        keyLabels[action]=doc?.getElementById(action+'-key');
        bindButtons[action]?.addEventListener('click',()=>{
          waitingAction=action;
          updateView('원하는 문자 또는 숫자 키를 누르세요. Escape를 누르면 취소됩니다.');
        });
      }
      const openButton=doc?.getElementById('input-settings');
      const closeButton=doc?.getElementById('close-input-settings');
      const resetButton=doc?.getElementById('reset-input');
      openButton?.addEventListener('click',()=>dialog?.showModal?.());
      closeButton?.addEventListener('click',()=>dialog?.close?.());
      resetButton?.addEventListener('click',()=>{
        waitingAction=null;
        save(DEFAULT_BINDINGS,'기본 조작 키를 복원했습니다.');
      });
      dialog?.addEventListener('close',()=>{if(waitingAction)stopCapture('키 지정이 취소되었습니다.');});
      win?.addEventListener('keydown',onKeyDown,true);
      updateView();
      return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},dispose};
    }

    function dispose(){
      if(!mounted)return;
      mounted=false;waitingAction=null;win?.removeEventListener('keydown',onKeyDown,true);
    }

    return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},storageKey,legacyStorageKey,mount,dispose};
  }

  const api={DEFAULT_BINDINGS,ACTIONS,validBindableCode,validInteractionCode,validBindings,labelFor,create};
  if(globalThis.window)globalThis.window.VibePlayerControls=api;
  else globalThis.VibePlayerControls=api;
})();
