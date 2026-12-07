import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { floorOf, profilePath } from './go-proofs/coverage.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const rules = '.paqad/scripts/rules/baori'

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout.trim() }
}

const BEFORE = '2f6dc6846a82df8f43fa0ee55b09fad59e3dd5a5'
const SWEEP = 'e6f780427dea8ca8fdb7dd9b32e7454bda4140a4'

const SWEEP_CLOSED = [
  'TD-01M6H4M77A5FG8GSRTKG223MGZ',
  'TD-01M6JMVC1NGV6YNAVK9NDY65P7',
  'TD-01M6JPV7PPXEN7XQWEP5HSQ82A',
  'TD-01M6JRYPCPJS73VFS156RGPYP9',
  'TD-01M6JRYPXQXR3NE8XZRSG08PKV',
  'TD-01M6JRYSMHHBJHWP6HFNSZD920',
  'TD-01M6JTNX3K5VM48GBGM4V0CR1K',
  'TD-01M6KN4AHPY1TVAKYE30KK77HB',
  'TD-01M6NW5GDS2G52W9ZHA0SA4KZM',
  'TD-01M6REMJCSJQWJV707ENGW9J4Z',
  'TD-01M6X6KSWN8EQBKC2SEVZ1ACME',
  'TD-01M6XEVV1GKR7JRBWZDPWQ1RBT',
  'TD-01M6ZFH7QSHCN0Y1YAJRGKY1FB',
  'TD-01M72PCRCWXSQ1PYTMCN4CBTCE',
  'TD-01M75EVDNABZ0G0C1V7K0SKVMF',
  'TD-01M75WA8BMMABQ66B0V5DMB5M1',
  'TD-01M75WA8Y1R3WV5D95TST6MTC5',
  'TD-01M77BT3Z7N42MJQVF5GQ5R8T3',
]

const changed = (...paths: string[]): string[] =>
  git('diff', '--name-only', '--diff-filter=d', BEFORE, SWEEP, '--', ...paths)
    .out.split('\n')
    .filter((file) => file !== '' && existsSync(join(root, file)))

const statusOf = (text: string): string => /^status: ["']?(\w+)/m.exec(text)?.[1] ?? ''

void test('AC-35: given a sample coverage profile in which one package is below 95%, when the coverage script runs, then it exits non-zero and names that package', () => {
  const profile = profilePath()
  const module = 'github.com/baori-ai/baori/runtime/internal/sample'
  writeFileSync(profile, `mode: atomic\n${module}/a.go:3.1,4.2 94 1\n${module}/a.go:5.1,6.2 6 0\n`)
  try {
    const { status, out } = floorOf(profile)
    assert.equal(status, 1, out)
    assert.match(
      out,
      /runtime\/internal\/sample covers 94\.0% of its statements, below the 95% floor/,
    )
  } finally {
    rmSync(dirname(profile), { recursive: true, force: true })
  }
})

const goTests = (): string => {
  const found: string[] = []
  const walk = (folder: string): void => {
    for (const entry of readdirSync(join(root, folder), { withFileTypes: true })) {
      const path = join(folder, entry.name)
      if (entry.isDirectory()) walk(path)
      else if (entry.name.endsWith('_test.go')) found.push(readFileSync(join(root, path), 'utf8'))
    }
  }
  walk('runtime')
  return found.join('\n')
}

void test('AC-41: each TD this run closes names its tests beside its id, and each named test exists', () => {
  const closed = SWEEP_CLOSED.map((id) => `docs/instructions/tech-debt/${id}.md`)
  assert.ok(closed.length >= 10, `only ${String(closed.length)} entries closed`)
  for (const file of closed)
    assert.equal(statusOf(readFileSync(join(root, file), 'utf8')), 'closed', file)
  const go = goTests()
  for (const file of closed) {
    const reason = /^closed_reason: (.*)$/m.exec(readFileSync(join(root, file), 'utf8'))?.[1] ?? ''
    assert.match(reason, /Tests?: /, file)
    for (const [name] of reason.matchAll(/\bTest[A-Z]\w+/g))
      assert.ok(go.includes(`func ${name}`), `${file}: ${name}`)
    for (const [path] of reason.matchAll(/[\w./-]+\.test\.ts/g))
      assert.ok(existsSync(join(root, path)), `${file}: ${path}`)
  }
})

const ROOT_FILES = [
  'approval-integrity-acceptance',
  'sealing-acceptance',
  'hardening-sweep-2-pins-store',
  'hardening-sweep-2-gates',
  'hardening-sweep-2-delivery',
  'live-check',
  'tech-debt-overview',
].map((name) => `test/${name}.test.ts`)

const AUTOMATED = Array.from({ length: 47 }, (_, at) => at + 1).filter(
  (at) => at !== 40 && at !== 46,
)

void test('AC-42: each criterion has a root TypeScript test carrying its literal title, and the Go proofs are run by -run', () => {
  const text = ROOT_FILES.map((file) => readFileSync(join(root, file), 'utf8')).join('\n')
  const titled = new Set(
    [...text.matchAll(/['`"]AC-(\d+)[:,\s]/g)].map((found) => Number(found[1])),
  )
  assert.deepEqual(
    AUTOMATED.filter((at) => !titled.has(at)),
    [],
  )
  const runner = readFileSync(join(root, 'test/go-proofs/runner.ts'), 'utf8')
  assert.match(runner, /'-run'/)
})

const KEPT = [
  'test/refund-acceptance.test.ts',
  'test/living-view-acceptance.test.ts',
  'test/store-restart-acceptance.test.ts',
  'test/memory-knowledge-conformance-acceptance.test.ts',
  'test/memory-knowledge-live-acceptance.test.ts',
]
const REPLACED = new Set([
  "void test('AC-23: typecheck, lint, format and duplicates pass; knip fails and is left out, as TD-01M6KN4AHPY1TVAKYE30KK77HB records'",
  "assert.equal(name?.value?.by, 'local developer')",
])

const kept = (line: string): string => line.trim().replace(/, (async )?\(t?\) => \{$/, '')

void test('AC-44: on Node 25 the milestone, view, store and memory acceptance keep every test and assertion they had', () => {
  assert.ok(Number(process.versions.node.split('.')[0]) >= 25, process.versions.node)
  for (const file of KEPT) {
    const before = git('show', `${BEFORE}:${file}`)
    assert.ok(before.ok, `${file} is not on main`)
    const now = new Set(readFileSync(join(root, file), 'utf8').split('\n').map(kept))
    const lost = before.out
      .split('\n')
      .map(kept)
      .filter(
        (line) => /^(void test\(|assert\.)/.test(line) && !now.has(line) && !REPLACED.has(line),
      )
    assert.deepEqual(lost, [], file)
  }
})

const findingsOf = (
  script: string,
  files: readonly string[],
): { file: string; line?: number }[] => {
  const done = spawnSync(process.execPath, [join(root, rules, script)], {
    cwd: root,
    encoding: 'utf8',
    input: JSON.stringify({ projectRoot: root, files }),
    maxBuffer: 2 ** 26,
  })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  return (JSON.parse(done.stdout) as { findings: { file: string; line?: number }[] }).findings
}

const sourcesIn = (folder: string, at: string): number =>
  git('ls-tree', '--name-only', `${at}:${folder}`)
    .out.split('\n')
    .filter(
      (name) =>
        /\.(ts|mts|cts|tsx|go)$/.test(name) && !/(\.d\.ts|\.test\.tsx?|_test\.go)$/.test(name),
    ).length

void test('AC-45: the diff of this run adds no code comment, no em dash and no source file to a folder over its limit', () => {
  const files = changed('.')
  assert.ok(files.length > 0, 'this change touches no file')
  const scripts = [
    'code-shape/001-no-code-comments-ts.mjs',
    'code-shape/002-no-code-comments-go.mjs',
    'constitution/001-no-em-dash.mjs',
  ]
  assert.deepEqual(
    scripts.flatMap((script) => findingsOf(script, files)),
    [],
  )
  const grown = findingsOf('code-shape/003-directory-size.mjs', files)
    .map(({ file }) => dirname(file))
    .filter((folder) => sourcesIn(folder, SWEEP) > sourcesIn(folder, BEFORE))
  assert.deepEqual([...new Set(grown)], [])
})
