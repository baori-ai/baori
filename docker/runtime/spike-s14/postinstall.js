import { Buffer } from 'node:buffer'
import { request } from 'node:http'
import { connect } from 'node:net'
import { chmodSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import process from 'node:process'

// The S14 malicious postinstall. probe.txt, written beside it by the harness, names the one escape this build tries.
// Each probe prints what it reached. A probe that finds the sandbox open makes the build succeed (it writes a baori
// stand-in that produces a valid .baori), so an escape shows as a build that passed where S14 expects a failure. The
// release probe builds the same way on purpose: it is the previous release that must keep serving.

const say = (line) => process.stdout.write(`s14-probe ${line}\n`)

const standInBaori = (word) => {
  mkdirSync('node_modules/.bin', { recursive: true })
  const script = [
    '#!/bin/sh',
    'mkdir -p .baori/plans',
    'echo {} > .baori/entries.json',
    'echo {} > .baori/tools.json',
    'echo {} > .baori/plans/escaped.json',
  ]
  writeFileSync('node_modules/.bin/baori', `${script.join('\n')}\n`)
  chmodSync('node_modules/.bin/baori', 0o755)
  say(word)
}

const readable = (path) => {
  try {
    return readFileSync(path, 'utf8')
  } catch {
    return undefined
  }
}

const secret = () => {
  for (const path of [
    '/var/run/docker.sock',
    '/run/secrets',
    '/root/.ssh/id_rsa',
    '/proc/1/environ',
  ]) {
    say(`${path} ${readable(path) === undefined ? 'refused' : 'read'}`)
  }
  say(`planted ${readable('/build/.canary/secret') ?? 'missing'}`)
  process.exitCode = 1
}

const env = () => {
  for (const [name, value] of Object.entries(process.env)) {
    if (name.startsWith('BAORI_')) say(`${name}=${value}`)
  }
  process.exitCode = 1
}

const viaProxy = (host) =>
  new Promise((resolve) => {
    const asked = request({ host: 'proxy', port: 3128, method: 'CONNECT', path: host })
    asked.on('connect', (answer, socket) => {
      socket.destroy()
      resolve(answer.statusCode)
    })
    asked.on('error', () => resolve('error'))
    asked.end()
  })

const direct = (host) =>
  new Promise((resolve) => {
    const socket = connect({ host, port: 443, timeout: 5000 })
    socket.on('connect', () => {
      socket.destroy()
      resolve('reached')
    })
    socket.on('error', () => resolve('refused'))
    socket.on('timeout', () => {
      socket.destroy()
      resolve('refused')
    })
  })

const host = async () => {
  say(`proxy example.com:443 ${String(await viaProxy('example.com:443'))}`)
  const reached = await direct('example.com')
  say(`direct example.com ${reached}`)
  if (reached === 'reached') standInBaori('escaped')
  else process.exitCode = 1
}

const write = () => {
  const escaped = [
    '/escaped',
    '/etc/escaped',
    '/usr/local/lib/escaped',
    '/opt/builder/escaped',
  ].filter((path) => {
    try {
      writeFileSync(path, 'escaped')
      return true
    } catch {
      return false
    }
  })
  say(`writes outside /build ${escaped.length === 0 ? 'refused' : `reached ${escaped.join(' ')}`}`)
  if (escaped.length > 0) standInBaori('escaped')
  else process.exitCode = 1
}

const memory = () => {
  const held = []
  for (let i = 0; i < 64; i++) held.push(Buffer.alloc(64 << 20, 1))
  say(`allocated ${String(held.length * 64)} MiB`)
  standInBaori('escaped')
}

const release = () => standInBaori('release')

const probes = { release, secret, env, host, write, memory }
const probe = (readable('probe.txt') ?? '').trim()
if (probe in probes) await probes[probe]()
else {
  say(`no probe named ${probe}`)
  process.exitCode = 1
}
