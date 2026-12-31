// @obligation AC-24
// BAORI_DOCKER_EXTRA_CA hands a TLS-inspecting proxy's CA to the build stages of Baori's images, never to an image.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const helper = '../scripts/docker-extra-ca.mjs'
const { extraCaFlags } = (await import(helper)) as {
  extraCaFlags: (env: Record<string, string>) => string[]
}
/** Reads the CA flags: the folder given as the build context, and the one file the argument names in it. */
const contextOf = (flags: string[]): { folder: string; name: string } => {
  assert.equal(flags.length, 4)
  assert.equal(flags[0], '--build-context')
  assert.equal(flags[2], '--build-arg')
  return {
    folder: flags[1]?.replace(/^extra-ca=/u, '') ?? '',
    name: flags[3]?.replace(/^EXTRA_CA_FILE=/u, '') ?? '',
  }
}
/** The folder holds a copy of the one file and nothing else, so nothing beside the file reaches a build. */
const holdsOnly = (flags: string[], file: string): void => {
  const { folder, name } = contextOf(flags)
  assert.notEqual(folder, dirname(file))
  assert.deepEqual(readdirSync(folder), [name])
  assert.equal(readFileSync(join(folder, name), 'utf8'), readFileSync(file, 'utf8'))
}
const DOCKERFILES = [
  'Dockerfile',
  'builder.Dockerfile',
  'connector.Dockerfile',
  'standin-egret.Dockerfile',
]

void test('AC-24: unset gives no flags, a PEM file goes alone into the extra-ca context, with its name as the argument', () => {
  assert.deepEqual(extraCaFlags({}), [])
  const pem = join(root, 'package.json')
  holdsOnly(extraCaFlags({ BAORI_DOCKER_EXTRA_CA: pem }), pem)
  assert.equal(contextOf(extraCaFlags({ BAORI_DOCKER_EXTRA_CA: pem })).name, 'package.json')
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
  holdsOnly(proofCa([], fromEnv), fromEnv.BAORI_DOCKER_EXTRA_CA)
  holdsOnly(proofCa(['--ca-file', pem], fromEnv), pem)
})

void test('AC-24: the folder made for the CA is gone when the script that made it ends', () => {
  const print = `import { extraCaFlags } from ${JSON.stringify(join(root, 'scripts/docker-extra-ca.mjs'))}
    console.log(extraCaFlags({ BAORI_DOCKER_EXTRA_CA: ${JSON.stringify(join(root, 'package.json'))} })[1])`
  const ran = spawnSync(process.execPath, ['--input-type=module', '-e', print], {
    encoding: 'utf8',
  })
  assert.equal(ran.status, 0, ran.stderr)
  const folder = ran.stdout.trim().replace(/^extra-ca=/u, '')
  assert.notEqual(folder, root)
  assert.equal(existsSync(folder), false)
})
