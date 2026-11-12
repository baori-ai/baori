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
} from './types.js'

/** The raw JSON Schemas of the driver wires of memory and knowledge. */
export const storeSchemas = {
  memoryDriver: loadSchema('memory-driver.json'),
} as const

/** The memory wire version the guard speaks: memory: 1. */
export const memoryFormat = 1

/** The seven calls of the memory wire, in the order the contract lists them. */
export const memoryCalls = [
  'get',
  'putIfVersion',
  'delete',
  'deleteSubject',
  'listSubject',
  'scanExpired',
  'count',
] as const

const validators = {
  memory: validator<T.MemoryWire>(storeSchemas.memoryDriver),
}

/** Checks one message of the memory wire: a driver's declaration, a call, or its answer. */
export function checkMemoryCall(value: unknown): Checked<T.MemoryWire> {
  return run(validators.memory, value)
}
