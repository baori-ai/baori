/**
 * @baori/mcp: the local Baori MCP server under the MCP tool standard (docs/design/mcp-tool-standard.md, AF-D166,
 * AF-D167). The rename table, the rules and the conformance check are exported so egret-cli and Paqad read the same
 * data.
 */

/** The one MCP specification revision the server speaks. */
export const PROTOCOL_VERSION = '2025-06-18'

export {
  NAMES,
  RULES,
  TOOL_NAMES,
  TOOL_RENAMES,
  outputShapeOf,
  type Hints,
  type Rename,
  type Rules,
  type ToolNames,
} from './standard/standard.js'
export { problemOf, type Shape } from './standard/shape.js'
export { conformanceProblems, type Snapshot, type Problem } from './standard/conformance.js'
