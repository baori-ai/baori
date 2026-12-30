/**
 * The only surface the MCP imports (FR-19), exported as baori/api. Each body delegates to the module the command of
 * the same name runs, so the MCP and the terminal do the same thing: src/release/send/send.ts and release-command.ts,
 * src/rollback, src/road.
 */
import type { Io } from './cli/io.js'
import type { CliSeams } from './cli/main.js'
import { releaseOver } from './cli/release/release-command.js'
import { released } from './cli/release/release-seams.js'
import { readRunLog as readLog } from './logs/index.js'
import { roadError } from './errors/road/road.js'
import { runRollback } from './rollback/index.js'
import { roadClientFor as clientFor } from './road/client.js'
import { readServerRecord as recordOf } from './road/record.js'
import type { FixItState, RoadAnswer, RoadClientFor, ServerRecord } from './seams/road.js'
import type { RunLogReply } from './seams/logs.js'
import type { SignerScope } from './seams/signer.js'

/** The guard build the release gate runs, so the MCP builds the guard exactly as the terminal does. */
export { buildGuard } from './cli/guard-process.js'

/** The environment the fix-it loop releases to and counts on, read the same way by the MCP's fix-it tools. */
const fixItEnvironment = 'staging'

/** What baori release is asked for: the project, the environment and the signer scope. */
export interface ReleaseOptions {
  readonly projectRoot: string
  /**
   * Unless named, the one the environments file routes the checked out branch or tag to; with no such file,
   * staging for a test signature and production for a strict one.
   */
  readonly environment?: string
  readonly sign?: SignerScope
  readonly image?: boolean
}
export interface ReleaseResult {
  readonly exitCode: number
  readonly answer?: RoadAnswer
}
export interface RollbackOptions {
  readonly projectRoot: string
  /** Production unless named. */
  readonly environment?: string
  /** The release digest to go back to; the newest approved release older than the serving one unless named. */
  readonly to?: string
}
export interface RollbackResult {
  readonly answer: RoadAnswer
  readonly target: string
}
export interface StatusResult {
  readonly server: ServerRecord | undefined
  /** The failed tries in a row on staging; absent when the server did not answer it (the count is unknown). */
  readonly fixItCount?: number
  /** Whether a fix on staging waits on a person; absent with the count. */
  readonly waitingOnPerson?: boolean
}

const inRoot = (io: Io, projectRoot: string): Io => ({ ...io, cwd: projectRoot })

/** baori release, for the MCP: the same run as the command, giving the exit code and the server's answer. */
export async function release(
  options: ReleaseOptions,
  io: Io,
  seams: CliSeams,
): Promise<ReleaseResult> {
  const here = inRoot(io, options.projectRoot)
  const sign = options.sign ?? 'test'
  const environment = options.environment ?? (sign === 'strict' ? 'production' : 'staging')
  const outcome = await releaseOver(
    {
      target: options.image === true ? 'image' : 'source',
      sign,
      environment,
      ...(options.environment === undefined ? { fromRef: true as const } : {}),
    },
    here,
    released(seams, here),
  )
  return { exitCode: 0, ...(outcome.answer === undefined ? {} : { answer: outcome.answer }) }
}

/** baori rollback, for the MCP: the same request as the command, signed through the signer with one prompt. */
export async function rollback(
  options: RollbackOptions,
  io: Io,
  seams: CliSeams,
): Promise<RollbackResult> {
  const here = inRoot(io, options.projectRoot)
  const { release: seam } = released(seams, here)
  const rolled = await runRollback({
    root: options.projectRoot,
    environment: options.environment ?? 'production',
    ...(options.to === undefined ? {} : { to: options.to }),
    signer: seam.signer,
    clock: seam.clock,
    ...(seams.fetch === undefined ? {} : { fetch: seams.fetch }),
    ...(seams.road === undefined ? {} : { road: seams.road }),
    say: io.out,
  })
  return { answer: rolled.answer, target: rolled.target }
}

export const roadClientFor: RoadClientFor = clientFor
export type { FixItState }

export const readServerRecord: (projectRoot: string) => Promise<ServerRecord | undefined> = recordOf

/**
 * The connected server and, when it answers the fix-it route with a 200, how many tries have failed in a row on staging
 * and whether a fix waits on a person. Any other answer leaves both out: the count is unknown, never 0 (A-17).
 */
export async function status(projectRoot: string, seams: CliSeams): Promise<StatusResult> {
  const server = await recordOf(projectRoot)
  if (server === undefined) return { server }
  try {
    const client = (seams.road ?? clientFor)(server, seams.fetch ?? fetch)
    const state = await client.fixIt(fixItEnvironment)
    return { server, fixItCount: state.failedTries, waitingOnPerson: state.waitingOnPerson }
  } catch {
    return { server }
  }
}

/** What the MCP run_log tool asks for: the project, the environment, how many runs and one run when named. */
export interface RunLogOptions {
  readonly projectRoot: string
  readonly environment: string
  readonly limit: number
  readonly runId?: string
}
/** The read as the road client gives it, so the MCP sees one shape. */
export type RunLog = RunLogReply

/**
 * baori logs, for the MCP: the same read the command runs, signed with the test key only. A production read needs a
 * person's key, so it is refused here and the MCP gives the command instead.
 */
export async function readRunLog(options: RunLogOptions, io: Io, seams: CliSeams): Promise<RunLog> {
  if (options.environment === 'production')
    throw roadError(
      'road-refused',
      'The production run log is read by a person: run baori logs --env production.',
    )
  const here = inRoot(io, options.projectRoot)
  const { release: seam } = released(seams, here)
  const page = await readLog({
    root: options.projectRoot,
    environment: options.environment,
    limit: options.limit,
    ...(options.runId === undefined ? {} : { runId: options.runId }),
    signer: (_scope, context) => seam.signer('test', context),
    clock: seam.clock,
    ...(seams.fetch === undefined ? {} : { fetch: seams.fetch }),
    ...(seams.road === undefined ? {} : { road: seams.road }),
    say: io.out,
  })
  return {
    environment: page.environment,
    runs: [...page.runs],
    ...(page.nextCursor === undefined ? {} : { next_cursor: page.nextCursor }),
    contract_version: '1',
  }
}

/**
 * The CLI commands behind the MCP's I10 tools (create, case save, explain, test, the view, the band, a connector),
 * and the reads behind environments and the try cost. The MCP runs each in process with the same handler the
 * terminal runs, never a shell.
 */
export { bandCommand } from './cli/band/band-command.js'
export { caseAddCommand, caseAddFlagsOf } from './cli/case/case-add-command.js'
export { createCommand, createFlagsOf, createSeams } from './cli/create/create-command.js'
export { explainCommand } from './cli/explain-command.js'
export { makeConnectorCommand, scaffoldOf } from './cli/make/connector-command.js'
export { connectorSkeleton, type SkeletonContract } from './cli/make/connector-skeleton.js'
export { explainAgentOf } from './cli/parse-flags.js'
export { previewCommand, type PreviewSeams } from './cli/preview/preview-command.js'
export { testThroughGuard } from './cli/release/release-seams.js'
export { loadEnvironments } from './environments/load.js'
export { scanText } from './scrub/index.js'
export type { Io } from './cli/io.js'
export type { CliSeams } from './cli/main.js'
export type { CreateSeams } from './seams/ai-first.js'
export { estimateTryCost, type TryCostEstimate, type TryCostInput } from './usage/try-cost.js'
export { receiptCommand } from './cli/receipt/receipt-command.js'
export { setAsideReader } from './set-aside/reader.js'
export { receiptFlagsOf, receiptSeamsOf } from './cli/receipt/receipt-seams.js'
export type { SessionFacts } from './receipt/build.js'
