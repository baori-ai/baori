import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, extname, join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { parse as parseYaml } from 'yaml'
import { checkPlan, schemas, walkPlan, type Plan } from '../packages/contract/src/index.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const examples = join(root, 'packages', 'contract', 'examples')
const compiled = join(root, 'runtime', 'internal', 'engine', 'testdata', 'compiled')
const maxOutput = 64 * 1024 * 1024

type Json = Record<string, unknown>

/** One thing both validators judge: what the file holds, as text. The TypeScript side parses it first. */
interface Case {
  name: string
  file: string
}

const filesUnder = (folder: string): string[] =>
  readdirSync(folder, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name))
    .sort()

/**
 * How a file reaches both validators: plan.json as it is, agent.yaml as the JSON value Node parsed since Go has no YAML
 * reader, and everything else as raw bytes that are not JSON, which both must refuse.
 */
const fileCase = (path: string): Case => {
  const name = relative(examples, path)
  const text = readFileSync(path, 'utf8')
  return { name, file: extname(path) === '.yaml' ? JSON.stringify(parseYaml(text)) : text }
}

const refund = (): Plan =>
  JSON.parse(readFileSync(join(examples, 'refund', 'plan.json'), 'utf8')) as Plan

const stepOf = (plan: Plan, id: string): Json => {
  let found: Json | undefined
  walkPlan(plan, (step) => {
    if (step.id === id) found = step as unknown as Json
  })
  assert.ok(found, `the refund example has no step ${id}`)
  return found
}

const derive = (name: string, change: (plan: Plan) => void): Case => {
  const plan = refund()
  change(plan)
  return { name, file: JSON.stringify(plan) }
}

const stepWith = (name: string, id: string, fields: Json): Case =>
  derive(name, (plan) => Object.assign(stepOf(plan, id), fields))

const stepWithout = (name: string, id: string, field: string): Case =>
  derive(name, (plan) => Reflect.deleteProperty(stepOf(plan, id), field))

const planWith = (name: string, field: string, value: unknown): Case =>
  derive(name, (plan) => Reflect.set(plan, field, value))

/** A step with one required field taken out, for every required field of every step kind the example has. */
const requiredCases = (): Case[] => {
  const defs = (schemas.plan as { $defs: Record<string, { required?: string[] }> }).$defs
  const cases: Case[] = []
  walkPlan(refund(), (step) => {
    for (const field of defs[`${step.kind}Step`]?.required ?? []) {
      cases.push(stepWithout(`${step.id} without ${field}`, step.id, field))
    }
  })
  for (const field of (schemas.plan as { required: string[] }).required) {
    cases.push(derive(`a plan without ${field}`, (plan) => Reflect.deleteProperty(plan, field)))
  }
  return cases
}

const enumCases = (): Case[] => [
  stepWith('access wirte', 'refund', { access: 'wirte' }),
  stepWith('access WRITE', 'refund', { access: 'WRITE' }),
  stepWith('access read', 'refund', { access: 'read' }),
  planWith('risk unknown', 'risk', 'huge'),
  planWith('risk high', 'risk', 'high'),
  stepWith('kind unknown', 'order', { kind: 'tol' }),
  planWith('onFailed unknown', 'onFailed', { action: 'wat' }),
  stepWith('otherwise unknown', 'unlessType', { otherwise: { action: 'wat' } }),
  stepWith('idempotency scope', 'refund', { idempotency: { scope: 'wat' } }),
  stepWith('data class', 'refundIssued', { dataClasses: ['wat'] }),
]

const shapeCases = (): Case[] => [
  stepWith('an unknown key on a step', 'order', { wat: 1 }),
  planWith('an unknown key on the plan', 'wat', 1),
  derive('a case variant of a field', (plan) => {
    const step = stepOf(plan, 'refund')
    Reflect.set(step, 'Access', step.access)
    Reflect.deleteProperty(step, 'access')
  }),
  stepWith('a tool field on a code step', 'verdict', { tool: 'x' }),
  stepWith('access wirte in a fallback', 'manualRefund', { access: 'wirte' }),
  stepWith('access wirte in a sub-agent', 'history', { access: 'wirte' }),
  stepWith('a field beyond a fallback', 'manualRefund', { wat: 1 }),
  stepWith('a field beyond a sub-agent step', 'verdict', { wat: 1 }),
  stepWith('a repeated read', 'order', { reads: ['a', 'a'] }),
  stepWith('an id with a dash', 'order', { id: 'look-up' }),
  stepWith('an id too long', 'order', { id: 'a'.repeat(65) }),
  planWith('a bad version', 'version', 'v1'),
  planWith('a bad agent name', 'agent', 'Refund Agent'),
  planWith('no steps', 'steps', []),
]

const untilCase = (until: string): Case =>
  derive(`until ${until}`, (plan) => {
    const step = stepOf(plan, 'wait')
    Reflect.deleteProperty(step, 'for')
    Reflect.set(step, 'until', until)
  })

const dateCases = (): Case[] =>
  [
    '2026-11-04T10:00:00Z',
    '2026-11-04t10:00:00z',
    '2026-11-04 10:00:00Z',
    '2026-12-31T23:59:60Z',
    '2026-12-31T22:59:60-01:00',
    '2026-12-31T23:58:60Z',
    '2026-11-04T10:00:00+0100',
    '2026-11-04T10:00:00',
    '2026-13-04T10:00:00Z',
    '2026-02-29T10:00:00Z',
    '2024-02-29T10:00:00Z',
    '2026-11-04T24:00:00Z',
    '2026-11-04T10:00:00+24:00',
    '2026-11-04\t10:00:00Z',
    'next tuesday',
  ].map(untilCase)

const compiledCases = (): Case[] =>
  filesUnder(compiled).map((path) => ({
    name: `compiled ${relative(compiled, path)}`,
    file: readFileSync(path, 'utf8'),
  }))

/** What checkPlan says of a file's text: a text that is not JSON is refused before it gets that far. */
const typescriptAccepts = (file: string): boolean => {
  let value: unknown
  try {
    value = JSON.parse(file)
  } catch {
    return false
  }
  return checkPlan(value).ok
}

const goVerdicts = (cases: Case[]): Promise<string[]> =>
  new Promise((resolve, reject) => {
    const child = execFile(
      'go',
      ['run', './internal/plan/testdata/verdicts'],
      { cwd: join(root, 'runtime'), maxBuffer: maxOutput },
      (error, stdout, stderr) => {
        if (error) {
          reject(new Error(`the Go check did not run: ${stderr}`))
          return
        }
        resolve(JSON.parse(stdout) as string[])
      },
    )
    child.stdin?.end(JSON.stringify(cases.map((one) => one.file)))
  })

void test('TestTheGoCheckAgreesWithCheckPlanOnEveryContractExample', async () => {
  const walked = filesUnder(examples)
  assert.ok(walked.length > 0, 'the walk of packages/contract/examples found no file')
  const cases = [
    ...walked.map(fileCase),
    ...requiredCases(),
    ...enumCases(),
    ...shapeCases(),
    ...dateCases(),
    ...compiledCases(),
  ]
  const verdicts = await goVerdicts(cases)
  assert.equal(verdicts.length, cases.length)
  const accepted = cases.map((one) => typescriptAccepts(one.file))
  cases.forEach((one, i) => {
    const sentence = verdicts[i] ?? ''
    assert.equal(sentence === '', accepted[i], `${one.name}: the Go check says "${sentence}"`)
  })
  assert.ok(
    accepted.includes(true) && accepted.includes(false),
    'the cases must hold both verdicts',
  )
})

void test('D-01M78Y6K9CX2V4QVTT97GCCJ4S: both checks refuse month 13 and hour 24 and accept a space', async () => {
  const want: [string, boolean][] = [
    ['2026-13-04T10:00:00Z', false],
    ['2026-11-04T24:00:00Z', false],
    ['2026-02-29T10:00:00Z', false],
    ['2026-11-04 10:00:00Z', true],
    ['2026-11-04T10:00:00Z', true],
  ]
  const cases = want.map(([until]) => untilCase(until))
  const verdicts = await goVerdicts(cases)
  want.forEach(([until, accepted], i) => {
    assert.equal(typescriptAccepts(cases[i]?.file ?? ''), accepted, `checkPlan on ${until}`)
    assert.equal(verdicts[i] === '', accepted, `the Go check on ${until}: "${verdicts[i] ?? ''}"`)
  })
})
