import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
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

void test('AC-3: the comment, em dash and folder size scripts report nothing', () => {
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

void test('AC-3: every memory and knowledge package of the guard holds 95% coverage', () => {
  const { status, out } = run(
    'go',
    [
      'test',
      '-cover',
      './internal/engine/...',
      './internal/memory/...',
      './internal/knowledge/...',
    ],
    join(root, 'runtime'),
  )
  assert.equal(status, 0, out)
  const figures = [...out.matchAll(/^ok\s+(\S+)\s.*coverage: ([\d.]+)% of statements/gm)]
  const names = figures.map(([, name = '']) => name)
  for (const kept of ['keptline', 'hidden', 'memorystep', 'knowledgestep']) {
    assert.ok(
      names.some((name) => name.endsWith(`/engine/${kept}`)),
      kept,
    )
  }
  for (const [, name = '', percent = '0'] of figures)
    assert.ok(Number(percent) >= 95, `${name} ${percent}`)
})
