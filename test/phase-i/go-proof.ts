/** Runs named Go tests of the runtime, so a TS proof file can stand for a criterion the Go wiring proves. */
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const runtime = fileURLToPath(new URL('../../runtime/', import.meta.url))

/** Runs the Go tests a pattern names in one package; gives whether they ran and passed, with the output. */
export function goTests(
  pkg: string,
  pattern: string,
): { readonly ok: boolean; readonly output: string } {
  const run = spawnSync('go', ['test', '-count=1', '-run', pattern, pkg], {
    cwd: runtime,
    encoding: 'utf8',
    env: { ...process.env, NODE_OPTIONS: '' },
    timeout: 300_000,
  })
  const output = `${run.stdout}${run.stderr}`
  return { ok: run.status === 0 && !output.includes('no tests to run'), output }
}
