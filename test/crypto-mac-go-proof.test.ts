// @obligation AC-64
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const golden = (name: string): string => `internal/cryptojob/${name}`

void test(
  'AC-64: the mac, keyedDigest and kdf jobs give the golden values pinned from today',
  goProof(golden('TestAC64TheJobsGiveTheGoldenValues')),
)

void test(
  'AC-64: memory keys, subject digests and erase fingerprints stay byte-identical',
  goProof(golden('TestAC64MemoryKeysAndSubjectDigestsStayTheSame')),
)

void test(
  'AC-64: slow tool tickets and stream tickets stay byte-identical',
  goProof(golden('TestAC64TicketsAndStreamTicketsStayTheSame')),
)

void test(
  'AC-64: picture digests stay byte-identical',
  goProof(golden('TestAC64PictureKeysStayTheSame')),
)

void test(
  'AC-64: an empty key gives no stamp that opens',
  goProof(golden('TestAC64AnEmptyKeyGivesNoStampThatOpens')),
)

void test(
  'AC-64: vendor verification reads its allowed schemes from vendor-schemes.json',
  goProof(golden('TestAC64SigningReadsItsSchemesFromTheVendorList')),
)
