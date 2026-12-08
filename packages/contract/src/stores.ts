import { loadSchema, run, validator, type Checked } from './validate.js'
import type * as T from './types.js'

export type {
  MemoryWire,
  MemoryDriver,
  MemoryRequest,
  MemoryAnswer,
  MemoryCall,
  MemoryKey,
  MemoryRecord,
  MemoryBody,
  MemoryEnvelope,
  Passage,
  PassageSource,
  KnowledgeWire,
  KnowledgeDriver,
  KnowledgeRequest,
  KnowledgeAnswer,
  KnowledgeCall,
  KnowledgeDocument,
} from './types.js'

/** The raw JSON Schemas of the driver wires of memory and knowledge. */
export const storeSchemas: {
  readonly memoryDriver: Record<string, unknown>
  readonly passage: Record<string, unknown>
  readonly knowledgeDriver: Record<string, unknown>
} = {
  memoryDriver: loadSchema('memory-driver.json'),
  passage: loadSchema('passage.json'),
  knowledgeDriver: loadSchema('knowledge-driver.json'),
} as const

/** The memory wire version the guard speaks: memory: 1. */
export const memoryFormat = 1

/** The eight calls of the memory wire, in the order the contract lists them. */
export const memoryCalls = [
  'get',
  'putIfVersion',
  'delete',
  'deleteSubject',
  'listSubject',
  'scanExpired',
  'count',
  'scanRelock',
] as const

/** The knowledge wire version the guard speaks: knowledge: 1. */
export const knowledgeFormat = 1

/** The seven calls of the knowledge wire; searchMeaning goes only to a driver that declares it. */
export const knowledgeCalls = [
  'storeDocument',
  'deleteDocument',
  'deleteSubject',
  'searchWords',
  'searchMeaning',
  'listDocuments',
  'count',
] as const

const validators = {
  memory: validator<T.MemoryWire>(storeSchemas.memoryDriver),
  passage: validator<T.Passage>(storeSchemas.passage),
  knowledge: validator<T.KnowledgeWire>(storeSchemas.knowledgeDriver),
}

/** Checks one message of the memory wire: a driver's declaration, a call, or its answer. */
export function checkMemoryCall(value: unknown): Checked<T.MemoryWire> {
  return run(validators.memory, value)
}

/** Checks one message of the knowledge wire: a driver's declaration, a call, or its answer. */
export function checkKnowledgeCall(value: unknown): Checked<T.KnowledgeWire> {
  return run(validators.knowledge, value)
}

/** Checks one passage, as a driver, the guard or the living view holds it. */
export function checkPassage(value: unknown): Checked<T.Passage> {
  return run(validators.passage, value)
}
