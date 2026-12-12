/* Browser Game UI authoring helpers. The project boundary remains authoritative;
 * these helpers build small immutable drafts and share the runtime validator. */
(function (root, factory) {
  'use strict';
  var layout = typeof module === 'object' && module.exports ? require('./layout.js') : root.VibeGameUI;
  var api = factory(layout);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.VibeGameUIDesigner = api;
}(typeof globalThis !== 'undefined' ? globalThis : this, function (layout) {
  'use strict';
  var clone = function (value) { return JSON.parse(JSON.stringify(value)); };
  function uniqueID(prefix, values) {
    var used = new Set(values || []), suffix = 1, id;
    do { id = prefix + '_' + suffix++; } while (used.has(id));
    return id;
  }
  function rect(anchor, pivot, position, size) {
    return {anchor: anchor || [0, 0], pivot: pivot || [0, 0], position: position || [0, 0], size: size || [320, 72]};
  }
  function baseNode(id, name, type, parent, position, size) {
    return {id:id,name:name,type:type,parent:parent,rect:rect([0,0],[0,0],position,size),visible:true,enabled:true,hitTest:type==='container'?'none':'auto'};
  }
  function screenRoot(referenceSize, id) {
    return Object.assign(baseNode(id,'화면 배경','container','',[0,0],referenceSize), {
      layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#181b18ff'
    });
  }
  function createTitleUI(referenceSize) {
    referenceSize = Array.isArray(referenceSize) ? referenceSize.slice() : [1280,720];
    if (referenceSize.length !== 2 || referenceSize.some(function (v) { return !Number.isInteger(v) || v < 1 || v > 4096; }))
      throw new Error('기준 화면 크기는 1~4096 정수여야 합니다.');
    var rootID = 'root';
    var title = Object.assign(baseNode('title_text','게임 제목','text',rootID,[240,155],[800,100]), {
      text:'새로운 모험',fontSize:48,color:'#ffffffff',align:'center',wrap:false
    });
    var start = Object.assign(baseNode('new_game','새 게임 버튼','button',rootID,[480,330],[320,76]), {
      text:'새 게임',fontSize:28,color:'#ffffffff',align:'center',wrap:false,background:'#426b54ff',
      onClick:{kind:'intent',intent:'newGame'}
    });
    return {version:2,referenceSize:referenceSize,images:[],screens:[{
      id:'title',name:'타이틀',role:'title',modal:true,levels:[],root:rootID,
      nodes:[screenRoot(referenceSize,rootID),title,start]
    }]};
  }
  function createScreen(ui, role, name) {
    var next = clone(ui);
    if (next.screens.length >= 16) throw new Error('화면은 16개까지 만들 수 있습니다.');
    if (!['title','hud','pause','overlay'].includes(role)) throw new Error('화면 역할을 확인하세요.');
    var id = uniqueID('screen',next.screens.map(function (item) { return item.id; }));
    var rootID = uniqueID('root',next.screens.flatMap(function (item) { return item.nodes.map(function (node) { return node.id; }); }));
    next.screens.push({id:id,name:name || '새 화면',role:role,modal:role==='title'||role==='pause',levels:[],root:rootID,
      nodes:[screenRoot(next.referenceSize,rootID)]});
    return {ui:next,screenID:id};
  }
  function setScreenLevels(ui, screenID, levelIDs) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;});
    if(!screen)throw new Error('화면을 찾을 수 없습니다.');
    if(!Array.isArray(levelIDs))throw new Error('적용 레벨 목록을 확인하세요.');
    var seen=new Set();
    levelIDs.forEach(function(id){if(typeof id!=='string'||seen.has(id))throw new Error('적용 레벨은 중복 없이 선택해야 합니다.');seen.add(id);});
    screen.levels=levelIDs.slice();
    validate(next);
    return next;
  }
  function deleteScreen(ui, screenID) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;});
    if(!screen)throw new Error('화면을 찾을 수 없습니다.');
    if(next.screens.length<=1)throw new Error('Game UI에는 화면을 하나 이상 남겨야 합니다.');
    var references=[];
    next.screens.forEach(function(source){
      if(source.id===screenID)return;
      source.nodes.forEach(function(node){
        var action=node.onClick,targets=[];
        if(action?.kind==='screen')targets=[action.screenId];
        else if(action?.kind==='branch')targets=[action.trueScreenId,action.falseScreenId];
        if(targets.includes(screenID))references.push(source.name+' / '+node.name);
      });
    });
    if(references.length)throw new Error('이 화면으로 이동하는 버튼이 있어 삭제할 수 없습니다: '+references.join(', '));
    next.screens=next.screens.filter(function(item){return item.id!==screenID;});
    validate(next);
    return next;
  }
  function setButtonAction(ui, screenID, nodeID, action) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;}),button=screen&&screen.nodes.find(function(item){return item.id===nodeID;});
    if(!screen)throw new Error('화면을 찾을 수 없습니다.');
    if(!button||button.type!=='button')throw new Error('버튼을 찾을 수 없습니다.');
    if(action===null)delete button.onClick;
    else if(action&&action.kind==='intent') {
      button.onClick=clone(action);
      next.version=Math.max(next.version,2);
    } else if(action&&action.kind==='screen') {
      var target=next.screens.find(function(item){return item.id===action.screenId;});
      if(!target||target.role!=='pause'||target.modal!==true)throw new Error('화면 이동 대상은 모달 일시 정지 화면이어야 합니다.');
      button.onClick=clone(action);
      next.version=Math.max(next.version,4);
    } else if(action&&action.kind==='actions') {
      button.onClick=clone(action);
      next.version=Math.max(next.version,2);
    } else throw new Error('버튼 동작을 확인하세요.');
    validate(next);
    return next;
  }
  function setBinding(ui, screenID, nodeID, slot, binding) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;}),node=screen&&screen.nodes.find(function(item){return item.id===nodeID;});
    if(!screen)throw new Error('화면을 찾을 수 없습니다.');
    if(!node)throw new Error('요소를 찾을 수 없습니다.');
    var allowed=node.type==='text'||node.type==='button'?['text','visible','enabled']:['visible','enabled'];
    if(!allowed.includes(slot))throw new Error('이 요소에 연결할 수 없는 항목입니다.');
    if(binding===null) {
      if(node.bindings)delete node.bindings[slot];
    } else {
      if(!node.bindings)node.bindings={};
      node.bindings[slot]=clone(binding);
      if(slot==='text'&&binding.type==='stringList')next.version=Math.max(next.version,3);
    }
    if(node.bindings&&!Object.keys(node.bindings).length)delete node.bindings;
    validate(next);
    return next;
  }
  function setTranslation(ui, screenID, nodeID, locale, text) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;}),node=screen&&screen.nodes.find(function(item){return item.id===nodeID;});
    if(!screen)throw new Error('화면을 찾을 수 없습니다.');
    if(!node||!['text','button'].includes(node.type))throw new Error('번역할 텍스트 요소를 찾을 수 없습니다.');
    if(layout.normalizeLocale(locale)!==locale)throw new Error('언어 코드는 ko, en-US, zh-Hans처럼 입력하세요.');
    if(typeof text!=='string'||Array.from(text).length>1024||/[\uD800-\uDFFF]/u.test(text))throw new Error('번역 문구는 올바른 Unicode 1024자까지 입력할 수 있습니다.');
    if(!node.translations)node.translations={};
    if(!Object.hasOwn(node.translations,locale)&&Object.keys(node.translations).length>=8)throw new Error('텍스트 요소마다 언어를 8개까지 번역할 수 있습니다.');
    node.translations[locale]=text;
    next.version=Math.max(next.version,6);
    validate(next);
    return next;
  }
  function removeTranslation(ui,screenID,nodeID,locale) {
    var next=clone(ui),screen=next.screens.find(function(item){return item.id===screenID;}),node=screen&&screen.nodes.find(function(item){return item.id===nodeID;});
    if(!node||!node.translations||!Object.hasOwn(node.translations,locale))return next;
    delete node.translations[locale];if(!Object.keys(node.translations).length)delete node.translations;
    validate(next);return next;
  }
  function createNode(ui, screenID, type, parentID, imageID) {
    var next = clone(ui), screen = next.screens.find(function (item) { return item.id === screenID; });
    if (!screen) throw new Error('화면을 찾을 수 없습니다.');
    if (screen.nodes.length >= 256) throw new Error('화면 요소는 배경을 포함해 256개까지입니다.');
    if (!['container','text','button','image'].includes(type)) throw new Error('요소 종류를 확인하세요.');
    var parent = screen.nodes.find(function (item) { return item.id === parentID; });
    if (!parent || parent.type !== 'container') throw new Error('부모는 Container여야 합니다.');
    if (type === 'image' && !next.images.some(function (image) { return image.id === imageID; }))
      throw new Error('먼저 PNG를 가져오세요.');
    if (type === 'button' && next.version < 2) next.version = 2;
    var prefix = {container:'container',text:'text',button:'button',image:'image'}[type];
    var nodeID = uniqueID(prefix, next.screens.flatMap(function (item) { return item.nodes.map(function (node) { return node.id; }); }));
    var siblings = screen.nodes.filter(function (item) { return item.parent === parentID; }).length;
    var position = parent.layout === 'canvas' ? [48 + (siblings % 4) * 24,48 + (siblings % 5) * 24] : [0,0];
    var node = baseNode(nodeID, {container:'새 Container',text:'새 텍스트',button:'새 버튼',image:'새 이미지'}[type],type,parentID,position,[320,72]);
    if (type === 'container') Object.assign(node,{layout:'canvas',gap:0,padding:[0,0,0,0],clip:false,background:'#00000000'});
    if (type === 'text' || type === 'button') Object.assign(node,{text:type==='button'?'버튼':'텍스트를 입력하세요',fontSize:24,color:'#ffffffff',align:'left',wrap:true});
    if (type === 'button') node.background='#426b54ff';
    if (type === 'image') Object.assign(node,{imageId:imageID,fit:'contain',tint:'#ffffffff'});
    screen.nodes.push(node);
    return {ui:next,nodeID:nodeID};
  }
  function deleteNode(ui, screenID, nodeID) {
    var next = clone(ui), screen = next.screens.find(function (item) { return item.id === screenID; });
    if (!screen) throw new Error('화면을 찾을 수 없습니다.');
    if (nodeID === screen.root) throw new Error('화면 배경은 삭제할 수 없습니다.');
    if (!screen.nodes.some(function (item) { return item.id === nodeID; })) throw new Error('삭제할 요소를 찾을 수 없습니다.');
    var removed = new Set([nodeID]), changed = true;
    while (changed) {
      changed = false;
      screen.nodes.forEach(function (node) { if (removed.has(node.parent) && !removed.has(node.id)) { removed.add(node.id); changed = true; } });
    }
    screen.nodes = screen.nodes.filter(function (node) { return !removed.has(node.id); });
    return next;
  }
  function imageSizes(ui) {
    var sizes = Object.create(null);
    ui.images.forEach(function (image) {
      var encoded = image.png;
      if (typeof encoded !== 'string' || encoded.length < 32 || encoded.length % 4 !== 0 || !/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(encoded)) throw new Error('Game UI PNG base64를 확인하세요.');
      var binary;
      try { binary = typeof atob === 'function' ? atob(encoded) : Buffer.from(encoded,'base64').toString('binary'); }
      catch { throw new Error('Game UI PNG base64를 확인하세요.'); }
      if (binary.length < 24 || binary.slice(0,8) !== '\x89PNG\r\n\x1a\n' || binary.slice(12,16) !== 'IHDR') throw new Error('Game UI 이미지는 유효한 PNG여야 합니다.');
      var width = (((binary.charCodeAt(16)<<24)>>>0) + (binary.charCodeAt(17)<<16) + (binary.charCodeAt(18)<<8) + binary.charCodeAt(19)) >>> 0;
      var height = (((binary.charCodeAt(20)<<24)>>>0) + (binary.charCodeAt(21)<<16) + (binary.charCodeAt(22)<<8) + binary.charCodeAt(23)) >>> 0;
      if (!width || !height || width > 2048 || height > 2048) throw new Error('Game UI PNG는 한 변이 2048픽셀 이하여야 합니다.');
      sizes[image.id] = {width:width,height:height,fileBytes:Math.floor(encoded.length/4)*3-(encoded.endsWith('==')?2:encoded.endsWith('=')?1:0),rgbaBytes:width*height*4};
    });
    return sizes;
  }
  function validate(ui) { layout.validateUI(ui,imageSizes(ui)); return ui; }
  return {createTitleUI:createTitleUI,createScreen:createScreen,setScreenLevels:setScreenLevels,deleteScreen:deleteScreen,setButtonAction:setButtonAction,setBinding:setBinding,setTranslation:setTranslation,removeTranslation:removeTranslation,createNode:createNode,deleteNode:deleteNode,
    imageSizes:imageSizes,validate:validate};
}));
