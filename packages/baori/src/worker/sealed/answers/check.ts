import { Tool } from '../../../steps/Tool.js'
import type { Fields } from '../../messages.js'
import { messageOf, Stated } from '../failures.js'
import type { PathIndex } from '../path-index.js'
import { checked } from '../validate.js'
import { stepOf } from './request.js'

const notReady: Fields = { ready: false }

/** The ticket the guard sent with a check, as check sees it. */
function ticketOf(sent: unknown): { readonly url: string; readonly deadline: Date } {
  const url: unknown = Reflect.get(Object(sent), 'url')
  const deadline: unknown = Reflect.get(Object(sent), 'deadline')
  return { url: typeof url === 'string' ? url : '', deadline: new Date(String(deadline)) }
}

/**
 * Asks a slow tool's check whether its outside job finished. Nothing back is not ready; an answer
 * the tool's output schema refuses is refused and never given to the run.
 */
export async function answerCheck(index: PathIndex, body: Fields): Promise<Fields> {
  const { instance, path } = stepOf(index, body)
  if (!(instance instanceof Tool) || instance.check === undefined) {
    throw new Stated(`${path} is not a slow tool with a check.`, false)
  }
  let found: unknown
  try {
    found = await instance.check(body.input as never, { ticket: ticketOf(body.ticket) })
  } catch (error) {
    throw new Stated(`${instance.constructor.name}.check threw: ${messageOf(error)}`, true)
  }
  if (found === undefined || found === null) return notReady
  const result = await checked(instance.output, found)
  if (!result.valid) {
    throw new Stated(
      `${instance.constructor.name}.check gave an answer its schema refuses: ${result.why}`,
      false,
    )
  }
  return { ready: true, output: result.value }
}
