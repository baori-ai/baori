import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`
const channels = (name: string): string => `internal/channels/${name}`
const connections = (name: string): string => `internal/connections/${name}`

void test(
  'AC-2: approval-card-slack-shows-addressees-when-shows-omits',
  goProof(engine('TestAC2ApprovalCardSlackShowsAddresseesWhenShowsOmits')),
)

void test(
  'AC-3: approval-card-teams-shows-addressees-when-shows-omits',
  goProof(engine('TestAC3ApprovalCardTeamsShowsAddresseesWhenShowsOmits')),
)

void test(
  'AC-1, TD-01M7J92ZR93YWP05Q74JVAWWQG: a mail approval with no shows names its recipients and fixed From',
  goProof(engine('TestTD01M7J92ZR9AC1AMailApprovalWithNoShowsNamesItsRecipientsAndTheFixedFrom')),
)

void test(
  'AC-5: the guard reads the same addressee fields from every shipped package as the framework',
  goProof(connections('TestAC5GoReadsTheSameAddresseeFieldsAsTheFrameworkFromEveryShippedPackage')),
)

void test(
  'AC-6: an empty addressee reads nobody named and an unreadable one not known in the guard',
  goProof(
    connections('TestAC6AnEmptyAddresseeReadsNobodyNamedAndAnUnreadableOneNotKnown'),
    connections('TestAC6TheSenderOfASignedInWriteNamesTheAccountOrIsNotKnown'),
  ),
)

void test(
  'AC-7: a chat card past its limit shows the count and sends the approver to the console',
  goProof(
    channels('TestAC7TheSharedCardCarriesTheAddresseeRowsAndCountsThemPastALimit'),
    channels('slack/TestAC7ASlackCardPastItsLimitShowsTheCountAndSendsTheApproverToTheConsole'),
    channels('teams/TestAC7ATeamsCardPastItsLimitShowsTheCountAndSendsTheApproverToTheConsole'),
  ),
)

void test(
  'AC-7: names in the Name <address> form are measured after escaping, so the card counts them before Slack caps it',
  goProof(
    channels(
      'slack/TestAC7NamesInTheNameAddressFormAreMeasuredAfterEscapingAndCountedBeforeSlacksCap',
    ),
  ),
)

void test(
  'AC-8: the guard, Slack and Teams lay out From, To, Cc, Bcc, Reply-To and Invitees in order above the values',
  goProof(
    connections('TestAC8AddresseeRowsComeFromFirstThenToCcBccReplyToAndInviteesWhateverTheShows'),
    connections('TestAC8AWriteThatAddressesNobodyOrIsNoPackageWriteKeepsItsShows'),
    channels('slack/TestAC8SlackShowsFromToAndCcInOrderAboveTheOtherValues'),
    channels('teams/TestAC8TeamsShowsFromToAndCcInOrderAboveTheOtherValues'),
    channels('channeltest/TestAC8TheAddressedCardNamesFromToAndCcInOrder'),
  ),
)
