import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildFlagsOf } from '../src/cli/parse-flags.js'

void test('no image flags: image is off and the rest are unset', () => {
  const flags = buildFlagsOf([])
  assert.equal(flags.image, false)
  assert.equal(flags.imageTag, undefined)
  assert.equal(flags.maxImageMb, undefined)
  assert.equal(flags.signKey, undefined)
})

void test('--image turns the image build on', () => {
  assert.equal(buildFlagsOf(['--image']).image, true)
})

void test('the image tag, ceiling and sign key are read', () => {
  const flags = buildFlagsOf([
    '--image',
    '--image-tag',
    'shop:1',
    '--max-image-mb',
    '300',
    '--sign-key',
    '/keys/cosign.key',
  ])
  assert.equal(flags.imageTag, 'shop:1')
  assert.equal(flags.maxImageMb, 300)
  assert.equal(flags.signKey, '/keys/cosign.key')
})

void test('a non-numeric ceiling is refused', () => {
  assert.throws(() => buildFlagsOf(['--max-image-mb', 'big']), /takes a number/)
})

void test('the agent and image flags live together', () => {
  const flags = buildFlagsOf(['--agent', 'refund', '--image'])
  assert.equal(flags.agent, 'refund')
  assert.equal(flags.image, true)
})
