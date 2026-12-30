import type { ChildExit } from '../../../worker/index.js'
import type { GuardProcess } from '../../guard-process.js'
import type { Part } from '../supervise.js'

/** The one guard of a dev run, on one address, which a change of config starts again. */
export interface GuardSlot {
  readonly url: string
  readonly part: Part
  /** True once a build changed a file the guard read when it started. */
  readonly stale: () => boolean
  /** Stops the guard and starts it again on the same address beside a new worker. */
  readonly restart: (worker: string) => Promise<void>
}

/** Starts a guard beside a worker on a port of 127.0.0.1. */
export type StartGuard = (worker: string, port: number) => Promise<GuardProcess>

/**
 * Holds the guard dev started. An end dev did not ask for ends dev, and so does a guard that will not start again:
 * the old one has gone by then, so there is nothing to keep.
 */
export async function guardSlotOf(
  start: StartGuard,
  first: { readonly worker: string; readonly port: number; readonly digest: () => string },
): Promise<GuardSlot> {
  let read = first.digest()
  let current = await start(first.worker, first.port)
  const { url } = current
  let died: (exit: ChildExit) => void = () => undefined
  const exited = new Promise<ChildExit>((resolve) => {
    died = resolve
  })
  const watch = (guard: GuardProcess): void => {
    void guard.exited.then((exit) => {
      if (guard === current) died(exit)
    })
  }
  watch(current)
  const restart = async (worker: string): Promise<void> => {
    const old = current
    current = { ...old }
    read = first.digest()
    await old.stop()
    try {
      current = await start(worker, Number(new URL(url).port))
    } catch (error) {
      died(await old.exited)
      throw error
    }
    watch(current)
  }
  return {
    url,
    restart,
    stale: () => first.digest() !== read,
    part: { name: 'guard', exited, stop: () => current.stop() },
  }
}
