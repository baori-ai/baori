// @obligation AC-139
// @obligation AC-140
// @obligation AC-141
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { promisify } from 'node:util'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = join(import.meta.dirname, '..')

void test(
  'AC-139: two running guards seal under a rotated memory key within 5 minutes with no restart, and find the same subject',
  goProof(
    'cmd/guard/TestAC139TwoRunningGuardsSealUnderARotatedMemoryKeyWithNoRestart',
    'cmd/guard/TestAC35ARotatedMemoryKeyInTheKeyStoreSealsAfterARestart',
  ),
)

/** A Docker proof: npm run test:dockerproofs runs it against the Data API emulator, and here it only has to exist. */
void test('AC-140: recall, both searches and remember as the first request of a paused database are a Docker proof', async () => {
  const name = 'TestAC140TheFirstRequestOfAPausedClusterIsAnsweredForRecallSearchAndRemember'
  const source = readFileSync(
    join(root, 'runtime/internal/store/dataapi/resume_first_test.go'),
    'utf8',
  )
  assert.ok(source.startsWith('//go:build dockerproofs\n'))
  for (const step of ['"recall"', '"search by words"', '"search by meaning"', '"remember"'])
    assert.ok(source.includes(`first(${step}`), step)
  const { stdout } = await promisify(execFile)(
    'go',
    ['test', '-tags', 'dockerproofs', '-list', `^${name}$`, './internal/store/dataapi'],
    { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
  )
  assert.match(stdout, new RegExp(`^${name}$`, 'mu'))
})

const server = 'internal/server/'
const store = 'internal/store/dataapi/'

void test(
  'AC-141: a door waits for a database that wakes in 15.9 seconds, names one that needs 32.7 by 25, and records nothing twice',
  goProof(
    `${server}TestAC141ARecallIsAnsweredWhenTheDatabaseWakesIn15Point9Seconds`,
    `${server}TestAC141ADatabaseThatNeeds32Point7SecondsIsNamedBy25AndTheRetryRecallsWithNothingRecordedTwice`,
    `${server}TestAC141ACallThatIsNotAdmittedNeverWakesTheDatabaseAndTheControlsNeverWaitForIt`,
    `${server}TestAC141TimeSpentWakingCountsAgainstTheTimeACallerWaits`,
    `${store}TestAC141AWakingClusterIsLookedAtEachSecondAndTakenAsAwakeForFourMinutes`,
    `${store}TestAC141AClusterStillWakingGivesErrResumingInsideTheTimeAndAnyOtherFailureIsLeftToTheStatement`,
  ),
)
