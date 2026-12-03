// @obligation AC-37
// The trackers of the settings change: the progress section and the decisions entry.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const CHANGE = '01M8XBJFBS8NPNA5KTGJJFGTRJ'

/** The text of the section whose heading names this change. */
function section(file: string, marker: string): string {
  const parts = read(file).split(marker)
  const found = parts.find((one) => (one.split('\n')[0] ?? '').includes(CHANGE))
  assert.ok(found !== undefined, `no section for this change in ${file}`)
  return found
}
const progress = (): string => section('docs/progress.md', '\n### ')

void test('AC-37 progress marks Egret 6.1 items 1 and 2 built', () => {
  const text = progress()
  assert.match(
    text,
    /Egret 6\.1 item 1\)?:\*\* Built|settings declarations \(Egret 6\.1 item 1\):\*\* Built/i,
  )
  assert.match(text, /config version document \(Egret 6\.1 item 2\):\*\* Built/i)
})

void test('AC-37 progress unblocks Egret 6.1 for the settings page and the fit check only', () => {
  const text = progress()
  assert.match(text, /Unblocked for the settings page and the fit check only/)
  assert.match(text, /Delivery waits/)
})

void test('AC-37 progress names the config version road follow-up with its criteria', () => {
  const text = progress()
  assert.match(text, /the config version road/i)
  assert.match(text, /at or below the last applied one, per agent and environment, is refused/)
  assert.match(text, /answered "already applied"/)
  assert.match(text, /signed by the owner role/)
  assert.match(text, /new runs only/)
  assert.match(text, /Go copy of the settings table, with a parity test/)
})

void test('AC-37 progress lists the nine waiting rows, the Go Names() work and the restored gate', () => {
  const text = progress()
  for (const name of [
    'step.model',
    'schedule.when',
    'schedule.label',
    'alert.route',
    'approval.remind_after',
    'approval.escalate_after',
    'approval.escalate_to',
    'budget.park.most',
    'budget.park.wait',
  ]) {
    assert.ok(text.includes('`' + name + '`'), `progress does not name ${name}`)
  }
  assert.match(text, /Go `Names\(\)`/)
  assert.match(text, /95\.53 percent/)
  assert.match(text, /D-01M8XDASCX0EFGY87RK8CVPQDR/)
})

void test('AC-37 the decisions log holds an accepted entry for this change', () => {
  const text = section('docs/decisions-during-build.md', '\n## ')
  assert.match(text, /^Status: accepted\.$/m)
  assert.match(text, /High Table chief/)
  assert.match(text, /signConfigVersion` returns the DSSE envelope/)
  assert.match(text, /D-01M8XDASCX0EFGY87RK8CVPQDR/)
})

void test('AC-37 the words table names the four new words', () => {
  const text = read('docs/design/ai-first.md')
  for (const word of ['Setting declaration', 'Change class', 'Code settings', 'Config version']) {
    assert.ok(text.includes(`| **${word}**`), `no word ${word}`)
  }
})
