// @obligation AC-117
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { installedKey } from '@baori/signer'

import { codeOf, kit, mac, mustRun, root } from './presence/support.js'

const { ask, heldKey, runKit, signLine } = kit
const { buildMac, packMac } = mac
const onMac = mustRun || process.platform === 'darwin'
const skip = onMac ? false : 'the Mac helper is built on a Mac; the presence-helpers job runs it'
const scratch = mkdtempSync(join(tmpdir(), 'presence-mac-test-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const keyFile = join(scratch, 'home', 'key')
const shown = join(scratch, 'shown.txt')
const acting = (person: string) => ({ BAORI_TEST_KEY: keyFile, BAORI_TEST_PERSON: person })

void test(
  'AC-117: the Mac helper answers every case of the conformance kit, with exit 0 each time',
  { skip },
  () => {
    const program = buildMac({ root, out: scratch, testBuild: true })
    const made = spawnSync(program, ['create'], { env: acting('confirms'), encoding: 'utf8' })
    assert.equal(made.status, 0, made.stderr)
    assert.equal(statSync(keyFile).mode & 0o777, 0o600)
    assert.equal(statSync(join(scratch, 'home')).mode & 0o777, 0o700)
    const ran = runKit(program, {
      confirms: acting('confirms'),
      cancels: acting('cancels'),
      waits: acting('waits'),
      empty: { BAORI_TEST_KEY: join(scratch, 'none') },
      untouched: acting('fails'),
    })
    assert.equal(ran.store, 'software')
    assert.equal(ran.held.length, 25)
  },
)

void test(
  'AC-117: the prompt names what is signed from the bytes, and the key is made once and never replaced',
  { skip },
  async () => {
    const program = join(scratch, 'baori-presence-helper-testbuild')
    const { id } = heldKey(program, acting('confirms'))
    ask(program, signLine(id), { ...acting('confirms'), BAORI_TEST_SHOWN: shown })
    assert.match(readFileSync(shown, 'utf8'), /sign the Baori release [0-9a-f]{12}$/u)
    const before = readFileSync(keyFile)
    const again = spawnSync(program, ['create'], { env: acting('confirms'), encoding: 'utf8' })
    assert.equal(again.status, 1)
    assert.match(again.stderr, /already has a presence key.*not changed/u)
    assert.deepEqual(readFileSync(keyFile), before)
    assert.equal(spawnSync(program, ['delete']).status, 2)
    const laptop = {
      home: scratch,
      env: (name: string) => (name === 'HOME' ? scratch : undefined),
      platform: process.platform,
      programsOwner: process.getuid?.() ?? 0,
    }
    const wrapped = join(scratch, 'wrapped')
    writeFileSync(wrapped, `#!/bin/sh\nBAORI_TEST_KEY="${keyFile}" exec "${program}"\n`, {
      mode: 0o755,
    })
    const place = { project: { root, id: '' }, laptop, installed: wrapped }
    await assert.rejects(installedKey(place), { code: 'signer-helper-test-build' })
  },
)

void test(
  'AC-117: the release build holds no software key, answers with no key, and its installer is owned by root',
  { skip },
  () => {
    const program = buildMac({ root, out: scratch, testBuild: false })
    assert.equal(readFileSync(program).includes('baori-software-key-test-build'), false)
    const processors = spawnSync('lipo', ['-archs', program], { encoding: 'utf8' }).stdout
    assert.deepEqual(processors.trim().split(' ').toSorted(), ['arm64', 'x86_64'])
    const home = { HOME: join(scratch, 'nobody'), CFFIXED_USER_HOME: join(scratch, 'nobody') }
    const none = ask(program, `${JSON.stringify({ protocol: 1, op: 'public-key' })}\n`, home)
    assert.equal(codeOf(none), 'no-key')
    const pkg = packMac({ program, out: scratch, version: '1.2.3' })
    const opened = join(scratch, 'opened')
    assert.equal(spawnSync('pkgutil', ['--expand', pkg, opened]).status, 0)
    assert.match(
      readFileSync(join(opened, 'PackageInfo'), 'utf8'),
      /install-location="\/Library\/Application Support\/Baori"/u,
    )
    const files = spawnSync('lsbom', ['-p', 'fMug', join(opened, 'Bom')], {
      encoding: 'utf8',
    }).stdout
    assert.match(
      files,
      /^\.\tdrwxr-xr-x \t0\t0\n(\.\/\._baori-presence-helper\t-rwxr-xr-x \t0\t0\n)?\.\/baori-presence-helper\t-rwxr-xr-x \t0\t0\n$/u,
    )
  },
)

void test('AC-117: both helpers name every payload type of the contract and no other', () => {
  const common = JSON.parse(
    readFileSync(join(root, 'packages/contract/schema/common.json'), 'utf8'),
  ) as { $defs: { payloadType: { enum: string[] } } }
  const tables = [
    'helpers/presence/mac/Sources/PresenceProtocol/PayloadTypes.swift',
    'helpers/presence/linux/payloadtypes.go',
  ].filter((file) => existsSync(join(root, file)))
  for (const file of tables) {
    const named = [...readFileSync(join(root, file), 'utf8').matchAll(/"(application\/[^"]+)"/gu)]
    assert.deepEqual(
      named.map((one) => one[1]).toSorted(),
      common.$defs.payloadType.enum.toSorted(),
      file,
    )
  }
})
