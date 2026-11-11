import type { CatalogCode } from '../../src/index.js'
import { readAnswers } from '../../src/connectors/recorded.js'
import { within } from '../config-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

export const recordCases: readonly Case[] = [
  [
    'connector-answers-unreadable',
    'a recorded answers file that is not one',
    (): Promise<unknown> =>
      within({ '.baori/pinned/tracker.answers.json': '{ "format": 9 }' }, (root) =>
        Promise.resolve().then(() => readAnswers(root, 'tracker')),
      ),
  ],
]
