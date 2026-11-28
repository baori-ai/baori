// The W0 seams the cloud workstreams build on: the keyed branch and wait-deadline wake names, and the shared
// drivers/rest client with retry, the answer cap, the local-only guard, the token cache and operation polling, proven
// by the Go tests named below.
// @obligation AC-1
// @obligation AC-2
// @obligation AC-3
// @obligation SV-00
// @obligation SV-01S
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const wakes = 'internal/wakes/'
const rest = 'internal/drivers/rest/'

// @obligation AC-1
// @obligation SV-00
void test(
  'AC-1: branch and wait-deadline names round-trip run and attempt, stay under NameLimit and never collide',
  goProof(
    `${wakes}TestAC1ABranchNameGivesBackItsRunGroupAndBranchFromTheNameAlone`,
    `${wakes}TestAC1AWaitDeadlineNameGivesBackItsRunStepAndAttemptFromTheNameAlone`,
    `${wakes}TestAC1AKeyedNameStaysUnderTheNameLimitAndParsesAsAWake`,
    `${wakes}TestAC1AKeyedNameNeverCollidesWithDeliverContinueOrRouteNames`,
  ),
)
// @obligation AC-2
// @obligation SV-01S
void test(
  'AC-2: drivers/rest retries only 429 and 5xx under a deadline, caps answers, stays local in tests, caches tokens and leaks none',
  goProof(
    `${rest}TestAC2OnlyA429OrA5xxAnswerIsRetried`,
    `${rest}TestAC2ARetryWaitsTheRetryAfterTheProviderGave`,
    `${rest}TestAC2TheJitteredWaitIsCappedExponential`,
    `${rest}TestAC2RetriesStopAtTheOverallDeadline`,
    `${rest}TestAC2AnAnswerOverTheCapIsRefusedAndNotRetried`,
    `${rest}TestAC2ATestRunRefusesAHostThatIsNotLocal`,
    `${rest}TestAC2AnAbsoluteAddressOnAnotherHostIsRefusedBeforeItIsSent`,
    `${rest}TestAC2NoTokenOrBodyReachesAnErrorOrALogLine`,
    `${rest}TestAC2ATokenIsCachedUntilShortlyBeforeItExpires`,
    `${rest}TestAC2ACallRefused401SignsInAgainOnce`,
    `${rest}TestAC2ATokenPrintsAndLogsAsRedacted`,
    `${rest}TestAC2ATokenExchangeGivesTheAccessTokenAndItsExpiry`,
    `${rest}TestAC2ARefusedTokenExchangeNamesOnlyTheOAuthCode`,
  ),
)
// @obligation AC-3
// @obligation SV-01S
void test(
  'AC-3: operations are polled by the Azure, Google Cloud and DigitalOcean contracts under an overall deadline',
  goProof(
    `${rest}TestAC3AnAzureAsyncOperationIsPolledAfterItsRetryAfterUntilSucceeded`,
    `${rest}TestAC3AFailedAzureOperationNamesItsCodeNotItsMessage`,
    `${rest}TestAC3AnAzureLocationIsPolledUntilItStopsAnswering202`,
    `${rest}TestAC3AnAzureOperationAddressOnAnotherHostIsNeverPolled`,
    `${rest}TestAC3AGoogleOperationIsPolledUntilDone`,
    `${rest}TestAC3AGoogleOperationDoneWithAnErrorNamesItsCode`,
    `${rest}TestAC3ADigitalOceanDeploymentIsPolledByItsPhase`,
    `${rest}TestAC3APollStopsAtItsOverallDeadline`,
  ),
)
