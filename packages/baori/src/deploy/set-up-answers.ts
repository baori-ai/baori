/** The checks of the server set-up that refuse before anything runs: the runner, the option names and the answers. */
import { existsSync } from 'node:fs'
import { join } from 'node:path'

import type { DeployFlags } from '../cli/deploy/deploy-flags.js'
import { checkTargetFlags } from '../cli/deploy/image/cloud-image.js'
import { imageTargetOf } from '../cli/deploy/image-targets.js'
import {
  deployMissingAnswers,
  deployNoRunner,
  deployUnknownOption,
  type MissingAnswer,
} from '../errors/deploy/deploy-errors.js'
import { known, type GoRunner, type SetUpOptions } from './set-up-options.js'

const heldPolicy = (root: string): boolean =>
  existsSync(join(root, '.baori/trust/trust-policy.json')) &&
  existsSync(join(root, '.baori/trust/trust-policy.sigstore.json'))

/** The answers an agent image target needs and was not given. */
function imageMissing(flags: DeployFlags): MissingAnswer[] {
  const image = imageTargetOf(flags.target)
  if (image === undefined) return []
  const missing: MissingAnswer[] =
    !flags.estimate && flags.signKey === undefined
      ? [{ option: 'signKey', what: 'the cosign private key file' }]
      : []
  for (const need of image.needs)
    if (flags[need] === undefined)
      missing.push({ option: need, what: need === 'account' ? 'the account id' : 'the region' })
  return missing
}

/** Every answer the set-up needs and was not given, for the target and the run asked for. */
function missingOf(flags: DeployFlags, root: string): MissingAnswer[] {
  const missing: MissingAnswer[] =
    flags.target === undefined
      ? [{ option: 'target', what: 'server, aws, azure, gcp or digitalocean' }]
      : []
  missing.push(...imageMissing(flags))
  if (flags.estimate) return missing
  if (flags.to === undefined) missing.push({ option: 'to', what: 'the address of your runtime' })
  if (flags.presenceKey === undefined && !heldPolicy(root))
    missing.push({ option: 'presenceKey', what: 'the presence public key file' })
  return missing
}

function flagsOf(options: SetUpOptions): DeployFlags {
  const answers = [
    'target',
    'company',
    'credentials',
    'account',
    'region',
    'state',
    'to',
    'presenceKey',
    'signKey',
  ] as const
  const named = answers.flatMap((name) =>
    options[name] === undefined ? [] : [[name, options[name]]],
  )
  return {
    ...(Object.fromEntries(named) as Partial<DeployFlags>),
    environment: options.environment ?? 'production',
    estimate: options.estimate === true,
  }
}

/** The checks that refuse before anything is read, run, sent or installed: the runner, the options and the answers. */
export function checked(
  options: SetUpOptions,
  runner: GoRunner | undefined,
): { readonly flags: DeployFlags; readonly runner: GoRunner } {
  if (typeof runner !== 'function') throw deployNoRunner()
  const unknown = Object.keys(options).filter((name) => !known.has(name))
  if (unknown.length > 0) throw deployUnknownOption(unknown)
  const flags = flagsOf(options)
  const missing = missingOf(flags, options.root ?? process.cwd())
  if (missing.length > 0) throw deployMissingAnswers(missing)
  checkTargetFlags(flags)
  return { flags, runner }
}
