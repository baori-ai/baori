import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { checkStricter, type CryptoSetting, type StricterResult } from '@baori/contract/crypto'

import { withEnvironment } from '../../config.js'
import { connectionsInConfig } from '../../errors/config/connections.js'
import { configNotData, configReadsEnv } from '../../errors/config/project.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { notJson } from '../../worker/fakehost/json-value.js'
import { disclosureWords } from '../disclosure/settle.js'
import { deadlinesOf } from './deadlines.js'
import { parkThresholdOf, profileOf, runFolderDaysOf } from './park-threshold.js'

export const projectConfigFile = 'baori.config.ts'

/**
 * An environment that holds nothing and remembers each name the file itself reads from it. A read
 * by Node's module loader, called from no line of the file, is not the file's.
 */
function watchedEnvironment(file: string): { env: NodeJS.ProcessEnv; read: Set<string> } {
  const read = new Set<string>()
  const url = pathToFileURL(file).href
  const own = fileURLToPath(import.meta.url)
  const note = (name: string | symbol): void => {
    const frames = (new Error().stack ?? '').split('\n').slice(1)
    const passed = (frame: string): boolean =>
      frame.includes(own) || frame.includes(import.meta.url) || frame.endsWith('(<anonymous>)')
    const caller = frames.find((frame) => !passed(frame))
    const fromFile = caller !== undefined && (caller.includes(url) || caller.includes(file))
    if (typeof name === 'string' && fromFile) read.add(name)
  }
  const env = new Proxy<NodeJS.ProcessEnv>(
    {},
    {
      get: (_, name) => {
        note(name)
        return undefined
      },
      has: (_, name) => {
        note(name)
        return false
      },
      ownKeys: () => {
        note('(every name, by listing them)')
        return []
      },
    },
  )
  return { env, read }
}

/** The checked setting as plan.json `crypto` carries it. */
export type PlanCrypto = NonNullable<StricterResult['compiled']>

/** One sentence for the first weaker line, with what is allowed. */
function sentenceOf(result: StricterResult): string {
  const first = result.refusals[0]
  const allowed = first === undefined ? '' : ` Allowed: ${first.allowed}.`
  return `baori.config.ts: ${first?.sentence ?? 'the crypto setting is weaker.'}${allowed}`
}

/**
 * The stricter crypto setting baori.config.ts carries, checked and ready for plan.json `crypto`, or none.
 * A weaker value stops the build with one sentence naming the line and the allowed values.
 */
export function cryptoOf(
  config: BaoriConfig | undefined,
  check: (setting: CryptoSetting) => StricterResult = (setting) => checkStricter(setting),
): PlanCrypto | undefined {
  const value: unknown = config?.crypto
  if (value === undefined) return undefined
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('baori.config.ts sets crypto, but it is not a setting object.')
  }
  const result = check(value)
  if (!result.ok) throw new Error(sentenceOf(result))
  const compiled = result.compiled ?? {}
  return Object.keys(compiled).length === 0 ? undefined : compiled
}

/**
 * Reads baori.config.ts in this sealed child with no environment, and gives its config export as
 * checked JSON. A read of any environment variable stops the build naming it, so the file can
 * never give this child another value than it would give anywhere else.
 */
export async function readProjectConfig(root: string): Promise<BaoriConfig | undefined> {
  const file = join(root, projectConfigFile)
  if (!existsSync(file)) return undefined
  const watched = watchedEnvironment(file)
  const loaded = await withEnvironment(
    watched.env,
    async () => (await import(pathToFileURL(file).href)) as { readonly config?: unknown },
  )
  if (watched.read.size > 0) throw configReadsEnv([...watched.read])
  const config = loaded.config ?? {}
  const why = notJson(config)
  if (why !== undefined) throw configNotData(why)
  if (typeof config !== 'object' || Array.isArray(config)) {
    throw configNotData('it is not an object')
  }
  if ('connections' in config) throw connectionsInConfig()
  const read = JSON.parse(JSON.stringify(config)) as BaoriConfig
  deadlinesOf(read)
  parkThresholdOf(read)
  profileOf(read)
  runFolderDaysOf(read)
  cryptoOf(read)
  disclosureWords(read)
  return read
}
