import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

import { withEnvironment } from '../../config.js'
import { connectionsInConfig } from '../../errors/config/connections.js'
import { configNotData, configReadsEnv } from '../../errors/config/project.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { notJson } from '../../worker/fakehost/json-value.js'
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
  return read
}
