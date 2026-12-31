// @obligation AC-17
import assert from 'node:assert/strict'
import { execFile, spawn, spawnSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  checkApprovers,
  checkPlan,
  explain,
  walkPlan,
  type Plan,
  type Step,
} from '../packages/contract/src/index.js'
import { GO_PROOF_LIMIT_MS } from './go-proofs/runner.js'

type ApprovalStep = Extract<Step, { kind: 'approval' }>

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const fixtures = join(root, 'docker', 'runtime', 'approval-fixtures')
const read = (...parts: string[]): unknown =>
  JSON.parse(readFileSync(join(fixtures, ...parts), 'utf8'))

void test('AC-17: the FD03 refund plan passes checkPlan with an amount-bearing high-risk approval step', () => {
  const checked = checkPlan(read('plans', 'refund-approval.json'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const plan: Plan = checked.value
  assert.equal(plan.risk, 'high')
  const approvals: ApprovalStep[] = []
  walkPlan(plan, (step) => {
    if (step.kind === 'approval') approvals.push(step)
  })
  const large = approvals.find((step) => step.id === 'largeRefund')
  assert.ok(large, 'the plan has the over-100 approval step')
  assert.ok(large.shows?.includes('input.amount') === true, 'the approval shows the amount')
  assert.deepEqual(
    large.canChange,
    ['amount'],
    'the approver may answer approve with another amount',
  )
  assert.deepEqual(approvals.find((step) => step.id === 'fourEyes')?.approvers, [
    'support-lead',
    'finance',
  ])
})

void test('AC-17: the FD03 approvers file validates and names Egret subjects', () => {
  const checked = checkApprovers(read('approvers.json'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const people = Object.values(checked.value.people)
  assert.ok(people.length >= 3, 'two different people can answer, and a third is not the starter')
  for (const person of people) {
    const subject = person.users?.egret ?? ''
    assert.notEqual(subject, '', 'each person has a subject at the egret issuer')
    assert.ok(!subject.includes('@'), 'a subject is never an email')
  }
  assert.ok(
    people.some((p) => p.roles.includes('finance')) &&
      people.some((p) => p.roles.includes('support-lead')),
  )
})

/** Runs the render script into a fresh folder and gives how it ended, what it said and the file it wrote. */
const rendered = (...subjects: string[]) => {
  const folder = mkdtempSync(join(tmpdir(), 'fd03-'))
  const file = join(folder, 'approvers.json')
  try {
    const { status, stderr } = spawnSync(
      process.execPath,
      [join(fixtures, 'render.mjs'), file, ...subjects],
      { encoding: 'utf8' },
    )
    const written = status === 0 ? (JSON.parse(readFileSync(file, 'utf8')) as unknown) : undefined
    return { status, stderr, written }
  } finally {
    rmSync(folder, { recursive: true })
  }
}

void test('AC-71: the render script writes three subjects into a file that passes checkApprovers', () => {
  const { status, stderr, written } = rendered('maya=01MAYA', 'sara=01SARA', 'tomas=01TOMAS')
  assert.equal(status, 0, stderr)
  const checked = checkApprovers(written)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const { maya, sara, tomas } = checked.value.people
  assert.deepEqual(
    [maya, sara, tomas].map((person) => [person?.users?.egret, person?.roles]),
    [
      ['01MAYA', ['finance']],
      ['01SARA', ['support-lead']],
      ['01TOMAS', ['support-lead']],
    ],
  )
})

void test('AC-71: the render script refuses a missing subject, two equal ones and one that holds an @', () => {
  const refusals: readonly (readonly [RegExp, readonly string[]])[] = [
    [/^tomas has no subject/, ['maya=a', 'sara=b']],
    [/^sara has no subject/, ['maya=a', 'sara= ', 'tomas=c']],
    [/^Two people have the same subject/, ['maya=a', 'sara=b', 'tomas=b']],
    [/^The subject of maya holds an @/, ['maya=maya@shop.example', 'sara=b', 'tomas=c']],
    [/^Give each subject as maya=/, ['maya=a', 'sara=b', 'tomas=c', 'omar=d']],
    [/^maya is given twice/, ['maya=a', 'maya=d', 'sara=b', 'tomas=c']],
  ]
  for (const [sentence, subjects] of refusals) {
    const { status, stderr } = rendered(...subjects)
    assert.equal(status, 2, subjects.join(' '))
    assert.match(stderr, sentence)
  }
})

void test('AC-71: the runtime image copies neither the render script nor a fixture', () => {
  const dockerfile = readFileSync(join(root, 'docker', 'runtime', 'Dockerfile'), 'utf8')
  const copied = [...dockerfile.matchAll(/^(?:COPY|ADD) (?!--from=)(.+) \S+$/gmu)].map(
    ([, from]) => from,
  )
  assert.deepEqual(copied, [
    'runtime/go.mod runtime/go.sum',
    'runtime',
    'docker/runtime/worker.mjs',
    'docker/runtime/slice-policy.json',
  ])
  assert.doesNotMatch(
    readFileSync(join(root, 'docker', 'runtime', 'worker.mjs'), 'utf8'),
    /fixture/u,
  )
})

/** Reads the plan of the fixture where the container has it mounted. */
const MOUNTED = `import fs from 'node:fs'
import { syncBuiltinESMExports } from 'node:module'
const read = fs.readFileSync
const mounted = '/var/task/plans/refund-approval.json'
const plan = ${JSON.stringify(join(fixtures, 'plans', 'refund-approval.json'))}
fs.readFileSync = (path, ...rest) => read(path === mounted ? plan : path, ...rest)
syncBuiltinESMExports()`

const freePort = async (): Promise<number> => {
  const server = createServer().listen(0, '127.0.0.1')
  await once(server, 'listening')
  const { port } = server.address() as AddressInfo
  server.close()
  await once(server, 'close')
  return port
}

void test('AC-70: the fixture worker answers its own paths, and 404 for a name every object inherits', async () => {
  const port = await freePort()
  const mounted = `data:text/javascript,${encodeURIComponent(MOUNTED)}`
  const worker = spawn(process.execPath, ['--import', mounted, join(fixtures, 'worker.mjs')], {
    env: { ...process.env, BAORI_WORKER_PORT: String(port) },
    stdio: ['ignore', 'ignore', 'pipe'],
  })
  const asked = async (path: string, body?: object): Promise<[number, unknown]> => {
    const sent = body === undefined ? {} : { method: 'POST', body: JSON.stringify(body) }
    const answer = await fetch(`http://127.0.0.1:${String(port)}${path}`, sent)
    return [answer.status, await answer.json()]
  }
  try {
    await once(worker.stderr, 'data')
    assert.deepEqual(await asked('/health'), [200, { ok: true }])
    assert.deepEqual(await asked('/execute', { input: { amount: 120 } }), [
      200,
      { output: { ok: true, amount: 120 } },
    ])
    for (const path of ['/constructor', '/toString', '/__proto__', '/hasOwnProperty', '/'])
      assert.deepEqual(await asked(path), [404, { error: `the fixture does not answer ${path}` }])
  } finally {
    worker.kill()
  }
})

const DOCKER_PROOFS = [
  'TestAC70OnTheRealImageARefundApprovedForLessExecutesTheApprovedAmount',
  'TestAC70OnTheRealImageALargeRefundRunsOnlyAfterASecondDifferentPerson',
  'TestAC70TheStepUpGateIsOffWithNoSignInAndALiveGuardThenTakesNoTypedName',
]

const listed = (): Promise<string> =>
  new Promise((resolve) => {
    execFile(
      'go',
      ['test', '-tags', 'dockerproofs', '-list', '^TestAC70', './cmd/guard'],
      { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve(error === null ? stdout : `${error.message}\n${stderr}`)
      },
    )
  })

/** The proofs need the built image, so they live behind the dockerproofs tag, which npm run test:dockerproofs runs. */
void test('AC-70: the fixture is proved on the real image by three Docker proofs', async () => {
  const names = (await listed()).split('\n').filter((line) => line.startsWith('Test'))
  assert.deepEqual(names.sort(), [...DOCKER_PROOFS].sort())
})

void test('AC-70: the readme starts the image with a keys file, since a refund is started with a key', () => {
  const readme = readFileSync(join(root, 'docker/runtime/approval-fixtures/README.md'), 'utf8')
  assert.match(readme, /-v \/tmp\/keys\.json:\/fixture\/keys\.json:ro/u)
  assert.match(readme, /baori-runtime serve --approvers \S+ --keys \/fixture\/keys\.json/u)
  assert.match(readme, /"Bearer a-test-key"/u)
  assert.match(readme, /crypto\.hash\('sha256', 'a-test-key'\)/u)
})
