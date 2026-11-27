// @obligation AC-82
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { exampleCopy } from './connectors/example-copies.js'

const repo = fileURLToPath(new URL('..', import.meta.url))
const app = join(repo, 'examples/acme-shop/agents')
const storage = join(app, 'storage')

const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8' })
const tmpFolders = (): string[] =>
  readdirSync(join(repo, 'examples')).filter((name) => name.startsWith('tmp-'))

void test('AC-82: a scratch copy goes under the example app storage/ folder, which git ignores, and drop removes it', () => {
  const before = tmpFolders()
  const copy = exampleCopy(app, 'ac82')
  try {
    assert.equal(relative(storage, copy.root).startsWith('ac82-'), true, copy.root)
    assert.equal(relative(storage, copy.root).includes('/'), false, copy.root)
    assert.equal(git('check-ignore', relative(repo, copy.root)).trim(), relative(repo, copy.root))
    assert.ok(existsSync(join(copy.root, 'baori.config.ts')))
    for (const written of ['.baori', 'storage', 'node_modules'])
      assert.equal(existsSync(join(copy.root, written)), false, written)
  } finally {
    copy.drop()
  }
  assert.equal(existsSync(copy.root), false)
  assert.deepEqual(tmpFolders(), before)
})

void test('AC-82: a copy the test never dropped is removed when its process exits', () => {
  const code = [
    "const { exampleCopy } = await import('./test/connectors/example-copies.ts')",
    "console.log(exampleCopy('examples/acme-shop/agents', 'ac82-exit').root)",
  ].join('\n')
  const ran = spawnSync(process.execPath, ['--import', 'tsx', '--input-type=module', '-e', code], {
    cwd: repo,
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  const root = ran.stdout.trim()
  assert.ok(root.startsWith(`${storage}/ac82-exit-`), root)
  assert.equal(existsSync(root), false, root)
})

void test('AC-82: no test makes a scratch folder named examples/tmp-*', () => {
  const sources = git(
    'ls-files',
    '--cached',
    '--others',
    '--exclude-standard',
    '--',
    'test',
    'packages/*/test',
  )
    .split('\n')
    .filter((path) => /\.(?:ts|mjs|js)$/u.test(path) && existsSync(join(repo, path)))
  const makers = sources.filter((path) =>
    /mkdtemp(?:Sync)?\(\s*join\([^)]*['"]examples['"][^)]*['"]tmp-/u.test(
      readFileSync(join(repo, path), 'utf8'),
    ),
  )
  assert.deepEqual(makers, [])
  assert.deepEqual(tmpFolders(), [])
})
