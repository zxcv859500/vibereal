const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');

const windowHeader = fs.readFileSync(require.resolve('../native/desktop/macos/BehaviorForms.h'), 'utf8');
const editorSource = fs.readFileSync(require.resolve('../native/desktop/macos/ComponentTypesEditor.m'), 'utf8');
const windowsSource = fs.readFileSync(require.resolve('../native/desktop/windows/behavior_editor.cpp'), 'utf8');
const manualSource = fs.readFileSync(require.resolve('../web/manual.html'), 'utf8');

test('component types editor uses the public behavior-window body property', () => {
  assert.match(windowHeader, /@property\s*\(\s*nonatomic\s*,\s*readonly\s*\)\s*NSStackView\s*\*\s*body\s*;/);
  assert.ok((editorSource.match(/\[self\.body addArrangedSubview:/g) || []).length >= 5);
  assert.doesNotMatch(editorSource, /\[_body\s+addArrangedSubview:/);
});

test('Mac editor exposes field rows and keeps an advanced path for nested descriptors', () => {
  assert.match(editorSource, /@selector\(addField:\)/);
  assert.match(editorSource, /component-field-kind/);
  assert.match(editorSource, /component-field-initial/);
  assert.match(editorSource, /editAdvancedJSON:/);
  assert.match(editorSource, /VRComponentFieldType\(kind\)/);
  assert.match(editorSource, /NSInteger _selectedIndex,_projectFormat;/);
  assert.match(editorSource, /item\.representedObject=@\(i\)/);
  assert.match(editorSource, /_definitions\[_selectedIndex\]=definition;/);
  assert.match(editorSource, /initialData\.length>\(256<<10\)/);
  assert.match(editorSource, /if\(error\)\{\s*\[self showError:error\];\s*if\(previous>=0&&previous<_typePopup\.numberOfItems\)\[_typePopup selectItemAtIndex:previous\];\s*return;\s*\}/);
  assert.match(editorSource, /if\(!\[child isKindOfClass:NSDictionary\.class\]\)return @\"\";/);
});

test('Windows editor builds strict record fields and keeps revision-bound host commits', () => {
  assert.match(windowsSource, /componentFieldType\(kind\)/);
  assert.match(windowsSource, /componentFieldValueMatches\(kind,value\)/);
  assert.match(windowsSource, /componentTypesSet/);
  assert.match(windowsSource, /baseProjectRevision/);
  assert.match(windowsSource, /advancedJSON\(\)/);
  assert.match(windowsSource, /fieldSpecs\[2\]\["maxLength"\]=256<<10/);
  assert.match(windowsSource, /nextInitial\.dump\(\)\.size\(\)>\(256u<<10\)/);
  assert.match(windowsSource, /if\(!child\.is_object\(\)\)return \{\};/);
  assert.match(windowsSource, /!field\.at\(\"name\"\)\.is_string\(\)/);
});

test('native component type editors reserve the same built-in IDs as browser and Go validators', () => {
  for (const id of ['render','collider','trigger','controller','gameplay','light','animation','custom']) {
    assert.ok(windowsSource.includes(`"${id}"`), `Windows editor must reserve ${id}`);
    assert.ok(editorSource.includes(`@"${id}"`), `Mac editor must reserve ${id}`);
  }
  assert.match(windowsSource, /projectFormat>=30\)\{reserved\.insert\("light"\);reserved\.insert\("animation"\);\}/);
  assert.match(editorSource, /_projectFormat>=30\)\{\[reserved addObject:@"light"\];\[reserved addObject:@"animation"\];\}/);
  assert.match(editorSource, /initWithDefinitions:\(NSArray \*\)definitions projectFormat:\(NSInteger\)projectFormat/);
});

test('manual gives the platform-specific menu path and initial value budget', () => {
  assert.match(manualSource, /macOS의 프로젝트 메뉴 → 사용자 컴포넌트 정의, Windows의 편집 메뉴 → 사용자 컴포넌트 정의/);
  assert.match(manualSource, /초기 record JSON은 256 KiB까지/);
  assert.match(manualSource, /형식 17–29 프로젝트에서 사용자 타입 ID <code>light<\/code> 또는 <code>animation<\/code>을 사용 중이면, 이 형식 30 기능을 저장하기 전에/);
});

test('both native editors explain field limits and rejected-save recovery in context', () => {
  assert.match(editorSource, /VRBehaviorButton\(@"작성 도움말",self,@selector\(showAuthoringHelp:\)\)/);
  assert.match(editorSource, /기본 폼 배열·맵은 128개 항목까지/);
  assert.match(editorSource, /한 타입의 전체 초기 record는 256 KiB까지/);
  assert.match(editorSource, /기존 사용처의 필드\/종류를 맞추거나 해당 사용자 컴포넌트를 제거/);
  assert.match(editorSource, /창을 닫을 때 미적용 초안이 사라집니다\. 필요한 초안을 별도 메모로 보관/);
  assert.match(windowsSource, /button\(L"작성 도움말",34,/);
  assert.match(windowsSource, /if\(id==34\)\{showAuthoringHelp\(\);return;\}/);
  const commandStart = windowsSource.indexOf('void command(int id,int notice) override');
  const helpCommand = windowsSource.indexOf('if(id==34){showAuthoringHelp();return;}', commandStart);
  const staleCommand = windowsSource.indexOf('if(stale)throw std::runtime_error', commandStart);
  assert.ok(helpCommand >= 0 && staleCommand > helpCommand);
  assert.match(windowsSource, /기본 폼 배열·맵은 128개 항목까지/);
  assert.match(windowsSource, /한 타입의 전체 초기 record는 256 KiB까지/);
  assert.match(windowsSource, /기존 사용처의 필드\/종류를 맞추거나 해당 사용자 컴포넌트를 제거/);
  assert.match(windowsSource, /창을 닫을 때 미적용 초안이 사라집니다\. 필요한 초안을 별도 메모로 보관/);
  assert.match(manualSource, /정의 창의 작성 도움말에는 필드·JSON 한도와 기존 인스턴스 값을 맞춰 저장을 복구하는 절차가 있습니다/);
  assert.match(manualSource, /revision이 오래됐다는 오류가 나면 창을 닫을 때 미적용 초안이 사라지므로, 필요한 내용을 별도 메모에 보관/);
});

test('Mac authoring help stays available while a save is pending', () => {
  assert.match(editorSource, /_authoringHelpButton=VRBehaviorButton\(@"작성 도움말",self,@selector\(showAuthoringHelp:\)\)/);
  assert.match(editorSource, /- \(void\)applyDraft:\(id\)sender \{\s*\[super applyDraft:sender\];\s*if\(self\.pending\)_authoringHelpButton\.enabled=YES;\s*\}/);
});
