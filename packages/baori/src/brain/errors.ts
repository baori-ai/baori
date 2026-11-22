import { BuildError } from '../errors/BuildError.js'

/** The catalog entries the Brain settings raise. errors/codes.ts spreads them into the catalog. */
export const brainCodes = [
  'brain-unknown-group',
  'brain-no-states',
  'brain-unknown-connection',
  'brain-outside-file',
] as const

const raised = (code: (typeof brainCodes)[number], message: string): BuildError =>
  new BuildError(code, message)

const listed = (names: readonly string[]): string =>
  names.length === 0 ? 'none' : names.join(', ')

/** A kind of thing sits under a group that is not one of the eight. */
export function unknownGroup(kind: string, group: string, groups: readonly string[]): BuildError {
  return raised(
    'brain-unknown-group',
    `config/brain.ts puts the kind ${kind} under the group ${group}, which is not one of the eight groups. ` +
      `The groups are: ${listed(groups)}. Name one of them.`,
  )
}

/** A kind of thing has no states, so nothing could ever be in one. */
export function noStates(kind: string): BuildError {
  return raised(
    'brain-no-states',
    `config/brain.ts gives the kind ${kind} no states. A thing is always in one of its kind's states, so list ` +
      `at least one, such as states: ['new', 'active'].`,
  )
}

/** An input names a connection that config/connections.ts does not hold. */
export function unknownInputConnection(connection: string, known: readonly string[]): BuildError {
  return raised(
    'brain-unknown-connection',
    `config/brain.ts files the events of the connection ${connection}, which config/connections.ts does not ` +
      `hold. The connections are: ${listed(known)}. Name one of them.`,
  )
}

/** defineBrain was called in a file other than config/brain.ts. */
export function brainOutsideFile(file: string): BuildError {
  return raised(
    'brain-outside-file',
    `defineBrain was called in ${file}, but the Brain's kinds, inputs and floors are declared in ` +
      `config/brain.ts only. Move the call there.`,
  )
}
