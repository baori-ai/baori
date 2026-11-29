// The DigitalOcean driver: App Platform by digest after the signature check, Managed PostgreSQL, one project per
// location, VerifyAccess from 403 probes, rollback through the rollback endpoint, and a remove that never deletes the
// database. The Go tests named below prove it on httptest fakes, and the capability page is checked here.
// @obligation AC-51
// @obligation AC-52
// @obligation AC-53
// @obligation AC-54
// @obligation AC-55
// @obligation SV-90
// @obligation SV-91
// @obligation SV-92
// @obligation SV-93
// @obligation SV-94
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const driver = 'internal/drivers/digitalocean/'
const headingsOf = (file: string): string[] => {
  const text = readFileSync(join(root, 'docs/drivers', file), 'utf8')
  const start = text.indexOf('## Capability questions')
  const end = text.indexOf('\n## ', start + 1)
  return [...text.slice(start, end).matchAll(/^### (.+)$/gmu)].map((one) => one[1] ?? '')
}

// @obligation AC-51
// @obligation SV-90
void test('AC-51: docs/drivers/digitalocean.md answers every capability question with dated official sources', () => {
  const page = readFileSync(join(root, 'docs/drivers/digitalocean.md'), 'utf8')
  assert.deepEqual(headingsOf('digitalocean.md'), headingsOf('server.md'))
  assert.deepEqual(headingsOf('digitalocean.md'), headingsOf('aws.md'))
  assert.match(page, /read on 28 November 2026/u)
  assert.match(
    page,
    /https:\/\/docs\.digitalocean\.com\/products\/app-platform\/details\/limits\//u,
  )
  assert.match(page, /ErrNotSupported/u)
  assert.doesNotMatch(page, /\u2014/u)
})

// @obligation AC-52
// @obligation SV-91
void test(
  'AC-52: the DigitalOcean driver passes drivertest.Run on httptest fakes',
  goProof(
    `${driver}TestDigitalOceanDriverPassesDrivertestOnHttptestFakes`,
    `${driver}TestAttachMakesTheSmallestPostgresAndAnAppPinnedByDigestWithTLSAndATrustedSource`,
    `${driver}TestListingsFollowEveryPageOfTheAnswer`,
  ),
)

// @obligation AC-53
// @obligation SV-92
void test(
  'AC-53: VerifyAccess names each missing scope from 403 probes',
  goProof(
    `${driver}TestVerifyAccessNamesEachMissingScopeFromItsOwn403Probe`,
    `${driver}TestVerifyAccessReadsTheAccountFirstAndNamesAMissingAccountScope`,
    `${driver}TestVerifyAccessWithEveryScopeNamesNothingMissingAndTreatsNoRegistryYetAsHeld`,
  ),
)

// @obligation AC-54
// @obligation SV-93
void test(
  'AC-54: deploy is by digest only after the signature check, rollback uses the rollback endpoint and refuses beyond the kept deployments',
  goProof(
    `${driver}TestDeployIsByDigestAfterTheSignatureCheckAndAnUnsignedImageSendsNothing`,
    `${driver}TestDeployResendsTheEncryptedSecretAndNeverThePlainValue`,
    `${driver}TestRollbackValidatesThenUsesTheRollbackEndpointWithSkipPin`,
    `${driver}TestRollbackToRefusesADigestBeyondTheNewestTenSuccessfulDeployments`,
  ),
)

// @obligation AC-55
// @obligation SV-94
void test(
  'AC-55: remove never deletes the database, Sleep and Wake say not supported, estimates are labelled and no token reaches an output',
  goProof(
    `${driver}TestRemoveDeletesTheAppAndNeverTheDatabaseOrRegistryAndAskingTwiceIsSafe`,
    `${driver}TestSleepAndWakeSayTheyAreNotSupportedBecauseOneInstanceAlwaysRuns`,
    `${driver}TestEstimateIsLabelledAndShowsTheAlwaysOnFixedMonthlyCost`,
    `${driver}TestNoTokenReachesAnErrorALogOrAnythingSent`,
  ),
)
