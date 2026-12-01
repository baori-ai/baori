// Paqad's Codex hooks, from serializeOpenAIPluginHooksJson in the verified package: the one module of the package
// the build runs, in a child process with PATH and an empty temp HOME only, so no token or other variable reaches it.
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'
import { pathToFileURL } from 'node:url'
import { refuse } from './common.mjs'

const CODEX_SCRIPT = `const [file] = process.argv.slice(1)
const built = await import(file)
if (typeof built.serializeOpenAIPluginHooksJson !== 'function') process.exit(3)
process.stdout.write(built.serializeOpenAIPluginHooksJson())`

/** Runs the Codex hooks builder with PATH and an empty temp HOME only: no token or other variable reaches it. */
function runCodexBuilder(packageDir, file) {
  const home = mkdtempSync(join(tmpdir(), 'baori-codex-hooks-'))
  try {
    return spawnSync(
      process.execPath,
      ['--input-type=module', '-e', CODEX_SCRIPT, pathToFileURL(file).href],
      { cwd: packageDir, encoding: 'utf8', env: { PATH: process.env.PATH ?? '', HOME: home } },
    )
  } finally {
    rmSync(home, { recursive: true, force: true })
  }
}

/**
 * Paqad's Codex hooks, from its own builder in the verified package: the one module of the package the build runs,
 * in a child process with a minimal environment. A stand-in package without the builder gets undefined, so
 * codexHooks derives them from the Claude Code file.
 */
export function paqadCodexHooks(packageDir, { standIn = false } = {}) {
  const file = join(packageDir, 'dist/plugin/manifest-build.js')
  const run = runCodexBuilder(packageDir, file)
  if (run.status === 0) return JSON.parse(run.stdout)
  if (standIn && run.status === 3) return undefined
  return refuse(
    `The pinned Paqad's dist/plugin/manifest-build.js gave no Codex hooks (${run.stderr.trim() || `exit ${run.status}`}). Check the package, or update plugins/build/codex-builder.mjs for it, then build again.`,
  )
}
