import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const door = (name: string): string => `internal/door/${name}`
const connector = (name: string): string => `internal/connector/${name}`
const statements = (name: string): string => `internal/connector/statements/${name}`

void test(
  'AC-23: deliveries repeated and out of order start one run per delivery id, and a signed one with no id is refused',
  goProof(
    door('TestAC23DeliveriesOutOfOrderAndRepeatedStartOneRunPerIDAndOneWithNoIDIsRefused'),
    door('TestAC23AJiraRetryStartsOneRunAndOneWithNoIdentifierIsRefused'),
    door('TestAC23ALinearDeliverySentThreeTimesStartsOneRunAndOneWithNoDeliveryIDIsRefused'),
    door('TestAC23AnIntercomNotificationResentStartsOneRunAndOneWithNoIDIsRefused'),
    door('TestAC23AHighLevelDeliveryWithNoWebhookIDIsRefusedAndARetryStartsOneRun'),
  ),
)

void test(
  'AC-25: a vendor error body that echoes the key leaves no key in the error text',
  goProof(
    connector('TestAC26AFailedTelegramCallsErrorAndLogLineHoldNoBotToken'),
    connector('TestAC25AJiraErrorThatEchoesTheKeyCarriesNoKey'),
    connector('TestAC25AConfluenceErrorThatEchoesTheKeyCarriesNoKey'),
    connector('TestAC25AnIntercomErrorThatEchoesTheTokenCarriesNoToken'),
    connector('TestAC25ALinearRefusalThatRepeatsTheKeyNeverShowsIt'),
  ),
)

void test(
  'AC-36: a MySQL statement runs to its own time limit, never to the limit of the statement before it',
  goProof(
    statements('TestAC36ANextMySQLStatementIsNotHeldToTheEarlierStatementsLimit'),
    statements('TestAC36MaxExecutionTimeStopsAReadAndAWriteWaitsForALockNoLongerThanItsLimit'),
  ),
)
