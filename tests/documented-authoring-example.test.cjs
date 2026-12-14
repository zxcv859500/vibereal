const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');

global.window = global;
global.THREE = require('../web/vendor/three.min.js');
global.CANNON = require('../web/vendor/cannon.min.js');
for (const name of ['scene/transforms', 'scene/value_types', 'scene/components', 'scene/format', 'render/art', 'physics', 'runtime/mesh', 'runtime/behavior', 'runtime/simulation', 'commands', 'runtime/levels']) require('../web/' + name + '.js');

const project = JSON.parse(fs.readFileSync('examples/Authoring-Contracts.vibereal.json', 'utf8'));
const guide = fs.readFileSync('docs/AUTHORING-EXAMPLES.ko.md', 'utf8');
function snippet(name) {
  const marker = new RegExp('<!-- snippet: ' + name + ':start -->\\s*```json\\s*([\\s\\S]*?)\\s*```\\s*<!-- snippet: ' + name + ':end -->');
  const match = guide.match(marker);
  assert.ok(match, `documented ${name} JSON snippet exists`);
  return JSON.parse(match[1]);
}

test('documented component, behavior and AI examples exactly match the runnable project', () => {
  assert.deepEqual(snippet('component-type'), project.componentTypes[0]);
  assert.deepEqual(snippet('behavior-rules'), project.levels[0].scene.logic.rules);
  assert.deepEqual(snippet('ai-patch'), {
    summary: '체력과 상태 태그를 수정했습니다.',
    componentEdits: [{ id: 'hero', components: [{ type: 'custom', values: { vitals: { health: 75, tags: ['field', 'potion'] } } }] }],
  });
  for (const path of ['../examples/Authoring-Contracts.vibereal.json', 'PROPERTY-QUERY-CONTRACT.ko.md', 'COMPONENT-TYPES-DESIGN.ko.md']) {
    assert.ok(fs.existsSync(require('node:path').resolve('docs', path)), `${path} resolves from guide`);
  }
  assert.match(guide, /COMPONENT-TYPES-DESIGN\.ko\.md#사용자-정의-데이터-컴포넌트-계약/);
  assert.match(fs.readFileSync('docs/COMPONENT-TYPES-DESIGN.ko.md', 'utf8'), /^# 사용자 정의 데이터 컴포넌트 계약$/m);
  const manual = fs.readFileSync('web/manual.html', 'utf8');
  assert.match(manual, /href="\.\.\/docs\/AUTHORING-EXAMPLES\.ko\.md"/);
  for (const path of ['docs/BEHAVIOR-CONTRACT.ko.md', 'docs/PROPERTY-QUERY-CONTRACT.ko.md', 'docs/COMPONENT-TYPES-DESIGN.ko.md', 'docs/PROJECT-FUNCTION-CONTRACT.ko.md']) {
    assert.match(fs.readFileSync(path, 'utf8'), /AUTHORING-EXAMPLES\.ko\.md/, `${path} links to the runnable guide`);
  }
});

test('project validation and live behavior read actor properties independently of custom data', () => {
  const scene = structuredClone(project.levels[0].scene);
  const checked = VibeEngine.validate(scene, project.projectFunctions, {
    projectVersion: project.version,
    prefabs: project.prefabs,
    componentTypes: project.componentTypes,
  });
  const runtime = VibeSimulation.create(checked, [], project.projectFunctions);
  const variables = () => runtime.snapshot().logic.variables;
  assert.equal(variables()['level:doorX'], 5);
  assert.equal(variables()['game:interactions'], 0);
  runtime.input({ keys: ['KeyE'], jump: 0, paused: false });
  runtime.advance(0.05);
  assert.equal(variables()['level:doorX'], 6);
  assert.equal(variables()['game:interactions'], 1);
  assert.deepEqual(scene.objects.find(object => object.id === 'hero').components.custom.vitals, { health: 100, tags: ['field'] });
});
