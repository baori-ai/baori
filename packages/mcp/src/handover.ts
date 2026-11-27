/**
 * What a tool answers when only a person at the keyboard may act (AF-D90): the exact command to type. No tool here
 * opens a presence prompt. A value an AI gave is quoted so it cannot add a shell command.
 */

/** A shell word that is safe as it stands: letters, digits and a few signs that mean nothing to a shell. */
const plain = /^[A-Za-z0-9_./:=@%+-]+$/u

/** One argument as a single shell word: left as it is when plain, else in single quotes with each quote escaped. */
export function quoted(value: string): string {
  return plain.test(value) ? value : `'${value.replaceAll("'", `'\\''`)}'`
}

/** What a tool hands over instead of acting. */
export interface Handover {
  readonly ok: true
  readonly body: Readonly<Record<string, unknown>>
}

const handover = (command: string, sentence: string): Handover => ({
  ok: true,
  body: { needsPerson: true, command, sentence },
})

export const releaseCommand = (environment: string, image: boolean): string =>
  `baori release --env ${quoted(environment)}${image ? ' --image' : ''}`

export const rollbackCommand = (environment: string, to: string | undefined): string =>
  `baori rollback --env ${quoted(environment)}${to === undefined ? '' : ` --to ${quoted(to)}`}`

export const logsCommand = (environment: string): string =>
  `baori logs --env ${quoted(environment)}`

/** The answer for a production release: a person types the command and confirms with their key. */
export const releaseHandover = (environment: string, image: boolean): Handover =>
  handover(
    releaseCommand(environment, image),
    `Production needs a person. Type this command at the keyboard and confirm with your key: ${releaseCommand(environment, image)}`,
  )

/** The answer for a rollback: a person types the command and confirms with their key. */
export const rollbackHandover = (environment: string, to: string | undefined): Handover =>
  handover(
    rollbackCommand(environment, to),
    `A rollback needs a person. Type this command at the keyboard and confirm with your key: ${rollbackCommand(environment, to)}`,
  )

/** The answer for a run log read that needs a person's key. */
export const logsHandover = (environment: string): Handover =>
  handover(
    logsCommand(environment),
    `Reading the ${environment} run log needs a person. Type this command at the keyboard: ${logsCommand(environment)}`,
  )
