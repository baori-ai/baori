import { env, type CatalogCode } from '../src/index.js'
import { checkEnvIgnored } from '../src/cli/build/gitignore.js'
import { doctorReport } from '../src/cli/doctor/doctor-report.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { gitRepo } from './cli-support.js'
import { connectionsFile, within } from './config-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const config = (files: Readonly<Record<string, string>>) => () =>
  within(files, (root) => runConfig(root))

const one = (body: string) => config({ 'config/connections.ts': connectionsFile(body) })

const outside = async (): Promise<void> => {
  await Promise.resolve()
  env('SHOP_KEY')
}

const doctorIn = (files: Readonly<Record<string, string>>) => (): Promise<unknown> =>
  within(files, async (root) => {
    await Promise.resolve()
    return doctorReport({ root, mode: 'live', environment: {} })
  })

export const configCases: readonly Case[] = [
  ['env-outside-config', 'env() read outside config/', outside],
  [
    'env-bad-key',
    'an env key in lower case',
    one(`{ a: { driver: 'http', hosts: ['a.example'], token: env('key') } }`),
  ],
  [
    'config-file-failed',
    'a config file that throws',
    config({ 'config/app.ts': `throw new Error('broken')\n` }),
  ],
  ['connection-bad-name', 'a connection named in capitals', one(`{ Shop: { driver: 'fakes' } }`)],
  ['connection-unknown-driver', 'a driver Baori does not know', one(`{ s3: { driver: 's3' } }`)],
  [
    'connection-bad-setting',
    'a setting the driver does not take',
    one(`{ shop: { driver: 'fakes', region: 'eu' } }`),
  ],
  ['connection-no-hosts', 'an http connection with no hosts', one(`{ api: { driver: 'http' } }`)],
  [
    'connection-bad-host',
    'a wildcard host',
    one(`{ api: { driver: 'http', hosts: ['*.example'] } }`),
  ],
  [
    'connection-tools-list',
    'a tools list left on a connection (AC-21)',
    one(`{ shop: { driver: 'fakes', tools: ['lookup-order'] } }`),
  ],
  [
    'connections-both-forms',
    'config/connections.ts beside config/connections/ (AC-20)',
    config({
      'config/connections.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
      'config/connections/payments.ts': connectionsFile(`{ payments: { driver: 'fakes' } }`),
    }),
  ],
  [
    'connection-duplicate',
    'two files naming the same connection (AC-20)',
    config({
      'config/connections/a.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
      'config/connections/b.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`),
    }),
  ],
  [
    'connection-file-shape',
    'a connections folder file with two connections',
    config({
      'config/connections/a.ts': connectionsFile(
        `{ a: { driver: 'fakes' }, b: { driver: 'fakes' } }`,
      ),
    }),
  ],
  [
    'connection-misplaced',
    'defineConnections outside the connections file',
    config({ 'config/app.ts': connectionsFile(`{ shop: { driver: 'fakes' } }`) }),
  ],
  [
    'env-not-ignored',
    'a .env the .gitignore does not list (AC-22)',
    (): Promise<void> =>
      within({ '.env': '', '.gitignore': '.baori/\n.env\n!.env\n' }, async (root) => {
        await Promise.resolve()
        gitRepo(root)
        checkEnvIgnored(root)
      }),
  ],
  ['doctor-no-build', 'doctor before any build', doctorIn({})],
  [
    'doctor-bad-file',
    'doctor over a broken connections file',
    doctorIn({ '.baori/connections.json': '{' }),
  ],
]
