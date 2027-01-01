import type { CatalogCode } from '../../../src/errors/codes.js'
import {
  presenceCancelled,
  presenceFileTaken,
  presenceNoKey,
  presenceTimeout,
} from '../../../src/errors/key/presence.js'

const raises = (make: () => Error) => () => Promise.reject(make())

/** The catalog cases of baori key:presence. */
export const presenceCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ['key-presence-cancelled', 'an enrolment the person cancelled', raises(presenceCancelled)],
  ['key-presence-timeout', 'an enrolment nobody confirmed', raises(presenceTimeout)],
  ['key-presence-none', 'a device with no key', raises(() => presenceNoKey('Make one'))],
  [
    'key-presence-file-taken',
    'a file with another key',
    raises(() => presenceFileTaken('key.pem')),
  ],
]
