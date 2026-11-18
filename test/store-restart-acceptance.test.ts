import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

/** The Go tests that prove each criterion of the durable store change, by package and name. */
export const storeProofs: Readonly<Record<string, readonly string[]>> = {
  'AC-1': [
    'internal/store/memory/TestStoreConformanceOnTheMemoryStore',
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
    'internal/store/postgres/TestAC1AC22StoreConformanceOnPostgres',
  ],
  'AC-2': ['internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore'],
  'AC-5': ['internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore'],
  'AC-6': ['internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore'],
  'AC-3': [
    'internal/store/embedded/TestAC3ASecondGuardOnTheSameFileIsRefusedByTheLock',
    'internal/store/embedded/TestAC3ACorruptHeaderStopsWithASentenceAndNeverStartsEmpty',
    'internal/store/embedded/TestAC3CommittedRecordsSurviveATornTail',
  ],
  'AC-4': [
    'internal/store/embedded/TestAC4AC25AnOlderStoreIsBackedUpThenMigratedForward',
    'internal/store/embedded/TestAC4AStoreAheadOfThisGuardIsRefusedAndLeftAsItIs',
  ],
  'AC-7': [
    'internal/engine/TestAC7AC13AC14ARunPausedAtItsApprovalFinishesAfterARestartAndIsAnsweredOnce',
  ],
  'AC-8': ['internal/store/embedded/TestAC8AC9NoSecretOrPersonalFieldIsInTheStoreFilesInClear'],
  'AC-11': ['cmd/guard/TestAC119ARunFoundRunningAtStartIsResumedFromItsRecordNotInterrupted'],
  'AC-12': ['cmd/guard/TestAC12AFirstStartCreatesTheStoreFileAtTheCurrentVersion'],
  'AC-13': [
    'internal/engine/TestAC7AC13AC14ARunPausedAtItsApprovalFinishesAfterARestartAndIsAnsweredOnce',
  ],
  'AC-16': ['cmd/guard/TestAC16LiveModeRemembersACustomerAcrossAGuardRestart'],
  'AC-17': ['internal/engine/TestAC17OneThousandRunsOnTheEmbeddedStoreAnswerWithin50msAtP95'],
  'AC-18': [
    'internal/store/embedded/TestAC18AnErasedRecordIsGoneFromTheFileBytesBeforeEraseIsDone',
  ],
  'AC-20': ['cmd/guard/TestAC20AKeyAnApproverLinkAndSpendSurviveARestart'],
  'AC-21': ['internal/store/embedded/TestAC21AnAnswerTheStoreCannotWriteIsRefusedAndStaysPending'],
  'AC-24': ['cmd/guard/TestAC24TheGuardBuildsAsOneStaticBinaryWithoutCgo'],
  'AC-26': ['cmd/guard/TestAC26AStoreFolderNotInGitignoreIsRefusedWithTheFix'],
}

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const proving = [...new Set(Object.values(storeProofs).flat())]
const packages = [...new Set(proving.map((name) => `./${dirname(name)}`))]
const names = [...new Set(proving.map((name) => name.slice(dirname(name).length + 1)))]

const results = new Promise<Map<string, string>>((resolve) => {
  execFile(
    'go',
    ['test', '-count=1', '-json', '-run', `^(${names.join('|')})$`, ...packages],
    { cwd: join(root, 'runtime'), maxBuffer: 64 * 1024 * 1024 },
    (_error, stdout) => {
      const found = new Map<string, string>()
      for (const line of stdout.split('\n')) {
        if (!line.startsWith('{')) continue
        const event = JSON.parse(line) as GoEvent
        if (event.Test === undefined || event.Test.includes('/')) continue
        if (!['pass', 'fail', 'skip'].includes(event.Action ?? '')) continue
        found.set(
          `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`,
          event.Action ?? '',
        )
      }
      resolve(found)
    },
  )
})

/** A proof passes; the Postgres proof may only report itself skipped when no server is named, never passed. */
const assertProven = async (id: string): Promise<void> => {
  const found = await results
  for (const name of storeProofs[id] ?? []) {
    const outcome = found.get(name)
    const skippable =
      name.includes('/postgres/') && process.env.BAORI_STORE_POSTGRES_URL === undefined
    assert.ok(
      outcome === 'pass' || (skippable && outcome === 'skip'),
      `${name} ${outcome ?? 'did not run'}`,
    )
  }
}

for (const id of Object.keys(storeProofs)) {
  void test(`${id}: the durable store proof passes`, () => assertProven(id))
}

void test('AC-27: every durable store proof runs in one go test pass and none fails', async () => {
  const found = await results
  assert.equal([...found.values()].filter((outcome) => outcome === 'fail').length, 0)
  assert.ok(found.size >= proving.length - 1, `only ${String(found.size)} proofs ran`)
})
