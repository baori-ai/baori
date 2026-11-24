import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

// Shared by the aws-sandbox tests: the planners are plain .mjs modules, loaded at run time.

export const root = join(import.meta.dirname, '../..')

export interface Step {
  readonly resource: string
  readonly argv?: readonly string[]
  readonly kind?: string
  readonly capture?: string
  readonly stdin?: string
  readonly stdoutTo?: string
  readonly missingOk?: boolean
  readonly path?: string
  readonly bucket?: string
  readonly user?: string
  readonly values?: Readonly<Record<string, string>>
}

export interface Inputs {
  readonly command: string
  readonly account: string
  readonly region: string
  readonly githubRepo?: string
  readonly keyDir: string
  readonly envFile: string
  readonly minAgeMs: number
  readonly retentionDays: number
}

export interface State {
  readonly exists: Set<string>
}

export interface Statement {
  readonly Sid?: string
  readonly Action: string | string[]
  readonly Resource: string | string[]
  readonly Principal?: Record<string, string>
  readonly Condition?: Record<string, Record<string, string | string[]>>
}

/** Loads one module under scripts/. */
export const load = async <T>(path: string): Promise<T> =>
  (await import(pathToFileURL(join(root, 'scripts', path)).href)) as T

export const ACCOUNT = '123456789012'
export const HOME = '/home/operator'

export const inputsFor = async (args: string[]): Promise<Inputs> => {
  const { inputsOf } = await load<{
    inputsOf: (args: string[], root: string, home: string) => Inputs
  }>('aws-sandbox/inputs.mjs')
  return inputsOf(args, root, HOME)
}

/** The value after a flag in a call. */
export const flag = (step: Step, name: string): string | undefined => {
  const argv = step.argv ?? []
  const at = argv.indexOf(name)
  return at < 0 ? undefined : argv[at + 1]
}

/** The statements of a policy document. */
export const statements = (text: string | undefined): Statement[] =>
  (JSON.parse(text ?? '{}') as { Statement?: Statement[] }).Statement ?? []

export const listOf = (value: string | string[]): string[] =>
  Array.isArray(value) ? value : [value]
