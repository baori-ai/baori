// @obligation AC-24
// BAORI_DOCKER_EXTRA_CA hands a TLS-inspecting proxy's CA to the build stages of Baori's images, never to an image, and
// to the container of the clean-machine check.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test, type TestContext } from 'node:test'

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

/** Runs the container half of the clean-machine check with a docker that only records its arguments, one call a line. */
const containerCalls = (
  t: TestContext,
  ca?: string,
): { code: number | null; said: string; calls: string[]; name: string } => {
  const folder = mkdtempSync(join(tmpdir(), 'baori-docker-stub-'))
  t.after(() => {
    rmSync(folder, { recursive: true, force: true })
  })
  const log = join(folder, 'calls')
  writeFileSync(log, '')
  writeFileSync(join(folder, 'docker'), `#!/bin/sh\necho "$*" >> '${log}'\n`, { mode: 0o755 })
  const script = join(root, 'scripts/clean-machine/container.mjs')
  const ran = spawnSync(process.execPath, [script, '--tarballs', '/release-here'], {
    encoding: 'utf8',
    env: {
      PATH: `${folder}:/usr/bin:/bin`,
      ...(ca === undefined ? {} : { BAORI_DOCKER_EXTRA_CA: ca }),
    },
  })
  const image = /mirror\.gcr\.io\/\S+/gu
  const calls = readFileSync(log, 'utf8').trim().replace(image, 'IMAGE').split('\n')
  return {
    code: ran.status,
    said: ran.stderr,
    calls,
    name: `baori-clean-machine-${String(ran.pid)}`,
  }
}

/** The docker run of the clean-machine check up to its image, with what is added before it. */
const runLine = (name: string, added = ''): string => {
  const mount = (from: string, to: string) =>
    ` --mount "type=bind","source=${from}","target=${to}","readonly"`
  const mounts = [
    mount('/release-here', '/release'),
    mount(join(root, 'scripts/clean-machine.mjs'), '/check/clean-machine.mjs'),
    mount(join(root, 'scripts/clean-machine'), '/check/clean-machine'),
  ].join('')
  return `run --detach --rm --init --name ${name}${mounts}${added} IMAGE sleep 20m`
}

void test('AC-24: with no CA named the clean-machine container starts exactly as it does on CI', (t) => {
  for (const ca of [undefined, '']) {
    const { code, said, calls, name } = containerCalls(t, ca)
    assert.equal(code, 0, said)
    assert.equal(calls[0], runLine(name))
    assert.doesNotMatch(calls.join('\n'), /--env|CERT|extra-ca/u)
  }
})

void test('AC-24: the clean-machine container gets the one CA file, read only, and the walk still has no network', (t) => {
  const pem = join(root, 'package.json')
  const { code, said, calls, name } = containerCalls(t, pem)
  assert.equal(code, 0, said)
  const file = ` --mount "type=bind","source=${pem}","target=/extra-ca.pem","readonly"`
  assert.equal(calls[0], runLine(name, `${file} --env NODE_EXTRA_CA_CERTS=/extra-ca.pem`))
  assert.doesNotMatch(calls.join('\n'), /TLS_REJECT|strict-ssl/iu)
  const cut = calls.indexOf(`network disconnect bridge ${name}`)
  assert.ok(cut > 0 && calls.findIndex((one) => one.includes(' walk ')) > cut, calls.join('\n'))
})

void test('AC-24: a CA path that is relative, missing or a folder is refused by name before a container starts', (t) => {
  for (const ca of ['ca.pem', join(root, 'no-ca.pem'), root]) {
    const { code, said, calls } = containerCalls(t, ca)
    assert.equal(code, 1, ca)
    assert.ok(
      said.includes(`BAORI_DOCKER_EXTRA_CA names ${ca}, which is not an absolute path`),
      said,
    )
    assert.ok(!calls.some((one) => one.startsWith('run ')), calls.join('\n'))
  }
})
