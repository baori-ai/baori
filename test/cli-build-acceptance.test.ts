import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, repo, shop } from './cli-harness.js'
import { outsideProject } from './cli-projects.js'

const baori = (cwd: string, ...args: string[]) =>
  spawnSync(process.execPath, [bin, ...args], { cwd, encoding: 'utf8' })
const planIn = (root: string, agent: string): string =>
  readFileSync(join(root, '.baori/plans', `${agent}.json`), 'utf8')

/** Installs the Anthropic and Slack metadata packages in a project and lists them, as acme-shop does. */
function installDriverPackages(root: string): void {
  const file = join(root, 'package.json')
  const manifest = JSON.parse(readFileSync(file, 'utf8')) as { dependencies?: object }
  for (const folder of ['model-anthropic', 'connector-slack', 'connector-zendesk']) {
    const name = `@baori/${folder}`
    cpSync(join(repo, 'packages', folder), join(root, 'node_modules', name), { recursive: true })
    manifest.dependencies = { ...manifest.dependencies, [name]: '*' }
  }
  writeFileSync(file, JSON.stringify(manifest, null, 2) + '\n')
}

void test('AC-18: plans land in .baori/plans, and two builds and a copy elsewhere are byte-identical', () => {
  assert.equal(baori(shop, 'build').status, 0)
  const plans = readdirSync(join(shop, '.baori/plans')).filter((name) => name.endsWith('.json'))
  assert.deepEqual(plans.sort(), [
    'fraud-check.json',
    'nightly-report.json',
    'order-status.json',
    'refund.json',
    'triage.json',
  ])
  const first = planIn(shop, 'refund')
  assert.equal(baori(shop, 'build').status, 0)
  assert.equal(planIn(shop, 'refund'), first)
  const elsewhere = outsideProject()
  rmSync(join(elsewhere.root, 'app'), { recursive: true })
  cpSync(join(shop, 'app'), join(elsewhere.root, 'app'), { recursive: true })
  cpSync(join(shop, 'baori.config.ts'), join(elsewhere.root, 'baori.config.ts'))
  cpSync(join(shop, 'config'), join(elsewhere.root, 'config'), { recursive: true })
  cpSync(join(shop, 'entries'), join(elsewhere.root, 'entries'), { recursive: true })
  installDriverPackages(elsewhere.root)
  const run = spawnSync(process.execPath, [elsewhere.bin, 'build'], {
    cwd: elsewhere.root,
    encoding: 'utf8',
  })
  assert.equal(run.status, 0, run.stderr)
  assert.equal(planIn(elsewhere.root, 'refund'), first)
  const entriesOf = (root: string): string =>
    readFileSync(join(root, '.baori/entries.json'), 'utf8')
  assert.equal(entriesOf(elsewhere.root), entriesOf(shop))
  assert.ok(!first.includes(repo))
  elsewhere.drop()
})

void test('AC-19: a folder with no app/ exits 1 with the sentence, and --json leaves stdout empty', () => {
  const empty = mkdtempSync(join(tmpdir(), 'baori-noapp-'))
  for (const args of [['build'], ['build', '--json']]) {
    const run = baori(empty, ...args)
    assert.equal(run.status, 1)
    assert.match(run.stderr, /^There is no app\/ folder in baori-noapp-/)
    assert.equal(run.stdout, '')
  }
  rmSync(empty, { recursive: true, force: true })
})

void test('AC-21: --json on the example is one object of the agreed shape', () => {
  const run = baori(shop, 'build', '--json')
  assert.equal(run.status, 0)
  const summary = JSON.parse(run.stdout) as { agents: Record<string, unknown>[] }
  assert.deepEqual(Object.keys(summary), ['agents', 'entryWarnings'])
  for (const agent of summary.agents) {
    assert.deepEqual(Object.keys(agent).sort(), ['module', 'name', 'plan', 'steps', 'warnings'])
    assert.equal(typeof agent.steps, 'number')
    assert.ok(Array.isArray(agent.warnings))
  }
  assert.deepEqual(
    summary.agents.map((agent) => agent.name),
    ['fraud-check', 'nightly-report', 'order-status', 'refund', 'triage'],
  )
})

void test('AC-22: a fresh project ends with .baori ignored by git, however its .gitignore began', () => {
  const starts: readonly (string | undefined)[] = [undefined, 'dist/', '.baori\n']
  for (const start of starts) {
    const project = outsideProject()
    execFileSync('git', ['init', '-q'], { cwd: project.root })
    if (start !== undefined) writeFileSync(join(project.root, '.gitignore'), start)
    for (const round of [1, 2]) {
      const options = { cwd: project.root, encoding: 'utf8' } as const
      const run = spawnSync(process.execPath, [project.bin, 'build'], options)
      assert.equal(run.status, 0, `${String(round)}: ${run.stderr}`)
    }
    const check = ['check-ignore', '.baori/plans/solo.json']
    assert.equal(spawnSync('git', check, { cwd: project.root }).status, 0)
    const lines = readFileSync(join(project.root, '.gitignore'), 'utf8').split('\n')
    assert.equal(lines.filter((line) => /^\.baori(\/\*?)?$/.test(line.trim())).length, 1)
    const pinned = ['check-ignore', '.baori/pinned/tracker.json']
    const kept = spawnSync('git', pinned, { cwd: project.root }).status === 1
    assert.equal(kept, start !== '.baori\n', 'AC-18: new ignore lines keep the pinned folder')
    project.drop()
  }
})

void test('AC-23: the warnings of the example agents are pinned exactly, AC-11: one open route', () => {
  const run = baori(shop, 'build', '--json')
  const summary = JSON.parse(run.stdout) as {
    agents: { name: string; warnings: unknown[] }[]
    entryWarnings: { file: string; message: string }[]
  }
  assert.deepEqual(
    summary.agents.map(({ name, warnings }) => [name, warnings]),
    [
      ['fraud-check', []],
      ['nightly-report', []],
      ['order-status', []],
      ['refund', []],
      ['triage', []],
    ],
  )
  assert.deepEqual(summary.entryWarnings, [
    {
      file: 'entries/agents.ts',
      message:
        'the http route /order-status to order-status is public: anyone on this machine may call it with no key',
    },
  ])
})

void test('AC-25: with no dist, the bin says to build and exits 1 with no stack', () => {
  const lonely = mkdtempSync(join(tmpdir(), 'baori-nodist-'))
  mkdirSync(join(lonely, 'bin'))
  cpSync(bin, join(lonely, 'bin/baori.js'))
  writeFileSync(join(lonely, 'package.json'), '{"type":"module"}')
  const file = join(lonely, 'bin/baori.js')
  const run = spawnSync(process.execPath, [file, 'build'], { encoding: 'utf8' })
  assert.equal(run.status, 1)
  assert.equal(
    run.stderr,
    'Baori is not built yet. Run npm run build at the repository root, then try again.\n',
  )
  rmSync(lonely, { recursive: true, force: true })
})

/**
 * The pinned digests: events.jsonl over its bytes, which Prettier does not read, and plan.json over its JSON written
 * compact, since Prettier lays the file out and format:check holds it to that layout. A changed key, value or order
 * still changes the digest.
 */
const pins: readonly [string, string, (text: string) => string][] = [
  [
    'packages/contract/examples/refund/events.jsonl',
    '8132530cdd166253b2a31db8020121b787ea7e31b8771d9105b07c1169d0d2c8',
    (text) => text,
  ],
  [
    'packages/contract/examples/refund/plan.json',
    '764e750af2484780ef082ffb1e0fef58b5f5a643820dfc364f2771b36b48c419',
    (text) => JSON.stringify(JSON.parse(text)),
  ],
]

function assertEngineTestPasses(name: string): void {
  const go = spawnSync('go', ['test', './internal/engine/', '-count=1', '-run', `^${name}$`], {
    cwd: join(repo, 'runtime'),
    encoding: 'utf8',
  })
  assert.equal(go.status, 0, go.stdout)
  assert.match(go.stdout, /^ok\s/m)
}

void test('AC-31: the refund stream and plan are unchanged, and the stream test passes', () => {
  for (const [file, hash, read] of pins) {
    const made = createHash('sha256')
      .update(read(readFileSync(join(repo, file), 'utf8')))
      .digest('hex')
    assert.equal(made, hash, file)
  }
  assertEngineTestPasses('TestEveryRefundRunStaysIdenticalEventForEvent')
})

void test('AC-5: AC-9: the compiled refund promise is the golden block byte for byte, at the top only', () => {
  assert.equal(baori(shop, 'build').status, 0)
  const compiled = JSON.parse(planIn(shop, 'refund')) as Record<string, unknown>
  const golden = JSON.parse(
    readFileSync(join(repo, 'packages/contract/examples/refund/plan.json'), 'utf8'),
  ) as Record<string, unknown>
  const block = (plan: Record<string, unknown>): string => JSON.stringify(plan.manifest, null, 2)
  assert.equal(block(compiled), block(golden))
  const keys = Object.keys(compiled)
  assert.equal(keys[keys.indexOf('risk') + 1], 'manifest')
  assert.ok(!block(compiled).includes('alerts'))
  assert.ok(!block(compiled).includes('#support-ai'))
  const steps = compiled.steps as { id: string; plan?: Record<string, unknown> }[]
  const fraud = steps.find((step) => step.id === 'fraud')?.plan
  assert.ok(fraud !== undefined && !('manifest' in fraud))
})

void test('AC-30: each text form in a skip write asks when unseen and stands when seen', () => {
  assertEngineTestPasses('TestAc29Ac30RouteR2ANumberHeldAsTextAsksWhenUnseenAndIsNeverParsed')
})

void test('AC-33: the parallel sibling a prototype let out in 7 of 40 runs sends nothing over 40', () => {
  assertEngineTestPasses('TestAc29Ac33RouteParallelSiblingStaysHeldOverFortyRuns')
})

void test('AC-1: the CLI folder stays inside the folder rule, with no em dash', () => {
  const folder = join(repo, 'packages/baori/src/cli')
  const files = readdirSync(folder, { withFileTypes: true }).filter((entry) => entry.isFile())
  assert.ok(files.length <= 12, String(files.length))
  for (const { name } of files) {
    assert.ok(
      !readFileSync(join(folder, name), 'utf8').includes(String.fromCodePoint(0x2014)),
      name,
    )
  }
})
