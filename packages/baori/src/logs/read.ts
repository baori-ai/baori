/**
 * baori logs, the work: builds the signed run log read, sends it to the connected server and returns the runs of the
 * last seven days. A test environment is signed with the test key and any other with the presence key (the signer
 * choice decides from the scope). The same function serves the MCP run_log tool.
 */
import { randomBytes } from 'node:crypto'

import { dsseBundleOf, signEnvelopeWith } from '@baori/contract/signing'

import { roadError } from '../errors/road/road.js'
import { pinnedProject } from '../release/identity.js'
import { roadClientFor } from '../road/client.js'
import { readServerRecord } from '../road/record.js'
import { runLogReadType, type RunLogQuery, type RunLogRun } from '../seams/logs.js'
import type { RoadClientFor } from '../seams/road.js'
import type { SignerChoice } from '../seams/signer.js'

/** The most runs one read may ask for, and how long a signed read stays good. */
export const maxRunLogLimit = 50
export const runLogReadSeconds = 240
/** How far back a person may read. */
export const runLogDays = 7

/** What is read, and what it runs through. */
export interface RunLogRead extends RunLogQuery {
  readonly root: string
  readonly signer: SignerChoice
  readonly clock: () => Date
  readonly fetch?: typeof fetch
  readonly road?: RoadClientFor
  readonly random?: (size: number) => Uint8Array
  /** Said before the signer may prompt, so a person knows what they confirm. */
  readonly say?: (line: string) => void
}

/** The runs of the last seven days, newest first, and the cursor of the next page when there is one. */
export interface RunLogPage {
  readonly environment: string
  readonly runs: readonly RunLogRun[]
  readonly nextCursor?: string
}

const utc = (when: Date): string => when.toISOString().replace(/\.\d{3}Z$/u, 'Z')

/** A limit outside 1 to the most is refused before anything is signed. */
function checkLimit(limit: number): void {
  if (!Number.isInteger(limit) || limit < 1 || limit > maxRunLogLimit)
    throw roadError(
      'road-refused',
      `The limit is a whole number from 1 to ${String(maxRunLogLimit)}.`,
    )
}

/** The signed body of one read. */
function bodyOf(run: RunLogRead, bound: { now: Date; policyDigest: string; nonce: Uint8Array }) {
  const { now, policyDigest, nonce } = bound
  return {
    environment: run.environment,
    limit: run.limit,
    ...(run.runId === undefined ? {} : { run_id: run.runId }),
    ...(run.since === undefined ? {} : { since: run.since }),
    issued_at: utc(now),
    expires_at: utc(new Date(now.getTime() + runLogReadSeconds * 1000)),
    nonce: Buffer.from(nonce).toString('base64url'),
    policy_digest: policyDigest,
    contract_version: '1',
  }
}

/** Reads one page of an environment's run log from the connected server. A refusal throws with the server's sentence. */
export async function readRunLog(run: RunLogRead): Promise<RunLogPage> {
  checkLimit(run.limit)
  const server = await readServerRecord(run.root)
  if (server === undefined) throw roadError('road-no-server')
  const client = (run.road ?? roadClientFor)(server, run.fetch ?? fetch)
  const random = run.random ?? ((size) => new Uint8Array(randomBytes(size)))
  const say = run.say ?? ((): undefined => undefined)
  const project = pinnedProject(run.root, { clock: run.clock, random, say })
  const scope = run.environment === 'test' ? 'test' : 'strict'
  const signer = await run.signer(scope, { root: run.root, id: project.id })
  const now = run.clock()
  const body = bodyOf(run, { now, policyDigest: server.policyDigest, nonce: random(16) })
  const envelope = await signEnvelopeWith(runLogReadType, Buffer.from(JSON.stringify(body)), [
    signer,
  ])
  const reply = await client.readRunLog(run.environment, dsseBundleOf(envelope, signer.keyid))
  const from = now.getTime() - runLogDays * 86_400_000
  return {
    environment: reply.environment,
    runs: reply.runs.filter((one) => Date.parse(one.started_at) >= from),
    ...(reply.next_cursor === undefined ? {} : { nextCursor: reply.next_cursor }),
  }
}
