import assert from 'node:assert/strict'
import { test } from 'node:test'

import { estimateTryCost, withTryEstimate } from '../src/usage/try-cost.js'

const prices = { input: 3, output: 15 }

// @obligation AC-59
void test('AC-59 PI-12: a fix-it try shows its cost estimate, labelled estimate, before it runs', async () => {
  const seen: string[] = []
  const answer = await withTryEstimate(
    { contextChars: 40_000, pricePerMillion: prices },
    (line) => seen.push(`said: ${line}`),
    () => {
      seen.push('ran')
      return Promise.resolve('fixed')
    },
  )
  assert.equal(answer, 'fixed')
  assert.equal(seen.length, 2)
  assert.match(seen[0] ?? '', /^said: Estimate for this try: about \$/u)
  assert.match(seen[0] ?? '', /This is an estimate, not a bill\.$/u)
  assert.equal(seen[1], 'ran')
})

// @obligation AC-59
void test('AC-59 PI-12: with no earlier tries the estimate comes from the context size, half to double', () => {
  const estimate = estimateTryCost({ contextChars: 40_000, pricePerMillion: prices })
  assert.equal(estimate.label, 'estimate')
  assert.equal(estimate.basis, 'context_size')
  assert.ok(Math.abs(estimate.usd - 0.18) < 1e-9)
  assert.ok(Math.abs(estimate.low - 0.09) < 1e-9)
  assert.ok(Math.abs(estimate.high - 0.36) < 1e-9)
  assert.match(estimate.sentence, /between \$0\.09 and \$0\.36, from the size of what it reads/u)
})

// @obligation AC-59
void test('AC-59 PI-12: earlier tries give the middle value and their range, from the last ten only', () => {
  const pastTries = [9, 0.1, 0.4, 0.2, 0.3, 0.5, 0.6, 0.7, 0.8, 0.9, 1, Number.NaN]
  const estimate = estimateTryCost({ contextChars: 1, pricePerMillion: prices, pastTries })
  assert.equal(estimate.basis, 'past_tries')
  assert.equal(estimate.low, 0.1)
  assert.equal(estimate.high, 1)
  assert.ok(Math.abs(estimate.usd - 0.55) < 1e-9)
  assert.match(estimate.sentence, /from the last 10 tries/u)
})

// @obligation AC-59
void test('AC-59 PI-12: a bad price refuses with the next step and the try never runs', async () => {
  let ran = false
  await assert.rejects(
    withTryEstimate(
      { contextChars: 10, pricePerMillion: { input: -1, output: 1 } },
      () => undefined,
      () => {
        ran = true
        return Promise.resolve()
      },
    ),
    /Pass the prices of the model the try runs on\./u,
  )
  assert.equal(ran, false)
})

// @obligation AC-59
void test('AC-59 PI-12: an even number of earlier tries gives the mean of the two middle ones', () => {
  const estimate = estimateTryCost({
    contextChars: 1,
    pricePerMillion: prices,
    pastTries: [0.4, 0.1, 0.3, 0.2],
  })
  assert.ok(Math.abs(estimate.usd - 0.25) < 1e-9)
  assert.equal(estimate.low, 0.1)
  assert.equal(estimate.high, 0.4)
})
