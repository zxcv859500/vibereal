const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');

const source = fs.readFileSync(require.resolve('../native/desktop/macos/FunctionEditor.m'), 'utf8');
const start = source.indexOf('- (void)changedType');
const end = source.indexOf('- (void)removeCollision', start);

test('macOS function type defaults use valid Objective-C expression syntax', () => {
  assert.ok(start >= 0 && end > start, 'changedType method is present');
  const method = source.slice(start, end);
  assert.match(method, /_value\[@"initial"\]=\[next isEqual:@"actor"\]\?NSNull\.null:\[next isEqual:@"number"\]\?@0:\[next isEqual:@"boolean"\]\?@NO:@"";/);
});
