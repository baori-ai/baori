/**
 * The I10 tools that run a CLI command in process: app_create (baori create), case_save (baori case:add, with what the
 * host says of the session, through the scrub scanner), step_explain (baori explain), test_run (baori test, on fakes),
 * view_open (baori preview) and band_state_read (baori band). Each answers with what the command printed.
 */
import type { Shape } from '@baori/contract/mcp-standard'
import { commandOutcome } from './commands.ts'
import { defineTool, type Args, type Tool } from './define.ts'

const pathField: Shape = { type: 'string', minLength: 1, maxLength: 1024 }
const nameField: Shape = { type: 'string', pattern: '^[a-z][a-z0-9-]{0,62}$' }

const text = (args: Args, key: string): string | undefined =>
  typeof args[key] === 'string' ? args[key] : undefined

const flag = (args: Args, key: string, word: string): string[] => (args[key] === true ? [word] : [])

function caseArgs(args: Args): string[] {
  const madeUpOf = text(args, 'made_up_of')
  const host = text(args, 'host')
  return [
    String(args.file),
    ...(madeUpOf === undefined ? [] : ['--made-up-of', madeUpOf]),
    ...(host === undefined ? [] : ['--host', host]),
  ]
}

export const commandTools: readonly Tool[] = [
  defineTool({
    name: 'app_create',
    description:
      'Creates the Baori app under agents/ from a checked draft description, as baori create does. It never overwrites a file.',
    input: { draft: pathField, folder: pathField },
    required: ['draft'],
    run: (deps, args) => {
      const folder = text(args, 'folder')
      return commandOutcome(deps, 'create', [
        ...(folder === undefined ? [] : [folder]),
        '--draft',
        String(args.draft),
      ])
    },
  }),
  defineTool({
    name: 'case_save',
    description:
      'Saves a test case from a file through the scrub scanner. A real case is saved only when Baori has proof that its scrub hook read a message of this session in the last hour; the host argument does not give that proof. Without it the answer says what is missing. A made-up copy is saved with made_up_of and is committed with the tests.',
    input: {
      file: pathField,
      made_up_of: { type: 'string', pattern: '^[A-Za-z0-9_-]{1,64}$' },
      host: { type: 'string', enum: ['claude', 'codex', 'gemini'] },
    },
    required: ['file'],
    run: (deps, args) => commandOutcome(deps, 'case:add', caseArgs(args)),
  }),
  defineTool({
    name: 'step_explain',
    description:
      "Explains an agent's steps in plain sentences from its compiled plan, as baori explain does. It calls no model.",
    input: { agent: nameField },
    required: ['agent'],
    run: (deps, args) => commandOutcome(deps, 'explain', [String(args.agent)]),
  }),
  defineTool({
    name: 'test_run',
    description:
      "Runs the app's test cases through the guard on fakes, as baori test does. It signs nothing and reaches no real system.",
    input: { made_up: { type: 'boolean' }, scale: { type: 'boolean' } },
    run: (deps, args) =>
      commandOutcome(deps, 'test', [
        ...flag(args, 'made_up', '--made-up'),
        ...flag(args, 'scale', '--scale'),
      ]),
  }),
  defineTool({
    name: 'view_open',
    description:
      'Opens the offline preview of the last session receipt in the browser, as baori preview does.',
    run: (deps) => commandOutcome(deps, 'preview', []),
  }),
  defineTool({
    name: 'band_state_read',
    description: 'Reads what the band shows now, as baori band prints it.',
    run: (deps) => commandOutcome(deps, 'band', []),
  }),
]
