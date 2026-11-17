import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'

import { FRESH_SCHEME, importFreshFake } from '../src/connectors/fakes/fresh-fake.js'

const FAKE = [
  "import { start } from './start.js'",
  'let count = start',
  'export const next = () => (count += 1)',
  'export const url = import.meta.url',
  'export default { tool: (input) => (input ? next() : count) }',
  '',
].join('\n')

async function inPackage(run: (folder: string) => void | Promise<void>): Promise<void> {
  const folder = mkdtempSync(join(tmpdir(), 'baori-fresh-fake-'))
  writeFileSync(join(folder, 'package.json'), '{"type":"module"}\n')
  writeFileSync(join(folder, 'start.js'), 'export const start = 0\n')
  writeFileSync(join(folder, 'fake.js'), FAKE)
  try {
    await run(folder)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

void test('TD-01M7GNXW0G06QBAFF5J2BCVY8C: each suite run loads the fake fresh, with its imports resolved from its file', () =>
  inPackage(async (folder) => {
    const first = await importFreshFake(join(folder, 'fake.js'))
    const second = await importFreshFake(join(folder, 'fake.js'))
    assert.equal((first.next as () => number)(), 1)
    assert.equal((first.next as () => number)(), 2)
    assert.equal((second.next as () => number)(), 1)
    assert.ok(String(first.url).startsWith(FRESH_SCHEME), String(first.url))
    assert.notEqual(first.url, second.url)
  }))

const QUIET = ['NODE_TEST_CONTEXT', 'NODE_OPTIONS', 'NODE_V8_COVERAGE']
const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !QUIET.includes(key)))

const COVERED = [
  "import { test } from 'node:test'",
  "import assert from 'node:assert/strict'",
  `import { importFreshFake } from ${JSON.stringify(pathToFileURL(join(import.meta.dirname, '../src/connectors/fakes/fresh-fake.ts')).href)}`,
  "import fake from './fake.js'",
  "test('covers', async () => {",
  '  assert.equal(fake.tool(true), 1)',
  '  assert.equal(fake.tool(false), 1)',
  "  await importFreshFake(new URL('./fake.js', import.meta.url).pathname)",
  "  await importFreshFake(new URL('./fake.js', import.meta.url).pathname)",
  '})',
  '',
].join('\n')

void test('TD-01M7GNXW0G06QBAFF5J2BCVY8C: coverage counts the fake once, at its real file, however often the suite loads it', () =>
  inPackage((folder) => {
    writeFileSync(join(folder, 'covered.test.js'), COVERED)
    const result = spawnSync(
      process.execPath,
      [
        '--test',
        '--experimental-test-coverage',
        '--test-coverage-functions=100',
        '--test-coverage-include=*.js',
        'covered.test.js',
      ],
      { cwd: folder, encoding: 'utf8', env },
    )
    const rows = result.stdout.split('\n').filter((line) => /^\S+ fake\.js\s*\|/.test(line))
    assert.equal(rows.length, 1, result.stdout)
    assert.equal(result.status, 0, result.stdout + result.stderr)
  }))
