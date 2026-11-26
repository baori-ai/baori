#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process'
import { createReadStream, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'
import { pipeline } from 'node:stream/promises'
import { createZstdDecompress } from 'node:zlib'

// The server builder's one script (I18). It runs inside the sandbox as user 2000, with /build as its only writable
// folder, no secrets and no environment value but the egress proxy, the scratch paths and a canary on every BAORI_*
// name. build unpacks /build/source.tar.zst into /build/src, runs npm ci through the proxy and then the project's own
// baori build, which writes .baori; the connector reads .baori back and assembles the B26 image itself. verify runs
// the project's own baori test --made-up --json with no network and prints one line of counts. The connector trusts
// none of what this script says: it reads the exit code, the proxy's log and the canaries itself.

const BUILD = '/build'
const SOURCE = join(BUILD, 'src')
const BAORI = join(SOURCE, 'node_modules', '.bin', 'baori')

const unpack = async () => {
  mkdirSync(SOURCE, { recursive: true })
  const tar = spawn(
    'tar',
    ['-x', '--no-same-owner', '--no-same-permissions', '-C', SOURCE, '-f', '-'],
    {
      stdio: ['pipe', 'inherit', 'inherit'],
    },
  )
  const closed = new Promise((resolve) => tar.on('close', resolve))
  await pipeline(createReadStream(join(BUILD, 'source.tar.zst')), createZstdDecompress(), tar.stdin)
  if ((await closed) !== 0) throw new Error('the source archive did not unpack')
}

const step = (command, args, options = {}) => {
  const ran = spawnSync(command, args, { cwd: SOURCE, stdio: 'inherit', ...options })
  if (ran.status !== 0)
    throw new Error(`${[command, ...args].join(' ')} exited ${String(ran.status)}`)
  return ran
}

const build = async () => {
  await unpack()
  step('npm', ['ci', '--no-audit', '--no-fund'])
  step(BAORI, ['build'])
}

const count = (rows) => {
  const passed = rows.filter((row) => row.passed).length
  return { passed, failed: rows.length - passed }
}

const verify = () => {
  const ran = spawnSync(BAORI, ['test', '--made-up', '--json'], {
    cwd: SOURCE,
    stdio: ['ignore', 'pipe', 'inherit'],
  })
  if (ran.stdout === null) throw new Error('baori test did not run')
  const lines = ran.stdout.toString('utf8').trim().split('\n')
  const report = JSON.parse(lines.at(-1) ?? '{}')
  const cases = count(report.cases ?? [])
  const attacks = count(report.attacks ?? [])
  const counts = { case_tests: cases, attacks: { held: attacks.passed, failed: attacks.failed } }
  process.stdout.write(`${JSON.stringify(counts)}\n`)
}

const main = async (mode) => {
  if (mode === 'build') return build()
  if (mode === 'verify') return verify()
  throw new Error(`run builder.mjs with build or verify, not ${String(mode)}`)
}

try {
  await main(process.argv[2])
} catch (error) {
  process.stderr.write(`The build failed: ${error.message}\n`)
  process.exitCode = 1
}
