import type { DraftDescription } from '@baori/contract'

type DraftStep = DraftDescription['steps'][number]

import { ignoreLines } from '../cli/build/gitignore.js'
import { baoriVersion } from '../cli/make/connector-workflow.js'
import { draftedStepTests } from '../case-test/step-tests.js'
import { pascalCase } from '../names.js'
import { agentsGuide, connectionsFile, entriesFile, quoted } from './app-extras.js'

/** One file baori create writes, its path relative to the folder it runs in. */
export interface CreatedFile {
  readonly path: string
  readonly text: string
}

/** The folder the app is always written in, even in an empty folder (AF-D165). */
export const APP_FOLDER = 'agents'

const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

function packageJson(draft: DraftDescription): string {
  const dependencies: [string, string][] = [
    ['baori', baoriVersion],
    ['zod', '^4.6.0'],
    ...draft.connections.map(({ driver }): [string, string] => [
      driver,
      driver.startsWith('@baori/') ? baoriVersion : '*',
    ]),
  ]
  return json({
    name: draft.name,
    version: '0.1.0',
    description: draft.job,
    private: true,
    type: 'module',
    engines: { node: '>=26' },
    scripts: { dev: 'baori dev', build: 'baori build', test: 'baori test' },
    dependencies: Object.fromEntries(dependencies.sort()),
  })
}

function moneyText({ amount_minor, currency }: DraftDescription['limit']): string {
  const digits = new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions()
    .maximumFractionDigits
  return (amount_minor / 10 ** (digits ?? 2)).toFixed(digits)
}

function agentYaml(draft: DraftDescription): string {
  const list = (items: readonly string[]): string =>
    items.length === 0 ? ' []' : `\n${items.map((item) => `  - ${quoted(item)}`).join('\n')}`
  return [
    `# yaml-language-server: $schema=https://baori.ai/schema/agent.json`,
    `name: ${draft.name}`,
    'version: 0.1.0',
    `description: ${quoted(draft.job)}`,
    'status: draft',
    `job: ${quoted(draft.job)}`,
    `never:${list(draft.never)}`,
    'entry: [http]',
    'risk: high',
    `connections:${list(draft.connections.map((connection) => `${connection.name}:read`))}`,
    'budget:',
    `  run: { money: { amount: ${moneyText(draft.limit)}, currency: ${draft.limit.currency} } }`,
    '',
  ].join('\n')
}

function stepFile(step: DraftStep): string {
  return [
    "import { z } from 'zod'",
    '',
    "import { CodeStep } from 'baori'",
    '',
    `/** Draft (${step.kind} step). Build this step and its test; the draft view then draws it solid. */`,
    `export class ${pascalCase(step.id)} extends CodeStep {`,
    `  override readonly title = ${quoted(step.title)}`,
    '  override readonly output = z.object({})',
    '',
    '  run(input: unknown): unknown {',
    '    return input',
    '  }',
    '}',
    '',
  ].join('\n')
}

function agentFile(draft: DraftDescription): string {
  const classes = draft.steps.map((step) => pascalCase(step.id))
  const imports = classes.map((name) => `import { ${name} } from '../../steps/${name}.js'`)
  const chain = classes.map((name) => `.step(${name})`).join('')
  return [
    "import { z } from 'zod'",
    '',
    "import { Agent, type AgentFlow } from 'baori'",
    '',
    ...imports,
    '',
    `export default class ${pascalCase(draft.name)} extends Agent {`,
    `  readonly title = ${quoted(draft.job)}`,
    '  readonly input = z.strictObject({})',
    '  readonly output = z.object({})',
    '',
    '  flow(): AgentFlow {',
    `    return this${chain}`,
    '  }',
    '}',
    '',
  ].join('\n')
}

const ignoreText = [...ignoreLines, 'storage/', 'node_modules/', '.env', ''].join('\n')

/** Every file of the app folder, under agents/, written by code from the draft at zero tokens (I5, FR-25). */
export function appFiles(draft: DraftDescription): readonly CreatedFile[] {
  const module = `app/${draft.name}`
  const files: CreatedFile[] = [
    { path: 'package.json', text: packageJson(draft) },
    {
      path: 'baori.config.ts',
      text: "import { defineConfig } from 'baori'\n\nexport const config = defineConfig({})\n",
    },
    {
      path: 'tsconfig.json',
      text: json({ extends: 'baori/tsconfig.starter.json', include: ['**/*.ts'] }),
    },
    { path: `${module}/agents/${draft.name}/agent.yaml`, text: agentYaml(draft) },
    { path: `${module}/agents/${draft.name}/${pascalCase(draft.name)}.ts`, text: agentFile(draft) },
    { path: 'entries/agents.ts', text: entriesFile(draft) },
    ...draft.steps.map((step) => ({
      path: `${module}/steps/${pascalCase(step.id)}.ts`,
      text: stepFile(step),
    })),
    { path: 'config/connections.ts', text: connectionsFile(draft) },
    { path: 'AGENTS.md', text: agentsGuide(draft) },
    { path: 'CLAUDE.md', text: '@AGENTS.md\n' },
    { path: '.gitignore', text: ignoreText },
    { path: '.gitattributes', text: '.baori/cases/*.yaml text eol=lf\n' },
    { path: '.baori/draft.json', text: json(draft) },
    {
      path: '.baori/step-tests.json',
      text: json(draftedStepTests(draft.steps.map((step) => step.id))),
    },
  ]
  return files.map((file) => ({ ...file, path: `${APP_FOLDER}/${file.path}` }))
}
