// @obligation AC-13
// @obligation AC-74
// @obligation AC-91
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const wire = (name: string): string => `cmd/guard/unblockwire/${name}`
const connector = (name: string): string => `cmd/connector/${name}`

void test(
  'AC-91: a guard with no applied folder warns once unless it is a dev guard',
  goProof(wire('TestAC91AGuardWithNoAppliedFolderWarnsOnceUnlessItIsADevGuard')),
)

void test(
  'AC-91: a paused agent is refused and an unreadable version is a fault',
  goProof(wire('TestAC91APausedAgentIsRefusedAndAnUnreadableVersionIsAFault')),
)

void test(
  'AC-13: a run past the most for the day is refused and a given back run starts again',
  goProof(wire('TestAC13ARunPastTheDaysMostIsRefusedAndAGivenBackRunStartsAgain')),
)

void test(
  'AC-13: a count that cannot be given back is logged and kept',
  goProof(wire('TestAC13ACountThatCannotBeGivenBackIsLoggedAndKept')),
)

void test(
  'AC-74: a store agent with no licence is refused and the flag folder is read',
  goProof(wire('TestAC74AStoreAgentWithNoLicenceIsRefusedAndTheFlagFolderIsRead')),
)

void test(
  'AC-13: the Go live page never shows a key id and reads no time it cannot trust',
  goProof(connector('TestEF21TheGoLivePageNeverShowsAKeyIdAndReadsNoTimeItCannotTrust')),
)
