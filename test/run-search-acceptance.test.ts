import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const store = (name: string): string => `internal/store/${name}`
const server = (name: string): string => `internal/server/${name}`

void test(
  'AC-22: runs are found by error code, agent, status and time on the memory and embedded stores',
  goProof(
    store('memory/TestStoreConformanceOnTheMemoryStore'),
    store('embedded/TestAC1StoreConformanceOnTheEmbeddedStore'),
    store('sqlstore/TestAC22RunsStoredBeforeVersionSixAreFilledInBatchesAndThenFound'),
    store('sqlstore/runsearch/TestAC22EveryFilterIsABoundParameterAndTheCursorIsKeyset'),
    store('sqlstore/runsearch/TestAC22APageCodesAndUnfilledRunsAreReadFromTheColumns'),
  ),
)

void test(
  'AC-23: the bounds are included, an unknown code finds none and paging gives each run once',
  goProof(
    store('TestAC23TheQueryBoundsAreInclusiveAndTheCursorIsReadBackOrRefused'),
    store('sqlstore/runsearch/TestAC23AForgedCursorAndTheCodesListAreChecked'),
  ),
)

void test(
  'AC-24: cost per run matches the summed usage events',
  goProof(store('TestAC22ARunRowIsSummedFromItsOwnEventsOnly')),
)

void test(
  'AC-25: a usage written twice after a restart is counted once on every store',
  goProof(
    store('TestAC25AUsageWrittenTwiceIsCountedOnceAndASecondCallIsNot'),
    store('memory/TestStoreConformanceOnTheMemoryStore'),
    store('embedded/TestAC1StoreConformanceOnTheEmbeddedStore'),
  ),
)

void test(
  'AC-26: no model call costs zero, several are summed, a missing usage is unknown, a filled run agrees',
  goProof(
    store('TestAC22ARunRowIsSummedFromItsOwnEventsOnly'),
    store('TestAC25AUsageWrittenTwiceIsCountedOnceAndASecondCallIsNot'),
    store('sqlstore/TestAC22RunsStoredBeforeVersionSixAreFilledInBatchesAndThenFound'),
  ),
)

void test(
  'AC-27: older runs are filled in batches, resumably, while new runs start',
  goProof(
    store('sqlstore/TestAC22RunsStoredBeforeVersionSixAreFilledInBatchesAndThenFound'),
    'cmd/guard/storewire/TestAC22TheGuardFillsOlderRunsInTheBackgroundAndStopsWhenDone',
    store('sqlstore/TestAC27SearchMarksOlderRunsAsStillBeingFilledUntilTheFillEnds'),
  ),
)

void test(
  'AC-29: each error code is served with its run count and the catalog description',
  goProof(
    store('TestAC29EveryRunErrorCodeIsDescribedAsTheCatalogSays'),
    store('TestAC29ACodeTheCatalogDoesNotHoldSaysSo'),
  ),
)

void test(
  'AC-28: a failed run is found by its error code through the guard, with its cost',
  goProof(server('TestAC28AFailedRunIsFoundByItsErrorCodeWithItsCostAndTheCodeItsDescription')),
)

void test(
  'AC-33: a forged cursor or an invalid filter is refused, and query syntax stays data',
  goProof(
    server('TestAC33AnInvalidFilterOrAForgedCursorIsRefused'),
    store('sqlstore/runsearch/TestAC22EveryFilterIsABoundParameterAndTheCursorIsKeyset'),
  ),
)
