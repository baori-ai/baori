import { spawn, type ChildProcess } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { goTempEnvironment } from '../config.js'
import { goMissing, guardStopped, runtimeMissing } from '../errors/cli.js'
import type { ChildExit } from '../worker/index.js'
import { splitLines } from '../worker/line-splitter.js'

const killAfterMs = 5_000
const runtime = fileURLToPath(new URL('../../../../runtime', import.meta.url))
const guardModule = /^module\s+github\.com\/baori-ai\/baori\/runtime\s*$/m

/** The binary being built and where: a private scratch folder, and a signal that ends the build. */
export interface GuardBuild {
  readonly scratch: string
  readonly signal?: AbortSignal
  readonly runtimeFolder?: string
  /** Go build tags; only a test passes testclock, through the buildGuard seam. */
  readonly tags?: readonly string[]
}

/** A running guard. */
export interface GuardProcess {
  readonly url: string
  readonly exited: Promise<ChildExit>
  readonly stop: () => Promise<void>
}

/** How to start one, on a port of 127.0.0.1 and in fakes mode only. */
export interface GuardStart {
  readonly binary: string
  readonly port: number
  readonly plans: string
  /** The compiled ways in, read beside the plans. */
  readonly entries: string
  /** The hashed keys baori key:create writes. */
  readonly keys: string
  readonly worker: string
  readonly view?: string
  readonly samples?: string
  readonly onLog: (line: string) => void
  readonly signal?: AbortSignal
}

/** A child that never started has no pid, and a kill of 0 would reach this process's own group. */
function killGroup({ pid }: ChildProcess): void {
  if (pid === undefined) return
  try {
    process.kill(-pid, 'SIGKILL')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error
  }
}

/** Runs the work when the signal fires, or now when it already has. */
function onAbort(signal: AbortSignal | undefined, work: () => void): () => void {
  if (signal?.aborted === true) work()
  signal?.addEventListener('abort', work)
  return () => {
    signal?.removeEventListener('abort', work)
  }
}

const exitOf = (child: ChildProcess): Promise<ChildExit> =>
  new Promise((resolve) =>
    child.once('exit', (code, signal) => {
      resolve({ code, signal })
    }),
  )

/** The guard's own words, or how it ended when it said nothing. */
const saidBy = (said: readonly string[], { code, signal }: ChildExit): string =>
  said.join(' ').trim() || `it ended with ${signal ?? String(code)}`

/** From an install, the path above lands on the project's own runtime folder, so its go.mod must name Baori's. */
function holdsTheGuard(folder: string): boolean {
  const file = join(folder, 'go.mod')
  return existsSync(file) && guardModule.test(readFileSync(file, 'utf8'))
}

/** Builds the guard into the scratch folder, with cwd at the runtime folder and never the current directory. */
export async function buildGuard(build: GuardBuild): Promise<string> {
  const cwd = build.runtimeFolder ?? runtime
  if (!holdsTheGuard(cwd)) throw runtimeMissing()
  const binary = join(build.scratch, 'guard')
  const tags = build.tags === undefined ? [] : ['-tags', build.tags.join(',')]
  const child = spawn('go', ['build', ...tags, '-o', binary, './cmd/guard'], {
    cwd,
    detached: true,
    env: goTempEnvironment(build.scratch),
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const said: string[] = []
  child.stderr.setEncoding('utf8')
  child.stderr.on('data', (chunk: string) => said.push(chunk))
  const forget = onAbort(build.signal, () => {
    killGroup(child)
  })
  const absent = new Promise<never>((_, reject) => {
    child.once('error', () => {
      reject(goMissing())
    })
  })
  const exit = await Promise.race([exitOf(child), absent])
  forget()
  if (exit.code !== 0) throw guardStopped(saidBy(said, exit))
  return binary
}

/** The address the guard says it serves on, read from one line of its log. */
export const addressIn = (line: string): string | undefined => /addr=(\S+)/.exec(line)?.[1]

function logOf(guard: ChildProcess, onLine: (line: string) => void): void {
  for (const stream of [guard.stdout, guard.stderr]) {
    const lines = splitLines(onLine)
    stream?.setEncoding('utf8')
    stream?.on('data', lines.push)
    stream?.once('end', lines.end)
  }
}

function stopping(guard: ChildProcess, exited: Promise<ChildExit>): () => Promise<void> {
  let stopped: Promise<void> | undefined
  const stop = async (): Promise<void> => {
    const kill = setTimeout(() => {
      killGroup(guard)
    }, killAfterMs)
    if (guard.exitCode === null && guard.signalCode === null) guard.kill('SIGTERM')
    await exited
    clearTimeout(kill)
  }
  return () => (stopped ??= stop())
}

const viewFlags = ({ view, samples }: GuardStart): string[] => [
  ...(view === undefined ? [] : ['--view', view]),
  ...(samples === undefined ? [] : ['--samples', samples]),
]

/**
 * Spawns the binary itself, in its own group, so a terminal's Ctrl+C cannot reach it before the
 * worker has stopped. An exit hook kills it for as long as it runs. It never passes --allow-remote.
 */
export function startGuardProcess(start: GuardStart): Promise<GuardProcess> {
  const args = ['serve', '--mode', 'fakes', '--addr', `127.0.0.1:${String(start.port)}`]
  const places = ['--plans', start.plans, '--entries', start.entries, '--keys', start.keys]
  const worker = ['--worker', start.worker]
  const guard = spawn(start.binary, [...args, ...places, ...worker, ...viewFlags(start)], {
    detached: true,
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  const exited = exitOf(guard)
  const stop = stopping(guard, exited)
  const kill = (): void => {
    killGroup(guard)
  }
  process.once('exit', kill)
  void exited.then(() => process.off('exit', kill))
  return new Promise((resolve, reject) => {
    const said: string[] = []
    logOf(guard, (line) => {
      said.push(line)
      start.onLog(line)
      const address = addressIn(line)
      if (address === undefined) return
      resolve({ url: `http://${address}`, exited, stop })
    })
    guard.once('error', () => {
      reject(guardStopped('its binary could not start'))
    })
    onAbort(start.signal, () => {
      void stop().then(() => {
        reject(guardStopped('baori dev was asked to stop'))
      })
    })
    void exited.then((exit) => {
      reject(guardStopped(saidBy(said, exit)))
    })
  })
}
