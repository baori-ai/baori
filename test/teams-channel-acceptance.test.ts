import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const signing = (name: string): string => `internal/signing/${name}`

void test(
  'FR-53: a Teams token is taken only when signed by an endorsed key for this bot and in time',
  goProof(
    signing('TestAC37ATeamsTokenSignedForThisBotIsTakenWithItsServiceAddress'),
    signing('TestAC37ABadExpiredForeignOrUnendorsedTeamsTokenIsRefused'),
    signing('TestAC37MicrosoftsPublishedKeysAreReadByIDWithTheirEndorsements'),
  ),
)

const server = (name: string): string => `internal/server/${name}`
const teams = (name: string): string => `internal/channels/teams/${name}`

void test(
  'AC-36: the Teams channel passes the same tests as Slack on the Teams fake',
  goProof(
    teams('TestAC36TheTeamsFakePassesTheDriverConformance'),
    server('TestAC36ATeamsCardPostsAndAnApproveInItResumesTheRun'),
    server('TestAC36AndAC39ARefusedTeamsPressRecordsNothingAndRepliesInItsInvokeOnly'),
    server('TestAC36TheRunsOwnStarterIsRefusedInTeamsAsInSlack'),
    server('TestAC36OneIdentityInSlackAndTeamsCountsOnce'),
    server('TestAC36AndAC37ATeamsAnswerAtTheDeadlineOnTheFakeClockIsLate'),
  ),
)

void test(
  'AC-37: a bad, expired or foreign-tenant Teams answer is refused, the deadline on a fake clock',
  goProof(
    server('TestAC37AndAC38AForgedExpiredOrMismatchedTokenReachesNothing'),
    server('TestAC37AndAC39APressFromAnotherTenantIsRefusedAndTheCardStaysAnswerable'),
    server('TestAC36AndAC37ATeamsAnswerAtTheDeadlineOnTheFakeClockIsLate'),
    teams('TestAC37ThePublishedKeysAreFetchedOnceAndKeptADay'),
  ),
)

void test(
  'AC-38: a replayed, forged or wrong-tenant Teams answer is refused and recorded with who and when',
  goProof(
    server('TestAC38AReplayedTeamsAnswerChangesNothing'),
    server('TestAC37AndAC38AForgedExpiredOrMismatchedTokenReachesNothing'),
    server('TestAC37AndAC39APressFromAnotherTenantIsRefusedAndTheCardStaysAnswerable'),
  ),
)

void test(
  'AC-39: each Teams refusal is shown to its presser alone and the card stays answerable',
  goProof(
    server('TestAC36AndAC39ARefusedTeamsPressRecordsNothingAndRepliesInItsInvokeOnly'),
    server('TestAC37AndAC39APressFromAnotherTenantIsRefusedAndTheCardStaysAnswerable'),
    'internal/channels/TestAC39AWaitingChannelGetsEveryReplyInItsInvokeAndNoCallOfItsOwn',
  ),
)

void test(
  'AC-40: a Teams change form closed without submit records nothing until the deadline',
  goProof(
    server('TestAC40AChangeFormClosedWithoutSubmitLeavesTheApprovalOpenUntilItsDeadline'),
    teams('TestAC40AFormSentWithNoFieldReadsAsClosed'),
  ),
)

void test(
  'AC-41: a Teams change with an extra or renamed field is refused in the guard',
  goProof(
    server('TestAC41AChangeWithAnExtraOrRenamedFieldIsRefusedInTheGuard'),
    teams('TestAC41EveryFieldSentWithTheFormIsAChangeTheGuardChecks'),
  ),
)

void test(
  'AC-42: a Teams answer whose reply address is outside the declared hosts makes no call',
  goProof(
    server('TestAC42AnAnswerWhoseReplyAddressIsOutsideTheHostsIsRefusedWithNoCall'),
    teams('TestAC42AReplyAddressOutsideTheDeclaredHostsIsOutside'),
    signing('TestAC42ATeamsAnswerIsTakenOnlyWhenItsReplyAddressIsTheTokens'),
    'cmd/guard/TestAC42ATeamsPressIsCheckedAgainstTheConnectionsOwnHosts',
  ),
)

void test(
  'AC-43: Slack and Teams show the same card content and change form fields',
  goProof(
    teams('TestAC43ASlackAndATeamsCardShowTheSameContentAndButtons'),
    teams('TestAC43TheChangeFormHoldsTheSameFieldsAsSlacksModal'),
    server('TestAC43TheTeamsChangeFormHoldsOnlyTheFieldsAPersonMayChangeAndApprovesThem'),
  ),
)

void test(
  'AC-44: a Teams change submitted after the deadline is refused for its presser alone',
  goProof(
    server('TestAC44AChangeSentAfterTheDeadlineIsRefusedForItsPresserAlone'),
    'internal/channels/TestAC44AChangePressAfterTheDeadlineOrOnAnAnsweredApprovalOpensNoForm',
  ),
)

void test(
  'AC-61: no Teams token reaches an event, a card or a log',
  goProof(server('TestAC61NoTeamsTokenReachesAnEventACardOrALog')),
)
