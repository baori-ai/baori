import { mkdtemp } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, relative, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import { createProject } from '../../create/create.js'
import { readDraftFile } from '../../create/draft.js'
import { draftMissing } from '../../create/errors.js'
import { badFlag } from '../../errors/cli.js'
import { sandboxSettingsWriter } from '../../sandbox/writer.js'
import type { CreateSeams } from '../../seams/ai-first.js'
import { gitCommitter } from '../../set-aside/git.js'
import type { Io } from '../io.js'

const usage = 'baori create [folder] --draft <file>'

/** What baori create and npm create baori were told: the folder, and the draft description file. */
export interface CreateFlags {
  readonly folder: string | undefined
  readonly draft: string | undefined
}

/** Reads the flags of baori create. npm create baori passes the same arguments. */
export function createFlagsOf(args: readonly string[]): CreateFlags {
  const options = { draft: { type: 'string' } } as const
  let parsed
  try {
    parsed = parseArgs({ args: [...args], options, allowPositionals: true })
  } catch {
    throw badFlag('baori create takes a folder and --draft <file>', usage)
  }
  const [folder, ...more] = parsed.positionals
  if (more.length > 0) throw badFlag('baori create takes one folder', usage)
  return { folder, draft: parsed.values.draft }
}

/** The real seams: the host sandbox writer, git, the clock and a fresh temp folder. */
export function createSeams(): CreateSeams {
  return {
    sandbox: sandboxSettingsWriter(),
    git: gitCommitter(),
    clock: () => new Date(),
    tempDir: () => mkdtemp(join(tmpdir(), 'baori-create-')),
  }
}

/** How to reach the app from where the person is, quoted when it holds a space. */
function reach(cwd: string, app: string): string {
  const path = relative(cwd, app) || '.'
  return path.includes(' ') ? JSON.stringify(path) : path
}

/** baori create: checks the draft description and writes the project, then says where and what is next. */
export async function createCommand(
  flags: CreateFlags,
  io: Io,
  seams: CreateSeams,
): Promise<number> {
  if (flags.draft === undefined) throw draftMissing('--draft (no file given)')
  const draft = readDraftFile(resolve(io.cwd, flags.draft))
  const target = resolve(io.cwd, flags.folder ?? '.')
  const created = await createProject(target, draft, seams)
  io.out(`Wrote ${String(created.written.length)} files. Your app is in ${created.app}.`)
  io.out(
    `Next: cd ${reach(io.cwd, created.app)}, run npm install, then npx baori dev to open the draft view at 0 of ${String(created.steps)} steps built and tested.`,
  )
  return 0
}
