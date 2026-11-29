// Delivery follow-ups in the guard: both signatures in one Baori-Signature header while a secret rotates, both secrets
// read by name at send time and held nowhere, the owner's resend of a finally failed delivery, and the inline first
// send from the guard that ends the run, the armed wake standing by. Delivery stays at least once: the wake may send
// attempt 1 again under the same Baori-Delivery id. Proven by the Go tests named below.
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const delivery = 'internal/delivery/'
const signing = 'internal/signing/'
const entries = 'internal/entries/'

// @obligation AC-17
// @obligation SV-30
void test(
  'AC-17: inside the rotation window one Baori-Signature header carries both signatures; outside it or with the previous secret unset it is byte-identical to the single signature; a receiver holding either secret verifies',
  goProof(
    `${delivery}TestAC17AnAttemptWithAPreviousSecretCarriesBothSignaturesInOneHeader`,
    `${delivery}TestAC17AnAttemptWithNoPreviousSecretCarriesTheSingleSignatureByteForByte`,
    `${delivery}TestAC17AnUnsetPreviousSecretLeavesTheSingleSignatureInsideTheWindow`,
    `${signing}TestAC17ADoubleSignatureIsTheCurrentAndThePreviousSignatureJoinedByOneComma`,
    `${signing}TestAC17AReceiverHoldingEitherSecretVerifiesADoubleSignature`,
    `${entries}TestAC17AnAddressReadsItsPreviousSecretNameAndWindowFromTheEntries`,
    `${entries}TestAC17AnAddressWithNoPreviousSecretEncodesAsItDidBefore`,
    `${entries}TestAC17AWindowWithNoPreviousSecretNameNeverSignsTwice`,
  ),
)
// @obligation AC-18
// @obligation SV-30
void test(
  'AC-18: with an injected clock, previousUntil one second ahead signs twice, equal to now or past signs once, and the old secret verifies only inside the window',
  goProof(
    `${delivery}TestAC18PreviousUntilOneSecondAheadSignsTwiceAndEqualToNowOrPastSignsOnce`,
    `${entries}TestAC18TheWindowIsOpenOneSecondBeforeItsEndAndShutAtItAndAfter`,
    `${signing}TestAC18AReceiverHoldingOnlyTheOldSecretFailsOnceOnlyTheCurrentSigns`,
  ),
)
// @obligation AC-19
// @obligation SV-31
void test(
  'AC-19: both secrets are read by name at send time and never logged, stored on the run, returned by an API or echoed',
  goProof(
    `${delivery}TestAC19BothSecretsAreReadByNameAtSendTimeAndAppearNowhere`,
    `${delivery}TestAC20AnOwnerResendGoesOutWithTheSameDeliveryIDThroughTheKeyedWakeAndAudited`,
  ),
)
// @obligation AC-20
// @obligation SV-32
void test(
  'AC-20: the owner resends a finally failed delivery with the same Baori-Delivery id through the keyed wake and ladder, audited; 403 not owner, 409 not failed, no body or query',
  goProof(
    `${delivery}TestAC20AnOwnerResendGoesOutWithTheSameDeliveryIDThroughTheKeyedWakeAndAudited`,
    `${delivery}TestAC20AResendRoundFollowsTheLadderAndItsAttemptNumbersContinue`,
    `${delivery}TestAC20ANonOwnerGets403ADeliveryNotFailedGets409AndABodyOrQueryIsRefused`,
  ),
)
// @obligation AC-21
// @obligation SV-32
void test(
  'AC-21: a fourth resend is refused 409 resend_limit_reached; a resend while a round runs is refused 409 resend_in_progress and uses no resend',
  goProof(
    `${delivery}TestAC21AFourthResendIsRefusedResendLimitReached`,
    `${delivery}TestAC21AResendWhileARoundRunsIsRefusedInProgressAndUsesNoResend`,
    `${delivery}TestAC21AResendWhileTheLeaseIsHeldIsRefusedInProgress`,
  ),
)
// @obligation AC-22
// @obligation SV-32
void test(
  'AC-22: two concurrent resend requests start one round through one conditional write under the delivery lease',
  goProof(`${delivery}TestAC22TwoConcurrentResendRequestsStartOneRound`),
)
// @obligation AC-23
// @obligation SV-33
void test(
  'AC-23: the guard ending the run sends attempt 1 at once under the delivery lease, skipped below split.LowTime, and the armed wake then sends nothing',
  goProof(
    `${delivery}TestAC23TheGuardEndingTheRunSendsAttempt1AtOnceAndTheArmedWakeSendsNothing`,
    `${delivery}TestAC23AnInvocationWithLowTimeAtOrAboveSendsInlineAndBelowLeavesAttempt1ToTheWake`,
  ),
)
// @obligation AC-24
// @obligation SV-34
void test(
  'AC-24: a failed or interrupted inline send leaves attempt 1 to the armed wake, which may send it again under the same Baori-Delivery id, and two owners never send at once',
  goProof(
    `${delivery}TestAC24AFailedInlineSendLeavesAttempt1ToTheArmedWake`,
    `${delivery}TestAC24AnInterruptedInlineSendLeavesAttempt1ToTheArmedWake`,
    `${delivery}TestAC24AStopAfterTheReceiverTookAttempt1MaySendAttempt1AgainUnderTheSameDeliveryID`,
    `${delivery}TestAC24TheInlineSendAndTheArmedWakeNeverSendAttempt1AtOnce`,
  ),
)
