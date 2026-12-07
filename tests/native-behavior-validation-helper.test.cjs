const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');

const source = fs.readFileSync(require.resolve('../native/desktop/macos/BehaviorValidation.m'), 'utf8');

test('macOS behavior validation declares its composite type guard before use', () => {
  const declaration = source.indexOf('static BOOL compositeType(id type)');
  const use = source.indexOf('compositeType(element[@"kind"])');

  assert.notEqual(declaration, -1);
  assert.ok(use > declaration);
  assert.match(source, /static BOOL compositeType\(id type\) \{ return \[type isKindOfClass:NSString\.class\] && \[@\[@"array",@"map",@"record"\] containsObject:type\]; \}/);
});
