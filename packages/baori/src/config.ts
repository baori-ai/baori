import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseEnv } from 'node:util'

/** The folder Node's test runner collects coverage in, when a test run asks for it. */
export const coverageFolder: string | undefined = process.env.NODE_V8_COVERAGE

/** Reads one variable of this process's environment, as baori ship and baori deploy read their secrets by name. */
/** This process's whole environment, for a command that tests it for a marker. */
export const processEnvironment = (): NodeJS.ProcessEnv => process.env

export const readEnvironment = (name: string): string | undefined => process.env[name]

/** The environment of a go build: this one, with go's temporary work inside the given folder. */
export const goTempEnvironment = (folder: string): NodeJS.ProcessEnv => ({
  ...process.env,
  GOTMPDIR: folder,
})

/** Drops every environment variable but the named one, what the platform adds at start included. */
export function keepOnlyInEnvironment(kept: string): void {
  for (const name of Object.keys(process.env)) {
    if (name !== kept) Reflect.deleteProperty(process.env, name)
  }
}

/** Takes the named variables out of this process's environment, so nothing it starts later inherits them. */
export function dropFromEnvironment(names: readonly string[]): void {
  for (const name of names) Reflect.deleteProperty(process.env, name)
}

/** This process's environment with the given variables added, for one child alone. */
export const environmentWith = (added: Readonly<Record<string, string>>): NodeJS.ProcessEnv => ({
  ...process.env,
  ...added,
})

/** Sets the given variables in this process's environment, and gives the way to put back what was there. */
export function setInEnvironment(values: ReadonlyMap<string, string>): () => void {
  const before = [...values.keys()].map((key) => [key, process.env[key]] as const)
  for (const [key, value] of values) process.env[key] = value
  return () => {
    for (const [key, value] of before) {
      if (value === undefined) Reflect.deleteProperty(process.env, key)
      else process.env[key] = value
    }
  }
}

/** Runs the given work with this process's environment replaced by the given one, then puts it back. */
export async function withEnvironment<T>(
  env: NodeJS.ProcessEnv,
  work: () => Promise<T>,
): Promise<T> {
  const before = process.env
  process.env = env
  try {
    return await work()
  } finally {
    process.env = before
  }
}

/** An environment as a command reads it: names to values, a value possibly unset. */
export type Environment = Readonly<Record<string, string | undefined>>

/** The environment a command reads config keys from: this process's own. */
export const commandEnvironment = (): Environment => process.env

function dotenvOf(root: string): Environment {
  try {
    return parseEnv(readFileSync(join(root, '.env'), 'utf8'))
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return {}
    throw error
  }
}

/**
 * The env keys that hold a value for a project. The given environment wins over .env, and an empty
 * value is no value. Only key names leave here, never a value.
 */
export function environmentKeys(root: string, environment: Environment): ReadonlySet<string> {
  const file = dotenvOf(root)
  const keys = new Set([...Object.keys(file), ...Object.keys(environment)])
  return new Set([...keys].filter((key) => (environment[key] ?? file[key] ?? '') !== ''))
}
