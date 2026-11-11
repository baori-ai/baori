import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { durationMs } from '../src/data/duration.js'
import { requireFreshBundle } from './bundle-support.js'
import { tokenValue } from './tokens-support.js'

void test('a duration reads as milliseconds whether it is written in seconds or milliseconds', () => {
  assert.equal(durationMs('2000ms'), 2000)
  assert.equal(durationMs('2s'), 2000)
  assert.equal(durationMs(' .48s '), 480)
  assert.equal(durationMs('1.8s'), 1800)
  assert.equal(durationMs('240'), 240)
  assert.ok(Number.isNaN(durationMs('')))
})

void test('each duration token the built styles hold reads as the milliseconds the source states', () => {
  const assets = requireFreshBundle()
  const built = readdirSync(assets)
    .filter((file) => file.endsWith('.css'))
    .map((file) => readFileSync(join(assets, file), 'utf8'))
    .join('\n')
  const names = ['idle', 'slow', 'breath', 'settle', 'land', 'ripple', 'level', 'pour']
  for (const name of [...names, 'wait-breathe', 'wait-close']) {
    const token = `--duration-${name}`
    const written = new RegExp(`${token}:\\s*([^;}]+)`).exec(built)?.[1]
    assert.ok(written !== undefined, `${token} is not in the built styles`)
    assert.equal(durationMs(written), Number.parseFloat(tokenValue(token)), token)
  }
})
