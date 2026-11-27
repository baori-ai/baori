/**
 * The six tools. Each one calls the CLI's own functions in process (baori/api: the road client, release, the run log
 * read, which sign through @baori/signer with the test key only), never a shell. No tool opens a presence prompt:
 * production release, rollback and a production run log answer with the command a person types. Nothing here takes, shows or returns a key, a sign-in code or a
 * fingerprint: an argument is a name or a flag, and a result is a status, a server code and a plain sentence.
 */
import type * as BaoriApi from 'baori/api'

import { fixItEnvironment, fixItLimit, failedTries, stopSentence, stopped } from './fix-it.js'
import { releaseHandover, rollbackHandover } from './handover.js'
import { errorCodes, RpcError } from './jsonrpc.js'
import { runLogOf, type RunLogReader } from './run-log.js'
import { checked, toolDefinitions, type Args, type ToolName } from './schemas.js'

/** The CLI's functions and the seams they run with; a test gives its own of each. */
export interface ToolDeps {
  readonly projectRoot: string
  readonly api: Pick<
    typeof BaoriApi,
    'release' | 'status' | 'readServerRecord' | 'roadClientFor'
  > & { readonly readRunLog?: RunLogReader }
  readonly seams: Parameters<typeof BaoriApi.release>[2]
  /** Where a command's progress lines go: stderr, never the protocol stream. */
  readonly log: (line: string) => void
}

/** What a tool gives back: whether it worked and the plain facts, as JSON. */
interface Outcome {
  readonly ok: boolean
  readonly body: Readonly<Record<string, unknown>>
}

/** The names a failure may speak in its own words: the sentences of Baori's own refusals. */
const speaking = new Set(['BuildError', 'RoadError', 'SignerRefusal'])

/** A failure as a plain sentence. Anything not from Baori's own refusals is not repeated. */
export function sentenceOf(error: unknown): string {
  if (error instanceof Error && speaking.has(error.name) && error.message !== '')
    return error.message
  return 'Something went wrong. Nothing was released.'
}

const answerOf = (answer: BaoriApi.ReleaseResult['answer']): Record<string, unknown> | undefined =>
  answer === undefined
    ? undefined
    : {
        status: answer.status,
        ...(answer.code === undefined ? {} : { code: answer.code }),
        sentence: answer.sentence,
      }

/** Staging with the test key is the AI's own road, and the one the three-try stop holds. */
const heldByStop = (environment: string | undefined): boolean =>
  (environment ?? fixItEnvironment) === fixItEnvironment

async function releaseTo(deps: ToolDeps, args: Args, silent: boolean): Promise<Outcome> {
  const environment = silent ? fixItEnvironment : (args.environment as string | undefined)
  if (!silent && environment === 'production')
    return releaseHandover(environment, args.image === true)
  if (heldByStop(environment) && (await stopped(deps)))
    return { ok: false, body: { stopped: true, sentence: stopSentence } }
  const done = await deps.api.release(
    {
      projectRoot: deps.projectRoot,
      sign: 'test',
      ...(environment === undefined ? {} : { environment }),
      ...(args.image === true ? { image: true } : {}),
    },
    { cwd: deps.projectRoot, out: deps.log, err: deps.log },
    deps.seams,
  )
  const answer = answerOf(done.answer)
  return {
    ok: done.exitCode === 0,
    body: { exitCode: done.exitCode, ...(answer === undefined ? {} : { answer }) },
  }
}

/** A rollback is a person's act: the tool signs nothing and never calls api.rollback. */
const rolledBack = (_deps: ToolDeps, args: Args): Promise<Outcome> =>
  Promise.resolve(
    rollbackHandover(
      typeof args.environment === 'string' ? args.environment : 'production',
      typeof args.to === 'string' ? args.to : undefined,
    ),
  )

async function statusOf(deps: ToolDeps): Promise<Outcome> {
  const done = await deps.api.status(deps.projectRoot, deps.seams)
  if (done.server === undefined)
    return {
      ok: true,
      body: { connected: false, sentence: 'This project is not connected to a server.' },
    }
  return {
    ok: true,
    body: {
      connected: true,
      server: done.server.origin,
      ...(done.fixItCount === undefined ? {} : { failedTries: done.fixItCount }),
    },
  }
}

async function triesOf(deps: ToolDeps, args: Args): Promise<Outcome> {
  const environment = (args.environment as string | undefined) ?? fixItEnvironment
  const tries = await failedTries(deps, environment)
  return {
    ok: true,
    body: { environment, failedTries: tries, limit: fixItLimit, stopped: tries >= fixItLimit },
  }
}

const runners: Readonly<Record<ToolName, (deps: ToolDeps, args: Args) => Promise<Outcome>>> = {
  status: (deps) => statusOf(deps),
  release: (deps, args) => releaseTo(deps, args, false),
  rollback: rolledBack,
  fix_it: (deps) => releaseTo(deps, {}, true),
  fix_it_tries: triesOf,
  run_log: (deps, args) =>
    runLogOf(
      {
        read: deps.api.readRunLog,
        projectRoot: deps.projectRoot,
        log: deps.log,
        seams: deps.seams,
      },
      args,
    ),
}

/** The MCP result of a call: the outcome as one block of JSON text, marked as an error when it did not work. */
export interface ToolResult {
  readonly content: readonly { readonly type: 'text'; readonly text: string }[]
  readonly isError?: true
}

const resultOf = (outcome: Outcome): ToolResult => ({
  content: [{ type: 'text', text: JSON.stringify(outcome.body) }],
  ...(outcome.ok ? {} : { isError: true as const }),
})

/** Runs one tool. An unknown name or a wrong argument is a protocol error; a failed action is an error result. */
export async function callTool(deps: ToolDeps, name: unknown, given: unknown): Promise<ToolResult> {
  const definition = toolDefinitions.find((one) => one.name === name)
  if (definition === undefined)
    throw new RpcError(errorCodes.invalidParams, 'There is no such tool.')
  const args = checked(definition, given)
  try {
    return resultOf(await runners[definition.name](deps, args))
  } catch (error) {
    return resultOf({ ok: false, body: { sentence: sentenceOf(error) } })
  }
}
