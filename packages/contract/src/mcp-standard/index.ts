/**
 * The MCP tool standard as the contract ships it (docs/design/mcp-tool-standard.md). It has no version of its own:
 * it is the version of @baori/contract, the contract-v tag. @baori/mcp and Egret both import it from here.
 */
export {
  NAMES,
  RULES,
  TOOL_NAMES,
  TOOL_RENAMES,
  checkOf,
  namedTool,
  outputShapeOf,
  type Hints,
  type NamedTool,
  type Rename,
  type Rules,
  type ToolNames,
} from './standard.js'
export { problemOf, type Shape } from './shape.js'
export {
  conformanceProblems,
  type ListedTool,
  type Problem,
  type Recorded,
  type Snapshot,
} from './conformance.js'
export { resultProblems, serverProblems } from './conformance-results.js'
