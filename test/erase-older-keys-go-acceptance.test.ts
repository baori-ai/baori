import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Workstream C4 (plan LW-14): subject show and erase reach records under keys older than the previous one.
const guard = (name: string): string => `cmd/guard/${name}`

// @obligation AC-35
// @obligation LW-14
void test(
  'AC-35: show finds and erase removes a record under a key listed in BAORI_MEMORY_KEYS_OLDER',
  goProof(guard('memoryerase/TestAC35ShowFindsAndEraseRemovesARecordUnderAKeyTwoRotationsBack')),
)

// @obligation AC-35
// @obligation LW-14
void test(
  'AC-35: an unset or empty list behaves as today and a malformed list is refused',
  goProof(guard('memoryerase/TestAC35AnUnsetListBehavesAsTodayAndAMalformedOneIsRefused')),
)

// @obligation AC-35
// @obligation LW-14
void test(
  'AC-35: the list parser reads entries and treats unset or empty as none',
  goProof('internal/memory/TestAC35OlderKeysReadsAListAndTreatsUnsetOrEmptyAsNone'),
)

// @obligation AC-35
// @obligation LW-14
void test(
  'AC-35: a bad entry or a long list is refused without printing the value',
  goProof('internal/memory/TestAC35OlderKeysRefusesABadEntryOrALongListWithoutPrintingTheValue'),
)

// @obligation AC-35
// @obligation LW-14
void test('AC-35: the rotation debt is closed and names the list', () => {
  const debt = readFileSync('docs/instructions/tech-debt/TD-01M7RS62V0HXST65C8S28V0B4V.md', 'utf8')
  assert.match(debt, /^status: "closed"$/m)
  assert.match(debt, /BAORI_MEMORY_KEYS_OLDER/)
})
