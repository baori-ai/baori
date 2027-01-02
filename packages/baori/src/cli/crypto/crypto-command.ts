import { parseArgs } from 'node:util'

import type { CryptoReport } from '@baori/contract/crypto'

import { processEnvironment } from '../../config.js'
import { guardHeaders } from '../guard/guard-call.js'
import type { Io } from '../io.js'
import { cryptoLines, plainReport } from './crypto-text.js'

/** Asks the guard for its crypto report, with the operator key given or the dev key in fakes mode. */
export type ReportReader = (url: string, key?: string) => Promise<CryptoReport>

/** What baori crypto was asked for. */
export interface CryptoFlags {
  readonly json: boolean
  readonly url: string
  /** The operator key the guard's crypto routes need; the dev key in fakes mode when absent. */
  readonly key?: string
  /** The boundary to the guard; a plain read-only GET when absent. */
  readonly read?: ReportReader
}

/** The usage of baori crypto, for its refusals and its help. */
export const usage =
  'baori crypto [--json] [--url <where the guard answers>] [--key <an operator key>]'

/** The flags of baori crypto; the guard's address comes from --url or BAORI_GUARD_URL. */
export function cryptoFlagsOf(
  args: readonly string[],
  env: NodeJS.ProcessEnv = processEnvironment(),
): { readonly json: boolean; readonly url: string; readonly key?: string } {
  const options = {
    json: { type: 'boolean' },
    url: { type: 'string' },
    key: { type: 'string' },
  } as const
  const { values, positionals } = parseArgs({
    args: [...args],
    options,
    allowPositionals: true,
    strict: false,
  })
  const unknown = Object.keys(values).find((name) => !(name in options))
  if (unknown !== undefined || positionals.length > 0) {
    throw new Error(`baori crypto takes only --json, --url and --key. Usage: ${usage}`)
  }
  const url = typeof values.url === 'string' ? values.url : env.BAORI_GUARD_URL
  if (url === undefined || url === '') {
    throw new Error(
      `baori crypto needs --url or BAORI_GUARD_URL, where the guard answers. Usage: ${usage}`,
    )
  }
  const key = typeof values.key === 'string' && values.key !== '' ? { key: values.key } : {}
  return { json: values.json === true, url, ...key }
}

/** Reads GET /api/crypto: one read-only call that sends nothing but the key header. */
export const readCryptoReport: ReportReader = async (url, key) => {
  const answer = await fetch(`${url.replace(/\/+$/, '')}/api/crypto`, {
    method: 'GET',
    headers: guardHeaders(key),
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
  const report = await (flags.read ?? readCryptoReport)(flags.url, flags.key)
  if (flags.json) io.out(JSON.stringify(plainReport(report)))
  else for (const line of cryptoLines(report)) io.out(line)
  return 0
}

/** The handler main.ts registers for `crypto`. */
export function cryptoRun(rest: readonly string[], io: Io): Promise<number> {
  return cryptoCommand(cryptoFlagsOf(rest), io)
}
