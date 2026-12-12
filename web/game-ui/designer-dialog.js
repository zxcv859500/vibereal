/* Browser dialog for authoring Game UI screens. Layout and data rules stay in
 * the shared Game UI model; this module owns only the HTML editor controls. */
(function (root, factory) {
  'use strict';
  var api = factory(root.VibeGameUIDesigner,root.VibeGameUI,root.VibeGameUIPlayer);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.VibeGameUIDialog = api;
}(typeof globalThis !== 'undefined' ? globalThis : this, function (designer, layout, player) {
  'use strict';
  function create(options) {
    var dialog = document.getElementById('game-ui-dialog');
    var draft = null, selectedScreenID = '', selectedNodeID = '', previewLocale = '', selectedTranslationLocale = 'en', renderer = null, saving = false, importing = false, editorEpoch = 0;
    var localeOptions = [
      {value:'ko',label:'한국어 (ko)'},{value:'en',label:'English (en)'},{value:'en-US',label:'English · United States (en-US)'},
      {value:'ja',label:'日本語 (ja)'},{value:'zh-Hans',label:'简体中文 (zh-Hans)'},{value:'zh-Hant',label:'繁體中文 (zh-Hant)'},
      {value:'fr',label:'Français (fr)'},{value:'de',label:'Deutsch (de)'},{value:'es',label:'Español (es)'},
      {value:'pt-BR',label:'Português · Brasil (pt-BR)'},{value:'ru',label:'Русский (ru)'},{value:'ar',label:'العربية (ar)'}
    ];
    var actionError = '', previewError = '', lastImportedImageID = '';
    var $ = function (id) { return document.getElementById(id); };
    function element(tag, text, className) {
      var value = document.createElement(tag);
      if (text !== undefined && text !== null) value.textContent = text;
      if (className) value.className = className;
      return value;
    }
    function label(text, control, className) {
      var wrapper = element('label',null,'field' + (className ? ' ' + className : ''));
      wrapper.append(element('span',text),control);
      return wrapper;
    }
    function textControl(value, maxLength, onChange) {
      var control = element('input'); control.type='text'; control.maxLength=maxLength===1024?2048:maxLength; control.value=value;
      control.addEventListener('change',function () { clearActionError();onChange(control.value); renderPreview(); });
      return control;
    }
    function textareaControl(value, maxLength, onChange) {
      var control=element('textarea');control.maxLength=maxLength;control.value=value;control.rows=4;
      control.addEventListener('change',function(){clearActionError();onChange(control.value);renderPreview();});
      return control;
    }
    function numberControl(value, min, max, step, onChange) {
      var control = element('input'); control.type='number'; control.min=min; control.max=max; control.step=step; control.value=value;
      control.addEventListener('change',function () {
        var number=control.valueAsNumber;
        if (!Number.isFinite(number)) { control.value=value; return; }
        clearActionError();onChange(number); renderPreview();
      });
      return control;
    }
    function selectControl(value, entries, onChange) {
      var control=element('select');
      entries.forEach(function (entry) { var option=element('option',entry.label);option.value=entry.value;option.selected=entry.value===value;control.append(option); });
      control.addEventListener('change',function () { clearActionError();onChange(control.value); renderPreview(); });
      return control;
    }
    function checkControl(value, onChange) {
      var control=element('input'); control.type='checkbox'; control.checked=Boolean(value);
      control.addEventListener('change',function () { clearActionError();onChange(control.checked); renderPreview(); });
      return control;
    }
    function vectorControl(value, min, max, step, onChange) {
      var wrapper=element('div',null,'game-ui-vector');
      value.forEach(function (number,index) {
        var control=element('input');control.type='number';control.min=min;control.max=max;control.step=step;control.value=number;
        control.setAttribute('aria-label',index===0?'X':'Y');
        control.addEventListener('change',function () {
          var next=control.valueAsNumber;
          if (!Number.isFinite(next)) { control.value=value[index];return; }
          clearActionError();var copy=value.slice();copy[index]=next;onChange(copy);renderPreview();
        });
        wrapper.append(control);
      });
      return wrapper;
    }
    function screen() { return draft && draft.screens.find(function (item) { return item.id===selectedScreenID; }); }
    function node() { var current=screen();return current && current.nodes.find(function (item) { return item.id===selectedNodeID; }); }
    function updateError() {
      var error=$('game-ui-error'),message=actionError||previewError;
      error.textContent=message;error.hidden=!message;
    }
    function setError(message) { actionError=message||'';updateError(); }
    function clearActionError() { if(actionError){actionError='';updateError();} }
    function imageOptionSizes() { return designer.imageSizes(draft); }
    function availableLocales() {
      return Array.from(new Set(draft.screens.flatMap(function(item){return item.nodes.flatMap(function(value){return Object.keys(value.translations||{});});}))).sort();
    }
    function renderPreviewLocale() {
      var control=$('game-ui-preview-locale'),locales=availableLocales();
      if(previewLocale&&!locales.includes(previewLocale))previewLocale='';
      control.replaceChildren();
      [{value:'',label:'기본 문구'}].concat(locales.map(function(value){return localeOptions.find(function(item){return item.value===value;})||{value:value,label:value+' ('+value+')'};})).forEach(function(entry){var option=element('option',entry.label);option.value=entry.value;option.selected=entry.value===previewLocale;control.append(option);});
      control.disabled=saving||importing;
    }
    function renderPreview() {
      var target=$('game-ui-preview');
      if (renderer) { renderer.dispose();renderer=null; }
      if (!draft || !screen()) { target.replaceChildren();return; }
      try {
        designer.validate(draft);
        var projection=layout.projectScreen(draft,selectedScreenID,640,360,{},imageOptionSizes());
        renderer=player.create(target,draft);
        renderer.render({projections:[projection],processedSeq:0,blocksGameplay:true,visitEpoch:'designer',frame:0,resourceRevision:1},function () {});
        renderer.setLocale(previewLocale);
        previewError='';updateError();
      } catch (error) {
        target.replaceChildren();
        previewError=error.message||'게임 화면 미리보기를 만들지 못했습니다.';updateError();
      }
    }
    function walkNodes(current) {
      var result=[];
      function visit(parentID,depth) {
        current.nodes.filter(function (item) { return item.parent===parentID; }).forEach(function (item) {
          result.push({node:item,depth:depth});visit(item.id,depth+1);
        });
      }
      visit('',0);
      return result;
    }
    function renderScreenSelect() {
      var select=$('game-ui-screen');select.replaceChildren();
      draft.screens.forEach(function (item) { var option=element('option',item.name+' · '+item.role);option.value=item.id;select.append(option); });
      select.value=selectedScreenID;
      select.disabled=saving||importing;
      $('game-ui-delete-screen').disabled=draft.screens.length<=1||saving||importing;
    }
    function renderNodeSelect() {
      var select=$('game-ui-node'),current=screen();select.replaceChildren();
      if (!current) return;
      walkNodes(current).forEach(function (entry) {
        var item=entry.node,option=element('option','　'.repeat(Math.min(entry.depth,8))+item.name+' · '+item.type);
        option.value=item.id;select.append(option);
      });
      if (!current.nodes.some(function (item) { return item.id===selectedNodeID; })) selectedNodeID=current.root;
      select.value=selectedNodeID;
      select.disabled=saving||importing;
      $('game-ui-delete-node').disabled=selectedNodeID===current.root||saving||importing;
      $('game-ui-move-node-up').disabled=!canMoveNode(-1)||saving||importing;
      $('game-ui-move-node-down').disabled=!canMoveNode(1)||saving||importing;
    }
    function canMoveNode(direction) {
      var current=screen(),selected=node();if(!current||!selected||selected.id===current.root)return false;
      var siblings=current.nodes.filter(function (item) { return item.parent===selected.parent; });
      var index=siblings.findIndex(function (item) { return item.id===selected.id; });
      return index+direction>=0&&index+direction<siblings.length;
    }
    function renderScreenProperties() {
      var current=screen(),name=$('game-ui-screen-name'),role=$('game-ui-screen-role'),modal=$('game-ui-screen-modal');
      if(!current)return;
      name.value=current.name;role.value=current.role;modal.checked=current.modal;
      name.disabled=saving||importing;role.disabled=saving||importing;modal.disabled=saving||importing;
    }
    function appendProperty(fields,text,control,wide) { fields.append(label(text,control,wide?'span-two':'')); }
    function stringListFitsUI(value) {
      return Array.isArray(value)&&value.length<=8&&value.every(function(line){return typeof line==='string'&&Array.from(line).length<=120;})&&Array.from(value.join('\n')).length<=1024;
    }
    function bindingVariables(slot) {
      var project=options.getProject(),catalog=window.VibeQuestData;
      if(!project||!catalog)return [];
      return catalog.editableGameVariables(catalog.projectGameVariables(project)).filter(function(item){return slot==='text'||item.type==='boolean';});
    }
    function buttonActionVariables() {
      var project=options.getProject(),current=screen();
      if(!project||!current||!Array.isArray(project.levels))return [];
      var applicable=current.levels?.length?project.levels.filter(function(level){return current.levels.includes(level.id);}):project.levels;
      if(!applicable.length)return [];
      var declarations=applicable.map(function(level){return (level.scene?.logic?.variables||[]).filter(function(item){return item.scope==='game'&&['boolean','number','string'].includes(item.type)&&!item.typeSchema;});});
      return declarations[0].filter(function(first){return declarations.every(function(list){return list.some(function(item){return item.id===first.id&&item.type===first.type;});});}).map(function(first){
        var matching=declarations.map(function(list){return list.find(function(item){return item.id===first.id&&item.type===first.type;});});
        var constrained=matching.filter(function(item){return Array.isArray(item.options);}),values=null;
        if(first.type==='string'&&constrained.length){
          values=constrained[0].options.filter(function(value,index,array){return array.indexOf(value)===index&&constrained.every(function(item){return item.options.includes(value);});});
          if(!values.length)return null;
        }
        var initial=first.initial;
        if(first.type==='string'&&values&&!values.includes(initial))initial=values[0];
        return {id:'game:'+first.id,name:first.name,type:first.type,initial:initial,options:values};
      }).filter(Boolean).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function actionVariableList(type) {
      return buttonActionVariables().filter(function(item){return type==='toggle'?item.type==='boolean':type==='add'?item.type==='number':true;});
    }
    function literalActionValue(value,type) {
      if(type==='toggle')return value===undefined;
      if(type==='add')return typeof value==='number'&&Number.isFinite(value);
      return typeof value==='boolean'||typeof value==='string'||typeof value==='number'&&Number.isFinite(value);
    }
    function actionDraft(type,variable,value) {
      var action={type:type,variable:variable};
      if(type!=='toggle')action.value=value;
      return action;
    }
    function compatibleButtonActions(click) {
      if(click?.kind!=='actions'||!Array.isArray(click.actions)||click.actions.length<1||click.actions.length>16)return null;
      var editable=[];
      for(var index=0;index<click.actions.length;index++) {
        var action=click.actions[index];
        if(!action||!['set','add','toggle'].includes(action.type))return null;
        var variable=actionVariableList(action.type).find(function(item){return item.id===action.variable;});
        if(!variable)return null;
        if(action.type==='toggle') {
          if(variable.type!=='boolean'||action.value!==undefined)return null;
        } else if(action.type==='add') {
          if(variable.type!=='number'||!literalActionValue(action.value,action.type))return null;
        } else {
          if(typeof action.value!==variable.type||!literalActionValue(action.value,action.type))return null;
          if(variable.options&&!variable.options.includes(action.value))return null;
        }
        editable.push(actionDraft(action.type,action.variable,action.value));
      }
      return editable;
    }
    function setVariableActions(actions) {
      try {
        setError('');
        draft=designer.setButtonAction(draft,screen().id,node().id,actions.length?{kind:'actions',actions:actions}:null);
        render();
      }
      catch(error) { setError(error.message||'변수 동작을 바꾸지 못했습니다.');renderNodeFields(); }
    }
    function bindingFallback(variable) {
      var initial=JSON.parse(JSON.stringify(variable.initial));
      if(variable.type==='stringList'&&!stringListFitsUI(initial))return [];
      if(variable.type==='string'&&Array.from(initial).length>160)return '';
      return initial;
    }
    function bindingEntries(node,slot) {
      var variables=bindingVariables(slot),current=node.bindings?.[slot]?.variable||'';
      var entries=[{value:'',label:'변수 연결 없음'}];
      variables.forEach(function(item){entries.push({value:'game:'+item.id,label:item.name+' ('+item.type+')'});});
      if(current&&!entries.some(function(item){return item.value===current;}))entries.push({value:current,label:'기존 연결 유지: '+current});
      return entries;
    }
    function changeBinding(node,slot,variableRef) {
      try {
        setError('');
        if(!variableRef)draft=designer.setBinding(draft,screen().id,node.id,slot,null);
        else {
          var variable=bindingVariables(slot).find(function(item){return 'game:'+item.id===variableRef;});
          if(!variable)throw new Error('프로젝트에서 사용할 수 있는 게임 변수를 찾을 수 없습니다.');
          if(slot==='text'&&variable.type==='stringList'&&draft.version<3&&!window.confirm('문자열 목록 연결에는 Game UI 형식 3 승격이 필요합니다. 형식 3으로 승격할까요?')) { renderNodeFields();return; }
          draft=designer.setBinding(draft,screen().id,node.id,slot,{variable:variableRef,type:slot==='text'?variable.type:'boolean',fallback:bindingFallback(variable)});
        }
        render();
      } catch(error) { setError(error.message||'변수 연결을 바꾸지 못했습니다.');renderNodeFields(); }
    }
    function changeStringListFallback(node,text) {
      try {
        setError('');
        var binding=node.bindings&&node.bindings.text;
        if(!binding||binding.type!=='stringList')throw new Error('문자열 목록 연결을 찾을 수 없습니다.');
        draft=designer.setBinding(draft,screen().id,node.id,'text',{variable:binding.variable,type:binding.type,fallback:text===''?[]:text.split('\n')});
        render();
      } catch(error) { setError(error.message||'문구 기본값을 바꾸지 못했습니다.');renderNodeFields(); }
    }
    function renderNodeFields() {
      var fields=$('game-ui-node-fields'),current=screen(),selected=node();fields.replaceChildren();
      if(!current||!selected)return;
      var isRoot=selected.id===current.root;
      appendProperty(fields,'이름',textControl(selected.name,80,function (value) { selected.name=value;renderNodeSelect();renderScreenSelect(); }));
      if(!isRoot) {
        var parents=current.nodes.filter(function (item) { return item.type==='container'&&item.id!==selected.id; });
        var descendants=new Set();var changed=true;descendants.add(selected.id);
        while(changed){changed=false;current.nodes.forEach(function(item){if(descendants.has(item.parent)&&!descendants.has(item.id)){descendants.add(item.id);changed=true;}});}
        parents=parents.filter(function(item){return !descendants.has(item.id);});
        appendProperty(fields,'부모 Container',selectControl(selected.parent,parents.map(function(item){return{value:item.id,label:item.name};}),function(value){selected.parent=value;if(screen().nodes.find(function(item){return item.id===value;}).layout!=='canvas')selected.rect.anchor=[0,0],selected.rect.pivot=[0,0],selected.rect.position=[0,0];renderNodeFields();renderNodeSelect();}));
      }
      var visibleBinding=selected.bindings?.visible,enabledBinding=selected.bindings?.enabled;
      appendProperty(fields,visibleBinding?'표시 기본값':'표시',checkControl(visibleBinding?visibleBinding.fallback:selected.visible,function(value){if(visibleBinding)visibleBinding.fallback=value;else selected.visible=value;}));
      appendProperty(fields,'표시 변수',selectControl(visibleBinding?.variable||'',bindingEntries(selected,'visible'),function(value){changeBinding(selected,'visible',value);}),true);
      appendProperty(fields,enabledBinding?'활성 기본값':'활성',checkControl(enabledBinding?enabledBinding.fallback:selected.enabled,function(value){if(enabledBinding)enabledBinding.fallback=value;else selected.enabled=value;}));
      appendProperty(fields,'활성 변수',selectControl(enabledBinding?.variable||'',bindingEntries(selected,'enabled'),function(value){changeBinding(selected,'enabled',value);}),true);
      appendProperty(fields,'입력',selectControl(selected.hitTest,[{value:'none',label:'통과'},{value:'auto',label:'대상'}],function(value){selected.hitTest=value;}));
      if(!isRoot) {
        var parent=current.nodes.find(function(item){return item.id===selected.parent;}),flow=parent&&parent.layout!=='canvas';
        if(!flow) {
          appendProperty(fields,'Anchor X/Y',vectorControl(selected.rect.anchor,0,1,.01,function(value){selected.rect.anchor=value;}));
          appendProperty(fields,'Pivot X/Y',vectorControl(selected.rect.pivot,0,1,.01,function(value){selected.rect.pivot=value;}));
          appendProperty(fields,'위치 X/Y',vectorControl(selected.rect.position,-16384,16384,1,function(value){selected.rect.position=value;}));
        }
        appendProperty(fields,'크기 W/H',vectorControl(selected.rect.size,0,8192,1,function(value){selected.rect.size=value;}));
      }
      if(selected.type==='container') {
        appendProperty(fields,'배치',selectControl(selected.layout,[{value:'canvas',label:'자유 배치'},{value:'row',label:'가로 흐름'},{value:'column',label:'세로 흐름'}],function(value){selected.layout=value;if(value!=='canvas')current.nodes.filter(function(item){return item.parent===selected.id;}).forEach(function(item){item.rect.anchor=[0,0];item.rect.pivot=[0,0];item.rect.position=[0,0];});renderNodeFields();}),true);
        appendProperty(fields,'간격',numberControl(selected.gap,0,1024,1,function(value){selected.gap=value;}));
        appendProperty(fields,'안쪽 여백 상/우/하/좌',vectorControl(selected.padding,0,1024,1,function(value){selected.padding=value;}),true);
        appendProperty(fields,'배경 #RRGGBBAA',textControl(selected.background,9,function(value){selected.background=value;}),true);
        appendProperty(fields,'내용 자르기',checkControl(selected.clip,function(value){selected.clip=value;}));
      }
      if(selected.type==='text'||selected.type==='button') {
        var textBinding=selected.bindings?.text;
        appendProperty(fields,textBinding?'고정 텍스트 (연결 해제 시)':'텍스트',textControl(selected.text,1024,function(value){selected.text=value;}),true);
        appendProperty(fields,'문구 변수',selectControl(textBinding?.variable||'',bindingEntries(selected,'text'),function(value){changeBinding(selected,'text',value);}),true);
        if(textBinding?.type==='stringList')appendProperty(fields,'문구 fallback (줄마다 1개, 최대 8개)',textareaControl(textBinding.fallback.join('\n'),2048,function(value){changeStringListFallback(selected,value);}),true);
        appendProperty(fields,'글자 크기',numberControl(selected.fontSize,8,96,1,function(value){selected.fontSize=value;}));
        appendProperty(fields,'글자 색 #RRGGBBAA',textControl(selected.color,9,function(value){selected.color=value;}));
        appendProperty(fields,'정렬',selectControl(selected.align,[{value:'left',label:'왼쪽'},{value:'center',label:'가운데'},{value:'right',label:'오른쪽'}],function(value){selected.align=value;}));
        appendProperty(fields,'줄바꿈',checkControl(selected.wrap,function(value){selected.wrap=value;}));
        if(!textBinding) {
          var localized=selected.translations||{},languageEntries=localeOptions.slice();
          Object.keys(localized).forEach(function(tag){if(!languageEntries.some(function(entry){return entry.value===tag;}))languageEntries.push({value:tag,label:tag+' ('+tag+')'});});
          appendProperty(fields,'번역 언어',selectControl(selectedTranslationLocale,languageEntries,function(value){selectedTranslationLocale=value;renderNodeFields();}),true);
          appendProperty(fields,'번역 문구',textareaControl(localized[selectedTranslationLocale]||'',2048,function(value){
            try {
              setError('');
              if(draft.version<6&&!window.confirm('번역 리소스에는 Game UI 형식 6 승격이 필요합니다. 기본 문구와 기존 화면은 유지됩니다. 승격할까요?')){renderNodeFields();return;}
              draft=designer.setTranslation(draft,current.id,selected.id,selectedTranslationLocale,value);render();
            } catch(error) { setError(error.message||'번역 문구를 적용하지 못했습니다.');renderNodeFields(); }
          }),true);
          var remove=element('button','선택한 번역 삭제','inline-action');remove.type='button';remove.disabled=!Object.hasOwn(localized,selectedTranslationLocale)||saving||importing;
          remove.addEventListener('click',function(){try{setError('');draft=designer.removeTranslation(draft,current.id,selected.id,selectedTranslationLocale);render();}catch(error){setError(error.message||'번역을 삭제하지 못했습니다.');}});
          appendProperty(fields,'',remove,true);
        } else appendProperty(fields,'번역',element('p','변수 연결 시 게임의 동적 문구가 번역 문구보다 우선 표시됩니다.','field-note'),true);
      }
      if(selected.type==='button') {
        appendProperty(fields,'버튼 배경 #RRGGBBAA',textControl(selected.background,9,function(value){selected.background=value;}),true);
        var currentClick=selected.onClick,currentVariableActions=compatibleButtonActions(currentClick),currentVariableAction=currentVariableActions?.length===1?currentVariableActions[0]:null;
        var currentAction=currentClick?.kind==='intent'?'intent:'+currentClick.intent:currentClick?.kind==='screen'?'screen:'+currentClick.screenId:currentVariableActions?(currentVariableActions.length>1?'variable:sequence':'variable:'+currentVariableAction.type):(currentClick?'__keep':'__none');
        var actions=[{value:'__none',label:'동작 없음'},
          {value:'intent:newGame',label:'새 게임'},{value:'intent:pause',label:'일시 정지'},{value:'intent:resume',label:'계속하기'},
          {value:'intent:restart',label:'다시 시작'},{value:'intent:returnToTitle',label:'타이틀로 돌아가기'}];
        var destinations=draft.screens.filter(function(item){return item.role==='pause'&&item.modal;});
        destinations.forEach(function(item){actions.push({value:'screen:'+item.id,label:'화면 열기: '+item.name});});
        var variableKinds=[{type:'set',label:'변수 설정'},{type:'add',label:'숫자 더하기'},{type:'toggle',label:'불리언 반전'}];
        if(currentVariableActions?.length>1)actions.push({value:'variable:sequence',label:'변수 행동 목록 ('+currentVariableActions.length+')'});
        else variableKinds.forEach(function(item){if(actionVariableList(item.type).length||currentVariableAction?.type===item.type)actions.push({value:'variable:'+item.type,label:item.label});});
        if(currentAction.indexOf('screen:')===0&&!destinations.some(function(item){return 'screen:'+item.id===currentAction;})) {
          var existing=draft.screens.find(function(item){return 'screen:'+item.id===currentAction;});
          actions.push({value:currentAction,label:'현재 이동 대상: '+(existing?existing.name:selected.onClick.screenId)});
        }
        if(currentAction==='__keep')actions.unshift({value:'__keep',label:'기존 행동 유지 (편집할 수 없음)'});
        appendProperty(fields,'클릭 동작',selectControl(currentAction,actions,function(value){
          if(value==='__keep')return;
          if(value==='variable:sequence')return;
          try {
            setError('');
            if(value==='__none')draft=designer.setButtonAction(draft,current.id,selected.id,null);
            else if(value.indexOf('intent:')===0)draft=designer.setButtonAction(draft,current.id,selected.id,{kind:'intent',intent:value.slice(7)});
            else if(value.indexOf('screen:')===0)draft=designer.setButtonAction(draft,current.id,selected.id,{kind:'screen',screenId:value.slice(7)});
            else if(value.indexOf('variable:')===0) {
              var type=value.slice(9),available=actionVariableList(type),defaultVariable=available[0];
              if(!defaultVariable)throw new Error('이 화면에서 사용할 수 있는 게임 변수가 없습니다. 적용 레벨마다 같은 게임 변수가 선언되어야 합니다.');
              var initial=type==='toggle'?undefined:type==='add'?1:defaultVariable.initial;
              setVariableActions([actionDraft(type,defaultVariable.id,initial)]);return;
            }
            render();
          } catch(error) { setError(error.message||'버튼 동작을 바꾸지 못했습니다.');renderNodeFields(); }
        }),true);
        if(currentVariableActions) {
          currentVariableActions.forEach(function(currentAction,index){
            var variableEntries=actionVariableList(currentAction.type),currentVariable=variableEntries.find(function(item){return item.id===currentAction.variable;});
            var typeEntries=variableKinds.filter(function(item){return actionVariableList(item.type).length>0;}).map(function(item){return{value:item.type,label:item.label};});
            appendProperty(fields,'동작 '+(index+1),selectControl(currentAction.type,typeEntries,function(type){
              var available=actionVariableList(type),defaultVariable=available[0];
              if(!defaultVariable)return;
              var initial=type==='toggle'?undefined:type==='add'?1:defaultVariable.initial;
              var next=currentVariableActions.map(function(item){return actionDraft(item.type,item.variable,item.value);});
              next[index]=actionDraft(type,defaultVariable.id,initial);setVariableActions(next);
            }),true);
            appendProperty(fields,'게임 변수',selectControl(currentAction.variable,variableEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.type+')'};}),function(value){
              var variable=variableEntries.find(function(item){return item.id===value;});
              if(!variable)return;
              var initial=currentAction.type==='toggle'?undefined:currentAction.type==='add'?1:variable.initial;
              var next=currentVariableActions.map(function(item){return actionDraft(item.type,item.variable,item.value);});
              next[index]=actionDraft(currentAction.type,value,initial);setVariableActions(next);
            }),true);
            if(currentAction.type==='toggle')appendProperty(fields,'실행',element('p','버튼을 누르면 불리언 값이 반전됩니다.','field-note'),true);
            else {
              var changeValue=function(value){
                var next=currentVariableActions.map(function(item){return actionDraft(item.type,item.variable,item.value);});
                next[index]=actionDraft(currentAction.type,currentAction.variable,value);setVariableActions(next);
              };
              if(currentVariable.type==='boolean')appendProperty(fields,currentAction.type==='add'?'값':'설정 값',checkControl(currentAction.value,changeValue),true);
              else if(currentVariable.type==='number')appendProperty(fields,currentAction.type==='add'?'더할 값':'설정 값',numberControl(currentAction.value,-1000000,1000000,.1,changeValue),true);
              else if(currentVariable.options)appendProperty(fields,'설정 값',selectControl(currentAction.value,currentVariable.options.map(function(value){return{value:value,label:value};}),changeValue),true);
              else appendProperty(fields,'설정 값',textControl(currentAction.value,160,changeValue),true);
            }
            var moveUp=element('button','위로','inline-action'),moveDown=element('button','아래로','inline-action'),remove=element('button','삭제','inline-action');
            moveUp.type=moveDown.type=remove.type='button';moveUp.disabled=index===0||saving||importing;moveDown.disabled=index===currentVariableActions.length-1||saving||importing;remove.disabled=saving||importing;
            moveUp.setAttribute('aria-label','동작 '+(index+1)+' 위로');moveDown.setAttribute('aria-label','동작 '+(index+1)+' 아래로');remove.setAttribute('aria-label','동작 '+(index+1)+' 삭제');
            moveUp.addEventListener('click',function(){var next=currentVariableActions.map(function(item){return actionDraft(item.type,item.variable,item.value);});var previous=next[index-1];next[index-1]=next[index];next[index]=previous;setVariableActions(next);});
            moveDown.addEventListener('click',function(){var next=currentVariableActions.map(function(item){return actionDraft(item.type,item.variable,item.value);});var following=next[index+1];next[index+1]=next[index];next[index]=following;setVariableActions(next);});
            remove.addEventListener('click',function(){var next=currentVariableActions.filter(function(_,itemIndex){return itemIndex!==index;}).map(function(item){return actionDraft(item.type,item.variable,item.value);});setVariableActions(next);});
            appendProperty(fields,'순서',moveUp,true);appendProperty(fields,'',moveDown,true);appendProperty(fields,'',remove,true);
          });
          var addableKinds=variableKinds.filter(function(item){return actionVariableList(item.type).length>0;}),addActionType=selectControl(addableKinds[0]?.type||'',addableKinds.map(function(item){return{value:item.type,label:item.label};}),function(value){addActionType.value=value;});
          var addActionButton=element('button','행동 추가 (최대 16개)','inline-action');addActionButton.type='button';addActionButton.disabled=currentVariableActions.length>=16||!addableKinds.length||saving||importing;
          addActionButton.addEventListener('click',function(){
            var type=addActionType.value,available=actionVariableList(type),defaultVariable=available[0];
            if(!defaultVariable)return;
            var initial=type==='toggle'?undefined:type==='add'?1:defaultVariable.initial;
            setVariableActions(currentVariableActions.concat([actionDraft(type,defaultVariable.id,initial)]));
          });
          appendProperty(fields,'추가할 행동',addActionType,true);appendProperty(fields,'',addActionButton,true);
          appendProperty(fields,'실행 범위',element('p','저장 후 HTML 게임에서 실행됩니다. 실제 버튼 동작은 저장 전에 프로젝트의 행동 규칙으로 검증합니다. 제작 미리보기는 동작을 실행하지 않습니다.','field-note'),true);
        }
      }
      if(selected.type==='image') {
        var images=draft.images.map(function(image){return{value:image.id,label:image.name};});
        appendProperty(fields,'PNG 이미지',selectControl(selected.imageId,images,function(value){selected.imageId=value;}),true);
        appendProperty(fields,'맞춤',selectControl(selected.fit,[{value:'contain',label:'비율 유지'},{value:'cover',label:'채우기'},{value:'stretch',label:'늘이기'}],function(value){selected.fit=value;}));
        appendProperty(fields,'색조 #RRGGBBAA',textControl(selected.tint,9,function(value){selected.tint=value;}),true);
      }
      fields.querySelectorAll('input,select,textarea').forEach(function(control){control.disabled=saving||importing;});
      $('game-ui-delete-node').disabled=isRoot||saving||importing;
    }
    function render() {
      if(!draft)return;
      renderScreenSelect();renderPreviewLocale();renderScreenProperties();renderNodeSelect();renderNodeFields();renderPreview();
      $('game-ui-new-role').disabled=saving||importing;
      $('game-ui-add-screen').disabled=saving||importing||draft.screens.length>=16;
      $('game-ui-add-node').disabled=saving||importing||screen().nodes.length>=256;
      $('game-ui-import-image').disabled=saving||importing||draft.images.length>=64;
      $('game-ui-image-file').disabled=saving||importing;
      $('game-ui-apply').disabled=saving||importing;
      updateMenu();
    }
    function open() {
      if(!options.canEdit())return;
      editorEpoch++;importing=false;
      var project=options.getProject();if(!project||!project.levels?.length)return;
      try {
        draft=project.ui?JSON.parse(JSON.stringify(project.ui)):designer.createTitleUI();
        if(!draft.screens.length)throw new Error('Game UI에는 화면이 하나 이상 필요합니다.');
        lastImportedImageID=draft.images[0]?.id||'';
        designer.validate(draft);
        selectedScreenID=draft.screens[0].id;selectedNodeID=draft.screens[0].root;previewLocale='';selectedTranslationLocale='en';
        setError('');render();dialog.showModal();
      } catch(error) { draft=null;setError(error.message||'Game UI를 열지 못했습니다.');$('game-ui-apply').disabled=true;dialog.showModal(); }
    }
    function close() { editorEpoch++;importing=false;if(renderer){renderer.dispose();renderer=null;}draft=null;selectedScreenID='';selectedNodeID='';previewLocale='';selectedTranslationLocale='en';actionError='';previewError='';$('game-ui-image-file').value='';updateError();$('game-ui-preview').replaceChildren();updateMenu(); }
    async function apply() {
      if(!draft||saving||importing)return;
      try {
        actionError='';designer.validate(draft);saving=true;render();
        await options.save(JSON.parse(JSON.stringify(draft)));
        dialog.close();
      } catch(error) { setError(error.message||'Game UI를 저장하지 못했습니다.'); }
      finally { saving=false;render(); }
    }
    function addScreen() {
      try {
        setError('');
        if($('game-ui-new-role').value==='title'&&draft.screens.some(function(item){return item.role==='title';}))throw new Error('타이틀 화면은 하나만 둘 수 있습니다.');
        var result=designer.createScreen(draft,$('game-ui-new-role').value,'새 화면');draft=result.ui;selectedScreenID=result.screenID;selectedNodeID=draft.screens.at(-1).root;render();
      } catch(error) { setError(error.message); }
    }
    function deleteScreen() {
      var current=screen();if(!current||draft.screens.length<=1||saving||importing)return;
      try { setError('');draft=designer.deleteScreen(draft,current.id);selectedScreenID=draft.screens[0].id;selectedNodeID=draft.screens[0].root;render(); }
      catch(error) { setError(error.message); }
    }
    function addNode() {
      try {
        setError('');
        var current=screen(),parent=node();
        var parentID=parent?.type==='container'?parent.id:current.root;
        var imageID=draft.images.some(function(image){return image.id===lastImportedImageID;})?lastImportedImageID:draft.images[0]?.id;
        var result=designer.createNode(draft,selectedScreenID,$('game-ui-new-node-type').value,parentID,imageID);
        draft=result.ui;selectedNodeID=result.nodeID;render();
      } catch(error) { setError(error.message); }
    }
    function deleteNode() {
      try { setError('');draft=designer.deleteNode(draft,selectedScreenID,selectedNodeID);selectedNodeID=screen().root;render(); }
      catch(error) { setError(error.message); }
    }
    function moveNode(direction) {
      var current=screen(),selected=node();if(!current||!selected||!canMoveNode(direction))return;
      var indices=[];current.nodes.forEach(function(item,index){if(item.parent===selected.parent)indices.push(index);});
      var siblings=current.nodes.filter(function(item){return item.parent===selected.parent;}),at=siblings.findIndex(function(item){return item.id===selected.id;});
      var a=indices[at],b=indices[at+direction],temp=current.nodes[a];current.nodes[a]=current.nodes[b];current.nodes[b]=temp;render();
    }
    function imageToBase64(bytes) {
      var binary='';for(var start=0;start<bytes.length;start+=0x8000)binary+=String.fromCharCode.apply(null,bytes.subarray(start,Math.min(bytes.length,start+0x8000)));
      return btoa(binary);
    }
    async function importImage(file) {
      if(!file||!draft||saving||importing||!dialog.open)return;
      var session=editorEpoch,sourceDraft=draft;
      importing=true;
      try {
        setError('');render();
        if(file.type!=='image/png'&&!/\.png$/i.test(file.name))throw new Error('PNG 파일을 선택하세요.');
        if(file.size<24||file.size>4194304)throw new Error('PNG 파일은 1~4 MiB여야 합니다.');
        var bytes=new Uint8Array(await file.arrayBuffer()),signature=[137,80,78,71,13,10,26,10];
        if(signature.some(function(value,index){return bytes[index]!==value;})||String.fromCharCode.apply(null,bytes.subarray(12,16))!=='IHDR')throw new Error('유효한 PNG 파일이 아닙니다.');
        var view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength),width=view.getUint32(16),height=view.getUint32(20);
        if(!width||!height||width>2048||height>2048)throw new Error('PNG 한 변은 2048픽셀 이하여야 합니다.');
        var decoded=await createImageBitmap(file);
        try { if(decoded.width!==width||decoded.height!==height)throw new Error('PNG 크기 정보를 확인하세요.'); }
        finally { decoded.close(); }
        if(session!==editorEpoch||!dialog.open||draft!==sourceDraft)return;
        var name=Array.from(file.name.replace(/\.png$/i,'').trim()).slice(0,80).join('')||'가져온 이미지';
        var id='ui_image_'+crypto.randomUUID().replaceAll('-','');
        var next=JSON.parse(JSON.stringify(draft));next.images.push({id:id,name:name,png:imageToBase64(bytes)});
        designer.validate(next);draft=next;lastImportedImageID=id;render();$('game-ui-new-node-type').value='image';
      } catch(error) { if(session===editorEpoch&&dialog.open&&draft===sourceDraft)setError(error.message||'PNG를 가져오지 못했습니다.'); }
      finally { if(session===editorEpoch){importing=false;$('game-ui-image-file').value='';if(draft&&dialog.open)render();} }
    }
    function updateMenu() { var button=document.querySelector('#project-menu [data-action="game-ui"]');if(button){button.hidden=!options.getProject()?.levels?.length;button.disabled=!options.canEdit()||saving||importing;} }
    $('game-ui-screen').addEventListener('change',function(){selectedScreenID=this.value;selectedNodeID=screen().root;render();});
    $('game-ui-screen-name').addEventListener('change',function(){var current=screen();if(current){current.name=this.value;renderScreenSelect();renderPreview();}});
    $('game-ui-screen-role').addEventListener('change',function(){var current=screen();if(current){clearActionError();if(this.value==='title'&&draft.screens.some(function(item){return item.id!==current.id&&item.role==='title';})){setError('타이틀 화면은 하나만 둘 수 있습니다.');this.value=current.role;return;}current.role=this.value;renderScreenSelect();renderPreview();}});
    $('game-ui-screen-modal').addEventListener('change',function(){var current=screen();if(current){current.modal=this.checked;renderPreview();}});
    $('game-ui-node').addEventListener('change',function(){selectedNodeID=this.value;renderNodeFields();});
    $('game-ui-preview-locale').addEventListener('change',function(){previewLocale=this.value;renderPreview();});
    $('game-ui-add-screen').addEventListener('click',addScreen);
    $('game-ui-delete-screen').addEventListener('click',deleteScreen);
    $('game-ui-add-node').addEventListener('click',addNode);
    $('game-ui-delete-node').addEventListener('click',deleteNode);
    $('game-ui-move-node-up').addEventListener('click',function(){moveNode(-1);});
    $('game-ui-move-node-down').addEventListener('click',function(){moveNode(1);});
    $('game-ui-import-image').addEventListener('click',function(){$('game-ui-image-file').click();});
    $('game-ui-image-file').addEventListener('change',function(){importImage(this.files[0]);});
    $('game-ui-apply').addEventListener('click',apply);
    dialog.addEventListener('close',close);
    return {open:open,updateMenu:updateMenu};
  }
  return {create:create};
}));
