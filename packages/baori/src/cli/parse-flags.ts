import { parseArgs } from 'node:util'

import { processEnvironment } from '../config.js'
import { badFlag, badNumberFlag, badPort } from '../errors/cli.js'
import type { DoctorFlags } from './doctor/doctor-command.js'
import type { StoryFlags } from './story/story-command.js'

type Choices = NonNullable<Parameters<typeof parseArgs>[0]>['options']

/** The usages of build, dev, doctor and explain, for their refusals and their help. */
export const usages: Readonly<Record<'build' | 'dev' | 'doctor' | 'explain', string>> = {
  build:
    'baori build [--agent <name>] [--json] [--target <name>] [--image] ' +
    '[--image-tag <name>] [--max-image-mb <n>] [--sign-key <path>]',
  dev: 'baori dev [--port <number>] [--live]',
  doctor:
    'baori doctor [--json] [--fakes] [--console <address>] ' +
    '[--url <a running guard>] [--key <an operator key>]',
  explain: 'baori explain <agent>',
}

type Command = Exclude<keyof typeof usages, 'explain'>

const buildFlags = {
  agent: { type: 'string' },
  json: { type: 'boolean' },
  target: { type: 'string' },
  image: { type: 'boolean' },
  'image-tag': { type: 'string' },
  'max-image-mb': { type: 'string' },
  'sign-key': { type: 'string' },
} as const
const devFlags = { port: { type: 'string' }, live: { type: 'boolean' } } as const
const doctorFlags = {
  json: { type: 'boolean' },
  fakes: { type: 'boolean' },
  console: { type: 'string' },
  url: { type: 'string' },
  key: { type: 'string' },
} as const

/** What baori doctor --help prints. */
export const doctorHelp: readonly string[] = [
  usages.doctor,
  '--url is the address of the running guard, as baori dev printed it. With no --url, doctor reads BAORI_GUARD_URL, and with neither it asks http://127.0.0.1:4317.',
  '--key is an operator key of that guard. A guard on fakes needs none.',
]

/** What baori build was asked for. */
export interface BuildFlags {
  readonly agent?: string
  readonly json: boolean
  /** Where the build is for; localhost unless named. An open route stops any other. */
  readonly target: string
  /** Build the container image after the plans, not just the plans. */
  readonly image: boolean
  /** The tag the built image is given; a default is derived when none is named. */
  readonly imageTag?: string
  /** The size ceiling in MB the build warns past; the default or config is used when none is named. */
  readonly maxImageMb?: number
  /** The customer's key the built image is signed with; unsigned when none is named. */
  readonly signKey?: string
}

const numberFlag = (value: unknown, flag: string): number | undefined => {
  if (typeof value !== 'string') return undefined
  if (!/^\d+$/.test(value)) throw badNumberFlag(flag, value)
  return Number(value)
}

type ImageFlags = Omit<BuildFlags, 'agent' | 'json' | 'target'>

function imageFlagsOf(values: Record<string, unknown>): ImageFlags {
  const flags: { -readonly [K in keyof ImageFlags]: ImageFlags[K] } = {
    image: values.image === true,
  }
  if (typeof values['image-tag'] === 'string') flags.imageTag = values['image-tag']
  const maxMb = numberFlag(values['max-image-mb'], '--max-image-mb')
  if (maxMb !== undefined) flags.maxImageMb = maxMb
  if (typeof values['sign-key'] === 'string') flags.signKey = values['sign-key']
  return flags
}

type Token = NonNullable<ReturnType<typeof parseArgs>['tokens']>[number]

/** A stray value as a refusal names it; doctor's is not repeated, as it may be the key of a mistyped --key. */
const strayOf = (token: Token & { kind: 'positional' }, command: Command): string =>
  command === 'doctor' ? 'value without its flag' : token.value

function tokenProblem(token: Token, options: Choices, command: Command): string | undefined {
  if (token.kind === 'positional') return `baori ${command} takes no ${strayOf(token, command)}`
  if (token.kind !== 'option') return undefined
  const type = options?.[token.name]?.type
  if (type === undefined) return `baori ${command} has no flag ${token.rawName}`
  if (type === 'string' && token.value === undefined) return `${token.rawName} needs a value`
  if (type === 'boolean' && token.value !== undefined) return `${token.rawName} takes no value`
  return undefined
}

function checked(args: readonly string[], options: Choices, command: Command) {
  const parsed = parseArgs({ args: [...args], options, strict: false, tokens: true })
  for (const token of parsed.tokens) {
    const problem = tokenProblem(token, options, command)
    if (problem !== undefined) throw badFlag(problem, usages[command])
  }
  return parsed.values
}

export function buildFlagsOf(args: readonly string[]): BuildFlags {
  const values = checked(args, buildFlags, 'build')
  const json = values.json === true
  const target = typeof values.target === 'string' ? values.target : 'localhost'
  const image = imageFlagsOf(values)
  return typeof values.agent === 'string'
    ? { agent: values.agent, json, target, ...image }
    : { json, target, ...image }
}

/**
 * The flags of baori doctor. The running guard's address comes from --url, else from BAORI_GUARD_URL, and an empty one
 * is none. A stray value is not repeated, as it may be a key.
 */
export function doctorFlagsOf(
  args: readonly string[],
  env: NodeJS.ProcessEnv = processEnvironment(),
): DoctorFlags {
  const values = checked(args, doctorFlags, 'doctor')
  const url = values.url === undefined || values.url === '' ? env.BAORI_GUARD_URL : values.url
  return {
    json: values.json === true,
    fakes: values.fakes === true,
    ...(typeof values.console === 'string' && { console: values.console }),
    ...(typeof url === 'string' && url !== '' && { url }),
    ...(typeof values.key === 'string' && values.key !== '' && { key: values.key }),
  }
}

/** The guard's port from the command line: a number only, 0 for a free one. */
export function devPortOf(args: readonly string[]): number {
  const given = checked(args, devFlags, 'dev').port
  if (typeof given !== 'string') return 0
  const port = Number(given)
  if (!/^\d+$/.test(given) || port > 65535) throw badPort(given)
  return port
}

/** Whether baori dev was asked to make models live. */
export function devLiveOf(args: readonly string[]): boolean {
  return checked(args, devFlags, 'dev').live === true
}

/** The one agent name baori explain takes, and no flag. */
export function explainAgentOf(args: readonly string[]): string {
  const [agent, ...rest] = args
  if (agent === undefined || agent.startsWith('-') || rest.length > 0) {
    throw badFlag('baori explain takes one agent name', usages.explain)
  }
  return agent
}

/** The usage of baori story, for its refusals and its help. */
export const storyUsage = 'baori story <run> --url <the View link baori dev printed> [--out <file>]'

/** The run and the guard baori story reads, and where it writes. */
export function storyFlagsOf(args: readonly string[]): StoryFlags {
  const options = { url: { type: 'string' }, out: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const [run, ...more] = parsed.positionals
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori story has no flag --${unknown}`, storyUsage)
  if (run === undefined) throw badFlag("baori story needs the run's id", storyUsage)
  if (more.length > 0) throw badFlag(`baori story takes one run, not ${more.join(' ')}`, storyUsage)
  const { url, out } = parsed.values
  if (typeof url !== 'string') throw badFlag('baori story needs --url', storyUsage)
  return typeof out === 'string' ? { run, url, out } : { run, url }
}
