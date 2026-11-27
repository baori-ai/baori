import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import { checkConnector } from '@baori/contract'

import { connectorSkeleton, type SkeletonContract } from '../src/cli/make/connector-skeleton.js'
import { connectorFindings } from '../src/connector/index.js'

/** Writes the skeleton into a fresh OS temp folder, runs the check, and removes the folder. */
async function written<T>(
  contract: SkeletonContract,
  check: (folder: string) => Promise<T>,
): Promise<T> {
  const folder = mkdtempSync(join(tmpdir(), 'baori-skeleton-'))
  try {
    for (const [path, text] of Object.entries(connectorSkeleton(contract))) {
      mkdirSync(dirname(join(folder, path)), { recursive: true })
      writeFileSync(join(folder, path), text)
    }
    return await check(folder)
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
}

const HELP = 'Get a test key from the Acme dashboard under Developers, then API keys.'

const contract: SkeletonContract = {
  driver: 'acme-crm',
  name: '@acme/baori-connector-acme-crm',
  outside: true,
  hosts: ['api.acme-crm.test'],
  env: ['ACME_CRM_API_KEY'],
  test_key_help: HELP,
}

// @obligation AC-57
void test('AC-57 PI-12: a skeleton made from a connector contract passes the suite before any AI edit', () =>
  written(contract, async (folder) => {
    assert.deepEqual(await connectorFindings(folder), [])
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      baori: Record<string, unknown>
    }
    assert.equal(checkConnector(manifest.baori).ok, true)
    assert.deepEqual(manifest.baori.hosts, ['api.acme-crm.test'])
    assert.deepEqual(manifest.baori.env, ['ACME_CRM_API_KEY'])
    assert.equal(manifest.baori.test_key_help, HELP)
    const description = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8')) as {
      servers: unknown
    }
    assert.deepEqual(description.servers, [{ url: 'https://api.acme-crm.test' }])
  }))

// @obligation AC-57
void test('AC-57 PI-12: a skeleton with only a driver and a name passes the suite too', () =>
  written({ driver: 'help-desk', name: '@baori/connector-help-desk' }, async (folder) => {
    assert.deepEqual(await connectorFindings(folder), [])
  }))

// @obligation AC-57
void test('AC-57 PI-12: a contract the published schema refuses makes no skeleton and names the next step', () => {
  assert.throws(
    () => connectorSkeleton({ ...contract, test_key_help: 'a'.repeat(501) }),
    /^Error: The connector skeleton for acme-crm breaks the connector contract: .*test_key_help.*make it again\.$/su,
  )
})
