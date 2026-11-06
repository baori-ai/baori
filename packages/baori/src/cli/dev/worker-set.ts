import type { ChildExit, RunningWorker } from '../../worker/index.js'
import type { Part } from './supervise.js'

/** One worker as GET /api/workers shows it. */
export interface WorkerRow {
  readonly address: string
  readonly current: boolean
  readonly liveRuns: number
}

/** Every worker dev runs: an old one stays until its runs end, and any that dies uninvited ends dev. */
export interface WorkerSet {
  readonly add: (worker: RunningWorker) => void
  readonly retire: (rows: readonly WorkerRow[]) => Promise<void>
  readonly count: () => number
  readonly part: Part
}

export function workerSetOf(first: RunningWorker): WorkerSet {
  const running = new Map<string, RunningWorker>()
  let died: (exit: ChildExit) => void = () => undefined
  const exited = new Promise<ChildExit>((resolve) => {
    died = resolve
  })
  const add = (worker: RunningWorker): void => {
    running.set(worker.url, worker)
    void worker.exited.then((exit) => {
      if (running.has(worker.url)) died(exit)
    })
  }
  const stopOne = async (worker: RunningWorker): Promise<void> => {
    running.delete(worker.url)
    await worker.stop()
  }
  add(first)
  return {
    add,
    count: () => running.size,
    retire: async (rows) => {
      const done = rows.filter(({ current, liveRuns }) => !current && liveRuns === 0)
      const workers = done.flatMap(({ address }) => running.get(address) ?? [])
      await Promise.all(workers.map(stopOne))
    },
    part: {
      name: 'worker',
      exited,
      stop: async () => {
        await Promise.all([...running.values()].map(stopOne))
      },
    },
  }
}

/** Reads the guard's list and stops every old worker with no live run. A guard that does not answer is left to the next tick. */
export async function retireDone(guardUrl: string, set: WorkerSet): Promise<void> {
  const answer = await fetch(`${guardUrl}/api/workers`).catch(() => undefined)
  if (answer?.ok !== true) return
  const { workers } = (await answer.json()) as { workers: readonly WorkerRow[] }
  await set.retire(workers)
}
