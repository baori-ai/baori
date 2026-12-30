import { existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  keptReleases,
  recordOf,
  recordVersion,
  safeName,
  untrusted,
  type Release,
  type ReleaseRecord,
} from './release-record.js'

/** Where a record is kept and which of its releases to read. */
export interface RecordAt {
  readonly root: string
  readonly target: string
  readonly environment: string
}

/** One successful agent image deploy, as recorded: its release, and when it was made. */
export interface Deployed extends RecordAt {
  readonly release: Release
}

/** The record file of one target and environment, in the customer's project and committed by the customer. */
export function recordPath({ root, target, environment }: RecordAt): string {
  if (!safeName(target) || !safeName(environment))
    throw untrusted('the target or environment name cannot be used in a file name')
  return join(root, '.baori', 'releases', `${target}-${environment}.json`)
}

/** The kept record, or undefined when none was written; a file that cannot be trusted is refused. */
export function readRecord(at: RecordAt): ReleaseRecord | undefined {
  const path = recordPath(at)
  if (!existsSync(path)) return undefined
  const record = recordOf(readFileSync(path, 'utf8'))
  if (record.target !== at.target || record.environment !== at.environment)
    throw untrusted('the kept-releases file belongs to another target or environment')
  return record
}

/** Writes the record whole and renames it into place, so an interrupted write never leaves half a file. */
export function writeRecord(at: RecordAt, record: ReleaseRecord): void {
  const path = recordPath(at)
  mkdirSync(join(at.root, '.baori', 'releases'), { recursive: true })
  const partial = `${path}.partial`
  writeFileSync(partial, `${JSON.stringify(record, null, 2)}\n`, { mode: 0o644 })
  renameSync(partial, path)
}

/** Drops the record of an environment that was removed, so no rollback names a release of it; none is fine. */
export function dropRecord(at: RecordAt): void {
  rmSync(recordPath(at), { force: true })
}

/** The record after a deploy: the release first, an older one of the same digest dropped, the oldest beyond ten dropped. */
function withDeploy(
  before: ReleaseRecord | undefined,
  at: RecordAt,
  release: Release,
): ReleaseRecord {
  const older = (before?.releases ?? []).filter((one) => one.digest !== release.digest)
  const previous = before?.live
  const back = previous === release.digest ? (before?.rollbackTo ?? null) : (previous ?? null)
  return {
    version: recordVersion,
    target: at.target,
    environment: at.environment,
    live: release.digest,
    rollbackTo: back !== null && older.some((one) => one.digest === back) ? back : null,
    releases: [release, ...older].slice(0, keptReleases),
  }
}

function readable(at: RecordAt): ReleaseRecord | undefined {
  try {
    return readRecord(at)
  } catch {
    return undefined
  }
}

/**
 * Records one successful agent image deploy: the newest ten releases are kept, the digest deployed before becomes the
 * default rollback target, and a file that cannot be read is replaced by a fresh record, never extended, because the
 * deploy already happened and a rollback re-verifies every release anyway.
 */
export function recordDeploy({ release, ...at }: Deployed): ReleaseRecord {
  const record = withDeploy(readable(at), at, release)
  writeRecord(at, record)
  return record
}
