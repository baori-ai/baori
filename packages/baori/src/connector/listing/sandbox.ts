import { existsSync, realpathSync } from 'node:fs'
import { extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { stderrOf } from '../../compile/evaluate/child-failure.js'
import { runSealed } from '../../compile/sealed/sealed-node.js'
import { packageAllowance } from '../../project/allowance.js'
import { finding, rules, type Finding } from '../checks-shape.js'

const here = fileURLToPath(import.meta.url)
const entry = join(here, '..', `sandbox-entry${extname(here)}`)
const framework = realpathSync(join(here, '..', '..', '..', '..'))
const ACCESS = /ERR_ACCESS_DENIED[\s\S]*?permission: '(\w+)'/u

/**
 * What the sandboxed suite may read: the package folder, the framework's own code and the
 * packages the framework is installed with. It may not write, reach the network, start a process
 * or a worker, and it gets no environment, so no key of the run that started it.
 */
function sandboxAllowance(folder: string): string[] {
  const own = ['src', 'dist', 'package.json']
    .map((name) => join(framework, name))
    .filter((path) => existsSync(path))
  return [...new Set([realpathSync(folder), ...own, ...packageAllowance(framework)])]
}

function stopped(folder: string, error: unknown): Finding[] {
  const denied = ACCESS.exec(stderrOf(error))?.[1]
  const why =
    denied === undefined
      ? 'the suite could not finish on it in the sandbox. Run npm test in the package and fix what it shows.'
      : `its code reached past the sandbox (permission ${denied}). A fake may only read its own folder.`
  return [finding(rules.fake, { name: folder }, why)]
}

/**
 * Runs the conformance suite on an outside package in a child node process under the Node
 * permission model, so the package's own code, its fake, runs with no write, no network, no child
 * process and no key. A run the sandbox stops is a failed check, never a pass.
 */
export async function sandboxedFindings(folder: string, limitMs = 60_000): Promise<Finding[]> {
  try {
    const request = { folder: realpathSync(folder) }
    const allowance = sandboxAllowance(folder)
    const sealed = { root: folder, entry, request, limitMs, allowance, measured: false }
    const stdout = await runSealed(sealed)
    return JSON.parse(stdout) as Finding[]
  } catch (error) {
    return stopped(folder, error)
  }
}
