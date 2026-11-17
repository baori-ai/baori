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

const example = (folder: string, name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(new URL(`../examples/${folder}/${name}`, import.meta.url), 'utf8'),
  ) as Record<string, unknown>

void test('AC-40: a postgres package declares statements with no tools of its own, and only a postgres package may', () => {
  const postgres = example('connectors', 'connector-postgres.json')
  assert.equal(checkConnector(postgres).ok, true)
  assert.equal(checkConnector({ ...postgres, statements: undefined }).ok, false)
  assert.equal(checkConnector({ ...postgres, hosts: ['db.example.com'] }).ok, false)
  assert.equal(checkConnector({ ...postgres, tools: https.tools }).ok, false)
  assert.equal(checkConnector({ ...https, statements: true }).ok, false)
  assert.equal(checkConnector({ ...https, tools: {} }).ok, false)
})

void test('AC-49: a compiled postgres connection names the one host and port it reaches', () => {
  const connections = example('connections', 'connections-postgres.json')
  assert.equal(checkConnections(connections).ok, true)
  const orders = (connections.connections as Record<string, Record<string, unknown>>).orders
  const moved = { ...orders, postgres: { host: 'db.internal.example', port: 70000 } }
  assert.equal(checkConnections({ ...connections, connections: { orders: moved } }).ok, false)
})

void test('AC-39: a mysql package declares statements with no tools, and its connection names the one host and port it reaches', () => {
  const mysql = example('connectors', 'connector-mysql.json')
  assert.equal(checkConnector(mysql).ok, true)
  assert.equal(checkConnector({ ...mysql, hosts: ['db.example.com'] }).ok, false)
  assert.equal(checkConnector({ ...mysql, tools: https.tools }).ok, false)
  assert.equal(checkConnector({ ...https, transport: 'mysql' }).ok, false)
  const connections = example('connections', 'connections-mysql.json')
  assert.equal(checkConnections(connections).ok, true)
  const sales = (connections.connections as Record<string, Record<string, unknown>>).sales
  const moved = { ...sales, mysql: { host: 'db.internal.example', port: 70000 } }
  assert.equal(checkConnections({ ...connections, connections: { sales: moved } }).ok, false)
})
