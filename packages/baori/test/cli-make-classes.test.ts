import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildProject } from '../src/cli/build/build-project.js'
import { main } from '../src/cli/main.js'
import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { keep } from './cli-support.js'
import { within } from './config-support.js'
import { filesOf, inCreated, lintProblems, pointAtSource, typeProblems } from './make/project.js'

const made: readonly (readonly [command: string, name: string, files: readonly string[]])[] = [
  [
    'make:agent',
    'RefundDesk',
    [
      'app/support/agents/refund-desk/RefundDesk.ts',
      'app/support/agents/refund-desk/agent.yaml',
      'app/support/steps/StartRefundDesk.ts',
    ],
  ],
  ['make:step', 'TidyText', ['app/support/steps/TidyText.ts']],
  ['make:tool', 'LookupOrder', ['app/support/tools/LookupOrder.ts']],
  ['make:approval', 'LargeRefund', ['app/support/approvals/LargeRefund.ts']],
  ['make:notification', 'RefundIssued', ['app/support/notifications/RefundIssued.ts']],
  ['make:event', 'ParcelArrived', ['app/support/events/ParcelArrived.ts']],
]

async function makeAll(root: string): Promise<void> {
  for (const [command, name, files] of made) {
    const io = keep(root)
    assert.equal(await main([command, name, '--module', 'support'], io), 0, io.errors.join('\n'))
    assert.deepEqual(
      io.lines.filter((line) => line.startsWith('Wrote ')),
      files.map((file) => `Wrote ${file}`),
    )
    assert.equal(io.lines.at(-1), 'Next: npx baori build')
  }
}

const wired = `import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { LargeRefund } from '../../approvals/LargeRefund.js'
import { ParcelArrived } from '../../events/ParcelArrived.js'
import { RefundIssued } from '../../notifications/RefundIssued.js'
import { TidyText } from '../../steps/TidyText.js'
import { LookupOrder } from '../../tools/LookupOrder.js'

export default class RefundDesk extends Agent {
  readonly input = z.strictObject({ text: z.string() })
  readonly output = z.object({ text: z.string() })

  flow(): AgentFlow {
    return this.step(TidyText)
      .with((c) => ({ text: c.input.text }))
      .waitFor(ParcelArrived, { within: '24h', otherwise: 'fail' })
      .approval(LargeRefund)
      .withinDays(2)
      .step(LookupOrder)
      .with((c) => ({ id: c.tidyText }))
      .notify(RefundIssued)
      .output((c) => ({ text: c.lookupOrder.id }))
  }
}
`

const grants = `
tools: { lookup-order: write }
approvals: { largeRefund: { approvers: [support-lead], email: true } }
notifications: { refund-issued: { slack: '#support', dataClasses: [internal] } }
`

void test('AC-126: in a freshly created project the files of all six class commands build as written and lint', () =>
  inCreated(async (root) => {
    await makeAll(root)
    pointAtSource(root)
    const files = made.flatMap(([, , names]) => names.filter((file) => file.endsWith('.ts')))
    assert.deepEqual(typeProblems(root), [])
    assert.deepEqual(await lintProblems(root, files), [])
    const built = await buildProject(root)
    assert.deepEqual(built.agents.map(({ name }) => name).sort(), ['refund-desk', 'refund-helper'])
  }))

void test('AC-126: the lines each command prints wire its class into the flow of an agent that builds', () =>
  inCreated(async (root) => {
    await makeAll(root)
    const agent = join(root, 'app/support/agents/refund-desk')
    writeFileSync(join(agent, 'RefundDesk.ts'), wired)
    writeFileSync(
      join(agent, 'agent.yaml'),
      readFileSync(join(agent, 'agent.yaml'), 'utf8') + grants,
    )
    const tool = join(root, 'app/support/tools/LookupOrder.ts')
    writeFileSync(tool, readFileSync(tool, 'utf8').replace("access = 'read'", "access = 'write'"))
    pointAtSource(root)
    assert.deepEqual(typeProblems(root), [])
    const { plan } = await compileWithWarnings({ root, agent: 'refund-desk' })
    const kinds = plan.steps.map(({ kind }) => kind)
    for (const kind of ['code', 'approval', 'tool', 'notify'])
      assert.ok(
        kinds.some((one) => one === kind),
        `${kind} is not in ${kinds.join(', ')}`,
      )
  }))

void test('AC-126: a name that ends in its own kind is written, and a better one is suggested', () =>
  inCreated(async (root) => {
    const names = [
      'RefundAgent',
      'TidyStep',
      'OrderTool',
      'RefundApproval',
      'PaidNotification',
      'PaidEvent',
    ]
    for (const [at, [command]] of made.entries()) {
      const name = names[at] ?? ''
      const io = keep(root)
      assert.equal(await main([command, name], io), 0)
      const better = name.replace(/(?:Agent|Step|Tool|Approval|Notification|Event)$/u, '')
      assert.ok(io.lines.some((line) => line.startsWith(`${name} reads better as ${better}: `)))
    }
    const plain = keep(root)
    assert.equal(await main(['make:step', 'TidyText'], plain), 0)
    assert.ok(!plain.lines.some((line) => line.includes('reads better')))
  }))

void test('AC-126: a taken name is refused and what is there is not touched', () =>
  inCreated(async (root) => {
    await makeAll(root)
    const before = filesOf(root)
    for (const [command, name, [first = '']] of made) {
      writeFileSync(join(root, first), 'mine')
      const io = keep(root)
      assert.equal(await main([command, name, '--module', 'support'], io), 1)
      assert.match(io.errors.join(), /already here, and baori make:[a-z]+ never writes over one/u)
      assert.equal(readFileSync(join(root, first), 'utf8'), 'mine')
    }
    const io = keep(root)
    assert.equal(await main(['make:agent', 'RefundDesk', '--module', 'sales'], io), 1)
    assert.match(io.errors.join(), /^An agent named refund-desk is already here/u)
    assert.deepEqual(filesOf(root), before)
  }))

void test('AC-126: a bad name, a bad module and a flag it does not take are refused before anything is written', () =>
  inCreated(async (root) => {
    const before = filesOf(root)
    const bad: readonly (readonly [string[], RegExp])[] = [
      [[], /^An empty name cannot be the name of the class/u],
      [['tidy-text'], /^"tidy-text" cannot be the name/u],
      [['../Out'], /cannot be the name/u],
      [['Tool'], /^"Tool" cannot be the name/u],
      [['TidyText', 'More'], /takes one name/u],
      [['TidyText', '--module', '../out'], /--module takes a name in kebab-case/u],
      [['TidyText', '--force'], /takes a name and --module only/u],
    ]
    for (const [command] of made)
      for (const [args, said] of bad) {
        const io = keep(root)
        assert.equal(await main([command, ...args], io), 1)
        assert.match(io.errors.join(), said)
      }
    const io = keep(root)
    assert.equal(await main(['make:agent', 'FAQDesk'], io), 1)
    assert.match(io.errors.join(), /^"FAQDesk" cannot be the name/u)
    assert.deepEqual(filesOf(root), before)
  }))

void test('AC-126: a folder that is no project, and one a link takes outside it, are refused before anything is written', async () => {
  await within({ 'notes.txt': 'mine' }, async (root) => {
    for (const [command, name] of made) {
      const io = keep(root)
      assert.equal(await main([command, name], io), 1)
      assert.match(io.errors.join(), /holds no baori\.config\.ts, so it is no Baori project/u)
    }
    assert.deepEqual(filesOf(root), ['notes.txt'])
  })
  const outside = mkdtempSync(join(tmpdir(), 'baori-make-'))
  try {
    await inCreated(async (root) => {
      mkdirSync(join(root, 'app/support'))
      symlinkSync(outside, join(root, 'app/support/steps'))
      const io = keep(root)
      assert.equal(await main(['make:step', 'TidyText', '--module', 'support'], io), 1)
      assert.match(io.errors.join(), /a symbolic link takes outside this project/u)
      assert.deepEqual(filesOf(outside), [])
    })
  } finally {
    rmSync(outside, { recursive: true, force: true })
  }
})
