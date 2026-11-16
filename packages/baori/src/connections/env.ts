import { badEnvKey, envOutsideConfig } from '../errors/config/connections.js'

const ENV_KEY = /^[A-Z][A-Z0-9_]*$/u
const brand: unique symbol = Symbol.for('baori.env')

/** A setting read from the environment, as the build sees it: the key name, never a value. */
export interface EnvRead {
  readonly [brand]: true
  readonly key: string
  readonly fallback: boolean
}

const state = { open: false, reads: [] as EnvRead[] }

/** Opens env() for the files of config/, in the sealed child that loads them and nowhere else. */
export function openConfig(): void {
  state.open = true
}

/** The env reads made since the last take, in order. */
export function takeReads(): EnvRead[] {
  return state.reads.splice(0)
}

/** Whether a setting value is an env() read. */
export const isEnvRead = (value: unknown): value is EnvRead =>
  typeof value === 'object' && value !== null && brand in value

/**
 * Reads a key from the environment, inside config/ only. The build keeps the key name and whether a
 * fallback was given; the value and the fallback never leave config/.
 */
export function env(key: string, fallback?: string): EnvRead {
  if (!state.open) throw envOutsideConfig(key)
  if (!ENV_KEY.test(key)) throw badEnvKey(key)
  const read: EnvRead = { [brand]: true, key, fallback: fallback !== undefined }
  state.reads.push(read)
  return read
}
