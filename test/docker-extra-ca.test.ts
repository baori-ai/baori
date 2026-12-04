// @obligation AC-24
// BAORI_DOCKER_EXTRA_CA hands a TLS-inspecting proxy's CA to the build stages of Baori's images, never to an image.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const helper = '../scripts/docker-extra-ca.mjs'
const { extraCaFlags } = (await import(helper)) as {
  extraCaFlags: (env: Record<string, string>) => string[]
}
const DOCKERFILES = [
  'Dockerfile',
  'builder.Dockerfile',
  'connector.Dockerfile',
  'standin-egret.Dockerfile',
]

void test('AC-24: unset gives no flags, a PEM file gives its folder as the extra-ca context and its name as the argument', () => {
  assert.deepEqual(extraCaFlags({}), [])
  const pem = join(root, 'package.json')
  assert.deepEqual(extraCaFlags({ BAORI_DOCKER_EXTRA_CA: pem }), [
    '--build-context',
    `extra-ca=${root}`,
    '--build-arg',
    'EXTRA_CA_FILE=package.json',
  ])
  assert.throws(() => extraCaFlags({ BAORI_DOCKER_EXTRA_CA: 'ca.pem' }), /not an absolute path/u)
  assert.throws(
    () => extraCaFlags({ BAORI_DOCKER_EXTRA_CA: join(root, 'no-ca.pem') }),
    /not an absolute path/u,
  )
})

void test('AC-24: each image takes the CA in its build stages only, and the Docker proofs pass the flags', () => {
  for (const name of DOCKERFILES) {
    const text = readFileSync(join(root, 'docker/runtime', name), 'utf8')
    assert.match(text, /^FROM scratch AS extra-ca$/mu, name)
    const stages = text.split(/^FROM /mu).slice(1)
    const last = stages.at(-1) ?? ''
    assert.doesNotMatch(
      last,
      /extra-ca|EXTRA_CA_FILE/u,
      `${name} puts the CA into the shipped image`,
    )
    assert.ok(
      stages.some((stage) => stage.includes('from=extra-ca')),
      name,
    )
  }
  const script = readFileSync(join(root, 'scripts/dockerproofs.mjs'), 'utf8')
  assert.match(script, /const ca = proofCa\(process\.argv\)/u)
  assert.equal(script.match(/imageBuild\(file, tag, ca\)/gu)?.length, 1)
  assert.match(script, /\['docker\/runtime\/Dockerfile', IMAGE\]/u)
})

void test('AC-24: the Docker proofs take --ca-file first, then BAORI_DOCKER_EXTRA_CA, then no CA', async () => {
  const images = '../scripts/dockerproofs/images.mjs'
  const { proofCa } = (await import(images)) as {
    proofCa: (args: string[], env: Record<string, string>) => string[]
  }
  const pem = join(root, 'package.json')
  const fromEnv = { BAORI_DOCKER_EXTRA_CA: join(root, 'README.md') }
  assert.deepEqual(proofCa([], {}), [])
  assert.deepEqual(proofCa([], fromEnv), extraCaFlags(fromEnv))
  assert.deepEqual(proofCa(['--ca-file', pem], fromEnv), [
    '--build-context',
    `extra-ca=${root}`,
    '--build-arg',
    'EXTRA_CA_FILE=package.json',
  ])
})
