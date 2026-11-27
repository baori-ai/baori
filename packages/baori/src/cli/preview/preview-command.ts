/** baori preview: writes the local preview file from the newest session receipt, offline and read-only (I14). */
import { readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

import { readReceipt } from '@baori/contract'

import type { Io } from '../io.js'
import { previewPage } from './preview-page.js'

/** What the command needs from outside: how to open a file in the person's browser. */
export interface PreviewSeams {
  readonly open?: ((file: string) => Promise<void>) | undefined
}

const fail = (io: Io, what: string, next: string): number => {
  io.err(`${what} ${next}`)
  return 1
}

/** The newest receipt file: the shared copy when there is one, which is the one fit to show. */
async function newestReceipt(folder: string): Promise<string | undefined> {
  let names: string[]
  try {
    names = await readdir(folder)
  } catch {
    return undefined
  }
  const own = names.filter((name) => /^RC-[0-9A-Z]{26}\.json$/u.test(name)).sort()
  const last = own.at(-1)
  if (last === undefined) return undefined
  const shared = last.replace(/\.json$/u, '.shared.json')
  return names.includes(shared) ? shared : last
}

/** baori preview. Opens nothing over a network, has no sign or ship control, and says it is not a live run. */
export async function previewCommand(io: Io, seams: PreviewSeams = {}): Promise<number> {
  const folder = join(io.cwd, '.baori', 'receipts')
  const name = await newestReceipt(folder)
  if (name === undefined)
    return fail(io, 'There is no session receipt to preview.', 'Run baori receipt first.')
  let checked
  try {
    checked = readReceipt(JSON.parse(await readFile(join(folder, name), 'utf8')))
  } catch {
    return fail(io, `${name} is not readable JSON.`, 'Run baori receipt on a new session.')
  }
  if (!checked.ok)
    return fail(io, `${name} is not a valid receipt.`, 'Run baori receipt on a new session.')
  const file = join(io.cwd, '.baori', 'preview.html')
  await writeFile(file, previewPage(checked.value))
  io.out('Wrote .baori/preview.html. It is a preview of a laptop run, not a live run.')
  if (seams.open !== undefined) await seams.open(file)
  return 0
}
