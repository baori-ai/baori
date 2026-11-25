import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { checkVerified } from '@baori/contract'

import { packed, repository, run } from './connectors/outside-repo.js'

const read = (path: string): string => readFileSync(join(repository, path), 'utf8')

interface Workflow {
  readonly on: Record<string, { paths?: string[] }>
  readonly permissions: Record<string, string>
  readonly jobs: Record<string, { steps: { run?: string; env?: unknown; with?: unknown }[] }>
}

void test('AC-10: the listing workflow runs on pull_request only, with read-only permissions and no secret', () => {
  const text = read('.github/workflows/verified-packages.yml')
  const workflow = parse(text) as Workflow
  assert.deepEqual(Object.keys(workflow.on), ['pull_request'])
  assert.doesNotMatch(text, /pull_request_target|secrets\.|GITHUB_TOKEN|id-token/u)
  assert.deepEqual(workflow.permissions, { contents: 'read' })
  const paths = workflow.on.pull_request?.paths ?? []
  assert.ok(paths.includes('verified-packages.json'))
  assert.ok(paths.includes('packages/connector-*/**'))
  const steps = Object.values(workflow.jobs).flatMap(({ steps: each }) => each)
  assert.ok(steps.some((step) => step.run === 'npm run listing:check'))
  assert.ok(steps.some((step) => step.run?.includes('--ignore-scripts') === true))
})

void test('AC-63: no step of the listing workflow is given an environment, so no smoke test key is present', () => {
  const workflow = parse(read('.github/workflows/verified-packages.yml')) as Workflow
  const steps = Object.values(workflow.jobs).flatMap(({ steps: each }) => each)
  assert.ok(steps.every((step) => step.env === undefined))
  assert.doesNotMatch(read('.github/workflows/verified-packages.yml'), /_KEY|_TOKEN|SMOKE/u)
})

void test('AC-12: every connector package of this repository is listed with source this repository and listing:check passes', () => {
  const listed = checkVerified(JSON.parse(read('verified-packages.json')))
  assert.ok(listed.ok)
  const folders = readdirSync(join(repository, 'packages')).filter((name) =>
    name.startsWith('connector-'),
  )
  const ours = listed.value.packages.filter(({ source }) => source.kind === 'repository')
  assert.deepEqual(
    ours.map(({ name }) => name),
    folders.map((name) => `@baori/${name}`),
  )
  const checked = run('node', [join(repository, 'scripts/listing.mjs'), 'check'], repository)
  assert.equal(checked.status, 0, checked.text)
})

void test('AC-13: the packed baori has no private flag, a fixed version and the baori/connector export, and connector packages are public with provenance', () => {
  const scratch = mkdtempSync(join(tmpdir(), 'baori-pack-'))
  try {
    const tarball = packed(join(repository, 'packages/baori'), scratch)
    const text = execFileSync('tar', ['-xzOf', tarball, 'package/package.json'], {
      encoding: 'utf8',
    })
    const manifest = JSON.parse(text) as Record<string, unknown>
    assert.equal(manifest.private, undefined)
    assert.match(String(manifest.version), /^\d+\.\d+\.\d+$/u)
    assert.ok(Object.hasOwn(manifest.exports as object, './connector'))
    const listedFiles = execFileSync('tar', ['-tzf', tarball], { encoding: 'utf8' })
    assert.match(listedFiles, /package\/dist\/connector\/index\.js/u)
  } finally {
    rmSync(scratch, { recursive: true, force: true })
  }
  for (const name of readdirSync(join(repository, 'packages'))) {
    if (!name.startsWith('connector-')) continue
    const manifest = JSON.parse(read(`packages/${name}/package.json`)) as {
      private?: boolean
      publishConfig?: { access?: string; provenance?: boolean }
    }
    assert.equal(manifest.private, undefined, name)
    assert.deepEqual(manifest.publishConfig, { access: 'public', provenance: true }, name)
  }
})
