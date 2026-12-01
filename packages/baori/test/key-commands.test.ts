import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, statSync, writeFileSync, mkdirSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'

const project = (): string => mkdtempSync(join(tmpdir(), 'baori-keys-'))
const keysOf = (root: string): string => {
  const file = join(root, '.baori', 'keys.json')
  return existsSync(file) ? readFileSync(file, 'utf8') : ''
}

async function made(root: string, ...args: string[]): Promise<string> {
  const io = keep(root)
  assert.equal(await main(['key:create', ...args], io), 0, io.errors.join('\n'))
  return io.lines.at(-1) ?? ''
}

void test('AC-22: key:create prints the key once and it is in no file and no listing', async () => {
  const root = project()
  const value = await made(
    root,
    'support-desk',
    '--can',
    'refund:run,support:*',
    '--expires',
    '30d',
  )
  assert.match(value, /^bk_[A-Za-z0-9_-]{43}$/)
  const stored = keysOf(root)
  assert.ok(!stored.includes(value))
  assert.equal(statSync(join(root, '.baori', 'keys.json')).mode & 0o777, 0o600)
  const listed = keep(root)
  assert.equal(await main(['key:list'], listed), 0)
  const json = keep(root)
  assert.equal(await main(['key:list', '--json'], json), 0)
  const shown = [...listed.lines, ...json.lines].join('\n')
  assert.ok(!shown.includes(value) && !shown.includes('"hash"'))
  assert.match(listed.lines.join('\n'), /^DEV_KEY: everything, fakes mode only/)
  assert.match(listed.lines.join('\n'), /support-desk: refund:run, support:\*, expires 20/)
})

void test('AC-42: --can operator is listed as operator', async () => {
  const root = project()
  await made(root, 'ops', '--can', 'operator')
  const listed = keep(root)
  await main(['key:list'], listed)
  assert.ok(listed.lines.includes('ops: operator, never expires'))
})

void test('AC-21: each bad key:create says its sentence and leaves the key file unchanged', async () => {
  const root = project()
  await made(root, 'taken', '--can', 'refund:run')
  const before = keysOf(root)
  const cases: readonly [string[], RegExp][] = [
    [['a', '--can', 'refund:run', '--expires', '0d'], /--expires takes a whole number of days/],
    [['a', '--can', 'refund:run', '--expires', '30'], /--expires takes/],
    [['a', '--can', 'refund:run', '--expires', '-1d'], /--expires takes/],
    [
      ['a', '--can', 'refund:write'],
      /refund:write is not a permission\. A key holds <agent>:run, <group>:\*, operator or personal-data/,
    ],
    [['a', '--can', '*'], /never a bare \*/],
    [['a'], /Nothing is not a permission/],
    [['taken', '--can', 'support:*'], /A key named taken already exists and still works/],
    [['DEV_KEY', '--can', 'operator'], /DEV_KEY is the built-in dev key/],
    [['Bad Name', '--can', 'operator'], /lowercase words joined by hyphens/],
    [[], /Name the key/],
    [['a', 'b', '--can', 'operator'], /takes one name/],
  ]
  for (const [args, said] of cases) {
    const io = keep(root)
    assert.equal(await main(['key:create', ...args], io), 1, args.join(' '))
    assert.match(io.errors.join('\n'), said)
    assert.equal(keysOf(root), before)
  }
})

void test('FR-53: key:revoke removes a key; an unknown name and DEV_KEY are refused', async () => {
  const root = project()
  await made(root, 'desk', '--can', 'support:*')
  const io = keep(root)
  assert.equal(await main(['key:revoke', 'desk'], io), 0)
  assert.match(io.lines.join('\n'), /Revoked the key desk/)
  assert.deepEqual((JSON.parse(keysOf(root)) as { keys: unknown[] }).keys, [])
  for (const [name, said] of [
    ['desk', /There is no key named desk/],
    ['DEV_KEY', /built-in dev key/],
  ] as const) {
    const refused = keep(root)
    assert.equal(await main(['key:revoke', name], refused), 1)
    assert.match(refused.errors.join('\n'), said)
  }
})

void test('a keys file that is not JSON or not keys is named with its fix', async () => {
  const root = project()
  mkdirSync(join(root, '.baori'))
  for (const text of ['{', '{"keys":[{"name":"x"}]}']) {
    writeFileSync(join(root, '.baori', 'keys.json'), text)
    const io = keep(root)
    assert.equal(await main(['key:list'], io), 1)
    assert.match(io.errors.join('\n'), /\.baori\/keys.json cannot be read/)
  }
})
