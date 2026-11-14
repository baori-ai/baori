import { connectionRoute, type Settled } from '../messages.js'
import { startSealedChild, type ChildStart, type SealedChild } from '../sealed-child.js'
import { fakeAsks } from './fake-asks.js'

const none: Settled = { kind: 'none' }
const ignore = (): undefined => undefined

/** The children of one worker: the fake host, each child at work and the warm spare. */
function family(request: ChildStart, host: SealedChild) {
  let lastId = 0
  let closed = false
  const live = new Set<SealedChild>()
  const onAsk = fakeAsks(host)
  const fork = (): Promise<SealedChild> => {
    lastId += 1
    const started = startSealedChild({ ...request, onlyCall: lastId, onAsk })
    started.then((child) => live.add(child), ignore)
    return started
  }
  const retire = (child: SealedChild): Promise<void> =>
    child.stop().then(() => {
      live.delete(child)
    })
  const close = (): void => {
    closed = true
  }
  return { fork, retire, live, close, isClosed: () => closed }
}

/**
 * Runs each call in its own sealed child, used once. The front keeps one warm spare with the
 * project and its agents loaded, hands it exactly one call, binds it to that call id and starts the
 * next spare. Fake state lives in one long-lived fake host that every child reaches through the
 * front, so no call shares a process with any other call. The first spare must start, so a refused
 * project stops the worker's start.
 */
export async function startOnePerCall(request: ChildStart): Promise<SealedChild> {
  const host = await startSealedChild({ ...request, start: { ...request.start, host: true } })
  const children = family(request, host)
  let spare = children.fork()
  try {
    await spare
  } catch (error) {
    await host.stop()
    throw error
  }
  return {
    call: async (route, body) => {
      if (children.isClosed() || route === connectionRoute) return none
      const taken = spare
      spare = children.fork()
      const child = await taken.catch(ignore)
      if (child === undefined) return none
      try {
        return await child.call(route, body)
      } finally {
        void children.retire(child)
      }
    },
    alive: () => !children.isClosed() && host.alive(),
    stop: async () => {
      children.close()
      await spare.catch(ignore)
      await Promise.all([...children.live].map(children.retire))
      await host.stop()
    },
    kill: () => {
      for (const child of children.live) child.kill()
      host.kill()
    },
    exited: host.exited,
  }
}
