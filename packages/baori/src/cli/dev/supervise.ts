import { devPartDied } from '../../errors/cli.js'
import type { ChildExit } from '../../worker/index.js'
import type { Signals } from './signals.js'

/** How long a child's exit by signal waits for dev's own signal: on a terminal's Ctrl+C both arrive. */
export const settleMs = 500

/** One process dev runs. */
export interface Part {
  readonly name: 'worker' | 'guard'
  readonly exited: Promise<ChildExit>
  readonly stop: () => Promise<void>
}

const how = ({ code, signal }: ChildExit): string =>
  signal === null ? `exit code ${String(code)}` : `signal ${signal}`

interface Died {
  readonly part: Part
  readonly exit: ChildExit
}

/** The worker first, then the guard: the guard's calls to a stopping worker are its last. */
export async function stopInOrder(worker: Part, guard: Part): Promise<void> {
  await worker.stop()
  await guard.stop()
}

/**
 * Waits until a signal or the first process to exit, stops both in order, and says how dev ends. A
 * child killed by a signal is a stop only when dev hears that signal too within settleMs; otherwise
 * it died, and dev names it. A guard exit is never dev's own signal, since the guard has its own group.
 */
export async function supervise(worker: Part, guard: Part, signals: Signals): Promise<number> {
  const watch = ({ exited }: Part, part: Part): Promise<Died> =>
    exited.then((exit) => ({ part, exit }))
  const first = await Promise.race([
    signals.stopped.then(() => undefined),
    watch(worker, worker),
    watch(guard, guard),
  ])
  if (first !== undefined && first.exit.signal !== null) await signals.within(settleMs)
  await stopInOrder(worker, guard)
  if (first === undefined || signals.received()) return 0
  throw devPartDied(first.part.name, how(first.exit))
}
