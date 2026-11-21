/** The later rows of egretProofs in egret-proofs.ts, kept apart so each file stays within the line limit. */
export const egretProofsLater: Record<string, string[]> = {
  'AC-70': [
    'internal/entrywait/TestTD01M75WA7RBAc36TheCapIsTwentyFiveSecondsByDefaultAndSixtyAtMost',
    'internal/server/TestAcceptedCarriesFollowLinks',
  ],
  'AC-71': ['internal/server/TestNoCallerTimesOutSilently'],
  'AC-72': ['internal/server/TestHeartbeatUnderTenMinutes'],
  'AC-73': [
    'internal/drivers/aws/broadcast/TestAPIGatewayWebSocketPassesTheConformanceKit',
    'internal/stream/pusher/TestPusherPassesTheConformanceKit',
    'internal/stream/streamtest/TestIdleStreamStaysOpen',
  ],
  'AC-74': ['internal/mcp/TestTasksAndFallback'],
  'AC-75': [
    'internal/stream/pusher/TestForwardsBatches',
    'internal/stream/relay/TestTextIsForwardedInWholeBatches',
  ],
  'AC-76': [
    'internal/events/TestOversizedEventSentAsReference',
    'internal/server/TestSSEPassesTheConformanceKit',
  ],
  'AC-77': [
    'internal/stream/pusher/TestPrivateChannelAuthPerRun',
    'internal/stream/refs/TestRefFetchChecksPermission',
  ],
  'AC-80': ['internal/server/TestResumeReadsBoundedPages', 'internal/stream/pages/TestPagesOf500'],
  'AC-81': ['internal/stream/streamtest/TestTheKitPassesTheSmallestDriver'],
  'AC-82': [
    'internal/entrywait/TestAnAnswerNeverLeavesAnEmptyWait',
    'internal/server/TestEveryModeEndsOnAVisibleOutcome',
  ],
  'AC-83': ['internal/stream/pusher/TestSoketi'],
  'AC-84': ['internal/launchgate/TestLaunchGateRepeatedEntryCallStartsNoSecondRun'],
  'AC-85': ['internal/launchgate/TestRetryReturnsTheFirstRun'],
  'AC-86': ['internal/mailconfirm/TestGetNeverAnswers'],
  'AC-87': [
    'cmd/guard/framewire/TestConfirmPageReadsUsedLinksFromTheRunDatabase',
    'internal/mailconfirm/TestDoubleSubmitShowsExistingAnswer',
    'internal/store/sqlstore/linktable/TestUsedLinksAreDurableAcrossReplicasAndSpendOnce',
  ],
  'AC-88': ['internal/mailconfirm/TestStateCopy'],
  'AC-90': [
    'internal/mailconfirm/TestHighRiskGoesToFullPageChallenge',
    'internal/mailtext/TestAnApprovalEmailCarriesNoAnswerButton',
  ],
  'AC-91': [
    'internal/connector/mail/TestAnApprovalEmailGoesThroughTheCustomersMailConnection',
    'internal/engine/outbox/TestEachApproverGetsTheirOwnLinkAndNoBusinessDetails',
    'internal/mailtext/TestNoBusinessDetailsByDefault',
  ],
  'AC-92': ['internal/mailconfirm/TestLinkExpiry'],
  'AC-93': ['internal/peers/TestCallerNotOnListRefused'],
  'AC-94': [
    'cmd/connector/TestCallsSinkOnlyWhenTheFeedIsSet',
    'internal/egret/TestCallsStreamKeepsItsOwnMark',
    'internal/peers/TestFailClosedAndLastVerifiedList',
  ],
  'AC-95': [
    'internal/peers/TestListRefusals',
    'internal/peers/TestReplyMustBeSigned',
    'internal/peers/TestReplyMustMatchItsStatusAndKey',
  ],
  'AC-96': ['internal/peers/TestAReplayedSignatureIsRefused'],
  'AC-97': ['internal/peers/TestCallLandsOnFrontDoor'],
  'AC-98': ['internal/peers/TestSlowCalleeFollowsB25', 'internal/peers/TestVerifiedOncePerVersion'],
  'AC-104': ['cmd/guard/framewire/TestNothingSetServesReferencesOnly'],
  'AC-108': ['internal/mailconfirm/TestScannerAndPreviewRecordNothing'],
}
