import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const server = (name: string): string => `internal/server/${name}`
const door = (name: string): string => `internal/door/${name}`
const entries = (name: string): string => `internal/entries/${name}`

void test(
  'AC-45: a signed delivery of three events to a .on route starts three runs, one per event',
  goProof(
    server('TestAC45AC57ThreeEventsStartARunEachPerSubscribedRouteAndThePlainRouteKeepsItsEvents'),
    door(
      'TestAC45AC57ThreeEventsPlanARunEachForEverySubscribedRouteAndThePlainRouteKeepsItsEvents',
    ),
    door('TestAC45AC46ThreeEventsStartThreeRunsAndAReplayAnswersTheSameIDsMarkedReplayed'),
  ),
)

void test(
  'AC-46: a replayed delivery starts no run and answers the first 202 with the same run ids, marked replayed',
  goProof(
    server('TestAC46AReplayedDeliveryStartsNothingAndAnswersTheFirstRunIDsMarkedReplayed'),
    door('TestAC45AC46ThreeEventsStartThreeRunsAndAReplayAnswersTheSameIDsMarkedReplayed'),
  ),
)

void test(
  'AC-48: one new event in a replay starts one run, and two identical deliveries at once start three in total',
  goProof(
    server('TestAC48OneNewEventInAReplayStartsOneRunPerRouteAndTwoAtOnceStartNothingExtra'),
    door('TestAC48ANewEventInAReplayStartsOneRunAndTwoDeliveriesAtOnceStartThreeInTotal'),
  ),
)

void test(
  'AC-49: a run that cannot be recorded answers 503, and the resend starts only the missing run',
  goProof(
    server('TestAC49ARunThatCannotBeRecordedAnswers503AndTheResendStartsOnlyTheMissingRuns'),
    door('TestAC49ARunThatCannotStartAsksForAResendThatStartsOnlyTheMissingRun'),
  ),
)

void test(
  'AC-50: malformed and unsubscribed events are logged and start nothing; a delivery no route takes is 200',
  goProof(
    server('TestAC50AMalformedOrUnsubscribedEventIsLoggedAndADeliveryNoRouteTakesIs200'),
    door('TestAC50AMalformedAndAnUnsubscribedEventStartNothingAndAreNamedByTypeAndID'),
  ),
)

void test(
  'AC-51: a signed delivery of 101 events is refused whole with 413 and starts no run',
  goProof(
    server('TestAC51AC53AnOversizedOrAlteredDeliveryStartsNoRun'),
    door('TestAC51ADeliveryOfMoreThanAHundredEventsIsRefusedWholeWith413'),
  ),
)

void test(
  'AC-53: a body altered after signing fails the signature before any event is split',
  goProof(
    server('TestAC51AC53AnOversizedOrAlteredDeliveryStartsNoRun'),
    door('TestAC53AnAlteredBodyFailsTheSignatureBeforeAnyEventIsSplit'),
  ),
)

void test(
  'AC-54: a Stripe, HubSpot v3 or Zendesk event delivery signed more than 5 minutes ago is refused',
  goProof(door('TestAC54AStripeHubSpotOrZendeskEventDeliverySignedOverFiveMinutesAgoIsRefused')),
)

void test(
  'AC-55: a GitHub event run receives its event and payload, and types are read as each package declares',
  goProof(door('TestAC55AGitHubEventRunGetsItsEventAndPayloadAndTypesAreReadAsDeclared')),
)

void test(
  'AC-56: the run input carries when the event happened, and extra vendor fields do not refuse it',
  goProof(door('TestAC56TheRunInputCarriesWhenTheEventHappenedAndExtraFieldsStayOnIt')),
)

void test(
  'AC-57: a plain route keeps its {events} input and each .on route gets its own run',
  goProof(
    server('TestAC45AC57ThreeEventsStartARunEachPerSubscribedRouteAndThePlainRouteKeepsItsEvents'),
    entries('TestAC57RoutesOnOneSourceAreFoundTogetherWithTheirSubscribedShapes'),
  ),
)
