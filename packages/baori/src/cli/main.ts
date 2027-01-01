import type { Readable } from 'node:stream'

import '../compile/evaluate/resolve-hook.js'
import { badCommand } from '../errors/cli.js'
import { buildCommand } from './build-command.js'
import type { SignImage, VerifyImage } from './build/image/cosign.js'
import type { BuildImage } from './build/image/docker.js'
import { acceptCommand, acceptedOf } from './connections/accept-command.js'
import { connectCommand, connectFlagsOf } from './connections/connect-command.js'
import { type Confirm, terminalConfirm } from './connections/confirm.js'
import { recordCommand, recordedOf } from './connections/record-command.js'
import { buildGuard, type GuardBuild } from './guard-process.js'
import { devCommand } from './dev-command.js'
import { deployCommand, type RunDeploy } from './deploy/deploy-command.js'
import { deployFlagsOf } from './deploy/deploy-flags.js'
import { gateCommand } from './gate/gate-command.js'
import { gateFlagsOf } from './gate/gate-flags.js'
import { logsCommand } from './logs/logs-command.js'
import { pullCommand } from './pull/pull-command.js'
import { removeLimitsCommand, removeLimitsFlagsOf } from './policy/remove-limits-command.js'
import { doctorRun } from './doctor/doctor-run.js'
import { entriesListCommand } from './entries-list-command.js'
import { explainCommand } from './explain-command.js'
import { syncCommand, syncFlagsOf } from './knowledge/sync-command.js'
import { keyCreateCommand } from './key-create-command.js'
import { keyListCommand } from './key-list-command.js'
import { keyRevokeCommand } from './key-revoke-command.js'
import { createFlagsOf, keyNameOf, keyUsages } from './keys/key-flags.js'
import type { Io } from './io.js'
import { buildFlagsOf, devLiveOf, devPortOf, explainAgentOf, storyFlagsOf } from './parse-flags.js'
import { makeCommands } from './make/commands.js'
import { withPackage } from './connections/into-package.js'
import { storyCommand } from './story/story-command.js'
import { subjectCommand, subjectFlagsOf } from './subject/subject-command.js'
import { correctFlagsOf, subjectCorrectCommand } from './subject/subject-correct.js'
import type { CaseSeams } from './test/case-mode.js'
import type { EvalSeams } from './test/eval-mode.js'
import { caseAddCommand, caseAddFlagsOf } from './case/case-add-command.js'
import { captureFlagsOf, evalCaptureCommand } from './case/eval-capture-command.js'
import { appGuardCommand } from './hook/guard/app-guard-command.js'
import { runScrubHook } from './hook/scrub-hook-entry.js'
import { presenceCommand, presenceFlagsOf, type PresenceHome } from './key/presence-command.js'
import { aiFirstCommands } from './ai-first/commands.js'
import { policySendCommand, policySendFlagsOf } from './policy/send-command.js'
import type { RoadClientFor } from '../seams/road.js'
import { rollbackCommand } from './rollback/rollback-command.js'
import { releaseCommand } from './release/release-command.js'
import { releaseFlagsOf } from './release/release-flags.js'
import { released, testThroughGuard, writerOf } from './release/release-seams.js'
import type { ReleaseSeams } from '../seams/release.js'
import type { CreateSeams } from '../seams/ai-first.js'
import { scanText } from '../scrub/index.js'
import { cryptoRun } from './crypto/crypto-command.js'
import { exportKeysCommand, exportKeysFlagsOf } from './crypto/export-keys-command.js'

/**
 * The boundaries a test replaces: how the guard's binary is made, the person at the terminal, the
 * tools release and deploy reach through (the image build and cosign signing of build/image, the Go
 * deploy command and the environment), the release seams, the case runners and the hook's stdin.
 */
export interface CliSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  /** Gives the question a person answers at the terminal, or nothing when there is no terminal. */
  readonly terminal?: () => Confirm | undefined
  readonly buildImage?: BuildImage
  readonly signImage?: SignImage
  readonly verifyImage?: VerifyImage
  readonly runDeploy?: RunDeploy
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly release?: ReleaseSeams
  /** The one HTTP call of the road commands, and the client they send through; a test gives its own. */
  readonly fetch?: typeof fetch
  readonly road?: RoadClientFor
  readonly cases?: CaseSeams
  /** The built project and the runner of baori test --evals. */
  readonly evals?: EvalSeams['evals']
  /** The computer whose installed presence helper key:presence asks. */
  readonly presenceHome?: PresenceHome
  readonly stdin?: Readable
  /** The boundaries of baori create: the host sandbox writer, git, the clock and the temp folder. */
  readonly create?: CreateSeams
}

export type Handler = (rest: readonly string[], io: Io, seams: CliSeams) => Promise<number> | number

const now = (): Date => new Date()

const commands: ReadonlyMap<string, Handler> = new Map<string, Handler>([
  ['build', (rest, io, seams) => buildCommand(buildFlagsOf(rest), io, seams)],
  ['dev', (rest, io) => devCommand({ port: devPortOf(rest), live: devLiveOf(rest) }, io)],
  ['doctor', (rest, io) => doctorRun(rest, io)],
  ['explain', (rest, io) => explainCommand(explainAgentOf(rest), io)],
  ['test', testThroughGuard],
  ['story', (rest, io) => storyCommand(storyFlagsOf(rest), io)],
  ['entries:list', (rest, io) => entriesListCommand({ json: rest.includes('--json') }, io)],
  ['connect', (rest, io) => connectCommand(connectFlagsOf(rest), io)],
  [
    'connections:accept',
    (rest, io, seams) =>
      withPackage(rest, io, (args) => acceptCommand(acceptedOf(args), io, seams)),
  ],
  [
    'connections:record',
    (rest, io, seams) =>
      withPackage(rest, io, (args) => recordCommand(recordedOf(args), io, seams)),
  ],
  ...makeCommands(),
  [
    'knowledge:sync',
    (rest, io, seams) => syncCommand(syncFlagsOf(rest), io, (seams.terminal ?? terminalConfirm)()),
  ],
  ['key:create', (rest, io) => keyCreateCommand(createFlagsOf(rest), io)],
  ['key:list', (rest, io) => keyListCommand({ json: rest.includes('--json') }, io)],
  ['key:revoke', (rest, io) => keyRevokeCommand(keyNameOf(rest[0], keyUsages.revoke), io)],
  [
    'key:presence',
    (rest, io, seams) => presenceCommand(presenceFlagsOf(rest), io, seams.presenceHome),
  ],
  ['subject:show', (rest, io) => subjectCommand(subjectFlagsOf('show', rest), io)],
  ['subject:erase', (rest, io) => subjectCommand(subjectFlagsOf('erase', rest), io)],
  ['subject:correct', (rest, io) => subjectCorrectCommand(correctFlagsOf(rest), io)],
  ['release', (rest, io, seams) => releaseCommand(releaseFlagsOf(rest), io, released(seams, io))],
  ['rollback', (rest, io, seams) => rollbackCommand(rest, io, seams)],
  ['deploy', (rest, io, seams) => deployCommand(deployFlagsOf(rest), io, seams)],
  ['logs', (rest, io, seams) => logsCommand(rest, io, seams)],
  ['pull', (rest, io, seams) => pullCommand(rest, io, seams)],
  ['gate', (rest, io, seams) => gateCommand(gateFlagsOf(rest), io, released(seams, io))],
  [
    'case:add',
    (rest, io) => caseAddCommand(caseAddFlagsOf(rest), io, { scanner: scanText, clock: now }),
  ],
  [
    'eval:capture',
    (rest, io) => evalCaptureCommand(captureFlagsOf(rest), io, { scanner: scanText, clock: now }),
  ],
  ...aiFirstCommands(),
  ['hook:scrub', (_rest, io, seams) => runScrubHook(seams.stdin ?? process.stdin, writerOf(io))],
  ['hook:app-guard', (rest, io, seams) => appGuardCommand(rest, io, seams.stdin ?? process.stdin)],
  ['policy:send', (rest, io) => policySendCommand(policySendFlagsOf(rest), io)],
  ['policy:remove-limits', (rest, io) => removeLimitsCommand(removeLimitsFlagsOf(rest), io)],
  ['crypto', (rest, io) => cryptoRun(rest, io)],
  ['crypto:export-keys', (rest, io) => exportKeysCommand(exportKeysFlagsOf(rest), io)],
])

async function dispatch(args: readonly string[], io: Io, seams: CliSeams): Promise<number> {
  const [command, ...rest] = args
  const handler = commands.get(command ?? '')
  if (handler === undefined) throw badCommand(command)
  return handler(rest, io, seams)
}

/** Runs one command and gives its exit code. An error's own sentence reaches the person unwrapped. */
export async function main(
  args: readonly string[],
  io: Io,
  seams: CliSeams = { buildGuard },
): Promise<number> {
  try {
    return await dispatch(args, io, seams)
  } catch (error) {
    io.err(error instanceof Error ? error.message : String(error))
    return 1
  }
}
