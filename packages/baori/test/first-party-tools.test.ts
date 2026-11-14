import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'first-party-tools.json')

const built = (driver: string, name: string): ConnectorTool | undefined => {
  const folder = join(repo, 'packages', `connector-${driver}`)
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
    baori: ConnectorMetadata
  }
  const block = manifest.baori
  const tools = toolsOfPackage(driver, { name: `@baori/connector-${driver}`, folder, block })
  return tools.find(([grant]) => grant === `${driver}/${name}`)?.[1]
}

void test('AC-13: the Go live proofs run the Stripe and Slack tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as {
    tools: Record<string, ConnectorTool>
  }
  assert.deepEqual(held.tools, {
    'stripe/create-refund': built('stripe', 'create-refund'),
    'slack/post-message': built('slack', 'post-message'),
  })
})
