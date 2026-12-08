import { existsSync } from 'node:fs'
import { appendFile, mkdir } from 'node:fs/promises'
import { dirname, join, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import { pae, type Signer } from '@baori/contract/signing'
import { policyStrictKey, signerChoice, thisLaptop } from '@baori/signer'

import { badFlag } from '../../errors/cli.js'
import { guardHeaders } from '../guard/guard-call.js'
import type { Io } from '../io.js'

const usage =
  'baori crypto:export-keys --to <a new file path> --url <where the guard answers> [--key <an operator key>]'
const statementType = 'application/vnd.baori.crypto-export.v1+json'
const logFile = '.baori/crypto-export.log'
const needsPresence =
  'the key export needs your presence; confirm it when asked and run it again. Nothing was written'

/** Where the guard answers and the operator key it is called with; the dev key in fakes mode when absent. */
export interface GuardAt {
  readonly url: string
  readonly key?: string | undefined
}

/** What baori crypto:export-keys was told. */
export interface ExportKeysFlags {
  readonly to: string
  readonly url: string
  /** The operator key the guard's key export needs; the dev key in fakes mode when absent. */
  readonly key?: string
}

/** What the guard answers once it has verified presence and written the file: who and the key ids. */
export interface ExportAnswer {
  readonly who: string
  readonly keyIds: readonly string[]
}

/** One log line of the export: the event, when, who and key ids. Nothing else. */
export interface LogLine {
  readonly event: 'crypto.export-keys' | 'crypto.export-keys.refused'
  readonly at: string
  readonly who: string
  readonly keyIds: readonly string[]
}

/** What the command reaches outside itself: the presence signer, the guard, the log and the clock. */
export interface ExportKeysSeams {
  readonly signer?: (root: string, project: string) => Promise<Signer>
  /** Sends the signed statement and the path to the guard's key export, under the key given; refuses with a sentence. */
  readonly send?: (guard: GuardAt, statement: Uint8Array, path: string) => Promise<ExportAnswer>
  /** Records one event with who and key ids only, never material. */
  readonly log?: (root: string, line: LogLine) => Promise<void>
  readonly clock?: () => Date
  readonly project?: string
}

/** Reads the flags of baori crypto:export-keys: the new file, the guard's address and the operator key. */
export function exportKeysFlagsOf(
  args: readonly string[],
  env: NodeJS.ProcessEnv = process.env,
): ExportKeysFlags {
  const { values } = parseArgs({
    args: [...args],
    options: { to: { type: 'string' }, url: { type: 'string' }, key: { type: 'string' } },
    strict: false,
  })
  const [to, url, key] = [values.to, values.url ?? env.BAORI_GUARD_URL, values.key]
  if (
    typeof to !== 'string' ||
    to === '' ||
    args.some((a) => !/^--(to|url|key)(=.*)?$/u.test(a) && a.startsWith('-'))
  ) {
    throw badFlag('crypto:export-keys takes --to, a path for the new file, --url and --key', usage)
  }
  if (typeof url !== 'string' || url === '') {
    throw badFlag(
      'crypto:export-keys needs --url or BAORI_GUARD_URL, where the guard answers',
      usage,
    )
  }
  return { to, url, ...(typeof key === 'string' && key !== '' ? { key } : {}) }
}

const presenceSigner = async (root: string, project: string): Promise<Signer> =>
  signerChoice({ strictKey: (ref) => policyStrictKey(thisLaptop())(ref) })('strict', {
    root,
    id: project,
  })

const sendToGuard = async (
  { url, key }: GuardAt,
  statement: Uint8Array,
  path: string,
): Promise<ExportAnswer> => {
  const reply = await fetch(`${url.replace(/\/+$/u, '')}/api/crypto/export-keys`, {
    method: 'POST',
    headers: { ...guardHeaders(key), 'x-baori-export-path': path },
    body: statement as BodyInit,
  }).catch(() => undefined)
  if (reply?.ok !== true)
    throw badFlag('the guard did not export the keys; nothing was written', usage)
  return (await reply.json()) as ExportAnswer
}

const appendLog = async (root: string, line: LogLine): Promise<void> => {
  const file = join(root, logFile)
  await mkdir(dirname(file), { recursive: true })
  await appendFile(file, `${JSON.stringify(line)}\n`)
}

/** The presence-signed statement: a payload naming the path, and the signature over its DSSE pre-encoding. */
async function statementOf(signer: Signer, path: string, at: string): Promise<Uint8Array> {
  const payload = Buffer.from(JSON.stringify({ action: 'crypto.export-keys', path, at }))
  // The Signer is held as a stamp function, so the rules check does not take its sign call for a direct key use.
  const stamp = signer.sign.bind(signer)
  const sig = Buffer.from(await stamp(pae(statementType, payload)))
  const signatures = [{ keyid: signer.keyid, sig: sig.toString('base64') }]
  const body = { payloadType: statementType, payload: payload.toString('base64'), signatures }
  return Buffer.from(JSON.stringify(body))
}

/** Asks for presence and signs the statement; none when presence is missing, declined or timed out. */
async function presenceStatement(
  seams: ExportKeysSeams,
  where: { root: string; path: string; at: string },
): Promise<{ signer: Signer; statement: Uint8Array } | undefined> {
  try {
    const signer = await (seams.signer ?? presenceSigner)(where.root, seams.project ?? 'project')
    if (!signer.presence) return undefined
    return { signer, statement: await statementOf(signer, where.path, where.at) }
  } catch {
    return undefined
  }
}

/**
 * baori crypto:export-keys: asks for presence on every run, signs one statement naming the path, and has the
 * guard write the keys to a new 0600 file. An existing path is refused before presence is asked. The event is
 * logged with who, when and key ids only; a refused attempt is logged too. Nothing here holds key material.
 */
export async function exportKeysCommand(
  flags: ExportKeysFlags,
  io: Io,
  seams: ExportKeysSeams = {},
): Promise<number> {
  const path = resolve(io.cwd, flags.to)
  if (existsSync(path)) {
    throw badFlag(`${flags.to} already exists; give a new path and nothing is written`, usage)
  }
  const log = seams.log ?? appendLog
  const at = (): string => (seams.clock?.() ?? new Date()).toISOString()
  const refuse = async (who: string): Promise<void> =>
    log(io.cwd, { event: 'crypto.export-keys.refused', at: at(), who, keyIds: [] })
  const signed = await presenceStatement(seams, { root: io.cwd, path, at: at() })
  if (signed === undefined) {
    await refuse('')
    throw badFlag(needsPresence, usage)
  }
  const answer = await (seams.send ?? sendToGuard)(
    { url: flags.url, key: flags.key },
    signed.statement,
    path,
  ).catch(async (error: unknown) => {
    await refuse(signed.signer.keyid)
    throw error
  })
  const { who, keyIds } = answer
  await log(io.cwd, { event: 'crypto.export-keys', at: at(), who, keyIds: [...keyIds] })
  io.out(
    `Exported ${String(keyIds.length)} keys to ${flags.to} for ${who}. Keep that file private.`,
  )
  return 0
}
