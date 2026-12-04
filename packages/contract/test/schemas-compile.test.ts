import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkManifest } from '../src/index.js'
import { compileEverySchema, validator } from '../src/validate.js'

void test('every schema a contract validator holds compiles, though each compiles only when it first checks a value', () => {
  assert.ok(compileEverySchema() >= 24)
  assert.equal(checkManifest({}).ok, false)
})

void test('a schema that cannot compile fails the compile of every schema, so CI catches it before a check does', () => {
  validator({ type: 'string', colour: 'blue' })
  assert.throws(() => compileEverySchema(), /colour/)
})
