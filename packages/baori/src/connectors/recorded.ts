import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkRecorded,
  recordedFormat,
  type RecordedAnswers,
  type RecordedCall,
} from '@baori/contract'

import { writeWhole } from '../cli/build/write-whole.js'
import { answersUnreadable } from '../errors/connectors/recording.js'
import { pinFile, pinnedFolder, pinPath } from './mcp/pin-file.js'
import { digestOf } from './tool-hash.js'

const suffix = (file: string): string => file.replace(/\.json$/u, '.answers.json')

/** The recorded answers of a connection, as the project-relative path a person reads. */
export function answersFile(connection: string): string {
  return suffix(pinFile(connection))
}

/** The recorded answers of a connection on disk, inside the committed folder. */
export function answersPath(root: string, connection: string): string {
  return suffix(pinPath(root, connection))
}

function checkedAnswers(path: string, connection: string): RecordedAnswers | undefined {
  try {
    const checked = checkRecorded(JSON.parse(readFileSync(path, 'utf8')))
    return checked.ok && checked.value.connection === connection ? checked.value : undefined
  } catch {
    return undefined
  }
}

/** The committed answers of a connection, or nothing when none was recorded yet. */
export function readAnswers(root: string, connection: string): RecordedAnswers | undefined {
  const path = answersPath(root, connection)
  if (!existsSync(path)) return undefined
  const answers = checkedAnswers(path, connection)
  if (answers === undefined) throw answersUnreadable(connection, answersFile(connection))
  return answers
}

/** One call to keep: the tool, its hash at the recording, the input and the answer. */
export interface Recording {
  readonly tool: string
  readonly hash: string
  readonly input: Readonly<Record<string, unknown>>
  readonly answer: unknown
}

const order = (a: RecordedCall, b: RecordedCall): number =>
  a.tool === b.tool ? (a.digest < b.digest ? -1 : 1) : a.tool < b.tool ? -1 : 1

/**
 * The answers with one more call. A call of the same tool with the same input replaces the answer
 * it had, so a second recording never adds a second answer. Calls stay sorted by tool and digest.
 */
export function withAnswer(
  connection: string,
  before: RecordedAnswers | undefined,
  { tool, hash, input, answer }: Recording,
): RecordedAnswers {
  const digest = digestOf(input)
  const kept = (before?.calls ?? []).filter((one) => one.tool !== tool || one.digest !== digest)
  const calls = [...kept, { tool, hash, input: { ...input }, digest, answer } as RecordedCall]
  return { format: recordedFormat, connection, calls: calls.sort(order) }
}

/** The bytes of an answers file: the same answers always give the same text. */
export function answersText(answers: RecordedAnswers): string {
  return `${JSON.stringify(answers, null, 2)}\n`
}

/** Writes the answers whole or not at all, and gives the file a person commits. */
export function writeAnswers(root: string, answers: RecordedAnswers): string {
  const path = answersPath(root, answers.connection)
  mkdirSync(join(root, pinnedFolder), { recursive: true })
  writeWhole(path, answersText(answers))
  return answersFile(answers.connection)
}

/** A call to look up: the tool, its hash now and the input it is made with. */
export interface Asked {
  readonly tool: string
  readonly hash: string
  readonly input: unknown
}

/**
 * The recorded call that answers this one: the same tool, the same input by its digest, and the
 * same hash, so a tool that changed since the recording counts as unrecorded.
 */
export function recordedCall(
  answers: RecordedAnswers | undefined,
  { tool, hash, input }: Asked,
): RecordedCall | undefined {
  const digest = digestOf(input ?? {})
  return answers?.calls.find(
    (one) => one.tool === tool && one.digest === digest && one.hash === hash,
  )
}
