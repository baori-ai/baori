import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { goProofs } from './go-proofs/runner.js'

const repo = join(import.meta.dirname, '..')
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')

const signing = 'internal/signing/'
const server = 'internal/server/'
const door = 'internal/door/'
const engine = 'internal/engine/'
const memory = 'internal/store/memory/'
const entries = 'internal/entries/'

/**
 * Which Go tests prove which acceptance criterion of the signed webhooks change, as
 * package/TestName, run by name so each criterion passes only when its Go tests pass.
 */
goProofs({
  'AC-2': [
    `${signing}TestAC2RecordedStripeSlackAndZendeskFixturesVerifyAtTheirPinnedClock`,
    `${door}TestAC2AC30AVerifiedStripeDeliveryReadsItsIDFromItsFieldAndRunsAsTheWebhook`,
  ],
  'AC-3': [
    `${signing}TestAC3ATamperedBodyAStaleTimestampOrTheWrongSecretIsRefused`,
    `${server}TestAC3AC31ARefusedDeliveryStartsNothingWritesNoEventAndLogsOnlyItsReason`,
  ],
  'AC-4': [
    `${signing}TestAC4AMissingOrMalformedSignatureHeaderOrAnUnknownSchemeIsRefused`,
    `${server}TestAC4AMissingSignatureHeaderIsRefusedWithTheOneSentence`,
  ],
  'AC-5': [`${signing}TestAC5TheWindowAcceptsExactlyFiveMinutesAndRefusesOneSecondMoreEitherWay`],
  'AC-6': [`${server}TestAC6AForgedDeliveryWithARealIDDoesNotStopTheRealOne`],
  'AC-7': [
    `${door}TestAC7FiftyParallelCallsWithOneKeyStartOneRun`,
    `${door}TestAC7AKeyAfterItsWindowStartsANewRun`,
    `${server}TestAC7AC9FiftyParallelPostsWithOneIdempotencyKeyGetOneRun`,
  ],
  'AC-8': [`${door}TestAC8ASecondCallWaitsForTheFirstRunIDAndAnotherKeyDoesNotWait`],
  'AC-9': [
    `${server}TestAC9ASignedDeliveryRetriedAnswersTheSameRunMarkedReplayed`,
    `${door}TestAC9ADeliverysRepeatKeyIsTheSourceTheConnectionAndTheDeliveryID`,
  ],
  'AC-10': [`${server}TestAC10RetriesWhileTheApprovalHoldsAndAfterItGetTheSameRunAndOneApproval`],
  'AC-12': [
    `${door}TestAC12OneKeyWithADifferentBodyIsRefused`,
    `${server}TestAC12AnIdempotencyKeyWithADifferentBodyIs422`,
  ],
  'AC-13': [
    `${server}TestAC13AC14ABodyThatFailsTheInputIs422NamingThePathOnlyAndNothingStarts`,
    `${door}TestAC13TheInputRefusalNamesTheFieldPath`,
    `${door}TestAC21AC13AnIDThatIsNeitherTextNorANumberIsMissingAndABodyNotJSONIs422`,
  ],
  'AC-14': [`${server}TestAC13AC14ABodyThatFailsTheInputIs422NamingThePathOnlyAndNothingStarts`],
  'AC-15': [
    `${door}TestAC15ABurstPassesTheNextWaitsForItsTokenAndOthersAreUnaffected`,
    `${door}TestAC15ABucketUnderParallelLoadAdmitsExactlyItsBurst`,
  ],
  'AC-16': [
    `${server}TestAC16ASourceAtItsLimitIs429WithRetryAfterAndStartsNothing`,
    `${door}TestAC16OnlyAVerifiedDeliverySpendsTheSourcesTokenAndTheNextWaits`,
  ],
  'AC-17': [
    `${door}TestAC17TheLimiterStaysAtItsCapUnderAFloodOfCallers`,
    `${memory}TestAC17TheRepeatStoreStaysAtItsCapAndForgetsTheOldestFirst`,
    `${memory}TestNFR3TheRepeatOrderStaysBoundedWhenRoutesHaveDifferentWindows`,
  ],
  'AC-18': [
    `${engine}TestAC18AnOutputTheSchemaRefusesEndsTheRunFailedWithTheFieldPathOnly`,
    `${engine}TestAC18ANullOutputAgainstASchemaThatRequiresAFieldEndsTheRunFailedAndStoresNothing`,
    `${server}TestAC18AnOutputItsSchemaRefusesFailsTheRunAndIsNeverServedOrStored`,
  ],
  'AC-20': [`${server}TestAC20ASignedSlackChallengeIsAnsweredAndStartsNothing`],
  'AC-21': [`${server}TestAC21ASignedDeliveryWithNoDeliveryIDIsRefused`],
  'AC-22': [
    `${server}TestAC22AnUnsetSigningSecretRefusesEveryDeliveryNamingTheKey`,
    `${door}TestAC22AnUnsetSecretIsRefusedNamingItsKey`,
  ],
  'AC-25': [`${door}TestAC25ALimitWithNoBurstAdmitsUpToTheCountAsBefore`],
  'AC-29': [`${server}TestAC29FR39HTTPInputThatFailsIsStill400AndNoKeyBehavesAsBefore`],
  'AC-30': [
    `${server}TestAC30ASignedDeliveryStartsItsRunAsTheWebhookThroughItsRoute`,
    `${entries}TestAC30AWebhookIsFoundByItsPathAndIsNeverCallableByAKey`,
  ],
  'AC-31': [`${server}TestAC3AC31ARefusedDeliveryStartsNothingWritesNoEventAndLogsOnlyItsReason`],
})

void test('AC-28: the webhooks and idempotency pages exist, link each other and hold no em dash', () => {
  const webhooks = read('docs/instructions/webhooks/README.md')
  const idempotency = read('docs/instructions/idempotency/README.md')
  assert.match(webhooks, /\.\.\/idempotency|repeatWindow/u)
  assert.match(idempotency, /\.\.\/webhooks\/README\.md/u)
  for (const page of [webhooks, idempotency]) assert.equal(page.includes('\u2014'), false)
})

void test('AC-1, AC-24: the Stripe and Slack packages pass suite version 3 with their signing declared', () => {
  for (const name of ['stripe', 'slack']) {
    const manifest = JSON.parse(read(`packages/connector-${name}/package.json`)) as {
      baori: { suite: number; webhook?: { signing: string } }
    }
    assert.equal(manifest.baori.suite, 3)
    assert.equal(manifest.baori.webhook?.signing, name)
  }
})
