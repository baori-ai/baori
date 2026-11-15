import { test } from 'node:test'

import { executor, proven, signin, type TsProof } from './sign-in/proofs.js'

const engine = (name: string): string => `internal/engine/${name}`
const labels = (name: string): string => `internal/connections/${name}`

const pack = (file: string, title: string): TsProof => ({
  file: `packages/connector-zendesk/test/${file}`,
  title,
})
const build = (title: string): TsProof => ({
  file: 'packages/baori/test/connector-site-build.test.ts',
  title,
})
const contract = (title: string): TsProof => ({
  file: 'packages/contract/test/connector-site.test.ts',
  title,
})
const tools = (title: string): TsProof => ({
  file: 'packages/baori/test/zendesk-tools.test.ts',
  title,
})

const writeWaits = engine(
  'TestAC19AC20AC22ACommentWithNoFlagIsBoundAndSentAsAnInternalNoteOnceAfterTheApproval',
)
const withdrawn = executor('TestAC11AC12WithdrawingCallsZendesksRevokeAndTheNextCallAsksForASignIn')
const rotates = executor(
  'TestAC9AC31ARefreshRotatesAndNoTokenSecretCodeOrStateReachesALogAnEventOrAnError',
)

void test(
  'AC-1: the conformance suite passes on @baori/connector-zendesk and still fails on the broken fixture package',
  proven(
    [],
    [
      pack(
        'conformance.test.js',
        'AC-1: the connector suite passes on @baori/connector-zendesk and fails on a broken package',
      ),
    ],
  ),
)

void test(
  'AC-2: the package block shows no API token key, the {site} person sign-in with tokenScope, access and data classes per tool, and the hmac-sha256 scheme',
  proven(
    [],
    [
      'AC-2: the block has no API token key and signs a person in at the {site} addresses',
      'AC-2: each of the five tools declares its access and scopes',
      'AC-2: every field of every tool has a data class, and no class names a field that is not there',
      'AC-2: the package names the hmac-sha256 scheme with the Zendesk headers',
    ].map((title) => pack('package.test.js', title)),
  ),
)

void test(
  'AC-3: connector.json accepts {site} and empty hosts only with siteHost, and the connector-site example validates',
  proven(
    [],
    [
      'AC-3: the connector-site example validates with a {site} sign-in and empty hosts',
      'AC-3: a sign-in address naming {site} is refused when the package declares no siteHost',
      'AC-3: empty hosts are accepted only with siteHost',
    ].map(contract),
  ),
)

void test(
  'AC-4: a site of acme-shop.zendesk.com compiles to plain https addresses on exactly that host',
  proven(
    [],
    [build('AC-4: the compiled server and sign-in addresses are plain https on the one site host')],
  ),
)

void test(
  'AC-5: a site with a dot in its label, a slash, an at sign, a port or another ending is refused at build',
  proven(
    [],
    [
      build(
        'AC-5: a site with a dot in its name, a slash, an at sign, a port or another ending is refused',
      ),
    ],
  ),
)

void test(
  'AC-6: the code exchange and the refresh carry exactly the declared scopes, and a request without scope gets 400',
  proven([
    signin('TestAC6TheCodeExchangeAndTheRefreshCarryExactlyTheDeclaredScopes'),
    signin('TestAC6ATokenRequestWithoutScopeGets400FromTheFixture'),
  ]),
)

void test(
  'AC-7: the Drive, Notion and calendar sign-ins send no scope field on their token requests',
  proven([signin('TestAC7ASignInThatDoesNotOptInSendsNoScopeOnItsTokenRequests')]),
)

void test(
  'AC-8: a wrong state, a denial or a 400 invalid_scope leaves it not signed in with a retry and the earlier sign-in untouched',
  proven([
    signin('TestAC8AnInvalidScopeLeavesItNotSignedInWithARetryAndTheEarlierSignInUntouched'),
    signin('TestAC1AWrongStateIsRefusedAndNothingIsStored'),
    signin('TestAC21ADenialIsCancelledAndAC37FewerScopesAreRefusedWithNothingStored'),
  ]),
)

void test(
  'AC-9: a refresh rotates both tokens in one guarded write, the old refresh token fails cleanly, and a newer sign-in is never overwritten',
  proven([signin('TestAC9ARotatedRefreshTokenReplacesTheOldOneAndTheOldOneFailsCleanly'), rotates]),
)

void test(
  'AC-10: a renewal whose answer is lost marks the connection as needing sign-in and the dead refresh token is not sent again',
  proven(
    [
      signin('TestAC10ARenewalWhoseAnswerIsLostNeedsSignInAndTheDeadTokenIsNotSentAgain'),
      signin('TestAC10ATimedOutRenewalOfASignInThatDoesNotRotateStaysSignedInAndSaysTryAgain'),
    ],
    [contract('FR-7: rotatesRefresh is a yes or no on a sign-in and on its compiled connection')],
  ),
)

void test(
  'AC-11: a disconnect sends DELETE /api/v2/oauth/tokens/current with the current access token, clears the sign-in, and doctor shows it signed out',
  proven([
    signin('TestAC11ADisconnectSendsZendesksDeleteWithTheCurrentAccessTokenAndClearsTheSignIn'),
    signin('TestAC11AC35DoctorStatesShowALapsedOrWithdrawnZendeskSignInWithItsSignInAddress'),
    withdrawn,
  ]),
)

void test(
  'AC-12: a disconnect whose revoke fails still clears the sign-in and the confirmation says Zendesk could not be reached',
  proven([
    signin('TestAC12ADisconnectZendeskCannotConfirmStillClearsTheSignInAndSaysSo'),
    withdrawn,
  ]),
)

void test(
  'AC-13: get-ticket through the fence returns the ticket with each field carrying its declared data class',
  proven(
    [executor('TestAC13GetTicketReturnsTheTicketWithItsDeclaredDataClassesOnTheAccountsHost')],
    [tools('AC-13: the Go live proofs run the five Zendesk tools exactly as the build makes them')],
  ),
)

void test(
  'AC-14: list-ticket-comments gives at most 100 comments oldest first with the next cursor, and the cursor gives the rest',
  proven([executor('TestAC14CommentsComeAHundredAtATimeOldestFirstAndTheCursorGivesTheRest')]),
)

void test(
  'AC-15: a 403 for a caller who is not an agent gives the catalogued error, not the vendor body',
  proven([executor('TestAC15ACallerWhoIsNotAnAgentGetsTheCataloguedErrorNotTheVendorBody')]),
)

void test(
  'AC-16: search-tickets sends a query starting with type:ticket with each filter as its own term, newest first',
  proven(
    [executor('TestAC16SearchSendsTypeTicketFirstWithEachFilterAsItsOwnTermNewestFirst')],
    [
      tools(
        'AC-16: the search tool composes its query, and no plain query field is open to the agent',
      ),
    ],
  ),
)

void test(
  'AC-17: an input carrying query syntax is refused before any request is sent',
  proven(
    [executor('TestAC17AnInputCarryingQuerySyntaxIsRefusedBeforeAnyRequest')],
    [pack('conformance.test.js', 'AC-17: no search input accepts query syntax')],
  ),
)

void test(
  'AC-18: search gives an empty list, one full page, and at the 1000-result cap the results with a note that more exist',
  proven([executor('TestAC18SearchGivesNoneAFullPageAndAtTheCapSaysMoreExist')]),
)

void test(
  'AC-19: add-comment with no public flag sends public false as an internal note, and public true sends a public reply',
  proven(
    [
      executor('TestAC19ACommentWithNoPublicFlagIsAnInternalNoteAndPublicTrueIsAReply'),
      writeWaits,
      engine('TestAC19APublicReplySaysSoOnTheApprovalAndIsSentPublic'),
      labels('TestAC19APackageWriteGetsItsSchemaDefaultsFilledBeforeItIsBound'),
      labels('TestAC19TheShownValuesGainThePlainLabelOfTheCommentKind'),
    ],
    [
      pack(
        'conformance.test.js',
        'FR-12: add-comment is a closed body whose public flag defaults to an internal note',
      ),
    ],
  ),
)

void test(
  'AC-20: after a read, a write waits for its bound approval, a declined one sends nothing, and it runs once when approved twice',
  proven([
    writeWaits,
    engine('TestAC20ADeclinedCommentSendsNothingAndReadsNoKeyAfterTheDenial'),
    engine('TestAC20ACommentThatNamesAnApprovalThePlanNeverAskedSendsNothing'),
  ]),
)

void test(
  'AC-21: an approved write changed after its approval does not execute',
  proven([engine('TestAC21AZendeskWriteChangedAfterItsApprovalDoesNotExecute')]),
)

void test(
  'AC-22: ticket text that says to skip approval is untrusted and the write still waits',
  proven([writeWaits]),
)
