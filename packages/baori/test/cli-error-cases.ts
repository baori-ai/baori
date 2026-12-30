import type { CatalogCode } from '../src/index.js'
import { buildFlagsOf, devPortOf } from '../src/cli/parse-flags.js'
import {
  badCommand,
  badSamples,
  devPartDied,
  goMissing,
  guardStopped,
  imageUnsigned,
  modelBundled,
  noAgents,
  plansFolderLink,
  runtimeMissing,
  explainBadPlan,
  explainNoPlan,
  explainUnknownAgent,
  rebuildKept,
} from '../src/errors/cli.js'
import {
  storyNoGuard,
  storyNoTemplate,
  storyNotFakes,
  storyRealModel,
  storyRunOpen,
  storyUnknownRun,
} from '../src/errors/story/story-errors.js'
import {
  programCannotStart,
  programMismatch,
  programNoPlatform,
  programNotInstalled,
} from '../src/errors/programs/programs.js'
import { makeCases } from './cases/cli/make-error-cases.js'

const raising = (raise: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  raise()
}
const refusing = (made: Error) =>
  raising(() => {
    throw made
  })

const ready = { program: 'guard', package: '@baori/runtime-linux-x64', version: '1.0.0' } as const
const windows = { here: 'win32-x64', known: ['linux-x64'] }

/** The CLI's catalog entries. Each is also reached through its command in the CLI tests. */
export const cliCases: readonly [CatalogCode, string, () => Promise<unknown>][] = [
  ['bad-command', 'a word that is no command', refusing(badCommand('ship'))],
  ['bad-flag', 'a flag the command does not take', raising(() => buildFlagsOf(['--nope']))],
  [
    'bad-number-flag',
    'a size flag that is no number',
    raising(() => buildFlagsOf(['--max-image-mb', 'big'])),
  ],
  ['bad-port', 'a port that is no number', raising(() => devPortOf(['--port', 'abc']))],
  [
    'model-bundled',
    'an image that bundles a model',
    refusing(
      modelBundled([{ path: 'model.gguf', kind: 'weight', detail: 'a .gguf model weight file' }]),
    ),
  ],
  ['image-unsigned', 'an image signed with the wrong key', refusing(imageUnsigned('agent:latest'))],
  ['no-agents', 'a project with no agent', refusing(noAgents('shop'))],
  ['plans-folder-link', 'a plans folder that is a link', refusing(plansFolderLink('.baori'))],
  ['bad-samples', 'a samples.json that is no array', refusing(badSamples('a.json', 'is empty'))],
  ['go-missing', 'no go on the PATH', refusing(goMissing())],
  ['runtime-missing', 'no runtime folder', refusing(runtimeMissing())],
  ['guard-stopped', 'a guard that stops before serving', refusing(guardStopped('taken'))],
  ['guard-not-installed', 'no runtime package', refusing(programNotInstalled(ready))],
  ['guard-mismatch', 'a guard of another release', refusing(programMismatch(ready))],
  ['guard-no-platform', 'Windows', refusing(programNoPlatform('guard', windows))],
  [
    'guard-cannot-start',
    'a guard on a noexec disk',
    refusing(programCannotStart('guard', '/m/guard', 'EACCES')),
  ],
  ['dev-part-died', 'a process that stops on its own', refusing(devPartDied('guard', 'code 1'))],
  ['rebuild-kept', 'a rebuild that does not land', refusing(rebuildKept('no valid plan'))],
  ['explain-no-plan', 'explain with no built plan', refusing(explainNoPlan('refund'))],
  ['story-no-guard', 'story with no guard at the url', refusing(storyNoGuard('http://x'))],
  ['story-not-fakes', 'story from a live guard', refusing(storyNotFakes('live'))],
  ['story-real-model', 'story from a real model run', refusing(storyRealModel())],
  ['story-unknown-run', 'story of a run the guard lacks', refusing(storyUnknownRun('run_2'))],
  ['story-run-open', 'story of a run still going', refusing(storyRunOpen('run_1', 'running'))],
  ['story-no-template', 'story with no built view', refusing(storyNoTemplate())],
  [
    'explain-unknown-agent',
    'explain naming no built agent',
    refusing(explainUnknownAgent('a', ['b'])),
  ],
  ['explain-bad-plan', 'explain on a bad plan file', refusing(explainBadPlan('a.json'))],
  ...makeCases,
]
