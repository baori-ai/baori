// Runs the plugin build's checks on the Paqad the chain just pinned. A refusal of the build is no fault of the run: it
// becomes one safe sentence for the pull request, where a person makes the change. Every other error ends the run red,
// with its message made safe in the same way, as it can quote the package and the run prints it to the log of the job.
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { PluginBuildError } from '../../plugins/build/common.mjs'

const MOST = 1000
const NO_WORDS = 'The plugin build refused this Paqad release and gave no reason.'

/**
 * The sentence of a refusal, safe to log, to write as a step output and to show as inline code. It may quote text of
 * the package, and a runner can read `::` and `##[` anywhere in a line as a command.
 */
export function oneSafeLine(text) {
  const line = text
    .replace(/[\p{Cc}\u2028\u2029]+/gu, ' ')
    .replaceAll('`', "'")
    .replace(/:{2,}/gu, ':')
    .replace(/#{2,}\[/gu, '[')
    .trim()
  return line === '' ? NO_WORDS : line.slice(0, MOST).toWellFormed()
}

/** The real build, loaded when it is needed: the plan job installs nothing and never builds. */
async function buildWithPlugin(options) {
  const { buildPlugin } = await import('../plugin-build.mjs')
  return buildPlugin(options)
}

/**
 * Builds the Claude Code copy from the tarball the run fetched and the pin it wrote, in a scratch folder that goes
 * afterwards. The Codex copy is left to the plugins job of checks.yml, as building it runs a module of the package and
 * this job may write to the repository. Returns the refusal, or an empty text when the build passes.
 */
export async function buildRefusal({ tarball, pinFile, build = buildWithPlugin }) {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-chain-build-'))
  try {
    await build({ tarball, pinFile, outDir: join(scratch, 'plugin'), hosts: ['claude-code'] })
    return ''
  } catch (error) {
    if (error instanceof PluginBuildError) return oneSafeLine(error.message)
    throw new Error(oneSafeLine(error instanceof Error ? error.message : String(error)), {
      cause: error,
    })
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
}
