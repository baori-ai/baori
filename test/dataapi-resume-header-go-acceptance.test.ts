import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const dataapi = (name: string): string => `internal/store/dataapi/${name}`

void test(
  'AC-1: the real AWS resuming answer is retried until the statement runs once',
  goProof(dataapi('TestTheRealAWSResumingAnswerIsRetriedUntilTheStatementRunsOnce')),
)

void test(
  'AC-2: the real AWS resuming answer past the budget gives ErrResuming',
  goProof(dataapi('TestTheRealAWSResumingAnswerPastTheBudgetGivesErrResuming')),
)

void test(
  'AC-3: the error code is read from the error type header before the body',
  goProof(dataapi('TestCodeOfReadsTheErrorTypeHeaderBeforeTheBody')),
)

void test(
  "AC-3: the emulator's body-only resuming answer is still retried",
  goProof(dataapi('TestTheEmulatorsBodyOnlyResumingAnswerIsStillRetried')),
)

void test(
  "AC-4: a refusal names the header's code and not the message or the namespace",
  goProof(dataapi('TestARefusalNamesTheHeadersCodeAndNotTheMessageOrNamespace')),
)
