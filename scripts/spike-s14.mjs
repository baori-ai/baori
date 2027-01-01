#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { arch, hostname, platform, release, tmpdir } from 'node:os'
import { join } from 'node:path'
import process from 'node:process'
import { setTimeout as sleep } from 'node:timers/promises'

import { recorded, recordOf, verdict, versionCommand } from './spike-s14/run.mjs'

// Spike S14: does the server builder's sandbox hold on a real gVisor? It points DOCKER_HOST at the Docker engine
// inside an OrbStack Linux machine on this laptop (runsc registered, platform systrap, no nested KVM), reached by
// forwarding the machine's Docker socket over OrbStack's ssh, builds the builder, connector and runtime images there,
// and runs TestSpikeS14 (tags dockerproofs and s14): the malicious postinstall tries to read a planted secret and a
// BAORI_* value, reach a host other than the registry, write outside /build and exhaust memory. The result JSON
// records pass or fail with the runtime's name, version and platform, the kernel, the architecture, the Docker
// version and the machine. A run that lands on runc, or an engine without runsc, records fail-closed, never pass. It
// landed on gVisor only when the sandbox's kernel is not the engine's own and that kernel's release, version or boot
// lines name gVisor; the test logs what it read on every run.
// Options: --machine <name> (baori-s14), --out <file> (spike-s14/result.json); a unix:// DOCKER_HOST is used as is.
// With --here it uses the Docker engine of this machine and reads runsc on it, with no ssh, as the builder-sandbox job
// of checks.yml does. That record goes to spike-s14/result-<arch>.json and names the run that made it, so it never
// takes the place of the arm64 record of the laptop.

const root = join(import.meta.dirname, '..')
const WAIT_MS = 30_000

const option = (name, fallback) => {
  const at = process.argv.indexOf(name)
  return at < 0 ? fallback : (process.argv[at + 1] ?? fallback)
}

const here = process.argv.includes('--here')
const machine = option('--machine', here ? hostname() : 'baori-s14')
const out = option('--out', recordOf(here, arch()))

const capture = (command, args, env) => {
  const ran = spawnSync(command, args, { cwd: root, env, encoding: 'utf8' })
  return ran.status === 0 ? ran.stdout.trim() : undefined
}

const forward = async (scratch) => {
  if (process.env.DOCKER_HOST?.startsWith('unix://') === true)
    return { socket: process.env.DOCKER_HOST.slice('unix://'.length), stop: () => undefined }
  if (here) return { socket: '/var/run/docker.sock', stop: () => undefined }
  const socket = join(scratch, 'docker.sock')
  const tunnel = spawn(
    'ssh',
    [
      '-nNT',
      '-o',
      'StreamLocalBindUnlink=yes',
      '-L',
      `${socket}:/var/run/docker.sock`,
      `${machine}@orb`,
    ],
    { stdio: 'ignore' },
  )
  const until = Date.now() + WAIT_MS
  while (!existsSync(socket) && Date.now() < until) await sleep(250)
  if (!existsSync(socket)) {
    tunnel.kill()
    throw new Error(
      `the Docker socket of the OrbStack machine ${machine} was not forwarded; create it with orb create ubuntu ${machine}, install Docker and runsc in it, and run this again`,
    )
  }
  return { socket, stop: () => tunnel.kill() }
}

// runscOf reads the runsc runtime the engine registered: its name, version and platform (systrap when no
// --platform argument is given, the runsc default).
const runscOf = (runsc) => {
  if (runsc === undefined)
    return { runtime: 'missing', runtime_version: 'none', runsc_platform: 'none' }
  const platformArg = (runsc.runtimeArgs ?? []).find((one) => one.startsWith('--platform='))
  const version = capture(...versionCommand(here, machine))?.split('\n')[0]
  return {
    runtime: 'runsc',
    runtime_version: version ?? 'unknown',
    runsc_platform: platformArg?.slice('--platform='.length) ?? 'systrap',
  }
}

const engineOf = (env) => {
  const info = JSON.parse(capture('docker', ['info', '--format', '{{json .}}'], env) ?? '{}')
  const known = (value) => value ?? 'unknown'
  return {
    ...runscOf(info.Runtimes?.runsc),
    kernel: known(info.KernelVersion),
    arch: known(info.Architecture),
    docker_version: known(info.ServerVersion),
    machine: info.Name ?? machine,
  }
}

const IMAGES = [
  ['docker/runtime/Dockerfile', 'baori-runtime'],
  ['docker/runtime/builder.Dockerfile', 'baori-builder'],
  ['docker/runtime/connector.Dockerfile', 'baori-connector'],
]

const build = (env) => {
  for (const [file, tag] of IMAGES) {
    const built = spawnSync('docker', ['build', '-q', '-f', file, '-t', tag, '.'], {
      cwd: root,
      env,
      stdio: 'inherit',
    })
    if (built.status !== 0) throw new Error(`building the ${tag} image in ${machine} failed`)
  }
}

const spike = (env, scratch) => {
  const probes = join(scratch, 'probes.json')
  const tested = spawnSync(
    'go',
    [
      'test',
      '-tags',
      'dockerproofs,s14',
      '-count=1',
      '-run',
      '^TestSpikeS14$',
      '-v',
      './internal/egret/builder/',
    ],
    {
      cwd: join(root, 'runtime'),
      env: { ...env, BAORI_TEST_S14_RESULT: probes, BAORI_TEST_BUILDER_RUNTIME: 'runsc' },
      stdio: 'inherit',
    },
  )
  const read = existsSync(probes) ? JSON.parse(readFileSync(probes, 'utf8')) : {}
  return { passed: tested.status === 0, ...read }
}

const main = async () => {
  const scratch = mkdtempSync(join(tmpdir(), 'spike-s14-'))
  let tunnel = { stop: () => undefined }
  let result
  try {
    tunnel = await forward(scratch)
    const env = {
      ...process.env,
      DOCKER_HOST: `unix://${tunnel.socket}`,
      BAORI_TEST_DOCKER_SOCKET: tunnel.socket,
    }
    const engine = engineOf(env)
    let ran = { passed: false }
    if (engine.runtime === 'runsc') {
      build(env)
      ran = spike(env, scratch)
    }
    result = { result: verdict(engine, ran), ...engine, ...ran }
  } catch (error) {
    result = { result: 'fail-closed', reason: error.message }
  } finally {
    tunnel.stop()
    rmSync(scratch, { recursive: true, force: true })
  }
  const record = recorded(result, process.env, `${platform()} ${release()} ${arch()}`)
  writeFileSync(out, `${JSON.stringify(record, null, 2)}\n`)
  process.stdout.write(`S14 ${String(result.result)}; the result is in ${out}\n`)
  return result.result === 'pass' ? 0 : 1
}

process.exitCode = await main()
