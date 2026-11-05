import assert from 'node:assert/strict'
import { test } from 'node:test'

import { catalogCodes, compileAgent, type CatalogCode } from '../src/index.js'
import { compile, refuses, rootOf } from './__fixtures__/compile.js'

const wiring = (name: string) => () => compile('flows/wiring.ts', name)
const rules = (name: string) => () => compile('flows/rules.ts', name)
const purity = (name: string) => () => compile('flows/purity.ts', name)
const other = (root: string, exportName: string) => () =>
  compileAgent({ root: rootOf(root), agent: root, module: 'flow.ts', exportName })

const layout = (root: string, agent: string) => () => compileAgent({ root: rootOf(root), agent })

const cases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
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
    () => compile('flows/broken-module.ts', 'Nothing'),
  ],
  ['connection-tool', 'a connection that lists a tool no class defines', other('stray', 'Stray')],
  ['connection-hosts', 'connection hosts that differ from the secret', other('clash', 'Clash')],
  ['sub-agent-wider', 'a sub-agent riskier than its parent', rules('wide')],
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
]

const acs: Partial<Record<CatalogCode, string>> = {
  'type-mismatch': ' (AC-6)',
  'later-key': ' (AC-6)',
  'duplicate-key': ' (AC-6)',
  'approval-without-write': ' (AC-6)',
  'invalid-plan': ' (AC-9)',
  'connection-tool': ' (AC-18)',
  'missing-property': ' (AC-7)',
  'unknown-key': ' (AC-7)',
  'duplicate-id': ' (AC-7)',
  'invalid-schema': ' (AC-7)',
  undeclared: ' (AC-7)',
  'write-without-access': ' (AC-7)',
}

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
  assert.match(message, /^Connection pay in baori\.config\.ts lists the hosts api\.other\.example/)
  assert.match(message, /Make connections\.pay\.hosts match secrets\.PAY_KEY\.hosts\.$/)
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
  assert.match(message, /the evaluator stopped before it finished/)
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
