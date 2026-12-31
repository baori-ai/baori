import type { CatalogCode } from '../../../src/errors/codes.js'
import * as evals from '../../../src/errors/make/evals.js'
import {
  makeBadClassName,
  makeExists,
  makeNoProject,
  makeOutsideProject,
  makeStubWord,
} from '../../../src/errors/make/make.js'

const raises = (make: () => Error) => () => Promise.reject(make())

/** The catalog cases of the make commands. Each is also reached through its command in the make tests. */
export const makeCases: readonly [CatalogCode, string, () => Promise<unknown>][] = [
  [
    'make-bad-name',
    'a class name in kebab-case',
    raises(() => makeBadClassName('make:step', 'a-b')),
  ],
  ['make-exists', 'a class that is there', raises(() => makeExists('The file a.ts', 'make:step'))],
  ['make-no-project', 'a folder with no project', raises(() => makeNoProject('/tmp', 'make:step'))],
  ['make-outside-project', 'a linked folder', raises(() => makeOutsideProject('app/steps/A.ts'))],
  [
    'make-stub-word',
    'a template with an unknown word',
    raises(() => makeStubWord('stubs/step.ts.stub', 'nope', ['name'])),
  ],
  [
    'eval-case-broken',
    'an eval case with no outcome',
    raises(() => evals.evalCaseBroken('evals/refund/a.yaml', 'it holds no outcome.')),
  ],
  [
    'eval-scores-broken',
    'a score file cut short',
    raises(() => evals.evalScoresBroken('evals/scores.json', 'it is not JSON')),
  ],
  [
    'eval-folder-outside',
    'a case folder outside the project',
    raises(() => evals.evalFolderOutside('refund', '../cases')),
  ],
  [
    'eval-unknown-agent',
    'an agent nobody made',
    raises(() => evals.evalUnknownAgent('refnd', ['refund'])),
  ],
  ['eval-no-limit', 'an agent with no run budget', raises(() => evals.evalNoLimit('refund'))],
  ['eval-not-confirmed', 'no yes to the spending', raises(() => evals.evalNotConfirmed())],
  [
    'eval-run-not-started',
    'a start the guard could not do',
    raises(() => evals.evalRunNotStarted('refund', 503, ', the store is down')),
  ],
  [
    'eval-input-refused',
    'a case whose input the agent does not take',
    raises(() => evals.evalInputRefused('refund', 'wrong-size', ': /size must be a number')),
  ],
  [
    'capture-refused',
    'a run that did not fail',
    raises(() => evals.captureRefused('R1', 'did not fail', 'Write a case for it.')),
  ],
]
