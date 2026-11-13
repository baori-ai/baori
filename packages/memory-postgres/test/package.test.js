import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { driver } from '../index.js'

const manifest = JSON.parse(readFileSync(join(import.meta.dirname, '..', 'package.json'), 'utf8'))

void test('AC-50: the memory driver is metadata only: kind, postgres, wire 1, durable and its abilities', () => {
  assert.deepEqual(driver, {
    driver: 'postgres',
    kind: 'memory',
    wire: 1,
    durable: true,
    abilities: { words: true, meaning: false },
  })
  assert.deepEqual(Object.keys(manifest.dependencies), ['@baori/contract'])
  assert.deepEqual(manifest.files, ['index.js', 'index.d.ts', 'README.md'])
})
