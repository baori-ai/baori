import type { CatalogCode } from '../../../src/errors/codes.js'
import {
  skillBadReference,
  skillMissing,
  skillOtherVersion,
  skillUnreadable,
} from '../../../src/errors/config/models.js'

const raises = (make: () => Error) => () => Promise.reject(make())
const named = { skill: 'replies@1.0.0', file: 'skills/replies/SKILL.md' }

/** The catalog cases of a skill an AI step names. Each is also reached through a build in skill-build.test.ts. */
export const skillCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'skill-bad-reference',
    'no version',
    raises(() => skillBadReference('desk', 'reply', 'replies')),
  ],
  ['skill-missing', 'no skill file', raises(() => skillMissing('desk', 'reply', named))],
  [
    'skill-other-version',
    'another version',
    raises(() => skillOtherVersion('desk', 'reply', { ...named, found: '2.0.0' })),
  ],
  ['skill-unreadable', 'no head', raises(() => skillUnreadable(named.file, 'it holds no text'))],
]
