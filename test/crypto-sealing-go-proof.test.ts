// @obligation AC-10
// @obligation AC-16
// @obligation AC-17
// @obligation AC-18
// @obligation AC-19
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const sealing = (name: string): string => `internal/cryptojob/sealing/${name}`
const memory = (name: string): string => `internal/memory/${name}`
const links = (name: string): string => `internal/mailconfirm/${name}`
const held = (name: string): string => `internal/testenv/${name}`

void test(
  'AC-10: a held test message under the old HMAC derivation opens and is sealed again under HKDF',
  goProof(held('TestAC10AHeldMessageUnderTheOldHMACDerivationOpensAndIsResealedUnderHKDF')),
)

void test(
  'AC-10: the held store derives its keys with HKDF-SHA256 and the old form retires on its end date',
  goProof(held('TestAC10TheStoreDerivesItsKeysWithHKDFAndTheOldFormRetiresOnItsEndDate')),
)

void test(
  'AC-16: a sealed value starts with the tag naming its cipher and key',
  goProof(sealing('TestAC16ASealedValueStartsWithTheTagNamingItsCipherAndKey')),
)

void test(
  'AC-16: a memory field is written with the sealed-format tag',
  goProof(memory('TestAC16AMemoryFieldIsWrittenWithTheSealedFormatTag')),
)

void test(
  'AC-16: a mail link token is written with the sealed-format tag',
  goProof(links('TestAC16ALinkTokenIsWrittenWithTheSealedFormatTag')),
)

void test(
  'AC-16: a held test message is written with the sealed-format tag',
  goProof(held('TestAC16AHeldMessageIsWrittenWithTheSealedFormatTag')),
)

void test(
  'AC-17: a tagged value opens and a value moved to another tenant, memory, subject or field does not',
  goProof(sealing('TestAC17ATaggedValueOpensAndAMovedOneDoesNot')),
)

void test(
  'AC-17: an unknown cipher id is refused in one actionable sentence',
  goProof(sealing('TestAC17AnUnknownCipherIDIsRefusedInOneActionableSentence')),
)

void test(
  'AC-17: a memory field moved to another tenant or field, or with an unknown cipher, is refused',
  goProof(memory('TestAC17AMemoryFieldMovedToAnotherTenantOrFieldOrWithAnUnknownCipherIsRefused')),
)

void test(
  'AC-17: a tagged mail link opens and an unknown cipher or another key is refused',
  goProof(links('TestAC17ATaggedLinkOpensAndAnUnknownCipherOrAnotherKeyIsRefused')),
)

void test(
  'AC-18: a legacy value opens while in date and is sealed with a tag on its next write',
  goProof(sealing('TestAC18ALegacyValueOpensWhileInDateAndIsSealedWithATagOnItsNextWrite')),
)

void test(
  'AC-18: a legacy memory field opens and is sealed with a tag on its next write',
  goProof(memory('TestAC18ALegacyMemoryFieldOpensAndIsSealedWithATagOnItsNextWrite')),
)

void test(
  'AC-18: a legacy mail link token still opens and new tokens are tagged',
  goProof(links('TestAC18ALegacyLinkTokenStillOpensAndNewTokensAreTagged')),
)

void test(
  'AC-19: a real sealed value decodes by following only sealed-format.md',
  goProof(sealing('TestAC19ARealSealedValueDecodesFollowingOnlySealedFormatMD')),
)
