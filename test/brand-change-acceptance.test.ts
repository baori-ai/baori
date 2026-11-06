import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const engine = 'runtime/internal/engine'
const env = { ...process.env, NODE_TEST_CONTEXT: undefined }

const run = (
  command: string,
  args: string[],
  cwd = root,
): { status: number | null; out: string } => {
  const done = spawnSync(command, args, { cwd, encoding: 'utf8', env, maxBuffer: 2 ** 28 })
  return { status: done.status, out: done.stdout + done.stderr }
}

const rulesOn = (script: string, files: string[]): unknown[] => {
  const done = spawnSync('node', [join(root, '.paqad/scripts/rules', `${script}.mjs`)], {
    input: JSON.stringify({ projectRoot: root, files }),
    encoding: 'utf8',
    maxBuffer: 2 ** 28,
  })
  return (JSON.parse(done.stdout) as { findings: unknown[] }).findings
}

const tracked = (): string[] =>
  run('git', ['ls-files'])
    .out.trim()
    .split('\n')
    .filter((file) => !/(^|\/)__fixtures__\/|\.woff2$/.test(file))
    .filter((file) => existsSync(join(root, file)))

void test('AC-3: both built packages compile with no output written', () => {
  for (const name of ['packages/contract', 'packages/baori']) {
    const { status, out } = run(join(root, 'node_modules/.bin/tsc'), [
      '-p',
      join(name, 'tsconfig.json'),
      '--noEmit',
    ])
    assert.equal(status, 0, out)
  }
})

void test('AC-4: the comment, em dash and folder size scripts report nothing', () => {
  const files = tracked()
  for (const script of [
    'baori/code-shape/001-no-code-comments-ts',
    'baori/code-shape/002-no-code-comments-go',
    'baori/code-shape/003-directory-size',
    'baori/constitution/001-no-em-dash',
  ]) {
    assert.deepEqual(rulesOn(script, files), [], script)
  }
})

void test('AC-16: the engine tests pass under the race detector', () => {
  const { status, out } = run('go', ['test', '-race', './internal/engine/...'], 'runtime')
  assert.equal(status, 0, out)
})

void test('AC-16: the move edited or removed no existing engine test', () => {
  const base = run('git', ['rev-parse', '--verify', '--quiet', 'bfdf51a'])
  assert.equal(base.status, 0, base.out)
  const changed = run('git', ['diff', '--name-status', 'bfdf51a', 'HEAD', '--', engine])
    .out.split('\n')
    .filter((line) => line.endsWith('_test.go') && !line.startsWith('A'))
  assert.deepEqual(changed, [])
})

void test('AC-17: the guard lints, builds, and each engine package holds its coverage', () => {
  const lint = run('golangci-lint', ['run', './internal/engine/...', './cmd/...'], 'runtime')
  assert.equal(lint.status, 0, lint.out)
  const build = run('go', ['build', '-o', 'bin/baori-guard', './cmd/guard'], 'runtime')
  assert.equal(build.status, 0, build.out)
  const { out } = run('go', ['test', '-cover', './internal/engine/...'], 'runtime')
  const figures = [...out.matchAll(/coverage: ([\d.]+)% of statements/g)]
  assert.equal(figures.length, 3, out)
  for (const [, percent = '0'] of figures) assert.ok(Number(percent) >= 95, percent)
})

void test('AC-17: the engine folder holds at most 12 source files', () => {
  const sources = readdirSync(join(root, engine)).filter(
    (name) => name.endsWith('.go') && !name.endsWith('_test.go'),
  )
  assert.equal(sources.length, 12)
})

void test('AC-20: the committed types carry the owner behaviour and the refund is unchanged', () => {
  const types = readFileSync(join(root, 'packages/contract/src/types.ts'), 'utf8')
  assert.match(types, /metadata\?: \{\n\s+\[k: string\]: unknown\n\s+\}\n\}/)
  const refund = run('git', [
    'diff',
    '--name-only',
    'bfdf51a',
    'HEAD',
    '--',
    'packages/contract/examples/refund',
  ])
  assert.equal(refund.out.trim(), '')
})

void test('AC-21: requirements line 31 holds the accepted wording with no filler word', () => {
  const lines = readFileSync(join(root, 'docs/requirements.md'), 'utf8').split('\n')
  assert.ok(lines[30]?.includes('Predictable for AI, clear to a human.') === true)
  assert.deepEqual(rulesOn('baori/writing/003-no-filler-words', ['docs/requirements.md']), [])
})
