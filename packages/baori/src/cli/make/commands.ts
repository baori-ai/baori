import type { Handler } from '../main.js'
import { agentKind, stepKind } from './classes/agent-and-step.js'
import { makeClassCommand } from './classes/class-command.js'
import type { ClassKind } from './classes/kind.js'
import { eventKind, notificationKind } from './classes/notification-and-event.js'
import { approvalKind, toolKind } from './classes/tool-and-approval.js'
import { makeConnectorCommand, scaffoldOf } from './connector-command.js'
import { makeKnowledgeCommand } from './knowledge-command.js'
import { makeMemoryCommand } from './memory-command.js'

/** The kinds of class with a make command of their own. */
export const classKinds: readonly ClassKind[] = [
  agentKind,
  stepKind,
  toolKind,
  approvalKind,
  notificationKind,
  eventKind,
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
]
