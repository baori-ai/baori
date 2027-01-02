import { mkdtemp } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, relative, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import { addBundleToEarlierProject, createProject, isBaoriProject } from '../../create/create.js'
import { readDraftFile } from '../../create/draft.js'
import { flagsBoth, nothingGiven } from '../../create/errors.js'
import { refuseInsideProject } from '../../create/settings-home.js'
import { copyExample, shippedExamples } from '../../create/example/examples.js'
import { badFlag } from '../../errors/cli.js'
import { sandboxGate } from '../../sandbox/gate.js'
import { sandboxSettingsWriter } from '../../sandbox/writer.js'
import type { CreateSeams } from '../../seams/ai-first.js'
import { gitCommitter } from '../../set-aside/git.js'
import type { Io } from '../io.js'
import { hookSentence, openSentences } from './after-create.js'

/** The usage of baori create, for its refusals and its help. */
export const usage = 'baori create [folder] --draft <file> | --example <name>'

/** What baori create and npm create baori were told: the folder, the draft description file or a shipped example. */
export interface CreateFlags {
  readonly folder: string | undefined
  readonly draft: string | undefined
  readonly example?: string | undefined
  /** Set by npm create baori when it was given no flag: make the first example instead of refusing. */
  readonly starter?: boolean
}

/** Reads the flags of baori create. npm create baori passes the same arguments. */
export function createFlagsOf(args: readonly string[]): CreateFlags {
  const options = {
    draft: { type: 'string' },
    example: { type: 'string' },
    starter: { type: 'boolean' },
  } as const
  let parsed
  try {
    parsed = parseArgs({ args: [...args], options, allowPositionals: true })
  } catch {
    throw badFlag('baori create takes a folder and --draft <file> or --example <name>', usage)
  }
  const [folder, ...more] = parsed.positionals
  if (more.length > 0)
    throw badFlag(
      `baori create takes one folder, and it was given ${[folder, ...more].join(', ')}. With npm create, put -- before the flags: npm create baori my-app -- --example support-triage`,
      usage,
    )
  const { draft, example, starter } = parsed.values
  if (starter === true) return { folder, draft, starter }
  return example === undefined ? { folder, draft } : { folder, draft, example }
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
  if (flags.example !== undefined && flags.draft !== undefined) throw flagsBoth()
  refuseInsideProject(resolve(io.cwd, flags.folder ?? '.'))
  if (flags.starter === true) return startWithExample(flags.folder, io)
  if (flags.example !== undefined) return createFromExample(flags.example, flags.folder, io)
  if (flags.draft === undefined) return rerunWithoutDraft(resolve(io.cwd, flags.folder ?? '.'), io)
  return createFromDraft(resolve(io.cwd, flags.draft), resolve(io.cwd, flags.folder ?? '.'), {
    io,
    seams,
  })
}

/** Writes the project of a draft, runs the sandbox gate where its settings are and says what is next. */
async function createFromDraft(
  file: string,
  target: string,
  { io, seams }: { readonly io: Io; readonly seams: CreateSeams },
): Promise<number> {
  const draft = readDraftFile(file)
  const created = await createProject(target, draft, seams)
  if (created.bundleOnly === true) {
    io.out(
      `Added ${created.written.join(', ')} to the Baori project in ${target} so Paqad runs under Baori's name; no other file changed.`,
    )
    return 0
  }
  io.out(`Wrote ${String(created.written.length)} files. Your app is in ${created.app}.`)
  io.out(
    `Next: cd ${reach(io.cwd, created.app)}, run npm install, then npx baori dev to open the draft view at 0 of ${String(created.steps)} steps built and tested.`,
  )
  hookSentence(created.hook, io)
  if (created.settingsInApp === true) openSentences(created.app, io)
  const settings = created.settingsInApp === true ? created.app : created.root
  const gate = await sandboxGate(settings, seams.sandbox, io)
  if (gate !== 0)
    io.err(
      'Your project is written and nothing was removed. Fix the sandbox, then run baori sandbox:check to confirm it.',
    )
  return gate
}

/** baori create with no --draft: only an earlier Baori project can be topped up; anything else needs a draft. */
function rerunWithoutDraft(target: string, io: Io): number {
  const added = addBundleToEarlierProject(target)
  if (added === undefined) throw nothingGiven(shippedExamples())
  io.out(
    added.unchanged === true
      ? `The Baori project in ${target} already has .paqad/configs/bundle.yaml; nothing changed.`
      : `Added ${added.written.join(', ')} to the Baori project in ${target} so Paqad runs under Baori's name; no other file changed.`,
  )
  return 0
}

const firstExample = 'support-triage'

/**
 * npm create baori with no flag: a new person has no draft yet, so it makes the first example, in the folder they
 * named or in one of its own name. A folder that is an earlier Baori project is only topped up, as by baori create.
 */
async function startWithExample(folder: string | undefined, io: Io): Promise<number> {
  const target = resolve(io.cwd, folder ?? '.')
  if (isBaoriProject(target)) return rerunWithoutDraft(target, io)
  const others = shippedExamples().filter((name) => name !== firstExample)
  io.out(
    `No description was given, so this uses the ${firstExample} example. The others are ${others.join(', ')}: npm create baori my-app -- --example <name>. To start from your own description: npm create baori my-app -- --draft <file>.`,
  )
  return createFromExample(firstExample, folder ?? firstExample, io)
}

/** baori create --example: copies a shipped example into a new folder, then says where it is and what is next. */
async function createFromExample(
  name: string,
  folder: string | undefined,
  io: Io,
): Promise<number> {
  const { app } = await copyExample(
    name,
    resolve(io.cwd, folder === undefined || folder === '' ? '.' : folder),
  )
  io.out(`Copied the ${name} example. Your app is in ${app}.`)
  io.out(
    `Next: cd ${reach(io.cwd, app)}, run npm install, then npx baori dev to play it on fakes with no key.`,
  )
  return 0
}
