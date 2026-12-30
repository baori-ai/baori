import { badFlag } from '../../../errors/cli.js'
import type { Io } from '../../io.js'
import type { DeploySeams } from '../deploy-command.js'
import { deployUsage, type DeployFlags } from '../deploy-flags.js'
import { goArgsOf } from '../go-args.js'
import { answered, secretsOf } from '../go-result.js'
import { goDeploy } from '../go-runner.js'
import { readRecord } from './release-history.js'

/** How many of the newest recorded releases a rollback may still name. */
const approvedReleases = 5

const unknown = 'unknown, so keep it'

/** What each reason of the Go deploy says to a person. */
const reasons: Readonly<Record<string, string>> = {
  live: 'needed by the live version',
  'waiting-run': 'needed by a run that is not finished',
  rollback: 'needed for a rollback',
  unknown,
  '': 'safe to delete',
}

/** The images of the newest releases the project recorded, or none when the record is missing or not trusted. */
function approvedOf(flags: DeployFlags, io: Io): string | undefined {
  const at = { root: io.cwd, target: String(flags.target), environment: flags.environment }
  try {
    const record = readRecord(at)
    return record?.releases
      .slice(0, approvedReleases)
      .map((one) => one.digest)
      .join(',')
  } catch {
    return undefined
  }
}

/**
 * baori deploy --images: says which agent images of an environment are still needed and which are safe to delete. It
 * reads only: Baori deletes no image. With no record of the approved releases, no image is called safe.
 */
export async function reportImages(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams,
): Promise<number> {
  if (flags.estimate || flags.remove === true || flags.to !== undefined)
    throw badFlag('--images takes no --estimate, --remove or --to: it only reads', deployUsage)
  const approved = approvedOf(flags, io)
  const args = [...goArgsOf({ flags, io }), '--images', '--approved', approved ?? 'unread']
  const said = answered(await (seams.runDeploy ?? goDeploy)(args), secretsOf(flags, seams))
  const images = said.images ?? []
  for (const one of images) io.out(`${one.digest}: ${reasons[one.needed_by] ?? unknown}`)
  if (images.some((one) => one.needed_by === 'unknown'))
    io.out(
      'Not everything that may need an image could be read, so no image here is called safe to delete.',
    )
  io.out('Baori deletes no image. Delete one in your registry yourself.')
  return 0
}
