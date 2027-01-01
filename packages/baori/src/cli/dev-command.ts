import { mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { startWorker, type RunningWorker } from '../worker/index.js'
import { startDevState } from '../state/dev-state.js'
import { devBanner } from './dev/banner.js'
import { printBuilt } from './build-command.js'
import { buildProject, type Built } from './build/build-project.js'
import { buildsFromSource } from './program/home.js'
import { buildGuard, startGuardProcess, type GuardBuild } from './guard-process.js'
import type { Io } from './io.js'
import { guardFiles, plansFolder } from './build/plans-folder.js'
import { projectSamples, startChoiceOf, writeSamples, type StartChoice } from './dev/samples.js'
import { viewPart } from './dev/view-bundle.js'
import { guardSlotOf, type GuardSlot } from './dev/rebuild/guard-slot.js'
import { guardFilesDigest, sourcesFingerprint } from './dev/rebuild/sources.js'
import { plansNow, watchRebuilds, type RebuildWatch } from './dev/rebuild/rebuild-watch.js'
import { goLive, showDoctor, type LiveStart } from './dev/live.js'
import { printLiveTools } from './doctor/doctor-tools.js'
import { watchSignals, type Signals } from './dev/signals.js'
import { settleMs, stopInOrder, supervise } from './dev/supervise.js'
import { workerSetOf, type WorkerSet } from './dev/worker-set.js'

/** What baori dev was asked for. */
export interface DevFlags {
  readonly port: number
  readonly live?: boolean
}

/** The one boundary a test replaces: how the guard's binary is made. */
export interface DevSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
}

interface Stage {
  readonly flags: DevFlags
  readonly io: Io
  readonly seams: DevSeams
  readonly scratch: string
  readonly signals: Signals
  readonly binary: string
  readonly start: StartChoice
  readonly baseline: RebuildWatch['baseline']
  readonly live?: LiveStart
}

const samplesFolder = (scratch: string): string => join(scratch, 'samples')

/** What the rebuild watch of a dev run reads. */
const rebuildWatchOf = (
  stage: Stage,
  built: Built,
  guard: { readonly guard: GuardSlot; readonly set: WorkerSet },
): RebuildWatch => ({
  root: built.project.root,
  baseline: stage.baseline,
  samples: samplesFolder(stage.scratch),
  io: stage.io,
  live: stage.live !== undefined,
  ...guard,
})

/** Starts the guard on the files of the build, once now and again when a change of config asks for it. */
function guardOf(stage: Stage, root: string, worker: string): Promise<GuardSlot> {
  const { flags, io, signals, live } = stage
  const start = (at: string, port: number) =>
    startGuardProcess({
      binary: stage.binary,
      port,
      plans: join(root, plansFolder),
      ...guardFiles(root),
      worker: at,
      samples: samplesFolder(stage.scratch),
      ...viewPart(),
      ...(live && { live }),
      signal: signals.abort,
      onLog: (line) => {
        io.out(line.startsWith('guard:') ? line : `guard: ${line}`)
      },
    })
  const digest = (): string => guardFilesDigest(root, live !== undefined)
  return guardSlotOf(start, { worker, port: flags.port, digest })
}

/** Runs the guard beside a started worker, prints the block and holds both until the end. */
async function beside(stage: Stage, worker: RunningWorker, built: Built): Promise<number> {
  const { io, signals } = stage
  const set = workerSetOf(worker)
  const guard = await guardOf(stage, built.project.root, worker.url)
  const guardPart = guard.part
  if (signals.received()) {
    await stopInOrder(set.part, guardPart)
    return 0
  }
  io.out(
    devBanner(built, guard.url, { start: stage.start, liveTools: stage.live?.tools !== undefined }),
  )
  const stopWatching = watchRebuilds(rebuildWatchOf(stage, built, { guard, set }))
  const stopState = await startDevState({ root: built.project.root, say: io.err })
  const part = {
    ...set.part,
    stop: async () => {
      stopState()
      await stopWatching()
      await set.part.stop()
    },
  }
  return supervise(part, guardPart, signals)
}

async function serve(stage: Omit<Stage, 'binary' | 'start' | 'baseline'>): Promise<number> {
  const { io, seams, scratch, signals } = stage
  const sources = sourcesFingerprint(io.cwd)
  const built = await buildProject(io.cwd)
  const baseline = { sources, plans: plansNow(built.project.root) }
  printBuilt(built.agents, io)
  showDoctor(built.project.root, stage.flags.live === true, io)
  const asked = { plans: built.plans, liveTools: built.project.config.dev?.liveTools === true }
  const live = stage.flags.live === true ? goLive(built.project.root, asked, io) : undefined
  const start = startChoiceOf(built.project)
  writeSamples(projectSamples(built.project), samplesFolder(scratch))
  if (signals.received()) return 0
  if (buildsFromSource()) io.out('Building the guard. The first build can take a minute.')
  const binary = await seams.buildGuard({ scratch, signal: signals.abort })
  if (signals.received()) return 0
  if (live?.tools) printLiveTools(io, binary, { root: built.project.root, granted: live.tools })
  const onLog = (line: string): void => {
    io.out(`worker: ${line}`)
  }
  const { project, plans } = built
  const worker = await startWorker({ root: project.root, plans, port: 0, onLog })
  try {
    return await beside({ ...stage, binary, start, baseline, ...(live && { live }) }, worker, built)
  } finally {
    await worker.stop()
  }
}

/**
 * baori dev: builds, then runs the worker and the guard until a signal or a crash of either. No
 * process and no scratch folder outlives it, and a stop from a signal exits 0 at any point.
 */
export async function devCommand(
  flags: DevFlags,
  io: Io,
  seams: DevSeams = { buildGuard },
): Promise<number> {
  const signals = watchSignals()
  const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-dev-')))
  const leave = (): void => {
    rmSync(scratch, { recursive: true, force: true })
  }
  process.once('exit', leave)
  try {
    return await serve({ flags, io, seams, scratch, signals })
  } catch (error) {
    if (await signals.within(settleMs)) return 0
    throw error
  } finally {
    leave()
    process.off('exit', leave)
    signals.dispose()
  }
}
