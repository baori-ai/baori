import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import { badFlag } from '../../../errors/cli.js'
import { makeOutsideProject } from '../../../errors/make/make.js'
import type { Io } from '../../io.js'
import { stubFile, type Stub } from './stubs.js'
import { requireProject, staysInside } from './write-new.js'

type Found = 'new' | 'same' | 'edited'

function foundAt(root: string, { name, text }: Stub): Found {
  const own = join(root, stubFile(name))
  if (!existsSync(own)) return 'new'
  return readFileSync(own, 'utf8') === text ? 'same' : 'edited'
}

/** The usage of baori stub:publish, for its refusal and its help. */
export const usage = 'baori stub:publish [--force]'

/**
 * baori stub:publish: copies every template to stubs/, where each make command looks first. A template a person
 * edited is kept and named; only --force puts the built-in one back.
 */
export function stubPublishCommand(
  stubs: readonly Stub[],
  args: readonly string[],
  io: Io,
): number {
  if (args.some((arg) => arg !== '--force'))
    throw badFlag('baori stub:publish takes --force only', usage)
  const force = args.includes('--force')
  requireProject(io.cwd, 'stub:publish')
  const found = stubs.map((stub) => ({
    stub,
    file: stubFile(stub.name),
    is: foundAt(io.cwd, stub),
  }))
  const outside = found.find(({ file }) => !staysInside(io.cwd, file))
  if (outside !== undefined) throw makeOutsideProject(outside.file)
  for (const { stub, file, is } of found) {
    if (is === 'same') continue
    if (is === 'edited' && !force) {
      io.out(`Kept ${file}: you changed it. Only --force replaces it.`)
      continue
    }
    mkdirSync(dirname(join(io.cwd, file)), { recursive: true })
    writeFileSync(join(io.cwd, file), stub.text)
    io.out(`${is === 'new' ? 'Wrote' : 'Replaced'} ${file}`)
  }
  io.out(
    'Every make command reads its template from stubs/ first. Next: npx baori make:step <Name>',
  )
  return 0
}
