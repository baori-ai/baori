import { deployStepFailed } from '../../../errors/deploy/deploy-errors.js'
import type { Io } from '../../io.js'
import { step, type StepAnswer, type Steps } from '../image/aws-steps.js'
import type { DeploySeams } from '../deploy-command.js'
import type { DeployFlags } from '../deploy-flags.js'
import { secretsOf } from '../go-result.js'
import { readRecord, writeRecord, type RecordAt } from './release-history.js'
import type { Release, ReleaseRecord } from './release-record.js'

/** The Go call of one rollback: no build, push or sign seam is read, only the Go deploy runner. */
export interface RollbackRun {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly argsOf: () => string[]
  readonly to?: string | undefined
  /** The customer's own public key file, from the deploy command (beside --sign-key); never the record's publicKey. */
  readonly keyFile: string
}

const noneKept =
  'Run baori deploy: a normal deploy builds, signs and records a release, and rollback works from the next one.'

function refused(code: string, said: string, recover: string): Error {
  return deployStepFailed({ step: 'roll back', code, said, recover })
}

/** The digest in a name given as sha256:<64 hex> or repository@sha256:<64 hex>. */
function digestNamed(named: string): string {
  return named.slice(named.lastIndexOf('@') + 1)
}

/** The release a rollback goes to: the one named, or the default the last deploy recorded; never a step back twice. */
export function pickRelease(record: ReleaseRecord, named?: string): Release {
  const kept = record.releases.map((one) => one.digest).join(', ')
  if (named !== undefined) {
    const found = record.releases.find((one) => one.digest === digestNamed(named))
    if (found !== undefined) return found
    throw refused('release-not-kept', `${named} is not a kept release`, `Name one of: ${kept}.`)
  }
  const found = record.releases.find((one) => one.digest === record.rollbackTo)
  if (found !== undefined) return found
  throw refused('nothing-kept', 'no earlier release is kept to roll back to', noneKept)
}

/** Refuses a release whose runtime predates a non-additive run database migration: rollback never restores data. */
export function checkSchema(record: ReleaseRecord, release: Release): void {
  const level = release.migration?.level
  const blocking = record.releases.find(
    (one) => one.migration?.breaking === true && level !== undefined && one.migration.level > level,
  )
  if (blocking === undefined) return
  throw refused(
    'schema-not-additive',
    `the runtime of ${release.digest} predates a non-additive run database migration (${blocking.digest}), and rollback never restores data`,
    'Name a later kept release, or deploy a fixed release with a normal baori deploy.',
  )
}

/**
 * The Go rollback step: the customer's own public key file, never the record's copy, the project folder whose
 * .baori/releases Go reads and verifies again, and the kept digest picked here, so Go and this side go to one release.
 */
function rollbackArgs(run: RollbackRun, release: Release): string[] {
  return [
    '--rollback-kept',
    '--image-key',
    run.keyFile,
    '--root',
    run.io.cwd,
    '--rollback-digest',
    release.digest,
  ]
}

/**
 * baori rollback --target, the TypeScript half: reads the kept record (untrusted), picks the previous or the named
 * release, and gives the Go deploy --rollback-kept with that digest and the customer's own key. Go reads the record
 * itself and re-verifies every customer signature, pin bundle and bound runtime digest before any cloud call. Nothing
 * is built, pushed or signed.
 * On success the record says the release is live; the default target stays, so a rerun ends on the same image.
 */
export async function rollbackImage(run: RollbackRun): Promise<StepAnswer> {
  const at: RecordAt = {
    root: run.io.cwd,
    target: String(run.flags.target),
    environment: run.flags.environment,
  }
  const record = readRecord(at)
  if (record === undefined)
    throw refused(
      'nothing-kept',
      'no kept releases are recorded for this target and environment',
      noneKept,
    )
  const release = pickRelease(record, run.to)
  checkSchema(record, release)
  const steps: Steps = {
    seams: run.seams,
    secrets: secretsOf(run.flags, run.seams),
    args: (more) => [...run.argsOf(), ...more],
  }
  const answer = await step(steps, rollbackArgs(run, release))
  writeRecord(at, { ...record, live: release.digest })
  run.io.out(`rolled back to ${release.image}`)
  return answer
}
