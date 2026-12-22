/* DOM renderer and pointer bridge for the standalone HTML Game UI player. */
(function (root, factory) {
  'use strict';
  var layout = typeof module === 'object' && module.exports ? require('./layout.js') : root.VibeGameUI;
  var api = factory(layout);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.VibeGameUIPlayer = api;
}(typeof globalThis !== 'undefined' ? globalThis : this, function (layout) {
  'use strict';

  function create(container, ui, options) {
    if (!container || !ui || !Array.isArray(ui.images)) throw new Error('HTML Game UI renderer needs a container and image catalog.');
    options = options && typeof options === 'object' ? options : {};
    var onSelectNode = typeof options.onSelectNode === 'function' ? options.onSelectNode : null;
    // Browser Studio owns focus and modal semantics for previews mounted
    // inside its native editor dialog, including the dialog's close handoff.
    var embeddedInNativeDialog = hasOpenNativeDialog();
    var stage = document.createElement('div');
    stage.className = 'vibe-game-ui';
    stage.setAttribute('role', 'region');
    stage.setAttribute('aria-label', '게임 화면 UI');
    stage.setAttribute('tabindex', '-1');
    stage.style.cssText = 'position:absolute;inset:0;z-index:10;overflow:hidden;pointer-events:none;';
    if (getComputedStyle(container).position === 'static') container.style.position = 'relative';
    container.appendChild(stage);

    var svgNS = 'http://www.w3.org/2000/svg', filters = new Map(), filterNumber = 0;
    var svg = document.createElementNS(svgNS, 'svg');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    svg.style.cssText = 'position:absolute;width:0;height:0;overflow:hidden;pointer-events:none;';
    var defs = document.createElementNS(svgNS, 'defs');
    svg.appendChild(defs);
    stage.appendChild(svg);

    // The player template's settings and save controls sit outside #world.
    // Mirror them in authored modal screens so the focus trap preserves both
    // keyboard access and the existing host dialog behavior.
    function createHostControl(datasetName, targetSelector, dialogSelector, koreanLabel, englishLabel, top) {
      var control = document.createElement('button');
      control.type = 'button';
      control.dataset[datasetName] = 'true';
      control.hidden = true;
      control.style.cssText = 'position:absolute;top:' + top + 'px;right:8px;z-index:2147483647;pointer-events:auto;padding:8px 12px;border:0;border-radius:6px;font:inherit;cursor:pointer;';
      control.addEventListener('click', function (event) {
        event.preventDefault();
        event.stopPropagation();
        var target = typeof document.querySelector === 'function' ? document.querySelector(targetSelector) : null;
        var dialog = typeof document.querySelector === 'function' ? document.querySelector(dialogSelector) : null;
        if (target && target.hidden !== true && typeof target.click === 'function') {
          if (dialog && typeof dialog.addEventListener === 'function') dialog.addEventListener('close', function () {
            if (modalScreenId && !control.hidden) {
              if (frame) render(frame, send);
              control.focus();
            }
          }, {once:true});
          target.click();
        }
      });
      return control;
    }
    var settingsControl = createHostControl('gameUiSettings', '#input-settings', '#input-dialog', '게임 설정', 'Game settings', 88);
    var saveSlotsControl = createHostControl('gameUiSaveSlots', '#save-slots', '#save-slots-dialog', '저장 슬롯', 'Save slots', 132);

    var images = new Map(ui.images.map(function (image) { return [image.id, 'data:image/png;base64,' + image.png]; }));
    var authoredNodes = new Map();
    ui.screens.forEach(function (screen) { screen.nodes.forEach(function (node) {
      authoredNodes.set(screen.id + ':' + node.id, node);
    }); });
    var elements = new Map(), frame = null, send = null, pending = false, lastPointer = null, locale = '', modalScreenId = '', modalFocusable = [];
    var locales = Array.from(new Set(ui.screens.flatMap(function (screen) {
      return screen.nodes.flatMap(function (node) { return Object.keys(node.translations || {}); });
    }))).sort();
    function matchingLocale(requested) {
      var candidates = layout.localeCandidates(requested);
      for (var i = 0; i < candidates.length; i++) if (locales.includes(candidates[i])) return candidates[i];
      return '';
    }
    var preferred = typeof navigator !== 'undefined' ? (navigator.languages || [navigator.language || '']) : [];
    for (var language of preferred) { locale = matchingLocale(language); if (locale) break; }
    stage.lang = locale || 'ko';
    stage.dir = layout.textDirection(locale || 'ko');

    function tintFilter(color) {
      var key = color.toLowerCase(), existing = filters.get(key);
      if (existing) return existing;
      var values = [1, 3, 5, 7].map(function (offset) { return parseInt(key.slice(offset, offset + 2), 16) / 255; });
      var id = 'vibe-game-ui-tint-' + (++filterNumber), filter = document.createElementNS(svgNS, 'filter');
      filter.setAttribute('id', id);
      filter.setAttribute('color-interpolation-filters', 'sRGB');
      var matrix = document.createElementNS(svgNS, 'feColorMatrix');
      matrix.setAttribute('type', 'matrix');
      matrix.setAttribute('values', [values[0],0,0,0,0, 0,values[1],0,0,0, 0,0,values[2],0,0, 0,0,0,values[3],0].join(' '));
      filter.appendChild(matrix);
      defs.appendChild(filter);
      var reference = 'url(#' + id + ')';
      filters.set(key, reference);
      return reference;
    }

    function elementFor(node) {
      var key = node.screenId + ':' + node.id, current = elements.get(key);
      if (!current || current.kind !== node.type) {
        if (current) current.element.remove();
        var element = node.type === 'button' ? document.createElement('button') : document.createElement('div');
        if (node.type === 'button') element.type = 'button';
        if (node.type === 'image') {
          var image = document.createElement('img');
          image.draggable = false;
          image.style.cssText = 'position:absolute;inset:0;width:100%;height:100%;object-fit:contain;';
          element.appendChild(image);
        }
        element.dataset.uiScreen = node.screenId;
        element.dataset.uiNode = node.id;
        element.dataset.uiType = node.type;
        element.style.cssText = 'position:absolute;box-sizing:border-box;margin:0;min-width:0;min-height:0;';
        if (node.type === 'button') element.style.cssText += 'padding:0;border:0;font:inherit;cursor:pointer;';
        current = {kind: node.type, element: element};
        elements.set(key, current);
      }
      current.element.dataset.uiScreen = node.screenId;
      current.element.dataset.uiNode = node.id;
      current.element.dataset.uiType = node.type;
      return current.element;
    }

    function styleNode(element, node, order, scale) {
      var rect = node.rect, clip = node.clip || [0, 0, frame.width, frame.height];
      var authoringSelection = frame.authoringSelection === true;
      element.style.left = rect[0] + 'px';
      element.style.top = rect[1] + 'px';
      element.style.width = rect[2] + 'px';
      element.style.height = rect[3] + 'px';
      element.style.zIndex = String(order);
      element.style.display = node.visible ? (node.type === 'container' || node.type === 'image' ? 'block' : 'flex') : 'none';
      element.style.pointerEvents = node.hitTest === 'none' ? 'none' : 'auto';
      element.style.clipPath = 'inset(' + Math.max(0, clip[1] - rect[1]) + 'px ' +
        Math.max(0, rect[0] + rect[2] - clip[0] - clip[2]) + 'px ' +
        Math.max(0, rect[1] + rect[3] - clip[1] - clip[3]) + 'px ' +
        Math.max(0, clip[0] - rect[0]) + 'px)';
      if (node.type === 'container') {
        element.setAttribute('role', 'group');
        element.setAttribute('aria-label', node.name || node.id);
        element.style.backgroundColor = node.background || 'transparent';
        element.style.overflow = node.clip ? 'hidden' : 'visible';
      } else if (node.type === 'image') {
        var image = element.children[0];
        image.src = images.get(node.imageId) || '';
        image.alt = node.name || '';
        image.style.objectFit = node.fit || 'contain';
        image.style.filter = node.tint && node.tint.toLowerCase() !== '#ffffffff' ? tintFilter(node.tint) : 'none';
        element.style.backgroundColor = 'transparent';
      } else {
        var authored = authoredNodes.get(node.screenId + ':' + node.id);
        var renderedText=layout.resolveText(Object.assign({},node,{translations:authored?.translations}), locale);
        var direction=layout.textDirection(locale || 'ko'), alignment=node.align || 'left';
        element.textContent = renderedText;
        element.lang = locale || 'ko';
        element.dir = direction;
        if(node.type==='button')element.setAttribute('aria-label',renderedText || node.name || node.id);
        else element.removeAttribute('aria-label');
        element.style.color = node.color;
        element.style.backgroundColor = node.background || 'transparent';
        element.style.fontSize = (node.fontSize * scale) + 'px';
        element.style.textAlign = alignment === 'center' ? 'center' : alignment === 'right' ? 'end' : 'start';
        element.style.whiteSpace = node.wrap ? 'pre-wrap' : 'pre';
        element.style.overflowWrap = node.wrap ? 'anywhere' : 'normal';
        element.style.alignItems = 'center';
        element.style.justifyContent = node.align === 'center' ? 'center' : node.align === 'right' ? 'flex-end' : 'flex-start';
        if (node.type === 'button') {
          element.disabled = !node.enabled && !authoringSelection;
          element.setAttribute('aria-disabled', node.enabled ? 'false' : 'true');
        }
      }
      if (authoringSelection) {
        var selected = frame.selectedNode?.screenId === node.screenId && frame.selectedNode?.nodeId === node.id;
        var typeName = node.type === 'container' ? '컨테이너' : node.type === 'image' ? '이미지' : node.type === 'button' ? '버튼' : node.type === 'text' ? '텍스트' : '요소';
        element.dataset.uiAuthoringSelectable = 'true';
        element.tabIndex = 0;
        element.setAttribute('role', node.type === 'container' ? 'group' : 'button');
        element.setAttribute('aria-label', '편집 요소 선택: ' + (node.name || node.id) + ' (' + typeName + ')');
        if (node.type === 'container') {
          element.removeAttribute('aria-pressed');
          element.setAttribute('aria-current', selected ? 'true' : 'false');
        } else {
          element.removeAttribute('aria-current');
          element.setAttribute('aria-pressed', selected ? 'true' : 'false');
        }
        element.setAttribute('aria-keyshortcuts', 'Enter Space');
      } else {
        var wasAuthoringSelection = element.dataset.uiAuthoringSelectable === 'true';
        delete element.dataset.uiAuthoringSelectable;
        element.removeAttribute('aria-keyshortcuts');
        element.removeAttribute('aria-pressed');
        element.removeAttribute('aria-current');
        if (element.dataset.uiType === 'container') {
          element.setAttribute('role', 'group');
          element.setAttribute('aria-label', node.name || node.id);
        } else if (wasAuthoringSelection) {
          element.removeAttribute('role');
          element.removeAttribute('aria-label');
        }
        if (element.tabIndex === 0) element.removeAttribute('tabindex');
      }
    }

    function render(next, dispatch) {
      if (!next || !Array.isArray(next.projections)) return;
      if (frame && next.processedSeq > frame.processedSeq) pending = false;
      var focusedBefore = typeof document !== 'undefined' ? document.activeElement : null;
      var focusWasInStage = false;
      for (var ancestor = focusedBefore; ancestor; ancestor = ancestor.parentNode) if (ancestor === stage) { focusWasInStage = true; break; }
      frame = next;
      send = dispatch;
      var visible = new Set(), order = 0, modal = false, previousModalScreenId = modalScreenId;
      var nextModalScreenId = '', focusable = [], nextModalFocusable = [];
      next.projections.forEach(function (projection) {
        modal = modal || projection.modal;
        if (projection.modal) nextModalScreenId = projection.screenId;
        projection.nodes.forEach(function (node) {
          var decorated = Object.assign({screenId: projection.screenId}, node);
          var element = elementFor(decorated), key = decorated.screenId + ':' + decorated.id;
          visible.add(key);
          styleNode(element, decorated, ++order, projection.scale || 1);
          // Appending a child that is already in the stage removes and
          // reinserts it, which drops browser focus on every simulation frame.
          if (element.parentNode !== stage) stage.appendChild(element);
          if (decorated.type === 'button' && decorated.visible && decorated.enabled) {
            focusable.push(element);
            if (projection.modal) nextModalFocusable.push(element);
          }
        });
      });
      var hostSettings = typeof document.querySelector === 'function' ? document.querySelector('#input-settings') : null;
      var hostSaveSlots = typeof document.querySelector === 'function' ? document.querySelector('#save-slots') : null;
      var settingsWasHidden = settingsControl.hidden, saveSlotsWasHidden = saveSlotsControl.hidden;
      settingsControl.hidden = !modal || !hostSettings;
      if (!settingsControl.hidden) {
        settingsControl.textContent = localizedChromeLabel(locale, '게임 설정', 'Game settings');
        settingsControl.setAttribute('aria-label', settingsControl.textContent);
        if (settingsControl.parentNode !== stage || settingsWasHidden || nextModalScreenId !== previousModalScreenId) stage.appendChild(settingsControl);
        focusable.push(settingsControl);
        nextModalFocusable.push(settingsControl);
      }
      saveSlotsControl.hidden = !modal || !hostSaveSlots || hostSaveSlots.hidden === true;
      if (!saveSlotsControl.hidden) {
        saveSlotsControl.textContent = localizedChromeLabel(locale, '저장 슬롯', 'Save slots');
        saveSlotsControl.setAttribute('aria-label', saveSlotsControl.textContent);
        if (saveSlotsControl.parentNode !== stage || saveSlotsWasHidden || nextModalScreenId !== previousModalScreenId) stage.appendChild(saveSlotsControl);
        focusable.push(saveSlotsControl);
        nextModalFocusable.push(saveSlotsControl);
      }
      var ownsModalSemantics = modal && !embeddedInNativeDialog && !hasOpenNativeDialog();
      stage.setAttribute('role', ownsModalSemantics ? 'dialog' : 'region');
      stage.setAttribute('aria-label', next.authoringSelection
        ? '게임 UI 요소 미리보기. Tab으로 요소를 탐색하고 Enter 또는 Space로 편집 대상을 선택합니다.'
        : ownsModalSemantics ? localizedChromeLabel(locale, '게임 메뉴', 'Game menu') : localizedChromeLabel(locale, '게임 화면 UI', 'Game UI'));
      if (ownsModalSemantics) stage.setAttribute('aria-modal', 'true');
      else stage.removeAttribute('aria-modal');
      stage.style.pointerEvents = next.blocksGameplay || modal ? 'auto' : 'none';
      for (var entry of elements) if (!visible.has(entry[0])) entry[1].element.style.display = 'none';
      modalScreenId = nextModalScreenId;
      modalFocusable = modal ? nextModalFocusable : [];
      var focusedStillVisible = focusWasInStage && focusable.some(function (element) {
        return element === focusedBefore && !element.disabled && element.style.display !== 'none';
      });
      // An enclosing native settings/editor dialog owns focus while it is
      // open. A recreated preview must not steal focus from its controls.
      if (!hasOpenNativeDialog()) {
        if (modal && nextModalScreenId !== previousModalScreenId) {
          (nextModalFocusable[0] || stage).focus();
        } else if (focusWasInStage && !focusedStillVisible) {
          (nextModalFocusable[0] || focusable[0] || (next.blocksGameplay ? stage : null))?.focus();
        }
      }
      stage.dataset.visitEpoch = next.visitEpoch;
      stage.dataset.frame = String(next.frame);
    }

    function localizedChromeLabel(value, korean, english) {
      var candidate = layout.localeCandidates(value)[0] || 'ko';
      return candidate.split('-')[0].toLowerCase() === 'ko' ? korean : english;
    }

    function hasOpenNativeDialog() {
      return typeof document !== 'undefined' && typeof document.querySelector === 'function' && !!document.querySelector('dialog[open]');
    }
    function containModalFocus(event) {
      if (embeddedInNativeDialog || !modalScreenId || hasOpenNativeDialog()) return;
      for (var ancestor = event.target; ancestor; ancestor = ancestor.parentNode) if (ancestor === stage) return;
      (modalFocusable[0] || stage).focus();
    }
    function keepModalKeyboardFocus(event) {
      if (embeddedInNativeDialog || !modalScreenId || typeof document === 'undefined') return;
      var keyboardControl = document.activeElement === settingsControl ? settingsControl : document.activeElement === saveSlotsControl ? saveSlotsControl : null;
      if ((event.key === 'Enter' || event.key === ' ') && keyboardControl && !hasOpenNativeDialog()) {
        event.preventDefault();
        event.stopPropagation();
        keyboardControl.click();
        return;
      }
      if (event.key !== 'Tab') return;
      // A native settings/save dialog owns focus while it is open; resume the
      // authored modal's tab order once that separate dialog closes.
      if (hasOpenNativeDialog()) return;
      if (!modalFocusable.length) { event.preventDefault(); stage.focus(); return; }
      var activeIndex = modalFocusable.indexOf(document.activeElement);
      if (activeIndex < 0 || (event.shiftKey && activeIndex === 0) || (!event.shiftKey && activeIndex === modalFocusable.length - 1)) {
        event.preventDefault();
        modalFocusable[event.shiftKey ? modalFocusable.length - 1 : 0].focus();
      }
    }
    function selectAuthoringTarget(target) {
      if (!onSelectNode || !target?.dataset?.uiAuthoringSelectable) return false;
      onSelectNode(target.dataset.uiScreen, target.dataset.uiNode);
      return true;
    }
    stage.addEventListener('keydown', function (event) {
      if (!frame?.authoringSelection || !['Enter', ' '].includes(event.key)) return;
      var target = event.target?.closest?.('[data-ui-authoring-selectable="true"]');
      if (!target) return;
      event.preventDefault();
      event.stopPropagation();
      selectAuthoringTarget(target);
    }, true);
    if (!embeddedInNativeDialog && typeof document !== 'undefined' && typeof document.addEventListener === 'function') {
      document.addEventListener('keydown', keepModalKeyboardFocus, true);
      document.addEventListener('focusin', containModalFocus, true);
    }

    function setLocale(value) {
      if (value !== '' && !locales.includes(value)) return false;
      locale = value;
      stage.lang = locale || 'ko';
      stage.dir = layout.textDirection(locale || 'ko');
      if (frame) render(frame, send);
      return true;
    }

    stage.addEventListener('pointerdown', function (event) {
      if (event.target?.closest?.('button[data-game-ui-settings],button[data-game-ui-save-slots]')) { lastPointer = null; return; }
      var rect = stage.getBoundingClientRect();
      lastPointer = {target: event.target, x: event.clientX - rect.left, y: event.clientY - rect.top};
      if (frame?.blocksGameplay || frame?.projections.some(function (projection) { return projection.modal; })) {
        event.preventDefault(); event.stopPropagation();
      } else if (event.target?.dataset?.uiType) event.stopPropagation();
    }, true);
    stage.addEventListener('click', function (event) {
      if (frame?.authoringSelection) {
        var selectedTarget = event.target?.closest?.('[data-ui-authoring-selectable="true"]');
        if (selectedTarget) {
          lastPointer = null;
          event.preventDefault(); event.stopPropagation();
          selectAuthoringTarget(selectedTarget);
          return;
        }
      }
      // These host buttons own their click behavior. Let the target-level
      // handler open the native dialog instead of treating it as a UI node.
      if (event.target?.closest?.('button[data-game-ui-settings],button[data-game-ui-save-slots]')) { lastPointer = null; return; }
      var button = event.target?.closest?.('button[data-ui-type="button"]');
      var rect = stage.getBoundingClientRect();
      var point;
      if (event.detail === 0 && button) {
        var buttonRect = button.getBoundingClientRect();
        point = {x: buttonRect.left - rect.left + buttonRect.width / 2, y: buttonRect.top - rect.top + buttonRect.height / 2};
      } else if (lastPointer && lastPointer.target === event.target) point = lastPointer;
      else point = {x: event.clientX - rect.left, y: event.clientY - rect.top};
      lastPointer = null;
      event.preventDefault(); event.stopPropagation();
      if (!frame || !button || button.disabled || pending || typeof send !== 'function') return;
      pending = true;
      send({seq:frame.processedSeq+1,visitEpoch:frame.visitEpoch,resourceRevision:frame.resourceRevision,
        frame:frame.frame,viewportRevision:frame.viewportRevision,kind:'activate',screenId:button.dataset.uiScreen,
        nodeId:button.dataset.uiNode,x:point.x,y:point.y});
    }, true);

    return {
      render: render,
      selectNode: function (screenID, nodeID) {
        if (!frame?.authoringSelection) return false;
        frame.selectedNode = {screenId:screenID,nodeId:nodeID};
        for (var entry of elements.values()) {
          var item = entry.element;
          if (!item.dataset.uiAuthoringSelectable) continue;
          var selected = item.dataset.uiScreen === screenID && item.dataset.uiNode === nodeID;
          if (item.getAttribute('role') === 'group') item.setAttribute('aria-current', selected ? 'true' : 'false');
          else item.setAttribute('aria-pressed', selected ? 'true' : 'false');
        }
        return true;
      },
      locales: function () { return locales.slice(); },
      locale: function () { return locale; },
      matchLocale: matchingLocale,
      setLocale: setLocale,
      dispose: function () {
        if (typeof document !== 'undefined' && typeof document.removeEventListener === 'function') {
          document.removeEventListener('keydown', keepModalKeyboardFocus, true);
          document.removeEventListener('focusin', containModalFocus, true);
        }
        elements.forEach(function (entry) { entry.element.remove(); }); elements.clear(); stage.remove(); frame = null; send = null; modalFocusable = [];
      }
    };
  }

  return {create: create};
}));
