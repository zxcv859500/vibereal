'use strict';

const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const hierarchy = require('../web/scene/hierarchy.js');

const object = (id, name, type = 'rock', parentId) => ({id, name, type, ...(parentId ? {parentId} : {})});
const shape = nodes => nodes.map(node => ({id:node.object.id, children:shape(node.children)}));

test('scene hierarchy nests children and grandchildren while preserving scene order', () => {
  const objects = [
    object('child', '문짝', 'gate', 'door'),
    object('door', '문', 'platform'),
    object('sibling', '열쇠', 'crystal', 'door'),
    object('root', '바닥', 'platform'),
    object('grandchild', '경첩', 'rock', 'child'),
  ];
  assert.deepEqual(shape(hierarchy.build(objects)), [
    {id:'door', children:[{id:'child', children:[{id:'grandchild', children:[]}]}, {id:'sibling', children:[]}]},
    {id:'root', children:[]},
  ]);
  assert.equal(objects[0].parentId, 'door');
});

test('renderless general entities are identified as logical entities', () => {
  assert.equal(hierarchy.isLogicalEntity({type:'entity',components:{}}), true);
  assert.equal(hierarchy.isLogicalEntity({type:'entity',components:{trigger:{shape:'box'}}}), true);
  assert.equal(hierarchy.isLogicalEntity({type:'entity',components:{render:{shape:'box'}}}), false);
  assert.equal(hierarchy.isLogicalEntity({type:'rock'}), false);
});

test('search keeps matching objects and their full ancestor path, but drops unrelated branches', () => {
  const objects = [
    object('world', '월드', 'rock'),
    object('room', '북쪽 방', 'rock', 'world'),
    object('key', '황금 열쇠', 'crystal', 'room'),
    object('stone', '돌', 'rock', 'room'),
    object('other', '남쪽 방', 'rock', 'world'),
    object('loose', '수정', 'crystal'),
  ];
  const filtered = hierarchy.build(objects, '황금', {crystal:'수정'});
  assert.deepEqual(shape(filtered), [{id:'world', children:[{id:'room', children:[{id:'key', children:[]}]}]}]);
  assert.deepEqual(shape(hierarchy.build(objects, '수정', {crystal:'수정'})), [
    {id:'world', children:[{id:'room', children:[{id:'key', children:[]}]}]},
    {id:'loose', children:[]},
  ]);
  assert.deepEqual(shape(hierarchy.build(objects, '')), [
    {id:'world', children:[{id:'room', children:[{id:'key', children:[]}, {id:'stone', children:[]}]}, {id:'other', children:[]}]},
    {id:'loose', children:[]},
  ]);
});

test('missing parents are shown at the scene root and malformed cycles do not hide nodes', () => {
  const objects = [object('orphan', '고아', 'rock', 'deleted'), object('a', 'A', 'rock', 'b'), object('b', 'B', 'rock', 'a')];
  assert.deepEqual(shape(hierarchy.build(objects)), [
    {id:'orphan', children:[]},
    {id:'a', children:[{id:'b', children:[]}]},
  ]);
});

test('parent selector offers scene root, excludes self and descendants, and disambiguates duplicate names', () => {
  const objects = [
    object('world', '월드', 'rock'),
    object('item', '수정', 'crystal', 'world'),
    object('child', '문짝', 'gate', 'item'),
    object('other', '수정', 'crystal'),
    object('sibling', '방', 'rock', 'world'),
  ];
  assert.deepEqual(hierarchy.parentChoices(objects, 'item', {rock:'바위', crystal:'수정', gate:'관문'}), {
    '':'없음',
    world:'월드 · 바위',
    other:'수정 · 수정 (other)',
    sibling:'방 · 바위',
  });
});

test('searchable parent choices resolve exact labels and reject unlisted text', () => {
  const choices=hierarchy.parentChoices([
    object('item','수정','crystal'),
    object('other','수정','crystal'),
  ],'item',{crystal:'수정'});
  assert.equal(hierarchy.choiceKey(choices,'없음'),'');
  assert.equal(hierarchy.choiceKey(choices,'수정 · 수정 (other)'),'other');
  assert.equal(hierarchy.choiceKey(choices,'other'),'other');
  assert.equal(hierarchy.choiceKey(choices,'수정'),null);
  assert.equal(hierarchy.choiceKey(choices,'없는 항목'),null);
});

test('searchable parent choices disambiguate names that differ only by case', () => {
  const choices=hierarchy.parentChoices([
    object('selected','선택','rock'),
    object('door-upper','Door','rock'),
    object('door-lower','door','rock'),
  ],'selected',{rock:'바위'});
  assert.equal(choices['door-upper'],'Door · 바위 (door-upper)');
  assert.equal(choices['door-lower'],'door · 바위 (door-lower)');
  assert.equal(hierarchy.choiceKey(choices,choices['door-upper']),'door-upper');
  assert.equal(hierarchy.choiceKey(choices,choices['door-lower']),'door-lower');
});

test('drag reparenting allows ancestors or scene root but rejects self and every descendant', () => {
  const objects = [
    object('world', '월드', 'rock'),
    object('room', '방', 'rock', 'world'),
    object('item', '수정', 'crystal', 'room'),
    object('child', '문짝', 'gate', 'item'),
    object('outside', '야외', 'rock'),
  ];
  assert.equal(hierarchy.canSetParent(objects, 'item', 'world'), true);
  assert.equal(hierarchy.canSetParent(objects, 'item', 'outside'), true);
  assert.equal(hierarchy.canSetParent(objects, 'item', null), true);
  assert.equal(hierarchy.canSetParent(objects, 'item', 'item'), false);
  assert.equal(hierarchy.canSetParent(objects, 'item', 'child'), false);
  assert.equal(hierarchy.canSetParent(objects, 'item', 'missing'), false);
});

test('sibling reordering changes only scene array order and keeps hierarchy ownership and object data', () => {
  const objects = [
    object('world', '월드'),
    {...object('a', 'A', 'rock', 'world'), color:'#aabbcc'},
    object('a-child', 'A 자식', 'rock', 'a'),
    object('b', 'B', 'rock', 'world'),
    object('outside', '바깥'),
    object('c', 'C', 'rock', 'world'),
  ];
  const reordered = hierarchy.reorderSiblings(objects, 'c', 'a', 'before');
  assert.deepEqual(reordered.map(item=>item.id), ['world','c','a-child','a','outside','b']);
  assert.deepEqual(shape(hierarchy.build(reordered)), [
    {id:'world',children:[{id:'c',children:[]},{id:'a',children:[{id:'a-child',children:[]}]},{id:'b',children:[]}]},
    {id:'outside',children:[]},
  ]);
  assert.deepEqual(hierarchy.reorderSiblings(objects, 'a', 'b', 'after').map(item=>item.id), ['world','b','a-child','a','outside','c']);
  assert.equal(reordered.find(item=>item.id==='a').color, '#aabbcc');
  assert.equal(reordered[2], objects[2]);
  assert.equal(objects[1].id, 'a');
  assert.equal(objects[1].parentId, 'world');
  assert.equal(hierarchy.canReorderSiblings(objects, 'a', 'b'), true);
  assert.equal(hierarchy.canReorderSiblings(objects, 'a', 'a-child'), false);
  assert.equal(hierarchy.canReorderSiblings(objects, 'a', 'outside'), false);
  assert.equal(hierarchy.reorderSiblings(objects, 'a', 'b', 'before'), null);
  assert.equal(hierarchy.reorderSiblings(objects, 'b', 'a', 'after'), null);
  assert.equal(hierarchy.reorderSiblings(objects, 'a', 'b', 'sideways'), null);
  assert.equal(hierarchy.reorderSiblings(objects, 'c', 'a', 'before', '검색어'), null);
});

test('keyboard sibling moves resolve only the adjacent direct sibling in scene order', () => {
  const objects = [
    object('world', '월드'),
    object('a', 'A', 'rock', 'world'),
    object('child', '자식', 'rock', 'a'),
    object('b', 'B', 'rock', 'world'),
    object('outside', '바깥'),
  ];
  assert.equal(hierarchy.adjacentSibling(objects, 'b', -1), 'a');
  assert.equal(hierarchy.adjacentSibling(objects, 'a', 1), 'b');
  assert.equal(hierarchy.adjacentSibling(objects, 'a', -1), null);
  assert.equal(hierarchy.adjacentSibling(objects, 'child', 1), null);
  assert.equal(hierarchy.adjacentSibling(objects, 'missing', 1), null);
  assert.equal(hierarchy.adjacentSibling(objects, 'a', 0), null);
});

test('browser editor loads the hierarchy helper before wiring nested scene lists', () => {
  const html = fs.readFileSync(require.resolve('../web/index.html'), 'utf8');
  const editor = fs.readFileSync(require.resolve('../web/editor.js'), 'utf8');
  assert.match(html, /src="\/scene\/hierarchy\.js"><\/script>[\s\S]*?src="\/editor\.js"/);
  assert.match(editor, /window\.VibeHierarchy\.build\(scene\.objects, query, types\)/);
  assert.match(editor, /window\.VibeHierarchy\.parentChoices\(scene\.objects, item\.id, types\)/);
  assert.match(editor, /searchable:true, listId:"parent-options"/);
  assert.match(editor, /option\.value = label;/);
  assert.match(editor, /window\.VibeHierarchy\.choiceKey\(config\.choices, input\.value\)/);
  assert.match(editor, /config\.onChoice\(updated\)/);
  assert.match(editor, /window\.VibeHierarchy\.isLogicalEntity\(object\)/);
  assert.match(editor, /type === "entity" \? "논리 엔티티" : label/);
  assert.match(editor, /if \(type === "entity"\) object\.components = \{\}/);
  assert.match(editor, /표시 없는 논리 엔티티/);
  assert.match(editor, /logical-entity-badge/);
  assert.match(editor, /bindParentDropTarget\(row, object\.id\)/);
  assert.match(editor, /bindParentDropTarget\(\$\("scene-root"\), null\)/);
  assert.match(editor, /row\.draggable = mode === "edit"/);
  assert.match(editor, /event\.dataTransfer\.setData\(objectDragType, object\.id\)/);
  assert.match(editor, /target\.addEventListener\("drop"/);
  assert.match(editor, /siblingDropIntent\(event, target, childId\)/);
  assert.match(editor, /reorderSibling\(childId, target\.dataset\.id, intent\.position\)/);
  assert.match(editor, /next\.objects = window\.VibeHierarchy\.reorderSiblings/);
  assert.match(editor, /onChoice:parentId=>setParent\(item\.id,parentId\)/);
  assert.match(editor, /function hierarchySearchActive\(\)/);
  assert.match(editor, /return position \? \{position, allowed:!hierarchySearchActive\(\)\} : null/);
  assert.match(editor, /if \(!intent\.allowed\)/);
  assert.match(editor, /row\.setAttribute\("aria-keyshortcuts", "Alt\+ArrowUp Alt\+ArrowDown"\)/);
  assert.match(editor, /row\.addEventListener\("keydown"/);
  assert.match(editor, /window\.VibeHierarchy\.adjacentSibling\(scene\.objects, objectId, direction\)/);
  assert.match(editor, /moveSiblingByKeyboard\(object\.id, direction\)/);
  assert.match(editor, /notice\("형제 순서를 변경했습니다\."\)/);
  assert.match(editor, /const blockedReorder = Boolean\(intent && !intent\.allowed\)/);
  assert.match(editor, /형제 순서를 바꾸려면 먼저 계층 검색을 지우세요/);
  assert.match(editor, /if \(!event\.altKey \|\| !direction\) return/);
  assert.match(editor, /querySelectorAll\("\.object-row\[data-id\]"\)/);
});
