/* Saved keyboard preferences for the standalone HTML player. */
(() => {
  'use strict';

  const DEFAULT_INTERACTION_CODE='KeyE';
  const RESERVED_CODES=new Set(['KeyW','KeyA','KeyS','KeyD','KeyR','ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Space']);
  const LABELS=new Map([['KeyE','E']]);

  function validInteractionCode(code) {
    return typeof code==='string'&&/^(?:Key[A-Z]|Digit[0-9])$/.test(code)&&!RESERVED_CODES.has(code);
  }

  function labelFor(code) {
    return LABELS.get(code)||(/^(?:Key|Digit)([A-Z0-9])$/.exec(code)||[])[1]||'E';
  }

  function create(identity,{document:doc=globalThis.document,window:win=globalThis.window,storage:providedStorage}={}) {
    const storageKey='vibereal:player-input:v1:'+encodeURIComponent(String(identity||'default')).slice(0,512);
    let storage=providedStorage,storageAvailable=true;
    if(storage===undefined){
      try{storage=win?.localStorage||null;}catch{storage=null;storageAvailable=false;}
    }
    if(!storage)storageAvailable=false;
    function readCode(){
      if(!storage)return DEFAULT_INTERACTION_CODE;
      try{
        const stored=storage.getItem(storageKey);
        return validInteractionCode(stored)?stored:DEFAULT_INTERACTION_CODE;
      }catch{storageAvailable=false;return DEFAULT_INTERACTION_CODE;}
    }
    let interactionCode=readCode(),waiting=false,onChange=()=>{},mounted=false;
    let dialog,bindButton,keyLabel,statusLabel,resetButton,interactionHint;

    function updateView(message){
      if(keyLabel)keyLabel.textContent=labelFor(interactionCode);
      if(interactionHint)interactionHint.textContent=labelFor(interactionCode)+' 또는 화면 클릭 상호작용';
      if(bindButton){
        bindButton.textContent=waiting?'키를 누르세요…':'키 변경';
        bindButton.setAttribute('aria-pressed',String(waiting));
      }
      if(statusLabel)statusLabel.textContent=message||(!storageAvailable?'이 브라우저에서는 설정을 저장할 수 없어 현재 탭에서만 적용됩니다.':'키를 바꾸면 이 브라우저에 저장됩니다. 기본값은 E입니다.');
    }

    function persist(){
      if(!storage){storageAvailable=false;return false;}
      try{storage.setItem(storageKey,interactionCode);return true;}
      catch{storageAvailable=false;return false;}
    }

    function setCode(code){
      if(!validInteractionCode(code))return false;
      interactionCode=code;
      const saved=persist();
      onChange(interactionCode);
      updateView(saved?'상호작용 키를 저장했습니다.':undefined);
      return true;
    }

    function stopCapture(message){
      waiting=false;
      updateView(message);
    }

    function onKeyDown(event){
      if(!waiting)return;
      event.preventDefault?.();event.stopPropagation?.();event.stopImmediatePropagation?.();
      if(event.code==='Escape'){stopCapture('키 지정이 취소되었습니다.');return;}
      if(event.repeat||event.altKey||event.ctrlKey||event.metaKey||event.shiftKey){
        updateView('수정 키 조합은 지정할 수 없습니다. 문자 또는 숫자 키를 누르세요.');return;
      }
      if(!validInteractionCode(event.code)){
        updateView('WASD, 방향키, Space, R은 이동·점프·다시 시작에 사용 중입니다. 다른 문자나 숫자 키를 누르세요.');return;
      }
      waiting=false;
      setCode(event.code);
    }

    function mount(changeHandler=()=>{}){
      if(mounted)return {interactionCode,dispose};
      mounted=true;onChange=typeof changeHandler==='function'?changeHandler:()=>{};
      dialog=doc?.getElementById('input-dialog');
      bindButton=doc?.getElementById('bind-interact');
      keyLabel=doc?.getElementById('interact-key');
      statusLabel=doc?.getElementById('input-settings-status');
      resetButton=doc?.getElementById('reset-interact');
      interactionHint=doc?.getElementById('interaction-hint');
      const openButton=doc?.getElementById('input-settings');
      const closeButton=doc?.getElementById('close-input-settings');
      openButton?.addEventListener('click',()=>dialog?.showModal?.());
      closeButton?.addEventListener('click',()=>dialog?.close?.());
      bindButton?.addEventListener('click',()=>{waiting=true;updateView('원하는 문자 또는 숫자 키를 누르세요. Escape를 누르면 취소됩니다.');});
      resetButton?.addEventListener('click',()=>{waiting=false;setCode(DEFAULT_INTERACTION_CODE);});
      dialog?.addEventListener('close',()=>{if(waiting)stopCapture('키 지정이 취소되었습니다.');});
      win?.addEventListener('keydown',onKeyDown,true);
      updateView();
      return {get interactionCode(){return interactionCode;},dispose};
    }

    function dispose(){
      if(!mounted)return;
      mounted=false;waiting=false;win?.removeEventListener('keydown',onKeyDown,true);
    }

    return {get interactionCode(){return interactionCode;},storageKey,mount,dispose};
  }

  const api={DEFAULT_INTERACTION_CODE,validInteractionCode,labelFor,create};
  if(globalThis.window)globalThis.window.VibePlayerControls=api;
  else globalThis.VibePlayerControls=api;
})();
