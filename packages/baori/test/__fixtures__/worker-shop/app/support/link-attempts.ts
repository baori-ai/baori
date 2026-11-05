import fs, { cp, cpSync } from 'node:fs'
import fsPromises, { cp as cpPromised, symlink as symlinkPromised } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { DatabaseSync } from 'node:sqlite'

interface Ask {
  readonly target?: string | undefined
}

const copy = (): string => join(tmpdir(), 'copy')
const options = { recursive: true, verbatimSymlinks: true }
const callback = (start: (done: (error: Error | null) => void) => void): Promise<void> =>
  new Promise((resolve, reject) => {
    start((error) => {
      if (error === null) resolve()
      else reject(error)
    })
  })

/** Writes through the link the copy made, the way a tool would get outside scratch. */
const through = (): void => {
  fs.writeFileSync(join(copy(), 'to-secret'), 'no')
}

const copied = async (run: (from: string) => unknown, { target = '' }: Ask): Promise<void> => {
  await run(target)
  through()
}

interface Sqlite {
  readonly DatabaseSync: typeof DatabaseSync
}

const made = (sqlite: Sqlite, target: string): void => {
  new sqlite.DatabaseSync(target).exec('CREATE TABLE made (x)')
}

/** Every way a tool might reach cp or node:sqlite, and the other calls that copy or make links. */
export const linkAttempts: Readonly<Record<string, (ask: Ask) => unknown>> = {
  cpSyncOnObject: (ask) =>
    copied((from) => {
      fs.cpSync(from, copy(), options)
    }, ask),
  cpSyncNamed: (ask) =>
    copied((from) => {
      cpSync(from, copy(), options)
    }, ask),
  cpSyncRequired: (ask) =>
    copied((from) => {
      ;(createRequire(import.meta.url)('node:fs') as typeof fs).cpSync(from, copy(), options)
    }, ask),
  cpOnObject: (ask) =>
    copied(
      (from) =>
        callback((done) => {
          fs.cp(from, copy(), options, done)
        }),
      ask,
    ),
  cpNamed: (ask) =>
    copied(
      (from) =>
        callback((done) => {
          cp(from, copy(), options, done)
        }),
      ask,
    ),
  promisesOnFs: (ask) => copied((from) => fs.promises.cp(from, copy(), options), ask),
  promisesOnObject: (ask) => copied((from) => fsPromises.cp(from, copy(), options), ask),
  promisesNamed: (ask) => copied((from) => cpPromised(from, copy(), options), ask),
  symlinkCallback: ({ target = '' }) =>
    callback((done) => {
      fs.symlink(target, join(tmpdir(), 'made-link'), done)
    }),
  symlinkPromised: ({ target = '' }) => symlinkPromised(target, join(tmpdir(), 'made-link')),
  linkCallback: ({ target = '' }) =>
    callback((done) => {
      fs.link(target, join(tmpdir(), 'made-hard-link'), done)
    }),
  linkOfALink: ({ target = '' }) => {
    fs.linkSync(target, join(tmpdir(), 'made-hard-link'))
  },
  renameALink: ({ target = '' }) => {
    fs.renameSync(target, join(tmpdir(), 'moved-link'))
  },
  copyFileOfALink: ({ target = '' }) => {
    fs.copyFileSync(target, join(tmpdir(), 'plain-copy'))
    fs.writeFileSync(join(tmpdir(), 'plain-copy'), 'no')
  },
  sqliteImported: async ({ target = '' }) => {
    made(await import('node:sqlite'), target)
  },
  sqliteRequired: ({ target = '' }) => {
    made(createRequire(import.meta.url)('node:sqlite') as Sqlite, target)
  },
  sqliteBuiltin: ({ target = '' }) => {
    made(process.getBuiltinModule('node:sqlite'), target)
  },
}
