import assert from 'node:assert/strict'
import { test } from 'node:test'

import { gateCommand } from '../src/cli/gate/gate-command.js'
import { gateFlagsOf } from '../src/cli/gate/gate-flags.js'
import { BuildError } from '../src/errors/BuildError.js'
import type { GateResult } from '../src/seams/release.js'
import { keep } from './cli-support.js'
import { passing } from './release/release-support.js'

const failing: GateResult = { ...passing, case_tests: { passed: 1, failed: 2 } }

const ciEnvironments: Record<string, Record<string, string>> = {
  github: { GITHUB_ACTIONS: 'true', CI: 'true' },
  gitlab: { GITLAB_CI: 'true', CI: 'true' },
}

/** Runs baori gate in a CI environment over a gate seam; gives the exit code and what reached stdout. */
async function gateIn(provider: string, gate: () => Promise<GateResult>) {
  const saved = { ...process.env }
  Object.assign(process.env, ciEnvironments[provider])
  try {
    const io = keep('/nowhere')
    const code = await gateCommand(gateFlagsOf([]), io, { release: { gate } })
    return { code, lines: io.lines }
  } finally {
    process.env = saved
  }
}

// @obligation AC-35
void test('EF-19 AC-35: in GitHub and GitLab CI, baori gate prints exactly one JSON line, exit 0 on pass and 1 on fail', async () => {
  for (const provider of ['github', 'gitlab']) {
    const passed = await gateIn(provider, () => Promise.resolve(passing))
    assert.equal(passed.code, 0)
    assert.equal(passed.lines.length, 1)
    assert.deepEqual(JSON.parse(passed.lines[0] ?? ''), { ok: true, checks: passing })
    const failed = await gateIn(provider, () => Promise.resolve(failing))
    assert.equal(failed.code, 1)
    assert.equal(failed.lines.length, 1)
    const line = JSON.parse(failed.lines[0] ?? '') as Record<string, unknown>
    assert.deepEqual([line.ok, line.code, line.checks], [false, 'release-gate-failed', failing])
    assert.match(String(line.message), /2 case tests/u)
  }
})

// @obligation AC-35
void test('EF-19 AC-35: a gate that cannot run is one JSON line with its code and exit 1, and gate takes no flags', async () => {
  const broken = new BuildError('release-input-broken', 'The case file cannot be read.')
  const refused = await gateIn('github', () => Promise.reject(broken))
  assert.equal(refused.code, 1)
  assert.deepEqual(JSON.parse(refused.lines[0] ?? ''), {
    ok: false,
    code: 'release-input-broken',
    message: 'The case file cannot be read.',
  })
  const crashed = await gateIn('gitlab', () => Promise.reject(new Error('guard died')))
  assert.deepEqual(JSON.parse(crashed.lines[0] ?? ''), {
    ok: false,
    code: 'release-gate-failed',
    message: 'guard died',
  })
  assert.throws(() => gateFlagsOf(['--fast']), /baori gate/u)
})
