import { spawnSync } from 'node:child_process'
import { chmodSync, cpSync, existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import type { Io } from '../src/cli/io.js'

const fixtures = fileURLToPath(new URL('./__fixtures__/', import.meta.url))

/** A written copy of a fixture project, beside it so its relative imports still reach src. */
export function copyOf(name: string): { root: string; drop: () => void } {
  const root = mkdtempSync(join(fixtures, 'tmp-'))
  cpSync(join(fixtures, name), root, { recursive: true })
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** An Io that keeps what was printed, in order. */
export interface Kept extends Io {
  readonly lines: string[]
  readonly errors: string[]
}

export function keep(cwd: string): Kept {
  const lines: string[] = []
  const errors: string[] = []
  return {
    cwd,
    lines,
    errors,
    out: (line) => lines.push(...line.split('\n')),
    err: (line) => errors.push(line),
  }
}

/** A real executable standing in for the guard's binary. The boundary, and only that. */
export function fakeGuardBinary(scratch: string, mode = 'serves'): string {
  const file = join(scratch, 'fake-guard')
  const script = join(fixtures, 'cli-fake-guard.mjs')
  const mcp = join(scratch, 'mcp.json')
  writeFileSync(
    file,
    `#!/bin/sh\nFAKE_GUARD=${mode} FAKE_MCP="${mcp}" exec "${process.execPath}" "${script}" "$@"\n`,
  )
  chmodSync(file, 0o755)
  return file
}

/** Waits for what a test watches without a timer, within a bound. */
export async function until(seen: () => boolean, what: string): Promise<void> {
  const deadline = performance.now() + 60_000
  while (!seen()) {
    if (performance.now() > deadline) throw new Error(`${what} never happened`)
    await new Promise((resolve) => setImmediate(resolve))
  }
}

export const gone = (pid: number): boolean => {
  try {
    process.kill(pid, 0)
    return false
  } catch {
    return true
  }
}

export const leftBehind = (folder: string): boolean => existsSync(folder)

/** Makes a folder its own git work tree, so the repository around the fixtures does not answer. */
export function gitRepo(root: string): void {
  const run = spawnSync('git', ['init', '-q'], { cwd: root, stdio: 'ignore' })
  if (run.status !== 0) throw new Error(`git init failed in ${root}`)
}

/** What a build said on stderr, without the notices every agent's build prints. */
export const said = (errors: readonly string[]): string =>
  errors.filter((line) => !line.startsWith('notice: ')).join('\n')
