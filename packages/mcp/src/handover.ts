/**
 * What a write tool proposes when only a person may act (AF-D90): the exact command to type. No tool here
 * opens a presence prompt. A value an AI gave is quoted so it cannot add a shell command.
 */

/** A shell word that is safe as it stands: letters, digits and a few signs that mean nothing to a shell. */
const plain = /^[A-Za-z0-9_./:=@%+-]+$/u

/** One argument as a single shell word: left as it is when plain, else in single quotes with each quote escaped. */
export function quoted(value: string): string {
  return plain.test(value) ? value : `'${value.replaceAll("'", `'\\''`)}'`
}

/** A proposal: what a person runs or confirms. It never holds a signature; a person signs (AF-D90, INV-3). */
export interface Proposal {
  readonly tool: string
  readonly environment: string
  readonly command: string
  readonly needs_person: boolean
  readonly sentence: string
  readonly next_step: string
}

export const releaseCommand = (environment: string, image: boolean): string =>
  `baori release --env ${quoted(environment)}${image ? ' --image' : ''}`

const rollbackCommand = (environment: string, to: string | undefined): string =>
  `baori rollback --env ${quoted(environment)}${to === undefined ? '' : ` --to ${quoted(to)}`}`

export const logsCommand = (environment: string): string =>
  `baori logs --env ${quoted(environment)}`

/** The proposal of a release: the command a person types and confirms with their key. */
export const releaseProposal = (environment: string, image: boolean): Proposal => ({
  tool: 'release_propose',
  environment,
  command: releaseCommand(environment, image),
  needs_person: true,
  sentence: `Releasing to ${environment} needs a person. Nothing was released.`,
  next_step: `Ask the person to type this command and confirm with their key: ${releaseCommand(environment, image)}`,
})

/** The proposal of a roll back: the command a person types and confirms with their key. */
export const rollbackProposal = (environment: string, to: string | undefined): Proposal => ({
  tool: 'release_rollback_propose',
  environment,
  command: rollbackCommand(environment, to),
  needs_person: true,
  sentence: `Going back on ${environment} needs a person. Nothing was rolled back.`,
  next_step: `Ask the person to type this command and confirm with their key: ${rollbackCommand(environment, to)}`,
})
