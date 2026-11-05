import type { CallMessage, CallRoute, Fields, ReplyMessage } from '../../messages.js'
import { NoAnswer, Stated } from '../failures.js'
import type { PathIndex } from '../path-index.js'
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
}

function failureReply(id: number, error: unknown): ReplyMessage {
  if (error instanceof Stated) {
    return { id, stated: { message: error.message, retryable: error.retryable } }
  }
  if (error instanceof NoAnswer) return { id, noAnswer: true }
  return { id, noAnswer: true }
}

/** Answers one call. Everything a reply carries is JSON by then, so sending it cannot fail. */
export async function answerCall(
  index: PathIndex,
  { id, route, body }: CallMessage,
): Promise<ReplyMessage> {
  try {
    const fields = await answerers[route](index, body)
    return { id, answer: JSON.parse(JSON.stringify(fields)) as Fields }
  } catch (error) {
    return failureReply(id, error)
  }
}
