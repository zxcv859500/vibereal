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
    var actionError = '', previewError = '', lastImportedImageID = '', lastSelectedScreenID = '', lastSelectedNodeID = '';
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
        renderer=player.create(target,draft,{onSelectNode:selectPreviewNode});
        renderer.render({projections:[projection],processedSeq:0,blocksGameplay:true,visitEpoch:'designer',frame:0,resourceRevision:1,
          authoringSelection:true,selectedNode:{screenId:selectedScreenID,nodeId:selectedNodeID}},function () {});
        renderer.setLocale(previewLocale);
        previewError='';updateError();
      } catch (error) {
        target.replaceChildren();
        previewError=error.message||'게임 화면 미리보기를 만들지 못했습니다.';updateError();
      }
    }
    function selectPreviewNode(screenID,nodeID) {
      var current=draft?.screens.find(function(item){return item.id===screenID;});
      if(!current||!current.nodes.some(function(item){return item.id===nodeID;}))return;
      selectedScreenID=screenID;selectedNodeID=nodeID;lastSelectedScreenID=screenID;lastSelectedNodeID=nodeID;
      $('game-ui-screen').value=screenID;
      $('game-ui-node').value=nodeID;
      renderNodeSelect();renderNodeFields();
      renderer?.selectNode(screenID,nodeID);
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
      var current=screen(),name=$('game-ui-screen-name'),role=$('game-ui-screen-role'),modal=$('game-ui-screen-modal'),levelSelect=$('game-ui-screen-levels'),project=options.getProject();
      if(!current)return;
      name.value=current.name;role.value=current.role;modal.checked=current.modal;
      name.disabled=saving||importing;role.disabled=saving||importing;modal.disabled=saving||importing;
      levelSelect.replaceChildren();
      (project?.levels||[]).forEach(function(level){var option=element('option',level.name+' ('+level.id+')');option.value=level.id;option.selected=current.levels.includes(level.id);levelSelect.append(option);});
      current.levels.filter(function(id){return !(project?.levels||[]).some(function(level){return level.id===id;});}).forEach(function(id){var option=element('option','현재 프로젝트에 없는 레벨: '+id);option.value=id;option.selected=true;levelSelect.append(option);});
      levelSelect.disabled=saving||importing;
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
    function buttonActionVariables(scope) {
      scope=scope||'game';
      var project=options.getProject(),current=screen();
      if(!project||!current||!Array.isArray(project.levels))return [];
      var applicable=current.levels?.length?project.levels.filter(function(level){return current.levels.includes(level.id);}):project.levels;
      if(!applicable.length||current.levels?.length&&applicable.length!==current.levels.length)return [];
      var declarations=applicable.map(function(level){return (level.scene?.logic?.variables||[]).filter(function(item){return item.scope===scope&&['boolean','number','string'].includes(item.type)&&!item.typeSchema;});});
      return declarations[0].filter(function(first){return declarations.every(function(list){return list.some(function(item){return item.id===first.id&&item.type===first.type;});});}).map(function(first){
        var matching=declarations.map(function(list){return list.find(function(item){return item.id===first.id&&item.type===first.type;});});
        var constrained=matching.filter(function(item){return Array.isArray(item.options);}),values=null;
        if(first.type==='string'&&constrained.length){
          values=constrained[0].options.filter(function(value,index,array){return array.indexOf(value)===index&&constrained.every(function(item){return item.options.includes(value);});});
          if(!values.length)return null;
        }
        var initial=first.initial;
        if(first.type==='string'&&values&&!values.includes(initial))initial=values[0];
        return {id:scope+':'+first.id,name:first.name,type:first.type,initial:initial,options:values};
      }).filter(Boolean).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionCompositeVariables(scope,typeSchema) {
      scope=scope||'game';
      var project=options.getProject(),current=screen(),catalog=window.VibeValueTypes;
      if(!project||!current||!Array.isArray(project.levels)||!catalog||typeof catalog.descriptor!=='function')return [];
      var root=null,expectedSchema=typeSchema?JSON.stringify(typeSchema):null;
      if(typeSchema){try{root=catalog.descriptor(typeSchema);}catch{return [];}
        if(!root||!['array','map','record'].includes(root.kind))return [];}
      var applicable=current.levels?.length?project.levels.filter(function(level){return current.levels.includes(level.id);}):project.levels;
      if(!applicable.length||current.levels?.length&&applicable.length!==current.levels.length)return [];
      var declarations=applicable.map(function(level){return (level.scene?.logic?.variables||[]).filter(function(item){
        if(item.scope!==scope||!['array','map','record'].includes(item.type)||!item.typeSchema||item.typeSchema.root?.kind!==item.type||expectedSchema&&JSON.stringify(item.typeSchema)!==expectedSchema)return false;
        try{catalog.descriptor(item.typeSchema);return true;}catch{return false;}
      });});
      return declarations[0].filter(function(first){return declarations.every(function(list){return list.some(function(item){return item.id===first.id&&item.type===first.type&&JSON.stringify(item.typeSchema)===JSON.stringify(first.typeSchema);});});})
        .map(function(first){return{id:scope+':'+first.id,name:first.name,type:first.type,typeSchema:first.typeSchema};})
        .sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionArgumentVariables(typeSchema) {
      var current=screen(),variables=typeSchema?buttonActionCompositeVariables('game',typeSchema):buttonActionVariables('game');
      if(current?.levels?.length)variables=variables.concat(typeSchema?buttonActionCompositeVariables('level',typeSchema):buttonActionVariables('level'));
      return variables.sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionCompositeExpressionVariables() {
      var variables=buttonActionCompositeVariables('game');
      if(screen()?.levels?.length)variables=variables.concat(buttonActionCompositeVariables('level'));
      return variables.sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionExpressionVariables() {
      return buttonActionArgumentVariables().concat(buttonActionCompositeExpressionVariables()).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function compositeGetPaths(typeSchema) {
      var catalog=window.VibeValueTypes,expected;
      try{catalog.descriptor(typeSchema);expected=JSON.stringify(typeSchema);}catch{return [];}
      var paths=[];
      buttonActionCompositeExpressionVariables().forEach(function(variable){
        var root;
        try{root=catalog.descriptor(variable.typeSchema);}catch{return;}
        var steps=[],current=root;
        while(steps.length<7&&['array','map'].includes(current.kind)){
          steps.push(current.kind);
          current=current.kind==='array'?current.items:current.values;
          if(!current)return;
          if(['array','map','record'].includes(current.kind)){
            var resultSchema={version:1,root:current};
            if(JSON.stringify(resultSchema)===expected)paths.push({variable:variable,steps:steps.slice()});
          }
        }
      });
      return paths;
    }
    function compositeGetPathKey(path) { return path.variable.id+'|'+path.steps.join('/'); }
    function compositeGetSelection(value,paths) {
      var args=[],source=value;
      while(source&&typeof source==='object'&&!Array.isArray(source)&&source.kind==='operation'&&source.op==='get'&&Array.isArray(source.args)&&source.args.length===2){
        args.unshift(source.args[1]);source=source.args[0];
      }
      if(!source||typeof source!=='object'||Array.isArray(source)||source.kind!=='variable')return null;
      var path=paths.find(function(item){return item.variable.id===source.variable&&item.steps.length===args.length;});
      return path?{path:path,keys:args}:null;
    }
    function compositeGetDefaultKeys(path) {
      var project=options.getProject(),current=screen();
      if(!project||!current)return path.steps.map(function(kind){return{kind:'literal',value:kind==='array'?0:'key'};});
      var applicable=current.levels?.length?project.levels.filter(function(level){return current.levels.includes(level.id);}):project.levels;
      var parts=path.variable.id.split(':'),scope=parts[0],id=parts.slice(1).join(':'),states=applicable.map(function(level){
        return (level.scene?.logic?.variables||[]).find(function(item){return item.scope===scope&&item.id===id;})?.initial;
      });
      return path.steps.map(function(kind){
        var key=0;
        if(kind==='map'){
          var first=states[0],candidates=first&&typeof first==='object'&&!Array.isArray(first)?Object.keys(first):[];
          key=candidates.find(function(candidate){return candidate.trim()&&[...candidate].length<=64&&states.every(function(state){return state&&typeof state==='object'&&!Array.isArray(state)&&Object.hasOwn(state,candidate);});})||'key';
        }
        states=states.map(function(state){return kind==='array'?Array.isArray(state)?state[key]:null:state&&typeof state==='object'&&!Array.isArray(state)?state[key]:null;});
        return{kind:'literal',value:key};
      });
    }
    function compositeGetExpression(path,keys) {
      var value={kind:'variable',variable:path.variable.id};
      if(!Array.isArray(keys))keys=compositeGetDefaultKeys(path);
      path.steps.forEach(function(kind,index){
        var key=keys?.[index];
        if(key===undefined)key={kind:'literal',value:kind==='array'?0:''};
        value={kind:'operation',op:'get',args:[value,key]};
      });
      return value;
    }
    function buttonActionActors(parameter) {
      var project=options.getProject(),current=screen(),catalog=window.VibeComponents;
      if(!project||!current||!Array.isArray(current.levels)||!current.levels.length||!Array.isArray(project.levels)
        ||!catalog||typeof catalog.capabilities!=='function'||typeof catalog.parameterCapabilities!=='function'
        ||typeof catalog.parameterCollision!=='function'||typeof catalog.hasCollision!=='function')return [];
      var applicable=current.levels.map(function(id){return project.levels.find(function(level){return level.id===id;});});
      if(applicable.some(function(level){return !level;}))return [];
      var declarations=applicable.map(function(level){return Array.isArray(level.scene?.objects)?level.scene.objects:[];}),required=catalog.parameterCapabilities(parameter),collisionRequired=catalog.parameterCollision(parameter);
      return declarations[0].filter(function(first){
        return first&&typeof first.id==='string'&&declarations.every(function(list){
          var actor=list.find(function(item){return item?.id===first.id;});
          if(!actor)return false;
          var capabilities=catalog.capabilities(actor);
          return Array.from(required).every(function(name){return capabilities.has(name);})&&(!collisionRequired||catalog.hasCollision(actor));
        });
      }).map(function(actor){return{id:actor.id,name:actor.name||actor.id};}).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionPropertyOptions(type) {
      var catalog=window.VibeComponents;
      if(!catalog||!Array.isArray(catalog.properties)||typeof catalog.capabilities!=='function')return [];
      var candidates=catalog.properties.filter(function(item){return item.type===type;});
      return candidates.map(function(item){
        var required=item.requires?{requires:[item.requires]}:{};
        return {id:item.id,type:item.type,actors:buttonActionActors(required)};
      }).filter(function(item){return item.actors.length>0;}).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function actionVariableList(type) {
      return buttonActionVariables().filter(function(item){return type==='toggle'?item.type==='boolean':type==='add'?item.type==='number':true;});
    }
    function buttonActionSignals() {
      var project=options.getProject(),current=screen();
      if(!project||!current||!Array.isArray(project.levels)||!Array.isArray(current.levels)||!current.levels.length)return [];
      var applicable=project.levels.filter(function(level){return current.levels.includes(level.id);});
      if(!applicable.length||applicable.length!==current.levels.length)return [];
      var declarations=applicable.map(function(level){return level.scene?.logic?.signals||[];});
      return declarations[0].filter(function(first){return declarations.every(function(list){return list.some(function(item){return item.name===first.name&&item.type===first.type;});});})
        .map(function(first){return {name:first.name,type:first.type};}).sort(function(a,b){return a.name<b.name?-1:a.name>b.name?1:0;});
    }
    function buttonActionAudioAssets() {
      return (options.getProject()?.assets||[]).filter(function(item){return item?.kind==='audio'&&typeof item.id==='string'&&typeof item.name==='string';})
        .map(function(item){return{id:item.id,name:item.name};}).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function buttonActionFunctions() {
      var project=options.getProject();
      return (project?.projectFunctions||[]).filter(function(item){
        var catalog=window.VibeValueTypes;
        return item&&typeof item.id==='string'&&typeof item.name==='string'
          &&['void','boolean','number','string'].includes(item.returnType)&&!item.returnSchema
          &&Array.isArray(item.parameters)&&item.parameters.length<=8
          &&item.parameters.every(function(parameter){
            if(!parameter||typeof parameter.id!=='string'||typeof parameter.name!=='string')return false;
            if(parameter.typeSchema){
              try{return ['array','map','record'].includes(parameter.type)&&parameter.typeSchema.root?.kind===parameter.type
                &&!!catalog&&catalog.descriptor(parameter.typeSchema).kind===parameter.type;}
              catch{return false;}
            }
            return parameter.type==='actor'?buttonActionActors(parameter).length>0:['boolean','number','string'].includes(parameter.type);
          });
      }).sort(function(a,b){return a.id<b.id?-1:a.id>b.id?1:0;});
    }
    function literalActionValue(value,type) {
      if(type==='toggle')return value===undefined;
      if(type==='add')return typeof value==='number'&&Number.isFinite(value);
      return typeof value==='boolean'||typeof value==='string'||typeof value==='number'&&Number.isFinite(value);
    }
    function actionDraft(type,variable,value) {
      if(type==='emit')return {type:'emit',name:variable,payload:value};
      if(type==='call')return {type:'call',scope:'project',function:variable,arguments:(value?.arguments||[]).map(function(argument){return{parameter:argument.parameter,value:argument.value};}),...(value?.result?{result:value.result}:{})};
      if(type==='playAudio')return {type:'playAudio',audioAssetId:variable,bus:'effects'};
      var action={type:type,variable:variable};
      if(type!=='toggle')action.value=value;
      return action;
    }
    function actionTarget(action) { return action.type==='emit'?action.name:action.type==='call'?action.function:action.type==='playAudio'?action.audioAssetId:action.variable; }
    function actionValue(action) { return action.type==='emit'?action.payload:action.type==='call'?{arguments:action.arguments,result:action.result||''}:action.value; }
    function copyButtonAction(action) { return actionDraft(action.type,actionTarget(action),actionValue(action)); }
    function defaultSignalPayload(type) { return type==='boolean'?false:type==='number'?0:''; }
    function validSignalPayload(value,type) {
      return type==='boolean'?typeof value==='boolean':type==='number'?typeof value==='number'&&Number.isFinite(value)&&value>=-1000000&&value<=1000000:type==='string'?typeof value==='string'&&Array.from(value).length<=160:false;
    }
    var buttonActionExpressionOperators={
      add:{label:'더하기',inputs:['number','number'],result:'number'},subtract:{label:'빼기',inputs:['number','number'],result:'number'},
      multiply:{label:'곱하기',inputs:['number','number'],result:'number'},divide:{label:'나누기',inputs:['number','number'],result:'number'},
      modulo:{label:'나머지',inputs:['number','number'],result:'number'},min:{label:'작은 값',inputs:['number','number'],result:'number'},
      max:{label:'큰 값',inputs:['number','number'],result:'number'},negate:{label:'부호 반전',inputs:['number'],result:'number'},
      abs:{label:'절댓값',inputs:['number'],result:'number'},clamp:{label:'범위 제한',inputs:['number','number','number'],result:'number'},
      not:{label:'아님',inputs:['boolean'],result:'boolean'},and:{label:'그리고',inputs:['boolean','boolean'],result:'boolean'},
      or:{label:'또는',inputs:['boolean','boolean'],result:'boolean'},eq:{label:'같음',inputs:['scalar','same'],result:'boolean'},
      ne:{label:'다름',inputs:['scalar','same'],result:'boolean'},lt:{label:'보다 작음',inputs:['number','number'],result:'boolean'},
      lte:{label:'작거나 같음',inputs:['number','number'],result:'boolean'},gt:{label:'보다 큼',inputs:['number','number'],result:'boolean'},
      gte:{label:'크거나 같음',inputs:['number','number'],result:'boolean'},concat:{label:'문자 이어 붙이기',inputs:['string','string'],result:'string'}
    };
    function functionExpressionType(value,variables,state,depth) {
      state=state||{nodes:0};depth=depth||1;state.nodes++;
      if(depth>8||state.nodes>64)return null;
      if(value===null||typeof value==='boolean'||typeof value==='string'||typeof value==='number'){
        var literalType=typeof value;return validSignalPayload(value,literalType)?literalType:null;
      }
      if(!value||typeof value!=='object'||Array.isArray(value)||(Object.getPrototypeOf(value)!==Object.prototype&&Object.getPrototypeOf(value)!==null))return null;
      var keys=Object.keys(value);
      if(value.kind==='literal'&&keys.length===2&&keys.includes('kind')&&keys.includes('value'))return functionExpressionType(value.value,variables,state,depth+1);
      if(value.kind==='variable'&&keys.length===2&&keys.includes('kind')&&keys.includes('variable')&&typeof value.variable==='string'){
        var variable=variables.find(function(item){return item.id===value.variable;});return variable?variable.type:null;
      }
      if(value.kind==='actor'&&keys.length===2&&keys.includes('kind')&&keys.includes('actor')&&typeof value.actor==='string')
        return buttonActionActors({}).some(function(item){return item.id===value.actor;})?'actor':null;
      if(value.kind==='property'&&keys.length===3&&keys.includes('kind')&&keys.includes('property')&&keys.includes('target')
        &&typeof value.property==='string'&&value.target&&typeof value.target==='object'&&!Array.isArray(value.target)
        &&Object.getPrototypeOf(value.target)===Object.prototype&&Object.keys(value.target).length===2&&value.target.kind==='actor'&&typeof value.target.actor==='string'){
        var targetType=functionExpressionType(value.target,variables,state,depth+1);
        if(targetType!=='actor')return null;
        var property=['boolean','number','string'].flatMap(function(propertyType){return buttonActionPropertyOptions(propertyType);}).find(function(item){return item.id===value.property;});
        return property&&property.actors.some(function(actor){return actor.id===value.target.actor;})?property.type:null;
      }
      if(value.kind!=='operation'||keys.length!==3||!keys.includes('kind')||!keys.includes('op')||!keys.includes('args')||!Array.isArray(value.args))return null;
      if(!Object.hasOwn(buttonActionExpressionOperators,value.op))return null;
      var spec=buttonActionExpressionOperators[value.op];
      if(value.args.length!==spec.inputs.length)return null;
      var types=value.args.map(function(argument){return functionExpressionType(argument,variables,state,depth+1);});
      if(types.some(function(type){return !type;}))return null;
      for(var index=0;index<types.length;index++){
        var expected=spec.inputs[index];
        if(expected==='scalar'&&!['boolean','number','string'].includes(types[index]))return null;
        if(expected==='same'&&types[index]!==types[0])return null;
        if(expected!=='scalar'&&expected!=='same'&&types[index]!==expected)return null;
      }
      return spec.result;
    }
    function validFunctionArgument(value,type,variables,actors,typeSchema) {
      if(typeSchema){
        if(!value||typeof value!=='object'||Array.isArray(value))return false;
        if(value.kind==='literal'&&Object.keys(value).length===2&&Object.hasOwn(value,'value')){
          try{window.VibeValueTypes.validate(value.value,typeSchema);return true;}catch{return false;}
        }
        if(value.kind==='operation'){
          if(!window.VibeValueTypes?.compositeGetOnly?.(value))return false;
          var result=window.VibeValueTypes.compositeExpressionSchema(value,buttonActionExpressionVariables());
          return !!result&&JSON.stringify(result)===JSON.stringify(typeSchema);
        }
        if(value.kind!=='variable'||typeof value.variable!=='string'||Object.keys(value).length!==2)return false;
        var composite=variables.find(function(item){return item.id===value.variable;});
        return !!composite&&composite.type===type&&composite.typeSchema&&JSON.stringify(composite.typeSchema)===JSON.stringify(typeSchema);
      }
      if(type==='actor')return !!value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='actor'&&typeof value.actor==='string'
        &&Object.keys(value).length===2&&actors.some(function(item){return item.id===value.actor;});
      return functionExpressionType(value,variables)===type;
    }
    function defaultCompositeLiteral(type) {
      if(type.kind==='boolean')return false;
      if(type.kind==='number')return 0;
      if(type.kind==='string')return '';
      if(type.kind==='actor')return null;
      if(type.kind==='array')return [];
      if(type.kind==='map')return {};
      if(type.kind==='record'){
        var record={};
        type.fields.forEach(function(field){Object.defineProperty(record,field.name,{value:defaultCompositeLiteral(field.type),enumerable:true,writable:true,configurable:true});});
        return record;
      }
      throw new Error('지원하지 않는 복합 값 타입입니다.');
    }
    function renderCompositeLiteralEditor(fields,value,type,caption,change,depth) {
      depth=depth||1;
      if(depth>8)return;
      var labelText='복합 literal · '+caption;
      if(type.kind==='boolean'){
        appendProperty(fields,labelText,checkControl(value,change),true);return;
      }
      if(type.kind==='number'){
        appendProperty(fields,labelText,numberControl(value,-1000000,1000000,.1,change),true);return;
      }
      if(type.kind==='string'){
        appendProperty(fields,labelText,textControl(value,320,change),true);return;
      }
      if(type.kind==='actor'){
        appendProperty(fields,labelText,element('p',value===null?'null (빈 actor 참조)':'기존 actor 참조 · '+(value.actorId||'식별자 없음'),'field-note'),true);return;
      }
      if(type.kind==='array'){
        value.forEach(function(item,index){
          renderCompositeLiteralEditor(fields,item,type.items,caption+' · 항목 '+(index+1),function(nextItem){
            var next=value.slice();next[index]=nextItem;change(next);
          },depth+1);
          var remove=element('button','항목 '+(index+1)+' 삭제','inline-action');remove.type='button';remove.setAttribute('aria-label','복합 literal '+caption+' 항목 '+(index+1)+' 삭제');
          remove.disabled=saving||importing;
          remove.addEventListener('click',function(){change(value.filter(function(_,itemIndex){return itemIndex!==index;}));});
          appendProperty(fields,'',remove,true);
        });
        var addItem=element('button','배열 항목 추가 · '+caption,'inline-action');addItem.type='button';
        addItem.disabled=saving||importing||value.length>=window.VibeValueTypes.limits.maxElements;
        addItem.addEventListener('click',function(){change(value.concat([defaultCompositeLiteral(type.items)]));});
        appendProperty(fields,'',addItem,true);return;
      }
      if(type.kind==='map'){
        var entries=Object.keys(value);
        entries.forEach(function(key,index){
          appendProperty(fields,'맵 키 · '+caption+' · 항목 '+(index+1),textControl(key,window.VibeValueTypes.limits.maxKeyLength*2,function(nextKey){
            if(nextKey!==key&&Object.hasOwn(value,nextKey)){change(value);return;}
            var next={};
            entries.forEach(function(existing){Object.defineProperty(next,existing===key?nextKey:existing,{value:value[existing],enumerable:true,writable:true,configurable:true});});
            change(next);
          }),true);
          renderCompositeLiteralEditor(fields,value[key],type.values,caption+' · '+key,function(nextValue){
            var next={};entries.forEach(function(existing){Object.defineProperty(next,existing,{value:existing===key?nextValue:value[existing],enumerable:true,writable:true,configurable:true});});change(next);
          },depth+1);
          var remove=element('button','맵 항목 '+(index+1)+' 삭제','inline-action');remove.type='button';remove.setAttribute('aria-label','복합 literal '+caption+' 맵 항목 '+(index+1)+' 삭제');
          remove.disabled=saving||importing;
          remove.addEventListener('click',function(){var next={};entries.filter(function(existing){return existing!==key;}).forEach(function(existing){Object.defineProperty(next,existing,{value:value[existing],enumerable:true,writable:true,configurable:true});});change(next);});
          appendProperty(fields,'',remove,true);
        });
        var addEntry=element('button','맵 항목 추가 · '+caption,'inline-action');addEntry.type='button';
        addEntry.disabled=saving||importing||entries.length>=window.VibeValueTypes.limits.maxElements;
        addEntry.addEventListener('click',function(){
          var key='key',suffix=1;while(Object.hasOwn(value,key))key='key'+(++suffix);
          var next={};entries.forEach(function(existing){Object.defineProperty(next,existing,{value:value[existing],enumerable:true,writable:true,configurable:true});});
          Object.defineProperty(next,key,{value:defaultCompositeLiteral(type.values),enumerable:true,writable:true,configurable:true});change(next);
        });
        appendProperty(fields,'',addEntry,true);return;
      }
      if(type.kind==='record'){
        type.fields.forEach(function(field){
          renderCompositeLiteralEditor(fields,value[field.name],field.type,caption+' · '+field.name,function(nextValue){
            var next=JSON.parse(JSON.stringify(value));Object.defineProperty(next,field.name,{value:nextValue,enumerable:true,writable:true,configurable:true});change(next);
          },depth+1);
        });
      }
    }
    function expressionInputKind(value) { return value&&typeof value==='object'&&!Array.isArray(value)?value.kind==='variable'?value.variable?.startsWith('level:')?'levelVariable':'variable':['operation','property'].includes(value.kind)?value.kind==='property'?'property':'expression':'literal':'literal'; }
    function expressionLiteralValue(value) { return value&&typeof value==='object'&&!Array.isArray(value)&&value.kind==='literal'?value.value:value; }
    function functionExpressionOperators(type) { return Object.keys(buttonActionExpressionOperators).filter(function(op){return buttonActionExpressionOperators[op].result===type;}).map(function(op){return{value:op,label:buttonActionExpressionOperators[op].label};}); }
    function defaultExpressionForOperator(op,comparisonType) {
      var spec=buttonActionExpressionOperators[op],sameType=comparisonType||'number';
      return {kind:'operation',op:op,args:spec.inputs.map(function(type){return defaultSignalPayload(type==='scalar'||type==='same'?sameType:type);})};
    }
    function renderCompositeGetResult(fields,value,caption,change,paths) {
      var selection=compositeGetSelection(value,paths)||{path:paths[0],keys:[]};
      var selectedPath=paths.find(function(path){return compositeGetPathKey(path)===compositeGetPathKey(selection.path);});
      if(!selectedPath)return;
      if(selectedPath!==selection.path)selection={path:selectedPath,keys:[]};
      appendProperty(fields,'복합 결과 경로 · '+caption,selectControl(compositeGetPathKey(selection.path),paths.map(function(path){
        return{value:compositeGetPathKey(path),label:path.variable.name+' · '+path.steps.map(function(kind){return kind==='array'?'배열':'맵';}).join(' → ')};
      }),function(next){
        var path=paths.find(function(item){return compositeGetPathKey(item)===next;});
        if(path)change(compositeGetExpression(path,null));
      }),true);
      selection.path.steps.forEach(function(kind,index){
        var expected=kind==='array'?'number':'string',key=selection.keys[index];
        var variables=buttonActionArgumentVariables().filter(function(item){return item.type===expected;});
        var currentVariable=key?.kind==='variable'?variables.find(function(item){return item.id===key.variable;}):null;
        var keyOptions=[{value:'literal',label:kind==='array'?'직접 인덱스':'직접 키'}].concat(variables.map(function(item){return{value:item.id,label:(item.id.startsWith('level:')?'레벨 변수 · ':'게임 변수 · ')+item.name};}));
        var keySource=currentVariable?currentVariable.id:'literal';
        appendProperty(fields,(kind==='array'?'인덱스 입력':'키 입력')+' · '+caption+' · '+(index+1),selectControl(keySource,keyOptions,function(next){
          var chosen=variables.find(function(item){return item.id===next;});
          var nextKey=chosen?{kind:'variable',variable:chosen.id}:compositeGetDefaultKeys(selection.path)[index];
          var nextKeys=selection.keys.slice();nextKeys[index]=nextKey;
          change(compositeGetExpression(selection.path,nextKeys));
        }),true);
        if(currentVariable){
          appendProperty(fields,(expected==='number'?'인덱스 숫자 변수':'키 문자열 변수')+' · '+caption+' · '+(index+1),selectControl(currentVariable.id,variables.map(function(item){return{value:item.id,label:item.name+' ('+item.id.split(':')[0]+')'};}),function(next){
            if(!variables.some(function(item){return item.id===next;}))return;
            var nextKeys=selection.keys.slice();nextKeys[index]={kind:'variable',variable:next};change(compositeGetExpression(selection.path,nextKeys));
          }),true);
        }else if(expected==='number'){
          var number=expressionLiteralValue(key);if(typeof number!=='number'||!Number.isFinite(number))number=0;
          appendProperty(fields,'배열 인덱스 · '+caption+' · '+(index+1),numberControl(number,0,1000000,1,function(next){
            var nextKeys=selection.keys.slice();nextKeys[index]={kind:'literal',value:Math.floor(next)};change(compositeGetExpression(selection.path,nextKeys));
          }),true);
        }else{
          var text=expressionLiteralValue(key);if(typeof text!=='string')text='';
          appendProperty(fields,'맵 키 · '+caption+' · '+(index+1),textControl(text,64,function(next){
            var nextKeys=selection.keys.slice();nextKeys[index]={kind:'literal',value:next};change(compositeGetExpression(selection.path,nextKeys));
          }),true);
        }
      });
      appendProperty(fields,'',element('small','get를 평가할 때 배열 인덱스는 범위 안의 정수여야 하고 맵 키가 현재 값에 있어야 합니다.'),'span-two');
    }
    function functionExpressionNodeCount(value) {
      if(!value||typeof value!=='object'||Array.isArray(value))return 1;
      if(value.kind==='operation'&&Array.isArray(value.args))return 1+value.args.reduce(function(total,item){return total+functionExpressionNodeCount(item);},0);
      if(value.kind==='property')return 1+functionExpressionNodeCount(value.target);
      return value.kind==='literal'&&Object.hasOwn(value,'value')?1+functionExpressionNodeCount(value.value):1;
    }
    function functionExpressionCandidateFits(root,current,candidate) { return functionExpressionNodeCount(root)-functionExpressionNodeCount(current)+functionExpressionNodeCount(candidate)<=64; }
    function defaultFunctionExpression(type) { return defaultExpressionForOperator(type==='number'?'add':type==='boolean'?'not':'concat'); }
    function expressionComparisonType(expression,variables) {
      var candidate=expression?.op==='eq'||expression?.op==='ne'?functionExpressionType(expression.args?.[0],variables):null;
      return ['boolean','number','string'].includes(candidate)?candidate:'number';
    }
    function expressionOperatorInputs(op,expression,variables) {
      var inputs=buttonActionExpressionOperators[op]?.inputs||[];
      if(op==='eq'||op==='ne')return inputs.map(function(){return expressionComparisonType(expression,variables);});
      return inputs;
    }
    function renderFunctionArgumentValue(fields,value,type,caption,change,depth,rootValue,typeSchema) {
      if(typeSchema){
        var compositeRoot=window.VibeValueTypes.descriptor(typeSchema),compositeVariables=buttonActionArgumentVariables(typeSchema),gameCompositeVariables=compositeVariables.filter(function(item){return item.id.startsWith('game:');}),levelCompositeVariables=compositeVariables.filter(function(item){return item.id.startsWith('level:');});
        var getPaths=compositeGetPaths(typeSchema),compositeSource=expressionInputKind(value),compositeSources=[{value:'literal',label:'직접 값'}];
        if(gameCompositeVariables.length)compositeSources.push({value:'variable',label:'게임 변수'});
        if(levelCompositeVariables.length)compositeSources.push({value:'levelVariable',label:'레벨 변수'});
        if(getPaths.length||compositeSource==='expression')compositeSources.push({value:'expression',label:'복합 get 결과'});
        appendProperty(fields,'인자 입력 · '+caption,selectControl(compositeSource,compositeSources,function(next){
          var selected=next==='levelVariable'?levelCompositeVariables:gameCompositeVariables;
          if(next==='literal')change({kind:'literal',value:defaultCompositeLiteral(compositeRoot)});
          else if((next==='variable'||next==='levelVariable')&&selected.length)change({kind:'variable',variable:selected[0].id});
          else if(next==='expression'&&getPaths.length)change(compositeGetExpression(getPaths[0],null));
        }),true);
        if(compositeSource==='literal'){
          var commitCompositeLiteral=function(nextValue){
            try{window.VibeValueTypes.validate(nextValue,typeSchema);change({kind:'literal',value:nextValue});}
            catch(error){setError(error.message||'복합 literal을 바꾸지 못했습니다.');renderNodeFields();}
          };
          renderCompositeLiteralEditor(fields,value.value,compositeRoot,caption,commitCompositeLiteral);
          return;
        }
        if(compositeSource==='expression'){
          renderCompositeGetResult(fields,value,caption,change,getPaths);
          return;
        }
        var selectedCompositeVariables=compositeSource==='levelVariable'?levelCompositeVariables:gameCompositeVariables;
        appendProperty(fields,(compositeSource==='levelVariable'?'레벨 변수 · ':'게임 변수 · ')+caption,selectControl(value.variable,selectedCompositeVariables.map(function(item){return{value:item.id,label:item.name+' ('+item.type+')'};}),function(next){
          if(selectedCompositeVariables.some(function(item){return item.id===next;}))change({kind:'variable',variable:next});
        }),true);
        return;
      }
      depth=depth||0;
      rootValue=rootValue===undefined?value:rootValue;
      var variables=buttonActionArgumentVariables().filter(function(item){return item.type===type;}),source=expressionInputKind(value);
      var gameVariables=variables.filter(function(item){return item.id.startsWith('game:');}),levelVariables=variables.filter(function(item){return item.id.startsWith('level:');});
      var propertyOptions=buttonActionPropertyOptions(type);
      var firstProperty=propertyOptions[0],firstPropertyActor=firstProperty?.actors[0];
      var defaultPropertyExpression=firstProperty&&firstPropertyActor?{kind:'property',property:firstProperty.id,target:{kind:'actor',actor:firstPropertyActor.id}}:null;
      var sourceOptions=[{value:'literal',label:'직접 값'}];
      if(gameVariables.length)sourceOptions.push({value:'variable',label:'게임 변수'});
      if(levelVariables.length)sourceOptions.push({value:'levelVariable',label:'레벨 변수'});
      var defaultExpression=defaultFunctionExpression(type);
      if(depth<7&&functionExpressionCandidateFits(rootValue,value,defaultExpression)||source==='expression')sourceOptions.push({value:'expression',label:'수식'});
      if(source==='property'||depth<7&&defaultPropertyExpression&&functionExpressionCandidateFits(rootValue,value,defaultPropertyExpression))sourceOptions.push({value:'property',label:'액터 속성'});
      appendProperty(fields,(depth===0?'인자 입력 · ':'수식 입력 · ')+caption,selectControl(source,sourceOptions,function(next){
        var nextVariables=next==='levelVariable'?levelVariables:gameVariables;
        var property=propertyOptions[0],actor=property?.actors[0];
        change(next==='variable'||next==='levelVariable'?{kind:'variable',variable:nextVariables[0].id}:next==='expression'?defaultExpression:next==='property'&&property&&actor?{kind:'property',property:property.id,target:{kind:'actor',actor:actor.id}}:defaultSignalPayload(type));
      }),true);
      if(source==='variable'||source==='levelVariable'){
        var selectedVariables=source==='levelVariable'?levelVariables:gameVariables;
        appendProperty(fields,(source==='levelVariable'?'레벨 변수 · ':'게임 변수 · ')+caption,selectControl(value.variable,selectedVariables.map(function(item){return{value:item.id,label:item.name+' ('+item.type+')'};}),function(next){change({kind:'variable',variable:next});}),true);
        return;
      }
      if(source==='literal'){
        var literal=expressionLiteralValue(value);
        if(type==='boolean')appendProperty(fields,'수식 값 · '+caption,checkControl(literal,change),true);
        else if(type==='number')appendProperty(fields,'수식 값 · '+caption,numberControl(literal,-1000000,1000000,.1,change),true);
        else appendProperty(fields,'수식 값 · '+caption,textControl(literal,160,change),true);
        return;
      }
      if(source==='property'){
        var selectedProperty=propertyOptions.find(function(item){return item.id===value.property;}),propertyActors=selectedProperty?.actors||[];
        appendProperty(fields,'액터 속성 · '+caption,selectControl(value.property,propertyOptions.map(function(item){return{value:item.id,label:item.id};}),function(propertyID){
          var nextProperty=propertyOptions.find(function(item){return item.id===propertyID;}),nextActor=nextProperty?.actors.find(function(item){return item.id===value.target?.actor;})||nextProperty?.actors[0];
          if(nextProperty&&nextActor)change({kind:'property',property:nextProperty.id,target:{kind:'actor',actor:nextActor.id}});
        }),true);
        appendProperty(fields,'속성 대상 · '+caption,selectControl(value.target?.actor,propertyActors.map(function(item){return{value:item.id,label:item.name+' ('+item.id+')'};}),function(actorID){
          if(selectedProperty?.actors.some(function(item){return item.id===actorID;}))change({kind:'property',property:selectedProperty.id,target:{kind:'actor',actor:actorID}});
        }),true);
        return;
      }
      var comparison=expressionComparisonType(value,variables);
      var operatorChoices=functionExpressionOperators(type).filter(function(item){return functionExpressionCandidateFits(rootValue,value,defaultExpressionForOperator(item.value,comparison));});
      appendProperty(fields,'수식 연산 · '+caption,selectControl(value.op,operatorChoices,function(op){change(defaultExpressionForOperator(op,comparison));}),true);
      if(value.op==='eq'||value.op==='ne'){
        appendProperty(fields,'비교 타입 · '+caption,selectControl(comparison,[{value:'boolean',label:'참/거짓'},{value:'number',label:'숫자'},{value:'string',label:'문자열'}],function(next){change(defaultExpressionForOperator(value.op,next));}),true);
      }
      var inputs=expressionOperatorInputs(value.op,value,variables);
      inputs.forEach(function(inputType,index){
        renderFunctionArgumentValue(fields,value.args[index],inputType,caption+' · 피연산자 '+(index+1),function(next){
          var args=value.args.slice();args[index]=next;change({kind:'operation',op:value.op,args:args});
        },depth+1,rootValue);
      });
    }
    function defaultFunctionArguments(fn) { return fn.parameters.map(function(parameter){
      var actor=parameter.type==='actor'?buttonActionActors(parameter)[0]:null;
      var composite=parameter.typeSchema?buttonActionArgumentVariables(parameter.typeSchema)[0]:null;
      return{parameter:parameter.id,value:actor?{kind:'actor',actor:actor.id}:composite?{kind:'variable',variable:composite.id}:parameter.typeSchema?{kind:'literal',value:defaultCompositeLiteral(window.VibeValueTypes.descriptor(parameter.typeSchema))}:defaultSignalPayload(parameter.type)};
    }); }
    function functionResultVariables(fn) { return actionVariableList('set').filter(function(item){return item.type===fn.returnType;}); }
    function buttonActionAvailable(type) { return type==='emit'?buttonActionSignals().length>0:type==='call'?buttonActionFunctions().length>0:type==='playAudio'?buttonActionAudioAssets().length>0:actionVariableList(type).length>0; }
    function compatibleButtonActions(click) {
      if(click?.kind!=='actions'||!Array.isArray(click.actions)||click.actions.length<1||click.actions.length>16)return null;
      var editable=[];
      for(var index=0;index<click.actions.length;index++) {
        var action=click.actions[index];
        if(!action)return null;
        if(action.type==='playAudio') {
          if(!buttonActionAudioAssets().some(function(item){return item.id===action.audioAssetId;})||action.loop===true||(action.bus!==undefined&&action.bus!=='effects'))return null;
          editable.push(actionDraft('playAudio',action.audioAssetId));
          continue;
        }
        if(action.type==='call') {
          var fn=buttonActionFunctions().find(function(item){return item.id===action.function;});
          if(action.scope!=='project'||!fn||!Array.isArray(action.arguments)||action.arguments.length!==fn.parameters.length)return null;
          if(fn.returnType==='void'?Object.hasOwn(action,'result'):Object.hasOwn(action,'result')&&(typeof action.result!=='string'||!action.result||!functionResultVariables(fn).some(function(item){return item.id===action.result;})))return null;
          var args=new Map();
          for(var argIndex=0;argIndex<action.arguments.length;argIndex++) {
            var argument=action.arguments[argIndex];
            if(!argument||typeof argument.parameter!=='string'||args.has(argument.parameter)||!Object.hasOwn(argument,'value')||!fn.parameters.some(function(parameter){return parameter.id===argument.parameter;}))return null;
            args.set(argument.parameter,argument.value);
          }
          if(!fn.parameters.every(function(parameter){return args.has(parameter.id)&&validFunctionArgument(args.get(parameter.id),parameter.type,buttonActionArgumentVariables(parameter.typeSchema),buttonActionActors(parameter),parameter.typeSchema);}))return null;
          editable.push(actionDraft('call',fn.id,{arguments:fn.parameters.map(function(parameter){return{parameter:parameter.id,value:args.get(parameter.id)};}),result:action.result||''}));
          continue;
        }
        if(action.type==='emit') {
          var signal=buttonActionSignals().find(function(item){return item.name===action.name;});
          if(!signal||!validSignalPayload(action.payload,signal.type))return null;
          editable.push(actionDraft('emit',action.name,action.payload));
          continue;
        }
        if(!['set','add','toggle'].includes(action.type))return null;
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
    function setButtonActions(actions) {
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
        var currentClick=selected.onClick,currentButtonActions=compatibleButtonActions(currentClick),currentButtonAction=currentButtonActions?.length===1?currentButtonActions[0]:null;
        var currentAction=currentClick?.kind==='intent'?'intent:'+currentClick.intent:currentClick?.kind==='screen'?'screen:'+currentClick.screenId:currentButtonActions?(currentButtonActions.length>1?'variable:sequence':'variable:'+currentButtonAction.type):(currentClick?'__keep':'__none');
        var actions=[{value:'__none',label:'동작 없음'},
          {value:'intent:newGame',label:'새 게임'},{value:'intent:pause',label:'일시 정지'},{value:'intent:resume',label:'계속하기'},
          {value:'intent:restart',label:'다시 시작'},{value:'intent:returnToTitle',label:'타이틀로 돌아가기'}];
        var destinations=draft.screens.filter(function(item){return item.role==='pause'&&item.modal;});
        destinations.forEach(function(item){actions.push({value:'screen:'+item.id,label:'화면 열기: '+item.name});});
        var buttonActionKinds=[{type:'set',label:'변수 설정'},{type:'add',label:'숫자 더하기'},{type:'toggle',label:'불리언 반전'},{type:'emit',label:'신호 보내기'},{type:'call',label:'프로젝트 함수 호출'},{type:'playAudio',label:'WAV 효과음 재생'}];
        if(currentButtonActions?.length>1)actions.push({value:'variable:sequence',label:'행동 목록 ('+currentButtonActions.length+')'});
        else buttonActionKinds.forEach(function(item){if(buttonActionAvailable(item.type)||currentButtonAction?.type===item.type)actions.push({value:'variable:'+item.type,label:item.label});});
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
              var type=value.slice(9);
              if(type==='emit') {
                var defaultSignal=buttonActionSignals()[0];
                if(!defaultSignal)throw new Error('신호를 보내려면 적용 레벨을 선택하고 각 레벨에 같은 타입의 신호를 선언하세요.');
                setButtonActions([actionDraft('emit',defaultSignal.name,defaultSignalPayload(defaultSignal.type))]);return;
              }
              if(type==='call') {
                var defaultFunction=buttonActionFunctions()[0];
                if(!defaultFunction)throw new Error('프로젝트 공용 함수에 boolean·number·string 인자만 사용할 수 있습니다.');
                setButtonActions([actionDraft('call',defaultFunction.id,{arguments:defaultFunctionArguments(defaultFunction),result:''})]);return;
              }
              if(type==='playAudio') {
                var defaultAudio=buttonActionAudioAssets()[0];
                if(!defaultAudio)throw new Error('먼저 프로젝트 메뉴에서 WAV 오디오 에셋을 가져오세요.');
                setButtonActions([actionDraft('playAudio',defaultAudio.id)]);return;
              }
              var available=actionVariableList(type),defaultVariable=available[0];
              if(!defaultVariable)throw new Error('이 화면에서 사용할 수 있는 게임 변수가 없습니다. 적용 레벨마다 같은 게임 변수가 선언되어야 합니다.');
              var initial=type==='toggle'?undefined:type==='add'?1:defaultVariable.initial;
              setButtonActions([actionDraft(type,defaultVariable.id,initial)]);return;
            }
            render();
          } catch(error) { setError(error.message||'버튼 동작을 바꾸지 못했습니다.');renderNodeFields(); }
        }),true);
        if(currentButtonActions) {
          function replaceAction(index,type,target,value) {
            var next=currentButtonActions.map(copyButtonAction);next[index]=actionDraft(type,target,value);setButtonActions(next);
          }
          currentButtonActions.forEach(function(currentAction,index){
            var signalEntries=buttonActionSignals(),currentSignal=currentAction.type==='emit'?signalEntries.find(function(item){return item.name===currentAction.name;}):null;
            var audioEntries=buttonActionAudioAssets();
            var variableEntries=currentAction.type==='emit'?[]:actionVariableList(currentAction.type),currentVariable=currentAction.type==='emit'?null:variableEntries.find(function(item){return item.id===currentAction.variable;});
            var typeEntries=buttonActionKinds.filter(function(item){return buttonActionAvailable(item.type);}).map(function(item){return{value:item.type,label:item.label};});
            appendProperty(fields,'동작 '+(index+1),selectControl(currentAction.type,typeEntries,function(type){
              if(type==='emit') {
                var signal=buttonActionSignals()[0];if(signal)replaceAction(index,'emit',signal.name,defaultSignalPayload(signal.type));
                return;
              }
              if(type==='call') {
                var fn=buttonActionFunctions()[0];if(fn)replaceAction(index,'call',fn.id,{arguments:defaultFunctionArguments(fn),result:''});
                return;
              }
              if(type==='playAudio') {
                var audio=buttonActionAudioAssets()[0];if(audio)replaceAction(index,'playAudio',audio.id);return;
              }
              var available=actionVariableList(type),defaultVariable=available[0];
              if(defaultVariable)replaceAction(index,type,defaultVariable.id,type==='toggle'?undefined:type==='add'?1:defaultVariable.initial);
            }),true);
            if(currentAction.type==='emit') {
              appendProperty(fields,'신호',selectControl(currentAction.name,signalEntries.map(function(item){return{value:item.name,label:item.name+' ('+item.type+')'};}),function(value){
                var signal=signalEntries.find(function(item){return item.name===value;});
                if(signal)replaceAction(index,'emit',signal.name,defaultSignalPayload(signal.type));
              }),true);
            } else if(currentAction.type==='playAudio') {
              appendProperty(fields,'WAV 효과음',selectControl(currentAction.audioAssetId,audioEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.id+')'};}),function(value){
                if(audioEntries.some(function(item){return item.id===value;}))replaceAction(index,'playAudio',value);
              }),true);
              appendProperty(fields,'재생 방식',element('p','버튼을 누를 때 effects 버스로 한 번 재생합니다.','field-note'),true);
            } else if(currentAction.type==='call') {
              var functionEntries=buttonActionFunctions(),currentFunction=functionEntries.find(function(item){return item.id===currentAction.function;});
              appendProperty(fields,'프로젝트 함수',selectControl(currentAction.function,functionEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.parameters.length+'개 인자)'};}),function(value){
                var fn=functionEntries.find(function(item){return item.id===value;});
                if(fn)replaceAction(index,'call',fn.id,{arguments:defaultFunctionArguments(fn),result:''});
              }),true);
              currentFunction.parameters.forEach(function(parameter){
                var argument=currentAction.arguments.find(function(item){return item.parameter===parameter.id;});
                var changeArgument=function(value){
                  var next=currentAction.arguments.map(function(item){return{parameter:item.parameter,value:item.value};});
                  var target=next.find(function(item){return item.parameter===parameter.id;});
                  target.value=value;replaceAction(index,'call',currentAction.function,{arguments:next,result:currentAction.result||''});
                };
                if(parameter.type==='actor') {
                  var actorEntries=buttonActionActors(parameter);
                  appendProperty(fields,'액터 · '+parameter.name,selectControl(argument.value.actor,actorEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.id+')'};}),function(value){
                    changeArgument({kind:'actor',actor:value});
                  }),true);
                  return;
                }
                renderFunctionArgumentValue(fields,argument.value,parameter.type,parameter.name,changeArgument,0,undefined,parameter.typeSchema);
              });
              if(currentFunction.returnType!=='void') {
                var resultEntries=functionResultVariables(currentFunction);
                appendProperty(fields,'반환값 저장',selectControl(currentAction.result||'',[{value:'',label:'반환값 버리기'}].concat(resultEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.type+')'};})),function(value){
                  replaceAction(index,'call',currentAction.function,{arguments:currentAction.arguments,result:value});
                }),true);
              }
            } else {
              appendProperty(fields,'게임 변수',selectControl(currentAction.variable,variableEntries.map(function(item){return{value:item.id,label:item.name+' ('+item.type+')'};}),function(value){
                var variable=variableEntries.find(function(item){return item.id===value;});
                if(variable)replaceAction(index,currentAction.type,value,currentAction.type==='toggle'?undefined:currentAction.type==='add'?1:variable.initial);
              }),true);
            }
            if(currentAction.type==='toggle')appendProperty(fields,'실행',element('p','버튼을 누르면 불리언 값이 반전됩니다.','field-note'),true);
            else {
              var valueType=currentAction.type==='emit'?currentSignal?.type:currentVariable?.type;
              var changeValue=function(value){replaceAction(index,currentAction.type,actionTarget(currentAction),value);};
              if(valueType==='boolean')appendProperty(fields,currentAction.type==='emit'?'전달 값':'설정 값',checkControl(actionValue(currentAction),changeValue),true);
              else if(valueType==='number')appendProperty(fields,currentAction.type==='emit'?'전달 값':currentAction.type==='add'?'더할 값':'설정 값',numberControl(actionValue(currentAction),-1000000,1000000,.1,changeValue),true);
              else if(currentVariable?.options)appendProperty(fields,'설정 값',selectControl(actionValue(currentAction),currentVariable.options.map(function(value){return{value:value,label:value};}),changeValue),true);
              else appendProperty(fields,currentAction.type==='emit'?'전달 값':'설정 값',textControl(actionValue(currentAction),160,changeValue),true);
            }
            var moveUp=element('button','위로','inline-action'),moveDown=element('button','아래로','inline-action'),remove=element('button','삭제','inline-action');
            moveUp.type=moveDown.type=remove.type='button';moveUp.disabled=index===0||saving||importing;moveDown.disabled=index===currentButtonActions.length-1||saving||importing;remove.disabled=saving||importing;
            moveUp.setAttribute('aria-label','동작 '+(index+1)+' 위로');moveDown.setAttribute('aria-label','동작 '+(index+1)+' 아래로');remove.setAttribute('aria-label','동작 '+(index+1)+' 삭제');
            moveUp.addEventListener('click',function(){var next=currentButtonActions.map(copyButtonAction);var previous=next[index-1];next[index-1]=next[index];next[index]=previous;setButtonActions(next);});
            moveDown.addEventListener('click',function(){var next=currentButtonActions.map(copyButtonAction);var following=next[index+1];next[index+1]=next[index];next[index]=following;setButtonActions(next);});
            remove.addEventListener('click',function(){var next=currentButtonActions.filter(function(_,itemIndex){return itemIndex!==index;}).map(copyButtonAction);setButtonActions(next);});
            appendProperty(fields,'순서',moveUp,true);appendProperty(fields,'',moveDown,true);appendProperty(fields,'',remove,true);
          });
          var addableKinds=buttonActionKinds.filter(function(item){return buttonActionAvailable(item.type);}),addActionType=selectControl(addableKinds[0]?.type||'',addableKinds.map(function(item){return{value:item.type,label:item.label};}),function(value){addActionType.value=value;});
          var addActionButton=element('button','행동 추가 (최대 16개)','inline-action');addActionButton.type='button';addActionButton.disabled=currentButtonActions.length>=16||!addableKinds.length||saving||importing;
          addActionButton.addEventListener('click',function(){
            var type=addActionType.value;
            if(type==='playAudio') {
              var audio=buttonActionAudioAssets()[0];if(!audio)return;
              setButtonActions(currentButtonActions.concat([actionDraft('playAudio',audio.id)]));return;
            }
            if(type==='emit') {
              var signal=buttonActionSignals()[0];if(!signal)return;
              setButtonActions(currentButtonActions.concat([actionDraft('emit',signal.name,defaultSignalPayload(signal.type))]));return;
            }
            if(type==='call') {
              var fn=buttonActionFunctions()[0];if(!fn)return;
              setButtonActions(currentButtonActions.concat([actionDraft('call',fn.id,{arguments:defaultFunctionArguments(fn),result:''})]));return;
            }
            var available=actionVariableList(type),defaultVariable=available[0];if(!defaultVariable)return;
            setButtonActions(currentButtonActions.concat([actionDraft(type,defaultVariable.id,type==='toggle'?undefined:type==='add'?1:defaultVariable.initial)]));
          });
          appendProperty(fields,'추가할 행동',addActionType,true);appendProperty(fields,'',addActionButton,true);
          appendProperty(fields,'실행 범위',element('p','저장 후 HTML 게임에서 실행됩니다. WAV 효과음은 버튼을 누를 때 effects 버스로 한 번 재생하며, 반복·음악 버스·전체 정지는 지원하지 않습니다. 신호는 화면의 적용 레벨에 같은 이름·타입으로 선언되어야 합니다. 프로젝트 함수 인자는 직접 값, 같은 타입 game 변수, 화면에 명시된 모든 레벨에서 같은 ID·타입으로 선언된 level 변수, 동일 descriptor의 복합 game/명시적 level 변수 또는 boolean·number·string 수식으로 만들 수 있습니다. levels를 비워 모든 레벨에 적용하면 level 변수를 사용할 수 없습니다. 수식은 적용 레벨에 공통 선언된 game 변수와, 명시된 levels에 공통 선언된 level 변수, 기본 연산 및 모든 적용 레벨에 공통으로 있는 액터의 속성 읽기를 사용합니다. actor 인자는 화면의 모든 적용 레벨에 존재하고 요구 기능을 갖춘 액터로 지정합니다. 반환값은 같은 타입 game 변수에 저장하거나 버릴 수 있습니다. 지원하지 않는 기존 수식은 보존하고 편집을 잠시 닫습니다. 실제 버튼 동작은 저장 전에 프로젝트의 행동 규칙으로 검증하며 제작 미리보기는 실행하지 않습니다.','field-note'),true);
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
        selectedScreenID=draft.screens[0].id;selectedNodeID=draft.screens[0].root;lastSelectedScreenID=selectedScreenID;lastSelectedNodeID=selectedNodeID;previewLocale='';selectedTranslationLocale='en';
        setError('');dialog.showModal();render();
      } catch(error) { draft=null;setError(error.message||'Game UI를 열지 못했습니다.');$('game-ui-apply').disabled=true;dialog.showModal(); }
    }
    function close() { lastSelectedScreenID=selectedScreenID;lastSelectedNodeID=selectedNodeID;editorEpoch++;importing=false;if(renderer){renderer.dispose();renderer=null;}draft=null;selectedScreenID='';selectedNodeID='';previewLocale='';selectedTranslationLocale='en';actionError='';previewError='';$('game-ui-image-file').value='';updateError();$('game-ui-preview').replaceChildren();updateMenu(); }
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
    $('game-ui-screen').addEventListener('change',function(){selectedScreenID=this.value;selectedNodeID=screen().root;lastSelectedScreenID=selectedScreenID;lastSelectedNodeID=selectedNodeID;render();});
    $('game-ui-screen-name').addEventListener('change',function(){var current=screen();if(current){current.name=this.value;renderScreenSelect();renderPreview();}});
    $('game-ui-screen-role').addEventListener('change',function(){var current=screen();if(current){clearActionError();if(this.value==='title'&&draft.screens.some(function(item){return item.id!==current.id&&item.role==='title';})){setError('타이틀 화면은 하나만 둘 수 있습니다.');this.value=current.role;return;}current.role=this.value;renderScreenSelect();renderPreview();}});
    $('game-ui-screen-modal').addEventListener('change',function(){var current=screen();if(current){current.modal=this.checked;renderPreview();}});
    $('game-ui-screen-levels').addEventListener('change',function(){
      try {
        setError('');
        var levels=Array.from(this.selectedOptions).map(function(option){return option.value;});
        draft=designer.setScreenLevels(draft,screen().id,levels);render();
      } catch(error) { setError(error.message||'화면의 적용 레벨을 바꾸지 못했습니다.');renderScreenProperties(); }
    });
    $('game-ui-node').addEventListener('change',function(){selectedNodeID=this.value;lastSelectedScreenID=selectedScreenID;lastSelectedNodeID=selectedNodeID;renderNodeFields();renderer?.selectNode(selectedScreenID,selectedNodeID);});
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
    function context() {
      var project=options.getProject(),ui=project?.ui;
      if(!ui||!lastSelectedScreenID)return null;
      var current=ui.screens.find(function(item){return item.id===lastSelectedScreenID;});
      if(!current)return null;
      var selected=current.nodes.find(function(item){return item.id===lastSelectedNodeID;});
      return {screenId:current.id,screenName:current.name,screenRole:current.role,...(selected?{nodeId:selected.id,nodeName:selected.name}:{})};
    }
    function resetContext() { lastSelectedScreenID='';lastSelectedNodeID=''; }
    return {open:open,updateMenu:updateMenu,context:context,resetContext:resetContext};
  }
  return {create:create};
}));
