import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const index = readFileSync(join(import.meta.dirname, '..', 'src', 'index.ts'), 'utf8')

/** Every name the frozen export list (FR-17) allows. */
const frozen = new Set([
  'Signer',
  'SignerScheme',
  'SignerScope',
  'ProjectRef',
  'SignerChoice',
  'signerChoice',
  'signerForScope',
  'helperVariable',
  'installedHelperPath',
  'resolveHelper',
  'helperReplyBytes',
  'helperWaitMs',
  'thisLaptop',
  'Laptop',
  'presenceSigner',
  'PresenceKey',
  'installedKey',
  'presenceStore',
  'HeldKey',
  'PresenceStore',
  'keyIdOf',
  'testKeyId',
  'testKeySigner',
  'testKeyLocks',
  'TestKeyLocks',
  'policyStrictKey',
  'buildPolicy',
  'newPersonId',
  'PolicyInput',
  'EnvironmentInput',
  'KeyInput',
  'PolicyLimits',
  'PolicyCall',
  'BuiltPolicy',
  'BuiltPeopleDocument',
  'removePlanLimits',
  'RemoveLimitsOptions',
  'addPolicyKey',
  'removePolicyKey',
  'AddKeyOptions',
  'RemoveKeyOptions',
  'addPolicyEnvironment',
  'AddEnvironmentOptions',
  'AddedEnvironment',
])

/** The names exported by live (not commented) lines of the index. */
const exported = (): string[] => {
  const live = index.replace(/\/\*[\s\S]*?\*\//gu, '')
  const names: string[] = []
  for (const block of live.matchAll(/export\s+(?:type\s+)?\{([^}]*)\}/gu)) {
    for (const part of (block[1] ?? '').split(',')) {
      const name = part.replace(/\btype\b/u, '').trim()
      if (name !== '') names.push(name)
    }
  }
  return names
}

// @obligation UE-08
void test('UE-08: @baori/signer exports only names on the frozen list and re-exports Signer', () => {
  const names = exported()
  assert.ok(names.includes('Signer'))
  assert.ok(names.includes('SignerScheme'))
  for (const name of names) assert.ok(frozen.has(name), `${name} is not on the frozen list`)
})

// @obligation AC-28
void test('AC-28 FR-11: @baori/signer exports testKeyLocks, the test keys with both long-lived locks', () => {
  const names = exported()
  assert.ok(names.includes('testKeyLocks'))
  assert.ok(names.includes('TestKeyLocks'))
})
