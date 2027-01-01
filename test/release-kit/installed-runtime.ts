import { execFileSync, spawnSync, type SpawnSyncReturns } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { listFor } from './lists.js'

const repo = fileURLToPath(new URL('../..', import.meta.url))
const programs = ['guard', 'deploy'] as const
const version = (
  JSON.parse(readFileSync(join(repo, 'packages/baori/package.json'), 'utf8')) as { version: string }
).version

/** This machine, as the runtime packages name it. */
export const here = `${process.platform}-${process.arch}`

const scratch = mkdtempSync(join(tmpdir(), 'baori-ready-'))
process.once('exit', () => {
  rmSync(scratch, { recursive: true, force: true })
})

/** The two real programs of this machine, built once from this repository, as the release builds them. */
export function realPrograms(): string {
  const folder = join(scratch, here)
  if (!existsSync(folder))
    execFileSync(
      process.execPath,
      [join(repo, 'scripts/runtime-binaries.mjs'), '--out', scratch, '--only', here],
      { stdio: 'pipe' },
    )
  return folder
}

/** Puts the runtime package of this machine beside an installed baori, with its digest list, as a release does. */
export function giveRuntime(modules: string, folder: string): string {
  const runtime = join(modules, '@baori', `runtime-${here}`)
  mkdirSync(runtime, { recursive: true })
  const digests = programs.map((program) => {
    const file = join(runtime, program)
    cpSync(join(folder, program), file)
    chmodSync(file, 0o755)
    return [program, createHash('sha256').update(readFileSync(file)).digest('hex')]
  })
  const list = { version, platforms: { [here]: Object.fromEntries(digests) as object } }
  writeFileSync(join(modules, 'baori/runtime-digests.json'), JSON.stringify(list))
  writeFileSync(
    join(runtime, 'package.json'),
    JSON.stringify({ name: `@baori/runtime-${here}`, version }),
  )
  return runtime
}

/** What the fake guard lists for an MCP connection, so a build can pin it. */
const listing = JSON.stringify({
  ok: true,
  listing: {
    protocol: '2025-06-18',
    tools: [{ name: 'search', description: 'Finds.', inputSchema: { type: 'object' } }],
  },
})

/** Two small programs that record their first argument and stop with a sentence; the guard also lists one MCP tool. */
export function fakePrograms(): { readonly folder: string; readonly calls: () => string[] } {
  const folder = mkdtempSync(join(scratch, 'fake-'))
  const record = join(folder, 'calls')
  for (const program of programs) {
    writeFileSync(
      join(folder, program),
      `#!/bin/sh\necho "${program} $1" >> "${record}"\nif [ "$1 $2" = "mcp list" ]; then echo '${listing}'; exit 0; fi\necho "the fake ${program} stopped" >&2\nexit 4\n`,
    )
    listFor(join(folder, program))
  }
  return {
    folder,
    calls: () =>
      existsSync(record) ? readFileSync(record, 'utf8').trim().split('\n').filter(Boolean) : [],
  }
}

/** An environment whose PATH starts with a go, a guard and a deploy that only record that they ran. */
export function withDecoys(): { readonly env: NodeJS.ProcessEnv; readonly ran: () => boolean } {
  const folder = mkdtempSync(join(scratch, 'decoy-'))
  const mark = join(folder, 'ran')
  for (const name of ['go', ...programs]) {
    writeFileSync(join(folder, name), `#!/bin/sh\necho "$0 $@" >> "${mark}"\nexit 9\n`)
    chmodSync(join(folder, name), 0o755)
  }
  const path = [folder, dirname(process.execPath), '/usr/bin', '/bin'].join(delimiter)
  return { env: { ...process.env, PATH: path }, ran: () => existsSync(mark) }
}

/** Runs one baori command of an install to its end. */
export const runIn = (
  project: { readonly root: string; readonly bin: string },
  args: readonly string[],
  env: NodeJS.ProcessEnv,
): SpawnSyncReturns<string> =>
  spawnSync(process.execPath, [project.bin, ...args], { cwd: project.root, env, encoding: 'utf8' })
