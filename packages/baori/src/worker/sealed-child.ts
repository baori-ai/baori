import { fork, type ChildProcess } from 'node:child_process'
import type { Socket } from 'node:net'

import { CallTable } from './call-table.js'
import { sealedEntry, sealedFlags } from './child-flags.js'
import { untilReady } from './child-start.js'
import type { ChildRoute, Fields, Settled, StartMessage } from './messages.js'
import { closing, exitOf, type ChildExit } from './pool/child-streams.js'

export type { ChildExit } from './pool/child-streams.js'

const killAfterMs = 5_000

/** The process holding project code, as the front knows it. */
export interface SealedChild {
  readonly call: (route: ChildRoute, body: Fields) => Promise<Settled>
  readonly alive: () => boolean
  readonly stop: () => Promise<void>
  readonly kill: () => void
  readonly exited: Promise<ChildExit>
}

/** What the child is started on. */
export interface ChildStart {
  readonly scratch: string
  readonly start: StartMessage['start']
  readonly onLog?: (line: string) => void
  /** The one call id this child may answer: it is used for that call only. */
  readonly onlyCall?: number
  /** Takes a message the child sends that is not a reply, with how to answer it; true when taken. */
  readonly onAsk?: (message: unknown, reply: (told: unknown) => void) => boolean
  /** Takes how to kill the child as soon as it is forked, before it is ready. */
  readonly onFork?: (kill: () => void) => void
}

const stderrSocket = (child: ChildProcess): Socket => child.stderr as Socket

function forkSealed({ scratch, start, onLog }: ChildStart): ChildProcess {
  return fork(sealedEntry(), [], {
    execArgv: sealedFlags(start.root, scratch, start.origin),
    env: { TMPDIR: scratch },
    cwd: start.root,
    serialization: 'json',
    stdio: ['ignore', onLog === undefined ? 'ignore' : 'pipe', 'pipe', 'ipc'],
  })
}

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

async function stopChild(child: ChildProcess, closed: Promise<void>): Promise<void> {
  refAll(child)
  if (child.connected) child.disconnect()
  const kill = setTimeout(() => child.kill('SIGKILL'), killAfterMs)
  await closed
  clearTimeout(kill)
}

/** Settles a reply in the table, or hands an ask to whoever answers asks for this child. */
function hearReplies(child: ChildProcess, table: CallTable, onAsk: ChildStart['onAsk']): void {
  const reply = (told: unknown): void => {
    if (child.connected) child.send(told as Fields, () => undefined)
  }
  child.on('message', (message) => {
    if (onAsk?.(message, reply) !== true) table.settle(message)
  })
}

/** Forks the sealed process and waits until it is ready. A dead child is not restarted. */
export async function startSealedChild(request: ChildStart): Promise<SealedChild> {
  const child = forkSealed(request)
  request.onFork?.(() => child.kill('SIGKILL'))
  const closed = closing(child, request.onLog)
  const exited = exitOf(child)
  const table =
    request.onlyCall === undefined ? new CallTable() : new CallTable(request.onlyCall, true)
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
  hearReplies(child, table, request.onAsk)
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
