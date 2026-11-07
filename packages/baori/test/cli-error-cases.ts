import type { CatalogCode } from '../src/index.js'
import { buildFlagsOf, devPortOf } from '../src/cli/parse-flags.js'
import {
  badCommand,
  badSamples,
  devPartDied,
  goMissing,
  guardStopped,
  noAgents,
  plansFolderLink,
  runtimeMissing,
  explainBadPlan,
  explainNoPlan,
  explainUnknownAgent,
  rebuildKept,
} from '../src/errors/cli.js'

const raising = (raise: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  raise()
}
const refusing = (made: Error) =>
  raising(() => {
    throw made
  })

/** The CLI's catalog entries. Each is also reached through its command in the CLI tests. */
export const cliCases: readonly [CatalogCode, string, () => Promise<unknown>][] = [
  ['bad-command', 'a word that is no command', refusing(badCommand('ship'))],
  ['bad-flag', 'a flag the command does not take', raising(() => buildFlagsOf(['--nope']))],
  ['bad-port', 'a port that is no number', raising(() => devPortOf(['--port', 'abc']))],
  ['no-agents', 'a project with no agent', refusing(noAgents('shop'))],
  ['plans-folder-link', 'a plans folder that is a link', refusing(plansFolderLink('.baori'))],
  ['bad-samples', 'a samples.json that is no array', refusing(badSamples('a.json', 'is empty'))],
  ['go-missing', 'no go on the PATH', refusing(goMissing())],
  ['runtime-missing', 'no runtime folder', refusing(runtimeMissing())],
  ['guard-stopped', 'a guard that stops before serving', refusing(guardStopped('taken'))],
  ['dev-part-died', 'a process that stops on its own', refusing(devPartDied('guard', 'code 1'))],
  ['rebuild-kept', 'a rebuild that does not land', refusing(rebuildKept('no valid plan'))],
  ['explain-no-plan', 'explain with no built plan', refusing(explainNoPlan('refund'))],
  [
    'explain-unknown-agent',
    'explain naming no built agent',
    refusing(explainUnknownAgent('a', ['b'])),
  ],
  ['explain-bad-plan', 'explain on a bad plan file', refusing(explainBadPlan('a.json'))],
]
