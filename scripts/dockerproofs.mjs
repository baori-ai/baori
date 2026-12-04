#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process'
import { get } from 'node:http'
import { join } from 'node:path'
import process from 'node:process'
import { setTimeout as sleep } from 'node:timers/promises'

import { proofRun } from './dockerproofs-rounds.mjs'
import { imageBuild, proofCa } from './dockerproofs/images.mjs'

// Runs every Go test tagged dockerproofs with the containers it needs: builds the runtime image (also the Lambda
// image), the server builder image and the connector image the builder's egress proxy runs from, brings up Postgres with pgvector, the Data API in front of it, the floci AWS emulator, the image registry
// and Soketi, waits until each answers, exports the values the proofs read, runs the tests under -race and always
// takes the services down. The connector profile and the two peers runtimes are brought up by their own proofs, under
// their own compose projects, from the images built here. The release compose proof drives the real baori CLI
// (policy:send) against the compose connector, so the CLI is built before the services come up. At most four test
// packages run at once beside the containers, since more starve them on a 16 GB machine; BAORI_DOCKERPROOFS_PACKAGES
// sets another number; the connector package runs alone after them (dockerproofs-rounds.mjs). BAORI_DOCKERPROOFS_TIMEOUT
// sets go test's -timeout (45m by default), so a hung proof prints its stacks before a CI job limit kills the run.
// BAORI_DOCKERPROOFS_RUN (a go test -run pattern) and BAORI_DOCKERPROOFS_PATH (a package path
// under runtime, ./... by default) run one proof alone, verbose, with the same containers and settings. Behind a
// TLS-inspecting proxy, --ca-file <proxy-ca.pem> (or BAORI_DOCKER_EXTRA_CA, which the checks runner passes) hands that
// CA to the build stages that reach the network, through the extra-ca build context of each Dockerfile; it is never
// part of an image.

const root = join(import.meta.dirname, '..')
const PROJECT = 'baori-dockerproofs'
const IMAGE = 'baori-runtime'
const BUILDER_IMAGES = [
  ['docker/runtime/builder.Dockerfile', 'baori-builder'],
  ['docker/runtime/connector.Dockerfile', 'baori-connector'],
]

const WAIT_MS = 180_000
const JOBS = `-p=${process.env.BAORI_DOCKERPROOFS_PACKAGES || '4'}`
const FILES = ['docker/compose.yaml', 'docker/compose.aws.yaml', 'docker/compose.streams.yaml']
const AWS_SERVICES = ['aws-emulator', 'aws-router']
const SERVICES = ['postgres', 'local-data-api', ...AWS_SERVICES, 'image-registry', 'soketi']
const LIMIT = process.env.BAORI_DOCKERPROOFS_TIMEOUT || '45m'
const GO = ['test', '-race', '-tags', 'dockerproofs', '-count=1', JOBS, '-timeout', LIMIT, './...']
const PROOF_ENV = {
  BAORI_TEST_RUNTIME_IMAGE: IMAGE,
  BAORI_TEST_LAMBDA_IMAGE: IMAGE,
  BAORI_TEST_TWO_PROCESS: '1',
  BAORI_STORE_POSTGRES_URL: 'postgres://baori:baori@127.0.0.1:5432/baori?sslmode=disable',
  BAORI_STORE_MAX_OPEN_CONNS: '25',
  BAORI_TEST_DATA_API_ENDPOINT: 'http://127.0.0.1:8080',
  BAORI_TEST_AWS_EMULATOR: 'http://127.0.0.1:4566',
  BAORI_TEST_IMAGE_REGISTRY: '127.0.0.1:5055',
  // The one AWS endpoint a guard inside a Floci Lambda container reaches: aws-router on the lambda network, which
  // sends Data API calls to local-data-api and the rest to Floci (docker/compose.aws.yaml).
  BAORI_TEST_AWS_LAMBDA_ENDPOINT: 'http://aws-router:8080',
  BAORI_TEST_SOKETI_URL: 'http://127.0.0.1:6001',
  BAORI_TEST_BUILDER_IMAGE: 'baori-builder',
  BAORI_TEST_PROXY_IMAGE: 'baori-connector',
  BAORI_TEST_DOCKER_SOCKET: process.env.DOCKER_HOST?.startsWith('unix://')
    ? process.env.DOCKER_HOST.slice('unix://'.length)
    : '',
  // Empty lets the builder proofs adapt: with runsc registered they run in the sandbox, without it they prove the
  // builder fails closed. The CI job that installs runsc sets runsc here so a missing runtime fails the proofs.
  BAORI_TEST_BUILDER_RUNTIME: process.env.BAORI_TEST_BUILDER_RUNTIME ?? '',
}

const READY = [
  ['the Data API', 'http://127.0.0.1:8080/'],
  ['the AWS emulator', 'http://127.0.0.1:4566/'],
  ['the image registry', 'http://127.0.0.1:5055/v2/'],
  ['Soketi', 'http://127.0.0.1:6001/ready'],
]

const run = (command, args, options = {}) =>
  spawnSync(command, args, { cwd: root, stdio: 'inherit', ...options }).status ?? 1

const FAILING = /^(--- FAIL|FAIL\s|panic:|WARNING: DATA RACE|# |.*\[(build|setup) failed\])/u

// failures keeps the lines that name what failed: each --- FAIL line with the indented lines that follow it, each
// FAIL package line, each panic and race report head, and each build or setup failure, in the order printed.
const failures = (lines) => {
  const kept = []
  let inside = false
  for (const line of lines) {
    if (FAILING.test(line)) {
      kept.push(line)
      inside = line.startsWith('--- FAIL')
    } else if (inside && /^\s/u.test(line)) kept.push(line)
    else inside = false
  }
  return kept
}

// goTest runs go test with its output passed through as it comes and kept, so the lines that name a failure can be
// printed again after the services are taken down, where a log that keeps only its tail still shows them.
const goTest = (args, options) =>
  new Promise((resolve) => {
    const kept = []
    const child = spawn('go', args, { ...options, stdio: ['ignore', 'pipe', 'pipe'] })
    const partials = [child.stdout, child.stderr].map((stream, index) => {
      const partial = { text: '' }
      stream.on('data', (chunk) => {
        ;(index === 0 ? process.stdout : process.stderr).write(chunk)
        const lines = (partial.text + chunk.toString('utf8')).split('\n')
        partial.text = lines.pop() ?? ''
        kept.push(...lines)
      })
      return partial
    })
    child.on('error', (error) => {
      resolve({ status: 1, failed: [`go test did not start: ${error.message}`] })
    })
    child.on('close', (status) => {
      resolve({
        status: status ?? 1,
        failed: failures([...kept, ...partials.map((one) => one.text)]),
      })
    })
  })

const compose = (...args) =>
  run('docker', ['compose', '-p', PROJECT, ...FILES.flatMap((file) => ['-f', file]), ...args])

const answers = (url) =>
  new Promise((resolve) => {
    const asked = get(url, { timeout: 2_000 }, (response) => {
      response.resume()
      resolve(true)
    })
    asked.on('timeout', () => asked.destroy())
    asked.on('error', () => resolve(false))
  })

const waitFor = async (name, url) => {
  const until = Date.now() + WAIT_MS
  while (Date.now() < until) {
    if (await answers(url)) return
    await sleep(1_000)
  }
  throw new Error(`${name} did not answer on ${url} within ${String(WAIT_MS / 1000)}s`)
}

const proofs = async () => {
  const ca = proofCa(process.argv)
  for (const [file, tag] of [['docker/runtime/Dockerfile', IMAGE], ...BUILDER_IMAGES])
    if (run('docker', imageBuild(file, tag, ca)) !== 0)
      throw new Error(`building the ${tag} image failed`)
  if (run('npm', ['run', 'build']) !== 0)
    throw new Error('building the contract and the baori CLI failed')
  compose('down', '-v', '--remove-orphans')
  if (compose('up', '-d', '--wait', ...SERVICES) !== 0)
    throw new Error(`the services ${SERVICES.join(', ')} did not come up healthy`)
  for (const [name, url] of READY) await waitFor(name, url)
  const options = {
    cwd: join(root, 'runtime'),
    env: { ...process.env, ...PROOF_ENV, CGO_ENABLED: '1' },
  }
  return proofRun({ goTest, flags: GO.slice(0, -1), jobs: JOBS, options })
}

const main = async () => {
  if (process.argv.includes('--print-env')) {
    process.stdout.write(`${JSON.stringify(Object.keys(PROOF_ENV))}\n`)
    return 0
  }
  if (spawnSync('docker', ['info'], { stdio: 'ignore' }).status !== 0) {
    process.stderr.write(
      'The Docker proofs need a running Docker engine, and docker info failed, so start Docker and run npm run test:dockerproofs again.\n',
    )
    return 1
  }
  const stop = () => undefined
  process.on('SIGINT', stop)
  process.on('SIGTERM', stop)
  let tested
  try {
    tested = await proofs()
  } catch (error) {
    process.stderr.write(`The Docker proofs could not start: ${error.message}\n`)
    tested = { status: 1, failed: [] }
  } finally {
    compose('down', '-v', '--remove-orphans')
  }
  if (tested.status !== 0)
    process.stdout.write(
      `The Docker proofs failed (go test exit ${String(tested.status)}). What failed:\n${tested.failed.join('\n')}\n`,
    )
  return tested.status
}

process.exitCode = await main()
