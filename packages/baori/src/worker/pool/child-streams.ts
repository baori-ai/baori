import type { ChildProcess } from 'node:child_process'
import type { Readable } from 'node:stream'

import { isCoverageLine, keepCoverage } from '../../project/coverage.js'
import { splitLines } from '../line-splitter.js'

const keptStderr = 1 << 26

/** How the process ended. */
export interface ChildExit {
  readonly code: number | null
  readonly signal: NodeJS.Signals | null
}

export const exitOf = (child: ChildProcess): Promise<ChildExit> =>
  new Promise((resolve) =>
    child.once('exit', (code, signal) => {
      resolve({ code, signal })
    }),
  )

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
export function closing(child: ChildProcess, onLog?: (line: string) => void): Promise<void> {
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
