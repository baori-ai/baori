import { fork, type ChildProcess } from 'node:child_process'
import type { Socket } from 'node:net'
import type { Readable } from 'node:stream'

import { isCoverageLine, keepCoverage } from '../project/coverage.js'
import { CallTable } from './call-table.js'
import { sealedEntry, sealedFlags } from './child-flags.js'
import { untilReady } from './child-start.js'
import { splitLines } from './line-splitter.js'
import type { CallRoute, Fields, Settled, StartMessage } from './messages.js'

const killAfterMs = 5_000
const keptStderr = 1 << 26

/** The process holding project code, as the front knows it. */
export interface SealedChild {
  readonly call: (route: CallRoute, body: Fields) => Promise<Settled>
  readonly alive: () => boolean
  readonly stop: () => Promise<void>
  readonly kill: () => void
  readonly exited: Promise<ChildExit>
}

/** How the process ended. */
export interface ChildExit {
  readonly code: number | null
  readonly signal: NodeJS.Signals | null
}

/** What the child is started on. */
export interface ChildStart {
  readonly scratch: string
  readonly start: StartMessage['start']
  readonly onLog?: (line: string) => void
}

const stderrSocket = (child: ChildProcess): Socket => child.stderr as Socket

function forkSealed({ scratch, start, onLog }: ChildStart): ChildProcess {
  return fork(sealedEntry(), [], {
    execArgv: sealedFlags(start.root, scratch),
    env: { TMPDIR: scratch },
    cwd: start.root,
    serialization: 'json',
    stdio: ['ignore', onLog === undefined ? 'ignore' : 'pipe', 'pipe', 'ipc'],
  })
}

const exitOf = (child: ChildProcess): Promise<ChildExit> =>
  new Promise((resolve) =>
    child.once('exit', (code, signal) => {
      resolve({ code, signal })
    }),
  )

function unrefAll(child: ChildProcess): void {
  child.unref()
  child.channel?.unref()
  stderrSocket(child).unref()
  ;(child.stdout as Socket | null)?.unref()
}

function refAll(child: ChildProcess): void {
  child.ref()
  stderrSocket(child).ref()
  ;(child.stdout as Socket | null)?.ref()
}

/** Hands each line of a stream to the log, leaving out the child's coverage report. */
function logLines(stream: Readable, onLog: (line: string) => void): Promise<void> {
  const lines = splitLines((line) => {
    if (!isCoverageLine(line)) onLog(line)
  })
  stream.setEncoding('utf8')
  stream.on('data', lines.push)
  return new Promise((resolve) =>
    stream.once('close', () => {
      lines.end()
      resolve()
    }),
  )
}

/** Resolves when the child has exited and its streams have ended, and passes its stderr on once. */
function closing(child: ChildProcess, onLog?: (line: string) => void): Promise<void> {
  let stderr = ''
  child.stderr?.setEncoding('utf8')
  child.stderr?.on('data', (chunk: string) => {
    stderr = (stderr + chunk).slice(-keptStderr)
  })
  const ended = new Promise<void>((resolve) => child.stderr?.once('close', resolve))
  const exited = exitOf(child)
  const logs =
    onLog === undefined
      ? []
      : [child.stdout, child.stderr].flatMap((stream) =>
          stream === null ? [] : [logLines(stream, onLog)],
        )
  return Promise.all([exited, ended, ...logs]).then(() => {
    keepCoverage(stderr)
  })
}

async function stopChild(child: ChildProcess, closed: Promise<void>): Promise<void> {
  refAll(child)
  if (child.connected) child.disconnect()
  const kill = setTimeout(() => child.kill('SIGKILL'), killAfterMs)
  await closed
  clearTimeout(kill)
}

/** Forks the sealed process and waits until it is ready. A dead child is not restarted. */
export async function startSealedChild(request: ChildStart): Promise<SealedChild> {
  const child = forkSealed(request)
  const closed = closing(child, request.onLog)
  const exited = exitOf(child)
  const table = new CallTable()
  child.on('error', () => undefined)
  let alive = true
  child.once('exit', () => {
    alive = false
    table.closeAll()
  })
  try {
    await untilReady(child, { start: request.start })
  } catch (error) {
    await stopChild(child, closed)
    throw error
  }
  child.on('message', (message) => {
    table.settle(message)
  })
  unrefAll(child)
  let stopped: Promise<void> | undefined
  return {
    call: (route, body) => {
      const { id, settled } = table.open()
      if (alive) {
        child.send({ id, route, body }, (error) => {
          if (error !== null) table.settle({ id, noAnswer: true })
        })
      }
      return settled
    },
    alive: () => alive,
    stop: () => (stopped ??= stopChild(child, closed)),
    kill: () => {
      child.kill('SIGKILL')
    },
    exited,
  }
}
