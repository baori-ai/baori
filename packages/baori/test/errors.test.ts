import assert from 'node:assert/strict'
import { createServer } from 'node:net'
import { test } from 'node:test'

import { catalogCodes, compileAgent, type CatalogCode } from '../src/index.js'
import { AI, resetFakes } from '../src/testing/index.js'
import { startWorker } from '../src/worker/index.js'
import { cliCases } from './cli-error-cases.js'
import { deployCases } from './cases/deploy-error-cases.js'
import { configCases } from './config-error-cases.js'
import { grantCases } from './grant-error-cases.js'
import { modelCases } from './model-error-cases.js'
import { connectorCases } from './connector-error-cases.js'
import { connectorGrantCases } from './connectors/grant-error-cases.js'
import { mcpCases } from './connectors/mcp-error-cases.js'
import { hostCases, operationCases, specCases } from './connectors/openapi-error-cases.js'
import { packageCases, recordCases } from './connectors/record-error-cases.js'
import { entryCases } from './entry-error-cases.js'
import { approverCases } from './cases/approver-error-cases.js'
import { storeCases } from './cases/store-error-cases.js'
import { acs } from './cases/catalog-acs.js'
import { loopCases } from './cases/loop-error-cases.js'
import { memoryCases } from './cases/memory-error-cases.js'
import { memoryShapeCases } from './cases/memory-shape-cases.js'
import { phaseHCases } from './cases/phase-h-error-cases.js'
import { webhookCases } from './cases/webhook-error-cases.js'
import { egretChainCases } from './cases/egret-chain-error-cases.js'
import { efRefusalCases } from './egret/ef-refusal-cases.js'
import { releaseCases } from './egret/release-error-cases.js'
import { keyCases } from './key-error-cases.js'
import { presenceCases } from './cases/cli/presence-error-cases.js'
import { compile, refuses, rootOf, stepsOf } from './__fixtures__/compile.js'
import { Unfaked } from './__fixtures__/worker-shop/app/tools/steps.js'
import { shopPlan, shopRoot } from './worker-support.js'

const wiring = (name: string) => () => compile('flows/wiring.ts', name)
const rules = (name: string) => () => compile('flows/rules.ts', name)
const purity = (name: string) => () => compile('flows/purity.ts', name)
const other = (root: string, exportName: string) => () =>
  compileAgent({ root: rootOf(root), agent: root, module: 'flow.ts', exportName })

const layout = (root: string, agent: string) => () => compileAgent({ root: rootOf(root), agent })

const plan = () => shopPlan()
const started = (extra: object) => async () => {
  await startWorker({ root: shopRoot, plan: await plan(), port: 0, ...extra })
}
const brokenRoot = rootOf('worker-broken')

async function takenPort(): Promise<void> {
  const holder = createServer()
  await new Promise<void>((resolve) => holder.listen(0, '127.0.0.1', resolve))
  const address = holder.address()
  const port = typeof address === 'object' && address !== null ? address.port : 0
  try {
    await started({ port })()
  } finally {
    holder.close()
  }
}

async function namelessFake(): Promise<void> {
  const nameless = (() => class extends Unfaked {})()
  Reflect.defineProperty(nameless, 'name', { value: '' })
  AI.fake(nameless, { kind: 'x' })
  await Promise.resolve()
}

async function functionFake(): Promise<void> {
  AI.fake(Unfaked, () => ({ kind: 'x' }))
  try {
    await started({})()
  } finally {
    resetFakes()
  }
}

async function fakeWhileRunning(): Promise<void> {
  const worker = await startWorker({ root: shopRoot, plan: await plan(), port: 0 })
  try {
    AI.fake(Unfaked, { kind: 'x' })
  } finally {
    await worker.stop()
  }
}

async function brokenStart(): Promise<void> {
  await startWorker({ root: brokenRoot, plan: { ...(await plan()), agent: 'broken' }, port: 0 })
}

async function misfit(): Promise<void> {
  const whole = await plan()
  await startWorker({
    root: shopRoot,
    plan: { ...whole, steps: stepsOf(whole.steps.slice(1)) },
    port: 0,
  })
}

const cases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ['misplaced-fakes', 'a fake inside a module', layout('misplaced-fakes', 'any')],
  ['worker-port-taken', 'a worker on a port something holds', takenPort],
  ['worker-host-not-local', 'a worker on a host beyond this machine', started({ host: '0.0.0.0' })],
  ['worker-plan-mismatch', 'a worker on a plan that does not fit its flow', misfit],
  ['worker-start-failed', 'a worker on a project that does not load', brokenStart],
  ['fake-nameless-class', 'a fake of a class with no name', namelessFake],
  ['fake-function-from-test', 'a function answer from a test process', functionFake],
  ['fake-after-worker-start', 'a fake while a worker runs', fakeWhileRunning],
  ['missing-input', 'a field no earlier line gives', wiring('Missing')],
  ['ambiguous-input', 'a field two earlier keys hold', wiring('Ambiguous')],
  ['type-mismatch', 'a field whose only source has another type', wiring('Mismatch')],
  ['later-key', 'a mapping that reads a later key', wiring('Later')],
  ['sibling-read', 'a mapping that reads a sibling in a parallel group', wiring('SiblingRead')],
  ['unknown-key', 'a mapping that reads a key no line has', wiring('Unknown')],
  ['mapping-field-unknown', 'a mapping that returns a field the input lacks', wiring('Extra')],
  ['mapping-field-missing', 'a mapping that misses a required field', wiring('Short')],
  ['unique-field', 'a unique field the mapping does not read', wiring('NoUnique')],
  ['duplicate-key', 'two steps with one key', rules('dupKey')],
  ['reserved-key', 'a step keyed actor', rules('actorKey')],
  ['duplicate-id', 'an .as name another line uses', rules('dupId')],
  ['two-waits', 'two waits without a name', rules('twoWaits')],
  ['approval-without-write', 'an approval with no write after it', rules('lonely')],
  ['approval-after-write', 'a write whose approval comes after it', rules('early')],
  ['misplaced-modifier', 'a modifier on a line it does not apply to', rules('misplaced')],
  ['missing-condition', 'a label with no condition function', rules('noCondition')],
  ['unreadable-condition', 'a condition too complicated for words', rules('unreadable')],
  ['unknown-target', 'an alert target of no known shape', rules('target')],
  ['missing-property', 'a tool without its schemas', rules('hollow')],
  ['invalid-schema', 'a schema JSON Schema cannot represent', rules('dated')],
  ['undeclared', 'a tool agent.yaml does not declare', rules('stranger')],
  ['write-without-access', "a declared write without access = 'write'", rules('noWrite')],
  ['access-narrowed', 'a write class declared as a read', rules('narrowed')],
  ['manifest-widens', 'agent.yaml hosts outside the connection', rules('widened')],
  ['no-approvers', 'an approval with no approvers', rules('noApprovers')],
  ['no-channel', 'a notification with no channel', rules('noChannel')],
  ['not-a-step', 'a class that is not a step', rules('notStep')],
  ['not-an-agent', 'an export that is not an agent', purity('notAgent')],
  [
    'module-failed',
    'a module that throws when imported',
    () => compile('flows/broken/broken-module.ts', 'Nothing'),
  ],
  ['connection-hosts', 'connection hosts that differ from the secret', other('clash', 'Clash')],
  ['sub-agent-wider', 'a sub-agent riskier than its parent', rules('wide')],
  [
    'sub-agent-fallback',
    'a sub-agent line with a fallback',
    () => compile('flows/sentences.ts', 'SubAgentFallback'),
  ],
  [
    'missing-manifest',
    'an agent without agent.yaml',
    () => compile('flows/happy.ts', 'Minimal', { agent: 'nobody' }),
  ],
  [
    'invalid-manifest',
    'an agent.yaml the schema refuses',
    () => compile('flows/happy.ts', 'Minimal', { agent: 'broken' }),
  ],
  ['no-app-folder', 'a root with no app/ folder', layout('no-app', 'old')],
  ['tool-clash', 'two modules with one tool name', layout('modules-clash', 'desk')],
  ['agent-clash', 'two modules with one agent name', layout('agent-clash', 'desk')],
  ['misplaced-agent', 'an agent.yaml too deep', layout('deep-agent', 'fine')],
  ['reserved-module', 'a module named after a kind folder', layout('reserved-module', 'x')],
  ['missing-class-file', 'an agent with no class file', layout('missing-class', 'empty')],
  ['impure-mapping', 'a mapping that throws', purity('Throws')],
  ['denied', 'a mapping that writes a file', purity('Writes')],
  [
    'evaluator-stopped',
    'a mapping that never returns',
    () => compile('flows/purity.ts', 'Spins', { limitMs: 2000 }),
  ],
  ['invalid-plan', 'a plan checkPlan refuses', rules('badId')],
  ['service-mismatch', 'a class service other than its connection', rules('misnamed')],
  ['no-data-class', 'class and agent.yaml data classes in common', rules('hush')],
  [
    'worker-plans-choice',
    'startWorker with no plan',
    () => startWorker({ root: shopRoot, port: 0 }),
  ],
  ...cliCases,
  ...deployCases,
  ...entryCases,
  ...webhookCases,
  ...storeCases,
  ...keyCases,
  ...presenceCases,
  ...configCases,
  ...grantCases,
  ...modelCases,
  ...connectorCases,
  ...mcpCases,
  ...connectorGrantCases,
  ...recordCases,
  ...specCases,
  ...operationCases,
  ...hostCases,
  ...packageCases,
  ...approverCases,
  ...memoryCases,
  ...loopCases,
  ...memoryShapeCases,
  ...phaseHCases,
  ...egretChainCases,
  ...efRefusalCases,
  ...releaseCases,
]

for (const [code, what, run] of cases) {
  void test(`${what} stops the compile with ${code}${acs[code] ?? ''}`, async () => {
    const message = await refuses(run(), code)
    assert.doesNotMatch(message, /\n|\/Users\/|\/home\/|at .*\.ts:/)
  })
}

void test('every catalog entry is produced by one of the cases above (AC-7)', () => {
  const produced = new Set(cases.map(([code]) => code))
  assert.deepEqual(
    catalogCodes.filter((code) => !produced.has(code)),
    [],
  )
})

void test('a missing input gives the catalog sentence (AC-4)', async () => {
  const message = await refuses(compile('flows/wiring.ts', 'Missing'), 'missing-input')
  assert.equal(
    message,
    'NeedsAmount needs amount on line 2 of the Missing flow ("Needs amount", key refund), but ' +
      "no earlier step or input gives amount. Name a step's key amount, or give it with " +
      '.with((c) => ({ amount: ... })).',
  )
})

void test('an ambiguous input names the keys that hold the field, nearest first', async () => {
  const message = await refuses(compile('flows/wiring.ts', 'Ambiguous'), 'ambiguous-input')
  assert.match(message, /payment and shown both hold amount there/)
  assert.match(message, /\.with\(\(c\) => \(\{ amount: c\.payment\.amount \}\)\)/)
})

void test('a write whose approval comes later names both (AC-16)', async () => {
  const message = await refuses(rules('early')(), 'approval-after-write')
  assert.match(message, /^PayBack .* needs the approval shown, but shown does not come before it/)
})

void test('two waits without a name are both named in the sentence (AC-13)', async () => {
  const message = await refuses(rules('twoWaits')(), 'two-waits')
  assert.match(message, /^Lines 2 and 3 of the TwoWaits flow both wait without a name/)
})

void test('a sub-agent error names the parent line and its own (AC-14)', async () => {
  const message = await refuses(rules('broken')(), 'mapping-field-unknown')
  assert.match(
    message,
    /^In BrokenAssist on line 1 of the Broken flow \("Broken assist", key brokenAssist\): /,
  )
  assert.match(
    message,
    /: FindOrder gets extra from its mapping on line 1 of the BrokenAssist flow/,
  )
})

void test('a schema object without the Standard JSON Schema interface is refused', async () => {
  const message = await refuses(rules('odd')(), 'invalid-schema')
  assert.match(message, /no Standard JSON Schema interface/)
})

void test('an AI step agent.yaml does not declare is refused under steps', async () => {
  const message = await refuses(rules('stray')(), 'undeclared')
  assert.match(message, /Add unlisted under steps:$/)
})

void test('hosts that differ from the secret name the connection and the fix (AC-18)', async () => {
  const message = await refuses(other('clash', 'Clash')(), 'connection-hosts')
  assert.match(
    message,
    /^Connection pay in config\/connections\.ts lists the hosts api\.other\.example/,
  )
  assert.match(message, /Make the hosts of pay match secrets\.PAY_KEY\.hosts\.$/)
})

void test('a mapping that throws is refused without the thrown message (AC-12)', async () => {
  const message = await refuses(purity('Throws')(), 'impure-mapping')
  assert.doesNotMatch(message, /secret 42/)
  assert.match(message, /^FindOrder has a mapping on line 1 of the Throws flow .* that throws/)
})

void test('a sub-agent with a bigger budget than its parent is refused', async () => {
  const message = await refuses(rules('rich')(), 'sub-agent-wider')
  assert.match(message, /its run budget is above Rich's/)
})

void test('a sub-agent that reaches a host its parent does not is refused', async () => {
  const message = await refuses(rules('roamer')(), 'sub-agent-wider')
  assert.match(message, /it reaches far\.away\.example, which Roamer does not/)
})

void test('an approval or notify line given a class of another kind is refused', async () => {
  await refuses(rules('fakeApproval')(), 'not-a-step')
  await refuses(rules('fakeNotify')(), 'not-a-step')
})

void test('an agent module the child cannot load stops the compile with a sentence', async () => {
  const message = await refuses(compile('flows/crash.ts', 'Crash'), 'evaluator-stopped')
  assert.match(message, /mappings of shop in flows\/crash\.ts: it stopped because/)
  assert.match(message, /permission model refused FileSystemRead \(ERR_ACCESS_DENIED\)/)
})

void test('an agent compiles from app/agents/<name>/<Class>.ts and its default export', async () => {
  const plan = await compileAgent({ root: rootOf('shop'), agent: 'assist' })
  assert.equal(plan.title, 'Assist')
  assert.equal(plan.namespace, 'com.test')
})

void test('a sub-agent reaching a host the parent narrowed away is refused', async () => {
  const run = compileAgent({
    root: rootOf('narrow'),
    agent: 'narrow',
    module: 'flow.ts',
    exportName: 'Narrow',
  })
  const message = await refuses(run, 'sub-agent-wider')
  assert.match(message, /it reaches cdn\.shop\.example, which Narrow does not/)
})

void test('a mapping reading a project file is refused, content unshown (AC-12)', async () => {
  const message = await refuses(purity('Peeks')(), 'impure-mapping')
  assert.match(message, /that reads the filesystem/)
  assert.doesNotMatch(message, /shop|version|Exercise/)
})
