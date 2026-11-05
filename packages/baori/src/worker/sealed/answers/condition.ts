import type { Fields } from '../../messages.js'
import { Stated } from '../failures.js'
import type { PathIndex } from '../path-index.js'
import { conditionOver } from '../reading.js'
import { contextOf, pureFailure, stepOf } from './request.js'

function typeWords(value: unknown): string {
  if (value === null) return 'null'
  if (typeof value === 'object' && typeof Reflect.get(value, 'then') === 'function')
    return 'a promise'
  return typeof value === 'object' ? 'an object' : typeof value
}

/** A condition's answer is exactly a boolean or a stated failure, and nothing else reads as true or false. */
export function answerCondition(index: PathIndex, body: Fields): Fields {
  const { path, node } = stepOf(index, body)
  const condition = node.condition
  if (condition === undefined) throw new Stated(`${path} has no condition.`, false)
  let value: unknown
  try {
    value = conditionOver(condition.fn, contextOf(body))
  } catch (error) {
    if (error instanceof Stated) throw error
    throw pureFailure(path, error)
  }
  if (typeof value === 'boolean') return { result: value }
  throw new Stated(
    `The condition of ${path} must give true or false, and it gave ${typeWords(value)}.`,
    false,
  )
}
