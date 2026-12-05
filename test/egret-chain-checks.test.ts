import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkNamed, ciJob, ciJobsRunning, jobRuns } from './ci/checks.js'

const root = fileURLToPath(new URL('..', import.meta.url))

/** @obligation AC-60 */
void test('AC-60: a separate Linux job installs runsc and runs the builder Docker proofs in the sandbox', () => {
  const job = ciJob('builder-sandbox')
  assert.equal(job['runs-on'], 'ubuntu-latest')
  const runs = jobRuns(job).join('\n')
  assert.match(runs, /apt-get install -y runsc/)
  assert.match(runs, /runsc install -- --platform=systrap/)
  assert.deepEqual(ciJobsRunning('builder-sandbox'), ['builder-sandbox'])
  const check = checkNamed('builder-sandbox')
  assert.equal(check.env?.BAORI_TEST_BUILDER_RUNTIME, 'runsc')
  assert.equal(check.needs, 'runsc')
  assert.match(check.run, /go test .*-tags dockerproofs .*\.\/internal\/egret\/builder/)
})

const EGRET_CHAIN_GO_PACKAGES = [
  'runtime/internal/egret/chain',
  'runtime/internal/egret/policy',
  'runtime/internal/egret/policyapi',
  'runtime/internal/egret/sources',
  'runtime/internal/egret/builder',
  'runtime/internal/egret/engine',
  'runtime/internal/egret/gate',
  'runtime/internal/dsse',
]

void test('every Go package of the Egret chain is read by jscpd and held to the coverage floor', () => {
  const jscpd = JSON.parse(readFileSync(join(root, '.jscpd.json'), 'utf8')) as {
    path: string[]
    ignore: string[]
  }
  const floor = readFileSync(join(root, 'scripts/go-coverage-floor.mjs'), 'utf8')
  assert.match(floor, /GO_COVERAGE_FLOOR = 95/)
  assert.match(floor, /LEFT_OUT_DIRS = new Set\(\['examples', 'scripts'\]\)/)
  assert.ok(jscpd.path.includes('runtime'), 'jscpd does not read runtime/')
  for (const dir of EGRET_CHAIN_GO_PACKAGES) {
    const sources = readdirSync(join(root, dir)).filter((name) => name.endsWith('.go'))
    assert.ok(sources.length > 0, `${dir} holds no Go source`)
    assert.ok(
      !jscpd.ignore.some((pattern) => dir.startsWith(pattern.replace('/**', ''))),
      `jscpd leaves out ${dir}`,
    )
  }
})
