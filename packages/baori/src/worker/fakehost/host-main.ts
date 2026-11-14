import { applyFakes, type FakeEntry } from '../../testing/registry.js'
import { loadProject } from '../../project/load-project.js'
import type { CallMessage, Fields, ReplyMessage } from '../messages.js'
import type { SealedChannel } from '../sealed/channel.js'
import { loadFakes } from '../sealed/connections.js'
import { messageOf } from '../sealed/failures.js'
import { notJson } from './json-value.js'

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const stated = (id: number, message: string): ReplyMessage => ({
  id,
  stated: { message, retryable: false },
})

function memberOf(fakes: ReadonlyMap<string, unknown>, connection: string, member: string) {
  const fake = fakes.get(connection)
  if (!isObject(fake) || member in Object.prototype) return undefined
  const found: unknown = Reflect.get(fake, member)
  return typeof found === 'function' ? { fake, found } : undefined
}

/** Answers one member call on one fake, with a JSON value or a sentence saying why not. */
async function answerAsk(
  fakes: ReadonlyMap<string, unknown>,
  call: CallMessage,
): Promise<ReplyMessage> {
  const { id, body } = call
  const { connection, member, args } = body
  if (typeof connection !== 'string' || typeof member !== 'string' || !Array.isArray(args)) {
    return stated(id, 'The fake host was asked for no connection member it can read.')
  }
  const named = `${connection}.${member}`
  const target = memberOf(fakes, connection, member)
  if (target === undefined)
    return stated(id, `The fake ${named} is not a function of app/fakes/${connection}.ts.`)
  try {
    const value: unknown = await Reflect.apply(
      target.found as (...a: unknown[]) => unknown,
      target.fake,
      args,
    )
    const why = value === undefined ? undefined : notJson(value)
    if (why !== undefined) {
      return stated(
        id,
        `The fake ${named} gave back a value that is not JSON: ${why}. Return plain data.`,
      )
    }
    return { id, answer: value === undefined ? {} : { value } }
  } catch (error) {
    return stated(id, `The fake ${named} threw: ${messageOf(error)}`)
  }
}

/**
 * The fake host: one long-lived sealed process holding the project's fake files and the applied
 * fake snapshot, so a lookup and the write after it read and change the same fake, whichever
 * process each tool ran in. It answers {connection, member, args} with JSON.
 */
export async function hostFakes(
  root: string,
  entries: readonly FakeEntry[],
  channel: SealedChannel,
): Promise<void> {
  const fakes = await loadFakes(await loadProject(root))
  applyFakes(entries)
  channel.onMessage((message) => {
    void answerAsk(fakes, message as CallMessage).then(channel.send)
  })
}
