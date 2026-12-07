import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { debts, overviewOf } from './tech-debt/overview.js'

// Tracker conditions of change 01M8H38H04P9R43F3F1S7BHCNW (slice Z).
// @obligation AC-36
// @obligation AC-37
// @obligation LW-15

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8', maxBuffer: 2 ** 26 })
const statusOf = (text: string): string => /^status: ['"]?(\w+)/mu.exec(text)?.[1] ?? ''
const td = (id: string): string => read(`docs/instructions/tech-debt/${id}.md`)
const rowIds = (text: string): string[] =>
  [...text.matchAll(/^\| ([A-Z][\w.()]*) +\|/gmu)].map((found) => found[1] ?? '')

const CHANGE = '01M8H38H04P9R43F3F1S7BHCNW'
const LATER = '01M8HT3D7RWRDKE506V8H6E9JV'
const ENTRY = `## 2026-11-28: Lambda wakes on the agent image, named-address delivery, group time splits and four cleanups (change ${CHANGE})`
const CLOSED = [
  'TD-01M7NE1A7PSNM8FAFVSKRX0P5G',
  'TD-01M7RTMKES728NFX6W0BXQD37J',
  'TD-01M89KMZY6HVWTKS0RRNAEDSKZ',
  'TD-01M7RFM0T6WGD74KVFCPTW6GGD',
  'TD-01M8AY7HKYVJ9XT5BY6H8D8V1V',
  'TD-01M7RS62V0HXST65C8S28V0B4V',
]
/**
 * The five entries change 01M8H38H04P9R43F3F1S7BHCNW deferred are closed by change 01M8HT3D7RWRDKE506V8H6E9JV (NFR-8):
 * each keeps its recorded wording and now carries a closed reason that names the later change.
 */
const DEFERRED: Record<string, RegExp> = {
  'TD-01M8H7NGV506MADEWCM1H5YK6H': /dual signing/iu,
  'TD-01M8H7NHKVNHX3548DN2NFAP8X': /owner resend/iu,
  'TD-01M8H7NJFQZ6E3PVVA03RM1H0C': /inline first send/iu,
  'TD-01M8H7NKAAZW7M4B2AXCG4540C': /needs a rebuild/iu,
  'TD-01M8H7NM6EVNJYN0PRY33HPHF0': /secret scanner/iu,
}

/** The point this branch left main: the merge base with origin/main, else with main. */
const base = (): string => {
  try {
    return git('merge-base', 'HEAD', 'origin/main').trim()
  } catch {
    return git('merge-base', 'HEAD', 'main').trim()
  }
}

void test('AC-36: decisions-during-build.md only gains lines, with one dated entry holding OQ1 to OQ14 and the earlier-suite edits', () => {
  const file = 'docs/decisions-during-build.md'
  const counted = git('diff', '--numstat', base(), '--', file).trim()
  assert.equal(Number(counted.split('\t')[1] ?? '0'), 0, `${file} lost lines`)
  const text = read(file)
  assert.equal(text.split(ENTRY).length, 2, 'exactly one entry for this change')
  const entry = text.slice(text.indexOf(ENTRY))
  for (let n = 1; n <= 14; n += 1) assert.match(entry, new RegExp(`\\*\\*OQ${String(n)} \\(`, 'u'))
  for (const ruling of ['DELIVERY-SEMANTICS', 'RETRY-LADDER', 'DEPLOY-ANYWHERE', 'FLOCI-HONESTY'])
    assert.ok(entry.includes(ruling), ruling)
  assert.match(entry, /Narrows the 2026-11-27 "Egret free from Baori's side" removal of `--key`/u)
  assert.match(entry, /Narrows decisions:2019/u)
  assert.match(entry, /Keeps decisions:2004 \(Q-B2-c\) and the 2026-11-28 Q7 ruling/u)
  assert.match(entry, /Keeps the 2026-11-28 Q6 ruling/u)
  assert.match(entry, /Q8 ruling .* is delivered/u)
  assert.match(entry, /Q10 ruling .* is kept/u)
  assert.match(entry, /Edits to earlier suites \(logged under NFR-8\)/u)
  assert.doesNotMatch(entry, /\u2014/u)
})

void test('AC-36: progress.md keeps every tracker row, is dated 28 November 2026 and names Egret steps 8.9 and 8.11 freed', () => {
  const now = read('docs/progress.md')
  const kept = new Set(rowIds(now))
  const lost = rowIds(git('show', `${base()}:docs/progress.md`)).filter((id) => !kept.has(id))
  assert.deepEqual(lost, [], 'docs/progress.md lost tracker rows')
  assert.match(now, /^\*\*Last updated:\*\*.*28 November 2026/mu)
  assert.match(now, /Egret steps 8\.9 and 8\.11 \(sleep and wake on AWS\) are freed/u)
  assert.ok(now.includes(CHANGE))
})

void test('AC-36: the closed entries are closed with a reason, and the overview Counts and KEPT_OPEN follow them', () => {
  const all = debts()
  const listed =
    read('docs/instructions/tech-debt/overview.md').split('<!-- paqad:tech-debt:end -->')[0] ?? ''
  const kept = read('test/loose-ends-branch-acceptance.test.ts')
  for (const id of CLOSED) {
    const debt = all.find((one) => one.id === id)
    assert.equal(debt?.status, 'closed', id)
    assert.ok(debt.closedReason !== '', `${id} has no closed_reason`)
    assert.ok(!listed.includes(id), `${id} is still listed`)
    assert.ok(!kept.includes(`'${id}'`), `${id} is still in KEPT_OPEN`)
  }
  assert.equal(read('docs/instructions/tech-debt/overview.md'), overviewOf(all))
  assert.equal(statusOf(td('TD-01M7RJKX75YT0FHAH0CJG0KV90')), 'closed')
  assert.ok(!kept.includes(`'TD-01M7RJKX75YT0FHAH0CJG0KV90'`))
})

void test('AC-36: aws.md holds the agent image flow, push rights, re-grant, prerequisites, lifecycle sample and rollback with dated AWS pages', () => {
  const aws = read('docs/drivers/aws.md')
  for (const part of [
    /## The project agent image/u,
    /built FROM the pinned runtime/u,
    /`--sign-key`/u,
    /`BAORI_AWS_BASE_IMAGE` names the customer's own ECR repository/u,
    /docker and cosign/u,
    /`ecr:GetAuthorizationToken`\s+alone on `\*`/u,
    /ecr:PutImage/u,
    /\*\*Existing installs must re-grant\.\*\*/u,
    /read on\s+28 November 2026/u,
    /https:\/\/docs\.aws\.amazon\.com\/AmazonECR\/latest\/userguide\/image-push-iam\.html/u,
    /https:\/\/docs\.aws\.amazon\.com\/lambda\/latest\/dg\/images-create\.html/u,
    /"countType": "imageCountMoreThan"/u,
    /Never let a rule\s+expire the digest the function runs/u,
    /tag immutability/u,
    /rollback needs no rebuild/u,
    /--rollback-kept/u,
    /Baori sets no ECR\s+lifecycle rule/u,
  ])
    assert.match(aws, part)
})

void test('AC-37: each deferred item has a tech-debt entry citing this change, closed by change 01M8HT3D7RWRDKE506V8H6E9JV', () => {
  for (const [id, item] of Object.entries(DEFERRED)) {
    const text = td(id)
    assert.equal(statusOf(text), 'closed', id)
    assert.match(text, item, id)
    assert.ok(text.includes(CHANGE), `${id} cites the change`)
    assert.ok(text.includes(LATER), `${id} names the change that closed it`)
  }
})
