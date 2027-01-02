import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { repo } from './cli-harness.js'

/**
 * The last commit before the move, which Acme Shop is compared with: main itself holds none of the
 * earlier groups of this branch, which changed an Acme Shop test before the move.
 */
const base = '753a4825'

const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8', maxBuffer: 1 << 26 })
const known = (ref: string): boolean => {
  try {
    git('rev-parse', '--verify', '--quiet', `${ref}^{commit}`)
    return true
  } catch {
    return false
  }
}
const sinceBase = { skip: known(base) ? false : `the commit ${base} is not in this clone` }
const tracked = (folder: string): string[] =>
  git('ls-files', '--', folder)
    .split('\n')
    .filter((line) => line !== '' && existsSync(join(repo, line)))
    .map((path) => path.slice(folder.length + 1))

/** What moved to examples/support-triage/agents, the only Acme Shop files that may be gone. */
const moved = [
  'app/support/agents/triage/Triage.ts',
  'app/support/agents/triage/agent.yaml',
  'app/support/agents/triage/samples.json',
  'app/support/prompts/draft-triage-reply.md',
  'app/support/schemas/TriageResult.ts',
  'app/support/steps/DraftTriageReply.ts',
  'tests/support/fixtures/planted/gift-cards.md',
  'tests/support/fixtures/planted/staff.md',
  'tests/support/triage-plan.test.ts',
]

/** The Acme Shop files that named the triage agent, which only lost those lines. */
const trimmed = ['app/fakes/ai.ts', 'entries/agents.ts']

/**
 * The Acme Shop tests a later change edited on purpose and logged in docs/decisions-during-build.md: B10 and B2 of
 * change 01M7RG64VDNWGRMTKTKCM7GST9 give a top plan parkThreshold and modelCallback, and the Egret chain change
 * 01M8AC6S95V3XSHQQ23NN0TSVE builds the calendar fixture in a copy so a build never rewrites its .gitignore. Each keeps
 * every title it had.
 */
// AF-D165 moved the app under agents/: the same files changed their paths out of it, and the README
// and .gitignore name the new folder.
const editedLater = [
  'tests/support/refund-plan.test.ts',
  'tests/support/calendar.test.ts',
  '.gitignore',
  'README.md',
]

/**
 * What later changes added: the test of AF-D165 that the example keeps its set-aside marker and config folder tracked,
 * the text of the skill the drafting step always named, which a build reads and refuses to go without, and the steps
 * and the scale file of the Nightly report with its loop.
 */
const addedLater = [
  'app/support/skills/writing-refund-replies/SKILL.md',
  'tests/support/gitignore.test.ts',
  'app/support/steps/CheckReturned.ts',
  'app/support/steps/ListOrders.ts',
  'scale/nightly-report.json',
]

/**
 * What the keyed loop of the Nightly report replaced (issue 197, change 01MB879AMNYRFANMV0HW81BQHZ): its one step is
 * gone, and its flow and its tests are written anew, as docs/decisions-during-build.md says.
 */
const replacedLater = ['app/support/steps/CountRefunds.ts']
const rewrittenLater = [
  'app/support/agents/nightly-report/NightlyReport.ts',
  'tests/support/entries.test.ts',
]

const titlesOf = (source: string): string[] =>
  [...source.matchAll(/(?<![\w.])test\(\s*(['"`])((?:\\.|(?!\1)[^\\])*)\1/gsu)].map(
    (match) => match[2] ?? '',
  )

/** Whether every line of now stands in was, in order: only lines were taken out. */
function onlyRemoved(was: string, now: string): boolean {
  const lines = was.split('\n')
  let at = 0
  for (const line of now.split('\n')) {
    while (at < lines.length && lines[at] !== line) at += 1
    if (at === lines.length) return false
    at += 1
  }
  return true
}

void test(
  'AC-56: Acme Shop is byte-for-byte as it was apart from the moved files and the triage lines taken out',
  sinceBase,
  () => {
    const before = git('ls-tree', '-r', '--name-only', base, '--', 'examples/acme-shop')
      .split('\n')
      .filter((line) => line !== '')
      .map((path) => path.slice('examples/acme-shop/'.length))
    const now = tracked('examples/acme-shop').map((path) =>
      path.startsWith('agents/') ? path.slice('agents/'.length) : path,
    )
    const onDisk = (path: string): string =>
      path === 'README.md' || path === '.gitignore'
        ? `examples/acme-shop/${path}`
        : `examples/acme-shop/agents/${path}`
    assert.deepEqual(
      before.filter((path) => !now.includes(path) && !replacedLater.includes(path)),
      moved,
    )
    assert.deepEqual(
      now.filter((path) => !before.includes(path) && !addedLater.includes(path)),
      [],
    )
    for (const path of now.filter((one) => !addedLater.includes(one))) {
      const was = git('show', `${base}:examples/acme-shop/${path}`)
      const is = read(onDisk(path))
      if (rewrittenLater.includes(path)) assert.notEqual(is, was, path)
      else if (trimmed.includes(path)) {
        assert.notEqual(is, was, path)
        assert.ok(onlyRemoved(was, is), path)
        assert.doesNotMatch(is, /triage/iu, path)
      } else if (editedLater.includes(path)) {
        assert.notEqual(is, was, path)
        assert.deepEqual(titlesOf(is), titlesOf(was), path)
        if (path === 'README.md') assert.doesNotMatch(is, /triage/iu, path)
      } else if (path === 'tsconfig.json') {
        assert.equal(
          is,
          was.replace('"exclude": ["node_modules"]', '"exclude": ["node_modules", "storage"]'),
          path,
        )
      } else if (path === 'package.json') {
        assert.equal(is, was.replace('"node": ">=25"', '"node": ">=26"'), path)
      } else assert.equal(is, was, path)
    }
    for (const path of moved.filter((one) => !one.startsWith('tests/support/fixtures/')))
      assert.ok(existsSync(join(repo, 'examples/support-triage/agents', path)), path)
  },
)

/** The kind folders of decision 46, and the memory and knowledge kinds of decisions 47 to 51. */
const kinds = new Set(
  'agents steps tools approvals notifications events listeners checkpoints schemas prompts lib fakes memory knowledge'.split(
    ' ',
  ),
)

/** The root names decision 46 gives the framework, tooling and the project files. */
const rootNames = new Set(
  'app entries config tests skills fixtures knowledge locales storage .baori baori.config.ts .env.example .gitignore package.json tsconfig.json README.md'.split(
    ' ',
  ),
)

void test('AC-57: support-triage has the decision-46 layout of lead-follow-up, its own tests mirroring app', () => {
  const files = tracked('examples/support-triage/agents')
  const roots = new Set(files.map((path) => path.split('/')[0] ?? ''))
  for (const root of roots) assert.ok(rootNames.has(root), root)
  const leads = new Set(
    tracked('examples/lead-follow-up/agents').map((path) => path.split('/')[0] ?? ''),
  )
  for (const root of leads) assert.ok(roots.has(root), `lead-follow-up has ${root}`)
  for (const path of files.filter((one) => one.startsWith('app/'))) {
    const parts = path.split('/')
    const kind = kinds.has(parts[1] ?? '') ? parts[1] : parts[2]
    assert.ok(kinds.has(kind ?? ''), path)
  }
  assert.deepEqual(files.filter((path) => path.startsWith('app/support/agents/triage/')).sort(), [
    'app/support/agents/triage/Triage.ts',
    'app/support/agents/triage/agent.yaml',
    'app/support/agents/triage/samples.json',
  ])
  const modules = new Set(
    files.filter((path) => path.startsWith('tests/')).map((path) => path.split('/')[1]),
  )
  assert.deepEqual([...modules], ['support'])
  assert.ok(existsSync(join(repo, 'examples/support-triage/agents/app/support')))
})

void test('AC-57: support-triage holds fake credentials only and commits nothing live', () => {
  const files = tracked('examples/support-triage/agents')
  assert.ok(!files.some((path) => /^(?:\.env$|storage\/|\.baori\/)/u.test(path)), String(files))
  const example = read('examples/support-triage/agents/.env.example')
  for (const line of example.split('\n').filter((one) => /^[A-Z_]+=/u.test(one)))
    assert.match(line, /^[A-Z_]+=$/u, line)
  const connections = read('examples/support-triage/agents/config/connections.ts')
  for (const name of ['shop', 'drive'])
    assert.match(connections, new RegExp(`  ${name}: \\{ driver: 'fakes' \\}`, 'u'))
  assert.doesNotMatch(connections, /(?:key|secret|clientId|clientSecret|token): '/u)
  const everything = files.map((path) => read(`examples/support-triage/agents/${path}`)).join('\n')
  assert.doesNotMatch(everything, /sk-ant-|sk-[A-Za-z0-9]{20}|xox[bp]-|Bearer [A-Za-z0-9]{20}/u)
})

const leftovers = (): string[] =>
  readdirSync(join(repo, 'examples')).filter((name) => name.startsWith('tmp-'))

/** A child process that makes two example copies, then ends as asked: by itself or by a signal. */
function child(ending: 'exit' | 'SIGTERM' | 'SIGINT'): Promise<string[]> {
  const code = [
    "const { exampleCopy } = await import('./test/connectors/example-copies.ts')",
    "const made = [exampleCopy('examples/lead-follow-up/agents', 'probe'), exampleCopy('examples/support-triage/agents', 'probe')]",
    'console.log(JSON.stringify(made.map((one) => one.root)))',
    'process.stdin.once("data", () => process.exit(0))',
  ].join('\n')
  const ran = spawn(process.execPath, ['--import', 'tsx', '--input-type=module', '-e', code], {
    cwd: repo,
    stdio: ['pipe', 'pipe', 'inherit'],
  })
  return new Promise((resolve, reject) => {
    let said = ''
    ran.stdout.setEncoding('utf8').on('data', (chunk: string) => {
      said += chunk
      if (!said.includes('\n')) return
      const roots = JSON.parse(said) as string[]
      for (const root of roots) assert.ok(existsSync(root), root)
      if (ending === 'exit') ran.stdin.write('\n')
      else ran.kill(ending)
      ran.once('exit', () => {
        resolve(roots)
      })
    })
    ran.once('error', reject)
  })
}

void test('AC-58: a copy beside the examples is gone when its test process ends, by itself or by a signal', async () => {
  for (const ending of ['exit', 'SIGTERM', 'SIGINT'] as const) {
    const roots = await child(ending)
    for (const root of roots) assert.equal(existsSync(root), false, `${ending}: ${root}`)
  }
})

void test('AC-58: every test that copies beside the examples goes through the copy that cleans up, made in a hook', () => {
  const files = git('ls-files', '--', 'test', 'packages/*/test')
    .split('\n')
    .filter((path) => existsSync(join(repo, path)))
  const makers = files.filter(
    (path) =>
      path.endsWith('.ts') &&
      read(path).includes("mkdtempSync(join(repo, 'examples'") &&
      path !== 'test/connectors/example-copies.ts' &&
      path !== 'test/support-triage-acceptance.test.ts',
  )
  assert.deepEqual(makers, [])
  const demo = read('test/connection-sign-in-demo.test.ts')
  assert.doesNotMatch(demo, /^const \w+ = (?:mkdtempSync|exampleCopy)\(/mu)
})

void test('AC-58: no examples/tmp-* folder is kept, walked as a workspace, linted or formatted', () => {
  const manifest = JSON.parse(read('package.json')) as { workspaces: string[] }
  assert.ok(manifest.workspaces.every((path) => !path.includes('*') && !path.includes('tmp-')))
  assert.match(read('.gitignore'), /^examples\/tmp-\*\/?$/mu)
  assert.match(read('eslint.config.js'), /'examples\/tmp-\*'/u)
  assert.equal(git('ls-files', '--', 'examples/tmp-*'), '')
  for (const name of leftovers()) assert.match(name, /^tmp-[a-z]+-[A-Za-z0-9]{6}$/u)
})

void test('AC-59: launch scope row L3 names five examples, and the first three example projects exist', () => {
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => line.startsWith('| L3 '))
  assert.ok(row !== undefined, 'the launch scope has no L3 row')
  assert.match(row, /Three of three are projects of their own \(17 November 2026\)/u)
  for (const name of ['acme-shop', 'support-triage', 'lead-follow-up']) {
    assert.ok(row.includes(`\`examples/${name}\``), name)
    assert.ok(existsSync(join(repo, 'examples', name, 'agents', 'package.json')), name)
  }
  assert.match(row, /`examples\/acme-shop` \(refund\)/u)
  assert.match(row, /playing on fakes with no key/u)
  assert.match(row, /\| Five example agents to copy/u)
  assert.match(row, /L3 names five examples/u)
  assert.match(row, /`examples\/ask-the-handbook`/u)
  assert.match(row, /"from the create command" clause is met/u)
  assert.doesNotMatch(row, /Two of three/u)
})

void test('AC-65: module-map.yml holds examples/support-triage/agents, with its module summary', () => {
  const map = read('docs/instructions/rules/module-map.yml')
  assert.match(
    map,
    / {2}- name: Support triage \(the example\)\n {4}slug: support-triage\n(?: {4}.*\n)*? {6}- examples\/support-triage\/agents\n/u,
  )
  assert.ok(existsSync(join(repo, 'docs/modules/support-triage/index/summary.md')))
})
