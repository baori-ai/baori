import { execFileSync, spawn, spawnSync, type ChildProcess } from 'node:child_process'
import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

import { requireFreshDist, type StreamEvent } from './worker-harness.js'

export const repo = fileURLToPath(new URL('..', import.meta.url))
export const bin = join(repo, 'packages/baori/bin/baori.js')
export const shop = join(repo, 'examples/acme-shop')
const waitLimitMs = 90_000
const lastLine = '/api/approvals/<approvalId>'

/** The header every call to a dev guard carries: the dev key, which a fakes guard accepts. */
export const devHeaders: Readonly<Record<string, string>> = { authorization: 'Bearer DEV_KEY' }

/** A GET to a dev guard, with the dev key. */
export const keyed: RequestInit = { headers: devHeaders }

/** How a process ended. */
interface Ended {
  readonly code: number | null
  readonly signal: NodeJS.Signals | null
}

/** One running baori dev, read from outside, as a person's terminal reads it. */
export interface Dev {
  /** The project this dev runs in: the folder asked for, or a fresh copy of Acme Shop. */
  readonly root: string
  readonly child: ChildProcess
  readonly ended: Promise<Ended>
  readonly lines: () => readonly string[]
  readonly waitFor: (part: string) => Promise<void>
  readonly serving: () => Promise<void>
  readonly value: (pattern: RegExp) => string
}

/** A way to start dev: the bin by default, through npm when asked, its own group when detached. */
export interface DevStart {
  readonly cwd?: string
  readonly args?: readonly string[]
  readonly env?: NodeJS.ProcessEnv
  readonly detached?: boolean
  readonly npm?: boolean
  readonly binary?: string
}

/** Every shop copy made, removed when the test process ends. */
const copies = new Set<string>()

process.once('exit', () => {
  for (const root of copies) rmSync(root, { recursive: true, force: true })
})

/** What a build or a run wrote in a project, never copied: the built files and the store folder. */
const written = /^(?:\.baori|storage)(?:\/|$)/u

/**
 * A fresh copy of Acme Shop beside it, with no build output and no storage folder, so each dev run
 * opens its own embedded store and no run leaks from one dev run into the next.
 */
export function shopCopy(): string {
  const root = mkdtempSync(join(repo, 'examples', 'tmp-shop-'))
  copies.add(root)
  cpSync(shop, root, { recursive: true, filter: (from) => !written.test(relative(shop, from)) })
  return root
}

function spawned(start: DevStart, cwd: string): ChildProcess {
  const [command, args]: [string, string[]] =
    start.npm === true
      ? ['npm', ['run', 'dev']]
      : [process.execPath, [start.binary ?? bin, 'dev', ...(start.args ?? [])]]
  return spawn(command, args, {
    cwd,
    env: start.env ?? process.env,
    detached: start.detached ?? false,
    stdio: ['ignore', 'pipe', 'pipe'],
  })
}

const running = new Set<ChildProcess>()

/** Stops whatever a failed test left running, so one failure does not hold the whole file open. */
export function stopLeftovers(): void {
  for (const child of running) child.kill('SIGINT')
}

function waiter(text: () => string, seen: Set<() => void>) {
  return (part: string): Promise<void> =>
    new Promise((resolve, reject) => {
      const limit = setTimeout(() => {
        reject(new Error(`no line with ${part} in:\n${text()}`))
      }, waitLimitMs)
      const check = (): void => {
        if (!text().includes(part)) return
        clearTimeout(limit)
        seen.delete(check)
        resolve()
      }
      seen.add(check)
      check()
    })
}

export function startDev(start: DevStart = {}): Dev {
  requireFreshDist()
  const root = start.cwd ?? shopCopy()
  const child = spawned(start, root)
  running.add(child)
  let text = ''
  const seen = new Set<() => void>()
  const heard = (chunk: string): void => {
    text += chunk
    for (const check of seen) check()
  }
  child.stdout?.setEncoding('utf8').on('data', heard)
  child.stderr?.setEncoding('utf8').on('data', heard)
  const ended = new Promise<Ended>((resolve) => {
    child.once('exit', (code, signal) => {
      running.delete(child)
      resolve({ code, signal })
    })
  })
  const waitFor = waiter(() => text, seen)
  return {
    root,
    child,
    ended,
    waitFor,
    lines: () => text.split('\n'),
    serving: () => waitFor(lastLine),
    value: (pattern) => {
      const found = pattern.exec(text)?.[1]
      if (found === undefined) throw new Error(`nothing matches ${String(pattern)} in:\n${text}`)
      return found
    },
  }
}

/** The pids under a process now. This records them once: each one's end is then read by pid. */
export function pidsUnder(root: number): number[] {
  const table = execFileSync('ps', ['-A', '-o', 'pid=,ppid='], { encoding: 'utf8' })
    .trim()
    .split('\n')
    .map((line) => line.trim().split(/\s+/).map(Number) as [number, number])
  const under = (parent: number): number[] =>
    table.filter(([, ppid]) => ppid === parent).flatMap(([pid]) => [pid, ...under(pid)])
  return under(root)
}

/** Whether a pid has gone, or lingers only unreaped as a zombie. */
export function isGone(pid: number): boolean {
  const state = spawnSync('ps', ['-o', 'stat=', '-p', String(pid)], { encoding: 'utf8' }).stdout
  return state.trim() === '' || state.trim().startsWith('Z')
}

/** The events of a run, up to the first one the wait is satisfied with. */
export async function eventsUntil(
  url: string,
  until: (seen: readonly StreamEvent[]) => boolean,
): Promise<StreamEvent[]> {
  const stopping = new AbortController()
  const limit = AbortSignal.any([stopping.signal, AbortSignal.timeout(waitLimitMs)])
  const response = await fetch(url, { signal: limit, headers: devHeaders })
  const reader = response.body?.pipeThrough(new TextDecoderStream()).getReader()
  let text = ''
  for (;;) {
    const part = await reader?.read()
    text += part?.value ?? ''
    const seen = text
      .slice(0, text.lastIndexOf('\n\n') + 1)
      .split('\n')
      .filter((line) => line.startsWith('data: '))
      .map((line) => JSON.parse(line.slice('data: '.length)) as StreamEvent)
    if (until(seen) || part === undefined || part.done) {
      stopping.abort()
      return seen
    }
  }
}

export const printedCommand = (dev: Dev, part: string): string =>
  (dev.lines().find((line) => line.includes('curl') && line.includes(part)) ?? '').trim()

/** Runs a printed command through sh, as it is printed. */
export const throughShell = (command: string): string =>
  execFileSync('sh', ['-c', command], { encoding: 'utf8' })
