import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { bin, shopCopy } from './cli-harness.js'
import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const guard = 'cmd/guard/'
const secrets = 'internal/secrets/'

void test(
  'AC-35: acceptance test 11, a rotated model key and memory key in the file source are used after 5 minutes',
  goProof(
    `${guard}TestAC35ARotatedModelKeyInTheFileSourceIsUsedAfterFiveMinutesWithNoRestart`,
    `${guard}TestAC35ARotatedMemoryKeyInTheFileSourceSealsAfterFiveMinutesWithNoRestart`,
    `${secrets}TestAC35ARotatedFileValueIsUsedAfterFiveMinutesAndTheCachedOneBefore`,
    `${secrets}TestAC35AThingBuiltFromASecretIsBuiltAgainOnlyOnceItsValueChanged`,
  ),
)
void test(
  'AC-36: a name in no source fails naming the secret and no value',
  goProof(`${secrets}TestAC36ANameInNoSourceFailsNamingTheSecretAndNoValue`),
)
void test(
  'AC-37: the file wins over the environment, and the environment answers with no file',
  goProof(`${secrets}TestAC37TheFileWinsOverTheEnvironmentAndTheEnvironmentAnswersWithNoFile`),
)
void test(
  'AC-38: a name holding a path is refused and no file outside the folder opens',
  goProof(`${secrets}TestAC38ANameHoldingAPathIsRefusedAndNoFileOutsideTheFolderOpens`),
)
void test(
  'AC-39: many callers at the expiry instant read the source once',
  goProof(`${secrets}TestAC39ManyCallersAtTheExpiryInstantReadTheSourceOnce`),
)
void test(
  'AC-40: a field sealed under the old memory key opens with the previous key',
  goProof(
    'internal/memory/TestAC40AFieldSealedUnderTheOldKeyOpensWithThePreviousAndANewOneWithTheCurrentOnly',
  ),
)
void test(
  'AC-41: a ticket and a run input from before a rotation still open after it',
  goProof(`${guard}TestAC41ATicketAndARunInputFromBeforeAMemoryKeyRotationStillOpenAfterIt`),
)
void test(
  'AC-42: a removed file keeps its last value one more period, logged, then is refused',
  goProof(`${secrets}TestAC42ARemovedFileKeepsItsLastValueOneMorePeriodLoggedThenIsRefused`),
)
void test(
  'AC-43: a live Postgres guard with no, an empty or an unreadable memory key refuses to start',
  goProof(
    `${guard}TestAC43AC45ALivePostgresGuardRefusesToStartNamingTheMemoryKeyAndWhereItLooked`,
    `${secrets}TestAC43AnEmptyOrUnreadableFileFailsAndNeverFallsBackToTheEnvironment`,
  ),
)
void test(
  'AC-44: the earlier memory key regression still refuses a live Postgres guard',
  goProof(`${guard}TestAC8ALivePostgresStoreWithNoMemoryKeyIsRefusedBeforeItIsReached`),
)
void test(
  'AC-45: the refusal names BAORI_MEMORY_KEY and where it looked',
  goProof(`${guard}TestAC43AC45ALivePostgresGuardRefusesToStartNamingTheMemoryKeyAndWhereItLooked`),
)
void test(
  'AC-46: no planted secret reaches a log, an error, an event, a card or a response',
  goProof(
    `${guard}TestAC46NoPlantedSecretReachesALogAnErrorAnEventACardOrAResponseOfTestsTwoNineAndEleven`,
    `${secrets}TestAC42ARemovedFileKeepsItsLastValueOneMorePeriodLoggedThenIsRefused`,
  ),
)
void test(
  'AC-47: every read and every change is audited by name and time with no value',
  goProof(`${secrets}TestAC47EveryReadAndEveryChangeIsAuditedByNameAndTimeWithNoValue`),
)

/** Every file under a folder, as text. */
const textUnder = (folder: string): string =>
  readdirSync(folder)
    .map((name) => join(folder, name))
    .map((path) => (statSync(path).isDirectory() ? textUnder(path) : readFileSync(path, 'utf8')))
    .join('\n')

void test('AC-48: a build with secrets in its environment writes no value into plan.json or agent.yaml', () => {
  const project = shopCopy()
  const folder = mkdtempSync(join(tmpdir(), 'baori-secrets-'))
  try {
    const planted = {
      BAORI_MEMORY_KEY: 'a'.repeat(63) + 'b',
      ANTHROPIC_API_KEY: 'planted-anthropic-key-4c1d',
      SLACK_BOT_TOKEN: 'planted-slack-token-9e2a',
    }
    writeFileSync(join(folder, 'OPENAI_API_KEY'), 'planted-openai-file-key-7b3f')
    const env = { ...process.env, ...planted, BAORI_SECRETS_DIR: folder }
    const run = spawnSync(process.execPath, [bin, 'build'], { cwd: project, encoding: 'utf8', env })
    assert.equal(run.status, 0, run.stdout + run.stderr)
    const built = textUnder(join(project, '.baori')) + textUnder(join(project, 'app'))
    assert.match(built, /"plan": ?1/u)
    for (const value of [...Object.values(planted), 'planted-openai-file-key-7b3f']) {
      assert.ok(!built.includes(value), 'a planted secret reached the build output')
      assert.ok(
        !(run.stdout + run.stderr).includes(value),
        'a planted secret reached the build log',
      )
    }
  } finally {
    rmSync(project, { recursive: true, force: true })
    rmSync(folder, { recursive: true, force: true })
  }
})

void test('AC-49: memory_store.go and seal.go read the memory key only through the secrets reader', () => {
  const store = readFileSync(join(root, 'runtime/cmd/guard/memory_store.go'), 'utf8')
  const seal = readFileSync(join(root, 'runtime/internal/memory/seal.go'), 'utf8')
  for (const text of [store, seal]) {
    assert.doesNotMatch(text, /os\.(Getenv|LookupEnv|Environ)\(/u)
  }
  for (const [call, , argument] of store.matchAll(/(LiveKey|PreviousKey)\(([^)]*)\)/gu)) {
    assert.equal(argument, 's.secrets.Env', `${call} reads the memory key past the secrets reader`)
  }
  assert.match(store, /s\.secrets\.Get\(memoryrules\.KeyEnv\)/u)
  assert.match(seal, /func LiveKey\(secret func\(string\) string\)/u)
})
