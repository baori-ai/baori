import { existsSync } from 'node:fs'
import { resolve } from 'node:path'

import { readEnvironment } from '../../../config.js'
import { deployPrerequisite } from '../../../errors/deploy/deploy-errors.js'
import { runTool } from '../../build/image/run-tool.js'
import { publicKeyOf } from '../../build/image/sign.js'
import type { Io } from '../../io.js'
import type { DeploySeams } from '../deploy-command.js'
import type { DeployFlags } from '../deploy-flags.js'
import { baseVariableOf } from '../image-targets.js'

/** The customer's repository: the variable's value without any tag or digest. */
export function repositoryOfBase(value: string): string {
  return value.replace(/@.*$/u, '').replace(/:[^/:]*$/u, '')
}

async function runs(tool: string, args: readonly string[], seams: DeploySeams): Promise<boolean> {
  try {
    return (await (seams.tool ?? runTool)(tool, { args })).code === 0
  } catch {
    return false
  }
}

function keyFilesMissing(key: string, target: string): Error | undefined {
  if (!existsSync(key))
    return deployPrerequisite(
      'the cosign private key file --sign-key names',
      'Run cosign generate-key-pair, then give --sign-key the .key file.',
      target,
    )
  if (!existsSync(publicKeyOf(key)))
    return deployPrerequisite(
      'the public key beside --sign-key (the same name ending in .pub)',
      'Keep cosign.pub next to cosign.key.',
      target,
    )
  return undefined
}

/**
 * Refuses in one sentence, before any build, push or cloud call, when the --sign-key file or its .pub is not there,
 * the target's BAORI_<TARGET>_BASE_IMAGE names no repository, or docker or cosign does not run. The key is never read.
 */
export async function preflight(flags: DeployFlags, io: Io, seams: DeploySeams): Promise<void> {
  const target = String(flags.target)
  const keyProblem = keyFilesMissing(resolve(io.cwd, String(flags.signKey)), target)
  if (keyProblem !== undefined) throw keyProblem
  const variable = baseVariableOf(target)
  if (((seams.env ?? readEnvironment)(variable) ?? '') === '')
    throw deployPrerequisite(
      `${variable}, the repository in your own registry the agent image is pushed to`,
      `Set ${variable} to that repository, for example ${exampleOf(target)}.`,
      target,
    )
  if (!(await runs('docker', ['--version'], seams)))
    throw deployPrerequisite(
      'docker',
      'Install Docker and start it, then run baori deploy again.',
      target,
    )
  if (!(await runs('cosign', ['version'], seams)))
    throw deployPrerequisite(
      'cosign',
      'Install cosign 3 and put it on your PATH, then run baori deploy again.',
      target,
    )
}

const examples: Readonly<Record<string, string>> = {
  azure: 'baori0123456789ab.azurecr.io/my-agent',
  gcp: 'europe-west1-docker.pkg.dev/my-project/baori/my-agent',
  digitalocean: 'registry.digitalocean.com/my-registry/my-agent',
}

/** An example repository in the target's own registry, the one each cloud's Go deploy pushes to. */
function exampleOf(target: string): string {
  return Object.hasOwn(examples, target)
    ? (examples[target] ?? '')
    : '123456789012.dkr.ecr.eu-west-3.amazonaws.com/my-agent'
}
