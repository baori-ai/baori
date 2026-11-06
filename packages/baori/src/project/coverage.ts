import { writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { coverageFolder } from '../config.js'

const marker = 'BAORI_COVERAGE '
let kept = 0
/** Whether a line the child printed is its coverage report and not its own words. */
export const isCoverageLine = (line: string): boolean => line.startsWith(marker)

/** The flags that let the child report its own coverage, when a test run collects it. */
export function coverageFlags(hook: string): string[] {
  return coverageFolder === undefined ? [] : ['--allow-inspector', '--import', hook]
}

/** Writes the coverage the child printed into the test runner's folder. */
export function keepCoverage(stderr: string): void {
  if (coverageFolder === undefined) return
  for (const line of stderr.split('\n').filter((text) => text.startsWith(marker))) {
    kept += 1
    const name = `coverage-${String(process.pid)}-${String(kept).padStart(13, '0')}-0.json`
    writeFileSync(join(coverageFolder, name), `{"result":${line.slice(marker.length)}}`)
  }
}
