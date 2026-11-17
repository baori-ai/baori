import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(root, file), 'utf8')
const manifest = (file: string): { scripts?: Record<string, string>; workspaces?: string[] } =>
  JSON.parse(read(file)) as { scripts?: Record<string, string>; workspaces?: string[] }

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout.trim() }
}

const BEFORE = '214289cf6cc3b370184e9e81a7ad22a5a0143ef0'
const CHANGE = '01M7JBAX5RWZFGGSB40TD4Q4SG'
const TEST_FILE = /(\.test\.[cm]?[jt]sx?|_test\.go)$/

const titlesOf = (source: string): string[] => [
  ...[
    ...source.matchAll(/(?<![\w.])(?:test|it|describe)\(\s*(['"`])((?:\\.|(?!\1)[^\\])*)\1/gs),
  ].map((match) => match[2] ?? ''),
  ...[...source.matchAll(/^func (Test\w+)\(/gm)].map((match) => match[1] ?? ''),
]

void test('AC-52: CI runs on Node 25, Go under -race at the 95% floor, and every workspace suite holds 95% coverage', () => {
  const flows = readdirSync(join(root, '.github/workflows')).map((name) =>
    read(`.github/workflows/${name}`),
  )
  const pinned = flows.filter((flow) => flow.includes('actions/setup-node'))
  assert.ok(pinned.length >= 2, 'no workflow sets up Node')
  for (const flow of pinned) assert.match(flow, /node-version: 25\n/)
  assert.ok(flows.some((flow) => /setup-node[\s\S]*run: npm run test:go\n/.test(flow)))
  assert.ok(flows.some((flow) => /setup-node[\s\S]*run: npm run listing:check\n/.test(flow)))
  const goTest = manifest('package.json').scripts?.['test:go'] ?? ''
  assert.match(goTest, /go test -race .*\.\/\.\.\. && .*go-coverage-floor\.mjs/)
  assert.match(read('scripts/go-coverage-floor.mjs'), /^const GO_COVERAGE_FLOOR = 95$/m)
  for (const workspace of manifest('package.json').workspaces ?? []) {
    const script = manifest(`${workspace}/package.json`).scripts?.test
    if (script === undefined || !workspace.startsWith('packages/')) continue
    for (const figure of ['lines', 'branches', 'functions'])
      assert.match(script, new RegExp(`--test-coverage-${figure}=95\\b`), workspace)
  }
})

void test('AC-53: every earlier test this change edits keeps all its titles, and each edit is logged', () => {
  const changed = git('diff', '--name-only', '--diff-filter=DM', BEFORE)
  assert.ok(changed.ok, `git cannot compare with ${BEFORE}, the commit this change started from`)
  const earlier = changed.out.split('\n').filter((file) => TEST_FILE.test(file))
  assert.ok(earlier.length > 0, 'this change edits no earlier test')
  for (const file of earlier) {
    const before = git('show', `${BEFORE}:${file}`)
    assert.ok(before.ok, `${file} is not at ${BEFORE}`)
    const now = new Set(existsSync(join(root, file)) ? titlesOf(read(file)) : [])
    const lost = titlesOf(before.out).filter((title) => !now.has(title))
    assert.deepEqual(lost, [], `${file} lost or renamed a title`)
  }
  const logged = read('docs/decisions-during-build.md')
    .split('\n## ')
    .filter((section) => (section.split('\n')[0] ?? '').includes(CHANGE))
    .flatMap((section) => section.split('\n'))
    .filter((line) => line.startsWith('- **Edits to earlier suites'))
    .join('\n')
  const unlogged = earlier.filter((file) => !logged.includes(basename(file)))
  assert.deepEqual(unlogged, [], 'an earlier test edited by this change is not in its log')
})

void test('AC-50: the L7 row of the launch scope says thirty, as many as the connector packages and the listing hold', () => {
  const folders = readdirSync(join(root, 'packages')).filter((name) =>
    name.startsWith('connector-'),
  )
  const listed = (JSON.parse(read('verified-packages.json')) as { packages: { name: string }[] })
    .packages
  assert.equal(folders.length, 30)
  assert.deepEqual(
    listed.map((entry) => entry.name).sort(),
    folders.map((name) => `@baori/${name}`).sort(),
  )
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => /^\| L7 +\|/.test(line))
  assert.ok(row !== undefined, 'the launch scope has no L7 row')
  for (const name of [
    '**Thirty connector packages:**',
    'Intercom, Jira, Confluence and Linear',
    'MySQL 8.4',
    'listing:check',
  ])
    assert.ok(row.includes(name), name)
})
