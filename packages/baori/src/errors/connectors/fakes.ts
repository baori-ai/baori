import { BuildError } from '../BuildError.js'

export function unrecorded(connection: string, tool: string): BuildError {
  return new BuildError(
    'connector-unrecorded',
    `${connection}/${tool} has no recorded answer for this call, so on fakes it cannot answer: ` +
      'the call was never recorded, was recorded with another input, or the tool changed since. ' +
      `Run baori connections:record ${connection} ${tool} --input '<the input as JSON>' with ` +
      `the key of connection ${connection} set, then play again from the start.`,
  )
}

export function toolsUnreadable(file: string): BuildError {
  return new BuildError(
    'connector-tools-unreadable',
    `${file}, the compiled connector tools, cannot be read. Run baori build to write it again.`,
  )
}
