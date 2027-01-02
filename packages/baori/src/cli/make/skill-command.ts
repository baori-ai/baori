import { join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { makeBadFolderName } from '../../errors/make/make.js'
import { sentenceCase } from '../../names.js'
import type { Io } from '../io.js'
import { filled, type Stub } from './project/stubs.js'
import { requireProject, writeNew } from './project/write-new.js'

const NAME = /^[a-z][a-z0-9-]{0,48}[a-z0-9]$/u
/** The usage of baori make:skill, for its refusals and its help. */
export const usage = 'baori make:skill <name> [--module <module>]'

/** The skill make:skill writes, in the open Agent Skills form, with its version under metadata. */
export const skillStub: Stub = {
  name: 'skill.md',
  text: `---
name: {{name}}
description: Say what this skill does and when a step uses it.
metadata:
  version: '1.0.0'
---

# {{title}}

1. Say in short, plain steps how the work is done well.
2. Say what must never be in the answer.
`,
}

function askedOf(args: readonly string[]): { name: string; folder: string } {
  const options = { module: { type: 'string' } } as const
  const parse = () => {
    try {
      return parseArgs({ args: [...args], options, allowPositionals: true })
    } catch {
      throw badFlag('baori make:skill takes a name and --module only', usage)
    }
  }
  const { positionals, values } = parse()
  const [name = '', ...more] = positionals
  if (more.length > 0) throw badFlag('baori make:skill takes one name', usage)
  if (!NAME.test(name) || name.includes('--')) throw makeBadFolderName('make:skill', name)
  const { module } = values
  if (module === undefined) return { name, folder: 'app' }
  if (!NAME.test(module)) throw badFlag('--module takes a name in kebab-case', usage)
  return { name, folder: join('app', module) }
}

/** baori make:skill: writes skills/<name>/SKILL.md beside the prompts of a module, at version 1.0.0. */
export function makeSkillCommand(args: readonly string[], io: Io): number {
  const { name, folder } = askedOf(args)
  requireProject(io.cwd, 'make:skill')
  const file = join(folder, 'skills', name, 'SKILL.md')
  const text = filled(io.cwd, skillStub, { name, title: sentenceCase(name) })
  writeNew(io.cwd, { command: 'make:skill', files: { [file]: text } })
  io.out(`Wrote ${file}`)
  io.out('Name it under the AI step that uses it in agent.yaml; its text goes before the prompt:')
  io.out(`  skill: ${name}@1.0.0`)
  io.out('Next: npx baori build')
  return 0
}
