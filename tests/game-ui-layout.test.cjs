'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {projectScreen, hitTest, resolveText, textDirection} = require('../web/game-ui/layout.js');
const sharedProject = JSON.parse(fs.readFileSync(path.join(__dirname, '../internal/studio/testdata/game-ui-v1.json'), 'utf8'));
const sharedSizes = {logo: {width: 2, height: 1, fileBytes: 74, rgbaBytes: 8}};
const copy = value => JSON.parse(JSON.stringify(value));
function freeze(value) {
  if (value && typeof value === 'object') { Object.values(value).forEach(freeze); Object.freeze(value); }
  return value;
}
function node(id, type = 'container', parent = 'root', size = [20, 10], position = [0, 0]) {
  const result = {id, name: id, type, parent, rect: {anchor: [0, 0], pivot: [0, 0], position, size}, visible: true, enabled: true, hitTest: type === 'button' ? 'auto' : 'none'};
  if (type === 'container') Object.assign(result, {layout: 'canvas', gap: 0, padding: [0, 0, 0, 0], clip: false, background: '#00000000'});
  if (type === 'text' || type === 'button') Object.assign(result, {text: 'Label', fontSize: 16, color: '#ffffffff', align: 'left', wrap: false});
  if (type === 'button') result.background = '#112233ff';
  if (type === 'image') Object.assign(result, {imageId: 'logo', fit: 'contain', tint: '#ffffffff'});
  return result;
}
function ui(...children) {
  return {version: 1, referenceSize: [100, 100], images: [], screens: [{id: 'main', name: 'Main', role: 'hud', modal: false, levels: [], root: 'root', nodes: [node('root', 'container', '', [100, 100]), ...children]}]};
}
const project = (data, vars = {}, sizes = {}) => projectScreen(data, 'main', 100, 100, vars, sizes);
const get = (projection, id) => projection.nodes.find(n => n.id === id);
const binding = (variable, type, fallback) => ({variable, type, fallback});
function approx(actual, expected, epsilon = 1e-9) {
  assert.equal(actual.length, expected.length);
  actual.forEach((value, i) => assert.ok(Math.abs(value - expected[i]) <= epsilon, `${actual} != ${expected}`));
}

test('game UI shared project13 fixture projects all node types, both screens and scoped values', () => {
  assert.equal(sharedProject.version, 13);
  assert.equal(sharedProject.levels[1].scene.logic.variables.some(v => v.scope === 'game'), false);
  const title = projectScreen(sharedProject.ui, 'title', 1280, 720, {}, sharedSizes);
  assert.deepEqual(title.nodes.map(n => n.id), ['root', 'title', 'logo', 'start']);
  assert.deepEqual(get(title, 'root').rect, [0, 0, 1280, 720]);
  assert.deepEqual(get(title, 'title').rect, [72, 56, 160, 40]);
  assert.equal(get(title, 'title').resolvedText, '바이브 게임');
  assert.deepEqual(get(title, 'logo').imageSrc, [0, 0, 2, 1]);
  assert.deepEqual(get(title, 'logo').imageDest, [72, 120, 240, 120]);
  assert.deepEqual(hitTest(title, 80, 280), {kind: 'activate', screenId: 'title', nodeId: 'start'});
  assert.deepEqual(hitTest(title, 1200, 700), {kind: 'blocked', screenId: 'title'});
  const hud = projectScreen(sharedProject.ui, 'hud', 1280, 720, {'game:coins': 23, 'game:canUse': false, 'level:status': '레벨 B'}, sharedSizes);
  assert.deepEqual(hud.nodes.map(n => n.id), ['root', 'bar', 'coins', 'increment', 'details', 'status', 'icon']);
  assert.equal(get(hud, 'coins').resolvedText, '23');
  assert.equal(get(hud, 'status').resolvedText, '레벨 B');
  assert.deepEqual(get(hud, 'coins').rect, [32, 32, 160, 40]);
  assert.deepEqual(get(hud, 'increment').rect, [200, 32, 160, 40]);
  assert.deepEqual(get(hud, 'icon').rect, [32, 176, 80, 60]);
  approx(get(hud, 'icon').imageSrc, [1 / 3, 0, 4 / 3, 1]);
  assert.deepEqual(hitTest(hud, 220, 50), {kind: 'blocked', screenId: 'hud', nodeId: 'increment'});
  assert.deepEqual(hitTest(hud, 1200, 700), {kind: 'pass', screenId: 'hud'});
});

test('game UI shared fixture uses viewport units once and preserves all frozen inputs', () => {
  const input = freeze(copy(sharedProject.ui));
  const sizes = freeze(copy(sharedSizes));
  const vars = freeze({'game:coins': 7, 'game:canUse': true, 'level:status': '😀'});
  const before = JSON.stringify([input, sizes, vars]);
  const small = projectScreen(input, 'hud', 640, 360, vars, sizes);
  const wide = projectScreen(input, 'title', 1920, 720, vars, sizes);
  assert.equal(small.scale, 0.5);
  assert.deepEqual(get(small, 'increment').rect, [100, 16, 80, 20]);
  assert.deepEqual(get(small, 'increment').clip, [16, 16, 232, 28]);
  assert.deepEqual(hitTest(small, 110, 25), {kind: 'activate', screenId: 'hud', nodeId: 'increment'});
  assert.equal(wide.scale, 1);
  assert.deepEqual(get(wide, 'root').rect, [0, 0, 1920, 720]);
  assert.deepEqual(get(wide, 'start').rect, [72, 268, 240, 56]);
  get(small, 'root').padding[0] = 999;
  get(small, 'coins').bindings.text.fallback = 99;
  get(small, 'icon').imageSrc[0] = 999;
  assert.equal(JSON.stringify([input, sizes, vars]), before);
});

test('game UI canvas anchor and pivot use stretched root content at multiple aspect ratios', () => {
  const child = node('button', 'button', 'root', [20, 10], [-5, -3]);
  child.rect.anchor = [1, 1]; child.rect.pivot = [1, 1];
  const data = ui(child); data.screens[0].nodes[0].padding = [10, 10, 20, 20];
  const wide = projectScreen(data, 'main', 1000, 500);
  assert.equal(wide.scale, 5);
  assert.deepEqual(get(wide, 'button').rect, [775, 335, 100, 50]);
  const tall = projectScreen(data, 'main', 500, 1000);
  assert.deepEqual(get(tall, 'button').rect, [275, 835, 100, 50]);
  const fractional = projectScreen(data, 'main', 333.3, 71.1);
  assert.deepEqual(get(fractional, 'root').rect, [0, 0, 333.3, 71.1]);
  assert.deepEqual(get(fractional, 'root').clip, [0, 0, 333.3, 71.1]);
});

test('game UI row excludes hidden children and gaps after resolving bindings and parent state', () => {
  const first = node('first', 'button', 'root', [10, 10]);
  const hidden = node('hidden', 'button', 'root', [90, 10]);
  hidden.bindings = {visible: binding('game:show', 'boolean', false)};
  const last = node('last', 'button', 'root', [20, 10]);
  const data = ui(first, hidden, last);
  Object.assign(data.screens[0].nodes[0], {layout: 'row', gap: 3, padding: [5, 7, 0, 0]});
  const absent = project(data);
  assert.deepEqual(get(absent, 'first').rect, [5, 7, 10, 10]);
  assert.deepEqual(get(absent, 'last').rect, [18, 7, 20, 10]);
  assert.equal(get(absent, 'hidden').visible, false);
  assert.deepEqual(get(project(data, {'game:show': true}), 'last').rect, [111, 7, 20, 10]);
  data.screens[0].nodes[0].visible = false;
  data.screens[0].nodes[0].enabled = false;
  const parentHidden = project(data, {'game:show': true});
  assert.ok(parentHidden.nodes.every(n => !n.visible && !n.enabled));
  assert.deepEqual(get(parentHidden, 'last').rect, [5, 7, 20, 10]);
  assert.equal(hitTest(parentHidden, 6, 8).kind, 'pass');
});

test('game UI column layout nests, uses array sibling order and returns stable preorder', () => {
  const column = node('column', 'container', 'root', [50, 50], [10, 20]);
  Object.assign(column, {layout: 'column', gap: 4, padding: [2, 3, 2, 3]});
  const a = node('a', 'text', 'column', [10, 5]);
  const b = node('b', 'text', 'column', [15, 8]);
  const sibling = node('overlay', 'button', 'root');
  // Children may precede their parent in the authored array.
  const result = project(ui(b, column, sibling, a));
  assert.deepEqual(result.nodes.map(n => n.id), ['root', 'column', 'b', 'a', 'overlay']);
  assert.deepEqual(get(result, 'b').rect, [12, 23, 15, 8]);
  assert.deepEqual(get(result, 'a').rect, [12, 35, 10, 5]);
});

test('game UI clip restricts children to content while container background keeps ancestor clip', () => {
  const box = node('box', 'container', 'root', [40, 40], [20, 20]);
  Object.assign(box, {padding: [5, 5, 5, 5], clip: true, hitTest: 'auto'});
  const child = node('child', 'button', 'box', [100, 100], [-10, -10]);
  const data = ui(box, child);
  const result = project(data);
  assert.deepEqual(get(result, 'box').clip, [0, 0, 100, 100]);
  assert.deepEqual(get(result, 'child').rect, [15, 15, 100, 100]);
  assert.deepEqual(get(result, 'child').clip, [25, 25, 30, 30]);
  assert.deepEqual(hitTest(result, 21, 21), {kind: 'blocked', screenId: 'main', nodeId: 'box'});
  assert.deepEqual(hitTest(result, 25, 25), {kind: 'activate', screenId: 'main', nodeId: 'child'});
  assert.deepEqual(hitTest(result, 55, 55), {kind: 'blocked', screenId: 'main', nodeId: 'box'});
  data.screens[0].nodes[0].padding = [30, 30, 30, 30];
  data.screens[0].nodes[0].clip = true;
  assert.deepEqual(get(project(data), 'child').clip, [55, 55, 15, 15]);
});

test('game UI oversized padding clamps content to zero without rewriting authored children', () => {
  const child = node('child', 'button', 'root', [20, 20]);
  child.rect.anchor = [1, 1];
  const data = ui(child);
  Object.assign(data.screens[0].nodes[0], {padding: [80, 90, 80, 90], clip: true});
  const before = copy(data);
  const result = project(data);
  assert.deepEqual(get(result, 'child').rect, [80, 90, 20, 20]);
  assert.deepEqual(get(result, 'child').clip, [80, 90, 0, 0]);
  assert.equal(hitTest(result, 85, 95).kind, 'pass');
  assert.deepEqual(data, before);
});

test('game UI hit test uses reverse paint order, disabled blockers and intentional pointer pass', () => {
  const bottom = node('bottom', 'button');
  const top = node('top', 'button'); top.enabled = false;
  const decoration = node('decoration', 'text');
  const data = ui(bottom, top, decoration);
  assert.deepEqual(hitTest(project(data), 1, 1), {kind: 'blocked', screenId: 'main', nodeId: 'top'});
  top.hitTest = 'none';
  assert.deepEqual(hitTest(project(data), 1, 1), {kind: 'activate', screenId: 'main', nodeId: 'bottom'});
  decoration.hitTest = 'auto';
  assert.deepEqual(hitTest(project(data), 1, 1), {kind: 'blocked', screenId: 'main', nodeId: 'decoration'});
  decoration.visible = false;
  data.screens[0].nodes[0].enabled = false;
  assert.deepEqual(hitTest(project(data), 1, 1), {kind: 'blocked', screenId: 'main', nodeId: 'bottom'});
});

test('game UI modal value overrides role and boundaries are left/top inclusive, right/bottom exclusive', () => {
  const data = ui(node('button', 'button', 'root', [20, 10], [10, 20]));
  data.screens[0].role = 'title'; data.screens[0].modal = false;
  let result = project(data);
  assert.equal(hitTest(result, 10, 20).kind, 'activate');
  assert.equal(hitTest(result, 29.99, 29.99).kind, 'activate');
  for (const [x, y] of [[30, 20], [10, 30], [9.99, 20], [10, 19.99], [90, 90]]) assert.equal(hitTest(result, x, y).kind, 'pass');
  data.screens[0].role = 'hud'; data.screens[0].modal = true;
  result = project(data);
  assert.equal(hitTest(result, 99.99, 99.99).kind, 'blocked');
  for (const [x, y] of [[100, 0], [0, 100], [-0.1, 1], [1, -0.1]]) assert.equal(hitTest(result, x, y).kind, 'pass');
  assert.throws(() => hitTest(result, NaN, 0), /Game UI: x/);
  assert.throws(() => hitTest(result, 0, Infinity), /Game UI: y/);
});

test('UI4 screen routing only points at a compatible modal pause page', () => {
  const data = ui(node('route', 'button'));
  data.version = 4;
  data.screens[0].nodes[1].onClick = {kind: 'screen', screenId: 'dialogue'};
  data.screens.push({id: 'dialogue', name: 'Dialogue', role: 'pause', modal: true, levels: [], root: 'dialogue-root', nodes: [node('dialogue-root', 'container', '', [100, 100])]});
  assert.doesNotThrow(() => projectScreen(data, 'main', 100, 100, {}));
  data.version = 3;
  assert.throws(() => projectScreen(data, 'main', 100, 100, {}), /requires UI format 4/);
  data.version = 4;
  data.screens[1].modal = false;
  assert.throws(() => projectScreen(data, 'main', 100, 100, {}), /modal pause screen/);
  data.screens[1].modal = true;
  data.screens[1].levels = ['level-a'];
  assert.throws(() => projectScreen(data, 'main', 100, 100, {}), /all-level target/);
  data.screens.splice(1, 1);
  assert.throws(() => projectScreen(data, 'main', 100, 100, {}), /modal pause screen/);
});

test('UI5 conditional routes require a boolean and two applicable modal dialogue pages', () => {
  const source = node('source', 'button');
  const project = ui(source); project.version = 5;
  const route = {kind:'branch',variable:'game:accepted',trueScreenId:'accepted',falseScreenId:'declined'};
  project.screens[0].nodes[1].onClick = route;
  project.screens[0].levels = ['one'];
  const target = id => ({id,name:id,role:'pause',modal:true,levels:['one'],root:'root',nodes:[node('root','container','',[100,100])]});
  project.screens.push(target('accepted'),target('declined'));
  assert.doesNotThrow(() => projectScreen(project,'main',100,100,{}));
  assert.throws(() => projectScreen({...project,version:4},'main',100,100,{}),/UI format 5/);
  for (const [patch,pattern] of [
    [{variable:'game:bad value'},/must name a game or level variable/],
    [{falseScreenId:'accepted'},/different screens/],
    [{trueScreenId:'missing'},/modal pause screen/],
  ]) {
    const invalid = structuredClone(project);Object.assign(invalid.screens[0].nodes[1].onClick,patch);
    assert.throws(() => projectScreen(invalid,'main',100,100,{}),pattern);
  }
  const partial = structuredClone(project);partial.screens[2].levels=['two'];
  assert.throws(() => projectScreen(partial,'main',100,100,{}),/unavailable in an applied level/);
  const local = structuredClone(project);local.screens[0].levels=[];local.screens[0].nodes[1].onClick.variable='level:accepted';
  assert.throws(() => projectScreen(local,'main',100,100,{}),/requires explicit screen levels/);
});

test('UI6 localized text keeps source copy, uses exact then parent language fallback, and preserves dynamic bindings',()=>{
  const data=ui(node('headline','text'));data.version=6;data.screens[0].nodes[1].translations={en:'Start', 'en-US':'Play', 'zh-Hant':'開始'};
  const projection=project(data),headline=get(projection,'headline');
  assert.equal(Object.hasOwn(headline,'translations'),false,'localized authoring data stays outside native projections');
  assert.equal(resolveText(headline,''),'Label');
  const authored=data.screens[0].nodes.find(value=>value.id==='headline');
  assert.equal(resolveText(authored,'en-US'),'Play');
  assert.equal(resolveText(authored,'en-GB'),'Start');
  assert.equal(resolveText(authored,'zh-Hant-TW'),'開始');
  assert.equal(resolveText(authored,'fr'),'Label');
  assert.equal(resolveText({text:'Base',translations:{en:'Start'},bindings:{text:{variable:'game:x'}},resolvedText:'dynamic'},'en'),'dynamic');
  assert.throws(()=>projectScreen({...data,version:5},'main',100,100,{}),/requires UI format 6/);
  const bad=structuredClone(data);bad.screens[0].nodes[1].translations={'EN-us':'Play'};
  assert.throws(()=>project(bad),/canonical BCP 47/);
  const over=structuredClone(data);over.screens[0].nodes[1].translations=Object.fromEntries(Array.from({length:9},(_,i)=>[['en','fr','de','es','ja','ko','ru','ar','pt'][i],'x']));
  assert.throws(()=>project(over),/1 to 8 locale entries/);
});

test('UI6 text direction follows the locale script and lets explicit script override the language default',()=>{
  for(const locale of ['ar-EG','fa-IR','he-IL','ur-PK','yi','az-Arab','sd-Arab','nqo','ks','azb','bal','bqi','glk','khw','lrc','mfa','mzn','pnb','sdh','skr'])assert.equal(textDirection(locale),'rtl',locale);
  for(const locale of ['en-US','ko-KR','az-Latn','he-Latn','sd-Deva','ks-Deva','pa-Guru',''])assert.equal(textDirection(locale),'ltr',locale||'empty locale');
  assert.equal(textDirection('not_a_locale'),'ltr');
});

test('UI6 limits localized UTF-8 text per screen before an oversized save',()=>{
  const data=ui();data.version=6;
  for(let i=0;i<3;i++){
    const text=node('text_'+i,'text');text.translations=Object.fromEntries(['en','fr','de','es','ja','ko','ru','ar'].map(locale=>[locale,'😀'.repeat(1024)]));data.screens[0].nodes.push(text);
  }
  assert.throws(()=>project(data),/64 KiB localization text budget/);
});

test('game UI image contain, cover and stretch share source/destination math at non-unit scale', () => {
  const data = ui(node('image', 'image', 'root', [40, 40], [10, 20]));
  data.images = copy(sharedProject.ui.images);
  const imageNode = data.screens[0].nodes[1];
  let result = projectScreen(data, 'main', 200, 200, {}, sharedSizes);
  assert.deepEqual(get(result, 'image').imageSrc, [0, 0, 2, 1]);
  assert.deepEqual(get(result, 'image').imageDest, [20, 60, 80, 40]);
  imageNode.fit = 'cover';
  result = projectScreen(data, 'main', 200, 200, {}, sharedSizes);
  assert.deepEqual(get(result, 'image').imageSrc, [0.5, 0, 1, 1]);
  assert.deepEqual(get(result, 'image').imageDest, [20, 40, 80, 80]);
  imageNode.fit = 'stretch';
  result = projectScreen(data, 'main', 200, 200, {}, sharedSizes);
  assert.deepEqual(get(result, 'image').imageSrc, [0, 0, 2, 1]);
  assert.deepEqual(get(result, 'image').imageDest, [20, 40, 80, 80]);
  imageNode.rect.size = [80, 20]; imageNode.fit = 'cover';
  assert.deepEqual(get(project(data, {}, sharedSizes), 'image').imageSrc, [0, 0.25, 2, 0.5]);
});

test('game UI image zero area and subnormal dimensions never produce non-finite output', () => {
  const image = node('image', 'image', 'root', [0, 40]);
  const data = ui(image); data.images = copy(sharedProject.ui.images);
  for (const fit of ['contain', 'cover', 'stretch']) {
    image.fit = fit;
    let result = get(project(data, {}, sharedSizes), 'image');
    assert.deepEqual(result.imageSrc, [0, 0, 0, 0]);
    assert.deepEqual(result.imageDest, [0, 0, 0, 40]);
    image.rect.size = [Number.MIN_VALUE, Number.MIN_VALUE];
    result = get(project(data, {}, sharedSizes), 'image');
    assert.ok([...result.rect, ...result.imageSrc, ...result.imageDest].every(Number.isFinite));
    image.rect.size = [0, 40];
  }
});

test('game UI bindings use only own scoped values, typed fallbacks and canonical text conversion', () => {
  for (const [type, value, expected] of [['boolean', true, 'true'], ['boolean', false, 'false'], ['number', -0, '0'], ['number', 1e21, '1e+21'], ['string', '한글😀', '한글😀']]) {
    const text = node('text', 'text'); text.bindings = {text: binding('game:value', type, value)};
    const data = ui(text);
    assert.equal(get(project(data), 'text').resolvedText, expected);
    assert.equal(get(project(data, {'game:value': value}), 'text').resolvedText, expected);
  }
  const text = node('text', 'text'); text.bindings = {text: binding('game:value', 'number', 5)};
  assert.equal(get(project(ui(text), Object.create({'game:value': 9})), 'text').resolvedText, '5');
  assert.equal(get(project(ui(text), {'level:value': 9}), 'text').resolvedText, '5');
  assert.equal(get(project(ui(text), {'game:value': 0}), 'text').resolvedText, '0');
});

test('game UI renders a bounded string list as journal lines and preserves the fallback', () => {
  const text = node('journal', 'text');
  text.bindings = {text: binding('game:questLog', 'stringList', ['Find the key', 'Return to the keeper'])};
  const data = ui(text);
  data.version = 3;
  for (const legacyVersion of [1, 2]) {
    const legacy = structuredClone(data); legacy.version = legacyVersion;
    assert.throws(() => project(legacy), /stringList requires UI format 3/);
  }
  assert.equal(get(project(data), 'journal').resolvedText, 'Find the key\nReturn to the keeper');
  assert.equal(get(project(data, {'game:questLog': ['Find the rune', 'Return to the keeper']}), 'journal').resolvedText, 'Find the rune\nReturn to the keeper');
  for (const value of [null, 'not a list', [1], ['x'.repeat(121)], Array(9).fill('x')]) {
    assert.throws(() => project(data, {'game:questLog': value}), /variables.game:questLog/);
  }
  text.bindings.text.fallback = Array(9).fill('x');
  assert.throws(() => project(data), /fallback/);
});

test('game UI present null, undefined, wrong type and non-finite runtime bindings are errors, even hidden', () => {
  const text = node('text', 'text'); text.visible = false;
  text.bindings = {text: binding('game:value', 'number', 5)};
  for (const value of [null, undefined, '5', true, NaN, Infinity, -Infinity, {}]) {
    assert.throws(() => project(ui(text), {'game:value': value}), /variables.game:value/);
  }
  text.bindings.text = binding('game:value', 'string', 'ok');
  for (const value of ['\ud800', '\udc00', 'x'.repeat(161)]) assert.throws(() => project(ui(text), {'game:value': value}), /variables.game:value/);
  const screenOther = copy(ui().screens[0]); screenOther.id = 'other';
  const data = ui(text); data.screens.push(screenOther);
  assert.doesNotThrow(() => projectScreen(data, 'other', 100, 100, {'game:value': null}));
});

test('game UI validates all authored screens but resolves runtime values only for the selected one', () => {
  const data = ui();
  const second = copy(data.screens[0]); second.id = 'other';
  data.screens.push(second);
  second.nodes[0].gap = Infinity;
  assert.throws(() => project(data), /gap/);
  second.nodes[0].gap = 0;
  assert.throws(() => projectScreen(data, 'missing', 100, 100), /screenId/);
});

test('game UI rejects malformed fields, explicit nulls, surrogates, numbers and unsupported type fields', () => {
  const cases = [
    data => { data.version = 7; },
    data => { data.extra = 1; },
    data => { data.images = null; },
    data => { delete data.screens[0].modal; },
    data => { data.screens[0].nodes[0].name = '\ud800'; },
    data => { data.screens[0].nodes[0].name = ' \u0085\u2000'; },
    data => { data.screens[0].nodes[1].text = '\udc00'; },
    data => { data.screens[0].nodes[1].color += '\n'; },
    data => { data.screens[0].nodes[1].id += '\n'; },
    data => { data.screens[0].nodes[1].enabled = 1; },
    data => { data.screens[0].nodes[1].fontSize = 16.5; },
    data => { data.screens[0].nodes[1].rect.size = [1, NaN]; },
    data => { data.screens[0].nodes[1].rect.anchor = [1.1, 0]; },
    data => { data.screens[0].nodes[1].rect.position = [0, -16385]; },
    data => { data.screens[0].nodes[1].rect.pivot = [0, 0, 0]; },
    data => { data.screens[0].nodes[1].rect.size = [1, 8193]; },
    data => { data.screens[0].nodes[1].imageId = 'logo'; },
    data => { data.screens[0].nodes[1].bindings = null; },
    data => { data.screens[0].nodes[1].bindings = {text: binding('game:v', 'number', null)}; },
    data => { data.screens[0].nodes[1].bindings = {text: binding('game:v\n', 'number', 0)}; },
    data => { data.screens[0].nodes[1].bindings = {visible: binding('game:v', 'number', 0)}; },
    data => { data.screens[0].nodes[1].bindings = {text: binding('game:v', 'string', '\ud800')}; },
    data => { data.screens[0].nodes[1].bindings = {text: binding('level:v', 'string', '')}; },
    data => { data.screens[0].nodes[0].bindings = {text: binding('game:v', 'string', '')}; },
    data => { data.screens[0].levels = ['a', 'a']; },
    data => { data.screens[0].nodes.length++; },
    data => { delete data.referenceSize[0]; }
  ];
  for (const [i, mutate] of cases.entries()) {
    const data = ui(node('text', 'text')); mutate(data);
    assert.throws(() => project(data), /Game UI:/, `case ${i}`);
  }
  const scalar = ui(node('text', 'text'));
  scalar.screens[0].nodes[1].name = '😀'.repeat(80);
  scalar.screens[0].nodes[1].text = '😀'.repeat(1024);
  assert.doesNotThrow(() => project(scalar));
  scalar.screens[0].nodes[1].name += 'x';
  assert.throws(() => project(scalar), /80 Unicode/);
  scalar.screens[0].nodes[1].name = '\ufeff';
  assert.doesNotThrow(() => project(scalar));
});

test('game UI rejects invalid viewport sizes without mutating inputs', () => {
  const data = freeze(ui());
  for (const size of [0, -1, NaN, Infinity, 16385, '100', null]) {
    assert.throws(() => projectScreen(data, 'main', size, 100), /width/);
    assert.throws(() => projectScreen(data, 'main', 100, size), /height/);
  }
  for (const [width, height] of [[1, 1], [1, 16384], [16384, 1], [16384, 16384]]) {
    const result = projectScreen(data, 'main', width, height);
    assert.deepEqual(result.nodes[0].rect, [0, 0, width, height]);
    assert.ok(Number.isFinite(result.scale) && result.scale > 0);
  }
  assert.throws(() => projectScreen(data, 'main', 100, 100, null), /variables/);
  assert.throws(() => projectScreen(data, 'main', 100, 100, {}, null), /imageSizes/);
});

test('game UI rejects root mismatch, extra roots, missing parents, non-container parents and disconnected cycles', () => {
  const cases = [
    data => { data.screens[0].root = 'missing'; },
    data => { data.screens[0].nodes[0].rect.size = [101, 100]; },
    data => { data.screens[0].nodes[0].rect.position = [1, 0]; },
    data => { data.screens[0].nodes[1].parent = ''; },
    data => { data.screens[0].nodes[1].parent = 'missing'; },
    data => { data.screens[0].nodes.push(node('root')); },
    data => { data.screens[0].nodes.push(node('child', 'text', 'text')); },
    data => { data.screens[0].nodes.push(node('a', 'container', 'b'), node('b', 'container', 'a')); }
  ];
  for (const mutate of cases) { const data = ui(node('text', 'text')); mutate(data); assert.throws(() => project(data), /Game UI:/); }
  for (const field of ['anchor', 'pivot', 'position']) {
    const data = ui(node('text', 'text')); data.screens[0].nodes[0].layout = 'row';
    data.screens[0].nodes[1].rect[field][0] = 1;
    data.screens[0].nodes[1].visible = false;
    assert.throws(() => project(data), /flow children/);
  }
});

test('game UI exact depth, per-screen nodes, total nodes and screen budgets are enforced', () => {
  const deep = ui();
  for (let i = 1; i < 16; i++) deep.screens[0].nodes.push(node(`d${i}`, 'container', i === 1 ? 'root' : `d${i - 1}`));
  assert.equal(project(deep).nodes.length, 16);
  deep.screens[0].nodes.push(node('d16', 'container', 'd15'));
  assert.throws(() => project(deep), /depth 16/);
  const large = ui(...Array.from({length: 255}, (_, i) => node(`n${i}`, 'text')));
  assert.equal(project(large).nodes.length, 256);
  large.screens[0].nodes.push(node('excess', 'text'));
  assert.throws(() => project(large), /256/);
  large.screens[0].nodes.pop();
  const other = copy(large.screens[0]); other.id = 'other'; large.screens.push(other);
  assert.doesNotThrow(() => project(large));
  const third = ui().screens[0]; third.id = 'third'; large.screens.push(third);
  assert.throws(() => project(large), /512 nodes/);
  const many = ui();
  for (let i = 1; i < 16; i++) { const screen = copy(many.screens[0]); screen.id = `s${i}`; many.screens.push(screen); }
  assert.doesNotThrow(() => project(many));
  many.screens.push({...copy(many.screens[0]), id: 's16'});
  assert.throws(() => project(many), /16 entries/);
});

test('game UI counts bindings across the entire UI, including hidden and unselected nodes', () => {
  const data = ui(...Array.from({length: 255}, (_, i) => node(`n${i}`, 'text')));
  for (const n of data.screens[0].nodes) n.bindings = {visible: binding('game:show', 'boolean', false)};
  assert.doesNotThrow(() => project(data));
  const other = ui().screens[0]; other.id = 'other';
  other.nodes[0].bindings = {enabled: binding('game:enabled', 'boolean', true)};
  data.screens.push(other);
  assert.throws(() => project(data), /256 bindings/);
});

test('game UI requires image metadata and validates dimensions, RGBA totals, optional byte totals and shared IDs', () => {
  const data = ui(node('image', 'image')); data.images = copy(sharedProject.ui.images);
  for (const sizes of [{}, {logo: null}, {logo: {width: 0, height: 1}}, {logo: {width: 2049, height: 1}}, {logo: {width: 2, height: 1, rgbaBytes: 9}}, {logo: {width: 2, height: 1, fileBytes: 4194305}}, {logo: {width: 2, height: 1, extra: 1}}, {...sharedSizes, other: {width: 1, height: 1}}]) {
    assert.throws(() => project(data, {}, sizes), /Game UI:/);
  }
  assert.doesNotThrow(() => project(data, {}, {logo: {width: 2, height: 1}}));
  data.screens[0].nodes[1].imageId = 'missing';
  assert.throws(() => project(data, {}, sharedSizes), /imageId/);
  // Synthetic trusted metadata exercises arithmetic limits, not PNG decoding.
  const large = ui();
  large.images = ['a', 'b'].map(id => ({...copy(sharedProject.ui.images[0]), id}));
  const sizes = {a: {width: 2048, height: 2048, fileBytes: 2097152}, b: {width: 2048, height: 2048, fileBytes: 2097152}};
  assert.doesNotThrow(() => project(large, {}, sizes));
  large.images.push({...copy(sharedProject.ui.images[0]), id: 'c'}); sizes.c = {width: 1, height: 1};
  assert.throws(() => project(large, {}, sizes), /byte budget/);
  large.images.pop(); delete sizes.c; sizes.b.height = 1; sizes.b.fileBytes++;
  assert.throws(() => project(large, {}, sizes), /byte budget/);
  const many = ui(); const manySizes = {};
  for (let i = 0; i < 64; i++) { many.images.push({...copy(sharedProject.ui.images[0]), id: `i${i}`}); manySizes[`i${i}`] = {width: 2, height: 1}; }
  assert.doesNotThrow(() => project(many, {}, manySizes));
  many.images.push({...copy(sharedProject.ui.images[0]), id: 'i64'}); manySizes.i64 = {width: 2, height: 1};
  assert.throws(() => project(many, {}, manySizes), /64 entries/);
});

test('game UI reserved-looking identifiers cannot change lookup prototypes', () => {
  const data = ui(node('__proto__', 'button'), node('constructor', 'text'));
  data.screens[0].id = '__proto__';
  data.screens[0].nodes[1].bindings = {text: binding('game:__proto__', 'string', 'safe')};
  const result = projectScreen(data, '__proto__', 100, 100, JSON.parse('{"game:__proto__":"own"}'));
  assert.equal(get(result, '__proto__').resolvedText, 'own');
  assert.deepEqual(hitTest(result, 1, 1), {kind: 'activate', screenId: '__proto__', nodeId: '__proto__'});
  assert.equal({}.polluted, undefined);
});

test('game UI standalone global works without CommonJS, DOM or Node globals', () => {
  const context = vm.createContext({});
  const source = fs.readFileSync(path.join(__dirname, '../web/game-ui/layout.js'), 'utf8');
  vm.runInContext(source, context, {timeout: 1000});
  assert.equal(typeof context.VibeGameUI.projectScreen, 'function');
  assert.equal(typeof context.VibeGameUI.hitTest, 'function');
  const result = context.VibeGameUI.projectScreen(sharedProject.ui, 'title', 1280, 720, {}, sharedSizes);
  assert.equal(JSON.stringify(result), JSON.stringify(projectScreen(sharedProject.ui, 'title', 1280, 720, {}, sharedSizes)));
  assert.equal(context.VibeGameUI.hitTest(result, 80, 280).kind, 'activate');
});
