import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConnections, checkConnector } from '../src/index.js'

const https = JSON.parse(
  readFileSync(new URL('../examples/connectors/connector.json', import.meta.url), 'utf8'),
) as Record<string, unknown>

const plainHttps = Object.fromEntries(Object.entries(https).filter(([key]) => key !== 'webhook'))

const mailPackage = {
  ...plainHttps,
  driver: 'email',
  transport: 'mail',
  hosts: [],
}

const endpoint = (port: number, tls: string) => ({ host: 'mail.example.com', port, tls })

const mailConnection = (smtp: unknown) => ({
  format: 1,
  connections: {
    mail: {
      driver: 'email',
      settings: {},
      env: [{ setting: 'password', key: 'MAIL_PASSWORD', fallback: false }],
      hosts: ['mail.example.com'],
      mail: { smtp, imap: endpoint(993, 'implicit'), from: 'sales@example.com' },
    },
  },
})

void test('FR-28: a mail package declares the mail transport with no hosts, and an https package is unchanged', () => {
  assert.equal(checkConnector(https).ok, true)
  const named = new URL('../examples/connectors/connector-transport.json', import.meta.url)
  assert.equal(checkConnector(JSON.parse(readFileSync(named, 'utf8'))).ok, true)
  assert.equal(checkConnector(mailPackage).ok, true)
  assert.equal(checkConnector({ ...mailPackage, hosts: ['smtp.example.com'] }).ok, false)
  assert.equal(checkConnector({ ...https, hosts: [] }).ok, false)
  assert.equal(checkConnector({ ...mailPackage, transport: 'pigeon' }).ok, false)
})

void test('FR-29: a compiled mail connection names implicit TLS or STARTTLS, and a plaintext mode is refused', () => {
  assert.equal(checkConnections(mailConnection(endpoint(465, 'implicit'))).ok, true)
  assert.equal(checkConnections(mailConnection(endpoint(587, 'starttls'))).ok, true)
  assert.equal(checkConnections(mailConnection(endpoint(25, 'none'))).ok, false)
  assert.equal(checkConnections(mailConnection({ host: 'mail.example.com', port: 465 })).ok, false)
})
