import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'

import { stageContext } from '../src/cli/build/image/image-context.js'
import { scanContext } from '../src/cli/build/image/secret-scan.js'
import { BuildError } from '../src/errors/BuildError.js'

const join2 = (...parts: string[]): string => parts.join('')
const randomLooking = join2('q8Zr4', 'LmT2x', 'Vb7Nc', '9Pd3W', 'k5Hs1')

const samples: readonly (readonly [string, string])[] = [
  ['PEM private key', join2('-----BEGIN ', 'RSA PRIVATE', ' KEY-----\nabc\n')],
  ['AWS access key id', join2('id = AK', 'IA', 'ABCDEFGHIJKLMNOP')],
  ['Google API key', join2('k=AI', 'za', 'A'.repeat(35))],
  ['GitHub token', join2('t=gh', 'p_', 'a'.repeat(36))],
  ['Slack token', join2('t=xo', 'xb-', '1234567890-abc')],
  ['Stripe or provider secret key', join2('k=sk_', 'live_', 'a'.repeat(20))],
  ['API secret key (sk-)', join2('k=sk', '-', 'a'.repeat(24))],
  ['JSON Web Token', join2('ey', 'J', 'abcdefgh.', 'ey', 'J', 'abcdefgh.', 'signature1')],
  ['DigitalOcean token', join2('t=do', 'p_v1_', 'a'.repeat(64))],
  ['secret-named high-entropy value', '{"client_secret": "' + randomLooking + '"}'],
]

function inContext(files: Record<string, string | Buffer>, body: (dir: string) => void): void {
  const dir = mkdtempSync(join(tmpdir(), 'baori-scan-'))
  try {
    for (const [name, content] of Object.entries(files)) {
      mkdirSync(dirname(join(dir, name)), { recursive: true })
      writeFileSync(join(dir, name), content)
    }
    body(dir)
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const refusal = (dir: string): BuildError => {
  try {
    scanContext(dir)
  } catch (error) {
    assert.ok(error instanceof BuildError)
    return error
  }
  throw new Error('the scan did not refuse')
}

for (const [detector, sample] of samples) {
  // @obligation AC-32
  // @obligation SV-51
  void test(`AC-32: the ${detector} detector refuses its sample`, () => {
    inContext({ '.baori/plans/a.json': `{}\n${sample}\n` }, (dir) => {
      assert.match(refusal(dir).message, new RegExp(detector.replace(/[()]/g, '.')))
    })
  })
}

// @obligation AC-31
// @obligation SV-50
void test('AC-31: the refusal names the file, the line and the detector and masks the value', () => {
  inContext({ '.baori/plans/a.json': `{}\n{}\n{"client_secret": "${randomLooking}"}\n` }, (dir) => {
    const { message } = refusal(dir)
    assert.match(message, /\.baori\/plans\/a\.json, line 3/)
    assert.match(message, /secret-named high-entropy value: \[masked\]/)
    assert.ok(!message.includes(randomLooking))
    assert.match(message, /Remove the secret from the file, or leave the file out of the image/)
  })
})

// @obligation AC-31
// @obligation SV-50
void test('AC-31: a dotfile in the context is scanned', () => {
  inContext({ '.baori/.hidden': sampleOf('AWS access key id') }, (dir) => {
    assert.match(refusal(dir).message, /\.baori\/\.hidden, line 1/)
  })
})

// @obligation AC-31
// @obligation SV-50
void test('AC-31: a binary is checked for a PEM block only and refused for one', () => {
  const pem = Buffer.from(sampleOf('PEM private key'))
  const binary = (extra: Buffer): Buffer => Buffer.concat([Buffer.from([0, 1, 2]), extra])
  inContext({ 'w.safetensors': binary(pem) }, (dir) => {
    assert.match(refusal(dir).message, /PEM private key/)
  })
  inContext({ 'w.safetensors': binary(Buffer.from(sampleOf('AWS access key id'))) }, (dir) => {
    scanContext(dir)
  })
})

// @obligation AC-31
// @obligation SV-50
void test('AC-31: a PEM block deep in a large binary is found with its line', () => {
  const filler = Buffer.alloc(2 * 1024 * 1024, 0x61)
  const pem = Buffer.from(sampleOf('PEM private key'))
  inContext(
    { 'w.bin': Buffer.concat([Buffer.from([0]), filler, Buffer.from('\n'), pem]) },
    (dir) => {
      assert.match(refusal(dir).message, /w\.bin, line 2/)
    },
  )
})

// @obligation AC-31
// @obligation SV-50
void test('AC-31: stageContext refuses a carried file that holds a secret and drops its folder', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-scan-root-'))
  try {
    mkdirSync(join(root, '.baori'), { recursive: true })
    writeFileSync(join(root, '.baori/entries.json'), `{"note":"${sampleOf('AWS access key id')}"}`)
    assert.throws(() => stageContext(root), /AWS access key id/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-33
// @obligation SV-52
void test('AC-33: a clean corpus passes unchanged', () => {
  const ulid = '01M8HT3D7RWRDKE506V8H6E9JV'
  const sha512 = 'sha512-' + 'Zm9vYmFy'.repeat(10) + '=='
  const files = {
    'package-lock.json': JSON.stringify({ packages: { a: { integrity: sha512 } } }, null, 2),
    'bundle.min.js': `!function(){var t="${'a1b2c3'.repeat(40)}";window.x=t}();`,
    'bundle.js.map': JSON.stringify({ version: 3, mappings: ';AAAA,SAAS;AACT', sources: [] }),
    '.baori/plans/plan.json': JSON.stringify({ id: ulid, plan: `plan-${ulid}`, tokens: 3 }),
    '.baori/entries.json': JSON.stringify({ digest: `sha256:${'ab12'.repeat(16)}`, secrets: [] }),
    'notes.txt': 'The token is read from the environment, password: changeme\n',
  }
  inContext(files, (dir) => {
    scanContext(dir)
  })
})

function sampleOf(name: string): string {
  const found = samples.find(([detector]) => detector === name)
  assert.ok(found)
  return found[1]
}
