import { suiteVersion } from '../../connector/checks-shape.js'
import { rangesFor, suiteWorkflow } from './connector-workflow.js'

/** What a scaffolded connector package is named by: its driver id and its package name. */
export interface Scaffold {
  readonly driver: string
  readonly name: string
  /** True for a package outside this repository, made with --scope: it pins baori and runs the suite in its own CI. */
  readonly outside?: boolean
}

const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

function block({ driver }: Scaffold): Record<string, unknown> {
  return {
    driver,
    kind: 'connector',
    env: [`${driver.toUpperCase().replaceAll('-', '_')}_API_KEY`],
    hosts: [`api.${driver}.example`],
    scopes: ['items:read'],
    description: 'openapi.json',
    fake: 'fake.js',
    version: '2026-01-01',
    encoding: 'json',
    suite: suiteVersion,
    baori: '>=0.1.0',
    tools: {
      'get-item': {
        operation: 'getItem',
        access: 'read',
        scopes: ['items:read'],
        required: ['id'],
        fields: { id: 'public', name: 'internal' },
      },
    },
  }
}

function manifest(scaffold: Scaffold): Record<string, unknown> {
  const ranges = rangesFor(scaffold)
  return {
    name: scaffold.name,
    version: '0.1.0',
    description: `The ${scaffold.driver} connector for Baori: its tools, its hosts and its fake, as data.`,
    type: 'module',
    sideEffects: false,
    engines: { node: '>=26' },
    main: './index.js',
    types: './index.d.ts',
    exports: {
      '.': { types: './index.d.ts', import: './index.js' },
      './package.json': './package.json',
    },
    files: ['index.js', 'index.d.ts', 'openapi.json', 'fake.js', 'README.md'],
    scripts: { test: 'node --test' },
    dependencies: { '@baori/contract': ranges.contract },
    devDependencies: { baori: ranges.baori },
    baori: block(scaffold),
  }
}

function description({ driver }: Scaffold): Record<string, unknown> {
  const text = { type: 'string' }
  const item = {
    type: 'object',
    required: ['id', 'name'],
    additionalProperties: false,
    properties: { id: text, name: text },
  }
  return {
    openapi: '3.0.3',
    info: { title: driver, version: '2026-01-01' },
    servers: [{ url: `https://api.${driver}.example` }],
    paths: {
      '/items/{id}': {
        get: {
          operationId: 'getItem',
          summary: 'Reads one item by its id.',
          parameters: [{ name: 'id', in: 'path', required: true, schema: text }],
          responses: {
            200: { description: 'The item.', content: { 'application/json': { schema: item } } },
          },
        },
      },
    },
  }
}

const fake =
  'export default {\n' +
  "  'get-item': (input) => ({ id: String(input?.id ?? 'item_1'), name: 'An example item' }),\n" +
  '}\n'

const index =
  "import manifest from './package.json' with { type: 'json' }\n\n" +
  'export const connector = manifest.baori\n'

const types =
  "import type { ConnectorMetadata } from '@baori/contract'\n\n" +
  'export declare const connector: ConnectorMetadata\n'

const conformance =
  "import { join } from 'node:path'\n\n" +
  "import { connectorSuite } from 'baori/connector'\n\n" +
  "connectorSuite(join(import.meta.dirname, '..'))\n"

function readme({ driver, name }: Scaffold): string {
  return (
    `# ${name}\n\n` +
    `The ${driver} connector for Baori. It is data: the baori block of package.json declares ` +
    'the hosts, the env key names, the scopes and each tool; openapi.json describes the ' +
    'operations; fake.js answers every tool on fakes. It holds no call code and never reads a ' +
    'key. In live mode the Baori guard makes the real calls.\n\n' +
    '## Tools\n\n' +
    '| Tool | Access | What it does |\n| --- | --- | --- |\n' +
    '| `get-item` | read | Reads one item by its id. |\n\n' +
    '## Check it\n\n' +
    'Run `npm test`. It runs the Baori connector suite on this folder.\n'
  )
}

/** The files of a new connector package, by path in its folder, from fixed templates. */
export function connectorFiles(scaffold: Scaffold): Record<string, string> {
  return {
    'package.json': json(manifest(scaffold)),
    'openapi.json': json(description(scaffold)),
    'fake.js': fake,
    'index.js': index,
    'index.d.ts': types,
    'README.md': readme(scaffold),
    'test/conformance.test.js': conformance,
    ...(scaffold.outside === true && { '.github/workflows/baori-suite.yml': suiteWorkflow }),
  }
}
