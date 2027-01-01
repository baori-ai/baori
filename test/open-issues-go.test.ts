/**
 * The criteria of change 199 that Go tests prove, run from here so each has a named test beside the others. The Go tests
 * really run, once, with the race check; a test that is missing, skipped or fails turns its criterion red.
 */
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

const runtime = join(import.meta.dirname, '..', 'runtime')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'

/**
 * What each criterion says, and the Go tests that prove it, by package. A title here comes from the table, so an
 * @obligation tag for each criterion beside its row links the criterion to this file.
 */
const criteria: readonly (readonly [string, Readonly<Record<string, readonly string[]>>])[] = [
  [
    'AC-1 AC-2: a second Release or Cancel of a held run records 0 runs and the run that was named',
    {
      'internal/controls': [
        'TestAC1AC2ASecondReleaseOrCancelRecordsNoRun',
        'TestAC1AControlOfEveryHeldRunNamesNone',
        'TestAC1ARefusedReleaseKeepsTheRunsItNamed',
      ],
      'internal/store/memory': [
        'TestAC26ControlsConformanceOnTheMemoryStore/AC-1_a_record_keeps_the_runs_it_named,_none_of_them_and_its_count',
      ],
      'internal/store/sqlstore/controltable': [
        'TestAC1ARecordWrittenBeforeRunsWereNamedStillReads',
      ],
    },
  ],
  [
    'AC-3: a list counts its held run once and not the other',
    { 'internal/controls': ['TestAC3AListCountsTheHeldRunOnceAndNotTheOther'] },
  ],
  [
    'AC-4: Release and Cancel leave a named run that was never held alone',
    { 'internal/engine': ['TestAC4AReleaseAndACancelLeaveANamedRunThatWasNeverHeldAlone'] },
  ],
  [
    'AC-5: a run that is no longer held at its turn is left alone and not counted',
    {
      'internal/engine/control': ['TestAC5ARunThatIsNoLongerHeldAtItsTurnIsLeftAloneAndNotCounted'],
    },
  ],
  [
    'AC-6: two releases of one held run add up to 1',
    {
      'internal/engine': ['TestAC6TwoReleasesOfOneHeldRunAtOnceCountItOnce'],
      'internal/engine/control': ['TestAC6TwoReleasesOfOneRunAddUpToOne'],
    },
  ],
  [
    'AC-7: a count follows the saved status and every failure is told',
    {
      'internal/engine': ['TestAC7ACountFollowsTheSavedStatusAndEveryFailureIsTold'],
      'internal/engine/control': ['TestAC7AnErrorAfterTheSaveCountsAndOneOfTheSaveDoesNot'],
    },
  ],
  [
    'AC-8: the other controls still reach runs that were never held',
    {
      'internal/engine/control': ['TestAC8OnlyAVerdictForHeldRunsLeavesTheOthersAlone'],
      'internal/controls/pinning': ['TestAC8ThePinnedCancelReachesRunsThatWereNeverHeld'],
      'cmd/guard/pinwire': ['TestAC8ACancelOfAReleaseReachesRunsThatWereNeverHeld'],
    },
  ],
  [
    'AC-9: a page the set never held counts as no deleted page',
    { 'internal/knowledge': ['TestAC9APageTheSetNeverHeldCountsNothingAlsoWhenItWasRefused'] },
  ],
  [
    'AC-11: a page named as archived twice makes one item and counts 1',
    { 'internal/knowledge': ['TestAC11APageNamedAsArchivedTwiceMakesOneItem'] },
  ],
  [
    'AC-12: a page listed and then archived in one sync counts only when it was held before',
    {
      'internal/knowledge': [
        'TestAC12APageListedAndThenArchivedInOneSyncCountsOnlyWhenItWasHeld',
        'TestAC12APageStoredBeforeACheckpointIsNotCountedAsHeldAfterIt',
      ],
    },
  ],
  [
    'AC-14: a killed sync on fakes ends with every document after the restart',
    {
      'cmd/guard': ['TestAC14AKilledSyncOnFakesEndsWithEveryDocumentAfterTheRestart'],
      'internal/knowledge/syncs': [
        'TestAC14ASyncOnFakesKeepsNoCheckpointAndStartsOverWithEveryDocument',
      ],
    },
  ],
  [
    'AC-16 AC-17: a live guard reads a sync of another store, or of none, from the beginning',
    {
      'cmd/guard': ['TestAC16AC17ALiveGuardReadsASyncOfAnotherStoreFromTheBeginning'],
      'internal/knowledge/syncs': ['TestAC16AC17ADurableStoreTrustsNoCheckpointOfAnotherStore'],
    },
  ],
  [
    'AC-19: a live guard goes on from the checkpoint of its own store',
    {
      'cmd/guard': ['TestAC19ALiveGuardGoesOnFromTheCheckpointOfItsOwnStore'],
      'internal/knowledge/syncs': [
        'TestAC6Acceptance20ASyncRunWhoseGuardDiedGoesOnFromItsCheckpointWithNoDocumentWrittenTwice',
      ],
    },
  ],
  [
    'AC-63: the counts of sign-ins leave out marked rows, keep their connection and hold one tenant, in the shared test on the memory store',
    {
      'internal/store/memory': [
        'TestAC62SignInConformanceOnTheMemoryStore/AC-63_the_counts_leave_out_rows_marked_needs-sign-in_and_keep_their_connection',
      ],
    },
  ],
  // @obligation AC-65
  [
    'AC-65: a live sign-in whose renewal was refused is not counted',
    { 'internal/signin': ['TestAC65ALiveSignInWhoseRenewalWasRefusedIsNotCounted'] },
  ],
  // @obligation AC-66
  [
    'AC-66: a removed connection with only marked rows is cleaned up once',
    { 'internal/signin': ['TestAC66ARemovedConnectionWithOnlyMarkedRowsIsCleanedUpOnce'] },
  ],
  // @obligation AC-68
  [
    'AC-68: only a connection that cannot be opened says that nothing answers',
    {
      'internal/models/local': [
        'TestAC68OnlyAConnectionThatCannotBeOpenedSaysThatNothingAnswers',
        'TestAC68ACallOutOfTimeOrCutOffKeepsItsWords',
        'TestAC68AC69AnEmbeddingsCallSaysThatNothingAnswersAndWhichModelsThereAre',
      ],
    },
  ],
  // @obligation AC-70
  // @obligation AC-72
  [
    'AC-69 AC-70 AC-72: the models a server has are named, cleaned and limited in number',
    {
      'internal/models/local': [
        'TestAC69AC70AC72TheModelsAServerHasAreNamedCleanedAndLimited',
        'TestAC72AListThatHoldsTheAskedModelKeepsTheSentenceOfA404',
      ],
    },
  ],
  // @obligation AC-71
  [
    'AC-71: a 404 with no usable list says to check the model and the address',
    { 'internal/models/local': ['TestAC71A404WithNoUsableListSaysToCheckTheModelAndTheAddress'] },
  ],
  // @obligation AC-73
  [
    'AC-73: the list of models is asked once, after a 404 only, at the same address',
    {
      'internal/models/local': [
        'TestAC73TheListIsAskedOnceAfterA404AtTheSameAddressWithItsPrefix',
        'TestAC73TheListIsNeverAskedAfterAnotherAnswer',
        'TestAC73ASlowListIsLeftWhenTheTimeOfTheCallIsOver',
      ],
    },
  ],
  // @obligation AC-75
  [
    "AC-75: no sentence of a failed call holds the server's text or the key",
    { 'internal/models/local': ['TestAC75NoSentenceHoldsTheServersTextOrTheKey'] },
  ],
  // @obligation AC-139
  // @obligation AC-142
  [
    'AC-139 AC-142: an older sync on fakes ends failed and names the sync that read every document',
    {
      'cmd/guard': [
        'TestAC139AC142AnOlderSyncOnFakesEndsFailedAndNamesTheSyncThatReadEveryDocument',
      ],
      'internal/knowledge/syncs': [
        'TestAC139AnOlderSyncOnFakesIsMadeGoodByANewOne',
        'TestAC139TheOldSyncSaysThatTheNewOneFailedAndStaysWhenTheGuardStops',
      ],
    },
  ],
  // @obligation AC-140
  // @obligation AC-141
  [
    'AC-140 AC-141: a guard on fakes leaves a live sync for a live guard, which finishes it',
    {
      'cmd/guard': ['TestAC140AC141AGuardOnFakesLeavesALiveSyncForALiveGuard'],
      'internal/knowledge/syncs': ['TestAC140AGuardOnFakesLeavesASyncOfADurableStoreAndSaysSoOnce'],
    },
  ],
]

interface GoEvent {
  readonly Action?: string
  readonly Package?: string
  readonly Test?: string
}

/** The last word of each Go test that ran, by package and name, and what the run said on stderr. */
interface Ran {
  readonly results: ReadonlyMap<string, string>
  readonly stderr: string
}

/** Runs the Go tests a pattern picks in some packages, on the store BAORI_TEST_STORE names or on none chosen. */
function ranGo(pattern: string, packages: readonly string[], store?: string): Promise<Ran> {
  const args = ['test', '-race', '-count=1', '-json', '-run', pattern]
  const env = { ...process.env, BAORI_TEST_STORE: store }
  return new Promise((resolve) => {
    const settings = { cwd: runtime, env, maxBuffer: 256 * 1024 * 1024 }
    const folders = packages.map((path) => `./${path}`)
    execFile('go', [...args, ...folders], settings, (_error, stdout, stderr) => {
      const results = new Map<string, string>()
      for (const line of stdout.split('\n').filter((one) => one.startsWith('{'))) {
        const { Action = '', Package = '', Test } = JSON.parse(line) as GoEvent
        if (Test !== undefined && ['pass', 'fail', 'skip'].includes(Action))
          results.set(`${Package.replace(modulePrefix, '')}/${Test}`, Action)
      }
      resolve({ results, stderr })
    })
  })
}

const passed = ({ results, stderr }: Ran, name: string): void => {
  assert.equal(results.get(name), 'pass', `${name} did not run and pass. ${stderr}`)
}

const proving = criteria.map(([, tests]) => tests)
const tops = proving
  .flatMap(Object.values)
  .flat()
  .map((name: string) => name.split('/')[0] ?? '')
const run = ranGo(`^(${[...new Set(tops)].join('|')})$`, [...new Set(proving.flatMap(Object.keys))])

for (const [title, tests] of criteria)
  void test(title, async () => {
    const all = await run
    for (const [path, names] of Object.entries(tests))
      for (const name of names) passed(all, `${path}/${name}`)
  })

const SYNC_RUN = 'TestAC1001AKnowledgeSyncRunIsFoundByItsAgentNameAndStillOnlyByWhoMaySeeIt'

void test('AC-129: the run search of the server finds a sync run on the memory store and on the embedded SQL store, whatever BAORI_TEST_STORE says', async () => {
  for (const store of [undefined, 'embedded']) {
    const both = await ranGo(`^${SYNC_RUN}$`, ['internal/server'], store)
    for (const kept of ['memory', 'embedded_SQL'])
      passed(both, `internal/server/${SYNC_RUN}/AC-129_on_the_${kept}_store`)
  }
})

/** The stores that run the shared store test with no server to start. Postgres runs the same test in its own job. */
const SHARED: readonly (readonly [string, string])[] = [
  ['internal/store/memory', 'TestStoreConformanceOnTheMemoryStore'],
  ['internal/store/sqlstore', 'TestAC1TheSharedSQLStorePassesTheStoreSuite'],
  ['internal/store/embedded', 'TestAC1StoreConformanceOnTheEmbeddedStore'],
]
const FOUND_AT_ONCE =
  '43_AC-24_a_run_is_found_by_its_agent_once_it_is_created,_before_any_event,_with_the_same_row_unfiltered'

void test('AC-130: the shared store test finds a sync run by its agent before its first event, with the row of the unfiltered list', async () => {
  const names = SHARED.map(([, name]) => name)
  const each = await ranGo(
    `^(${names.join('|')})$/^43_AC-24`,
    SHARED.map(([path]) => path),
  )
  for (const [path, name] of SHARED) passed(each, `${path}/${name}/${FOUND_AT_ONCE}`)
})
