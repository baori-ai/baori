/**
 * Generates src/types.ts from the three JSON Schemas.
 * The schemas are the source of truth; this file is code, zero tokens.
 */
import { readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { compile, type JSONSchema } from 'json-schema-to-typescript'

const here = dirname(fileURLToPath(import.meta.url))
const schemaDir = join(here, '..', 'schema')
const out = join(here, '..', 'src', 'types.ts')

async function one(file: string, name: string): Promise<string> {
  const schema = JSON.parse(readFileSync(join(schemaDir, file), 'utf8')) as JSONSchema
  delete schema.title
  delete schema.$id // otherwise the id becomes the root type's name
  // The fallback (orUse) is a step inside a step. The generator cannot follow that cycle
  // through allOf, so the type is named directly; validation still uses the real $ref.
  const common = (schema.$defs as Record<string, JSONSchema> | undefined)?.common
  if (common?.properties?.orUse) common.properties.orUse = { tsType: 'Step', description: common.properties.orUse.description }
  // Driver ids as keys (patternProperties next to named properties) validate fine but
  // generate an index signature that conflicts with the named ones; open the type instead.
  const open = (node: unknown): void => {
    if (!node || typeof node !== 'object') return
    const n = node as Record<string, unknown>
    if (n.patternProperties) {
      delete n.patternProperties
      n.additionalProperties = {}
    }
    for (const v of Object.values(n)) open(v)
  }
  open(schema)
  return compile(schema, name, {
    cwd: schemaDir,
    bannerComment: '',
    additionalProperties: false,
    style: { semi: false, singleQuote: true },
    declareExternallyReferenced: true,
  })
}

const header = `/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */\n\n`

const plan = await one('plan.json', 'Plan')
const agent = await one('agent.json', 'AgentManifest')
const events = await one('events.json', 'Event')

// The agent and event schemas reference plan.json definitions; json-schema-to-typescript
// re-declares them. Keep one copy by dropping duplicate declarations in later files.
const seen = new Set<string>()
function dedupe(src: string): string {
  return src
    .split(/\n(?=export (?:type|interface) )/)
    .filter((chunk) => {
      const m = chunk.match(/^export (?:type|interface) (\w+)/)
      if (!m) return true
      if (seen.has(m[1]!)) return false
      seen.add(m[1]!)
      return true
    })
    .join('\n')
}

writeFileSync(out, header + dedupe(plan) + '\n' + dedupe(agent) + '\n' + dedupe(events))
console.log(`wrote ${out}`)
