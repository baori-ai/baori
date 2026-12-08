import { parseArgs } from 'node:util'

import type { CryptoReport } from '@baori/contract/crypto'

import { devBearer } from '../dev/dev-key.js'
import type { Io } from '../io.js'
import { cryptoLines, plainReport } from './crypto-text.js'

/** Asks the guard for its crypto report. */
export type ReportReader = (url: string) => Promise<CryptoReport>

/** What baori crypto was asked for. */
export interface CryptoFlags {
  readonly json: boolean
  readonly url: string
  /** The boundary to the guard; a plain read-only GET when absent. */
  readonly read?: ReportReader
}

const usage = 'baori crypto [--json] [--url <where the guard answers>]'

/** The flags of baori crypto; the guard's address comes from --url or BAORI_GUARD_URL. */
export function cryptoFlagsOf(
  args: readonly string[],
  env: NodeJS.ProcessEnv = process.env,
): { readonly json: boolean; readonly url: string } {
  const options = { json: { type: 'boolean' }, url: { type: 'string' } } as const
  const { values, positionals } = parseArgs({
    args: [...args],
    options,
    allowPositionals: true,
    strict: false,
  })
  const unknown = Object.keys(values).find((name) => !(name in options))
  if (unknown !== undefined || positionals.length > 0) {
    throw new Error(`baori crypto takes only --json and --url. Usage: ${usage}`)
  }
  const url = typeof values.url === 'string' ? values.url : env.BAORI_GUARD_URL
  if (url === undefined || url === '') {
    throw new Error(
      `baori crypto needs --url or BAORI_GUARD_URL, where the guard answers. Usage: ${usage}`,
    )
  }
  return { json: values.json === true, url }
}

/** Reads GET /api/crypto: one read-only call that sends nothing but the key header. */
export const readCryptoReport: ReportReader = async (url) => {
  const answer = await fetch(`${url.replace(/\/+$/, '')}/api/crypto`, {
    method: 'GET',
    headers: devBearer,
  }).catch(() => undefined)
  if (answer?.ok !== true) {
    throw new Error(
      `The guard at ${url} did not give a crypto report; check it is running and try again.`,
    )
  }
  return (await answer.json()) as CryptoReport
}

/** baori crypto: prints what protects this server right now. It changes nothing. */
export async function cryptoCommand(flags: CryptoFlags, io: Io): Promise<number> {
  const report = await (flags.read ?? readCryptoReport)(flags.url)
  if (flags.json) io.out(JSON.stringify(plainReport(report)))
  else for (const line of cryptoLines(report)) io.out(line)
  return 0
}

/** The handler main.ts registers for `crypto`. */
export function cryptoRun(rest: readonly string[], io: Io): Promise<number> {
  return cryptoCommand(cryptoFlagsOf(rest), io)
}
