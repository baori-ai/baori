import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectionCalls } from '../src/project/connection-calls.js'

const call = "return this.connection('shop')"

const quiet: readonly [string, string][] = [
  ['a line comment', `// this.connection('payments')\n${call}`],
  ['a block comment', `/* this.connection('payments') */ ${call}`],
  ['a string', `const said = "this.connection('payments')"\n${call}`],
  ['a template', `const said = \`this.connection('payments')\`\n${call}`],
]

for (const [where, source] of quiet) {
  void test(`AC-7: a this.connection() call inside ${where} is not read as a call`, () => {
    assert.deepEqual(connectionCalls(source), { names: ['shop'], unread: false })
  })
}

void test('AC-7: calls in code are read by their literal names, once each', () => {
  const source = `${call}\nthis . connection<Shop>( "payments" )\n${call}`
  assert.deepEqual(connectionCalls(source), { names: ['payments', 'shop'], unread: false })
})

const unread: readonly [string, string][] = [
  ['a variable', 'return this.connection(name)'],
  ['a template', 'return this.connection(`shop`)'],
  ['an unclosed string', "return this.connection('shop)"],
]

for (const [what, source] of unread) {
  void test(`AC-7: a this.connection() call with ${what} is marked unread`, () => {
    assert.equal(connectionCalls(source).unread, true)
  })
}
