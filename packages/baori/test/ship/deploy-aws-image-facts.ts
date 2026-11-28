import type { DeploySeams } from '../../src/cli/deploy/deploy-command.js'
import type { deployFlagsOf } from '../../src/cli/deploy/deploy-flags.js'
import type { Project } from './first-policy-support.js'

export const runtimeDigest = `sha256:${'a'.repeat(64)}`
export const agentDigest = `sha256:${'b'.repeat(64)}`
export const localId = `sha256:${'c'.repeat(64)}`
export const repository = '123456789012.dkr.ecr.eu-west-3.amazonaws.com/my-agent'
export const pin = `${repository}@${runtimeDigest}`
export const pushed = `${repository}@${agentDigest}`
/** The release-signed pin bundle the fake Go --print-pin gives beside the pin, with fake payload and signature. */
export const pinBundle = {
  image: pin,
  payload: Buffer.from('fake-pin-payload').toString('base64'),
  signature: Buffer.from('fake-pin-signature').toString('base64'),
}
export const token = 'planted-ecr-token-QUJDREVGR0g'
export const keyBody = 'PLANTEDPRIVATEKEYBODY0123456789'

/** Wraps a planted key body in PEM armour, built from parts so no source line holds a PEM block. */
export const pemOf = (body: string): string =>
  [
    '-----BEGIN ENCRYPTED COSIGN ',
    'PRIVATE',
    ' KEY-----\n',
    body,
    '\n-----END ENCRYPTED COSIGN ',
    'PRIVATE',
    ' KEY-----',
  ].join('')
export const address = 'http://127.0.0.1:8443'

export interface Kit {
  readonly p: Project
  readonly events: string[]
  readonly go: (readonly string[])[]
  readonly builds: { dockerfile: string; context: string }[]
  readonly signed: { payload: string; keyPath: string }[]
  readonly seams: DeploySeams
  readonly flags: ReturnType<typeof deployFlagsOf>
  readonly keyPath: string
  readonly files: { payload: string; signature: string; image: string; key: string }[]
}

export interface Options {
  readonly pushSays?: string
  readonly signFails?: string
  readonly docker?: boolean
  readonly cosign?: boolean
  readonly onDeploy?: (kit: Kit) => void
  readonly target?: string
}

export const answer = (
  fields: Record<string, unknown>,
): { stdout: string; stderr: string; code: number } => ({
  stdout: `${JSON.stringify({ ok: true, step: 'deploy', code: '', message: '', recover: '', digest: 'sha256:dd', ...fields })}\n`,
  stderr: '',
  code: 0,
})
