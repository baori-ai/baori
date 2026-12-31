// @obligation AC-134, AC-136
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool, ConnectorTools } from '@baori/contract'

import { compileWithWarnings, type Compiled } from '../src/compile/compile-agent.js'
import { SENTENCE } from '../src/compile/disclosure/settle.js'
import { connectionsFile, within } from './config-support.js'

const packages = fileURLToPath(new URL('../../', import.meta.url))

/** The declared tools of every connector package, by the name of its folder. */
const shipped = (): [string, ConnectorMetadata['tools']][] =>
  readdirSync(packages)
    .filter((name) => name.startsWith('connector-'))
    .sort()
    .map((name) => {
      const file = join(packages, name, 'package.json')
      const { baori } = JSON.parse(readFileSync(file, 'utf8')) as { baori: ConnectorMetadata }
      return [name, baori.tools]
    })

const own = [
  `import { z } from 'zod'`,
  `import { Tool } from 'BAORI'`,
  'export class WriteBack extends Tool {',
  `  override readonly access = 'write'`,
  `  override readonly key = 'writeBack'`,
  '  override readonly input = z.strictObject({ to: z.string(), text: z.string() })',
  '  override readonly output = z.object({ ok: z.boolean() })',
  '  run(): { ok: boolean } {',
  '    return { ok: true }',
  '  }',
  '}',
  '',
].join('\n')

const agentOf = (steps: string): string =>
  [
    `import { z } from 'zod'`,
    `import { Agent, tool, type AgentFlow } from 'BAORI'`,
    `import { WriteBack } from '../../tools/WriteBack.js'`,
    'void [tool, WriteBack]',
    'export default class Desk extends Agent {',
    '  override readonly input = z.strictObject({ to: z.string(), text: z.string() })',
    '  override readonly output = z.object({})',
    `  override flow(): AgentFlow {`,
    `    return this${steps}`,
    '  }',
    '}',
    '',
  ].join('\n')

const schema = {
  type: 'object',
  properties: { to: { type: 'string' }, text: { type: 'string' } },
  required: ['to', 'text'],
  additionalProperties: false,
}

const sending = (more: Partial<ConnectorTool>): ConnectorTool => ({
  connection: 'chat',
  source: 'package',
  access: 'write',
  description: 'Sends one message.',
  input: schema,
  output: { type: 'object', properties: {}, additionalProperties: false },
  hash: `sha256:${'a'.repeat(64)}`,
  ...more,
})

const tools = {
  format: 1,
  tools: {
    'chat/send': sending({ addresses: { to: 'to' }, says: { field: 'text' } }),
    'chat/send-template': sending({ addresses: { to: 'to' } }),
    'chat/mark-read': sending({}),
    'chat/cancel': sending({ maySay: 'text' }),
  },
} as unknown as ConnectorTools

interface Built {
  readonly compliance?: string
  readonly config?: string
  readonly steps?: string
}

function built({ compliance, config, steps = '.step(WriteBack)' }: Built): Promise<Compiled> {
  const granted = Object.keys(tools.tools).filter((name) => steps.includes(`'${name}'`))
  const files = {
    'app/agents/desk/agent.yaml': [
      'name: desk',
      'version: 1.0.0',
      'job: Answer the desk.',
      'risk: low',
      'connections: [chat:write]',
      'tools:',
      '  write-back: write',
      ...granted.map((name) => `  ${name}: write`),
      ...(compliance === undefined ? [] : [`compliance: ${compliance}`]),
      '',
    ].join('\n'),
    'app/agents/desk/Desk.ts': agentOf(steps),
    'app/tools/WriteBack.ts': own,
    'config/connections.ts': connectionsFile(`{ chat: { driver: 'fakes' } }`),
    ...(config === undefined
      ? {}
      : { 'baori.config.ts': `export const config = { disclosure: ${config} }\n` }),
  }
  return within(files, (root) => compileWithWarnings({ root, agent: 'desk', tools }))
}

const noted = (one: Compiled, words: RegExp): string[] =>
  one.notices.filter((line) => words.test(line))

void test('AC-134: interactsWithPeople unset is on with a note, true is on with none, and false is off and named', async () => {
  const unset = await built({})
  assert.deepEqual(unset.plan.manifest?.disclosure, { on: true, sentence: SENTENCE })
  assert.deepEqual(noted(unset, /interactsWithPeople/), [
    `desk: agent.yaml does not set compliance.interactsWithPeople, so the agent tells people "${SENTENCE}" Set it to false for an agent no person talks to.`,
  ])
  const on = await built({ compliance: '{ interactsWithPeople: true }' })
  assert.deepEqual(on.plan.manifest?.disclosure, { on: true, sentence: SENTENCE })
  assert.deepEqual(noted(on, /interactsWithPeople/), [])
  const off = await built({ compliance: '{ interactsWithPeople: false }' })
  assert.deepEqual(off.plan.manifest?.disclosure, { on: false })
  assert.deepEqual(off.notices, [
    'desk: it does not say it is an AI agent, because agent.yaml sets compliance.interactsWithPeople to false.',
  ])
})

void test('AC-134: people with aiDisclosure false is off, with a warning the build prints and the manifest keeps', async () => {
  const warning =
    'agent.yaml sets compliance.aiDisclosure to false, so people who talk to this agent are not told it is an AI.'
  for (const compliance of [
    '{ interactsWithPeople: true, aiDisclosure: false }',
    '{ aiDisclosure: false }',
  ]) {
    const { plan, notices } = await built({ compliance })
    assert.deepEqual(plan.manifest?.disclosure, { on: false, warning })
    assert.deepEqual(notices, [`desk: ${warning}`])
  }
})

void test('AC-134: a project rewords the sentence per language, each said in order, and a blank rewording is refused', async () => {
  const worded = await built({
    config: `{ en: 'You are talking to an AI.', 'nl-BE': ' U praat met een AI. ' }`,
  })
  assert.equal(
    worded.plan.manifest?.disclosure?.sentence,
    'You are talking to an AI. U praat met een AI.',
  )
  const refused: readonly (readonly [string, RegExp])[] = [
    [`{ en: '  ' }`, /sets disclosure\.en, but it is blank/],
    [`{ en: '' }`, /disclosure\.en, but it is blank/],
    [`{ en: 7 }`, /disclosure\.en, but it is blank/],
    ['{}', /sets disclosure, but it holds no sentence/],
    [`'no'`, /sets disclosure, but it is not an object/],
    [`{ English: 'An AI.' }`, /its key is not a language/],
    [`{ en: 'An AI.\\nReally.' }`, /it is not one line/],
    [`{ en: 'a'.repeat(301) }`, /longer than 300 characters/],
    [
      `Object.fromEntries(['en', 'nl', 'de', 'fr'].map((one) => [one, 'a'.repeat(290)]))`,
      /sets disclosure, but its sentences are 1163 characters together and may be 1000/,
    ],
  ]
  for (const [config, why] of refused) await assert.rejects(built({ config }), why)
})

void test('AC-134: the build names each write step whose message it cannot tell, inside a group too, and gives the sentence', async () => {
  const mapped = `.with(({ input }) => ({ to: input.to, text: input.text }))`
  const known = await built({
    compliance: '{ interactsWithPeople: true }',
    steps: `.step(tool('chat/send'))${mapped}.step(tool('chat/mark-read'))${mapped}`,
  })
  assert.deepEqual(known.notices, [])
  const hidden = await built({
    compliance: '{ interactsWithPeople: true }',
    steps: `.step(tool('chat/send-template'))${mapped}.step(tool('chat/cancel'))${mapped}.step(WriteBack)${mapped}`,
  })
  assert.deepEqual(hidden.notices, [
    `desk: baori cannot tell which input of sendTemplate, cancel, writeBack is a message, so it adds nothing there. If it writes to a person, start its first message with "${SENTENCE}"`,
  ])
})

void test('AC-134: every shipped write that addresses people says where its words are, but for invites and approved templates', () => {
  const unsaid = shipped().flatMap(([name, tools]) =>
    Object.entries(tools)
      .filter(([, { addresses, says }]) => Object.keys(addresses ?? {}).length > 0 && !says)
      .map(([tool]) => `${name}/${tool}`),
  )
  assert.deepEqual(unsaid.sort(), [
    'connector-google-workspace/create-event',
    'connector-microsoft-365/create-event',
    'connector-whatsapp/send-template',
  ])
})

void test('AC-134: a shipped write whose words may reach a person says so, with a field its operation takes', () => {
  const unsure = shipped().flatMap(([name, tools]) =>
    Object.entries(tools)
      .filter(([, { maySay }]) => maySay !== undefined)
      .map(([tool, { maySay, says }]) => [`${name}/${tool}`, maySay, says]),
  )
  assert.deepEqual(unsure, [
    ['connector-calendly/cancel-scheduled-event', 'reason', undefined],
    ['connector-github/create-issue', 'body', undefined],
    ['connector-mollie/create-refund', 'description', undefined],
  ])
})

void test('AC-136: markOutput true gives one note that it does nothing yet, and false gives none', async () => {
  const marked = await built({ compliance: '{ interactsWithPeople: false, markOutput: true }' })
  assert.deepEqual(noted(marked, /markOutput/), [
    'desk: compliance.markOutput does nothing yet, so what the agent makes carries no mark.',
  ])
  const unmarked = await built({ compliance: '{ interactsWithPeople: false, markOutput: false }' })
  assert.deepEqual(noted(unmarked, /markOutput/), [])
})
