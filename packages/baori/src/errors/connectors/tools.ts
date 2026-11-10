import { BuildError } from '../BuildError.js'

export function readUnknown(
  connection: string,
  tool: string,
  pinned: readonly string[],
): BuildError {
  const list = pinned.length === 0 ? 'no tools' : pinned.join(', ')
  return new BuildError(
    'connector-read-unknown',
    `Connection ${connection} marks the tool ${tool} read in config/connections.ts, but its ` +
      `pinned tool list holds no tool of that name. It holds ${list}. Fix the name in the read ` +
      'list, or remove it.',
  )
}
