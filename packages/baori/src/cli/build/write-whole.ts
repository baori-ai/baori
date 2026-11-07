import { renameSync, rmSync, writeFileSync } from 'node:fs'
import { basename, dirname, join } from 'node:path'

/** Writes one file whole: a held copy, then a rename that replaces a link in its place and never follows it. */
export function writeWhole(file: string, text: string, mode = 0o644): void {
  const held = join(dirname(file), `.${basename(file)}.${String(process.pid)}.tmp`)
  rmSync(held, { force: true })
  writeFileSync(held, text, { flag: 'wx', mode })
  renameSync(held, file)
}
