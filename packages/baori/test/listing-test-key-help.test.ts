import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkVerified } from '@baori/contract'

import { entryOf } from '../src/connector/index.js'
const repo = join(import.meta.dirname, '../../..')
const packagesFolder = join(repo, 'packages')

const ours = { kind: 'repository' } as const
const manifestOf = (name: string): { baori: { test_key_help?: string } } =>
  JSON.parse(readFileSync(join(packagesFolder, name, 'package.json'), 'utf8')) as never

// @obligation AC-71
void test('AC-71: the listing entry carries the package test_key_help unchanged, and the listing verifies', () => {
  const help = manifestOf('connector-slack').baori.test_key_help
  assert.ok(help !== undefined && help.length <= 500)
  const entry = entryOf(join(packagesFolder, 'connector-slack'), ours)
  assert.equal(entry.test_key_help, help)
  assert.equal(checkVerified({ format: 1, packages: [entry] }).ok, true)
})

// @obligation AC-71
void test('AC-71: every listed package in verified-packages.json carries its package test_key_help', () => {
  const listed = JSON.parse(readFileSync(join(repo, 'verified-packages.json'), 'utf8')) as {
    packages: { name: string; test_key_help?: string }[]
  }
  assert.ok(listed.packages.length > 0)
  for (const one of listed.packages) {
    const folder = one.name.replace('@baori/', '')
    assert.equal(one.test_key_help, manifestOf(folder).baori.test_key_help, one.name)
  }
})
