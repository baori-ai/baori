import type { ChildProcess } from 'node:child_process'

import { BuildError } from '../errors/BuildError.js'
import { catalogCodes, type CatalogCode } from '../errors/codes.js'
import { workerStartFailed } from '../errors/worker.js'
import type { StartMessage, StartingMessage } from './messages.js'

const heardWithinMs = 30_000

function refusalOf({ code, message }: { code: string; message: string }): BuildError {
  const known = catalogCodes.includes(code as CatalogCode)
  return known ? new BuildError(code as CatalogCode, message) : workerStartFailed(message)
}

/** What ends the wait for the child: every listener and the deadline come off with it. */
function ending(child: ChildProcess, settle: (failure?: Error) => void) {
  const parts = {
    deadline: undefined as NodeJS.Timeout | undefined,
    hear: (() => undefined) as (message: unknown) => void,
  }
  const finish = (failure?: Error): void => {
    clearTimeout(parts.deadline)
    child.off('message', parts.hear)
    child.off('error', failed)
    child.off('exit', stopped)
    settle(failure)
  }
  const failed = (error: Error): void => {
    finish(workerStartFailed(error.message))
  }
  const stopped = (code: number | null): void => {
    finish(workerStartFailed(`it stopped with code ${String(code)} before it was ready`))
  }
  child.once('error', failed)
  child.once('exit', stopped)
  return { parts, finish, failed }
}

/**
 * Waits for the child to say it is ready, handing it its start when it says hello. Only hearing that
 * start has a deadline: loading a project may take its time, and a child that cannot hear would
 * otherwise leave the caller waiting for ever.
 */
export function untilReady(
  child: ChildProcess,
  start: StartMessage,
  heardWithin: number = heardWithinMs,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const { parts, finish, failed } = ending(child, (failure) => {
      if (failure === undefined) resolve()
      else reject(failure)
    })
    parts.deadline = setTimeout(() => {
      finish(
        workerStartFailed(
          'it did not hear its start in time, so this Node may have moved what the sealed process reads',
        ),
      )
    }, heardWithin)
    parts.hear = (message) => {
      const said = message as StartingMessage
      if (said.hello === true) {
        child.send(start, (error) => {
          if (error !== null) failed(error)
        })
      }
      if (said.heard === true) clearTimeout(parts.deadline)
      if (said.refused !== undefined) finish(refusalOf(said.refused))
      if (said.ready === true) finish()
    }
    child.on('message', parts.hear)
  })
}
