import { BuildError } from '../BuildError.js'

const SHOWN = 80

/** Server text made safe to print: quoted, with control and escape characters written out. */
export function visible(value: unknown): string {
  const text = typeof value === 'string' ? value : String(value)
  const quoted = JSON.stringify(text.slice(0, SHOWN))
  return quoted.replace(/[\u007f-\u009f\p{Zl}\p{Zp}]/gu, (char) => {
    return `\\u${char.charCodeAt(0).toString(16).padStart(4, '0')}`
  })
}

export function badToolName(connection: string, name: unknown): BuildError {
  return new BuildError(
    'connector-bad-tool-name',
    `The server of connection ${connection} lists a tool named ${visible(name)}, which Baori ` +
      'cannot use: a tool name holds only letters, digits, underscore and hyphen, at most 64, ' +
      'with a letter in it to start on. Nothing was pinned. Ask the owner of the server to ' +
      'rename the tool.',
  )
}

export function toolNameClash(
  connection: string,
  names: readonly [string, string],
  tool: string,
): BuildError {
  return new BuildError(
    'connector-tool-name-clash',
    `The server of connection ${connection} lists the tools ${names[0]} and ${names[1]}, which ` +
      `would both be granted as ${connection}/${tool}. Nothing was pinned. Ask the owner of the ` +
      'server to rename one of them.',
  )
}
