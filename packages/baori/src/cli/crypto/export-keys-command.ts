import { appendFile, mkdir } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'

import { pae, type Signer } from '@baori/contract/signing'
import { policyStrictKey, signerChoice, thisLaptop } from '@baori/signer'

import { processEnvironment } from '../../config.js'
import { badFlag } from '../../errors/cli.js'
import { guardHeaders } from '../guard/guard-call.js'
import type { Io } from '../io.js'

/** The usage of baori crypto:export-keys, for its refusals and its help. */
export const usage =
  'baori crypto:export-keys --name <a new file name, such as keys-2026-12-08.json> --url <where the guard answers> [--key <an operator key>]'
/** The file name travels in this header; the guard accepts a plain name only, no separator, no "..", no end dot. */
const exportNameHeader = 'x-baori-export-name'
const nameShape = /^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/u
const badName =
  'crypto:export-keys --name takes a plain file name such as keys-2026-12-08.json: a letter or digit, then up to 127 letters, digits, dots, underscores or hyphens, not ending in a dot'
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
  readonly name: string
  readonly url: string
  /** The operator key the guard's key export needs; the dev key in fakes mode when absent. */
  readonly key?: string
}

/** What the guard answers once it has verified presence and written the file: who, the key ids and the full path. */
interface ExportAnswer {
  readonly who: string
  readonly keyIds: readonly string[]
  readonly path: string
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
  /** Sends the signed statement and the file name to the guard's key export, under the key given; refuses with a sentence. */
  readonly send?: (guard: GuardAt, statement: Uint8Array, name: string) => Promise<ExportAnswer>
  /** Records one event with who and key ids only, never material. */
  readonly log?: (root: string, line: LogLine) => Promise<void>
  readonly clock?: () => Date
  readonly project?: string
}

/** Reads the flags of baori crypto:export-keys: the new file's name, the guard's address and the operator key. */
export function exportKeysFlagsOf(
  args: readonly string[],
  env: NodeJS.ProcessEnv = processEnvironment(),
): ExportKeysFlags {
  const { values } = parseArgs({
    args: [...args],
    options: { name: { type: 'string' }, url: { type: 'string' }, key: { type: 'string' } },
    strict: false,
  })
  const [name, url, key] = [
    plainName(values.name, args),
    values.url ?? env.BAORI_GUARD_URL,
    values.key,
  ]
  if (typeof url !== 'string' || url === '') {
    throw badFlag(
      'crypto:export-keys needs --url or BAORI_GUARD_URL, where the guard answers',
      usage,
    )
  }
  return { name, url, ...(typeof key === 'string' && key !== '' ? { key } : {}) }
}

/** The --name flag, refused unless it is a plain file name in the shape the guard accepts. */
function plainName(name: unknown, args: readonly string[]): string {
  const takes = 'crypto:export-keys takes --name, a file name for the new file, --url and --key'
  const unknown = args.some((a) => !/^--(name|url|key)(=.*)?$/u.test(a) && a.startsWith('-'))
  if (typeof name !== 'string' || name === '' || unknown) throw badFlag(takes, usage)
  if (!nameShape.test(name) || name.endsWith('.')) throw badFlag(badName, usage)
  return name
}

const presenceSigner = async (root: string, project: string): Promise<Signer> =>
  signerChoice({ strictKey: (ref) => policyStrictKey(thisLaptop())(ref) })('strict', {
    root,
    id: project,
  })

const sendToGuard = async (
  { url, key }: GuardAt,
  statement: Uint8Array,
  name: string,
): Promise<ExportAnswer> => {
  const reply = await fetch(`${url.replace(/\/+$/u, '')}/api/crypto/export-keys`, {
    method: 'POST',
    headers: { ...guardHeaders(key), [exportNameHeader]: name },
    body: statement as BodyInit,
  }).catch(() => undefined)
  const body = (await reply?.json().catch(() => undefined)) as { error?: unknown } | undefined
  if (reply?.ok === true) return body as ExportAnswer
  const said = typeof body?.error === 'string' && body.error !== '' ? `: ${body.error}` : ''
  throw badFlag(`the guard did not export the keys${said}; nothing was written`, usage)
}

const appendLog = async (root: string, line: LogLine): Promise<void> => {
  const file = join(root, logFile)
  await mkdir(dirname(file), { recursive: true })
  await appendFile(file, `${JSON.stringify(line)}\n`)
}

/** The presence-signed statement: a payload naming the file name, and the signature over its DSSE pre-encoding. */
async function statementOf(signer: Signer, name: string, at: string): Promise<Uint8Array> {
  const payload = Buffer.from(JSON.stringify({ action: 'crypto.export-keys', name, at }))
  const sig = Buffer.from(await signer.sign(pae(statementType, payload)))
  const signatures = [{ keyid: signer.keyid, sig: sig.toString('base64') }]
  const body = { payloadType: statementType, payload: payload.toString('base64'), signatures }
  return Buffer.from(JSON.stringify(body))
}

/** Asks for presence and signs the statement; none when presence is missing, declined or timed out. */
async function presenceStatement(
  seams: ExportKeysSeams,
  where: { root: string; name: string; at: string },
): Promise<{ signer: Signer; statement: Uint8Array } | undefined> {
  try {
    const signer = await (seams.signer ?? presenceSigner)(where.root, seams.project ?? 'project')
    if (!signer.presence) return undefined
    return { signer, statement: await statementOf(signer, where.name, where.at) }
  } catch {
    return undefined
  }
}

/**
 * baori crypto:export-keys: asks for presence on every run, signs one statement naming the file name, and has the
 * guard write the keys to a new 0600 file of that name in its own exports folder, <state folder>/crypto/exports.
 * The guard refuses an existing name; the command prints the full path the guard wrote. The event is logged with
 * who, when and key ids only; a refused attempt is logged too. Nothing here holds key material.
 */
export async function exportKeysCommand(
  flags: ExportKeysFlags,
  io: Io,
  seams: ExportKeysSeams = {},
): Promise<number> {
  const { name } = flags
  const log = seams.log ?? appendLog
  const at = (): string => (seams.clock?.() ?? new Date()).toISOString()
  const refuse = async (who: string): Promise<void> =>
    log(io.cwd, { event: 'crypto.export-keys.refused', at: at(), who, keyIds: [] })
  const signed = await presenceStatement(seams, { root: io.cwd, name, at: at() })
  if (signed === undefined) {
    await refuse('')
    throw badFlag(needsPresence, usage)
  }
  const answer = await (seams.send ?? sendToGuard)(
    { url: flags.url, key: flags.key },
    signed.statement,
    name,
  ).catch(async (error: unknown) => {
    await refuse(signed.signer.keyid)
    throw error
  })
  const { who, keyIds, path } = answer
  await log(io.cwd, { event: 'crypto.export-keys', at: at(), who, keyIds: [...keyIds] })
  io.out(
    `Exported ${String(keyIds.length)} keys to ${path} on the guard's host for ${who}. Keep that file private.`,
  )
  return 0
}
