import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { envelopeOfBundle } from '@baori/contract/signing'

import { createCaseFiles } from '../../src/case/case-store.js'
import type { EraseSeams } from '../../src/cli/erase/erase-command.js'
import { writeServerRecord } from '../../src/road/record.js'
import { caseFingerprint, casePathsOf } from '../../src/seams/case.js'
import type { Signer, SignerChoice, SignerScope } from '../../src/seams/signer.js'
import { keep, type Kept } from '../cli-support.js'
import { caseId, emailScanner, madeUpCase } from '../egret/case-support.js'
import { scratchProject, type Scratch } from '../release/release-projects.js'
import { fixedClock, testKey } from '../release/release-support.js'
import { fakeNetwork, origin, policyDigest, type Logged, type Reply } from '../road/road-support.js'

export { caseId, origin }

/** The five stores I32 names, each seeded with records about the person on the stub server. */
export const seededParts = [
  'case_files',
  'run_logs',
  'held_messages',
  'people_documents',
  'shadow_answers',
]

/** A signed erase request as the stub server read it. */
export interface Received {
  readonly payloadType: string
  readonly keyid: string
  readonly payload: Record<string, unknown>
}

/** A stub server that keeps records per part, erases them once per request reference and keeps each receipt. */
export interface StubServer {
  readonly fetch: typeof fetch
  readonly log: Logged[]
  readonly received: Received[]
  readonly records: Map<string, number>
}

const subjectFingerprint = `sha256:${'5a'.repeat(32)}`
const printOf = (payload: Record<string, unknown>): string => {
  const fingerprint = payload.case_fingerprint
  return typeof fingerprint === 'string' ? fingerprint : `sha256:${'c4'.repeat(32)}`
}

function readBundle(body: Logged['body']): Received {
  const envelope = envelopeOfBundle(Buffer.from(body as Uint8Array)) as {
    payload: string
    payloadType: string
    signatures: { keyid: string }[]
  }
  return {
    payloadType: envelope.payloadType,
    keyid: envelope.signatures[0]?.keyid ?? '',
    payload: JSON.parse(Buffer.from(envelope.payload, 'base64').toString('utf8')) as Record<
      string,
      unknown
    >,
  }
}

/** How the stub server behaves: records per part, a part that fails, and an answer given before its own. */
export interface StubOptions {
  readonly seeded?: number
  readonly failing?: boolean
  readonly before?: (request: Logged) => Reply | Error | undefined
}

const partsAfter = (records: Map<string, number>, failing: boolean) =>
  seededParts.map((part) => {
    const erased = records.get(part) ?? 0
    records.set(part, 0)
    return failing && part === 'run_logs'
      ? { part, erased, failed: 2, next_step: 'Restart the guard, then run baori erase again.' }
      : { part, erased, failed: 0 }
  })

const stillHeld = (failing: boolean) =>
  failing
    ? []
    : [
        { where: 'signed_release', until: '2026-12-20T00:00:00Z' },
        { where: 'signed_release', until: '2027-01-02T00:00:00Z' },
        { where: 'backup', until: '2027-01-12T00:00:00Z' },
      ]

/** The stub server of the erase route: it erases each seeded part and answers with the receipt and erased cases. */
export function stubServer(options: StubOptions = {}): StubServer {
  const { seeded = 2, failing = false, before } = options
  const records = new Map(seededParts.map((part) => [part, seeded]))
  const receipts = new Map<string, Reply>()
  const received: Received[] = []
  const network = fakeNetwork((request) => {
    const replaced = before?.(request)
    if (replaced !== undefined) return replaced
    const got = readBundle(request.body)
    received.push(got)
    const ref = `er:${String(got.payload.nonce)}`
    const held = receipts.get(ref)
    if (held !== undefined) return { ...held, status: 200 }
    const receipt = {
      schema_version: '1.0.0',
      doc_type: 'baori.erase-receipt',
      request_ref: ref,
      scope: got.payload.scope === 'subject' ? 'subject' : 'case',
      subject_fingerprint: subjectFingerprint,
      erased_at: '2026-11-26T10:00:01Z',
      parts: partsAfter(records, failing),
      still_held: stillHeld(failing),
    }
    const reply = { status: 201, body: { receipt, erased_cases: [printOf(got.payload)] } }
    receipts.set(ref, reply)
    return reply
  })
  return { fetch: network.fetch, log: network.log, received, records }
}

/** A signer choice standing in for the laptop's: it records each scope and signs with one scratch key. */
export function signerOf(key: Signer, scopes: SignerScope[], presence = true): SignerChoice {
  return (scope) => {
    scopes.push(scope)
    return Promise.resolve({ ...key, presence, sign: (bytes: Uint8Array) => key.sign(bytes) })
  }
}

/** A connected scratch project holding one real case, its made-up copy, case test and freeze entry. */
export interface ErasedProject {
  readonly scratch: Scratch
  readonly io: Kept
  readonly fingerprint: string
  readonly scopes: SignerScope[]
  readonly seams: (server: StubServer, presence?: boolean) => EraseSeams
}

/** Writes one case into a project folder: the real case, its made-up copy, its case test and freeze entry. */
export async function seedCase(root: string): Promise<string> {
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'real')
  await files.save(madeUpCase(), 'made-up')
  const caseTest = casePathsOf(caseId).caseTest
  mkdirSync(join(root, caseTest, '..'), { recursive: true })
  writeFileSync(join(root, caseTest), `{"case_id": "${caseId}"}`)
  return caseFingerprint(readFileSync(join(root, casePathsOf(caseId).real), 'utf8'))
}

/** A connected scratch project with one seeded case, and the erase seams over a stub server. */
export async function connectedProject(connected = true): Promise<ErasedProject> {
  const scratch = scratchProject(testKey('ec'))
  const fingerprint = await seedCase(scratch.root)
  if (connected)
    await writeServerRecord(scratch.root, {
      origin,
      policyDigest,
      recordedAt: '2026-11-26T09:00:00.000Z',
    })
  const scopes: SignerScope[] = []
  return {
    scratch,
    io: keep(scratch.root),
    fingerprint,
    scopes,
    seams: (server, presence = true) => ({
      remote: {
        signer: signerOf(scratch.key.signer, scopes, presence),
        clock: fixedClock,
        fetch: server.fetch,
      },
    }),
  }
}
