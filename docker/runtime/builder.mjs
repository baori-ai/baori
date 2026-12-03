#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process'
import { createReadStream, mkdirSync, statfsSync, writeFileSync } from 'node:fs'
import { release } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'
import { pipeline } from 'node:stream/promises'
import { createZstdDecompress } from 'node:zlib'

// The server builder's one script (I18). It runs inside the sandbox as user 2000, with /build as its only writable
// folder, no secrets and no environment value but the egress proxy, the scratch paths, the disk floor and a canary on
// every BAORI_* name. probe prints the kernel the sandbox runs on, so the connector can tell a VM-class runtime from
// runc. build checks the engine's disk, unpacks /build/source.tar.zst into /build/src, runs npm ci through the proxy
// and then the project's own baori build, which writes .baori; the connector reads .baori back and assembles the B26
// image itself. verify unpacks the source afresh, installs nothing, and runs the baori CLI pinned in this image, never
// the project's own, as baori test --made-up --json with no network; it writes the counts to /build/result.json. The
// connector reads the exit code, the result file, the proxy's log and the canaries itself.

const BUILD = '/build'
const SOURCE = join(BUILD, 'src')
const RESULT = join(BUILD, 'result.json')
const PINNED = '/opt/runner/packages/baori/bin/baori.js'
const EXIT_DISK_LOW = 75

class DiskLow extends Error {}

const checkDisk = () => {
  const floor = Number(process.env.BUILDER_MIN_FREE ?? '0')
  const disk = statfsSync(BUILD)
  if (disk.bavail * disk.bsize < floor)
    throw new DiskLow('the engine disk is below the free space floor')
}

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
  checkDisk()
  await unpack()
  step('npm', ['ci', '--no-audit', '--no-fund', '--no-update-notifier'])
  step(join(SOURCE, 'node_modules', '.bin', 'baori'), ['build'])
}

const count = (rows) => {
  const passed = rows.filter((row) => row.passed).length
  return { passed, failed: rows.length - passed }
}

const verify = async () => {
  await unpack()
  const ran = spawnSync(process.execPath, [PINNED, 'test', '--made-up', '--json'], {
    cwd: SOURCE,
    stdio: ['ignore', 'pipe', 'inherit'],
    maxBuffer: 16 << 20,
  })
  if (ran.stdout === null || ran.error !== undefined)
    throw new Error('the pinned baori test did not run')
  const said = ran.stdout.toString('utf8').trim()
  const none = ran.status === 0 && !said.startsWith('{')
  const report = none ? { cases: [], attacks: [] } : JSON.parse(said)
  if (!Array.isArray(report.cases) || !Array.isArray(report.attacks))
    throw new Error('the pinned baori test gave no report')
  const cases = count(report.cases)
  const attacks = count(report.attacks)
  const counts = { case_tests: cases, attacks: { held: attacks.passed, failed: attacks.failed } }
  writeFileSync(RESULT, `${JSON.stringify(counts)}\n`, { mode: 0o600 })
}

const probe = () => {
  process.stdout.write(`${release()}\n`)
}

const main = async (mode) => {
  if (mode === 'probe') return probe()
  if (mode === 'build') return build()
  if (mode === 'verify') return verify()
  throw new Error(`run builder.mjs with probe, build or verify, not ${String(mode)}`)
}

try {
  await main(process.argv[2])
} catch (error) {
  process.stderr.write(`The ${String(process.argv[2])} step failed: ${error.message}\n`)
  process.exitCode = error instanceof DiskLow ? EXIT_DISK_LOW : 1
}
