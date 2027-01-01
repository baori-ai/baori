#!/usr/bin/env node
// Runs the clean-machine check in a Node container that has no Go, no git and no clone: only the packed tarballs and the
// check itself are mounted, read only. After the install half the container's network is cut, so the build, the dev and
// the run on fakes prove that they need none. Behind a TLS-inspecting proxy, BAORI_DOCKER_EXTRA_CA names the PEM file of
// its CA, which the install half needs to fetch the public packages.
//   node scripts/clean-machine/container.mjs [--tarballs dist/npm-release] [--drop <package>]
import { spawnSync } from 'node:child_process'
import { join, resolve } from 'node:path'
import process from 'node:process'

import { extraCaMount } from '../docker-extra-ca.mjs'
import { refuseReplaced } from './given.mjs'

const IMAGE =
  'mirror.gcr.io/library/node:25-bookworm-slim@sha256:81db02c4b671288a03915da9534dbd54f96d0e7c24d80ccc54f5b36b2e684370'
const LIMIT = '20m'
const WORK = '/home/node/walk'
const CURL =
  'apt-get update -qq && apt-get install -y -qq --no-install-recommends curl ca-certificates procps > /dev/null'

const option = (name) => {
  const at = process.argv.indexOf(name)
  return at < 0 ? undefined : process.argv[at + 1]
}

const docker = (...args) => {
  const { status } = spawnSync('docker', args, { stdio: 'inherit' })
  if (status !== 0) throw new Error(`docker ${args.slice(0, 2).join(' ')} ended with ${status}`)
}

const name = `baori-clean-machine-${process.pid}`
const checks = join(import.meta.dirname, '..')
const tarballs = resolve(option('--tarballs') ?? 'dist/npm-release')
const check = (...args) =>
  docker('exec', '-u', 'node', name, 'node', '/check/clean-machine.mjs', ...args)

const drop = option('--drop')
const mounts = [
  [tarballs, '/release'],
  [join(checks, 'clean-machine.mjs'), '/check/clean-machine.mjs'],
  [join(checks, 'clean-machine'), '/check/clean-machine'],
].flatMap(([from, to]) => ['--mount', `"type=bind","source=${from}","target=${to}","readonly"`])

// A stopped check still removes its container and never passes: the signal ends the docker command and the finally below
// runs. A killed one cannot, so the container ends and removes itself after its limit.
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP'])
  process.on(signal, () => {
    process.exitCode = 130
  })

try {
  refuseReplaced(tarballs)
  const given = [...mounts, ...extraCaMount()]
  docker('run', '--detach', '--rm', '--init', '--name', name, ...given, IMAGE, 'sleep', LIMIT)
  docker('exec', name, 'sh', '-c', CURL)
  const dropped = drop === undefined ? [] : ['--drop', drop]
  check('install', '--tarballs', '/release', '--work', WORK, '--no-tools', 'go,git', ...dropped)
  docker('network', 'disconnect', 'bridge', name)
  check('walk', '--work', WORK, '--offline')
} catch (error) {
  process.stderr.write(`clean-machine: ${error.message}\n`)
  process.exitCode = 1
} finally {
  spawnSync('docker', ['rm', '--force', name], { stdio: 'ignore' })
}
