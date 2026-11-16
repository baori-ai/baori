import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { parse } from 'yaml'

import { checkManifest, explain } from '../packages/contract/src/index.js'
import { floorOf, profilePath } from './go-proofs/coverage.js'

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

void test('AC-17: the guard lints, builds, and each engine package holds its coverage', () => {
  const lint = run('golangci-lint', ['run', './internal/engine/...', './cmd/...'], 'runtime')
  assert.equal(lint.status, 0, lint.out)
  const build = run('go', ['build', '-o', 'bin/baori-guard', './cmd/guard'], 'runtime')
  assert.equal(build.status, 0, build.out)
  const profile = profilePath()
  const tests = run('go', ['test', `-coverprofile=${profile}`, './internal/engine/...'], 'runtime')
  assert.equal(tests.status, 0, tests.out)
  const { status, out } = floorOf(profile)
  assert.equal(status, 0, out)
})

void test('AC-17: the engine folder holds at most 12 source files', () => {
  const sources = readdirSync(join(root, engine)).filter(
    (name) => name.endsWith('.go') && !name.endsWith('_test.go'),
  )
  assert.ok(sources.length <= 12, String(sources.length))
})

void test('AC-20: the committed types carry the owner behaviour and the refund still validates', () => {
  const types = readFileSync(join(root, 'packages/contract/src/types.ts'), 'utf8')
  assert.match(types, /metadata\?: \{\n\s+\[k: string\]: unknown\n\s+\}\n\}/)
  const refund = readFileSync(join(root, 'packages/contract/examples/refund/agent.yaml'), 'utf8')
  const checked = checkManifest(parse(refund))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
})

// The wording was on line 31 when it was accepted; Prettier's blank line before a list moved it, so it is found as the
// fourth of the five qualities, which is where it was.
void test('AC-21: the fourth quality in requirements holds the accepted wording with no filler word', () => {
  const lines = readFileSync(join(root, 'docs/requirements.md'), 'utf8').split('\n')
  assert.ok(lines.some((line) => line.startsWith('4. **Predictable for AI, clear to a human.**')))
  assert.deepEqual(rulesOn('baori/writing/003-no-filler-words', ['docs/requirements.md']), [])
})
