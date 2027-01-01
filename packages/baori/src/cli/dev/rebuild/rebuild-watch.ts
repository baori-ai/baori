import { join } from 'node:path'

import { plansFolder } from '../../build/plans-folder.js'
import type { Io } from '../../io.js'
import type { GuardSlot } from './guard-slot.js'
import { landingOf, plansFingerprint, watchLanded } from '../landed-plans.js'
import { nextWorker } from '../next-worker.js'
import { sourceBuilds } from './sources.js'
import { retireDone, type WorkerSet } from '../worker-set.js'

/** What dev started on: the plans on disk after its build, and the config it built from. */
interface Baseline {
  readonly plans: string
  /** Read before that build, so an edit made while it ran still counts as a change. */
  readonly sources: string
}

/** The plans as they are now. */
export const plansNow = (root: string): string => plansFingerprint(join(root, plansFolder))

/** What a rebuild watch needs: the project, what it started on, the samples, and the guard and its workers. */
export interface RebuildWatch {
  readonly root: string
  readonly baseline: Baseline
  readonly samples: string
  readonly io: Io
  readonly guard: GuardSlot
  readonly set: WorkerSet
  readonly live: boolean
}

const liveNeedsRestart =
  'The config this live run started on has changed, and dev checks every key before it goes live. ' +
  'New plans land, but the connections, models and approvers stay as they were: stop baori dev and start it again to use the new ones.'

/**
 * Watches the config and the plans folder while dev runs. A change of config is built at once, and any build that
 * lands gets a new worker. A build that changed what the guard reads at its start starts the guard again too, except
 * on a live run, where a person starts dev again so its keys are checked first.
 */
export function watchRebuilds(watch: RebuildWatch): () => Promise<void> {
  const { root, guard, set, io, samples, live, baseline } = watch
  const guardUrl = guard.url
  const onLanded = (lastTry: boolean): Promise<'done' | 'again'> => {
    const stale = guard.stale()
    if (stale && live) io.err(liveNeedsRestart)
    const restart = async (worker: Parameters<WorkerSet['replace']>[0]): Promise<void> => {
      await guard.restart(worker.url)
      await set.replace(worker)
    }
    const stage = { root, guardUrl, samples, io, onSwapped: set.add }
    return nextWorker({ ...stage, ...(stale && !live && { restart }) }, lastTry)
  }
  return watchLanded(
    {
      before: sourceBuilds(root, baseline.sources),
      landed: landingOf(() => plansNow(root), baseline.plans),
      onLanded,
      afterTick: () => retireDone(guardUrl, set),
    },
    (error) => {
      io.err(error instanceof Error ? error.message : String(error))
    },
  )
}
