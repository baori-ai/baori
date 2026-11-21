import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  carriesSecret,
  readMessage,
  PANE_MESSAGE_KINDS,
  UNREACHABLE_AFTER_MS,
} from '../src/state/pane/bridge.js'

// @obligation AC-6
// The channel canary: a hostile script on Egret's product origin cannot read or plant business content or a
// credential over the shell-to-pane channel, because only the closed set of messages with safe values is read.
void test('AC-6: the shell-to-pane channel carries no business content and no credential', () => {
  for (const good of [
    { kind: 'ready' },
    { kind: 'height', height: 420 },
    { kind: 'count', count: 3 },
    { kind: 'route', route: '/approvals' },
    { kind: 'language', language: 'pt-br' },
    { kind: 'theme', theme: 'dark', reducedMotion: true },
    { kind: 'unreachable' },
  ]) {
    assert.ok(readMessage(good) !== undefined, `a safe ${good.kind} message was dropped`)
    assert.equal(carriesSecret(good), false)
  }
  for (const hostile of [
    { kind: 'height', height: 420, token: 'eyJhbGciOiJFUzI1NiJ9.payload.sig' },
    { kind: 'route', route: 'https://evil.example/steal' },
    { kind: 'route', route: '//evil.example' },
    { kind: 'route', route: '/a\\b' },
    { kind: 'route', route: '/approvals#secret' },
    { kind: 'route', route: '/approvals?customer=ada&amount=4000' },
    { kind: 'route', route: 'approvals' },
    { kind: 'count', count: 3, secret: 'planted' },
    { kind: 'count', count: -1 },
    { kind: 'count', count: 10001 },
    { kind: 'count', count: 2.5 },
    { kind: 'height', height: -1 },
    { kind: 'height', height: 1.5 },
    { kind: 'language', language: 'English!' },
    { kind: 'language', language: 5 },
    { kind: 'theme', theme: 'neon' },
    { kind: 'theme', theme: 'dark', reducedMotion: 'yes' },
    { kind: 'theme', theme: 'dark', customerName: 'Ada Lovelace' },
    { kind: 'ready', extra: 1 },
    { kind: 'order', order: { amount: 4000 } },
    { kind: 'height', height: 'not-a-number' },
    'a-bare-credential-string',
    null,
  ]) {
    assert.ok(readMessage(hostile) === undefined, `the channel carried ${JSON.stringify(hostile)}`)
    assert.equal(carriesSecret(hostile), true)
  }
  assert.equal(PANE_MESSAGE_KINDS.includes('ready'), true)
  assert.equal(UNREACHABLE_AFTER_MS, 5000)
})
