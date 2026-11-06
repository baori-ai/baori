import assert from 'node:assert/strict'
import { spawnSync, type SpawnSyncReturns } from 'node:child_process'
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

export const repoRoot = fileURLToPath(new URL('../..', import.meta.url))
export const rulesRoot = join(repoRoot, '.paqad/scripts/rules')

export interface Finding {
  readonly file: string
  readonly line?: number
  readonly message: string
}

/** Runs the use in a new folder, then removes it, whatever modes the use left behind. */
export const inTemp = (use: (dir: string) => void): void => {
  const dir = mkdtempSync(join(tmpdir(), 'baori-rule-read-'))
  try {
    use(dir)
  } finally {
    for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
      chmodSync(join(entry.parentPath, entry.name), entry.isDirectory() ? 0o755 : 0o644)
    }
    rmSync(dir, { recursive: true, force: true })
  }
}

export const put = (dir: string, file: string, text: string): void => {
  mkdirSync(dirname(join(dir, file)), { recursive: true })
  writeFileSync(join(dir, file), text)
}

export const run = (
  script: string,
  projectRoot: string,
  files: string[],
): SpawnSyncReturns<string> =>
  spawnSync('node', [script], {
    input: JSON.stringify({ projectRoot, files }),
    encoding: 'utf8',
  })

export const baori = (script: string): string => join(rulesRoot, 'baori', `${script}.mjs`)
export const coding = (script: string): string => join(rulesRoot, 'coding/stacks', `${script}.mjs`)
export const shortName = (script: string): string => relative(rulesRoot, script)

export const judgedIn = (dir: string, script: string, files: string[]): readonly Finding[] => {
  const { status, stdout, stderr } = run(script, dir, files)
  assert.equal(status, 0, stderr)
  const report = JSON.parse(stdout) as { readonly findings: readonly Finding[] }
  return report.findings
}
