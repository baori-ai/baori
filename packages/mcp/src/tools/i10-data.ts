/**
 * The I10 tools that read or write data through baori/api: docs_search (the signed offline docs bundle),
 * environment_list (the environments file, I23), connector_write (the connector skeleton, I28) and try_cost_estimate
 * (the cost of one fix try, I24).
 */
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import type { Shape } from '@baori/contract/mcp-standard'

import { DocsRefusal } from '../docs/bundle.ts'
import { docsSearch, realDocsSource } from '../docs/search.ts'
import {
  cursorField,
  defineTool,
  done,
  failed,
  type Args,
  type Outcome,
  type Tool,
  type ToolDeps,
} from './define.ts'
import { pageOf } from './paging.ts'

const environmentsFile = '.baori/config/environments.json'
const words: Shape = { type: 'array', items: { type: 'string', minLength: 1, maxLength: 253 } }
const money: Shape = { type: 'number', minimum: 0 }

const text = (args: Args, key: string): string | undefined =>
  typeof args[key] === 'string' ? args[key] : undefined

function searched(deps: ToolDeps, args: Args): Outcome {
  try {
    const cursor = text(args, 'cursor')
    const found = docsSearch(deps.docs ?? realDocsSource(), {
      query: text(args, 'query') ?? '',
      ...(cursor === undefined ? {} : { cursor }),
    })
    return done({ ...found })
  } catch (error) {
    if (error instanceof DocsRefusal) return failed(error.code, error.message, error.nextStep)
    throw error
  }
}

async function environmentsOf(deps: ToolDeps, args: Args): Promise<Outcome> {
  const doc = await deps.api.loadEnvironments(deps.projectRoot, text(args, 'target') ?? 'staging')
  const rows = Object.entries(doc.environments).map(([name, entry]) => ({
    name,
    rules: entry.rules,
    ...(entry.expires_after_days === undefined
      ? {}
      : { expires_after_days: entry.expires_after_days }),
  }))
  const page = pageOf(rows, { list: 'environment_list', cursor: text(args, 'cursor') }, 20)
  if (page === undefined)
    return failed('cursor_invalid', 'That cursor is not from environment_list.')
  return done({
    environments: page.items,
    from_file: existsSync(join(deps.projectRoot, environmentsFile)),
    ...(page.next_cursor === undefined ? {} : { next_cursor: page.next_cursor }),
  })
}

function connectorWritten(deps: ToolDeps, args: Args): Outcome {
  const driver = text(args, 'driver') ?? ''
  const folder = `connector-${driver}`
  const target = join(deps.projectRoot, folder)
  if (existsSync(target))
    return failed(
      'input_invalid',
      `${folder} is already there.`,
      'Give another driver name, or edit the folder that is there.',
    )
  const help = text(args, 'test_key_help')
  const files = deps.api.connectorSkeleton({
    driver,
    name: `@baori/connector-${driver}`,
    ...(Array.isArray(args.hosts) ? { hosts: args.hosts as string[] } : {}),
    ...(Array.isArray(args.env) ? { env: args.env as string[] } : {}),
    ...(help === undefined ? {} : { test_key_help: help }),
  })
  for (const [file, body] of Object.entries(files)) {
    mkdirSync(dirname(join(target, file)), { recursive: true })
    writeFileSync(join(target, file), body, { flag: 'wx' })
  }
  return done({
    folder,
    files: Object.keys(files).sort(),
    sentence: `Wrote the connector skeleton to ${folder}/. Run the connector suite on it: npm test --prefix ${folder}`,
  })
}

const estimated = (deps: ToolDeps, args: Args): Outcome =>
  done({
    ...deps.api.estimateTryCost({
      contextChars: args.context_chars as number,
      pricePerMillion: { input: args.price_input as number, output: args.price_output as number },
      ...(Array.isArray(args.past_tries) ? { pastTries: args.past_tries as number[] } : {}),
    }),
  })

export const dataTools: readonly Tool[] = [
  defineTool({
    name: 'docs_search',
    description:
      'Searches the signed offline Baori docs. Past the bundle expiry each answer is marked old with its last updated date.',
    input: { query: { type: 'string', minLength: 1, maxLength: 200 }, cursor: cursorField },
    required: ['query'],
    run: (deps, args) => Promise.resolve(searched(deps, args)),
  }),
  defineTool({
    name: 'environment_list',
    description:
      'Lists the environments of this project from .baori/config/environments.json, or the one environment of the target when there is no file.',
    input: { target: { type: 'string', pattern: '^[a-z][a-z0-9-]{0,62}$' }, cursor: cursorField },
    run: environmentsOf,
  }),
  defineTool({
    name: 'connector_write',
    description:
      'Writes a new connector package from the skeleton, with the vendor hosts, env key names and test key help, checked against the connector contract. It never overwrites a folder.',
    input: {
      driver: { type: 'string', pattern: '^[a-z][a-z0-9-]{0,40}$' },
      hosts: words,
      env: { type: 'array', items: { type: 'string', pattern: '^[A-Z][A-Z0-9_]{0,63}$' } },
      test_key_help: { type: 'string', minLength: 1, maxLength: 400 },
    },
    required: ['driver'],
    run: (deps, args) => Promise.resolve(connectorWritten(deps, args)),
  }),
  defineTool({
    name: 'try_cost_estimate',
    description:
      'Estimates what one fix try costs in US dollars, from earlier tries or from the size of what it reads. Always labelled an estimate.',
    input: {
      context_chars: { type: 'integer', minimum: 0 },
      price_input: money,
      price_output: money,
      past_tries: { type: 'array', items: money },
    },
    required: ['context_chars', 'price_input', 'price_output'],
    run: (deps, args) => Promise.resolve(estimated(deps, args)),
  }),
]
