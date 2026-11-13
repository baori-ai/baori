import { toolSchemas } from './connectors.js'
import { storeSchemas } from './stores.js'
import { loadSchema as load, planSchema } from './validate.js'

/** The raw JSON Schemas, for editors, docs and other languages. */
export const schemas = {
  plan: planSchema,
  agent: load('agent.json'),
  events: load('events.json'),
  entries: load('entries.json'),
  keys: load('keys.json'),
  connections: load('connections.json'),
  models: load('models.json'),
  approvers: load('approvers.json'),
  store: load('store.json'),
  ...toolSchemas,
  ...storeSchemas,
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
  tools: 'https://baori.ai/schema/tools.json',
  pinned: 'https://baori.ai/schema/pinned.json',
  recorded: 'https://baori.ai/schema/recorded.json',
  connector: 'https://baori.ai/schema/connector.json',
  memoryDriver: 'https://baori.ai/schema/memory-driver.json',
  passage: 'https://baori.ai/schema/passage.json',
  knowledgeDriver: 'https://baori.ai/schema/knowledge-driver.json',
} as const
