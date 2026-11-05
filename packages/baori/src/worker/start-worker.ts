import { mkdtempSync, realpathSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

import { walkPlan, type Plan } from '@baori/contract'

import { workerHostNotLocal } from '../errors/worker.js'
import { fakeSnapshot, workerStarted, workerStopped } from '../testing/registry.js'
import { startFront, type Front } from './http-server.js'
import { isLocalHost, urlHost } from './local-host.js'
import { startSealedChild, type SealedChild } from './sealed-child.js'

const defaultHost = '127.0.0.1'
const defaultPort = 4318

/** Where a worker runs and on which one compiled plan. */
export interface WorkerOptions {
  readonly root: string
  readonly plan: Plan
  readonly host?: string
  readonly port?: number
}

/** A running worker: its real address, and how to stop it. */
export interface RunningWorker {
  readonly url: string
  readonly stop: () => Promise<void>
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
 * Runs an agent's project code for the guard: a front in this process holds the socket, and a sealed
 * process holds the code, with no network, no child process and no write outside one scratch folder.
 */
export async function startWorker(options: WorkerOptions): Promise<RunningWorker> {
  const host = options.host ?? defaultHost
  if (!isLocalHost(host)) throw workerHostNotLocal(host)
  const fakes = fakeSnapshot()
  const writes = writesOf(options.plan)
  let child: SealedChild | undefined
  const front = await startFront({
    host,
    port: options.port ?? defaultPort,
    isWrite: (path) => writes.has(path),
    child: () => runningChild(child),
  })
  const scratch = makeScratch()
  const dropScratch = (): void => {
    rmSync(scratch, { recursive: true, force: true })
  }
  const leaveNothing = (): void => {
    child?.kill()
    dropScratch()
  }
  process.once('exit', leaveNothing)
  const forget = (): void => {
    process.off('exit', leaveNothing)
    dropScratch()
  }
  try {
    const root = resolve(options.root)
    child = await startSealedChild({ scratch, start: { root, plan: options.plan, fakes } })
  } catch (error) {
    await front.close()
    forget()
    throw error
  }
  workerStarted()
  return {
    url: `http://${urlHost(host)}:${String(front.port)}`,
    stop: stopping({ front, child, forget }),
  }
}
