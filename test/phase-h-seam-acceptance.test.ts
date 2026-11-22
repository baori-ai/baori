import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const store = (name: string): string => `internal/store/${name}`

// @obligation AC-1
void test(
  'AC-1: an empty embedded store and an empty Postgres store reach version 14, and opening again changes nothing',
  goProof(
    store('sqlstore/learntable/TestVersion14MigratesBothStoresAndReruns'),
    store('sqlstore/runtenant/TestTheRunTenantHalfOfVersion14RerunsAndHasAWayDown'),
    store('sqlstore/versiontable/TestTheEntryVersionsHalfOfVersion14RerunsAndHasAWayDown'),
    store('sqlstore/picturetable/TestThePictureHalfOfVersion14RerunsAndHasAWayDown'),
  ),
)

// @obligation AC-2
void test(
  'AC-2: the step down of version 14 is refused while any of its tables holds a row, and drops them all when empty',
  goProof(store('sqlstore/learntable/TestVersion14StepDownRefusesWhileRowsExist')),
)

// @obligation AC-3
void test(
  'AC-3: the Data API store reaches version 14 through the Postgres steps list',
  goProof(store('dataapi/TestDataAPIVersion14ProofIsPinned')),
)

// @obligation AC-6
void test(
  'AC-6: the in-memory fakes of hooks, learning and the Brain pass the shared conformance suites',
  goProof(
    'internal/hooks/hookstest/TestHooksFakePassesConformance',
    'internal/learning/learningtest/TestLearningFakePassesConformance',
    'internal/brain/braintest/TestBrainFakePassesConformance',
  ),
)

// @obligation AC-7
void test(
  'AC-7: only the agents a built-in tool is offered to reach it',
  goProof('internal/builtin/TestOnlyOfferedAgentsReachABuiltInTool'),
)

// @obligation AC-8
void test(
  'AC-8: the undo of a learned entry and the Momo switch are production changes behind step-up',
  goProof('internal/server/guarded/TestLearningRoutesNeedStepUp'),
)
