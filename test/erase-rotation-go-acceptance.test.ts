import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Workstream SD-08 (slice G): subject erase across key rotation and held test messages.
const guard = (name: string): string => `cmd/guard/${name}`
const debt = (id: string): string => readFileSync(`docs/instructions/tech-debt/${id}.md`, 'utf8')

// @obligation AC-26
void test(
  'SD-08 AC-26: an erase after a rotation removes records under the start and previous keys and held messages',
  goProof(guard('TestAC26EraseMatchesCurrentAndPreviousKeyAndHeldMessages')),
)

// @obligation AC-26
void test(
  'SD-08 AC-26: held test messages are registered with the erase and erased for the asked subject',
  goProof(guard('phasehwire/TestAC26HeldTestMessagesAreRegisteredAndErasedForTheAskedSubject')),
)

// @obligation AC-26
void test(
  'SD-08 AC-26: a held message erase matches the whole id, never an id that only contains it',
  goProof('internal/testenv/TestAC26HeldEraseMatchesTheWholeIDNeverPartOfALongerOne'),
)

// @obligation AC-27
void test(
  'SD-08 AC-27: an erase with BAORI_ERASE_SALT unset refuses before anything is erased',
  goProof(guard('TestAC27EraseRefusesWithoutSalt')),
)

// @obligation AC-27
void test('SD-08 AC-27: the rotation debt narrows to older keys and the held message debt closes', () => {
  const rotation = debt('TD-01M7RS62V0HXST65C8S28V0B4V')
  assert.match(rotation, /^status: "closed"$/m)
  assert.match(rotation, /older than the previous one/)
  assert.match(rotation, /BAORI_MEMORY_KEYS_OLDER/)
  assert.match(rotation, /decisions:1968/)
  const held = debt('TD-01M8EWAKRBRGFFRCBWZR8W972A')
  assert.match(held, /^status: "closed"$/m)
  assert.match(held, /^closed_reason: ".*RegisterServerStores.*"$/m)
})

// @obligation AC-28
void test(
  'SD-08 AC-28: the erase tells the person that keys older than the previous one may hold unmatched records',
  goProof(guard('TestAC28EraseNamesOlderKeysItCouldNotMatch')),
)
