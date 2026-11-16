import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkPinned,
  checkRecorded,
  checkValue,
  explain,
  type PinnedTool,
  type PinnedTools,
  type RecordedAnswers,
} from '@baori/contract'

import { plainOutput } from '../connectors/compile-tools.js'
import { toolHash } from '../connectors/tool-hash.js'
import { finding, rules, type Finding, type McpPackage } from './checks-shape.js'
import { fieldsOf, keyShaped } from './mcp-fields.js'

interface Read {
  readonly pin: PinnedTools
  readonly answers: RecordedAnswers
}

function readJson(folder: string, file: string): unknown {
  try {
    return JSON.parse(readFileSync(join(folder, file), 'utf8'))
  } catch {
    return undefined
  }
}

function readFiles(pack: McpPackage): Read | Finding {
  const { name, folder, block, mcp } = pack
  const pin = checkPinned(readJson(folder, mcp.pinned))
  if (!pin.ok || pin.value.connection !== block.driver) {
    const why = pin.ok ? `its connection is ${pin.value.connection}` : explain(pin.problems)
    return finding(rules.pin, { name }, `${mcp.pinned} is not a pin of ${block.driver}: ${why}.`)
  }
  const answers = checkRecorded(readJson(folder, mcp.answers))
  if (!answers.ok || answers.value.connection !== block.driver) {
    const why = `${mcp.answers} is not the recorded answers of ${block.driver}.`
    return finding(rules.recorded, { name }, `${why} Record them with baori connections:record.`)
  }
  return { pin: pin.value, answers: answers.value }
}

function hostFinding({ name, block, mcp }: McpPackage): Finding[] {
  const host = new URL(mcp.url).hostname
  if (block.hosts.includes(host)) return []
  const why = `its MCP server is on ${host}, which its hosts do not list. Add ${host} to hosts.`
  return [finding(rules.host, { name }, why)]
}

function pinFindings(pack: McpPackage, tool: PinnedTool): Finding[] {
  const about = { name: pack.name, tool: tool.tool }
  const { name, description, input, output } = tool
  const hashed =
    output === undefined ? { name, description, input } : { name, description, input, output }
  if (toolHash(hashed) === tool.hash) return []
  const why = `its pinned hash is not the hash of what the pin holds. Pin it again with baori connections:accept --package.`
  return [finding(rules.pin, about, why)]
}

function scopeFindings(pack: McpPackage, tool: PinnedTool): Finding[] {
  const about = { name: pack.name, tool: tool.tool }
  const declared = pack.mcp.tools?.[tool.tool]
  if (declared?.scopes === undefined || declared.scopes.length === 0) {
    return [
      finding(
        rules.scopes,
        about,
        'it names no scopes in the mcp block. Name the scopes it needs.',
      ),
    ]
  }
  const wide = declared.scopes.filter((scope) => !pack.block.scopes.includes(scope))
  if (wide.length === 0) return []
  const why = `it needs ${wide.join(', ')}, which the package does not ask for. Narrow it or drop the tool.`
  return [finding(rules.scopes, about, why)]
}

function classFindings(pack: McpPackage, tool: PinnedTool): Finding[] {
  const fields = pack.mcp.tools?.[tool.tool]?.fields ?? {}
  return fieldsOf(tool.input, tool.output)
    .filter((field) => !Object.hasOwn(fields, field))
    .map((field) =>
      finding(
        rules.classed,
        { name: pack.name, tool: tool.tool },
        `its field ${field} has no data class. Class it in the mcp block.`,
      ),
    )
}

function answerFindings(pack: McpPackage, tool: PinnedTool, answers: RecordedAnswers): Finding[] {
  const about = { name: pack.name, tool: tool.tool }
  const calls = answers.calls.filter((call) => call.tool === tool.tool && call.hash === tool.hash)
  if (calls.length === 0) {
    const why =
      'no recorded answer is for this pinned tool. Record one with baori connections:record --package.'
    return [finding(rules.recorded, about, why)]
  }
  return calls.flatMap(({ answer }) => {
    const checked = checkValue(tool.output ?? plainOutput, answer)
    if (checked.ok) return []
    const why = `a recorded answer does not fit its output schema: ${explain(checked.problems)}.`
    return [finding(rules.recorded, about, why)]
  })
}

function readFindings({ name, mcp }: McpPackage, pin: PinnedTools): Finding[] {
  const pinned = new Set(pin.tools.map(({ tool }) => tool))
  const named = [...(mcp.read ?? []), ...Object.keys(mcp.tools ?? {})]
  return [...new Set(named)]
    .filter((tool) => !pinned.has(tool))
    .map((tool) =>
      finding(
        rules.read,
        { name, tool },
        'the mcp block names it, and the pin holds no such tool.',
      ),
    )
}

function secretFindings({ name }: McpPackage, answers: RecordedAnswers): Finding[] {
  const found = keyShaped(answers)
  if (found === undefined) return []
  return [
    finding(
      rules.secret,
      { name },
      `a recorded answer holds ${found}. Record it again with the key removed.`,
    ),
  ]
}

/**
 * The checks of a package backed by a vendor MCP server: its host declared, its pin true to its
 * own hashes, every pinned tool answered by a recorded answer its output schema accepts, the read
 * list naming only pinned tools, every field classed, no tool wider than the package's scopes and
 * no key in a recorded answer.
 */
export function mcpFindings(pack: McpPackage): Finding[] {
  const read = readFiles(pack)
  if ('rule' in read) return [read]
  const { pin, answers } = read
  return [
    ...hostFinding(pack),
    ...readFindings(pack, pin),
    ...pin.tools.flatMap((tool) => [
      ...pinFindings(pack, tool),
      ...scopeFindings(pack, tool),
      ...classFindings(pack, tool),
      ...answerFindings(pack, tool, answers),
    ]),
    ...secretFindings(pack, answers),
  ]
}
