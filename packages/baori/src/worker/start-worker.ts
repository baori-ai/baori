import { mkdirSync, mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

import { walkPlan, type Plan } from '@baori/contract'

import { workerHostNotLocal, workerPlansChoice } from '../errors/worker.js'
import { fakeSnapshot, workerStarted, workerStopped } from '../testing/registry.js'
import { startFront, type Front } from './http-server.js'
import { isLocalHost, urlHost } from './local-host.js'
import { startOnePerCall } from './pool/one-per-call.js'
import { snapshotProject } from './pool/snapshot.js'
import type { ChildExit, SealedChild } from './sealed-child.js'

const defaultHost = '127.0.0.1'
const defaultPort = 4318

/** Where a worker runs and on which compiled plans: give plan or plans, exactly one. */
export interface WorkerOptions {
  readonly root: string
  readonly plan?: Plan
  readonly plans?: readonly Plan[]
  readonly host?: string
  readonly port?: number
  /** Takes each line the sealed process prints. With none, its stdout goes nowhere. */
  readonly onLog?: (line: string) => void
}

/** A running worker: its real address, how to stop it, and how its sealed process ended. */
export interface RunningWorker {
  readonly url: string
  readonly stop: () => Promise<void>
  readonly exited: Promise<ChildExit>
}

const runningChild = (child: SealedChild | undefined): SealedChild => {
  if (child === undefined) throw new Error('the sealed process is not ready')
  return child
}

function writesOf(plan: Plan): ReadonlySet<string> {
  const writes = new Set<string>()
  walkPlan(plan, (step, path) => {
    if (step.kind === 'tool' && step.access === 'write') writes.add(path)
  })
  return writes
}

function plansOf({ plan, plans }: WorkerOptions): readonly Plan[] {
  if (plan !== undefined && plans === undefined) return [plan]
  if (plan === undefined && plans !== undefined && plans.length > 0) return plans
  throw workerPlansChoice()
}

/** One scratch folder by its real path: on macOS /var is /private/var, and the permission model reads the real one. */
const makeScratch = (): string => realpathSync(mkdtempSync(join(tmpdir(), 'baori-worker-')))

function stopping(parts: {
  front: Front
  child: SealedChild
  forget: () => void
}): () => Promise<void> {
  let stopped: Promise<void> | undefined
  const stop = async (): Promise<void> => {
    await parts.front.close()
    await parts.child.stop()
    parts.forget()
    workerStopped()
  }
  return () => (stopped ??= stop())
}

/**
 * The folder of one worker, gone at exit with the process it was made for: the scratch its
 * children may write and, beside it, the project snapshot they read.
 */
function holdScratch(kill: () => void): { scratch: string; snapshot: string; forget: () => void } {
  const folder = makeScratch()
  const scratch = join(folder, 'scratch')
  mkdirSync(scratch)
  const dropScratch = (): void => {
    rmSync(folder, { recursive: true, force: true })
  }
  const leaveNothing = (): void => {
    kill()
    dropScratch()
  }
  process.once('exit', leaveNothing)
  const forget = (): void => {
    process.off('exit', leaveNothing)
    dropScratch()
  }
  return { scratch, snapshot: join(folder, 'project'), forget }
}

/**
 * Runs an agent's project code for the guard: a front in this process holds the socket, and each
 * call runs in its own sealed process, used once, with no network, no child process and no write
 * outside one scratch folder. Fake state lives in one sealed fake host. Every child is forked from a
 * snapshot of the project taken at start, so the worker keeps its code after a rebuild.
 */
export async function startWorker(options: WorkerOptions): Promise<RunningWorker> {
  const host = options.host ?? defaultHost
  if (!isLocalHost(host)) throw workerHostNotLocal(host)
  const plans = plansOf(options)
  const fakes = fakeSnapshot()
  const writes = new Map(plans.map((plan) => [plan.agent, writesOf(plan)]))
  let child: SealedChild | undefined
  const front = await startFront({
    host,
    port: options.port ?? defaultPort,
    isWrite: (agent, path) => writes.get(agent)?.has(path) === true,
    child: () => runningChild(child),
  })
  const { scratch, snapshot, forget } = holdScratch(() => child?.kill())
  try {
    const origin = realpathSync(resolve(options.root))
    const start = { root: snapshotProject(origin, snapshot), origin, plans, fakes }
    child = await startOnePerCall({
      scratch,
      start,
      ...(options.onLog === undefined ? {} : { onLog: options.onLog }),
    })
  } catch (error) {
    await front.close()
    forget()
    throw error
  }
  workerStarted()
  return {
    url: `http://${urlHost(host)}:${String(front.port)}`,
    stop: stopping({ front, child, forget }),
    exited: child.exited,
  }
}
