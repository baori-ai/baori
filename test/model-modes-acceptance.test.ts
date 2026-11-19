import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const mode = 'internal/engine/modelmode/'
const drivers = 'internal/models/'

void test(
  'AC-50: a step on a driver with no callbacks runs live, and a public callback falls back to live',
  goProof(`${mode}TestAC50AStepOnADriverWithNoCallbacksRunsLiveAndAPublicCallbackFallsBackToLive`),
)
void test(
  'AC-51: a callback-capable step with a caller waiting runs live and says why',
  goProof(
    `${mode}TestAC51ACallbackCapableStepWithACallerWaitingRunsLiveAndSaysWhy`,
    `internal/engine/callback/TestAC51ACallbackCapableStepWithACallerWaitingRunsLiveAtRunTimeAndTheRunRecordsWhy`,
  ),
)
void test('AC-52: the switch never picks batch', goProof(`${mode}TestAC52TheSwitchNeverPicksBatch`))
void test(
  'AC-53: the switch picks live for a streamed step and callback for a quiet one on a background driver',
  goProof(
    `${mode}TestAC53TheSwitchPicksLiveForAStreamedStepAndCallbackForAQuietStepOnABackgroundDriver`,
  ),
)
const callback = 'internal/engine/callback/'

void test(
  'AC-54: a callback step parks, resumes in a fresh guard with its cost settled, and a lost webhook fails or retries it',
  goProof(
    `${callback}TestAC59AC54ACallbackStepParksWithItsResponseIDAndResumesInAFreshGuardWithItsCostSettled`,
    `${callback}TestAC54ALostWebhookFailsOrRetriesTheStepOnceDeadlinesModelCallbackPassed`,
  ),
)
void test(
  'AC-55: a webhook and a check-back of the same response resume the step once',
  goProof(`${callback}TestAC55AWebhookAndACheckBackOfTheSameResponseResumeTheStepOnce`),
)
void test(
  'AC-56: a check-back fetches the response by its id and resumes or fails the step',
  goProof(`${callback}TestAC56ACheckBackFetchesTheResponseByItsIDAndResumesOrFailsTheStep`),
)
void test(
  'AC-57: an unsigned or wrongly signed callback is refused and reads no run',
  goProof(
    `${callback}TestAC57AnUnsignedOrWronglySignedCallbackIsRefusedAndTheRunDatabaseIsNotRead`,
    'cmd/guard/TestAC57TheGuardsModelWebhookRefusesAnUnsignedDeliveryAndOneWithNoSecret',
    'internal/server/TestAC57AModelWebhookReachesItsHandlerWithNoKeyByItsConnection',
  ),
)
void test(
  'AC-58: a replayed, forged or expired delivery neither resumes nor changes the run',
  goProof(`${callback}TestAC58AReplayedForgedOrExpiredDeliveryNeitherResumesNorChangesTheRun`),
)
void test(
  'AC-59: the response id is on the parked step in the run database after a restart',
  goProof(
    `${callback}TestAC59AC54ACallbackStepParksWithItsResponseIDAndResumesInAFreshGuardWithItsCostSettled`,
  ),
)
void test(
  'AC-60: Stop drops the reminder and the held answer, refuses a later one and cancels the response',
  goProof(
    `${callback}TestAC60StopDropsTheReminderAndTheHeldAnswerRefusesALaterOneAndCancelsTheResponse`,
  ),
)
void test(
  'AC-61: no model API host is named outside its driver folder',
  goProof(`${drivers}TestAC61NoModelAPIHostIsNamedOutsideItsDriverFolder`),
)
void test(
  'AC-62: the Anthropic and compatible drivers have no background mode, and OpenAI has one',
  goProof(
    `${drivers}TestAC62TheAnthropicAndCompatibleDriversHaveNoBackgroundModeSoTheirStepsRunLive`,
    `${drivers}openai/TestAC62TheOpenAIDriverHasBackgroundMode`,
  ),
)

void test('AC-62: the OpenAI provider facts are recorded with their sources', () => {
  const decisions = readFileSync(`${root}docs/decisions-during-build.md`, 'utf8')
  const entry = decisions.slice(
    decisions.indexOf('OpenAI background mode, webhook and signing facts'),
  )
  for (const source of [
    'https://developers.openai.com/api/docs/guides/background',
    'https://developers.openai.com/api/docs/guides/webhooks',
  ])
    assert.ok(entry.includes(source), source)
  assert.match(entry, /POST \/v1\/responses\/\{id\}\/cancel/)
})
