/**
 * The CLI commands behind the I10 tools, run in process with the same handlers the terminal runs (baori/api), never a
 * shell. A tool's output is what the command printed, line by line, with its exit code, so the tool and the terminal
 * say the same thing.
 */
import type * as BaoriApi from 'baori/api'

import { done, type Outcome, type ToolDeps } from './define.ts'

/** The commands the I10 tools run. */
export type CommandName =
  'create' | 'case:add' | 'explain' | 'test' | 'preview' | 'band' | 'make:connector'

type Handler = (
  deps: ToolDeps,
  args: readonly string[],
  io: BaoriApi.Io,
) => Promise<number> | number

const now = (): Date => new Date()

const handlers: Readonly<Record<CommandName, Handler>> = {
  create: ({ api, seams }, args, io) =>
    api.createCommand(api.createFlagsOf(args), io, seams.create ?? api.createSeams()),
  'case:add': ({ api, seams, caller }, args, io) =>
    api.caseAddCommand(api.caseAddFlagsOf(args), io, {
      scanner: seams.scanner ?? api.scanText,
      clock: seams.clock ?? now,
      caller: caller ?? {},
      marks: seams.marks,
      switches: seams.switches,
    }),
  explain: ({ api }, args, io) => api.explainCommand(api.explainAgentOf(args), io),
  test: ({ api, seams }, args, io) => api.testThroughGuard(args, io, seams),
  preview: ({ api, seams }, _args, io) => api.previewCommand(io, { open: seams.open }),
  band: ({ api, seams }, _args, io) => api.bandCommand(io, seams.clock ?? now),
  'make:connector': ({ api }, args, io) => api.makeConnectorCommand(api.scaffoldOf(args), io),
}

/** What a command printed and its exit code. */
export interface Printed {
  readonly exitCode: number
  readonly out: readonly string[]
  readonly err: readonly string[]
}

/** Runs a command in the project as `baori <name> <args>` would, and gives what it printed. */
export async function printedBy(
  deps: ToolDeps,
  name: CommandName,
  args: readonly string[],
): Promise<Printed> {
  const out: string[] = []
  const err: string[] = []
  const io: BaoriApi.Io = {
    cwd: deps.projectRoot,
    out: (line) => out.push(line),
    err: (line) => err.push(line),
  }
  try {
    return { exitCode: await handlers[name](deps, args, io), out, err }
  } catch (error) {
    err.push(error instanceof Error ? error.message : String(error))
    return { exitCode: 1, out, err }
  }
}

/** A command's output as a tool result: the command line, the exit code and the printed lines. */
export async function commandOutcome(
  deps: ToolDeps,
  name: CommandName,
  args: readonly string[],
): Promise<Outcome> {
  const printed = await printedBy(deps, name, args)
  return done({
    command: ['baori', name, ...args].join(' '),
    exit_code: printed.exitCode,
    out: printed.out,
    err: printed.err,
  })
}
