import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

export function answersUnreadable(connection: string, file: string): BuildError {
  return new BuildError(
    'connector-answers-unreadable',
    `${file}, the recorded answers of connection ${connection}, cannot be read. Restore it from ` +
      'git, or delete it and record the calls again with baori connections:record.',
  )
}

export function recordNoPin(connection: string, keys: readonly string[]): BuildError {
  const set = keys.length === 0 ? 'Run' : `Set ${keys.join(' and ')} in .env and run`
  return new BuildError(
    'connector-record-no-pin',
    `Connection ${connection} has no pinned tool list yet, so no call of it can be recorded. ` +
      `${set} baori build first.`,
  )
}

export function recordUnknownTool(
  connection: string,
  tool: string,
  known: readonly string[],
): BuildError {
  const list = known.length === 0 ? 'no tools' : known.join(', ')
  return new BuildError(
    'connector-record-unknown-tool',
    `The pinned tool list of connection ${connection} holds no tool named ${visible(tool)}, so ` +
      `nothing was sent. It holds ${list}. Name one of them after the connection.`,
  )
}

export function recordBadInput(name: string, why: string): BuildError {
  return new BuildError(
    'connector-record-bad-input',
    `The --input given for ${name} cannot be sent: ${why}. Nothing was sent. Pass the input as ` +
      `one JSON object, like --input '{"query":"late parcel"}', that fits the tool's input in ` +
      '.baori/tools.d.ts.',
  )
}

export function recordNoTerminal(name: string, connection: string): BuildError {
  return new BuildError(
    'connector-record-no-terminal',
    `${name} is not marked read, so recording it may change something on the server of ` +
      `connection ${connection}, and a person has to say yes at a terminal first. This command ` +
      'has no terminal, so nothing was sent. Run it yourself in a terminal; no flag skips the ' +
      'question.',
  )
}

export function recordFailed(name: string, said: string): BuildError {
  return new BuildError(
    'connector-record-failed',
    `The server answered the call of ${name} with an error, so nothing was recorded. In its own ` +
      `words, which are not trusted: ${said}. Fix the input and run it again.`,
  )
}

export function recordAnswerShape(name: string, connection: string): BuildError {
  return new BuildError(
    'connector-record-answer-shape',
    `The answer to the call of ${name} does not fit the output the pinned tool list states, so ` +
      `nothing was recorded. Run baori build with the key of connection ${connection} set to ` +
      'see whether its server changed.',
  )
}
