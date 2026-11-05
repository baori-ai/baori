import assert from 'node:assert/strict'
import { realpathSync } from 'node:fs'
import { test } from 'node:test'

import { reasonOf, stderrOf } from '../src/compile/evaluate/child-failure.js'
import { rootOf } from './__fixtures__/compile.js'

const root = realpathSync(rootOf('worker-sqlite'))
const crashed = (lines: readonly string[]): { stderr: string; code: number; killed: boolean } => ({
  stderr: [...lines, '', 'Node.js v25.8.1', ''].join('\n'),
  code: 1,
  killed: false,
})
const noCause = 'the evaluator stopped before it finished, with no error Baori could read'

void test('the cause is the error line alone, not what else stderr holds', () => {
  const reason = reasonOf(
    crashed([
      'TOKEN=abc123',
      'Error: printed by the project',
      `file://${root}/app/tools/Boom.ts:2`,
      "const key = 'sk-in-the-source-line'; throw new Error('boom')",
      '',
      'Error: boom.',
      `    at file://${root}/app/tools/Boom.ts:2:43`,
      "  extra: 'sk-in-a-field',",
      '  [cause]: Error: inner',
    ]),
    root,
  )
  assert.equal(reason, 'it stopped on Error: boom')
})

void test('a refused permission is said in Baori words, not as a flag to pass', () => {
  const reason = reasonOf(
    crashed([
      'Error: Access to this API has been restricted. Use --allow-fs-write to manage permissions.',
      "  code: 'ERR_ACCESS_DENIED',",
      "  permission: 'FileSystemWrite',",
      "  resource: '/tmp/out'",
      '}',
    ]),
    root,
  )
  assert.equal(
    reason,
    "it stopped because Node's permission model refused FileSystemWrite (ERR_ACCESS_DENIED)",
  )
})

void test('absolute paths in the cause become project paths or are hidden', () => {
  const line = `Error [ERR_MODULE_NOT_FOUND]: Cannot find module '${root}/app/nope.ts' imported from file://${root}/app/a.ts or /etc/hosts`
  assert.equal(
    reasonOf(crashed([line]), root),
    "it stopped on Error [ERR_MODULE_NOT_FOUND]: Cannot find module 'app/nope.ts' imported from " +
      'app/a.ts or <a path outside the project>',
  )
})

void test('what looks like a secret in the cause is hidden', () => {
  const long = 'x'.repeat(40)
  const line =
    `Error: api_key=sk-1 PASSWORD: "a b" authorization: Bearer abc ` +
    `postgres://me:pw@db/app ${long}`
  const reason = reasonOf(crashed([line]), root)
  for (const secret of ['sk-1', 'a b', 'abc', 'me:pw', long]) {
    assert.equal(reason.includes(secret), false, secret)
  }
  assert.match(reason, /api_key=<hidden> PASSWORD=<hidden> authorization=<hidden>/)
})

void test('a noisy child cannot grow the sentence without limit', () => {
  const noise = 'noise\n'.repeat(1 << 16)
  const reason = reasonOf(crashed([noise, `Error: ${'a '.repeat(5000)}`]), root)
  assert.ok(reason.length < 320, String(reason.length))
})

void test('without a crash Node printed, nothing the child wrote is repeated', () => {
  const printed = { stderr: 'Error: token printed by project code', code: 3, killed: false }
  assert.equal(reasonOf(printed, root), noCause)
  assert.equal(reasonOf(crashed(['just a thrown string']), root), noCause)
  assert.equal(reasonOf('not an object', root), noCause)
  assert.equal(reasonOf({ stderr: 7 }, root), noCause)
})

void test('each other way of stopping says what happened', () => {
  assert.match(reasonOf({ killed: true, code: null }, root), /longer than the time limit/)
  const flood = { killed: true, code: 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER' }
  assert.equal(reasonOf(flood, root), 'it printed more output than Baori keeps')
  assert.match(reasonOf(new SyntaxError('bad JSON'), root), /printed to standard output or exited/)
})

void test('stderr is read only when it is text', () => {
  assert.equal(stderrOf({ stderr: 'text' }), 'text')
  assert.equal(stderrOf({ stderr: 7 }), '')
  assert.equal(stderrOf(null), '')
})
