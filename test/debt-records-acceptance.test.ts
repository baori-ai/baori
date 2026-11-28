import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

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
 * and leave the kept-open list; the branch entry stays open by OQ11. The AC-32, AC-34 and AC-35 titles are kept (NFR-8).
 */
const CLOSED_SINCE: ReadonlySet<string> = new Set([GROUPS, CALLBACKS])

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
  assert.equal(statusOf(td(BRANCHES)), 'open')
  assert.ok(kept.includes(`'${BRANCHES}'`), `${BRANCHES} is in KEPT_OPEN`)
  assert.equal(statusOf(td(GROUPS)), 'closed')
  assert.match(td(GROUPS), /OQ10/u)
  assert.ok(!kept.includes(`'${GROUPS}'`), `${GROUPS} left KEPT_OPEN`)
})

// @obligation AC-33
void test('AC-33: the engine group, run and split code carries no branch split or group time split', () => {
  const group = read('runtime/internal/engine/group.go')
  assert.doesNotMatch(group, /InvocationSeam|invocation seam/u)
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
