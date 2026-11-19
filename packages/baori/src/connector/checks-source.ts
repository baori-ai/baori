import { toolOf } from '../connectors/openapi/operations.js'
import { unknownRequired } from '../connectors/package/package-tools.js'
import { finding, rules, type Checked, type Finding } from './checks-shape.js'

/**
 * The source ability's part of the shape rule: the resume marker, the document id and the read
 * location it names are input fields of the operations of its two tools.
 */
export function sourceFindings(pack: Checked): Finding[] {
  const { source, tools, driver } = pack.block
  if (source === undefined) return []
  const inputs = [
    [source.changes.tool, source.changes.marker],
    [source.read.tool, source.read.id],
    ...(source.read.location === undefined ? [] : [[source.read.tool, source.read.location]]),
    ...(source.search === undefined ? [] : [[source.search.tool, source.search.query]]),
  ] as const
  return inputs.flatMap(([tool, field]) => {
    const operation = pack.operations.find(({ shown }) => shown === tools[tool]?.operation)
    if (operation === undefined) return []
    if (unknownRequired(toolOf(driver, tool, operation).input, [field]) === undefined) return []
    const why =
      `its source names the input field ${field}, which the operation of ${tool} does not ` +
      "take. Name a field of the operation's input."
    return [finding(rules.shape, { name: pack.name, tool }, why)]
  })
}
