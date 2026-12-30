import type { CatalogCode } from '../src/index.js'
import { resolveConnection } from '../src/connections/resolve.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { within } from './config-support.js'
import { compileDesk } from './grant-support.js'
import { compile } from './__fixtures__/compile.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const unreachable = async (): Promise<void> => {
  await Promise.resolve()
  resolveConnection('shop')
}

const leftover = (): Promise<unknown> =>
  within(
    {
      'app/.keep': '',
      'baori.config.ts': `export const config = { connections: { shop: { tools: [], hosts: [] } } }\n`,
    },
    (root) => runConfig(root),
  )

const projectConfig = (source: string) => (): Promise<unknown> =>
  within({ 'app/.keep': '', 'baori.config.ts': source }, (root) => runConfig(root))

export const grantCases: readonly Case[] = [
  [
    'connection-not-granted',
    'a tool on a connection the agent does not grant',
    (): Promise<unknown> =>
      compileDesk({ tools: [{ name: 'LookupOrder', connection: 'shop' }], grants: [] }),
  ],
  [
    'connection-undeclared',
    'a tool on a connection config/ does not declare',
    (): Promise<unknown> => compileDesk({ tools: [{ name: 'LookupOrder', connection: 'ghost' }] }),
  ],
  [
    'connection-call',
    'a this.connection() call with no declaration',
    (): Promise<unknown> =>
      compileDesk({ tools: [{ name: 'LookupOrder', body: "return this.connection('shop')" }] }),
  ],
  ['connection-unreachable', 'this.connection() outside a running tool', unreachable],
  ['connections-in-config', 'a connections block left in baori.config.ts (AC-17)', leftover],
  [
    'config-reads-env',
    'a baori.config.ts that reads the environment (AC-19)',
    projectConfig('export const config = { namespace: process.env.SOME_NAME }\n'),
  ],
  [
    'config-not-data',
    'a config export that is not plain data',
    projectConfig('export const config = { namespace: new Date(0) }\n'),
  ],
  [
    'config-bad-deadline',
    'a deadline in baori.config.ts that is no duration',
    projectConfig("export const config = { deadlines: { slowTool: 'two hours' } }\n"),
  ],
  [
    'config-bad-park-threshold',
    'AC-66: a park threshold in baori.config.ts that is no positive whole number',
    projectConfig('export const config = { parkThresholdSeconds: 1.5 }\n'),
  ],
  [
    'config-bad-profile',
    'a time profile in baori.config.ts that is no profile',
    projectConfig("export const config = { profile: 'fast' }\n"),
  ],
  [
    'config-bad-disclosure',
    'AC-134: a rewording of the AI sentence in baori.config.ts that is blank',
    projectConfig("export const config = { disclosure: { en: ' ' } }\n"),
  ],
  [
    'config-bad-run-folder-days',
    'run folder days in baori.config.ts that are no positive whole number',
    projectConfig('export const config = { runFolderDays: 0 }\n'),
  ],
  [
    'model-mode-breaks-live',
    'AC-50: a callback mode on an AI step whose output is public',
    (): Promise<unknown> => compile('flows/modes/modes.ts', 'OpenCallback'),
  ],
  [
    'model-mode-batch-not-built',
    'AC-52: a batch mode before batch jobs are built',
    (): Promise<unknown> => compile('flows/modes/modes.ts', 'Batched'),
  ],
  [
    'within-not-slow',
    'a within on a quick tool line',
    (): Promise<unknown> => compile('flows/slow.ts', 'QuickWithin'),
  ],
  [
    'check-back-not-slow',
    'a check-back on a quick tool',
    (): Promise<unknown> => compile('flows/slow.ts', 'QuickChecked'),
  ],
  [
    'check-back-too-short',
    'a check-back under one minute',
    (): Promise<unknown> => compile('flows/slow.ts', 'CheckedTooOften'),
  ],
]
