import { spawnSync } from 'node:child_process'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '../..')

/** A fresh path for a Go coverage profile, outside the repository. */
export function profilePath(): string {
  return join(mkdtempSync(join(tmpdir(), 'go-cover-')), 'coverage.out')
}

/** Holds a Go coverage profile to the one floor npm run test:go uses, and gives its status and what it said. */
export function floorOf(profile: string): { status: number | null; out: string } {
  const run = spawnSync(
    process.execPath,
    [join(root, 'scripts/go-coverage-floor.mjs'), profile, join(root, 'runtime')],
    { encoding: 'utf8' },
  )
  return { status: run.status, out: run.stdout + run.stderr }
}
