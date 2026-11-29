import { generateKeyPairSync, sign } from 'node:crypto'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { Signer } from '@baori/contract/signing'

import type { DeploySeams } from '../../packages/baori/src/cli/deploy/deploy-command.js'
import type { Io } from '../../packages/baori/src/cli/io.js'

const presencePair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
export const address = 'http://127.0.0.1:8443'
export const localId = `sha256:${'c'.repeat(64)}`

/** A project folder with its presence public key, and every line a run printed. */
export interface Project {
  readonly root: string
  readonly keyFile: string
  readonly io: Io & { readonly lines: string[]; readonly errors: string[] }
  readonly drop: () => void
}

export function project(): Project {
  const root = mkdtempSync(join(tmpdir(), 'baori-deploy-clouds-'))
  const keyFile = join(root, 'presence.pub')
  writeFileSync(keyFile, presencePair.publicKey.export({ type: 'spki', format: 'pem' }))
  const lines: string[] = []
  const errors: string[] = []
  const io = {
    cwd: root,
    lines,
    errors,
    out: (l: string) => void lines.push(l),
    err: (l: string) => void errors.push(l),
  }
  return {
    root,
    keyFile,
    io,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** The presence helper and the runtime that takes the first policy, as stand-ins that ask nobody. */
export function firstPolicyFakes(): DeploySeams {
  const signer = (keyid: string): Signer => ({
    keyid,
    scheme: 'ecdsa-p256-sha256',
    presence: true,
    sign: (pae) =>
      Promise.resolve(
        new Uint8Array(sign('sha256', pae, { key: presencePair.privateKey, dsaEncoding: 'der' })),
      ),
  })
  return {
    presence: (key) => Promise.resolve(signer(key.keyid)),
    clock: () => new Date('2026-11-28T10:00:00Z'),
    random: (size) => new Uint8Array(size).fill(3),
    fetch: () => Promise.resolve(new Response('', { status: 201 })),
  }
}

/** One successful answer line of the Go deploy, with the fields the step gives. */
export const answer = (
  fields: Record<string, unknown>,
): { stdout: string; stderr: string; code: number } => ({
  stdout: `${JSON.stringify({ ok: true, step: 'deploy', code: '', message: '', recover: '', digest: '', ...fields })}\n`,
  stderr: '',
  code: 0,
})

/** A refusal of the Go deploy at its first step, saying the message it was given. */
export function refused(message: string): { stdout: string; stderr: string; code: number } {
  const line = { ok: false, step: 'reach the target', code: 'deploy-access-missing', message }
  return {
    stdout: `${JSON.stringify({ ...line, recover: 'Fix it.' })}\n`,
    stderr: message,
    code: 1,
  }
}
