import type { CatalogCode } from '../../../src/errors/codes.js'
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
]
