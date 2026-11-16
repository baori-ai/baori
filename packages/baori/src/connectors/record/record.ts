import { checkValue, type Connections, type ConnectorTool } from '@baori/contract'

import { keyValues } from '../../cli/dev/live.js'
import { environmentKeys, type Environment } from '../../config.js'
import { mcpFailed } from '../../errors/connectors/mcp.js'
import {
  recordAnswerShape,
  recordBadInput,
  recordFailed,
  recordNoPin,
  recordNoTerminal,
  recordUnknownTool,
} from '../../errors/connectors/recording.js'
import { visible } from '../../errors/connectors/names.js'
import { capped, mcpTools } from '../compile-tools.js'
import { mcpConnection } from '../mcp/accept.js'
import { readPin } from '../mcp/pin-file.js'
import { keysOf, type Reach } from '../mcp/reach.js'
import { readAnswers, withAnswer, writeAnswers, answersFile } from '../recorded.js'
import { grantName } from '../tool-name.js'
import { answerOf, textOf, withoutKeys } from './clean.js'

/** What recording needs: the project, how it speaks, how it calls and how it asks the person. */
export interface Recorder {
  readonly root: string
  readonly connections: Connections
  readonly environment: Environment
  readonly say: (line: string) => void
  readonly call: Reach['call']
  /** Asks the person at the terminal. Absent when the command has no terminal. */
  readonly confirm?: (question: string) => Promise<boolean>
}

/** The one call to record: the connection, the tool by its granted name and the input as JSON. */
export interface Named {
  readonly connection: string
  readonly tool: string
  readonly input: string
}

type Input = Readonly<Record<string, unknown>>

function inputOf(name: string, tool: ConnectorTool, text: string): Input {
  let input: unknown
  try {
    input = JSON.parse(text)
  } catch {
    throw recordBadInput(name, 'it is not JSON')
  }
  if (typeof input !== 'object' || input === null || Array.isArray(input)) {
    throw recordBadInput(name, 'it is not a JSON object')
  }
  if (!checkValue(tool.input, input).ok) {
    throw recordBadInput(name, "the tool's input schema refuses it")
  }
  return input as Input
}

function pinnedTool(run: Recorder, connection: string, tool: string): ConnectorTool {
  const keys = keysOf(run.connections, connection)
  const pin = readPin(run.root, connection)
  if (pin === undefined) throw recordNoPin(connection, keys)
  const tools = new Map(capped(mcpTools(run.connections, [pin]), run.say))
  const found = tools.get(grantName(connection, tool))
  const known = [...tools.keys()].map((name) => name.slice(connection.length + 1))
  if (found === undefined) throw recordUnknownTool(connection, tool, known)
  const set = environmentKeys(run.root, run.environment)
  const unset = keys.find((key) => !set.has(key))
  if (unset !== undefined) {
    throw mcpFailed(connection, 'no-key', `connection ${connection} needs ${unset}`)
  }
  return found
}

async function allowed(run: Recorder, name: string, tool: ConnectorTool): Promise<boolean> {
  if (tool.access === 'read') return true
  if (run.confirm === undefined) throw recordNoTerminal(name, tool.connection)
  return run.confirm(
    `${name} is not marked read, so this call may change something on the server of ` +
      `connection ${tool.connection}. Send it once and record the answer?`,
  )
}

function save(run: Recorder, named: Named, kept: { hash: string; input: Input; answer: unknown }) {
  const { connection, tool } = named
  const file = answersFile(connection)
  const { input, answer } = kept
  run.say(`This call and its answer will be saved in ${file}:`)
  run.say(JSON.stringify({ tool, input, answer }, null, 2))
  run.say(
    `${file} is committed with the project, so everyone who can read the project can read ` +
      'this answer. Record against a test account, and delete what is private before you commit.',
  )
  const before = readAnswers(run.root, connection)
  writeAnswers(run.root, withAnswer(connection, before, { tool, ...kept }))
  run.say(`${grantName(connection, tool)}: recorded. Commit ${file}.`)
}

/**
 * Runs one named call once through the guard and stores its answer in the committed answers file.
 * Every pre-condition is checked first and named when unmet. A tool not marked read is sent only
 * after the person says yes. The value of every key the connection reads is taken out of the
 * answer and out of the words of a server's error before either is shown, and nothing is written
 * unless the call succeeded. It gives whether an answer was stored.
 */
export async function recordCall(run: Recorder, named: Named): Promise<boolean> {
  const connection = mcpConnection(run, named.connection)
  const name = grantName(connection, named.tool)
  const tool = pinnedTool(run, connection, named.tool)
  const input = inputOf(name, tool, named.input)
  if (!(await allowed(run, name, tool))) {
    run.say(`${name}: nothing was sent to the server and nothing was recorded.`)
    return false
  }
  const result = await run.call(connection, tool.name ?? named.tool, input)
  const keys = keyValues(run.root, keysOf(run.connections, connection), run.environment)
  if (result.isError === true) {
    throw recordFailed(name, visible(String(withoutKeys(textOf(result), keys).answer)))
  }
  const { answer, removed } = withoutKeys(answerOf(result), keys)
  if (!checkValue(tool.output, answer).ok) throw recordAnswerShape(name, connection)
  for (const key of removed) {
    run.say(`The value of ${key} was in the answer. It was removed and is not saved.`)
  }
  save(run, named, { hash: tool.hash, input, answer })
  return true
}
