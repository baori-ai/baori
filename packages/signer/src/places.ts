/**
 * Where the signers look on the laptop: the home a test key lives under, and whether a path sits inside the project
 * folder once every symbolic link of it and of the project is resolved.
 */
import { homedir } from 'node:os'
import { realpath } from 'node:fs/promises'
import { basename, dirname, isAbsolute, join, relative, sep } from 'node:path'

import { environmentValue } from './config.ts'

/** The parts of the laptop a signer reads: the home folder, the environment and the operating system. */
export interface Laptop {
  readonly home: string
  readonly env: (name: string) => string | undefined
  readonly platform: NodeJS.Platform
  /** The user besides the administrator who may own the installed helper: nobody, except in a test. */
  readonly programsOwner?: number
}

/** This laptop: the person's home folder, this process's environment and its operating system. */
export const thisLaptop = (): Laptop => ({
  home: homedir(),
  env: environmentValue,
  platform: process.platform,
})

const projectIdPattern = /^P-[0-7][0-9A-HJKMNP-TV-Z]{25}$/

/**
 * The test key file of a project: ${XDG_CONFIG_HOME or ~/.config}/baori/keys/<project-id>/test-key.pem. A relative
 * XDG_CONFIG_HOME is ignored, as the XDG rules ask. Refuses an id that is not P- and an uppercase ULID, so the path
 * never leaves the keys folder.
 */
export function testKeyPath(projectId: string, laptop: Laptop): string {
  if (!projectIdPattern.test(projectId))
    throw new Error(
      'The project id is not P- and an uppercase ULID. Check .baori/pinned/project.json, then sign again.',
    )
  const named = laptop.env('XDG_CONFIG_HOME')
  const config = named !== undefined && isAbsolute(named) ? named : join(laptop.home, '.config')
  return join(config, 'baori', 'keys', projectId, 'test-key.pem')
}

const resolvedFrom = async (path: string): Promise<string> => {
  try {
    return await realpath(path)
  } catch {
    const parent = dirname(path)
    if (parent === path) return path
    return join(await resolvedFrom(parent), basename(path))
  }
}

/** Whether a path, with its links resolved as far as it exists, is the project folder or inside it. */
export async function insideProject(path: string, root: string): Promise<boolean> {
  const project = await resolvedFrom(root)
  const target = await resolvedFrom(path)
  const way = relative(project, target)
  return way !== '..' && !way.startsWith(`..${sep}`) && !isAbsolute(way)
}
