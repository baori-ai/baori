import { Tool } from '../../../steps/Tool.js'
import type { Fields } from '../../messages.js'
import { messageOf, Stated } from '../failures.js'
import type { PathIndex } from '../path-index.js'
import { checked } from '../validate.js'
import { stepOf } from './request.js'

const unknown: Fields = { outcome: 'unknown' }

async function asked(tool: Tool, id: string): Promise<Fields> {
  const found = await tool.reconcile?.({ id })
  if (found === undefined || found === null) return unknown
  const result = await checked(tool.output, found)
  return result.valid ? { outcome: 'done', output: result.value } : unknown
}

/** Asks a tool what happened to an operation. Anything short of a valid value leaves it unknown. */
export async function answerReconcile(index: PathIndex, body: Fields): Promise<Fields> {
  const { instance, path } = stepOf(index, body)
  if (!(instance instanceof Tool)) throw new Stated(`${path} is not a tool.`, false)
  try {
    return await asked(instance, String(body.operationId))
  } catch (error) {
    throw new Stated(`${instance.constructor.name}.reconcile threw: ${messageOf(error)}`, true)
  }
}
