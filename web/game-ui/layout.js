/* Shared CPU projection for Game UI v1-v6. No DOM, renderer, PNG decoder or runtime
 * state is owned here. The Go project boundary validates PNG bytes, level and
 * variable declarations before calling this module with image metadata.
 * rect/clip/imageDest use viewport logical units; imageSrc uses image pixels.
 * Style lengths (fontSize, padding, gap) remain authored reference units.
 */
(function (root, factory) {
  'use strict';
  var api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.VibeGameUI = api;
}(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';
  var own = Object.prototype.hasOwnProperty;
  // Unlike $, this end assertion does not accept a final newline in JS.
  var idPattern = /^[A-Za-z0-9_-]{1,64}(?![\s\S])/;
  var colorPattern = /^#[0-9a-fA-F]{8}(?![\s\S])/;
  var localePattern = /^([A-Za-z]{2,3})(?:-([A-Za-z]{4}))?(?:-([A-Za-z]{2}|[0-9]{3}))?(?![\s\S])/;
  var commonFields = 'id name type parent rect visible enabled hitTest';
  var textFields = 'text fontSize color align wrap';
  var typeFields = {
    container: 'layout gap padding clip background',
    text: textFields,
    button: textFields + ' background',
    image: 'imageId fit tint'
  };

  function fail(path, reason) { throw new Error('Game UI: ' + path + ' ' + reason); }
  function has(value, key) { return own.call(value, key); }
  function record(value, path) {
    if (!value || Object.prototype.toString.call(value) !== '[object Object]') fail(path, 'must be an object');
  }
  function fields(value, required, optional, path) {
    record(value, path);
    var requiredKeys = required ? required.split(' ') : [];
    var allowed = Object.create(null);
    requiredKeys.concat(optional ? optional.split(' ') : []).forEach(function (key) { allowed[key] = true; });
    Object.keys(value).forEach(function (key) { if (!has(allowed, key)) fail(path + '.' + key, 'is not supported'); });
    requiredKeys.forEach(function (key) { if (!has(value, key)) fail(path + '.' + key, 'is required'); });
  }
  function array(value, max, path) {
    if (!Array.isArray(value) || value.length > max) fail(path, 'must be an array of at most ' + max + ' entries');
    for (var i = 0; i < value.length; i++) if (!has(value, i)) fail(path, 'must not contain holes');
  }
  function number(value, min, max, integer, path) {
    if (typeof value !== 'number' || !isFinite(value) || value < min || value > max || (integer && Math.floor(value) !== value)) {
      fail(path, 'must be a finite ' + (integer ? 'integer ' : 'number ') + 'in [' + min + ', ' + max + ']');
    }
  }
  function boolean(value, path) { if (typeof value !== 'boolean') fail(path, 'must be boolean'); }
  function string(value, min, max, path) {
    if (typeof value !== 'string') fail(path, 'must be a string');
    // JS strings can contain unpaired UTF-16 surrogates even after JSON.parse.
    var count = 0;
    for (var i = 0; i < value.length; i++) {
      var unit = value.charCodeAt(i);
      if (unit >= 0xd800 && unit <= 0xdbff) {
        var next = value.charCodeAt(++i);
        if (!(next >= 0xdc00 && next <= 0xdfff)) fail(path, 'contains an unpaired surrogate');
      } else if (unit >= 0xdc00 && unit <= 0xdfff) fail(path, 'contains an unpaired surrogate');
      if (++count > max) fail(path, 'exceeds ' + max + ' Unicode scalars');
    }
    if (count < min) fail(path, 'requires at least ' + min + ' Unicode scalars');
  }
  function id(value, path) { if (typeof value !== 'string' || !idPattern.test(value)) fail(path, 'must be an identifier'); }
  function normalizeLocale(value) {
    if (typeof value !== 'string') return '';
    var parts = localePattern.exec(value);
    if (!parts) return '';
    return parts[1].toLowerCase() + (parts[2] ? '-' + parts[2][0].toUpperCase() + parts[2].slice(1).toLowerCase() : '') +
      (parts[3] ? '-' + (parts[3].length === 2 ? parts[3].toUpperCase() : parts[3]) : '');
  }
  function canonicalLocale(value) { return normalizeLocale(value) === value; }
  function localeCandidates(value) {
    var normalized = normalizeLocale(value);
    if (!normalized) return [];
    var result = [normalized], parts = normalized.split('-');
    while (parts.length > 1) { parts.pop(); result.push(parts.join('-')); }
    return result;
  }
  var rtlLanguages = new Set(['ar','arc','azb','bal','bcc','bgn','bqi','ckb','dv','fa','glk','he','khw','ks','lrc','mfa','mzn','nqo','pnb','ps','sam','sd','sdh','skr','syr','ug','ur','yi']);
  var rtlScripts = new Set(['adlm','arab','armi','avst','chrs','elym','hatr','hebr','hung','khar','lydi','mani','mand','mend','merc','mero','narb','nbat','nkoo','orkh','palm','phli','phlp','phnx','prti','rohg','samr','sarb','sogd','sogo','syrc','thaa']);
  function textDirection(value) {
    var normalized = normalizeLocale(value);
    if (!normalized) return 'ltr';
    var parts = normalized.split('-'), script = parts.find(function (part) { return part.length === 4; });
    if (!script && typeof Intl !== 'undefined' && typeof Intl.Locale === 'function') {
      try { script = new Intl.Locale(normalized).maximize().script; } catch (_) {}
    }
    if (script) return rtlScripts.has(script.toLowerCase()) ? 'rtl' : 'ltr';
    return rtlLanguages.has(parts[0]) ? 'rtl' : 'ltr';
  }
  function resolveText(node, locale) {
    if (node.bindings && has(node.bindings, 'text') && has(node, 'resolvedText')) return node.resolvedText;
    var translations = node.translations;
    if (translations) {
      var candidates = localeCandidates(locale);
      for (var i = 0; i < candidates.length; i++) if (has(translations, candidates[i])) return translations[candidates[i]];
    }
    return has(node, 'resolvedText') ? node.resolvedText : node.text;
  }
  function name(value, path) {
    string(value, 1, 80, path);
    // Match Go strings.TrimSpace's Unicode White Space set, including NEL
    // and excluding the BOM, which JavaScript String.trim treats differently.
    if (!/[^\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/.test(value)) fail(path, 'must not be only whitespace');
  }
  function choice(value, values, path) { if (values.indexOf(value) < 0) fail(path, 'has an unsupported value'); }
  function color(value, path) { if (typeof value !== 'string' || !colorPattern.test(value)) fail(path, 'must be #RRGGBBAA'); }
  function vector(value, length, min, max, integer, path) {
    array(value, length, path);
    if (value.length !== length) fail(path, 'must have ' + length + ' entries');
    value.forEach(function (v, i) { number(v, min, max, integer, path + '[' + i + ']'); });
  }
  function zero(value) { return value[0] === 0 && value[1] === 0; }
  function primitive(value, type, path) {
    if (type === 'boolean') boolean(value, path);
    else if (type === 'number') number(value, -Number.MAX_VALUE, Number.MAX_VALUE, false, path);
    else string(value, 0, 160, path);
  }
  function stringList(value, path) {
    array(value, 8, path);
    var lines = value.map(function (line, index) {
      string(line, 0, 120, path + '[' + index + ']');
      return line;
    });
    string(lines.join('\n'), 0, 1024, path + '.display');
    return lines.join('\n');
  }
  function validateBinding(binding, slot, screen, version, path) {
    fields(binding, 'variable type fallback', '', path);
    if (typeof binding.variable !== 'string' || !/^(game|level):[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(binding.variable)) fail(path + '.variable', 'must name a game or level variable');
    choice(binding.type, slot === 'text' ? ['boolean', 'number', 'string', 'stringList'] : ['boolean'], path + '.type');
    if (binding.type === 'stringList') {
      if (version < 3) fail(path + '.type', 'stringList requires UI format 3');
      stringList(binding.fallback, path + '.fallback');
    }
    else primitive(binding.fallback, binding.type, path + '.fallback');
    if (binding.variable.indexOf('level:') === 0 && !screen.levels.length) fail(path + '.variable', 'requires explicit screen levels');
  }
  function validateOnClick(value, path, version, screen) {
    record(value, path);
    choice(value.kind, ['intent', 'screen', 'branch', 'actions'], path + '.kind');
    if (value.kind === 'intent') {
      fields(value, 'kind intent', '', path);
      choice(value.intent, ['newGame', 'pause', 'resume', 'restart', 'returnToTitle'], path + '.intent');
    } else if (value.kind === 'screen') {
      fields(value, 'kind screenId', '', path);
      if (version < 4) fail(path + '.kind', 'screen navigation requires UI format 4');
      id(value.screenId, path + '.screenId');
    } else if (value.kind === 'branch') {
      fields(value, 'kind variable trueScreenId falseScreenId', '', path);
      if (version < 5) fail(path + '.kind', 'conditional navigation requires UI format 5');
      if (typeof value.variable !== 'string' || !/^(game|level):[A-Za-z0-9_-]{1,64}(?![\s\S])/.test(value.variable)) fail(path + '.variable', 'must name a game or level variable');
      if (value.variable.indexOf('level:') === 0 && !screen.levels.length) fail(path + '.variable', 'requires explicit screen levels');
      id(value.trueScreenId, path + '.trueScreenId');
      id(value.falseScreenId, path + '.falseScreenId');
      if (value.trueScreenId === value.falseScreenId) fail(path, 'must route true and false to different screens');
    } else {
      fields(value, 'kind actions', '', path);
      array(value.actions, 16, path + '.actions');
      if (!value.actions.length) fail(path + '.actions', 'must not be empty');
      // Action grammar, types and public references belong to the project
      // validator; compiled actions are revalidated at the engine boundary.
      // Projection accepts only bounded plain JSON and never evaluates it.
      var seen = new Set(), count = 0;
      function data(v, depth) {
        if (++count > 65536 || depth > 64) fail(path, 'exceeds the action data budget');
        if (v === null || typeof v === 'boolean') return;
        if (typeof v === 'number') { number(v, -Number.MAX_VALUE, Number.MAX_VALUE, false, path); return; }
        if (typeof v === 'string') { string(v, 0, 65536, path); return; }
        if (seen.has(v)) fail(path, 'contains a cycle');
        seen.add(v);
        if (Array.isArray(v)) {
          array(v, 65536, path); v.forEach(function (x) { data(x, depth + 1); });
        } else { record(v, path); Object.keys(v).forEach(function (k) { data(v[k], depth + 1); }); }
        seen.delete(v);
      }
      data(value.actions, 0);
      value.actions.forEach(function (action) { record(action, path); string(action.type, 1, 80, path + '.type'); });
    }
  }
  function validateNode(node, screen, images, path, version) {
    record(node, path);
    choice(node.type, ['container', 'text', 'image', 'button'], path + '.type');
    fields(node, commonFields + ' ' + typeFields[node.type], 'bindings' + (version >= 2 && node.type === 'button' ? ' onClick' : '') + ((node.type === 'text' || node.type === 'button') ? ' translations' : ''), path);
    if (has(node, 'onClick')) validateOnClick(node.onClick, path + '.onClick', version, screen);
    id(node.id, path + '.id');
    name(node.name, path + '.name');
    if (node.parent !== '') id(node.parent, path + '.parent');
    boolean(node.visible, path + '.visible');
    boolean(node.enabled, path + '.enabled');
    choice(node.hitTest, ['auto', 'none'], path + '.hitTest');
    fields(node.rect, 'anchor pivot position size', '', path + '.rect');
    vector(node.rect.anchor, 2, 0, 1, false, path + '.rect.anchor');
    vector(node.rect.pivot, 2, 0, 1, false, path + '.rect.pivot');
    vector(node.rect.position, 2, -16384, 16384, false, path + '.rect.position');
    vector(node.rect.size, 2, 0, 8192, false, path + '.rect.size');
    if (node.type === 'container') {
      choice(node.layout, ['canvas', 'row', 'column'], path + '.layout');
      number(node.gap, 0, 1024, false, path + '.gap');
      vector(node.padding, 4, 0, 1024, false, path + '.padding');
      boolean(node.clip, path + '.clip');
    }
    if (node.type === 'text' || node.type === 'button') {
      string(node.text, 0, 1024, path + '.text');
      if (has(node, 'translations')) {
        if (version < 6) fail(path + '.translations', 'requires UI format 6');
        record(node.translations, path + '.translations');
        var locales = Object.keys(node.translations);
        if (!locales.length || locales.length > 8) fail(path + '.translations', 'must contain 1 to 8 locale entries');
        locales.forEach(function (tag) {
          if (!canonicalLocale(tag)) fail(path + '.translations.' + tag, 'must be a canonical BCP 47 language tag');
          string(node.translations[tag], 0, 1024, path + '.translations.' + tag);
        });
      }
      number(node.fontSize, 8, 96, true, path + '.fontSize');
      color(node.color, path + '.color');
      choice(node.align, ['left', 'center', 'right'], path + '.align');
      boolean(node.wrap, path + '.wrap');
    }
    if (node.type === 'container' || node.type === 'button') color(node.background, path + '.background');
    if (node.type === 'image') {
      id(node.imageId, path + '.imageId');
      if (!has(images, node.imageId)) fail(path + '.imageId', 'does not exist');
      choice(node.fit, ['contain', 'cover', 'stretch'], path + '.fit');
      color(node.tint, path + '.tint');
    }
    var bindingCount = 0;
    if (has(node, 'bindings')) {
      fields(node.bindings, '', node.type === 'text' || node.type === 'button' ? 'text visible enabled' : 'visible enabled', path + '.bindings');
      Object.keys(node.bindings).forEach(function (slot) {
        validateBinding(node.bindings[slot], slot, screen, version, path + '.bindings.' + slot);
        bindingCount++;
      });
    }
    return bindingCount;
  }

  function validate(ui, imageSizes) {
    fields(ui, 'version referenceSize images screens', '', 'ui');
    if (ui.version !== 1 && ui.version !== 2 && ui.version !== 3 && ui.version !== 4 && ui.version !== 5 && ui.version !== 6) fail('ui.version', 'must be 1, 2, 3, 4, 5 or 6');
    vector(ui.referenceSize, 2, 1, 4096, true, 'ui.referenceSize');
    array(ui.images, 64, 'ui.images');
    array(ui.screens, 16, 'ui.screens');
    record(imageSizes, 'imageSizes');
    var images = Object.create(null);
    var rgbaTotal = 0;
    var fileTotal = 0;
    ui.images.forEach(function (image, i) {
      var path = 'ui.images[' + i + ']';
      fields(image, 'id name png', '', path);
      id(image.id, path + '.id');
      name(image.name, path + '.name');
      // This is a validated PNG carrier, not an independent PNG ingress API.
      string(image.png, 1, 4 * Math.ceil(4194304 / 3), path + '.png');
      if (has(images, image.id)) fail(path + '.id', 'is duplicated');
      if (!has(imageSizes, image.id)) fail('imageSizes.' + image.id, 'is required');
      var size = imageSizes[image.id];
      fields(size, 'width height', 'fileBytes rgbaBytes', 'imageSizes.' + image.id);
      number(size.width, 1, 2048, true, path + '.width');
      number(size.height, 1, 2048, true, path + '.height');
      var rgba = size.width * size.height * 4;
      if (has(size, 'rgbaBytes')) {
        number(size.rgbaBytes, 4, 16777216, true, path + '.rgbaBytes');
        if (size.rgbaBytes !== rgba) fail(path + '.rgbaBytes', 'does not match dimensions');
      }
      if (has(size, 'fileBytes')) {
        number(size.fileBytes, 1, 4194304, true, path + '.fileBytes');
        fileTotal += size.fileBytes;
      }
      rgbaTotal += rgba;
      if (rgbaTotal > 33554432 || fileTotal > 4194304) fail('imageSizes', 'exceeds the image byte budget');
      images[image.id] = size;
    });
    Object.keys(imageSizes).forEach(function (key) { if (!has(images, key)) fail('imageSizes.' + key, 'does not exist in ui.images'); });
    var screens = Object.create(null);
    var totalNodes = 0;
    var totalBindings = 0;
    ui.screens.forEach(function (screen, screenIndex) {
      var path = 'ui.screens[' + screenIndex + ']';
      fields(screen, 'id name role modal levels root nodes', '', path);
      id(screen.id, path + '.id');
      name(screen.name, path + '.name');
      choice(screen.role, ['title', 'hud', 'pause', 'overlay'], path + '.role');
      boolean(screen.modal, path + '.modal');
      // The Go project validator owns existence and declaration checks.
      array(screen.levels, Number.MAX_VALUE, path + '.levels');
      var levels = Object.create(null);
      screen.levels.forEach(function (level) {
        id(level, path + '.levels');
        if (has(levels, level)) fail(path + '.levels', 'contains a duplicate');
        levels[level] = true;
      });
      id(screen.root, path + '.root');
      array(screen.nodes, 256, path + '.nodes');
      if (!screen.nodes.length) fail(path + '.nodes', 'requires a root container');
      if (has(screens, screen.id)) fail(path + '.id', 'is duplicated');
      totalNodes += screen.nodes.length;
      if (totalNodes > 512) fail('ui.screens', 'exceeds 512 nodes');
      var byId = Object.create(null);
      var children = Object.create(null);
      var screenTranslationBytes = 0;
      screen.nodes.forEach(function (node, i) {
        totalBindings += validateNode(node, screen, images, path + '.nodes[' + i + ']', ui.version);
        if (node.translations) Object.keys(node.translations).forEach(function (tag) {
          var value = node.translations[tag];
          for (var offset = 0; offset < value.length; offset++) {
            var unit = value.charCodeAt(offset);
            if (unit < 0x80) screenTranslationBytes++;
            else if (unit < 0x800) screenTranslationBytes += 2;
            else if (unit >= 0xd800 && unit <= 0xdbff) { screenTranslationBytes += 4; offset++; }
            else if (!(unit >= 0xdc00 && unit <= 0xdfff)) screenTranslationBytes += 3;
          }
        });
        if (totalBindings > 256) fail('ui.screens', 'exceeds 256 bindings');
        if (has(byId, node.id)) fail(path + '.nodes', 'contains a duplicate node ID');
        byId[node.id] = node;
        children[node.id] = [];
      });
      if (screenTranslationBytes > 65536) fail(path + '.nodes', 'exceeds the 64 KiB localization text budget');
      var root = byId[screen.root];
      if (!root || root.type !== 'container' || root.parent !== '') fail(path + '.root', 'must identify the root container');
      if (!zero(root.rect.anchor) || !zero(root.rect.pivot) || !zero(root.rect.position) || root.rect.size[0] !== ui.referenceSize[0] || root.rect.size[1] !== ui.referenceSize[1]) fail(path + '.root.rect', 'must match referenceSize at the origin');
      screen.nodes.forEach(function (node) {
        if (node === root) return;
        var parent = byId[node.parent];
        if (!parent || parent.type !== 'container') fail(path + '.nodes.' + node.id + '.parent', 'must identify a container');
        if (parent.layout !== 'canvas' && (!zero(node.rect.anchor) || !zero(node.rect.pivot) || !zero(node.rect.position))) fail(path + '.nodes.' + node.id + '.rect', 'flow children require zero anchor, pivot and position');
        children[parent.id].push(node);
      });
      var visited = Object.create(null);
      function visit(node, depth) {
        if (depth > 16) fail(path + '.nodes', 'exceeds depth 16');
        if (has(visited, node.id)) fail(path + '.nodes', 'contains a cycle');
        visited[node.id] = true;
        children[node.id].forEach(function (child) { visit(child, depth + 1); });
      }
      visit(root, 1);
      if (Object.keys(visited).length !== screen.nodes.length) fail(path + '.nodes', 'must all connect to the root');
      screens[screen.id] = {screen: screen, root: root, children: children};
    });
    ui.screens.forEach(function (screen, screenIndex) {
      screen.nodes.forEach(function (node) {
        if (!node.onClick || !['screen', 'branch'].includes(node.onClick.kind)) return;
        var route = node.onClick;
        var targets = route.kind === 'screen' ? [route.screenId] : [route.trueScreenId, route.falseScreenId];
        targets.forEach(function (targetId, routeIndex) {
          var target = screens[targetId]?.screen;
          var suffix = route.kind === 'screen' ? '.screenId' : routeIndex === 0 ? '.trueScreenId' : '.falseScreenId';
          if (!target || target.role !== 'pause' || !target.modal) fail('ui.screens[' + screenIndex + '].nodes.' + node.id + '.onClick' + suffix, 'must name a modal pause screen');
          screen.levels.forEach(function (level) {
            if (target.levels.length && target.levels.indexOf(level) < 0) fail('ui.screens[' + screenIndex + '].nodes.' + node.id + '.onClick' + suffix, 'target is unavailable in an applied level');
          });
          if (!screen.levels.length && target.levels.length) fail('ui.screens[' + screenIndex + '].nodes.' + node.id + '.onClick' + suffix, 'an all-level screen needs an all-level target');
        });
      });
    });
    return {screens: screens, images: images};
  }

  function clone(value) {
    if (Array.isArray(value)) return value.map(clone);
    if (value && typeof value === 'object') {
      var result = {};
    Object.keys(value).forEach(function (key) { Object.defineProperty(result,key,{value:clone(value[key]),enumerable:true,writable:true,configurable:true}); });
      return result;
    }
    return value;
  }
  function intersect(a, b) {
    var x = Math.max(a[0], b[0]);
    var y = Math.max(a[1], b[1]);
    return [x, y, Math.max(0, Math.min(a[0] + a[2], b[0] + b[2]) - x), Math.max(0, Math.min(a[1] + a[3], b[1] + b[3]) - y)];
  }
  function scaled(rect, scale) {
    return rect.map(function (v) {
      var value = v * scale;
      if (!isFinite(value)) fail('projection', 'produced a non-finite coordinate');
      return value === 0 ? 0 : value;
    });
  }
  function imageRects(rect, size, fit) {
    var source = [0, 0, size.width, size.height];
    var dest = rect.slice();
    // A degenerate authored box is legal and never paints or hits.
    if (rect[2] === 0 || rect[3] === 0) return {source: [0, 0, 0, 0], dest: dest};
    var widthLimited = rect[2] * size.height <= rect[3] * size.width;
    if (fit === 'contain') {
      // Compare cross-products first; dividing tiny authored sizes by image
      // dimensions can underflow to zero and make cover's inverse infinite.
      if (widthLimited) dest[3] = rect[2] * size.height / size.width;
      else dest[2] = rect[3] * size.width / size.height;
      dest[0] += (rect[2] - dest[2]) / 2;
      dest[1] += (rect[3] - dest[3]) / 2;
    } else if (fit === 'cover') {
      if (widthLimited) source[2] = rect[2] * size.height / rect[3];
      else source[3] = rect[3] * size.width / rect[2];
      source[0] = (size.width - source[2]) / 2;
      source[1] = (size.height - source[3]) / 2;
    }
    return {source: source, dest: dest};
  }

  function projectScreen(ui, screenId, width, height, variables, imageSizes) {
    if (variables === undefined) variables = {};
    if (imageSizes === undefined) imageSizes = {};
    return projectValidated(ui, validate(ui, imageSizes), screenId, width, height, variables);
  }
  function projectValidated(ui, validated, screenId, width, height, variables) {
    number(width, 1, 16384, false, 'width');
    number(height, 1, 16384, false, 'height');
    id(screenId, 'screenId');
    record(variables, 'variables');
    if (!has(validated.screens, screenId)) fail('screenId', 'does not exist');
    var tree = validated.screens[screenId];
    var scale = Math.min(width / ui.referenceSize[0], height / ui.referenceSize[1]);
    var rootRect = [0, 0, width / scale, height / scale];
    var resolved = Object.create(null);
    function resolve(node, parentVisible, parentEnabled) {
      var value = {visible: node.visible, enabled: node.enabled};
      if (node.type === 'text' || node.type === 'button') value.text = node.text;
      if (node.bindings) Object.keys(node.bindings).forEach(function (slot) {
        var binding = node.bindings[slot];
        var current = has(variables, binding.variable) ? variables[binding.variable] : binding.fallback;
        if (binding.type === 'stringList') value[slot] = stringList(current, 'variables.' + binding.variable);
        else {
          primitive(current, binding.type, 'variables.' + binding.variable);
          value[slot] = slot === 'text' ? String(current) : current;
        }
      });
      value.visible = parentVisible && value.visible;
      value.enabled = parentEnabled && value.enabled;
      resolved[node.id] = value;
      tree.children[node.id].forEach(function (child) { resolve(child, value.visible, value.enabled); });
    }
    // Resolve the complete selected tree before using visibility for flow.
    resolve(tree.root, true, true);
    var nodes = [];
    function place(node, rect, ancestorClip) {
      var state = resolved[node.id];
      var output = {};
      // Do not even copy behavior when constructing a render frame.
      // Keep authoring-only data and behavior out of the native render frame.
      // HTML players resolve translations from the validated source UI by ID.
      Object.keys(node).forEach(function (key) { if (key !== 'onClick' && key !== 'translations') output[key] = clone(node[key]); });
      output.rect = scaled(rect, scale);
      output.clip = ancestorClip === rootRect ? [0, 0, width, height] : scaled(ancestorClip, scale);
      output.visible = state.visible;
      output.enabled = state.enabled;
      if (has(state, 'text')) output.resolvedText = state.text;
      if (node.type === 'image') {
        var image = imageRects(rect, validated.images[node.imageId], node.fit);
        output.imageSrc = scaled(image.source, 1);
        output.imageDest = scaled(image.dest, scale);
      }
      nodes.push(output);
      if (node.type !== 'container') return;
      var padding = node.padding;
      var content = [rect[0] + padding[0], rect[1] + padding[1], Math.max(0, rect[2] - padding[0] - padding[2]), Math.max(0, rect[3] - padding[1] - padding[3])];
      var childClip = node.clip ? intersect(ancestorClip, content) : ancestorClip;
      var cursor = 0;
      var seenVisible = false;
      tree.children[node.id].forEach(function (child) {
        var r = child.rect;
        var x = content[0];
        var y = content[1];
        if (node.layout === 'canvas') {
          x += r.anchor[0] * content[2] + r.position[0] - r.pivot[0] * r.size[0];
          y += r.anchor[1] * content[3] + r.position[1] - r.pivot[1] * r.size[1];
        } else {
          if (resolved[child.id].visible && seenVisible) cursor += node.gap;
          if (node.layout === 'row') x += cursor;
          else y += cursor;
          if (resolved[child.id].visible) {
            cursor += r.size[node.layout === 'row' ? 0 : 1];
            seenVisible = true;
          }
        }
        place(child, [x, y, r.size[0], r.size[1]], childClip);
      });
    }
    place(tree.root, rootRect, rootRect);
    // Preserve exact viewport bounds even for non-integral scale division.
    nodes[0].rect = [0, 0, width, height];
    nodes.forEach(function (node) { node.clip = intersect(node.clip, [0, 0, width, height]); });
    return {screenId: screenId, modal: tree.screen.modal, width: width, height: height, scale: scale, nodes: nodes};
  }

  function contains(rect, x, y) {
    return x >= rect[0] && y >= rect[1] && x < rect[0] + rect[2] && y < rect[1] + rect[3];
  }
  function hitTest(projection, x, y) {
    record(projection, 'projection');
    id(projection.screenId, 'projection.screenId');
    boolean(projection.modal, 'projection.modal');
    number(projection.width, 1, 16384, false, 'projection.width');
    number(projection.height, 1, 16384, false, 'projection.height');
    number(x, -Number.MAX_VALUE, Number.MAX_VALUE, false, 'x');
    number(y, -Number.MAX_VALUE, Number.MAX_VALUE, false, 'y');
    array(projection.nodes, 256, 'projection.nodes');
    var result = {kind: 'pass', screenId: projection.screenId};
    if (!contains([0, 0, projection.width, projection.height], x, y)) return result;
    for (var i = projection.nodes.length - 1; i >= 0; i--) {
      var node = projection.nodes[i];
      if (!node.visible || node.hitTest !== 'auto') continue;
      if (contains(node.rect, x, y) && contains(node.clip, x, y)) {
        return {kind: node.type === 'button' && node.enabled ? 'activate' : 'blocked', screenId: projection.screenId, nodeId: node.id};
      }
    }
    if (projection.modal) result.kind = 'blocked';
    return result;
  }
  function createProjector(ui,imageSizes) {
    // The retained projection-only catalog is isolated from the caller and
    // excludes all actions. Validate once rather than once per screen/frame.
    validate(ui,imageSizes);
    var data=clone(ui),sizes=clone(imageSizes);
    data.screens.forEach(function(screen){screen.nodes.forEach(function(node){delete node.onClick;});});
    var checked=validate(data,sizes);
    return {projectScreen:function(screenId,width,height,variables){return projectValidated(data,checked,screenId,width,height,variables===undefined?{}:variables);}};
  }
  return {projectScreen: projectScreen, hitTest: hitTest, createProjector:createProjector, validateUI: function (ui, imageSizes) { validate(ui, imageSizes); },
    normalizeLocale:normalizeLocale,localeCandidates:localeCandidates,textDirection:textDirection,resolveText:resolveText};
}));
