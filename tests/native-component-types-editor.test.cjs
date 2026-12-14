const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');

const windowHeader = fs.readFileSync(require.resolve('../native/desktop/macos/BehaviorForms.h'), 'utf8');
const editorSource = fs.readFileSync(require.resolve('../native/desktop/macos/ComponentTypesEditor.m'), 'utf8');
const windowsSource = fs.readFileSync(require.resolve('../native/desktop/windows/behavior_editor.cpp'), 'utf8');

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
  assert.match(editorSource, /if\(\[next isEqual:previous\]\)next=_selectedID;/);
  assert.match(editorSource, /if\(!\[child isKindOfClass:NSDictionary\.class\]\)return @\"\";/);
});

test('Windows editor builds strict record fields and keeps revision-bound host commits', () => {
  assert.match(windowsSource, /componentFieldType\(kind\)/);
  assert.match(windowsSource, /componentFieldValueMatches\(kind,value\)/);
  assert.match(windowsSource, /componentTypesSet/);
  assert.match(windowsSource, /baseProjectRevision/);
  assert.match(windowsSource, /advancedJSON\(\)/);
  assert.match(windowsSource, /if\(!child\.is_object\(\)\)return \{\};/);
  assert.match(windowsSource, /!field\.at\(\"name\"\)\.is_string\(\)/);
});
