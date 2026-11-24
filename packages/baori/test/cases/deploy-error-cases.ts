import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { CatalogCode } from '../../src/index.js'
import { deployCommand } from '../../src/cli/deploy/deploy-command.js'
import type { DeployFlags } from '../../src/cli/deploy/deploy-flags.js'
import { shipCommand } from '../../src/cli/ship/ship-command.js'
import { payloadOf } from '../../src/cli/ship/simple-signing.js'
import { step } from '../../src/cli/ship/steps.js'
import { keep } from '../cli-support.js'

const digest = `sha256:${'cd'.repeat(32)}`
const io = keep(tmpdir())
const noGuard = (): Promise<string> => Promise.reject(new Error('no guard'))
const flags = (more: Partial<DeployFlags>): DeployFlags => ({
  environment: 'production',
  rollback: false,
  estimate: false,
  ...more,
})

function signedFiles(
  payload = payloadOf('shop', digest),
  signature = '{"base64Signature":"c2ln"}',
): { payload: string; signature: string } {
  const folder = mkdtempSync(join(tmpdir(), 'baori-deploy-case-'))
  const files = { payload: join(folder, 'payload.json'), signature: join(folder, 'bundle') }
  writeFileSync(files.payload, payload)
  writeFileSync(files.signature, signature)
  return files
}

const signedImage = (files = signedFiles()): DeployFlags =>
  flags({ target: 'server', key: 'k.pub', image: `shop@${digest}`, ...files })

/** The catalog cases of baori ship and baori deploy. */
export const deployCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'ship-no-sign-key',
    'baori ship with no --sign-key',
    (): Promise<unknown> =>
      shipCommand({ dryRun: true, environment: 'staging' }, io, { buildGuard: noGuard }),
  ],
  [
    'ship-no-egret',
    'baori ship with no Egret address or key',
    (): Promise<unknown> =>
      shipCommand({ dryRun: false, environment: 'staging', signKey: 'k' }, io, {
        buildGuard: noGuard,
        env: () => undefined,
      }),
  ],
  [
    'ship-step-failed',
    'a ship step that fails',
    (): Promise<unknown> =>
      step({ name: 'sign', recover: 'Check the key.', secrets: [] }, () =>
        Promise.reject(new Error('cosign is not on your PATH')),
      ),
  ],
  [
    'deploy-no-target',
    'baori deploy with no --target',
    (): Promise<unknown> => deployCommand(flags({}), io),
  ],
  [
    'deploy-key-unset',
    'baori deploy with no --key',
    (): Promise<unknown> => deployCommand(flags({ target: 'server' }), io),
  ],
  [
    'deploy-tag-only',
    'baori deploy of an image named by tag only',
    (): Promise<unknown> =>
      deployCommand(flags({ target: 'server', key: 'k.pub', image: 'shop:latest' }), io),
  ],
  [
    'deploy-unsigned',
    'baori deploy of an image with no payload and signature',
    (): Promise<unknown> =>
      deployCommand(flags({ target: 'server', key: 'k.pub', image: `shop@${digest}` }), io),
  ],
  [
    'deploy-wrong-key',
    'baori deploy of an image signed with another key',
    (): Promise<unknown> =>
      deployCommand(
        flags({ target: 'server', key: 'k.pub', image: `shop@${digest}`, ...signedFiles() }),
        io,
        { verifyImage: () => Promise.resolve(false) },
      ),
  ],
  [
    'deploy-step-failed',
    'a deploy the Go command refuses',
    (): Promise<unknown> =>
      deployCommand(flags({ target: 'server', key: 'k.pub', rollback: true }), io, {
        runDeploy: () =>
          Promise.resolve({
            stdout:
              '{"ok":false,"step":"deploy","code":"deploy-failed","message":"nothing kept","recover":"Deploy by digest."}',
            stderr: '',
            code: 2,
          }),
      }),
  ],
  [
    'deploy-aws-state',
    'baori deploy --target aws with --state',
    (): Promise<unknown> =>
      deployCommand(
        flags({
          target: 'aws',
          key: 'k.pub',
          estimate: true,
          account: '1',
          region: 'r',
          state: 's',
        }),
        io,
      ),
  ],
  [
    'deploy-flag-for-target',
    'baori deploy --target aws with no --account',
    (): Promise<unknown> =>
      deployCommand(flags({ target: 'aws', key: 'k.pub', estimate: true, region: 'r' }), io),
  ],
  [
    'deploy-signature-unreadable',
    'baori deploy with a signature that is no bundle and no base64 signature',
    (): Promise<unknown> =>
      deployCommand(signedImage(signedFiles(undefined, '{"signature":1}')), io, {
        verifyImage: () => Promise.resolve(true),
      }),
  ],
  [
    'deploy-payload-digest',
    'baori deploy with a payload naming another digest',
    (): Promise<unknown> =>
      deployCommand(signedImage(signedFiles(payloadOf('shop', `sha256:${'ab'.repeat(32)}`))), io, {
        verifyImage: () => Promise.resolve(true),
      }),
  ],
  [
    'deploy-cosign-failed',
    'baori deploy where cosign cannot be run',
    (): Promise<unknown> =>
      deployCommand(signedImage(), io, {
        verifyImage: () => Promise.reject(new Error('spawn cosign ENOENT')),
      }),
  ],
]
