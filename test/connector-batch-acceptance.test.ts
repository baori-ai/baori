import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { repo } from './cli-harness.js'
import { batchProofs } from './connectors/batch-proofs.js'
import { builtLeads, plantedLeads, type BuiltLeads } from './connectors/lead-answers.js'
import { builtShop, doctorOf, planted, type BuiltShop } from './connectors/zendesk-shop.js'
import { baseWithheld, proven } from './sign-in/proofs.js'

/** The commit this change started from, which the earlier suites are compared with. */
const base = 'dadd4a0d9de38ceb58a597ce2f3afe6d925899c2'
const sinceBase = { skip: baseWithheld(base) }
const packages = ['google-workspace', 'github', 'email', 'postgres']
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const git = (...args: string[]): string =>
  spawnSync('git', args, { cwd: repo, encoding: 'utf8', maxBuffer: 2 ** 26 }).stdout.trim()
const changedSinceBase = (filter: string): string[] =>
  git('diff', '--name-only', `--diff-filter=${filter}`, base, '--', '.', ':!.paqad')
    .split('\n')
    .filter((file) => file !== '')

/** The batch's entries in the decisions log, from the Google Workspace one on. */
const entries = (): string => {
  const log = read('docs/decisions-during-build.md')
  return log.slice(log.indexOf('## 2026-11-15: The L1 connector batch: Google Workspace'))
}

let shop: BuiltShop
let leads: BuiltLeads

before(() => {
  shop = builtShop()
  leads = builtLeads()
})

after(() => {
  shop.drop()
  leads.drop()
})

void test('AC-55: every criterion of the connector batch names a test that exists', () => {
  const automated = Array.from({ length: 61 }, (_, index) => `AC-${String(index + 1)}`)
  assert.deepEqual(Object.keys(batchProofs).sort(), automated.sort())
  for (const [criterion, [file, name]] of Object.entries(batchProofs))
    assert.ok(read(file).includes(name), `${criterion}: ${file} has no ${name}`)
})

void test(
  'AC-55: the connector suite passes on each of the four packages and fails on a broken package',
  proven(
    [],
    [
      ['google-workspace', 'AC-1'],
      ['github', 'AC-14'],
      ['email', 'AC-27'],
      ['postgres', 'AC-39'],
    ].map(([name, id]) => ({
      file: `packages/connector-${name ?? ''}/test/conformance.test.js`,
      title: `${id ?? ''}: the connector suite passes on @baori/connector-${name ?? ''} and fails on a broken package`,
    })),
  ),
)

void test(
  "AC-55: each package's live path passes against the fixture server",
  proven([
    'internal/connector/TestAC4EachPersonsReadCarriesOnlyTheirTokenToItsDeclaredHostAndPath',
    'internal/connector/TestAC17EachReadCarriesTheBearerTheAPIVersionTheMediaTypeAndAUserAgentToItsPath',
    'internal/connector/mail/TestAC31SearchAndReadOpenTheMailboxWithExamineAndFetchWithPeekOverBothTLSModes',
    'internal/connector/statements/TestAC45AReadIssuesBeginReadOnlyAndSetLocalLimitsBeforeItsQueryBindsItsValuesAndAlwaysRollsBack',
  ]),
)

const shopNames = ['anthropic', 'carrier', 'drive', 'payments', 'shop', 'slack', 'zendesk']
const leadNames = ['anthropic', 'hubspot', 'mail']
const shopKeys = {
  ...planted,
  ANTHROPIC_API_KEY: 'planted-anthropic-key-1d4f',
  CARRIER_TOKEN: 'planted-carrier-token-2e5a',
  SLACK_BOT_TOKEN: 'planted-slack-token-6c8b',
}
const dotenv = (keys: Record<string, string>): string =>
  Object.entries(keys)
    .map(([key, value]) => `${key}=${value}\n`)
    .join('')

void test('AC-56: doctor lists every connection of both examples with its dot', () => {
  for (const [root, names, keys] of [
    [shop.root, [...shopNames, 'zendesk-tickets'], shopKeys],
    [leads.root, leadNames, plantedLeads],
  ] as const) {
    const empty = doctorOf(root, '').text
    const filled = doctorOf(root, dotenv(keys)).text
    for (const name of names) {
      assert.match(empty, new RegExp(`(●|○) (green|grey) {2}${name} \\(`, 'u'), name)
      assert.match(filled, new RegExp(`● green {2}${name} \\(`, 'u'), name)
    }
    assert.ok(!empty.includes('tmp-calendar') && !filled.includes('tmp-calendar'))
  }
})

void test('AC-56: a connection missing its key shows the not-ready dot with its reason and fix', () => {
  const empty = doctorOf(leads.root, '')
  assert.equal(empty.status, 1)
  assert.ok(
    empty.text.includes(
      '○ grey  mail (email, granted): MAIL_PASSWORD not set, MAIL_USERNAME not set',
    ),
  )
  assert.match(empty.text, /Fix: Set MAIL_PASSWORD and MAIL_USERNAME in \.env/u)
  assert.equal(doctorOf(leads.root, dotenv(plantedLeads)).status, 0)
})

void test('AC-57: build, test, test:go with -race at the coverage floor and the rule runners are the gates', async () => {
  const manifest = JSON.parse(read('package.json')) as {
    scripts: Record<string, string>
    workspaces: string[]
  }
  assert.match(manifest.scripts.test ?? '', /npm run test:go/u)
  assert.match(manifest.scripts['test:go'] ?? '', /go test -race .*go-coverage-floor\.mjs/u)
  assert.equal(manifest.scripts.rules, 'node scripts/rules.mjs')
  for (const name of packages) assert.ok(manifest.workspaces.includes(`packages/connector-${name}`))
  await proven(
    [],
    [
      {
        file: 'test/go-coverage-floor.test.ts',
        title: 'AC-36: a Go package below the 95% floor fails the gate and is named',
      },
    ],
  )()
})

void test('AC-58: every earlier suite this change edits is logged under NFR-4', sinceBase, () => {
  const logged = entries()
  assert.match(logged, /Edits to earlier suites \(logged under NFR-4\)/u)
  const edited = changedSinceBase('M').filter((file) =>
    /(_test\.go|\.test\.[jt]s)$|^test\//u.test(file),
  )
  assert.ok(edited.length > 0)
  for (const file of edited) assert.ok(logged.includes(file), `${file} changed but is not logged`)
})

const findingsOf = (script: string, files: readonly string[]): unknown[] => {
  const done = spawnSync(process.execPath, [join(repo, '.paqad/scripts/rules/baori', script)], {
    cwd: repo,
    encoding: 'utf8',
    input: JSON.stringify({ projectRoot: repo, files }),
    maxBuffer: 2 ** 26,
  })
  assert.equal(done.status, 0, `${script}: ${done.stderr}`)
  return (JSON.parse(done.stdout) as { findings: unknown[] }).findings
}

void test(
  'AC-59: the files this change touches hold no code comment, no em dash and no folder over its size',
  sinceBase,
  () => {
    const files = changedSinceBase('d')
    assert.ok(files.length > 0)
    for (const script of [
      'code-shape/001-no-code-comments-ts.mjs',
      'code-shape/002-no-code-comments-go.mjs',
      'code-shape/003-directory-size.mjs',
      'constitution/001-no-em-dash.mjs',
    ])
      assert.deepEqual(findingsOf(script, files), [], script)
  },
)

void test('AC-60: the L1 row names the eight first-party connectors, how each is proven, and the Gmail limit', () => {
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => line.startsWith('| L1 |'))
  assert.ok(row !== undefined)
  for (const part of [
    'eight first-party connectors: Stripe, Slack, Zendesk, HubSpot, Google Workspace, GitHub, email and Postgres',
    'run live through the guard',
    'proven only against the fixture server',
    'against a real Postgres server',
    "Gmail reading is for test users only until Google's restricted-scope review",
    'D-01M7FQ2Q98SW34ADPC5SG7RKMS',
  ])
    assert.ok(row.includes(part), part)
})

void test('AC-61: each package has its api, business and technical pages, and the connector pages list it', () => {
  const summary = read('docs/modules/connectors/index/summary.md')
  const map = read('docs/instructions/rules/module-map.yml')
  const connectors = map.slice(map.indexOf('  - name: Connectors\n'))
  const authoring = read('docs/instructions/connectors/authoring.md')
  for (const name of packages) {
    for (const page of ['api', 'business', 'technical']) {
      const path = `docs/modules/connectors/features/${name}/${page}.md`
      assert.ok(existsSync(join(repo, path)), path)
      assert.ok(summary.includes(`(../features/${name}/${page}.md)`), path)
    }
    assert.match(read(`docs/modules/connectors/features/${name}/technical.md`), /https:\/\//u)
    assert.ok(connectors.includes(`- packages/connector-${name}\n`), name)
    assert.ok(authoring.includes(`@baori/connector-${name}`), name)
  }
  assert.match(read('docs/instructions/webhooks/README.md'), /@baori\/connector-github/u)
  const live = read('docs/instructions/connectors/live.md')
  assert.ok(live.includes('transport `mail`') && live.includes('transport `postgres`'))
  assert.ok(!read('docs/instructions/connectors/README.md').includes('email, a Postgres database'))
})
