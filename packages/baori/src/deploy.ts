/**
 * baori/deploy: Baori's server set-up as a library (EC-Q5, AF-D84, AF-D106). It installs or updates the runtime and
 * enrols the first trust policy, the same steps baori deploy runs, and then hands control back; it never runs a
 * release. The Go deploy runner is injected and has no default. The runtime pin and the release key it is checked
 * with ship inside this package and no option replaces them. It never prompts, never ends the caller's process and
 * never puts a credential or the enrolment code in a line, a result or an error.
 */
import { readShippedPin } from './deploy/runtime-pin.js'
import { runSetUp, type GoRunner, type SetUpOptions, type SetUpResult } from './deploy/set-up.js'

export type { GoRunner, SetUpOptions, SetUpResult } from './deploy/set-up.js'
export type { ToolResult as GoRunnerResult } from './cli/build/image/run-tool.js'
export {
  DeploySetUpError,
  type MissingAnswer,
  type SetUpFailure,
} from './errors/deploy/deploy-errors.js'

/**
 * Sets up a server: checks every answer at once, checks the shipped runtime pin with the shipped release key, runs
 * the injected Go runner for the install or update, and sends the first trust policy. A server that already holds a
 * policy keeps it and gives an already-enrolled result. Any failure rejects with the step it stopped at.
 */
export function setUpServer(options: SetUpOptions, runner: GoRunner): Promise<SetUpResult> {
  return runSetUp(options, runner, readShippedPin)
}
