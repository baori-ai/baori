import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

/** The ticket agent of a tracker project: its grant lines and the steps of its flow, as source. */
export interface Ticket {
  readonly tools: readonly string[]
  readonly connections: readonly string[]
  readonly steps: string
  /** The fields of the agent's input, as zod source. Without it: a query and a title. */
  readonly input?: string
}

const fields = '{ query: z.string(), title: z.string() }'

const list = (name: string, lines: readonly string[]): string =>
  lines.length === 0 ? '' : `${name}:\n${lines.map((line) => `  ${line}\n`).join('')}`

/** Writes app/agents/ticket into a copy of the cli-shop project. */
export function writeTicket(root: string, ticket: Ticket): void {
  const folder = join(root, 'app/agents/ticket')
  mkdirSync(folder, { recursive: true })
  writeFileSync(
    join(folder, 'agent.yaml'),
    'name: ticket\nversion: 1.0.0\njob: Find and open issues.\nrisk: low\n' +
      list('tools', ticket.tools) +
      list(
        'connections',
        ticket.connections.map((grant) => `- ${grant}`),
      ),
  )
  writeFileSync(
    join(folder, 'Ticket.ts'),
    `import { z } from 'zod'\n\n` +
      `import { Agent, step, tool, type AgentFlow } from '../../../../../../src/index.js'\n\n` +
      'export default class Ticket extends Agent {\n' +
      `  override readonly input = z.strictObject(${ticket.input ?? fields})\n` +
      '  override readonly output = z.object({})\n\n' +
      '  override flow(): AgentFlow {\n' +
      `    void tool\n    void step\n    return this${ticket.steps}\n  }\n}\n`,
  )
}

export const searchStep = `.step(tool('tracker/search-issues'))`
export const createStep = `.step(tool('tracker/create-issue'))`
