import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-18
void test(
  'AC-18: a source signed by a test key is refused with signer-not-trusted on any server the policy does not mark test',
  goProof('internal/egret/sources/TestTestScopeKeyOnlyOnATestEnvironment'),
)

// @obligation AC-19
void test(
  'AC-19: retention keeps the serving release, every pending approval and all of staging, and removes one release at a time by its own name',
  goProof(
    'internal/egret/sources/TestRetentionKeepsTheServingRelease',
    'internal/egret/sources/TestRetentionKeepsAllOfStagingAndDropsOldTestBuilds',
    'internal/egret/builder/TestRemoveBuildRemovesTheImageOfAReleaseOnce',
    'internal/egret/builder/TestRemoveBuildAfterARestart',
  ),
)

// @obligation AC-27
void test(
  'AC-27: no path force-removes an image another release, a test copy or a running container uses, and a tampered build record removes nothing',
  goProof(
    'internal/egret/builder/TestRemoveBuildKeepsAnImageAContainerRuns',
    'internal/egret/builder/TestTamperedRecordsAreSkipped',
    'internal/egret/builder/TestFailedRecordKeepsTheServingImage',
    'internal/egret/builder/TestTestCopyNeverRemovesAnImageProductionShares',
    'internal/egret/builder/TestTestCopyLeavesAnImageAContainerRuns',
    'internal/egret/engine/TestImagesAreTaggedAndNeverForcedOut',
  ),
)

// @obligation AC-28
void test(
  'AC-28: a canary printed reversed, in base64 or after padding is caught, and the egress proxy runs in the sandbox runtime',
  goProof(
    'internal/egret/builder/TestCanaryInDisguiseIsCaught',
    'internal/egret/builder/TestProxyRunsInTheSandboxRuntime',
  ),
)

// @obligation AC-29
void test(
  'AC-29: a sandbox runtime that lands on the engine host kernel refuses the build with builder-sandbox-missing',
  goProof('internal/egret/builder/TestRuntimeThatLandsOnTheHostKernelIsRefused'),
)

// @obligation AC-33
void test(
  'AC-33: the verified-when-live counts come from the pinned runner over a fresh unpack of the source, read from its result file and exit code',
  goProof(
    'internal/egret/builder/TestVerifyRerunsTheMadeUpCopiesWithNoNetwork',
    'internal/egret/builder/TestVerifyNeverTrustsWhatTheBuildWrote',
  ),
)

// @obligation AC-48
void test(
  'AC-48: the largest bundle reaches the handler, a body past its declared size, a seventh source from one signer and an upload the state volume has no room for are refused',
  goProof(
    'internal/dsse/TestHeaderLimitCarriesTheLargestBundle',
    'internal/egret/sources/TestHeaderCapFitsTheLargestBundle',
    'internal/egret/sources/TestLargestBundleReachesTheHandler',
    'internal/egret/sources/TestChunkedBodyPastTheDeclaredSizeIsRefused',
    'internal/egret/sources/TestOneSignerIsLimitedAfterVerification',
    'internal/egret/sources/TestUploadRefusedWhenTheStateVolumeIsShort',
  ),
)

// @obligation AC-49
void test(
  'AC-49: a stalled upload is cut off and leaves nothing, and a bundle with no archive is swept at start',
  goProof(
    'internal/egret/sources/TestSlowBodyIsCutOff',
    'internal/egret/sources/TestOrphanBundleSweptAtStart',
  ),
)

// @obligation AC-55
void test(
  'AC-55: the time limit covers the whole build, so a hung engine call fails it with builder-timeout and frees its slot',
  goProof('internal/egret/builder/TestWholeBuildIsTimed'),
)

// @obligation AC-56
void test(
  'AC-56: every sandbox has its logs capped on the host',
  goProof('internal/egret/engine/TestSandboxLogsAreCappedOnTheHost'),
)

// @obligation AC-57
void test(
  'AC-57: the scratch cap fails closed, the engine disk floor is checked in the sandbox and each release builds in its own scratch',
  goProof(
    'internal/egret/builder/TestScratchWatchFailsClosed',
    'internal/egret/builder/TestEngineDiskBelowTheFloorFailsTheBuild',
    'internal/egret/builder/TestScratchIsPerRelease',
  ),
)

// @obligation AC-58
void test(
  'AC-58: a joined build records every release, outlives its first caller, and a verify waits in the queue',
  goProof(
    'internal/egret/builder/TestJoinedBuildRecordsEveryRelease',
    'internal/egret/builder/TestJoinedCallerOutlivesTheFirstCaller',
    'internal/egret/builder/TestVerifyStopsAtTheTimeLimitAndWithItsContext',
  ),
)

// @obligation AC-73
void test(
  'AC-73: many uploads of one archive at once leave the archive with its bundle',
  goProof('internal/egret/sources/TestConcurrentWritesOfOneDigestKeepBoth'),
)
