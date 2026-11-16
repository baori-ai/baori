import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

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

export function toolUnknown(
  name: string,
  connection: string,
  known: readonly string[],
): BuildError {
  const has =
    known.length === 0
      ? `The build knows no tool of connection ${visible(connection)}.`
      : `Connection ${connection} has ${known.join(', ')}.`
  return new BuildError(
    'connector-tool-unknown',
    `tool(${visible(name)}) names a connector tool the build does not know. ${has} Name a tool ` +
      'as <connection>/<tool>, run baori build, and read the names in .baori/tools.d.ts.',
  )
}

/** The warning for an outside tool left out of the build because its schema went over a cap. */
export function outsideToolSkipped(name: string, side: 'input' | 'output', reason: string): string {
  return (
    `The tool ${visible(name)} is left out: its ${side} schema is not compiled because ${reason}. ` +
    'The other tools of its connection still work.'
  )
}

/** The warning for an outside tool kept with one schema pattern left unenforced, since it is not linear-time safe. */
export function outsidePatternUnchecked(
  name: string,
  side: 'input' | 'output',
  pattern: string,
): string {
  return (
    `The tool ${visible(name)} is kept, but its ${side} schema pattern ${JSON.stringify(pattern)} is not ` +
    'checked: safe-regex2 does not judge it linear-time safe, so baori does not run it. The rest of the schema ' +
    'is still checked.'
  )
}
