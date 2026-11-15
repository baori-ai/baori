import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { connectionsFile } from '../build/config-files.js'
import { signInGuard } from '../connections/signin-guard.js'
import { buildGuard } from '../guard-process.js'

/** One person-sign-in connection as the guard reports it: never a token, and never a person for an end-user one. */
interface SignInState {
  readonly connection: string
  readonly state: 'signed-in' | 'expiring' | 'needs-sign-in' | 'people'
  readonly expires?: string
  readonly address?: string
  readonly redirectMismatch?: boolean
  readonly people?: number
}

/** What `guard store sign-in states` prints: the redirect address to register and each connection's state. */
export interface SignInsLine {
  readonly redirect: string
  readonly connections: readonly SignInState[]
}

/** Reads the sign-in states of a project. */
export type SignInsReader = (root: string) => Promise<SignInsLine | undefined>

function rowOf(state: SignInState, redirect: string): string[] {
  const { connection } = state
  const rows = {
    'signed-in': `● ${connection}: signed in, its access token renews by ${state.expires ?? ''}`,
    expiring: `● ${connection}: expiring at ${state.expires ?? ''}, renewed at its next call`,
    'needs-sign-in': `○ ${connection}: needs sign-in, open ${state.address ?? ''} or run baori connect ${connection}`,
    people: `● ${connection}: ${String(state.people ?? 0)} people signed in`,
  }
  const moved =
    state.redirectMismatch === true
      ? [
          `  Fix: ${connection} signed in under another redirect address; register ${redirect} with the tool and run baori connect ${connection}`,
        ]
      : []
  return [rows[state.state], ...moved]
}

/** The sign-in rows doctor shows: the redirect address to register, then one line per connection. */
export function signInRows(line: SignInsLine): string[] {
  if (line.connections.length === 0) return []
  return [
    'Sign-ins:',
    `  Redirect address to register with each tool: ${line.redirect}`,
    ...line.connections.flatMap((state) => rowOf(state, line.redirect)),
  ]
}

/** Whether the compiled connections hold a person sign-in, so a project with none never opens its store for it. */
function signsInByPerson(root: string): boolean {
  try {
    return /"kind":\s*"person"/u.test(readFileSync(join(root, connectionsFile), 'utf8'))
  } catch {
    return false
  }
}

/**
 * Asks the guard for the sign-in states; nothing when none is declared or it cannot answer, as with no key set. It
 * passes no address or operator key, so a running live guard refuses it and doctor shows no sign-in rows.
 */
export async function guardSignIns(
  root: string,
  build: typeof buildGuard = buildGuard,
): Promise<SignInsLine | undefined> {
  if (!signsInByPerson(root)) return undefined
  const scratch = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    return signInGuard(await build({ scratch }), root)('states', []) as SignInsLine
  } catch {
    return undefined
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
