import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

import type { DeskProject } from '../desk-project.js'

const agent =
  'name: notice\nversion: 1.0.0\njob: Read a charge and find the channel to tell.\nrisk: low\n' +
  'entry: [http]\nconnections: [stripe:read, slack:read]\n' +
  'tools:\n  stripe/retrieve-charge: read\n  slack/lookup-channel: read\n'

const flow =
  `import { z } from 'zod'\nimport { Agent, tool, type AgentFlow } from 'baori'\n\n` +
  'export default class Notice extends Agent {\n' +
  '  override readonly input = z.strictObject({ charge: z.string(), channel: z.string() })\n' +
  '  override readonly output = z.object({ done: z.boolean() })\n\n' +
  '  override flow(): AgentFlow {\n' +
  `    return this.step(tool('stripe/retrieve-charge'))\n` +
  '      .with((c) => ({ charge: c.input.charge }))\n' +
  `      .step(tool('slack/lookup-channel'))\n` +
  '      .with((c) => ({ channel: c.input.channel }))\n' +
  '      .output(() => ({ done: true }))\n  }\n}\n'

const entry = `\nimport Notice from '../app/support/agents/notice/Notice.js'\n\nentry.http('/notice', Notice)\n`

/** The connection lines of the Stripe and Slack packages, the Slack key with a fallback value. */
export const packageConnections = (fallback: string): string =>
  `  stripe: { driver: 'stripe', key: env('STRIPE_API_KEY') },\n` +
  `  slack: { driver: 'slack', key: env('SLACK_BOT_TOKEN', '${fallback}') },\n`

/**
 * Adds the two connector packages to a copy of the fixture, as dependencies found the way Node
 * finds them, and a second agent that reads a charge and looks up a channel.
 */
export function addNotice(project: DeskProject): void {
  const dependencies = { '@baori/connector-slack': '*', '@baori/connector-stripe': '*' }
  const manifest = { name: 'connector-desk', private: true, type: 'module', dependencies }
  project.write('package.json', JSON.stringify(manifest))
  mkdirSync(join(project.root, 'app/support/agents/notice'))
  project.write('app/support/agents/notice/agent.yaml', agent)
  project.write('app/support/agents/notice/Notice.ts', flow)
  project.write('entries/agents.ts', `${project.read('entries/agents.ts')}${entry}`)
}
