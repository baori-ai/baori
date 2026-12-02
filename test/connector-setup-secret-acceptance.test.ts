import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const setup = 'internal/egret/setup/'
const egret = 'internal/egret/'
const connector = 'cmd/connector/'

const wiredPage = `${connector}TestAC10TheWiredSetUpPageTakesTheKeyAndTheConnectorEnrolsWithIt`
const wiredSettings = `${connector}TestAC13TheWiredSetUpPageFollowsItsSettings`
const settingsKey = `${egret}TestAC13TheSettingsKeyWinsOverThePage`

// @obligation AC-10
void test(
  'AC-10: with the digest set the connector serves the set-up page on its public address and enrols only with the matching key',
  goProof(
    `${setup}TestAC10TheFormOpensAndTheWaitEndsWithTheMatchingKey`,
    `${egret}TestAC10TheConnectorEnrolsOnlyOnceThePageHoldsTheKey`,
    wiredPage,
  ),
)

// @obligation AC-11
void test(
  'AC-11: a wrong key is refused, counted per caller and for the whole page, and never echoed, while the right key is always taken',
  goProof(`${setup}TestAC11AWrongKeyIsRefusedCountedAndNeverEchoed`, wiredSettings),
)

// @obligation AC-12
void test(
  'AC-12: two correct keys at once hold exactly one key, 0600, renamed into place, and the rest get setup-closed',
  goProof(
    `${setup}TestAC12TwoCorrectKeysAtOnceHoldExactlyOne`,
    `${setup}TestAC12AHeldFileFromElsewhereIsNeverReplaced`,
  ),
)

// @obligation AC-13
void test(
  'AC-13: no digest means no route and enrolment as today, no public address stops the start, and an enrolled connector is closed',
  goProof(`${setup}TestAC13NoDigestNoPageAndEnrolledIsClosed`, settingsKey, wiredSettings),
)

// @obligation AC-14
void test(
  'AC-14: a malformed digest or a settings key of another digest stops the start, and a matching one closes the page',
  goProof(`${setup}TestAC14ABadDigestOrTwoKeysStopTheStart`, settingsKey, wiredSettings),
)

// @obligation AC-15
void test(
  'AC-15: a pasted key is trimmed, and a value that is not 64 lowercase hex characters is setup-key-malformed and counted',
  goProof(`${setup}TestAC15APasteIsTrimmedAndAMalformedOneCounts`),
)

// @obligation AC-16
void test(
  'AC-16: the form is one plain post with one labelled password input, and each sentence is pinned with its role',
  goProof(
    `${setup}TestAC16TheFormIsOnePlainFormAndTheCopyIsPinned`,
    `${setup}TestAC16TheShellStylesTheFieldAndTheButtonAt320px`,
  ),
)

// @obligation AC-17
void test(
  'AC-17: a held key is reused on restart with the held state shown, and a restart before any paste serves the form',
  goProof(`${setup}TestAC17AHeldKeyIsReusedOnRestart`),
)

// @obligation AC-18
void test(
  'AC-18: the held key file is deleted only once the enrolled state is saved',
  goProof(
    `${setup}TestAC18TheHeldKeyIsDeletedOnlyOnceEnrolmentIsSaved`,
    `${egret}TestAC18AFailedStateSaveKeepsTheHeldKey`,
    wiredPage,
  ),
)

// @obligation AC-19
void test(
  'AC-19: the waiting line names the set-up page at start and every hour, never the key or the digest, and refused posts are logged as one count a minute',
  goProof(
    `${setup}TestAC19TheWaitLogsItsLineEveryHourAndNeverStops`,
    `${setup}TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute`,
    wiredPage,
  ),
)
