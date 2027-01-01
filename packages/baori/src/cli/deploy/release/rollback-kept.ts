import { badFlag } from '../../../errors/cli.js'
import type { Io } from '../../io.js'
import { goDeploy, type DeploySeams } from '../deploy-command.js'
import type { DeployFlags } from '../deploy-flags.js'
import { goArgsOf } from '../go-args.js'
import { report } from '../go-result.js'
import { imageTargetOf } from '../image-targets.js'
import { rollBack } from '../image/cloud-image.js'

/** baori rollback --target: the agent image target, its cloud flags, the cosign key and any kept digest named. */
export interface KeptRollback {
  readonly target: string
  readonly environment: string
  readonly digest?: string | undefined
  readonly account?: string | undefined
  readonly region?: string | undefined
  readonly application?: string | undefined
  readonly credentials?: string | undefined
  readonly signKey?: string | undefined
}

/** The usage line of baori rollback for a kept agent image, said in every refusal of that road. */
export const keptRollbackUsage =
  'baori rollback --target aws|azure|gcp|digitalocean --sign-key <cosign private key> --region <name> [--account <id>] [--application <name>] [--credentials env|env:<PREFIX>] [--digest sha256:<64 hex>] [--env <name>]'

const credentialsForm = /^env(:[A-Za-z_][A-Za-z0-9_]*)?$/u
const digestForm = /^([^\s@]+@)?sha256:[0-9a-f]{64}$/u

/** Refuses, before any Go call, a target that keeps no agent image or a flag that target needs and was not given. */
function checkKept(kept: KeptRollback): void {
  const image = imageTargetOf(kept.target)
  if (image === undefined)
    throw badFlag(
      `baori rollback --target takes aws, azure, gcp or digitalocean, not ${kept.target}: only an agent image target keeps released images`,
      keptRollbackUsage,
    )
  if (kept.signKey === undefined)
    throw badFlag(
      `baori rollback --target ${kept.target} needs --sign-key: the .pub beside it checks every kept release`,
      keptRollbackUsage,
    )
  for (const flag of image.needs)
    if (kept[flag] === undefined)
      throw badFlag(
        `baori rollback --target ${kept.target} needs --${flag}, and none was given`,
        keptRollbackUsage,
      )
  if (kept.credentials !== undefined && !credentialsForm.test(kept.credentials))
    throw badFlag(
      `baori rollback --target ${kept.target} reads its credentials as env or env:<PREFIX>, never a value`,
      keptRollbackUsage,
    )
  if (kept.digest !== undefined && !digestForm.test(kept.digest))
    throw badFlag(
      '--digest takes a kept image digest, sha256:<64 hex> or repository@sha256:<64 hex>',
      keptRollbackUsage,
    )
}

/**
 * baori rollback --target: redeploys a kept, signed agent image with no build, push, sign or trust policy (AF-D122,
 * AF-D164: rollback is its own command). The Go deploy runs --rollback-kept with the .pub beside --sign-key, the
 * project folder and the kept digest picked here, and checks every kept release again before any cloud call.
 */
export async function rollbackKept(
  kept: KeptRollback,
  io: Io,
  seams: DeploySeams,
): Promise<number> {
  checkKept(kept)
  const flags: DeployFlags = {
    target: kept.target,
    environment: kept.environment,
    estimate: false,
    ...(kept.account === undefined ? {} : { account: kept.account }),
    ...(kept.region === undefined ? {} : { region: kept.region }),
    ...(kept.application === undefined ? {} : { application: kept.application }),
    ...(kept.credentials === undefined ? {} : { credentials: kept.credentials }),
    ...(kept.signKey === undefined ? {} : { signKey: kept.signKey }),
  }
  const answer = await rollBack({
    flags,
    io,
    seams: { ...seams, runDeploy: seams.runDeploy ?? goDeploy },
    argsOf: () => goArgsOf({ flags, io }),
    to: kept.digest,
  })
  report(answer, flags, io)
  return 0
}
