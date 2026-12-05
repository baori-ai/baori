import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { repo } from './cli-harness.js'
import { baseWithheld, proven } from './sign-in/proofs.js'

/** The commit this change started from, which the earlier suites are compared with. */
const base = 'f82b2b43'
const sinceBase = { skip: baseWithheld(base) }

const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const pages = 'docs/modules/connectors/features/hubspot'

const earlier = [
  'test/connector-acceptance.test.ts',
  'test/doctor-acceptance.test.ts',
  'test/cli-build-acceptance.test.ts',
  'test/connector-zendesk-acceptance.test.ts',
  'test/connector-zendesk-play.test.ts',
  'runtime/internal/server/webhook_test.go',
  'runtime/internal/door/webhook_test.go',
  'runtime/internal/signing/signing_test.go',
  'runtime/internal/engine/zendesk_write_test.go',
]

/** The entry of this change in the decisions log. */
const entry = (): string => {
  const log = read('docs/decisions-during-build.md')
  return log.slice(
    log.indexOf('## 2026-11-15: The HubSpot connector and the lead follow-up example'),
  )
}

void test('AC-36: the HubSpot api, business and technical pages exist, are linked, and state the facts, open points and signed-address rule', () => {
  for (const name of ['api', 'business', 'technical'])
    assert.ok(existsSync(join(repo, pages, `${name}.md`)), name)
  const summary = read('docs/modules/connectors/index/summary.md')
  for (const name of ['business', 'technical', 'api'])
    assert.ok(summary.includes(`(../features/hubspot/${name}.md)`), name)
  const map = read('docs/instructions/rules/module-map.yml')
  const connectors = map.slice(map.indexOf('  - name: Connectors\n'))
  assert.match(connectors, /- packages\/connector-hubspot\n/u)
  assert.match(connectors, / {6}- name: HubSpot CRM\n {8}slug: hubspot\n/u)
  assert.match(map, / {2}- name: Lead follow-up \(the example\)\n {4}slug: lead-follow-up\n/u)
  assert.ok(existsSync(join(repo, 'docs/modules/lead-follow-up/index/summary.md')))
  const technical = read(`${pages}/technical.md`)
  for (const part of [
    '## Vendor facts',
    'https://developers.hubspot.com/',
    '15 November 2026',
    '## Open points',
    'token path family',
    'refresh token rotates',
    'configured public address (`--console`)',
    'never feed it',
  ])
    assert.ok(technical.includes(part), part)
})

void test('AC-37: any edit to an earlier suite is logged under NFR-4', () => {
  assert.match(entry(), /Edits to earlier suites \(logged under NFR-4\)/u)
})

void test(
  'AC-37: the earlier suites run as they were since the commit this change started from',
  sinceBase,
  () => {
    const logged = entry()
    for (const file of earlier) {
      const changed = execFileSync('git', ['diff', '--name-only', base, '--', file], {
        cwd: repo,
        encoding: 'utf8',
      })
      if (changed.trim() !== '')
        assert.ok(logged.includes(file), `${file} changed but is not logged`)
    }
  },
)

void test('AC-37: a comparison with the starting commit runs only while this branch is open on it', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-base-'))
  const git = (...args: string[]): string =>
    execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...args], {
      cwd: root,
      encoding: 'utf8',
    }).trim()
  try {
    git('init', '-q', '-b', 'main')
    git('commit', '-q', '--allow-empty', '-m', 'start')
    const start = git('rev-parse', 'HEAD')
    assert.match(String(baseWithheld('0000000', root)), /not in this clone/u)
    git('switch', '-q', '-c', 'change')
    git('commit', '-q', '--allow-empty', '-m', 'change')
    assert.equal(baseWithheld(start, root), false)
    git('switch', '-q', 'main')
    git('merge', '-q', '--ff-only', 'change')
    assert.match(String(baseWithheld(start, root)), /already in main/u)
    git('switch', '-q', '-c', 'later')
    git('commit', '-q', '--allow-empty', '-m', 'later')
    assert.match(String(baseWithheld(start, root)), /no longer starts at/u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('AC-38: build, test, test:go with -race at the coverage floor and the rule runners are the gates', async () => {
  const { scripts } = JSON.parse(read('package.json')) as { scripts: Record<string, string> }
  assert.match(scripts.test ?? '', /npm run test:go/u)
  assert.match(scripts['test:go'] ?? '', /go test -race .*&& node scripts\/go-coverage-floor\.mjs/u)
  assert.equal(scripts.rules, 'node scripts/rules.mjs')
  const workspaces = (JSON.parse(read('package.json')) as { workspaces: string[] }).workspaces
  assert.ok(workspaces.includes('packages/connector-hubspot'))
  assert.ok(workspaces.includes('examples/lead-follow-up/agents'))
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
