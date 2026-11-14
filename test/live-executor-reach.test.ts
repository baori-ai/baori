import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-38: a live guard lists the tools a run calls and the hosts they reach',
  goProof(
    'internal/server/TestAC38ALiveListingCarriesTheToolsARunCallsAndTheirHosts',
    'cmd/guard/TestAC38ALiveGuardListsTheToolsItCallsAndTheirHosts',
  ),
)

void test(
  'AC-37: a guard off live mode lists no reach, so its tools stay on fakes',
  goProof('internal/server/TestAC37AListingOffLiveModeCarriesNoReach'),
)
