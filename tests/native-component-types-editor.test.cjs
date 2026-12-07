const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');

const windowHeader = fs.readFileSync(require.resolve('../native/desktop/macos/BehaviorForms.h'), 'utf8');
const editorSource = fs.readFileSync(require.resolve('../native/desktop/macos/ComponentTypesEditor.m'), 'utf8');

test('component types editor uses the public behavior-window body property', () => {
  assert.match(windowHeader, /@property\s*\(\s*nonatomic\s*,\s*readonly\s*\)\s*NSStackView\s*\*\s*body\s*;/);
  assert.equal((editorSource.match(/\[self\.body addArrangedSubview:/g) || []).length, 2);
  assert.doesNotMatch(editorSource, /\[_body\s+addArrangedSubview:/);
});
