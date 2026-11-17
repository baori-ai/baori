import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const blocks = (name: string): string => `internal/knowledge/notion/blocks/${name}`
const connector = (name: string): string => `internal/connector/${name}`
const mail = (name: string): string => `internal/connector/mail/${name}`
const fixture = (name: string): string => `internal/connector/vendortest/${name}`

void test(
  'AC-49, TD-01M7ASCM0G8X5QEZ36QZH3K6X2: notion-reads-past-first-hundred-blocks-with-children, 50 calls complete, 51 cut and named, depth 3, a 429 waits and counts',
  goProof(
    blocks('TestTD01M7ASCM0GAC49APageNeedingExactlyFiftyCallsIsReadWholePastItsFirstHundredBlocks'),
    blocks('TestTD01M7ASCM0GAC49APageNeedingFiftyOneCallsIsCutAtFiftyAndNamedAndTheSyncGoesOn'),
    blocks('TestTD01M7ASCM0GAC49ANestingStopsAtDepthThreeAndIsNamed'),
    blocks('TestTD01M7ASCM0GAC49AFailedListCallFailsTheSourceAndOtherSourcesReadAsTheyAre'),
    connector('TestTD01M7ASCM0GAC49ARateLimitWaitsItsRetryAfterAndCountsTowardTheBudget'),
    connector('TestTD01M7ASCM0GAC49ARateLimitThatSpendsTheBudgetEndsTheCallUnwaited'),
  ),
)

void test(
  'AC-50, TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q: email-xoauth2-signin, Gmail and Microsoft 365 sign in with XOAUTH2 on IMAP and SMTP only after TLS',
  goProof(
    mail('TestTD01M7HQ1AAC50GmailAndMicrosoft365SignInWithXOAUTH2OnlyAfterTLS'),
    mail('TestTD01M7HQ1AAC50ATokenIsNeverSentWhenTLSDoesNotComplete'),
    mail('TestTD01M7HQ1AAC50TheTokenIsNeverSentOnASessionWithoutTLS'),
    mail('TestTD01M7HQ1AAC50AConnectionWithNoPersonSignInOrNoTokenIsRefused'),
    fixture('TestTheSMTPFixtureAnswersXOAUTH2WithAndWithoutTheInitialResponse'),
    fixture('TestTheIMAPFixtureAnswersAuthenticateXOAUTH2AndRecordsNoTokenAsACommand'),
  ),
)

void test(
  'AC-51: an expired token refreshes once and retries once, a revoked grant shows sign-in needed in doctor, and a Microsoft 365 tenant with SMTP AUTH off is named as a tenant setting',
  goProof(
    mail('TestTD01M7HQ1AAC51AnExpiredTokenIsRenewedOnceAndSentOnceMoreOnSMTPAndIMAP'),
    mail('TestTD01M7HQ1AAC51ATokenRefusedAfterItsRenewalIsASignInSentenceAndNoThirdTry'),
    mail('TestTD01M7HQ1AAC51ARevokedGrantShowsInDoctorAsNeedingSignIn'),
    mail('TestTD01M7HQ1AAC51AMicrosoft365TenantWithSMTPAuthOffIsNamedAsATenantSetting'),
    mail('TestTD01M7HQ1AAC51ASignInThatBreaksOffIsAFailureNotARenewal'),
    fixture('TestTheSMTPFixtureNamesATenantWithSMTPAuthOffAndEndsOnABrokenExchange'),
  ),
)

void test(
  'AC-52: the XOAUTH2 session logs no protocol line and no planted token or XOAUTH2 string, in either provider',
  goProof(
    mail('TestTD01M7HQ1AAC50GmailAndMicrosoft365SignInWithXOAUTH2OnlyAfterTLS'),
    mail('TestTD01M7HQ1AAC51AnExpiredTokenIsRenewedOnceAndSentOnceMoreOnSMTPAndIMAP'),
  ),
)
