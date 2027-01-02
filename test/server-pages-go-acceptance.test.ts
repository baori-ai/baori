import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// The criteria of the connector's server pages proved by Go tests (RL-07da): each test runs the Go tests of its criterion.

void test(
  'AC-3: a refused enrol code makes no challenge and is refused as the enrol route refuses it',
  goProof(
    'internal/egret/passkey/TestAC3APolicyThatCannotBeReadMakesNoChallenge',
    'internal/egret/passkey/TestAC3AnEnrolChallengeIsRefusedAsTheEnrolRouteRefuses',
    'internal/egret/passkey/TestFR5AnotherRefusalOfTheEnrolRouteKeepsItsSentence',
  ),
)

void test(
  'AC-4: the last start of a minute is kept for the enrol post and the seventh is refused on every passkey route',
  goProof(
    'internal/egret/chain/TestAC4ALimiterSaysWhetherACallerHasAStartLeft',
    'internal/egret/passkey/TestAC4TheLastStartIsKeptForTheEnrolPost',
    'internal/egret/passkey/TestAC4TheSeventhStartIsRefusedOnEveryPasskeyRoute',
  ),
)

void test(
  'AC-5: each early check of an enrol code writes one log line without the code',
  goProof('internal/egret/passkey/TestAC5EachEarlyCheckWritesOneLineWithoutTheCode'),
)

void test(
  'AC-6: an enrol code travels with the purpose enrol alone',
  goProof(
    'internal/egret/pages/TestAC6TheScriptSendsTheCodeForEnrolAlone',
    'internal/egret/pages/TestFR1TheScriptAsksForAPasskeyThatCanBeFound',
    'internal/egret/passkey/TestAC6ACodeWithAnotherPurposeIsRefused',
  ),
)

void test(
  'AC-7 AC-8 AC-15: each failure of the passkey script has its own words and only a refused code marks the field',
  goProof(
    'internal/egret/pages/TestAC15ACancelledConfirmationSaysHowToGetAPasskey',
    'internal/egret/pages/TestAC7EachFailureOfTheScriptHasItsOwnWords',
    'internal/egret/pages/TestAC8OnlyARefusedCodeMarksTheField',
  ),
)

void test(
  'AC-9 AC-11: the connector serves the tokens, the fonts and the lockup as their sources have them',
  goProof(
    'cmd/connector/TestAC9TheWiredConnectorServesTheTokensAndTheFonts',
    'internal/egret/pages/TestAC11TheLockupEqualsTheOneOfTheView',
    'internal/egret/pages/TestAC9TheBrandFilesEqualTheirSources',
    'internal/egret/pages/TestFR15TheStylesheetsReadEveryValueFromAToken',
  ),
)

void test(
  'AC-13 AC-14: a late refusal says to delete the newest passkey and a deleted passkey file lets a new code add one',
  goProof(
    'internal/egret/passkey/TestAC13ALateRefusalSaysToDeleteTheNewestPasskey',
    'internal/egret/passkey/TestAC14ANewCodeEnrolsAfterThePasskeyFileIsDeleted',
  ),
)

void test(
  'AC-17: the page server of the browser tests builds',
  goProof('internal/egret/passkey/TestAC17ThePageServerBuilds'),
)
