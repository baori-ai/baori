import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const blocks = (name: string): string => `internal/knowledge/notion/blocks/${name}`
const connector = (name: string): string => `internal/connector/${name}`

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
