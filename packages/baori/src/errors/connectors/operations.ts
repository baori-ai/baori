import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

const CONFIG = 'config/connections.ts'

export function operationClash(
  connection: string,
  operations: readonly [string, string],
  tool: string,
): BuildError {
  return new BuildError(
    'connector-operation-clash',
    `The API description of connection ${connection} holds the operations ${operations[0]} and ` +
      `${operations[1]}, which would both be the tool ${connection}/${tool}. Rename one with ` +
      `rename: or leave one out with exclude: in ${CONFIG}.`,
  )
}

export function operationNoName(connection: string, operation: string): BuildError {
  return new BuildError(
    'connector-operation-no-name',
    `The operation ${visible(operation)} in the API description of connection ${connection} ` +
      'gives no usable tool name: a tool is named in kebab-case, starting with a letter, at ' +
      `most 64 characters. Give it an operationId, or leave it out with exclude: in ${CONFIG}.`,
  )
}

/** A name under exclude or rename that the description does not hold. */
export interface Stray {
  readonly connection: string
  readonly setting: string
  readonly name: string
  readonly known: readonly string[]
}

export function operationUnknown({ connection, setting, name, known }: Stray): BuildError {
  const list = known.length === 0 ? 'no operations' : known.join(', ')
  return new BuildError(
    'connector-operation-unknown',
    `Connection ${connection} names ${visible(name)} under ${setting}: in ${CONFIG}, but its ` +
      `API description holds no operation of that name. It holds ${list}. Fix the name, or ` +
      'remove it.',
  )
}

export function renameClash(connection: string, from: string, to: string): BuildError {
  return new BuildError(
    'connector-rename-clash',
    `Connection ${connection} renames the operation ${from} to ${visible(to)} in ${CONFIG}, ` +
      `but another tool of the connection has that name. Pick a name no other tool has.`,
  )
}

export function renameBad(connection: string, from: string, to: unknown): BuildError {
  return new BuildError(
    'connector-rename-bad',
    `Connection ${connection} renames the operation ${from} to ${visible(to)} in ${CONFIG}, ` +
      'which cannot name a tool: a tool is named in kebab-case, starting with a letter, at most ' +
      '64 characters, like create-ticket.',
  )
}

export function specNoHosts(connection: string): BuildError {
  return new BuildError(
    'connector-spec-no-hosts',
    `Connection ${connection} may reach no host: its API description names no server with a ` +
      `usable https address, and it has no hosts line. Add hosts: ['api.example.com'] to it in ` +
      `${CONFIG}, the only hosts it may reach.`,
  )
}
