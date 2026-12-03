import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Tracker conditions of change 01M8PZ3BGC43F2XEMK2R9G2X7E. They check what is
// present, and compare the decisions log with its own history, so they hold
// after a merge.

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')

const CHANGE = '01M8PZ3BGC43F2XEMK2R9G2X7E'
const LOG = 'docs/decisions-during-build.md'
/** The long dash character, written as a code so this file holds none. */
const EM_DASH = new RegExp(String.fromCharCode(0x2014), 'u')

/** The row of a progress table that starts with a key, padded to its column. */
function row(text: string, key: string): string {
  const found = text.split('\n').find((line) => new RegExp(`^\\| ${key} +\\|`, 'u').test(line))
  assert.ok(found !== undefined, `progress.md has no row ${key}`)
  return found
}

/** The log as last committed, the record every earlier entry is compared with. */
function committedLog(): string {
  return execFileSync('git', ['show', `HEAD:${LOG}`], {
    cwd: repo,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })
}

// @obligation AC-44
void test('trackers and appended decisions record this change', () => {
  const progress = read('docs/progress.md')
  assert.match(
    progress,
    new RegExp(`^\\*\\*Last updated:\\*\\* .*30 November 2026 \\(change ${CHANGE}`, 'mu'),
  )
  for (const key of ['8\\.8', '8\\.9'])
    assert.match(row(progress, key), /Built \(30 November 2026/u)
  assert.match(row(progress, 'I12'), /estimate and resume time/u)
  assert.match(row(progress, 'I12'), /1\.134\.0/u)
  assert.match(row(progress, 'L3'), /Five example agents to copy/u)
  assert.match(row(progress, 'S1'), /not proven/u)
  assert.match(progress, /\*\*Egret re-pin \(done/u)
  assert.doesNotMatch(progress, /Still open:\*\* Egret must re-pin/u)
  assert.ok(progress.includes(`(change ${CHANGE})`))

  const log = read(LOG)
  const heading = log
    .split('\n')
    .find((line) => line.startsWith('## 2026-11-30:') && line.includes(CHANGE))
  assert.ok(heading !== undefined, 'the decisions log has no entry for this change')
  const from = log.indexOf(`${heading}\n`)
  const stop = log.indexOf('\n## ', from + 1)
  const entry = log.slice(from, stop < 0 ? undefined : stop)
  assert.match(entry, /supersedes the `\.baori\/paqad\/` read path of AF-D123/u)
  assert.match(entry, /supersedes the line "Egret must re-pin/u)
  assert.match(entry, /contract-v1\.0\.0-rc\.2/u)
  assert.match(entry, /4d6c1f02/u)
  assert.match(entry, /D-01M8Q0M3TBG3VG0V2VA9DM66N2/u)
  assert.match(entry, /heartbeat age only/u)
  assert.doesNotMatch(entry, EM_DASH)

  const earlier = committedLog()
  const kept = earlier.includes(heading)
    ? earlier.slice(0, earlier.indexOf(`${heading}\n`))
    : earlier
  assert.equal(log.slice(0, kept.length), kept, 'an earlier entry of the decisions log changed')
})
