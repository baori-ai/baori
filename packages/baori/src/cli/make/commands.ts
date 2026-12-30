import type { Handler } from '../main.js'
import { agentKind, stepKind } from './classes/agent-and-step.js'
import { makeClassCommand } from './classes/class-command.js'
import type { ClassKind } from './classes/kind.js'
import { eventKind, notificationKind } from './classes/notification-and-event.js'
import { approvalKind, toolKind } from './classes/tool-and-approval.js'
import { makeConnectorCommand, scaffoldOf } from './connector-command.js'
import { evalStub, makeEvalCommand } from './eval-command.js'
import { knowledgeStub, makeKnowledgeCommand } from './knowledge-command.js'
import { makeMemoryCommand, memoryStub } from './memory-command.js'
import { makeChannelCommand, makePackageCommand } from './packages/package-commands.js'
import { packageStubs } from './packages/package-stubs.js'
import { stubPublishCommand } from './project/stub-publish-command.js'
import type { Stub } from './project/stubs.js'
import { makeSkillCommand, skillStub } from './skill-command.js'

/** The kinds of class with a make command of their own. */
const classKinds: readonly ClassKind[] = [
  agentKind,
  stepKind,
  toolKind,
  approvalKind,
  notificationKind,
  eventKind,
]

/** Every template a make command fills in, by its name under stubs/. */
const allStubs = (): readonly Stub[] => [
  ...classKinds.flatMap(({ stubs }) => stubs),
  memoryStub,
  knowledgeStub,
  skillStub,
  evalStub,
  ...Object.entries(packageStubs()).map(([name, text]) => ({ name, text })),
]

/** The make commands by name, for the command table of main. */
export const makeCommands = (): readonly (readonly [string, Handler])[] => [
  ...classKinds.map((kind): readonly [string, Handler] => [
    `make:${kind.kind}`,
    (rest, io) => makeClassCommand(kind, rest, io),
  ]),
  ['make:connector', (rest, io) => makeConnectorCommand(scaffoldOf(rest), io)],
  ['make:memory', (rest, io) => makeMemoryCommand(rest, io)],
  ['make:knowledge', (rest, io) => makeKnowledgeCommand(rest, io)],
  ['make:channel', (rest, io) => makeChannelCommand(rest, io)],
  ['make:skill', (rest, io) => makeSkillCommand(rest, io)],
  ['make:eval', (rest, io) => makeEvalCommand(rest, io)],
  ['make:package', (rest, io) => makePackageCommand(rest, io)],
  ['stub:publish', (rest, io) => stubPublishCommand(allStubs(), rest, io)],
]
