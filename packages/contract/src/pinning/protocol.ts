import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { ValidateFunction } from 'ajv/dist/2020.js'

import { newAjv } from '../validate.js'
import type { SchemaMode } from './fixtures.js'

/**
 * The connector protocol schemas in their two modes: the strict writer under schema/protocol/ and the generated
 * reader under reader/protocol/.
 */

type Node = Record<string, unknown>

const root = fileURLToPath(new URL('../../', import.meta.url))
const read = (path: string): Node => JSON.parse(readFileSync(join(root, path), 'utf8')) as Node
const dirOf: Record<SchemaMode, string> = { writer: 'schema', reader: 'reader' }
const compiled = new Map<string, ValidateFunction>()

/** The connector protocol schemas: every one is a reader too, under reader/protocol/. */
const protocolFiles = [
  'confirmation',
  'desired-state',
  'egret-statement',
  'identity-statement',
  'key-rotation',
  'observed-state',
  'permission-snapshot',
  'sync-call',
  'sync-reply',
  'trusted-root',
] as const

/** One connector protocol schema by name. */
export type ProtocolName = (typeof protocolFiles)[number]

/**
 * Compiles one connector protocol schema in one mode. A connector or Egret reads with the reader mode, so a document
 * from a newer minor version (an added field, an added enum value) still reads.
 */
export function protocolChecker(name: ProtocolName, mode: SchemaMode): ValidateFunction {
  const key = `protocol/${name}/${mode}`
  const known = compiled.get(key)
  if (known !== undefined) return known
  const ajv = newAjv()
  ajv.addSchema(read(`${dirOf[mode]}/common.json`))
  for (const file of protocolFiles) ajv.addSchema(read(`${dirOf[mode]}/protocol/${file}.json`))
  const host = mode === 'writer' ? 'https://baori.ai/schema/' : 'https://baori.ai/schema/reader/'
  const check = ajv.getSchema(`${host}protocol/${name}.json`)
  if (check === undefined) throw new Error(`There is no protocol schema named ${name}.`)
  compiled.set(key, check)
  return check
}
