import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { checkVerified } from '@baori/contract'

import { areasOf, checkNamed, ci, ciJob, ciJobsRunning, ciText, jobRuns } from './ci/checks.js'
import { packed, repository, run } from './connectors/outside-repo.js'

const read = (path: string): string => readFileSync(join(repository, path), 'utf8')

void test('AC-10: the listing job runs on pull requests and pushes to main for changes to the listing, with read-only permissions and no secret', () => {
  const workflow = ci()
  assert.deepEqual(Object.keys(workflow.on).sort(), ['pull_request', 'push'])
  assert.doesNotMatch(ciText(), /pull_request_target|secrets\.|GITHUB_TOKEN|id-token/u)
  assert.deepEqual(workflow.permissions, { contents: 'read' })
  const job = ciJob('listing')
  assert.equal(job.if, "needs.scope.outputs.listing == 'true'")
  for (const file of ['verified-packages.json', 'packages/connector-github/src/index.ts'])
    assert.ok(areasOf([file]).has('listing'), file)
  assert.equal(areasOf(['runtime/go.sum']).has('listing'), true, 'a shared file runs every area')
  assert.equal(areasOf(['docs/a.md']).has('listing'), false)
  assert.equal(checkNamed('listing').run, 'npm run listing:check')
  assert.deepEqual(ciJobsRunning('listing'), ['listing'])
  assert.ok(jobRuns(job).includes('npm ci --ignore-scripts'))
})

void test('AC-63: no step of the listing job is given an environment, so no smoke test key is present', () => {
  const job = ciJob('listing')
  assert.equal(job.env, undefined)
  assert.ok(job.steps.every((step) => step.env === undefined))
  assert.equal(checkNamed('listing').env, undefined)
  assert.deepEqual(Object.keys((parse(ciText()) as { env?: object }).env ?? {}), ['BASE'])
  assert.doesNotMatch(JSON.stringify(job), /_KEY|_TOKEN|SMOKE/u)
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
