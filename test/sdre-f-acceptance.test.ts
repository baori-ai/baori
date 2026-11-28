import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Workstream SD-07: Data API cause and safe retry.
const dataapi = (name: string): string => `internal/store/dataapi/${name}`

// @obligation AC-22
void test(
  'AC-22: only a request that never left, or a read, is retried, and the cause is kept',
  goProof(dataapi('TestAC22RetriesOnlyUnsentOrReadCallsWithCause')),
)

// @obligation AC-23
void test(
  'AC-23: a write sent once is never resent and a lost commit reply is outcome unknown',
  goProof(dataapi('TestAC23AWriteSentOnceIsNeverResent')),
)

// @obligation AC-23
void test(
  'AC-23: a lost commit reply is reported as outcome unknown',
  goProof(dataapi('TestAC23ALostCommitReplyIsReportedAsOutcomeUnknown')),
)

// @obligation AC-24
void test(
  'AC-24: the transport error wraps the cause beside ErrUnreachable',
  goProof(dataapi('TestAC24ErrorWrapsCauseBesideUnreachable')),
)

// @obligation AC-25
void test(
  'AC-25: the resume budget and the retry cap are separate',
  goProof(dataapi('TestAC25ResumeBudgetAndRetryCapAreSeparate')),
)
