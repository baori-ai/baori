import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { driver } from '../index.js'

const manifest = JSON.parse(readFileSync(join(import.meta.dirname, '..', 'package.json'), 'utf8'))

void test('AC-50: the knowledge driver is metadata only and may search by meaning where pgvector is', () => {
  assert.deepEqual(driver, {
    driver: 'postgres',
    kind: 'knowledge',
    wire: 1,
    durable: true,
    abilities: { words: true, meaning: true },
  })
  assert.deepEqual(Object.keys(manifest.dependencies), ['@baori/contract'])
  assert.deepEqual(manifest.files, ['index.js', 'index.d.ts', 'README.md'])
})
