import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

import { repo } from './cli-harness.js'

const server = './internal/server/'

const proven = (tests: readonly string[], folder = server): void => {
  const run = `^(${tests.join('|')})$`
  const result = spawnSync('go', ['test', '-count=1', '-v', '-run', run, folder], {
    cwd: join(repo, 'runtime'),
    encoding: 'utf8',
  })
  assert.equal(result.status, 0, result.stdout)
  for (const name of tests) assert.match(result.stdout, new RegExp(`--- PASS: ${name}\\b`), name)
}

void test('AC-13: built serves page and assets, unbuilt gives a sentence, and the rest are refused', () => {
  proven([
    'TestABuiltViewServesThePageAndItsAssets',
    'TestAnUnbuiltViewSaysSoInOneSentenceWithNoDiskPath',
    'TestAPathLeavingTheFolderIsRefusedInASentence',
    'TestASymlinkOutOfTheFolderIsRefusedAndNamesNoDiskPath',
    'TestAFolderPathListsNothing',
    'TestAForeignHostGetsNoPageOrAssetAndNoCORSHeader',
  ])
})

void test('AC-14: the page and assets carry the frame policy and a self only security policy', () => {
  proven(['TestThePageAndAssetsCarryTheFramePolicyAndTheirCachePolicy'])
})

void test('AC-15: the run list is empty, bounded, newest first and stable, with computed totals', () => {
  proven([
    'TestTheRunListOfNoRunsIsEmptyNotNull',
    'TestTheRunListIsBoundedAndNewestFirst',
    'TestEqualStartTimesKeepAStableOrder',
    'TestAWaitingRunShowsItsPendingCount',
    'TestSummarizeReadsDurationAndSpendFromTheEvents',
  ])
})

void test('AC-16: the plan bytes equal the file, and the digest changes with the file on an accepted reload', () => {
  proven([
    'TestTheAgentRouteAnswersThePlanBytesOfTheFileAndTheirDigest',
    'TestTheAgentListCarriesDigestModeAndAllowRemote',
    'TestTheDigestChangesWhenTheFileDoesAndAReloadIsAccepted',
    'TestAnAcceptedSwapChangesThePlansAndTheWorkerTogether',
  ])
})

void test('AC-21: a swap with other digests, another machine or a far worker changes nothing', () => {
  proven([
    'TestASwapWithDigestsThatDifferChangesNothing',
    'TestASwapToAWorkerThatIsNotLoopbackChangesNothing',
    'TestASwapFromAnotherMachineChangesNothing',
    'TestAReloadWithNoBodyBehavesAsBefore',
  ])
})

void test('AC-32: through the guard a settlement goes on or fails as stated, and no second send occurs', () => {
  proven([
    'TestAPageSayingItHappenedLetsTheRunGoOnAndTheWriteIsNeverSentAgain',
    'TestAPageSayingItDidNotHappenFailsTheRunAndNothingIsSentAgain',
  ])
})

void test('AC-18: a run held across a swap finishes on its own worker, in the guard itself', () => {
  proven(['TestARunHeldAcrossASwapFinishesOnItsOldWorkerAndANewRunUsesTheNewOne'])
})
