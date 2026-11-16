import { test } from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { schemas } from '../src/index.js'

type Shape = Record<string, unknown>

const contract = join(dirname(fileURLToPath(import.meta.url)), '..')
const promiseFields = ['job', 'success', 'never', 'riskDrivers'] as const
const ownerFields = ['team', 'person'] as const

const bare = (node: unknown): unknown => {
  if (Array.isArray(node)) return node.map(bare)
  if (node === null || typeof node !== 'object') return node
  const kept = Object.entries(node).filter(([key]) => key !== 'description')
  return Object.fromEntries(kept.map(([key, value]) => [key, bare(value)]))
}

const at = (shape: unknown, ...path: string[]): unknown =>
  bare(path.reduce<unknown>((node, key) => (node as Shape | undefined)?.[key], shape))

const promiseDrift = (agent: unknown, plan: unknown): string[] => {
  const planPromise = (plan as { $defs: Shape }).$defs.manifest
  const fields = promiseFields.filter(
    (field) =>
      JSON.stringify(at(agent, 'properties', field)) !==
      JSON.stringify(at(planPromise, 'properties', field)),
  )
  const owners = ownerFields.filter(
    (field) =>
      JSON.stringify(at(agent, 'properties', 'owner', 'properties', field)) !==
      JSON.stringify(at(planPromise, 'properties', 'owner', 'properties', field)),
  )
  return [...fields, ...owners.map((field) => `owner.${field}`)]
}

interface Fields {
  properties: Record<string, Shape>
}

const agentCopy = (): Fields => structuredClone(schemas.agent) as unknown as Fields
const ownerCopy = (plan: { $defs: Record<string, Fields> }): Fields =>
  plan.$defs.manifest?.properties.owner as unknown as Fields

void test('AC-4: agent.json and plan.json describe the promise fields with equal shapes', () => {
  assert.deepEqual(promiseDrift(schemas.agent, schemas.plan), [])
})

void test('AC-4: changing a promise field in either schema makes the drift show', () => {
  const agent = agentCopy()
  agent.properties.success = { type: 'string' }
  assert.deepEqual(promiseDrift(agent, schemas.plan), ['success'])
  const plan = structuredClone(schemas.plan) as { $defs: Record<string, Fields> }
  ownerCopy(plan).properties.person = { type: 'number' }
  assert.deepEqual(promiseDrift(schemas.agent, plan), ['owner.person'])
})

void test('AC-4: owner.alerts is in agent.json only', () => {
  assert.notEqual(at(schemas.agent, 'properties', 'owner', 'properties', 'alerts'), undefined)
  assert.equal(
    at(schemas.plan, '$defs', 'manifest', 'properties', 'owner', 'properties', 'alerts'),
    undefined,
  )
})

void test('AC-3 AC-15: types.ts equals the format:false generator output and carries PlanManifest on Plan', () => {
  const work = mkdtempSync(join(contract, '.generated-'))
  try {
    for (const folder of ['scripts', 'schema']) {
      cpSync(join(contract, folder), join(work, folder), { recursive: true })
    }
    mkdirSync(join(work, 'src'))
    const tsx = join(contract, '..', '..', 'node_modules', '.bin', 'tsx')
    const run = spawnSync(tsx, [join(work, 'scripts', 'generate-types.ts')], { encoding: 'utf8' })
    assert.equal(run.status, 0, run.stderr)
    const committed = readFileSync(join(contract, 'src', 'types.ts'), 'utf8')
    assert.equal(readFileSync(join(work, 'src', 'types.ts'), 'utf8'), committed)
    assert.match(committed, /export interface PlanManifest \{\n[^}]*job: string/)
    const plan = /export interface Plan \{[\s\S]*?\n\}/.exec(committed)?.[0] ?? ''
    assert.match(plan, /\n {2}manifest\?: PlanManifest\n/)
    assert.match(plan, /metadata\?: \{\n\s+\[k: string\]: unknown\n\s+\}\n\}$/)
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
})
