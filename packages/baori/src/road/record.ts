/**
 * The connected server of a project: its address and the digest of the trust policy it was sent, kept in
 * .baori/local/connected-server.json (0600, never committed). The first successful baori policy:send --to writes it.
 */
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'

import { serverRecordPath, type ServerRecord } from '../seams/road.js'

const digestPattern = /^sha256:[0-9a-f]{64}$/u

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
  return isRecord(parsed)
    ? { origin: parsed.origin, policyDigest: parsed.policyDigest, recordedAt: parsed.recordedAt }
    : undefined
}

/** Records the connected server, readable by this person alone. */
export async function writeServerRecord(projectRoot: string, record: ServerRecord): Promise<void> {
  const file = join(projectRoot, serverRecordPath)
  await mkdir(dirname(file), { recursive: true, mode: 0o700 })
  await writeFile(file, `${JSON.stringify(record, null, 2)}\n`, { mode: 0o600 })
}
