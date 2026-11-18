import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connection } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { connectionsFile, within } from './config-support.js'

const EMAIL = '@baori/connector-email'
const home = join(import.meta.dirname, '..', '..', 'connector-email')
const file = (name: string): string => readFileSync(join(home, name), 'utf8')
const CLIENT = "clientId: env('MAIL_CLIENT_ID'), clientSecret: env('MAIL_CLIENT_SECRET')"

const desk = (settings: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'desk', dependencies: { [EMAIL]: '*' } }),
  ...Object.fromEntries(
    ['package.json', 'openapi.json', 'fake.js'].map((name) => [
      `node_modules/${EMAIL}/${name}`,
      file(name),
    ]),
  ),
  'config/connections.ts': connectionsFile(
    `{ inbox: { driver: 'email', from: 'desk@example.com', ${settings} } }`,
  ),
})

const inbox = async (settings: string): Promise<Connection | undefined> => {
  let compiled: Connection | undefined
  await within(desk(settings), async (root) => {
    compiled = (await runConfig(root)).connections.connections.inbox
  })
  return compiled
}

void test('AC-50, AC-52, TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q: email-xoauth2-signin compiles Gmail to its own servers, its hosted per-person sign-in and the one mail scope', async () => {
  const gmail = await inbox(`signIn: 'gmail', ${CLIENT}`)
  assert.deepEqual(gmail?.mail, {
    smtp: { host: 'smtp.gmail.com', port: 465, tls: 'implicit' },
    imap: { host: 'imap.gmail.com', port: 993, tls: 'implicit' },
    from: 'desk@example.com',
    provider: 'gmail',
  })
  assert.equal(gmail.endUser, true)
  assert.deepEqual(gmail.signIn?.kind === 'person' && gmail.signIn.scopes, [
    'https://mail.google.com/',
  ])
  assert.deepEqual(gmail.hosts, [
    'accounts.google.com',
    'imap.gmail.com',
    'oauth2.googleapis.com',
    'smtp.gmail.com',
  ])
  assert.deepEqual(
    gmail.env.map(({ setting }) => setting),
    ['clientId', 'clientSecret'],
  )
})

void test('AC-50, AC-52: Microsoft 365 compiles to its own servers and asks only IMAP, SMTP send and a refresh token', async () => {
  const office = await inbox(`signIn: 'microsoft365', ${CLIENT}`)
  assert.deepEqual(
    [office?.mail?.smtp, office?.mail?.imap, office?.mail?.provider],
    [
      { host: 'smtp.office365.com', port: 587, tls: 'starttls' },
      { host: 'outlook.office365.com', port: 993, tls: 'implicit' },
      'microsoft365',
    ],
  )
  assert.deepEqual(office?.signIn?.kind === 'person' && office.signIn.scopes, [
    'offline_access',
    'https://outlook.office.com/IMAP.AccessAsUser.All',
    'https://outlook.office.com/SMTP.Send',
  ])
})

void test('AC-50: a hosted sign-in refuses a password, another server and an unknown provider; the password sign-in stays for other servers', async () => {
  const refused: [string, RegExp][] = [
    [`signIn: 'yahoo', ${CLIENT}`, /offers gmail or microsoft365/u],
    [`signIn: 'gmail', password: env('MAIL_PASSWORD')`, /takes no username or password/u],
    [
      `signIn: 'gmail', ${CLIENT}, smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' }`,
      /provider's own smtp server/u,
    ],
  ]
  for (const [settings, words] of refused) await assert.rejects(inbox(settings), words)
  const same = await inbox(
    `signIn: 'gmail', ${CLIENT}, imap: { host: 'imap.gmail.com', port: 993, tls: 'implicit' }`,
  )
  assert.equal(same?.mail?.imap.host, 'imap.gmail.com')
  const password = await inbox(
    "username: env('U'), password: env('P'), smtp: { host: 'smtp.example.com', port: 465, tls: 'implicit' }, imap: { host: 'imap.example.com', port: 993, tls: 'implicit' }",
  )
  assert.equal(password?.signIn, undefined)
  assert.equal(password?.mail?.provider, undefined)
})
