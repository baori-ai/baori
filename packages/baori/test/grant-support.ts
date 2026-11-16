import { compileWithWarnings, type Compiled } from '../src/compile/compile-agent.js'
import { connectionsFile, within } from './config-support.js'

/** One tool of the desk project: its class name, access, declared connection and run body. */
export interface DeskTool {
  readonly name: string
  readonly access?: 'read' | 'write'
  readonly connection?: string
  readonly body?: string
}

/** What the desk project holds besides its tools: its grants and its connections. */
export interface Desk {
  readonly tools: readonly DeskTool[]
  readonly grants?: readonly string[]
  readonly connections?: string
}

const kebab = (name: string): string => name.replace(/(?<!^)[A-Z]/gu, (c) => `-${c}`).toLowerCase()

function toolFile(tool: DeskTool): string {
  const lines = [
    `import { z } from 'zod'`,
    `import { Tool } from 'BAORI'`,
    `export class ${tool.name} extends Tool {`,
    tool.connection === undefined
      ? ''
      : `  static override readonly connection = '${tool.connection}'`,
    tool.access === 'write' ? `  override readonly access = 'write'` : '',
    `  override readonly key = '${tool.name.toLowerCase()}'`,
    `  override readonly input = z.strictObject({ orderId: z.string() })`,
    `  override readonly output = z.object({ ok: z.boolean() })`,
    `  run(): { ok: boolean } {`,
    `    ${tool.body ?? 'return { ok: true }'}`,
    '  }',
    '}',
    '',
  ]
  return lines.filter((line) => line !== '').join('\n')
}

function agentFile(tools: readonly DeskTool[]): string {
  const imports = tools.map((t) => `import { ${t.name} } from '../../tools/${t.name}.js'`)
  const steps = tools.map((t) => `.step(${t.name})`).join('')
  return [
    `import { z } from 'zod'`,
    `import { Agent, type AgentFlow } from 'BAORI'`,
    ...imports,
    'export default class Desk extends Agent {',
    '  override readonly input = z.strictObject({ orderId: z.string() })',
    '  override readonly output = z.object({})',
    `  override flow(): AgentFlow {`,
    `    return this${steps}`,
    '  }',
    '}',
    '',
  ].join('\n')
}

function manifest(desk: Desk): string {
  const tools = desk.tools.map((t) => `  ${kebab(t.name)}: ${t.access ?? 'read'}`)
  const grants = desk.grants === undefined ? [] : [`connections: [${desk.grants.join(', ')}]`]
  return [
    'name: desk',
    'version: 1.0.0',
    'job: Answer the desk.',
    'risk: low',
    ...grants,
    'tools:',
    ...tools,
    '',
  ].join('\n')
}

/** The files of a desk project: one agent, its tools, and config/connections.ts. */
export function deskFiles(desk: Desk): Record<string, string> {
  const files: Record<string, string> = {
    'app/agents/desk/agent.yaml': manifest(desk),
    'app/agents/desk/Desk.ts': agentFile(desk.tools),
    'config/connections.ts': connectionsFile(
      desk.connections ?? `{ shop: { driver: 'fakes' }, payments: { driver: 'fakes' } }`,
    ),
  }
  for (const tool of desk.tools) files[`app/tools/${tool.name}.ts`] = toolFile(tool)
  return files
}

/** Compiles the desk agent of a written desk project, and drops the project after. */
export const compileDesk = (desk: Desk): Promise<Compiled> =>
  within(deskFiles(desk), (root) => compileWithWarnings({ root, agent: 'desk' }))
