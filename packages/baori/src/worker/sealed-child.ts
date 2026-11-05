import { fork, type ChildProcess } from 'node:child_process'
import type { Socket } from 'node:net'

import { keepCoverage } from '../project/coverage.js'
import { CallTable } from './call-table.js'
import { sealedEntry, sealedFlags } from './child-flags.js'
import { untilReady } from './child-start.js'
import type { CallRoute, Fields, Settled, StartMessage } from './messages.js'

const killAfterMs = 5_000
const keptStderr = 1 << 26

/** The process holding project code, as the front knows it. */
export interface SealedChild {
  readonly call: (route: CallRoute, body: Fields) => Promise<Settled>
  readonly alive: () => boolean
  readonly stop: () => Promise<void>
  readonly kill: () => void
}

/** What the child is started on. */
export interface ChildStart {
  readonly scratch: string
  readonly start: StartMessage['start']
}

const stderrSocket = (child: ChildProcess): Socket => child.stderr as Socket

function forkSealed({ scratch, start }: ChildStart): ChildProcess {
  return fork(sealedEntry(), [], {
    execArgv: sealedFlags(start.root, scratch),
    env: { TMPDIR: scratch },
    cwd: start.root,
    serialization: 'json',
    stdio: ['ignore', 'ignore', 'pipe', 'ipc'],
  })
}

function unrefAll(child: ChildProcess): void {
  child.unref()
  child.channel?.unref()
  stderrSocket(child).unref()
}

function refAll(child: ChildProcess): void {
  child.ref()
  stderrSocket(child).ref()
}

/** Resolves when the child has exited and its stderr has ended, and passes that stderr on once. */
function closing(child: ChildProcess): Promise<void> {
  let stderr = ''
  child.stderr?.setEncoding('utf8')
  child.stderr?.on('data', (chunk: string) => {
    stderr = (stderr + chunk).slice(-keptStderr)
  })
  const ended = new Promise<void>((resolve) => child.stderr?.once('close', resolve))
  const exited = new Promise<void>((resolve) =>
    child.once('exit', () => {
      resolve()
    }),
  )
  return Promise.all([exited, ended]).then(() => {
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
  const closed = closing(child)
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
  }
}
