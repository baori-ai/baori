import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../../errors/cli.js'
import { makeBadFolderName, makeExists } from '../../../errors/make/make.js'
import type { Io } from '../../io.js'
import { ownStub, type StubWords } from '../project/stubs.js'

const NAME = /^[a-z][a-z0-9-]{0,48}[a-z0-9]$/u
const SCOPE = /^[a-z0-9][a-z0-9._-]*$/u

/** The name of a new package, and the npm scope it goes under when one was given. */
export interface PackageAsked {
  readonly name: string
  readonly scope?: string
}

/** The usage of baori make:channel and baori make:package, for their refusals and their help. */
export const usageOf = (command: string): string => `baori ${command} <name> [--scope <scope>]`

/** Reads `<name> [--scope <scope>]`, refusing anything else. */
export function packageAskedOf(command: string, args: readonly string[]): PackageAsked {
  const usage = usageOf(command)
  const options = { scope: { type: 'string' } } as const
  const parse = () => {
    try {
      return parseArgs({ args: [...args], options, allowPositionals: true })
    } catch {
      throw badFlag(`baori ${command} takes a name and --scope only`, usage)
    }
  }
  const { positionals, values } = parse()
  const [name = '', ...more] = positionals
  if (more.length > 0) throw badFlag(`baori ${command} takes one name`, usage)
  if (!NAME.test(name) || name.includes('--')) throw makeBadFolderName(command, name)
  const { scope } = values
  if (scope === undefined) return { name }
  if (!SCOPE.test(scope)) throw badFlag('--scope takes an npm scope without the @', usage)
  return { name, scope }
}

/** The files of a package from fixed templates, and the same files before a command changed any of them. */
export interface PackageFiles {
  readonly kind: 'connector' | 'channel' | 'package'
  readonly files: Readonly<Record<string, string>>
  readonly base: Readonly<Record<string, string>>
  readonly words: StubWords
}

/** The project's own template wins for each file that is still as its template gives it. */
export function withOwnStubs(
  root: string,
  { kind, files, base, words }: PackageFiles,
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(files).map(([file, text]) => [
      file,
      text === base[file] ? (ownStub(root, `${kind}/${file}`, words) ?? text) : text,
    ]),
  )
}

/** Writes a new package into its own folder and names each file. A folder that is there is never touched. */
export function writePackage(
  io: Io,
  {
    command,
    folder,
    files,
  }: { command: string; folder: string; files: Readonly<Record<string, string>> },
): void {
  if (existsSync(join(io.cwd, folder))) throw makeExists(`The folder ${folder}`, command)
  for (const [file, text] of Object.entries(files)) {
    const target = join(io.cwd, folder, file)
    mkdirSync(dirname(target), { recursive: true })
    writeFileSync(target, text, { flag: 'wx' })
    io.out(`Wrote ${join(folder, file)}`)
  }
}
