/**
 * The fix-it loop for an AI: release to staging with the silent test key, and stop once the server counts three
 * failed tries in a row. The count lives on the server, so it holds across restarts and for every AI that asks. It
 * blocks only the tools here; a person can still run baori release by hand.
 */
import type { ToolDeps } from './tools.js'

export const fixItLimit = 3
/** The environment of the fix-it loop; baori/api status reads its count on the same environment. */
export const fixItEnvironment = 'staging'
export const stopSentence = 'Three tries failed. Check it yourself.'

/** How many tries have failed in a row on an environment, as the connected server counts them. */
export async function failedTries(deps: ToolDeps, environment: string): Promise<number> {
  const server = await deps.api.readServerRecord(deps.projectRoot)
  if (server === undefined) return 0
  return deps.api.roadClientFor(server, deps.seams.fetch ?? fetch).fixItCount(environment)
}

/** True when the server has counted the limit or more failed tries on staging. */
export async function stopped(deps: ToolDeps): Promise<boolean> {
  return (await failedTries(deps, fixItEnvironment)) >= fixItLimit
}
