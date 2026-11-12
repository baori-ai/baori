import { existsSync, mkdtempSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import type { Plan } from '../packages/contract/src/index.js'
import { startGuard, type Guard, type StreamEvent, type Until } from './worker-guard.js'

const baori = join(dirname(fileURLToPath(import.meta.url)), '..', 'packages', 'baori')

export type { StreamEvent } from './worker-guard.js'

function newest(dir: string): number {
  return Math.max(
    ...readdirSync(dir, { withFileTypes: true, recursive: true })
      .filter((entry) => entry.isFile())
      .map((entry) => statSync(join(entry.parentPath, entry.name)).mtimeMs),
  )
}

/** Refuses a missing or stale dist: the tests here run what was built, and a stale one passes on old code. */
export function requireFreshDist(): void {
  const dist = join(baori, 'dist')
  const fresh =
    existsSync(join(dist, 'worker', 'index.js')) && newest(dist) >= newest(join(baori, 'src'))
  if (!fresh) {
    throw new Error('packages/baori/dist is missing or older than src. Run npm run build first.')
  }
}

/** A running worker. */
export interface RunningWorker {
  readonly url: string
  readonly stop: () => Promise<void>
}

/** The framework as an application imports it: from dist, one instance with its worker. */
export interface Framework {
  readonly compileAgent: (options: { root: string; agent: string }) => Promise<Plan>
  readonly startWorker: (options: {
    root: string
    plan: Plan
    port: number
  }) => Promise<RunningWorker>
}

export async function framework(): Promise<Framework> {
  requireFreshDist()
  const { compileAgent } = (await import('../packages/baori/dist/index.js')) as unknown as Framework
  const { startWorker } =
    (await import('../packages/baori/dist/worker/index.js')) as unknown as Framework
  return { compileAgent, startWorker }
}

/** A real worker and a real guard on one compiled plan, both on free ports. */
export interface Rig {
  readonly plan: Plan
  readonly worker: RunningWorker
  readonly guard: Guard
  readonly stop: () => Promise<void>
}

/** Starts a rig on a project's agent; an edit changes the plan the guard is given, not the worker's. */
export async function startRig(
  { root, agent }: { root: string; agent: string },
  edit: (plan: Plan) => Plan = (plan) => plan,
): Promise<Rig> {
  const { compileAgent, startWorker } = await framework()
  const plan = await compileAgent({ root, agent })
  const worker = await startWorker({ root, plan, port: 0 })
  const plans = mkdtempSync(join(tmpdir(), 'baori-plans-'))
  writeFileSync(join(plans, `${agent}.json`), JSON.stringify(edit(plan)))
  const guard = await startGuard(plans, worker.url, root)
  return {
    plan,
    worker,
    guard,
    stop: async () => {
      await guard.stop()
      await worker.stop()
    },
  }
}

/** A run's last event has gone out. */
export const finished: Until = (seen: readonly StreamEvent[]) =>
  seen.some((event) => event.type === 'RUN_FINISHED' || event.type === 'RUN_ERROR')

/** A loopback listener that counts who connects, for proving nothing left the process. */
export async function startCanary(): Promise<{
  port: number
  count: () => number
  stop: () => void
}> {
  let connections = 0
  const server = createServer((socket) => {
    connections += 1
    socket.destroy()
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  return {
    port: (server.address() as AddressInfo).port,
    count: () => connections,
    stop: () => {
      server.close()
    },
  }
}
