// @obligation AC-119
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

const root = join(import.meta.dirname, '..')
const scratch = mkdtempSync(join(tmpdir(), 'presence-signatures-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

void test('AC-119: a Mac installer passes only when the Apple team named in the repository signed it', async () => {
  const { checkSigned } = (await import(join(root, 'scripts/presence/check.mjs'))) as {
    checkSigned: (file: string, by?: { team?: string }) => void
  }
  const folder = mkdtempSync(join(scratch, 'team-'))
  const said = (lines: readonly string[]) => {
    const text = ['Package "a.pkg":', ...lines].join('\n')
    writeFileSync(join(folder, 'pkgutil'), `#!/bin/sh\ncat <<'END'\n${text}\nEND\n`, {
      mode: 0o755,
    })
  }
  const signed = '   Status: signed by a developer certificate issued by Apple for distribution'
  const notarised = '   Notarization: trusted by the Apple notary service'
  const chain = (name: string) => [
    '   Certificate Chain:',
    `    1. ${name}`,
    '       Expires: 2031-02-01',
  ]
  const own = 'Developer ID Installer: Baori B.V. (AB12CD34EF)'
  const team = join(folder, 'release-team')
  writeFileSync(team, 'AB12CD34EF\n')
  const path = process.env.PATH
  process.env.PATH = `${folder}:${path ?? ''}`
  try {
    said([signed, notarised, ...chain(own)])
    checkSigned('a.pkg', { team })
    const refused = (named = team) => {
      assert.throws(() => {
        checkSigned('a.pkg', { team: named })
      }, /a\.pkg has no right signature, so it is not published/u)
    }
    refused(join(folder, 'nobody'))
    const empty = join(folder, 'empty')
    writeFileSync(empty, '\n')
    refused(empty)
    const others = [
      'Developer ID Installer: Somebody Else (ZZ99ZZ99ZZ)',
      'Developer ID Installer: Baori B.V. (AB12CD34EF) (ZZ99ZZ99ZZ)',
      'Developer ID Application: Baori B.V. (AB12CD34EF)',
    ]
    for (const other of others) {
      said([signed, notarised, ...chain(other), `    2. ${own}`])
      refused()
    }
    said([signed, ...chain(own)])
    refused()
  } finally {
    process.env.PATH = path
  }
  assert.throws(
    () => {
      checkSigned('a.pkg')
    },
    /not published/u,
    'no team is named in the repository until the owner names one',
  )
})

void test('AC-119: a Linux program passes only with the signature of a named signer over its own bytes', async () => {
  const { checkSigned } = (await import(join(root, 'scripts/presence/check.mjs'))) as {
    checkSigned: (file: string, by?: { signers?: string }) => void
  }
  const folder = mkdtempSync(join(scratch, 'signed-'))
  const keyOf = (name: string): string => {
    const key = join(folder, name)
    execFileSync('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', name, '-f', key])
    return key
  }
  const file = join(folder, 'program')
  writeFileSync(file, 'the program')
  const own = keyOf('own')
  const signers = join(folder, 'signers')
  writeFileSync(signers, `release@baori ${readFileSync(`${own}.pub`, 'utf8')}`)
  const sign = (key: string, purpose: string): void => {
    rmSync(`${file}.sig`, { force: true })
    execFileSync('ssh-keygen', ['-Y', 'sign', '-f', key, '-n', purpose, file], { stdio: 'ignore' })
  }
  const purpose = 'baori-presence-helper'
  sign(own, purpose)
  checkSigned(file, { signers })
  assert.throws(() => {
    checkSigned(file, { signers: join(folder, 'nobody') })
  }, /not published/u)
  sign(keyOf('other'), purpose)
  assert.throws(() => {
    checkSigned(file, { signers })
  }, /not published/u)
  sign(own, 'another-purpose')
  assert.throws(() => {
    checkSigned(file, { signers })
  }, /not published/u)
  sign(own, purpose)
  writeFileSync(file, 'other bytes')
  assert.throws(() => {
    checkSigned(file, { signers })
  }, /not published/u)
})
