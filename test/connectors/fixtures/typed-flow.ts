/** The source of an agent whose one step is a connector tool, and whose output reads from its answer. */
export const typedFlow = (name: string, read: string): string =>
  `import { z } from 'zod'\nimport { Agent, tool, type AgentFlow } from 'baori'\n\n` +
  'export default class Typed extends Agent {\n' +
  '  override readonly input = z.strictObject({})\n' +
  '  override readonly output = z.object({ first: z.string() })\n' +
  '  override flow(): AgentFlow {\n' +
  `    return this.step(tool('${name}')).output((c) => ({ first: ${read} }))\n  }\n}\n`
