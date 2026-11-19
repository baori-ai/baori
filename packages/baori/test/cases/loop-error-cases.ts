import type { CatalogCode } from '../../src/index.js'
import { compile } from '../__fixtures__/compile.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const loops = (name: string) => () => compile('flows/loops/loops.ts', name)

/** The refusals of each and reduce lines. */
export const loopCases: readonly Case[] = [
  ['loop-value-at-build', 'a loop that reads its item while the flow is built', loops('readsItem')],
  ['loop-list-not-list', 'a loop whose list is not a list (AC-20)', loops('notList')],
  ['loop-key-clash', 'two loops with one key (AC-20)', loops('twoLoops')],
  [
    'research-bad-caps',
    'a research line with a cap below one (AC-23)',
    (): Promise<unknown> => compile('flows/loops/research.ts', 'badCaps'),
  ],
]
