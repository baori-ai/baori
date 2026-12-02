import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { debts, overviewOf, type Debt } from './tech-debt/overview.js'

const repo = join(import.meta.dirname, '..')
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const td = (id: string): string => read(`docs/instructions/tech-debt/${id}.md`)
const statusOf = (text: string): string => /^status: ['"]?(\w+)/mu.exec(text)?.[1] ?? ''

const TENANT = 'TD-01M79Y6NJK5M523DE6V056XK9V'
const SEALED = 'TD-01M6P9JT3SZVSCS6E8EPN00PDK'
const BRANCHES = 'TD-01M7RJKX75YT0FHAH0CJG0KV90'
const GROUPS = 'TD-01M7RTMKES728NFX6W0BXQD37J'
const CALLBACKS = 'TD-01M7NE1A7PSNM8FAFVSKRX0P5G'
const FIXED = 'TD-01M8E6ZKHVZSEEBC01SJBBFHWB'
const PINS = 'TD-01M8E6ZJKRWTQ2Y87CQ2532GWB'
const CI_KEY = 'TD-01M8E6ZMG7K7PPE0Q7CZH41XE7'

/**
 * The entries change 01M8H38H04P9R43F3F1S7BHCNW closed: the group entry by ruling OQ10 (group time splits built) and
 * the callbacks entry by OQ6 to OQ9 (run output delivery built). They keep their recorded design and citing decision
 * and leave the kept-open list. Change 01M8HT3D7RWRDKE506V8H6E9JV closes the branch entry by ruling OQ-A, which cites OQ11,
 * decisions:2004 and Q7, so it leaves the list too. The AC-32, AC-34 and AC-35 titles are kept (NFR-8).
 */
const CLOSED_SINCE: ReadonlySet<string> = new Set([GROUPS, CALLBACKS, BRANCHES])

// @obligation AC-2
// @obligation SD-01
void test('AC-2: the deploy-AWS entry is closed, the pin entry is narrowed to the owner step, the CI signing entry is closed by a test', () => {
  assert.equal(statusOf(td(FIXED)), 'closed')
  assert.match(td(FIXED), /6e910747/u)
  const pins = td(PINS)
  assert.equal(statusOf(pins), 'open')
  assert.match(pins, /Narrowed to the owner step/u)
  assert.match(pins, /runtime-pin\.json/u)
  assert.equal(statusOf(td(CI_KEY)), 'closed')
  const proof = read('packages/baori/test/release-ci.test.ts')
  assert.match(
    proof,
    /AC-22: --ci to a connected server with no keyless identity stops with ci_identity_missing, no prompt, no test key/u,
  )
  assert.match(read('packages/baori/src/release/ci/release-ci.ts'), /never by the stored test key/u)
})

// @obligation AC-3
void test('AC-3: the sealed-tool entry stays open citing D-01M6P9QH9QVBRS6638PZ18JTXE and the pins at lines 66 and 75 are unchanged', () => {
  const text = td(SEALED)
  assert.equal(statusOf(text), 'open')
  assert.match(text, /D-01M6P9QH9QVBRS6638PZ18JTXE/u)
  const lines = read('packages/baori/test/worker-sealed-attacks.test.ts').split('\n')
  assert.match(lines[65] ?? '', /AC-16: TD-01M6P9JT3S stays open on signals/u)
  assert.match(lines[74] ?? '', /AC-54: TD-01M6P9JT3S stays open/u)
})

// @obligation AC-5
void test('AC-5: the tenant entry stays open citing decisions:1038 and the store reads no run tenant as isolation', () => {
  const text = td(TENANT)
  assert.equal(statusOf(text), 'open')
  assert.match(text, /decisions:1038/u)
  assert.match(
    read('docs/decisions-during-build.md').split('\n')[1037] ?? '',
    /D-01M79TFMS7V8VXYM0XF2C45CT0/u,
  )
  assert.match(read('test/sdre-records-acceptance.test.ts'), /TestAC4StartSetsNoTenant/u)
})

// @obligation AC-6
void test('AC-6: the sealed-tool entry cites decisions:1084 and states no JavaScript half fix is made', () => {
  const text = td(SEALED)
  assert.match(text, /decisions:1084/u)
  assert.match(text, /No JavaScript half fix is made/u)
  assert.match(
    read('docs/decisions-during-build.md').split('\n')[1083] ?? '',
    /signal route stays open/u,
  )
})

// @obligation AC-31
void test('AC-31: the branch and group entries cite decisions:2004 and decisions:2019 and state the repeat exposure', () => {
  for (const id of [BRANCHES, GROUPS]) {
    const text = td(id)
    assert.match(text, /decisions:2004/u)
    assert.match(text, /decisions:2019/u)
    assert.match(text, /repeats? the work/u)
  }
  const lines = read('docs/decisions-during-build.md').split('\n')
  assert.match(lines[2003] ?? '', /Q-B2-c/u)
  assert.match(lines[2018] ?? '', /Q-B2-b/u)
})

// @obligation AC-32
void test('AC-32: both entries stay open and the KEPT_OPEN list holds both ids', () => {
  const kept = read('test/loose-ends-branch-acceptance.test.ts')
  assert.equal(statusOf(td(BRANCHES)), 'closed')
  assert.match(td(BRANCHES), /OQ-A/u)
  assert.ok(!kept.includes(`'${BRANCHES}'`), `${BRANCHES} left KEPT_OPEN`)
  assert.equal(statusOf(td(GROUPS)), 'closed')
  assert.match(td(GROUPS), /OQ10/u)
  assert.ok(!kept.includes(`'${GROUPS}'`), `${GROUPS} left KEPT_OPEN`)
})

// @obligation AC-33
// @obligation AC-50
// @obligation EA-50
void test('AC-33: the engine group, run and split code carries no branch split or group time split', () => {
  const group = read('runtime/internal/engine/group.go')
  // The InvocationSeam type is gone; the doc comment may still say "invocation seam" for branchrun.Parallel.
  assert.doesNotMatch(group, /\bInvocationSeam\b/u)
  assert.ok(existsSync(join(repo, 'runtime/internal/engine/split')))
  assert.match(read('docs/instructions/tech-debt/' + GROUPS + '.md'), /untouched/u)
})

// @obligation AC-34
void test('AC-34: the callbacks entry stays open citing decisions:1777 and holds the full recorded design', () => {
  const text = td(CALLBACKS)
  assert.equal(statusOf(text), 'closed')
  assert.match(text, /decisions:1777/u)
  assert.match(
    read('docs/decisions-during-build.md').split('\n')[1776] ?? '',
    /TD-01M7NE1A7PSNM8FAFVSKRX0P5G/u,
  )
  for (const part of [
    /Only the project owner/u,
    /`https` only/u,
    /Private, loopback, link-local and cloud metadata/u,
    /No redirects/u,
    /HMAC-SHA256/u,
    /5-minute replay window/u,
    /Delivery id/u,
    /Durable outbox/u,
    /Bounded retries/u,
    /recorded on the run/u,
    /Polling is not replaced/u,
  ])
    assert.match(text, part)
})

// @obligation AC-35
void test('AC-35: each slice ruled open names its citing decision and the kept-open list holds it', () => {
  const cites: Record<string, RegExp> = {
    [TENANT]: /decisions:1038/u,
    [SEALED]: /decisions:1084/u,
    [BRANCHES]: /decisions:2004/u,
    [GROUPS]: /decisions:2019/u,
    [CALLBACKS]: /decisions:1777/u,
  }
  const kept = read('test/loose-ends-branch-acceptance.test.ts')
  for (const [id, cite] of Object.entries(cites)) {
    assert.match(td(id), cite, id)
    assert.equal(statusOf(td(id)), CLOSED_SINCE.has(id) ? 'closed' : 'open', id)
    assert.equal(kept.includes(`'${id}'`), !CLOSED_SINCE.has(id), `${id} in KEPT_OPEN`)
  }
})

// @obligation AC-36
void test('AC-36: the entrywait code holds no callback delivery', () => {
  const code = read('runtime/internal/entrywait/entrywait.go')
  assert.doesNotMatch(code, /hmac|outbox|X-Baori-Signature|callback/iu)
})

/** The overview counts line and severity rows, checked against counts derived from the debt files. */
function countsRefusal(overview: string, all: readonly Debt[]): string | null {
  const open = all.filter((debt) => debt.status === 'open')
  const severity = (name: string): number => open.filter((debt) => debt.severity === name).length
  const expected = [
    `Re-triaged .* ${String(open.length)} open, ${String(all.length - open.length)} closed\\.`,
    `\\| medium +\\| ${String(severity('medium'))} +\\|`,
    `\\| low +\\| ${String(severity('low'))} +\\|`,
  ]
  const missing = expected.find((pattern) => !new RegExp(pattern, 'u').test(overview))
  return missing === undefined ? null : `the overview does not match the TD files: ${missing}`
}

const BUILD = '01M8HT3D7RWRDKE506V8H6E9JV'
const CLOSED_BY_BUILD = [
  'TD-01M8HBKAVC3SMFRZT6HW8VFJCA',
  'TD-01M7D7BWP5ZCZXH629P6Q9HYMK',
  'TD-01M7RJKX75YT0FHAH0CJG0KV90',
  'TD-01M8H7NGV506MADEWCM1H5YK6H',
  'TD-01M8H7NHKVNHX3548DN2NFAP8X',
  'TD-01M8H7NJFQZ6E3PVVA03RM1H0C',
  'TD-01M8H7NKAAZW7M4B2AXCG4540C',
  'TD-01M8H7NM6EVNJYN0PRY33HPHF0',
  'TD-01M8H7NN1E62X717H6YKCB8982',
]

// @obligation AC-64
// @obligation AC-50
// @obligation EA-50
// @obligation SV-9B
void test('AC-64: the nine entries this change closed are closed with a reason naming it and are out of the overview list', () => {
  const overview = read('docs/instructions/tech-debt/overview.md')
  const listed = overview.split('<!-- paqad:tech-debt:end -->')[0] ?? ''
  for (const id of CLOSED_BY_BUILD) {
    const text = td(id)
    assert.equal(statusOf(text), 'closed', id)
    assert.match(text, /^closed_reason: ".*01M8HT3D7RWRDKE506V8H6E9JV/mu, id)
    assert.ok(!listed.includes(id), `${id} is still listed`)
    assert.ok(!read('test/loose-ends-branch-acceptance.test.ts').includes(`'${id}'`), id)
  }
  assert.equal(countsRefusal(overview, debts()), null)
})

interface Limit {
  readonly id: string
  readonly title: RegExp
  readonly pin: { readonly file: string; readonly test: string }
}

const LIMITS: readonly Limit[] = [
  {
    id: 'TD-01M8HYA6A990A9D7KFYTKCA1CP',
    title: /keyless federation is not built/u,
    pin: {
      file: 'runtime/internal/drivers/azure/auth_test.go',
      test: 'TestAC45TheClientSecretTravelsOnlyInTheTokenRequestAndTheBearerTokenOnlyInTheHeader',
    },
  },
  {
    id: 'TD-01M8HYA779X1T32KWJR856T5TZ',
    title: /Azure driver has not been run/u,
    pin: {
      file: 'runtime/internal/drivers/azure/driver_test.go',
      test: 'TestAC41TheAzureDriverPassesTheSharedSuiteUnchangedOnTheArmFake',
    },
  },
  {
    id: 'TD-01M8HYA7ZZM43N1T6FPHE6HXQ5',
    title: /Google Cloud driver has not been run/u,
    pin: {
      file: 'runtime/internal/drivers/gcp/driver_test.go',
      test: 'TestAC47TheGoogleCloudDriverPassesDrivertestOnFakesOfTheDocumentedShapes',
    },
  },
  {
    id: 'TD-01M8HYA8RKMGMMXM4X51RVJGNH',
    title: /DigitalOcean driver has not been run/u,
    pin: {
      file: 'runtime/internal/drivers/digitalocean/driver_test.go',
      test: 'TestDigitalOceanDriverPassesDrivertestOnHttptestFakes',
    },
  },
  {
    id: 'TD-01M8HYA9H81DMAB0864ZF5XF1S',
    title: /SKIP LOCKED/u,
    pin: {
      file: 'runtime/internal/store/sqlstore/heldtable/table_test.go',
      test: 'TestAC57ThePostgresDialectSkipsRowsAnotherClaimHolds',
    },
  },
  {
    id: 'TD-01M8HYABXFBVT6JJZ2JV2WHCFJ',
    title: /honest DNS64/u,
    pin: {
      file: 'runtime/internal/connections/fence_embedded_test.go',
      test: 'TestAC6LocalUseNAT64HidingANonPublicIPv4AtAnyPrefixLengthIsRefusedAndAPublicOneIsReached',
    },
  },
  {
    id: 'TD-01M8HYACPKMGMKNVBGW1R56EBG',
    title: /migration\.breaking flag/u,
    pin: {
      file: 'runtime/cmd/deploy/agentimage/kept_test.go',
      test: 'TestAC29AKeptImageWhoseRuntimePredatesANonAdditiveMigrationIsRefusedWithANamedReason',
    },
  },
  {
    id: 'TD-01M8HYADFR2WFWCFQEH464XK7N',
    title: /stay in the group's invocation/u,
    pin: {
      file: 'runtime/internal/engine/branch_invocation_test.go',
      test: 'TestAC14AGateHolderIsNotCancelledByABranchThatFailedAway',
    },
  },
]

// @obligation AC-64
// @obligation SV-9B
void test("AC-64: each limit this change accepted is an open entry that names a Go test pinning today's behaviour, and the test exists", () => {
  for (const { id, title, pin } of LIMITS) {
    const text = td(id)
    assert.equal(statusOf(text), 'open', id)
    assert.match(text, title, id)
    assert.ok(text.includes(BUILD), `${id} names the change`)
    assert.ok(text.includes(pin.test), `${id} names its pin ${pin.test}`)
    assert.match(
      read(pin.file),
      new RegExp(`^func ${pin.test}\\(`, 'mu'),
      `${pin.test} is in ${pin.file}`,
    )
    assert.ok(
      read('docs/instructions/tech-debt/overview.md').includes(id),
      `${id} is in the overview`,
    )
  }
})

// @obligation AC-64
// @obligation SV-9B
void test('AC-64: the Google Cloud memory key limit is pinned by the driver source and its doc, memory key not created', () => {
  const id = 'TD-01M8HYAABHM56JG47E73TZVQ15'
  assert.equal(statusOf(td(id)), 'open')
  assert.match(td(id), /memory key not created/u)
  const driver = readdirSync(join(repo, 'runtime/internal/drivers/gcp'))
    .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
    .map((file) => read(`runtime/internal/drivers/gcp/${file}`))
    .join('\n')
  assert.doesNotMatch(driver, /BAORI_MEMORY_KEY/u)
  assert.match(read('docs/drivers/gcp.md'), /\*\*G7\. Memory key\.\*\* Not created by this driver/u)
})

// @obligation AC-64
// @obligation SV-9B
void test('AC-64: the DigitalOcean request timeout limit is pinned by the open item and a driver that sets none, digitalocean request timeout unmeasured', () => {
  const id = 'TD-01M8HYAB43PMTQQ8S38AZQMRTP'
  assert.equal(statusOf(td(id)), 'open')
  assert.match(td(id), /digitalocean request timeout unmeasured/u)
  assert.match(
    read('docs/drivers/digitalocean.md'),
    /request\s+timeout, WebSocket and server-sent event behaviour/u,
  )
  const driver = readdirSync(join(repo, 'runtime/internal/drivers/digitalocean'))
    .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
    .map((file) => read(`runtime/internal/drivers/digitalocean/${file}`))
    .join('\n')
  assert.doesNotMatch(driver, /timeout_seconds|request_timeout|websocket/iu)
})

// @obligation AC-51
// @obligation EA-51
void test('AC-51: the debt-records failing-tests entry is closed with a reason naming this change', () => {
  const text = td('TD-01M8Q4Y8NANSQDSEPB084ND3BX')
  assert.equal(statusOf(text), 'closed')
  assert.match(text, /^closed_reason: ".*01M8TRY4SAF4KDKFS74KZ3FQS9/mu)
})

// @obligation AC-52
// @obligation EA-52
void test('AC-52: a fixture overview one entry behind the TD files is refused by the derived counts check', () => {
  const all = debts()
  assert.equal(countsRefusal(overviewOf(all), all), null)
  const behind = overviewOf(
    all.filter((debt, at) => at !== all.findIndex((d) => d.status === 'open')),
  )
  assert.match(countsRefusal(behind, all) ?? '', /does not match the TD files/u)
})
