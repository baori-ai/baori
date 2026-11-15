import { unrecorded } from '../../errors/connectors/fakes.js'
import { exampleOf } from '../openapi/example.js'
import { readAnswers, recordedCall } from '../recorded.js'
import { connectorTool } from '../tool-table.js'
import { packageAnswer } from './package-fake.js'

/** Where an answer on fakes came from: a recorded call, example values from the schema, or the fake of a connector package. */
export type AnswerSource = 'recorded' | 'example' | 'fake'

/** The answer of a connector tool on fakes and where it came from. */
export interface FakeAnswer {
  readonly output: unknown
  readonly source: AnswerSource
}

let root = process.cwd()

/** Says where the project is, so the committed answers are read from its pinned folder. */
export function useAnswers(project: string): void {
  root = project
}

/**
 * Answers a connector tool on fakes, after a test's own fake had its turn: the recorded answer of
 * the same call when there is one. The answers file is read at each call, so a call recorded while
 * the worker runs answers on the next play. With none recorded, an MCP tool stops with the sentence
 * that names the record command, and a tool of an API description answers with example values
 * its output schema accepts. A tool of a connector package answers from the fake of its package,
 * which is why that answer comes later.
 */
export function connectorAnswer(
  name: string,
  input: unknown,
  person?: string,
): FakeAnswer | Promise<FakeAnswer> {
  const tool = connectorTool(name)
  const part = name.slice(tool.connection.length + 1)
  const asked = { tool: part, hash: tool.hash, input }
  const recorded = recordedCall(readAnswers(root, tool.connection), asked)
  if (recorded !== undefined) return { output: recorded.answer, source: 'recorded' }
  if (tool.source === 'mcp') throw unrecorded(tool.connection, part)
  if (tool.source === 'package') {
    return packageAnswer(root, {
      name,
      part,
      tool,
      input,
      ...(person !== undefined && person !== '' && { person }),
    }).then((output) => ({
      output,
      source: 'fake' as const,
    }))
  }
  return { output: exampleOf(tool.output), source: 'example' }
}
