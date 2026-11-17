import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnections } from '@baori/contract'

import { signingFindings } from '../src/connector/checks-signing.js'
import { withPackageSigning } from '../src/webhooks/signing.js'

const SECRET = 'BOT_WEBHOOK_SECRET'
const webhook = {
  signing: 'secret-header',
  secret: SECRET,
  signatureHeader: 'X-Telegram-Bot-Api-Secret-Token',
  deliveryId: { field: 'update_id' },
}

const findings = (block: Record<string, unknown>) => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-secret-header-'))
  const manifest = { name: '@baori/connector-bot', baori: { env: [SECRET], webhook: block } }
  writeFileSync(join(folder, 'package.json'), JSON.stringify(manifest))
  return signingFindings(folder).map(({ sentence }) => sentence)
}

void test('AC-20: a package naming secret-header gives its connection the header, the id field and the secret key', () => {
  const { connections, keys } = withPackageSigning(
    { format: 1, connections: { bot: { driver: 'bot', settings: {}, env: [] } } },
    [],
    [{ name: '@baori/connector-bot', folder: '.', block: { driver: 'bot', webhook } } as never],
  )
  assert.deepEqual(connections.connections.bot?.signing, {
    scheme: 'secret-header',
    secret: SECRET,
    signatureHeader: 'X-Telegram-Bot-Api-Secret-Token',
    deliveryId: { field: 'update_id' },
  })
  assert.deepEqual(keys, [{ key: SECRET, owners: ['bot'] }])
  assert.ok(checkConnections(connections).ok)
})

void test('AC-20: the connector rule accepts secret-header with its header and refuses it without one', () => {
  assert.deepEqual(findings(webhook), [])
  const bare = { ...webhook, signatureHeader: undefined }
  assert.match(findings(bare)[0] ?? '', /names the secret-header scheme and no signatureHeader/u)
  assert.match(findings({ ...webhook, secret: 'OTHER' })[0] ?? '', /which its env does not list/u)
})
