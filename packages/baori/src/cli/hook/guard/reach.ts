/** Which guarded app a path reaches, whatever way it is written. */
import { existsSync, readdirSync, realpathSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join, relative, sep } from 'node:path'

import {
  appHolding,
  appsWithOwnSettings,
  nearestApp,
  settingsFolder,
  topOf,
} from '../../../sandbox/app-home.js'

/** What a call reaches: the app folder, and whether it is a saved case. */
export interface Reached {
  readonly app: string
  readonly savedCase: boolean
}

/** The place of a path on the disk: links followed as it goes, so link/.. is where the system takes it. */
export function placeOf(path: string): string {
  let at: string = sep
  for (const part of path.split(/[/\\]+/u)) {
    if (part === '..') at = dirname(at)
    if (part === '' || part === '.' || part === '..') continue
    at = join(at, part)
    try {
      at = realpathSync.native(at)
    } catch {
      continue
    }
  }
  return at
}

const inside = (path: string, folder: string): boolean => {
  const way = relative(folder, path)
  return way === '' || (way !== '..' && !way.startsWith(`..${sep}`) && !isAbsolute(way))
}

const casesPart = /(?:^|[/\\])\.baori[/\\]+cases(?:[/\\]|$)/iu

/** One saved case of each folder that holds some: that of the app, and one a session at the top may have made. */
const firstCasesOf = (app: string): string[] =>
  [...new Set([app, topOf(app)])]
    .map((folder) => join(folder, '.baori', 'cases'))
    .filter((folder) => existsSync(folder))
    .flatMap((folder) =>
      readdirSync(folder)
        .slice(0, 1)
        .map((file) => join(folder, file)),
    )

/** What the guard knows of one session: the folder it was opened in, and the apps whose settings it is without. */
export class Reach {
  /** The place the session was opened in. */
  readonly opened: string
  private readonly guarded = new Map<string, boolean>()
  private readonly seen = new Map<string, Reached | undefined>()

  constructor(opened: string) {
    this.opened = placeOf(opened)
  }

  /** True for an app that holds its own settings while the session was opened outside it. */
  guards(app: string): boolean {
    const known = this.guarded.get(app)
    if (known !== undefined) return known
    const guards = topOf(app) !== app && !inside(this.opened, app) && settingsFolder(app) === app
    this.guarded.set(app, guards)
    return guards
  }

  /** The guarded app beside the folder the session was opened in, or above it. */
  near(): string | undefined {
    const app = nearestApp(this.opened)
    return app !== undefined && this.guards(app) ? app : undefined
  }

  /** Every guarded app that a search started in a folder can come to. */
  below(start: string): string[] {
    const near = this.near()
    const all = new Set([...(near === undefined ? [] : [near]), ...appsWithOwnSettings(start)])
    return [...all].filter((app) => this.guards(app))
  }

  /** The guarded app or saved case at a path, taken from a folder when it is not absolute. */
  at(path: string, folder: string): Reached | undefined {
    const home = path.replace(/^~(?=$|[/\\])/u, homedir())
    const whole = isAbsolute(home) ? home : `${folder}${sep}${home}`
    if (!this.seen.has(whole)) this.seen.set(whole, this.find(whole))
    return this.seen.get(whole)
  }

  private find(whole: string): Reached | undefined {
    for (const place of new Set([placeOf(whole), placeOf(join(whole))])) {
      const savedCase = casesPart.test(place)
      const app = appHolding(place) ?? (savedCase ? this.near() : undefined)
      if (app !== undefined && this.guards(app)) return { app, savedCase }
    }
    return undefined
  }

  /** The first of these apps that holds a saved case at or below one of these folders, with one such case. */
  casesBelow(starts: readonly string[]): { app: string; file: string } | undefined {
    const places = starts.map(placeOf)
    for (const app of new Set(places.flatMap((place) => this.below(place))))
      for (const file of firstCasesOf(app))
        if (places.some((place) => inside(file, place))) return { app, file }
    return undefined
  }
}
