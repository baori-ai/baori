import { tmpdir } from 'node:os'

import type { CatalogCode } from '../../src/index.js'
import { deployCommand } from '../../src/cli/deploy/deploy-command.js'
import type { DeployFlags } from '../../src/cli/deploy/deploy-flags.js'
import { keep } from '../cli-support.js'

const io = keep(tmpdir())
const flags = (more: Partial<DeployFlags>): DeployFlags => ({
  environment: 'production',
  estimate: false,
  ...more,
})

/** The catalog cases of baori deploy. */
export const deployCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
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
    'deploy-step-failed',
    'a deploy the Go command refuses',
    (): Promise<unknown> =>
      deployCommand(flags({ target: 'server', key: 'k.pub' }), io, {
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
]
