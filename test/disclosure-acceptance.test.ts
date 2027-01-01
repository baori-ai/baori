// @obligation AC-132, AC-133, AC-135
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`
const server = (name: string): string => `internal/server/${name}`
const words = (name: string): string => `internal/disclosure/${name}`

void test(
  'AC-132: the first message of a conversation holds the sentence once in email and each channel, and the second does not',
  goProof(
    engine('TestAC132TheFirstMessageOfAConversationOpensWithTheSentenceOnceInEachChannel'),
    engine('TestAC132AnotherPersonInTheSameConversationIsToldAndAnAgentThatIsOffTellsNobody'),
  ),
)

void test(
  'AC-132: an API answer, its signed delivery and the start event the view draws carry the sentence on the first run only',
  goProof(
    server(
      'TestAC132AnAPIAnswerAndItsSignedDeliveryCarryTheSentenceOnTheFirstRunOfAConversationOnly',
    ),
    engine('TestAC132TheRunCarriesTheSentenceForTheCallingAppOnceAConversation'),
  ),
)

void test(
  'AC-132: a conversation whose first contact cannot be proved shows the sentence again',
  goProof(
    words('TestAC132AnEarlierRunProvesAFirstContactOnlyWhenItKeptAMessageThatHeldTheSentence'),
    words('TestAC132AStoreThatCannotKeepAFirstContactIsLoggedAndTheAgentSaysItAgain'),
    words('TestAC132OnlyAMessageOfAnAgentThatTellsPeopleIsTouched'),
    engine('TestAC132APrivateNoteHoldsNoSentenceAndTheFirstReplyTheCustomerReadsDoes'),
    words('TestAC132AMessageThatIsTooLongOnlyWithTheSentenceNamesTheSentenceAsTheCause'),
  ),
)

void test(
  'AC-133: a repeated delivery and a resumed run do not repeat the sentence, and a resent first reply still holds it',
  goProof(
    server('TestAC133ARepeatedRequestGivesItsOwnRunAgainAndStartsNoSecondFirstMessage'),
    engine('TestAC133ARunResumedAfterItsFirstMessageDoesNotRepeatTheSentence'),
    engine('TestAC133AFirstMessageThatFailedToSendStillHoldsTheSentenceWhenItIsSentAgain'),
  ),
)

void test(
  'AC-135: the approver sees the sentence, may not take it out, and the sent bytes are the approved ones',
  goProof(
    engine('TestAC135AnApproverSeesTheSentenceAndTheSentBytesAreTheApprovedOnes'),
    engine('TestAC135AnApprovedMessageKeepsItsWordsWhenAnotherRunToldThePersonMeanwhile'),
    engine('TestAC135AnApproverMayRewordTheMessageButNotTakeTheSentenceOut'),
    engine('TestAC135AMessageTooLongWithTheSentenceFailsBeforeAPersonIsAskedAndSaysWhy'),
    words(
      'TestAC135AChangeThatSendsANoteToTheCustomerMustSayTheSentenceAndOneThatKeepsItPrivateNeedNot',
    ),
    words('TestAC135TheRowIsAddedToShownValuesOnlyForAMessageThatOpensWithTheSentence'),
  ),
)
