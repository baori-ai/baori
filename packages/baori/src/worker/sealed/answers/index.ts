import type { CallMessage, CallRoute, Fields, ReplyMessage } from '../../messages.js'
import { NoAnswer, Stated } from '../failures.js'
import type { PathIndex } from '../path-index.js'
import { answerCheck } from './check.js'
import { answerCondition } from './condition.js'
import { answerExecute } from './execute.js'
import { answerFake } from './fake.js'
import { answerMap } from './map.js'
import { answerOutput } from './output.js'
import { answerReconcile } from './reconcile.js'

type Answerer = (index: PathIndex, body: Fields) => Fields | Promise<Fields>

const answerers: Readonly<Record<CallRoute, Answerer>> = {
  '/map': answerMap,
  '/condition': answerCondition,
  '/execute': answerExecute,
  '/fake': answerFake,
  '/output': answerOutput,
  '/reconcile': answerReconcile,
  '/check': answerCheck,
}

function failureReply(id: number, error: unknown): ReplyMessage {
  if (error instanceof Stated) {
    return { id, stated: { message: error.message, retryable: error.retryable } }
  }
  if (error instanceof NoAnswer) return { id, noAnswer: true }
  return { id, noAnswer: true }
}

/** The plans of a worker by agent name. A Map, so __proto__ is a name like any other. */
export type PathIndexes = ReadonlyMap<string, PathIndex>

function indexFor(indexes: PathIndexes, body: Fields): PathIndex {
  const index = typeof body.agent === 'string' ? indexes.get(body.agent) : undefined
  if (index !== undefined) return index
  const running = [...indexes.keys()].join(', ')
  throw new Stated(
    `This worker runs ${running}, and the request names ${String(body.agent)}.`,
    false,
  )
}

/** Answers one call. Everything a reply carries is JSON by then, so sending it cannot fail. */
export async function answerCall(
  indexes: PathIndexes,
  { id, route, body }: CallMessage,
): Promise<ReplyMessage> {
  try {
    const fields = await answerers[route](indexFor(indexes, body), body)
    return { id, answer: JSON.parse(JSON.stringify(fields)) as Fields }
  } catch (error) {
    return failureReply(id, error)
  }
}
