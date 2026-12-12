/* Saved input preferences for the standalone HTML player. */
(() => {
  'use strict';

  const DEFAULT_BINDINGS=Object.freeze({jump:'Space',interact:'KeyE',restart:'KeyR'});
  const ACTIONS=Object.freeze(['jump','interact','restart']);
  const ACTION_LABELS=Object.freeze({jump:'점프',interact:'상호작용',restart:'다시 시작'});
  const MOVEMENT_CODES=new Set(['KeyW','KeyA','KeyS','KeyD']);
  const GAMEPAD_INPUT_KEYS=Object.freeze(['left','right','up','down','jump','interact','restart']);
  const DEFAULT_GAMEPAD_DEADZONE=0.25;
  const DEFAULT_CAMERA_MODE='follow';
  const CAMERA_MODES=Object.freeze(['follow','firstPerson','topDown','fixed']);
  const CAMERA_MODE_LABELS=Object.freeze({follow:'3인칭 따라가기',firstPerson:'1인칭',topDown:'탑다운',fixed:'고정 화면'});
  const EMPTY_GAMEPAD_INPUT=Object.freeze({left:false,right:false,up:false,down:false,jump:false,interact:false,restart:false});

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

  function validGamepadDeadzone(value) {
    return Number.isFinite(value)&&value>=0.05&&value<=0.5;
  }

  function labelFor(code) {
    if(code==='Space')return 'Space';
    return (/^(?:Key|Digit)([A-Z0-9])$/.exec(code)||[])[1]||'E';
  }

  function copyBindings(value) {
    return {jump:value.jump,interact:value.interact,restart:value.restart};
  }

  function copyGamepadInput(value) {
    return Object.fromEntries(GAMEPAD_INPUT_KEYS.map(key=>[key,Boolean(value?.[key])]));
  }

  function sameGamepadInput(a,b) {
    return GAMEPAD_INPUT_KEYS.every(key=>a[key]===b[key]);
  }

  function gamepadButtonPressed(button) {
    return Boolean(button&&(button.pressed===true||Number.isFinite(button.value)&&button.value>=0.5));
  }

  function gamepadLabels(id) {
    const value=String(id||'').toLowerCase();
    if(/playstation|sony|dualshock|dualsense|\bps\d|vendor:\s*054c/.test(value))return {jump:'×',interact:'□',restart:'Options'};
    if(/nintendo|switch|joy.con|pro controller|vendor:\s*057e/.test(value))return {jump:'B',interact:'Y',restart:'+'};
    if(/xbox|xinput|microsoft|vendor:\s*045e/.test(value))return {jump:'A',interact:'X',restart:'Menu'};
    return {jump:'아래쪽 버튼',interact:'왼쪽 버튼',restart:'Start'};
  }

  function gamepadActuator(pad) {
    const candidates=[pad?.vibrationActuator,...(Array.isArray(pad?.hapticActuators)?pad.hapticActuators:[])];
    return candidates.find(actuator=>actuator?.type==='dual-rumble'&&typeof actuator.playEffect==='function')||null;
  }

  function gamepadInputFor(pad,deadzone=DEFAULT_GAMEPAD_DEADZONE) {
    const axes=Array.isArray(pad?.axes)?pad.axes:[];
    const buttons=Array.isArray(pad?.buttons)?pad.buttons:[];
    const axis=(index)=>Number.isFinite(axes[index])?axes[index]:0;
    const pressed=(index)=>gamepadButtonPressed(buttons[index]);
    const threshold=validGamepadDeadzone(deadzone)?deadzone:DEFAULT_GAMEPAD_DEADZONE;
    return {
      left:axis(0)<-threshold||pressed(14),
      right:axis(0)>threshold||pressed(15),
      up:axis(1)<-threshold||pressed(12),
      down:axis(1)>threshold||pressed(13),
      jump:pressed(0),
      interact:pressed(2),
      restart:pressed(9)
    };
  }

  function createGamepadController({navigator:nav,window:win,document:doc,requestAnimationFrame:raf,cancelAnimationFrame:caf,
    onInput=()=>{},onStatus=()=>{},vibrationEnabled=()=>false,gamepadDeadzone=()=>DEFAULT_GAMEPAD_DEADZONE,isGameplayActive=()=>true}={}) {
    let running=false,frame=0,focused=true,gameplayWasActive=false,previousInput=copyGamepadInput(EMPTY_GAMEPAD_INPUT),previousStatus='';
    let blockedActions=new Set();

    function currentDeadzone() {
      try{
        const value=typeof gamepadDeadzone==='function'?gamepadDeadzone():gamepadDeadzone;
        return validGamepadDeadzone(value)?value:DEFAULT_GAMEPAD_DEADZONE;
      }catch{return DEFAULT_GAMEPAD_DEADZONE;}
    }

    function connectedPads() {
      try {
        if(typeof nav?.getGamepads!=='function')return null;
        return Array.from(nav.getGamepads()||[]).filter(pad=>pad&&pad.connected!==false);
      } catch { return []; }
    }

    function currentSelection() {
      const pads=connectedPads();
      if(pads===null)return {pads:null,pad:null};
      return {pads,pad:pads.find(value=>value.mapping==='standard')||null};
    }

    function applyVibration(pad) {
      const actuator=gamepadActuator(pad);
      if(!actuator)return;
      try {
        const result=actuator.playEffect('dual-rumble',{duration:55,strongMagnitude:0.32,weakMagnitude:0.16});
        result?.catch?.(()=>{});
      } catch {}
    }

    function refresh() {
      const {pads,pad}=currentSelection();
      let contextActive=false;
      try{contextActive=Boolean(isGameplayActive());}catch{}
      const active=focused&&!doc?.hidden&&contextActive;
      if(active&&!gameplayWasActive)blockHeldActions();
      gameplayWasActive=active;
      const raw=active&&pad?gamepadInputFor(pad,currentDeadzone()):copyGamepadInput(EMPTY_GAMEPAD_INPUT);
      for(const action of ['jump','interact','restart']){
        if(blockedActions.has(action)){
          if(!raw[action])blockedActions.delete(action);
          raw[action]=false;
        }
      }
      if(!sameGamepadInput(raw,previousInput))onInput(copyGamepadInput(raw));
      if(pad&&active&&vibrationEnabled()&&((raw.jump&&!previousInput.jump)||(raw.interact&&!previousInput.interact)))applyVibration(pad);
      previousInput=copyGamepadInput(raw);

      let message;
      if(pads===null)message='이 브라우저는 게임패드 API를 지원하지 않습니다.';
      else if(pad){
        const labels=gamepadLabels(pad.id);
        message='게임패드 연결 · 왼쪽 스틱/십자패드 이동 · '+labels.jump+' 점프 · '+labels.interact+' 상호작용 · '+labels.restart+' 재시작';
      } else if(pads.length)message='게임패드가 연결됐지만 표준 버튼 배열을 제공하지 않습니다.';
      else message='게임패드 미연결 · 표준 게임패드를 연결하면 조작 안내가 표시됩니다.';
      const statusKey=message+'|'+Boolean(gamepadActuator(pad));
      if(statusKey!==previousStatus){
        previousStatus=statusKey;
        onStatus({message,apiAvailable:pads!==null,connected:pads!==null&&pads.length>0,usable:Boolean(pad),vibrationSupported:Boolean(gamepadActuator(pad))});
      }
    }

    function loop() {
      if(!running)return;
      refresh();
      if(typeof raf==='function')frame=raf(loop);
    }
    function onBlur(){focused=false;refresh();}
    function blockHeldActions(){
      const {pad}=currentSelection();
      const raw=pad?gamepadInputFor(pad,currentDeadzone()):EMPTY_GAMEPAD_INPUT;
      blockedActions=new Set(['jump','interact','restart'].filter(action=>raw[action]));
    }
    function onFocus(){
      focused=true;
      blockHeldActions();
      refresh();
    }
    function onVisibility(){
      if(!doc?.hidden)blockHeldActions();
      refresh();
    }

    function start(){
      if(running)return;
      running=true;
      win?.addEventListener('gamepadconnected',refresh);
      win?.addEventListener('gamepaddisconnected',refresh);
      win?.addEventListener('blur',onBlur);
      win?.addEventListener('focus',onFocus);
      doc?.addEventListener('visibilitychange',onVisibility);
      refresh();
      if(typeof raf==='function')frame=raf(loop);
    }

    function dispose(){
      if(running){
        running=false;
        win?.removeEventListener('gamepadconnected',refresh);
        win?.removeEventListener('gamepaddisconnected',refresh);
        win?.removeEventListener('blur',onBlur);
        win?.removeEventListener('focus',onFocus);
        doc?.removeEventListener('visibilitychange',onVisibility);
        if(frame&&typeof caf==='function')caf(frame);
      }
      const empty=copyGamepadInput(EMPTY_GAMEPAD_INPUT);
      if(!sameGamepadInput(empty,previousInput))onInput(empty);
      previousInput=empty;
    }

    return {start,refresh,dispose};
  }

  function create(identity,{document:doc=globalThis.document,window:win=globalThis.window,storage:providedStorage,navigator:providedNavigator,defaultCameraMode:authoredCameraMode,
    requestAnimationFrame:providedRAF,cancelAnimationFrame:providedCAF}={}) {
    const defaultCameraMode=CAMERA_MODES.includes(authoredCameraMode)?authoredCameraMode:DEFAULT_CAMERA_MODE;
    const suffix=encodeURIComponent(String(identity||'default')).slice(0,512);
    const storageKey='vibereal:player-input:v2:'+suffix;
    const legacyStorageKey='vibereal:player-input:v1:'+suffix;
    const vibrationStorageKey='vibereal:player-gamepad-vibration:v1:'+suffix;
    const gamepadDeadzoneStorageKey='vibereal:player-gamepad-deadzone:v1:'+suffix;
    const cameraModeStorageKey='vibereal:player-camera-mode:v1:'+suffix;
    const nav=providedNavigator===undefined?win?.navigator:providedNavigator;
    const raf=providedRAF===undefined?win?.requestAnimationFrame?.bind(win):providedRAF;
    const caf=providedCAF===undefined?win?.cancelAnimationFrame?.bind(win):providedCAF;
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

    function readVibrationPreference(){
      try{return storage?.getItem(vibrationStorageKey)==='true';}catch{return false;}
    }

    function readGamepadDeadzone(){
      try{
        const stored=storage?.getItem(gamepadDeadzoneStorageKey);
        if(stored===null||stored===undefined)return DEFAULT_GAMEPAD_DEADZONE;
        const percent=Number(stored),value=percent/100;
        return Number.isInteger(percent)&&percent%5===0&&validGamepadDeadzone(value)?value:DEFAULT_GAMEPAD_DEADZONE;
      }catch{storageAvailable=false;return DEFAULT_GAMEPAD_DEADZONE;}
    }

    function readCameraMode(){
      try{const value=storage?.getItem(cameraModeStorageKey);return CAMERA_MODES.includes(value)?value:defaultCameraMode;}
      catch{storageAvailable=false;return defaultCameraMode;}
    }

    let bindings=readBindings(),cameraMode=readCameraMode(),waitingAction=null,onChange=()=>{},onGamepadInput=()=>{},onCameraMode=()=>{},mounted=false;
    let vibrationEnabled=readVibrationPreference(),gamepadDeadzone=readGamepadDeadzone(),lastGamepadStatus=null,gamepadController=null;
    let dialog,statusLabel,jumpHint,interactionHint,restartHint,gamepadHint,vibrationToggle,vibrationStatus,gamepadDeadzoneInput,gamepadDeadzoneValue,cameraModeSelect,cameraModeStatus;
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
      if(vibrationToggle)vibrationToggle.checked=vibrationEnabled;
      if(gamepadDeadzoneInput){
        gamepadDeadzoneInput.value=String(Math.round(gamepadDeadzone*100));
        gamepadDeadzoneInput.setAttribute('aria-valuetext',Math.round(gamepadDeadzone*100)+'%');
      }
      if(gamepadDeadzoneValue)gamepadDeadzoneValue.textContent=Math.round(gamepadDeadzone*100)+'%';
      if(cameraModeSelect)cameraModeSelect.value=cameraMode;
      if(cameraModeStatus)cameraModeStatus.textContent=storageAvailable?'제작자 기본값: '+CAMERA_MODE_LABELS[defaultCameraMode]+' · 변경은 이 브라우저에 저장됩니다.':'제작자 기본값: '+CAMERA_MODE_LABELS[defaultCameraMode]+' · 저장소가 없어 현재 탭에서만 적용됩니다.';
      if(vibrationStatus){
        if(!lastGamepadStatus?.apiAvailable)vibrationStatus.textContent='이 브라우저에서는 게임패드 진동을 사용할 수 없습니다.';
        else if(!lastGamepadStatus?.vibrationSupported)vibrationStatus.textContent='진동 설정은 호환되는 게임패드에서만 적용됩니다.';
        else vibrationStatus.textContent=vibrationEnabled?'점프와 상호작용에 짧은 진동을 사용합니다.':'게임패드 진동이 꺼져 있습니다.';
      }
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

    function mount(changeHandler=()=>{},gamepadHandler=()=>{},cameraHandler=()=>{}){
      if(mounted)return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},get gamepadDeadzone(){return gamepadDeadzone;},get cameraMode(){return cameraMode;},dispose};
      mounted=true;onChange=typeof changeHandler==='function'?changeHandler:()=>{};onGamepadInput=typeof gamepadHandler==='function'?gamepadHandler:()=>{};
      onCameraMode=typeof cameraHandler==='function'?cameraHandler:()=>{};
      dialog=doc?.getElementById('input-dialog');
      statusLabel=doc?.getElementById('input-settings-status');
      jumpHint=doc?.getElementById('jump-hint');
      interactionHint=doc?.getElementById('interaction-hint');
      restartHint=doc?.getElementById('restart-hint');
      gamepadHint=doc?.getElementById('gamepad-hint');
      vibrationToggle=doc?.getElementById('gamepad-vibration');
      vibrationStatus=doc?.getElementById('gamepad-vibration-status');
      gamepadDeadzoneInput=doc?.getElementById('gamepad-deadzone');
      gamepadDeadzoneValue=doc?.getElementById('gamepad-deadzone-value');
      cameraModeSelect=doc?.getElementById('player-camera-mode');
      cameraModeStatus=doc?.getElementById('camera-mode-status');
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
      const resetCameraButton=doc?.getElementById('reset-camera-mode');
      openButton?.addEventListener('click',()=>{dialog?.showModal?.();gamepadController?.refresh();});
      closeButton?.addEventListener('click',()=>{dialog?.close?.();gamepadController?.refresh();});
      resetButton?.addEventListener('click',()=>{
        waitingAction=null;
        save(DEFAULT_BINDINGS,'기본 조작 키를 복원했습니다.');
      });
      resetCameraButton?.addEventListener('click',()=>{
        cameraMode=defaultCameraMode;
        let saved=false;
        try{if(storage){storage.setItem(cameraModeStorageKey,cameraMode);saved=true;}else storageAvailable=false;}
        catch{storageAvailable=false;}
        onCameraMode(cameraMode);
        updateView(saved?'제작자 기본 카메라 시점을 적용했습니다.':'제작자 기본 시점을 적용했지만 브라우저 저장소를 사용할 수 없습니다.');
      });
      dialog?.addEventListener('close',()=>{if(waitingAction)stopCapture('키 지정이 취소되었습니다.');gamepadController?.refresh();});
      vibrationToggle?.addEventListener('change',event=>{
        vibrationEnabled=Boolean(event?.currentTarget?.checked??event?.target?.checked);
        try{storage?.setItem(vibrationStorageKey,String(vibrationEnabled));}
        catch{storageAvailable=false;}
        updateView();
      });
      gamepadDeadzoneInput?.addEventListener('input',event=>{
        const percent=Number(event?.currentTarget?.value??event?.target?.value);
        const next=percent/100;
        if(!Number.isInteger(percent)||percent%5!==0||!validGamepadDeadzone(next))return;
        gamepadDeadzone=next;
        let saved=false;
        try{if(storage){storage.setItem(gamepadDeadzoneStorageKey,String(percent));saved=true;}else storageAvailable=false;}
        catch{storageAvailable=false;}
        updateView(saved?'게임패드 스틱 데드존 설정을 저장했습니다.':'저장소를 사용할 수 없어 현재 탭에서만 적용됩니다.');
      });
      cameraModeSelect?.addEventListener('change',event=>{
        const next=event?.currentTarget?.value??event?.target?.value;
        if(!CAMERA_MODES.includes(next)){updateView('카메라 시점을 확인하세요.');return;}
        cameraMode=next;
        let saved=false;
        try{if(storage){storage.setItem(cameraModeStorageKey,cameraMode);saved=true;}else storageAvailable=false;}
        catch{storageAvailable=false;}
        onCameraMode(cameraMode);
        updateView(saved?'카메라 시점을 저장했습니다.':'카메라 시점을 적용했지만 브라우저 저장소를 사용할 수 없습니다.');
      });
      win?.addEventListener('keydown',onKeyDown,true);
      win?.addEventListener('pagehide',dispose);
      updateView();
      gamepadController=createGamepadController({navigator:nav,window:win,document:doc,requestAnimationFrame:raf,cancelAnimationFrame:caf,
        isGameplayActive:()=>!dialog?.open,
        gamepadDeadzone:()=>gamepadDeadzone,
        onInput:value=>onGamepadInput(copyGamepadInput(value)),
        onStatus:value=>{lastGamepadStatus=value;if(gamepadHint)gamepadHint.textContent=value.message;if(vibrationToggle)vibrationToggle.disabled=!value.apiAvailable;if(gamepadDeadzoneInput)gamepadDeadzoneInput.disabled=!value.apiAvailable;updateView();},
        vibrationEnabled:()=>vibrationEnabled
      });
      gamepadController.start();
      return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},get gamepadDeadzone(){return gamepadDeadzone;},get cameraMode(){return cameraMode;},dispose};
    }

    function dispose(){
      if(!mounted)return;
      mounted=false;waitingAction=null;win?.removeEventListener('keydown',onKeyDown,true);win?.removeEventListener('pagehide',dispose);
      gamepadController?.dispose();gamepadController=null;
    }

    return {get interactionCode(){return bindings.interact;},get bindings(){return copyBindings(bindings);},get gamepadDeadzone(){return gamepadDeadzone;},get cameraMode(){return cameraMode;},storageKey,legacyStorageKey,vibrationStorageKey,gamepadDeadzoneStorageKey,cameraModeStorageKey,mount,dispose};
  }

  const api={DEFAULT_BINDINGS,ACTIONS,DEFAULT_GAMEPAD_DEADZONE,DEFAULT_CAMERA_MODE,CAMERA_MODES,validBindableCode,validInteractionCode,validBindings,validGamepadDeadzone,labelFor,gamepadLabels,gamepadInputFor,createGamepadController,create};
  if(globalThis.window)globalThis.window.VibePlayerControls=api;
  else globalThis.VibePlayerControls=api;
})();
