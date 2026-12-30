import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { ESLint } from 'eslint'

const root = join(import.meta.dirname, '..')
const rules = '.paqad/scripts/rules/baori'

const git = (...args: string[]): { readonly ok: boolean; readonly out: string } => {
  const done = spawnSync('git', args, { cwd: root, encoding: 'utf8', maxBuffer: 2 ** 26 })
  return { ok: done.status === 0, out: done.stdout.trim() }
}

/** The point this branch left main, found from origin/main or main, or nothing with neither. */
const branchBase = (): string => {
  for (const main of ['origin/main', 'main']) {
    const found = git('merge-base', 'HEAD', main)
    if (found.ok) return found.out
  }
  return ''
}

const base = branchBase()

const BEFORE = '4b48c80f8a86e0b4ea668e4a64fb6da968f6f51a'
const RUN = '2f6dc6846a82df8f43fa0ee55b09fad59e3dd5a5'

/** The files run 2 added or edited, named by its fixed commits and not by whatever branch runs this. */
const runTouched = (): string[] =>
  git('diff', '--name-only', '--diff-filter=d', BEFORE, RUN)
    .out.split('\n')
    .filter((file) => file !== '')

/** The files this change adds or edits against the point it left main, as they stand on disk. */
const touched = (): string[] =>
  git('diff', '--name-only', '--diff-filter=d', base)
    .out.split('\n')
    .filter((file) => file !== '' && existsSync(join(root, file)))

const kept = [
  'test/living-view-acceptance.test.ts',
  'test/refund-acceptance.test.ts',
  'test/living-view-guard-proofs.test.ts',
  'test/living-view-rebuild.test.ts',
  'test/store-restart-acceptance.test.ts',
  'test/store-restart-dev-acceptance.test.ts',
  'test/memory-knowledge-conformance-acceptance.test.ts',
]

const replacedOnPurpose: Readonly<Record<string, readonly string[]>> = {
  'test/living-view-acceptance.test.ts': [
    "    by: 'local developer',",
    "  assert.equal(name?.value?.by, 'local developer')",
    "  if (dev.child.exitCode === null) process.kill(-(dev.child.pid ?? 0), 'SIGINT')",
  ],
  'test/living-view-rebuild.test.ts': [
    "    body: JSON.stringify({ decision: 'approved', by: 'local developer', revision: row.revision }),",
    '    const guardPids = pidsUnder(running.dev.child.pid ?? 0)',
  ],
  'test/store-restart-dev-acceptance.test.ts': [
    "    .replace('<your name>', 'sara')",
    `    .replace('"by":"maya"', '"by":"sara"')`,
    '  throughShell,',
    "  const { runId } = JSON.parse(throughShell(printedCommand(first, '/api/runs'))) as {",
    "  assert.equal((JSON.parse(throughShell(answer)) as { status: string }).status, 'approved')",
    '  const listed = await read<{ runs: Row[] }>(second.value(/Run API: (\\S+)/))',
  ],
  'test/store-restart-acceptance.test.ts': [
    "  'AC-11': ['cmd/guard/TestAC11ARunFoundRunningAtStartIsShownInterruptedAndNotResumed'],",
  ],
  'test/refund-acceptance.test.ts': [
    "void test('AC-23: typecheck, lint, format and duplicates pass; knip fails and is left out, as TD-01M6KN4AHPY1TVAKYE30KK77HB records', () => {",
    "  for (const script of ['typecheck', 'lint', 'format:check', 'duplicates']) npm(script)",
  ],
}

const removedSinceMain = (file: string): string[] =>
  git('diff', '-U0', base, '--', file)
    .out.split('\n')
    .filter((line) => line.startsWith('-') && !line.startsWith('---'))
    .map((line) => line.slice(1))

void test('AC-47: the milestone, living view and store acceptance files are unchanged since main, but for the lines hardening sweep 2 replaced on purpose', () => {
  assert.notEqual(base, '', 'this checkout has no main to compare with')
  for (const file of kept) {
    const onMain = git('rev-parse', `${base}:${file}`)
    assert.ok(onMain.ok, `${file} is not on main`)
    const allowed = replacedOnPurpose[file] ?? []
    const lost = removedSinceMain(file).filter((line) => !allowed.includes(line))
    assert.deepEqual(lost, [], `${file} changed since main`)
  }
})

interface GoEvent {
  readonly Action?: string
  readonly Package?: string
  readonly Test?: string
}

void test('AC-47: the store, memory and knowledge Go tests pass with no Postgres named', () => {
  const env = { ...process.env }
  delete env.BAORI_STORE_POSTGRES_URL
  const packages = ['./internal/store/...', './internal/memory/...', './internal/knowledge/...']
  const done = spawnSync('go', ['test', '-count=1', '-json', ...packages], {
    cwd: join(root, 'runtime'),
    encoding: 'utf8',
    env,
    maxBuffer: 2 ** 28,
  })
  const events = done.stdout
    .split('\n')
    .filter((line) => line.startsWith('{'))
    .map((line) => JSON.parse(line) as GoEvent)
  const ran = events.filter((event) => event.Test !== undefined)
  assert.equal(done.status, 0, done.stderr)
  assert.deepEqual(
    ran.filter((event) => event.Action === 'fail').map((event) => event.Test),
    [],
  )
  const onPostgres = ran.filter((event) => event.Package?.endsWith('/store/postgres') === true)
  assert.ok(
    onPostgres.some((event) => event.Action === 'skip'),
    'no Postgres test said skip',
  )
})

interface Findings {
  readonly findings: readonly { readonly file: string; readonly line?: number }[]
}

const findingsOf = (script: string, files: readonly string[]): string[] => {
  const done = spawnSync(process.execPath, [join(root, rules, script)], {
    cwd: root,
    encoding: 'utf8',
    input: JSON.stringify({ projectRoot: root, files }),
    maxBuffer: 2 ** 26,
  })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  const { findings } = JSON.parse(done.stdout) as Findings
  return findings.map(({ file, line }) => `${script} ${file}:${String(line ?? '')}`)
}

void test('AC-48: the no-comment, no-em-dash and directory size scripts find nothing in this change', () => {
  const files = touched()
  if (files.length === 0) return
  const scripts = [
    'code-shape/001-no-code-comments-ts.mjs',
    'code-shape/002-no-code-comments-go.mjs',
    'constitution/001-no-em-dash.mjs',
    'code-shape/003-directory-size.mjs',
  ]
  assert.deepEqual(
    scripts.flatMap((script) => findingsOf(script, files)),
    [],
  )
})

const sizeRules = new Set([
  'max-lines',
  'max-lines-per-function',
  'complexity',
  'max-depth',
  'max-params',
  'max-nested-callbacks',
])

const codeLines = (text: string): number =>
  text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '' && !line.startsWith('//')).length

/** Whether a Go file run 2 left with over 300 lines of code has more than it had before run 2. */
const grewPastLimit = (file: string): boolean => {
  const now = codeLines(git('show', `${RUN}:${file}`).out)
  const before = git('show', `${BEFORE}:${file}`)
  return now > 300 && now > (before.ok ? codeLines(before.out) : 0)
}

void test('AC-48: no file this change touches breaks the size limits', async () => {
  const files = runTouched()
  assert.ok(files.length > 0, 'run 2 touches no file')
  const eslint = new ESLint({ cwd: root, ruleFilter: ({ ruleId }) => sizeRules.has(ruleId) })
  const scripts = files.filter(
    (file) => /\.(ts|tsx|mjs|js)$/.test(file) && existsSync(join(root, file)),
  )
  const results = []
  for (const filePath of scripts)
    if (!(await eslint.isPathIgnored(filePath)))
      results.push(...(await eslint.lintText(git('show', `${RUN}:${filePath}`).out, { filePath })))
  const over = results.flatMap((result) =>
    result.messages.map(
      (message) => `${result.filePath}:${String(message.line)} ${message.ruleId ?? ''}`,
    ),
  )
  assert.deepEqual(over, [])
  const longGo = files.filter((file) => file.endsWith('.go') && grewPastLimit(file))
  assert.deepEqual(longGo, [])
})

const coverageFlags = [
  '--experimental-test-coverage',
  '--test-coverage-lines=95',
  '--test-coverage-branches=95',
  '--test-coverage-functions=95',
]

void test('AC-48: each package this change adds gates its tests at 95% coverage', () => {
  const added = git(
    'diff',
    '--name-only',
    '--diff-filter=A',
    BEFORE,
    RUN,
    '--',
    'packages/*/package.json',
  )
    .out.split('\n')
    .filter((file) => file !== '')
  assert.ok(added.length > 0, 'this change adds no package')
  for (const file of added) {
    const { scripts } = JSON.parse(git('show', `${RUN}:${file}`).out) as {
      scripts: Record<string, string>
    }
    for (const flag of coverageFlags)
      assert.ok(scripts.test?.includes(flag) === true, `${file}: ${flag}`)
  }
})
