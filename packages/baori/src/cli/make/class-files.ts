import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { makeStoreBadName, makeStoreExists } from '../../errors/memory/make.js'
import { kebabCase } from '../../names.js'
import type { Io } from '../io.js'

/** What a make command writes: a memory or a knowledge set. */
export type StoreKind = 'memory' | 'knowledge'

/** A class baori make:memory or make:knowledge writes, and where. */
export interface StoreScaffold {
  readonly kind: StoreKind
  readonly name: string
  readonly file: string
  readonly subject: string
}

const CLASS = /^[A-Z][A-Za-z0-9]{1,60}$/u
const KEBAB = /^[a-z][a-z0-9-]{0,48}$/u

/** The usage of baori make:memory and baori make:knowledge, for their refusals and their help. */
export const usageOf = (kind: StoreKind): string =>
  `baori make:${kind} <Name> [--module <module>] [--agent <agent>]` +
  (kind === 'memory' ? ' [--subject <kind>]' : '')

const isNoun = (name: string): boolean =>
  CLASS.test(name) && !/(Memory|Knowledge)$/u.test(name) && name !== 'Conversation'

function folderOf(kind: StoreKind, module?: string, agent?: string): string {
  if (module === undefined) return join('app', kind)
  return agent === undefined ? join('app', module, kind) : join('app', module, 'agents', agent)
}

function flagsOf(kind: StoreKind, args: readonly string[]) {
  const text = { type: 'string' } as const
  const options = { module: text, agent: text, ...(kind === 'memory' ? { subject: text } : {}) }
  try {
    return parseArgs({ args: [...args], options, allowPositionals: true })
  } catch {
    throw badFlag(`baori make:${kind} takes a name and the flags shown`, usageOf(kind))
  }
}

/** What baori make:memory or make:knowledge was asked for: the class name and the folder of its layer. */
export function storeScaffoldOf(kind: StoreKind, args: readonly string[]): StoreScaffold {
  const { positionals, values } = flagsOf(kind, args)
  const [name = '', ...more] = positionals
  const usage = usageOf(kind)
  if (more.length > 0) throw badFlag(`baori make:${kind} takes one name`, usage)
  if (!isNoun(name)) throw makeStoreBadName(`make:${kind}`, name)
  const { module, agent } = values
  const subject = (values as { subject?: string }).subject ?? 'customer'
  const named = [module, agent, subject].filter((part) => part !== undefined)
  if (named.some((part) => !KEBAB.test(part)))
    throw badFlag('--module, --agent and --subject each take a name in kebab-case', usage)
  if (agent !== undefined && module === undefined)
    throw badFlag('--agent needs the --module the agent is in', usage)
  return { kind, name, subject, file: join(folderOf(kind, module, agent), `${name}.ts`) }
}

/** Writes the class into the folder of its layer and prints what to do next. A file there is never touched. */
export function makeStoreCommand(
  { scaffold, text, next }: { scaffold: StoreScaffold; text: string; next: readonly string[] },
  io: Io,
): number {
  const target = join(io.cwd, scaffold.file)
  if (existsSync(target)) throw makeStoreExists(scaffold.file, `make:${scaffold.kind}`)
  mkdirSync(dirname(target), { recursive: true })
  writeFileSync(target, text, { flag: 'wx' })
  io.out(`Wrote ${scaffold.name} to ${scaffold.file}. Say its purpose in your own words.`)
  for (const line of next) io.out(line)
  return 0
}

/** The grant name of a scaffolded class, as agent.yaml lists it. */
export const grantOf = (scaffold: StoreScaffold): string => kebabCase(scaffold.name)
