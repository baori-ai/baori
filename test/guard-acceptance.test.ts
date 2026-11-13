import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { provenBy } from './guard-acceptance-proofs.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const runtime = join(root, 'runtime')
const modulePrefix = 'github.com/baori-ai/baori/runtime/'
const coverageFloor = 95
const maxOutput = 256 * 1024 * 1024

interface Run {
  failed: boolean
  stdout: string
  stderr: string
}

const run = (command: string, args: string[]): Promise<Run> =>
  new Promise((resolve) => {
    execFile(command, args, { cwd: runtime, maxBuffer: maxOutput }, (error, stdout, stderr) => {
      resolve({ failed: error !== null, stdout, stderr })
    })
  })

const packageOf = (name: string): string => dirname(name)
const testOf = (name: string): string => name.slice(packageOf(name).length + 1)
const allProving = Object.values(provenBy).flat()
const packages = [...new Set(allProving.map(packageOf))].map((path) => `./${path}`)
const pattern = `^(${[...new Set(allProving.map(testOf))].join('|')})$`

const provingRun = run('go', ['test', '-race', '-count=1', '-json', '-run', pattern, ...packages])
const coverageRun = run('go', ['test', '-race', '-cover', './...'])
const lintRun = run('golangci-lint', ['run', './...'])

interface GoEvent {
  Action?: string
  Package?: string
  Test?: string
}

const readResults = (stdout: string): Map<string, string> => {
  const results = new Map<string, string>()
  for (const line of stdout.split('\n')) {
    if (!line.startsWith('{')) continue
    const event = JSON.parse(line) as GoEvent
    if (event.Test === undefined || !['pass', 'fail', 'skip'].includes(event.Action ?? '')) continue
    results.set(
      `${(event.Package ?? '').replace(modulePrefix, '')}/${event.Test}`,
      event.Action ?? '',
    )
  }
  return results
}

const results = provingRun.then((done) => readResults(done.stdout))

const assertProven = async (id: string): Promise<void> => {
  const found = await results
  const { stderr } = await provingRun
  for (const name of provenBy[id] ?? []) {
    assert.equal(found.get(name), 'pass', `${id}: ${name} did not run and pass. ${stderr}`)
  }
  assert.ok((provenBy[id] ?? []).length > 0, `${id} names no Go test`)
}

const assertCoverage = (stdout: string): void => {
  const measured = [...stdout.matchAll(/^ok\s+(\S+).*coverage: ([\d.]+)% of statements/gm)]
  assert.ok(measured.length > 0, `no coverage figures in:\n${stdout}`)
  for (const [, name, percent] of measured) {
    if (name === `${modulePrefix}cmd/guard`) continue
    // The Postgres store reaches the floor only against a server, so it is held to it when one is named.
    const serverless = process.env.BAORI_STORE_POSTGRES_URL === undefined
    if (name === `${modulePrefix}internal/store/postgres` && serverless) continue
    assert.ok(Number(percent) >= coverageFloor, `${name ?? ''} is at ${percent ?? ''}%`)
  }
}

const readTags = (): Record<string, string[]> => {
  const tags: Record<string, string[]> = {}
  const files = readdirSync(runtime, { recursive: true, encoding: 'utf8' })
  for (const file of files.filter((path) => path.endsWith('_test.go'))) {
    const source = readFileSync(join(runtime, file), 'utf8')
    for (const match of source.matchAll(/\/\/ @obligation ([^\n]+)\nfunc (Test\w+)\(/g)) {
      for (const id of (match[1] ?? '').trim().split(/\s+/)) {
        tags[id] = [...(tags[id] ?? []), `${dirname(file)}/${match[2] ?? ''}`].sort()
      }
    }
  }
  return tags
}

void test('the table of proving tests agrees with the @obligation tags in the Go tests', () => {
  const sorted = Object.fromEntries(
    Object.entries(provenBy).map(([id, names]) => [id, [...names].sort()]),
  )
  assert.deepEqual(readTags(), sorted)
})

void test('AC-1: the example plan decodes, round-trips and refuses an unknown field or another version', async () => {
  await assertProven('AC-1')
})

void test('AC-2: steps start in plan order, and the refund plan in the order of the example stream', async () => {
  await assertProven('AC-2')
})

void test('AC-3: an optional child failing leaves null, a required one cancels its sibling and fails the group', async () => {
  await assertProven('AC-3')
})

void test('AC-4: a gate that fails emits gate.stopped and stops the run, naming the gate', async () => {
  await assertProven('AC-4')
})

void test('AC-5: the refund waits at its approval and an answer of 120 sends 120', async () => {
  await assertProven('AC-5')
})

void test('AC-6: a write that changed after approval is refused at execute time and never sent', async () => {
  await assertProven('AC-6')
})

void test('AC-7: a second answer for a slot is refused with already answered and resumes nothing', async () => {
  await assertProven('AC-7')
})

void test('AC-8: the fallback runs after failed, never after unknown, and a same-id retry resolves unknown', async () => {
  await assertProven('AC-8')
})

void test('AC-9: a write is on record before it leaves, keeps its id across tries and refuses a changed digest', async () => {
  await assertProven('AC-9')
})

void test('AC-10: a second claim of a unique key is refused every time, and the holder may claim it again', async () => {
  await assertProven('AC-10')
})

void test('AC-11: a ten minute wait in fakes mode is shortened', async () => {
  await assertProven('AC-11')
})

void test('AC-12: a delivered event resumes a waiting run once, and another event leaves it waiting', async () => {
  await assertProven('AC-12')
})

void test('AC-13: costs add up exactly', async () => {
  await assertProven('AC-13')
})

void test('AC-14: events are numbered without a gap and validate against events.json through the Go checker', async () => {
  await assertProven('AC-14')
})

void test('AC-15: the stream replays from any seq, follows live exactly once and refuses a bad from', async () => {
  await assertProven('AC-15')
})

void test('AC-16: a fresh engine over the same store finishes a run with no second call for finished steps', async () => {
  await assertProven('AC-16')
})

void test('AC-17: a person settles a parked run once, and the write is not sent again', async () => {
  await assertProven('AC-17')
})

void test('AC-18: a plan with an each step is refused before any step runs', async () => {
  await assertProven('AC-18')
})

void test('AC-19: guard serve lists plans, refuses outside events from elsewhere and stops when cancelled', async () => {
  await assertProven('AC-19')
})

void test('AC-20: lint reports zero issues and every package but main is at 95% coverage or more', async () => {
  const lint = await lintRun
  assert.equal(lint.failed, false, `golangci-lint failed:\n${lint.stdout}${lint.stderr}`)
  assert.match(lint.stdout, /0 issues/)
  const suite = await coverageRun
  assert.equal(suite.failed, false, `go test failed:\n${suite.stdout}${suite.stderr}`)
  assertCoverage(suite.stdout)
})

void test('AC-21: a client starts a run, follows it through the approval and sees completed or a decline', async () => {
  await assertProven('AC-21')
})

void test('AC-22: a read retries any bad worker answer, and a worker gone for the run ends in RUN_ERROR', async () => {
  await assertProven('AC-22')
})

void test('AC-23: no event and no worker request carries a secret value', async () => {
  await assertProven('AC-23')
})

void test('AC-24: bad bodies get 400 on every endpoint and a remote address refuses to start', async () => {
  await assertProven('AC-24')
})

void test('AC-25: an answer raising a value is refused and leaves the slot open, and lowering is accepted', async () => {
  await assertProven('AC-25')
})

void test('AC-26: a failed approval refuses its write even when the plan carries on', async () => {
  await assertProven('AC-26')
})

void test('AC-27: a text/plain, cross-origin or non-loopback Host POST is refused and changes nothing', async () => {
  await assertProven('AC-27')
})

void test('AC-28: a later change needs the earlier approver again before the write runs', async () => {
  await assertProven('AC-28')
})

void test('AC-29: the same settlement twice gets a conflict and the other write stays unknown', async () => {
  await assertProven('AC-29')
})

void test('AC-30: the refund fixture reads order.total as the contract plan does', async () => {
  await assertProven('AC-30')
})

void test('AC-31: a same-named nested step never takes the binding, and a binding never crosses a sub-agent', async () => {
  await assertProven('AC-31')
})

void test('AC-32: a change survives a later change to another field and the write sends the values last approved', async () => {
  await assertProven('AC-32')
})

void test('AC-33: an answer from before a change gets 409 and records nothing, and a missing revision gets 400', async () => {
  await assertProven('AC-33')
})

void test('AC-34: a change below zero or a number held as text raised is refused and the write is not sent', async () => {
  await assertProven('AC-34')
})

void test('AC-35: a failed ambiguous approval refuses every candidate write, even when the plan carries on', async () => {
  await assertProven('AC-35')
})

void test('AC-36: an approval binds the write, not a code step or a read of the same name', async () => {
  await assertProven('AC-36')
})

void test('AC-37: digits over an object or list baseline are refused and the write is not sent', async () => {
  await assertProven('AC-37')
})

void test('AC-38: a fallback of an approved write runs only with the approved values, otherwise it is refused', async () => {
  await assertProven('AC-38')
})

void test('AC-39: a malformed condition answer fails the step, sends nothing and never reads as false or true', async () => {
  await assertProven('AC-39')
})

void test('AC-40: a write naming an approval that binds neither it nor its origin is refused and not sent', async () => {
  await assertProven('AC-40')
})

void test('AC-41: a /condition answer is read by the exact key result, so no case variant skips an approval', async () => {
  await assertProven('AC-41')
})

void test('AC-42: a refused retry of an unknown write says why, parks the run for a person and sends nothing more', async () => {
  await assertProven('AC-42')
})

void test('AC-43: a gate that cannot be evaluated fails the whole run, in an optional sub-agent too', async () => {
  await assertProven('AC-43')
})

void test('AC-44: a key differing only by case from a field is no usable answer, so a write parks with no fallback', async () => {
  await assertProven('AC-44')
})

void test('AC-45: a redirect is never followed and a 3xx is no usable answer, so no approval is skipped and no write reads as done', async () => {
  await assertProven('AC-45')
})

void test('AC-46: a field added to an approved input is refused, null included, and a fallback may still add its own', async () => {
  await assertProven('AC-46')
})

void test('AC-47: an error with no message, beside a field or of the wrong shape is no stated failure, so a write parks with no fallback or free retry', async () => {
  await assertProven('AC-47')
})

void test('AC-48: a group holding a gate with a condition that cannot be evaluated fails the whole run, in an optional sub-agent too', async () => {
  await assertProven('AC-48')
})

void test('AC-49: once any step in the run has failed a false is not trusted, so a person is asked before anything is sent', async () => {
  await assertProven('AC-49')
})

void test('AC-50: a refund at 40 EUR with the customer lookup failed asks, and GET /api/approvals lists the failed step', async () => {
  await assertProven('AC-50')
})
