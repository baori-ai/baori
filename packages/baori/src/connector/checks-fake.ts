import { randomUUID } from 'node:crypto'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

import { checkValue, explain, type ConnectorTool } from '@baori/contract'

import { setInEnvironment } from '../config.js'
import { exampleOf } from '../connectors/openapi/example.js'
import { toolsOfPackage } from '../connectors/package/package-tools.js'
import { sampleStatementTools } from '../connectors/statements/statement-sample.js'
import type { ToolEntries } from '../connectors/compile-tools.js'
import { eventFindings } from './checks-events.js'
import { finding, rules, type Checked, type Finding } from './checks-shape.js'
import { sourceAnswers } from './checks-source-fake.js'
import { called, type Call, type Fake } from './fake-call.js'

interface Markers {
  readonly byKey: ReadonlyMap<string, string>
  readonly restore: () => void
}

function setMarkers(keys: readonly string[]): Markers {
  const byKey = new Map(keys.map((key) => [key, `suite-marker-${randomUUID()}`]))
  return { byKey, restore: setInEnvironment(byKey) }
}

function captured(stream: NodeJS.WriteStream, keep: (chunk: unknown) => boolean): () => void {
  const own = Object.getOwnPropertyDescriptor(stream, 'write')
  Object.defineProperty(stream, 'write', { value: keep, configurable: true, writable: true })
  return () => {
    Reflect.deleteProperty(stream, 'write')
    Object.defineProperties(stream, own === undefined ? {} : { write: own })
  }
}

/** Runs a body with everything it prints kept and not shown, and gives what was printed. */
async function printedBy(body: () => Promise<void>): Promise<string> {
  let printed = ''
  const keep = (chunk: unknown): boolean => {
    printed += String(chunk)
    return true
  }
  const restores = [process.stdout, process.stderr].map((stream) => captured(stream, keep))
  try {
    await body()
  } finally {
    for (const restore of restores) restore()
  }
  return printed
}

const shown = (call: Call): string => `${JSON.stringify(call.output)}\n${call.thrown ?? ''}`

async function toolFindings(
  about: { name: string; tool: string },
  made: ConnectorTool,
  fake: unknown,
): Promise<{ findings: Finding[]; text: string }> {
  if (typeof fake !== 'function') {
    const why = 'the fake has no function of that name. Add one to its default export.'
    return { findings: [finding(rules.fake, about, why)], text: '' }
  }
  const run = fake as Fake
  const calls: Call[] = []
  const printed = await printedBy(async () => {
    calls.push(await called(run, exampleOf(made.input)), await called(run, {}))
    calls.push(await called(run, undefined))
  })
  const first = calls[0] ?? {}
  const text = `${calls.map(shown).join('\n')}\n${printed}`
  if (first.thrown !== undefined) {
    const why = 'the fake threw on an input its schema accepts. It must answer.'
    return { findings: [finding(rules.fake, about, why)], text }
  }
  const valid = checkValue(made.output, first.output)
  if (valid.ok) return { findings: [], text }
  const why = `the fake answered with a value its output schema refuses: ${explain(valid.problems)}.`
  return { findings: [finding(rules.fake, about, why)], text }
}

function leaks(about: { name: string; tool: string }, text: string, markers: Markers): Finding[] {
  return [...markers.byKey]
    .filter(([, marker]) => text.includes(marker))
    .map(([key]) =>
      finding(
        rules.secret,
        about,
        `the value of ${key} was found in what the fake answered, threw or printed. A fake ` +
          'never reads a key.',
      ),
    )
}

let runs = 0

function fakeOf(
  pack: Checked,
  fake: Record<string, unknown> | undefined,
  [tool, made]: readonly [string, ConnectorTool],
): unknown {
  if (pack.block.statements !== true) return fake?.[tool]
  const answer = fake?.statement
  if (typeof answer !== 'function') return undefined
  return (input: unknown) =>
    (answer as (output: unknown, given: unknown) => unknown)(made.output, input)
}

const toolsOf = (pack: Checked): ToolEntries =>
  pack.block.statements === true ? sampleStatementTools() : toolsOfPackage(pack.block.driver, pack)

/**
 * The checks that run the fake: with a marker set for every env key the package declares, each
 * tool is called with an input its schema accepts, which must give an answer its output schema
 * accepts, and then with inputs it may refuse. A marker in an answer, an error or a printed line
 * is a secret in output. A package with a source block also has its source answered through the fake.
 */
export async function fakeFindings(pack: Checked): Promise<Finding[]> {
  const markers = setMarkers(pack.block.env)
  try {
    runs += 1
    const file = `${pathToFileURL(join(pack.folder, pack.block.fake ?? 'fake.js')).href}?suite=${String(runs)}`
    const loaded = (await import(file)) as { default?: Record<string, unknown>; events?: unknown }
    const found: Finding[] = []
    for (const [grant, made] of toolsOf(pack)) {
      const tool = grant.slice(made.connection.length + 1)
      const about = { name: pack.name, tool }
      const fake = fakeOf(pack, loaded.default, [tool, made])
      const { findings, text } = await toolFindings(about, made, fake)
      found.push(...findings, ...leaks(about, text, markers))
    }
    const answered = await sourceAnswers(pack, loaded.default)
    return [...found, ...answered, ...eventFindings(pack, loaded)]
  } finally {
    markers.restore()
  }
}
