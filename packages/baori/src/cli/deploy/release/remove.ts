import { badFlag } from '../../../errors/cli.js'
import type { Io } from '../../io.js'
import type { DeploySeams } from '../deploy-command.js'
import { deployUsage, type DeployFlags } from '../deploy-flags.js'
import { goArgsOf } from '../go-args.js'
import { answered, secretsOf } from '../go-result.js'
import { goDeploy } from '../go-runner.js'
import { dropRecord } from './release-history.js'

/**
 * baori deploy --remove: takes one environment and its connector away and keeps its data, which it lists. The Go
 * deploy refuses while a run is not finished, and there is no flag to force it. Then the project's own record of the
 * releases deployed there goes, as none of them can be rolled back to.
 */
export async function removeEnvironment(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams,
): Promise<number> {
  if (flags.estimate || flags.to !== undefined || flags.signKey !== undefined)
    throw badFlag(
      '--remove takes no --estimate, --to or --sign-key: it deploys nothing',
      deployUsage,
    )
  const run = seams.runDeploy ?? goDeploy
  const said = answered(await run(goArgsOf({ flags, io })), secretsOf(flags, seams))
  dropRecord({ root: io.cwd, target: String(flags.target), environment: flags.environment })
  io.out(`removed ${flags.environment} from ${String(flags.target)}`)
  for (const kept of said.kept_data ?? []) io.out(`kept, with its data: ${kept}`)
  return 0
}
