import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connections, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { packageTools, toolsOfPackage } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-email'
const folder = join(import.meta.dirname, '..', '..', 'connector-email')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')
const block = (JSON.parse(own('package.json')) as { baori: ConnectorMetadata }).baori
const SMTP = "smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' }"
const IMAP = "imap: { host: 'imap.example.com', port: 993, tls: 'implicit' }"
const SIGN_IN = "username: env('MAIL_USERNAME'), password: env('MAIL_PASSWORD')"
const FROM = "from: 'sales@example.com'"

const project = (settings: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'desk', dependencies: { [NAME]: '*' } }),
  [`node_modules/${NAME}/package.json`]: own('package.json'),
  [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
  [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  'config/connections.ts': connectionsFile(`{ mail: { driver: 'email', ${settings} } }`),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

void test('AC-28, FR-28: a mail connection compiles to its two TLS endpoints, its fixed sender and env keys only', () =>
  within(project([SMTP, IMAP, SIGN_IN, FROM].join(', ')), async (root) => {
    const connections = await built(root)
    const mail = connections.connections.mail
    assert.deepEqual(mail?.hosts, ['imap.example.com', 'smtp.example.com'])
    assert.deepEqual(mail.mail, {
      smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' },
      imap: { host: 'imap.example.com', port: 993, tls: 'implicit' },
      from: 'sales@example.com',
    })
    assert.deepEqual(
      mail.env.map(({ setting, key }) => `${setting}=${key}`),
      ['password=MAIL_PASSWORD', 'username=MAIL_USERNAME'],
    )
    const tools = new Map(packageTools(connections, connectorPackages(root)))
    const send = tools.get('mail/send-mail')?.input as { properties: Record<string, object> }
    assert.deepEqual(send.properties.from, {
      type: 'string',
      description: "The connection's fixed sender. The build fixes it; no caller can set another.",
      dataClass: 'personal',
      const: 'sales@example.com',
      default: 'sales@example.com',
    })
  }))

void test('AC-28: the password and the username are secret settings a plain value of stops the build', async () => {
  const plainPassword = "username: env('MAIL_USERNAME'), password: 'hunter2-example'"
  const plainUsername = "username: 'sales', password: env('MAIL_PASSWORD')"
  for (const signIn of [plainPassword, plainUsername]) {
    await within(project([SMTP, IMAP, signIn, FROM].join(', ')), async (root) => {
      await assert.rejects(built(root), /secret setting/u)
    })
  }
})

void test('AC-29: a plaintext port, a tls setting that is not implicit or starttls, or a missing endpoint stops the build', async () => {
  const refused: [string, RegExp][] = [
    [SMTP.replace('465', '25'), /plaintext port 25/u],
    [SMTP.replace('465', '587'), /plaintext port 587 with tls implicit/u],
    [IMAP.replace('993', '143'), /plaintext port 143/u],
    [SMTP.replace("'implicit'", 'false'), /tls setting false/u],
    [SMTP.replace("'implicit'", "'none'"), /tls setting none/u],
    ['', /has no smtp server/u],
    [IMAP.replace('imap.example.com', 'imap.example.com/x'), /names no plain imap host/u],
    [IMAP.replace('993', '0'), /names no imap port/u],
  ]
  for (const [changed, words] of refused) {
    const server = changed.startsWith('imap') ? 'imap' : 'smtp'
    const settings = [server === 'smtp' ? changed : SMTP, server === 'imap' ? changed : IMAP]
    await within(project([...settings.filter(Boolean), SIGN_IN, FROM].join(', ')), async (root) => {
      await assert.rejects(built(root), (error: Error) => {
        assert.match(error.message, words)
        assert.match(String((error as { code?: string }).code), /connection-bad-setting/u)
        return true
      })
    })
  }
})

void test('AC-29: STARTTLS on 587 and 143 builds, and a sender that is not one address or live ports without a mail port stop it', async () => {
  const upgraded = [
    SMTP.replace('465', '587').replace('implicit', 'starttls'),
    IMAP.replace('993', '143').replace('implicit', 'starttls'),
  ]
  await within(project([...upgraded, SIGN_IN, FROM].join(', ')), async (root) => {
    assert.equal((await built(root)).connections.mail?.mail?.smtp.tls, 'starttls')
  })
  for (const [settings, words] of [
    [[SMTP, IMAP, SIGN_IN, "from: 'Sales <sales@example.com>'"], /needs from/u],
    [[SMTP, IMAP, SIGN_IN, FROM, 'live: { ports: [465] }'], /leave out the mail port 993/u],
  ] as const) {
    await within(project(settings.join(', ')), async (root) => {
      await assert.rejects(built(root), words)
    })
  }
})

void test('AC-31: the Go live proofs run the three mail tools exactly as the build makes them', () => {
  const proofs = join(folder, '..', '..', 'runtime', 'internal', 'connector', 'testdata')
  const held = JSON.parse(readFileSync(join(proofs, 'email-tools.json'), 'utf8')) as {
    tools: Record<string, ConnectorTool>
  }
  const made = toolsOfPackage('mail', { name: NAME, folder, block }, { from: 'sales@example.com' })
  assert.deepEqual(held.tools, Object.fromEntries(made))
})
