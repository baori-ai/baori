/**
 * One run of the presence helper: start it with no shell and a small environment, write one request line, and take
 * its whole output once it stops. It fails closed: a helper that cannot start, stops with a non-zero exit, writes more
 * than 64 KiB or does not answer within 60 seconds is stopped and refused, and nothing it writes to stderr is shown.
 */
import { spawn, type ChildProcessByStdio } from 'node:child_process'
import { constants } from 'node:os'
import type { Readable, Writable } from 'node:stream'

import {
  signerHelperExit,
  signerHelperMissing,
  signerHelperReply,
  signerHelperTimeout,
} from '../errors.ts'
import type { Laptop } from '../places.ts'

/** How long the person has to confirm on their device before the helper is stopped. */
export const helperWaitMs = 60_000

/** The largest reply line the helper may write, its newline not counted. */
export const helperReplyBytes = 65_536

const keptVariables = ['HOME', 'USER', 'LOGNAME', 'LANG', 'TMPDIR', 'SystemRoot', 'USERPROFILE']

/** What the Linux helper needs to open the window that asks the PIN of a hardware key. */
const displayVariables = ['DISPLAY', 'WAYLAND_DISPLAY', 'XAUTHORITY', 'XDG_RUNTIME_DIR']

const helperEnvironment = (laptop: Laptop): NodeJS.ProcessEnv =>
  Object.fromEntries(
    [...keptVariables, ...(laptop.platform === 'linux' ? displayVariables : [])].flatMap((name) => {
      const value = laptop.env(name)
      return value === undefined ? [] : [[name, value]]
    }),
  )

/** The exit code, or 128 plus the signal number for a helper stopped by a signal; Node gives one of the two. */
const exitCodeOf = (code: number | null, signal: NodeJS.Signals | null): number =>
  code ?? 128 + (signal === null ? 0 : constants.signals[signal])

function started(path: string, laptop: Laptop): ChildProcessByStdio<Writable, Readable, null> {
  try {
    return spawn(path, [], {
      stdio: ['pipe', 'pipe', 'ignore'],
      env: helperEnvironment(laptop),
      shell: false,
      windowsHide: true,
    })
  } catch {
    throw signerHelperMissing()
  }
}

/** Runs the helper at its resolved path with one request line and gives back everything it wrote to stdout. */
export function runHelper(path: string, line: string, laptop: Laptop): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    const child = started(path, laptop)
    const chunks: Buffer[] = []
    let size = 0
    let failure: Error | undefined
    const stop = (error: Error): void => {
      failure ??= error
      child.kill('SIGKILL')
    }
    const timer = setTimeout(() => {
      stop(signerHelperTimeout())
    }, helperWaitMs)
    child.stdout.on('data', (chunk: Buffer) => {
      size += chunk.length
      if (size > helperReplyBytes + 1) stop(signerHelperReply())
      else chunks.push(chunk)
    })
    child.stdin.on('error', () => undefined)
    child.on('error', () => {
      clearTimeout(timer)
      reject(signerHelperMissing())
    })
    child.on('close', (code, signal) => {
      clearTimeout(timer)
      if (failure !== undefined) reject(failure)
      else if (code !== 0) reject(signerHelperExit(exitCodeOf(code, signal)))
      else resolve(Buffer.concat(chunks))
    })
    child.stdin.end(`${line}\n`)
  })
}
