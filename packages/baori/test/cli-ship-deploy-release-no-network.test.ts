import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import { syncBuiltinESMExports } from 'node:module'
import net from 'node:net'
import { join } from 'node:path'
import { test } from 'node:test'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject } from './release/release-projects.js'

type Patchable = Record<string, unknown>

/** Replaces each networking entry point with one that counts the attempt and throws, until restored. */
function blockNetworking(): { attempts: string[]; restore: () => void } {
  const attempts: string[] = []
  const saved: [Patchable, string, unknown][] = []
  const block = (owner: Patchable, name: string, label: string): void => {
    saved.push([owner, name, owner[name]])
    Reflect.set(owner, name, (): never => {
      attempts.push(label)
      throw new Error(`${label} is blocked in this test`)
    })
  }
  block(net, 'connect', 'net.connect')
  block(net, 'createConnection', 'net.createConnection')
  block(net.Socket.prototype as unknown as Patchable, 'connect', 'net.Socket.connect')
  for (const [module, label] of [
    [http, 'http'],
    [https, 'https'],
  ] as const) {
    block(module, 'request', `${label}.request`)
    block(module, 'get', `${label}.get`)
  }
  block(globalThis, 'fetch', 'fetch')
  syncBuiltinESMExports()
  return {
    attempts,
    restore: () => {
      for (const [owner, name, value] of saved) Reflect.set(owner, name, value)
      syncBuiltinESMExports()
    },
  }
}

// @obligation AC-22
void test('AC-22: with node:net, node:http, node:https and fetch blocked, a full release succeeds and no socket opens', async () => {
  const scratch = shopProject()
  const blocked = blockNetworking()
  try {
    assert.throws(() => fetch('https://example.test'), /blocked/)
    blocked.attempts.length = 0
    const io = keep(scratch.root)
    const code = await releaseCommand(
      { target: 'source', sign: 'test', environment: 'staging' },
      io,
      commandSeams(scratch),
    )
    assert.equal(code, 0, io.errors.join('\n'))
    assert.ok(existsSync(join(scratch.root, '.baori/ship/1/release.sigstore.json')))
    assert.deepEqual(blocked.attempts, [])
  } finally {
    blocked.restore()
    scratch.drop()
  }
})
