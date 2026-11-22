import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const home = (name: string): string => `internal/knowledge/home/${name}`

// @obligation AC-25
void test(
  'AC-25: a learned entry is one document in the named folder, and a stale update conflicts without a retry',
  goProof(home('TestAHomeWritesOneDocumentAndRefusesAStaleUpdate')),
)

// @obligation AC-26
void test(
  'AC-26: a search of an unreachable home fails with the named error and returns no passage',
  goProof(home('TestAnUnreachableHomeFailsSearchWithANamedError')),
)

// @obligation AC-27
void test(
  'AC-27: a waiting entry on a connection home is never in any answer, on search, failure or retry',
  goProof(home('TestWaitingEntriesStayHiddenOnAConnectionHome')),
)
