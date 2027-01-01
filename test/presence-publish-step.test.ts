// @obligation AC-119
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { parse } from 'yaml'

const root = join(import.meta.dirname, '..')
const scratch = mkdtempSync(join(tmpdir(), 'presence-publish-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})
const flow = parse(readFileSync(join(root, '.github/workflows/presence-helpers.yml'), 'utf8')) as {
  readonly defaults: { run: { shell: string } }
  readonly jobs: { readonly publish: { readonly steps: readonly { readonly run?: string }[] } }
}
const step = flow.jobs.publish.steps.map(({ run = '' }) => run).join('\n')

/** What gh answers: the files of the draft, and whether one of them changes after the download. */
interface Draft {
  readonly files: Readonly<Record<string, string>>
  readonly signed?: boolean
  readonly swapped?: boolean
}

const gh = (log: string, swapped: boolean): string => `#!${process.execPath}
const { appendFileSync, cpSync, readdirSync, readFileSync } = require('node:fs')
const { createHash } = require('node:crypto')
const [, asked, ...rest] = process.argv.slice(2)
appendFileSync('${log}', asked + '\\n')
if (asked === 'download') cpSync('draft', 'dist/presence', { recursive: true })
if (asked === 'view' && rest.includes('isDraft')) console.log('true')
if (asked === 'view' && rest.includes('assets'))
  for (const name of readdirSync('.')) {
    const text = readFileSync(name) + (${String(swapped)} && name.endsWith('.pkg') ? 'x' : '')
    console.log(createHash('sha256').update(text).digest('hex') + '  ' + name)
  }
`

/** Stands in for the script when every signature is right: it prints a digest, a list and a record. */
const signedScript = `const [command, ...files] = process.argv.slice(2)
if (command === 'check') for (const file of files.slice(1)) console.log('sum  ' + file)
if (command === 'sbom') console.log('list of ' + files[0])
if (command === 'record') console.log('the record')
`

/** Runs the publish step the way GitHub does with shell: bash, with a gh that writes down what it was asked. */
function published({ files, signed = false, swapped = false }: Draft) {
  const at = mkdtempSync(join(scratch, 'publish-'))
  const log = join(at, 'asked.txt')
  for (const folder of ['bin', 'draft', 'dist/presence'])
    mkdirSync(join(at, folder), { recursive: true })
  if (signed) {
    mkdirSync(join(at, 'scripts'))
    writeFileSync(join(at, 'scripts/presence-helper.mjs'), signedScript)
  } else symlinkSync(join(root, 'scripts'), join(at, 'scripts'))
  for (const [name, text] of Object.entries(files)) writeFileSync(join(at, 'draft', name), text)
  writeFileSync(join(at, 'bin/gh'), gh(log, swapped), { mode: 0o755 })
  const summary = join(at, 'summary.md')
  writeFileSync(summary, '')
  const ran = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step], {
    cwd: at,
    encoding: 'utf8',
    env: {
      ...process.env,
      PATH: `${join(at, 'bin')}:${process.env.PATH ?? ''}`,
      TAG: 'presence-v1.0.0',
      GITHUB_STEP_SUMMARY: summary,
    },
  })
  const asked = readFileSync(log, 'utf8').trim().split('\n').join(' ')
  return { status: ran.status, asked, said: ran.stdout, summary: readFileSync(summary, 'utf8') }
}

const linux = ['x64', 'arm64'].map((one) => `baori-presence-helper-linux-${one}`)
const release: Record<string, string> = { 'baori-presence-helper-1.0.0.pkg': 'installer' }
for (const name of linux)
  Object.assign(release, {
    [name]: 'program',
    [`${name}.sig`]: 'signature',
    [`${name}.cdx.json`]: `list of ${name}\n`,
  })

void test('AC-119: the publish step stops before it changes the release when a file is not signed', () => {
  assert.equal(flow.defaults.run.shell, 'bash')
  for (const more of [{}, { 'other.txt': 'x' }]) {
    const { status, asked } = published({ files: { ...release, ...more } })
    assert.notEqual(status, 0)
    assert.equal(asked, 'view download')
  }
})

void test('AC-119: a release whose files are all right is published, also after a run that stopped half way', () => {
  for (const more of [{}, { SHA256SUMS: 'of a run that stopped' }]) {
    const { status, asked, summary } = published({ files: { ...release, ...more }, signed: true })
    assert.equal(status, 0)
    assert.equal(asked, 'view download upload view edit')
    assert.match(summary, /the record\n$/u, 'the owner copies it into presence-helpers.json')
  }
})

void test('AC-119: a list that is missing or wrong, a stray signature and a file changed after the check stop the release', () => {
  const list = 'baori-presence-helper-linux-arm64.cdx.json'
  const without = Object.fromEntries(Object.entries(release).filter(([name]) => name !== list))
  const stray = { 'baori-presence-helper-1.0.0.pkg.sig': 'x' }
  for (const [files, why] of [
    [without, /cdx\.json is missing or does not say what is in the program/u],
    [{ ...release, [list]: 'list of something else\n' }, /cdx\.json is missing or does not say/u],
    [{ ...release, ...stray }, /holds baori-presence-helper-1\.0\.0\.pkg\.sig, which is no/u],
  ] as const) {
    const { status, asked, said } = published({ files, signed: true })
    assert.notEqual(status, 0)
    assert.equal(asked, 'view download')
    assert.match(said, why)
  }
  const swapped = published({ files: release, signed: true, swapped: true })
  assert.notEqual(swapped.status, 0)
  assert.equal(swapped.asked, 'view download upload view')
  assert.match(swapped.said, /changed after they were checked, so it stays a draft/u)
})

void test('AC-114: the record of a release holds the sha256 of the program a system then has, not of its installer', (t) => {
  const at = mkdtempSync(join(scratch, 'record-'))
  const file = join(at, 'baori-presence-helper-linux-x64')
  writeFileSync(file, 'the program')
  const record = (...files: string[]) =>
    JSON.parse(
      execFileSync('node', [join(root, 'scripts/presence-helper.mjs'), 'record', ...files], {
        encoding: 'utf8',
      }),
    ) as unknown
  const digest = createHash('sha256').update('the program').digest('hex')
  assert.deepEqual(record(file), { helpers: { 'linux-x64': digest } })
  if (process.platform !== 'darwin') {
    t.diagnostic('an installer is opened on a Mac only')
    return
  }
  mkdirSync(join(at, 'stage'))
  writeFileSync(join(at, 'stage/baori-presence-helper'), 'the program')
  const pkg = join(at, 'baori-presence-helper-1.0.0.pkg')
  const place = ['--identifier', 'test.baori', '--version', '1', '--install-location', '/tmp/x']
  execFileSync('pkgbuild', ['--root', join(at, 'stage'), ...place, pkg], { stdio: 'ignore' })
  assert.deepEqual(record(pkg), { helpers: { 'darwin-arm64': digest, 'darwin-x64': digest } })
})
