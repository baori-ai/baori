// The list of what is compiled into each shipped program (CycloneDX 1.6), made from the build information Go writes into
// the finished program and kept beside it as <program>.cdx.json. It holds the program's sha256 and no time, so the same
// program always gives the same bytes, and a release refuses a program without its own list.
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'

import { PROGRAMS } from './npm-release/platforms.mjs'
import { sbomOf } from './presence/sbom.mjs'

/** The file name of a program's list. */
export const listOf = (program) => `${program}.cdx.json`

/** The files of a runtime package that a build makes: both programs, then the list of each. */
export const RUNTIME_FILES = [...PROGRAMS, ...PROGRAMS.map(listOf)]

/** Writes the list beside the program and gives its path. */
export const writeList = (program) => {
  const file = listOf(program)
  writeFileSync(file, `${JSON.stringify(sbomOf(program), null, 2)}\n`)
  return file
}

const parsed = (file) => {
  try {
    return JSON.parse(readFileSync(file, 'utf8'))
  } catch {
    return {}
  }
}

const isList = ({ bomFormat, specVersion, components }) =>
  bomFormat === 'CycloneDX' && specVersion === '1.6' && components?.length > 0

/** Refuses a program whose list is missing, is no CycloneDX 1.6 list, or was made from other bytes. */
export const refuseWithoutList = (program) => {
  const file = listOf(program)
  const again = 'build the programs again with node scripts/runtime-binaries.mjs.'
  if (!existsSync(file)) throw new Error(`${file} is missing: ${again}`)
  const list = parsed(file)
  if (!isList(list))
    throw new Error(`${file} is not a CycloneDX 1.6 list with components: ${again}`)
  const own = createHash('sha256').update(readFileSync(program)).digest('hex')
  if (list.metadata?.component?.hashes?.[0]?.content !== own)
    throw new Error(`${file} is the list of another program: ${again}`)
}
