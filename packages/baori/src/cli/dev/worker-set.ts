import type { ChildExit, RunningWorker } from '../../worker/index.js'
import type { Part } from './supervise.js'
import { devBearer } from './dev-key.js'

/** One worker as GET /api/workers shows it. */
interface WorkerRow {
  readonly generation: number
  readonly current: boolean
  readonly liveRuns: number
}

/**
 * Every worker dev runs, by the generation the guard gave it, since a port can come back to a later
 * worker. An old one stays until its runs end, and any that dies uninvited ends dev.
 */
export interface WorkerSet {
  readonly add: (worker: RunningWorker, generation: number) => void
  /** Takes a worker as the only one: a guard that started again counts its workers from the first. */
  readonly replace: (worker: RunningWorker) => Promise<void>
  readonly retire: (rows: readonly WorkerRow[]) => Promise<void>
  readonly count: () => number
  readonly part: Part
}

export function workerSetOf(first: RunningWorker): WorkerSet {
  const running = new Map<number, RunningWorker>()
  let died: (exit: ChildExit) => void = () => undefined
  const exited = new Promise<ChildExit>((resolve) => {
    died = resolve
  })
  const add: WorkerSet['add'] = (worker, generation) => {
    running.set(generation, worker)
    void worker.exited.then((exit) => {
      if (running.has(generation)) died(exit)
    })
  }
  const stopOne = async (generation: number): Promise<void> => {
    const worker = running.get(generation)
    running.delete(generation)
    await worker?.stop()
  }
  add(first, 0)
  return {
    add,
    replace: async (worker) => {
      await Promise.all([...running.keys()].map(stopOne))
      add(worker, 0)
    },
    count: () => running.size,
    retire: async (rows) => {
      const done = rows.filter(({ current, liveRuns }) => !current && liveRuns === 0)
      await Promise.all(done.map(({ generation }) => stopOne(generation)))
    },
    part: {
      name: 'worker',
      exited,
      stop: async () => {
        await Promise.all([...running.keys()].map(stopOne))
      },
    },
  }
}

/** Reads the guard's list and stops every old worker with no live run. A guard that does not answer is left to the next tick. */
export async function retireDone(guardUrl: string, set: WorkerSet): Promise<void> {
  const answer = await fetch(`${guardUrl}/api/workers`, { headers: devBearer }).catch(
    () => undefined,
  )
  if (answer?.ok !== true) return
  const { workers } = (await answer.json()) as { workers: readonly WorkerRow[] }
  await set.retire(workers)
}
