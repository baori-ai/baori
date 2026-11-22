import { readFileSync } from 'node:fs'

import { toolSchemas } from './connectors.js'
import type { VersionRecords } from './pinning/schema-versions.js'

export * from './pinning/schema-versions.js'
import { settingsSchemas } from './settings/settings.js'
import { storeSchemas } from './stores.js'
import { loadSchema as load, planSchema } from './validate.js'

/** The raw JSON Schemas, for editors, docs and other languages. */
export const schemas: {
  readonly memoryDriver: Record<string, unknown>
  readonly passage: Record<string, unknown>
  readonly knowledgeDriver: Record<string, unknown>
  readonly tools: Record<string, unknown>
  readonly pinned: Record<string, unknown>
  readonly recorded: Record<string, unknown>
  readonly connector: Record<string, unknown>
  readonly verified: Record<string, unknown>
  readonly plan: Record<string, unknown>
  readonly agent: Record<string, unknown>
  readonly events: Record<string, unknown>
  readonly entries: Record<string, unknown>
  readonly keys: Record<string, unknown>
  readonly connections: Record<string, unknown>
  readonly models: Record<string, unknown>
  readonly approvers: Record<string, unknown>
  readonly store: Record<string, unknown>
  readonly signIn: Record<string, unknown>
  readonly controls: Record<string, unknown>
  readonly learning: Record<string, unknown>
  readonly learningSettings: Record<string, unknown>
  readonly brain: Record<string, unknown>
  readonly picture: Record<string, unknown>
  readonly usage: Record<string, unknown>
} = {
  plan: planSchema,
  agent: load('agent.json'),
  events: load('events.json'),
  entries: load('entries.json'),
  keys: load('keys.json'),
  connections: load('connections.json'),
  models: load('models.json'),
  approvers: load('approvers.json'),
  store: load('store.json'),
  signIn: load('signin.json'),
  controls: load('controls.json'),
  ...toolSchemas,
  ...storeSchemas,
  ...settingsSchemas,
} as const

export const schemaIds = {
  plan: 'https://baori.ai/schema/plan.json',
  agent: 'https://baori.ai/schema/agent.json',
  events: 'https://baori.ai/schema/events.json',
  entries: 'https://baori.ai/schema/entries.json',
  keys: 'https://baori.ai/schema/keys.json',
  connections: 'https://baori.ai/schema/connections.json',
  models: 'https://baori.ai/schema/models.json',
  approvers: 'https://baori.ai/schema/approvers.json',
  store: 'https://baori.ai/schema/store.json',
  signIn: 'https://baori.ai/schema/signin.json',
  controls: 'https://baori.ai/schema/controls.json',
  tools: 'https://baori.ai/schema/tools.json',
  pinned: 'https://baori.ai/schema/pinned.json',
  recorded: 'https://baori.ai/schema/recorded.json',
  connector: 'https://baori.ai/schema/connector.json',
  verified: 'https://baori.ai/schema/verified.json',
  memoryDriver: 'https://baori.ai/schema/memory-driver.json',
  passage: 'https://baori.ai/schema/passage.json',
  knowledgeDriver: 'https://baori.ai/schema/knowledge-driver.json',
  learning: 'https://baori.ai/schema/learning.json',
  learningSettings: 'https://baori.ai/schema/learning-settings.json',
  brain: 'https://baori.ai/schema/brain.json',
  picture: 'https://baori.ai/schema/picture.json',
  usage: 'https://baori.ai/schema/usage.json',
} as const

/** The contract version and sha256 of each pinned schema, as schema-versions.json records them. */
export const schemaVersions: VersionRecords = JSON.parse(
  readFileSync(new URL('../schema-versions.json', import.meta.url), 'utf8'),
) as VersionRecords

/** The connector-protocol schemas, each closed and at contract version 1, by file name without .json. */
export const protocolNames: readonly string[] = [
  'desired-state',
  'permission-snapshot',
  'sync-call',
  'sync-reply',
  'observed-state',
  'identity-statement',
  'confirmation',
  'calls-list',
]

/** The raw connector-protocol schemas, by name. */
export const protocolSchemas: Readonly<Record<string, Record<string, unknown>>> =
  Object.fromEntries(protocolNames.map((name) => [name, load(`protocol/${name}.json`)]))
