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
  assert.match(editorSource, /NSInteger _selectedIndex;/);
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

test('manual gives the platform-specific menu path and initial value budget', () => {
  assert.match(manualSource, /macOS의 프로젝트 메뉴 → 사용자 컴포넌트 정의, Windows의 편집 메뉴 → 사용자 컴포넌트 정의/);
  assert.match(manualSource, /초기 record JSON은 256 KiB까지/);
});
