import { join, posix } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../../errors/cli.js'
import { makeBadClassName, makeExists } from '../../../errors/make/make.js'
import { camelCase, capital, kebabCase, pascalCase, sentenceCase } from '../../../names.js'
import { loadProject } from '../../../project/load-project.js'
import type { Io } from '../../io.js'
import { filled } from '../project/stubs.js'
import { requireProject, writeNew } from '../project/write-new.js'
import { stepKind } from './agent-and-step.js'
import type { ClassKind, ClassWords } from './kind.js'

const CLASS = /^[A-Z][A-Za-z0-9]{1,60}$/u
const MODULE = /^[a-z][a-z0-9-]{0,48}$/u
const TAKEN = new Set([
  'Agent',
  'AiStep',
  'Approval',
  'CodeStep',
  'Event',
  'HandOver',
  'Knowledge',
  'Memory',
  'Notification',
  'Tool',
])

interface Asked {
  readonly name: string
  readonly module?: string
}

/** The build looks an agent's class up by its name in agent.yaml, which loses the case of a word such as FAQ. */
const foundAgain = (kind: string, name: string): boolean =>
  kind !== 'agent' || pascalCase(kebabCase(name)) === name

/** The usage of the make command of one kind of class, for its refusals and its help. */
export const usageOf = (kind: string): string => `baori make:${kind} <Name> [--module <module>]`

function askedOf(kind: string, args: readonly string[]): Asked {
  const usage = usageOf(kind)
  const options = { module: { type: 'string' } } as const
  const parse = () => {
    try {
      return parseArgs({ args: [...args], options, allowPositionals: true })
    } catch {
      throw badFlag(`baori make:${kind} takes a name and --module only`, usage)
    }
  }
  const { positionals, values } = parse()
  const [name = '', ...more] = positionals
  if (more.length > 0) throw badFlag(`baori make:${kind} takes one name`, usage)
  if (!CLASS.test(name) || TAKEN.has(name) || !foundAgain(kind, name))
    throw makeBadClassName(`make:${kind}`, name)
  const { module } = values
  if (module === undefined) return { name }
  if (!MODULE.test(module)) throw badFlag('--module takes a name in kebab-case', usage)
  return { name, module }
}

const wordsOf = ({ name, module }: Asked): ClassWords => ({
  name,
  title: sentenceCase(name),
  key: camelCase(name),
  grant: kebabCase(name),
  module: module === undefined ? 'app' : posix.join('app', module),
  steps: '../../steps',
})

const extension = (stub: string): string => stub.slice(stub.lastIndexOf('.'))

type Write = (kind: ClassKind, words: ClassWords, folder: string) => Record<string, string>

const classFiles =
  (root: string): Write =>
  ({ stubs }, words, folder) =>
    Object.fromEntries(
      stubs.map((stub) => [
        join(folder, extension(stub.name) === '.ts' ? `${words.name}.ts` : stub.name),
        filled(root, stub, words),
      ]),
    )

/** An agent gets its own folder and its first step, so it builds as written. */
async function agentFiles(
  root: string,
  kind: ClassKind,
  asked: Asked,
): Promise<Record<string, string>> {
  const words = wordsOf(asked)
  const { agents } = await loadProject(root)
  if (agents.includes(words.grant)) throw makeExists(`An agent named ${words.grant}`, 'make:agent')
  const write = classFiles(root)
  const first = wordsOf({ ...asked, name: `Start${asked.name}` })
  return {
    ...write(kind, words, join(words.module, kind.folder, words.grant)),
    ...write(stepKind, first, join(words.module, stepKind.folder)),
  }
}

const spoken = (text: string, words: ClassWords): string =>
  text.replace(/\{\{([a-z]+)\}\}/gu, (_, word: string) => words[word] ?? '')

/** A better name for one that ends in its own kind, which the base class already says; it never blocks. */
function betterName(kind: string, name: string): string | undefined {
  const suffix = capital(kind)
  const short = name.slice(0, -suffix.length)
  return name.endsWith(suffix) && CLASS.test(short) ? short : undefined
}

/** Runs make:agent, step, tool, approval, notification or event: writes the files, then says what is next. */
export async function makeClassCommand(
  kind: ClassKind,
  args: readonly string[],
  io: Io,
): Promise<number> {
  const command = `make:${kind.kind}`
  const asked = askedOf(kind.kind, args)
  requireProject(io.cwd, command)
  const words = wordsOf(asked)
  const files =
    kind.kind === 'agent'
      ? await agentFiles(io.cwd, kind, asked)
      : classFiles(io.cwd)(kind, words, join(words.module, kind.folder))
  writeNew(io.cwd, { command, files })
  for (const file of Object.keys(files)) io.out(`Wrote ${file}`)
  const better = betterName(kind.kind, words.name)
  if (better !== undefined)
    io.out(
      `${words.name} reads better as ${better}: the class it extends already says ${kind.kind}.`,
    )
  for (const line of kind.next) io.out(spoken(line, words))
  io.out('Next: npx baori build')
  return 0
}
