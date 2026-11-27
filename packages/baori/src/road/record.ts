/**
 * The connected server of a project: its address, its id and the digest of the trust policy it was sent, kept in
 * .baori/local/connected-server.json (0600, never committed). The first successful baori policy:send --to writes it.
 */
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import { serverRecordPath, type ServerRecord } from '../seams/road.js'

const digestPattern = /^sha256:[0-9a-f]{64}$/u

/** A server id as the baori-server header names it: the server fingerprint, 64 lowercase hex characters. */
const serverIdPattern = /^[0-9a-f]{64}$/u

/** The server id a reply names, or nothing when it names none or something that is not an id. */
export const serverIdOf = (named: string | null | undefined): string | undefined =>
  typeof named === 'string' && serverIdPattern.test(named) ? named : undefined

const isRecord = (value: unknown): value is ServerRecord => {
  const record = value as Partial<Record<keyof ServerRecord, unknown>> | null
  return (
    typeof record === 'object' &&
    record !== null &&
    typeof record.origin === 'string' &&
    typeof record.policyDigest === 'string' &&
    digestPattern.test(record.policyDigest) &&
    typeof record.recordedAt === 'string'
  )
}

/** The server this project is connected to, or nothing when none is recorded or the record is not readable. */
export async function readServerRecord(projectRoot: string): Promise<ServerRecord | undefined> {
  let parsed: unknown
  try {
    parsed = JSON.parse(await readFile(join(projectRoot, serverRecordPath), 'utf8'))
  } catch {
    return undefined
  }
  if (!isRecord(parsed)) return undefined
  const server = serverIdOf(parsed.server)
  return {
    origin: parsed.origin,
    policyDigest: parsed.policyDigest,
    recordedAt: parsed.recordedAt,
    ...(server === undefined ? {} : { server }),
  }
}

/** Records the connected server, readable by this person alone. */
export async function writeServerRecord(projectRoot: string, record: ServerRecord): Promise<void> {
  const file = join(projectRoot, serverRecordPath)
  await mkdir(dirname(file), { recursive: true, mode: 0o700 })
  await writeFile(file, `${JSON.stringify(record, null, 2)}\n`, { mode: 0o600 })
}
