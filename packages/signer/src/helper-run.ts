/**
 * One run of the presence helper: start it with no shell and a small environment, write one request line, and take
 * its whole output once it stops. It fails closed: a helper that is not a program or cannot start, stops with a non-zero exit, writes more
 * than 64 KiB or does not answer within 60 seconds is stopped and refused, and nothing it writes to stderr is shown.
 */
import { spawn, type ChildProcessByStdio } from 'node:child_process'
import { closeSync, openSync, readSync } from 'node:fs'
import { constants } from 'node:os'
import type { Readable, Writable } from 'node:stream'

import {
  signerHelperExit,
  signerHelperMissing,
  signerHelperNotProgram,
  signerHelperReply,
  signerHelperTimeout,
} from './errors.js'
import type { Laptop } from './places.js'

/** How long the person has to confirm on their device before the helper is stopped. */
export const helperWaitMs = 60_000

/** The largest reply line the helper may write, its newline not counted. */
export const helperReplyBytes = 65_536

const keptVariables = ['HOME', 'USER', 'LOGNAME', 'LANG', 'TMPDIR', 'SystemRoot', 'USERPROFILE']

const helperEnvironment = (laptop: Laptop): NodeJS.ProcessEnv =>
  Object.fromEntries(
    keptVariables.flatMap((name) => {
      const value = laptop.env(name)
      return value === undefined ? [] : [[name, value]]
    }),
  )

/** The exit code, or 128 plus the signal number for a helper stopped by a signal; Node gives one of the two. */
const exitCodeOf = (code: number | null, signal: NodeJS.Signals | null): number =>
  code ?? 128 + (signal === null ? 0 : constants.signals[signal])

/** The first bytes of a file the system runs itself: a #! line, ELF, Windows MZ, or a Mach-O or universal binary. */
const programHeads = [
  '#!',
  '\x7fELF',
  'MZ',
  '\xfe\xed\xfa\xce',
  '\xfe\xed\xfa\xcf',
  '\xce\xfa\xed\xfe',
  '\xcf\xfa\xed\xfe',
  '\xca\xfe\xba\xbe',
]

/**
 * Whether the file starts as a program. Linux hands a file with no such start to /bin/sh, which would run plain
 * text as a script, so such a file is refused before it starts. A file that cannot be read is left to the start.
 */
export function startsAsProgram(path: string): boolean {
  const head = Buffer.alloc(4)
  let read: number
  try {
    const file = openSync(path, 'r')
    try {
      read = readSync(file, head, 0, head.length, 0)
    } finally {
      closeSync(file)
    }
  } catch {
    return true
  }
  const text = head.subarray(0, read).toString('latin1')
  return programHeads.some((start) => text.startsWith(start))
}

function started(path: string, laptop: Laptop): ChildProcessByStdio<Writable, Readable, null> {
  if (!startsAsProgram(path)) throw signerHelperNotProgram(path)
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
