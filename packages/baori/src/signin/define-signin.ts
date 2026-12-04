import type { SignInConfig } from '@baori/contract'
import { checkSignIn, signInFormat } from '@baori/contract'

import { isEnvRead, type EnvRead } from '../connections/env.js'
import { signInBadEntry, signInOutsideFile } from '../errors/config/signin.js'

/** One issuer the guard trusts: every address and audience read with env(), never written. */
export interface IssuerSpec {
  readonly issuer: EnvRead
  readonly jwks: EnvRead
  readonly audience?: EnvRead
  readonly person?: string
  readonly kinds: readonly ('user' | 'client')[]
  readonly entries: readonly string[]
  readonly reconfirm?: number
  /** oidc, the default, or egret: Egret as the named issuer of the console sign-in. */
  readonly kind?: 'oidc' | 'egret'
}

/** The console's own sign-in, by OpenID Connect with PKCE against one listed user issuer. */
export interface ConsoleSpec {
  readonly issuer: string
  readonly clientId: EnvRead
  readonly clientSecret?: EnvRead
  readonly authorize: EnvRead
  readonly token: EnvRead
  readonly environment?: EnvRead
  readonly company?: EnvRead
  readonly paneOrigin?: EnvRead
}

/** What config/signin.ts declares. */
export interface SignInSpec {
  readonly issuers: Readonly<Record<string, IssuerSpec>>
  readonly console?: ConsoleSpec
}

const signInFile = 'config/signin.ts'
const ISSUER_ENV = new Set(['issuer', 'jwks', 'audience'])
const CONSOLE_ENV = new Set([
  'clientId',
  'clientSecret',
  'authorize',
  'token',
  'environment',
  'company',
  'paneOrigin',
])
const recorded: unknown[] = []

/**
 * Names the issuers the guard trusts to say who is calling, in config/signin.ts: per issuer its
 * address, key set and audience by env(), the claim naming the person, the kinds it signs and the
 * entry groups it serves, and optionally the console's own sign-in.
 */
export function defineSignIn<const T extends SignInSpec>(spec: T): T {
  recorded.push(spec)
  return spec
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

function keysOf(part: unknown, where: string, read: ReadonlySet<string>): Record<string, unknown> {
  if (!isRecord(part)) throw signInBadEntry(`gives ${where} as something other than an object`)
  return Object.fromEntries(
    Object.entries(part).map(([field, value]) => {
      if (!read.has(field)) return [field, value]
      if (!isEnvRead(value)) throw signInBadEntry(`writes ${where} ${field} as a value`)
      return [field, value.key]
    }),
  )
}

/** Compiles what config/signin.ts declared to .baori/signin.json, env reads kept as their key names. */
export function compileSignIn(declared: unknown): SignInConfig {
  if (!isRecord(declared) || !isRecord(declared.issuers)) throw signInBadEntry('names no issuers')
  const issuers = Object.fromEntries(
    Object.entries(declared.issuers).map(([name, spec]) => [
      name,
      keysOf(spec, `issuer ${name}`, ISSUER_ENV),
    ]),
  )
  const console =
    declared.console === undefined
      ? {}
      : { console: namedConsole(keysOf(declared.console, 'the console', CONSOLE_ENV)) }
  return checked({ format: signInFormat, issuers, ...console })
}

/** Stops a console sign-in that does not name its environment and its company: the guard refuses every sign-in without them. */
function namedConsole(console: Record<string, unknown>): Record<string, unknown> {
  for (const field of ['environment', 'company'] as const) {
    if (console[field] === undefined)
      throw signInBadEntry(
        `signs the console in without its ${field}. Give the console ${field}: env('NAME'), so every sign-in names its environment and its company`,
      )
  }
  return console
}

function checked(compiled: Record<string, unknown>): SignInConfig {
  const result = checkSignIn(compiled)
  if (!result.ok) {
    const [first] = result.problems
    throw signInBadEntry(`holds ${first?.path ?? '/'} ${first?.message ?? 'that is not valid'}`)
  }
  const named = result.value.console?.issuer
  if (named !== undefined && !(named in result.value.issuers)) {
    throw signInBadEntry(`signs the console in with ${named}, which it does not list`)
  }
  return result.value
}

/** The sign-in a config file declared, compiled, refused outside config/signin.ts. */
export function takeSignIn(file: string): SignInConfig | undefined {
  const calls = recorded.splice(0)
  if (calls.length === 0) return undefined
  if (file !== signInFile) throw signInOutsideFile(file)
  return compileSignIn(calls.at(-1))
}
