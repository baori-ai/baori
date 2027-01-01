// @obligation AC-118
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { PIN, softHsm, withSoftHsm, type SoftHsm } from './presence/softhsm.js'
import { codeOf, kit, linux, root } from './presence/support.js'

const { ask, heldKey, runKit, signLine, signedBy } = kit
const skip = withSoftHsm ? false : 'needs Linux with SoftHSM; the presence-helpers job runs it'
const scratch = mkdtempSync(join(tmpdir(), 'presence-linux-test-'))
let program = ''
let hsm: SoftHsm
before(() => {
  if (skip !== false) return
  program = linux.buildLinux({ root, out: join(scratch, 'built'), testBuild: true })
  hsm = softHsm(join(scratch, 'hsm'))
})
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const helperModule = join(root, 'helpers', 'presence', 'linux')

void test('AC-118: the Linux helper passes its own tests with a stand-in library', () => {
  const ran = execFileSync('go', ['test', '-count=1', '-run', 'TestAC118', '-v', '.'], {
    cwd: helperModule,
    encoding: 'utf8',
    env: { ...process.env, CGO_ENABLED: '1' },
  })
  assert.ok(ran.match(/^--- PASS: TestAC118/gmu)?.length === 13, ran)
  assert.doesNotMatch(ran, /--- (SKIP|FAIL)/u)
})

void test(
  'AC-118: the Linux helper answers every case of the same conformance kit with SoftHSM',
  { skip },
  () => {
    const ran = runKit(program, {
      confirms: hsm.acting('confirms'),
      cancels: hsm.acting('cancels'),
      waits: hsm.acting('waits'),
      empty: hsm.empty,
      untouched: hsm.acting('fails'),
    })
    assert.equal(ran.store, 'software')
    assert.equal(ran.held.length, 25)
  },
)

void test(
  'AC-118: with no display it answers device-failed within a second and asks no PIN',
  { skip },
  () => {
    const { id } = heldKey(program, hsm.acting('confirms'))
    const none = { ...hsm.acting('confirms'), DISPLAY: '' }
    const found = ask(program, signLine(id), none)
    assert.equal(codeOf(found), 'device-failed')
    assert.match(found.output, /in a terminal of your desktop session/u)
    assert.ok(found.took < 1000, `it took ${String(found.took)} ms`)
  },
)

const filesIn = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .map((name) => join(folder, name))
    .filter((file) => statSync(file).isFile())

void test(
  'AC-118: the signature is DER, and the PIN is in no reply, file, environment or argument',
  { skip },
  () => {
    const { id, key } = heldKey(program, hsm.acting('confirms'))
    const signed = ask(program, signLine(id), { ...hsm.acting('confirms'), SECRET_OF_SHELL: 'x' })
    assert.ok(signedBy(signed.reply, key), signed.output)
    const seen = readFileSync(join(hsm.folder, 'confirms.seen'), 'utf8')
    const variables = [...seen.matchAll(/^([A-Z_]+)=/gmu)].map((one) => one[1])
    assert.deepEqual(
      variables.filter((name) => name !== 'PWD').toSorted(),
      ['DISPLAY', 'XDG_RUNTIME_DIR'],
      seen,
    )
    assert.match(seen, /^arguments: \n/u)
    assert.match(seen, /SETDESC .*sign the Baori release [0-9a-f]{12}/u)
    const helper = readFileSync(join(hsm.folder, 'confirms.seen.helper'), 'utf8')
    assert.match(helper, /baori-presence-helper-testbuild/u)
    assert.equal(signed.output.includes(PIN), false)
    const holding = filesIn(scratch).filter((file) => readFileSync(file).includes(PIN))
    assert.deepEqual(holding, [join(hsm.folder, 'confirms')], 'only the stand-in itself knows it')
  },
)

void test(
  'AC-118: the release build holds no software key and refuses without the file of the administrator',
  { skip },
  () => {
    const release = linux.buildLinux({ root, out: join(scratch, 'release'), testBuild: false })
    assert.equal(readFileSync(release).includes('baori-software-key-test-build'), false)
    assert.equal(readFileSync(program).includes('baori-software-key-test-build'), true)
    const found = ask(release, '{"protocol":1,"op":"public-key"}\n', hsm.acting('confirms'))
    assert.equal(codeOf(found), 'device-failed')
    assert.match(found.output, /\/etc\/baori\/presence-helper\.json is missing/u)
  },
)
