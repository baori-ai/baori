// @obligation AC-124
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { bareRepository, gitIn } from './publish/repository.js'

interface Released {
  tarball: string
  version: string
  integrity?: string
  sha256?: string
  description: string
}
type Edit = (read: (file: string) => string | undefined) => Record<string, string>
const publish = '../scripts/publish'
const { formulaOf, formulaEdit } = (await import(`${publish}/formula.mjs`)) as {
  formulaOf: (released: Released) => string
  formulaEdit: (text: string, version: string) => Edit
}
const { pushFiles } = (await import(`${publish}/file.mjs`)) as {
  pushFiles: (change: { remote: string; message: string; dryRun?: boolean; edit: Edit }) => string
}
const scratch = mkdtempSync(join(tmpdir(), 'homebrew-formula-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

/** A tarball packed the way npm packs one, with the fields of the real baori package. */
function released(version: string, change: Record<string, unknown> = {}): string {
  const own = readFileSync(join(import.meta.dirname, '../packages/baori/package.json'), 'utf8')
  const { name, license, engines } = JSON.parse(own) as Record<string, unknown>
  const folder = mkdtempSync(join(scratch, 'pack-'))
  mkdirSync(join(folder, 'package'))
  const manifest = JSON.stringify({ name, version, license, engines, ...change })
  writeFileSync(join(folder, 'package/package.json'), manifest)
  const tarball = join(folder, 'baori.tgz')
  execFileSync('tar', ['-czf', tarball, '-C', folder, 'package'], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  return tarball
}
const digest = (file: string, name: 'sha256' | 'sha512', as: 'hex' | 'base64'): string =>
  createHash(name).update(readFileSync(file)).digest(as)

const version = '0.1.2'
const description = 'Framework for production AI agents'
let tarball = ''
let text = ''
before(() => {
  tarball = released(version)
  text = formulaOf({ tarball, version, description })
})

void test('AC-124: the formula pins the sha256 of the released tarball and depends on the node of Homebrew', () => {
  assert.ok(text.includes(`sha256 "${digest(tarball, 'sha256', 'hex')}"`))
  assert.ok(text.includes('url "https://registry.npmjs.org/baori/-/baori-0.1.2.tgz"'))
  assert.match(text, /^ {2}depends_on "node"$/mu)
})

void test('AC-124: a tarball with another sha256, sha512, name or version is refused', () => {
  const given = { tarball, version, description }
  const right = {
    sha256: digest(tarball, 'sha256', 'hex'),
    integrity: `sha512-${digest(tarball, 'sha512', 'base64')}`,
  }
  assert.equal(formulaOf({ ...given, ...right }), text)
  assert.throws(() => formulaOf({ ...given, sha256: '0'.repeat(64) }), /sha256 is .*Fetch the/u)
  assert.throws(() => formulaOf({ ...given, integrity: 'sha512-AAAA' }), /not the one npm names/u)
  assert.throws(() => formulaOf({ ...given, version: '0.1.3' }), /holds baori@0\.1\.2/u)
  const other = released(version, { name: 'other' })
  assert.throws(() => formulaOf({ ...given, tarball: other }), /holds other@/u)
  const anyNode = released(version, { engines: {} })
  assert.throws(() => formulaOf({ ...given, tarball: anyNode }), /names no least Node/u)
})

/** The parts of Homebrew the formula uses, to run its install in Ruby itself: what it ran, or what it stopped with. */
const HOMEBREW = `
class Formula
  Node = Struct.new(:any_installed_version, :version)
  %w[desc homepage url sha256 license depends_on test].each { |name| define_singleton_method(name) { |*| } }
  def self.[](name) = Node.new(ARGV[1] == "none" ? nil : ARGV[1], ARGV[2])
  def std_npm_args = ["--global"]
  def system(*args) = puts(args.join(" "))
  def libexec = Struct.new(:x) { def glob(*) = [] }.new
  def bin = Struct.new(:x) { def install_symlink(*) = puts("linked") }.new
  def odie(sentence) = (puts sentence; exit 1)
end
load ARGV[0]
Baori.new.install
`

function install(installed: string, offered: string) {
  const [formula, homebrew] = [join(scratch, 'baori.rb'), join(scratch, 'homebrew.rb')]
  writeFileSync(formula, text)
  writeFileSync(
    homebrew,
    HOMEBREW.replaceAll(/^( *def (?:self\.)?\S+(?:\([^)]*\))?) = (.*)$/gmu, '$1; $2; end'),
  )
  return spawnSync('ruby', [homebrew, formula, installed, offered], { encoding: 'utf8' })
}

void test('AC-124: a Node below 25 is refused in one sentence before anything is installed', () => {
  const refused = install('25.9.0', '26.0.0')
  assert.equal(refused.status, 1, refused.stderr)
  assert.equal(
    refused.stdout,
    'Baori needs Node 26 or later and Homebrew has 25.9.0: run brew upgrade node, then try again.\n',
  )
  for (const old of ['24.0.0', '25.0.0'])
    assert.ok(install('none', old).stdout.includes(`Homebrew has ${old}`))
  for (const node of ['26.0.0', '26.15.1'])
    assert.equal(install(node, node).stdout, 'npm install --global\nlinked\n')
})

void test('AC-124: the tap gets the one file, a second run changes nothing and an older release is refused', () => {
  const remote = bareRepository(scratch, [{ files: { 'Formula/paqad.rb': 'class Paqad' } }])
  const push = { remote, message: 'baori v0.1.2', edit: formulaEdit(text, version) }
  assert.equal(pushFiles({ ...push, dryRun: true }), 'would change Formula/baori.rb')
  assert.equal(pushFiles(push), 'pushed')
  assert.equal(pushFiles(push), 'unchanged')
  assert.equal(gitIn(remote, 'rev-list', '--count', 'main'), '2')
  assert.equal(gitIn(remote, 'show', 'main:Formula/baori.rb'), text.trim())
  assert.equal(gitIn(remote, 'show', 'main:Formula/paqad.rb'), 'class Paqad')
  const older = { ...push, edit: formulaEdit(text, '0.1.1') }
  assert.throws(() => pushFiles(older), /The formula is at v0\.1\.2, which is newer/u)
  const empty = bareRepository(scratch)
  assert.equal(pushFiles({ ...push, remote: empty }), 'pushed')
})
