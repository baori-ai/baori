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
import { doctorCommand } from './doctor/doctor-command.js'
import { guardSignIns } from './doctor/doctor-signins.js'
import { guardStore } from './doctor/doctor-store.js'
import { guardWebhooks } from './doctor/doctor-webhooks.js'
import { builtGuardTools } from './doctor/doctor-tools.js'
import { entriesListCommand } from './entries-list-command.js'
import { explainCommand } from './explain-command.js'
import { syncCommand, syncFlagsOf } from './knowledge/sync-command.js'
import { keyCreateCommand } from './key-create-command.js'
import { keyListCommand } from './key-list-command.js'
import { keyRevokeCommand } from './key-revoke-command.js'
import { createFlagsOf, keyNameOf, keyUsages } from './keys/key-flags.js'
import type { Io } from './io.js'
import {
  buildFlagsOf,
  devLiveOf,
  devPortOf,
  doctorFlagsOf,
  explainAgentOf,
  storyFlagsOf,
} from './parse-flags.js'
import { makeConnectorCommand, scaffoldOf } from './make/connector-command.js'
import { withPackage } from './connections/into-package.js'
import { makeKnowledgeCommand } from './make/knowledge-command.js'
import { makeMemoryCommand } from './make/memory-command.js'
import type { HandOver } from './ship/hand-over.js'
import { shipCommand } from './ship/ship-command.js'
import { shipFlagsOf } from './ship/ship-flags.js'
import { storyCommand } from './story/story-command.js'
import { subjectCommand, subjectFlagsOf } from './subject/subject-command.js'
import { testCommand, testFlagsOf } from './test/test-command.js'

/**
 * The boundaries a test replaces: how the guard's binary is made, the person at the terminal, and
 * the tools ship and deploy reach through: the image build and cosign signing of build/image, the
 * hand-over to Egret, the Go deploy command and the environment.
 */
export interface CliSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  /** Gives the question a person answers at the terminal, or nothing when there is no terminal. */
  readonly terminal?: () => Confirm | undefined
  readonly buildImage?: BuildImage
  readonly signImage?: SignImage
  readonly verifyImage?: VerifyImage
  readonly handOver?: HandOver
  readonly runDeploy?: RunDeploy
  readonly env?: ((name: string) => string | undefined) | undefined
}

type Handler = (rest: readonly string[], io: Io, seams: CliSeams) => Promise<number> | number

const commands: ReadonlyMap<string, Handler> = new Map<string, Handler>([
  ['build', (rest, io, seams) => buildCommand(buildFlagsOf(rest), io, seams)],
  ['dev', (rest, io) => devCommand({ port: devPortOf(rest), live: devLiveOf(rest) }, io)],
  [
    'doctor',
    (rest, io) =>
      doctorCommand(
        {
          ...doctorFlagsOf(rest),
          readStore: guardStore,
          readTools: builtGuardTools,
          readSignIns: guardSignIns,
          readWebhooks: guardWebhooks,
        },
        io,
      ),
  ],
  ['explain', (rest, io) => explainCommand(explainAgentOf(rest), io)],
  ['test', (rest, io, seams) => testCommand(testFlagsOf(rest), io, seams)],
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
  ['make:connector', (rest, io) => makeConnectorCommand(scaffoldOf(rest), io)],
  ['make:memory', (rest, io) => makeMemoryCommand(rest, io)],
  ['make:knowledge', (rest, io) => makeKnowledgeCommand(rest, io)],
  [
    'knowledge:sync',
    (rest, io, seams) => syncCommand(syncFlagsOf(rest), io, (seams.terminal ?? terminalConfirm)()),
  ],
  ['key:create', (rest, io) => keyCreateCommand(createFlagsOf(rest), io)],
  ['key:list', (rest, io) => keyListCommand({ json: rest.includes('--json') }, io)],
  ['key:revoke', (rest, io) => keyRevokeCommand(keyNameOf(rest[0], keyUsages.revoke), io)],
  ['subject:show', (rest, io) => subjectCommand(subjectFlagsOf('show', rest), io)],
  ['subject:erase', (rest, io) => subjectCommand(subjectFlagsOf('erase', rest), io)],
  ['ship', (rest, io, seams) => shipCommand(shipFlagsOf(rest), io, seams)],
  ['deploy', (rest, io, seams) => deployCommand(deployFlagsOf(rest), io, seams)],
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
