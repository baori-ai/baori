/**
 * Generates src/types.ts from the JSON Schemas.
 * The schemas are the source of truth; this file is code, zero tokens.
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { compile, type JSONSchema } from 'json-schema-to-typescript'
import { format, resolveConfig } from 'prettier'

interface EventsSchema {
  $defs: { custom: { properties: { name: { enum: string[] } } } }
}

const here = dirname(fileURLToPath(import.meta.url))
const schemaDir = join(here, '..', 'schema')
const out = join(here, '..', 'src', 'types.ts')

function read(file: string): unknown {
  return JSON.parse(readFileSync(join(schemaDir, file), 'utf8'))
}

function hintRule(part: unknown): boolean {
  return (
    typeof part === 'object' &&
    part !== null &&
    'if' in part &&
    JSON.stringify(part.if).includes('"hint"')
  )
}

function open(node: unknown): void {
  if (node === null || typeof node !== 'object') return
  const n = node as Record<string, unknown>
  if (n.patternProperties !== undefined) {
    delete n.patternProperties
    n.additionalProperties = {}
  }
  if (Array.isArray(n.allOf) && n.allOf.every((part) => hintRule(part))) delete n.allOf
  for (const v of Object.values(n)) open(v)
}

async function one(file: string, name: string): Promise<string> {
  const schema = read(file) as JSONSchema
  delete schema.title
  delete schema.$id
  const common = (schema.$defs as Record<string, JSONSchema> | undefined)?.common
  const orUse = common?.properties?.orUse
  if (common?.properties !== undefined && orUse !== undefined) {
    common.properties.orUse = { tsType: 'Step', description: orUse.description }
  }
  open(schema)
  return compile(schema, name, {
    cwd: schemaDir,
    bannerComment: '',
    additionalProperties: false,
    format: false,
    declareExternallyReferenced: true,
  })
}

function customEvents(): string {
  const names = (read('events.json') as EventsSchema).$defs.custom.properties.name.enum
  const items = names.map((name) => `  '${name}',\n`).join('')
  return [
    '/**',
    ' * The names of the CUSTOM events Baori emits, from the CUSTOM name enum in events.json.',
    ' */',
    `export const customEventNames = [\n${items}] as const\n`,
    'export type CustomEventName = (typeof customEventNames)[number]\n',
  ].join('\n')
}

function controlTableConst(): string {
  const table = (read('controls.json') as { $defs: { controlTable: { const: unknown } } }).$defs
    .controlTable.const
  return [
    '/** The B7 table, word for word, from the controlTable const in controls.json. */',
    `export const controlTableData: ControlTable = ${JSON.stringify(table)}\n`,
  ].join('\n')
}

const header = `/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */\n\n`

const plan = await one('plan.json', 'Plan')
const agent = await one('agent.json', 'AgentManifest')
const events = await one('events.json', 'Event')
const entries = await one('entries.json', 'Entries')
const keys = await one('keys.json', 'Keys')
const connections = await one('connections.json', 'Connections')
const models = await one('models.json', 'Models')
const tools = await one('tools.json', 'ConnectorTools')
const pinned = await one('pinned.json', 'PinnedTools')
const recorded = await one('recorded.json', 'RecordedAnswers')
const connector = await one('connector.json', 'ConnectorMetadata')
const verified = await one('verified.json', 'VerifiedPackages')
const approvers = await one('approvers.json', 'Approvers')
const storeChoice = await one('store.json', 'StoreChoice')
const signIn = await one('signin.json', 'SignInConfig')
const memoryWire = await one('memory-driver.json', 'MemoryWire')
const passage = await one('passage.json', 'Passage')
const knowledgeWire = await one('knowledge-driver.json', 'KnowledgeWire')
const controls = await one('controls.json', 'Controls')
const learning = await one('learning.json', 'LearningRecord')
const learningSettings = await one('learning-settings.json', 'LearningSettings')
const brainSettings = await one('brain.json', 'BrainSettings')
const picture = await one('picture.json', 'PictureRecord')
const usage = await one('usage.json', 'UsageChoice')

const seen = new Set<string>()
function dedupe(src: string): string {
  return src
    .split(/\n(?=export (?:type|interface) )/)
    .filter((chunk) => {
      const name = /^export (?:type|interface) (\w+)/.exec(chunk)?.[1]
      if (name === undefined) return true
      if (seen.has(name)) return false
      seen.add(name)
      return true
    })
    .join('\n')
}

const parts = [
  plan,
  agent,
  events,
  entries,
  keys,
  connections,
  models,
  tools,
  pinned,
  recorded,
  connector,
  verified,
  approvers,
  storeChoice,
  signIn,
  memoryWire,
  passage,
  knowledgeWire,
  controls,
  learning,
  learningSettings,
  brainSettings,
  picture,
  usage,
]

// The generator does not format (RL-151a): the whole file is formatted once, with the project's own Prettier config.
const text =
  header + parts.map(dedupe).join('\n') + '\n' + customEvents() + '\n' + controlTableConst()
writeFileSync(out, await format(text, { ...(await resolveConfig(out)), filepath: out }))
console.log(`wrote ${out}`)
