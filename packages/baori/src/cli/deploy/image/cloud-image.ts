import { existsSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { badFlag } from '../../../errors/cli.js'
import {
  deployAwsState,
  deployFlagForTarget,
  deployPrerequisite,
} from '../../../errors/deploy/deploy-errors.js'
import { publicKeyOf } from '../../build/image/sign.js'
import type { Io } from '../../io.js'
import type { StepAnswer } from './aws-steps.js'
import type { DeploySeams } from '../deploy-command.js'
import { deployUsage, type DeployFlags } from '../deploy-flags.js'
import { checkScaling } from '../estimate-scaling.js'
import { imageTargetOf } from '../image-targets.js'
import { recordDeploy } from '../release/release-history.js'
import type { Migration, PinBundle } from '../release/release-record.js'
import { rollbackImage } from '../release/rollback-image.js'

const placed = ['account', 'region'] as const
const credentialsForm = /^env(:[A-Za-z_][A-Za-z0-9_]*)?$/u

function checkServerFlags(flags: DeployFlags, target: string): void {
  for (const flag of placed)
    if (flags[flag] !== undefined) throw deployFlagForTarget(flag, target, false)
  if (flags.signKey !== undefined) throw deployFlagForTarget('sign-key', target, false)
}

/**
 * Refuses, before anything is signed, checked or sent, the flags the target cannot take: --state with an agent image
 * target, which keeps no local file; --sign-key, --region, or --account for aws and gcp, missing for such a target;
 * any of them given to the server; a size that is no whole number or comes without --estimate; a cloud's credentials that are not env or env:<PREFIX>.
 */
export function checkTargetFlags(flags: DeployFlags): void {
  checkScaling(flags, flags.estimate)
  const target = String(flags.target)
  const image = imageTargetOf(target)
  if (image === undefined) {
    checkServerFlags(flags, target)
    return
  }
  if (flags.state !== undefined)
    throw target === 'aws' ? deployAwsState() : deployFlagForTarget('state', target, false)
  const deploys = !flags.estimate && flags.remove !== true && flags.images !== true
  if (flags.signKey === undefined && deploys) throw deployFlagForTarget('sign-key', target, true)
  for (const flag of image.needs)
    if (flags[flag] === undefined) throw deployFlagForTarget(flag, target, true)
  checkCredentials(flags, target)
}

function checkCredentials(flags: DeployFlags, target: string): void {
  if (target === 'aws' || flags.credentials === undefined) return
  if (!credentialsForm.test(flags.credentials))
    throw badFlag(
      `baori deploy --target ${target} reads its credentials as env or env:<PREFIX>, never a value`,
      deployUsage,
    )
}

/** One successful agent image deploy, as the kept-releases record needs it. */
export interface Recorded {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly pushed: string
  readonly digest: string
  readonly runtime: string
  readonly payload: string
  readonly signature: string
  readonly keyFile: string
  readonly pinBundle: PinBundle
  readonly migration?: Migration | undefined
}

/**
 * Records a successful agent image deploy in .baori/releases/<target>-<environment>.json: the signed payload, the
 * signature, the digest, the bound runtime digest and the release-signed pin bundle. The deploy already happened, so a
 * record that cannot be written is said, not thrown: rollback works from the next deploy.
 */
export function recordRelease(r: Recorded): void {
  try {
    recordDeploy({
      root: r.io.cwd,
      target: String(r.flags.target),
      environment: r.flags.environment,
      release: {
        image: r.pushed,
        digest: r.digest,
        runtimeDigest: r.runtime,
        payload: Buffer.from(r.payload, 'utf8').toString('base64'),
        signature: r.signature,
        publicKey: readFileSync(r.keyFile, 'utf8'),
        pinBundle: r.pinBundle,
        ...(r.migration === undefined ? {} : { migration: r.migration }),
        at: (r.seams.clock ?? (() => new Date()))().toISOString(),
      },
    })
  } catch (error) {
    r.io.err(
      `the release is deployed but was not recorded for rollback (${(error as Error).message}); rollback works from the next deploy`,
    )
  }
}

/** A rollback call: the flags, where it runs, the Go runner, the Go deploy's arguments and any kept digest named. */
export interface RollBack {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly argsOf: () => string[]
  readonly to?: string | undefined
}

/**
 * baori rollback --target: redeploys a kept release with no build, push or sign. Every kept release is checked again
 * with the customer's own public key, the one beside --sign-key, never the record's copy.
 */
export function rollBack({ flags, io, seams, argsOf, to }: RollBack): Promise<StepAnswer> {
  const keyFile = publicKeyOf(resolve(io.cwd, String(flags.signKey)))
  if (!existsSync(keyFile))
    throw deployPrerequisite(
      'the public key beside --sign-key (the same name ending in .pub)',
      'Keep cosign.pub next to cosign.key: rollback checks every kept release with it.',
      String(flags.target),
    )
  return rollbackImage({ flags, io, seams, argsOf, to, keyFile })
}
