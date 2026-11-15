import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { parseArgs } from 'node:util'
import { setTimeout as sleep } from 'node:timers/promises'

import { badFlag } from '../../errors/cli.js'
import { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'
import { type RunningGuard, type SignInGuard, signInGuard } from './signin-guard.js'

const usage =
  'baori connect <connection> [--as <person>] [--console <address>] [--url <a running guard>] [--key <an operator key>]'

/** How long a sign-in link lives, and how often connect looks whether the person has signed in. */
const linkLife = 10 * 60 * 1000
const every = 2000

/** What baori connect was asked for. */
export interface ConnectFlags extends RunningGuard {
  readonly connection: string
  readonly actor?: string
  readonly console?: string
}

/** The boundaries a test replaces: the guard it asks, and how it waits between looks. */
export interface ConnectSeams {
  readonly guard?: (
    root: string,
    running: RunningGuard,
  ) => Promise<{ ask: SignInGuard; done: () => void }>
  readonly wait?: (ms: number) => Promise<unknown>
}

export function connectFlagsOf(args: readonly string[]): ConnectFlags {
  const text = { type: 'string' } as const
  const options = { as: text, console: text, url: text, key: text } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const [connection, ...more] = parsed.positionals
  if (connection === undefined || more.length > 0) throw badFlag('Name one connection', usage)
  const { as: actor, console, url, key } = parsed.values
  return {
    connection,
    ...(typeof actor === 'string' && { actor }),
    ...(typeof console === 'string' && { console }),
    ...(typeof url === 'string' && { url }),
    ...(typeof key === 'string' && { key }),
  }
}

async function builtGuard(
  root: string,
  running: RunningGuard,
): Promise<{ ask: SignInGuard; done: () => void }> {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-connect-'))
  const binary = await buildGuard({ scratch })
  return {
    ask: signInGuard(binary, root, running),
    done: () => {
      rmSync(scratch, { recursive: true, force: true })
    },
  }
}

const signedIn = (state: unknown): boolean => {
  const said = (state as { state?: string } | null)?.state
  return said === 'signed-in' || said === 'expiring'
}

/**
 * baori connect: prints the guard's single-use sign-in address first, through the running guard when it holds the
 * store, then waits for the person to sign in on it
 * and prints a success line naming the connection, or the redirect page's wording when the link expires.
 */
export async function connectCommand(
  flags: ConnectFlags,
  io: Io,
  seams: ConnectSeams = {},
): Promise<number> {
  const running = {
    ...(flags.url !== undefined && { url: flags.url }),
    ...(flags.key !== undefined && { key: flags.key }),
  }
  const { ask, done } = await (seams.guard ?? builtGuard)(io.cwd, running)
  const wait = seams.wait ?? sleep
  try {
    const whose = flags.actor === undefined ? [] : ['--actor', flags.actor]
    const where = flags.console === undefined ? [] : ['--console', flags.console]
    const target = ['--connection', flags.connection, ...whose]
    const link = ask('link', [...target, ...where]) as { address: string; redirect: string }
    io.out(`Open this address to sign in to ${flags.connection}: ${link.address}`)
    io.out(`The redirect address to register with the tool is ${link.redirect}`)
    for (let waited = 0; waited < linkLife; waited += every) {
      await wait(every)
      if (signedIn(ask('state', target))) {
        io.out(`Signed in to ${flags.connection}.`)
        return 0
      }
    }
    io.err(
      `Sign-in to ${flags.connection} did not complete: this sign-in link has expired or was already used, so nothing changed. Run ${usage} to start again.`,
    )
    return 1
  } finally {
    done()
  }
}
