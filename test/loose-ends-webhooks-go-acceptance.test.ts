import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const door = (name: string): string => `internal/door/${name}`
const signing = (name: string): string => `internal/signing/${name}`
const registration = (name: string): string => `internal/registration/${name}`
const guard = (name: string): string => `cmd/guard/${name}`

void test(
  'AC-41, TD-01M75WA9GXY3DEDHNY4TN1RQQT: previous-signing-secret-accepted-during-rotation, in every scheme, until its end date',
  goProof(
    signing('TestAC41PreviousSigningSecretAcceptedDuringRotation'),
    signing('TestAC41TheEd25519SchemeTakesTheReplacedPublicKeyDuringRotation'),
    signing('TestAC41TheTeamsSchemeHoldsNoPreviousAppID'),
    door(
      'TestAC41TD01M75WA9GXADeliverySignedWithTheReplacedSecretPassesDuringTheRotationAndFailsAfter',
    ),
    door('TestAC41AnEndDateEndsTheWindowAtTheStartOfThatDayAndAnUnreadableOneEndsItNow'),
  ),
)

void test(
  'AC-42: a secret the vendor issues on registration is kept and the old value moves to _PREVIOUS',
  goProof(
    registration('TestAC42AVendorThatIssuesANewSecretOnRegistrationMovesTheOldValueToPrevious'),
    registration('TestAC42KeepWritesANewEnvFileAndLeavesAnEqualValueAlone'),
    registration('TestAC42KeepMovesTheOldValueAndDropsAStaleEndDate'),
  ),
)

void test(
  'AC-42: an issued secret holding #, spaces, quotes, $ or a backslash reads back unchanged through the env reader',
  goProof(
    registration('TestAC42AnIssuedValueReadsBackUnchangedWhateverItHolds'),
    registration('TestAC42AnOldValueHoldingEveryQuoteMovesAsItWasWritten'),
  ),
)

void test(
  'AC-43: an issued secret with a line break or a NUL is refused plainly, nothing written and no key added',
  goProof(registration('TestAC43AValueWithALineBreakOrNULIsRefusedAndAddsNoKey')),
)

void test(
  'AC-43, TD-01M7GM4D6T41KXPF1BPPAGWH0D: connect-registers-webhook-without-duplicate, on the fixture vendor behind the fence',
  goProof(
    registration('TestAC43TD01M7GM4DConnectRegistersWebhookWithoutDuplicate'),
    registration('TestAC43AJSONRecipeCreatesWithNestedFieldsAndReadsTheIssuedSecret'),
  ),
)

void test(
  'AC-44: a registration missing an event or at an old address is drift, and a refusal names the missing scope',
  goProof(
    registration('TestAC44DoctorReportsDriftAndARefusalNamesTheMissingScope'),
    registration('TestAC44AJSONRecipeUpdatesTheRegistrationFoundByAddressByItsNumericID'),
    registration('TestAC44AFormRecipeReportsEveryDriftAndEveryFailure'),
  ),
)

void test(
  'AC-45: a failed or refused registration saves nothing and is reported',
  goProof(
    registration('TestAC45AFailedOrRefusedRegistrationSavesNothing'),
    registration('TestAC45TheWebhooksVerbRefusesWhatItCannotRegister'),
    guard('TestAC45TheGuardRunsTheWebhooksCommandAndRefusesItWithNoVerb'),
    registration('TestAC45AnIssuedSecretThatCannotBeKeptAndAPersonConnectionRegisterNothing'),
    registration('TestAC45EveryFailingCallIsReportedAndNothingIsRegistered'),
    registration('TestAC45ARecipeMissingAFieldIsRefusedByTheChecker'),
  ),
)
