'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const { plan } = require('../web/commands.js');

function object(id, type, name, x, z) {
  return { id, type, name, x, y: 0, z, scale: 1 };
}

function seed(theme = 'grove') {
  return {
    version: 1, name: '실험장', theme, goal: 1, speed: 4.2,
    objects: [
      object('p1', 'player', '여행자', -4, -2),
      object('g1', 'gate', '오래된 관문', 4, 3),
      object('c1', 'crystal', '작은 빛', 0, 0),
      object('t1', 'tree', '가문비', -3, 0),
      object('t2', 'tree', '소나무', -2, 2)
    ]
  };
}
globalThis.VibeEngine = { starter: seed };
const ofType = (scene, type) => scene.objects.filter(object => object.type === type);
const obj = (scene, id) => scene.objects.find(object => object.id === id);
const run = (prompt, selectedId, scene = seed()) => plan(prompt, scene, selectedId).scene;

test('places named project assets by reference alongside stock actors and preserves the library across scene generation', () => {
  const input = seed();
  const model = {name:'bench.obj',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]};
  input.assets = [{id:'bench',name:'나무 의자',model}];
  const result = run('“나무 의자” 두 개와 바위 한 개를 배치해 줘', null, input);
  assert.equal(result.objects.length, input.objects.length + 3);
  const chairs = result.objects.filter(o => o.assetId === 'bench');
  assert.equal(chairs.length,2);
  assert.deepEqual(chairs.map(o=>o.name), ['나무 의자','나무 의자 2']);
  assert.ok(chairs.every(o => !o.model));
  assert.deepEqual(run('새 게임을 만들어 줘',null,input).assets, input.assets);
  input.assets.push({...input.assets[0],id:'second'});
  assert.throws(() => run('나무 의자 배치',null,input), /같은 이름/);
});

test('compound edits update a private copy and preserve metadata', () => {
  const input = seed();
  const before = structuredClone(input);
  const { scene, summary } = plan('노을빛으로 바꾸고 등불 두 개를 추가해 줘', input);
  assert.equal(scene.theme, 'dusk');
  assert.equal(ofType(scene, 'lamp').length, 2);
  assert.match(summary, /노을/);
  assert.match(summary, /등불 2개/);
  assert.deepEqual(input, before);
  assert.equal(new Set(scene.objects.map(o => o.id)).size, scene.objects.length);
});

test('rejects the entire prompt if its final instruction fails', () => {
  const input = seed();
  const before = structuredClone(input);
  assert.throws(() => plan('나무 2그루를 추가하고; 장면에 오케스트라 음악을 넣어줘', input));
  assert.deepEqual(input, before);
});

test('parses Korean and English mixed asset lists and distributes on free ground', () => {
  for (const prompt of ['나무 세 그루와 바위 두 개를 추가해 줘', 'add three trees and two rocks']) {
    const scene = run(prompt);
    assert.equal(ofType(scene, 'tree').length, 5);
    assert.equal(ofType(scene, 'rock').length, 2);
    const added = scene.objects.slice(5);
    for (const item of added) {
      assert.ok(scene.objects.filter(other => other.id !== item.id).every(other =>
        Math.hypot(item.x - other.x, item.z - other.z) > 1));
    }
  }
});

test('adds ring, row and anchored objects to intended side', () => {
  const ring = ofType(run('수정 4개를 원형으로 배치해 줘'), 'crystal').slice(1);
  assert.ok(ring.some(o => o.x < -1) && ring.some(o => o.x > 1));
  assert.ok(ring.some(o => o.z < -1) && ring.some(o => o.z > 1));
  const row = ofType(run('게이트 오른쪽에 등불 2개를 일렬로 놓아줘'), 'lamp');
  assert.equal(row.length, 2);
  assert.ok(row.every(o => o.x > 4));
  assert.ok(row.every(o => Math.abs(o.z - 3) < 0.25));
  const near = ofType(run('place 1 lamp near the selected tree', 't1'), 'lamp');
  assert.ok(Math.hypot(near[0].x + 3, near[0].z) < 3.5);
  assert.equal(ofType(run('플레이어 주변에 나무 한 그루를 심어 줘'), 'player').length, 1);
});

test('uses object id, unique display name, selection and all-of-type targeting', () => {
  assert.equal(obj(run('선택한 나무를 오른쪽으로 2칸 옮겨 줘', 't2'), 't2').x, 0);
  assert.equal(obj(run('가문비를 보라색으로 바꿔줘'), 't1').color, '#bd8fe8');
  assert.equal(obj(run('move t2 left 3 units'), 't2').x, -5);
  assert.ok(ofType(run('모든 나무 색을 #112233으로 바꿔줘'), 'tree').every(o => o.color === '#112233'));
  assert.throws(() => run('나무를 초록색으로 바꿔줘'), /여러 개/);
  assert.throws(() => run('선택한 수정 색을 빨갛게 바꿔줘', 't1'), /종류/);
});

test('preserves decimals in position and size operations', () => {
  const moved = obj(run('move the player to (1.5, 0, -2.25)'), 'p1');
  assert.deepEqual([moved.x, moved.y, moved.z], [1.5, 0, -2.25]);
  const scene = run('크기를 1.25로 바꿔줘. 이름을 “별 2”로 바꿔줘', 't1');
  assert.equal(obj(scene, 't1').scale, 1.25);
  assert.equal(obj(scene, 't1').name, '별 2');
  assert.equal(obj(run('선택한 발판 크기를 2배로 변경', 'new-pl', {
    ...seed(), objects: [...seed().objects, object('new-pl', 'platform', '중앙 발판', 3, 4)]
  }), 'new-pl').scale, 2);
  assert.throws(() => run('move the player to x=70'), /범위/);
});

test('handles scene rename, new collection game, requested counts and themes', () => {
  const scene = run('눈 덮인 숲에서 나무 4그루와 장애물 2개를 피해 수정 5개를 모으는 게임을 만들어 줘');
  assert.equal(scene.theme, 'frost');
  assert.equal(scene.goal, 5);
  assert.equal(ofType(scene, 'crystal').length, 5);
  assert.equal(ofType(scene, 'hazard').length, 2);
  assert.equal(ofType(scene, 'tree').length, 4);
  assert.equal(ofType(scene, 'gate').length, 1);
  assert.equal(ofType(scene, 'player').length, 1);
  assert.equal(run('게임 이름을 “유리 정원”으로 바꿔 줘').name, '유리 정원');
  assert.equal(run('rename the scene to Lost Woods').name, 'Lost Woods');
});

test('adjusts playable collection goals and guards critical objects', () => {
  const game = run('수집 목표를 5개로 설정해 줘');
  assert.equal(ofType(game, 'crystal').length, 5);
  assert.equal(game.goal, 5);
  assert.equal(run('delete all crystals', null, game).goal, 0);
  assert.throws(() => run('플레이어를 삭제해 줘'), /플레이어/);
  assert.throws(() => run('마지막 게이트를 없애줘'), /게이트/);
  assert.throws(() => run('add a player'), /한 명/);
});

test('combines goal and speed instructions, validates numeric ranges', () => {
  const scene = run('set speed to 5 and set goal to 3');
  assert.equal(scene.speed, 5);
  assert.equal(scene.goal, 3);
  assert.equal(run('플레이어 속도를 두 배로 해줘').speed, 8.4);
  assert.equal(run('move faster').speed, 5.25);
  assert.throws(() => run('속도를 0으로 설정해 줘'), /범위/);
  assert.throws(() => run('목표를 1.5개로 바꿔줘'), /정수/);
  assert.throws(() => run('수정 -3개를 추가해 줘'), /범위/);
  assert.throws(() => run('add 257 trees'), /범위/);
});

test('reports unsupported or unselected operations and preserves original state', () => {
  for (const command of ['', '...', '나무 3그루를 추가하지 말아줘', 'generate an opera soundtrack']) {
    assert.throws(() => run(command));
  }
  assert.throws(() => run('선택한 오브젝트를 삭제해 줘'), /선택/);
});

test('creates timed race and survival rules without rebuilding the current level on mode change', () => {
  const race = run('30초 안에 출구에 도착하는 레이스로 바꿔 줘');
  assert.deepEqual(race.rules, { mode: 'race', seconds: 30, presetVersion: 1 });
  assert.deepEqual(race.objects, seed().objects);
  const survival = run('20초 동안 가시를 피하는 생존 게임을 만들어 줘');
  assert.deepEqual(survival.rules, { mode: 'survive', seconds: 20, presetVersion: 1 });
  assert.equal(ofType(survival, 'hazard').length, 3);
  const collection = run('수집 모드로 바꿔 줘', null, survival);
  assert.deepEqual(collection.rules, { mode: 'collect', seconds: 20, presetVersion: 1 });
  assert.deepEqual(collection.objects, survival.objects);
});

test('timer changes preserve active mode and reject values outside engine bounds', () => {
  const scene = run('switch to survival mode');
  assert.deepEqual(scene.rules, { mode: 'survive', seconds: 60, presetVersion: 1 });
  assert.equal(ofType(scene, 'hazard').length, 3);
  assert.deepEqual(run('제한 시간을 45초로 바꿔 줘', null, scene).rules, { mode: 'survive', seconds: 45, presetVersion: 1 });
  assert.deepEqual(run('set timer to 1 minute 15 seconds', null, scene).rules, { mode: 'survive', seconds: 75, presetVersion: 1 });
  assert.throws(() => run('제한 시간을 4초로 설정해 줘'), /5 ~ 600/);
  assert.throws(() => run('switch to a 601 second race'), /5 ~ 600/);
});

test('does not replace project when adding an asset to an existing game', () => {
  const scene = run('add two rocks to my game');
  assert.equal(scene.name, seed().name);
  assert.equal(ofType(scene, 'rock').length, 2);
  assert.equal(scene.objects.length, seed().objects.length + 2);
});

test('reads independent counts and colors when a prompt repeats an asset', () => {
  const scene = run('빨간 수정 세 개와 파란 수정 두 개를 추가해 줘');
  const added = ofType(scene, 'crystal').slice(1);
  assert.equal(added.filter(o => o.color === '#ef6a68').length, 3);
  assert.equal(added.filter(o => o.color === '#6195ed').length, 2);
});

test('distinguishes changing a goal by an amount from setting its value', () => {
  assert.equal(run('수정 목표를 두 개 늘려 줘').goal, 3);
  assert.equal(run('수정 목표를 두 개로 늘려 줘').goal, 2);
  assert.equal(run('제한 시간을 한 분으로 바꿔 줘').rules.seconds, 60);
  assert.equal(run('게임 이름을 Sky.Dot로 바꿔 줘').name, 'Sky.Dot');
});

test('real starter, OBJ importer and validator preserve mesh geometry through local edits', () => {
  const fs = require('node:fs');
  const path = require('node:path');
  const vm = require('node:vm');
  const engine = vm.createContext({ TextEncoder });
  vm.runInContext('globalThis.window = globalThis;', engine);
  for (const script of ['scene/transforms.js', 'scene/components.js', 'scene/format.js', 'commands.js']) {
    vm.runInContext(fs.readFileSync(path.join(__dirname, '../web', script), 'utf8'), engine);
  }
  const scene = engine.VibeEngine.starter('grove');
  const target = scene.objects.find(o => o.type === 'crystal');
  target.model = engine.VibeEngine.importOBJ('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3', '별.obj');
  const data = JSON.stringify(target.model);
  const changed = engine.VibeCommands.plan('선택한 수정을 오른쪽으로 1칸 옮기고 보라색으로 바꿔줘', scene, target.id).scene;
  const updated = changed.objects.find(o => o.id === target.id);
  assert.ok(Math.abs(updated.x - (target.x + 1)) < 1e-9);
  assert.equal(updated.color, '#bd8fe8');
  assert.equal(JSON.stringify(updated.model), data);
  assert.equal(target.color, undefined);
  const restored = engine.VibeEngine.validate(JSON.parse(JSON.stringify(changed)));
  assert.equal(JSON.stringify(restored.objects.find(o => o.id === target.id).model), data);
});

test('sets exact scene gravity including zero and accepts both physics command languages', () => {
  const physics = run('중력을 4로 바꿔 줘');
  assert.deepEqual(physics.physics, { gravity: 4 });
  assert.deepEqual(run('set gravity to 9.81', null, physics).physics, { gravity: 9.81 });
  assert.equal(run('무중력으로 해 줘', null, physics).physics.gravity, 0);
  assert.equal(run('set gravity to 0.005').physics.gravity, 0.005);
  assert.throws(() => run('중력을 30.5로 바꿔줘'), /0 ~ 30/);
  assert.throws(() => run('중력을 조절해 줘'), /숫자/);
});

test('configures drop, shape and body materials independently while retaining the original object', () => {
  const scene = run('바위 1개를 추가해 줘');
  const rock = ofType(scene, 'rock')[0];
  const dynamic = run('선택한 바위를 동적 강체로 바꿔 줘', rock.id, scene);
  assert.deepEqual(obj(dynamic, rock.id).body, { kind: 'dynamic', shape: 'sphere', mass: 1, friction: 0.5, bounce: 0.2 });
  const dropped = run('선택한 바위를 높이 5에서 떨어뜨려 줘', rock.id, dynamic);
  assert.equal(obj(dropped, rock.id).y, 5);
  const tuned = run('질량을 3, 마찰 계수는 0.35, 반발력은 0.7로 설정해 줘', rock.id, dropped);
  assert.deepEqual(obj(tuned, rock.id).body, { kind: 'dynamic', shape: 'sphere', mass: 3, friction: 0.35, bounce: 0.7 });
  const fixed = run('set the selected rock to a static box collider', rock.id, tuned);
  assert.deepEqual(obj(fixed, rock.id).body, { kind: 'static', shape: 'box', mass: 3, friction: 0.35, bounce: 0.7 });
  const cleared = run('강체를 해제해 줘', rock.id, fixed);
  assert.equal(obj(cleared, rock.id).body, undefined);
  assert.equal(obj(cleared, rock.id).y, 5);
  assert.equal(rock.body, undefined);
  assert.equal(rock.y, 0);
});

test('applies bodies only to supported props and preserves scene on a bad compound command', () => {
  const original = seed();
  for (const cmd of ['플레이어를 동적 강체로 바꿔줘', 'set the mass of the player to 2',
      '중력을 4로 바꾸고 수정을 높이 5에서 떨어뜨려 줘']) {
    assert.throws(() => plan(cmd, original), /강체/);
  }
  assert.equal(original.physics, undefined);
  assert.throws(() => run('마찰을 1.01로 바꿔줘', 't1'), /0 ~ 1/);
  assert.throws(() => run('drop the selected tree from 15', 't1'), /0 ~ 12/);
  assert.throws(() => run('set mass to 0.05', 't1'), /0.1 ~ 100/);
  assert.deepEqual(obj(run('set friction to .007', 't1'), 't1').body.friction, .007);
});

test('adding dynamic bodies configures new objects together, preserving originals', () => {
  const scene = run('동적 강체인 바위 2개를 추가해 줘');
  assert.equal(ofType(scene, 'rock').length, 2);
  assert.ok(ofType(scene, 'rock').every(o => o.body.kind === 'dynamic'));
  assert.ok(!ofType(scene, 'tree').some(o => o.body));
  const edited = run('모든 바위를 고정 강체로 바꿔 줘', null, scene);
  assert.ok(ofType(edited, 'rock').every(o => o.body.kind === 'static'));
});

test('requesting the physics scene calls its specific template without resetting incidental edits', () => {
  const original = globalThis.VibeEngine.starter;
  const calls = [];
  globalThis.VibeEngine.starter = kind => { calls.push(kind); return { ...seed(), name: '물리 놀이터' }; };
  try {
    const scene = run('물리 실험 장면을 만들어 줘');
    assert.deepEqual(calls, ['physics']);
    assert.equal(scene.name, '물리 놀이터');
    const edited = run('물리 실험 장면에 바위 2개를 추가해 줘', null, scene);
    assert.equal(ofType(edited, 'rock').length, 2);
    assert.deepEqual(calls, ['physics']);
  } finally { globalThis.VibeEngine.starter = original; }
});

test('physics words inside object names do not override delete, rename or recolor intent', () => {
  for (const name of ['낙하 상자', '중력 상자', 'Drop Box', 'Mass Box']) {
    const target = object('physics-prop', 'platform', name, 3, -1);
    const scene = { ...seed(), objects: [...seed().objects, target] };
    const recolored = run(name + '를 빨간색으로 바꿔 줘', null, scene);
    assert.equal(obj(recolored, target.id).color, '#ef6a68');
    assert.equal(obj(recolored, target.id).body, undefined);
    assert.equal(obj(run(name + '를 삭제해 줘', null, scene), target.id), undefined);
  }
});

test('selected placement reference keeps its original body when adding dynamic props beside it', () => {
  for (const prompt of ['선택한 나무 옆에 동적 강체 바위 2개를 추가해 줘', 'add 2 dynamic rocks next to selected tree']) {
    const edited = run(prompt, 't1');
    const rocks = ofType(edited, 'rock');
    assert.equal(rocks.length, 2);
    assert.ok(rocks.every(o => o.body.kind === 'dynamic'));
    assert.equal(obj(edited, 't1').body, undefined);
  }
});
