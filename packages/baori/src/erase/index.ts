/**
 * Erase on the connected server (I21, I32): one signed request for a case or for a subject, sent on the runtime
 * road, and the receipt printed. The case files on this laptop are erased by src/cli/erase/erase-case.ts; the
 * committed erased record lets other laptops sweep their copies at their next plugin start.
 */
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { roadError } from '../errors/road/road.js'
import { readServerRecord } from '../road/record.js'
import { casePathsOf, caseFingerprint, readFrozen } from '../seams/case.js'
import type { ServerRecord } from '../seams/road.js'
import type { SignerChoice } from '../seams/signer.js'
import { receiptLines } from './receipt-lines.js'
import { signErase, type EraseTarget } from './request.js'
import { sendErase, type EraseAnswer } from './send.js'
import { recordErased, sweepErased } from './sweep.js'

export { caseIdDigest, readErased, recordErased, sweepErased } from './sweep.js'
export { erasedPath } from '../cli/erase/erase-case.js'
export { receiptLines } from './receipt-lines.js'

/** What a remote erase runs through. */
export interface RemoteErase {
  readonly root: string
  readonly environment: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly fetch: typeof fetch
  readonly random?: (size: number) => Uint8Array
  readonly say: (line: string) => void
}

/** The fingerprint of a case: from the freeze record, else from its case file; none when neither holds it. */
export async function fingerprintOfCase(root: string, id: string): Promise<string | undefined> {
  const frozen = (await readFrozen(root)).cases[id]
  if (frozen !== undefined) return frozen.fingerprint
  try {
    return caseFingerprint(await readFile(join(root, casePathsOf(id).real), 'utf8'))
  } catch {
    return undefined
  }
}

async function signAndSend(
  run: RemoteErase,
  server: ServerRecord,
  target: EraseTarget,
): Promise<EraseAnswer> {
  const signed = await signErase({ ...run, policyDigest: server.policyDigest }, target)
  const road = { server, environment: run.environment, fetch: run.fetch }
  const answer = await sendErase(road, signed)
  for (const line of receiptLines(answer.report, answer.again)) run.say(line)
  await recordErased(run.root, { case_fingerprints: answer.erasedCases })
  return answer
}

/**
 * Sends the signed erase of one case, named by its fingerprint, to the connected server. The command calls it
 * before anything on this laptop is removed, so a refused or failed send leaves the case whole to try again. Gives
 * nothing when no server is connected.
 */
export async function eraseCaseOnServer(
  run: RemoteErase,
  id: string,
  fingerprint: string | undefined,
): Promise<EraseAnswer | undefined> {
  const server = await readServerRecord(run.root)
  if (server === undefined) {
    run.say('No server is connected, so only this laptop is erased.')
    return undefined
  }
  if (fingerprint === undefined)
    throw roadError(
      'road-refused',
      `Case ${id} has no fingerprint in .baori/frozen.json and no case file, so the server cannot be asked to erase it. Nothing was erased. Restore the case file, or erase it on the server by hand.`,
    )
  return signAndSend(run, server, { scope: 'case', caseFingerprint: fingerprint })
}

/** Sends the signed erase of one subject to the connected server, prints its receipt and sweeps this laptop. */
export async function eraseSubjectOnServer(
  run: RemoteErase,
  subject: { readonly kind: string; readonly id: string },
): Promise<EraseAnswer> {
  const server = await readServerRecord(run.root)
  if (server === undefined) throw roadError('road-no-server')
  const answer = await signAndSend(run, server, { scope: 'subject', ...subject })
  const swept = await sweepErased(run.root)
  if (swept.length > 0)
    run.say(`Erased ${String(swept.length)} local cases on this laptop that the server erased.`)
  return answer
}
