#!/usr/bin/env node
// Session start: removes every local case an erase record names (sweepErased from the bundled baori package).
// It only calls that function; the logic stays in the package. A failure is said on stderr and never stops a session.
import { realpathSync } from 'node:fs'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'

const SWEEP = '../runtime/baori/dist/erase/sweep.js'

/** Runs the sweep for one project folder and gives the line to show, or an empty string when nothing was swept. */
export async function sweepLine(root, load) {
  const { sweepErased } = await load()
  const swept = await sweepErased(root)
  return swept.length === 0
    ? ''
    : `Baori removed ${swept.length} erased case(s) from this laptop.\n`
}

const here = fileURLToPath(import.meta.url)
/** True when this file is the one being run, also when its path goes through a symlink. */
function runDirectly() {
  try {
    return process.argv[1] !== undefined && realpathSync(process.argv[1]) === realpathSync(here)
  } catch {
    return false
  }
}

if (runDirectly()) {
  const load = () => import(new globalThis.URL(SWEEP, pathToFileURL(here)).href)
  sweepLine(process.cwd(), load).then(
    (line) => process.stdout.write(line),
    (error) =>
      process.stderr.write(
        `The erase sweep did not run: ${error.message}. Run baori erase to check by hand.\n`,
      ),
  )
}
