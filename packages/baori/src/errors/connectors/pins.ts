import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

export function badPinName(connection: string): BuildError {
  return new BuildError(
    'connector-bad-pin-name',
    `The connection name ${visible(connection)} cannot name a pinned file. A connection is named ` +
      'in kebab-case, starting with a letter, like tracker; rename it in config/connections.ts.',
  )
}

export function pinUnreadable(connection: string, file: string): BuildError {
  return new BuildError(
    'connector-pin-unreadable',
    `${file}, the pinned tool list of connection ${connection}, cannot be read. Restore it from ` +
      `git, or delete it and run baori build with the connection's key set to pin the list again.`,
  )
}

export function pinEdited(connection: string, file: string, tool: string): BuildError {
  return new BuildError(
    'connector-pin-edited',
    `${file}, the pinned tool list of connection ${connection}, holds tool ${visible(tool)} with a ` +
      'hash that does not match its own name, description and schemas, so the file was changed ' +
      'after it was pinned. Restore it from git, or delete it and run baori build with the ' +
      `connection's key set to pin the list again.`,
  )
}
