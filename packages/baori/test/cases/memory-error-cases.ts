import type { CatalogCode } from '../../src/index.js'
import { storeScaffoldOf } from '../../src/cli/make/class-files.js'
import { makeMemoryCommand } from '../../src/cli/make/memory-command.js'
import { keep } from '../cli-support.js'
import { within } from '../config-support.js'
import { allGrants, compileMemoryDesk, type MemoryDesk } from './memory-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

/** The recall line about the customer. */
export const recall = '.recall(CustomerNotes).about((c) => c.input.customerId)'
const remember = `${recall}.remember(CustomerNotes)`

const notes = (body: string): string =>
  `import { z } from 'zod'\nimport { Memory } from 'BAORI'\nexport class CustomerNotes extends Memory {\n${body}\n}\n`

const policies = (body: string): string =>
  `import { Knowledge, folder, source } from 'BAORI'\nvoid folder\nvoid source\nexport class Policies extends Knowledge {\n${body}\n}\n`

/** Compiles the desk project with every grant, unless the desk says otherwise. */
export const run = (desk: Partial<MemoryDesk> & Pick<MemoryDesk, 'flow'>) => (): Promise<unknown> =>
  compileMemoryDesk({ ...allGrants, ...desk })

/** Compiles the desk with CustomerNotes given the class body. */
export const withNotes = (body: string, flow = recall): (() => Promise<unknown>) =>
  run({ flow, files: { 'app/support/memory/CustomerNotes.ts': notes(body) } })

const withPolicies = (body: string): (() => Promise<unknown>) =>
  run({
    flow: '.search(Policies).for((c) => c.input.question)',
    files: { 'app/support/knowledge/Policies.ts': policies(body) },
  })

/** The catalog cases of memory and knowledge classes and lines. */
export const memoryCases: readonly Case[] = [
  [
    'memory-wrong-class',
    'a recall of a class that is not a Memory',
    run({ flow: '.recall(Tool as never)' }),
  ],
  [
    'knowledge-wrong-class',
    'a search of a class that is not Knowledge',
    run({ flow: '.search(CustomerNotes as never)' }),
  ],
  [
    'memory-no-about',
    'a memory line with a subject and no about',
    run({ flow: '.recall(CustomerNotes)' }),
  ],
  [
    'memory-about-no-subject',
    'about on a memory with no subject',
    withNotes('  override readonly shape = z.object({})'),
  ],
  [
    'memory-bad-subject',
    'a reserved subject kind',
    withNotes(`  override readonly subject = 'thread'\n  override readonly shape = z.object({})`),
  ],
  [
    'memory-about-untrusted',
    'an about that reads free text of the input',
    run({ flow: '.recall(CustomerNotes).about((c) => c.input.question)' }),
  ],
  [
    'store-bad-name',
    'a package prefix that is not a name',
    withNotes(
      `  static override readonly packageName = 'Bad Pkg'
  override readonly shape = z.object({})`,
      '.recall(CustomerNotes)',
    ),
  ],
  [
    'store-bad-number',
    'maxKb given as a string',
    withNotes(
      `  override readonly maxKb = '2' as never\n  override readonly shape = z.object({})`,
      '.recall(CustomerNotes)',
    ),
  ],
  [
    'memory-misplaced-part',
    'increment on a recall',
    run({ flow: `${recall}.increment('contacts')` }),
  ],
  [
    'memory-field-unknown',
    'increment of a field the shape lacks',
    run({ flow: `${remember}.increment('visits')` }),
  ],
  [
    'memory-field-type',
    'append to a number field',
    run({ flow: `${remember}.append('contacts')` }),
  ],
  ['knowledge-no-for', 'a search with no question', run({ flow: '.search(Policies)' })],
  ['knowledge-no-sources', 'a knowledge class with no from', withPolicies('')],
  [
    'knowledge-source-looser',
    'a public source in an internal set',
    withPolicies(`  override readonly from = folder('knowledge/policies').dataClass('public')`),
  ],
  [
    'knowledge-unknown-connection',
    'a source on a connection the project lacks',
    withPolicies(`  override readonly from = source('notion', 'Help')`),
  ],
  [
    'memory-not-granted',
    'a recall with no grant',
    (): Promise<unknown> => compileMemoryDesk({ flow: recall }),
  ],
  [
    'knowledge-not-granted',
    'a search with no grant',
    (): Promise<unknown> =>
      compileMemoryDesk({ flow: '.search(Policies).for((c) => c.input.question)' }),
  ],
  [
    'store-other-agent',
    "a grant on another agent's own memory",
    run({
      flow: recall,
      memory: ['customer-notes:read', 'diary:read'],
      files: {
        'app/support/agents/other/agent.yaml':
          'name: other\nversion: 1.0.0\njob: Other.\nrisk: low\n',
        'app/support/agents/other/memory/Diary.ts': notes(''),
      },
    }),
  ],
  [
    'store-name-clash',
    'two memory classes of one name at two layers',
    run({ flow: recall, files: { 'app/memory/CustomerNotes.ts': notes('') } }),
  ],
  [
    'store-make-bad-name',
    'baori make:memory given a name that ends in Memory',
    (): Promise<unknown> =>
      Promise.resolve().then(() => storeScaffoldOf('memory', ['CustomerMemory'])),
  ],
  [
    'store-make-exists',
    'baori make:memory over a class file that is there',
    (): Promise<unknown> =>
      within({ 'app/memory/CustomerNotes.ts': '' }, (root) =>
        Promise.resolve().then(() => makeMemoryCommand(['CustomerNotes'], keep(root))),
      ),
  ],
]
