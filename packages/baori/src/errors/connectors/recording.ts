import { BuildError } from '../BuildError.js'

export function answersUnreadable(connection: string, file: string): BuildError {
  return new BuildError(
    'connector-answers-unreadable',
    `${file}, the recorded answers of connection ${connection}, cannot be read. Restore it from ` +
      'git, or delete it and record the calls again with baori connections:record.',
  )
}
