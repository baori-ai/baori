import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import { bin, repo } from './cli-harness.js'

/** Paqad 1.134.0's own samples of a live hud snapshot and its heartbeat, as the band slice pinned them. */
const fixtures = join(repo, 'packages/baori/test/__fixtures__/paqad')
const sample = (name: string): Record<string, unknown> =>
  JSON.parse(readFileSync(join(fixtures, name), 'utf8')) as Record<string, unknown>

const hour = 3_600_000

function put(root: string, path: string, content: string): void {
  mkdirSync(dirname(join(root, path)), { recursive: true })
  writeFileSync(join(root, path), content)
}

/**
 * A temp project on branch main with one live Paqad session for its change: the hud written now, its heartbeat
 * written now, paused on a usage stop that resets two hours from now.
 */
function liveProject(now: Date): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-paqad-e2e-'))
  put(root, '.git/HEAD', 'ref: refs/heads/main\n')
  const hud = sample('hud-snapshot.pass.json')
  const stop = hud.usage_stop as Record<string, unknown>
  const snapshot = {
    ...hud,
    session_id: 'ses-e2e',
    generated_at: now.toISOString(),
    usage_stop: { ...stop, resets_at: new Date(now.getTime() + 2 * hour).toISOString() },
  }
  const beat = {
    ...sample('heartbeat.pass.json'),
    session_id: 'ses-e2e',
    written_at: now.toISOString(),
  }
  put(root, '.paqad/session/hud/ses-e2e.json', JSON.stringify(snapshot))
  put(root, '.paqad/session/hud/ses-e2e.live', JSON.stringify(beat))
  return root
}

/** The clock time two hours from now as the band shows it in UTC: HH:MM, with the day when it is tomorrow. */
function resumeClock(now: Date): RegExp {
  const at = new Date(now.getTime() + 2 * hour)
  const time = at.toISOString().slice(11, 16)
  return at.getUTCDate() === now.getUTCDate()
    ? new RegExp(`^Paused, resumes at ${time}$`, 'u')
    : new RegExp(`^Paused, resumes at \\d{1,2} \\w{3} ${time}$`, 'u')
}

// @obligation AC-45
void test('baori band reads a live Paqad 1.134.0 hud in a project and prints its estimate and Paused lines', () => {
  const now = new Date()
  const root = liveProject(now)
  try {
    const band = spawnSync(process.execPath, [bin, 'band'], {
      cwd: root,
      encoding: 'utf8',
      env: { ...process.env, NODE_OPTIONS: '', TZ: 'UTC' },
    })
    assert.equal(band.status, 0, band.stderr)
    const lines = band.stdout.split('\n')
    assert.ok(
      lines.some((line) => resumeClock(now).test(line)),
      band.stdout,
    )
    assert.ok(lines.includes('Estimate 1 h 10 min to 4 h 5 min'), band.stdout)
    assert.doesNotMatch(band.stdout, /Paqad status unknown|resume time not known/u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
