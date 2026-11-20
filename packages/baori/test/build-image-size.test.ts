import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  defaultMaxImageMb,
  imageSizeWarning,
  resolveMaxImageMb,
} from '../src/cli/build/image/size.js'

const mb = (n: number): number => n * 1024 * 1024

void test('no warning at or under the ceiling', () => {
  assert.equal(imageSizeWarning(mb(500), 500), undefined)
  assert.equal(imageSizeWarning(mb(499), 500), undefined)
})

void test('a warning over the ceiling names the size and the limit', () => {
  const line = imageSizeWarning(mb(620), 500)
  assert.match(line ?? '', /620 MB/)
  assert.match(line ?? '', /500 MB/)
})

void test('an infinite ceiling never warns', () => {
  assert.equal(imageSizeWarning(mb(9000), Number.POSITIVE_INFINITY), undefined)
})

void test('the flag wins over the config and the default', () => {
  assert.equal(resolveMaxImageMb({ flagMb: 300, configMb: 800 }), 300)
})

void test('the config is used when there is no flag', () => {
  assert.equal(resolveMaxImageMb({ configMb: 800 }), 800)
})

void test('the default is used when neither is given', () => {
  assert.equal(resolveMaxImageMb({}), defaultMaxImageMb)
})

void test('a zero or negative ceiling means no ceiling', () => {
  assert.equal(resolveMaxImageMb({ flagMb: 0 }), Number.POSITIVE_INFINITY)
  assert.equal(resolveMaxImageMb({ configMb: -1 }), Number.POSITIVE_INFINITY)
})
