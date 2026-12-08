// @obligation AC-58
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const strict = (name: string): string => `internal/cryptojob/stricter/${name}`
const exported = (name: string): string => `internal/cryptojob/export/${name}`

void test(
  'AC-58: a compiled stricter setting raises the floor, shortens key periods and adds a request lock',
  goProof(
    strict('TestAC58TheCompiledStricterSettingRaisesTheFloorShortensRotationAndAddsARequestLock'),
  ),
)

void test(
  'AC-58: a weaker setting in the compiled plan is refused in one sentence, worded as the Node check',
  goProof(strict('TestAC58AWeakerSettingIsRefusedInOneSentenceLikeTheNodeCheck')),
)

void test(
  'AC-58: no setting keeps the suite, and applying a setting never weakens it',
  goProof(strict('TestAC58NoSettingKeepsTheSuiteAndApplyNeverWeakens')),
)

void test(
  'AC-58: a request lock the suite refuses is returned as an error',
  goProof(strict('TestAC58ARequestLockTheSuiteRefusesIsReturned')),
)

void test(
  'the key export writes owner-only after presence and logs key ids only',
  goProof(exported('TestExportWritesTheKeysOwnerOnlyAfterPresenceAndLogsIDsOnly')),
)

void test(
  'the key export refuses a failed presence check and logs the attempt',
  goProof(exported('TestExportRefusesAFailedPresenceCheckAndLogsTheAttempt')),
)

void test(
  'the key export refuses an existing path and never replaces it',
  goProof(exported('TestExportRefusesAnExistingPathAndNeverReplacesIt')),
)
