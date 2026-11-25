import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const stepup = (name: string): string => `internal/callers/stepup/${name}`
const signIn = (name: string): string => `internal/callers/egret/${name}`
const standIn = (name: string): string => `cmd/standinegret/${name}`

// @obligation AC-51
// @obligation I4-e
void test(
  'AC-51: a step-up confirmation submitted twice performs the action once, the second is document-replay, and a fresh step-up still succeeds',
  goProof(
    stepup('TestDoubleSubmitPerformsOnce'),
    stepup('TestConfirmationNonceAndSequenceRule'),
    signIn('TestEgretConfirmationTakenOnce'),
  ),
)

// @obligation I4-e
void test(
  'I4-e: the Egret sign-in statement and the step-up confirmation verify as DSSE with their payload types, and a JWS is refused with a sentence telling the person to sign in again, never a loop',
  goProof(
    signIn('TestJWSStatementIsRefusedWithSignInAgain'),
    signIn('TestStatementVerifiesAsDSSEWithItsFreshness'),
    stepup('TestJWSConfirmationIsRefusedWithSignInAgain'),
  ),
)

// @obligation I4-e
// @obligation AC-48
void test(
  'I4-e: the stand-in Egret signs every desired state as DSSE in each compose mode and refuses a JWS or replayed sync call with its code',
  goProof(
    standIn('TestStandInEnrolsSyncsAndServesEachMode'),
    standIn('TestStandInRefusesAJWSOrReplayedSyncCall'),
  ),
)

// @obligation AC-49
void test(
  'AC-49: a console sign-in that still carries a JWS identity statement ends on the refused page with the jws-refused sentence and a fresh sign-in link, never blank or looping',
  goProof(signIn('TestJWSSignInEndsOnAFreshSignIn')),
)

// @obligation AC-50
void test(
  'AC-50: a step-up confirmation refused as jws-refused, changed-bytes, document-window or document-replay performs nothing and returns the person to the step with a retry',
  goProof(stepup('TestRefusedConfirmationPerformsNothing')),
)
