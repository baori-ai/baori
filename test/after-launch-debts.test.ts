import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { DEBT_DIR, debts } from './tech-debt/overview.js'

const requirements = readFileSync(join(DEBT_DIR, '..', '..', 'requirements.md'), 'utf8')

interface Left {
  readonly what: string
  readonly id: string
  readonly title: RegExp
  /** How docs/requirements.md promised it for launch before, or would. */
  readonly promise: RegExp
}

const left: readonly Left[] = [
  {
    what: 'resuming a failed run',
    id: 'TD-01MB4TND5DDMC2RESB7JJP7ZAB',
    title: /failed run cannot be resumed/u,
    promise: /after a fix the run resumes|runs as timelines, retry from the failed step/u,
  },
  {
    what: 'the paste page',
    id: 'TD-01MB4TNECZX1QF0V3TCGMFCA3H',
    title: /paste page has no door/u,
    promise: /paste page (?:opens|is served|takes)/u,
  },
  {
    what: 'a git hook',
    id: 'TD-01MB4TNFJGFVV9BS8T2K483M65',
    title: /No git hook/u,
    promise: /kept out of git and frozen as a test/u,
  },
  {
    what: 'seeing the change before confirming',
    id: 'TD-01MB4TNGQH7JYA6AYFK2CW6XRE',
    title: /confirm a wider policy without opening/u,
    promise: /(?:must|has to) open the change/u,
  },
  {
    what: 'a shell in the image',
    id: 'TD-01MB4TNHX1TE1NYNVZD7TV963C',
    title: /image holds a shell/u,
    promise: /read-only, no shell/u,
  },
]

for (const { what, id, title, promise } of left) {
  void test(`AC-157: ${what} has an open debt entry with its reason, and the requirements say it comes after launch`, () => {
    const debt = debts().find((one) => one.id === id)
    assert.ok(debt, `${id} has no entry`)
    assert.equal(debt.status, 'open')
    assert.match(debt.title, title)
    const text = readFileSync(join(DEBT_DIR, debt.file), 'utf8')
    assert.match(text, /^## Why after launch\n\n\S.{80}/mu)
    assert.match(text, /^## What would close it\n\n\S/mu)

    const lines = requirements.split('\n').filter((line) => line.includes(id))
    assert.ok(lines.length > 0, `docs/requirements.md does not name ${id}`)
    for (const line of lines)
      assert.match(line, /after launch|after it|not taken up again at launch/u)
    assert.doesNotMatch(requirements, promise)
  })
}

void test('AC-157: the full page offer is closed, and its evidence names tests that exist', () => {
  const debt = debts().find((one) => one.id === 'TD-01MB4TNK3QWWEWTXPWWJDDJVYB')
  assert.ok(debt)
  assert.equal(debt.status, 'closed')
  const named = [...debt.closedReason.matchAll(/(AC-\d+) in (packages\/\S+\.test\.ts)/gu)]
  assert.equal(named.length, 3)
  for (const [, criterion = '', path = ''] of named)
    assert.match(
      readFileSync(join(DEBT_DIR, '..', '..', '..', path), 'utf8'),
      new RegExp(`'${criterion}\\b`, 'u'),
    )
})
