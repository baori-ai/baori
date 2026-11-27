import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { EnvironmentsDoc } from '@baori/contract'

import { environmentsPath, loadEnvironments } from '../src/environments/load.js'
import { environmentNameOf, EnvironmentsRefusal } from '../src/environments/names.js'
import { checkReleaseEnvironment } from '../src/environments/release.js'
import {
  environmentsFile,
  resolveBranch,
  resolveBranches,
  resolveRef,
} from '../src/environments/resolve.js'
import { BuildError } from '../src/errors/BuildError.js'

/** A project folder in the OS temp folder with no .egret/ folder, and an environments file when given. */
function project(file?: unknown): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-environments-'))
  if (file !== undefined) {
    mkdirSync(join(root, '.baori/config'), { recursive: true })
    const text = typeof file === 'string' ? file : JSON.stringify(file)
    writeFileSync(join(root, environmentsPath), text)
  }
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const file = (routes: unknown[], more: Record<string, unknown> = {}): Record<string, unknown> => ({
  schema_version: '1.0.0',
  doc_type: 'baori.environments',
  environments: {
    staging: { rules: 'test', limits: { max_runs_per_day: 200 } },
    production: { rules: 'production' },
    ...more,
  },
  routes,
})

const featureRoutes = [
  { branch: 'main', to: 'staging' },
  { branch: 'feature/*', to: 'feature-{match}', expires_after_days: 14 },
  { branch: 'feature-*', to: 'feature-{match}' },
  { tag: 'v*', to: 'production' },
]

const refusedWith = async (run: () => Promise<unknown>, code: string): Promise<void> => {
  await assert.rejects(run, (error: unknown) => {
    assert.ok(error instanceof EnvironmentsRefusal, String(error))
    assert.equal(error.code, code)
    assert.ok(error.next_step.length > 0)
    return true
  })
}

// @obligation PI-05
// @obligation AC-24
void test('AC-24: feature/Invoice_Bot resolves to feature-invoice-bot, and feature-invoice-bot after it is refused, the first untouched', async () => {
  const scratch = project(file(featureRoutes))
  try {
    assert.equal(existsSync(join(scratch.root, '.egret')), false)
    const doc = await loadEnvironments(scratch.root, 'staging')
    const results = resolveBranches(doc, ['feature/Invoice_Bot', 'feature-invoice-bot'])
    const first = results.get('feature/Invoice_Bot')
    assert.deepEqual(first, {
      name: 'feature-invoice-bot',
      from: 'branch',
      environment: { rules: 'test' },
      expires_after_days: 14,
    })
    const second = results.get('feature-invoice-bot')
    assert.ok(second !== undefined && 'code' in second)
    assert.equal(second.code, 'environment_name_clash')
    assert.match(second.next_step, /feature\/Invoice_Bot already has/u)
    assert.deepEqual(
      resolveBranches(doc, ['feature/Invoice_Bot']).get('feature/Invoice_Bot'),
      first,
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-24
void test('AC-24: names are lower case, runs of other characters become one hyphen, cut at 63', () => {
  assert.equal(environmentNameOf('feature/Invoice_Bot'), 'feature-invoice-bot')
  assert.equal(environmentNameOf('--A__b//C.d--'), 'a-b-c-d')
  const long = environmentNameOf(`${'a'.repeat(62)}_b`)
  assert.equal(long.length, 62)
  assert.equal(environmentNameOf('x'.repeat(80)).length, 63)
  const doc = file(featureRoutes) as unknown as EnvironmentsDoc
  assert.equal(resolveRef(doc, 'branch', 'main').name, 'staging')
  assert.equal(resolveRef(doc, 'tag', 'v1.2.0').name, 'production')
  assert.equal(resolveRef(doc, 'branch', 'main').environment.limits?.max_runs_per_day, 200)
  assert.deepEqual(resolveBranch(doc, 'hotfix/x'), {
    code: 'environment_no_route',
    next_step: 'Add a route for it under routes in .baori/config/environments.json.',
  })
  const bare = file([{ branch: '*', to: '{match}' }]) as unknown as EnvironmentsDoc
  assert.equal((resolveBranch(bare, '__') as { code: string }).code, 'environment_name_invalid')
  assert.throws(() => resolveRef(doc, 'tag', 'main'), EnvironmentsRefusal)
  const routeless = { ...doc, routes: [] }
  assert.equal((resolveBranch(routeless, 'main') as { code: string }).code, 'environment_no_route')
  const twice = resolveBranches(doc, ['main', 'main']).get('main')
  assert.equal(twice && 'name' in twice ? twice.name : undefined, 'staging')
})

// @obligation AC-25
void test('AC-25: a branch route to production, prod or live is refused with environment_name_reserved', async () => {
  for (const to of ['production', 'prod', 'live']) {
    const scratch = project(file([{ branch: 'main', to }]))
    try {
      await refusedWith(
        () => loadEnvironments(scratch.root, 'staging'),
        'environment_name_reserved',
      )
    } finally {
      scratch.drop()
    }
  }
  const prodRules = project(
    file([{ branch: 'main', to: 'shop' }], { shop: { rules: 'production' } }),
  )
  try {
    await refusedWith(() => loadEnvironments(prodRules.root, 'x'), 'environment_name_reserved')
  } finally {
    prodRules.drop()
  }
  const doc = file([{ branch: '*', to: '{match}' }]) as unknown as EnvironmentsDoc
  for (const branch of ['prod', 'Live', 'production'])
    assert.equal((resolveBranch(doc, branch) as { code: string }).code, 'environment_name_reserved')
})

void test('AC-25: unknown keys, a route to an unlisted name and broken JSON are refused with stable codes', async () => {
  const cases: [unknown, string][] = [
    [{ ...file([]), colour: 'blue' }, 'environments_invalid'],
    [file([{ branch: 'main', to: 'qa' }]), 'environment_unknown'],
    ['{ not json', 'environments_invalid'],
  ]
  for (const [body, code] of cases) {
    const scratch = project(body)
    try {
      await refusedWith(() => loadEnvironments(scratch.root, 'staging'), code)
    } finally {
      scratch.drop()
    }
  }
})

void test('AC-25: an environments file that cannot be read is refused with environments_unreadable', async () => {
  const scratch = project()
  try {
    mkdirSync(join(scratch.root, environmentsPath), { recursive: true })
    await refusedWith(() => loadEnvironments(scratch.root, 'staging'), 'environments_unreadable')
  } finally {
    scratch.drop()
  }
})

void test('AC-24: an absent file is one environment named for the current target, with no .egret folder', async () => {
  const scratch = project()
  try {
    const seam = environmentsFile('staging')
    const doc = await seam.load(scratch.root)
    assert.deepEqual(doc.environments, { staging: { rules: 'test' } })
    assert.deepEqual(seam.resolve(doc, 'any/branch'), {
      name: 'staging',
      from: 'default',
      environment: { rules: 'test' },
    })
    const production = await loadEnvironments(scratch.root, 'production')
    assert.deepEqual(production.environments, { production: { rules: 'production' } })
  } finally {
    scratch.drop()
  }
})

// @obligation AC-27
void test('AC-27: a test key to production, prod, live or an environment with production rules is refused', async () => {
  const bare = project()
  const listed = project(file(featureRoutes, { shop: { rules: 'production' } }))
  try {
    for (const environment of ['production', 'prod', 'live'])
      await assert.rejects(
        checkReleaseEnvironment(bare.root, { environment, sign: 'test' }),
        (error: unknown) => error instanceof BuildError && error.code === 'signer-strict-test-key',
      )
    await assert.rejects(
      checkReleaseEnvironment(listed.root, { environment: 'shop', sign: 'test' }),
      (error: unknown) => error instanceof BuildError && error.code === 'signer-strict-test-key',
    )
    await checkReleaseEnvironment(listed.root, { environment: 'shop', sign: 'strict' })
    await checkReleaseEnvironment(listed.root, { environment: 'feature-x', sign: 'test' })
    await checkReleaseEnvironment(bare.root, { environment: 'qa', sign: 'test' })
    await assert.rejects(
      checkReleaseEnvironment(listed.root, { environment: 'qa', sign: 'test' }),
      (error: unknown) => error instanceof BuildError && error.code === 'bad-flag',
    )
  } finally {
    bare.drop()
    listed.drop()
  }
})

// @obligation AC-24
void test('AC-24: a file with no routes loads, and every branch then has no route', async () => {
  const bare = file([])
  delete bare.routes
  const scratch = project(bare)
  try {
    const doc = await loadEnvironments(scratch.root, 'staging')
    const results = resolveBranches(doc, ['main', 'feature/x'])
    for (const branch of ['main', 'feature/x'])
      assert.equal((results.get(branch) as { code: string }).code, 'environment_no_route')
    await assert.rejects(
      checkReleaseEnvironment(scratch.root, { environment: 'qa', sign: 'test' }),
      BuildError,
    )
  } finally {
    scratch.drop()
  }
})
