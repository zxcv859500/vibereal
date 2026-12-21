'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const web = name => fs.readFileSync(require.resolve('../web/' + name), 'utf8');
const context = {window: {}};
vm.runInNewContext(web('ai_preview.js'), context, {filename: 'ai_preview.js'});
const diff = context.window.VibeAIPlanPreview.diff;
const plain = value => JSON.parse(JSON.stringify(value));

function scene() {
  return {
    version: 13, name: '실험장', theme: 'grove', goal: 1, speed: 4.2,
    rules: {mode: 'collect', seconds: 120, presetVersion: 1}, physics: {gravity: 9.81},
    objects: [{id: 'gate', type: 'gate', name: '관문', x: 2, y: 0, z: 3, scale: 1}],
  };
}

test('semantic preview covers scene, object, model, component, body and portal edits', () => {
  const before = scene();
  const after = structuredClone(before);
  after.name = '새 장면'; after.theme = 'dusk'; after.goal = 2; after.speed = 6;
  after.rules = {mode: 'race', seconds: 90, presetVersion: 1}; after.physics.gravity = 8;
  after.objects[0].x = 4; after.objects[0].color = '#fff';
  after.objects[0].model = {name: '문', vertices: [0, 0, 0, 1, 0, 0, 0, 1, 0], indices: [0, 1, 2]};
  after.objects[0].components = {gameplay: {role: 'exit'}};
  after.objects[0].body = {kind: 'static', shape: 'box'};
  after.objects[0].portal = {levelId: 'next'};
  const changes = plain(diff(before, after));
  const names = changes.map(change => change.name);
  for (const expected of ['장면 이름', '테마', '수집 목표', '이동 속도', '게임 규칙', '제한 시간', '중력', '관문 · 위치', '관문 · 색상', '관문 · 모델 메시'])
    assert.ok(names.includes(expected), expected);
  assert.ok(names.some(name => name.startsWith('관문 · 구성')));
  assert.ok(names.some(name => name.startsWith('관문 · 강체')));
  assert.ok(names.some(name => name.startsWith('관문 · 포탈 연결')));
  assert.match(changes.find(change => change.name === '관문 · 모델 메시').after, /정점 3개 · 면 1개/);
  assert.deepEqual(before, scene(), 'diff must not mutate either input');
});

test('preview reports object and shared asset additions, deletions and geometry changes', () => {
  const before = scene();
  before.assets = [{id: 'chair', name: '의자', model: {name: 'chair.obj', vertices: [0, 0, 0], indices: []}}];
  const after = structuredClone(before);
  after.objects.push({id: 'tree-1', type: 'tree', name: '나무', x: 1, y: 0, z: 1, scale: 1});
  after.objects.shift();
  after.assets[0].model.vertices.push(1, 0, 0, 0, 1, 0);
  after.assets.push({id: 'lamp', name: '등불', model: {name: 'lamp.obj', vertices: [], indices: []}});
  const changes = plain(diff(before, after));
  assert.ok(changes.some(change => change.name.startsWith('추가 · 나무')));
  assert.ok(changes.some(change => change.name.startsWith('삭제 · 관문')));
  assert.ok(changes.some(change => change.name.startsWith('의자 · 이름/모델') && /정점 3개/.test(change.after)));
  assert.ok(changes.some(change => change.name.startsWith('추가 · 등불')));
});

test('logic diffs identify new keyed entries once and an unchanged scene is empty', () => {
  const before = scene();
  const after = structuredClone(before);
  after.logic = {version: 9, variables: [{id: 'score', name: '점수', type: 'number'}], rules: [], functions: [], signals: []};
  const changes = plain(diff(before, after));
  const added = changes.filter(change => change.name.includes('variables[score]'));
  assert.equal(added.length, 1);
  assert.equal(plain(diff(before, before)).length, 0);
});

test('object key order alone does not produce a semantic change', () => {
  const before = scene();
  before.objects[0].components = {gameplay: {role: 'exit'}, physics: {mass: 1}};
  const after = structuredClone(before);
  after.objects[0].components = {physics: {mass: 1}, gameplay: {role: 'exit'}};
  assert.equal(plain(diff(before, after)).length, 0);
});

test('keyed action order changes are visible because priority can affect behavior', () => {
  const before = scene();
  before.logic = {version: 9, variables: [], rules: [{id: 'first'}, {id: 'second'}], functions: [], signals: []};
  const after = structuredClone(before);
  after.logic.rules.reverse();
  const changes = plain(diff(before, after));
  assert.ok(changes.some(change => change.name.endsWith('rules · 순서')));
});

test('preview limits long plans and labels the omitted change count', () => {
  const before = scene();
  const after = structuredClone(before);
  after.objects = Array.from({length: 50}, (_, index) => ({id: `tree-${index}`, type: 'tree', name: `나무 ${index}`, x: index, y: 0, z: 0, scale: 1}));
  const changes = plain(diff(before, after));
  assert.equal(changes.length, 41);
  assert.equal(changes.at(-1).name, '나머지 변경');
  assert.match(changes.at(-1).after, /변경은 이 미리보기에서 접었습니다/);
});

test('editor loads the preview before use and rechecks revision and storage conflict after review', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  assert.match(html, /id="ai-preview-dialog"/);
  assert.match(html, /src="\/ai_preview\.js"><\/script><script src="\/editor\.js"/);
  assert.match(editor, /assertPlanIsCurrent\(baseRevision\);[\s\S]*?await reviewPlan\(summary,changes\);[\s\S]*?assertPlanIsCurrent\(baseRevision\);[\s\S]*?apply\(candidate,selection\);/);
  assert.match(editor, /\$\("ai-preview-summary"\)\.textContent = summary/);
  assert.match(editor, /waiting\.querySelector\("\.message-body"\)\.textContent = withUsage\(summary\)/);
  assert.match(editor, /list\.append\(row\)/);
  assert.match(editor, /el\("dd", change\.before/);
});

test('browser editor runs headless playtests and stages repair candidates for review', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  assert.match(html, /id="prompt-mode-toggle"[^>]*>자동 플레이 검사/);
  assert.match(editor, /fetch\("\/api\/playtest\/run"/);
  assert.match(editor, /projectContext \? \{project:projectContext,reportId\} : \{scene:context,reportId\}/);
  assert.match(editor, /addPlaytestRepairAction\(waiting,report,context,baseRevision\)/);
  assert.match(editor, /button\.disabled = disabled \|\| conflict \|\| Number\(button\.dataset\.revision\) !== revision/);
  assert.match(editor, /await reviewPlan\(summary,changes\);[\s\S]*?apply\(candidate,selectedId\);/);
});

test('browser Game UI projects are preserved and sent whole to headless playtests', () => {
  const editor = web('editor.js');
  assert.doesNotMatch(editor, /&& !project\.ui/);
  assert.match(editor, /currentProjectDocument\(sceneContext\)/);
  assert.match(editor, /const payload = context\?\.levels \? \{project:context,prompt\} : \{scene:context,prompt\}/);
  assert.match(editor, /addPlaytestRepairAction\(waiting,report,context,baseRevision\)/);
  assert.match(editor, /UI 버튼 \$\{step\.uiAction\.screenId\}\/\$\{step\.uiAction\.nodeId\}/);
  assert.match(editor, /playtestReportText\(report,uiProject\)/);
  assert.match(editor, /Game UI는 읽기 전용 진단 문맥으로 사용합니다/);
  assert.match(editor, /VibeAIPlanPreview\.diff\(sourceScene,candidate\)/);
});

test('non-UI multi-level browser playtests retain scene-only repair context', () => {
  const editor = web('editor.js');
  assert.match(editor, /const uiProject = Boolean\(browserProject\?\.ui\);[\s\S]*?const context = uiProject \? currentProjectDocument\(sceneContext\) : sceneContext;/);
  assert.match(editor, /const payload = context\?\.levels \? \{project:context,prompt\} : \{scene:context,prompt\}/);
  assert.match(editor, /addPlaytestRepairAction\(waiting,report,context,baseRevision\)/);
});

test('provider selection restores its saved model and endpoint profile', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  assert.match(editor, /const recent = settings\.profiles\?\.\[provider\]/);
  assert.match(editor, /profile\?\.model \|\| defaultModel\[provider\]/);
  assert.match(editor, /profile\?\.endpoint \|\| defaultEndpoint\[provider\]/);
  assert.match(editor, /settings\.namedProfiles\?\.\[provider\]/);
  assert.match(editor, /settings\.activeProfiles\?\.\[provider\]/);
  assert.match(editor, /if \(displayedProvider !== null && displayedProvider !== provider\) \{\s*\$\("api-key"\)\.value = "";\s*\$\("clear-key"\)\.checked = false;\s*\}/);
  assert.match(editor, /profile\?\.apiProtocol \|\| defaultAPIProtocol\[provider\]/);
  assert.match(editor, /apiProtocol: provider === "openai" \? \$\("api-protocol"\)\.value : ""/);
  assert.match(editor, /function selectProviderProfile\(\)/);
  assert.match(html, /id="profile-select"/);
  assert.match(html, /id="profile-name"[^>]*maxlength="40"/);
  assert.match(html, /id="api-protocol"/);
  assert.match(html, /프로필에는 모델·서버 주소와 해당 주소의 키 전송 허용이 저장됩니다/);
  assert.match(editor, /mistral:"mistral-small-latest"/);
  assert.match(editor, /mistral: "Mistral"/);
  assert.match(html, /공급자별 API 키는 그 공급자의 프로필이 함께 사용/);
});

test('OpenAI-compatible API protocol is configurable across browser and native settings', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  const mac = fs.readFileSync(require.resolve('../native/desktop/macos/Studio.m'), 'utf8');
  const windows = fs.readFileSync(require.resolve('../native/desktop/windows/main.cpp'), 'utf8');
  const settings = fs.readFileSync(require.resolve('../internal/studio/settings.go'), 'utf8');
  const ai = fs.readFileSync(require.resolve('../internal/studio/ai.go'), 'utf8');
  assert.match(html, /value="responses">Responses API/);
  assert.match(html, /value="chat_completions">Chat Completions API/);
  assert.match(editor, /defaultAPIProtocol = \{openai:"responses"\}/);
  assert.match(editor, /\$\("api-protocol-field"\)\.hidden = provider !== "openai"/);
  assert.match(mac, /@"chat_completions"/);
  assert.match(mac, /@"apiProtocol" : apiProtocol\.selectedItem\.representedObject/);
  assert.match(mac, /if \(!savedAPIProtocol\.length\) savedAPIProtocol = @"responses";/);
  assert.match(mac, /for \(NSMenuItem \*item in apiProtocol\.itemArray\)/);
  assert.doesNotMatch(mac, /selectItemWithRepresentedObject:/);
  assert.match(windows, /"apiProtocol", L"OpenAI 호환 API"/);
  assert.match(windows, /\{"apiProtocol", value\("apiProtocol"\)\}/);
  assert.match(settings, /APIProtocol\s+string `json:"apiProtocol,omitempty"`/);
  assert.match(ai, /s\.Endpoint\+"\/chat\/completions"/);
  assert.match(ai, /"response_format": map\[string\]any/);
});

test('custom OpenAI and Mistral endpoints require target-specific key consent', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  const mac = fs.readFileSync(require.resolve('../native/desktop/macos/Studio.m'), 'utf8');
  const windows = fs.readFileSync(require.resolve('../native/desktop/windows/main.cpp'), 'utf8');
  assert.match(editor, /function setEndpointTrust\(trustedEndpoint = ""\)/);
  assert.match(editor, /mistral:"https:\/\/api\.mistral\.ai\/v1"/);
  assert.match(editor, /provider === "openai" \|\| provider === "mistral"/);
  assert.match(editor, /const providerHasKey = provider => settings\.hasKeys\?\.\[provider\]/);
  assert.match(editor, /이 공급자에 API 키가 저장되어 있습니다/);
  assert.match(editor, /trustedEndpoint: \$\("endpoint-trust"\)\.checked \? endpoint : ""/);
  assert.match(editor, /if \(\$\("endpoint-trust"\)\.checked && endpoint !== \$\("endpoint"\)\.dataset\.authorizedEndpoint\)/);
  assert.match(editor, /OpenAI Responses 또는 Chat Completions API 호환 서버를 사용합니다/);
  assert.match(html, /id="endpoint-trust" type="checkbox"/);
  assert.match(html, /value="mistral">Mistral API/);
  assert.match(html, /이 주소로 공급자 API 키 전송 허용/);
  assert.equal((mac.match(/- \(void\)controlTextDidChange:/g) || []).length, 1);
  assert.match(mac, /if \(notification\.object == _filter\) \{\s*\[self refreshOutliner\];\s*return;/);
  assert.match(mac, /@"mistral"/);
  assert.match(mac, /notification\.object != _prefControls\[@"endpoint"\]/);
  assert.match(mac, /allowKey\.hidden = !needsTrust/);
  assert.match(mac, /trustedEndpoint/);
  assert.match(mac, /_settings\[@"hasKeys"\]\[provider\]/);
  assert.match(mac, /이 주소로 공급자 API 키 전송 허용/);
  assert.match(windows, /field\("trustEndpoint"\)/);
  assert.match(windows, /providerChanged\(true\);/);
  assert.match(windows, /\{"local", "openai", "mistral", "ollama"\}/);
  assert.match(windows, /visible\(field\("trustEndpoint"\), cloud && !defaultKeyEndpoint\)/);
  assert.match(windows, /saved\.value\("hasKeys", Json::object\(\)\)/);
  assert.match(windows, /이 공급자의 키 유지/);
  assert.match(windows, /"trustedEndpoint", value\("trustEndpoint"\)/);
});

test('named provider profiles can be saved and deleted through settings API', () => {
  const editor = web('editor.js');
  const html = web('index.html');
  assert.match(editor, /profileName: provider === "local" \? "" : \$\("profile-name"\)\.value\.trim\(\)/);
  assert.match(editor, /backend\("\/api\/settings\/profile", "DELETE", \{provider, name\}\)/);
  assert.match(editor, /window\.confirm\(`'\$\{name\}' 프로필을 삭제할까요\?`\)/);
  assert.match(html, /id="delete-profile"[^>]*disabled/);
  assert.match(html, /공급자마다 최대 20개까지 저장합니다/);
});

test('editor surfaces provider reported tokens and clearly labels unavailable costs', () => {
  const editor = web('editor.js');
  assert.match(editor, /function aiUsageText\(usage\)/);
  assert.match(editor, /usage\.inputTokens/);
  assert.match(editor, /usage\.outputTokens/);
  assert.match(editor, /공급자가 토큰 수를 보고하지 않았습니다/);
  assert.match(editor, /비용은 공급자 응답에 없어 표시하지 않습니다/);
  assert.match(editor, /aiUsageText\(report\.usage\)/);
  assert.match(editor, /aiUsageText\(result\.proposal\.usage\)/);
  assert.match(editor, /aiUsageText\(result\.usage\)/);
  assert.match(editor, /error\.usage = json\.usage/);
  assert.match(editor, /aiUsageText\(error\.usage\)/);
});

test('native clients use the staged preview protocol and explicit confirmation packets', () => {
  const mac = fs.readFileSync(require.resolve('../native/desktop/macos/Studio.m'), 'utf8');
  const windows = fs.readFileSync(require.resolve('../native/desktop/windows/main.cpp'), 'utf8');
  const host = fs.readFileSync(require.resolve('../internal/studio/ai_plan_preview.go'), 'utf8');
  for (const source of [mac, windows]) {
    assert.match(source, /planPreview/);
    assert.match(source, /applyPlan/);
    assert.match(source, /discardPlan/);
    assert.match(source, /refinePlanReady/);
    assert.match(source, /canRefine/);
    assert.match(source, /추가 요청/);
    assert.match(source, /preview/);
  }
  assert.match(mac, /beginSheetModalForWindow/);
  assert.match(windows, /MessageBoxW\(mainWindow/);
  assert.match(host, /BaseProjectRevision/);
  assert.match(host, /projectForPlan/);
  assert.match(host, /planPreviewChanges/);
  assert.match(host, /planRefine/);
  assert.match(host, /maxAIPlanBatchRequests\s*=\s*6/);
});
