// @obligation AC-14
// @obligation AC-15
// @obligation AC-16
// @obligation AC-17
// @obligation AC-18
// @obligation AC-19
// @obligation AC-20
// @obligation AC-21
// @obligation AC-22
// @obligation AC-23
// @obligation AC-24
// @obligation AC-25
// @obligation AC-26
// @obligation LW-06
// @obligation LW-07
// @obligation LW-08
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const delivery = (name: string): string => `internal/delivery/${name}`
const guard = (name: string): string => `cmd/guard/${name}`
const server = (name: string): string => `internal/server/${name}`
const dockerFile = 'runtime/internal/delivery/delivery_dockerproofs_test.go'
const entry = 'docs/instructions/tech-debt/TD-01M7NE1A7PSNM8FAFVSKRX0P5G.md'

const listed = (name: string): Promise<string> =>
  new Promise((resolve) => {
    const args = ['test', '-tags', 'dockerproofs', '-list', `^${name}$`, './internal/delivery']
    execFile(
      'go',
      args,
      { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve(error === null ? stdout : `${error.message}\n${stderr}`)
      },
    )
  })

void test(
  'AC-14: a rebinding name, an http url or a 301/302 is refused and nothing reaches that address',
  goProof(
    delivery('TestAC14ARebindingNameAnHTTPURLOrARedirectIsRefusedAndNothingReachesThatAddress'),
  ),
)

void test(
  'AC-15: HTTPS_PROXY is not used and only the fence-checked address is dialled',
  goProof(delivery('TestAC15TheProxyInTheEnvironmentIsNotUsedAndOnlyTheCheckedAddressIsDialled')),
)

void test(
  'AC-16: two sends carry one Baori-Delivery id, each freshly signed, verified at 299 s and refused at 301 s',
  goProof(
    delivery('TestAC16TwoSendsCarryOneDeliveryIDAndEachAFreshSignatureVerifiedInsideTheWindowOnly'),
  ),
)

void test(
  'AC-17: an output over the cap is left out of the versioned body, which points to GET /api/runs/<id>',
  goProof(delivery('TestAC17AnOutputOverTheCapIsLeftOutAndTheBodyPointsToTheRun')),
)

void test(
  'AC-18: 2xx delivers, 408/429/5xx/timeout retry, 3xx and 404 stop',
  goProof(delivery('TestAC18TwoXXDeliversRetryableAnswersRetryAndRedirectsAndOtherFourXXStop')),
)

void test(
  'AC-19: a bad Baori-Deliver-To is 400 before any run, naming no address',
  goProof(server('TestAC19ABadBaoriDeliverToIs400BeforeAnyRunAndNamesNoAddress')),
)

void test(
  'AC-20: every final status arms deliver-<run>-1 and writes pending in the same update',
  goProof(
    delivery('TestAC20EveryFinalStatusArmsTheFirstWakeAndWritesPendingInTheSameUpdate'),
    delivery('TestAC20ALateWriteOfAnEndedRunKeepsTheStoredDeliveryAndArmsNothingAgain'),
    delivery('TestAC20AFirstWakeTheSchedulerNeverArmsWritesTheDeliveryFailedNotPending'),
    guard(
      'TestAC20ThroughTheServeWiringARunThatPicksADeclaredAddressArmsItsFirstDeliveryWakeAtRunEnd',
    ),
  ),
)

void test(
  'AC-21: retries are armed at 1m, 5m, 30m, 2h and 12h, each deleting itself, and no seventh',
  goProof(
    delivery('TestAC21AnAlways500ReceiverGetsWakesAt1m5m30m2hAnd12hEachDeletingItselfAndNoSeventh'),
  ),
)

void test(
  'AC-22: a duplicate, missing, settled or stale deliver wake sends nothing extra and advances once',
  goProof(delivery('TestAC22ADuplicateMissingSettledOrStaleWakeSendsNothingExtraAndAdvancesOnce')),
)

void test(
  'AC-23: after six failures the run shows delivery failed in plain words and leaks no secret, IP or body',
  goProof(
    delivery('TestAC23SixFailedAttemptsLeaveAPlainSentenceAndNoSecretIPOrReceiverBodyAnywhere'),
    server('TestAC23AfterSixFailuresTheRunShowsDeliveryFailedInPlainWordsAndLeaksNothing'),
  ),
)

void test(
  'AC-24: a removed declaration stops, a changed url is sent to the current declaration',
  goProof(
    delivery('TestAC24ARemovedDeclarationStopsAndAChangedURLIsSentToTheCurrentDeclaration'),
    delivery('TestAC24ASecretNameUnderBAORIIsRefusedAtSendTimeEvenWhenTheEnvironmentHoldsIt'),
    guard(
      'TestAC24GuardWakeRunsTheKeyedDeliverHandlerAndARemovedDeclarationStopsWithARecordedFailure',
    ),
    guard('TestAC24APassingEntriesReadErrorIsGivenBackSoTheDeliverWakeIsRetried'),
  ),
)

void test(
  'AC-25: no header, a scheduled run or a wake-started run delivers nowhere and reads as today',
  goProof(
    delivery('TestAC25ARunWithoutADeliveryEndsArmingNothingAndItsJSONIsAsBefore'),
    server('TestAC25NoHeaderAScheduledRunOrAnMCPCallDeliversNowhereAndTheRunReadsAsToday'),
  ),
)

void test('AC-26: a guard restarted between run end and send on Postgres still delivers, one Docker proof', async () => {
  const name = 'TestAC26AGuardRestartedBetweenRunEndAndFirstSendStillDeliversWithOneDeliveryID'
  const source = readFileSync(join(root, dockerFile), 'utf8')
  assert.ok(source.startsWith('//go:build dockerproofs\n'), `${dockerFile} is not dockerproofs`)
  assert.match(source, new RegExp(`\\nfunc ${name}\\(t \\*testing\\.T\\) \\{`, 'u'))
  assert.match(source, /postgres\.Open/u)
  const out = await listed(name)
  assert.match(out, new RegExp(`^${name}$`, 'mu'), `go test -list did not find ${name}:\n${out}`)
})

void test('AC-26: the run output delivery entry is closed', () => {
  const text = readFileSync(join(root, entry), 'utf8')
  assert.match(text, /^status: "closed"$/mu)
  assert.match(text, /closed_reason: ".*01M8H38H04P9R43F3F1S7BHCNW/u)
})
